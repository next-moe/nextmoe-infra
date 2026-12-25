package merge

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"api/internal/canon/canontest"
)

func TestEveryReferenceIsMovedOrExcludedByName(t *testing.T) {
	pool, _ := canontest.Client(t)
	for entity, want := range map[string][]string{
		"work":      {"book_work.work_id true []", "credit.work_id false []", "release_content.work_id false []", "work_part.work_id false []", "work_title.work_id false []"},
		"work_part": {"credit.part_id false []", "library_part_progress.part_id false [[actor_uid]]", "release_content.part_id false []", "work_part.parent_id false []"},
		"release":   {"book_release.release_id true []", "credit.release_id false []", "release_content.release_id false []"},
		"person":    {"person_alias.person_id false []"},
		"org":       {"book_release.publisher_id false []", "book_release.label_id false []", "credit.org_id false []", "org.parent_id false []", "org_name.org_id false []"},
	} {
		refs, err := referencing(context.Background(), pool, entity)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range refs {
			got = append(got, fmt.Sprintf("%s.%s %v %v", r.table, r.column, r.unique, r.peers))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s is referenced by\n%q, want\n%q", entity, got, want)
		}
	}

	// Why each of these stays behind is said at polymorphic.
	excluded := []string{"hold", "identity_key", "revision", "takedown"}
	for _, r := range canontest.Rows[struct{ TableName string }](t, pool, `SELECT table_name::text FROM information_schema.columns
		WHERE table_schema = 'canon' AND column_name IN ('entity', 'entity_id') GROUP BY table_name HAVING count(*) = 2`) {
		if !slices.Contains(polymorphic, r.TableName) && !slices.Contains(excluded, r.TableName) {
			t.Errorf("%s names entities by (entity, entity_id) and a merge neither moves nor excludes it", r.TableName)
		}
	}
}
