package docconv

import (
	"bytes"
	"compress/zlib"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The PDF writer lays a document out on pages with the standard fonts, and
// writes PDF 1.4. Every number is rounded to hundredths, and nothing depends
// on the time or on chance, so the same document gives the same bytes here and
// in the script.

const (
	pdfMargin   = 54.0
	pdfBottom   = 62.0
	pdfBodySize = 11.0
	pdfCodeSize = 9.5
	pdfCellSize = 10.0
	pdfIndent   = 22.0
	pdfPad      = 6.0
	pdfCellPadY = 4.0
)

var pdfFaces = [8]string{"Helvetica", "Helvetica-Bold", "Helvetica-Oblique", "Helvetica-BoldOblique", "Courier", "Courier-Bold", "Courier-Oblique", "Courier-BoldOblique"}

var pdfHeadingSizes = [7]float64{0, 22, 18, 15, 13, 11, 11}

// r2 rounds to hundredths.
func r2(x float64) float64 { return math.Floor(float64(x*100)+0.5) / 100 }

// num formats a number of a content stream.
func num(x float64) string {
	x = r2(x)
	if x == 0 {
		return "0"
	}
	return strconv.FormatFloat(x, 'f', -1, 64)
}

func lineHeight(size float64) float64 { return r2(float64(size * 1.32)) }

func faceIndex(mono, bold, italic bool) int {
	i := 0
	if mono {
		i = 4
	}
	if bold {
		i++
	}
	if italic {
		i += 2
	}
	return i
}

// codeWidth is the width of a code in thousandths of the font size.
func codeWidth(code, face int) int {
	if face >= 4 {
		return 600
	}
	return helvWidth(code, face&1 == 1)
}

type tok struct {
	codes []int
	face  int
	size  float64
	link  string
	ul    bool
	w     float64
	kind  int // 0 word, 1 space, 2 line break
}

type pdfAnnot struct {
	x1, y1, x2, y2 float64
	uri            string
}

type pdfPage struct {
	ops    strings.Builder
	annots []pdfAnnot
	images []int
}

type pdfImage struct {
	img    *Image
	colors int
	w, h   int
	data   []byte
	dct    bool
}

type pdfLayout struct {
	pw, ph     float64
	left, wide float64
	pages      []*pdfPage
	cur        *pdfPage
	y          float64
	atTop      bool
	space      float64
	marker     *tok
	markerX    float64
	faces      [8]bool
	images     []*pdfImage
	lost       bool
	notes      []string
	store      bool
}

func (l *pdfLayout) top() float64 { return l.ph - pdfMargin }

func (l *pdfLayout) newPage() {
	l.cur = &pdfPage{}
	l.pages = append(l.pages, l.cur)
	l.y = l.top()
	l.atTop = true
	l.space = 0
}

func (l *pdfLayout) fullBody() float64 { return l.top() - pdfBottom }

// flush applies the spacing that is waiting.
func (l *pdfLayout) flush() {
	if !l.atTop {
		l.y -= l.space
	}
	l.space = 0
}

func (l *pdfLayout) want(h float64) {
	if l.y-h < pdfBottom && !l.atTop {
		l.newPage()
	}
}

func (l *pdfLayout) gap(h float64) {
	if h > l.space {
		l.space = h
	}
}

// encode turns text into codes of the fonts; what they lack becomes a "?".
func (l *pdfLayout) encode(s string) []int {
	codes := make([]int, 0, len(s))
	for _, r := range s {
		switch {
		case r == '\t':
			codes = append(codes, 32, 32, 32, 32)
		case r == 0xA0:
			codes = append(codes, 0xA0)
		case r < 0x20 || r == 0x7F || (r >= 0x80 && r < 0xA0):
			if c, ok := winAnsiCode(r); ok {
				codes = append(codes, c)
			}
		default:
			c, ok := winAnsiCode(r)
			if !ok {
				c = '?'
				l.lost = true
			}
			codes = append(codes, c)
		}
	}
	return codes
}

// words splits runs of text into words, spaces and line breaks.
func (l *pdfLayout) words(inlines []Inline, size float64, bold, italic bool) []tok {
	var out []tok
	for _, in := range inlines {
		face := faceIndex(in.Code, in.Bold || bold, in.Italic || italic)
		link := safeLink(in.Link)
		text := strings.ReplaceAll(strings.ReplaceAll(in.Text, "\r\n", "\n"), "\r", "\n")
		var cur []rune
		emit := func(kind int) {
			if kind == 0 && len(cur) == 0 {
				return
			}
			t := tok{face: face, size: size, link: link, ul: in.Underline || link != "", kind: kind}
			switch kind {
			case 0:
				t.codes = l.encode(string(cur))
			case 1:
				t.codes = []int{32}
			}
			sum := 0
			for _, c := range t.codes {
				sum += codeWidth(c, face)
			}
			t.w = float64(sum) * size / 1000
			out = append(out, t)
			cur = cur[:0]
		}
		for _, r := range text {
			switch r {
			case ' ':
				emit(0)
				emit(1)
			case '\n':
				emit(0)
				emit(2)
			default:
				cur = append(cur, r)
			}
		}
		emit(0)
	}
	return out
}

func trimLine(line []tok) []tok {
	for len(line) > 0 && line[len(line)-1].kind == 1 {
		line = line[:len(line)-1]
	}
	return line
}

// wrap breaks words into lines no wider than width.
func wrapToks(toks []tok, width float64) [][]tok {
	var lines [][]tok
	var cur []tok
	cw := 0.0
	push := func() {
		lines = append(lines, trimLine(cur))
		cur, cw = nil, 0
	}
	for _, t := range toks {
		switch t.kind {
		case 2:
			push()
			continue
		case 1:
			if len(cur) == 0 {
				continue
			}
			cur = append(cur, t)
			cw += t.w
			continue
		}
		if cw+t.w <= width {
			cur = append(cur, t)
			cw += t.w
			continue
		}
		if len(trimLine(cur)) > 0 {
			push()
		} else {
			cur, cw = nil, 0
		}
		if t.w <= width {
			cur = append(cur, t)
			cw = t.w
			continue
		}
		// A word wider than the line is broken where it must be.
		var part []int
		pw := 0.0
		for _, c := range t.codes {
			w := float64(codeWidth(c, t.face)) * t.size / 1000
			if pw+w > width && len(part) > 0 {
				cur = append(cur, tok{codes: part, face: t.face, size: t.size, link: t.link, ul: t.ul, w: pw})
				push()
				part, pw = nil, 0
			}
			part = append(part, c)
			pw += w
		}
		if len(part) > 0 {
			cur = append(cur, tok{codes: part, face: t.face, size: t.size, link: t.link, ul: t.ul, w: pw})
			cw = pw
		}
	}
	if len(cur) > 0 || len(lines) == 0 {
		push()
	}
	return lines
}

// pdfString writes codes as a PDF string.
func pdfString(codes []int) string {
	var b strings.Builder
	b.WriteByte('(')
	for _, c := range codes {
		switch {
		case c == '(' || c == ')' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(byte(c))
		case c < 0x20 || c > 0x7E:
			b.WriteString("\\" + string([]byte{byte('0' + c>>6&7), byte('0' + c>>3&7), byte('0' + c&7)}))
		default:
			b.WriteByte(byte(c))
		}
	}
	b.WriteByte(')')
	return b.String()
}

const linkColor = "0.05 0.27 0.66"

// text draws a line of words with its baseline at base.
func (l *pdfLayout) text(line []tok, x, base float64) {
	line = trimLine(line)
	if l.marker != nil {
		m := l.marker
		l.marker = nil
		l.emit([]tok{*m}, l.markerX, base)
	}
	l.emit(line, x, base)
}

func (l *pdfLayout) emit(line []tok, x, base float64) {
	if len(line) == 0 {
		return
	}
	for _, t := range line {
		l.faces[t.face] = true
	}
	o := &l.cur.ops
	o.WriteString("BT " + num(x) + " " + num(base) + " Td")
	lastFace, lastSize, lastLink := -1, 0.0, false
	cx := x
	type under struct {
		x1, x2 float64
		link   bool
	}
	var lines []under
	for i := 0; i < len(line); {
		j := i
		var codes []int
		w := 0.0
		for j < len(line) && line[j].face == line[i].face && line[j].size == line[i].size && (line[j].link != "") == (line[i].link != "") && line[j].ul == line[i].ul && line[j].link == line[i].link {
			codes = append(codes, line[j].codes...)
			w += line[j].w
			j++
		}
		t := line[i]
		if t.face != lastFace || t.size != lastSize {
			o.WriteString(" /F" + strconv.Itoa(t.face+1) + " " + num(t.size) + " Tf")
			lastFace, lastSize = t.face, t.size
		}
		if (t.link != "") != lastLink || i == 0 {
			if t.link != "" {
				o.WriteString(" " + linkColor + " rg")
			} else {
				o.WriteString(" 0 g")
			}
			lastLink = t.link != ""
		}
		o.WriteString(" " + pdfString(codes) + " Tj")
		if t.ul {
			lines = append(lines, under{cx, cx + w, t.link != ""})
		}
		if t.link != "" {
			l.cur.annots = append(l.cur.annots, pdfAnnot{cx, base - float64(t.size*0.22), cx + w, base + float64(t.size*0.8), t.link})
		}
		cx += w
		i = j
	}
	o.WriteString(" ET\n")
	for _, u := range lines {
		if u.link {
			o.WriteString("q " + linkColor + " RG 0.5 w " + num(u.x1) + " " + num(base-1.5) + " m " + num(u.x2) + " " + num(base-1.5) + " l S Q\n")
		} else {
			o.WriteString("q 0 G 0.5 w " + num(u.x1) + " " + num(base-1.5) + " m " + num(u.x2) + " " + num(base-1.5) + " l S Q\n")
		}
	}
}

// flow draws words as a paragraph in a column.
func (l *pdfLayout) flow(toks []tok, x, width, size float64) {
	lh := lineHeight(size)
	for _, line := range wrapToks(toks, width) {
		l.flush()
		l.want(lh)
		if l.atTop {
			l.atTop = false
		}
		l.text(line, x, l.y-size)
		l.y -= lh
	}
}

func (l *pdfLayout) blocks(blocks []Block, x, width float64) {
	for _, b := range blocks {
		l.block(b, x, width)
	}
}

func (l *pdfLayout) block(b Block, x, width float64) {
	switch b.Kind {
	case Heading:
		level := min(max(b.Level, 1), 6)
		size := pdfHeadingSizes[level]
		toks := l.words(b.Inlines, size, true, level == 6)
		lines := wrapToks(toks, width)
		lh := lineHeight(size)
		l.gap(r2(float64(size * 0.9)))
		need := l.space + float64(float64(len(lines))*lh) + float64(2*lineHeight(pdfBodySize))
		if !l.atTop && l.y-need < pdfBottom {
			l.newPage()
		}
		l.flow(toks, x, width, size)
		l.gap(r2(float64(size * 0.35)))
	case Paragraph:
		l.flow(l.words(b.Inlines, pdfBodySize, false, false), x, width, pdfBodySize)
		l.gap(7)
	case Code:
		l.code(b, x, width)
	case Quote:
		l.flush()
		firstIdx, startY := len(l.pages)-1, l.y
		l.blocks(b.Blocks, x+18, max(width-18, 50))
		l.bar(firstIdx, startY, x+4)
		l.gap(7)
	case Bullets, Numbered:
		l.list(b, x, width)
	case Table:
		l.table(b, x, width)
	case Rule:
		l.gap(6)
		l.flush()
		l.want(6)
		l.atTop = false
		l.cur.ops.WriteString("q 0.6 G 0.75 w " + num(x) + " " + num(l.y-3) + " m " + num(x+width) + " " + num(l.y-3) + " l S Q\n")
		l.y -= 6
		l.gap(8)
	case Picture:
		l.picture(b, x, width)
	}
}

// bar draws the bar of a quote on every page it spans.
func (l *pdfLayout) bar(firstIdx int, startY, x float64) {
	for i := firstIdx; i < len(l.pages); i++ {
		pg := l.pages[i]
		top, bottom := l.top(), pdfBottom
		if i == firstIdx {
			top = startY
		}
		if i == len(l.pages)-1 {
			bottom = l.y
		}
		if top-bottom > 0 {
			pg.ops.WriteString("q 0.75 g " + num(x) + " " + num(bottom) + " 2.5 " + num(top-bottom) + " re f Q\n")
		}
	}
}

func (l *pdfLayout) list(b Block, x, width float64) {
	for i, item := range b.Items {
		var m tok
		if b.Kind == Bullets {
			m = tok{codes: []int{0x95}, face: 0, size: pdfBodySize, w: float64(350) * pdfBodySize / 1000}
			l.markerX = x + 6
		} else {
			start := b.Start
			if start == 0 {
				start = 1
			}
			codes := l.encode(strconv.Itoa(start+i) + ".")
			sum := 0
			for _, c := range codes {
				sum += codeWidth(c, 0)
			}
			w := float64(sum) * pdfBodySize / 1000
			m = tok{codes: codes, face: 0, size: pdfBodySize, w: w}
			l.markerX = x + max(pdfIndent-4-w, 0)
		}
		l.marker = &m
		mx := l.markerX
		l.blocks(item, x+pdfIndent, max(width-pdfIndent, 50))
		if l.marker != nil {
			// An item without anything to draw still gets its marker.
			l.flush()
			l.want(lineHeight(pdfBodySize))
			l.atTop = false
			l.markerX = mx
			l.text(nil, x, l.y-pdfBodySize)
			l.y -= lineHeight(pdfBodySize)
		}
		l.marker = nil
		l.gap(3)
	}
	l.gap(7)
}

func (l *pdfLayout) code(b Block, x, width float64) {
	size := pdfCodeSize
	lh := lineHeight(size)
	per := int(math.Floor(float64((width-10)*1000) / float64(600*size)))
	per = max(per, 4)
	var lines [][]int
	for raw := range strings.SplitSeq(strings.ReplaceAll(strings.ReplaceAll(b.Text, "\r\n", "\n"), "\r", "\n"), "\n") {
		codes := l.encode(raw)
		if len(codes) == 0 {
			lines = append(lines, nil)
		}
		for len(codes) > 0 {
			n := min(per, len(codes))
			lines = append(lines, codes[:n])
			codes = codes[n:]
		}
	}
	l.faces[4] = true
	l.flush()
	for len(lines) > 0 {
		avail := l.y - pdfBottom - 10
		n := int(math.Floor(avail / lh))
		if n < 1 {
			if l.atTop {
				n = 1
			} else {
				l.newPage()
				continue
			}
		}
		n = min(n, len(lines))
		h := float64(float64(n)*lh) + 10
		l.atTop = false
		l.cur.ops.WriteString("q 0.95 g " + num(x) + " " + num(l.y-h) + " " + num(width) + " " + num(h) + " re f Q\n")
		for i := 0; i < n; i++ {
			base := l.y - 5 - size - float64(float64(i)*lh)
			if l.marker != nil && i == 0 {
				m := l.marker
				l.marker = nil
				l.emit([]tok{*m}, l.markerX, base)
			}
			if len(lines[i]) > 0 {
				w := float64(len(lines[i])*600) * size / 1000
				l.emit([]tok{{codes: lines[i], face: 4, size: size, w: w}}, x+5, base)
			}
		}
		l.y -= h
		lines = lines[n:]
		if len(lines) > 0 {
			l.newPage()
		}
	}
	l.gap(7)
}

func (l *pdfLayout) picture(b Block, x, width float64) {
	img := b.Image
	if img == nil {
		return
	}
	pi, err := l.prepareImage(img)
	if err != nil {
		l.notes = append(l.notes, "A picture could not be placed in the PDF: "+err.Error())
		return
	}
	w := float64(img.Width) * 0.75
	h := float64(img.Height) * 0.75
	if w > width {
		h = float64(h*width) / w
		w = width
	}
	if maxH := l.fullBody() - 4; h > maxH {
		w = float64(w*maxH) / h
		h = maxH
	}
	l.flush()
	l.want(h)
	l.atTop = false
	idx := -1
	for i, p := range l.images {
		if p == pi {
			idx = i
		}
	}
	l.cur.images = appendUnique(l.cur.images, idx)
	if l.marker != nil {
		m := l.marker
		l.marker = nil
		l.emit([]tok{*m}, l.markerX, l.y-pdfBodySize)
	}
	l.cur.ops.WriteString("q " + num(w) + " 0 0 " + num(h) + " " + num(x) + " " + num(l.y-h) + " cm /Im" + strconv.Itoa(idx+1) + " Do Q\n")
	l.y -= h
	l.gap(8)
}

func appendUnique(list []int, v int) []int {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

var errPlace = errors.New("only PNG pictures that are not interlaced and JPEG pictures with one or three colour components can be placed")

func (l *pdfLayout) prepareImage(img *Image) (*pdfImage, error) {
	for _, p := range l.images {
		if p.img == img {
			return p, nil
		}
	}
	pi := &pdfImage{img: img}
	switch img.Mime {
	case "image/jpeg":
		n := jpegComponents(img.Data)
		if n != 1 && n != 3 {
			return nil, errPlace
		}
		pi.colors, pi.w, pi.h, pi.data, pi.dct = n, img.Width, img.Height, img.Data, true
	default:
		px, err := decodePNG(img.Data)
		if err != nil {
			return nil, err
		}
		pi.colors, pi.w, pi.h, pi.data = px.colors, px.w, px.h, px.data
	}
	l.images = append(l.images, pi)
	return pi, nil
}

func (l *pdfLayout) table(b Block, x, width float64) {
	ncols := 0
	for _, r := range b.Rows {
		ncols = max(ncols, len(r))
	}
	if ncols == 0 {
		return
	}
	lh := lineHeight(pdfCellSize)
	type cell struct{ toks []tok }
	grid := make([][]cell, len(b.Rows))
	natural := make([]float64, ncols)
	for ri, r := range b.Rows {
		grid[ri] = make([]cell, ncols)
		for ci := 0; ci < ncols; ci++ {
			var inl []Inline
			if ci < len(r) {
				inl = r[ci]
			}
			toks := l.words(inl, pdfCellSize, b.Header && ri == 0, false)
			grid[ri][ci] = cell{toks}
			longest, cur := 0.0, 0.0
			for _, t := range toks {
				if t.kind == 2 {
					cur = 0
					continue
				}
				cur += t.w
				longest = max(longest, cur)
			}
			natural[ci] = max(natural[ci], longest+2*pdfPad)
		}
	}
	sum := 0.0
	for _, w := range natural {
		sum += w
	}
	colw := make([]float64, ncols)
	k := 1.0
	if sum > width {
		k = width / sum
	}
	for i := range colw {
		colw[i] = float64(natural[i] * k)
	}
	l.flush()
	for ri := range grid {
		wrapped := make([][][]tok, ncols)
		rows := 1
		for ci := range wrapped {
			wrapped[ci] = wrapToks(grid[ri][ci].toks, max(colw[ci]-2*pdfPad, 8))
			rows = max(rows, len(wrapped[ci]))
		}
		header := b.Header && ri == 0
		for rows > 0 {
			need := float64(float64(rows)*lh) + 2*pdfCellPadY
			avail := l.y - pdfBottom
			n := rows
			switch {
			case need <= avail:
			case need <= l.fullBody():
				l.newPage()
				continue
			default:
				n = int(math.Floor((avail - 2*pdfCellPadY) / lh))
				if n < 1 {
					l.newPage()
					continue
				}
			}
			h := float64(float64(n)*lh) + 2*pdfCellPadY
			l.atTop = false
			cx := x
			for ci := range wrapped {
				o := &l.cur.ops
				if header {
					o.WriteString("q 0.92 g " + num(cx) + " " + num(l.y-h) + " " + num(colw[ci]) + " " + num(h) + " re f Q\n")
				}
				o.WriteString("q 0.6 G 0.5 w " + num(cx) + " " + num(l.y-h) + " " + num(colw[ci]) + " " + num(h) + " re S Q\n")
				for li := 0; li < n && li < len(wrapped[ci]); li++ {
					if l.marker != nil && ci == 0 && li == 0 {
						m := l.marker
						l.marker = nil
						l.emit([]tok{*m}, l.markerX, l.y-pdfCellPadY-pdfCellSize)
					}
					l.emit(wrapped[ci][li], cx+pdfPad, l.y-pdfCellPadY-pdfCellSize-float64(float64(li)*lh))
				}
				if len(wrapped[ci]) > n {
					wrapped[ci] = wrapped[ci][n:]
				} else {
					wrapped[ci] = nil
				}
				cx += colw[ci]
			}
			l.y -= h
			rows -= n
			if rows > 0 {
				l.newPage()
			}
		}
	}
	l.gap(8)
}

// --- File -----------------------------------------------------------------------

type pdfOut struct {
	buf     bytes.Buffer
	offsets []int
}

func (p *pdfOut) obj(body string) int {
	p.offsets = append(p.offsets, p.buf.Len())
	n := len(p.offsets)
	p.buf.WriteString(strconv.Itoa(n) + " 0 obj\n" + body + "\nendobj\n")
	return n
}

func (p *pdfOut) stream(dict string, data []byte, store bool) int {
	filter := ""
	if !store {
		var z bytes.Buffer
		w, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
		_, _ = w.Write(data)
		_ = w.Close()
		if z.Len() < len(data) {
			data, filter = z.Bytes(), " /Filter /FlateDecode"
		}
	}
	p.offsets = append(p.offsets, p.buf.Len())
	n := len(p.offsets)
	p.buf.WriteString(strconv.Itoa(n) + " 0 obj\n<<" + dict + filter + " /Length " + strconv.Itoa(len(data)) + " >>\nstream\n")
	p.buf.Write(data)
	p.buf.WriteString("\nendstream\nendobj\n")
	return n
}

func pdfText(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x7F || s[i] < 0x20 {
			ascii = false
		}
	}
	if ascii {
		return pdfString(func() []int {
			c := make([]int, len(s))
			for i := range s {
				c[i] = int(s[i])
			}
			return c
		}())
	}
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			b.WriteString(hex4(0xD800 + int(r>>10)))
			b.WriteString(hex4(0xDC00 + int(r&0x3FF)))
		} else {
			b.WriteString(hex4(int(r)))
		}
	}
	b.WriteString(">")
	return b.String()
}

