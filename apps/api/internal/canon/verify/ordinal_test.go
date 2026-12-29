package verify

import "testing"

func TestOrdinalFitsLabel(t *testing.T) {
	cases := []struct {
		ordinal float64
		label   string
		want    bool
	}{
		{16, "16", true},
		{16, "１６", true},
		{3, "03〈上〉", true},
		{3.1, "03〈下〉", true},
		{3.2, "03〈下〉", true},
		{3.1, "03", false},
		{8.5, "8.5", true},
		{8.6, "8.5", false},
		{16, "ⅩⅥ", true},
		{4, "IV", true},
		{4, "IIII", false},
		{1, "", false},
		{1, "SS", false},
		{2, "外伝", false},
		{17, "16", false},
		{0, "0", true},
		{2, "Ep.2", true},
		{13, "level.13", true},
		{50, "level.13", false},
		{2, "Vol.II", true},
		{3, "３年生編１", false},
		{1, "３年生編１", false},
		{5, "Ex5", false},
		{3, "ＤＸ．３", false},
		{4, "短編集04", false},
		{1, "1 (旧校舎のディアボロス)", false},
		{3.1, "3(下)", true},
		{17, "十七", true},
		{2, "弐", true},
		{20, "二十", true},
		{3, "一二", false},
		{1, "１／６", true},
		{6, "１／６", false},
		{8, "８回目", true},
		{4, "4時間目", true},
		{3, "第３章", true},
		{1, "第一部", true},
		{1, "1st", true},
		{1, "1stシーズン", false},
		{1, "（１）＜上＞", true},
		{1.1, "（１）＜下＞", true},
		{3.2, "（３）＜下＞", true},
		{1.1, "（１）", false},
		{1, "（旧校舎１）", false},
		{3, "（３年生編１）", false},
		{1, "（上）", false},
		{1, "巻之壱", true},
		{2, "巻の２", true},
		{1, "第一幕", true},
		{1, "壱の巻", true},
		{1, "１の目", true},
		{0, "第零巻", true},
		{0, "ＳＴＡＧＥ－０－", true},
		{3, "ＳＴＡＧＥ―３―", true},
		{1, "０１‐０２", false},
		{2, "０１‐０２", false},
		{1, "２部１", false},
		{1, "第三部１", false},
		{3, "ＥＸ－３", false},
		{1, "妖の巻", false},
		{2, "そのに！", true},
		{7, "そのなな！", true},
		{3, "そのに！", false},
		{2, "せかんど", true},
		{3, "さーど", true},
		{3, "サード・インパクト", false},
		{3, "へりっしゅ！", false},
		{1, "そのいちっ！", true},
		{6, "まるろくっ！", true},
		{2, "にっ！", true},
		{3, "さんっ！", true},
		{4, "巻ノよん", true},
		{2, "巻ノに", true},
		{3, "巻ノさん", true},
		{2, "第２式", true},
		{10, "第１０式", true},
		{3, "第２式", false},
		{0, "零式", false},
		{2, "２式", false},
		{2, "まるろくっ！", false},
		{2, "にゃん", false},
		{5, "ごちゃまぜ", false},
	}
	for _, c := range cases {
		if got := OrdinalFitsLabel(c.ordinal, c.label, ""); got != c.want {
			t.Errorf("OrdinalFitsLabel(%v, %q) = %v, want %v", c.ordinal, c.label, got, c.want)
		}
	}
}

func TestSeriesVolumeWord(t *testing.T) {
	cases := []struct {
		labels []string
		want   string
	}{
		{[]string{"life.1", "life.2", "life.12"}, "life."},
		{[]string{"Flag 1", "Flag ２", "上"}, "Flag"},
		{[]string{"その1", "その２"}, "その"},
		{[]string{"1", "2", "短編集04"}, ""},
		{[]string{"短編集01", "短編集02", "3"}, ""},
		{[]string{"life.1"}, ""},
		{[]string{"1", "2"}, ""},
		{[]string{"（１）＜上＞", "（１）＜下＞", "短編集01", "短編集02", "短編集03"}, ""},
		{[]string{"ＴＵＲＮ―１―", "ＴＵＲＮ―２―", "ＴＵＲＮ―３―"}, "TURN―"},
		{[]string{"life.1 (副題)", "life.2"}, ""},
		{[]string{"Flag 1", "Flag 2", "Flag 3", "Side 1", "Side 2"}, "Flag"},
		{[]string{"Flag 1", "Flag 2", "Side 1", "Side 2"}, ""},
		{[]string{"短編集01", "短編集02", "短編集03", "4"}, ""},
	}
	for _, c := range cases {
		if got := SeriesVolumeWord(c.labels); got != c.want {
			t.Errorf("SeriesVolumeWord(%q) = %q, want %q", c.labels, got, c.want)
		}
	}
	if !OrdinalFitsLabel(12, "life.12", "", "life.") || OrdinalFitsLabel(12, "life.12", "") || OrdinalFitsLabel(4, "短編集04", "", "life.") {
		t.Error("a series volume word")
	}
}

func TestCarries(t *testing.T) {
	img := "https://over-lap.co.jp/Contents/ProductImages/0/9784824000651_M.jpg"
	cases := []struct {
		name  string
		lines []string
		page  string
		want  bool
	}{
		{"full address, other scheme", []string{"[meta og:image] http://over-lap.co.jp/Contents/ProductImages/0/9784824000651_M.jpg"}, "https://over-lap.co.jp/Form/Product/ProductDetail.aspx", true},
		{"path on the image's own host", []string{`<img src="/Contents/ProductImages/0/9784824000651_M.jpg">`}, "https://over-lap.co.jp/Form/Product/ProductDetail.aspx", true},
		{"path on another host", []string{`<img src="/Contents/ProductImages/0/9784824000651_M.jpg">`}, "https://example.com/x", false},
		{"another image", []string{"http://over-lap.co.jp/Contents/ProductImages/0/9784824000652_M.jpg"}, "https://over-lap.co.jp/x", false},
		{"escaped ampersand", []string{"https://cdn.example.jp/c.jpg?w=1&amp;h=2"}, "https://shop.example.jp/p", true},
	}
	for _, c := range cases {
		addr := img
		if c.name == "escaped ampersand" {
			addr = "https://cdn.example.jp/c.jpg?w=1&h=2"
		}
		if got := Carries(c.lines, c.page, addr); got != c.want {
			t.Errorf("%s: Carries = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAStepMayRestOnTheSubtitlesMark(t *testing.T) {
	cases := []struct {
		ordinal  float64
		label    string
		subtitle string
		want     bool
	}{
		{4.1, "Flag 4", "でも、恋人なんだからアタシのこと好きだよね？〈下〉", true},
		{4, "Flag 4", "でも、恋人なんだからアタシのこと好きだよね？〈上〉", true},
		{4.1, "Flag 4", "でも、恋人なんだからアタシのこと好きだよね？", false},
		{2.1, "Ep.2", "ラン・スルー・ザ・バトルフロント（下）", true},
		{12.2, "12", "＜中＞", true},
		{3.1, "3", "決戦の頂上", false},
		{3.1, "3", "旅の終わり 下巻", true},
	}
	for _, c := range cases {
		if got := OrdinalFitsLabel(c.ordinal, c.label, c.subtitle, "Flag"); got != c.want {
			t.Errorf("OrdinalFitsLabel(%v, %q, %q) = %v, want %v", c.ordinal, c.label, c.subtitle, got, c.want)
		}
	}
}
