// Package migrations is canon's schema, written by hand; never edit a file that
// has been applied, write the next one. A new table also needs its line in
// store/schema.sql before a query can name it.
package migrations

import (
	"context"
	"database/sql"
	"embed"

	"api/internal/canon/idseq"

	"github.com/pressly/goose/v3"
)

//go:embed *.sql
var files embed.FS

// Up must run on a connection whose search_path is canon: the statements name
// their tables unqualified.
func Up(ctx context.Context, db *sql.DB) error {
	if err := idseq.Adopt(ctx, db, idseq.Families); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS canon`); err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}
