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
