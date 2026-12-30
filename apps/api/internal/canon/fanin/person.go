package fanin

import (
	"context"

	"api/internal/canon/commit"
	"api/internal/canon/identity"
	"api/internal/canon/store"
)

// CiteAlias makes a new name an alias canon has, and the person under it that
// alias's. Citing the alias alone left a book's second spelling of the author
// (「和ケ原聡司」 beside 「和ヶ原 聡司」) to a new person nothing credits.
func CiteAlias(ctx context.Context, db store.DBTX, cs commit.Changeset, ref string, alias int64) (commit.Changeset, error) {
	person := ""
	for _, ch := range cs.Changes {
		if ch.Ref == ref {
			person = refTo(ch.Values["person_id"])
		}
	}
	cs = cs.Citing(ref, alias)
	if person == "" {
		return cs, nil
	}
	a, err := store.New(db).PersonAliasByID(ctx, alias)
	if err != nil {
		return cs, err
	}
	return citePerson(ctx, db, cs, person, a.PersonID)
}

// citePerson makes a new person one canon has: a name they already go by is
// that alias, any other becomes a further alias of theirs.
func citePerson(ctx context.Context, db store.DBTX, cs commit.Changeset, ref string, person int64) (commit.Changeset, error) {
	known, err := store.New(db).AliasesOfPersons(ctx, []int64{person})
	if err != nil {
		return cs, err
	}
	for _, ch := range cs.Changes {
		if ch.Entity != "person_alias" || ch.ID != 0 || refTo(ch.Values["person_id"]) != ref {
			continue
		}
		for _, a := range known {
			if identity.NameKey(a.Name) != identity.NameKey(str(ch.Values["name"])) {
				continue
			}
			cs = cs.Citing(ch.Ref, a.ID)
			if ch.Authority != "" {
				cs.Changes = append(cs.Changes, commit.Change{Entity: "person_alias", ID: a.ID, Authority: ch.Authority})
			}
			break
		}
	}
	return cs.Citing(ref, person), nil
}
