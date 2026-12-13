package osengine

import "api/internal/platform/catalog/search/spec"

func filterClauses(f spec.WorksFilter) []any {
	var clauses []any
	if f.DocID != "" {
		clauses = append(clauses, termClause("id", f.DocID))
	}
	if f.ContentRatingNot != nil {
		clauses = append(clauses, mustNotTerm("content_rating", *f.ContentRatingNot))
	}
	if f.ContentRating != nil {
		clauses = append(clauses, termClause("content_rating", *f.ContentRating))
	}
	if f.Claimed != nil {
		clauses = append(clauses, termClause("claimed", *f.Claimed))
	}
	if len(f.ClaimStates) > 0 {
		clauses = append(clauses, termsClause("claim_state", f.ClaimStates))
	}
	if f.ClaimStateNot != "" {
		clauses = append(clauses, mustNotTerm("claim_state", f.ClaimStateNot))
	}
	if len(f.DisplayLimits) > 0 {
		clauses = append(clauses, termsClause("content_limit", f.DisplayLimits))
	}
	for _, id := range f.TagIDs {
		clauses = append(clauses, termClause("tag_ids", id))
	}
	if len(f.ExcludeTagIDs) > 0 {
		clauses = append(clauses, map[string]any{
			"bool": map[string]any{"must_not": termsClause("tag_ids", f.ExcludeTagIDs)},
		})
	}
	if f.LabelID > 0 {
		clauses = append(clauses, termClause("label_ids", f.LabelID))
	}
	if f.EngineID > 0 {
		clauses = append(clauses, termClause("engine_ids", f.EngineID))
	}
	if f.SeriesID > 0 {
		clauses = append(clauses, termClause("series_ids", f.SeriesID))
	}
	if f.Platform != "" {
		clauses = append(clauses, termClause("platforms", f.Platform))
	}
	if f.ReleasedAfter > 0 || f.ReleasedBefore > 0 {
		rng := map[string]any{}
		if f.ReleasedAfter > 0 {
			rng["gte"] = f.ReleasedAfter
		}
		if f.ReleasedBefore > 0 {
			rng["lte"] = f.ReleasedBefore
		}
		clauses = append(clauses, map[string]any{
			"range": map[string]any{"released_ord": rng},
		})
	}
	if c := olangClause(f.OLang); c != nil {
		clauses = append(clauses, c)
	}
	if f.Tree != nil {
		clauses = append(clauses, treeClause(*f.Tree))
	}
	return clauses
}

func treeClause(n spec.FilterNode) map[string]any {
	children := func() []any {
		out := make([]any, 0, len(n.Children))
		for _, c := range n.Children {
			out = append(out, treeClause(c))
		}
		return out
	}
	switch n.Op {
	case spec.FilterAnd:
		return map[string]any{"bool": map[string]any{"filter": children()}}
	case spec.FilterOr:
		return map[string]any{"bool": map[string]any{"should": children(), "minimum_should_match": 1}}
	case spec.FilterNot:
		return map[string]any{"bool": map[string]any{"must_not": children()}}
	case spec.FilterRange:
		rng := map[string]any{}
		if n.Gte != nil {
			rng["gte"] = *n.Gte
		}
		if n.Lte != nil {
			rng["lte"] = *n.Lte
		}
		return map[string]any{"range": map[string]any{n.Attr: rng}}
	default:
		return termsClause(n.Attr, n.AnyOf)
	}
}

func olangClause(o spec.OLang) any {
	switch {
	case o.All:
		return nil
	case len(o.Values) > 0:
		return termsClause("olang", o.Values)
	default:
		return map[string]any{
			"bool": map[string]any{
				"should": []any{
					termClause("olang", "ja"),
					map[string]any{"prefix": map[string]any{"olang": "zh"}},
				},
				"minimum_should_match": 1,
			},
		}
	}
}

func termClause(field string, value any) map[string]any {
	return map[string]any{"term": map[string]any{field: value}}
}

func termsClause(field string, values any) map[string]any {
	return map[string]any{"terms": map[string]any{field: values}}
}

func mustNotTerm(field string, value any) map[string]any {
	return map[string]any{
		"bool": map[string]any{
			"must_not": map[string]any{
				"term": map[string]any{field: value},
			},
		},
	}
}
