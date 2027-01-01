package docconv

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
)

// ReadPDF reads the text of a PDF into paragraphs, headings, lists, code and
// tables, inferred from where the text sits and how big it is. A PDF does not
// keep that structure; what comes out is a good guess, and the notes say so.
func ReadPDF(data []byte) (*Document, error) {
	if len(data) > MaxInput {
		return nil, fmt.Errorf("the PDF is %s; the limit is %s", mibOf(len(data)), mibOf(MaxInput))
	}
	pd, err := pdftool.Parse(data)
	if err != nil {
		switch {
		case errors.Is(err, pdftool.ErrEncrypted):
			return nil, ErrEncrypt
		case errors.Is(err, pdftool.ErrNotPDF):
			return nil, ErrNotPDF
		}
		return nil, ErrCorrupt
	}
	if len(pd.Pages) > MaxPDFPages {
		return nil, fmt.Errorf("the PDF has %d pages; the limit is %d", len(pd.Pages), MaxPDFPages)
	}
	doc := &Document{}
	if tr := pd.Trailer(); tr.Kind == pdftool.KindDict {
		if iv, err := dictVal(pd, tr, "Info"); err == nil && iv.Kind == pdftool.KindDict {
			doc.Title = pdfTextString(pd, iv, "Title")
			doc.Author = pdfTextString(pd, iv, "Author")
		}
	}
	it := &interp{pd: pd, fonts: map[int]*pdfFont{}}
	var pages [][]pItem
	for p := 1; p <= len(pd.Pages); p++ {
		content, err := pd.PageContents(p)
		if err != nil {
			if errors.Is(err, pdftool.ErrCorrupt) {
				return nil, ErrCorrupt
			}
			it.broken = true
			pages = append(pages, nil)
			continue
		}
		res, err := pd.PageResources(p)
		if err != nil {
			return nil, ErrCorrupt
		}
		before := len(it.items)
		it.run(content, res, [6]float64{1, 0, 0, 1, 0, 0}, 0, map[int]bool{})
		if it.err != nil {
			if errors.Is(it.err, ErrTooLarge) {
				return nil, fmt.Errorf("the PDF has more text than the converter reads (%d items, %d MiB)", maxPDFItems, maxPDFChars>>20)
			}
			return nil, it.err
		}
		pages = append(pages, append([]pItem(nil), it.items[before:]...))
	}
	hasText := false
	for _, it := range it.items {
		if strings.TrimSpace(it.text) != "" {
			hasText = true
			break
		}
	}
	doc.note("A PDF keeps no structure: headings, lists and tables were inferred from font sizes and positions, and links, colours, page layout and pictures are not carried over.")
	if !hasText {
		doc.NoText = true
		msg := "This PDF has no text that can be extracted: it looks like a scan or a set of pictures. Converting it would need text recognition (OCR), which the converter does not do."
		doc.note(msg)
		return doc, nil
	}
	if it.images > 0 {
		doc.note(fmt.Sprintf("%d picture%s in the PDF were left out.", it.images, plural(it.images)))
	}
	if it.unknown || anyUnknown(it.fonts) {
		doc.note("Some characters have no text in the PDF's fonts and show as \uFFFD.")
	}
	if it.broken {
		doc.note("Some content of the PDF could not be read and was left out.")
	}
	heights := make([]float64, len(pd.Pages))
	for i, p := range pd.Pages {
		heights[i] = p.Height
	}
	doc.Blocks = structurePDF(pages, heights)
	if len(doc.Blocks) == 0 {
		doc.NoText = true
	}
	return doc, nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func anyUnknown(fonts map[int]*pdfFont) bool {
	for _, f := range fonts {
		if f.unknown {
			return true
		}
	}
	return false
}

func pdfTextString(pd *pdftool.Document, d pdftool.Value, key string) string {
	v, err := dictVal(pd, d, key)
	if err != nil || v.Kind != pdftool.KindString {
		return ""
	}
	b := v.Bytes
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		}
		return strings.TrimSpace(string(utf16.Decode(u)))
	}
	var sb strings.Builder
	for _, c := range b {
		if c >= 0x20 {
			sb.WriteRune(winAnsiRune(int(c)))
		}
	}
	return strings.TrimSpace(sb.String())
}

// --- Lines --------------------------------------------------------------------------

type segment struct {
	x0, x1 float64
	runs   []Inline
}

type pLine struct {
	y, size float64
	x0      float64
	segs    []segment
	mono    bool
	bold    bool // every character is bold
	chars   int
	page    int
	zone    bool
}

func (s segment) text() string { return plain(s.runs) }

