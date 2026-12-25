package api

import (
	"context"
	"net/http"

	"api/internal/canon/ent"
	"api/internal/canon/ent/bookrelease"
	"api/internal/canon/ent/predicate"
	"api/internal/canon/ent/release"

	"entgo.io/ent/dialect/sql"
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
			r, err := a.releaseQuery().Where(release.ID(in.ID)).Only(ctx)
			if err := a.gone(ctx, "release", in.ID, err); err != nil {
				return nil, err
			}
			covers, err := a.hosted(ctx, []string{r.CoverImage})
			if err != nil {
				return nil, err
			}
			return &ReleaseOutput{Body: shapeRelease(r, covers)}, nil
		})
	huma.Register(h, huma.Operation{OperationID: "listReleases", Method: http.MethodGet, Path: "/v3/catalog/releases",
		Summary: "Find releases by ISBN, JAN, ids or release date", Tags: []string{"releases"}, Errors: []int{http.StatusBadRequest}},
		func(ctx context.Context, in *ReleaseListInput) (*ReleaseListOutput, error) {
			q := a.releaseQuery()
			limit, ranged := maxBatch, false
			switch {
			case in.ISBN != "":
				q = q.Where(release.HasBookWith(bookrelease.Isbn13(digits(in.ISBN))))
			case in.JAN != "":
				q = q.Where(release.HasBookWith(bookrelease.Jan(digits(in.JAN))))
			case in.IDs != "":
				ids, err := parseIDs(in.IDs)
				if err != nil {
					return nil, err
				}
				q = q.Where(release.IDIn(ids...))
			case in.ReleasedFrom != "" && in.ReleasedTo != "":
				after, err := decodeCursor(in.Cursor)
				if err != nil {
					return nil, err
				}
				q = q.Where(release.IDGT(after), releasedWithin(in.ReleasedFrom, in.ReleasedTo)).Order(ent.Asc(release.FieldID))
				if in.Medium != "" {
					q = q.Where(ofMedium(in.Medium))
				}
				limit, ranged = in.Limit+1, true
			default:
				return nil, huma.Error400BadRequest("give isbn=, jan=, ids=, or released_from= and released_to=")
			}
			rs, err := q.Limit(limit).All(ctx)
			if err != nil {
				return nil, err
			}
			next := ""
			if ranged && len(rs) > in.Limit {
				rs = rs[:in.Limit]
				next = encodeCursor(rs[len(rs)-1].ID)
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
			covers, err := a.hosted(ctx, hashes)
			if err != nil {
				return nil, err
			}
			out := ReleaseList{Items: []Release{}, NextCursor: next}
			for _, r := range rs {
				if !gone[r.ID] {
					out.Items = append(out.Items, shapeRelease(r, covers))
				}
			}
			return &ReleaseListOutput{Body: out}, nil
		})
}

// releasedWithin compares dates at the precision each is stated in: 「2016-12」
// falls inside 2016-12-01 to 2016-12-31, which it would not as plain text.
func releasedWithin(from, to string) predicate.Release {
	return func(s *sql.Selector) {
		c := s.C(release.FieldReleased)
		s.Where(sql.P(func(b *sql.Builder) {
			b.WriteString(c + " <> 'unknown' AND " + c + " >= left(").Arg(from).WriteString(", length(" + c + ")) AND left(" + c + ", length(").Arg(to).WriteString(")) <= ").Arg(to)
		}))
	}
}

func ofMedium(medium string) predicate.Release {
	return func(s *sql.Selector) {
		s.Where(sql.P(func(b *sql.Builder) {
			b.WriteString("EXISTS (SELECT 1 FROM canon.release_content c JOIN canon.work w ON w.id = c.work_id WHERE c.release_id = " + s.C(release.FieldID) + " AND w.medium = ").Arg(medium).WriteString(")")
		}))
	}
}

func (a *API) releaseQuery() *ent.ReleaseQuery {
	return a.client.Release.Query().WithBook().WithContents()
}

func shapeRelease(r *ent.Release, covers map[string]*Image) Release {
	out := Release{ID: id(r.ID), Lang: r.Lang, EditionKind: r.EditionKind, Format: r.Format, Released: r.Released,
		ReleaseStatus: r.ReleaseStatus, OfficialURL: r.OfficialURL, Cover: covers[r.CoverImage], Contents: []Content{}, UpdatedAt: r.UpdatedAt}
	if b := r.Edges.Book; b != nil {
		out.Book = &BookRelease{ISBN13: b.Isbn13, JAN: b.Jan, LabelNumber: b.LabelNumber, Pages: b.Pages,
			PublisherID: idp(b.PublisherID), LabelID: idp(b.LabelID)}
	}
	for _, c := range r.Edges.Contents {
		out.Contents = append(out.Contents, Content{WorkID: id(c.WorkID), PartID: idp(c.PartID), Portion: c.Portion})
	}
	return out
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
