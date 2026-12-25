package fanin

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"api/internal/canon/contract"
	"api/internal/canon/identity"
	"api/internal/canon/verify"

	"golang.org/x/text/unicode/norm"
)

// nameOf maps a referenced entity to the child row that carries its names.
var nameOf = map[string]struct{ entity, parent, property, query string }{
	"person_alias": {"person_alias", "", "name", `SELECT name FROM canon.person_alias WHERE id = $1`},
	"org":          {"org_name", "org_id", "text", `SELECT text FROM canon.org_name WHERE org_id = $1`},
	"work":         {"work_title", "work_id", "text", `SELECT text FROM canon.work_title WHERE work_id = $1`},
}

// names is what a referenced entity is called: in canon for an id, in the
// changeset itself for a ref it creates.
func (r *run) names(ctx context.Context, entity string, val any) ([]string, error) {
	n, ok := nameOf[entity]
	if !ok {
		return nil, fmt.Errorf("%s has no names to cite", entity)
	}
	if ref, isRef := val.(string); isRef {
		return r.rowNames(n.entity, n.parent, n.property, strings.TrimPrefix(ref, "ref:")), nil
	}
	rows, err := r.client.QueryContext(ctx, n.query, val)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// partNamed is the label and subtitle the changeset gives the part a volume
// holds, each proven on its own evidence.
type partNamed struct{ label, subtitle string }

func (r *run) partOf(part contract.Candidate) partNamed {
	ref := strings.TrimPrefix(unquoted(part), "ref:")
	one := func(property string) string {
		if v := r.rowNames("work_part", "", property, ref); len(v) == 1 {
			return v[0]
		}
		return ""
	}
	return partNamed{one("label"), one("subtitle")}
}

func (r *run) rowNames(entity, parent, property, ref string) []string {
	if r.row == nil {
		return nil
	}
	var out []string
	for _, ne := range r.row.Entities {
		if ne.Entity != entity {
			continue
		}
		if parent == "" && ne.Ref != ref {
			continue
		}
		if parent != "" && unquoted(ne.Properties[parent]) != "ref:"+ref {
			continue
		}
		if s := unquoted(ne.Properties[property]); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var (
	leadingTitleTagRe = regexp.MustCompile(`^(?:輕小說|轻小说|シリーズ名|シリーズ|原文書名|作品名|書名|タイトル|電子書籍|電子版|電子書)[\s:：\-/｜|]*`)
	embeddedVolRe     = regexp.MustCompile(`第?[0-9]+(?:\.[0-9]+)?[巻卷集]?(?:[〈《\(（\[【]?[上中下前後]編?[〉》\)）\]】]?)?`)
	// 「夏空に、未知をさがして。 -デルタとガンマの理学部ノート４-」 prints the
	// series and its number inside the dashes, after each volume's own name.
	wrappedRunRe = regexp.MustCompile(`[-‐―—–~〜～]\s*([^-‐―—–~〜～]+?)\s*(?:第?[0-9]+(?:\.[0-9]+)?[巻卷]?|[IVX]{1,6})\s*[-‐―—–~〜～]`)
	// Shogakukan's page JSON names the series in a field of its own, and its
	// title line runs 「人生 えくすとら」 straight on with no number to stop at.
	seriesFieldRe = regexp.MustCompile(`^"series_name"\s*:\s*"([^"]+)"`)
	bareVolRe     = regexp.MustCompile(`第?[0-9]+(?:\.[0-9]+)?[巻卷集]?`)
)

// titled compares title keys, not strings: an edition's page prints the
// series title with the volume and the subtitle run into it.
func titled(titles []string, part partNamed, ex verify.Excerpt) bool {
	var want []string
	for _, t := range titles {
		want = append(want, identity.TitleKeys(t)...)
	}
	if sameSeriesNamed(ex.Lines, want) {
		return true
	}
	for _, l := range ex.Lines {
		r := romanVolumes(l)
		for _, form := range []string{l, withoutRuby(l), r, withoutRuby(r)} {
			if lineTitled(form, want) || spansTitle(form, titles) || seriesNamed(form, want) ||
				registryNamed(form, want) || labelled(form, titles, part.label) || subtitled(form, titles, part.subtitle) {
				return true
			}
		}
	}
	return false
}

// romanVolumes writes a Roman numeral character as its number. NFKC turns
// 「暗殺者（アサシン）の卵に転生したⅠ ～…～」 into a Latin "I" that no
// volume mark matches, and all three volumes of that series were refused.
func romanVolumes(line string) string {
	if !strings.ContainsFunc(line, func(r rune) bool { return r >= 'Ⅰ' && r <= 'ⅻ' }) {
		return line
	}
	var b strings.Builder
	for _, r := range line {
		switch {
		case r >= 'Ⅰ' && r <= 'Ⅻ':
			b.WriteString(strconv.Itoa(int(r-'Ⅰ') + 1))
		case r >= 'ⅰ' && r <= 'ⅻ':
			b.WriteString(strconv.Itoa(int(r-'ⅰ') + 1))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// spansTitle reads the line itself, not its key: the key drops the space that
// parts 「クズレス・オブリージュ７ 18禁ゲー世界の…」's volume from a subtitle
// starting with digits, 「…ジュ718禁…」 cuts back to no title, and volume 7
// was refused its work.
func spansTitle(line string, titles []string) bool {
	return slices.ContainsFunc(titles, func(t string) bool { return verify.SpansVolumeMark(line, t) })
}

func lineTitled(l string, want []string) bool {
	if slices.ContainsFunc(identity.TitleKeys(l), func(k string) bool { return slices.Contains(want, k) }) {
		return true
	}
	cleaned := strings.TrimSpace(norm.NFKC.String(l))
	if m := seriesFieldRe.FindStringSubmatch(cleaned); m != nil && slices.Contains(want, identity.TitleKey(m[1])) {
		return true
	}
	// 「キングダム映画ノベライズ | ダッシュエックス文庫」 closes the title with a bar.
	if head, _, ok := strings.Cut(cleaned, "|"); ok && slices.Contains(want, identity.TitleKey(head)) {
		return true
	}
	for _, m := range wrappedRunRe.FindAllStringSubmatch(cleaned, -1) {
		if slices.Contains(want, identity.TitleKey(m[1])) {
			return true
		}
	}
	cleaned = strings.TrimLeftFunc(cleaned, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	cleaned = leadingTitleTagRe.ReplaceAllString(cleaned, "")
	lk := identity.TitleKey(cleaned)
	for _, w := range want {
		if len([]rune(w)) < 2 {
			continue
		}
		if allDigits(w) {
			if lk == w {
				return true
			}
			continue
		}
		if volumeBounded(lk, w) {
			return true
		}
	}
	return false
}

// seriesNamed reads KADOKAWA's list of series, 「青春ブタ野郎シリーズ」 and
// 「『ブギーポップ』シリーズ」, the only place those series are named.
func seriesNamed(line string, want []string) bool {
	head, ok := strings.CutSuffix(identity.TitleKey(line), "シリーズ")
	return ok && slices.Contains(want, head) || numberedInSeries(line, want)
}

var numberedInSeriesRe = regexp.MustCompile(`^(.+)系列\s*\([0-9]+(?:\.[0-9]+)?\)`)

// numberedInSeries reads KADOKAWA Taiwan's place of a volume in its series:
// 「再見宣言系列 (5) Shotgun All」, and after the volume's own name
// 「青春豬頭少年不會夢到親愛好朋友 青春豬頭少年系列 (15)」, at times with no space.
func numberedInSeries(line string, want []string) bool {
	m := numberedInSeriesRe.FindStringSubmatch(norm.NFKC.String(line))
	if m == nil {
		return false
	}
	head := identity.TitleKey(m[1])
	return slices.ContainsFunc(want, func(w string) bool {
		return head == w || utf8.RuneCountInString(w) >= 4 && strings.HasSuffix(head, w)
	})
}

// labelled reads a title with its volume's label run into it and anything
// after: 「敗北女角太多了！SSS」, 「８６―エイティシックス―Ep.12 ねんどろいど…」. More of
// a number or a Latin word after the label is another volume's.
func labelled(line string, titles []string, label string) bool {
	lk := identity.TitleKey(line)
	return slices.ContainsFunc(titles, func(t string) bool {
		rest, ok := strings.CutPrefix(lk, identity.TitleKey(t+label))
		if !ok || identity.TitleKey(label) == "" {
			return false
		}
		last, _ := utf8.DecodeLastRuneInString(identity.TitleKey(label))
		next, _ := utf8.DecodeRuneInString(rest)
		return !unicode.IsDigit(next) && !(isLatin(last) && isLatin(next))
	})
}

// subtitled reads a line that is the title and the part's subtitle and nothing
// else, parted by a space (「されど罪人は竜と踊る Ａｓｓａｕｌｔ」) or in the
// national library's order (「影の皇子 : タザリア王国物語」). Run together they
// would let 「魔王」 name 「魔王学院の…」. A translation prints the subtitle in
// its own characters: 「誰殺了勇者 賢者之章」 for 「賢者の章」.
func subtitled(line string, titles []string, subtitle string) bool {
	same := func(s string) bool {
		return identity.FoldScript(identity.TitleKey(s)) == identity.FoldScript(identity.TitleKey(subtitle))
	}
	if identity.TitleKey(subtitle) == "" {
		return false
	}
	named := func(s string) bool {
		return slices.ContainsFunc(titles, func(t string) bool { return identity.TitleKey(s) == identity.TitleKey(t) })
	}
	l := norm.NFKC.String(line)
	if head, tail, ok := strings.Cut(l, " : "); ok && same(head) && named(tail) {
		return true
	}
	for i, r := range l {
		if r == ' ' && same(l[i:]) && named(l[:i]) {
			return true
		}
	}
	return false
}

func isLatin(r rune) bool { return r >= 'a' && r <= 'z' }

var seriesStatementRe = regexp.MustCompile(`;\s*\S+\.\s+(.+)$`)

// registryNamed reads the ways the national library places a series beside a
// volume's own name: before a second " : " (「A&A : アンドロイド・アンド・
// エイリアン : 未知との…」), after one with the number (「ずっと、スタンド・バイ・
// ミー : フルメタル・パニック! 12」), or in the series statement (「富士見
// ファンタジア文庫 ; や-2-3-2. バーガント反英雄譚」).
func registryNamed(line string, want []string) bool {
	l := norm.NFKC.String(line)
	if m := seriesStatementRe.FindStringSubmatch(l); m != nil && slices.Contains(want, identity.TitleKey(m[1])) {
		return true
	}
	parts := strings.Split(l, " : ")
	for i := 1; i < len(parts); i++ {
		if slices.Contains(want, identity.TitleKey(strings.Join(parts[:i], ""))) {
			return true
		}
		tail := identity.TitleKey(parts[i])
		if slices.ContainsFunc(want, func(w string) bool {
			return utf8.RuneCountInString(w) >= 4 && tail != w && volumeBounded(tail, w)
		}) {
			return true
		}
	}
	return false
}

// sameSeriesNamed reads the 「同じシリーズの作品」 list of a KADOKAWA product
// page, which names no series: the name is what every title in the list has,
// 「影執事マルク」 of 「影執事マルクの手違い」 and 「影執事マルクの迎撃」. Each title
// stands there twice, as its image's text and as its link.
func sameSeriesNamed(lines []string, want []string) bool {
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "同じシリーズの作品") })
	if at < 0 {
		return false
	}
	var titles []string
	for i := at + 1; i < len(lines); i++ {
		if k := identity.TitleKey(lines[i]); lines[i] == lines[i-1] && !slices.Contains(titles, k) {
			titles = append(titles, k)
		}
	}
	return len(titles) > 1 && slices.ContainsFunc(want, func(w string) bool {
		return utf8.RuneCountInString(w) >= 4 && !slices.ContainsFunc(titles, func(k string) bool { return !strings.Contains(k, w) })
	})
}

var rubyRe = regexp.MustCompile(`( ?)\([\p{Hiragana}\p{Katakana}ー・]+\)`)

// withoutRuby drops a reading NDL prints in brackets right after the word it
// glosses: 「創約とある魔術の禁書目録(インデックス) 10」 names
// 「創約とある魔術の禁書目録」. A bracket after a number is a subtitle, not a
// reading, and so is one after a space unless a kanji comes before it: NDL also
// prints 「棺姫 (ひつぎ) のチャイカ」. The space after it stays: taking it left
// 「鍵開けキリエと封緘師(シギルムス) : 小箱は…」 without the " : " that ends the name.
func withoutRuby(line string) string {
	l := norm.NFKC.String(line)
	var b strings.Builder
	last := 0
	for _, m := range rubyRe.FindAllStringSubmatchIndex(l, -1) {
		before, _ := utf8.DecodeLastRuneInString(l[:m[0]])
		if !unicode.IsLetter(before) || m[3] > m[2] && !unicode.Is(unicode.Han, before) {
			continue
		}
		b.WriteString(l[last:m[0]])
		last = m[1]
	}
	b.WriteString(l[last:])
	return b.String()
}

// volumeBounded takes a line that starts with the title only where a volume
// mark ends the title or interrupts it. A bare prefix let 「魔王」 name
// 「魔王学院の不適合者 2」.
func volumeBounded(line, title string) bool {
	if rest, ok := strings.CutPrefix(line, title); ok {
		if rest == "" {
			return true
		}
		loc := embeddedVolRe.FindStringIndex(rest)
		return loc != nil && loc[0] == 0
	}
	// Punctuation is gone from the key, so 「しました 2 ～前世の…」 reads 「2前」
	// as a split-part mark and the bare number has to be tried as well.
	for _, re := range []*regexp.Regexp{embeddedVolRe, bareVolRe} {
		for _, loc := range re.FindAllStringIndex(line, -1) {
			if loc[0] >= len(title) {
				break
			}
			if loc[0] > 0 && strings.HasPrefix(line[:loc[0]]+line[loc[1]:], title) {
				return true
			}
		}
	}
	return false
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func unquoted(c contract.Candidate) string {
	var s string
	_ = json.Unmarshal(c.Value, &s)
	return s
}
