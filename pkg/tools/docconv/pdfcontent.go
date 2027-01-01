package docconv

import (
	"bytes"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
)

// This file reads the text out of the content streams of a PDF: which
// characters, where on the page, in what font and size. Nothing in a PDF is
// run: the streams are read as data, with bounds on everything.

const (
	maxPDFItems   = 1_000_000
	maxPDFChars   = 8 << 20
	maxPDFForms   = 2000
	maxPDFDepth   = 4
	maxCMapBudget = 70_000
)

// pdfFont knows how the codes of a font become text, and how wide they are.
type pdfFont struct {
	two     bool
	toUni   map[int]string
	enc     [256]string
	widths  map[int]int
	dw      int
	hasW    bool
	missing int
	face    int // the writer's face: widths of the standard fonts are used when none are given
	bold    bool
	italic  bool
	mono    bool
	unknown bool // some codes have no text
}

type operand struct {
	kind byte // n number, s string, / name, a array, d dictionary
	num  float64
	s    []byte
	arr  []operand
}

type lexer struct {
	d []byte
	p int
}

func isWSByte(c byte) bool { return c == 0 || c == 9 || c == 10 || c == 12 || c == 13 || c == 32 }
func isDelimByte(c byte) bool {
	return c == '(' || c == ')' || c == '<' || c == '>' || c == '[' || c == ']' || c == '{' || c == '}' || c == '/' || c == '%'
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// parseNum reads a PDF number, and says whether the token was one.
func parseNum(t string) (float64, bool) {
	i := 0
	neg := false
	for i < len(t) && (t[i] == '+' || t[i] == '-') {
		if t[i] == '-' {
			neg = true
		}
		i++
	}
	start := i
	digits := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
		digits++
	}
	if i < len(t) && t[i] == '.' {
		i++
		for i < len(t) && t[i] >= '0' && t[i] <= '9' {
			i++
			digits++
		}
	}
	if i != len(t) || digits == 0 {
		return 0, false
	}
	f, err := strconv.ParseFloat(t[start:], 64)
	if err != nil {
		return 0, false
	}
	if neg {
		f = -f
	}
	return f, true
}

// next reads the next operand or operator. An operator has kind 'o'.
func (lx *lexer) next(depth int) (operand, bool) {
	d := lx.d
	for lx.p < len(d) {
		c := d[lx.p]
		switch {
		case isWSByte(c):
			lx.p++
		case c == '%':
			for lx.p < len(d) && d[lx.p] != '\n' && d[lx.p] != '\r' {
				lx.p++
			}
		case c == '(':
			return operand{kind: 's', s: lx.literal()}, true
		case c == '<' && lx.p+1 < len(d) && d[lx.p+1] == '<':
			lx.p += 2
			level := 1
			for lx.p < len(d) && level > 0 {
				switch {
				case d[lx.p] == '(':
					lx.literal()
				case d[lx.p] == '<' && lx.p+1 < len(d) && d[lx.p+1] == '<':
					level++
					lx.p += 2
				case d[lx.p] == '>' && lx.p+1 < len(d) && d[lx.p+1] == '>':
					level--
					lx.p += 2
				default:
					lx.p++
				}
			}
			return operand{kind: 'd'}, true
		case c == '<':
			lx.p++
			var out []byte
			hi := -1
			for lx.p < len(d) && d[lx.p] != '>' {
				if v := hexVal(d[lx.p]); v >= 0 {
					if hi < 0 {
						hi = v
					} else {
						out = append(out, byte(hi<<4|v))
						hi = -1
					}
				}
				lx.p++
			}
			if hi >= 0 {
				out = append(out, byte(hi<<4))
			}
			lx.p++
			return operand{kind: 's', s: out}, true
		case c == '[':
			lx.p++
			arr := []operand{}
			for depth < 8 {
				for lx.p < len(d) && isWSByte(d[lx.p]) {
					lx.p++
				}
				if lx.p >= len(d) {
					break
				}
				if d[lx.p] == ']' {
					lx.p++
					break
				}
				op, ok := lx.next(depth + 1)
				if !ok {
					break
				}
				if op.kind != 'o' && len(arr) < 1<<20 {
					arr = append(arr, op)
				}
			}
			return operand{kind: 'a', arr: arr}, true
		case c == ']' || c == ')' || c == '>' || c == '{' || c == '}':
			lx.p++
		case c == '/':
			s := lx.p + 1
			lx.p++
			for lx.p < len(d) && !isWSByte(d[lx.p]) && !isDelimByte(d[lx.p]) {
				lx.p++
			}
			return operand{kind: '/', s: d[s:lx.p]}, true
		default:
			s := lx.p
			for lx.p < len(d) && !isWSByte(d[lx.p]) && !isDelimByte(d[lx.p]) {
				lx.p++
			}
			tok := string(d[s:lx.p])
			if f, ok := parseNum(tok); ok {
				return operand{kind: 'n', num: f}, true
			}
			return operand{kind: 'o', s: []byte(tok)}, true
		}
	}
	return operand{}, false
}