func (l *pLine) text() string {
	parts := make([]string, len(l.segs))
	for i, s := range l.segs {
		parts[i] = s.text()
	}
	return strings.Join(parts, " ")
}

func addRun(runs []Inline, text string, bold, italic, mono bool) []Inline {
	if n := len(runs); n > 0 {
		last := &runs[n-1]
		if last.Bold == bold && last.Italic == italic && last.Code == mono {
			last.Text += text
			return runs
		}
	}
	return append(runs, Inline{Text: text, Bold: bold, Italic: italic, Code: mono})
}

func buildLines(items []pItem, page int, height float64) []pLine {
	var kept []pItem
	for _, it := range items {
		if it.text != "" {
			kept = append(kept, it)
		}
	}
	sort.SliceStable(kept, func(a, b int) bool { return kept[a].y > kept[b].y })
	if height <= 0 {
		for _, it := range kept {
			height = max(height, it.y+it.size)
		}
	}
	var lines []pLine
	for i := 0; i < len(kept); {
		anchor := kept[i]
		j := i
		for j < len(kept) && anchor.y-kept[j].y <= anchor.size*0.35 {
			j++
		}
		row := append([]pItem(nil), kept[i:j]...)
		sort.SliceStable(row, func(a, b int) bool { return row[a].x < row[b].x })
		i = j
		var ln pLine
		ln.page = page
		ln.y = anchor.y
		ln.mono = true
		ln.bold = true
		var cur *segment
		var prev pItem
		havePrev := false
		for _, it := range row {
			blankItem := strings.TrimSpace(it.text) == ""
			if !blankItem {
				ln.size = max(ln.size, it.size)
				if !it.mono {
					ln.mono = false
				}
				if !it.bold {
					ln.bold = false
				}
				ln.chars += utf8.RuneCountInString(it.text)
			}
			if havePrev && it.text == prev.text && absf(it.x-prev.x) < 1 && absf(it.y-prev.y) < 1 {
				continue
			}
			size := max(prev.size, it.size)
			if !havePrev {
				size = it.size
			}
			gap := it.x - (prev.x + prev.w)
			if cur == nil || (havePrev && gap > float64(size*0.9) && (!it.mono || !prev.mono)) {
				ln.segs = append(ln.segs, segment{x0: it.x})
				cur = &ln.segs[len(ln.segs)-1]
				cur.runs = addRun(cur.runs, it.text, it.bold, it.italic, it.mono)
			} else {
				text := it.text
				if it.mono && prev.mono {
					cw := float64(size * 0.6)
					if n := int(roundTo(gap/cw, 1)); n > 0 && !strings.HasSuffix(plain(cur.runs), " ") {
						text = strings.Repeat(" ", min(n, 200)) + text
					}
				} else if gap > float64(size*0.2) && !strings.HasSuffix(plain(cur.runs), " ") && !strings.HasPrefix(text, " ") {
					text = " " + text
				}
				cur.runs = addRun(cur.runs, text, it.bold, it.italic, it.mono)
			}
			cur.x1 = it.x + it.w
			prev, havePrev = it, true
		}
		// Drop the white space at the ends of segments.
		var segs []segment
		for _, s := range ln.segs {
			if strings.TrimSpace(plain(s.runs)) == "" {
				continue
			}
			segs = append(segs, s)
		}
		if len(segs) == 0 {
			continue
		}
		for k := range segs {
			if !ln.mono {
				segs[k].runs = trimInlines(segs[k].runs)
			} else {
				segs[k].runs[len(segs[k].runs)-1].Text = strings.TrimRight(segs[k].runs[len(segs[k].runs)-1].Text, " ")
			}
		}
		ln.segs = segs
		ln.x0 = segs[0].x0
		ln.zone = ln.y > height-50 || ln.y < 50
		lines = append(lines, ln)
	}
	return lines
}

var rePageNo = regexp.MustCompile(`(?i)^page\s+\d+(\s+(of|/)\s+\d+)?$`)
var reDigits = regexp.MustCompile(`\d+`)

