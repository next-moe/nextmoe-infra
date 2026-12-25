package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"api/internal/canon/perm"
	"api/internal/canon/registry"
	"api/internal/canon/store"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
)

type ProgramItem struct {
	Key       string         `json:"key"`
	Medium    string         `json:"medium"`
	Doc       string         `json:"doc"`
	Mode      string         `json:"mode" enum:"review,auto,stopped"`
	SetBy     string         `json:"set_by"`
	Note      string         `json:"note"`
	SetAt     *time.Time     `json:"set_at"`
	Todos     map[string]int `json:"todos" doc:"Todos by state."`
	Commits   int            `json:"commits" doc:"Commits this program has made."`
	Undone    int            `json:"undone" doc:"Of those, taken back by a person."`
	Unpatrol  int            `json:"unpatrolled" doc:"Of those, not looked at yet."`
	LastWrite *time.Time     `json:"last_write"`
}

type ProgramsOutput struct {
	Body struct {
		Items []ProgramItem `json:"items"`
	}
}

type ProgramModeInput struct {
	AuthInput
	Key  string `path:"key"`
	Body struct {
		Mode string `json:"mode" enum:"review,auto,stopped"`
		Note string `json:"note" minLength:"1" maxLength:"2000"`
	}
}

type PatrolInput struct {
	AuthInput
	Program string `query:"program"`
	Cursor  string `query:"cursor"`
	Limit   int    `query:"limit" minimum:"1" maximum:"100" default:"20"`
}

type PatrolItem struct {
	Batch      string         `json:"batch"`
	Program    string         `json:"program"`
	ReviewedBy string         `json:"reviewed_by"`
	At         time.Time      `json:"at"`
	Revisions  []RevisionItem `json:"revisions"`
}

type PatrolOutput struct {
	Body struct {
		Items      []PatrolItem `json:"items"`
		NextCursor string       `json:"next_cursor,omitempty"`
	}
}

type PatrolMarkInput struct {
	AuthInput
	Batch string `path:"batch"`
}

func (a *API) programs(h huma.API) {
	errs := []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity}
	huma.Register(h, huma.Operation{OperationID: "listPrograms", Method: http.MethodGet, Path: "/v3/catalog/programs",
		Summary: "Ingest programs, their modes and their record", Tags: []string{"ingest"}, Errors: errs},
		func(ctx context.Context, in *struct{ AuthInput }) (*ProgramsOutput, error) {
			if _, err := a.require(ctx, in.Authorization, perm.Patrol); err != nil {
				return nil, err
			}
			out := &ProgramsOutput{}
			out.Body.Items = []ProgramItem{}
			for _, p := range registry.Programs {
				item, err := a.program(ctx, p)
				if err != nil {
					return nil, err
				}
				out.Body.Items = append(out.Body.Items, item)
			}
			return out, nil
		})
	huma.Register(h, huma.Operation{OperationID: "setProgramMode", Method: http.MethodPut, Path: "/v3/catalog/programs/{key}/mode",
		Summary: "Set a program's mode", Description: "Needs canon.ingest_manage.", Tags: []string{"ingest"}, Errors: errs},
		func(ctx context.Context, in *ProgramModeInput) (*DoneOutput, error) {
			s, err := a.require(ctx, in.Authorization, perm.IngestManage)
			if err != nil {
				return nil, err
			}
			if _, ok := registry.ProgramByKey(in.Key); !ok {
				return nil, huma.Error404NotFound("program " + in.Key + " is not registered")
			}
			if err := a.st.SetProgramState(ctx, store.SetProgramStateParams{ID: in.Key, Mode: in.Body.Mode, SetBy: s.key, Note: in.Body.Note,
				UpdatedAt: time.Now()}); err != nil {
				return nil, err
			}
			out := &DoneOutput{}
			out.Body.State = in.Body.Mode
			return out, nil
		})
	huma.Register(h, huma.Operation{OperationID: "listUnpatrolled", Method: http.MethodGet, Path: "/v3/catalog/patrol",
		Summary: "Agents' commits nobody has looked at, oldest first", Description: "Needs canon.patrol.", Tags: []string{"ingest"}, Errors: errs},
		func(ctx context.Context, in *PatrolInput) (*PatrolOutput, error) {
			if _, err := a.require(ctx, in.Authorization, perm.Patrol); err != nil {
				return nil, err
			}
			return a.unpatrolled(ctx, in)
		})
	huma.Register(h, huma.Operation{OperationID: "patrolCommit", Method: http.MethodPost, Path: "/v3/catalog/patrol/{batch}",
		Summary: "Mark an agent's commit as looked at", Description: "Needs canon.patrol. Changes no value; undo the commit to take it back.", Tags: []string{"ingest"}, Errors: errs},
		func(ctx context.Context, in *PatrolMarkInput) (*DoneOutput, error) {
			s, err := a.require(ctx, in.Authorization, perm.Patrol)
			if err != nil {
				return nil, err
			}
			found, err := a.st.IsAgentCommit(ctx, in.Batch)
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, huma.Error404NotFound("no agent commit " + in.Batch)
			}
			if err := a.st.MarkPatrolled(ctx, in.Batch, s.key, time.Now()); err != nil {
				return nil, err
			}
			out := &DoneOutput{}
			out.Body.State = "patrolled"
			return out, nil
		})
}

func (a *API) program(ctx context.Context, p registry.Program) (ProgramItem, error) {
	item := ProgramItem{Key: p.Key, Medium: p.Medium, Doc: p.Doc, Mode: registry.ModeReview, Todos: map[string]int{}}
	st, err := a.st.ProgramStateByID(ctx, p.Key)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return item, err
	default:
		item.Mode, item.SetBy, item.Note, item.SetAt = st.Mode, st.SetBy, st.Note, &st.UpdatedAt
	}
	todos, err := a.st.TodosByState(ctx, p.Key)
	if err != nil {
		return item, err
	}
	for _, t := range todos {
		item.Todos[t.State] = int(t.N)
	}
	c, err := a.st.CommitsOfAgent(ctx, "program:"+p.Key)
	if err != nil {
		return item, err
	}
	item.Commits, item.Unpatrol, item.Undone = int(c.Commits), int(c.Unpatrolled), int(c.Undone)
	if at, ok := c.LastWrite.(time.Time); ok {
		item.LastWrite = &at
	}
	return item, nil
}

func (a *API) unpatrolled(ctx context.Context, in *PatrolInput) (*PatrolOutput, error) {
	after, err := decodeCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	actor := "%"
	if in.Program != "" {
		actor = "program:" + in.Program
	}
	batches, err := a.st.UnpatrolledBatches(ctx, actor, after, int64(in.Limit)+1)
	if err != nil {
		return nil, err
	}
	out := &PatrolOutput{}
	out.Body.Items = []PatrolItem{}
	if len(batches) > in.Limit {
		batches = batches[:in.Limit]
		out.Body.NextCursor = encodeCursor(batches[len(batches)-1].FirstID)
	}
	for _, b := range batches {
		revs, err := a.listRevisions(ctx, &RevisionsInput{Batch: b.Batch, Limit: 100})
		if err != nil {
			return nil, err
		}
		item := PatrolItem{Batch: b.Batch, Revisions: revs.Body.Items}
		if len(item.Revisions) > 0 {
			r := item.Revisions[0]
			item.Program, item.ReviewedBy, item.At = r.ActorKey, r.ReviewedBy, r.At
		}
		out.Body.Items = append(out.Body.Items, item)
	}
	return out, nil
}
