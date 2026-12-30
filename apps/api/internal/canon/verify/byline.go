package verify

import (
	"net/url"
	"regexp"
)

var bylineRe = regexp.MustCompile(`^\s*([^/:]+?)\s+イラスト\s*/`)

// LeadingAuthor is the name Overlap's credit line opens with, or "". The line
// gives it no role, 「畑野ライ麦 イラスト／千道センリ」, on all 1,040 pages read, so
// a new book had an illustrator and no author until NDL catalogued it.
func LeadingAuthor(ex Excerpt) string {
	if u, err := url.Parse(ex.URL); err != nil || u.Hostname() != "over-lap.co.jp" {
		return ""
	}
	for _, l := range ex.Lines {
		if m := bylineRe.FindStringSubmatch(fold(l)); m != nil {
			return m[1]
		}
	}
	return ""
}
