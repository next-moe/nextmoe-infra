package workratings

import (
	"context"
	"testing"

	"api/internal/platform/catalog/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRatingsReadTheMostVotedEdition(t *testing.T) {
	clean(t)
	ctx := context.Background()
	reg, err := resolveRegistry(ctx, testDB)
	require.NoError(t, err)
	gal := reg.galgameMedium

	wWA2 := mkWork(t, gal, "white-album-2", nil)
	mkEGGame(t, 2001, p(84), 2044)
	mkEGGame(t, 2002, p(94), 2634)
	mkEGGame(t, 2003, p(96), 9000)
	mkAnchor(t, wWA2, "2001", reg.egSource, model.LinkKindExact, "rule:eg-xlink:vndb+egvndb")
	mkAnchor(t, wWA2, "2002", reg.egSource, model.LinkKindRelated, "rule:eg-xlink:vndb+egvndb")
	mkAnchor(t, wWA2, "2003", reg.egSource, model.LinkKindRelated, "rule:eg-xlink-multi")

	wAfter := mkWork(t, gal, "mini-after-story", nil)
	mkEGGame(t, 2010, p(75), 161)
	mkAnchor(t, wAfter, "2010", reg.egSource, model.LinkKindExact, "rule:eg-xlink:vndb+egvndb")
	mkAnchor(t, wAfter, "2003", reg.egSource, model.LinkKindRelated, "rule:eg-transplant")

	wPack := mkWork(t, gal, "packed", nil)
	mkEGGame(t, 2020, p(70), 5)
	mkEGGame(t, 2021, p(80), 500)
	mkAnchor(t, wPack, "2020", reg.egSource, model.LinkKindExact, "rule:test")
	mkAnchor(t, wPack, "2021", reg.egSource, model.LinkKindRelated, "rule:eg-pack")

	wNoExact := mkWork(t, gal, "related-only", nil)
	mkEGGame(t, 2030, p(90), 900)
	mkAnchor(t, wNoExact, "2030", reg.egSource, model.LinkKindRelated, "rule:eg-xlink:vndb")

	wAbsorbed := mkWork(t, gal, "absorbed-dup", nil)
	wGone := mkWork(t, gal, "deleted-dup", nil)
	mkEGGame(t, 2040, p(60), 10)
	mkEGGame(t, 2041, p(88), 300)
	mkAnchor(t, wAbsorbed, "2040", reg.egSource, model.LinkKindExact, "rule:test")
	mkAnchor(t, wAbsorbed, "2041", reg.egSource, model.LinkKindRelated, "merge:absorb")
	mkAnchor(t, wGone, "2041", reg.egSource, model.LinkKindExact, "rule:test")
	require.NoError(t, testDB.Exec(`UPDATE catalog_work SET deleted_at = now() WHERE id = ?`, wGone).Error)

	mkSubject(t, 3001, 9.3, 0, `{"9":100,"10":132}`)
	mkSubject(t, 3002, 8.2, 238, `{"8":3000,"9":2951}`)
	mkSubject(t, 3003, 9.0, 50, `{"9":9000}`)
	mkAnchor(t, wWA2, "3001", reg.bangumiSource, model.LinkKindExact, "rule:bgm-type4-gated")
	mkAnchor(t, wWA2, "3002", reg.bangumiSource, model.LinkKindRelated, "merge:absorb")
	mkAnchor(t, wWA2, "3003", reg.bangumiSource, model.LinkKindRelated, "merge:absorb-bundle")

	wShared := mkWork(t, gal, "shares-a-subject", nil)
	wOwner := mkWork(t, gal, "owns-the-subject", nil)
	mkSubject(t, 3010, 7.0, 0, `{"7":10}`)
	mkSubject(t, 3011, 7.5, 0, `{"7":40,"8":60}`)
	mkAnchor(t, wShared, "3010", reg.bangumiSource, model.LinkKindExact, "rule:test")
	mkAnchor(t, wShared, "3011", reg.bangumiSource, model.LinkKindRelated, "rule:bgm-edition-guard")
	mkAnchor(t, wOwner, "3011", reg.bangumiSource, model.LinkKindExact, "rule:test")

	st, err := Run(ctx, runOpts(true))
	require.NoError(t, err)
	assert.Equal(t, 3, st.BgmCandidates)
	assert.Equal(t, 4, st.EgCandidates, "a work with no exact EG anchor stays out")
	assert.Equal(t, 4, st.EgPlanned)

	rating := func(work int64, source int16) model.CatalogWorkRating {
		t.Helper()
		var r model.CatalogWorkRating
		require.NoError(t, testDB.Where("work_id = ? AND source_id = ?", work, source).First(&r).Error)
		return r
	}

	r := rating(wWA2, reg.egSource)
	assert.InDelta(t, 94, r.Score, 1e-9, "the related edition outvotes the exact anchor; the multi-work bundle is not the work's own")
	assert.Equal(t, 2634, r.VoteCount)
	r = rating(wAfter, reg.egSource)
	assert.InDelta(t, 75, r.Score, 1e-9, "an entry another live work holds is not this work's edition")
	r = rating(wPack, reg.egSource)
	assert.InDelta(t, 70, r.Score, 1e-9, "a pack is never an edition")
	assert.EqualValues(t, 0, ratingCount(t, "WHERE work_id = ?", wNoExact))
	r = rating(wAbsorbed, reg.egSource)
	assert.InDelta(t, 88, r.Score, 1e-9, "a deleted work's holding does not make the entry shared")

	r = rating(wWA2, reg.bangumiSource)
	assert.InDelta(t, 8.2, r.Score, 1e-9)
	assert.Equal(t, 5951, r.VoteCount, "the absorbed subject outvotes the exact one; the bundle is excluded")
	require.NotNil(t, r.Rank)
	assert.Equal(t, 238, *r.Rank, "rank travels with the subject that was read")
	r = rating(wShared, reg.bangumiSource)
	assert.InDelta(t, 7.0, r.Score, 1e-9, "a subject another live work holds stays that work's")
	r = rating(wOwner, reg.bangumiSource)
	assert.InDelta(t, 7.5, r.Score, 1e-9)
}
