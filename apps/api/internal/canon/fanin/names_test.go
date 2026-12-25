package fanin

import (
	"testing"

	"api/internal/canon/verify"
)

func TestTitledHandlesVolumeAndSubtitleRunIntoSeriesTitle(t *testing.T) {
	cases := []struct {
		name   string
		titles []string
		part   partNamed
		lines  []string
		want   bool
	}{
		{
			name:   "volume and subtitle run together",
			titles: []string{"スパイ教室"},
			lines:  []string{"スパイ教室16 《失楽園》のリリィ"},
			want:   true,
		},
		{
			name:   "subseries with split part and subtitle",
			titles: []string{"ブラック・ブレット 新世界秩序"},
			lines:  []string{"ブラック・ブレット 新世界秩序03〈上〉 炎による世界の破滅"},
			want:   true,
		},
		{
			name:   "mid-title volume number before series subtitle",
			titles: []string{"最強出涸らし皇子の暗躍帝位争い 無能を演じるSSランク皇子は皇位継承戦を影から支配する"},
			lines:  []string{"最強出涸らし皇子の暗躍帝位争い17 無能を演じるSSランク皇子は皇位継承戦を影から支配する"},
			want:   true,
		},
		{
			name:   "Chinese category prefix and edition suffix",
			titles: []string{"Re:從零開始的異世界生活"},
			lines:  []string{"輕小說 Re:從零開始的異世界生活(39) 限定版"},
			want:   true,
		},
		{
			name:   "original title field label on Chinese publisher page",
			titles: []string{"精霊使いの剣舞"},
			lines:  []string{"原文書名： 精霊使いの剣舞"},
			want:   true,
		},
		{
			name:   "rejects substring inside different title",
			titles: []string{"世界"},
			lines:  []string{"異世界ラクラクデスゲーム"},
			want:   false,
		},
		{
			name:   "rejects a short title that only starts a longer one",
			titles: []string{"魔王"},
			lines:  []string{"魔王学院の不適合者 2"},
			want:   false,
		},
		{
			name:   "reads past a reading NDL prints after the word",
			titles: []string{"創約とある魔術の禁書目録"},
			lines:  []string{"創約とある魔術の禁書目録(インデックス) 10"},
			want:   true,
		},
		{
			name:   "reads past a reading inside the title",
			titles: []string{"我が焔炎にひれ伏せ世界"},
			lines:  []string{"我が焔炎（ホムラ）にひれ伏せ世界 2"},
			want:   true,
		},
		{
			name:   "reads past a reading set off by spaces",
			titles: []string{"棺姫のチャイカ"},
			lines:  []string{"棺姫 (ひつぎ) のチャイカ IV"},
			want:   true,
		},
		{
			name:   "reads past a reading set off by a space before the volume",
			titles: []string{"精霊使いの剣舞"},
			lines:  []string{"精霊使いの剣舞 (ブレイドダンス) 5"},
			want:   true,
		},
		{
			name:   "a reading before NDL's subtitle mark",
			titles: []string{"鍵開けキリエと封緘師"},
			lines:  []string{"鍵開けキリエと封緘師(シギルムス) : 小箱は開くのを待っている"},
			want:   true,
		},
		{
			name:   "a spaced reading before NDL's subtitle mark",
			titles: []string{"鍵開けキリエと封緘師"},
			lines:  []string{"鍵開けキリエと封緘師 (シギルムス) : 小箱は開くのを待っている"},
			want:   true,
		},
		{
			name:   "keeps a kana subtitle after a space",
			titles: []string{"ひだまり"},
			lines:  []string{"ひだまり (スケッチ) 2"},
			want:   false,
		},
		{
			name:   "a series list's entry",
			titles: []string{"青春ブタ野郎"},
			lines:  []string{"青春ブタ野郎シリーズ"},
			want:   true,
		},
		{
			name:   "a series list's entry in brackets",
			titles: []string{"ブギーポップ"},
			lines:  []string{"『ブギーポップ』シリーズ"},
			want:   true,
		},
		{
			name:   "what every title of a same-series list has",
			titles: []string{"影執事マルク"},
			lines:  []string{"同じシリーズの作品", "同じシリーズの作品一覧", "影執事マルクの手違い", "影執事マルクの手違い", "手島 史詞", "影執事マルクの迎撃", "影執事マルクの迎撃", "手島 史詞 他"},
			want:   true,
		},
		{
			name:   "a name one title of the list lacks",
			titles: []string{"影執事マルクの手"},
			lines:  []string{"同じシリーズの作品", "同じシリーズの作品一覧", "影執事マルクの手違い", "影執事マルクの手違い", "手島 史詞", "影執事マルクの迎撃", "影執事マルクの迎撃", "手島 史詞 他"},
			want:   false,
		},
		{
			name:   "a same-series list of one title",
			titles: []string{"影執事マルク"},
			lines:  []string{"同じシリーズの作品", "同じシリーズの作品一覧", "影執事マルクの手違い", "影執事マルクの手違い", "手島 史詞"},
			want:   false,
		},
		{
			name:   "titles outside a same-series list",
			titles: []string{"影執事マルク"},
			lines:  []string{"影執事マルクの手違い", "影執事マルクの手違い", "手島 史詞", "影執事マルクの迎撃", "影執事マルクの迎撃", "手島 史詞 他"},
			want:   false,
		},
		{
			name:   "too short to be a series name",
			titles: []string{"マルク"},
			lines:  []string{"同じシリーズの作品", "同じシリーズの作品一覧", "影執事マルクの手違い", "影執事マルクの手違い", "手島 史詞", "影執事マルクの迎撃", "影執事マルクの迎撃", "手島 史詞 他"},
			want:   false,
		},
		{
			name:   "another series in the list",
			titles: []string{"ブギーポップ"},
			lines:  []string{"『ブギーポップ・クロス』シリーズ"},
			want:   false,
		},
		{
			name:   "keeps a bracketed subtitle after the volume",
			titles: []string{"されど罪人は竜と踊る"},
			lines:  []string{"されど罪人は竜と踊る(ドラッケン) 18 (ダイヤモンドダスト)"},
			want:   true,
		},
		{
			name:   "rejects a short title that a reading would join to a longer one",
			titles: []string{"魔王"},
			lines:  []string{"魔王(まおう)学院の不適合者 2"},
			want:   false,
		},
		{
			name:   "rejects a short title behind a leading volume mark",
			titles: []string{"魔王"},
			lines:  []string{"第3巻 魔王学院の不適合者"},
			want:   false,
		},
		{
			name:   "short title followed by its volume",
			titles: []string{"魔王"},
			lines:  []string{"魔王 3 〈下〉"},
			want:   true,
		},
		{
			name:   "Roman numeral volume before a series subtitle",
			titles: []string{"暗殺者（アサシン）の卵に転生した"},
			lines:  []string{"暗殺者（アサシン）の卵に転生したⅢ ～最凶外道の少年は、生き残るために手段を選ばない～｜オーバーラップ文庫"},
			want:   true,
		},
		{
			name:   "Roman numeral volume interrupting the full title",
			titles: []string{"暗殺者（アサシン）の卵に転生した ～最凶外道の少年は、生き残るために手段を選ばない～"},
			lines:  []string{"暗殺者（アサシン）の卵に転生したⅠ ～最凶外道の少年は、生き残るために手段を選ばない～"},
			want:   true,
		},
		{
			name:   "Roman numeral volume read past the reading",
			titles: []string{"暗殺者の卵に転生した"},
			lines:  []string{"暗殺者（アサシン）の卵に転生したⅡ ～最凶外道の少年は、生き残るために手段を選ばない～"},
			want:   true,
		},
		{
			name:   "rejects a short title that a Roman numeral does not end",
			titles: []string{"暗殺者"},
			lines:  []string{"暗殺者（アサシン）の卵に転生したⅠ ～最凶外道の少年は、生き残るために手段を選ばない～"},
			want:   false,
		},
		{
			name:   "volume number before a subtitle that starts with 前",
			titles: []string{"死にゲー世界をクリアしたら別ゲー悪役貴族に転生しました ～前世のチートと不死身の身体で、好き勝手生きます～"},
			lines:  []string{"死にゲー世界をクリアしたら別ゲー悪役貴族に転生しました 2 ～前世のチートと不死身の身体で、好き勝手生きます～"},
			want:   true,
		},
		{
			name:   "unbracketed split part still read as part of the volume",
			titles: []string{"魔王 勇者の帰還"},
			lines:  []string{"魔王 3上 勇者の帰還"},
			want:   true,
		},
		{
			name:   "volume number before a subtitle that starts with a number",
			titles: []string{"クズレス・オブリージュ 18禁ゲー世界のクズ悪役に転生してしまった俺は、原作知識の力でどうしてもモブ人生をつかみ取りたい"},
			lines:  []string{"「クズレス・オブリージュ７ 18禁ゲー世界のクズ悪役に転生してしまった俺は、原作知識の力でどうしてもモブ人生をつかみ取りたい」アバタロー [角川スニーカー文庫] - KADOKAWA"},
			want:   true,
		},
		{
			name:   "series and number inside the closing dashes",
			titles: []string{"デルタとガンマの理学部ノート"},
			lines:  []string{"「夏空に、未知をさがして。 -デルタとガンマの理学部ノート４-」逆井卓馬 [電撃文庫] - KADOKAWA"},
			want:   true,
		},
		{
			name:   "rejects part of the name inside the dashes",
			titles: []string{"理学部ノート"},
			lines:  []string{"夏空に、未知をさがして。 -デルタとガンマの理学部ノート４-"},
			want:   false,
		},
		{
			name:   "title closed by a bar and the label",
			titles: []string{"キングダム映画ノベライズ"},
			lines:  []string{"キングダム映画ノベライズ | ダッシュエックス文庫"},
			want:   true,
		},
		{
			name:   "rejects part of a title closed by a bar",
			titles: []string{"キングダム"},
			lines:  []string{"キングダム映画ノベライズ | ダッシュエックス文庫"},
			want:   false,
		},
		{
			name:   "series in its own page field",
			titles: []string{"人生"},
			lines:  []string{`"series_name": "人生",`},
			want:   true,
		},
		{
			name:   "rejects part of the series field",
			titles: []string{"修学旅行"},
			lines:  []string{`"series_name": "異世界修学旅行"`},
			want:   false,
		},
		{
			name:   "Roman numeral inside the closing dashes",
			titles: []string{"人狼×討伐のメソッド"},
			lines:  []string{"星繋ぐ巫女のフォークロア ‐人狼×討伐のメソッドII‐"},
			want:   true,
		},
		{
			name:   "rejects unrelated book",
			titles: []string{"魔法科高校の劣等生"},
			lines:  []string{"ソードアート・オンライン28 ユナイタル・リングVII"},
			want:   false,
		},
		{
			name:   "a label then a premium's name",
			titles: []string{"８６―エイティシックス―"},
			part:   partNamed{label: "Ep.12"},
			lines:  []string{"８６―エイティシックス―Ep.12 ねんどろいどヴラディレーナ・ミリーゼ ブラッディレジーナVer.付き特装版"},
			want:   true,
		},
		{
			name:   "a premium's name after another volume's label",
			titles: []string{"８６―エイティシックス―"},
			part:   partNamed{label: "Ep.1"},
			lines:  []string{"８６―エイティシックス―Ep.12 ねんどろいどヴラディレーナ・ミリーゼ ブラッディレジーナVer.付き特装版"},
			want:   false,
		},
		{
			name:   "a label with nothing between it and the title",
			titles: []string{"デート・ア・ライブ"},
			part:   partNamed{label: "アンコール"},
			lines:  []string{"デート・ア・ライブアンコール"},
			want:   true,
		},
		{
			name:   "the same label's next volume",
			titles: []string{"デート・ア・ライブ"},
			part:   partNamed{label: "アンコール"},
			lines:  []string{"デート・ア・ライブアンコール2"},
			want:   false,
		},
		{
			name:   "a shorter Latin label",
			titles: []string{"敗北女角太多了！"},
			part:   partNamed{label: "SS"},
			lines:  []string{"敗北女角太多了！SSS"},
			want:   false,
		},
		{
			name:   "a title NDL splits before its own subtitle",
			titles: []string{"Ａ＆Ａ アンドロイド・アンド・エイリアン"},
			lines:  []string{"A(エー)&A(エー) : アンドロイド・アンド・エイリアン : 未知との遭遇まさかの境遇"},
			want:   true,
		},
		{
			name:   "NDL's volume name before the series and its number",
			titles: []string{"フルメタル・パニック！"},
			lines:  []string{"ずっと、スタンド・バイ・ミー : フルメタル・パニック! 12"},
			want:   true,
		},
		{
			name:   "a subtitle that is another work's whole name",
			titles: []string{"フルメタル・パニック！"},
			lines:  []string{"ずっと、スタンド・バイ・ミー : フルメタル・パニック!"},
			want:   false,
		},
		{
			name:   "NDL's series statement",
			titles: []string{"バーガント反英雄譚"},
			lines:  []string{"富士見ファンタジア文庫 ; や-2-3-2. バーガント反英雄譚"},
			want:   true,
		},
		{
			name:   "a longer series in NDL's statement",
			titles: []string{"バーガント"},
			lines:  []string{"富士見ファンタジア文庫 ; や-2-3-2. バーガント反英雄譚"},
			want:   false,
		},
		{
			name:   "the title, a space and the subtitle",
			titles: []string{"されど罪人は竜と踊る"},
			part:   partNamed{subtitle: "Ａｓｓａｕｌｔ"},
			lines:  []string{"されど罪人は竜と踊る Ａｓｓａｕｌｔ"},
			want:   true,
		},
		{
			name:   "the subtitle before the title in the registry",
			titles: []string{"タザリア王国物語"},
			part:   partNamed{subtitle: "影の皇子"},
			lines:  []string{"影の皇子 : タザリア王国物語"},
			want:   true,
		},
		{
			name:   "the title and the subtitle run together",
			titles: []string{"魔王"},
			part:   partNamed{subtitle: "学院の不適合者"},
			lines:  []string{"魔王学院の不適合者"},
			want:   false,
		},
		{
			name:   "more after the subtitle",
			titles: []string{"されど罪人は竜と踊る"},
			part:   partNamed{subtitle: "Ａｓｓａｕｌｔ"},
			lines:  []string{"されど罪人は竜と踊る Ａｓｓａｕｌｔ Ｌｉｎｅ"},
			want:   false,
		},
		{
			name:   "a numbered place in a Taiwan series",
			titles: []string{"再見宣言"},
			lines:  []string{"再見宣言系列 (5) Shotgun All"},
			want:   true,
		},
		{
			name:   "the same after the volume's own name",
			titles: []string{"青春豬頭少年"},
			lines:  []string{"青春豬頭少年不會夢到親愛好朋友青春豬頭少年系列 (15)"},
			want:   true,
		},
		{
			name:   "a series name with more before 系列",
			titles: []string{"再見"},
			lines:  []string{"再見宣言系列 (5) Shotgun All"},
			want:   false,
		},
		{
			name:   "系列 with no number",
			titles: []string{"青春豬頭少年"},
			lines:  []string{"青春豬頭少年系列全套"},
			want:   false,
		},
		{
			name:   "a translated subtitle",
			titles: []string{"誰殺了勇者"},
			part:   partNamed{subtitle: "賢者の章"},
			lines:  []string{"誰殺了勇者 賢者之章"},
			want:   true,
		},
		{
			name:   "another translated subtitle",
			titles: []string{"誰殺了勇者"},
			part:   partNamed{subtitle: "預言の章"},
			lines:  []string{"誰殺了勇者 賢者之章"},
			want:   false,
		},
		{
			name:   "a first volume's special edition",
			titles: []string{"惡之默示錄─黑社會帝王，即使死了也會支配異世界─"},
			lines:  []string{"惡之默示錄─黑社會帝王，即使死了也會支配異世界─（首刷限定版）"},
			want:   true,
		},
		{
			name:   "an appendix edition",
			titles: []string{"領民ゼロ領主の勘違いハーレム。"},
			lines:  []string{"原文書名： 領民ゼロ領主の勘違いハーレム。"},
			want:   true,
		},
		{
			name:   "a bracket that is no edition",
			titles: []string{"惡之默示錄"},
			lines:  []string{"惡之默示錄（黑社會帝王）"},
			want:   false,
		},
		{
			name:   "a title in the other script",
			titles: []string{"織田信奈の野望 全国版"},
			part:   partNamed{label: "外伝", subtitle: "邪気眼竜政宗"},
			lines:  []string{"織田信奈の野望 全國版 外伝 邪気眼竜政宗"},
			want:   true,
		},
		{
			name:   "a side story in the other script",
			titles: []string{"無頭騎士異聞錄 DuRaRaRa!!"},
			part:   partNamed{label: "外伝！？"},
			lines:  []string{"無頭騎士異聞錄 DuRaRaRa!!外傳!?"},
			want:   true,
		},
		{
			name:   "a volume counted in lessons",
			titles: []string{"冰川老師想交個宅宅男友"},
			lines:  []string{"冰川老師想交個宅宅男友 第一堂課"},
			want:   true,
		},
		{
			name:   "a blurb that numbers the book in its series",
			titles: []string{"涼宮春日"},
			lines:  []string{"超人氣校園小說，涼宮春日系列第六彈！"},
			want:   true,
		},
		{
			name:   "a blurb that calls the book one of a series",
			titles: []string{"屠龍者布倫希爾德"},
			lines:  []string{"《屠龍者布倫希爾德》系列作！"},
			want:   true,
		},
		{
			name:   "an illustrator's list of works",
			titles: []string{"屠龍者布倫希爾德"},
			lines:  []string{"代表作有《屠龍者布倫希爾德》系列等。"},
			want:   false,
		},
		{
			name:   "a longer series in a blurb",
			titles: []string{"布倫希爾德的"},
			lines:  []string{"《屠龍者布倫希爾德》系列作！"},
			want:   false,
		},
	}
	for _, tc := range cases {
		if got := titled(tc.titles, tc.part, verify.Excerpt{Lines: tc.lines}); got != tc.want {
			t.Errorf("%s: titled(%v, %v) = %v, want %v", tc.name, tc.titles, tc.lines, got, tc.want)
		}
	}
}
