package verify

import (
	"html"
	"net/url"
	"strings"
)

// Carries reports whether a page line holds the address an image was fetched
// from, which is what ties that image to the page's edition. The scheme does
// not count; a bare path counts only on a page of the image's own host.
func Carries(lines []string, pageURL string, addrs ...string) bool {
	page, _ := url.Parse(pageURL)
	for _, a := range addrs {
		u, err := url.Parse(a)
		if err != nil || u.Host == "" {
			continue
		}
		full := strings.TrimPrefix(strings.TrimPrefix(a, "https:"), "http:")
		path := strings.TrimPrefix(full, "//"+u.Host)
		ownHost := page != nil && strings.EqualFold(page.Hostname(), u.Hostname())
		for _, l := range lines {
			l = html.UnescapeString(l)
			if strings.Contains(l, full) || ownHost && len(path) >= 8 && strings.Contains(l, path) {
				return true
			}
		}
	}
	return false
}
