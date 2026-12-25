package commit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"time"

	"api/internal/canon/registry"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
)

// inScope is what an actor may write at all, whatever is there now.
func inScope(a Actor, p registry.Property, v Value) string {
	if a.Kind != ActorAgent {
		return ""
	}
	if !p.Agent {
		return "PROPERTY_OUT_OF_SCOPE"
	}
	if structural := p.Shape == registry.ShapeRef && !p.Named; !structural && !containsTier(p.Tiers, v.Tier) {
		return "TIER_NOT_ALLOWED"
	}
	return ""
}

// outranked is the write priority (plan 05 §10): a person's value is not an
// agent's to change, a stronger tier is not a weaker one's, and one tier's
// sources that disagree wait for a decision unless a reviewer made it.
func outranked(a Actor, v Value, prior map[string]any, same bool) string {
	if a.Kind != ActorAgent || prior == nil {
		return ""
	}
	if prior["by"] == string(ActorHuman) {
		return "HUMAN_LOCKED"
	}
	switch was := rankOf(prior); {
	case was < registry.Rank(v.Tier):
		return "STRONGER_VALUE_EXISTS"
	case was == registry.Rank(v.Tier) && !same && a.Reviewer == "":
		if src, _ := prior["source"].(string); src != "" && v.Source != "" && src != v.Source {
			return "SAME_TIER_CONFLICT"
		}
	}
	return ""
}

// rankOf is the rank of a stamped value; one with no tier ranks last, so any
// evidence beats a seed.
func rankOf(prior map[string]any) int {
	was, _ := prior["assurance"].(string)
	return registry.Rank(registry.Tier(was))
}

func priorDetail(prior map[string]any, value any) string {
	if prior == nil {
		return ""
	}
	return fmt.Sprintf("currently %v (%v %v)", value, prior["by"], prior["assurance"])
}

func (a *applier) stamp(v Value) map[string]any {
	st := map[string]any{"by": string(a.cs.Actor.Kind), "key": a.cs.Actor.Key, "at": a.s.now().UTC().Format(time.RFC3339)}
	if v.Tier != "" {
		st["assurance"] = string(v.Tier)
	}
	if v.Source != "" {
		st["source"] = v.Source
	}
	if a.cs.Actor.Reviewer != "" {
		st["reviewed_by"] = a.cs.Actor.Reviewer
	}
	return st
}

// sameValue compares a column as Postgres renders it in JSON with a validated
// value; numeric columns come back as numbers where money is a string.
func sameValue(cur, val any) bool {
	if cur == nil {
		return false
	}
	var norm any
	b, _ := json.Marshal(val)
	_ = json.Unmarshal(b, &norm)
	if reflect.DeepEqual(cur, norm) {
		return true
	}
	x, err1 := strconv.ParseFloat(fmt.Sprint(cur), 64)
	y, err2 := strconv.ParseFloat(fmt.Sprint(norm), 64)
	return err1 == nil && err2 == nil && x == y
}

func rowOf(ctx context.Context, tx store.DBTX, entity string, id int64) (map[string]any, bool, error) {
	row, err := returned(ctx, tx, `SELECT to_jsonb(t) FROM canon.`+entity+` t WHERE id = $1 FOR UPDATE`, []any{id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	return row, err == nil, err
}

func redirected(ctx context.Context, st *store.Queries, entity string, id int64) (int64, bool, error) {
	to, err := st.RedirectedTo(ctx, entity, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return to, err == nil, err
}

func holder(ctx context.Context, tx store.DBTX, entity, column string, val any, self int64) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM canon.`+entity+` WHERE `+column+` = $1 AND id <> $2 LIMIT 1`, val, self).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func containsTier(ts []registry.Tier, t registry.Tier) bool {
	for _, x := range ts {
		if x == t {
			return true
		}
	}
	return false
}

func intOf(v any) int {
	f, _ := v.(float64)
	return int(f)
}

// roots names the parent column a child row shows up under; an entity absent
// here is public on its own.
var roots = map[string][]struct{ entity, column string }{
	"work_title":      {{"work", "work_id"}},
	"work_part":       {{"work", "work_id"}},
	"book_work":       {{"work", "work_id"}},
	"release_content": {{"work", "work_id"}},
	"book_release":    {{"release", "release_id"}},
	"person_alias":    {{"person", "person_id"}},
	"org_name":        {{"org", "org_id"}},
	"credit":          {{"work", "work_id"}, {"work_part", "part_id"}, {"release", "release_id"}},
}

func rootOf(entity string, id int64, row map[string]any) (string, int64) {
	for _, r := range roots[entity] {
		if n, ok := row[r.column].(float64); ok && n != 0 {
			return r.entity, int64(n)
		}
	}
	return entity, id
}

func idOf(row map[string]any) int64 {
	n, _ := row["id"].(float64)
	return int64(n)
}

type cover struct {
	change  int
	release int64
	image   string
}

// sharedCover refuses an agent's cover that a release of another volume
// already has. A page line carries a placeholder or a lineup page's first
// image as readily as the book's own cover: 35 books were given one of 10 such
// images, noimage.png and syoei.gif among them, and each passed image(). It
// runs after the last change, when a new release's contents exist.
func (a *applier) sharedCover(ctx context.Context) error {
	if a.cs.Actor.Kind != ActorAgent {
		return nil
	}
	for _, c := range a.covers {
		other, err := a.st.CoverOfAnotherVolume(ctx, c.image, c.release)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		return Refused{{Change: c.change, Property: "cover_image", Code: "COVER_SHARED",
			Detail: fmt.Sprintf("release %d, another volume, already has image %s as its cover", other, c.image)}}
	}
	return nil
}
