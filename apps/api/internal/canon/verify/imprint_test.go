package verify

import "testing"

func TestPageImprint(t *testing.T) {
	for _, c := range []struct {
		line, want string
		ok         bool
	}{
		{"「悠久幻想曲３　パーペチュアルブルー短編集」 [電撃Ｇ’Ｓ文庫] - KADOKAWA", "電撃Ｇ’Ｓ文庫", true},
		{"「[映]アムリタ」野崎まど [メディアワークス文庫] - KADOKAWA ", "メディアワークス文庫", true},
		{"「デート・ア・ライブ」橘公司 [ライトノベル] - KADOKAWA", "ライトノベル", false},
		{"電撃文庫", "", false},
	} {
		got, ok := PageImprint([]string{"canonical: https://www.kadokawa.co.jp/product/1/", c.line, "電撃文庫"})
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q %v, want %q %v", c.line, got, ok, c.want, c.ok)
		}
	}
}
