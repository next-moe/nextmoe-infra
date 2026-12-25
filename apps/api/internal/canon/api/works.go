package api

import (
	"context"
	"net/http"
	"sort"

	"api/internal/canon/ent"
	"api/internal/canon/ent/credit"
	"api/internal/canon/ent/orgname"
	"api/internal/canon/ent/release"
	"api/internal/canon/ent/releasecontent"
	enttakedown "api/internal/canon/ent/takedown"
	"api/internal/canon/ent/work"

	"github.com/danielgtaylor/huma/v2"
)

type WorkOutput struct{ Body Work }

type WorkList struct {
	Items      []Work `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type WorkListInput struct {
	Medium string `query:"medium" enum:"game,novel,manga,anime,audio," doc:"Only works of this medium."`
	IDs    string `query:"ids" doc:"Comma-separated ids, at most 100; does not paginate."`
	Cursor string `query:"cursor"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"20"`
}

type WorkListOutput struct{ Body WorkList }

func (a *API) works(h huma.API) {
	huma.Register(h, huma.Operation{OperationID: "getWork", Method: http.MethodGet, Path: "/v3/catalog/works/{id}",
		Summary: "Get one work", Tags: []string{"works"}, Errors: []int{http.StatusNotFound, http.StatusGone}},
		func(ctx context.Context, in *IDInput) (*WorkOutput, error) {
			w, err := a.workQuery().Where(work.ID(in.ID)).Only(ctx)
			if err := a.gone(ctx, "work", in.ID, err); err != nil {
				return nil, err
			}
			out, err := a.shapeWorks(ctx, []*ent.Work{w})
			if err != nil {
				return nil, err
			}
			return &WorkOutput{Body: out[0]}, nil
		})
	huma.Register(h, huma.Operation{OperationID: "listWorks", Method: http.MethodGet, Path: "/v3/catalog/works",
		Summary: "List works", Tags: []string{"works"}, Errors: []int{http.StatusBadRequest}},
		func(ctx context.Context, in *WorkListInput) (*WorkListOutput, error) {
			ids, err := parseIDs(in.IDs)
			if err != nil {
				return nil, err
			}
			q := a.workQuery()
			if in.Medium != "" {
				q = q.Where(work.Medium(in.Medium))
			}
			if ids != nil {
				q = q.Where(work.IDIn(ids...))
			} else {
				after, err := decodeCursor(in.Cursor)
				if err != nil {
					return nil, err
				}
				q = q.Where(work.IDGT(after)).Order(ent.Asc(work.FieldID)).Limit(in.Limit + 1)
			}
			ws, err := q.All(ctx)
			if err != nil {
				return nil, err
			}
			next := ""
			if ids == nil && len(ws) > in.Limit {
				ws = ws[:in.Limit]
				next = encodeCursor(ws[len(ws)-1].ID)
			}
			gone, err := a.goneSet(ctx, "work", workIDs(ws))
			if err != nil {
				return nil, err
			}
			visible := ws[:0]
			for _, w := range ws {
				if !gone[w.ID] {
					visible = append(visible, w)
				}
			}
			items, err := a.shapeWorks(ctx, visible)
			if err != nil {
				return nil, err
			}
			return &WorkListOutput{Body: WorkList{Items: items, NextCursor: next}}, nil
		})
}

func (a *API) workQuery() *ent.WorkQuery {
	return a.client.Work.Query().WithTitles().WithBook().WithParts().
		WithCredits(func(q *ent.CreditQuery) {
			q.WithAlias().WithOrg(func(o *ent.OrgQuery) {
				o.WithNames(func(n *ent.OrgNameQuery) { n.Order(ent.Asc(orgname.FieldPosition), ent.Asc(orgname.FieldID)) })
			}).Order(ent.Asc(credit.FieldPosition), ent.Asc(credit.FieldID))
		})
}

func workIDs(ws []*ent.Work) []int64 {
	out := make([]int64, len(ws))
	for i, w := range ws {
		out[i] = w.ID
	}
	return out
}

func (a *API) shapeWorks(ctx context.Context, ws []*ent.Work) ([]Work, error) {
	contents, err := a.client.ReleaseContent.Query().Where(releasecontent.WorkIDIn(workIDs(ws)...)).
		Order(ent.Asc(releasecontent.FieldReleaseID)).All(ctx)
	if err != nil {
		return nil, err
	}
	byPart := map[int64][]int64{}
	var relIDs []int64
	for _, c := range contents {
		if c.PartID != nil {
			byPart[*c.PartID] = append(byPart[*c.PartID], c.ReleaseID)
			relIDs = append(relIDs, c.ReleaseID)
		}
	}
	covers, err := a.partCovers(ctx, relIDs)
	if err != nil {
		return nil, err
	}
	silenced, err := a.client.Takedown.Query().Where(enttakedown.Scope("synopsis"), enttakedown.Entity("work"),
		enttakedown.EntityIDIn(workIDs(ws)...), enttakedown.RestoredAtIsNil()).All(ctx)
	if err != nil {
		return nil, err
	}
	quiet := map[int64]bool{}
	for _, t := range silenced {
		quiet[t.EntityID] = true
	}
	out := make([]Work, 0, len(ws))
	for _, w := range ws {
		v := Work{ID: id(w.ID), Medium: w.Medium, Status: w.Status, ContentRating: w.ContentRating, DisplaySafety: w.DisplaySafety, Olang: w.Olang,
			Titles: []Title{}, Parts: []Part{}, Credits: []Credit{}, UpdatedAt: w.UpdatedAt}
		titles := w.Edges.Titles
		sort.SliceStable(titles, func(i, j int) bool { return titles[i].Position < titles[j].Position })
		for _, t := range titles {
			v.Titles = append(v.Titles, Title{Text: t.Text, Lang: t.Lang, Kind: t.Kind})
		}
		if w.Synopsis != "" && !quiet[w.ID] {
			v.Synopsis = &w.Synopsis
		}
		if b := w.Edges.Book; b != nil {
			v.Book = &BookWork{Category: b.Category}
		}
		parts := orderParts(w.Edges.Parts)
		var fallback *Image
		for _, p := range parts {
			rel := []string{}
			for _, r := range byPart[p.ID] {
				rel = append(rel, id(r))
				if c, ok := covers[r]; ok && v.Cover == nil {
					if c.lang == w.Olang {
						v.Cover = c.image
					} else if fallback == nil {
						fallback = c.image
					}
				}
			}
			v.Parts = append(v.Parts, Part{ID: id(p.ID), ParentID: idp(p.ParentID), Kind: p.Kind, Ordinal: p.Ordinal,
				Label: p.Label, Subtitle: p.Subtitle, Released: p.Released, ReleaseIDs: rel})
		}
		if v.Cover == nil {
			v.Cover = fallback
		}
		for _, c := range w.Edges.Credits {
			v.Credits = append(v.Credits, shapeCredit(c))
		}
		out = append(out, v)
	}
	return out, nil
}

type partCover struct {
	lang  string
	image *Image
}

func (a *API) partCovers(ctx context.Context, relIDs []int64) (map[int64]partCover, error) {
	out := map[int64]partCover{}
	if len(relIDs) == 0 || a.imageCDN == "" {
		return out, nil
	}
	rs, err := a.client.Release.Query().Where(release.IDIn(relIDs...), release.CoverImageNEQ("")).
		Select(release.FieldID, release.FieldLang, release.FieldCoverImage).All(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(rs))
	hashes := make([]string, len(rs))
	for i, r := range rs {
		ids[i], hashes[i] = r.ID, r.CoverImage
	}
	gone, err := a.goneSet(ctx, "release", ids)
	if err != nil {
		return nil, err
	}
	images, err := a.hosted(ctx, hashes)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if img := images[r.CoverImage]; img != nil && !gone[r.ID] {
			out[r.ID] = partCover{lang: r.Lang, image: img}
		}
	}
	return out, nil
}

// orderParts puts numbered parts in ordinal order and each part that prints no
// number before the first numbered part released after it (R4.4), so an
// unnumbered first volume leads instead of trailing the series.
func orderParts(parts []*ent.WorkPart) []*ent.WorkPart {
	var numbered, loose []*ent.WorkPart
	for _, p := range parts {
		if p.Ordinal != nil {
			numbered = append(numbered, p)
		} else {
			loose = append(loose, p)
		}
	}
	sort.SliceStable(numbered, func(i, j int) bool { return *numbered[i].Ordinal < *numbered[j].Ordinal })
	sort.SliceStable(loose, func(i, j int) bool { return releasedKey(loose[i]) < releasedKey(loose[j]) })
	out := make([]*ent.WorkPart, 0, len(parts))
	l := 0
	for _, n := range numbered {
		for l < len(loose) && releasedKey(loose[l]) <= releasedKey(n) {
			out = append(out, loose[l])
			l++
		}
		out = append(out, n)
	}
	return append(out, loose[l:]...)
}

func releasedKey(p *ent.WorkPart) string {
	if p.Released == nil || *p.Released == "unknown" {
		return "~"
	}
	return *p.Released
}
