package fanin

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/contract"
	"api/internal/canon/registry"
	"api/internal/canon/store"
	"api/internal/canon/takedown"

	"github.com/jackc/pgx/v5/pgxpool"
)

type props = map[string]contract.Candidate

func fresh(tag string) string { return fmt.Sprintf("%s-%d", tag, rand.Int64()) }

func TestFaninCommitsVerifiedRowsAndRefusesTheRest(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	code, title := canontest.ISBN(), canontest.Title("の世界")
	name := fresh("test")
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	pool.AddRecord("ndl:1", "ndl", map[string]any{"title": title, "volume": "28", "isbn": code, "date": "2025.8", "label": "電撃文庫 ; 4347"})
	page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322508000515/",
		title+"28", "定価: 924円（本体840円+税）", "発売日：2025年08月08日", "ISBN："+code)
	from := func(v any, path string) contract.Candidate { return canontest.Cite("ndl:1", v, path) }
	pool.Changeset("l1",
		canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
		canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": from(title, "title"), "lang": from("ja", "title"), "kind": from("official", "title")}),
		canontest.New("r", "release", props{"lang": from("ja", "title"), "format": from("paperback", "label"), "released": from("2025-08", "date")}),
		canontest.New("b", "book_release", props{"release_id": canontest.Ref("r"), "isbn13": from(code, "isbn")}),
	)
	f := New(name, pool, client)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if a := pool.Take(); len(a) != 1 || a[0].Result != "written" {
		t.Fatalf("changeset answer: %+v", a)
	}
	br := bookOf(t, client, `isbn13 = $1`, code)
	rel, _ := store.New(client).ReleaseByID(ctx, br.ReleaseID)
	st := canontest.State(t, rel.FieldState, "released")
	if rel.Released == nil || *rel.Released != "2025-08" || st["assurance"] != "registry" || st["source"] != "ndl" {
		t.Fatalf("release from the NDL record: %+v", rel)
	}
	if canontest.State(t, br.FieldState, "isbn13")["source"] != "ndl" {
		t.Errorf("book_release is stamped too: %s", br.FieldState)
	}
	if n := canontest.Count(t, client, `evidence_record`); n == 0 {
		t.Error("the NDL record was not archived")
	}

	at := func(from, to int) []contract.Evidence {
		return []contract.Evidence{{SnapshotID: page.Hash, LineFrom: from, LineTo: to}}
	}
	for _, c := range []contract.Candidate{
		{Value: canontest.Val("2025-08-08"), Evidence: at(3, 3)},
		{Value: canontest.Val("2025-08-09"), Evidence: at(3, 3)},
		{Value: canontest.Val("2025-08-08"), Evidence: at(3, 9)},
		{Value: canontest.Val("2025-08-08"), Evidence: []contract.Evidence{{SnapshotID: "deadbeef", LineFrom: 1, LineTo: 1}}},
	} {
		c.Target, c.Tier, c.Property = contract.Target{Entity: "release", ID: rel.ID}, "official", "released"
		pool.Candidate(c)
	}
	pool.Changeset("l2", canontest.New("b", "book_release", props{"release_id": {Value: canontest.Val(rel.ID)}, "isbn13": from(code, "isbn")}))
	pool.Rows = append(pool.Rows, contract.OutboxEntry{ID: int64(len(pool.Rows) + 1), Row: contract.OutboxRow{ContractVersion: "9.9.9", Kind: "lead_result"}})
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	want := []struct{ result, code string }{
		{"written", ""}, {"refused", "VALUE_NOT_ENTAILED"}, {"refused", "EXCERPT_NOT_ON_PAGE"},
		{"refused", "SNAPSHOT_MISSING"}, {"refused", "UNIQUE_CONFLICT"}, {"refused", "CONTRACT_VERSION_UNSUPPORTED"},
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
	rel, _ = store.New(client).ReleaseByID(ctx, rel.ID)
	if *rel.Released != "2025-08-08" || canontest.State(t, rel.FieldState, "released")["assurance"] != "official" {
		t.Errorf("the official page should refine the date: %v %v", *rel.Released, canontest.State(t, rel.FieldState, "released"))
	}

	canontest.Exec(t, client, `DELETE FROM canon.fanin_cursor WHERE id = $1`, name)
	before := canontest.Count(t, client, `work`)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if a := pool.Take(); a[0].Result != "written" || a[0].IDs["w"] == 0 {
		t.Errorf("a replayed row answers as it did: %+v", a[0])
	}
	if after := canontest.Count(t, client, `work`); after != before {
		t.Errorf("replaying the pool created %d more works", after-before)
	}
}