// structurePDF turns the text of the pages into blocks.
func structurePDF(pages [][]pItem, heights []float64) []Block {
	var all []pLine
	perPage := make([][]pLine, len(pages))
	for i, items := range pages {
		perPage[i] = buildLines(items, i, heights[i])
	}
	// Lines that repeat in the margins of the pages are headers and footers.
	counts := map[string]int{}
	for _, lines := range perPage {
		seen := map[string]bool{}
		for _, l := range lines {
			if l.zone {
				seen[reDigits.ReplaceAllString(l.text(), "#")] = true
			}
		}
		for k := range seen {
			counts[k]++
		}
	}
	need := min(len(pages), 3)
	for _, lines := range perPage {
		for _, l := range lines {
			t := strings.TrimSpace(l.text())
			if rePageNo.MatchString(t) {
				continue
			}
			if l.zone && need >= 2 && counts[reDigits.ReplaceAllString(l.text(), "#")] >= need {
				continue
			}
			all = append(all, l)
		}
	}
	if len(all) == 0 {
		return nil
	}
	// The size of the body text: the most common one.
	hist := map[float64]int{}
	boldChars, totalChars := 0, 0
	for _, l := range all {
		if !l.mono {
			hist[roundTo(l.size, 2)] += l.chars
			totalChars += l.chars
			if l.bold {
				boldChars += l.chars
			}
		}
	}
	body := 0.0
	bestN := -1
	keys := make([]float64, 0, len(hist))
	for k := range hist {
		keys = append(keys, k)
	}
	sort.Float64s(keys)
	for _, k := range keys {
		if hist[k] > bestN {
			body, bestN = k, hist[k]
		}
	}
	if body <= 0 {
		body = 11
	}
	mostlyBold := totalChars > 0 && boldChars*10 > totalChars*6
	r := &pdfStructure{lines: all, body: body, mostlyBold: mostlyBold}
	return r.run()
}

type pdfStructure struct {
	lines      []pLine
	body       float64
	mostlyBold bool
	out        []Block
}

var reMarker = regexp.MustCompile(`^(?:[•◦▪■●○‣·]|[-–*]|\d{1,3}[.)])$`)
var reMarkerText = regexp.MustCompile(`^(?:([•◦▪■●○‣·])|([-–*])|(\d{1,3})[.)])\s+\S`)

type flatItem struct {
	level  int
	kind   Kind
	start  int
	inline []Inline
	x      float64
}

func (s *pdfStructure) listStart(l pLine) (kind Kind, number int, textX float64, runs []Inline, ok bool) {
	if l.mono {
		return "", 0, 0, nil, false
	}
	if len(l.segs) >= 2 && reMarker.MatchString(strings.TrimSpace(l.segs[0].text())) {
		m := strings.TrimSpace(l.segs[0].text())
		kind = Bullets
		if m[0] >= '0' && m[0] <= '9' {
			kind = Numbered
			number, _ = strconv.Atoi(strings.TrimRight(m, ".)"))
		}
		var rest []Inline
		for i, sg := range l.segs[1:] {
			if i > 0 {
				rest = addRun(rest, " ", false, false, false)
			}
			rest = append(rest, sg.runs...)
		}
		return kind, number, l.segs[1].x0, merge(rest), true
	}
	if len(l.segs) == 1 {
		t := l.segs[0].text()
		if m := reMarkerText.FindStringSubmatch(t); m != nil {
			kind = Bullets
			if m[3] != "" {
				kind = Numbered
				number, _ = strconv.Atoi(m[3])
			}
			// Cut the marker from the front of the runs.
			cut := len(m[0]) - utf8.RuneLen([]rune(m[0])[len([]rune(m[0]))-1])
			var rest []Inline
			skip := cut
			for _, in := range l.segs[0].runs {
				if skip >= len(in.Text) {
					skip -= len(in.Text)
					continue
				}
				in.Text = in.Text[skip:]
				skip = 0
				rest = append(rest, in)
			}
			rest = trimInlines(rest)
			if len(rest) > 0 {
				return kind, number, l.x0 + 14, rest, true
			}
		}
	}
	return "", 0, 0, nil, false
}

func (s *pdfStructure) isTabular(l pLine) bool { return !l.mono && len(l.segs) >= 2 }

func (s *pdfStructure) gapOK(a, b pLine, limit float64) bool {
	if a.page != b.page {
		return false
	}
	g := a.y - b.y
	return g >= float64(a.size*0.3) && g <= float64(a.size*limit)
}

func (s *pdfStructure) run() []Block {
	ls := s.lines
	for i := 0; i < len(ls); {
		l := ls[i]
		switch {
		case l.mono:
			i = s.code(i)
		case func() bool { _, _, _, _, ok := s.listStart(l); return ok }():
			i = s.list(i)
		default:
			if s.isTabular(l) {
				if next, ok := s.table(i); ok {
					i = next
					continue
				}
			}
			i = s.text(i)
		}
	}
	return s.out
}

