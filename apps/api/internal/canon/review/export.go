package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"api/internal/canon/commit"
	"api/internal/canon/contract"
	"api/internal/canon/identity"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sheet is a todo as a reviewer who cannot reach the database needs it: every
// value with the words it was read from, and what is known about each candidate.
type Sheet struct {
	TodoID    int              `json:"todo_id"`
	Kind      string           `json:"kind"`
	Program   string           `json:"program"`
	Detail    string           `json:"detail"`
	Changes   []SheetChange    `json:"changes"`
	Questions []SheetQuestion  `json:"questions"`
	Notes     []map[string]any `json:"notes,omitempty"`
}

type SheetChange struct {
	Ref    string       `json:"ref"`
	Entity string       `json:"entity"`
	ID     int64        `json:"id,omitempty"`
	Values []SheetValue `json:"values"`
}

type SheetValue struct {
	Property string          `json:"property"`
	Value    json.RawMessage `json:"value"`
	// Is is what a cited id is called.
	Is       string   `json:"is,omitempty"`
	Tier     string   `json:"tier,omitempty"`
	Evidence []string `json:"evidence,omitempty"`
}

type SheetQuestion struct {
	Ref    string `json:"ref"`
	Entity string `json:"entity"`
	Name   string `json:"name"`
	Why    string `json:"why"`
	// Cites: the row already cites this candidate; it is confirmed or left out.
	Cites      bool             `json:"cites"`
	Candidates []SheetCandidate `json:"candidates"`
}

type SheetCandidate struct {
	Token string   `json:"token"`
	ID    int64    `json:"id"`
	Label string   `json:"label"`
	Facts []string `json:"facts"`
}

var refs = contract.Index()

