package steamfacts

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const page = `{%q:{"success":true,"data":{"name":"x","supported_languages":"English<strong>*</strong>, Simplified Chinese","recommendations":{"total":321},"content_descriptors":{"ids":[1,3,5],"notes":"x"}}}}`

func book(t *testing.T, path string, max int, h http.HandlerFunc) *Book {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	b, err := Open(path, max)
	require.NoError(t, err)
	b.base, b.gap = srv.URL, 0
	return b
}

func TestAnAnswerIsKeptAndAskedAgainWhenOld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "facts.jsonl")
	n := 0
	serve := func(w http.ResponseWriter, r *http.Request) {
		n++
		assert.Equal(t, "us", r.URL.Query().Get("cc"), "adult games are hidden from a German address")
		_, _ = fmt.Fprintf(w, page, r.URL.Query().Get("appids"))
	}
	b := book(t, path, 5, serve)
	f, ok := b.Look("10")
	require.True(t, ok)
	assert.True(t, f.Found && f.Chinese && f.English && f.Sexual)
	assert.Equal(t, 321, f.Recommendations)

	again := book(t, path, 5, serve)
	_, ok = again.Look("10")
	assert.True(t, ok)
	assert.Equal(t, 1, n, "the file already holds it")

	again.now = func() time.Time { return time.Now().Add(maxAge + time.Hour) }
	_, _ = again.Look("10")
	assert.Equal(t, 2, n)
}

func TestAGameSteamDoesNotSellIsAnAnswer(t *testing.T) {
	b := book(t, filepath.Join(t.TempDir(), "f"), 5, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"7":{"success":false}}`)
	})
	f, ok := b.Look("7")
	assert.True(t, ok)
	assert.False(t, f.Found)
}

func TestARefusalStopsTheAskingAndKeepsOldAnswers(t *testing.T) {
	n := 0
	b := book(t, filepath.Join(t.TempDir(), "f"), 5, func(w http.ResponseWriter, _ *http.Request) {
		n++
		w.WriteHeader(http.StatusTooManyRequests)
	})
	old := Facts{App: "1", Found: true, Recommendations: 200, AskedAt: time.Now().Add(-2 * maxAge)}
	b.facts["1"] = old
	got, ok := b.Look("1")
	assert.True(t, ok)
	assert.Equal(t, old, got)
	_, ok = b.Look("2")
	assert.False(t, ok)
	assert.Equal(t, 1, n)
}

func TestTheRunAsksNoMoreThanItsShare(t *testing.T) {
	n := 0
	b := book(t, filepath.Join(t.TempDir(), "f"), 2, func(w http.ResponseWriter, r *http.Request) {
		n++
		_, _ = fmt.Fprintf(w, page, r.URL.Query().Get("appids"))
	})
	for _, app := range []string{"1", "2", "3"} {
		_, _ = b.Look(app)
	}
	assert.Equal(t, 2, n)
	assert.Equal(t, 2, b.Asked())
}

func TestAMatureLabelForViolenceIsNotSexual(t *testing.T) {
	b := book(t, filepath.Join(t.TempDir(), "f"), 5, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"8":{"success":true,"data":{"supported_languages":"English","recommendations":{"total":133},"content_descriptors":{"ids":[1,2,5]}}}}`)
	})
	f, ok := b.Look("8")
	assert.True(t, ok && f.Found)
	assert.False(t, f.Sexual)
}
