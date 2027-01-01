package docconv

import (
	"strconv"
	"strings"
)

// A small, forgiving HTML reader. It builds a tree of elements without ever
// running, fetching or trusting anything in them, and turns that into the
// document model. The script has the same reader, written the same way.

type hnode struct {
	tag      string // "" for text
	text     string
	attrs    map[string]string
	children []*hnode
}

var htmlVoid = map[string]bool{"br": true, "hr": true, "img": true, "meta": true, "link": true, "input": true, "area": true, "base": true, "col": true, "embed": true, "source": true, "track": true, "wbr": true, "param": true}

var htmlSkip = map[string]bool{"script": true, "style": true, "template": true, "svg": true, "math": true, "iframe": true, "object": true, "canvas": true, "audio": true, "video": true, "noscript": true, "select": true, "button": true, "textarea": true, "input": true, "datalist": true, "head": true}

var htmlRaw = map[string]bool{"script": true, "style": true, "textarea": true, "title": true}

const maxHTMLDepth = 200

// htmlCloses says which open elements a start tag closes.
func htmlCloses(open, tag string) bool {
	switch tag {
	case "li":
		return open == "li"
	case "dt", "dd":
		return open == "dt" || open == "dd"
	case "tr":
		return open == "tr" || open == "td" || open == "th"
	case "td", "th":
		return open == "td" || open == "th"
	case "thead", "tbody", "tfoot":
		return open == "thead" || open == "tbody" || open == "tfoot" || open == "tr" || open == "td" || open == "th"
	case "option":
		return open == "option"
	}
	if open == "p" {
		switch tag {
		case "p", "div", "ul", "ol", "dl", "table", "pre", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "section", "article", "aside", "header", "footer", "nav", "figure", "form", "fieldset", "address", "main":
			return true
		}
	}
	return false
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// decodeEntities replaces the character references of a text.
func decodeEntities(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '&' {
			if m := reEntity.FindString(s[i:]); m != "" {
				if d, ok := decodeEntity(m); ok {
					b.WriteString(d)
					i += len(m)
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// indexFold finds a lower-case ASCII word in a text, ignoring the case of the text.
func indexFold(s, word string) int {
	for i := 0; i+len(word) <= len(s); i++ {
		j := 0
		for j < len(word) {
			c := s[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != word[j] {
				break
			}
			j++
		}
		if j == len(word) {
			return i
		}
	}
	return -1
}

func parseHTMLTree(src string) (*hnode, error) {
	root := &hnode{tag: "#root"}
	stack := []*hnode{root}
	nodes := 0
	add := func(n *hnode) error {
		if nodes++; nodes > MaxNodes {
			return tooLarge("elements", MaxNodes)
		}
		top := stack[len(stack)-1]
		top.children = append(top.children, n)
		return nil
	}
	text := func(s string) error {
		if s == "" {
			return nil
		}
		return add(&hnode{text: decodeEntities(s)})
	}
	i := 0
	for i < len(src) {
		lt := strings.IndexByte(src[i:], '<')
		if lt < 0 {
			if err := text(src[i:]); err != nil {
				return nil, err
			}
			break
		}
		if lt > 0 {
			if err := text(src[i : i+lt]); err != nil {
				return nil, err
			}
			i += lt
		}
		rest := src[i:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			e := strings.Index(rest[4:], "-->")
			if e < 0 {
				i = len(src)
			} else {
				i += 4 + e + 3
			}
			continue
		case strings.HasPrefix(rest, "<!") || strings.HasPrefix(rest, "<?"):
			e := strings.IndexByte(rest, '>')
			if e < 0 {
				i = len(src)
			} else {
				i += e + 1
			}
			continue
		}
		closing := len(rest) > 1 && rest[1] == '/'
		p := 1
		if closing {
			p = 2
		}
		if p >= len(rest) || (rest[p] < 'A' || rest[p] > 'Z') && (rest[p] < 'a' || rest[p] > 'z') {
			if err := text("<"); err != nil {
				return nil, err
			}
			i++
			continue
		}
		q := p
		for q < len(rest) && !isSpaceByte(rest[q]) && rest[q] != '>' && rest[q] != '/' {
			q++
		}
		tag := strings.ToLower(rest[p:q])
		attrs := map[string]string{}
		selfClose := false
		// Attributes.
		for q < len(rest) && rest[q] != '>' {
			switch {
			case isSpaceByte(rest[q]):
				q++
			case rest[q] == '/':
				selfClose = true
				q++
			default:
				selfClose = false
				s := q
				for q < len(rest) && !isSpaceByte(rest[q]) && rest[q] != '=' && rest[q] != '>' && rest[q] != '/' {
					q++
				}
				name := strings.ToLower(rest[s:q])
				for q < len(rest) && isSpaceByte(rest[q]) {
					q++
				}
				val := ""
				if q < len(rest) && rest[q] == '=' {
					q++
					for q < len(rest) && isSpaceByte(rest[q]) {
						q++
					}
					if q < len(rest) && (rest[q] == '"' || rest[q] == '\'') {
						quote := rest[q]
						e := strings.IndexByte(rest[q+1:], quote)
						if e < 0 {
							val = rest[q+1:]
							q = len(rest)
						} else {
							val = rest[q+1 : q+1+e]
							q += e + 2
						}
					} else {
						s := q
						for q < len(rest) && !isSpaceByte(rest[q]) && rest[q] != '>' {
							q++
						}
						val = rest[s:q]
					}
				}
				if _, dup := attrs[name]; !dup && name != "" && len(attrs) < 64 {
					attrs[name] = decodeEntities(val)
				}
			}
		}
		if q >= len(rest) {
			// The tag never ends: the rest is text.
			if err := text(rest); err != nil {
				return nil, err
			}
			break
		}
		i += q + 1
		if closing {
			for k := len(stack) - 1; k > 0; k-- {
				if stack[k].tag == tag {
					stack = stack[:k]
					break
				}
			}
			continue
		}
		for len(stack) > 1 && htmlCloses(stack[len(stack)-1].tag, tag) {
			stack = stack[:len(stack)-1]
		}
		n := &hnode{tag: tag, attrs: attrs}
		if err := add(n); err != nil {
			return nil, err
		}
		if htmlRaw[tag] && !selfClose {
			// The content is text until the matching end tag.
			e := indexFold(src[i:], "</"+tag)
			if e < 0 {
				e = len(src) - i
			}
			if tag == "title" || tag == "textarea" {
				n.children = append(n.children, &hnode{text: decodeEntities(src[i : i+e])})
			}
			i += e
			if i < len(src) {
				if g := strings.IndexByte(src[i:], '>'); g >= 0 {
					i += g + 1
				} else {
					i = len(src)
				}
			}
			continue
		}
		if !htmlVoid[tag] && !selfClose && len(stack) < maxHTMLDepth {
			stack = append(stack, n)
		}
	}
	return root, nil
}

type htmlConv struct {
	r         *mdReader
	doc       *Document
	lastSpace bool
	unsafe    bool
}

type htmlStyle struct {
	bold, italic, underline, code bool
	link                          string
}

// ParseHTML reads an HTML document, or a fragment.
func ParseHTML(src string) (*Document, error) {
	root, err := parseHTMLTree(src)
	if err != nil {
		return nil, err
	}
	doc := &Document{}
	c := &htmlConv{r: &mdReader{doc: doc}, doc: doc}
	var find func(n *hnode)
	find = func(n *hnode) {
		for _, ch := range n.children {
			if ch.tag == "title" && doc.Title == "" {
				doc.Title = strings.TrimSpace(collapseSpace(textOf(ch)))
			}
			if ch.tag == "meta" && strings.EqualFold(ch.attrs["name"], "author") && doc.Author == "" {
				doc.Author = strings.TrimSpace(ch.attrs["content"])
			}
			if ch.tag != "" {
				find(ch)
			}
		}
	}
	find(root)
	var pend []Inline
	blocks, err := c.children(root, htmlStyle{}, &pend, 0)
	if err != nil {
		return nil, err
	}
	doc.Blocks = blocks
	doc.Blocks = append(doc.Blocks, c.flushPara(&pend)...)
	if c.r.inlined > 0 {
		doc.note("Pictures that are not embedded PNG or JPEG data were reduced to their description.")
	}
	if c.unsafe {
		doc.note("Links that do not start with http, https, mailto or tel were left out.")
	}
	if len(doc.Blocks) == 0 {
		return nil, ErrEmpty
	}
	return doc, nil
}

func textOf(n *hnode) string {
	if n.tag == "" {
		return n.text
	}
	var b strings.Builder
	for _, c := range n.children {
		b.WriteString(textOf(c))
	}
	return b.String()
}

func collapseSpace(s string) string {
	var b strings.Builder
	last := true
	for i := 0; i < len(s); i++ {
		if isSpaceByte(s[i]) {
			if !last {
				b.WriteByte(' ')
			}
			last = true
			continue
		}
		b.WriteByte(s[i])
		last = false
	}
	return b.String()
}

// flushPara turns the inline content that has collected into a paragraph.
func (c *htmlConv) flushPara(pend *[]Inline) []Block {
	inl := trimInlines(*pend)
	*pend = nil
	c.lastSpace = false
	if blank(inl) {
		return nil
	}
	return []Block{{Kind: Paragraph, Inlines: inl}}
}

var htmlContainers = map[string]bool{"div": true, "section": true, "article": true, "main": true, "header": true, "footer": true, "nav": true, "aside": true, "figure": true, "figcaption": true, "details": true, "summary": true, "form": true, "fieldset": true, "address": true, "body": true, "html": true, "dl": true, "dd": true, "dt": true, "center": true, "hgroup": true, "#root": true, "caption": true, "legend": true}

// children converts the children of an element; the inline content next to
// blocks goes into paragraphs.
func (c *htmlConv) children(n *hnode, st htmlStyle, pend *[]Inline, depth int) ([]Block, error) {
	var out []Block
	for _, ch := range n.children {
		bl, err := c.node(ch, st, pend, depth)
		if err != nil {
			return nil, err
		}
		out = append(out, bl...)
		if c.r.blocks+len(out) > MaxBlocks {
			return nil, tooLarge("blocks", MaxBlocks)
		}
	}
	return out, nil
}

func (c *htmlConv) addText(pend *[]Inline, s string, st htmlStyle) {
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' {
			if !c.lastSpace {
				b.WriteByte(' ')
			}
			c.lastSpace = true
			continue
		}
		b.WriteRune(r)
		c.lastSpace = false
	}
	if b.Len() > 0 {
		*pend = append(*pend, Inline{Text: b.String(), Bold: st.bold, Italic: st.italic, Underline: st.underline, Code: st.code, Link: st.link})
	}
}

func (c *htmlConv) node(n *hnode, st htmlStyle, pend *[]Inline, depth int) ([]Block, error) {
	if n.tag == "" {
		c.addText(pend, n.text, st)
		return nil, nil
	}
	if depth > MaxNest*4 {
		c.addText(pend, textOf(n), st)
		return nil, nil
	}
	tag := n.tag
	if htmlSkip[tag] {
		return nil, nil
	}
	block := func(make func() ([]Block, error)) ([]Block, error) {
		out := c.flushPara(pend)
		more, err := make()
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
		c.lastSpace = false
		return out, nil
	}
	switch tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return block(func() ([]Block, error) {
			var inl []Inline
			sub := htmlStyle{}
			c.lastSpace = false
			if err := c.inlineOnly(n, sub, &inl); err != nil {
				return nil, err
			}
			inl = trimInlines(inl)
			if blank(inl) {
				return nil, nil
			}
			return []Block{{Kind: Heading, Level: int(tag[1] - '0'), Inlines: inl}}, nil
		})
	case "p":
		out := c.flushPara(pend)
		bl, err := c.children(n, st, pend, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, bl...)
		out = append(out, c.flushPara(pend)...)
		return out, nil
	case "pre":
		return block(func() ([]Block, error) {
			text := strings.TrimPrefix(textOf(n), "\n")
			text = strings.TrimRight(text, "\n")
			lang := ""
			for _, ch := range n.children {
				if ch.tag == "code" {
					for cl := range strings.FieldsSeq(ch.attrs["class"]) {
						if name, ok := strings.CutPrefix(cl, "language-"); ok {
							lang = name
						}
					}
				}
			}
			if strings.TrimSpace(text) == "" {
				return nil, nil
			}
			return []Block{{Kind: Code, Text: strings.ReplaceAll(text, "\r\n", "\n"), Lang: cleanLang(lang)}}, nil
		})
	case "blockquote":
		return block(func() ([]Block, error) {
			var p2 []Inline
			inner, err := c.children(n, st, &p2, depth+1)
			if err != nil {
				return nil, err
			}
			inner = append(inner, c.flushPara(&p2)...)
			if len(inner) == 0 {
				return nil, nil
			}
			return []Block{{Kind: Quote, Blocks: inner}}, nil
		})
	case "ul", "ol":
		return block(func() ([]Block, error) {
			b := Block{Kind: Bullets}
			if tag == "ol" {
				b.Kind = Numbered
				if s, err := strconv.Atoi(strings.TrimSpace(n.attrs["start"])); err == nil && s > 0 && s < 1_000_000 {
					b.Start = s
				}
			}
			for _, li := range n.children {
				if li.tag != "li" {
					if li.tag == "ul" || li.tag == "ol" {
						// A list straight inside a list belongs to the item before it.
						var p2 []Inline
						nested, err := c.node(li, st, &p2, depth+1)
						if err != nil {
							return nil, err
						}
						if len(b.Items) > 0 {
							b.Items[len(b.Items)-1] = append(b.Items[len(b.Items)-1], nested...)
						} else {
							b.Items = append(b.Items, nested)
						}
					}
					continue
				}
				var p2 []Inline
				c.lastSpace = false
				item, err := c.children(li, st, &p2, depth+1)
				if err != nil {
					return nil, err
				}
				item = append(item, c.flushPara(&p2)...)
				b.Items = append(b.Items, item)
			}
			if len(b.Items) == 0 {
				return nil, nil
			}
			return []Block{b}, nil
		})
	case "table":
		return block(func() ([]Block, error) { return c.table(n) })
	case "hr":
		return block(func() ([]Block, error) { return []Block{{Kind: Rule}}, nil })
	case "br":
		if k := len(*pend); k > 0 {
			(*pend)[k-1].Text = strings.TrimRight((*pend)[k-1].Text, " ")
		}
		*pend = append(*pend, Inline{Text: "\n"})
		c.lastSpace = true
		return nil, nil
	case "img":
		alt := n.attrs["alt"]
		if img, ok := c.r.dataImage(strings.TrimSpace(n.attrs["src"]), alt); ok {
			out := c.flushPara(pend)
			return append(out, Block{Kind: Picture, Image: img}), nil
		}
		c.r.inlined++
		c.addText(pend, alt, st)
		return nil, nil
	}
	if htmlContainers[tag] {
		out := c.flushPara(pend)
		bl, err := c.children(n, st, pend, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, bl...)
		out = append(out, c.flushPara(pend)...)
		return out, nil
	}
	// Inline elements.
	s := st
	switch tag {
	case "b", "strong":
		s.bold = true
	case "i", "em", "cite", "dfn", "var", "address":
		s.italic = true
	case "u", "ins":
		s.underline = true
	case "code", "kbd", "samp", "tt":
		s.code = true
	case "a":
		if href, ok := n.attrs["href"]; ok {
			if l := safeLink(href); l != "" {
				s.link = l
			} else if strings.TrimSpace(href) != "" && !strings.HasPrefix(strings.TrimSpace(href), "#") {
				c.unsafe = true
			}
		}
	}
	return c.children(n, s, pend, depth+1)
}

// inlineOnly collects the text of an element, with block children flattened
// into it, separated by line breaks.
func (c *htmlConv) inlineOnly(n *hnode, st htmlStyle, out *[]Inline) error {
	for _, ch := range n.children {
		if ch.tag == "" {
			c.addText(out, ch.text, st)
			continue
		}
		if htmlSkip[ch.tag] {
			continue
		}
		s := st
		switch ch.tag {
		case "b", "strong":
			s.bold = true
		case "i", "em", "cite", "dfn", "var":
			s.italic = true
		case "u", "ins":
			s.underline = true
		case "code", "kbd", "samp", "tt":
			s.code = true
		case "a":
			if l := safeLink(ch.attrs["href"]); l != "" {
				s.link = l
			}
		case "br", "p", "div", "li", "ul", "ol", "tr":
			if k := len(*out); k > 0 && (*out)[k-1].Text != "\n" {
				(*out)[k-1].Text = strings.TrimRight((*out)[k-1].Text, " ")
				*out = append(*out, Inline{Text: "\n"})
			}
			c.lastSpace = true
		case "img":
			if alt := ch.attrs["alt"]; alt != "" {
				c.r.inlined++
				c.addText(out, alt, st)
			}
			continue
		}
		if err := c.inlineOnly(ch, s, out); err != nil {
			return err
		}
	}
	return nil
}

func cleanLang(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '+' || r == '#' || r == '.' {
			b.WriteRune(r)
		}
	}
	if b.Len() > 32 {
		return b.String()[:32]
	}
	return b.String()
}

func (c *htmlConv) table(n *hnode) ([]Block, error) {
	t := Block{Kind: Table}
	var caption []Block
	var walk func(n *hnode, inHead bool) error
	walk = func(n *hnode, inHead bool) error {
		for _, ch := range n.children {
			switch ch.tag {
			case "caption":
				var inl []Inline
				c.lastSpace = false
				if err := c.inlineOnly(ch, htmlStyle{}, &inl); err != nil {
					return err
				}
				if inl = trimInlines(inl); !blank(inl) {
					caption = append(caption, Block{Kind: Paragraph, Inlines: inl})
				}
			case "thead":
				if err := walk(ch, true); err != nil {
					return err
				}
			case "tbody", "tfoot":
				if err := walk(ch, false); err != nil {
					return err
				}
			case "tr":
				var row [][]Inline
				allTh := true
				for _, cell := range ch.children {
					if cell.tag != "td" && cell.tag != "th" {
						continue
					}
					if cell.tag == "td" {
						allTh = false
					}
					var inl []Inline
					c.lastSpace = true
					if err := c.inlineOnly(cell, htmlStyle{bold: false}, &inl); err != nil {
						return err
					}
					row = append(row, trimInlines(inl))
					if span, err := strconv.Atoi(cell.attrs["colspan"]); err == nil && span > 1 && span <= 64 {
						for k := 1; k < span; k++ {
							row = append(row, nil)
						}
					}
				}
				if len(row) == 0 {
					continue
				}
				if len(t.Rows) >= 100_000 {
					return tooLarge("table rows", 100_000)
				}
				if len(t.Rows) == 0 && (inHead || allTh) {
					t.Header = true
				}
				t.Rows = append(t.Rows, row)
			default:
				if ch.tag != "" && !htmlSkip[ch.tag] {
					if err := walk(ch, inHead); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := walk(n, false); err != nil {
		return nil, err
	}
	out := caption
	if len(t.Rows) > 0 {
		out = append(out, t)
	}
	return out, nil
}
