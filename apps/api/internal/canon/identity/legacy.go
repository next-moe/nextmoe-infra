package identity

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// LegacySchema is where the legacy catalog lives until P5 (D1); a variable so
// that tests stand up their own instead of the shared public tables. Everything
// here only reads it, and answers "nothing" once it is gone.
var LegacySchema = "public"

var legacyTables = map[string]struct {
	table      string
	entityType int
	// alive is false for a row the legacy catalog no longer serves.
	alive string
}{
	"work":         {"catalog_work", 5, "t.deleted_at IS NULL"},
	"person":       {"catalog_person", 0, "t.deleted_at IS NULL"},
	"person_alias": {"catalog_credit_name", 1, "TRUE"},
	"org":          {"catalog_label", 3, "t.deleted_at IS NULL"},
	"release":      {"catalog_release", 6, "t.deleted_at IS NULL"},
}

var legacyMedia = map[string]int{"game": 1, "manga": 2, "novel": 3, "anime": 4, "audio": 5}

func live(alive string, entityType int) string {
	return alive + fmt.Sprintf(` AND NOT EXISTS (SELECT 1 FROM %s.catalog_redirect r WHERE r.entity_type = %d AND r.old_id = t.id AND r.revoked_at IS NULL)`, LegacySchema, entityType)
}

func legacyPresent(ctx context.Context, q Querier, table string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL AND to_regclass($2) IS NOT NULL`, LegacySchema+"."+table, LegacySchema+".catalog_redirect").Scan(&ok)
	return ok, err
}

func findLegacy(ctx context.Context, q Querier, entity, medium string, keys []string) ([]Candidate, error) {
	lt, ok := legacyTables[entity]
	if !ok {
		return nil, nil
	}
	if ok, err := legacyPresent(ctx, q, lt.table); err != nil || !ok {
		return nil, err
	}
	alive := live(lt.alive, lt.entityType)
	switch entity {
	case "work":
		return legacyWorks(ctx, q, medium, keys, alive)
	case "person_alias":
		// A credit name nothing credits is not migrated (D19).
		return legacyNames(ctx, q, hits("catalog_credit_name", "name_norm", "catalog_name_alias", "credit_name_id")+
			` SELECT t.id, t.name FROM hit JOIN `+LegacySchema+`.catalog_credit_name t ON t.id = hit.id
			WHERE EXISTS (SELECT 1 FROM `+LegacySchema+`.catalog_credit c WHERE c.credit_name_id = t.id) AND `+alive+` ORDER BY 1`, keys)
	case "org":
		return legacyNames(ctx, q, hits("catalog_label", "display_name_norm", "catalog_label_alias", "label_id")+
			` SELECT t.id, t.display_name FROM hit JOIN `+LegacySchema+`.catalog_label t ON t.id = hit.id WHERE `+alive+` ORDER BY 1`, keys)
	}
	return nil, nil
}

// hits finds owners by their own name or an alias's. Two arms, not one OR over a
// join: each arm uses its expression index (catalog migrate, section 12).
func hits(owner, norm, alias, ownerID string) string {
	return fmt.Sprintf(`WITH hit AS MATERIALIZED (SELECT id FROM %[1]s.%[2]s WHERE replace(%[3]s, ' ', '') = ANY($1)
		UNION SELECT %[5]s FROM %[1]s.%[4]s WHERE replace(name_norm, ' ', '') = ANY($1))`, LegacySchema, owner, norm, alias, ownerID)
}

// legacyWorks compares keys in Go: the key drops punctuation Postgres classes
// depend on the collation for, and a book medium holds about a thousand works.
func legacyWorks(ctx context.Context, q Querier, medium string, keys []string, alive string) ([]Candidate, error) {
	m, ok := legacyMedia[medium]
	if !ok {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT t.id, t.display_name, x.title FROM `+LegacySchema+`.catalog_work t
		LEFT JOIN `+LegacySchema+`.catalog_work_title x ON x.work_id = t.id AND x.mt_model IS NULL
		WHERE t.medium_id = $1 AND `+alive+` ORDER BY t.id`, m)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Candidate
	for rows.Next() {
		var id int64
		var label string
		var title *string
		if err := rows.Scan(&id, &label, &title); err != nil {
			return nil, err
		}
		if len(out) > 0 && out[len(out)-1].ID == id {
			continue
		}
		hit := func(s string) bool {
			return slices.ContainsFunc(TitleKeys(s), func(k string) bool { return slices.Contains(keys, k) })
		}
		if hit(label) || (title != nil && hit(*title)) {
			out = append(out, Candidate{OriginLegacy, id, label})
		}
	}
	return out, rows.Err()
}

