package seed

import (
	"context"
	"fmt"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/identity"
	"api/internal/canon/store"
)

func TestTheSeedIsWellFormed(t *testing.T) {
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	keys, names, legacy := map[string]bool{}, map[string]bool{}, map[int64]bool{}
	for _, o := range list {
		if keys[o.Key] || (o.Parent != "" && !keys[o.Parent]) || len(o.Names) == 0 {
			t.Errorf("%s: duplicate key, late parent or no name", o.Key)
		}
		if o.LegacyID != 0 && legacy[o.LegacyID] {
			t.Errorf("%s takes over a legacy id another organization took", o.Key)
		}
		keys[o.Key], legacy[o.LegacyID] = true, true
		for _, n := range o.Names {
			if names[identity.NameKey(n.Text)] {
				t.Errorf("%s: %s is another organization's name", o.Key, n.Text)
			}
			names[identity.NameKey(n.Text)] = true
		}
	}
}

func TestSeedingTwiceWritesOnce(t *testing.T) {
	client, db := canontest.Client(t)
	canontest.Legacy(t, db)
	ctx := context.Background()
	if _, err := db.Exec(fmt.Sprintf(`INSERT INTO %s.catalog_label (id, display_name) VALUES (9931, '角川スニーカー文庫')`, identity.LegacySchema)); err != nil {
		t.Fatal(err)
	}
	first, err := Orgs(ctx, client)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Orgs(ctx, client)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(first) != fmt.Sprint(again) {
		t.Errorf("%v then %v", first, again)
	}
	if n := canontest.Count(t, client, `org_name WHERE text = $1`, "富士見ファンタジア文庫"); n != 1 {
		t.Errorf("%d rows of one name", n)
	}
	canontest.Exec(t, client, `DELETE FROM canon.org_name WHERE text = $1`, "台灣角川股份有限公司")
	if _, err := Orgs(ctx, client); err != nil {
		t.Fatal(err)
	}
	if n := canontest.Count(t, client, `org_name WHERE text = $1 AND org_id = $2`, "台灣角川股份有限公司", first["kadokawa-tw"]); n != 1 {
		t.Errorf("a name the file gained is written once on the next run, got %d", n)
	}
	sneaker, err := store.New(client).OrgByID(ctx, first["sneaker"])
	if err != nil || sneaker.ParentID == nil || *sneaker.ParentID != first["kadokawa"] {
		t.Errorf("the label belongs to its publisher: %+v", sneaker)
	}
}

func TestASeedIdTheLegacyCatalogMergedAwayGoesToTheSurvivor(t *testing.T) {
	client, db := canontest.Client(t)
	canontest.Legacy(t, db)
	if _, err := db.Exec(fmt.Sprintf(`INSERT INTO %[1]s.catalog_label (id, display_name, deleted_at) VALUES
			(9941, '小学館', now()), (9942, '小学館', now()), (9943, 'Shogakukan', NULL), (9944, 'Production I.G', NULL), (9945, 'IG', NULL), (9946, 'gone', now());
		INSERT INTO %[1]s.catalog_redirect VALUES (3, 9941, 9942, NULL), (3, 9942, 9943, NULL), (3, 9944, 9945, now()), (1, 9943, 9945, NULL)`, identity.LegacySchema)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		why      string
		id, want int64
	}{
		{"merged twice", 9941, 9943},
		{"a merger taken back, and a person's redirect of the same number", 9944, 9944},
		{"deleted, not merged", 9946, 0},
		{"no legacy id", 0, 0},
	} {
		if got, err := adopted(context.Background(), client, Org{Key: c.why, LegacyID: c.id}); err != nil || got != c.want {
			t.Errorf("%s: %d takes over %d, %v; want %d", c.why, c.id, got, err, c.want)
		}
	}
}
