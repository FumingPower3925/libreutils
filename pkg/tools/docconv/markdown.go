package docconv

import (
	"bytes"
	"encoding/base64"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// --- Reading -------------------------------------------------------------------

var (
	reFence     = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})[ \t]*([^`\\s]*)[^`]*$")
	reATX       = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)
	reRule      = regexp.MustCompile(`^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	reQuote     = regexp.MustCompile(`^ {0,3}>`)
	reItem      = regexp.MustCompile(`^( {0,3})([-+*]|[0-9]{1,9}[.)])(?:([ \t]+)(.*)|$)`)
	reSetext    = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
	reSeparator = regexp.MustCompile(`^[ \t]*\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
	reEntity    = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,8});`)
	reTag       = regexp.MustCompile(`^<(/?)([A-Za-z][A-Za-z0-9]*)(?:[ \t\n][^<>]*)?(/?)>`)
	reAutolink  = regexp.MustCompile(`^<((?:https?|mailto|tel):[^\s<>]+)>`)
	reDataURI   = regexp.MustCompile(`^data:image/(png|jpeg);base64,([A-Za-z0-9+/]+={0,2})$`)
)

type mdReader struct {
	doc     *Document
	blocks  int
	images  int
	imgSize int
	inlined int
}

const ws = " \t\n\r\f\v\u00a0\u0085\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"

func isWS(r rune) bool { return strings.ContainsRune(ws, r) }

func isPunct(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// ParseMarkdown reads Markdown, with tables, fenced code and the inline forms
// of CommonMark. Raw HTML is reduced to its text.
func ParseMarkdown(text string) (*Document, error) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	fence := ""
	for i, l := range lines {
		// A fenced block keeps its tabs; elsewhere the tabs that start a line
		// are four spaces.
		if fence != "" {
			if t := strings.TrimSpace(l); strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if fm := reFence.FindStringSubmatch(l); fm != nil {
			fence = fm[1]
			continue
		}
		j := 0
		for j < len(l) && l[j] == '\t' {
			j++
		}
		if j > 0 {
			lines[i] = strings.Repeat("    ", j) + l[j:]
		}
	}
	r := &mdReader{doc: &Document{}}
	blocks, err := r.parse(lines, 0)
	if err != nil {
		return nil, err
	}
	r.doc.Blocks = blocks
	if r.inlined > 0 {
		r.doc.note("Pictures inside a line of text, and pictures that are not embedded PNG or JPEG data, were reduced to their description.")
	}
	if len(blocks) == 0 {
		return nil, ErrEmpty
	}
	return r.doc, nil
}

func indentOf(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

func isBlank(line string) bool { return strings.TrimSpace(line) == "" }

// startsBlock says whether a line could start a block that interrupts a paragraph.
func startsBlock(line string) bool {
	if reFence.MatchString(line) || reATX.MatchString(line) || reRule.MatchString(line) || reQuote.MatchString(line) {
		return true
	}
	if m := reItem.FindStringSubmatch(line); len(m) > 4 && m[4] != "" {
		return m[2] == "-" || m[2] == "+" || m[2] == "*" || strings.HasPrefix(m[2], "1")
	}
	return false
}

func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			cur.WriteString(`\|`)
			i++
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	if rest := strings.TrimSpace(cur.String()); rest != "" || len(cells) == 0 {
		cells = append(cells, rest)
	}
	return cells
}

func (r *mdReader) add(out *[]Block, b Block) error {
	if r.blocks++; r.blocks > MaxBlocks {
		return tooLarge("blocks", MaxBlocks)
	}
	*out = append(*out, b)
	return nil
}

func (r *mdReader) parse(lines []string, depth int) ([]Block, error) {
	var out []Block
	i := 0
	for i < len(lines) {
		line := lines[i]
		if isBlank(line) {
			i++
			continue
		}
		// Comments.
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "<!--") {
			for i < len(lines) && !strings.Contains(lines[i], "-->") {
				i++
			}
			i++
			continue
		}
		if m := reFence.FindStringSubmatch(line); m != nil {
			fence, lang := m[1], m[2]
			i++
			var body []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" && len(t) >= len(fence) {
					i++
					break
				}
				body = append(body, lines[i])
				i++
			}
			// The fence may be indented: its indent goes from the lines too.
			if n := indentOf(line); n > 0 {
				for k, b := range body {
					body[k] = strings.TrimPrefix(b, strings.Repeat(" ", min(n, indentOf(b))))
				}
			}
			if err := r.add(&out, Block{Kind: Code, Text: strings.Join(body, "\n"), Lang: lang}); err != nil {
				return nil, err
			}
			continue
		}
		if m := reATX.FindStringSubmatch(line); m != nil {
			inl := r.inline(m[2])
			if !blank(inl) {
				if err := r.add(&out, Block{Kind: Heading, Level: len(m[1]), Inlines: trimInlines(inl)}); err != nil {
					return nil, err
				}
			}
			i++
			continue
		}
		if reRule.MatchString(line) {
			if err := r.add(&out, Block{Kind: Rule}); err != nil {
				return nil, err
			}
			i++
			continue
		}
		if reQuote.MatchString(line) {
			var inner []string
			for i < len(lines) && !isBlank(lines[i]) {
				l := lines[i]
				if reQuote.MatchString(l) {
					l = strings.TrimPrefix(strings.TrimLeft(l, " "), ">")
					l = strings.TrimPrefix(l, " ")
				} else if startsBlock(l) {
					break
				}
				inner = append(inner, l)
				i++
			}
			var children []Block
			if depth < MaxNest {
				var err error
				if children, err = r.parse(inner, depth+1); err != nil {
					return nil, err
				}
			} else {
				children = []Block{{Kind: Paragraph, Inlines: trimInlines(r.inline(strings.Join(inner, "\n")))}}
			}
			if err := r.add(&out, Block{Kind: Quote, Blocks: children}); err != nil {
				return nil, err
			}
			continue
		}
		if m := reItem.FindStringSubmatch(line); m != nil && !reRule.MatchString(line) {
			next, err := r.list(lines, i, depth, &out)
			if err != nil {
				return nil, err
			}
			i = next
			continue
		}
		if indentOf(line) >= 4 {
			var body []string
			for i < len(lines) && (indentOf(lines[i]) >= 4 || isBlank(lines[i])) {
				body = append(body, strings.TrimPrefix(lines[i], "    "))
				i++
			}
			for len(body) > 0 && isBlank(body[len(body)-1]) {
				body = body[:len(body)-1]
			}
			if err := r.add(&out, Block{Kind: Code, Text: strings.Join(body, "\n")}); err != nil {
				return nil, err
			}
			continue
		}
		// A table: a line with a pipe, and a separator row under it.
		if strings.Contains(line, "|") && i+1 < len(lines) && reSeparator.MatchString(lines[i+1]) && strings.Contains(lines[i+1], "-") {
			head := splitRow(line)
			if sep := splitRow(lines[i+1]); len(sep) == len(head) {
				t := Block{Kind: Table, Header: true}
				row := func(cells []string) {
					out := make([][]Inline, len(head))
					for k := range head {
						if k < len(cells) {
							out[k] = trimInlines(r.inline(strings.ReplaceAll(cells[k], `\|`, "|")))
						}
					}
					t.Rows = append(t.Rows, out)
				}
				row(head)
				i += 2
				for i < len(lines) && !isBlank(lines[i]) && strings.Contains(lines[i], "|") && len(t.Rows) < 100000 {
					row(splitRow(lines[i]))
					i++
				}
				if err := r.add(&out, t); err != nil {
					return nil, err
				}
				continue
			}
		}
		// A paragraph, or a setext heading.
		var para []string
		level := 0
		for i < len(lines) && !isBlank(lines[i]) {
			if len(para) > 0 {
				if m := reSetext.FindStringSubmatch(lines[i]); m != nil {
					level = 1
					if m[1][0] == '-' {
						level = 2
					}
					i++
					break
				}
				if startsBlock(lines[i]) || indentOf(lines[i]) < 4 && strings.Contains(lines[i], "|") && i+1 < len(lines) && reSeparator.MatchString(lines[i+1]) && strings.Contains(lines[i+1], "-") && strings.Contains(lines[i+1], "|") {
					break
				}
			}
			para = append(para, strings.TrimLeft(lines[i], " "))
			i++
		}
		text := strings.Join(para, "\n")
		if level > 0 {
			if err := r.add(&out, Block{Kind: Heading, Level: level, Inlines: trimInlines(r.inline(text))}); err != nil {
				return nil, err
			}
			continue
		}
		// A picture on a line of its own.
		if img, ok := r.lonePicture(text); ok {
			if err := r.add(&out, Block{Kind: Picture, Image: img}); err != nil {
				return nil, err
			}
			continue
		}
		inl := trimInlines(r.inline(text))
		if !blank(inl) {
			if err := r.add(&out, Block{Kind: Paragraph, Inlines: inl}); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

var reLonePic = regexp.MustCompile(`^!\[([^\]]*)\]\(([^()\s]+)(?:\s+"[^"]*")?\)$`)

func (r *mdReader) lonePicture(text string) (*Image, bool) {
	m := reLonePic.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return nil, false
	}
	return r.dataImage(m[2], m[1])
}

