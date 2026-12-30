// Package identity answers "is this already in canon, or in the legacy
// catalog" (plan 06): the keys an entity is found by, kept in canon.identity_key,
// and the candidate search over them. A candidate is a question for a reviewer,
// never a conclusion.
package identity

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	KindTitle     = "title"
	KindName      = "name"
	KindAuthority = "authority"
)

var (
	trailingVolume = regexp.MustCompile(`^(.+?)第?[0-9]+[巻卷集]?$`)
	trailingRoman  = regexp.MustCompile(`^(.*[^a-z])[ivx]+$`)
	trailingPart   = regexp.MustCompile(`^(.+)[上中下]$`)
)

// TitleKeys is every key a title is found by: itself, itself without a
// trailing volume, and the part before NDL's " : " (other title information).
func TitleKeys(text string) []string {
	var out []string
	add := func(s string) {
		k := TitleKey(s)
		for _, c := range []string{k, trimmed(trailingVolume, k), trimmed(trailingRoman, k), trimmed(trailingPart, k)} {
			if c != "" && !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	add(text)
	if head, _, ok := strings.Cut(norm.NFKC.String(text), " : "); ok {
		add(head)
	}
	return out
}

// TitleKey keeps letters and digits only, so spacing, punctuation, width and
// case never tell two spellings of one title apart.
func TitleKey(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(text))
}

// SameTitle joined 「RIGHT×LIGHT」 with 「ＲＩＧＨＴ∞ＬＩＧＨＴ」 and 「GJ部」 with its
// sequel 「ＧＪ部◎」 on TitleKey alone: symbols tell series apart, dashes and
// brackets do not.
func SameTitle(a, b string) bool {
	return TitleKey(a) == TitleKey(b) && marks(a) == marks(b)
}

func marks(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '!' || r == '?' || unicode.IsSymbol(r) && !strings.ContainsRune("~<>|=^`", r) {
			return r
		}
		return -1
	}, norm.NFKC.String(text))
}

// NameKey drops only case, width and whitespace: 「・」 can be part of a name.
func NameKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFKC.String(name)), ""))
}

// NameKeys adds the name's letters and digits alone. Stores spell one
// illustrator 「ぽんかん⑧」 and 「ぽんかん（８）」, 「よし☆ヲ」 and 「よしヲ」, an author
// 「和ヶ原」 and 「和ケ原」; by NameKey alone each became two people unasked.
func NameKeys(name string) []string {
	k := NameKey(name)
	if k == "" {
		return nil
	}
	loose := strings.NewReplacer("ヶ", "ケ", "ヵ", "カ").Replace(TitleKey(name))
	if loose == "" || loose == k {
		return []string{k}
	}
	return []string{k, loose}
}

func trimmed(re *regexp.Regexp, k string) string {
	m := re.FindStringSubmatch(k)
	if m == nil || len([]rune(m[1])) < 2 {
		return ""
	}
	return m[1]
}
