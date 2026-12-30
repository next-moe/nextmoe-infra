package service

import (
	"context"
	"testing"

	"api/internal/platform/catalog/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
)

// The Bangumi lane filed about 2,000 English adult games as Japanese, and the
// forum and LetMoe divide works by that language.
func TestSetWorkOLang(t *testing.T) {
	cleanTables(t)
	ctx := context.Background()
	mk := func(name, olang, provenance string) int64 {
		w := model.CatalogWork{MediumID: galgameMediumID, OLang: olang, DisplayName: name, ContentRating: model.ContentRatingR18,
			Extra: datatypes.JSON(`{}`), FieldProvenance: datatypes.JSON(provenance)}
		require.NoError(t, testDB.Create(&w).Error)
		require.NoError(t, testDB.Create(&model.CatalogWorkTitle{WorkID: w.ID, Lang: olang, Title: name, Kind: model.WorkTitleKindOfficial}).Error)
		return w.ID
	}
	plain := mk("Princess & Conquest", "ja", `{}`)
	require.NoError(t, testDB.Create(&model.CatalogWorkTitle{WorkID: plain, Lang: "ja", Title: "姫と征服", Kind: model.WorkTitleKindOfficial}).Error)
	curated := mk("CLANNAD", "ja", `{"olang":[{"source":"curated"}]}`)
	chinese := mk("Handyman Fantasy", "zh-Hans", `{}`)

	set := func(id int64, run bool) OLangOutcome {
		got, err := SetWorkOLang(ctx, testDB, id, "ja", "en", 1, "test", run)
		require.NoError(t, err)
		return got
	}
	langs := func(id int64) (out []string) {
		require.NoError(t, testDB.Raw(`SELECT olang FROM catalog_work WHERE id = ? UNION ALL
			(SELECT lang FROM catalog_work_title WHERE work_id = ? ORDER BY id)`, id, id).Scan(&out).Error)
		return out
	}
	assert.Equal(t, OLangSet, set(plain, false))
	assert.Equal(t, []string{"ja", "ja", "ja"}, langs(plain), "a dry run writes nothing")

	assert.Equal(t, OLangSet, set(plain, true))
	assert.Equal(t, []string{"en", "en", "ja"}, langs(plain), "a title in Japanese script stays Japanese")
	var rev model.CatalogRevision
	require.NoError(t, testDB.Where("entity_type = ? AND entity_id = ?", model.EntityTypeWork, plain).Order("revision DESC").First(&rev).Error)
	assert.JSONEq(t, `{"olang":"en"}`, string(rev.ChangedFields))
	assert.Equal(t, model.RevisionActionUpdated, rev.Action)

	assert.Equal(t, OLangCurated, set(curated, true))
	assert.Equal(t, OLangOther, set(chinese, true))
	assert.Equal(t, OLangGone, set(99999999, true))
	assert.Equal(t, []string{"ja", "ja"}, langs(curated))
}
