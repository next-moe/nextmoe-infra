package osengine

import (
	"testing"

	"api/internal/platform/catalog/search/spec"

	"github.com/stretchr/testify/require"
)

func TestTreeClauseCompilesToNestedBool(t *testing.T) {
	after := int64(20150101)
	tree := spec.FilterNode{Op: spec.FilterAnd, Children: []spec.FilterNode{
		{Op: spec.FilterOr, Children: []spec.FilterNode{
			{Op: spec.FilterTerms, Attr: "label_ids", AnyOf: []any{int64(5)}},
			{Op: spec.FilterTerms, Attr: "tag_ids", AnyOf: []any{int64(10), int64(11)}},
		}},
		{Op: spec.FilterNot, Children: []spec.FilterNode{{Op: spec.FilterTerms, Attr: "platforms", AnyOf: []any{"win"}}}},
		{Op: spec.FilterRange, Attr: "released_ord", Gte: &after},
	}}
	got := filterClauses(spec.WorksFilter{OLang: spec.OLang{All: true}, Platform: "and", Tree: &tree})
	want := []any{
		map[string]any{"term": map[string]any{"platforms": "and"}},
		map[string]any{"bool": map[string]any{"filter": []any{
			map[string]any{"bool": map[string]any{"should": []any{
				map[string]any{"terms": map[string]any{"label_ids": []any{5}}},
				map[string]any{"terms": map[string]any{"tag_ids": []any{10, 11}}},
			}, "minimum_should_match": 1}},
			map[string]any{"bool": map[string]any{"must_not": []any{
				map[string]any{"terms": map[string]any{"platforms": []any{"win"}}},
			}}},
			map[string]any{"range": map[string]any{"released_ord": map[string]any{"gte": 20150101}}},
		}}},
	}
	require.JSONEq(t, canonJSON(t, want), canonJSON(t, got))
}
