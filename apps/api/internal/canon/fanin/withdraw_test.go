package fanin

import (
	"context"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/contract"
	enttodo "api/internal/canon/ent/todo"
	"api/internal/canon/registry"
)

func TestAWithdrawnLeadLeavesTheQueue(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeReview)
	ctx := context.Background()
	labelName := canontest.Title("文庫")
	label := labelOrg(t, client, labelName)
	pool := canontest.NewPool()
	name := fresh("withdraw")
	f := New(name, pool, client)
	run := func() {
		if _, err := f.RunOnce(ctx, 10); err != nil {
			t.Fatal(err)
		}
		pool.Take()
	}
	result := func(lead, outcome string) {
		pool.Rows = append(pool.Rows, contract.OutboxEntry{ID: int64(len(pool.Rows) + 1), Row: contract.OutboxRow{
			ContractVersion: contract.Version, Program: "ln-pilot", Kind: "lead_result",
			LeadResult: &contract.LeadResult{LeadID: lead, Outcome: outcome, Reason: "folded into series"}}})
	}
	state := func(lead string) []string {
		ts, err := client.Todo.Query().Where(enttodo.GroupKey("lead:" + name + ":" + lead)).All(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range ts {
			out = append(out, x.State)
		}
		return out
	}
	old := volume{"old", canontest.Title("の庭"), canontest.ISBN(), "著者" + canontest.ISBN() + "郎", "", label}
	series := old
	series.lead = "series"
	offer(pool, labelName, old)
	offer(pool, labelName, series)
	run()
	if o, s := state("old"), state("series"); len(o) != 1 || o[0] != "open" || len(s) != 1 || s[0] != "open" {
		t.Fatalf("both leads filed: old %v, series %v", o, s)
	}

	result("series", "not_eligible")
	result("old", "withdrawn")
	run()
	if o, s := state("old"), state("series"); o[0] != "superseded" || s[0] != "open" {
		t.Fatalf("withdrawn closes only its own lead: old %v, series %v", o, s)
	}

	offer(pool, labelName, old)
	run()
	if o := state("old"); len(o) != 1 || o[0] != "open" {
		t.Errorf("a withdrawn lead built again is asked again: %v", o)
	}
}
