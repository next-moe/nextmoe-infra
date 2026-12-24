package identity

import "testing"

func TestSameTitle(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"RIGHT×LIGHT", "ＲＩＧＨＴ∞ＬＩＧＨＴ", false},
		{"GJ部", "ＧＪ部◎", false},
		{"GJ部", "ＧＪ部", true},
		{"生徒会の一存！", "生徒会の一存!", true},
		{"紅 ～醜悪祭～", "紅 -醜悪祭-", true},
		{"IS＜インフィニット・ストラトス＞", "IS〈インフィニットストラトス〉", true},
	} {
		if got := SameTitle(c.a, c.b); got != c.want {
			t.Errorf("%q and %q: %v", c.a, c.b, got)
		}
	}
}