func hex4(n int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[n>>12&15], digits[n>>8&15], digits[n>>4&15], digits[n&15]})
}

// WritePDF writes a document as a PDF file.
func WritePDF(doc *Document, opt Options) ([]byte, error) {
	out, _, err := writePDF(doc, opt)
	return out, err
}

func writePDF(doc *Document, opt Options) ([]byte, []string, error) {
	l := &pdfLayout{pw: 595, ph: 842, store: opt.Store}
	if opt.PageSize == "letter" {
		l.pw, l.ph = 612, 792
	}
	l.left = pdfMargin
	l.wide = l.pw - 2*pdfMargin
	l.newPage()
	l.blocks(doc.Blocks, l.left, l.wide)
	if len(l.pages) > MaxPDFPages {
		return nil, nil, tooLarge("pages in the PDF", MaxPDFPages)
	}
	// Footers.
	for i, pg := range l.pages {
		text := "Page " + strconv.Itoa(i+1) + " of " + strconv.Itoa(len(l.pages))
		codes := l.encode(text)
		sum := 0
		for _, c := range codes {
			sum += codeWidth(c, 0)
		}
		w := float64(sum) * 9 / 1000
		l.cur = pg
		pg.ops.WriteString("q 0.45 g\n")
		l.emit([]tok{{codes: codes, face: 0, size: 9, w: w}}, (l.pw-w)/2, 32)
		pg.ops.WriteString("Q\n")
	}
	var notes []string
	if l.lost {
		notes = append(notes, "Characters outside the Western European set the PDF fonts have were replaced by ?.")
	}
	notes = append(notes, l.notes...)

	p := &pdfOut{}
	p.buf.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	// 1 catalog, 2 pages, 3 info, then fonts, images, pages.
	p.obj("<< /Type /Catalog /Pages 2 0 R >>")
	pagesObj := 2
	p.offsets = append(p.offsets, 0) // reserved for the page tree
	title := doc.Title
	if title == "" {
		for _, b := range doc.Blocks {
			if b.Kind == Heading {
				title = plain(b.Inlines)
				break
			}
		}
	}
	info := "<< /Producer (LibreUtils Document Converter)"
	if title != "" {
		info += " /Title " + pdfText(title)
	}
	if doc.Author != "" {
		info += " /Author " + pdfText(doc.Author)
	}
	p.obj(info + " >>")
	fontObj := [8]int{}
	for i := range 8 {
		if l.faces[i] {
			fontObj[i] = p.obj("<< /Type /Font /Subtype /Type1 /BaseFont /" + pdfFaces[i] + " /Encoding /WinAnsiEncoding >>")
		}
	}
	imgObj := make([]int, len(l.images))
	for i, im := range l.images {
		cs := "/DeviceRGB"
		if im.colors == 1 {
			cs = "/DeviceGray"
		}
		dict := " /Type /XObject /Subtype /Image /Width " + strconv.Itoa(im.w) + " /Height " + strconv.Itoa(im.h) + " /ColorSpace " + cs + " /BitsPerComponent 8"
		if im.dct {
			imgObj[i] = p.rawStream(dict+" /Filter /DCTDecode", im.data)
		} else {
			imgObj[i] = p.stream(dict, im.data, opt.Store)
		}
	}
	var kids []string
	for _, pg := range l.pages {
		content := p.stream("", []byte(pg.ops.String()), opt.Store)
		var annots []string
		for _, a := range pg.annots {
			n := p.obj("<< /Type /Annot /Subtype /Link /Rect [" + num(a.x1) + " " + num(a.y1) + " " + num(a.x2) + " " + num(a.y2) + "] /Border [0 0 0] /A << /S /URI /URI " + pdfString(asciiCodes(a.uri)) + " >> >>")
			annots = append(annots, strconv.Itoa(n)+" 0 R")
		}
		var fontRefs strings.Builder
		for i := range 8 {
			if l.faces[i] {
				fontRefs.WriteString(" /F" + strconv.Itoa(i+1) + " " + strconv.Itoa(fontObj[i]) + " 0 R")
			}
		}
		res := "<< /Font <<" + fontRefs.String() + " >>"
		if len(pg.images) > 0 {
			var refs strings.Builder
			for _, i := range pg.images {
				refs.WriteString(" /Im" + strconv.Itoa(i+1) + " " + strconv.Itoa(imgObj[i]) + " 0 R")
			}
			res += " /XObject <<" + refs.String() + " >>"
		}
		res += " >>"
		body := "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 " + num(l.pw) + " " + num(l.ph) + "] /Resources " + res + " /Contents " + strconv.Itoa(content) + " 0 R"
		if len(annots) > 0 {
			body += " /Annots [" + strings.Join(annots, " ") + "]"
		}
		n := p.obj(body + " >>")
		kids = append(kids, strconv.Itoa(n)+" 0 R")
	}
	// The page tree goes where it was reserved.
	p.offsets[pagesObj-1] = p.buf.Len()
	p.buf.WriteString("2 0 obj\n<< /Type /Pages /Kids [" + strings.Join(kids, " ") + "] /Count " + strconv.Itoa(len(kids)) + " >>\nendobj\n")
	xref := p.buf.Len()
	p.buf.WriteString("xref\n0 " + strconv.Itoa(len(p.offsets)+1) + "\n0000000000 65535 f \n")
	for _, off := range p.offsets {
		s := strconv.Itoa(off)
		p.buf.WriteString(strings.Repeat("0", 10-len(s)) + s + " 00000 n \n")
	}
	p.buf.WriteString("trailer\n<< /Size " + strconv.Itoa(len(p.offsets)+1) + " /Root 1 0 R /Info 3 0 R >>\nstartxref\n" + strconv.Itoa(xref) + "\n%%EOF\n")
	return p.buf.Bytes(), notes, nil
}

func asciiCodes(s string) []int {
	out := make([]int, 0, len(s))
	for i := 0; i < len(s); i++ {
		out = append(out, int(s[i]))
	}
	return out
}

// rawStream writes a stream whose bytes are already encoded.
func (p *pdfOut) rawStream(dict string, data []byte) int {
	p.offsets = append(p.offsets, p.buf.Len())
	n := len(p.offsets)
	p.buf.WriteString(strconv.Itoa(n) + " 0 obj\n<<" + dict + " /Length " + strconv.Itoa(len(data)) + " >>\nstream\n")
	p.buf.Write(data)
	p.buf.WriteString("\nendstream\nendobj\n")
	return n
}