// Sheets lists the oldest open todos of the kinds a review agent may settle.
func Sheets(ctx context.Context, db store.DBTX, kinds []string, limit int) ([]Sheet, error) {
	ts, err := store.New(db).TodosPage(ctx, store.TodosPageParams{State: "open", Kinds: kinds, MaxRows: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]Sheet, 0, len(ts))
	for _, t := range ts {
		s, err := SheetOf(ctx, db, t)
		if err != nil {
			return nil, fmt.Errorf("todo %d: %w", t.ID, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func SheetOf(ctx context.Context, db store.DBTX, t store.Todo) (Sheet, error) {
	out := Sheet{TodoID: t.ID, Kind: t.Kind, Program: t.Program, Detail: t.Detail, Questions: []SheetQuestion{}}
	var err error
	if out.Notes, err = store.Decode[[]map[string]any](t.Notes); err != nil {
		return out, err
	}
	cs, qs, err := stored(t)
	if err != nil {
		return out, err
	}
	for _, ch := range cs.Changes {
		sc := SheetChange{Ref: ch.Ref, Entity: ch.Entity, ID: ch.ID}
		for _, prop := range slices.Sorted(maps.Keys(ch.Values)) {
			v := ch.Values[prop]
			sv := SheetValue{Property: prop, Value: v.Raw, Tier: string(v.Tier)}
			for _, e := range v.Evidence {
				words, err := Excerpt(ctx, db, e)
				if err != nil {
					return out, err
				}
				sv.Evidence = append(sv.Evidence, words)
			}
			var id int64
			if ref := refs[ch.Entity][prop].Ref; ref != "" && json.Unmarshal(v.Raw, &id) == nil {
				if sv.Is, err = Called(ctx, db, ref, id); err != nil {
					return out, err
				}
			}
			sc.Values = append(sc.Values, sv)
		}
		out.Changes = append(out.Changes, sc)
	}
	for _, q := range qs {
		sq := SheetQuestion{Ref: q.Ref, Entity: q.Entity, Name: q.Name, Why: q.Why, Cites: q.Cites != 0, Candidates: []SheetCandidate{}}
		for _, c := range q.Candidates {
			facts, err := facts(ctx, db, q.Entity, c)
			if err != nil {
				return out, err
			}
			sq.Candidates = append(sq.Candidates, SheetCandidate{Token: c.Token(), ID: c.ID, Label: c.Label, Facts: facts})
		}
		out.Questions = append(out.Questions, sq)
	}
	return out, nil
}

// Excerpt is the words an evidence reference points at, with where they are.
func Excerpt(ctx context.Context, db store.DBTX, e commit.EvidenceRef) (string, error) {
	if e.Snapshot != "" {
		s, err := store.New(db).EvidenceSnapshotByID(ctx, e.Snapshot)
		if err != nil {
			return "", fmt.Errorf("snapshot %s: %w", e.Snapshot, err)
		}
		lines, err := store.Decode[[]string](s.Lines)
		if err != nil {
			return "", err
		}
		return s.FinalURL + ": " + strings.Join(lines[e.LineFrom-1:e.LineTo], " / "), nil
	}
	r, err := store.New(db).EvidenceRecordByID(ctx, e.Record)
	if err != nil {
		return "", fmt.Errorf("record %s: %w", e.Record, err)
	}
	v, err := store.Decode[any](r.Fields)
	if err != nil {
		return "", err
	}
	for _, part := range strings.Split(e.Path, ".") {
		switch node := v.(type) {
		case map[string]any:
			v = node[part]
		case []any:
			var i int
			if _, err := fmt.Sscan(part, &i); err != nil || i < 0 || i >= len(node) {
				return "", fmt.Errorf("record %s has no %s", e.Record, e.Path)
			}
			v = node[i]
		}
	}
	return fmt.Sprintf("%s record %s, %s: %v", r.Source, r.Key, e.Path, v), nil
}

// Called is what a person would call an entity, or "" when it has no name.
func Called(ctx context.Context, db store.DBTX, entity string, id int64) (string, error) {
	st := store.New(db)
	var name string
	var err error
	switch entity {
	case "work":
		name, err = st.CalledWork(ctx, id)
	case "work_part":
		name, err = st.CalledPart(ctx, id)
	case "release":
		name, err = st.CalledRelease(ctx, id)
	case "person":
		name, err = st.CalledPerson(ctx, id)
	case "person_alias":
		var names []string
		names, err = st.AliasNames(ctx, id)
		name = strings.Join(names, " / ")
	case "org":
		name, err = st.OrgLabel(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// facts is what tells two same-named candidates apart: what they are credited
// on, in canon or in the legacy catalog, and the anchors a search can follow.
func facts(ctx context.Context, db store.DBTX, entity string, c identity.Candidate) ([]string, error) {
	found := []string{}
	var err error
	if c.Origin == identity.OriginCanon {
		st := store.New(db)
		switch entity {
		case "work":
			found, err = st.WorkFacts(ctx, c.ID)
		case "person_alias", "credit":
			found, err = st.AliasFacts(ctx, c.ID)
		case "org":
			found, err = st.OrgKinds(ctx, c.ID)
		}
	} else if q, has := legacyFacts(entity); has {
		var present bool
		if err := db.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, identity.LegacySchema+".catalog_external_ref").Scan(&present); err != nil || !present {
			return []string{}, err
		}
		found, err = legacyLines(ctx, db, q, c.ID)
	}
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(f string) bool { return f == "" }), nil
}

func legacyFacts(entity string) (string, bool) {
	s := identity.LegacySchema
	refs := func(entityType int) string {
		return fmt.Sprintf(` UNION ALL SELECT s.key || ':' || e.external_id FROM %[1]s.catalog_external_ref e JOIN %[1]s.catalog_source s ON s.id = e.source_id
			WHERE e.entity_type = %[2]d AND e.entity_id = $1 LIMIT 30`, s, entityType)
	}
	switch entity {
	case "work":
		return fmt.Sprintf(`SELECT 'title ' || title FROM %[1]s.catalog_work_title WHERE work_id = $1 AND mt_model IS NULL`, s) + refs(5), true
	case "person_alias":
		return fmt.Sprintf(`SELECT x FROM (SELECT COALESCE(r.key, '?') || ' of ' || w.display_name || ' (' || m.key || ')' AS x FROM %[1]s.catalog_credit c JOIN %[1]s.catalog_work w ON w.id = c.work_id
			JOIN %[1]s.catalog_medium m ON m.id = w.medium_id LEFT JOIN %[1]s.catalog_role r ON r.id = c.role_id WHERE c.credit_name_id = $1 ORDER BY w.id LIMIT 15) t`, s) + refs(1), true
	case "org":
		return fmt.Sprintf(`SELECT x FROM (SELECT 'name ' || name AS x FROM %[1]s.catalog_label_alias WHERE label_id = $1 LIMIT 10) t`, s) + refs(3), true
	}
	return "", false
}

func legacyLines(ctx context.Context, db store.DBTX, query string, id int64) ([]string, error) {
	rows, err := db.Query(ctx, query, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var s *string
		err := row.Scan(&s)
		return store.Text(s), err
	})
}

// Verdict is one line a review agent writes back.
type Verdict struct {
	TodoID  int    `json:"todo_id"`
	Verdict string `json:"verdict"`
	Decision
}

// Settle applies one verdict as a review agent.
func Settle(ctx context.Context, db *pgxpool.Pool, by string, v Verdict) error {
	r := Reviewer{Key: by}
	switch v.Verdict {
	case "accept":
		_, err := Accept(ctx, db, v.TodoID, r, v.Decision)
		return err
	case "reject":
		return Reject(ctx, db, v.TodoID, r, v.Note)
	case "unsure":
		return Unsure(ctx, db, v.TodoID, r, v.Note)
	}
	return Invalid("verdict " + v.Verdict + " is not accept, reject or unsure")
}
