package commit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"api/internal/canon/canontest"
	"api/internal/canon/registry"
	"api/internal/canon/store"
)

var person = Actor{Kind: ActorHuman, Key: "user:1"}

func TestUndoOfAnEditRestoresAndLocks(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	s := New(client)
	made, err := s.Apply(ctx, book(isbn()))
	if err != nil {
		t.Fatal(err)
	}
	w := made.IDs["w"]
	set := func(a Actor, status string) (Result, error) {
		return s.Apply(ctx, Changeset{Actor: a, Changes: []Change{{Entity: "work", ID: w, Values: map[string]Value{"status": official(status)}}}})
	}
	first, err := set(agent, "complete")
	if err != nil {
		t.Fatal(err)
	}
	second, err := set(agent, "hiatus")
	if err != nil {
		t.Fatal(err)
	}
	var c Conflicts
	if err := s.Undo(ctx, first.Batch, person, "wrong"); !errors.As(err, &c) || !strings.Contains(err.Error(), "written again") {
		t.Errorf("undoing under a later edit: %v", err)
	}
	if err := s.Undo(ctx, second.Batch, person, "wrong"); err != nil {
		t.Fatal(err)
	}
	got, _ := store.New(client).WorkByID(ctx, w)
	if got.Status != "complete" || canontest.State(t, got.FieldState, "status")["by"] != "human" {
		t.Errorf("after the undo: %s %v", got.Status, canontest.State(t, got.FieldState, "status"))
	}
	if _, err := set(agent, "hiatus"); refusal(t, err).Code != "HUMAN_LOCKED" {
		t.Errorf("an agent may not write back what a person undid: %v", err)
	}
	if err := s.Undo(ctx, second.Batch, person, "again"); !errors.Is(err, ErrNothingToUndo) {
		t.Errorf("undoing twice: %v", err)
	}
	if err := s.Undo(ctx, first.Batch, Actor{Kind: ActorSystem, Key: "op"}, "rollback"); err != nil {
		t.Fatalf("with the later edit undone, the earlier one is free: %v", err)
	}
	if got, _ = store.New(client).WorkByID(ctx, w); got.Status != "ongoing" {
		t.Errorf("after both undos: %s", got.Status)
	}
}

func TestUndoOfACreateRemovesTheRowsAndTheirKeys(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	s := New(client)
	cs := book(isbn())
	cs.Key = "test:" + isbn()
	made, err := s.Apply(ctx, cs)
	if err != nil {
		t.Fatal(err)
	}
	w := made.IDs["w"]
	if err := s.Undo(ctx, made.Batch, person, "not a light novel"); err != nil {
		t.Fatal(err)
	}
	if n := canontest.Count(t, client, `work WHERE id = $1`, w); n != 0 {
		t.Error("the work is still there")
	}
	if n := canontest.Count(t, client, `identity_key WHERE entity_id = $1 AND entity = $2`, w, "work"); n != 0 {
		t.Errorf("%d identity keys of a removed work", n)
	}
	removed := canontest.Only[store.Revision](t, client, `SELECT * FROM canon.revision WHERE entity = $1 AND entity_id = $2 AND action = $3`, "work", w, "remove")
	if canontest.JSON[map[string]any](t, removed.Changes)["row"] == nil {
		t.Errorf("the removal keeps the row: %+v", removed)
	}
	if _, ok, _ := s.Prior(ctx, cs.Key); ok {
		t.Error("the commit key would answer a replay with removed ids")
	}
	if _, err := s.Apply(ctx, cs); err != nil {
		t.Errorf("the same changeset may come back: %v", err)
	}
}

func TestUndoOfACreateRefusesWhatOthersBuiltOn(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	s := New(client)
	made, err := s.Apply(ctx, book(isbn()))
	if err != nil {
		t.Fatal(err)
	}
	w := made.IDs["w"]
	if _, err := s.Apply(ctx, Changeset{Actor: agent, Changes: []Change{{Entity: "work_part", Values: map[string]Value{"work_id": official(w), "kind": official("volume"), "ordinal": official(29)}}}}); err != nil {
		t.Fatal(err)
	}
	var c Conflicts
	if err := s.Undo(ctx, made.Batch, person, "x"); !errors.As(err, &c) {
		t.Errorf("a later volume points at the work: %v", err)
	}
	if n := canontest.Count(t, client, `work WHERE id = $1`, w); n != 1 {
		t.Error("a refused undo removed something")
	}
}

