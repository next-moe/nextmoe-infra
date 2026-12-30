package identity

import (
	"regexp"
	"testing"
)

func TestSearchPattern(t *testing.T) {
	for _, c := range []struct {
		typed, key string
		want       bool
	}{
		{"re:ゼロ", TitleKey("Ｒｅ：ゼロから始める異世界生活"), true},
		{"刀剑神域", TitleKey("刀劍神域"), true},
		{"刀劍神域", TitleKey("刀剣神域"), true},
		{"龙", TitleKey("竜と祭礼"), true},
		{"发", TitleKey("髪"), true},
		{"エリックメイ", NameKey("エリック・メイ"), true},
		{"エリック・メイ", NameKey("エリックメイ"), true},
		{"ゼロの", TitleKey("ゼロから始める"), false},
		{"a.*b", TitleKey("axxb"), false},
		{"・", NameKey("エリック・メイ"), false},
		{"△○□×", NameKey("△○□×"), true},
		{".*", NameKey("エリック・メイ"), false},
	} {
		if got := regexp.MustCompile(searchPattern(c.typed)).MatchString(c.key); got != c.want {
			t.Errorf("%q in %q: %v", c.typed, c.key, got)
		}
	}
	if p := searchPattern(" \u3000"); p != "" {
		t.Errorf("spaces alone give the pattern %q, which would match every name", p)
	}
}