// dataImage reads a picture from a data: address.
func (r *mdReader) dataImage(src, alt string) (*Image, bool) {
	m := reDataURI.FindStringSubmatch(src)
	if len(m) < 3 || len(m[2]) > MaxImageBytes*4/3+8 || r.images >= MaxImages {
		return nil, false
	}
	data, err := base64.StdEncoding.DecodeString(m[2])
	if err != nil || r.imgSize+len(data) > MaxImageTotal {
		return nil, false
	}
	img, err := newImage(data, alt)
	if err != nil {
		return nil, false
	}
	r.images++
	r.imgSize += len(data)
	return img, true
}

// list reads one list, starting at line i, and returns the line after it.
func (r *mdReader) list(lines []string, i, depth int, out *[]Block) (int, error) {
	first := reItem.FindStringSubmatch(lines[i])
	ordered := first[2][0] >= '0' && first[2][0] <= '9'
	b := Block{Kind: Bullets}
	if ordered {
		b.Kind = Numbered
		b.Start, _ = strconv.Atoi(first[2][:len(first[2])-1])
		if b.Start == 1 {
			b.Start = 0
		}
	}
	for i < len(lines) {
		m := reItem.FindStringSubmatch(lines[i])
		if m == nil || reRule.MatchString(lines[i]) || (m[2][0] >= '0' && m[2][0] <= '9') != ordered {
			break
		}
		// The content of the item starts after the marker and its spaces.
		marker := len(m[1]) + len(m[2])
		gap := len(m[3])
		if gap > 4 || m[4] == "" {
			gap = 1
		}
		content := marker + gap
		item := []string{m[4]}
		if m[4] != "" && len(m[3]) > 4 {
			item = []string{strings.Repeat(" ", len(m[3])-1) + m[4]}
		}
		i++
		for i < len(lines) {
			l := lines[i]
			if isBlank(l) {
				// A blank line ends the item unless the next line goes on with it.
				j := i
				for j < len(lines) && isBlank(lines[j]) {
					j++
				}
				if j < len(lines) && indentOf(lines[j]) >= content {
					for ; i < j; i++ {
						item = append(item, "")
					}
					continue
				}
				break
			}
			if indentOf(l) >= content {
				item = append(item, l[content:])
				i++
				continue
			}
			// A lazy line continues a paragraph; anything else ends the item.
			if startsBlock(l) || reItem.MatchString(l) || len(item) == 0 || isBlank(item[len(item)-1]) {
				break
			}
			item = append(item, strings.TrimLeft(l, " "))
			i++
		}
		var blocks []Block
		if depth < MaxNest {
			var err error
			if blocks, err = r.parse(item, depth+1); err != nil {
				return 0, err
			}
		} else if text := strings.Join(item, "\n"); !isBlank(text) {
			blocks = []Block{{Kind: Paragraph, Inlines: trimInlines(r.inline(text))}}
		}
		b.Items = append(b.Items, blocks)
		if r.blocks += len(blocks) + 1; r.blocks > MaxBlocks {
			return 0, tooLarge("blocks", MaxBlocks)
		}
		// Blank lines between items.
		j := i
		for j < len(lines) && isBlank(lines[j]) {
			j++
		}
		if j < len(lines) && j > i {
			if m2 := reItem.FindStringSubmatch(lines[j]); m2 != nil && !reRule.MatchString(lines[j]) && (m2[2][0] >= '0' && m2[2][0] <= '9') == ordered && indentOf(lines[j]) < content {
				i = j
			}
		}
	}
	*out = append(*out, b)
	return i, nil
}

