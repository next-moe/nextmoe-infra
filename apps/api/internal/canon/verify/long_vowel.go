package verify

import (
	"slices"
	"unicode"
)

// LongVowels writes ー where an old page printed 「－」 for it: KADOKAWA's
// pages for its 1990s books run 「ガル・フォ－ス」 and 「タイムダイバ－・ゴ－バイザ－１」.
// A 「－」 with no katakana before it opens a bracket, and then the one after
// the last katakana closes it: 「ＶＳ－ヴァーサス－ ｆｉｌｅ３」.
func LongVowels(line string) string {
	rs := []rune(line)
	katakana := func(i int) bool { return i >= 0 && i < len(rs) && unicode.Is(unicode.Katakana, rs[i]) }
	brackets := false
	for i, r := range rs {
		brackets = brackets || r == '－' && !katakana(i-1)
	}
	out := slices.Clone(rs)
	for i, r := range rs {
		if r == '－' && katakana(i-1) && (!brackets || katakana(i+1)) {
			out[i] = 'ー'
		}
	}
	return string(out)
}

// WithLongVowels adds each line LongVowels reads differently to lines. The
// line as printed stays, since 「傭兵レト－新たなる旅立ち」 is a dash after all.
func WithLongVowels(lines []string) []string {
	out := slices.Clone(lines)
	for _, l := range lines {
		if read := LongVowels(l); read != l {
			out = append(out, read)
		}
	}
	return out
}
