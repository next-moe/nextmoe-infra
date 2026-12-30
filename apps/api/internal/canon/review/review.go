// Package review settles todos (plan 07 §4, D29). Accepting a verified row
// commits it as the program's own write with the reviewer on it; nothing is
// re-read from the pool. A reviewer may answer identity questions and leave
// parts out, but never supplies a value: one without evidence would not be one.
package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"api/internal/canon/commit"
	"api/internal/canon/fanin"
	"api/internal/canon/identity"
	"api/internal/canon/registry"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Reviewer is who decides: a person ("user:<id>") or a review agent
// ("review:<name>").
type Reviewer struct {
	Key   string
	Human bool
}

// Answer settles one question: the entity is an existing canon one, is a
// legacy one whose id the new entity takes over, or is none of the candidates.
type Answer struct {
	Use   int64 `json:"use,omitempty"`
	Adopt int64 `json:"adopt,omitempty"`
	New   bool  `json:"new,omitempty"`
}

type Decision struct {
	Answers map[string]Answer `json:"answers,omitempty"`
	Omit    []string          `json:"omit,omitempty"`
	Note    string            `json:"note,omitempty"`
	// Evidence is what the reviewer found outside the todo; it is kept with
	// the resolution, and no value is ever read off it.
	Evidence []Found `json:"evidence,omitempty"`
}

type Found struct {
	URL   string `json:"url"`
	Quote string `json:"quote"`
}

var (
	ErrSettled = errors.New("the todo is already settled")
	// ErrPersonOnly: a value a person wrote is only a person's to replace.
	ErrPersonOnly = errors.New("only a person may settle this todo")
)

// Invalid is a decision that does not answer what the todo asks.
type Invalid string

func (e Invalid) Error() string { return string(e) }

func Accept(ctx context.Context, db *pgxpool.Pool, id int, by Reviewer, d Decision) (map[string]int64, error) {
	t, err := open(ctx, db, id, by)
	if err != nil {
		return nil, err
	}
	cs, questions, err := stored(t)
	if err != nil {
		return nil, err
	}
	if len(cs.Changes) == 0 {
		return nil, Invalid("the todo carries no verified change")
	}
	before := cs
	if cs, err = fanin.CiteByAuthority(ctx, db, cs); err != nil {
		return nil, err
	}
	if cs, err = resolve(ctx, db, cs, questions, by, d); err != nil {
		return nil, err
	}
	cs.Actor.Reviewer = by.Key
	if t.Kind == registry.TodoAgentOnHuman {
		// Taking the agent's value over a person's is that person's own edit.
		cs.Actor = commit.Actor{Kind: commit.ActorHuman, Key: by.Key}
	}
	cs.Note = strings.TrimSpace(cs.Note + "; todo " + fmt.Sprint(t.ID) + " accepted: " + d.Note)
	res, err := apply(ctx, db, &cs)
	var refused commit.Refused
	if errors.As(err, &refused) && refused.Has("IDENTITY_UNSURE") {
		return nil, ask(ctx, db, t, cs, questions, refused)
	}
	if err != nil {
		return nil, err
	}
	if res.IDs, err = learnPersons(ctx, db, before, res.IDs); err != nil {
		return nil, err
	}
	return res.IDs, settle(ctx, db, t.ID, "done", by.Key,
		map[string]any{"result": "written", "ids": res.IDs, "batch": res.Batch, "note": d.Note, "omitted": d.Omit, "evidence": d.Evidence})
}

func settle(ctx context.Context, db *pgxpool.Pool, id int, state, by string, resolution map[string]any) error {
	b, err := json.Marshal(resolution)
	if err != nil {
		return err
	}
	return store.New(db).SettleTodo(ctx, store.SettleTodoParams{ID: id, State: state, ResolvedBy: &by, Resolution: b, UpdatedAt: time.Now()})
}

func stored(t store.Todo) (cs commit.Changeset, questions []fanin.Question, err error) {
	if cs, err = read[commit.Changeset](t.Changeset); err != nil {
		return cs, nil, err
	}
	questions, err = read[[]fanin.Question](t.Questions)
	return cs, questions, err
}

func read[T any](column json.RawMessage) (v T, err error) {
	b, err := store.Loose(column)
	if err != nil {
		return v, err
	}
	return store.Decode[T](b)
}

