package verify

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"api/internal/canon/registry"

	"golang.org/x/text/unicode/norm"
)

// Excerpt is what evidence resolves to: the cited lines, and the page they
// came from (a snapshot URL, or a record's source).
type Excerpt struct {
	Lines []string
	URL   string
}

var (
	dateRe     = regexp.MustCompile(`([0-9]{4})\s*[年/.\-]\s*([0-9]{1,2})(?:\s*[月/.\-]\s*([0-9]{1,2})\s*日?)?`)
	priceMarks = []string{"円", "定価", "税込", "税抜", "本体", "価格", "¥", "￥", "元", "nt$", "售價", "定價", "价格", `"teika":`, `"hontai":`}
	unitMarks  = []string{"ページ", "頁", "页", "p.", "pp", `"page":`}
	volMarks   = []string{"巻", "卷", "集", "第", "vol"}
	currencies = map[string][]string{
		"JPY": {"円", "¥", "￥", `"teika":`, `"hontai":`},
		"TWD": {"nt$", "新台幣", "元"},
		"CNY": {"元", "人民币", "¥", "￥"},
		"USD": {"$", "usd"},
	}
)

// Shogakukan's page JSON writes a synopsis's line breaks as 「<br />」 and its
// quotes as 「\"」. Only a synopsis carrying them passed, so ten works showed the
// tags to readers and two were about to show the backslashes.
var lineBreakRe = regexp.MustCompile(`<br\s*/?>`)

func readable(text string) string {
	return strings.ReplaceAll(lineBreakRe.ReplaceAllString(text, " "), `\"`, `"`)
}

// Entails reports whether ex supports value for p. A shape with no textual
// form on a page (a language tag, a structural reference) is not checked here.
func Entails(p registry.Property, value any, ex Excerpt) bool {
	if len(ex.Lines) == 0 {
		return false
	}
	text := fold(strings.Join(ex.Lines, "\n"))
	switch p.Shape {
	case registry.ShapeText, registry.ShapeTitle, registry.ShapePersonName:
		if p.Shape != registry.ShapePersonName {
			ex.Lines = WithLongVowels(ex.Lines)
			text = fold(strings.Join(ex.Lines, "\n"))
		}
		v := squash(fold(fmt.Sprint(value)))
		if numeralRe.MatchString(v) {
			return numeralAlone(text, v)
		}
		if romanRe.MatchString(v) {
			return romanAlone(text, v) || romanAfterWord(ex.Lines, fmt.Sprint(value))
		}
		if strings.Contains(squash(text), v) || strings.Contains(squash(readable(text)), v) {
			return true
		}
		if closedBeforePartMark(squash(text), v) {
			return true
		}
		return p.Shape == registry.ShapeTitle && (slices.ContainsFunc(ex.Lines, func(l string) bool { return spansVolumeMark(l, v) }) ||
			slices.ContainsFunc(VolumeApart(ex.Lines), func(l string) bool { return squash(fold(l)) == v }) ||
			slices.ContainsFunc(ex.Lines, func(l string) bool { return squash(strings.ReplaceAll(fold(l), " : ", " ")) == v }))
	case registry.ShapePartialDate:
		v := fmt.Sprint(value)
		if v == "unknown" {
			return false
		}
		for _, d := range datesIn(text) {
			if d == v || strings.HasPrefix(d, v+"-") {
				return true
			}
		}
		return false
	case registry.ShapeISBN13, registry.ShapeJAN:
		for _, l := range ex.Lines {
			if strings.Contains(digits(l), fmt.Sprint(value)) {
				return true
			}
		}
		return false
	case registry.ShapeMoney:
		return numberNear(ex.Lines, strings.TrimSuffix(strings.TrimSuffix(fmt.Sprint(value), ".00"), ".0"), priceMarks)
	case registry.ShapeInteger:
		return numberNear(ex.Lines, fmt.Sprint(value), unitMarks)
	case registry.ShapeOrdinal:
		return numberNear(ex.Lines, strconv.FormatFloat(value.(float64), 'f', -1, 64), volMarks)
	case registry.ShapeVocab:
		v, ok := registry.VocabularyByName(p.Vocab)
		if !ok {
			return false
		}
		t := term(v, fmt.Sprint(value))
		if t == nil {
			return false
		}
		if len(t.EntailedBy) == 0 {
			// A term with no page words is a classification (an official
			// title, a standard edition); the source's grade vouches for it.
			return true
		}
		if p.Vocab == "price_basis" && slices.Contains(basesIn(ex.Lines), fmt.Sprint(value)) {
			return true
		}
		if p.Vocab == "book_role" && value == "author" && LeadingAuthor(ex) != "" {
			return true
		}
		for _, k := range t.EntailedBy {
			if v.WholeWords && standsAlone(text, fold(k)) || !v.WholeWords && printsTerm(text, fold(k)) {
				return true
			}
		}
		return false
	case registry.ShapeURL:
		return fmt.Sprint(value) == ex.URL || strings.Contains(text, fold(fmt.Sprint(value)))
	case registry.ShapeCurrency:
		for _, m := range currencies[fmt.Sprint(value)] {
			if strings.Contains(text, m) {
				return true
			}
		}
		return false
	case registry.ShapeBool:
		if value == true {
			return strings.Contains(text, "税込")
		}
		return strings.Contains(text, "税抜") || strings.Contains(text, "本体")
	case registry.ShapeLang, registry.ShapeRef:
		return true
	}
	return false
}

