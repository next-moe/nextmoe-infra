package verify

import "regexp"

var titleImprint = regexp.MustCompile(`\[([^\[\]]+)\] - KADOKAWA\s*$`)

const titleLines = 12

// PageImprint is the imprint a KADOKAWA product page names in its own title,
// 「…」乙一 [角川スニーカー文庫] - KADOKAWA. The menu of every such page lists all
// the imprints: 214 books of 電撃ゲーム文庫 and 電撃Ｇ’Ｓ文庫 went in as 電撃文庫 on
// the strength of the menu line. ライトノベル there is the genre, not an imprint.
func PageImprint(lines []string) (string, bool) {
	for _, l := range lines[:min(len(lines), titleLines)] {
		if m := titleImprint.FindStringSubmatch(l); m != nil {
			return m[1], m[1] != "ライトノベル"
		}
	}
	return "", false
}
