package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/commit"
	"api/internal/canon/takedown"
	"api/pkg/imageclient"
)

func TestCoversSubtitlesAndSynopses(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	ja, zh := sha("ja"+canontest.ISBN()), sha("zh"+canontest.ISBN())
	synopsis := "あらすじ" + canontest.ISBN()
	res, err := commit.New(client).Apply(ctx, commit.Changeset{Actor: commit.Actor{Kind: commit.ActorAgent, Key: "program:ln-pilot"}, Changes: []commit.Change{
		{Ref: "w", Entity: "work", Values: map[string]commit.Value{"medium": v("novel"), "olang": v("ja"), "synopsis": v(synopsis)}},
		{Entity: "work_title", Values: map[string]commit.Value{"work_id": v("ref:w"), "text": v(canontest.Title("の表紙")), "lang": v("ja"), "kind": v("official")}},
		{Ref: "p", Entity: "work_part", Values: map[string]commit.Value{"work_id": v("ref:w"), "kind": v("volume"), "label": v("3"), "subtitle": v("炎の章")}},
		{Ref: "rz", Entity: "release", Values: map[string]commit.Value{"lang": v("zh-Hant"), "format": v("paperback"), "cover_image": v(zh)}},
		{Entity: "release_content", Values: map[string]commit.Value{"release_id": v("ref:rz"), "work_id": v("ref:w"), "part_id": v("ref:p")}},
		{Ref: "rj", Entity: "release", Values: map[string]commit.Value{"lang": v("ja"), "format": v("paperback"), "cover_image": v(ja)}},
		{Entity: "release_content", Values: map[string]commit.Value{"release_id": v("ref:rj"), "work_id": v("ref:w"), "part_id": v("ref:p")}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{ja, zh} {
		canontest.Exec(t, client, `INSERT INTO canon.hosted_image (source_hash, image_hash, width, height, created_at) VALUES ($1, $2, 600, 850, now())`, h, "img-"+h)
	}
	const cdn = "https://img.example"
	h, _ := New(client, Options{ImageCDN: cdn})
	workPath := fmt.Sprintf("/v3/catalog/works/%d", res.IDs["w"])

	var w Work
	if c := get(t, h, workPath, &w); c != http.StatusOK {
		t.Fatalf("work: %d", c)
	}
	if w.Cover == nil || w.Cover.URL != imageclient.MainURL(cdn, "img-"+ja, "webp") || w.Cover.Width != 600 {
		t.Errorf("work cover %+v, want the ja release's", w.Cover)
	}
	if !slices.Equal(w.Synopses, []Synopsis{{Text: synopsis, Lang: "ja"}}) || w.Parts[0].Subtitle != "炎の章" {
		t.Errorf("synopses %+v, subtitle %q", w.Synopses, w.Parts[0].Subtitle)
	}

	if _, err := takedown.Take(ctx, client, takedown.Notice{NoticeID: "trust:" + ja[:12], Scope: "asset", Entity: "release",
		EntityID: res.IDs["rj"], Asset: ja, Reason: "rights holder request", By: "user:1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := takedown.Take(ctx, client, takedown.Notice{NoticeID: "trust:s" + ja[:12], Scope: "synopsis", Entity: "work",
		EntityID: res.IDs["w"], Reason: "rights holder request", By: "user:1"}); err != nil {
		t.Fatal(err)
	}
	var r Release
	if c := get(t, h, fmt.Sprintf("/v3/catalog/releases/%d", res.IDs["rj"]), &r); c != http.StatusOK || r.Cover != nil {
		t.Errorf("taken-down cover served: %d %+v", c, r.Cover)
	}
	w = Work{}
	get(t, h, workPath, &w)
	if w.Cover == nil || w.Cover.URL != imageclient.MainURL(cdn, "img-"+zh, "webp") || w.Synopses == nil || len(w.Synopses) != 0 {
		t.Errorf("after takedowns: cover %+v, synopses %+v", w.Cover, w.Synopses)
	}

	bare, _ := New(client)
	w = Work{}
	get(t, bare, workPath, &w)
	if w.Cover != nil {
		t.Errorf("a cover without an image base: %+v", w.Cover)
	}
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
