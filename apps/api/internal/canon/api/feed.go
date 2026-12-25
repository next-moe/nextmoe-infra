package api

import (
	"context"
	"net/http"
	"time"

	"api/internal/canon/ent"
	"api/internal/canon/ent/revision"
	"api/internal/canon/ent/work"
	"api/internal/canon/identity"

	"github.com/danielgtaylor/huma/v2"
)

type ChangesInput struct {
	Cursor string `query:"cursor" doc:"next_cursor of the previous page; empty starts from the beginning."`
	Entity string `query:"entity" enum:"work,work_part,release,person,org," doc:"Only changes shown on this kind of entity."`
	Limit  int    `query:"limit" minimum:"1" maximum:"500" default:"100"`
}

type Change struct {
	Seq      string    `json:"seq"`
	Entity   string    `json:"entity" doc:"The public entity the change shows on: a title edit names its work."`
	EntityID string    `json:"entity_id"`
	Action   string    `json:"action" doc:"create, update, undo, remove, merged_into, absorbed, unmerge, takedown or restore."`
	At       time.Time `json:"at"`
}

type ChangeList struct {
	Items      []Change `json:"items"`
	NextCursor string   `json:"next_cursor" doc:"Always set; poll with it to follow the feed."`
}

type ChangesOutput struct{ Body ChangeList }

type SearchInput struct {
	Q      string `query:"q" minLength:"1" maxLength:"200"`
	Medium string `query:"medium" enum:"game,novel,manga,anime,audio,"`
	Limit  int    `query:"limit" minimum:"1" maximum:"50" default:"20"`
}

func (a *API) feed(h huma.API) {
	huma.Register(h, huma.Operation{OperationID: "listChanges", Method: http.MethodGet, Path: "/v3/catalog/changes",
		Summary: "Change feed", Description: "Every committed change in order, named by the public entity it shows on. Mirrors and indexes follow it and refetch the entity.",
		Tags: []string{"changes"}, Errors: []int{http.StatusBadRequest}},
		func(ctx context.Context, in *ChangesInput) (*ChangesOutput, error) {
			after, err := decodeCursor(in.Cursor)
			if err != nil {
				return nil, err
			}
			q := a.client.Revision.Query().Where(revision.IDGT(after), revision.RootEntityNEQ("")).Order(ent.Asc(revision.FieldID)).Limit(in.Limit)
			if in.Entity != "" {
				q = q.Where(revision.RootEntity(in.Entity))
			}
			rows, err := q.All(ctx)
			if err != nil {
				return nil, err
			}
			out := ChangeList{Items: []Change{}, NextCursor: encodeCursor(after)}
			for _, r := range rows {
				out.Items = append(out.Items, Change{Seq: id(r.ID), Entity: r.RootEntity, EntityID: id(r.RootID), Action: r.Action, At: r.CreatedAt})
				out.NextCursor = encodeCursor(r.ID)
			}
			return &ChangesOutput{Body: out}, nil
		})
	huma.Register(h, huma.Operation{OperationID: "searchWorks", Method: http.MethodGet, Path: "/v3/catalog/search",
		Summary: "Search works by title", Description: "Matches any part of any title. Width, case, spacing and punctuation do not matter, nor whether a character is written in its simplified, traditional or Japanese form.",
		Tags: []string{"works"}, Errors: []int{http.StatusBadRequest}},
		func(ctx context.Context, in *SearchInput) (*WorkListOutput, error) {
			ids, err := identity.Search(ctx, a.client, "work", in.Medium, in.Q, 2*in.Limit)
			if err != nil {
				return nil, err
			}
			ws, err := a.workQuery().Where(work.IDIn(ids...)).All(ctx)
			if err != nil {
				return nil, err
			}
			gone, err := a.goneSet(ctx, "work", ids)
			if err != nil {
				return nil, err
			}
			visible := inOrder(ws, ids, gone, in.Limit, func(w *ent.Work) int64 { return w.ID })
			items, err := a.shapeWorks(ctx, visible)
			if err != nil {
				return nil, err
			}
			return &WorkListOutput{Body: WorkList{Items: items}}, nil
		})
}

func inOrder[T any](rows []T, ids []int64, gone map[int64]bool, limit int, idOf func(T) int64) []T {
	byID := make(map[int64]T, len(rows))
	for _, r := range rows {
		byID[idOf(r)] = r
	}
	out := []T{}
	for _, n := range ids {
		if r, ok := byID[n]; ok && !gone[n] && len(out) < limit {
			out = append(out, r)
		}
	}
	return out
}
