package merge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"api/internal/canon/identity"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUndone = errors.New("merge already undone")

// Unmerge puts a merge back from its record: the loser row returns with its
// id, every moved row points at it again, every dropped row is reinserted, and
// the redirect is revoked. Rows written to the survivor since stay there, and
// a survivor's user row that took the loser's later intent keeps it.
func Unmerge(ctx context.Context, pool *pgxpool.Pool, mergeID int, by string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	st := store.New(tx)
	rec, err := st.MergeRecordByID(ctx, mergeID)
	if err != nil {
		return fmt.Errorf("merge %d: %w", mergeID, err)
	}
	if rec.UndoneAt != nil {
		return ErrUndone
	}
	movements, err := store.Decode[[]Movement](rec.Movements)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO canon.`+rec.Entity+` SELECT * FROM jsonb_populate_record(NULL::canon.`+rec.Entity+`, $1)`, rec.LoserRow); err != nil {
		return fmt.Errorf("restore loser: %w", err)
	}
	for _, m := range slices.Backward(movements) {
		var r struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(m.Row, &r)
		var q string
		var args []any
		switch m.Action {
		case "moved":
			q, args = `UPDATE `+m.Table+` SET `+m.Column+` = $1 WHERE id = $2 AND `+m.Column+` = $3`, []any{rec.LoserID, r.ID, rec.SurvivorID}
		case "dropped":
			q, args = `INSERT INTO `+m.Table+` SELECT * FROM jsonb_populate_record(NULL::`+m.Table+`, $1) ON CONFLICT DO NOTHING`, []any{m.Row}
		default:
			continue
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			return fmt.Errorf("%s %s: %w", m.Action, m.Table, err)
		}
	}
	now := time.Now()
	if err := st.RevokeRedirects(ctx, &now, mergeID); err != nil {
		return err
	}
	if err := st.MarkMergeUndone(ctx, &now, &by, mergeID); err != nil {
		return err
	}
	for _, x := range []int64{rec.LoserID, rec.SurvivorID} {
		if err := identity.Rekey(ctx, tx, rec.Entity, x); err != nil {
			return err
		}
		if err := st.Record(ctx, store.InsertRevisionParams{Entity: rec.Entity, EntityID: x, RootEntity: rec.Entity, RootID: x, Action: "unmerge",
			ActorKind: "human", ActorKey: by}, map[string]any{"merge_id": mergeID}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