// --- Inline text -----------------------------------------------------------------

type mdNode struct {
	text      string // text, or the literal left of a delimiter run
	inlines   []Inline
	ch        byte
	count     int
	orig      int
	open, cls bool
	opens     [2]int // strong and emphasis regions opened here
	closes    [2]int
	underline int // +1 opens, -1 closes
	atom      bool
}

const asciiPunct = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// inline reads the inline forms of a run of text.
func (r *mdReader) inline(text string) []Inline {
	return r.inlineIn(text, Inline{}, 0)
}

func (r *mdReader) inlineIn(text string, base Inline, depth int) []Inline {
	var nodes []mdNode
	var lit bytes.Buffer
	// What the scans for links may read in all, so that text made of
	// brackets that never close cannot make reading quadratic. Past it, a
	// bracket is text.
	budget := 16*len(text) + 1024
	flush := func() {
		if lit.Len() > 0 {
			nodes = append(nodes, mdNode{text: lit.String()})
			lit.Reset()
		}
	}
	prevRune := func(i int) rune {
		if i == 0 {
			return ' '
		}
		c, _ := utf8.DecodeLastRuneInString(text[:i])
		return c
	}
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == '\\' && i+1 < len(text) && text[i+1] == '\n':
			lit.WriteByte('\n')
			i += 2
			for i < len(text) && text[i] == ' ' {
				i++
			}
		case c == '\\' && i+1 < len(text) && strings.IndexByte(asciiPunct, text[i+1]) >= 0:
			lit.WriteByte(text[i+1])
			i += 2
		case c == '\n':
			// Two spaces before it make a hard break; otherwise it is a space.
			b := lit.Bytes()
			n := len(b)
			for n > 0 && b[n-1] == ' ' {
				n--
			}
			spaces := len(b) - n
			lit.Truncate(n)
			if spaces >= 2 {
				lit.WriteByte('\n')
			} else {
				lit.WriteByte(' ')
			}
			i++
			for i < len(text) && text[i] == ' ' {
				i++
			}
		case c == '&':
			if m := reEntity.FindString(text[i:]); m != "" {
				if s, ok := decodeEntity(m); ok {
					lit.WriteString(s)
					i += len(m)
					continue
				}
			}
			lit.WriteByte(c)
			i++
		case c == '`':
			n := 0
			for i+n < len(text) && text[i+n] == '`' {
				n++
			}
			end := -1
			for j := i + n; j < len(text); {
				k := strings.IndexByte(text[j:], '`')
				if k < 0 {
					break
				}
				k += j
				m := 0
				for k+m < len(text) && text[k+m] == '`' {
					m++
				}
				if m == n {
					end = k
					break
				}
				j = k + m
			}
			if end < 0 {
				lit.WriteString(text[i : i+n])
				i += n
				continue
			}
			flush()
			code := strings.ReplaceAll(text[i+n:end], "\n", " ")
			if len(code) > 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != "" {
				code = code[1 : len(code)-1]
			}
			in := base
			in.Text, in.Code = code, true
			nodes = append(nodes, mdNode{inlines: []Inline{in}, atom: true})
			i = end + n
		case c == '<':
			if m := reAutolink.FindStringSubmatch(text[i:]); m != nil {
				flush()
				in := base
				in.Text, in.Link = m[1], safeLink(m[1])
				nodes = append(nodes, mdNode{inlines: []Inline{in}, atom: true})
				i += len(m[0])
				continue
			}
			if m := reTag.FindStringSubmatch(text[i:]); m != nil {
				flush()
				name := strings.ToLower(m[2])
				switch name {
				case "br":
					lit.WriteByte('\n')
				case "u", "ins":
					d := 1
					if m[1] == "/" {
						d = -1
					}
					nodes = append(nodes, mdNode{underline: d, atom: true})
				case "b", "strong", "i", "em":
					idx := 0
					if name == "i" || name == "em" {
						idx = 1
					}
					n := mdNode{atom: true}
					if m[1] == "/" {
						n.closes[idx] = 1
					} else {
						n.opens[idx] = 1
					}
					nodes = append(nodes, n)
				}
				i += len(m[0])
				r.doc.note("Raw HTML in the Markdown was reduced to its text.")
				continue
			}
			lit.WriteByte(c)
			i++
		case c == '!' && i+1 < len(text) && text[i+1] == '[' || c == '[':
			isImage := c == '!'
			start := i
			if isImage {
				i++
			}
			label, dest, end, ok := linkAt(text, i, &budget)
			if !ok {
				lit.WriteString(text[start : start+1])
				i = start + 1
				continue
			}
			flush()
			if isImage {
				r.inlined++
				in := base
				in.Text = label
				nodes = append(nodes, mdNode{inlines: []Inline{in}, atom: true})
			} else {
				link := safeLink(dest)
				var inner []Inline
				if depth < 8 {
					b := base
					b.Link = link
					inner = r.inlineIn(label, b, depth+1)
				} else {
					b := base
					b.Text = label
					inner = []Inline{b}
				}
				nodes = append(nodes, mdNode{inlines: inner, atom: true})
			}
			i = end
		case c == '*' || c == '_' || c == '~':
			n := 0
			for i+n < len(text) && text[i+n] == c {
				n++
			}
			if c == '~' && n != 2 {
				lit.WriteString(text[i : i+n])
				i += n
				continue
			}
			flush()
			nextR, _ := utf8.DecodeRuneInString(text[i+n:])
			if i+n >= len(text) {
				nextR = ' '
			}
			pr := prevRune(i)
			left := !isWS(nextR) && (!isPunct(nextR) || isWS(pr) || isPunct(pr))
			right := !isWS(pr) && (!isPunct(pr) || isWS(nextR) || isPunct(nextR))
			node := mdNode{ch: c, count: n, orig: n}
			if c == '_' {
				node.open = left && (!right || isPunct(pr))
				node.cls = right && (!left || isPunct(nextR))
			} else {
				node.open, node.cls = left, right
			}
			nodes = append(nodes, node)
			i += n
		default:
			_, size := utf8.DecodeRuneInString(text[i:])
			lit.WriteString(text[i : i+size])
			i += size
		}
	}
	flush()
	resolveEmphasis(nodes)

	// Flatten the nodes into runs.
	var out []Inline
	bold, italic, under := 0, 0, 0
	emit := func(s string) {
		if s != "" {
			in := base
			in.Text = s
			in.Bold = in.Bold || bold > 0
			in.Italic = in.Italic || italic > 0
			in.Underline = in.Underline || under > 0
			out = append(out, in)
		}
	}
	for _, n := range nodes {
		switch {
		case n.atom && n.inlines != nil:
			for _, in := range n.inlines {
				in.Bold = in.Bold || bold > 0
				in.Italic = in.Italic || italic > 0
				in.Underline = in.Underline || under > 0
				out = append(out, in)
			}
		case n.atom:
			under = max(0, under+n.underline)
			bold = max(0, bold+n.opens[0]-n.closes[0])
			italic = max(0, italic+n.opens[1]-n.closes[1])
		case n.ch != 0:
			// The literal part of a closer comes after what it closes, and
			// that of an opener before what it opens.
			emit(strings.Repeat(string(n.ch), n.count))
			bold += n.opens[0] - n.closes[0]
			italic += n.opens[1] - n.closes[1]
		default:
			emit(n.text)
		}
	}
	return merge(out)
}

