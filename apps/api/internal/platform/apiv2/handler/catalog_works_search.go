package handler

import (
	"cmp"
	"context"
	"net/http"
	"strconv"
	"time"

	"api/internal/platform/apiv2/collect"
	"api/internal/platform/apiv2/problem"
	"api/internal/platform/apiv2/repr"
	"api/internal/platform/catalog/search/spec"

	"github.com/danielgtaylor/huma/v2"
)

const (
	worksFilterMaxDepth  = 5
	worksFilterMaxLeaves = 100
)

type WorksFilterNode struct {
	And            []WorksFilterNode `json:"and,omitempty" minItems:"1" maxItems:"100" doc:"Matches a work every child matches."`
	Or             []WorksFilterNode `json:"or,omitempty" minItems:"1" maxItems:"100" doc:"Matches a work at least one child matches."`
	Not            *WorksFilterNode  `json:"not,omitempty" doc:"Matches a work the child does not match."`
	TagID          string            `json:"tag_id,omitempty" maxLength:"20" pattern:"^[0-9]+$" doc:"Canonical tag id. Matches a work carrying the tag, from any source and at any spoiler level."`
	TagTree        string            `json:"tag_tree,omitempty" maxLength:"20" pattern:"^[0-9]+$" doc:"Canonical tag id. As tag_id, and also matches a work carrying any tag below it in the tag hierarchy (Tag.descendant_count counts them)."`
	CompanyID      string            `json:"company_id,omitempty" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog company id, exactly: company_rollup has no equivalent here."`
	SeriesID       string            `json:"series_id,omitempty" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog series id."`
	EngineID       string            `json:"engine_id,omitempty" maxLength:"20" pattern:"^[0-9]+$" doc:"Catalog engine id."`
	Platform       string            `json:"platform,omitempty" maxLength:"16" pattern:"^[a-z0-9]+$" doc:"Platform token, as the platform parameter. Open vocabulary; unknown values match nothing."`
	OLang          string            `json:"olang,omitempty" maxLength:"32" format:"bcp47" doc:"Original language, an exact BCP-47 tag such as ja or zh-Hans. Open vocabulary; unknown values match nothing."`
	ReleasedAfter  string            `json:"released_after,omitempty" maxLength:"10" format:"date" doc:"YYYY-MM-DD inclusive, on each work's release_date. A work with no release date never matches."`
	ReleasedBefore string            `json:"released_before,omitempty" maxLength:"10" format:"date" doc:"YYYY-MM-DD inclusive, on each work's release_date. A work with no release date never matches."`
	PlaytimeMin    *int64            `json:"playtime_min,omitempty" minimum:"0" doc:"Minutes, inclusive. A work with no recorded playtime never matches."`
	PlaytimeMax    *int64            `json:"playtime_max,omitempty" minimum:"0" doc:"Minutes, inclusive. A work with no recorded playtime never matches."`
}

type WorksSearchBody struct {
	Filter *WorksFilterNode `json:"filter,omitempty" doc:"The boolean filter. Absent matches every work the query parameters match."`
}

type searchWorksInput struct {
	ListWorksInput
	Body *WorksSearchBody
}

func registerWorksSearch(api huma.API, cat *Catalog) {
	huma.Register(api, huma.Operation{
		OperationID: "searchCatalogWorks",
		Method:      http.MethodPost,
		Path:        "/v2/catalog/works/search",
		Summary:     "Search catalog works with a boolean filter",
		Description: "The works collection with an AND/OR/NOT filter in the body. filter is a tree: every node is an object with exactly one key, either and, or (arrays of nodes), not (one node), or a leaf: " +
			"tag_id, tag_tree, company_id, series_id, engine_id, platform, olang, released_after, released_before, playtime_min, playtime_max. A range is two sibling leaves under and. " +
			"The tree is ANDed with every query parameter, which mean what they mean on GET /v2/catalog/works, and with the same nsfw and ban gates, so a filter only narrows what that GET would answer. " +
			"At most " + strconv.Itoa(worksFilterMaxDepth) + " levels and " + strconv.Itoa(worksFilterMaxLeaves) + " leaves; a node that breaks a rule is 422 VALIDATION_FAILED with a JSON pointer to it. " +
			"This operation always reads the search index: sort defaults to relevance with q= and to popularity without it. " +
			"next_cursor carries only the page number, so send the same body with it, or use page=. ids=, refs=, owner_uid= and site= are refused. " +
			"Anonymous calls are allowed and limited per IP address, as on GET /v2/catalog/works. " + includeDoc(collect.WorkListSpec()),
		Tags:               []string{"catalog"},
		Errors:             collectionErrors(http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity, http.StatusServiceUnavailable),
		SkipValidateParams: true,
	}, filterSearchWorks(cat))
}

