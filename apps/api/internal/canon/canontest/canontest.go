// Package canontest opens a migrated canon pool on the track's test database,
// for tests in any canon package.
package canontest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"api/internal/canon/identity"
	"api/internal/canon/migrations"
	"api/internal/canon/store"
	"api/internal/testsupport/dbtest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Client is the pool the canon packages take, and a database/sql handle on the
// same database for what a test reads and writes behind their back.
func Client(t *testing.T) (*pgxpool.Pool, *sql.DB) {
	t.Helper()
	dsn, ok := dbtest.DSN()
	if !ok {
		dbtest.Skip(t)
	}
	db, err := sql.Open("pgx", dsn+" search_path=canon")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := migrations.Up(context.Background(), db); err != nil {
		t.Fatalf("migrate canon: %v", err)
	}
	return Open(t, dsn), db
}

// Open is a pool on dsn's canon schema, closed when the test ends.
func Open(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dsn+" search_path=canon")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Count counts the canon rows of "<table> WHERE …".
func Count(t *testing.T, pool *pgxpool.Pool, from string, args ...any) int {
	t.Helper()
	return One[int](t, pool, `SELECT count(*) FROM canon.`+from, args...)
}

func One[T any](t *testing.T, pool *pgxpool.Pool, query string, args ...any) T {
	t.Helper()
	var v T
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

// Insert writes a row of a changeset's table around the commit service, with an
// empty field_state.
func Insert(t *testing.T, pool *pgxpool.Pool, table string, values map[string]any) int64 {
	t.Helper()
	columns, marks, args := []string{"field_state", "created_at", "updated_at"}, []string{"'{}'", "now()", "now()"}, []any{}
	for c, v := range values {
		args = append(args, v)
		columns, marks = append(columns, c), append(marks, fmt.Sprintf("$%d", len(args)))
	}
	return One[int64](t, pool, `INSERT INTO canon.`+table+` (`+strings.Join(columns, ", ")+`) VALUES (`+strings.Join(marks, ", ")+`) RETURNING id`, args...)
}

func Rows[T any](t *testing.T, pool *pgxpool.Pool, query string, args ...any) []T {
	t.Helper()
	rows, err := pool.Query(context.Background(), query, args...)
	if err == nil {
		var out []T
		if out, err = pgx.CollectRows(rows, pgx.RowToStructByName[T]); err == nil {
			return out
		}
	}
	t.Fatalf("%s: %v", query, err)
	return nil
}

// Only is Rows for a query that must find one.
func Only[T any](t *testing.T, pool *pgxpool.Pool, query string, args ...any) T {
	t.Helper()
	rows := Rows[T](t, pool, query, args...)
	if len(rows) != 1 {
		t.Fatalf("%s: %d rows, want one", query, len(rows))
	}
	return rows[0]
}

func JSON[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	v, err := store.Decode[T](raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// State reads what field_state says of one field.
func State(t *testing.T, fieldState json.RawMessage, field string) map[string]any {
	t.Helper()
	st, _ := JSON[map[string]any](t, fieldState)[field].(map[string]any)
	return st
}

func Exec(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// Legacy stands up an empty copy of the legacy tables identity reads, in a
// schema of its own: the shared public ones belong to the catalog suites.
func Legacy(t *testing.T, db *sql.DB) {
	t.Helper()
	const schema = "canon_legacy_test"
	ddl := `DROP SCHEMA IF EXISTS ` + schema + ` CASCADE; CREATE SCHEMA ` + schema + `;
		SET LOCAL search_path TO ` + schema + `;
		CREATE TABLE catalog_redirect (entity_type smallint, old_id bigint, current_id bigint, revoked_at timestamptz);
		CREATE TABLE catalog_work (id bigint PRIMARY KEY, medium_id smallint, display_name text, deleted_at timestamptz);
		CREATE TABLE catalog_work_title (work_id bigint, title text, mt_model text);
		CREATE TABLE catalog_person (id bigint PRIMARY KEY, deleted_at timestamptz);
		CREATE TABLE catalog_credit_name (id bigint PRIMARY KEY, person_id bigint, name text, link_visibility smallint NOT NULL DEFAULT 0,
			name_norm text GENERATED ALWAYS AS (lower(normalize(name, NFKC))) STORED);
		CREATE TABLE catalog_name_alias (credit_name_id bigint, name_norm text);
		CREATE TABLE catalog_credit (credit_name_id bigint, work_id bigint);
		CREATE TABLE catalog_label (id bigint PRIMARY KEY, display_name text, deleted_at timestamptz,
			display_name_norm text GENERATED ALWAYS AS (lower(normalize(display_name, NFKC))) STORED);
		CREATE TABLE catalog_label_alias (label_id bigint, name_norm text);
		CREATE TABLE catalog_release (id bigint PRIMARY KEY, deleted_at timestamptz);`
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ddl); err != nil {
		t.Fatalf("legacy stand-in: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	was := identity.LegacySchema
	identity.LegacySchema = schema
	t.Cleanup(func() {
		identity.LegacySchema = was
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
	})
}
