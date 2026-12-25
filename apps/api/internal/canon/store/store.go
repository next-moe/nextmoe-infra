// Package store holds canon's fixed queries. sqlc writes everything but this
// file and schema.sql from queries/*.sql and the goose migrations.
package store

import (
	"context"
	"encoding/json"
	"time"
)

//go:generate go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.32.0 generate -f ../sqlc.yaml

// Text is a nullable column where NULL and "" mean the same.
func Text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Decode reads a jsonb column; NULL is the zero value.
func Decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}
	err := json.Unmarshal(raw, &v)
	return v, err
}

// Loose is v as canon keeps JSON: every number the float it reads as, so a price
// of 924.00 is 924.
func Loose(v any) (json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	loose, err := Decode[any](b)
	if err != nil {
		return nil, err
	}
	return json.Marshal(loose)
}

// Record writes r with its changes, dated now.
func (q *Queries) Record(ctx context.Context, r InsertRevisionParams, changes map[string]any) error {
	b, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	r.Changes, r.CreatedAt = b, time.Now()
	return q.InsertRevision(ctx, r)
}