func TestARefIsWrittenOnlyWhereItsNameIs(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	labelName := canontest.Title("文庫")
	label := labelOrg(t, client, labelName)
	pool := canontest.NewPool()
	pool.AddRecord("ndl:a", "ndl", map[string]any{"label": labelName, "other": labelName + "f",
		"creators": []map[string]any{{"name": "山田" + canontest.ISBN() + "花", "role_text": "著"}, {"name": "佐藤", "role_text": "イラスト"}}})
	release := func(lead, path string) {
		pool.Changeset(lead,
			canontest.New("r", "release", props{"lang": canontest.Cite("ndl:a", "ja", "label"), "format": canontest.Cite("ndl:a", "paperback", "label")}),
			canontest.New("b", "book_release", props{"release_id": canontest.Ref("r"), "label_id": canontest.Cite("ndl:a", label, path)}))
	}
	release("named", "label")
	release("other", "other")
	credited := func(lead, rolePath string) {
		name := canontest.Cite("ndl:a", firstName(pool), "creators.0.name")
		pool.Changeset(lead,
			canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
			canontest.New("p", "person", props{}),
			canontest.New("a", "person_alias", props{"person_id": canontest.Ref("p"), "name": name}),
			canontest.New("c", "credit", props{"work_id": canontest.Ref("w"), "alias_id": citeRef("a", "creators.0.name"), "role": canontest.Cite("ndl:a", roleAt(rolePath), rolePath)}))
	}
	credited("together", "creators.0.role_text")
	credited("apart", "creators.1.role_text")
	if _, err := New(fresh("named"), pool, client).RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	want := []string{"written", "refused", "written", "refused"}
	for i, a := range pool.Take() {
		if a.Result != want[i] {
			t.Errorf("row %d: %s %s %s, want %s", i+1, a.Result, a.Code, a.Detail, want[i])
		}
	}
	br := bookOf(t, client, `label_id = $1`, label)
	if canontest.State(t, br.FieldState, "label_id")["assurance"] != "registry" {
		t.Errorf("the label is written and graded: %+v", br)
	}
}

type bookRow struct {
	ReleaseID  int64
	FieldState json.RawMessage
}

func bookOf(t *testing.T, client *pgxpool.Pool, where string, arg any) bookRow {
	t.Helper()
	return canontest.Only[bookRow](t, client, `SELECT release_id, field_state FROM canon.book_release WHERE `+where, arg)
}

func firstName(p *canontest.Pool) string {
	v, _ := lookup(p.Recs["ndl:a"].Fields, "creators.0.name")
	return v
}

func roleAt(path string) string {
	if path == "creators.0.role_text" {
		return "author"
	}
	return "illustrator"
}

func citeRef(ref, path string) contract.Candidate {
	c := canontest.Ref(ref)
	c.Tier, c.Evidence = "registry", []contract.Evidence{{RecordID: "ndl:a", Path: path}}
	return c
}

func TestAStoppedProgramsRowsStayInThePool(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	canontest.Mode(t, client, "ln-pilot", registry.ModeStopped)
	pool := canontest.NewPool()
	pool.Changeset("l", canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}))
	f := New(fresh("stopped"), pool, client)
	if n, err := f.RunOnce(ctx, 10); err != nil || n != 0 || len(pool.Take()) != 0 {
		t.Errorf("rows handled: %d %v", n, err)
	}
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	if n, err := f.RunOnce(ctx, 10); err != nil || n != 1 {
		t.Errorf("after starting again: %d %v", n, err)
	}
}

