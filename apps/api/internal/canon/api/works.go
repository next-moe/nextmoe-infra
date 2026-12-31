package api

import (
	"context"
	"net/http"
	"slices"
	"sort"

	"api/internal/canon/store"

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
			w, err := a.st.WorkByID(ctx, in.ID)
			if err := a.gone(ctx, "work", in.ID, err); err != nil {
				return nil, err
			}
			out, err := a.shapeWorks(ctx, []store.Work{w})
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
			var ws []store.Work
			if ids != nil {
				ws, err = a.st.WorksByIDs(ctx, ids, in.Medium)
			} else {
				after, cerr := decodeCursor(in.Cursor)
				if cerr != nil {
					return nil, cerr
				}
				ws, err = a.st.WorksPage(ctx, after, in.Medium, int64(in.Limit)+1)
			}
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

func workIDs(ws []store.Work) []int64 { return idsOf(ws, func(w store.Work) int64 { return w.ID }) }

func (a *API) shapeWorks(ctx context.Context, ws []store.Work) ([]Work, error) {
	ids := workIDs(ws)
	titles, err := a.st.TitlesOfWorks(ctx, ids)
	if err != nil {
		return nil, err
	}
	books, err := a.st.BooksOfWorks(ctx, ids)
	if err != nil {
		return nil, err
	}
	allParts, err := a.st.PartsOfWorks(ctx, ids)
	if err != nil {
		return nil, err
	}
	credits, err := a.st.CreditsOn(ctx, ids, idsOf(allParts, func(p store.WorkPart) int64 { return p.ID }), nil)
	if err != nil {
		return nil, err
	}
	contents, err := a.st.PartReleasesOfWorks(ctx, ids)
	if err != nil {
		return nil, err
	}
	byPart := map[int64][]int64{}
	var relIDs []int64
	for _, c := range contents {
		byPart[c.PartID] = append(byPart[c.PartID], c.ReleaseID)
		relIDs = append(relIDs, c.ReleaseID)
	}
	covers, err := a.partCovers(ctx, relIDs)
	if err != nil {
		return nil, err
	}
	quiet, err := a.st.SilencedSynopses(ctx, ids)
	if err != nil {
		return nil, err
	}
	titlesOf := groupBy(titles, func(t store.TitlesOfWorksRow) int64 { return t.WorkID })
	bookOf := groupBy(books, func(b store.BooksOfWorksRow) int64 { return b.WorkID })
	partsOf := groupBy(allParts, func(p store.WorkPart) int64 { return p.WorkID })
	creditsOf := creditsBy(credits, func(c store.CreditsOnRow) *int64 { return c.WorkID })
	partCredits := creditsBy(credits, func(c store.CreditsOnRow) *int64 { return c.PartID })
	out := make([]Work, 0, len(ws))
	for _, w := range ws {
		v := Work{ID: id(w.ID), Medium: w.Medium, Status: w.Status, ContentRating: w.ContentRating, DisplaySafety: w.DisplaySafety, Olang: store.Text(w.Olang),
			Titles: []Title{}, Synopses: []Synopsis{}, Parts: []Part{}, Credits: shapeCredits(creditsOf[w.ID]), UpdatedAt: w.UpdatedAt}
		for _, t := range titlesOf[w.ID] {
			v.Titles = append(v.Titles, Title{Text: t.Text, Lang: t.Lang, Kind: t.Kind, IsMachine: t.Machine})
		}
		if text := store.Text(w.Synopsis); text != "" && !slices.Contains(quiet, w.ID) {
			v.Synopses = append(v.Synopses, Synopsis{Text: text, Lang: v.Olang})
		}
		for _, b := range bookOf[w.ID] {
			v.Book = &BookWork{Category: b.Category}
		}
		var fallback *Image
		for _, p := range orderParts(partsOf[w.ID]) {
			rel := []string{}
			for _, r := range byPart[p.ID] {
				rel = append(rel, id(r))
				if c, ok := covers[r]; ok && v.Cover == nil {
					if c.lang == v.Olang {
						v.Cover = c.image
					} else if fallback == nil {
						fallback = c.image
					}
				}
			}
			v.Parts = append(v.Parts, Part{ID: id(p.ID), ParentID: idp(p.ParentID), Kind: p.Kind, Ordinal: p.Ordinal,
				Label: store.Text(p.Label), Subtitle: store.Text(p.Subtitle), Released: p.Released, ReleaseIDs: rel, Credits: shapeCredits(partCredits[p.ID])})
		}
		if v.Cover == nil {
			v.Cover = fallback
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
	rs, err := a.st.CoversOfReleases(ctx, relIDs)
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
func orderParts(parts []store.WorkPart) []store.WorkPart {
	var numbered, loose []store.WorkPart
	for _, p := range parts {
		if p.Ordinal != nil {
			numbered = append(numbered, p)
		} else {
			loose = append(loose, p)
		}
	}
	sort.SliceStable(numbered, func(i, j int) bool { return *numbered[i].Ordinal < *numbered[j].Ordinal })
	sort.SliceStable(loose, func(i, j int) bool { return releasedKey(loose[i]) < releasedKey(loose[j]) })
	out := make([]store.WorkPart, 0, len(parts))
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

func releasedKey(p store.WorkPart) string {
	if p.Released == nil || *p.Released == "unknown" {
		return "~"
	}
	return *p.Released
}
