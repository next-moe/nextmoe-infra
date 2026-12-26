package verify

import (
	"testing"

	"api/internal/canon/registry"
)

func TestATitleTakesTheNumberPrintedOnItsOwnLine(t *testing.T) {
	page := Excerpt{Lines: []string{"時隔10年重逢，臭小鬼長成了清純美少女JK（首刷限定版）", "原文書名： 10年ぶりに再会したクソガキ", "集數： 第2集"}}
	own := Excerpt{Lines: []string{"我們不可能成為戀人！絕對不行。 (※似乎可行？)", "集數： 第8集"}}
	both := Excerpt{Lines: []string{"我們不可能成為戀人！絕對不行。 (※似乎可行？)（首刷限定版）", "集數： 第8集"}}
	bare := Excerpt{Lines: []string{"敗北女角太多了！", "集數： 全"}}
	for _, tc := range []struct {
		value string
		ex    Excerpt
		want  bool
	}{
		{"時隔10年重逢，臭小鬼長成了清純美少女JK 2（首刷限定版）", page, true},
		{"時隔10年重逢，臭小鬼長成了清純美少女JK（首刷限定版）", page, true},
		{"時隔10年重逢，臭小鬼長成了清純美少女JK 3（首刷限定版）", page, false},
		{"臭小鬼長成了清純美少女JK 2（首刷限定版）", page, false},
		{"我們不可能成為戀人！絕對不行。 (※似乎可行？) 8", own, true},
		{"我們不可能成為戀人！絕對不行。 8 (※似乎可行？)", own, false},
		{"我們不可能成為戀人！絕對不行。 (※似乎可行？) 8（首刷限定版）", both, true},
		{"敗北女角太多了！ 1", bare, false},
	} {
		if got := Entails(registry.Property{Shape: registry.ShapeTitle}, tc.value, tc.ex); got != tc.want {
			t.Errorf("Entails(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