func TestTakedownsReachThePoolAndLiftOnRestore(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	w := canontest.Insert(t, client, "work", map[string]any{"medium": "novel"})
	td, err := takedown.Take(ctx, client, takedown.Notice{NoticeID: "trust:9", Scope: "entity", Entity: "work", EntityID: w,
		Reason: "rights holder", By: "user:1", ExcludeHost: "rights.example.jp"})
	if err != nil {
		t.Fatal(err)
	}
	pool := canontest.NewPool()
	f := New(fresh("block"), pool, client)
	mine := func() []contract.BlockItem {
		var out []contract.BlockItem
		for _, it := range pool.Blocked {
			if it.TakedownID == td.ID {
				out = append(out, it)
			}
		}
		pool.Blocked = nil
		return out
	}
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	got := mine()
	if len(got) != 2 || !got[0].Active || got[0].Kind != "entity" || got[0].EntityID != w || got[1].Kind != "host" || got[1].Value != "rights.example.jp" {
		t.Fatalf("blocked %+v", got)
	}
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if again := mine(); len(again) != 0 {
		t.Errorf("pushed twice: %+v", again)
	}
	if err := takedown.Restore(ctx, client, td.ID, "user:1", "counter-notice"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if lifted := mine(); len(lifted) != 2 || lifted[0].Active || lifted[1].Active {
		t.Errorf("restore did not lift: %+v", lifted)
	}
}

func TestAnUnreachablePoolIsNotAVerdict(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	pool := canontest.NewPool()
	pool.NotFound = ErrNotFound
	title := canontest.Title("の庭")
	pool.AddRecord("ndl:a", "ndl", map[string]any{"title": title})
	pool.Changeset("l", canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
		canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": canontest.Cite("ndl:a", title, "title"), "lang": canontest.Cite("ndl:a", "ja", "title"), "kind": canontest.Cite("ndl:a", "official", "title")}))
	f := New(fresh("down"), pool, client)
	pool.Down = true
	if _, err := f.RunOnce(ctx, 10); err == nil || len(pool.Take()) != 0 {
		t.Error("a pool that cannot be read answered a row")
	}
	pool.Down = false
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if a := pool.Take(); len(a) != 1 || a[0].Result != "written" {
		t.Errorf("answers %+v", a)
	}
}

func TestOrgNamesReachThePoolOnceUntilTheyChange(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	name := canontest.Title("文庫")
	org := labelOrg(t, client, name)
	pool := canontest.NewPool()
	f := New(fresh("refs"), pool, client)
	for range 2 {
		if _, err := f.RunOnce(ctx, 10); err != nil {
			t.Fatal(err)
		}
	}
	if len(pool.Orgs) != 1 {
		t.Fatalf("pushed %d times", len(pool.Orgs))
	}
	sent := false
	for _, it := range pool.Orgs[0].Items {
		sent = sent || it.ID == org && it.Name == name
	}
	if !sent {
		t.Error("the label is not in the list")
	}
	canontest.Exec(t, client, `INSERT INTO canon.hold (entity, entity_id, reason, created_by, created_at) VALUES ('org', $1, 'dispute', 'user:1', now())`, org)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if len(pool.Orgs) != 2 {
		t.Errorf("a held organization is withdrawn: %d pushes", len(pool.Orgs))
	}
}

func TestARefreshedRecordIsArchivedAsItsOwnVersion(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	pool := canontest.NewPool()
	rec := "ndl:" + canontest.ISBN()
	pool.AddRecord(rec, "ndl", map[string]any{"label": "電撃文庫", "date": "2025.8"})
	pool.Changeset("l", canontest.New("r", "release", props{"lang": canontest.Cite(rec, "ja", "label"), "format": canontest.Cite(rec, "paperback", "label"), "released": canontest.Cite(rec, "2025-08", "date")}))
	f := New(fresh("refresh"), pool, client)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	release := pool.Take()[0].IDs["r"]
	pool.AddRecord(rec, "ndl", map[string]any{"label": "電撃文庫", "date": "2025.8.8"})
	c := canontest.Cite(rec, "2025-08-08", "date")
	c.Target, c.Property = contract.Target{Entity: "release", ID: release}, "released"
	pool.Candidate(c)
	if _, err := f.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if a := pool.Take(); a[0].Result != "written" {
		t.Fatalf("answer %+v", a)
	}
	versions := canontest.Rows[store.EvidenceRecord](t, client, `SELECT * FROM canon.evidence_record WHERE key = $1`, rec)
	if len(versions) != 2 {
		t.Fatalf("%d versions", len(versions))
	}
	rev := canontest.Only[store.Revision](t, client, `SELECT * FROM canon.revision WHERE entity = $1 AND entity_id = $2 AND action = $3`, "release", release, "update")
	cited := canontest.JSON[map[string]any](t, rev.Changes)["released"].(map[string]any)["evidence"].([]any)[0].(map[string]any)["record"]
	for _, v := range versions {
		if date := canontest.JSON[map[string]any](t, v.Fields)["date"]; v.ID == cited && date != "2025.8.8" {
			t.Errorf("the cited version says %v", date)
		}
	}
}

func TestATitleRunIntoItsPartsLabelNamesTheWork(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	for _, c := range []struct {
		label      string
		line       int
		want, says string
	}{{"SSS", 1, "written", ""}, {"SS", 5, "refused", "c.work_id: "}} {
		code, title := canontest.ISBN(), canontest.Title("太多了！")
		pool := canontest.NewPool()
		pool.NotFound = ErrNotFound
		page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/322508000515/", title+"SSS", "發售日：2025年08月08日", "ISBN："+code, title, "SS", "電撃文庫")
		on := func(v any, line int) contract.Candidate {
			return contract.Candidate{Value: canontest.Val(v), Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: line, LineTo: line}}}
		}
		pool.Changeset("l1",
			canontest.New("w", "work", props{"medium": {Value: canontest.Val("novel")}}),
			canontest.New("t", "work_title", props{"work_id": canontest.Ref("w"), "text": on(title, 4), "lang": on("ja", 4), "kind": on("official", 4)}),
			canontest.New("p", "work_part", props{"work_id": canontest.Ref("w"), "kind": on("volume", 1), "label": on(c.label, c.line)}),
			canontest.New("r", "release", props{"lang": on("ja", 1), "format": on("paperback", 6), "released": on("2025-08-08", 2)}),
			canontest.New("b", "book_release", props{"release_id": canontest.Ref("r"), "isbn13": on(code, 3)}),
			canontest.New("c", "release_content", props{"release_id": canontest.Ref("r"), "work_id": on("ref:w", 1), "part_id": canontest.Ref("p")}),
		)
		if _, err := New(fresh("test"), pool, client).RunOnce(ctx, 10); err != nil {
			t.Fatal(err)
		}
		if a := pool.Take(); len(a) != 1 || a[0].Result != c.want || !strings.HasPrefix(a[0].Detail, c.says) {
			t.Errorf("label %s: %+v", c.label, a)
		}
	}
}