// literal reads a string in parentheses, at the opening one.
func (lx *lexer) literal() []byte {
	d := lx.d
	lx.p++
	level := 1
	var out []byte
	for lx.p < len(d) {
		c := d[lx.p]
		lx.p++
		switch c {
		case '\\':
			if lx.p >= len(d) {
				return out
			}
			e := d[lx.p]
			lx.p++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, 8)
			case 'f':
				out = append(out, 12)
			case '\r':
				if lx.p < len(d) && d[lx.p] == '\n' {
					lx.p++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && lx.p < len(d) && d[lx.p] >= '0' && d[lx.p] <= '7'; k++ {
						v = v*8 + int(d[lx.p]-'0')
						lx.p++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		case '(':
			level++
			out = append(out, c)
		case ')':
			level--
			if level == 0 {
				return out
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// --- Fonts ------------------------------------------------------------------------

func dictVal(pd *pdftool.Document, v pdftool.Value, key string) (pdftool.Value, error) {
	e, ok := v.Get(key)
	if !ok {
		return pdftool.Value{Kind: pdftool.KindNull}, nil
	}
	return pd.Resolve(e)
}

func numOf(v pdftool.Value) (float64, bool) {
	switch v.Kind {
	case pdftool.KindInt:
		return float64(v.Int), true
	case pdftool.KindReal:
		return parseNum(v.Real)
	}
	return 0, false
}

// parseCMap reads the bfchar and bfrange parts of a ToUnicode map.
func parseCMap(data []byte, m map[int]string) (codeBytes int) {
	lx := &lexer{d: data}
	var prev []operand
	budget := maxCMapBudget - len(m)
	hexText := func(b []byte) string {
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		}
		return string(utf16.Decode(u))
	}
	val := func(b []byte) int {
		if len(b) > 4 {
			return -1
		}
		v := 0
		for _, c := range b {
			v = v<<8 | int(c)
		}
		return v
	}
	mode := ""
	for {
		op, ok := lx.next(0)
		if !ok {
			break
		}
		if op.kind == 'o' {
			switch string(op.s) {
			case "beginbfchar":
				mode, prev = "char", nil
			case "beginbfrange":
				mode, prev = "range", nil
			case "begincodespacerange":
				mode, prev = "space", nil
			case "endbfchar", "endbfrange", "endcodespacerange":
				mode, prev = "", nil
			}
			continue
		}
		prev = append(prev, op)
		switch {
		case mode == "space" && len(prev) == 2:
			if prev[0].kind == 's' && codeBytes == 0 {
				codeBytes = len(prev[0].s)
			}
			prev = nil
		case mode == "char" && len(prev) == 2:
			if prev[0].kind == 's' && prev[1].kind == 's' && budget > 0 {
				m[val(prev[0].s)] = hexText(prev[1].s)
				budget--
			}
			prev = nil
		case mode == "range" && len(prev) == 3:
			if prev[0].kind == 's' && prev[1].kind == 's' {
				lo, hi := val(prev[0].s), val(prev[1].s)
				switch prev[2].kind {
				case 's':
					base := []rune(hexText(prev[2].s))
					for c := lo; c <= hi && budget > 0 && len(base) > 0; c++ {
						r := append([]rune(nil), base...)
						r[len(r)-1] += rune(c - lo)
						m[c] = string(r)
						budget--
					}
				case 'a':
					for i, e := range prev[2].arr {
						if lo+i > hi || budget <= 0 {
							break
						}
						if e.kind == 's' {
							m[lo+i] = hexText(e.s)
							budget--
						}
					}
				}
			}
			prev = nil
		}
	}
	return codeBytes
}

var macRoman = []rune("ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»…\u00a0ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔ\uF8FFÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ")

func glyphRune(name string) (string, bool) {
	if r, ok := glyphNames[name]; ok {
		return string(r), true
	}
	if strings.HasPrefix(name, "uni") && len(name) >= 7 {
		v := 0
		for i := 3; i < 7; i++ {
			h := hexVal(name[i])
			if h < 0 {
				return "", false
			}
			v = v<<4 | h
		}
		return string(rune(v)), true
	}
	return "", false
}

type interp struct {
	pd      *pdftool.Document
	items   []pItem
	fonts   map[int]*pdfFont
	forms   int
	chars   int
	images  int
	unknown bool
	broken  bool
	err     error
}

func (it *interp) loadFont(fv pdftool.Value) (*pdfFont, error) {
	pd := it.pd
	f := &pdfFont{missing: 0}
	sub, err := dictVal(pd, fv, "Subtype")
	if err != nil {
		return nil, err
	}
	base, err := dictVal(pd, fv, "BaseFont")
	if err != nil {
		return nil, err
	}
	name := strings.ToLower(base.Name)
	if i := strings.IndexByte(name, '+'); i == 6 {
		name = name[7:]
	}
	desc := fv
	if sub.Kind == pdftool.KindName && sub.Name == "Type0" {
		f.two = true
		da, err := dictVal(pd, fv, "DescendantFonts")
		if err != nil {
			return nil, err
		}
		if da.Kind == pdftool.KindArray && len(da.Array) > 0 {
			d0, err := pd.Resolve(da.Array[0])
			if err != nil {
				return nil, err
			}
			if d0.Kind == pdftool.KindDict {
				desc = d0
				f.dw = 1000
				if dw, err := dictVal(pd, d0, "DW"); err == nil {
					if n, ok := numOf(dw); ok {
						f.dw = int(n)
					}
				}
				if w, err := dictVal(pd, d0, "W"); err == nil && w.Kind == pdftool.KindArray {
					f.widths = map[int]int{}
					f.hasW = true
					arr := w.Array
				widths:
					for i := 0; i < len(arr) && len(f.widths) < 65536; {
						a, err := pd.Resolve(arr[i])
						if err != nil {
							return nil, err
						}
						c, ok := numOf(a)
						if !ok || i+1 >= len(arr) {
							break
						}
						nx, err := pd.Resolve(arr[i+1])
						if err != nil {
							return nil, err
						}
						switch {
						case nx.Kind == pdftool.KindArray:
							for k, e := range nx.Array {
								ev, err := pd.Resolve(e)
								if err != nil {
									return nil, err
								}
								if n, ok := numOf(ev); ok && len(f.widths) < 65536 {
									f.widths[int(c)+k] = int(n)
								}
							}
							i += 2
						case i+2 < len(arr):
							hiV, _ := numOf(nx)
							wv, err := pd.Resolve(arr[i+2])
							if err != nil {
								return nil, err
							}
							if n, ok := numOf(wv); ok {
								for k := int(c); k <= int(hiV) && k-int(c) < 65536 && len(f.widths) < 65536; k++ {
									f.widths[k] = int(n)
								}
							}
							i += 3
						default:
							break widths
						}
					}
				}
			}
		}
	} else {
		if w, err := dictVal(pd, fv, "Widths"); err == nil && w.Kind == pdftool.KindArray {
			fc := 0
			if v, err := dictVal(pd, fv, "FirstChar"); err == nil {
				if n, ok := numOf(v); ok {
					fc = int(n)
				}
			}
			f.widths = map[int]int{}
			f.hasW = true
			for i, e := range w.Array {
				if i > 1024 {
					break
				}
				ev, err := pd.Resolve(e)
				if err != nil {
					return nil, err
				}
				if n, ok := numOf(ev); ok {
					f.widths[fc+i] = int(n)
				}
			}
		}
	}
	// Flags and names.
	flags := 0
	if fd, err := dictVal(pd, desc, "FontDescriptor"); err == nil && fd.Kind == pdftool.KindDict {
		if fl, err := dictVal(pd, fd, "Flags"); err == nil {
			if n, ok := numOf(fl); ok {
				flags = int(n)
			}
		}
		if mw, err := dictVal(pd, fd, "MissingWidth"); err == nil {
			if n, ok := numOf(mw); ok {
				f.missing = int(n)
			}
		}
		if fn, err := dictVal(pd, fd, "FontName"); err == nil && name == "" {
			name = strings.ToLower(fn.Name)
		}
	}
	f.bold = strings.Contains(name, "bold") || strings.Contains(name, "black") || strings.Contains(name, "heavy") || strings.Contains(name, "semibold")
	f.italic = strings.Contains(name, "italic") || strings.Contains(name, "oblique") || flags&64 != 0
	f.mono = strings.Contains(name, "courier") || strings.Contains(name, "mono") || strings.Contains(name, "consolas") || strings.Contains(name, "menlo") || strings.Contains(name, "typewriter") || flags&1 != 0
	f.face = faceIndex(f.mono, f.bold, f.italic)

	// ToUnicode.
	f.toUni = map[int]string{}
	codeBytes := 0
	if tu, err := dictVal(pd, fv, "ToUnicode"); err == nil && tu.Kind == pdftool.KindStream {
		if data, err := pd.DecodeStream(tu); err == nil {
			codeBytes = parseCMap(data, f.toUni)
		}
	}
	if f.two && codeBytes == 1 {
		f.two = false
	}
	// Encoding of a simple font.
	if !f.two {
		for c := range 256 {
			switch {
			case c < 0x80:
				f.enc[c] = string(rune(c))
			default:
				f.enc[c] = string(winAnsiRune(c))
			}
		}
		if ev, err := dictVal(pd, fv, "Encoding"); err == nil {
			baseName := ""
			switch ev.Kind {
			case pdftool.KindName:
				baseName = ev.Name
			case pdftool.KindDict:
				if b, err := dictVal(pd, ev, "BaseEncoding"); err == nil {
					baseName = b.Name
				}
			}
			if baseName == "MacRomanEncoding" {
				for c := 0x80; c < 256; c++ {
					f.enc[c] = string(macRoman[c-0x80])
				}
			}
			if ev.Kind == pdftool.KindDict {
				if diffs, err := dictVal(pd, ev, "Differences"); err == nil && diffs.Kind == pdftool.KindArray {
					code := 0
					for i, e := range diffs.Array {
						if i > 1024 {
							break
						}
						e, err = pd.Resolve(e)
						if err != nil {
							return nil, err
						}
						if n, ok := numOf(e); ok {
							code = int(n)
						} else if e.Kind == pdftool.KindName {
							if code >= 0 && code < 256 {
								if s, ok := glyphRune(e.Name); ok {
									f.enc[code] = s
								} else {
									f.enc[code] = "\uFFFD"
								}
							}
							code++
						}
					}
				}
			}
		}
	}
	return f, nil
}

// width gives the width of a code in thousandths of the font size.
func (f *pdfFont) width(code int) int {
	if f.hasW {
		if w, ok := f.widths[code]; ok {
			return w
		}
		if f.two {
			return f.dw
		}
		return f.missing
	}
	if f.two {
		return f.dw
	}
	if f.mono {
		return 600
	}
	c := code
	if r := []rune(f.enc[code&255]); len(r) == 1 {
		if wc, ok := winAnsiCode(r[0]); ok {
			c = wc
		}
	}
	return helvWidth(c, f.bold)
}

// decode splits a string of a show operator into codes, with their text and width.
func (f *pdfFont) decode(s []byte, fn func(code int, text string, w int, single bool)) {
	if f.two {
		for i := 0; i+1 < len(s); i += 2 {
			code := int(s[i])<<8 | int(s[i+1])
			text, ok := f.toUni[code]
			if !ok {
				text = "\uFFFD"
				f.unknown = true
			}
			fn(code, text, f.width(code), false)
		}
		return
	}
	for _, b := range s {
		code := int(b)
		text, ok := f.toUni[code]
		if !ok {
			text = f.enc[code]
		}
		if text == "\uFFFD" {
			f.unknown = true
		}
		fn(code, text, f.width(code), true)
	}
}

// --- The interpreter -----------------------------------------------------------------

type pItem struct {
	x, y, w, size float64
	text          string
	bold, italic  bool
	mono          bool
}

type gstate struct {
	ctm        [6]float64
	font       *pdfFont
	size       float64
	tc, tw, th float64
	tl         float64
}

func mul(a, b [6]float64) [6]float64 {
	return [6]float64{
		float64(a[0]*b[0]) + float64(a[1]*b[2]),
		float64(a[0]*b[1]) + float64(a[1]*b[3]),
		float64(a[2]*b[0]) + float64(a[3]*b[2]),
		float64(a[2]*b[1]) + float64(a[3]*b[3]),
		float64(a[4]*b[0]) + float64(a[5]*b[2]) + b[4],
		float64(a[4]*b[1]) + float64(a[5]*b[3]) + b[5],
	}
}

func roundTo(x, places float64) float64 { return math.Floor(float64(x*places)+0.5) / places }

// run interprets a content stream with the resources it uses.
func (it *interp) run(content []byte, res pdftool.Value, ctm [6]float64, depth int, active map[int]bool) {
	if it.err != nil {
		return
	}
	pd := it.pd
	lx := &lexer{d: content}
	gs := gstate{ctm: ctm, th: 1}
	var stack []gstate
	tm := [6]float64{1, 0, 0, 1, 0, 0}
	tlm := tm
	var args []operand

	fontDict, _ := dictVal(pd, res, "Font")
	xobjs, _ := dictVal(pd, res, "XObject")

	show := func(parts []operand) {
		if gs.font == nil {
			return
		}
		m := mul(tm, gs.ctm)
		x, y := m[4], m[5]
		if absf(m[1]) > absf(m[0]) {
			// Text that runs up or down the page is not read.
			return
		}
		sy := math.Sqrt(float64(m[2]*m[2]) + float64(m[3]*m[3]))
		size := roundTo(float64(gs.size*sy), 100)
		var text strings.Builder
		tx := 0.0
		for _, p := range parts {
			if p.kind == 'n' {
				tx -= float64(p.num/1000*gs.size) * gs.th
				if p.num <= -180 && text.Len() > 0 && !strings.HasSuffix(text.String(), " ") {
					text.WriteByte(' ')
				}
				continue
			}
			gs.font.decode(p.s, func(code int, t string, w int, single bool) {
				text.WriteString(t)
				adv := float64(float64(w)/1000*gs.size) + gs.tc
				if single && code == 32 {
					adv += gs.tw
				}
				tx += float64(adv * gs.th)
			})
		}
		tm[4] = float64(tx*tm[0]) + tm[4]
		tm[5] = float64(tx*tm[1]) + tm[5]
		e := mul(tm, gs.ctm)
		s := text.String()
		w := absf(e[4] - x)
		if s == "" || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(size) || math.IsInf(size, 0) || math.IsNaN(w) || math.IsInf(w, 0) {
			return
		}
		it.chars += len(s)
		if len(it.items) >= maxPDFItems || it.chars > maxPDFChars {
			it.err = ErrTooLarge
			return
		}
		it.items = append(it.items, pItem{x: x, y: y, w: w, size: size, text: s, bold: gs.font.bold, italic: gs.font.italic, mono: gs.font.mono})
	}
	newline := func() {
		tlm = mul([6]float64{1, 0, 0, 1, 0, -gs.tl}, tlm)
		tm = tlm
	}

	for it.err == nil {
		op, ok := lx.next(0)
		if !ok {
			break
		}
		if op.kind != 'o' {
			if len(args) < 64 {
				args = append(args, op)
			}
			continue
		}
		name := string(op.s)
		n := func(i int) float64 {
			if i < len(args) && args[i].kind == 'n' {
				return args[i].num
			}
			return 0
		}
		switch name {
		case "q":
			if len(stack) < 256 {
				stack = append(stack, gs)
			}
		case "Q":
			if len(stack) > 0 {
				gs = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case "cm":
			if len(args) >= 6 {
				gs.ctm = mul([6]float64{n(0), n(1), n(2), n(3), n(4), n(5)}, gs.ctm)
			}
		case "BT":
			tm = [6]float64{1, 0, 0, 1, 0, 0}
			tlm = tm
		case "Tf":
			if len(args) >= 2 && args[0].kind == '/' {
				gs.size = n(1)
				gs.font = nil
				fe, ok := fontDict.Get(string(args[0].s))
				if ok {
					key := -1
					if fe.Kind == pdftool.KindRef {
						key = fe.ObjNum
					}
					if f, cached := it.fonts[key]; cached && key >= 0 {
						gs.font = f
					} else {
						fv, err := pd.Resolve(fe)
						if err != nil {
							it.err = ErrCorrupt
						} else if fv.Kind == pdftool.KindDict {
							f, err := it.loadFont(fv)
							if err != nil {
								it.err = ErrCorrupt
							} else {
								gs.font = f
								if key >= 0 {
									it.fonts[key] = f
								}
							}
						}
					}
				}
			}
		case "Tc":
			gs.tc = n(0)
		case "Tw":
			gs.tw = n(0)
		case "Tz":
			gs.th = n(0) / 100
		case "TL":
			gs.tl = n(0)
		case "Td":
			tlm = mul([6]float64{1, 0, 0, 1, n(0), n(1)}, tlm)
			tm = tlm
		case "TD":
			gs.tl = -n(1)
			tlm = mul([6]float64{1, 0, 0, 1, n(0), n(1)}, tlm)
			tm = tlm
		case "Tm":
			if len(args) >= 6 {
				tm = [6]float64{n(0), n(1), n(2), n(3), n(4), n(5)}
				tlm = tm
			}
		case "T*":
			newline()
		case "Tj":
			if len(args) > 0 && args[0].kind == 's' {
				show(args[:1])
			}
		case "'":
			newline()
			if len(args) > 0 && args[0].kind == 's' {
				show(args[:1])
			}
		case "\"":
			if len(args) >= 3 {
				gs.tw, gs.tc = n(0), n(1)
				newline()
				if args[2].kind == 's' {
					show(args[2:3])
				}
			}
		case "TJ":
			if len(args) > 0 && args[0].kind == 'a' {
				show(args[0].arr)
			}
		case "BI":
			// An inline picture: skip to its end.
			it.images++
			for lx.p < len(content) {
				e := bytes.Index(content[lx.p:], []byte("EI"))
				if e < 0 {
					lx.p = len(content)
					break
				}
				at := lx.p + e
				if (at == 0 || isWSByte(content[at-1])) && (at+2 >= len(content) || isWSByte(content[at+2])) {
					lx.p = at + 2
					break
				}
				lx.p = at + 2
			}
		case "Do":
			if len(args) > 0 && args[0].kind == '/' {
				it.xobject(string(args[0].s), xobjs, res, gs.ctm, depth, active)
			}
		}
		args = args[:0]
	}
}

func absf(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func (it *interp) xobject(name string, xobjs, res pdftool.Value, ctm [6]float64, depth int, active map[int]bool) {
	pd := it.pd
	xe, ok := xobjs.Get(name)
	if !ok {
		return
	}
	objNum := -1
	if xe.Kind == pdftool.KindRef {
		objNum = xe.ObjNum
	}
	xv, err := pd.Resolve(xe)
	if err != nil {
		it.err = ErrCorrupt
		return
	}
	if xv.Kind != pdftool.KindStream {
		return
	}
	sub, _ := dictVal(pd, xv, "Subtype")
	if sub.Name == "Image" {
		it.images++
		return
	}
	if sub.Name != "Form" {
		return
	}
	if depth >= maxPDFDepth || it.forms >= maxPDFForms || (objNum >= 0 && active[objNum]) {
		it.broken = true
		return
	}
	data, err := pd.DecodeStream(xv)
	if err != nil {
		it.broken = true
		return
	}
	it.forms++
	m := [6]float64{1, 0, 0, 1, 0, 0}
	if mv, err := dictVal(pd, xv, "Matrix"); err == nil && mv.Kind == pdftool.KindArray && len(mv.Array) == 6 {
		for i, e := range mv.Array {
			ev, err := pd.Resolve(e)
			if err != nil {
				it.err = ErrCorrupt
				return
			}
			m[i], _ = numOf(ev)
		}
	}
	fres := res
	if r, err := dictVal(pd, xv, "Resources"); err == nil && r.Kind == pdftool.KindDict {
		fres = r
	}
	if objNum >= 0 {
		active[objNum] = true
		defer delete(active, objNum)
	}
	it.run(data, fres, mul(m, ctm), depth+1, active)
}