var partMarkRe = regexp.MustCompile(`^(.+)([〈《(\[【<][上中下前後]編?[〉》)\]】>])$`)

// closedBeforePartMark finds a subtitle whose 〈上〉 the page prints after the
// closing dash. 「Ep.2 ―ラン・スルー・ザ・バトルフロント―〈上〉」 was filed without its
// 〈上〉, which left Ep.2 and Ep.3 with one subtitle.
func closedBeforePartMark(text, v string) bool {
	m := partMarkRe.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	return regexp.MustCompile(regexp.QuoteMeta(m[1]) + `[―—–\-~〜]` + regexp.QuoteMeta(m[2])).MatchString(text)
}

var (
	bothPricesRe = regexp.MustCompile(`([0-9][0-9,]*)\s*円\s*\(\s*本体(?:価格)?\s*([0-9][0-9,]*)\s*円`)
	bookPriceRe  = regexp.MustCompile(`^\s*"(teika|hontai)":\s*([0-9]+)`)
)

type statedPrice struct{ amount, basis string }

// statedPrices reads the prices whose basis the page itself settles.
// 「定価： 880 円 （本体 800 円＋税）」 carries 「本体」, so 880 passed as
// tax_excluded and was refused as tax_included.
func statedPrices(lines []string) []statedPrice {
	var out []statedPrice
	for _, l := range lines {
		f := fold(l)
		for _, m := range bothPricesRe.FindAllStringSubmatch(f, -1) {
			out = append(out, statedPrice{strings.ReplaceAll(m[1], ",", ""), "tax_included"},
				statedPrice{strings.ReplaceAll(m[2], ",", ""), "tax_excluded"})
		}
		if m := bookPriceRe.FindStringSubmatch(f); m != nil {
			basis := "tax_included"
			if m[1] == "hontai" {
				basis = "tax_excluded"
			}
			out = append(out, statedPrice{m[2], basis})
		}
	}
	return out
}

func basesIn(lines []string) []string {
	var out []string
	for _, s := range statedPrices(lines) {
		out = append(out, s.basis)
	}
	return out
}

// BasisFits reports whether basis is what lines say of amount. Lines that name
// a basis without tying it to an amount (「税込」 alone) do not contradict it.
func BasisFits(amount, basis string, lines []string) bool {
	stated := statedPrices(lines)
	return len(stated) == 0 || slices.Contains(stated, statedPrice{strings.TrimSuffix(strings.TrimSuffix(amount, ".00"), ".0"), basis})
}

// Names reports whether ex carries one of a referenced entity's names. A
// record field is the name's own cell and must be it: as a substring,
// 「ガガガブックス」 was also read off 「ガガガブックスf」. The national library puts
// what its cataloguer supplied in brackets: 「[角川スニーカー文庫]」.
func Names(names []string, ex Excerpt, recordField bool) bool {
	text := fold(strings.Join(ex.Lines, "\n"))
	cell := squash(text)
	if inner, ok := strings.CutPrefix(cell, "["); ok && strings.HasSuffix(inner, "]") {
		cell = strings.TrimSuffix(inner, "]")
	}
	for _, n := range names {
		n = fold(n)
		if n == "" {
			continue
		}
		if recordField {
			if cell == squash(n) {
				return true
			}
			continue
		}
		if standsAlone(text, n) {
			return true
		}
	}
	return false
}

