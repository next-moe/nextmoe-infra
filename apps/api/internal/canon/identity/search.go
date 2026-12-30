package identity

import (
	"context"
	_ "embed"
	"regexp"
	"strings"

	"api/internal/canon/store"
)

// One group per line: the simplified, traditional and Japanese forms of a
// character, from the single-character conversions of OpenCC 1.4.2 (Apache-2.0).
//
//go:embed variants.txt
var variantList string

var variants = func() map[rune]string {
	m := map[rune]string{}
	for group := range strings.FieldsSeq(variantList) {
		for _, r := range group {
			m[r] = group
		}
	}
	return m
}()

// FoldScript writes a key in one form of each character, and the Chinese 之 as
// the の it translates: 「賢者之章」 is 「賢者の章」, 「劍」 is 「剣」.
func FoldScript(key string) string {
	return strings.Map(func(r rune) rune {
		if r == '之' {
			return 'の'
		}
		for _, first := range variants[r] {
			return first
		}
		return r
	}, key)
}

// Search lists the entities a reader's words are part of the name of, whatever
// the width, case or script they typed: whole names first, then names that
// start with the words, then the rest, shorter names first.
func Search(ctx context.Context, q Querier, entity, medium, text string, limit int) ([]int64, error) {
	pattern := searchPattern(text)
	if pattern == "" {
		return nil, nil
	}
	return store.New(q).SearchNames(ctx, store.SearchNamesParams{Entity: entity, Pattern: pattern, Medium: medium, MaxRows: int64(limit)})
}

// searchPattern lets a name key's punctuation (「・」, "-") be left out; a title
// key has none. Symbols alone find only the name that is just those symbols:
// two illustrators are credited as 「▽」 and 「△○□×」.
func searchPattern(text string) string {
	var parts []string
	for _, r := range TitleKey(text) {
		if group := variants[r]; group != "" {
			parts = append(parts, "["+group+"]")
		} else {
			parts = append(parts, string(r))
		}
	}
	if k := NameKey(text); len(parts) == 0 && k != "" {
		return "^" + regexp.QuoteMeta(k) + "$"
	}
	return strings.Join(parts, `[-・.,'&]*`)
}
