package fanin

import (
	"testing"

	"api/internal/canon/verify"
)

func TestTitledHandlesVolumeAndSubtitleRunIntoSeriesTitle(t *testing.T) {
	cases := []struct {
		name   string
		titles []string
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
			name:   "rejects unrelated book",
			titles: []string{"魔法科高校の劣等生"},
			lines:  []string{"ソードアート・オンライン28 ユナイタル・リングVII"},
			want:   false,
		},
	}
	for _, tc := range cases {
		if got := titled(tc.titles, verify.Excerpt{Lines: tc.lines}); got != tc.want {
			t.Errorf("%s: titled(%v, %v) = %v, want %v", tc.name, tc.titles, tc.lines, got, tc.want)
		}
	}
}
