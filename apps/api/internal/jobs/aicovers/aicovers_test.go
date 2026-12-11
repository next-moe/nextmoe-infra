package aicovers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"api/internal/platform/catalog/migrate"
	"api/internal/platform/catalog/model"
	"api/internal/platform/catalog/seed"
	"api/internal/testsupport/dbtest"
	"api/pkg/imageclient"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

var testDB *gorm.DB

func TestMain(m *testing.M) {
	dsn, ok := dbtest.DSN()
	if !ok {
		fmt.Fprintln(os.Stderr, "SKIP: no TEST_DATABASE_DSN — DB-backed aicovers tests will skip individually")
		os.Exit(m.Run())
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL: cannot connect to the assigned test database")
		os.Exit(1)
	}
	if err := migrate.Run(db); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: catalog migrate failed: %v\n", err)
		os.Exit(1)
	}
	if err := seed.Run(db); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: catalog seed failed: %v\n", err)
		os.Exit(1)
	}
	testDB = db
	os.Exit(m.Run())
}

func reset(t *testing.T) {
	t.Helper()
	if testDB == nil {
		dbtest.Skip(t)
	}
	require.NoError(t, testDB.Exec(`TRUNCATE catalog_work_cover, catalog_work RESTART IDENTITY CASCADE`).Error)
}

func mkWork(t *testing.T, status int16) int64 {
	t.Helper()
	w := model.CatalogWork{MediumID: 1, OLang: "ja", DisplayName: "w", Status: status}
	require.NoError(t, testDB.Create(&w).Error)
	return w.ID
}

func mkCover(t *testing.T, workID int64, hash string, source int16, pinned bool, provenance string) {
	t.Helper()
	require.NoError(t, testDB.Exec(`INSERT INTO catalog_work_cover
		(work_id, image_hash, kind, sexual, source_id, portrait_pinned, field_provenance, created_at, updated_at)
		VALUES (?, ?, 'main', 1, ?, ?, ?::jsonb, now(), now())`, workID, hash, source, pinned, provenance).Error)
}

func fakeImageService(t *testing.T) *imageclient.Client {
	t.Helper()
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/image/upload" {
			n++
			_, _ = fmt.Fprintf(w, `{"code":0,"data":{"hash":"ai-%d","width":832,"height":1248}}`, n)
			return
		}
		_, _ = w.Write([]byte(`{"code":0,"data":{}}`))
	}))
	t.Cleanup(srv.Close)
	return imageclient.New(imageclient.Config{BaseURL: srv.URL, ClientID: "x", ClientSecret: "y"})
}

func writeProduct(t *testing.T, dir string, workID int64, origin string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d__%s.jpg", workID, origin)), []byte("jpeg"), 0o644))
}

func TestImportPinsTheRedrawAndSkipsWhatItMust(t *testing.T) {
	reset(t)
	ctx := context.Background()
	dir := t.TempDir()

	plain := mkWork(t, model.WorkStatusLive)
	mkCover(t, plain, "origin-plain", model.SourceVNDB, true, `{}`)
	writeProduct(t, dir, plain, "origin-plain")

	edited := mkWork(t, model.WorkStatusLive)
	mkCover(t, edited, "origin-edited", model.SourceVNDB, false, `{}`)
	mkCover(t, edited, "editor-choice", model.SourceCurated, true, `{}`)
	writeProduct(t, dir, edited, "origin-edited")

	done := mkWork(t, model.WorkStatusLive)
	mkCover(t, done, "origin-done", model.SourceVNDB, false, `{}`)
	mkCover(t, done, "earlier-redraw", model.SourceAIRedraw, true, `{}`)
	writeProduct(t, dir, done, "origin-done")

	merged := mkWork(t, model.WorkStatusMerged)
	mkCover(t, merged, "origin-merged", model.SourceVNDB, false, `{}`)
	writeProduct(t, dir, merged, "origin-merged")

	writeProduct(t, dir, plain+1000, "origin-missing")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644))

	r := &runner{db: testDB, cli: fakeImageService(t), stats: &Stats{}}
	products, bad, err := listProducts(dir)
	require.NoError(t, err)
	r.stats.Files, r.stats.BadName = len(products), bad
	for _, p := range products {
		r.handle(ctx, p, true)
	}

	assert.Equal(t, Stats{Files: 5, BadName: 1, Imported: 1, NoOrigin: 1, WorkGone: 1, Candidates: 2, Uploaded: 2, Inserted: 2, Pinned: 1, EditorPin: 1}, *r.stats)

	type row struct {
		ImageHash      string
		SourceID       int16
		Sexual         int16
		PortraitPinned bool
	}
	var got []row
	require.NoError(t, testDB.Raw(`SELECT image_hash, source_id, sexual, portrait_pinned FROM catalog_work_cover
		WHERE work_id = ? ORDER BY sort_order, image_hash`, plain).Scan(&got).Error)
	assert.Equal(t, []row{{"origin-plain", model.SourceVNDB, 1, false}, {"ai-1", model.SourceAIRedraw, 1, true}}, got,
		"the redraw takes the origin's grade and the machine pin")

	var editorPinned bool
	require.NoError(t, testDB.Raw(`SELECT portrait_pinned FROM catalog_work_cover WHERE work_id = ? AND image_hash = 'editor-choice'`,
		edited).Scan(&editorPinned).Error)
	assert.True(t, editorPinned, "an editor's pin is never lifted")
}