func TestThePageTitleDecidesTheImprint(t *testing.T) {
	client, _ := canontest.Client(t)
	canontest.Mode(t, client, "ln-pilot", registry.ModeAuto)
	ctx := context.Background()
	menuName, ownName := canontest.Title("文庫"), canontest.Title("ゲーム文庫")
	menu, own := labelOrg(t, client, menuName), labelOrg(t, client, ownName)
	pool := canontest.NewPool()
	pool.AddRecord("ndl:i", "ndl", map[string]any{"label": menuName})
	page := pool.AddSnapshot("https://www.kadokawa.co.jp/product/"+canontest.ISBN()+"/", "「庭」山田花 ["+ownName+"] - KADOKAWA", menuName, ownName)
	cite := func(label int64, line int) contract.Candidate {
		return contract.Candidate{Value: canontest.Val(label), Evidence: []contract.Evidence{{SnapshotID: page.Hash, LineFrom: line, LineTo: line}}}
	}
	book := func(lead string, label contract.Candidate) {
		pool.Changeset(lead,
			canontest.New("r", "release", props{"lang": canontest.Cite("ndl:i", "ja", "label"), "format": canontest.Cite("ndl:i", "paperback", "label")}),
			canontest.New("b", "book_release", props{"release_id": canontest.Ref("r"), "label_id": label}))
	}
	book("menu", cite(menu, 2))
	book("own", cite(own, 1))
	if _, err := New(fresh("imprint"), pool, client).RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	want := []struct{ result, code string }{{"refused", "VALUE_NOT_ENTAILED"}, {"written", ""}}
	got := pool.Take()
	if len(got) != len(want) {
		t.Fatalf("answers %+v", got)
	}
	for i, w := range want {
		if g := got[i]; g.Result != w.result || g.Code != w.code {
			t.Errorf("row %d: %s %s %s, want %s %s", i+1, g.Result, g.Code, g.Detail, w.result, w.code)
		}
	}
}
