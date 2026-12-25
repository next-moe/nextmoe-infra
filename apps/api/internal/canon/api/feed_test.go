package api

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/commit"
)

func TestFeedSearchAndETag(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	h, _ := New(client)
	var start ChangeList
	for {
		var page ChangeList
		get(t, h, "/v3/catalog/changes?limit=500&cursor="+start.NextCursor, &page)
		if len(page.Items) == 0 {
			break
		}
		start = page
	}
	title := fmt.Sprintf("検索テスト%d", rand.Int64())
	res, err := commit.New(client).Apply(ctx, commit.Changeset{Actor: commit.Actor{Kind: commit.ActorSystem, Key: "t"}, Changes: []commit.Change{
		{Ref: "w", Entity: "work", Values: map[string]commit.Value{"medium": v("novel")}},
		{Entity: "work_title", Values: map[string]commit.Value{"work_id": v("ref:w"), "text": v(title), "lang": v("ja"), "kind": v("official")}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	w := id(res.IDs["w"])

	var feed ChangeList
	get(t, h, "/v3/catalog/changes?cursor="+start.NextCursor, &feed)
	if len(feed.Items) != 2 || feed.Items[0].Entity != "work" || feed.Items[1].Entity != "work" || feed.Items[1].EntityID != w {
		t.Errorf("feed %+v", feed.Items)
	}

	var found WorkList
	get(t, h, "/v3/catalog/search?q="+url.QueryEscape(title[:len(title)-3]), &found)
	if len(found.Items) == 0 || found.Items[0].ID != w {
		t.Errorf("search %+v", found.Items)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v3/catalog/works/"+w, nil))
	tag := rec.Header().Get("ETag")
	req := httptest.NewRequest(http.MethodGet, "/v3/catalog/works/"+w, nil)
	req.Header.Set("If-None-Match", tag)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if tag == "" || rec2.Code != http.StatusNotModified || rec2.Body.Len() != 0 {
		t.Errorf("etag %q → %d (%d bytes)", tag, rec2.Code, rec2.Body.Len())
	}
}

func TestSearchReadsWidthScriptAndNames(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	h, _ := New(client)
	tag := fmt.Sprint(rand.Int64())
	res, err := commit.New(client).Apply(ctx, commit.Changeset{Actor: commit.Actor{Kind: commit.ActorSystem, Key: "t"}, Changes: []commit.Change{
		{Ref: "long", Entity: "work", Values: map[string]commit.Value{"medium": v("novel")}},
		{Entity: "work_title", Values: map[string]commit.Value{"work_id": v("ref:long"), "text": v("続・刀劍Ｒｅ：" + tag), "lang": v("ja"), "kind": v("official")}},
		{Ref: "whole", Entity: "work", Values: map[string]commit.Value{"medium": v("novel")}},
		{Entity: "work_title", Values: map[string]commit.Value{"work_id": v("ref:whole"), "text": v("刀剣Ｒｅ：" + tag), "lang": v("ja"), "kind": v("official")}},
		{Ref: "manga", Entity: "work", Values: map[string]commit.Value{"medium": v("manga")}},
		{Entity: "work_title", Values: map[string]commit.Value{"work_id": v("ref:manga"), "text": v("刀剣Ｒｅ：" + tag), "lang": v("ja"), "kind": v("official")}},
		{Ref: "p", Entity: "person", Values: map[string]commit.Value{}},
		{Entity: "person_alias", Values: map[string]commit.Value{"person_id": v("ref:p"), "name": v("澤・Ｋｅｎ" + tag), "lang": v("ja")}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	var works WorkList
	get(t, h, "/v3/catalog/search?medium=novel&q="+url.QueryEscape("刀剑re:"+tag), &works)
	if len(works.Items) != 2 || works.Items[0].ID != id(res.IDs["whole"]) || works.Items[1].ID != id(res.IDs["long"]) {
		t.Errorf("works %+v", works.Items)
	}

	var persons PersonList
	get(t, h, "/v3/catalog/persons?q="+url.QueryEscape("泽ken"+tag), &persons)
	if len(persons.Items) != 1 || persons.Items[0].ID != id(res.IDs["p"]) {
		t.Errorf("persons %+v", persons.Items)
	}
	get(t, h, "/v3/catalog/persons?q="+url.QueryEscape("！？"), &persons)
	if len(persons.Items) != 0 {
		t.Errorf("symbols alone found %d persons", len(persons.Items))
	}
}

func TestACreditedCompanyComesWithItsName(t *testing.T) {
	client, _ := canontest.Client(t)
	h, _ := New(client)
	name := fmt.Sprintf("スタジオ%d", rand.Int64())
	res, err := commit.New(client).Apply(context.Background(), commit.Changeset{Actor: commit.Actor{Kind: commit.ActorSystem, Key: "t"}, Changes: []commit.Change{
		{Ref: "w", Entity: "work", Values: map[string]commit.Value{"medium": v("novel")}},
		{Entity: "work_title", Values: map[string]commit.Value{"work_id": v("ref:w"), "text": v(name + "の小説"), "lang": v("ja"), "kind": v("official")}},
		{Ref: "o", Entity: "org", Values: map[string]commit.Value{"kind": v("company")}},
		{Entity: "org_name", Values: map[string]commit.Value{"org_id": v("ref:o"), "text": v(name), "lang": v("ja")}},
		{Entity: "org_name", Values: map[string]commit.Value{"org_id": v("ref:o"), "text": v(name + "株式会社"), "lang": v("ja")}},
		{Entity: "credit", Values: map[string]commit.Value{"work_id": v("ref:w"), "org_id": v("ref:o"), "role": v("original_work")}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var w Work
	get(t, h, "/v3/catalog/works/"+id(res.IDs["w"]), &w)
	if len(w.Credits) != 1 || w.Credits[0].Alias != nil || w.Credits[0].Org == nil || w.Credits[0].Org.Name != name || w.Credits[0].Org.ID != id(res.IDs["o"]) {
		t.Errorf("credits %+v", w.Credits)
	}
}
