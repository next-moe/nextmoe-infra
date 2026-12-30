package verify

import (
	"encoding/json"
	"testing"

	"api/internal/canon/registry"
)

func prop(shape registry.Shape, vocab string) registry.Property {
	return registry.Property{Shape: shape, Vocab: vocab}
}

func TestValueShapes(t *testing.T) {
	cases := []struct {
		shape registry.Shape
		vocab string
		raw   string
		want  any
		code  string
	}{
		{registry.ShapeISBN13, "", `"978-4-04-916467-1"`, "9784049164671", ""},
		{registry.ShapeISBN13, "", `"9784049164672"`, nil, "VALUE_NOT_ENTAILED"},
		{registry.ShapePersonName, "", `"△○□×"`, "△○□×", ""},
		{registry.ShapePersonName, "", `"ねめ猫（６）"`, "ねめ猫（６）", ""},
		{registry.ShapePersonName, "", `"-"`, nil, "VALUE_NOT_ENTAILED"},
		{registry.ShapePersonName, "", `"p.14黑白插圖）"`, nil, "VALUE_NOT_ENTAILED"},
		{registry.ShapePartialDate, "", `"2025-08"`, "2025-08", ""},
		{registry.ShapePartialDate, "", `"2025/08/10"`, nil, "VALUE_NOT_ENTAILED"},
		{registry.ShapeVocab, "format", `"paperback"`, "paperback", ""},
		{registry.ShapeVocab, "format", `"scroll"`, nil, "VOCAB_TERM_UNKNOWN"},
		{registry.ShapeLang, "", `"ja"`, "ja", ""},
		{registry.ShapeLang, "", `"zh-Hant-TW"`, "zh-Hant-TW", ""},
		{registry.ShapeMoney, "", `"924"`, "924", ""},
		{registry.ShapeMoney, "", `"-1"`, nil, "VALUE_NOT_ENTAILED"},
		{registry.ShapeRef, "", `"ref:w1"`, "ref:w1", ""},
		{registry.ShapeRef, "", `42`, int64(42), ""},
		{registry.ShapeURL, "", `"ftp://x"`, nil, "VALUE_NOT_ENTAILED"},
	}
	for _, c := range cases {
		got, err := Value(prop(c.shape, c.vocab), json.RawMessage(c.raw))
		if c.code != "" {
			if err == nil || err.Code != c.code {
				t.Errorf("%s %s: want %s, got %v %v", c.shape, c.raw, c.code, got, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s %s: want %v, got %v %v", c.shape, c.raw, c.want, got, err)
		}
	}
}

func TestRecordFieldsMatchWithoutPageMarks(t *testing.T) {
	if !Matches(prop(registry.ShapeOrdinal, ""), 28.0, "28") || Matches(prop(registry.ShapeOrdinal, ""), 28.0, "27") {
		t.Error("ordinal against a bare field")
	}
	if !Matches(prop(registry.ShapePartialDate, ""), "2025-08", "2025.8") {
		t.Error("NDL month date")
	}
	if !Matches(prop(registry.ShapeISBN13, ""), "9784049164671", "978-4-04-916467-1") {
		t.Error("hyphenated ISBN field")
	}
	if !Matches(prop(registry.ShapeVocab, "format"), "paperback", "電撃文庫 ; 4347") {
		t.Error("format from a label series statement")
	}
}

func TestEntailment(t *testing.T) {
	page := Excerpt{URL: "https://www.kadokawa.co.jp/product/322508000515/", Lines: []string{
		"著者：七菜 なな　イラスト：Parum",
		"定価: 924円（本体840円+税）",
		"発売日：2027年01月08日",
		"判型：文庫判　ページ数：320",
		"ISBN：978-4-04-916833-4",
		"電撃文庫",
	}}
	yes := []struct {
		p registry.Property
		v any
	}{
		{prop(registry.ShapePersonName, ""), "七菜なな"},
		{prop(registry.ShapePartialDate, ""), "2027-01-08"},
		{prop(registry.ShapePartialDate, ""), "2027-01"},
		{prop(registry.ShapeISBN13, ""), "9784049168334"},
		{prop(registry.ShapeMoney, ""), "924"},
		{prop(registry.ShapeInteger, ""), 320},
		{prop(registry.ShapeVocab, "format"), "paperback"},
		{prop(registry.ShapeVocab, "book_role"), "illustrator"},
		{prop(registry.ShapeCurrency, ""), "JPY"},
		{prop(registry.ShapeVocab, "price_basis"), "tax_excluded"},
		{prop(registry.ShapeVocab, "title_kind"), "official"},
		{prop(registry.ShapeURL, ""), "https://www.kadokawa.co.jp/product/322508000515/"},
	}
	for _, c := range yes {
		if !Entails(c.p, c.v, page) {
			t.Errorf("%s %v should be entailed", c.p.Shape, c.v)
		}
	}
	no := []struct {
		p registry.Property
		v any
	}{
		{prop(registry.ShapePartialDate, ""), "2027-01-09"},
		{prop(registry.ShapeMoney, ""), "320"},
		{prop(registry.ShapeInteger, ""), 924},
		{prop(registry.ShapeVocab, "format"), "digital"},
		{prop(registry.ShapePersonName, ""), "川原礫"},
		{prop(registry.ShapePartialDate, ""), "unknown"},
	}
	for _, c := range no {
		if Entails(c.p, c.v, page) {
			t.Errorf("%s %v must not be entailed", c.p.Shape, c.v)
		}
	}
}

func TestALatinTermIsNotReadOutOfALongerString(t *testing.T) {
	for _, c := range []struct {
		value, line string
		want        bool
	}{
		{"paperback", `"sku": "62f1a6c09e4d7b0013"`, false},
		{"paperback", `"href": "https://example.com/share?text=%E3%82%A6%E3%83%AB"`, false},
		{"paperback", "規格：A6", true},
		{"paperback", "Ａ６判・320ページ", true},
		{"paperback", "id 9a60, A6判", true},
		{"paperback", "310p ; 15cm", true},
		{"paperback", "310p ; 115cm", false},
		{"hardcover", "412p ; 20cm", true},
		{"hardcover", "412p ; 120cm", false},
		{"digital", "DIGITAL版", true},
	} {
		if got := Entails(prop(registry.ShapeVocab, "format"), c.value, Excerpt{Lines: []string{c.line}}); got != c.want {
			t.Errorf("%s on %q: %v", c.value, c.line, got)
		}
	}
}

func TestAPriceLineGivesEachAmountItsBasis(t *testing.T) {
	both := []string{"定価： 1,012 円 （本体 920 円＋税）"}
	book := []string{`"hontai": 740`, `"hontai_now": 700`, `"teika": 814`}
	for _, c := range []struct {
		lines         []string
		amount, basis string
		want          bool
	}{
		{both, "1012", "tax_included", true},
		{both, "920", "tax_excluded", true},
		{both, "1012", "tax_excluded", false},
		{both, "920", "tax_included", false},
		{[]string{"価格：2,970円（本体2,700円＋税）"}, "2970", "tax_included", true},
		{book, "740", "tax_excluded", true},
		{book, "814", "tax_included", true},
		{book, "814", "tax_excluded", false},
		{[]string{"957円（税込）"}, "957", "tax_included", true},
	} {
		if got := BasisFits(c.amount, c.basis, c.lines); got != c.want {
			t.Errorf("%s %s on %q: %v", c.amount, c.basis, c.lines, got)
		}
		ex := Excerpt{Lines: c.lines}
		if c.want && (!Entails(prop(registry.ShapeMoney, ""), c.amount, ex) || !Entails(prop(registry.ShapeVocab, "price_basis"), c.basis, ex) ||
			!Entails(prop(registry.ShapeCurrency, ""), "JPY", ex)) {
			t.Errorf("%s %s should be entailed by %q", c.amount, c.basis, c.lines)
		}
	}
	if Entails(prop(registry.ShapeMoney, ""), "700", Excerpt{Lines: book}) {
		t.Error("hontai_now is not the printed price")
	}
}

func TestAPartMarkMayFollowTheClosingDash(t *testing.T) {
	ex := Excerpt{Lines: []string{"８６―エイティシックス―Ep.2 ―ラン・スルー・ザ・バトルフロント―〈上〉"}}
	for v, want := range map[string]bool{
		"ラン・スルー・ザ・バトルフロント〈上〉": true,
		"ラン・スルー・ザ・バトルフロント〈下〉": false,
		"エイティシックス〈上〉":         false,
		"ラン・スルー・ザ・バトルフロント上":   false,
	} {
		if got := Entails(registry.Property{Shape: registry.ShapeText}, v, ex); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}

func TestASynopsisMayDropThePagesLineBreakTags(t *testing.T) {
	text := registry.Property{Shape: registry.ShapeText}
	ex := Excerpt{Lines: []string{`"promo_long": "群像喜劇、第２弾登場！<br /><br />異世界の姫サラと女騎士リヴィア<BR>が転移して早一ヶ月。",`}}
	for value, want := range map[string]bool{
		"群像喜劇、第２弾登場！\n\n異世界の姫サラと女騎士リヴィア\nが転移して早一ヶ月。": true,
		"群像喜劇、第２弾登場！<br /><br />異世界の姫サラ":             true,
		"群像喜劇、第２弾登場！\n異世界の姫リヴィア":                     false,
	} {
		if got := Entails(text, value, ex); got != want {
			t.Errorf("%q: %v", value, got)
		}
	}
}

func TestASynopsisMayDropTheJSONEscapeBeforeAQuote(t *testing.T) {
	text := registry.Property{Shape: registry.ShapeText}
	ex := Excerpt{Lines: []string{`"promo": "嫉妬で嘘をあぶりだす、<br />学園青春\"探偵\"物語。",`}}
	for value, want := range map[string]bool{
		"嫉妬で嘘をあぶりだす、\n学園青春\"探偵\"物語。": true,
		"学園青春\"探偵\"物語。":              true,
		`学園青春\"探偵\"物語。`:              true,
		"学園青春探偵物語。":                  false,
	} {
		if got := Entails(text, value, ex); got != want {
			t.Errorf("%q: %v", value, got)
		}
	}
}

func TestAPageCountReadsTheBookRecordKeyNotTheEbookOne(t *testing.T) {
	shogakukan := Excerpt{URL: "https://www.shogakukan.co.jp/books/09451725", Lines: []string{
		`"kansu_hyouji": "２"`,
		`"page": 328`,
		`"sns_page_title": "%E3%80%8C"`,
		`"page_original": 312`,
	}}
	pages := prop(registry.ShapeInteger, "")
	if !Entails(pages, 328, shogakukan) {
		t.Error(`"page": 328 is the printed book's page count`)
	}
	if Entails(pages, 312, shogakukan) {
		t.Error(`"page_original" belongs to the e-book record and must not entail the page count`)
	}
	if Entails(pages, 2, shogakukan) {
		t.Error("a volume number is not a page count")
	}
}

func TestARoleWordStandsAlone(t *testing.T) {
	role := registry.Property{Shape: registry.ShapeVocab, Vocab: "book_role"}
	for _, c := range []struct {
		line, term string
		want       bool
	}{
		{"著者 タンバ", "author", true},
		{"イラスト／りっくす", "illustrator", true},
		{"作家：十文字青", "author", true},
		{"著・文・その他", "author", true},
		{`"auth_role_hyouji": "著"`, "author", true},
		{"原作：川原礫", "original_work", true},
		{"原作：川原礫", "author", false},
		{"企画・原案：X", "illustrator", false},
		{"企画・原案：X", "original_concept", true},
		{"原案・監修 川原 礫", "original_concept", true},
		{"ストーリー原案 大河内 一楼", "original_concept", true},
		{"キャラクター原案：X", "original_concept", false},
		{"原作・原案協力 .LIVE", "original_concept", false},
		{"原案 安田 均", "original_work", false},
		{"ほか著", "author", true},
		{"他著", "author", true},
		{"作品紹介", "author", false},
		{"挿画集", "illustrator", false},
		{"キャラクター原案：X", "character_design", true},
		{"カバーイラスト 安田 現象", "illustrator", true},
		{"口絵・本文イラスト にゅむ", "illustrator", true},
		{"メカニックデザイン：Ｉ-IV", "illustrator", false},
		{"本文挿絵 谷口淳一郎", "illustrator", true},
		{"挿画 月並 甲介", "illustrator", true},
		{"著作 猿渡 かざみ", "author", true},
		{"小説 綾坂キョウ", "author", true},
	} {
		if got := Entails(role, c.term, Excerpt{Lines: []string{c.line}}); got != c.want {
			t.Errorf("%q as %s: %v", c.line, c.term, got)
		}
	}
	format := registry.Property{Shape: registry.ShapeVocab, Vocab: "format"}
	if !Entails(format, "paperback", Excerpt{Lines: []string{"電撃文庫 ; 4347"}}) {
		t.Error("a 文庫 label is a paperback's page word")
	}
}

func TestAnAgeRatingNeedsAPrintedMark(t *testing.T) {
	rating := registry.Property{Shape: registry.ShapeVocab, Vocab: "content_rating"}
	for _, c := range []struct {
		line, term string
		want       bool
	}{
		{"レーベル：MF文庫J", "all_ages", false},
		{"対象年齢：全年齢対象", "all_ages", true},
		{"分級：普遍級", "all_ages", true},
		{"レーベル：MF文庫J", "unrated", true},
		{"成人向け", "r18", true},
		{"Ｒ－１８", "r18", true},
		{"R-15", "r15", true},
		{"R18", "all_ages", false},
	} {
		if got := Entails(rating, c.term, Excerpt{Lines: []string{c.line}}); got != c.want {
			t.Errorf("%q as %s: %v", c.line, c.term, got)
		}
	}
}

func TestARefNeedsTheTargetsOwnName(t *testing.T) {
	page := func(l string) Excerpt { return Excerpt{Lines: []string{l}} }
	for _, c := range []struct {
		names  []string
		line   string
		record bool
		want   bool
	}{
		{[]string{"電撃文庫"}, "レーベル 電撃文庫", false, true},
		{[]string{"電撃文庫"}, "電撃文庫MAGAZINE", false, false},
		{[]string{"MF文庫J"}, "ＭＦ文庫Ｊ", true, true},
		{[]string{"ファンタジア文庫", "富士見ファンタジア文庫"}, "富士見ファンタジア文庫", true, true},
		{[]string{"ガガガブックス"}, "ガガガブックスf", true, false},
		{[]string{"川原 礫"}, "著者 川原礫", false, true},
		{[]string{"川原"}, "著者 川原礫", false, false},
		{[]string{""}, "著者 川原礫", false, false},
		{[]string{"角川スニーカー文庫"}, "[角川スニーカー文庫]", true, true},
		{[]string{"ガガガブックス"}, "[ガガガブックスf]", true, false},
	} {
		if got := Names(c.names, page(c.line), c.record); got != c.want {
			t.Errorf("%v on %q (record %v): %v", c.names, c.line, c.record, got)
		}
	}
}

func TestANumberedLabelIsAWholeNumber(t *testing.T) {
	label := prop(registry.ShapeText, "")
	for _, c := range []struct {
		line, v string
		want    bool
	}{
		{"ファミ通Xbox 360の攻略本", "6", false},
		{"ファミ通Xbox 360の攻略本", "360", true},
		{"スパイ教室16 《失楽園》のリリィ", "16", true},
		{"スパイ教室16 《失楽園》のリリィ", "6", false},
		{"ゼロの使い魔 8.5 タバサの冒険", "8.5", true},
		{"ゼロの使い魔 8.5 タバサの冒険", "5", false},
		{"ゼロの使い魔 8.5 タバサの冒険", "8", false},
		{"第１６巻", "16", true},
		{"クズレス ６ 18禁ゲーの世界", "6", true},
		{"クズレス ６ 18禁ゲーの世界", "18", true},
		{"現実主義勇者の王国再建記ⅩⅨ Amazonで購入", "Ⅿ", false},
		{"image: https://over-lap.co.jp/Contents/ProductImages/0/9784824005281_M.jpg", "Ⅿ", false},
		{"現実主義勇者の王国再建記 Ⅺ", "Ⅺ", true},
		{"現実主義勇者の王国再建記ⅩⅨ", "ⅩⅨ", true},
		{"現実主義勇者の王国再建記ⅩⅨ", "XI", false},
		{"ガンゲイル・オンラインXI ―フィフス・スクワッド・ジャム〈上〉―", "XI", true},
		{"ＶａｒｏｆｅｓｓＩＩ－ヴァロフェス－", "ＩＩ", true},
		{"水晶宮殿ｎｅｒｉｍ’ｓ　ｎｏｔｅＩＩＩ", "ＩＩＩ", true},
		{"水晶宮殿ｎｅｒｉｍ’ｓ　ｎｏｔｅＩＩＩ", "ＩＩ", false},
		{"ＡＶＩＯＮＩＩ ～最後の竜騎士～", "ＩＩ", false},
		{"image: https://example.com/coverIIx.jpg", "II", false},
	} {
		if got := Entails(label, c.v, Excerpt{Lines: []string{c.line}}); got != c.want {
			t.Errorf("label %q on %q = %v, want %v", c.v, c.line, got, c.want)
		}
	}
}

func TestASeriesTitleMaySpanTheVolumeMark(t *testing.T) {
	title := prop(registry.ShapeTitle, "")
	for _, c := range []struct {
		line, v string
		want    bool
	}{
		{"TRPGプレイヤーが異世界で最強ビルドを目指す 5 ～ヘンダーソン氏の福音を～", "TRPGプレイヤーが異世界で最強ビルドを目指す ～ヘンダーソン氏の福音を～", true},
		{"バズれアリス 4 【追放聖女】応援や祈りが力になるので動画配信やってみます！", "バズれアリス 【追放聖女】応援や祈りが力になるので動画配信やってみます！", true},
		{"キノの旅XXI the Beautiful World", "キノの旅 the Beautiful World", true},
		{"新世界秩序03〈上〉 炎による世界の破滅", "新世界秩序 炎による世界の破滅", true},
		{"TRPGプレイヤーが異世界で最強ビルドを目指す 5 ～別の副題～", "TRPGプレイヤーが異世界で最強ビルドを目指す ～ヘンダーソン氏の福音を～", false},
		{"Only Sense Online 25", "Only Sense Online ―オンリーセンス・オンライン―", false},
		{"エリーのアトリエ（１）　～ザールブルグの錬金術士２～", "エリーのアトリエ ～ザールブルグの錬金術士２～", true},
		{"がるぐる！＜上＞Ｄａｎｃｉｎｇ　Ｂｅａｓｔ　Ｎｉｇｈｔ", "がるぐる！ Ｄａｎｃｉｎｇ Ｂｅａｓｔ Ｎｉｇｈｔ", true},
		{"にっくき土方さま（下） 新撰組学園隊士始末記", "にっくき土方さま 新撰組学園隊士始末記", true},
		{"ヴァンパイアハンター＜上＞　Ｔｈｅ　Ａｎｉｍａｔｅｄ　Ｓｅｒｉｅｓ", "ヴァンパイアハンター Ｔｈｅ Ａｎｉｍａｔｅｄ Ｓｅｒｉｅｓ", true},
		{"終わりのクロニクル（３）＜中＞ 副題", "終わりのクロニクル 副題", true},
		{"レギオン（ＩＩ） きみと僕らのいた世界", "レギオン きみと僕らのいた世界", true},
		{"がるぐる！＜上＞Ｄａｎｃｉｎｇ　Ｂｅａｓｔ　Ｎｉｇｈｔ", "がるぐる！ Ｄａｎｃｉｎｇ Ｎｉｇｈｔ", false},
		{"僕と君（上巻の話）と彼女", "僕と君と彼女", false},
		{"Ａ君（17歳）の戦争", "Ａ君の戦争", false},
		{"θ : 11番ホームの妖精", "θ 11番ホームの妖精", true},
		{"θ : 11番ホームの妖精 : 鏡仕掛けの乙女たち", "θ 11番ホームの妖精", false},
		{"θ:11番ホームの妖精", "θ 11番ホームの妖精", false},
	} {
		if got := Entails(title, c.v, Excerpt{Lines: []string{c.line}}); got != c.want {
			t.Errorf("title %q on %q = %v, want %v", c.v, c.line, got, c.want)
		}
	}
	if Entails(prop(registry.ShapeText, ""), "TRPGプレイヤーが異世界で最強ビルドを目指す ～ヘンダーソン氏の福音を～",
		Excerpt{Lines: []string{"TRPGプレイヤーが異世界で最強ビルドを目指す 5 ～ヘンダーソン氏の福音を～"}}) {
		t.Error("only a title spans a volume mark")
	}
}

func TestAChineseCharacterDesignCredit(t *testing.T) {
	if !Entails(prop(registry.ShapeVocab, "book_role"), "character_design", Excerpt{Lines: []string{"角色原案：ニリツ"}}) {
		t.Error("角色原案 is a character design credit")
	}
}

func TestASpelledVolumeIsReadOffTheTitle(t *testing.T) {
	label := registry.Fact(registry.ShapeText, "")
	for _, c := range []struct{ value, line string }{
		{"そのさん！", "「でぃ・えっち・えぃそのさん！」ゆうきりん [電撃文庫] - KADOKAWA"},
		{"せかんど", "「らでぃかる☆ぷりんせす！せかんど」周防ツカサ [電撃文庫] - KADOKAWA"},
		{"ｅｐｉｓｏｄｅ ＯＮＥ", "「ガンパレード・マーチ ｅｐｉｓｏｄｅ ＯＮＥ」榊涼介 [電撃ゲーム文庫] - KADOKAWA"},
	} {
		if !Entails(label, c.value, Excerpt{Lines: []string{c.line}}) {
			t.Errorf("%q is not read off %q", c.value, c.line)
		}
	}
}