// apply commits, joining a work an earlier todo made when the ladder proves
// it is this one, so that a queue of one series' volumes settles in any order.
func apply(ctx context.Context, db *pgxpool.Pool, cs *commit.Changeset) (commit.Result, error) {
	for {
		res, err := commit.New(db).Apply(ctx, *cs)
		var refused commit.Refused
		if !errors.As(err, &refused) || !refused.Has("IDENTITY_UNSURE") {
			return res, err
		}
		joined := false
		for _, r := range refused {
			if r.Code != "IDENTITY_UNSURE" || r.Change >= len(cs.Changes) {
				continue
			}
			q := fanin.QuestionOf(cs.Changes[r.Change])
			q.Candidates = r.Candidates
			work, serr := fanin.SameWork(ctx, db, *cs, q)
			if serr != nil {
				return res, serr
			}
			if work == 0 {
				continue
			}
			if *cs, serr = fanin.JoinWork(ctx, db, *cs, q.Ref, work); serr != nil {
				return res, serr
			}
			joined = true
			break
		}
		if !joined {
			return res, err
		}
	}
}

// ask adds what turned up since the todo was filed to its questions: a todo
// accepted before this one may have made the very entity this one creates.
func ask(ctx context.Context, db *pgxpool.Pool, t store.Todo, cs commit.Changeset, questions []fanin.Question, refused commit.Refused) error {
	for _, r := range refused {
		if r.Code != "IDENTITY_UNSURE" || r.Change >= len(cs.Changes) {
			continue
		}
		ch := cs.Changes[r.Change]
		q := fanin.QuestionOf(ch)
		if i := slices.IndexFunc(questions, func(x fanin.Question) bool { return x.Ref == q.Ref }); i >= 0 {
			questions[i].Candidates = append(questions[i].Candidates, r.Candidates...)
		} else {
			q.Candidates = r.Candidates
			questions = append(questions, q)
		}
	}
	b, err := store.Loose(questions)
	if err != nil {
		return err
	}
	if err := store.New(db).AskAgain(ctx, store.AskAgainParams{ID: t.ID, Kind: registry.TodoIdentity, Questions: b,
		Detail: "IDENTITY_UNSURE " + refused.Error(), UpdatedAt: time.Now()}); err != nil {
		return err
	}
	return Invalid("something of this name was made since: " + refused.Error())
}

func numOf(v commit.Value) int64 {
	var n int64
	_ = json.Unmarshal(v.Raw, &n)
	return n
}

func refOf(v commit.Value) string {
	var s string
	if json.Unmarshal(v.Raw, &s) != nil {
		return ""
	}
	ref, _ := strings.CutPrefix(s, "ref:")
	if ref == s {
		return ""
	}
	return ref
}

func Reject(ctx context.Context, db *pgxpool.Pool, id int, by Reviewer, note string) error {
	t, err := open(ctx, db, id, by)
	if err != nil {
		return err
	}
	if strings.TrimSpace(note) == "" {
		return Invalid("a rejection says why")
	}
	return settle(ctx, db, t.ID, "rejected", by.Key, map[string]any{"result": "refused", "code": "REJECTED_IN_REVIEW", "detail": note})
}

// Unsure leaves the todo open for someone else, with what this reviewer found.
func Unsure(ctx context.Context, db *pgxpool.Pool, id int, by Reviewer, note string) error {
	t, err := open(ctx, db, id, by)
	if err != nil {
		return err
	}
	notes, err := store.Decode[[]map[string]any](t.Notes)
	if err != nil {
		return err
	}
	b, err := json.Marshal(append(notes, map[string]any{"by": by.Key, "note": note, "at": time.Now().UTC().Format(time.RFC3339)}))
	if err != nil {
		return err
	}
	return store.New(db).SetTodoNotes(ctx, b, time.Now(), t.ID)
}

func open(ctx context.Context, db *pgxpool.Pool, id int, by Reviewer) (store.Todo, error) {
	t, err := store.New(db).TodoByID(ctx, id)
	if err != nil {
		return t, fmt.Errorf("todo %d: %w", id, err)
	}
	if t.State != "open" {
		return t, ErrSettled
	}
	if t.Kind == registry.TodoAgentOnHuman && !by.Human {
		return t, ErrPersonOnly
	}
	return t, nil
}