// decodeEntity decodes one entity, as found by reEntity.
func decodeEntity(e string) (string, bool) {
	body := e[1 : len(e)-1]
	if body[0] == '#' {
		var n uint64
		var err error
		if body[1] == 'x' || body[1] == 'X' {
			n, err = strconv.ParseUint(body[2:], 16, 32)
		} else {
			n, err = strconv.ParseUint(body[1:], 10, 32)
		}
		if err != nil || n == 0 || !utf8.ValidRune(rune(n)) {
			return "\uFFFD", true
		}
		return string(rune(n)), true
	}
	s, ok := namedEntities[body]
	return s, ok
}

// linkAt reads [label](destination "title") at text[i], which is a [. Every
// step it takes is paid from budget; when that is spent it finds no link.
func linkAt(text string, i int, budget *int) (label, dest string, end int, ok bool) {
	spend := func(n int) bool {
		*budget -= n
		return *budget >= 0
	}
	if !spend(1) {
		return "", "", 0, false
	}
	depth := 0
	j := i
	for ; j < len(text); j++ {
		if !spend(1) {
			return "", "", 0, false
		}
		switch text[j] {
		case '\\':
			j++
		case '`':
			n := 0
			for j+n < len(text) && text[j+n] == '`' {
				n++
			}
			if !spend(n) {
				return "", "", 0, false
			}
			if k := strings.Index(text[j+n:], strings.Repeat("`", n)); k >= 0 {
				if !spend(k + n) {
					return "", "", 0, false
				}
				j += n + k + n - 1
			} else {
				if !spend(len(text) - (j + n)) {
					return "", "", 0, false
				}
				j += n - 1
			}
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth == 0 {
			break
		}
	}
	if j >= len(text) || text[j] != ']' || j+1 >= len(text) || text[j+1] != '(' {
		return "", "", 0, false
	}
	label = text[i+1 : j]
	k := j + 2
	for k < len(text) && (text[k] == ' ' || text[k] == '\n') {
		if !spend(1) {
			return "", "", 0, false
		}
		k++
	}
	if k < len(text) && text[k] == '<' {
		e := strings.IndexByte(text[k:], '>')
		if e < 0 {
			spend(len(text) - k)
			return "", "", 0, false
		}
		if !spend(2*e) || strings.ContainsAny(text[k:k+e], "\n<") {
			return "", "", 0, false
		}
		dest = text[k+1 : k+e]
		k += e + 1
	} else {
		parens := 0
		s := k
	scan:
		for k < len(text) && text[k] != ' ' && text[k] != '\n' {
			if !spend(1) {
				return "", "", 0, false
			}
			switch {
			case text[k] == '\\' && k+1 < len(text):
				k++
			case text[k] == '(':
				parens++
			case text[k] == ')':
				if parens == 0 {
					break scan
				}
				parens--
			}
			k++
		}
		dest = text[s:k]
	}
	for k < len(text) && (text[k] == ' ' || text[k] == '\n') {
		if !spend(1) {
			return "", "", 0, false
		}
		k++
	}
	if k < len(text) && (text[k] == '"' || text[k] == '\'' || text[k] == '(') {
		closer := map[byte]byte{'"': '"', '\'': '\'', '(': ')'}[text[k]]
		e := strings.IndexByte(text[k+1:], closer)
		if e < 0 {
			spend(len(text) - k)
			return "", "", 0, false
		}
		if !spend(e) {
			return "", "", 0, false
		}
		k += e + 2
		for k < len(text) && (text[k] == ' ' || text[k] == '\n') {
			if !spend(1) {
				return "", "", 0, false
			}
			k++
		}
	}
	if k >= len(text) || text[k] != ')' {
		return "", "", 0, false
	}
	return label, strings.ReplaceAll(dest, `\`, ""), k + 1, true
}

// resolveEmphasis matches the delimiter runs: which pairs of them open and
// close strong text and emphasis, as CommonMark has it.
func resolveEmphasis(nodes []mdNode) {
	var stack []int
	for ci := range nodes {
		c := &nodes[ci]
		if c.ch == 0 || !c.cls {
			if c.ch != 0 && c.open {
				stack = append(stack, ci)
			}
			continue
		}
		for c.count > 0 && c.cls {
			found := -1
			for si := range slices.Backward(stack) {
				o := &nodes[stack[si]]
				if o.ch != c.ch || !o.open || o.count == 0 {
					continue
				}
				if (o.cls || c.open) && (o.orig+c.orig)%3 == 0 && (o.orig%3 != 0 || c.orig%3 != 0) {
					continue
				}
				if c.ch == '~' && (o.count != 2 || c.count != 2) {
					continue
				}
				found = si
				break
			}
			if found < 0 {
				break
			}
			o := &nodes[stack[found]]
			use := 1
			if c.ch == '~' {
				use = 2
			} else if o.count >= 2 && c.count >= 2 {
				use = 2
			}
			if c.ch != '~' {
				// An opener keeps its literal text outside what it opens.
				o.opens[2-use] += 1
				c.closes[2-use] += 1
			}
			o.count -= use
			c.count -= use
			// Whatever lies between is not matched.
			stack = stack[:found+1]
			if o.count == 0 {
				stack = stack[:found]
			}
		}
		if c.count > 0 && c.open {
			stack = append(stack, ci)
		}
	}
}

// namedEntities are the named character references the readers know.
var namedEntities = map[string]string{
	"amp": "&", "lt": "<", "gt": ">", "quot": "\"", "apos": "'", "nbsp": "\u00a0", "copy": "©", "reg": "®", "trade": "™",
	"hellip": "…", "mdash": "—", "ndash": "–", "lsquo": "‘", "rsquo": "’", "ldquo": "“", "rdquo": "”", "sbquo": "‚", "bdquo": "„",
	"bull": "•", "middot": "·", "laquo": "«", "raquo": "»", "euro": "€", "pound": "£", "yen": "¥", "cent": "¢", "sect": "§",
	"para": "¶", "deg": "°", "plusmn": "±", "times": "×", "divide": "÷", "frac12": "½", "frac14": "¼", "frac34": "¾",
	"larr": "←", "rarr": "→", "uarr": "↑", "darr": "↓", "harr": "↔", "hearts": "♥", "check": "✓", "dagger": "†", "Dagger": "‡",
	"permil": "‰", "prime": "′", "Prime": "″", "infin": "∞", "ne": "≠", "le": "≤", "ge": "≥", "micro": "µ", "iexcl": "¡", "iquest": "¿",
	"szlig": "ß", "agrave": "à", "aacute": "á", "acirc": "â", "atilde": "ã", "auml": "ä", "aring": "å", "aelig": "æ", "ccedil": "ç",
	"egrave": "è", "eacute": "é", "ecirc": "ê", "euml": "ë", "igrave": "ì", "iacute": "í", "icirc": "î", "iuml": "ï", "ntilde": "ñ",
	"ograve": "ò", "oacute": "ó", "ocirc": "ô", "otilde": "õ", "ouml": "ö", "oslash": "ø", "ugrave": "ù", "uacute": "ú", "ucirc": "û",
	"uuml": "ü", "yacute": "ý", "yuml": "ÿ", "Agrave": "À", "Aacute": "Á", "Acirc": "Â", "Atilde": "Ã", "Auml": "Ä", "Aring": "Å",
	"AElig": "Æ", "Ccedil": "Ç", "Egrave": "È", "Eacute": "É", "Ecirc": "Ê", "Euml": "Ë", "Igrave": "Ì", "Iacute": "Í", "Icirc": "Î",
	"Iuml": "Ï", "Ntilde": "Ñ", "Ograve": "Ò", "Oacute": "Ó", "Ocirc": "Ô", "Otilde": "Õ", "Ouml": "Ö", "Oslash": "Ø", "Ugrave": "Ù",
	"Uacute": "Ú", "Ucirc": "Û", "Uuml": "Ü", "Yacute": "Ý", "ensp": "\u2002", "emsp": "\u2003", "thinsp": "\u2009", "shy": "\u00ad",
}
