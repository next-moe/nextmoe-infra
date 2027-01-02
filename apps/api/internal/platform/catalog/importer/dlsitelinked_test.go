package importer

import (
	"testing"

	"api/internal/platform/catalog/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func linkProduct(t *testing.T, workID int64, workno string) {
	t.Helper()
	require.NoError(t, testDB.Exec(`INSERT INTO catalog_external_ref (entity_type, entity_id, source_id, external_id, link_kind, matched_by)
		VALUES (5, ?, 4, ?, 2, 'curated')`, workID, workno).Error)
}

func TestUserLinkedProductAttaches(t *testing.T) {
	requireDLGamesDB(t)
	w := seedLiveWork(t, "潜入捜査官の中文名")
	linkProduct(t, w, "RJ01434555")
	insertDL(t, "RJ01434555", "潜入捜査官養成学校UATS～ルフリアの檻～", "RG1", "3", "ADV", "", "{}")
	st := runDLGames(t, false, 0, "")
	assert.Equal(t, 1, st.LinkedGroups)
	assert.Equal(t, w, workOfSKU(t, "RJ01434555"))
	assert.Equal(t, ruleDLsiteUserLink, matchedBySKU(t, "RJ01434555"))
}

func TestUserLinkOutranksBangumiAndTitle(t *testing.T) {
	requireDLGamesDB(t)
	linked := seedLiveWork(t, "LinkedHostGame")
	declared := seedLiveWork(t, "RankedProductGame")
	linkProduct(t, linked, "RJ420100")
	insertBgmInfobox(t, 4201, "RJ420100", "")
	seedBgmExact(t, declared, 4201)
	insertDL(t, "RJ420100", "RankedProductGame", "RG1", "3", "ADV", "", "{}")
	runDLGames(t, false, 0, "")
	assert.Equal(t, linked, workOfSKU(t, "RJ420100"))
}

func TestUserLinkedProductOfAnotherTypeAttachesButNeverMints(t *testing.T) {
	requireDLGamesDB(t)
	w := seedLiveWork(t, "愛玩用天使")
	linkProduct(t, w, "RJ058252")
	insertDL(t, "RJ058252", "愛玩用天使", "RG1", "3", "MOV", "", "{}")
	insertDL(t, "RJ058253", "別の動画", "RG1", "3", "MOV", "", "{}")
	st := runDLGames(t, false, 0, "")
	assert.Equal(t, w, workOfSKU(t, "RJ058252"))
	assert.Zero(t, workOfSKU(t, "RJ058253"))
	assert.Zero(t, st.MintedGroups)
}

func TestProductLinkedByTwoWorksIsSplit(t *testing.T) {
	requireDLGamesDB(t)
	linkProduct(t, seedLiveWork(t, "LinkedSplitOne"), "RJ420300")
	linkProduct(t, seedLiveWork(t, "LinkedSplitTwo"), "RJ420300")
	insertDL(t, "RJ420300", "LinkedSplitProduct", "RG1", "3", "ADV", "", "{}")
	st := runDLGames(t, false, 0, "")
	assert.Equal(t, 1, st.SplitGroups)
	assert.Zero(t, workOfSKU(t, "RJ420300"))
}

func TestLinkOnAClaimInReviewBindsNothing(t *testing.T) {
	requireDLGamesDB(t)
	w := seedClaimedWork(t, "PendingClaimHost")
	require.NoError(t, testDB.Exec(`UPDATE catalog_work SET claim_state = ? WHERE id = ?`, model.ClaimStatePending, w).Error)
	linkProduct(t, w, "RJ420400")
	insertDL(t, "RJ420400", "PendingClaimProduct", "RG1", "3", "ADV", "", "{}")
	st := runDLGames(t, false, 0, "")
	assert.Zero(t, st.LinkedGroups)
	assert.NotEqual(t, w, workOfSKU(t, "RJ420400"))
}

func TestEGLaneAttachesAUserLinkedProductInsteadOfMinting(t *testing.T) {
	requireDLGamesDB(t)
	w := seedLiveWork(t, "用户录入的译名")
	linkProduct(t, w, "RJ420500")
	require.NoError(t, testDB.Exec(`INSERT INTO games (id, dlsite_id) VALUES (900, 'RJ420500')`).Error)
	insertDL(t, "RJ420500", "EGだけが知る作品", "RG1", "3", "ADV", "", "{}")
	st, err := New(testDB, testDB, Options{}).RunEGDLsite(testDB)
	require.NoError(t, err)
	assert.Equal(t, 1, st.Attached)
	assert.Zero(t, st.Minted)
	assert.Equal(t, w, workOfSKU(t, "RJ420500"))
}

