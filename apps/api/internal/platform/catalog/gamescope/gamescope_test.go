package gamescope

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNonVNGenre(t *testing.T) {
	for genre, want := range map[string]bool{
		"角色收集RPG":              true,
		"学園×青春×物語RPG":          true,
		"Programming Language": true,
		"Third-Person, Action": true,
		"2D対戦格闘":               true,
		"リズムゲーム":               true,
		"脱衣麻雀":                 true,
		"ADV":                  false,
		"恋愛AVG":                false,
		"AVG+ACT 真·武斗派学园恋爱喜剧": false,
		"ロールプレイングノベル":         false,
		"恐怖 / 动作 / 冒险":        false,
		"お嬢様育成シミュレーション":       false,
		"シミュレーション":            false,
		"":                    false,
		"同人ゲーム":               false,
	} {
		assert.Equal(t, want, NonVNGenre(genre), genre)
	}
}

func TestDLsiteNonVN(t *testing.T) {
	assert.True(t, DLsiteNonVN("RPG", "1"))
	assert.True(t, DLsiteNonVN("ETC", "1"))
	assert.False(t, DLsiteNonVN("ADV", "1"))
	assert.False(t, DLsiteNonVN("DNV", "1"))
	assert.False(t, DLsiteNonVN("RPG", "3"))
	assert.False(t, DLsiteNonVN("ACN", "2"))
}

func TestDLsiteStoreOwned(t *testing.T) {
	assert.True(t, DLsiteStoreOwned("VG02522", "シリアルテスト3"))
	for _, name := range []string{"【スマホ版】GREATER HEAL", "【Android版】作品", "[Smartphone Ver.] Work", "[Android 버전] 작품", "【手機版】作品", "[스마트폰 버전] 작품"} {
		assert.True(t, DLsiteStoreOwned("RG01001", name), name)
		assert.False(t, DLsiteStoreOwned("RG24114", name), name)
	}
	assert.False(t, DLsiteStoreOwned("RG01001", "移植ゲーム"))
	assert.False(t, DLsiteStoreOwned("RG01001", "スマホを拾ったら"))
}
