package fanin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"api/internal/canon/commit"
	"api/internal/canon/identity"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
)

// JoinWork makes a changeset that would create a work add to an existing one:
// its volumes and editions go there, a credit the work has already is dropped,
// and a name the work credits is that same person (R7.5), so only people the
// work does not know yet come along.
func JoinWork(ctx context.Context, db store.DBTX, cs commit.Changeset, ref string, work int64) (commit.Changeset, error) {
	known, err := store.New(db).CreditedNames(ctx, work)
	if err != nil {
		return cs, err
	}
	var duplicate []string
	cite := map[string]int64{}
	for _, ch := range cs.Changes {
		if ch.Entity != "credit" || refTo(ch.Values["work_id"]) != ref {
			continue
		}
		alias := refTo(ch.Values["alias_id"])
		name, err := creditedName(ctx, db, cs, ch)
		if err != nil {
			return cs, err
		}
		for _, k := range known {
			if identity.NameKey(k.Name) != identity.NameKey(name) {
				continue
			}
			if alias != "" {
				cite[alias] = k.ID
			}
			if k.Role == str(ch.Values["role"]) {
				duplicate = append(duplicate, ch.Ref)
				break
			}
		}
	}
	for alias, id := range cite {
		if cs, err = CiteAlias(ctx, db, cs, alias, id); err != nil {
			return cs, err
		}
	}
	if len(duplicate) > 0 {
		cs, _ = cs.Omitting(duplicate...)
	}
	return cs.Citing(ref, work), nil
}

func creditedName(ctx context.Context, db store.DBTX, cs commit.Changeset, credit commit.Change) (string, error) {
	if ref := refTo(credit.Values["alias_id"]); ref != "" {
		for _, ch := range cs.Changes {
			if ch.Ref == ref {
				return str(ch.Values["name"]), nil
			}
		}
		return "", nil
	}
	a, err := store.New(db).PersonAliasByID(ctx, num(credit.Values["alias_id"]))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return a.Name, err
}

// SameWork applies the ladder's fourth rung (06 §4): the one canon work of
// exactly this title, crediting the same author and published under the same
// label, is this work. A title that only resembles another, a legacy
// candidate, or two candidates stay a question.
func SameWork(ctx context.Context, db store.DBTX, cs commit.Changeset, q Question) (int64, error) {
	if q.Entity != "work" || len(q.Candidates) != 1 || q.Candidates[0].Origin != identity.OriginCanon {
		return 0, nil
	}
	work := q.Candidates[0].ID
	titles, err := store.New(db).WorkTitleTexts(ctx, work)
	if err != nil || !slices.ContainsFunc(titles, func(t string) bool { return identity.SameTitle(t, q.Name) }) {
		return 0, err
	}
	known, err := store.New(db).CreditedNames(ctx, work)
	if err != nil {
		return 0, err
	}
	author := false
	for _, ch := range cs.Changes {
		if ch.Entity != "credit" || str(ch.Values["role"]) != "author" {
			continue
		}
		name, err := creditedName(ctx, db, cs, ch)
		if err != nil {
			return 0, err
		}
		for _, k := range known {
			author = author || k.Role == "author" && name != "" && identity.NameKey(k.Name) == identity.NameKey(name)
		}
	}
	if !author {
		return 0, nil
	}
	labels, err := store.New(db).LabelsOfWork(ctx, work)
	if err != nil {
		return 0, err
	}
	for _, ch := range cs.Changes {
		if ch.Entity == "book_release" && !slices.Contains(labels, num(ch.Values["label_id"])) {
			return 0, nil
		}
	}
	return work, nil
}

func refTo(v commit.Value) string {
	var s string
	if json.Unmarshal(v.Raw, &s) != nil {
		return ""
	}
	if r, ok := strings.CutPrefix(s, "ref:"); ok {
		return r
	}
	return ""
}

func num(v commit.Value) int64 {
	n, _ := strconv.ParseInt(string(v.Raw), 10, 64)
	return n
}
