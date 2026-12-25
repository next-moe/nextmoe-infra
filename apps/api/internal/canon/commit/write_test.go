package commit

import (
	"context"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/model"
)

func TestARowTheModelDoesNotAllowIsRefused(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	s := New(client)
	human := func(entity string, values map[string]Value) Changeset {
		return Changeset{Actor: person, Changes: []Change{{Entity: entity, Values: values}}}
	}
	_, err := s.Apply(ctx, human("work_part", map[string]Value{"kind": {Raw: raw("volume")}}))
	if r := refusal(t, err); r.Code != "VALUE_NOT_ENTAILED" || r.Detail != `ent: missing required field "WorkPart.work_id"` {
		t.Errorf("a part of no work: %+v", r)
	}
	_, err = s.Apply(ctx, human("work", map[string]Value{"medium": {Raw: raw("novel")}, "field_state": {Raw: raw("x")}}))
	if r := refusal(t, err); r.Code != "VALUE_NOT_ENTAILED" || r.Property != "field_state" {
		t.Errorf("a person's field_state: %+v", r)
	}

	for entity, name := range notEmpty {
		e, _ := model.ByName(entity)
		w := newWrite(e)
		if err := w.set(name, ""); err != nil {
			t.Fatal(err)
		}
		_, err := w.update(ctx, client, 1)
		if r := refusal(t, writeRefusal(err, 0)); r.Code != "VALUE_NOT_ENTAILED" {
			t.Errorf("an empty %s.%s: %+v", entity, name, r)
		}
		if err := w.clear(name); err == nil {
			t.Errorf("%s.%s may not be emptied", entity, name)
		}
	}
}