func (s *pdfStructure) code(i int) int {
	ls := s.lines
	var rows []string
	minX := ls[i].x0
	j := i
	for j < len(ls) && ls[j].mono && (j == i || s.gapOK(ls[j-1], ls[j], 1.6) || ls[j-1].page == ls[j].page && ls[j-1].y-ls[j].y > 0 && ls[j-1].y-ls[j].y <= float64(ls[j-1].size*3.2)) {
		minX = min(minX, ls[j].x0)
		j++
	}
	for k := i; k < j; k++ {
		l := ls[k]
		cw := float64(l.size * 0.6)
		// Blank lines between lines of code show as bigger gaps.
		if k > i {
			if n := int(roundTo((ls[k-1].y-l.y)/lineHeight(l.size), 1)) - 1; n > 0 {
				for e := 0; e < min(n, 50); e++ {
					rows = append(rows, "")
				}
			}
		}
		indent := strings.Repeat(" ", min(int(roundTo((l.x0-minX)/cw, 1)), 200))
		var text strings.Builder
		for si, sg := range l.segs {
			if si > 0 {
				n := int(roundTo((sg.x0-l.segs[si-1].x1)/cw, 1))
				text.WriteString(strings.Repeat(" ", max(min(n, 200), 1)))
			}
			text.WriteString(sg.text())
		}
		rows = append(rows, indent+text.String())
	}
	s.out = append(s.out, Block{Kind: Code, Text: strings.Join(rows, "\n")})
	return j
}

func segRuns(l pLine) []Inline {
	var out []Inline
	for i, sg := range l.segs {
		if i > 0 {
			out = addRun(out, " ", false, false, false)
		}
		for _, r := range sg.runs {
			out = addRun(out, r.Text, r.Bold, r.Italic, r.Code)
		}
	}
	return out
}

func (s *pdfStructure) text(i int) int {
	ls := s.lines
	l := ls[i]
	ratio := l.size / s.body
	level := 0
	switch {
	case ratio >= 1.75:
		level = 1
	case ratio >= 1.5:
		level = 2
	case ratio >= 1.28:
		level = 3
	case ratio >= 1.1:
		level = 4
	}
	if level > 0 {
		runs := segRuns(l)
		j := i + 1
		for j < len(ls) && !ls[j].mono && absf(ls[j].size-l.size) < 0.5 && s.gapOK(ls[j-1], ls[j], 1.45) {
			runs = addRun(runs, " ", false, false, false)
			runs = append(runs, segRuns(ls[j])...)
			j++
		}
		s.out = append(s.out, Block{Kind: Heading, Level: level, Inlines: unbold(runs)})
		return j
	}
	// A short line in bold type, of its own, is a small heading.
	if l.bold && !s.mostlyBold && l.chars <= 90 && ratio >= 0.9 && len(l.segs) == 1 {
		alone := i+1 >= len(ls) || !s.gapOK(l, ls[i+1], 1.55) || absf(ls[i+1].size-l.size) >= 0.6
		before := i == 0 || !s.gapOK(ls[i-1], l, 1.55)
		if alone && before {
			s.out = append(s.out, Block{Kind: Heading, Level: 5, Inlines: unbold(segRuns(l))})
			return i + 1
		}
	}
	runs := segRuns(l)
	j := i + 1
	for j < len(ls) {
		n := ls[j]
		if n.mono || absf(n.size-l.size) >= 0.6 {
			break
		}
		if _, _, _, _, ok := s.listStart(n); ok {
			break
		}
		if s.isTabular(n) {
			if _, ok := s.tableProbe(j); ok {
				break
			}
		}
		prev := ls[j-1]
		if prev.page != n.page {
			// A paragraph goes on across a page when the next page starts in lower case.
			first, _ := utf8.DecodeRuneInString(n.text())
			last, _ := utf8.DecodeLastRuneInString(prev.text())
			if !unicode.IsLower(first) || strings.ContainsRune(".!?:;", last) || n.size/s.body >= 1.1 {
				break
			}
		} else if !s.gapOK(prev, n, 1.55) {
			break
		}
		runs = addRun(runs, " ", false, false, false)
		runs = append(runs, segRuns(n)...)
		j++
	}
	runs = trimInlines(runs)
	if !blank(runs) {
		s.out = append(s.out, Block{Kind: Paragraph, Inlines: runs})
	}
	return j
}

func unbold(runs []Inline) []Inline {
	all := true
	for _, r := range runs {
		if !r.Bold {
			all = false
		}
	}
	out := append([]Inline(nil), runs...)
	if all {
		for i := range out {
			out[i].Bold = false
		}
	}
	return trimInlines(out)
}

