package fanin

import (
	"context"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/contract"
	"api/internal/canon/registry"
)

func TestAnOfficialPageIsThePublishers(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	labelName := canontest.Title("文庫")
	label := labelOrg(t, client, labelName)
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	f := New(fresh("offurl"), pool, client)
	code := canontest.ISBN()
	offer(pool, labelName, volume{"a", canontest.Title("の庭"), code, "著者" + canontest.ISBN() + "郎", "", label})
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	a := pool.Take()
	if len(a) != 1 || a[0].Result != "written" {
		t.Fatalf("book: %+v", a)
	}
	release := a[0].IDs["release.1"]
	page := func(url string) {
		s := pool.AddSnapshot(url, "canonical: "+url, "ISBN："+code)
		pool.Candidate(contract.Candidate{Target: contract.Target{Entity: "release", ID: release}, Property: "official_url",
			Value: canontest.Val(url), Evidence: []contract.Evidence{{SnapshotID: s.Hash, LineFrom: 1, LineTo: 1}}})
	}
	store := "https://www.amazon.co.jp/dp/" + code
	publisher := "https://www.kadokawa.co.jp/product/" + code + "/"
	page(store)
	page(publisher)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	want := []struct{ result, code string }{{"refused", "TIER_NOT_ALLOWED"}, {"written", ""}}
	got := pool.Take()
	if len(got) != len(want) {
		t.Fatalf("answers %+v", got)
	}
	for i, w := range want {
		if g := got[i]; g.Result != w.result || g.Code != w.code {
			t.Errorf("answer %d: %s %s %s, want %s %s", i, g.Result, g.Code, g.Detail, w.result, w.code)
		}
	}
	if u := canontest.One[string](t, client, `SELECT official_url FROM canon.release WHERE id = $1`, release); u != publisher {
		t.Errorf("official_url = %q, want the publisher's page %q", u, publisher)
	}
}
