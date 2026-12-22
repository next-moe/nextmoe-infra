package dlsitegenres

import (
	"context"
	"testing"

	"api/internal/platform/catalog/editspec"
	"api/internal/platform/catalog/model"
	"api/internal/platform/editing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeclaredAITag(t *testing.T) {
	for options, want := range map[string]string{
		"SND#MV2#TRI#AIG#JPN": tagAIGenerated,
		"AIP#JPN#TRI#REV":     tagAIPartlyUsed,
		"AIP#AIG":             tagAIGenerated,
		"SND#JPN":             "",
		"XAIG#AIPX":           "",
		"":                    "",
	} {
		assert.Equal(t, want, declaredAITag(options), options)
	}
}

func TestAIDeclarationFollowsTheStore(t *testing.T) {
	clean(t)
	truncate := func() {
		for _, tbl := range []string{"edit_suppressed_row", "catalog_tag_source_map", "catalog_tag"} {
			require.NoError(t, testDB.Exec("TRUNCATE "+tbl+" RESTART IDENTITY CASCADE").Error)
		}
	}
	truncate()
	t.Cleanup(truncate)
	ctx := context.Background()
	reg, err := resolveRegistry(ctx, testDB)
	require.NoError(t, err)
	mkTaxonomy(t, 226, "zh_CN", "女教师")

	tagIDs := map[string]int64{}
	for _, name := range []string{tagAIGenerated, tagAIPartlyUsed} {
		tag := model.CatalogTag{Name: name, Tier: model.TagTierLongtail, Kind: model.TagKindMeta}
		require.NoError(t, testDB.Create(&tag).Error)
		require.NoError(t, testDB.Create(&model.CatalogTagSourceMap{
			SourceID: reg.curatedSource, SourceName: name, TagID: tag.ID,
		}).Error)
		tagIDs[name] = tag.ID
	}

	mk := func(name, workno, options string) int64 {
		id := mkWork(t, reg.galgameMedium, name, nil)
		mkReleaseAnchor(t, id, workno, reg.dlsiteSource, model.LinkKindExact)
		mkMirrorWork(t, workno, "")
		setOptions(t, workno, options)
		return id
	}
	whole := mk("whole", "RJ600001", "SND#AIG#JPN")
	partly := mk("partly", "RJ600002", "AIP#JPN")
	none := mk("none", "RJ600003", "SND#JPN")
	refused := mk("refused", "RJ600004", "AIG#JPN")
	require.NoError(t, testDB.Create(&editing.SuppressedRow{
		EntityType: editspec.TypeWork, EntityID: refused, FieldKey: editspec.FieldWorkTagIDs,
		IdentityKey: editspec.WorkTagIdentity(tagIDs[tagAIGenerated]),
	}).Error)

	dry, err := Run(ctx, runOpts(false))
	require.NoError(t, err)
	assert.Equal(t, 2, dry.AIGenerated)
	assert.Equal(t, 1, dry.AIPartlyUsed)
	assert.EqualValues(t, 0, tagCount(t, ""))

	st, err := Run(ctx, runOpts(true))
	require.NoError(t, err)
	assert.Equal(t, 2, st.Written)
	assert.Equal(t, 1, st.Suppressed, "an editor's removal outlives the store declaration")
	assert.EqualValues(t, 1, tagCount(t, "WHERE work_id = ? AND name = ? AND source_id = ?", whole, tagAIGenerated, reg.dlsiteSource))
	assert.EqualValues(t, 1, tagCount(t, "WHERE work_id = ? AND name = ?", partly, tagAIPartlyUsed))
	assert.EqualValues(t, 0, tagCount(t, "WHERE work_id IN (?, ?)", none, refused))
	for name, id := range tagIDs {
		var got int64
		require.NoError(t, testDB.Raw(`SELECT tag_id FROM catalog_tag_source_map WHERE source_id = ? AND source_name = ?`,
			reg.dlsiteSource, name).Scan(&got).Error)
		assert.Equal(t, id, got, "%s resolves to its canonical tag", name)
	}

	require.NoError(t, testDB.Create(&model.CatalogWorkTag{
		WorkID: whole, Name: tagAIGenerated, SourceID: reg.curatedSource,
	}).Error)
	setOptions(t, "RJ600001", "SND#JPN")
	setOptions(t, "RJ600002", "AIG#JPN")

	dry, err = Run(ctx, runOpts(false))
	require.NoError(t, err)
	assert.Equal(t, 2, dry.AIRetracted)
	assert.EqualValues(t, 3, tagCount(t, ""), "a dry run retracts nothing")

	st, err = Run(ctx, runOpts(true))
	require.NoError(t, err)
	assert.Equal(t, 2, st.AIRetracted)
	assert.EqualValues(t, 0, tagCount(t, "WHERE work_id = ? AND source_id = ?", whole, reg.dlsiteSource))
	assert.EqualValues(t, 1, tagCount(t, "WHERE work_id = ? AND source_id = ?", whole, reg.curatedSource),
		"an editor's own tag is not the store's to withdraw")
	assert.EqualValues(t, 0, tagCount(t, "WHERE work_id = ? AND name = ?", partly, tagAIPartlyUsed))
	assert.EqualValues(t, 1, tagCount(t, "WHERE work_id = ? AND name = ?", partly, tagAIGenerated))

	require.NoError(t, testDB.Exec(`UPDATE dlsitegenres_dl.works SET product_json = NULL WHERE workno = 'RJ600002'`).Error)
	st, err = Run(ctx, runOpts(true))
	require.NoError(t, err)
	assert.Zero(t, st.AIRetracted, "a mirror row without product data says nothing")
	assert.EqualValues(t, 1, tagCount(t, "WHERE work_id = ? AND name = ?", partly, tagAIGenerated))
}

func TestAPortsAIDeclarationIsNotTheOriginals(t *testing.T) {
	clean(t)
	ctx := context.Background()
	reg, err := resolveRegistry(ctx, testDB)
	require.NoError(t, err)
	mkTaxonomy(t, 226, "zh_CN", "女教师")

	mk := func(name string, options map[string]string) int64 {
		id := mkWork(t, reg.galgameMedium, name, nil)
		for workno, o := range options {
			mkReleaseAnchor(t, id, workno, reg.dlsiteSource, model.LinkKindExact)
			if o != "missing" {
				mkMirrorWork(t, workno, "")
				setOptions(t, workno, o)
			}
		}
		return id
	}
	ported := mk("ported", map[string]string{"RJ076182": "SND#JPN", "RJ01691326": "AIP#SBK"})
	unknown := mk("unknown", map[string]string{"VJ003817": "missing", "RJ01465571": "AIP#SBK"})
	original := mk("original", map[string]string{"RJ434056": "AIP#JPN", "RJ01018804": "JPN"})

	st, err := Run(ctx, runOpts(true))
	require.NoError(t, err)
	assert.Equal(t, 1, st.AIPartlyUsed)
	assert.EqualValues(t, 0, tagCount(t, "WHERE work_id = ?", ported))
	assert.EqualValues(t, 0, tagCount(t, "WHERE work_id = ?", unknown), "an original the mirror lacks is not spoken for by its port")
	assert.EqualValues(t, 1, tagCount(t, "WHERE work_id = ? AND name = ?", original, tagAIPartlyUsed))
}

func setOptions(t *testing.T, workno, options string) {
	t.Helper()
	require.NoError(t, testDB.Exec(
		`UPDATE dlsitegenres_dl.works SET product_json = jsonb_build_object('options', ?::text) WHERE workno = ?`,
		options, workno).Error)
}
