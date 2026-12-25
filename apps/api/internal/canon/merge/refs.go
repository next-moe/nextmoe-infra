package merge

import (
	"context"

	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
)

type ref struct {
	table, column string
	unique        bool
	// peers are the other columns of a composite unique index holding the
	// column: a loser row whose peers match a survivor row cannot move.
	peers [][]string
}

// referencing lists every canon column with a foreign key to entity, by table
// and then in the order the table has them.
func referencing(ctx context.Context, q store.DBTX, entity string) ([]ref, error) {
	rows, err := q.Query(ctx, `SELECT t.relname::text, a.attname::text,
			EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = t.oid AND i.indisunique AND i.indnkeyatts = 1 AND i.indkey[0] = a.attnum),
			COALESCE((SELECT jsonb_agg((SELECT jsonb_agg(p.attname ORDER BY k.n) FROM unnest(i.indkey::int2[]) WITH ORDINALITY k(attnum, n)
					JOIN pg_attribute p ON p.attrelid = t.oid AND p.attnum = k.attnum WHERE k.attnum <> a.attnum) ORDER BY i.indexrelid)
				FROM pg_index i WHERE i.indrelid = t.oid AND i.indisunique AND i.indnkeyatts > 1 AND a.attnum = ANY(i.indkey::int2[])), '[]')
		FROM pg_constraint c
		JOIN pg_class t ON t.oid = c.conrelid AND t.relnamespace = 'canon'::regnamespace
		JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = c.conkey[1]
		WHERE c.contype = 'f' AND c.confrelid = ('canon.' || $1)::regclass AND cardinality(c.conkey) = 1
		ORDER BY t.relname COLLATE "C", a.attnum`, entity)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ref, error) {
		var r ref
		err := row.Scan(&r.table, &r.column, &r.unique, &r.peers)
		return r, err
	})
}