func legacyNames(ctx context.Context, q Querier, query string, keys []string) ([]Candidate, error) {
	rows, err := q.Query(ctx, query, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Candidate
	for rows.Next() {
		c := Candidate{Origin: OriginLegacy}
		if err := rows.Scan(&c.ID, &c.Label); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Adoptable refuses a legacy id a new canon entity may not take over: one the
// legacy catalog does not serve, one merged away, or a work of another medium.
func Adoptable(ctx context.Context, q Querier, entity, medium string, id int64) (string, error) {
	lt, ok := legacyTables[entity]
	if !ok {
		return entity + " has no legacy family", nil
	}
	if ok, err := legacyPresent(ctx, q, lt.table); err != nil {
		return "", err
	} else if !ok {
		return "the legacy catalog is not in this database", nil
	}
	cond := live(lt.alive, lt.entityType)
	args := []any{id}
	if entity == "work" {
		m, ok := legacyMedia[medium]
		if !ok {
			return "medium " + medium + " has no legacy counterpart", nil
		}
		cond += " AND t.medium_id = $2"
		args = append(args, m)
	}
	var found bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+LegacySchema+`.`+lt.table+` t WHERE t.id = $1 AND `+cond+`)`, args...).Scan(&found); err != nil {
		return "", err
	}
	if !found {
		return fmt.Sprintf("legacy %s %d is not live, was merged, or is of another medium", entity, id), nil
	}
	return "", nil
}

// LegacySurvivor is the id a legacy entity goes by now: its own, or that of the
// entity it was merged into. An id written down in a file (seed/orgs.json) goes
// stale the day the legacy catalog merges it away.
func LegacySurvivor(ctx context.Context, q Querier, entity string, id int64) (int64, error) {
	lt, ok := legacyTables[entity]
	if !ok {
		return id, nil
	}
	if ok, err := legacyPresent(ctx, q, lt.table); err != nil || !ok {
		return id, err
	}
	err := q.QueryRow(ctx, `WITH RECURSIVE chain AS (
			SELECT $1::bigint AS id, 0 AS hop
			UNION ALL
			SELECT r.current_id, c.hop + 1 FROM chain c JOIN `+LegacySchema+`.catalog_redirect r
				ON r.entity_type = $2 AND r.old_id = c.id AND r.revoked_at IS NULL WHERE c.hop < 10)
		SELECT id FROM chain ORDER BY hop DESC LIMIT 1`, id, lt.entityType).Scan(&id)
	return id, err
}

// LegacyPerson is the person a legacy credit name hangs under; 0 when it
// stands alone, or the legacy catalog hides the link, and it gets a person of
// its own (D19).
func LegacyPerson(ctx context.Context, q Querier, creditName int64) (int64, error) {
	var person int64
	err := q.QueryRow(ctx, `SELECT COALESCE(p.id, 0) FROM `+LegacySchema+`.catalog_credit_name t
		LEFT JOIN `+LegacySchema+`.catalog_person p ON p.id = t.person_id AND p.deleted_at IS NULL AND t.link_visibility = 0 WHERE t.id = $1`, creditName).Scan(&person)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return person, err
}
