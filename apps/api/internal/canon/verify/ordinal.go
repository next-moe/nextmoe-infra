package verify

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	labelVolumeRe  = regexp.MustCompile(`(?i)^(?:第|巻[之の]|vol(?:ume)?\.?|ep(?:isode)?\.?|level\.?|lv\.?|act\.?|book\.?|part\.?|stage\.?|#)?[\s\-‐–—―]*`)
	labelNumberRe  = regexp.MustCompile(`^0*([0-9]+(?:\.[0-9]+)?)`)
	labelKanjiRe   = regexp.MustCompile(`^(?:零|[一二三四五六七八九十壱壹弐貳参參肆伍陸漆捌玖拾]+)`)
	labelOfRe      = regexp.MustCompile(`^/[0-9]+$`)
	labelCounterRe = regexp.MustCompile(`^(?:回目|時間目|本目|冊目|章|部|幕|の巻|の目|st|nd|rd|th)`)
	labelRomanRe   = regexp.MustCompile(`^(?:[IVXLC]+|[ivxlc]+)`)
	subtitleMarkRe = regexp.MustCompile(`(?:[〈《(\[【<]\s*[上中下前後]編?\s*[〉》)\]】>]|(?:^|\s)(?:[上中下]巻|[前後]編))\s*$`)
)

// A label can spell its number: でぃ・えっち・えぃ runs 「そのに！」 to 「そのなな！」,
// 大奥のサクラ 「まるいちっ！」 to 「まるろくっ！」, らでぃかる☆ぷりんせす！ 「せかんど」 and
// 「さーど」. 19 volumes had no ordinal, or the number filed as a subtitle.
var (
	kanaVolumeRe = regexp.MustCompile(`^(?:(?:その|まる|巻[之のノ])?(いち|に|さん|よん|ご|ろく|なな|はち|きゅう|じゅう)っ?|(ふぁーすと|せかんど|さーど|ふぉーす|ファースト|セカンド|サード|フォース))[!?☆★♪ ]*$`)
	kanaNumbers  = map[string]float64{
		"いち": 1, "に": 2, "さん": 3, "よん": 4, "ご": 5, "ろく": 6, "なな": 7, "はち": 8, "きゅう": 9, "じゅう": 10,
		"ふぁーすと": 1, "せかんど": 2, "さーど": 3, "ふぉーす": 4,
		"ファースト": 1, "セカンド": 2, "サード": 3, "フォース": 4,
	}
)

const labelTail = "上中下前後巻〈〉《》()[]【】「」『』<> \t-‐–—―"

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
//
// 「第２式」 to 「第１０式」 had no ordinal in かぐや魔王式！; without 第, 「零式」 is a
// name and no volume 0.
//
// 「（１）＜下＞」 is a label as printed, and its bracket hid the number: 13
// volumes of 終わりのクロニクル had none.
func OrdinalFitsLabel(ordinal float64, label, subtitle string, words ...string) bool {
	l := unbracketed(label)
	if m := kanaVolumeRe.FindStringSubmatch(l); m != nil {
		return ordinal == kanaNumbers[m[1]+m[2]]
	}
	prefix := labelVolumeRe.FindString(l)
	l = l[len(prefix):]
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
	} else if m := labelKanjiRe.FindString(l); m != "" {
		v, ok := kanji(m)
		if !ok {
			return false
		}
		n, rest = float64(v), l[len(m):]
	} else {
		return false
	}
	if labelOfRe.MatchString(rest) {
		return ordinal == n
	}
	rest = rest[len(labelCounterRe.FindString(rest)):]
	if strings.HasPrefix(prefix, "第") {
		rest = strings.TrimPrefix(rest, "式")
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

func unbracketed(label string) string {
	return strings.TrimLeft(strings.TrimSpace(norm.NFKC.String(label)), "( ")
}

func labelWord(label string) (string, bool) {
	l := unbracketed(label)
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

func kanji(s string) (int, bool) {
	if s == "零" {
		return 0, true
	}
	digit := map[rune]int{'一': 1, '壱': 1, '壹': 1, '二': 2, '弐': 2, '貳': 2, '三': 3, '参': 3, '參': 3, '四': 4, '肆': 4,
		'五': 5, '伍': 5, '六': 6, '陸': 6, '七': 7, '漆': 7, '八': 8, '捌': 8, '九': 9, '玖': 9}
	total, unit, tens := 0, 0, false
	for _, r := range s {
		if r == '十' || r == '拾' {
			if tens {
				return 0, false
			}
			tens = true
			total, unit = max(unit, 1)*10, 0
			continue
		}
		if unit != 0 {
			return 0, false
		}
		unit = digit[r]
	}
	return total + unit, true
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
