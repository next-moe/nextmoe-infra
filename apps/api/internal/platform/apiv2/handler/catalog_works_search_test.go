package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api/internal/platform/apiv2/problem"
	"api/internal/platform/catalog/dto"
	"api/internal/platform/catalog/search/spec"
	catsvc "api/internal/platform/catalog/service"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
)

func filterSearchApp(t *testing.T) (*fiber.App, *[]catsvc.WorksSearchFilter) {
	t.Helper()
	orig := searchWorks
	t.Cleanup(func() { searchWorks = orig })
	got := &[]catsvc.WorksSearchFilter{}
	searchWorks = func(_ *Catalog, _ context.Context, sf catsvc.WorksSearchFilter) (dto.PublicWorksSearchData, error) {
		*got = append(*got, sf)
		return dto.PublicWorksSearchData{Total: 1, Page: sf.Page, Limit: 20, Items: []dto.PublicWorkListItem{fakeWorkItem()}}, nil
	}
	app := fiber.New(fiber.Config{ErrorHandler: problem.WriteFiberError})
	SetupWith(app, Options{Store: &liveUnlimitedStore{}, Catalog: &Catalog{Public: &catsvc.PublicService{}}})
	return app, got
}

func postFilterSearch(t *testing.T, app *fiber.App, query, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v2/catalog/works/search"+query, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, raw
}

func i64(v int64) *int64 { return &v }

func TestFilterSearchANDsTheTreeWithTheQueryParameters(t *testing.T) {
	app, got := filterSearchApp(t)
	status, raw := postFilterSearch(t, app, "?nsfw=true&tag_id=3&platform=win", `{"filter":{"and":[
		{"or":[{"company_id":"5"},{"company_id":"6"}]},
		{"not":{"tag_id":"9"}},
		{"released_after":"2015-01-01"},
		{"released_before":"2019-12-31"},
		{"playtime_min":600},
		{"olang":"zh-Hans"}
	]}}`)
	require.Equal(t, http.StatusOK, status, string(raw))
	require.Len(t, *got, 1)
	sf := (*got)[0]
	require.True(t, sf.NSFW)
	require.Equal(t, []int64{3}, sf.TagIDs)
	require.Equal(t, "win", sf.Platform)
	require.Equal(t, &spec.FilterNode{Op: spec.FilterAnd, Children: []spec.FilterNode{
		{Op: spec.FilterOr, Children: []spec.FilterNode{
			{Op: spec.FilterTerms, Attr: "label_ids", AnyOf: []any{int64(5)}},
			{Op: spec.FilterTerms, Attr: "label_ids", AnyOf: []any{int64(6)}},
		}},
		{Op: spec.FilterNot, Children: []spec.FilterNode{{Op: spec.FilterTerms, Attr: "tag_ids", AnyOf: []any{int64(9)}}}},
		{Op: spec.FilterRange, Attr: "released_ord", Gte: i64(20150101)},
		{Op: spec.FilterRange, Attr: "released_ord", Lte: i64(20191231)},
		{Op: spec.FilterRange, Attr: "playtime", Gte: i64(600)},
		{Op: spec.FilterTerms, Attr: "olang", AnyOf: []any{"zh-Hans"}},
	}}, sf.Tree)
}

func TestFilterSearchWithoutABodyIsTheSearchLane(t *testing.T) {
	app, got := filterSearchApp(t)
	status, raw := postFilterSearch(t, app, "?page=2", ``)
	require.Equal(t, http.StatusOK, status, string(raw))
	require.Len(t, *got, 1)
	require.Nil(t, (*got)[0].Tree)
	require.Equal(t, 2, (*got)[0].Page)
}

func TestFilterSearchRefusesBadTrees(t *testing.T) {
	deep := `{"tag_id":"1"}`
	for range worksFilterMaxDepth {
		deep = `{"not":` + deep + `}`
	}
	many := func(n int) string {
		leaves := make([]string, n)
		for i := range leaves {
			leaves[i] = `{"tag_id":"1"}`
		}
		return strings.Join(leaves, ",")
	}
	cases := []struct {
		name, body, pointer, reason string
	}{
		{"empty node", `{"filter":{}}`, "/filter", problem.ReasonRequired},
		{"two keys", `{"filter":{"tag_id":"1","company_id":"2"}}`, "/filter", problem.ReasonInconsistentWith},
		{"nested empty", `{"filter":{"and":[{"tag_id":"1"},{"or":[{}]}]}}`, "/filter/and/1/or/0", problem.ReasonRequired},
		{"too deep", `{"filter":` + deep + `}`, "/filter/not/not/not/not/not", problem.ReasonOutOfRange},
		{"too many leaves", `{"filter":{"and":[{"or":[` + many(60) + `]},{"or":[` + many(41) + `]}]}}`, "/filter/and/1/or/40", problem.ReasonTooManyItems},
		{"zero id", `{"filter":{"not":{"series_id":"0"}}}`, "/filter/not/series_id", problem.ReasonInvalidFormat},
	}
	app, got := filterSearchApp(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, raw := postFilterSearch(t, app, "", tc.body)
			require.Equal(t, http.StatusUnprocessableEntity, status, string(raw))
			var p problem.Problem
			require.NoError(t, json.Unmarshal(raw, &p))
			require.Equal(t, problem.CodeValidationFailed, p.Code)
			require.Len(t, p.Errors, 1)
			require.Equal(t, tc.pointer, p.Errors[0].Pointer)
			require.Equal(t, tc.reason, p.Errors[0].Reason)
		})
	}
	status, raw := postFilterSearch(t, app, "", `{"filter":{"released_after":"2015-13-01"}}`)
	require.Equal(t, http.StatusUnprocessableEntity, status, string(raw))
	require.Empty(t, *got, "no refused tree reaches the index")
}

func TestFilterSearchRefusesTheLanesTheIndexCannotServe(t *testing.T) {
	app, got := filterSearchApp(t)
	for query, param := range map[string]string{
		"?ids=1,2":                  "ids",
		"?refs=vndb:v17":            "refs",
		"?site=kungal":              "site",
		"?site=kungal&owner_uid=12": "owner_uid",
	} {
		status, raw := postFilterSearch(t, app, query, `{"filter":{"tag_id":"1"}}`)
		require.Equal(t, http.StatusBadRequest, status, query+" "+string(raw))
		var p problem.Problem
		require.NoError(t, json.Unmarshal(raw, &p))
		require.Equal(t, param, p.Errors[0].Parameter, query)
	}
	require.Empty(t, *got)
}

func TestFilterTagTreeExpandsAndFallsBackToItsRoot(t *testing.T) {
	n := WorksFilterNode{Or: []WorksFilterNode{{TagTree: "10"}, {TagTree: "99"}}}
	require.Equal(t, spec.FilterNode{Op: spec.FilterOr, Children: []spec.FilterNode{
		{Op: spec.FilterTerms, Attr: "tag_ids", AnyOf: []any{int64(10), int64(11), int64(12)}},
		{Op: spec.FilterTerms, Attr: "tag_ids", AnyOf: []any{int64(99)}},
	}}, n.compile(map[int64][]int64{10: {10, 11, 12}}))
}
