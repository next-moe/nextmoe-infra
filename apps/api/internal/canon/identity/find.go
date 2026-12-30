package identity

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
)

const (
	OriginCanon  = "canon"
	OriginLegacy = "legacy"
)

// Candidate is an existing entity a new one might be. A legacy candidate is
// not in canon yet; a new entity judged to be it takes over its id (D30).
type Candidate struct {
	Origin string `json:"origin"`
	ID     int64  `json:"id"`
	Label  string `json:"label"`
}

func (c Candidate) Token() string { return fmt.Sprintf("%s:%d", c.Origin, c.ID) }

// Querier is what a pool and a transaction share.
type Querier = store.DBTX

// Keys is what one name of an entity is found by; nil for an entity that has none.
func Keys(entity, text string) (kind string, keys []string) {
	switch entity {
	case "work":
		return KindTitle, TitleKeys(text)
	case "person_alias":
		return KindName, NameKeys(text)
	case "org":
		if k := NameKey(text); k != "" {
			return KindName, []string{k}
		}
	}
	return KindName, nil
}

// Find lists what entity named text might already be, canon first, leaving
// out self. Identity is judged within one medium (06 §7), which only works have.
func Find(ctx context.Context, q Querier, entity, medium, text string, self int64) ([]Candidate, error) {
	_, keys := Keys(entity, text)
	if len(keys) == 0 {
		return nil, nil
	}
	ids, err := store.New(q).IdentityOwners(ctx, store.IdentityOwnersParams{Entity: entity, Keys: keys, Medium: mediumOf(entity, medium), Self: self})
	if err != nil {
		return nil, err
	}
	var out []Candidate
	for _, id := range ids {
		label, err := canonLabel(ctx, q, entity, id)
		if err != nil {
			return nil, err
		}
		out = append(out, Candidate{OriginCanon, id, label})
	}
	legacy, err := findLegacy(ctx, q, entity, medium, keys)
	if err != nil {
		return nil, err
	}
	for _, c := range legacy {
		if c.ID != self && !slices.Contains(ids, c.ID) {
			out = append(out, c)
		}
	}
	return out, nil
}

// NotOf leaves out the names person already has: a further spelling of a
// person's own name asks nothing.
func NotOf(ctx context.Context, q Querier, found []Candidate, person int64) ([]Candidate, error) {
	if person == 0 || len(found) == 0 {
		return found, nil
	}
	ids := make([]int64, len(found))
	for i, c := range found {
		ids[i] = c.ID
	}
	owned, err := store.New(q).PersonsOfAliases(ctx, ids)
	if err != nil {
		return nil, err
	}
	own := map[int64]bool{}
	for _, a := range owned {
		own[a.ID] = a.PersonID == person
	}
	return slices.DeleteFunc(found, func(c Candidate) bool { return c.Origin == OriginCanon && own[c.ID] }), nil
}

// ByAuthority finds the alias a registry authority (an NDL authority number)
// was recorded for; 0 when none was.
func ByAuthority(ctx context.Context, q Querier, authority string) (int64, error) {
	id, err := store.New(q).AliasByAuthority(ctx, authority)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// Lock serializes judgements on the same keys (06 §6 I4): two commits that
// each saw no candidate must not both create one.
func Lock(ctx context.Context, q Querier, entity, medium string, keys []string) error {
	sorted := slices.Clone(keys)
	slices.Sort(sorted)
	for _, k := range sorted {
		if err := store.New(q).LockIdentityKey(ctx, entity+"|"+mediumOf(entity, medium)+"|"+k); err != nil {
			return err
		}
	}
	return nil
}

// Rekey rebuilds an entity's title or name keys from its rows; authority keys
// are evidence, not derived, and stay.
func Rekey(ctx context.Context, q Querier, entity string, id int64) error {
	if entity != "work" && entity != "person_alias" && entity != "org" {
		return nil
	}
	if err := store.New(q).DropNameKeys(ctx, entity, id); err != nil {
		return err
	}
	names, err := namesOf(ctx, store.New(q), entity, id)
	if err != nil {
		return err
	}
	for _, n := range names {
		kind, keys := Keys(entity, n.Text)
		for _, k := range keys {
			if err := addKey(ctx, q, entity, id, kind, k, n.Medium); err != nil {
				return err
			}
		}
	}
	return nil
}

func namesOf(ctx context.Context, q *store.Queries, entity string, id int64) ([]store.WorkNamesRow, error) {
	var texts []string
	var err error
	switch entity {
	case "work":
		return q.WorkNames(ctx, id)
	case "person_alias":
		texts, err = q.AliasNames(ctx, id)
	case "org":
		texts, err = q.OrgNameTexts(ctx, id)
	}
	out := make([]store.WorkNamesRow, len(texts))
	for i, t := range texts {
		out[i].Text = t
	}
	return out, err
}

func AddAuthority(ctx context.Context, q Querier, entity string, id int64, authority string) error {
	return addKey(ctx, q, entity, id, KindAuthority, authority, "")
}

// Forget drops every key of an entity that no longer exists.
func Forget(ctx context.Context, q Querier, entity string, id int64) error {
	return store.New(q).DropIdentityKeys(ctx, entity, id)
}

func addKey(ctx context.Context, q Querier, entity string, id int64, kind, key, medium string) error {
	return store.New(q).AddIdentityKey(ctx, store.AddIdentityKeyParams{Entity: entity, EntityID: id, Kind: kind, Key: key, Medium: medium})
}

func canonLabel(ctx context.Context, q Querier, entity string, id int64) (string, error) {
	switch entity {
	case "work":
		return store.New(q).WorkLabel(ctx, id)
	case "org":
		return store.New(q).OrgLabel(ctx, id)
	}
	names, err := store.New(q).AliasNames(ctx, id)
	return strings.Join(names, ""), err
}

func mediumOf(entity, medium string) string {
	if entity == "work" {
		return medium
	}
	return ""
}
