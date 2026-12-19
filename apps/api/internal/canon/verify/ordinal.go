package verify

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	labelVolumeRe  = regexp.MustCompile(`(?i)^(?:第|vol(?:ume)?\.?|ep(?:isode)?\.?|level\.?|lv\.?|act\.?|book\.?|part\.?|stage\.?|#)?\s*`)
	labelNumberRe  = regexp.MustCompile(`^0*([0-9]+(?:\.[0-9]+)?)`)
	labelRomanRe   = regexp.MustCompile(`^(?:[IVXLC]+|[ivxlc]+)`)
	subtitleMarkRe = regexp.MustCompile(`(?:[〈《(\[【<]\s*[上中下前後]編?\s*[〉》)\]】>]|(?:^|\s)(?:[上中下]巻|[前後]編))\s*$`)
)

const labelTail = "上中下前後巻〈〉《》()[]【】「」『』<> \t"

// OrdinalFitsLabel reports whether ordinal is the number a part's printed
// label carries (「16」, 「ⅩⅥ」, 「8.5」, 「Ep.2」), or, for parts sharing a
// number (「03〈上〉」, 「03〈下〉」), that number plus a step of a tenth (R4.4).
// The number must be the label's own: 「３年生編１」 and 「Ex5」 number a run
// inside the series (D32), and 「1 (旧校舎のディアボロス)」 carries a subtitle.
//
// subtitle is the part's own: 「Flag 4. でも、…〈下〉」 prints its 〈下〉 after the
// subtitle, so the label is 「Flag 4」 and the step rests on the subtitle's end.
//
// words are the series' own volume words (SeriesVolumeWord), such as 「life.」
// in 「life.3」.
func OrdinalFitsLabel(ordinal float64, label, subtitle string, words ...string) bool {
	l := strings.TrimSpace(norm.NFKC.String(label))
	l = l[len(labelVolumeRe.FindString(l)):]
	for _, w := range words {
		if w != "" && strings.HasPrefix(strings.ToLower(l), strings.ToLower(w)) {
			l = strings.TrimSpace(l[len(w):])
			break
		}
	}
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
	marked := strings.ContainsAny(rest, "上中下前後") || subtitleMarkRe.MatchString(norm.NFKC.String(subtitle))
	return n == math.Trunc(n) && marked && step >= 1 && step <= 9 && math.Abs(tenths-step) < 1e-6
}

// SeriesVolumeWord is the text a work's main run prints before its number
// (「life.」, 「Flag」, 「その」). A run with its own numbering beside the main one
// (「短編集04」 next to 「5」, 「Side 2」 next to 「Flag 13」) is a sub-series and
// never lends its name (D32): a plain number anywhere makes the plain numbers
// the main run, and otherwise the word on the most labels, at least two and
// strictly more than any other, is the main run's (R4.4).
func SeriesVolumeWord(labels []string) string {
	count := map[string]int{}
	spelled := map[string]string{}
	for _, label := range labels {
		w, ok := labelWord(label)
		if !ok {
			continue
		}
		if w == "" {
			return ""
		}
		k := strings.ToLower(w)
		count[k]++
		spelled[k] = w
	}
	best, n, tied := "", 0, false
	for k, c := range count {
		switch {
		case c > n:
			best, n, tied = k, c, false
		case c == n:
			tied = true
		}
	}
	if n < 2 || tied {
		return ""
	}
	return spelled[best]
}

func labelWord(label string) (string, bool) {
	l := strings.TrimSpace(norm.NFKC.String(label))
	i := strings.IndexFunc(l, func(r rune) bool { return r >= '0' && r <= '9' })
	if i < 0 {
		return "", false
	}
	m := labelNumberRe.FindString(l[i:])
	if strings.Trim(l[i+len(m):], labelTail) != "" {
		return "", false
	}
	return strings.TrimSpace(l[:i]), true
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
