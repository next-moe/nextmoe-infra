package fanin

import (
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// bookLines are the names of publishers' lines, games and franchises that old
// title lines print before or after the book's own name. Each story in one is
// a work of its own (refs 04 R4.3), and with the name left on the line 126
// books of the 1990s and 2000s could not be tied to theirs. The name of a
// line that is itself one work, 「ソード・ワールド短編集」, does not belong here.
var bookLines = []string{
	"ソード・ワールド・ノベル",
	"モンスター・コレクション・ノベル",
	"ハイパーT&Tノベル",
	"シェアード・ワールド・ノベルズ",
	"シェアード・ワールド・ノベルス",
	"アースドーン・ノベルズ",
	"シャドウラン・ノベル",
	"純愛・学園ロマンティックシリーズ",
	"モンスターメーカー",
	"AHEADシリーズ",
	"都市シリーズ",
}

// withoutBookLines adds to lines each one that a space parts from a book
// line's name, without that name.
func withoutBookLines(lines []string) []string {
	out := slices.Clone(lines)
	for _, l := range lines {
		l = strings.TrimSpace(norm.NFKC.String(l))
		for _, name := range bookLines {
			if rest, ok := strings.CutPrefix(l, name+" "); ok {
				out = append(out, strings.TrimSpace(rest))
			}
			if rest, ok := strings.CutSuffix(l, " "+name); ok {
				out = append(out, strings.TrimSpace(rest))
			}
		}
	}
	return out
}