func filterSearchWorks(cat *Catalog) func(context.Context, *searchWorksInput) (*listWorksOutput, error) {
	return func(ctx context.Context, in *searchWorksInput) (*listWorksOutput, error) {
		if in == nil {
			in = &searchWorksInput{}
		}
		if cat == nil || cat.Public == nil {
			return nil, withIdent(ctx, problem.New(problem.CodeServiceUnavailable, "", "", "works collection is not bound."))
		}
		q, filt, perr := cat.parseWorksRequest(ctx, &in.ListWorksInput)
		if perr != nil {
			return nil, withIdent(ctx, perr)
		}
		if q.Batch {
			name := "ids"
			if in.Refs != "" {
				name = "refs"
			}
			p := problem.New(problem.CodeMutuallyExclusiveParameters, "", "", name+"= cannot be combined with a filter search.")
			p.Errors = []problem.FieldError{{Parameter: name, Reason: problem.ReasonNotAllowedValue, Detail: "use GET /v2/catalog/works for the batch lane"}}
			return nil, withIdent(ctx, p)
		}
		filt.Search = true
		if in.Body != nil && in.Body.Filter != nil {
			var chk worksFilterCheck
			if p := chk.walk(in.Body.Filter, "/filter", 1); p != nil {
				return nil, withIdent(ctx, p)
			}
			subtrees, err := cat.Public.TagSubtrees(ctx, chk.tagTrees)
			if err != nil {
				return nil, catalogErr(ctx, err)
			}
			tree := in.Body.Filter.compile(subtrees)
			filt.Tree = &tree
		}
		page, err := cat.ListWorksFiltered(ctx, q, filt)
		if err != nil {
			return nil, catalogErr(ctx, err)
		}
		return &listWorksOutput{Body: page}, nil
	}
}

type worksFilterCheck struct {
	leaves   int
	tagTrees []int64
}

func (n *WorksFilterNode) keys() []string {
	var out []string
	add := func(set bool, key string) {
		if set {
			out = append(out, key)
		}
	}
	add(n.And != nil, "and")
	add(n.Or != nil, "or")
	add(n.Not != nil, "not")
	add(n.TagID != "", "tag_id")
	add(n.TagTree != "", "tag_tree")
	add(n.CompanyID != "", "company_id")
	add(n.SeriesID != "", "series_id")
	add(n.EngineID != "", "engine_id")
	add(n.Platform != "", "platform")
	add(n.OLang != "", "olang")
	add(n.ReleasedAfter != "", "released_after")
	add(n.ReleasedBefore != "", "released_before")
	add(n.PlaytimeMin != nil, "playtime_min")
	add(n.PlaytimeMax != nil, "playtime_max")
	return out
}

func filterProblem(pointer, reason, detail string) *problem.Problem {
	p := problem.New(problem.CodeValidationFailed, "", "", "the filter is not a valid tree.")
	p.Errors = []problem.FieldError{{Pointer: pointer, Reason: reason, Detail: detail}}
	return p
}

