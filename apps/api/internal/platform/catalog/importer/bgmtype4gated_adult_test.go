package importer

import (
	"fmt"
	"testing"

	"api/internal/platform/catalog/steamfacts"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type steamBook map[string]steamfacts.Facts

func (b steamBook) Look(app string) (steamfacts.Facts, bool) {
	f, ok := b[app]
	return f, ok
}

func setSteamApp(t *testing.T, id int64, app string) {
	t.Helper()
	box := fmt.Sprintf(`{"Fields":[{"Key":"链接","Value":"https://store.steampowered.com/app/%s/x/"}]}`, app)
	require.NoError(t, testDB.Exec(`UPDATE src_bangumi.subject SET infobox_parsed = ?::jsonb WHERE id = ?`, box, id).Error)
}

// On 2026-12-27 the survey wanted 700 works, about 580 of them Steam games that
// only their adult flag admitted, and the weekly import stopped at its ceiling.
func TestAnAdultFlagAloneNeedsSteamToVouch(t *testing.T) {
	clean(t)
	require.NoError(t, testDB.Exec(`ALTER TABLE games ADD COLUMN IF NOT EXISTS gamename text`).Error)
	require.NoError(t, testDB.Exec(`TRUNCATE src_vndb.releases_titles`).Error)

	for id, name := range map[int64]string{
		5001: "Supports Chinese", 5002: "Well Recommended", 5003: "Almost Recommended",
		5004: "Gone From The Store", 5005: "Never Asked About", 5006: "No Store Link", 5009: "Adult For Its Violence",
	} {
		seedSubject(t, id, name, "", `["PC","R18","游戏"]`, "", true)
	}
	seedSubject(t, 5007, "Tagged As A Novel", "", `["PC","AVG","游戏"]`, "", true)
	seedSubject(t, 5008, "Has A Chinese Name", "有中文名的游戏", `["PC","游戏"]`, "", true)
	for i, id := range []int64{5001, 5002, 5003, 5004, 5005, 5009} {
		setSteamApp(t, id, fmt.Sprint(201+i))
	}
	steam := steamBook{
		"201": {Found: true, Sexual: true, Chinese: true, English: true},
		"202": {Found: true, Sexual: true, English: true, Recommendations: 100},
		"203": {Found: true, Sexual: true, English: true, Recommendations: 99},
		"204": {Recommendations: 500},
		"206": {Found: true, English: true, Chinese: true, Recommendations: 500},
	}

	st, err := New(testDB, testDB, Options{Steam: steam}).RunBgmType4Gated(testDB)
	require.NoError(t, err)
	assert.Equal(t, 2, st.AdultOnSteam)
	assert.Equal(t, 5, st.HeldAdultOnly, "5003 to 5006, 5009")
	assert.Equal(t, 4, st.WorksCreated)
	for ext, lang := range map[string]string{"5001": "en", "5002": "en", "5007": "ja", "5008": "ja"} {
		id := workIDByBgmExt(t, ext)
		require.NotZero(t, id, ext)
		var olang, title string
		require.NoError(t, testDB.Raw(`SELECT olang FROM catalog_work WHERE id = ?`, id).Scan(&olang).Error)
		require.NoError(t, testDB.Raw(`SELECT lang FROM catalog_work_title WHERE work_id = ? ORDER BY id LIMIT 1`, id).Scan(&title).Error)
		assert.Equal(t, []string{lang, lang}, []string{olang, title}, ext)
	}

	steam["203"] = steamfacts.Facts{Found: true, Sexual: true, English: true, Recommendations: 150}
	st, err = New(testDB, testDB, Options{Steam: steam}).RunBgmType4Gated(testDB)
	require.NoError(t, err)
	assert.Equal(t, 1, st.WorksCreated, "a held subject is asked about again")
	assert.NotZero(t, workIDByBgmExt(t, "5003"))
}

func TestWithoutSteamAnAdultFlagAloneIsHeld(t *testing.T) {
	clean(t)
	require.NoError(t, testDB.Exec(`ALTER TABLE games ADD COLUMN IF NOT EXISTS gamename text`).Error)
	seedSubject(t, 6001, "Adult Flag Only", "", `["PC","游戏"]`, "", true)
	setSteamApp(t, 6001, "301")
	st, err := New(testDB, testDB, Options{DryRun: true}).RunBgmType4Gated(testDB)
	require.NoError(t, err)
	assert.Zero(t, st.ToCreate)
	assert.Equal(t, 1, st.HeldAdultOnly)
}

func TestADLCIsNotAWork(t *testing.T) {
	clean(t)
	require.NoError(t, testDB.Exec(`ALTER TABLE games ADD COLUMN IF NOT EXISTS gamename text`).Error)
	seedSubject(t, 7001, "性処理用勇者-DLC02-", "", `["PC","VN","R18"]`, "", true)
	seedSubject(t, 7002, "追加場面DLC「特典パック」", "", `["PC","VN","R18"]`, "", true)
	seedSubject(t, 7003, "Handlcraft Story 物語", "", `["PC","VN","R18"]`, "", true)
	st, err := New(testDB, testDB, Options{DryRun: true}).RunBgmType4Gated(testDB)
	require.NoError(t, err)
	assert.Equal(t, 2, st.ExcludedDLC)
	assert.Equal(t, 1, st.ToCreate, "the letters inside a word do not count")
}
