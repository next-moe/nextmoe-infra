package identity

import (
	"context"
	_ "embed"
	"strings"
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
	rows, err := q.QueryContext(ctx, `SELECT entity_id FROM canon.identity_key
		WHERE entity = $1 AND kind <> 'authority' AND key ~ $2 AND ($3 = '' OR medium = $3)
		GROUP BY entity_id
		ORDER BY min(CASE WHEN key ~ ('^(' || $2 || ')$') THEN 0 WHEN key ~ ('^(' || $2 || ')') THEN 1 ELSE 2 END), min(length(key)), entity_id
		LIMIT $4`, entity, pattern, medium, limit)
	if err != nil {
		return nil, err
	}
	return scanIDs(rows)
}

// searchPattern lets a name key's punctuation (「・」, "-") be left out; a title
// key has none.
func searchPattern(text string) string {
	var parts []string
	for _, r := range TitleKey(text) {
		if group := variants[r]; group != "" {
			parts = append(parts, "["+group+"]")
		} else {
			parts = append(parts, string(r))
		}
	}
	return strings.Join(parts, `[-・.,'&]*`)
}