func TestEGLaneAttachesAProductTheBangumiEntryNames(t *testing.T) {
	requireDLGamesDB(t)
	w := seedLiveWork(t, "藍華絢濫の物語")
	insertBgmInfobox(t, 4207, "https://www.dlsite.com/maniax/announce/=/product_id/RJ420700.html", "")
	seedBgmExact(t, w, 4207)
	require.NoError(t, testDB.Exec(`INSERT INTO games (id, dlsite_id) VALUES (901, 'RJ420700')`).Error)
	insertDL(t, "RJ420700", "藍華絢濫の物語", "RG1", "3", "ACN", "", "{}")
	st, err := New(testDB, testDB, Options{}).RunEGDLsite(testDB)
	require.NoError(t, err)
	assert.Equal(t, 1, st.DeclaredAttached)
	assert.Equal(t, 1, st.Attached)
	assert.Zero(t, st.Minted)
	assert.Equal(t, w, workOfSKU(t, "RJ420700"))
}

func TestEGLaneLeavesTheBaseGameAnAddOnEntryNames(t *testing.T) {
	requireDLGamesDB(t)
	addOn := seedLiveWork(t, "清掃員伝説の追加編EX")
	insertBgmInfobox(t, 4208, "RJ420800", "")
	seedBgmExact(t, addOn, 4208)
	require.NoError(t, testDB.Exec(`INSERT INTO games (id, dlsite_id) VALUES (902, 'RJ420800')`).Error)
	insertDL(t, "RJ420800", "清掃員伝説の本編", "RG1", "3", "SLN", "", "{}")
	st, err := New(testDB, testDB, Options{}).RunEGDLsite(testDB)
	require.NoError(t, err)
	assert.Zero(t, st.DeclaredAttached)
	assert.Equal(t, 1, st.Minted)
	assert.NotEqual(t, addOn, workOfSKU(t, "RJ420800"))
}

func TestUserLinkTakesAProductFromAHiddenRelease(t *testing.T) {
	requireDLGamesDB(t)
	first, second := seedLiveWork(t, "漆黒の才媛 前編"), seedLiveWork(t, "漆黒の才媛 後編")
	seedDLRef(t, first, "RJ01320375")
	require.NoError(t, testDB.Exec(`UPDATE catalog_release SET deleted_at = now() WHERE work_id = ?`, first).Error)
	insertDL(t, "RJ01320375", "漆黒の才媛 後編", "RG1", "3", "ADV", "", "{}")

	runDLGames(t, false, 0, "")
	assert.Equal(t, first, workOfSKU(t, "RJ01320375"), "without a link the hidden release keeps the product out")

	linkProduct(t, second, "RJ01320375")
	st := runDLGames(t, false, 0, "")
	assert.Equal(t, 1, st.LinkedGroups)
	assert.Equal(t, second, workOfSKU(t, "RJ01320375"))
	assert.Equal(t, int64(1), scalarInt(t, `SELECT count(*) FROM catalog_external_ref WHERE entity_type = 6 AND external_id = 'RJ01320375'`))
}

func TestLinkedHiddenProductJoinsItsEditionsWork(t *testing.T) {
	requireDLGamesDB(t)
	host, wrong, linked := seedLiveWork(t, "EditionHost"), seedLiveWork(t, "HiddenHost"), seedLiveWork(t, "LinkedHost")
	seedDLRef(t, host, "RJ420600")
	seedDLRef(t, wrong, "RJ420601")
	require.NoError(t, testDB.Exec(`UPDATE catalog_release SET deleted_at = now() WHERE work_id = ?`, wrong).Error)
	linkProduct(t, linked, "RJ420601")
	insertDL(t, "RJ420600", "EditionProduct", "RG1", "3", "ADV", "", editionsJSON("RJ420600", "RJ420601"))
	insertDL(t, "RJ420601", "EditionProduct CN", "RG1", "3", "ADV", "", editionsJSON("RJ420600", "RJ420601"))

	st := runDLGames(t, false, 0, "")
	assert.Equal(t, 1, st.EditionGroups)
	assert.Equal(t, host, workOfSKU(t, "RJ420601"))
}
