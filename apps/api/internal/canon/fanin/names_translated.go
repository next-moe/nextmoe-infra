package fanin

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"api/internal/canon/identity"
)

var editionMarkRe = regexp.MustCompile(`\s*\([^()]*(?:限定|特裝|特装|首刷|初回|同梱|附錄|附録)[^()]*\)\s*$`)

// withoutEditionMark drops what Tongli prints after the title of a first
// volume's special edition: 「…成為異世界最強 …不能沒有我（首刷限定版）」.
func withoutEditionMark(line string) string {
	return editionMarkRe.ReplaceAllString(norm.NFKC.String(line), "")
}

// withoutTag drops the page's own word for the field: 「原文書名：
// 異世界、襲来 プロジェクト・リバース」.
func withoutTag(line string) string {
	return leadingTitleTagRe.ReplaceAllString(norm.NFKC.String(line), "")
}

// paralleled reads a volume named after its hero, which a translation names
// the same way and nowhere calls part of a series: 「涼宮春日的消失」 beside
// 「涼宮ハルヒの消失」, 「魔法偵探時崎狂三回顧錄」 beside 「魔術探偵・時崎狂三の
// 回顧録」. The subtitle is proven on the Japanese edition's own page.
func paralleled(line string, titles []string, subtitle string) bool {
	return slices.ContainsFunc(titles, func(original string) bool {
		own, ok := strings.CutPrefix(identity.TitleKey(subtitle), identity.TitleKey(original)+"の")
		if !ok || own == "" {
			return false
		}
		return slices.ContainsFunc(titles, func(translated string) bool {
			key := identity.TitleKey(translated)
			rest, ok := strings.CutPrefix(identity.TitleKey(line), key)
			if !ok || utf8.RuneCountInString(key) < 4 {
				return false
			}
			if name, ok := strings.CutPrefix(rest, "的"); ok && name != "" {
				return true
			}
			after, ok := strings.CutPrefix(identity.FoldScript(rest), identity.FoldScript(own))
			next, _ := utf8.DecodeRuneInString(after)
			return ok && (after == "" || unicode.IsDigit(next))
		})
	})
}

var numberedInSeriesRe = regexp.MustCompile(`^(.+)系列\s*\([0-9]+(?:\.[0-9]+)?\)`)

// numberedInSeries reads KADOKAWA Taiwan's place of a volume in its series:
// 「再見宣言系列 (5) Shotgun All」, and after the volume's own name
// 「青春豬頭少年不會夢到親愛好朋友 青春豬頭少年系列 (15)」, at times with no space.
func numberedInSeries(line string, want []string) bool {
	m := numberedInSeriesRe.FindStringSubmatch(norm.NFKC.String(line))
	if m == nil {
		return false
	}
	head := identity.TitleKey(m[1])
	return slices.ContainsFunc(want, func(w string) bool {
		return head == w || utf8.RuneCountInString(w) >= 4 && strings.HasSuffix(head, w)
	})
}

var announcedInSeriesRe = regexp.MustCompile(`([^\s,，。!?、:：;；]+)系列(?:作|第[0-9一二三四五六七八九十百]+[彈集部作]|最新[作彈集刊])`)

// announcedInSeries reads a blurb that places this book in its series,
// 「涼宮春日系列第六彈！」, 「《屠龍者布倫希爾德》系列作！」. An illustrator's list of
// works says 「《…》系列」 with no number and no 作, and is not that.
func announcedInSeries(line string, want []string) bool {
	return slices.ContainsFunc(announcedInSeriesRe.FindAllStringSubmatch(norm.NFKC.String(line), -1), func(m []string) bool {
		head := identity.TitleKey(m[1])
		return slices.ContainsFunc(want, func(w string) bool {
			return utf8.RuneCountInString(w) >= 4 && strings.HasSuffix(head, w)
		})
	})
}
