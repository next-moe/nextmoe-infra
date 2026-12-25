// Package takedown is notice-and-takedown for canon (plan 08): one call hides
// the target on every read face, holds it against agent writes and leaves a
// revision; restore undoes all three.
package takedown

import (
	"context"
	"errors"
	"fmt"
	"time"

	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const ScopeEntity = "entity"

var Scopes = map[string]bool{"asset": true, "media_set": true, "synopsis": true, ScopeEntity: true}

type Notice struct {
	NoticeID string
	Scope    string
	Entity   string
	EntityID int64
	Asset    string
	Reason   string
	By       string
	// ExcludeHost, when the rights holder asks that their site not be
	// crawled, becomes a host exclusion on the ingest side.
	ExcludeHost string
}

var ErrRestored = errors.New("takedown already restored")

func Take(ctx context.Context, pool *pgxpool.Pool, n Notice) (*store.Takedown, error) {
	if !Scopes[n.Scope] || n.NoticeID == "" || n.Reason == "" || n.By == "" {
		return nil, fmt.Errorf("a takedown needs a known scope, a notice id, a reason and who took it down")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	st := store.New(tx)
	td, err := st.InsertTakedown(ctx, store.InsertTakedownParams{NoticeID: n.NoticeID, Scope: n.Scope, Entity: n.Entity, EntityID: n.EntityID,
		AssetHash: &n.Asset, Reason: n.Reason, CreatedBy: n.By, CreatedAt: time.Now(), ExcludeHost: &n.ExcludeHost})
	if err != nil {
		return nil, err
	}
	if err := st.InsertHold(ctx, store.InsertHoldParams{Entity: n.Entity, EntityID: n.EntityID, Reason: "takedown: " + n.Reason,
		CreatedBy: n.By, TakedownID: &td.ID, CreatedAt: time.Now()}); err != nil {
		return nil, err
	}
	if err := st.Record(ctx, store.InsertRevisionParams{Entity: n.Entity, EntityID: n.EntityID, RootEntity: n.Entity, RootID: n.EntityID,
		Action: "takedown", ActorKind: "human", ActorKey: n.By, Note: &n.Reason},
		map[string]any{"notice_id": n.NoticeID, "scope": n.Scope, "asset": n.Asset, "takedown_id": td.ID}); err != nil {
		return nil, err
	}
	return &td, tx.Commit(ctx)
}

func Restore(ctx context.Context, pool *pgxpool.Pool, id int, by, note string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	st := store.New(tx)
	td, err := st.TakedownByID(ctx, id)
	if err != nil {
		return fmt.Errorf("takedown %d: %w", id, err)
	}
	if td.RestoredAt != nil {
		return ErrRestored
	}
	now := time.Now()
	if err := st.RestoreTakedown(ctx, store.RestoreTakedownParams{ID: id, RestoredAt: &now, RestoredBy: &by, RestoreNote: &note}); err != nil {
		return err
	}
	if err := st.ReleaseHolds(ctx, &now, &id); err != nil {
		return err
	}
	if err := st.Record(ctx, store.InsertRevisionParams{Entity: td.Entity, EntityID: td.EntityID, RootEntity: td.Entity, RootID: td.EntityID,
		Action: "restore", ActorKind: "human", ActorKey: by, Note: &note}, map[string]any{"takedown_id": id}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Gone reports an active whole-entity takedown, which read faces answer 410.
func Gone(ctx context.Context, q store.DBTX, entity string, id int64) (*store.Takedown, error) {
	td, err := store.New(q).ActiveTakedown(ctx, entity, id, ScopeEntity)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &td, nil
}