func TestReplaceSwapsTheEarlierRedrawAndDropRemovesIt(t *testing.T) {
	reset(t)
	ctx := context.Background()
	dir := t.TempDir()

	swapped := mkWork(t, model.WorkStatusLive)
	mkCover(t, swapped, "origin-swapped", model.SourceVNDB, false, `{}`)
	mkCover(t, swapped, "earlier-redraw", model.SourceAIRedraw, true, `{}`)
	writeProduct(t, dir, swapped, "origin-swapped")

	edited := mkWork(t, model.WorkStatusLive)
	mkCover(t, edited, "origin-edited", model.SourceVNDB, false, `{}`)
	mkCover(t, edited, "earlier-edited-redraw", model.SourceAIRedraw, true, `{"portrait_pinned":[{"source":"user"}]}`)
	writeProduct(t, dir, edited, "origin-edited")

	dropped := mkWork(t, model.WorkStatusLive)
	mkCover(t, dropped, "origin-dropped", model.SourceVNDB, false, `{}`)
	mkCover(t, dropped, "earlier-dropped-redraw", model.SourceAIRedraw, true, `{}`)
	dropFile := filepath.Join(t.TempDir(), "drop.txt")
	require.NoError(t, os.WriteFile(dropFile, []byte(fmt.Sprintf("%d\n%d\n", dropped, edited)), 0o644))

	r := &runner{db: testDB, cli: fakeImageService(t), replace: true, stats: &Stats{}}
	ids, err := readWorkIDs(dropFile)
	require.NoError(t, err)
	for _, id := range ids {
		require.NoError(t, r.drop(ctx, id, true))
	}
	products, _, err := listProducts(dir)
	require.NoError(t, err)
	for _, p := range products {
		r.handle(ctx, p, true)
	}

	assert.Equal(t, Stats{Imported: 1, Candidates: 1, Uploaded: 1, Inserted: 1, Replaced: 1, Pinned: 1, EditorPin: 1, Dropped: 1}, *r.stats)

	hashes := func(work int64) []string {
		var got []string
		require.NoError(t, testDB.Raw(`SELECT image_hash FROM catalog_work_cover WHERE work_id = ? AND source_id = ? ORDER BY image_hash`,
			work, model.SourceAIRedraw).Scan(&got).Error)
		return got
	}
	assert.Equal(t, []string{"ai-1"}, hashes(swapped), "the earlier redraw is gone and the new one carries the pin")
	assert.Equal(t, []string{"earlier-edited-redraw"}, hashes(edited), "an editor-pinned redraw is neither replaced nor dropped")
	assert.Empty(t, hashes(dropped))
}

func TestSFWVariantGoesInUnpinnedAndSafeAndPinsTheOrigin(t *testing.T) {
	reset(t)
	ctx := context.Background()
	dir := t.TempDir()

	bare := mkWork(t, model.WorkStatusLive)
	mkCover(t, bare, "origin-bare", model.SourceVNDB, false, `{}`)
	writeProduct(t, dir, bare, "origin-bare")

	pinned := mkWork(t, model.WorkStatusLive)
	mkCover(t, pinned, "origin-pinned", model.SourceVNDB, false, `{}`)
	mkCover(t, pinned, "upscale", model.SourceAIRedraw, true, `{}`)
	require.NoError(t, testDB.Exec(`UPDATE catalog_work_cover SET sexual = ? WHERE image_hash = 'upscale'`, model.SexualExplicit).Error)
	writeProduct(t, dir, pinned, "origin-pinned")

	done := mkWork(t, model.WorkStatusLive)
	mkCover(t, done, "origin-done", model.SourceVNDB, true, `{}`)
	require.NoError(t, testDB.Exec(`INSERT INTO catalog_work_cover (work_id, image_hash, kind, sexual, source_id, created_at, updated_at)
		VALUES (?, 'earlier-sfw', 'main', 0, ?, now(), now())`, done, model.SourceAIRedraw).Error)
	writeProduct(t, dir, done, "origin-done")

	r := &runner{db: testDB, cli: fakeImageService(t), sfw: true, stats: &Stats{}}
	products, _, err := listProducts(dir)
	require.NoError(t, err)
	for _, p := range products {
		r.handle(ctx, p, true)
	}
	assert.Equal(t, Stats{Imported: 1, Candidates: 2, Uploaded: 2, Inserted: 2, Pinned: 1}, *r.stats)

	type row struct {
		ImageHash      string
		SourceID       int16
		Sexual         int16
		PortraitPinned bool
	}
	rows := func(work int64) []row {
		var got []row
		require.NoError(t, testDB.Raw(`SELECT image_hash, source_id, sexual, portrait_pinned FROM catalog_work_cover
			WHERE work_id = ? ORDER BY sort_order, image_hash`, work).Scan(&got).Error)
		return got
	}
	assert.Equal(t, []row{{"origin-bare", model.SourceVNDB, 1, true}, {"ai-1", model.SourceAIRedraw, model.SexualSafe, false}}, rows(bare),
		"the origin takes the pin, the variant goes in safe and unpinned")
	assert.Equal(t, []row{{"origin-pinned", model.SourceVNDB, 1, false}, {"upscale", model.SourceAIRedraw, model.SexualExplicit, true},
		{"ai-2", model.SourceAIRedraw, model.SexualSafe, false}}, rows(pinned), "an existing pin stays where it is")
}

func TestSFWRefusesReplaceAndDrop(t *testing.T) {
	_, err := Run(context.Background(), nil, Opts{DSN: "x", Dir: "d", SFW: true, Replace: true})
	require.ErrorContains(t, err, "--sfw")
}
