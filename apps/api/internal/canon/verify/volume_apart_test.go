package verify

import (
	"testing"

	"api/internal/canon/registry"
)

func TestATitleTakesTheNumberPrintedOnItsOwnLine(t *testing.T) {
	page := Excerpt{Lines: []string{"時隔10年重逢，臭小鬼長成了清純美少女JK（首刷限定版）", "原文書名： 10年ぶりに再会したクソガキ", "集數： 第2集"}}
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
		{"敗北女角太多了！ 1", bare, false},
	} {
		if got := Entails(registry.Property{Shape: registry.ShapeTitle}, tc.value, tc.ex); got != tc.want {
			t.Errorf("Entails(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}
