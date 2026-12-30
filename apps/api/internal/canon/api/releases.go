package api

import (
	"context"
	"net/http"
	"slices"

	"api/internal/canon/store"

	"github.com/danielgtaylor/huma/v2"
)

type ReleaseOutput struct{ Body Release }

type ReleaseListInput struct {
	ISBN string `query:"isbn" doc:"ISBN-13, hyphens allowed."`
	JAN  string `query:"jan"`
	IDs  string `query:"ids" doc:"Comma-separated ids, at most 100; does not paginate."`

	ReleasedFrom string `query:"released_from" pattern:"^[0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?$" doc:"First day, month or year of a range; give released_to too. A release dated only by month or year is in every range that touches it."`
	ReleasedTo   string `query:"released_to" pattern:"^[0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?$" doc:"Last day, month or year of the range, included."`
	Medium       string `query:"medium" enum:"game,novel,manga,anime,audio," doc:"Only for a range: releases of works of this medium."`
	Cursor       string `query:"cursor" doc:"Only for a range."`
	Limit        int    `query:"limit" minimum:"1" maximum:"100" default:"100" doc:"Only for a range."`
}

type ReleaseList struct {
	Items      []Release `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty" doc:"Only for a range, which comes in id order, not by date."`
}

type ReleaseListOutput struct{ Body ReleaseList }

func (a *API) releases(h huma.API) {
	huma.Register(h, huma.Operation{OperationID: "getRelease", Method: http.MethodGet, Path: "/v3/catalog/releases/{id}",
		Summary: "Get one release", Tags: []string{"releases"}, Errors: []int{http.StatusNotFound, http.StatusGone}},
		func(ctx context.Context, in *IDInput) (*ReleaseOutput, error) {
			r, err := a.st.ReleaseByID(ctx, in.ID)
			if err := a.gone(ctx, "release", in.ID, err); err != nil {
				return nil, err
			}
			out, err := a.shapeReleases(ctx, []store.Release{r})
			if err != nil {
				return nil, err
			}
			return &ReleaseOutput{Body: out[0]}, nil
		})
	huma.Register(h, huma.Operation{OperationID: "listReleases", Method: http.MethodGet, Path: "/v3/catalog/releases",
		Summary: "Find releases by ISBN, JAN, ids or release date", Tags: []string{"releases"}, Errors: []int{http.StatusBadRequest}},
		func(ctx context.Context, in *ReleaseListInput) (*ReleaseListOutput, error) {
			var rs []store.Release
			var err error
			ranged := false
			switch {
			case in.ISBN != "":
				rs, err = a.st.ReleasesByISBN(ctx, digits(in.ISBN), maxBatch)
			case in.JAN != "":
				rs, err = a.st.ReleasesByJAN(ctx, digits(in.JAN), maxBatch)
			case in.IDs != "":
				ids, perr := parseIDs(in.IDs)
				if perr != nil {
					return nil, perr
				}
				rs, err = a.st.ReleasesByIDs(ctx, ids, maxBatch)
			case in.ReleasedFrom != "" && in.ReleasedTo != "":
				after, cerr := decodeCursor(in.Cursor)
				if cerr != nil {
					return nil, cerr
				}
				ranged = true
				limit := int64(in.Limit) + 1
				if in.Medium == "" {
					rs, err = a.st.ReleasesWithin(ctx, store.ReleasesWithinParams{After: after, ReleasedFrom: in.ReleasedFrom, ReleasedTo: in.ReleasedTo, MaxRows: limit})
				} else {
					rs, err = a.st.ReleasesOfMediumWithin(ctx, store.ReleasesOfMediumWithinParams{After: after, ReleasedFrom: in.ReleasedFrom,
						ReleasedTo: in.ReleasedTo, Medium: in.Medium, MaxRows: limit})
				}
			default:
				return nil, huma.Error400BadRequest("give isbn=, jan=, ids=, or released_from= and released_to=")
			}
			if err != nil {
				return nil, err
			}
			next := ""
			if ranged && len(rs) > in.Limit {
				rs = rs[:in.Limit]
				next = encodeCursor(rs[len(rs)-1].ID)
			}
			gone, err := a.goneSet(ctx, "release", idsOf(rs, func(r store.Release) int64 { return r.ID }))
			if err != nil {
				return nil, err
			}
			rs = slices.DeleteFunc(rs, func(r store.Release) bool { return gone[r.ID] })
			items, err := a.shapeReleases(ctx, rs)
			if err != nil {
				return nil, err
			}
			return &ReleaseListOutput{Body: ReleaseList{Items: items, NextCursor: next}}, nil
		})
}

func (a *API) shapeReleases(ctx context.Context, rs []store.Release) ([]Release, error) {
	ids := idsOf(rs, func(r store.Release) int64 { return r.ID })
	hashes := make([]string, len(rs))
	for i, r := range rs {
		hashes[i] = store.Text(r.CoverImage)
	}
	covers, err := a.hosted(ctx, hashes)
	if err != nil {
		return nil, err
	}
	books, err := a.st.BooksOfReleases(ctx, ids)
	if err != nil {
		return nil, err
	}
	contents, err := a.st.ContentsOfReleases(ctx, ids)
	if err != nil {
		return nil, err
	}
	credits, err := a.st.CreditsOn(ctx, nil, nil, ids)
	if err != nil {
		return nil, err
	}
	creditsOf := creditsBy(credits, func(c store.CreditsOnRow) *int64 { return c.ReleaseID })
	bookOf := groupBy(books, func(b store.BooksOfReleasesRow) int64 { return b.ReleaseID })
	contentsOf := groupBy(contents, func(c store.ContentsOfReleasesRow) int64 { return c.ReleaseID })
	out := make([]Release, 0, len(rs))
	for _, r := range rs {
		v := Release{ID: id(r.ID), Lang: r.Lang, EditionKind: r.EditionKind, Format: r.Format, Released: r.Released, ReleaseStatus: r.ReleaseStatus,
			Title: store.Text(r.Title), OfficialURL: store.Text(r.OfficialURL), Cover: covers[store.Text(r.CoverImage)], Contents: []Content{}, Credits: shapeCredits(creditsOf[r.ID]), UpdatedAt: r.UpdatedAt}
		for _, b := range bookOf[r.ID] {
			v.Book = &BookRelease{ISBN13: b.Isbn13, JAN: b.Jan, LabelNumber: store.Text(b.LabelNumber), Pages: b.Pages,
				PublisherID: idp(b.PublisherID), LabelID: idp(b.LabelID)}
		}
		for _, c := range contentsOf[r.ID] {
			v.Contents = append(v.Contents, Content{WorkID: id(c.WorkID), PartID: idp(c.PartID), Portion: c.Portion})
		}
		out = append(out, v)
	}
	return out, nil
}

func digits(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b = append(b, s[i])
		}
	}
	return string(b)
}
