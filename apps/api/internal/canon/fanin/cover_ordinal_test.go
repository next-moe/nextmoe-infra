package fanin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/contract"
	"api/internal/canon/ent/bookrelease"
	"api/internal/canon/ent/workpart"
	"api/internal/canon/registry"
)

func asset(pool *canontest.Pool, contentType, source string, data string) string {
	sum := sha256.Sum256([]byte(data))
	h := hex.EncodeToString(sum[:])
	pool.Assets[h] = contract.Asset{Hash: h, ContentType: contentType, SourceURL: source, FinalURL: source, Data: []byte(data)}
	return h
}

func TestACoverIsAnArchivedImageItsPageCarries(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	code, title := canontest.ISBN(), canontest.Title("の世界")
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	cover := "https://cdn.kdkw.jp/cover_1000/322508/" + code + ".jpg"
	page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322508000515/",
		title, "[meta og:image] http:"+cover[len("https:"):], "発売日：2025年08月08日", "ISBN："+code, "電撃文庫")
	at := func(line int) []contract.Evidence {
		return []contract.Evidence{{SnapshotID: page.Hash, LineFrom: line, LineTo: line}}
	}
	cite := func(v any, line int) contract.Candidate {
		return contract.Candidate{Value: canontest.Val(v), Tier: "official", Evidence: at(line)}
	}
	pool.Changeset("l1",
		canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
		canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": cite(title, 1), "lang": cite("ja", 1), "kind": cite("official", 1)}),
		canontest.New("r", "release", props{"lang": cite("ja", 1), "format": cite("paperback", 5), "released": cite("2025-08-08", 3)}),
		canontest.New("b", "book_release", props{"release_id": canontest.Ref("r"), "isbn13": cite(code, 4)}),
	)
	f := New(fresh("cover"), pool, client)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if a := pool.Take(); len(a) != 1 || a[0].Result != "written" {
		t.Fatalf("changeset answer: %+v", a)
	}
	br, err := client.BookRelease.Query().Where(bookrelease.Isbn13(code)).Only(ctx)
	if err != nil {
		t.Fatal(err)
	}

	good := asset(pool, "image/jpeg", cover, "jpeg bytes of "+code)
	other := asset(pool, "image/jpeg", "https://cdn.kdkw.jp/cover_1000/322508/other.jpg", "other bytes "+code)
	html := asset(pool, "text/html", cover, "<html>"+code)
	for _, c := range []contract.Candidate{
		{Value: canontest.Val(good), Evidence: at(2)},
		{Value: canontest.Val("0000000000000000000000000000000000000000000000000000000000000000"), Evidence: at(2)},
		{Value: canontest.Val(other), Evidence: at(2)},
		{Value: canontest.Val(html), Evidence: at(2)},
		{Value: canontest.Val(cover), Evidence: at(2)},
	} {
		c.Target, c.Tier, c.Property = contract.Target{Entity: "release", ID: br.ReleaseID}, "official", "cover_image"
		pool.Candidate(c)
	}
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	want := []struct{ result, code string }{
		{"written", ""}, {"refused", "SNAPSHOT_MISSING"}, {"refused", "VALUE_NOT_ENTAILED"},
		{"refused", "VALUE_NOT_ENTAILED"}, {"refused", "VALUE_NOT_ENTAILED"},
	}
	got := pool.Take()
	if len(got) != len(want) {
		t.Fatalf("answers %+v", got)
	}
	for i, w := range want {
		if a := got[i]; a.Result != w.result || a.Code != w.code {
			t.Errorf("answer %d: %s %s %s, want %s %s", i, a.Result, a.Code, a.Detail, w.result, w.code)
		}
	}
	rel, _ := client.Release.Get(ctx, br.ReleaseID)
	if rel.CoverImage != good {
		t.Errorf("cover_image = %q, want the archived image %q", rel.CoverImage, good)
	}
}

func TestAnOrdinalMayRestOnItsLabel(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	row := func(line, label string, ordinal float64, cited bool) {
		title := canontest.Title("の世界")
		page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322508000516/", title, title+line)
		cite := func(v any, n int) contract.Candidate {
			return contract.Candidate{Value: canontest.Val(v), Tier: "official", Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: n, LineTo: n}}}
		}
		ord := contract.Candidate{Value: canontest.Val(ordinal), Tier: "official"}
		if cited {
			ord = cite(ordinal, 2)
		}
		pool.Changeset(fresh("l"),
			canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
			canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": cite(title, 1), "lang": cite("ja", 1), "kind": cite("official", 1)}),
			canontest.New("p", "work_part", props{"work_id": canontest.Ref("w"), "kind": cite("volume", 2), "label": cite(label, 2), "ordinal": ord}),
		)
	}
	row("16 《失楽園》のリリィ", "16", 16, true)
	row("03〈下〉", "03〈下〉", 3.1, false)
	row("16 《失楽園》のリリィ", "16", 17, true)
	row("第2巻", "2", 2, true)
	f := New(fresh("ordinal"), pool, client)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		result, code string
		ordinal      float64
	}{{"written", "", 16}, {"written", "", 3.1}, {"refused", "VALUE_NOT_ENTAILED", 0}, {"written", "", 2}}
	got := pool.Take()
	if len(got) != len(want) {
		t.Fatalf("answers %+v", got)
	}
	for i, w := range want {
		a := got[i]
		if a.Result != w.result || a.Code != w.code {
			t.Errorf("answer %d: %s %s %s, want %s %s", i, a.Result, a.Code, a.Detail, w.result, w.code)
			continue
		}
		if w.result != "written" {
			continue
		}
		p, err := client.WorkPart.Query().Where(workpart.ID(a.IDs["p"])).Only(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if p.Ordinal == nil || *p.Ordinal != w.ordinal {
			t.Errorf("answer %d: ordinal %v, want %v", i, p.Ordinal, w.ordinal)
		}
	}
}

