package commit

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"api/internal/canon/model"
	"api/internal/canon/store"
)

// write collects the columns of one INSERT or UPDATE. Only names the model
// declares get in, so the statement never carries a caller's string.
type write struct {
	entity model.Entity
	values map[string]any
}

// invalid is a row the model does not allow. Its wording is ent's, which wrote
// these refusals first: it is in API responses and in what the pool was told.
type invalid string

func (e invalid) Error() string { return string(e) }

func newWrite(e model.Entity) *write { return &write{entity: e, values: map[string]any{}} }

func (w *write) set(column string, val any) error {
	c, ok := w.entity.Column(column)
	if !ok {
		return fmt.Errorf("unknown %s field %s", goName(w.entity.Name), column)
	}
	fits := false
	switch val.(type) {
	case string:
		fits = c.Type == model.Text || c.Type == model.Decimal
	case int, int64:
		fits = c.Type == model.Int
	case float64:
		fits = c.Type == model.Float
	case bool:
		fits = c.Type == model.Bool
	case map[string]any:
		fits = c.Type == model.JSON
	}
	if !fits {
		return fmt.Errorf("unexpected type %T for field %s", val, column)
	}
	w.values[column] = val
	return nil
}

func (w *write) clear(column string) error {
	if c, ok := w.entity.Column(column); !ok || !c.Optional {
		return fmt.Errorf("unknown %s nullable field %s", goName(w.entity.Name), column)
	}
	w.values[column] = nil
	return nil
}

var notEmpty = map[string]string{"work_title": "text", "person_alias": "name", "org_name": "text"}

func (w *write) check(create bool) error {
	for _, c := range w.entity.Columns {
		v, given := w.values[c.Name]
		if create && !given && !c.Optional && c.Default == "" {
			return invalid(fmt.Sprintf("ent: missing required field %q", goName(w.entity.Name)+"."+c.Name))
		}
		if v == "" && notEmpty[w.entity.Name] == c.Name {
			return invalid(fmt.Sprintf("ent: validator failed for field %q: value is less than the required length", goName(w.entity.Name)+"."+c.Name))
		}
	}
	return nil
}

// insert creates the row and returns it as the database now has it. id 0
// draws the entity's next one.
func (w *write) insert(ctx context.Context, tx store.DBTX, id int64) (map[string]any, error) {
	if err := w.check(true); err != nil {
		return nil, err
	}
	columns, args, err := w.columns()
	if err != nil {
		return nil, err
	}
	if id != 0 {
		columns, args = append(columns, "id"), append(args, id)
	}
	now := time.Now()
	columns, args = append(columns, "created_at", "updated_at"), append(args, now, now)
	marks := make([]string, len(args))
	for i := range args {
		marks[i] = "$" + strconv.Itoa(i+1)
	}
	return returned(ctx, tx, `INSERT INTO canon.`+w.entity.Name+` AS t (`+strings.Join(columns, ", ")+`) VALUES (`+strings.Join(marks, ", ")+`) RETURNING to_jsonb(t)`, args)
}

func (w *write) update(ctx context.Context, tx store.DBTX, id int64) (map[string]any, error) {
	if err := w.check(false); err != nil {
		return nil, err
	}
	columns, args, err := w.columns()
	if err != nil {
		return nil, err
	}
	columns, args = append(columns, "updated_at"), append(args, time.Now())
	sets := make([]string, len(columns))
	for i, c := range columns {
		sets[i] = c + " = $" + strconv.Itoa(i+1)
	}
	args = append(args, id)
	return returned(ctx, tx, `UPDATE canon.`+w.entity.Name+` AS t SET `+strings.Join(sets, ", ")+` WHERE t.id = $`+strconv.Itoa(len(args))+` RETURNING to_jsonb(t)`, args)
}

func (w *write) columns() (names []string, args []any, err error) {
	for _, c := range w.entity.Columns {
		v, given := w.values[c.Name]
		if !given {
			continue
		}
		if c.Type == model.JSON {
			b, err := json.Marshal(v)
			if err != nil {
				return nil, nil, err
			}
			v = json.RawMessage(b)
		}
		names, args = append(names, `"`+c.Name+`"`), append(args, v)
	}
	return names, args, nil
}

func returned(ctx context.Context, tx store.DBTX, query string, args []any) (map[string]any, error) {
	var b []byte
	if err := tx.QueryRow(ctx, query, args...).Scan(&b); err != nil {
		return nil, err
	}
	return store.Decode[map[string]any](b)
}

// goName is an entity as a refusal names it: work_title is WorkTitle.
func goName(entity string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(entity, "_") {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}
