// Package api is the v3 catalog read face over canon (D5, D20): no envelope,
// problem+json errors, decimal-string ids, opaque cursors and an ids= lane.
package api

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"api/internal/canon/commit"
	"api/internal/canon/merge"
	"api/internal/canon/store"
	"api/internal/canon/takedown"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxBatch = 100

type API struct {
	db       *pgxpool.Pool
	st       *store.Queries
	verifier Verifier
	commit   *commit.Service
	imageCDN string
}

type Options struct {
	Verifier Verifier
	ImageCDN string
}

func New(db *pgxpool.Pool, opts ...Options) (http.Handler, huma.API) {
	mux := http.NewServeMux()
	h := humago.New(mux, huma.DefaultConfig("NextMoe Catalog v3", "0.1.0"))
	a := &API{db: db, st: store.New(db), commit: commit.New(db)}
	for _, o := range opts {
		a.verifier, a.imageCDN = o.Verifier, o.ImageCDN
	}
	a.todos(h)
	a.records(h)
	a.edits(h)
	a.programs(h)
	a.curation(h)
	a.feed(h)
	a.me(h)
	a.ratings(h)
	a.works(h)
	a.releases(h)
	a.people(h)
	a.xrefs(h)
	annotateSpec(h.OpenAPI())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if _, err := db.Exec(ctx, `SELECT 1`); err != nil {
			http.Error(w, "database unreachable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
	return withETag(mux), h
}

type IDInput struct {
	ID int64 `path:"id" minimum:"1"`
}

// gone answers 404 for a missing id and 410 for a whole-entity takedown.
func (a *API) gone(ctx context.Context, entity string, n int64, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		if to, ok, rerr := merge.Resolve(ctx, a.db, entity, n); rerr != nil {
			return rerr
		} else if ok {
			return merged(entity, to)
		}
		removed, rerr := a.st.WasRemoved(ctx, entity, n)
		if rerr != nil {
			return rerr
		}
		if removed {
			return huma.Error410Gone(entity + " " + id(n) + " was removed")
		}
		return huma.Error404NotFound(entity + " " + id(n) + " does not exist")
	}
	if err != nil {
		return err
	}
	td, err := takedown.Gone(ctx, a.db, entity, n)
	if err != nil {
		return err
	}
	if td != nil {
		return huma.Error410Gone(entity + " " + id(n) + " was taken down: " + td.Reason)
	}
	return nil
}

func (a *API) goneSet(ctx context.Context, entity string, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	taken, err := a.st.TakenDown(ctx, entity, ids)
	if err != nil {
		return nil, err
	}
	for _, n := range taken {
		out[n] = true
	}
	return out, nil
}

func parseIDs(s string) ([]int64, error) {
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) > maxBatch {
		return nil, huma.Error400BadRequest("ids= takes at most " + strconv.Itoa(maxBatch) + " ids")
	}
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil || n <= 0 {
			return nil, huma.Error400BadRequest("ids= must be positive decimal ids")
		}
		out = append(out, n)
	}
	return out, nil
}

func encodeCursor(last int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte("id:" + id(last)))
}

func decodeCursor(c string) (int64, error) {
	if c == "" {
		return 0, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(c)
	s, ok := strings.CutPrefix(string(b), "id:")
	n, perr := strconv.ParseInt(s, 10, 64)
	if err != nil || !ok || perr != nil {
		return 0, huma.Error400BadRequest("cursor is not one this API issued")
	}
	return n, nil
}
