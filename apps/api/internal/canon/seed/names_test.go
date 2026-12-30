package seed

import (
	"context"
	"fmt"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/commit"
)

func TestRenameKeepsTheAliasAndRefusesASecondOfOneName(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	n := canontest.ISBN()
	from, to := "ぽんかん"+n+"（８）", "ぽんかん"+n+"⑧"
	res, err := commit.New(client).Apply(ctx, commit.Changeset{Actor: commit.Actor{Kind: commit.ActorSystem, Key: "t"}, Changes: []commit.Change{
		{Ref: "p", Entity: "person"},
		{Ref: "a", Entity: "person_alias", Values: map[string]commit.Value{"person_id": raw("ref:p"), "name": raw(from)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Rename(ctx, client, from, to, "user:1", "the name as the artist writes it"); err != nil || got != 1 {
		t.Fatalf("renamed %d: %v", got, err)
	}
	if n := canontest.Count(t, client, `person_alias WHERE id = $1 AND name = $2`, res.IDs["a"], to); n != 1 {
		t.Error("the alias keeps its id and takes the new name")
	}
	if got, err := Rename(ctx, client, from, to, "user:1", "again"); err != nil || got != 0 {
		t.Errorf("run again it renamed %d: %v", got, err)
	}
	if _, err := commit.New(client).Apply(ctx, commit.Changeset{Actor: commit.Actor{Kind: commit.ActorSystem, Key: "t"}, Changes: []commit.Change{
		{Entity: "person_alias", Values: map[string]commit.Value{"person_id": raw(res.IDs["p"]), "name": raw(from)}, Distinct: []string{fmt.Sprintf("canon:%d", res.IDs["a"])}},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Rename(ctx, client, from, to, "user:1", "twice"); err == nil {
		t.Error("one person got one name twice")
	}
}
