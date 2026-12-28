package verify

import (
	"testing"

	"api/internal/canon/registry"
)

func TestAMinusSignThatStandsForALongVowel(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"ガル・フォ－ス黒い妖鬼のフ－", "ガル・フォース黒い妖鬼のフー"},
		{"タイムダイバ－・ゴ－バイザ－１", "タイムダイバー・ゴーバイザー１"},
		{"グロ－リ－戦記１ 幻の兵法書", "グローリー戦記１ 幻の兵法書"},
		{"ＶＳ－ヴァーサス－ ｆｉｌｅ３ グリーン・ドリーマーズ", "ＶＳ－ヴァーサス－ ｆｉｌｅ３ グリーン・ドリーマーズ"},
		{"ＩＳＯＮＩＩ －イソン－", "ＩＳＯＮＩＩ －イソン－"},
		{"パララバ－Ｐａｒａｌｌｅｌ ｌｏｖｅｒｓ－", "パララバ－Ｐａｒａｌｌｅｌ ｌｏｖｅｒｓ－"},
		{"ＦＩＮＡＬ ＦＡＮＴＡＳＹ－ファイナルファンタジー－", "ＦＩＮＡＬ ＦＡＮＴＡＳＹ－ファイナルファンタジー－"},
		{"神来－カムライ－", "神来－カムライ－"},
		{"Ｒ－１８", "Ｒ－１８"},
	} {
		if got := LongVowels(c.line); got != c.want {
			t.Errorf("%q read as %q, want %q", c.line, got, c.want)
		}
	}
}

func TestATitleIsPrintedWithEitherLongVowel(t *testing.T) {
	for _, c := range []struct {
		shape   registry.Shape
		line, v string
		want    bool
	}{
		{registry.ShapeTitle, "ガル・フォ－ス赤い悪魔のサンバ", "ガル・フォース", true},
		{registry.ShapeTitle, "ガル・フォ－ス赤い悪魔のサンバ", "ガル・フォ－ス", true},
		{registry.ShapeText, "ダ－クハンタ－ メサイアの血", "ダークハンター", true},
		{registry.ShapeText, "疾風の剣セント・クレイモア 傭兵レト－新たなる旅立ち", "傭兵レト－新たなる旅立ち", true},
		{registry.ShapeTitle, "ＶＳ－ヴァーサス－ ｆｉｌｅ３", "ＶＳーヴァーサスー", false},
		{registry.ShapeTitle, "ガル・フォ－ス赤い悪魔のサンバ", "ガル・フォス", false},
	} {
		if got := Entails(prop(c.shape, ""), c.v, Excerpt{Lines: []string{c.line}}); got != c.want {
			t.Errorf("%q on %q: %v, want %v", c.v, c.line, got, c.want)
		}
	}
}
