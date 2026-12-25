// Package commit is canon's single write path (plan 07 §1): every change,
// from fanin, the editor or a migration, is validated against the registry
// and applied in one transaction, all of a changeset or none of it.
package commit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"api/internal/canon/contract"
	"api/internal/canon/identity"
	"api/internal/canon/registry"
	"api/internal/canon/store"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ActorKind string

const (
	ActorAgent  ActorKind = "agent"
	ActorHuman  ActorKind = "human"
	ActorSystem ActorKind = "system"
)

// Actor is who a value belongs to. Reviewer approved an agent's write (D29):
// the value stays the agent's, so stronger evidence may still replace it, and
// the approval is on the stamp and the revision.
type Actor struct {
	Kind     ActorKind `json:"kind"`
	Key      string    `json:"key"`
	Reviewer string    `json:"reviewer,omitempty"`
}

type EvidenceRef struct {
	Snapshot string `json:"snapshot,omitempty"`
	LineFrom int    `json:"line_from,omitempty"`
	LineTo   int    `json:"line_to,omitempty"`
	Record   string `json:"record,omitempty"`
	Path     string `json:"path,omitempty"`
}

// Value's Source is the registered source its evidence comes from; two sources
// of one tier that disagree conflict, one source that changes its mind does not.
type Value struct {
	Raw      json.RawMessage `json:"raw"`
	Tier     registry.Tier   `json:"tier,omitempty"`
	Source   string          `json:"source,omitempty"`
	Evidence []EvidenceRef   `json:"evidence,omitempty"`
}

// Change creates an entity when ID is zero; Ref names it for later changes
// of the same changeset, which point at it as "ref:<Ref>".
type Change struct {
	Ref    string           `json:"ref,omitempty"`
	Entity string           `json:"entity"`
	ID     int64            `json:"id,omitempty"`
	Values map[string]Value `json:"values,omitempty"`
	// AdoptID creates the entity under a legacy id a reviewer or a person
	// judged to be the same one (D30).
	AdoptID int64 `json:"adopt_id,omitempty"`
	// ExpectVersion refuses the change when the entity moved on; 0 does not check.
	ExpectVersion int `json:"expect_version,omitempty"`
	// Distinct lists the identity candidates judged to be other entities, as
	// Candidate.Token; one missing from it refuses the create (06 §6 I1).
	Distinct []string `json:"distinct,omitempty"`
	// Remove takes out a child row (a wrong title or credit); only a person may.
	Remove bool `json:"remove,omitempty"`
	// Authority is a registry authority (NDL) the name was printed under.
	Authority string `json:"authority,omitempty"`
}

type Changeset struct {
	Actor   Actor    `json:"actor"`
	Note    string   `json:"note,omitempty"`
	Changes []Change `json:"changes"`
	// Key, when set, makes Apply idempotent: a second Apply with the same key
	// writes nothing and returns the first result.
	Key string `json:"key,omitempty"`
	// Known is what refs the changeset no longer creates turned out to be; the
	// result carries them with the ids it created.
	Known map[string]int64 `json:"known,omitempty"`
}

type Result struct {
	IDs      map[string]int64
	Batch    string
	Replayed bool
}

type Refusal struct {
	Change     int
	Property   string
	Code       string
	Detail     string
	Candidates []identity.Candidate
}

type Refused []Refusal

func (r Refused) Error() string {
	parts := make([]string, len(r))
	for i, x := range r {
		parts[i] = fmt.Sprintf("change %d %s: %s %s", x.Change, x.Property, x.Code, x.Detail)
	}
	return strings.Join(parts, "; ")
}

func (r Refused) Has(code string) bool {
	for _, x := range r {
		if x.Code == code {
			return true
		}
	}
	return false
}

type Service struct {
	pool  *pgxpool.Pool
	index map[string]map[string]registry.Property
	now   func() time.Time
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, index: contract.Index(), now: time.Now}
}

func (s *Service) Apply(ctx context.Context, cs Changeset) (Result, error) {
	return s.run(ctx, cs, true)
}

// Check is Apply that keeps nothing: what a changeset would be refused for now.
func (s *Service) Check(ctx context.Context, cs Changeset) error {
	_, err := s.run(ctx, cs, false)
	return err
}

// Prior is the result a key was already applied with.
func (s *Service) Prior(ctx context.Context, key string) (Result, bool, error) {
	return prior(ctx, store.New(s.pool), key)
}

func prior(ctx context.Context, st *store.Queries, key string) (Result, bool, error) {
	k, err := st.CommitKeyByID(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, err
	}
	ids, err := store.Decode[map[string]int64](k.Ids)
	if err != nil {
		return Result{}, false, err
	}
	return Result{IDs: ids, Batch: k.Batch, Replayed: true}, true, nil
}

func (s *Service) run(ctx context.Context, cs Changeset, keep bool) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(ctx)
	st := store.New(tx)
	if cs.Key != "" {
		if was, ok, err := prior(ctx, st, cs.Key); err != nil || ok {
			return was, err
		}
	}
	a := &applier{s: s, tx: tx, st: st, cs: cs, batch: uuid.NewString(), ids: map[string]int64{}, created: map[string]Change{}}
	maps.Copy(a.ids, cs.Known)
	for i, ch := range cs.Changes {
		if err := a.apply(ctx, i, ch); err != nil {
			return Result{}, err
		}
	}
	if err := a.sharedCover(ctx); err != nil {
		return Result{}, err
	}
	if !keep {
		return Result{}, nil
	}
	if cs.Key != "" {
		ids, err := json.Marshal(a.ids)
		if err != nil {
			return Result{}, err
		}
		if err := st.InsertCommitKey(ctx, store.InsertCommitKeyParams{ID: cs.Key, Ids: ids, Batch: a.batch, CreatedAt: time.Now()}); err != nil {
			return Result{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, writeRefusal(err, -1)
	}
	return Result{IDs: a.ids, Batch: a.batch}, nil
}

// writeRefusal turns what the database or the schema would not take into a
// refusal: a unique-index race answers as the pre-check does, and a missing
// field, a broken check or a dangling id is the caller's to fix.
func writeRefusal(err error, change int) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return Refused{{Change: change, Code: "UNIQUE_CONFLICT", Detail: pg.ConstraintName}}
		case "23502", "23503", "23514":
			return Refused{{Change: change, Code: "VALUE_NOT_ENTAILED", Detail: pg.ConstraintName + " " + pg.Message}}
		}
	}
	var bad invalid
	if errors.As(err, &bad) {
		return Refused{{Change: change, Code: "VALUE_NOT_ENTAILED", Detail: bad.Error()}}
	}
	return err
}
