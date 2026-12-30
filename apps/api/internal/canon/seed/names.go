package seed

import (
	"context"
	"fmt"

	"api/internal/canon/commit"
	"api/internal/canon/identity"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Rename gives every alias spelled from the spelling to, on a person's word:
// a store without 「⑧」 prints 「ぽんかん（８）」, and which spelling an alias got
// depends on the book accepted first. The aliases keep their ids: a legacy name
// spelled to is not taken over, but another person canon has by it still stops
// the rename.
func Rename(ctx context.Context, pool *pgxpool.Pool, from, to, by, note string) (int, error) {
	st := store.New(pool)
	aliases, err := st.AliasesNamed(ctx, from)
	if err != nil {
		return 0, err
	}
	found, err := identity.Find(ctx, pool, "person_alias", "", to, 0)
	if err != nil {
		return 0, err
	}
	var legacy []string
	for _, c := range found {
		if c.Origin == identity.OriginLegacy {
			legacy = append(legacy, c.Token())
		}
	}
	for i, a := range aliases {
		others, err := st.AliasesOfPersons(ctx, []int64{a.PersonID})
		if err != nil {
			return i, err
		}
		for _, o := range others {
			if o.Name == to {
				return i, fmt.Errorf("person %d already goes by %s as alias %d", a.PersonID, to, o.ID)
			}
		}
		if _, err := commit.New(pool).Apply(ctx, commit.Changeset{Actor: commit.Actor{Kind: commit.ActorHuman, Key: by}, Note: note,
			Changes: []commit.Change{{Entity: "person_alias", ID: a.ID, Values: map[string]commit.Value{"name": raw(to)}, Distinct: legacy}}}); err != nil {
			return i, fmt.Errorf("alias %d: %w", a.ID, err)
		}
	}
	return len(aliases), nil
}