func TestRollbackTakesBackAProgramsRunAndLocksNothing(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	s := New(client)
	program := Actor{Kind: ActorAgent, Key: "program:t-" + isbn()}
	since := time.Now()
	kept := book(isbn())
	kept.Actor = program
	base, err := s.Apply(ctx, kept)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(ctx, Changeset{Actor: person, Changes: []Change{{Entity: "work", ID: base.IDs["w"], Values: map[string]Value{"content_rating": {Raw: raw("r15")}}}}}); err != nil {
		t.Fatal(err)
	}
	var loose []int64
	for range 3 {
		cs := title(unique("の本"))
		cs.Actor = program
		res, err := s.Apply(ctx, cs)
		if err != nil {
			t.Fatal(err)
		}
		loose = append(loose, res.IDs["w"])
	}
	undone, conflicts, err := s.Rollback(ctx, program.Key, since, "ops", "bad run")
	if err != nil || len(undone) != 3 || len(conflicts) != 1 {
		t.Fatalf("rollback: %v %v %v", undone, conflicts, err)
	}
	if n := canontest.Count(t, client, `work WHERE id = ANY($1)`, loose); n != 0 {
		t.Errorf("%d works of the bad run are left", n)
	}
	if _, err := store.New(client).WorkByID(ctx, base.IDs["w"]); err != nil {
		t.Errorf("the work a person edited stays: %v", err)
	}
}

func TestAProgramPeopleKeepUndoingStops(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	s := New(client)
	key := "t-" + isbn()
	var batches []string
	for i := range 25 {
		cs := title(fmt.Sprintf("%s第%d話の題", unique(""), i))
		cs.Actor = Actor{Kind: ActorAgent, Key: "program:" + key}
		res, err := s.Apply(ctx, cs)
		if err != nil {
			t.Fatal(err)
		}
		batches = append(batches, res.Batch)
	}
	mode := func() string {
		p, err := store.New(client).ProgramStateByID(ctx, key)
		if err != nil {
			return ""
		}
		return p.Mode
	}
	if err := s.Undo(ctx, batches[0], person, "wrong"); err != nil {
		t.Fatal(err)
	}
	if m := mode(); m != "" {
		t.Errorf("one undo stopped it: %s", m)
	}
	if err := s.Undo(ctx, batches[1], person, "wrong"); err != nil {
		t.Fatal(err)
	}
	if m := mode(); m != registry.ModeStopped {
		t.Errorf("two of 25 is over 2%%: %q", m)
	}
}

func TestUndoingAPersonsEditLocksNothing(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	s := New(client)
	made, err := s.Apply(ctx, book(isbn()))
	if err != nil {
		t.Fatal(err)
	}
	w := made.IDs["w"]
	edit, err := s.Apply(ctx, Changeset{Actor: person, Changes: []Change{{Entity: "work", ID: w, Values: map[string]Value{"olang": {Raw: raw("ja")}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Undo(ctx, edit.Batch, person, "slip"); err != nil {
		t.Fatal(err)
	}
	got, _ := store.New(client).WorkByID(ctx, w)
	if _, locked := canontest.JSON[map[string]any](t, got.FieldState)["olang"]; store.Text(got.Olang) != "" || locked {
		t.Errorf("after the undo: %q %v", store.Text(got.Olang), canontest.State(t, got.FieldState, "olang"))
	}
	if _, err := s.Apply(ctx, Changeset{Actor: agent, Changes: []Change{{Entity: "work", ID: w, Values: map[string]Value{"olang": official("ja")}}}}); err != nil {
		t.Errorf("an agent may write it: %v", err)
	}
}