// resolve rewrites the changeset by the answers.
func resolve(ctx context.Context, db *pgxpool.Pool, cs commit.Changeset, questions []fanin.Question, by Reviewer, d Decision) (commit.Changeset, error) {
	if len(d.Omit) > 0 {
		var unknown []string
		if cs, unknown = cs.Omitting(d.Omit...); len(unknown) > 0 {
			return cs, Invalid("omit names " + strings.Join(unknown, ", ") + ", which the changeset does not have")
		}
		if len(cs.Changes) == 0 {
			return cs, Invalid("nothing is left to write")
		}
	}
	asked := map[string]bool{}
	for _, q := range questions {
		asked[q.Ref] = true
		i := slices.IndexFunc(cs.Changes, func(ch commit.Change) bool { return ch.Ref == q.Ref })
		if i < 0 && q.Entity == "work" && q.Cites != 0 {
			return cs, Invalid("the name left out is all that ties the volume to the work: confirm it, or reject the todo")
		}
		if i < 0 {
			continue
		}
		a, ok := d.Answers[q.Ref]
		if !ok {
			work, err := fanin.SameWork(ctx, db, cs, q)
			if err != nil {
				return cs, err
			}
			if work == 0 {
				left, err := identity.NotOf(ctx, db, slices.Clone(q.Candidates), numOf(cs.Changes[i].Values["person_id"]))
				if err != nil {
					return cs, err
				}
				if q.Entity == "person_alias" && len(left) == 0 {
					continue
				}
				return cs, Invalid("question " + q.Ref + " is not answered")
			}
			a = Answer{Use: work}
		}
		var err error
		switch {
		case q.Cites != 0:
			cs, err = settleCited(cs, i, q, a)
		case a.Use != 0:
			before := cs
			if cs, err = cite(ctx, db, cs, q, a.Use); err != nil {
				return cs, err
			}
			cs = usePerson(before, cs, q, a.Use)
		case a.Adopt != 0:
			// Taken over by a todo accepted before this one: the same entity,
			// now canon's, under the same id.
			if taken, terr := inCanon(ctx, db, q.Entity, a.Adopt); terr != nil {
				return cs, terr
			} else if taken {
				before := cs
				if cs, err = cite(ctx, db, cs, q, a.Adopt); err != nil {
					return cs, err
				}
				cs = usePerson(before, cs, q, a.Adopt)
				break
			}
			err = adopt(ctx, db, &cs, q, a.Adopt, by)
		case a.New:
			if q.Entity == "org" && !by.Human {
				return cs, Invalid("a new organization is a person's call")
			}
			for _, c := range q.Candidates {
				cs.Changes[i].Distinct = append(slices.Clone(cs.Changes[i].Distinct), c.Token())
			}
		default:
			err = Invalid("the answer to " + q.Ref + " is neither use, adopt nor new")
		}
		if err != nil {
			return cs, err
		}
	}
	for ref := range d.Answers {
		if !asked[ref] {
			return cs, Invalid("answers name " + ref + ", which nothing asks about")
		}
	}
	return cs, nil
}

func cite(ctx context.Context, db *pgxpool.Pool, cs commit.Changeset, q fanin.Question, id int64) (commit.Changeset, error) {
	switch q.Entity {
	case "work":
		return fanin.JoinWork(ctx, db, cs, q.Ref, id)
	case "person_alias":
		if ok, err := store.New(db).PersonAliasExists(ctx, id); err != nil {
			return cs, err
		} else if !ok {
			return cs, Invalid(fmt.Sprintf("person alias %d does not exist", id))
		}
		return fanin.CiteAlias(ctx, db, cs, q.Ref, id)
	}
	return cs.Citing(q.Ref, id), nil
}