func TestAPartWithoutALabelDoesNotStopTheNextOnesOrdinal(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	title := canontest.Title("の階段")
	w, err := client.Work.Create().SetMedium("novel").Save(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.WorkTitle.Create().SetWorkID(w.ID).SetText(title).SetLang("ja").SetKind("official").Save(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := client.WorkPart.Create().SetWorkID(w.ID).SetKind("volume").Save(ctx); err != nil {
		t.Fatal(err)
	}
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322508000518/", title, title+" 2")
	cite := func(v any) contract.Candidate {
		return contract.Candidate{Value: canontest.Val(v), Tier: "official", Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: 2, LineTo: 2}}}
	}
	pool.Changeset(fresh("n"), canontest.New("p", "work_part", props{"work_id": {Value: canontest.Val(w.ID)}, "kind": cite("volume"), "label": cite("2"),
		"ordinal": {Value: canontest.Val(2), Tier: "official"}}))
	f := New(fresh("nolabel"), pool, client)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	got := pool.Take()
	if len(got) != 1 || got[0].Result != "written" {
		t.Fatalf("answers %+v", got)
	}
	p, err := client.WorkPart.Query().Where(workpart.ID(got[0].IDs["p"])).Only(ctx)
	if err != nil || p.Ordinal == nil || *p.Ordinal != 2 {
		t.Errorf("part %+v %v, want ordinal 2", p, err)
	}
}

func TestTwoPartsSharingAMarkStepOnTheirSubtitles(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	title := canontest.Title("の友情")
	parts := []struct{ label, subtitle string }{{"Flag 3", "決戦"}, {"Flag 4", "でも〈上〉"}, {"Flag 4", "でも〈下〉"}, {"Side 1", "夏"}, {"Side 2", "冬"}}
	lines := []string{title}
	for _, p := range parts {
		lines = append(lines, title+" "+p.label+". "+p.subtitle)
	}
	page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322508000519/", lines...)
	cite := func(v any, n int) contract.Candidate {
		return contract.Candidate{Value: canontest.Val(v), Tier: "official", Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: n, LineTo: n}}}
	}
	es := []contract.NewEntity{
		canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
		canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": cite(title, 1), "lang": cite("ja", 1), "kind": cite("official", 1)}),
	}
	ordinals := []float64{3, 4, 4.1, 0, 0}
	for i, p := range parts {
		pp := props{"work_id": canontest.Ref("w"), "kind": cite("volume", i+2), "label": cite(p.label, i+2), "subtitle": cite(p.subtitle, i+2)}
		if ordinals[i] != 0 {
			pp["ordinal"] = contract.Candidate{Value: canontest.Val(ordinals[i]), Tier: "official"}
		}
		es = append(es, canontest.New(fmt.Sprintf("p%d", i), "work_part", pp))
	}
	pool.Changeset(fresh("f"), es...)
	f := New(fresh("flag"), pool, client)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	got := pool.Take()
	if len(got) != 1 || got[0].Result != "written" {
		t.Fatalf("answers %+v", got)
	}
	for i, want := range ordinals[:3] {
		p, err := client.WorkPart.Query().Where(workpart.ID(got[0].IDs[fmt.Sprintf("p%d", i)])).Only(ctx)
		if err != nil || p.Ordinal == nil || *p.Ordinal != want {
			t.Errorf("part %d: %+v %v, want ordinal %v", i, p, err, want)
		}
	}
}

func TestASeriesOwnVolumeWordNumbersItsParts(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	row := func(labels []string, ordinals []float64) {
		title := canontest.Title("の攻略")
		lines := []string{title}
		for _, l := range labels {
			lines = append(lines, title+" "+l)
		}
		page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322508000517/", lines...)
		cite := func(v any, n int) contract.Candidate {
			return contract.Candidate{Value: canontest.Val(v), Tier: "official", Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: n, LineTo: n}}}
		}
		es := []contract.NewEntity{
			canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
			canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": cite(title, 1), "lang": cite("ja", 1), "kind": cite("official", 1)}),
		}
		for i, l := range labels {
			p := props{"work_id": canontest.Ref("w"), "kind": cite("volume", i+2), "label": cite(l, i+2)}
			if ordinals[i] != 0 {
				p["ordinal"] = contract.Candidate{Value: canontest.Val(ordinals[i]), Tier: "official"}
			}
			es = append(es, canontest.New(fmt.Sprintf("p%d", i), "work_part", p))
		}
		pool.Changeset(fresh("v"), es...)
	}
	row([]string{"life.1", "life.2"}, []float64{1, 2})
	row([]string{"1", "短編集04"}, []float64{0, 4})
	f := New(fresh("volword"), pool, client)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	got := pool.Take()
	if len(got) != 2 || got[0].Result != "written" || got[1].Result != "refused" || !strings.HasPrefix(got[1].Detail, "p1.ordinal") {
		t.Fatalf("answers %+v", got)
	}
	for i, want := range []float64{1, 2} {
		p, err := client.WorkPart.Query().Where(workpart.ID(got[0].IDs[fmt.Sprintf("p%d", i)])).Only(ctx)
		if err != nil || p.Ordinal == nil || *p.Ordinal != want {
			t.Errorf("part %d: %+v %v, want ordinal %v", i, p, err, want)
		}
	}
}
