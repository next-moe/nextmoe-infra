package fanin

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/contract"
	"api/internal/canon/registry"
)

func TestAnImageIsTheCoverOfOneVolume(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	labelName := canontest.Title("文庫")
	label := labelOrg(t, client, labelName)
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	f := New(fresh("shared"), pool, client)
	run := func() []contract.InboxRow {
		t.Helper()
		if _, err := f.RunOnce(ctx, 10); err != nil {
			t.Fatal(err)
		}
		return pool.Take()
	}
	book := func(lead string) contract.InboxRow {
		t.Helper()
		offer(pool, labelName, volume{lead, canontest.Title("の庭"), canontest.ISBN(), "著者" + canontest.ISBN() + "郎", "", label})
		a := run()
		if len(a) != 1 || a[0].Result != "written" {
			t.Fatalf("book %s: %+v", lead, a)
		}
		return a[0]
	}
	first, second := book("a"), book("b")
	sibling := canontest.Insert(t, client, "release", map[string]any{"lang": "ja", "format": "paperback"})
	canontest.Insert(t, client, "release_content", map[string]any{"release_id": sibling, "work_id": first.IDs["work"], "part_id": first.IDs["part"]})

	placeholder := "https://static.kadokawa.co.jp/common/img/noimage.png"
	own := "https://cdn.kdkw.jp/cover_1000/322607/322607000101.webp"
	page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322607000101/", "[meta og:image] "+placeholder, "image: "+own)
	tag := fresh("bytes")
	shared := asset(pool, "image/png", placeholder, "noimage "+tag)
	mine := asset(pool, "image/webp", own, "webp bytes "+tag)
	cover := func(release int64, hash string, line int) {
		pool.Candidate(contract.Candidate{Target: contract.Target{Entity: "release", ID: release}, Property: "cover_image",
			Tier: "official", Value: canontest.Val(hash), Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: line, LineTo: line}}})
	}
	a, b := first.IDs["release.1"], second.IDs["release.1"]
	cover(a, shared, 1)
	cover(sibling, shared, 1)
	cover(b, shared, 1)
	cover(b, mine, 2)
	want := []struct{ result, code string }{{"written", ""}, {"written", ""}, {"refused", "COVER_SHARED"}, {"written", ""}}
	got := run()
	if len(got) != len(want) {
		t.Fatalf("answers %+v", got)
	}
	for i, w := range want {
		if g := got[i]; g.Result != w.result || g.Code != w.code {
			t.Errorf("answer %d: %s %s %s, want %s %s", i, g.Result, g.Code, g.Detail, w.result, w.code)
		}
	}
	if d := got[2].Detail; !strings.Contains(d, "release "+strconv.FormatInt(a, 10)) {
		t.Errorf("the refusal names the release holding it: %q", d)
	}
	for id, image := range map[int64]string{a: shared, sibling: shared, b: mine} {
		if c := canontest.One[string](t, client, `SELECT cover_image FROM canon.release WHERE id = $1`, id); c != image {
			t.Errorf("release %d cover_image = %q, want %q", id, c, image)
		}
	}
}