func (c *worksFilterCheck) walk(n *WorksFilterNode, ptr string, depth int) *problem.Problem {
	if depth > worksFilterMaxDepth {
		p := filterProblem(ptr, problem.ReasonOutOfRange, "the filter nests at most "+strconv.Itoa(worksFilterMaxDepth)+" levels")
		p.Errors[0].Params = &problem.FieldParams{Maximum: problem.Ptr(float64(worksFilterMaxDepth))}
		return p
	}
	keys := n.keys()
	switch len(keys) {
	case 0:
		return filterProblem(ptr, problem.ReasonRequired, "a filter node needs exactly one key")
	case 1:
	default:
		return filterProblem(ptr, problem.ReasonInconsistentWith, "a filter node takes exactly one key, this one has "+keys[0]+" and "+keys[1]+"; wrap them in and or or")
	}
	switch {
	case n.And != nil || n.Or != nil:
		children := n.And
		if n.Or != nil {
			children = n.Or
		}
		for i := range children {
			if p := c.walk(&children[i], ptr+"/"+keys[0]+"/"+strconv.Itoa(i), depth+1); p != nil {
				return p
			}
		}
		return nil
	case n.Not != nil:
		return c.walk(n.Not, ptr+"/not", depth+1)
	}
	c.leaves++
	if c.leaves > worksFilterMaxLeaves {
		p := filterProblem(ptr, problem.ReasonTooManyItems, "the filter has at most "+strconv.Itoa(worksFilterMaxLeaves)+" leaves")
		p.Errors[0].Params = &problem.FieldParams{MaxItems: problem.Ptr(worksFilterMaxLeaves)}
		return p
	}
	leafPtr := ptr + "/" + keys[0]
	switch {
	case n.TagID != "", n.CompanyID != "", n.SeriesID != "", n.EngineID != "":
		if filterID(cmp.Or(n.TagID, n.CompanyID, n.SeriesID, n.EngineID)) <= 0 {
			return filterProblem(leafPtr, problem.ReasonInvalidFormat, "must be a decimal catalog id")
		}
	case n.TagTree != "":
		id := filterID(n.TagTree)
		if id <= 0 {
			return filterProblem(leafPtr, problem.ReasonInvalidFormat, "must be a decimal catalog id")
		}
		c.tagTrees = append(c.tagTrees, id)
	case n.ReleasedAfter != "", n.ReleasedBefore != "":
		if filterDate(cmp.Or(n.ReleasedAfter, n.ReleasedBefore)) == nil {
			return filterProblem(leafPtr, problem.ReasonInvalidFormat, "must be YYYY-MM-DD")
		}
	}
	return nil
}

func filterID(raw string) int64 {
	n, ok := repr.ParseID(raw)
	if !ok {
		return 0
	}
	return n
}

func filterDate(raw string) *int64 {
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil
	}
	ord := int64(t.Year())*10000 + int64(t.Month())*100 + int64(t.Day())
	return &ord
}

func (n *WorksFilterNode) compile(tagTrees map[int64][]int64) spec.FilterNode {
	group := func(op spec.FilterOp, nodes []WorksFilterNode) spec.FilterNode {
		out := spec.FilterNode{Op: op, Children: make([]spec.FilterNode, 0, len(nodes))}
		for i := range nodes {
			out.Children = append(out.Children, nodes[i].compile(tagTrees))
		}
		return out
	}
	terms := func(attr string, values ...any) spec.FilterNode {
		return spec.FilterNode{Op: spec.FilterTerms, Attr: attr, AnyOf: values}
	}
	switch {
	case n.And != nil:
		return group(spec.FilterAnd, n.And)
	case n.Or != nil:
		return group(spec.FilterOr, n.Or)
	case n.Not != nil:
		return spec.FilterNode{Op: spec.FilterNot, Children: []spec.FilterNode{n.Not.compile(tagTrees)}}
	case n.TagID != "":
		return terms("tag_ids", filterID(n.TagID))
	case n.TagTree != "":
		root := filterID(n.TagTree)
		ids := tagTrees[root]
		if len(ids) == 0 {
			ids = []int64{root}
		}
		values := make([]any, 0, len(ids))
		for _, id := range ids {
			values = append(values, id)
		}
		return terms("tag_ids", values...)
	case n.CompanyID != "":
		return terms("label_ids", filterID(n.CompanyID))
	case n.SeriesID != "":
		return terms("series_ids", filterID(n.SeriesID))
	case n.EngineID != "":
		return terms("engine_ids", filterID(n.EngineID))
	case n.Platform != "":
		return terms("platforms", n.Platform)
	case n.OLang != "":
		return terms("olang", n.OLang)
	case n.ReleasedAfter != "":
		return spec.FilterNode{Op: spec.FilterRange, Attr: "released_ord", Gte: filterDate(n.ReleasedAfter)}
	case n.ReleasedBefore != "":
		return spec.FilterNode{Op: spec.FilterRange, Attr: "released_ord", Lte: filterDate(n.ReleasedBefore)}
	case n.PlaytimeMin != nil:
		return spec.FilterNode{Op: spec.FilterRange, Attr: "playtime", Gte: n.PlaytimeMin}
	default:
		return spec.FilterNode{Op: spec.FilterRange, Attr: "playtime", Lte: n.PlaytimeMax}
	}
}