func (s *pdfStructure) list(i int) int {
	ls := s.lines
	var items []flatItem
	var xs []float64
	j := i
	for j < len(ls) {
		l := ls[j]
		kind, number, textX, runs, ok := s.listStart(l)
		if !ok {
			// A line that goes on with the item before it.
			if len(items) == 0 || l.mono || !s.gapOK(ls[j-1], l, 1.6) || l.x0 < items[len(items)-1].x-3 && l.x0 < xs[len(xs)-1] {
				break
			}
			if s.isTabular(l) {
				break
			}
			it := &items[len(items)-1]
			it.inline = addRun(it.inline, " ", false, false, false)
			it.inline = append(it.inline, segRuns(l)...)
			j++
			continue
		}
		if j > i && (ls[j-1].page == l.page && l.y-ls[j-1].y > 0) {
			break
		}
		if j > i && ls[j-1].page == l.page && !s.gapOK(ls[j-1], l, 3.2) {
			break
		}
		x := l.x0
		for len(xs) > 1 && x < xs[len(xs)-1]-3 {
			xs = xs[:len(xs)-1]
		}
		if len(xs) == 0 {
			xs = append(xs, x)
		} else if x > xs[len(xs)-1]+6 {
			xs = append(xs, x)
		}
		items = append(items, flatItem{level: len(xs) - 1, kind: kind, start: number, inline: runs, x: textX})
		j++
	}
	pos := 0
	for pos < len(items) {
		s.out = append(s.out, nestFlat(items, &pos, items[pos].level))
	}
	return j
}

func nestFlat(items []flatItem, pos *int, level int) Block {
	first := items[*pos]
	b := Block{Kind: first.kind}
	if first.kind == Numbered && first.start > 1 {
		b.Start = first.start
	}
	for *pos < len(items) && items[*pos].level >= level {
		it := items[*pos]
		if it.level > level {
			child := nestFlat(items, pos, it.level)
			if len(b.Items) == 0 {
				b.Items = append(b.Items, nil)
			}
			b.Items[len(b.Items)-1] = append(b.Items[len(b.Items)-1], child)
			continue
		}
		if it.kind != b.Kind {
			break
		}
		b.Items = append(b.Items, []Block{{Kind: Paragraph, Inlines: trimInlines(it.inline)}})
		*pos++
	}
	return b
}

// tableProbe finds a table that starts at line i, without adding it.
func (s *pdfStructure) tableProbe(i int) (int, bool) {
	save := s.out
	next, ok := s.table(i)
	s.out = save
	return next, ok
}

func (s *pdfStructure) table(i int) (int, bool) {
	ls := s.lines
	first := ls[i]
	cols := make([]float64, len(first.segs))
	for k, sg := range first.segs {
		cols[k] = sg.x0
	}
	colOf := func(x float64) int {
		for k, c := range cols {
			if absf(x-c) <= 3 {
				return k
			}
		}
		return -1
	}
	type row struct {
		cells [][]Inline
		bold  bool
	}
	newRow := func(l pLine) row {
		r := row{cells: make([][]Inline, len(cols)), bold: true}
		for _, sg := range l.segs {
			k := colOf(sg.x0)
			r.cells[k] = append(r.cells[k], sg.runs...)
			for _, run := range sg.runs {
				if !run.Bold {
					r.bold = false
				}
			}
		}
		return r
	}
	rows := []row{newRow(first)}
	j := i + 1
	for j < len(ls) {
		l := ls[j]
		if l.mono || !s.gapOK(ls[j-1], l, 3.2) {
			break
		}
		aligned := true
		for _, sg := range l.segs {
			if colOf(sg.x0) < 0 {
				aligned = false
			}
		}
		if !aligned {
			break
		}
		continuation := s.gapOK(ls[j-1], l, 1.6) && len(l.segs) < len(cols)
		if len(l.segs) == 1 && !continuation {
			break
		}
		if !continuation {
			rows = append(rows, newRow(l))
		} else {
			last := &rows[len(rows)-1]
			for _, sg := range l.segs {
				k := colOf(sg.x0)
				last.cells[k] = addRun(last.cells[k], " ", false, false, false)
				last.cells[k] = append(last.cells[k], sg.runs...)
			}
		}
		j++
	}
	if len(rows) < 2 {
		return i, false
	}
	t := Block{Kind: Table, Header: rows[0].bold}
	for _, r := range rows {
		cells := make([][]Inline, len(cols))
		for k, c := range r.cells {
			cells[k] = trimInlines(c)
			if t.Header && r.bold && len(t.Rows) == 0 {
				cells[k] = unbold(cells[k])
			}
		}
		t.Rows = append(t.Rows, cells)
	}
	s.out = append(s.out, t)
	return j, true
}
