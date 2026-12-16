package verify

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	labelVolumeRe = regexp.MustCompile(`(?i)^(?:第|vol(?:ume)?\.?|ep(?:isode)?\.?|level\.?|lv\.?|act\.?|book\.?|part\.?|stage\.?|#)?\s*`)
	labelNumberRe = regexp.MustCompile(`^0*([0-9]+(?:\.[0-9]+)?)`)
	labelRomanRe  = regexp.MustCompile(`^(?:[IVXLC]+|[ivxlc]+)`)
)

const labelTail = "上中下前後巻〈〉《》()[]【】「」『』<> \t"

// OrdinalFitsLabel reports whether ordinal is the number a part's printed
// label carries (「16」, 「ⅩⅥ」, 「8.5」, 「Ep.2」), or, for parts sharing a
// number (「03〈上〉」, 「03〈下〉」), that number plus a step of a tenth (R4.4).
// The number must be the label's own: 「３年生編１」 and 「Ex5」 number a run
// inside the series (D32), and 「1 (旧校舎のディアボロス)」 carries a subtitle.
func OrdinalFitsLabel(ordinal float64, label string) bool {
	l := strings.TrimSpace(norm.NFKC.String(label))
	l = l[len(labelVolumeRe.FindString(l)):]
	var n float64
	var rest string
	if m := labelNumberRe.FindStringSubmatch(l); m != nil {
		n, _ = strconv.ParseFloat(m[1], 64)
		rest = l[len(m[0]):]
	} else if m := labelRomanRe.FindString(l); m != "" {
		v, ok := roman(m)
		if !ok {
			return false
		}
		n, rest = float64(v), l[len(m):]
	} else {
		return false
	}
	if strings.Trim(rest, labelTail) != "" {
		return false
	}
	if ordinal == n {
		return true
	}
	tenths := (ordinal - n) * 10
	step := math.Round(tenths)
	return n == math.Trunc(n) && strings.ContainsAny(rest, "上中下前後") &&
		step >= 1 && step <= 9 && math.Abs(tenths-step) < 1e-6
}

func roman(s string) (int, bool) {
	val := map[byte]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100}
	s = strings.ToUpper(s)
	total := 0
	for i := 0; i < len(s); i++ {
		v := val[s[i]]
		if i+1 < len(s) && v < val[s[i+1]] {
			total -= v
		} else {
			total += v
		}
	}
	return total, total > 0 && toRoman(total) == s
}

func toRoman(n int) string {
	var b strings.Builder
	for _, p := range []struct {
		v int
		s string
	}{{100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for n >= p.v {
			b.WriteString(p.s)
			n -= p.v
		}
	}
	return b.String()
}