// standsAlone finds word in text with no letter or digit against either end.
// Whitespace inside the word may differ, as 「川原 礫」 and 「川原礫」 do.
func standsAlone(text, word string) bool {
	var b strings.Builder
	for _, r := range squash(word) {
		if b.Len() > 0 {
			b.WriteString(`\s*`)
		}
		b.WriteString(regexp.QuoteMeta(string(r)))
	}
	re, err := regexp.Compile(b.String())
	if err != nil || b.Len() == 0 {
		return false
	}
	for from := 0; from < len(text); {
		m := re.FindStringIndex(text[from:])
		if m == nil {
			return false
		}
		start, end := from+m[0], from+m[1]
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !wordRune(before) && !wordRune(after) {
			return true
		}
		_, n := utf8.DecodeRuneInString(text[start:])
		from = start + n
	}
	return false
}

var lineVolumeRe = regexp.MustCompile(
	`[〈《(\[【<]\s*(?:第?[0-9]+(?:\.[0-9]+)?[巻卷集]?|[IVX]{1,6})\s*[〉》)\]】>](?:\s*[〈《(\[【<][上中下前後]編?[〉》)\]】>])?` +
		`|第?[0-9]+(?:\.[0-9]+)?[巻卷集]?(?:[〈《(\[【<]?[上中下前後]編?[〉》)\]】>]?)?` +
		`|[〈《(\[【<][上中下前後]編?[〉》)\]】>]` +
		`|(?:^|[^A-Za-z])([IVX]{1,6})(?:[^A-Za-z]|$)`)

// spansVolumeMark finds a series title a volume mark interrupts, as every
// volume prints 「TRPGプレイヤーが異世界で最強ビルドを目指す 5 ～ヘンダーソン氏の
// 福音を～」: the title is on the line once the mark is taken out, and runs on
// both sides of where it was. The mark takes its own brackets along: 「エリーの
// アトリエ（１） ～…～」 kept 「()」 in its title, and 「がるぐる！＜上＞Ｄａｎｃｉｎｇ…」
// had no mark at all.
func spansVolumeMark(line, v string) bool {
	l := norm.NFKC.String(line)
	for _, m := range lineVolumeRe.FindAllStringSubmatchIndex(l, -1) {
		a, b := m[0], m[1]
		if m[2] >= 0 {
			a, b = m[2], m[3]
		}
		head := squash(fold(l[:a]))
		joined := head + squash(fold(l[b:]))
		for from := 0; ; {
			i := strings.Index(joined[from:], v)
			if i < 0 {
				break
			}
			i += from
			if i < len(head) && i+len(v) > len(head) {
				return true
			}
			from = i + 1
		}
	}
	return false
}

var (
	volumeLineRe  = regexp.MustCompile(`^\s*集數\s*:\s*第\s*([0-9]+(?:\.[0-9]+)?)\s*集\s*$`)
	editionMarkRe = regexp.MustCompile(`\s*\([^()]*(?:限定|特裝|特装|首刷|初回|同梱|附錄|附録)[^()]*\)\s*$`)
)

// WithoutEditionMark drops what Tongli prints after the title of a first
// volume's special edition: 「…成為異世界最強 …不能沒有我（首刷限定版）」.
func WithoutEditionMark(line string) string {
	return editionMarkRe.ReplaceAllString(norm.NFKC.String(line), "")
}

// VolumeApart writes each line with the volume number Tongli prints two lines
// below the title, 「集數： 第2集」. Its title line is the same for every
// volume of a series, and 349 editions were told apart by nothing. A bracket
// that names no edition is the title's: 「絕對不行。 (※似乎可行？) 8」.
func VolumeApart(lines []string) []string {
	n := ""
	for _, l := range lines {
		if m := volumeLineRe.FindStringSubmatch(norm.NFKC.String(l)); m != nil {
			n = m[1]
		}
	}
	if n == "" {
		return nil
	}
	var out []string
	for _, l := range lines {
		c := strings.TrimSpace(norm.NFKC.String(l))
		if volumeLineRe.MatchString(c) {
			continue
		}
		head, mark := c, ""
		if at := editionMarkRe.FindStringIndex(c); at != nil && at[0] > 0 {
			head, mark = c[:at[0]], c[at[0]:]
		}
		out = append(out, head+" "+n+mark)
	}
	return out
}

func SpansVolumeMark(line, title string) bool {
	return spansVolumeMark(line, squash(fold(title)))
}

var (
	numeralRe = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)
	romanRe   = regexp.MustCompile(`^[ivxlcdm]+$`)
)

