package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"api/internal/canon/store"

	"github.com/danielgtaylor/huma/v2"
)

type PartProgress struct {
	PartID    string    `json:"part_id"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PartProgressOutput struct{ Body PartProgress }

func (a *API) progress(h huma.API) {
	errs := []int{http.StatusUnauthorized, http.StatusNotFound}
	huma.Register(h, huma.Operation{OperationID: "putMyPartProgress", Method: http.MethodPut, Path: "/v3/me/parts/{id}/progress",
		Summary: "Mark a volume, chapter or episode", Tags: []string{"library"}, Errors: errs},
		func(ctx context.Context, in *PutProgressInput) (*PartProgressOutput, error) {
			uid, err := a.user(ctx, in.Authorization)
			if err != nil {
				return nil, err
			}
			if ok, err := a.st.PartExists(ctx, in.ID); err != nil || !ok {
				if err != nil {
					return nil, err
				}
				return nil, huma.Error404NotFound("part " + id(in.ID) + " does not exist")
			}
			out := &PartProgressOutput{Body: PartProgress{PartID: id(in.ID), State: in.Body.State, UpdatedAt: time.Now().UTC()}}
			if in.Body.State == "none" {
				tx, err := a.db.Begin(ctx)
				if err != nil {
					return nil, err
				}
				defer tx.Rollback(ctx)
				st := store.New(tx)
				n, err := st.DeletePartProgress(ctx, uid, in.ID)
				if err != nil {
					return nil, err
				}
				if n > 0 {
					if err := st.InsertTombstone(ctx, store.InsertTombstoneParams{ActorUID: uid, Kind: "part_progress", SubjectID: in.ID, DeletedAt: time.Now()}); err != nil {
						return nil, err
					}
				}
				return out, tx.Commit(ctx)
			}
			err = a.st.SetPartProgress(ctx, store.SetPartProgressParams{ActorUID: uid, PartID: in.ID, State: in.Body.State, UpdatedAt: time.Now()})
			return out, err
		})
	huma.Register(h, huma.Operation{OperationID: "listMyChanges", Method: http.MethodGet, Path: "/v3/me/changes",
		Summary: "My library changes, removals included", Description: "Every device and site follows this to sync shelves and progress (12 F16).",
		Tags: []string{"library"}, Errors: []int{http.StatusUnauthorized, http.StatusBadRequest}},
		func(ctx context.Context, in *MeChangesInput) (*MeChangesOutput, error) {
			uid, err := a.user(ctx, in.Authorization)
			if err != nil {
				return nil, err
			}
			at, kind, after, err := decodeMeCursor(in.Cursor)
			if err != nil {
				return nil, err
			}
			rows, err := a.db.Query(ctx, `SELECT kind, subject, state, at, id FROM (
				SELECT 'work_state' AS kind, work_id AS subject, state::text AS state, updated_at AS at, id FROM public.catalog_user_work_state WHERE actor_uid = $1
				UNION ALL SELECT 'part_progress', part_id, state, updated_at, id FROM canon.library_part_progress WHERE actor_uid = $1
				UNION ALL SELECT 'rating', work_id, NULL, changed_at, id FROM public.catalog_user_work_rating WHERE actor_uid = $1
				UNION ALL SELECT kind, subject_id, NULL, deleted_at, -id FROM canon.library_tombstone WHERE actor_uid = $1
			) c WHERE (at, kind, id) > ($2, $3, $4) ORDER BY at, kind, id LIMIT $5`, uid, at, kind, after, in.Limit)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := MeChangeList{Items: []MeChange{}, NextCursor: in.Cursor}
			var rated []int64
			for rows.Next() {
				var c MeChange
				var subject, n int64
				var state *string
				var k string
				if err := rows.Scan(&k, &subject, &state, &c.At, &n); err != nil {
					return nil, err
				}
				c.Kind, c.SubjectID = k, id(subject)
				if state != nil && k == "work_state" {
					code, _ := strconv.Atoi(*state)
					name := stateName(int16(code))
					state = &name
				}
				c.State = state
				if k == "rating" && n > 0 {
					rated = append(rated, subject)
				}
				out.Items = append(out.Items, c)
				out.NextCursor = encodeMeCursor(c.At, k, n)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			rows.Close()
			if len(rated) == 0 {
				return &MeChangesOutput{Body: out}, nil
			}
			byWork, err := a.ratingsOf(ctx, uid, rated)
			if err != nil {
				return nil, err
			}
			for i := range out.Items {
				if c := &out.Items[i]; c.Kind == "rating" {
					c.Rating = byWork[c.SubjectID]
				}
			}
			return &MeChangesOutput{Body: out}, nil
		})
}
