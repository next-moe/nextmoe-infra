// Package merge folds a duplicate into its survivor (I3: survivor first, the
// loser's id redirects, an unmerge undoes it). What points at the loser is read
// off the schema's own foreign keys, so a table added later is never missed.
package merge

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"api/internal/canon/identity"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Mergeable is every entity a merge may fold.
var Mergeable = map[string]bool{"work": true, "work_part": true, "release": true, "person": true, "org": true}

// polymorphic lists the tables that name an entity by (entity, id) without a
// foreign key. xref_link follows the merge; revision keeps the loser's history
// under its old id on purpose; todo names subjects by key, not id; an active
// hold or takedown refuses the merge before anything moves; identity_key is
// rebuilt from the rows that moved.
var polymorphic = []string{"xref_link"}

var (
	ErrSame = errors.New("an entity cannot merge into itself")
	ErrHeld = errors.New("the loser is held or taken down; resolve that first")
)

type Movement struct {
	Table  string          `json:"table"`
	Column string          `json:"column"`
	Action string          `json:"action"`
	Row    json.RawMessage `json:"row"`
}

func Merge(ctx context.Context, pool *pgxpool.Pool, entity string, loser, survivor int64, by, reason string) (int, error) {
	if !Mergeable[entity] {
		return 0, fmt.Errorf("%s is not mergeable", entity)
	}
	if loser == survivor {
		return 0, ErrSame
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	st := store.New(tx)
	var loserRow json.RawMessage
	if err := one(ctx, tx, `SELECT to_jsonb(t) FROM canon.`+entity+` t WHERE id = $1 FOR UPDATE`, []any{loser}, &loserRow); err != nil {
		return 0, fmt.Errorf("loser %s %d: %w", entity, loser, err)
	}
	var survivorOK int
	if err := one(ctx, tx, `SELECT 1 FROM canon.`+entity+` WHERE id = $1 FOR UPDATE`, []any{survivor}, &survivorOK); err != nil {
		return 0, fmt.Errorf("survivor %s %d: %w", entity, survivor, err)
	}
	if held, err := st.IsHeld(ctx, entity, loser); err != nil {
		return 0, err
	} else if held {
		return 0, ErrHeld
	}

	refs, err := referencing(ctx, tx, entity)
	if err != nil {
		return 0, err
	}
	var moves []Movement
	for _, r := range refs {
		snaps, err := all[json.RawMessage](ctx, tx, `SELECT to_jsonb(t) FROM canon.`+r.table+` t WHERE `+r.column+` = $1`, loser)
		if err != nil {
			return 0, err
		}
		if len(snaps) == 0 {
			continue
		}
		action := "moved"
		if r.unique {
			var taken int
			if err := one(ctx, tx, `SELECT count(*) FROM canon.`+r.table+` WHERE `+r.column+` = $1`, []any{survivor}, &taken); err != nil {
				return 0, err
			}
			if taken > 0 {
				action = "dropped"
			}
		}
		for _, peers := range r.peers {
			cond := ""
			for _, p := range peers {
				cond += " AND s." + p + " = l." + p
			}
			if _, err := tx.Exec(ctx, `DELETE FROM canon.`+r.table+` l WHERE l.`+r.column+` = $1
				AND EXISTS (SELECT 1 FROM canon.`+r.table+` s WHERE s.`+r.column+` = $2`+cond+`)`, loser, survivor); err != nil {
				return 0, fmt.Errorf("%s.%s peers: %w", r.table, r.column, err)
			}
		}
		var err2 error
		if action == "dropped" {
			_, err2 = tx.Exec(ctx, `DELETE FROM canon.`+r.table+` WHERE `+r.column+` = $1`, loser)
		} else {
			_, err2 = tx.Exec(ctx, `UPDATE canon.`+r.table+` SET `+r.column+` = $2 WHERE `+r.column+` = $1`, loser, survivor)
		}
		if err2 != nil {
			return 0, fmt.Errorf("%s.%s: %w", r.table, r.column, err2)
		}
		for _, b := range snaps {
			a := action
			if len(r.peers) > 0 {
				var row struct {
					ID int64 `json:"id"`
				}
				_ = json.Unmarshal(b, &row)
				var n int
				if err := one(ctx, tx, `SELECT count(*) FROM canon.`+r.table+` WHERE id = $1`, []any{row.ID}, &n); err != nil {
					return 0, err
				}
				if n == 0 {
					a = "dropped"
				}
			}
			moves = append(moves, Movement{Table: "canon." + r.table, Column: r.column, Action: a, Row: b})
		}
	}
	for _, t := range polymorphic {
		ids, err := all[int64](ctx, tx, `UPDATE canon.`+t+` SET entity_id = $3 WHERE entity = $1 AND entity_id = $2 RETURNING id`, entity, loser, survivor)
		if err != nil {
			return 0, err
		}
		for _, id := range ids {
			moves = append(moves, Movement{Table: "canon." + t, Column: "entity_id", Action: "moved", Row: json.RawMessage(fmt.Sprintf(`{"id":%d}`, id))})
		}
	}
	flattened, err := st.RepointRedirects(ctx, survivor, entity, loser)
	if err != nil {
		return 0, err
	}
	for _, id := range flattened {
		moves = append(moves, Movement{Table: "canon.redirect", Column: "new_id", Action: "moved", Row: json.RawMessage(fmt.Sprintf(`{"id":%d}`, id))})
	}
	if entity == "work" {
		lib, err := rehangLibrary(ctx, tx, loser, survivor)
		if err != nil {
			return 0, err
		}
		moves = append(moves, lib...)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM canon.`+entity+` WHERE id = $1`, loser); err != nil {
		return 0, fmt.Errorf("delete loser: %w", err)
	}
	if err := identity.Forget(ctx, tx, entity, loser); err != nil {
		return 0, err
	}
	if err := identity.Rekey(ctx, tx, entity, survivor); err != nil {
		return 0, err
	}

	row, err := store.Loose(loserRow)
	if err != nil {
		return 0, err
	}
	movements, err := store.Loose(moves)
	if err != nil {
		return 0, err
	}
	rec, err := st.InsertMergeRecord(ctx, store.InsertMergeRecordParams{Entity: entity, LoserID: loser, SurvivorID: survivor, By: by, Reason: reason,
		LoserRow: row, Movements: movements, CreatedAt: time.Now()})
	if err != nil {
		return 0, err
	}
	if err := st.InsertRedirect(ctx, store.InsertRedirectParams{Entity: entity, OldID: loser, NewID: survivor, MergeID: rec, CreatedAt: time.Now()}); err != nil {
		return 0, err
	}
	for _, x := range []struct {
		id     int64
		action string
	}{{loser, "merged_into"}, {survivor, "absorbed"}} {
		if err := st.Record(ctx, store.InsertRevisionParams{Entity: entity, EntityID: x.id, RootEntity: entity, RootID: x.id, Action: x.action,
			ActorKind: "human", ActorKey: by, Note: &reason}, map[string]any{"merge_id": rec, "loser": loser, "survivor": survivor}); err != nil {
			return 0, err
		}
	}
	return rec, tx.Commit(ctx)
}

// Resolve follows a redirect; ok is false when id was never merged.
func Resolve(ctx context.Context, q store.DBTX, entity string, id int64) (int64, bool, error) {
	to, err := store.New(q).RedirectedTo(ctx, entity, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return to, err == nil, err
}

func all[T any](ctx context.Context, tx pgx.Tx, q string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[T])
}

// one answers a missing row with database/sql's error, whose words the merge
// endpoint gives the caller.
func one(ctx context.Context, tx pgx.Tx, q string, args []any, dst any) error {
	err := tx.QueryRow(ctx, q, args...).Scan(dst)
	if errors.Is(err, pgx.ErrNoRows) {
		return sql.ErrNoRows
	}
	return err
}