// numeralAlone finds a bare number that is not a piece of a longer one: a
// label 「6」 is not printed in 「ファミ通Xbox 360の攻略本」.
func numeralAlone(text, v string) bool {
	digitAt := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	for from := 0; ; {
		i := strings.Index(text[from:], v)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(v)
		before := digitAt(start-1) || start >= 2 && text[start-1] == '.' && digitAt(start-2)
		after := digitAt(end) || end+1 < len(text) && text[end] == '.' && digitAt(end+1)
		if !before && !after {
			return true
		}
		from = start + 1
	}
}

// romanAlone finds a Roman numeral with no ASCII word character against either
// end: a label 「Ⅿ」 folds to 「m」, which nearly every page prints somewhere,
// and an image address 「…9784824005281_M.jpg」 still passed it while only
// letters counted. A kana or kanji neighbour is fine, as in 「オンラインXI」.
func romanAlone(text, v string) bool {
	latin := func(r rune) bool {
		return r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_')
	}
	for from := 0; ; {
		i := strings.Index(text[from:], v)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(v)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !latin(before) && !latin(after) {
			return true
		}
		from = start + 1
	}
}

// romanAfterWord finds a numeral in capitals straight after a small letter:
// 「ＶａｒｏｆｅｓｓＩＩ」 could not be filed, and 「ｎｅｒｉｍ’ｓ ｎｏｔｅＩＩ」 was filed with no
// number. After a capital, 「ＡＶＩＯＮＩＩ」, nothing tells it from the word.
func romanAfterWord(lines []string, v string) bool {
	v = norm.NFKC.String(v)
	if v != strings.ToUpper(v) {
		return false
	}
	re := regexp.MustCompile(`[a-z]` + regexp.QuoteMeta(v) + `(?:[^A-Za-z0-9_]|$)`)
	return slices.ContainsFunc(lines, func(l string) bool { return re.MatchString(norm.NFKC.String(l)) })
}

// printsTerm finds a page word whose Latin edges touch no other Latin letter
// or digit. "A6" was read out of a hexadecimal sku, and out of the "%A6" of a
// percent-encoded share link on 1,183 Shogakukan pages.
func printsTerm(text, word string) bool {
	for from := 0; word != ""; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(word)
		joinedBefore := start > 0 && (latin(text[start-1]) || text[start-1] == '%') && latin(word[0])
		joinedAfter := end < len(text) && latin(text[end]) && latin(word[len(word)-1])
		if !joinedBefore && !joinedAfter {
			return true
		}
		from = start + 1
	}
	return false
}

func latin(b byte) bool { return 'a' <= b && b <= 'z' || '0' <= b && b <= '9' }

func wordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Mn, r)
}

func fold(s string) string { return strings.ToLower(norm.NFKC.String(s)) }

func squash(s string) string {
	return strings.Join(strings.Fields(s), "")
}

func datesIn(text string) []string {
	var out []string
	for _, m := range dateRe.FindAllStringSubmatch(text, -1) {
		mo, _ := strconv.Atoi(m[2])
		if mo < 1 || mo > 12 {
			continue
		}
		d := fmt.Sprintf("%s-%02d", m[1], mo)
		if m[3] != "" {
			day, _ := strconv.Atoi(m[3])
			d = fmt.Sprintf("%s-%02d", d, day)
		}
		out = append(out, d)
	}
	return out
}

var numberRe = regexp.MustCompile(`[0-9][0-9,]*(\.[0-9]+)?`)

// numberNear wants the number on a line that also carries one of the marks;
// the same digits elsewhere on the page do not count.
func numberNear(lines []string, want string, marks []string) bool {
	for _, l := range lines {
		f := fold(l)
		hasMark := false
		for _, m := range marks {
			if strings.Contains(f, fold(m)) {
				hasMark = true
				break
			}
		}
		if !hasMark {
			continue
		}
		for _, n := range numberRe.FindAllString(f, -1) {
			if strings.ReplaceAll(n, ",", "") == want {
				return true
			}
		}
	}
	return false
}

// Matches is Entails for a structured record field: the field is the value's
// own cell, so a number need not sit beside a unit mark.
func Matches(p registry.Property, value any, field string) bool {
	switch p.Shape {
	case registry.ShapeInteger, registry.ShapeOrdinal, registry.ShapeMoney:
		n := numberRe.FindString(fold(field))
		if n == "" {
			return false
		}
		got, err1 := strconv.ParseFloat(strings.ReplaceAll(n, ",", ""), 64)
		want, err2 := strconv.ParseFloat(fmt.Sprint(value), 64)
		return err1 == nil && err2 == nil && got == want
	case registry.ShapeISBN13, registry.ShapeJAN:
		return digits(field) == fmt.Sprint(value)
	}
	return Entails(p, value, Excerpt{Lines: []string{field}})
}
