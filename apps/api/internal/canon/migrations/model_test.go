package migrations_test

import (
	"context"
	"strings"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/model"
	"api/internal/canon/registry"
)

var sqlTypes = map[model.Type]string{
	model.Text: "character varying", model.Int: "bigint", model.Float: "numeric", model.Decimal: "numeric",
	model.Bool: "boolean", model.JSON: "jsonb",
}

func TestTheModelMatchesTheMigrations(t *testing.T) {
	_, db := canontest.Client(t)
	ctx := context.Background()
	type column struct {
		typ, def string
		null     bool
	}
	for _, e := range model.Entities {
		rows, err := db.QueryContext(ctx, `SELECT column_name, data_type, is_nullable = 'YES', coalesce(column_default, '')
			FROM information_schema.columns WHERE table_schema = 'canon' AND table_name = $1`, e.Name)
		if err != nil {
			t.Fatal(err)
		}
		have := map[string]column{}
		for rows.Next() {
			var name string
			var c column
			if err := rows.Scan(&name, &c.typ, &c.null, &c.def); err != nil {
				t.Fatal(err)
			}
			have[name] = c
		}
		rows.Close()
		if e.Family != "" && !strings.Contains(have["id"].def, "canon_ids."+e.Family) {
			t.Errorf("%s.id draws from %q, not the %s sequence", e.Name, have["id"].def, e.Family)
		}
		for _, name := range []string{"id", "created_at", "updated_at"} {
			if _, ok := have[name]; !ok {
				t.Errorf("%s has no %s", e.Name, name)
			}
			delete(have, name)
		}
		for _, c := range e.Columns {
			h, ok := have[c.Name]
			delete(have, c.Name)
			def := strings.Trim(strings.TrimSuffix(h.def, "::character varying"), "'")
			switch {
			case !ok:
				t.Errorf("%s.%s is in no migration", e.Name, c.Name)
			case h.typ != sqlTypes[c.Type] || h.null != c.Optional || def != c.Default:
				t.Errorf("%s.%s is %+v in the database and %+v in the model", e.Name, c.Name, h, c)
			}
			if c.Property.Unique == registry.UniqueGlobal {
				var unique bool
				if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[0]
					WHERE i.indrelid = ('canon.' || $1)::regclass AND i.indisunique AND i.indnatts = 1 AND a.attname = $2)`, e.Name, c.Name).Scan(&unique); err != nil || !unique {
					t.Errorf("%s.%s is unique in the contract but not in the database: %v", e.Name, c.Name, err)
				}
			}
		}
		for name := range have {
			t.Errorf("%s.%s is in the database but not in the model", e.Name, name)
		}
	}
}