func settleCited(cs commit.Changeset, i int, q fanin.Question, a Answer) (commit.Changeset, error) {
	if a.Use == 0 {
		return cs, Invalid("a cited name is confirmed with use, or left out with omit")
	}
	if q.Entity == "work" {
		if a.Use != q.Cites {
			return cs, Invalid(fmt.Sprintf("the volume was read as work %d's; reject it if it is another's", q.Cites))
		}
		return cs, nil
	}
	ch := cs.Changes[i]
	values := maps.Clone(ch.Values)
	v := values["alias_id"]
	v.Raw = json.RawMessage(fmt.Sprint(a.Use))
	values["alias_id"] = v
	ch.Values = values
	cs.Changes = slices.Clone(cs.Changes)
	cs.Changes[i] = ch
	return cs, nil
}

// usePerson records the authority the name was printed under on the alias it
// turned out to be.
func usePerson(before, cs commit.Changeset, q fanin.Question, alias int64) commit.Changeset {
	if q.Entity != "person_alias" {
		return cs
	}
	for _, ch := range before.Changes {
		if ch.Ref == q.Ref && ch.Authority != "" {
			cs.Changes = append(slices.Clone(cs.Changes), commit.Change{Entity: "person_alias", ID: alias, Authority: ch.Authority})
		}
	}
	return cs
}

// learnPersons adds the person behind every alias that was cited instead of
// created, so the pool learns both.
func learnPersons(ctx context.Context, db *pgxpool.Pool, before commit.Changeset, known map[string]int64) (map[string]int64, error) {
	out := maps.Clone(known)
	for _, ch := range before.Changes {
		alias, ok := known[ch.Ref]
		if !ok || ch.Entity != "person_alias" {
			continue
		}
		person := refOf(ch.Values["person_id"])
		if person == "" {
			continue
		}
		a, err := store.New(db).PersonAliasByID(ctx, alias)
		if err != nil {
			return known, err
		}
		out[person] = a.PersonID
	}
	return out, nil
}

// adopt takes over a legacy id. A legacy credit name keeps its person too:
// under the id canon already has, or taken over with it (D19, D30).
func adopt(ctx context.Context, db *pgxpool.Pool, cs *commit.Changeset, q fanin.Question, id int64, by Reviewer) error {
	if !slices.ContainsFunc(q.Candidates, func(c identity.Candidate) bool { return c.Origin == identity.OriginLegacy && c.ID == id }) && !by.Human {
		return Invalid(fmt.Sprintf("legacy %d is not a candidate of %s", id, q.Ref))
	}
	cs.Changes = slices.Clone(cs.Changes)
	personRef := ""
	for i, ch := range cs.Changes {
		if ch.Ref != q.Ref {
			continue
		}
		cs.Changes[i].AdoptID = id
		for _, c := range q.Candidates {
			if c.ID != id || c.Origin != identity.OriginLegacy {
				cs.Changes[i].Distinct = append(slices.Clone(cs.Changes[i].Distinct), c.Token())
			}
		}
		var p string
		if json.Unmarshal(ch.Values["person_id"].Raw, &p) == nil {
			personRef = strings.TrimPrefix(p, "ref:")
		}
	}
	if q.Entity != "person_alias" || personRef == "" {
		return nil
	}
	var err error
	*cs, err = AdoptPerson(ctx, db, *cs, personRef, id)
	return err
}

// AdoptPerson gives the person of a legacy credit name taken over by a new
// alias the legacy person's id: cited when canon has it, else taken over too
// (D19). A credit name that stands alone gets a person of its own.
func AdoptPerson(ctx context.Context, db store.DBTX, cs commit.Changeset, personRef string, creditName int64) (commit.Changeset, error) {
	person, err := identity.LegacyPerson(ctx, db, creditName)
	if err != nil || person == 0 {
		return cs, err
	}
	if ok, err := store.New(db).PersonExists(ctx, person); err != nil {
		return cs, err
	} else if ok {
		return cs.Citing(personRef, person), nil
	}
	cs.Changes = slices.Clone(cs.Changes)
	for i, ch := range cs.Changes {
		if ch.Ref == personRef {
			cs.Changes[i].AdoptID = person
		}
	}
	return cs, nil
}

func inCanon(ctx context.Context, db *pgxpool.Pool, entity string, id int64) (bool, error) {
	switch st := store.New(db); entity {
	case "work":
		return st.WorkExists(ctx, id)
	case "person_alias":
		return st.PersonAliasExists(ctx, id)
	case "org":
		return st.OrgExists(ctx, id)
	}
	return false, nil
}
