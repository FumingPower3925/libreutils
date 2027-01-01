package docconv

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

// --- Reading -----------------------------------------------------------------

type rel struct {
	target   string
	external bool
}

type styleInfo struct {
	name, basedOn string
}

type lvlInfo struct {
	ordered bool
	start   int
}

type docxReader struct {
	pkg        *ooxml.Package
	doc        *Document
	rels       map[string]rel
	styles     map[string]styleInfo
	nums       map[string]string          // numId to abstractNumId
	abstract   map[string]map[int]lvlInfo // abstractNumId to levels
	overrides  map[string]map[int]int     // numId to start overrides
	images     int
	imageBytes int
	skipped    int
}

type listItem struct {
	level   int
	ordered bool
	start   int
	numID   string
	blocks  []Block
}

// on reads a toggle property such as <w:b/> or <w:b w:val="0"/>.
func on(n *ooxml.Node) bool {
	if n == nil {
		return false
	}
	switch strings.ToLower(n.Attr("val")) {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

func (r *docxReader) part(name string) (*ooxml.Node, error) {
	data, ok, err := r.pkg.Read(name)
	if err != nil || !ok {
		return nil, err
	}
	root, err := ooxml.ParseTree(data, MaxDepth, MaxNodes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return root, nil
}

// ReadDOCX reads a Word document.
func ReadDOCX(data []byte) (*Document, error) {
	pkg, err := ooxml.Open(data, Limits)
	if err != nil {
		return nil, err
	}
	if !pkg.Has("word/document.xml") {
		return nil, ErrNotWord
	}
	r := &docxReader{pkg: pkg, doc: &Document{}, rels: map[string]rel{}, styles: map[string]styleInfo{}, nums: map[string]string{}, abstract: map[string]map[int]lvlInfo{}, overrides: map[string]map[int]int{}}

	if root, err := r.part("word/_rels/document.xml.rels"); err != nil {
		return nil, err
	} else if root != nil {
		for _, n := range root.Elements("Relationship") {
			r.rels[n.Attr("Id")] = rel{n.Attr("Target"), n.Attr("TargetMode") == "External"}
		}
	}
	if root, err := r.part("word/styles.xml"); err != nil {
		return nil, err
	} else if root != nil {
		for _, s := range root.Elements("style") {
			r.styles[s.Attr("styleId")] = styleInfo{strings.ToLower(s.Child("name").Attr("val")), s.Child("basedOn").Attr("val")}
		}
	}
	if root, err := r.part("word/numbering.xml"); err != nil {
		return nil, err
	} else if root != nil {
		for _, a := range root.Elements("abstractNum") {
			levels := map[int]lvlInfo{}
			for _, l := range a.Elements("lvl") {
				n, _ := strconv.Atoi(l.Attr("ilvl"))
				start := 1
				if s, err := strconv.Atoi(l.Child("start").Attr("val")); err == nil {
					start = s
				}
				levels[n] = lvlInfo{ordered: l.Child("numFmt").Attr("val") != "bullet" && l.Child("numFmt").Attr("val") != "none", start: start}
			}
			r.abstract[a.Attr("abstractNumId")] = levels
		}
		for _, n := range root.Elements("num") {
			id := n.Attr("numId")
			r.nums[id] = n.Child("abstractNumId").Attr("val")
			for _, o := range n.Elements("lvlOverride") {
				lvl, _ := strconv.Atoi(o.Attr("ilvl"))
				if s, err := strconv.Atoi(o.Child("startOverride").Attr("val")); err == nil {
					if r.overrides[id] == nil {
						r.overrides[id] = map[int]int{}
					}
					r.overrides[id][lvl] = s
				}
			}
		}
	}

	body, err := r.part("word/document.xml")
	if err != nil {
		return nil, err
	}
	if body.Name != "document" || body.Child("body") == nil {
		return nil, fmt.Errorf("word/document.xml: this is not a Word document body")
	}
	blocks, err := r.blocks(body.Child("body"), 0)
	if err != nil {
		return nil, err
	}
	r.doc.Blocks = blocks

	if r.skipped > 0 {
		r.doc.note(fmt.Sprintf("%d pictures that are not PNG or JPEG, or are inside tables, were left out.", r.skipped))
	}
	if data, ok, err := pkg.Read("docProps/core.xml"); err == nil && ok {
		sc := ooxml.NewScanner(data, MaxDepth)
		field := ""
		for {
			tok, more, err := sc.Next()
			if err != nil || !more {
				break
			}
			switch {
			case tok.Kind == ooxml.Start && (tok.Name == "title" || tok.Name == "creator"):
				field = tok.Name
			case tok.Kind == ooxml.End:
				field = ""
			case tok.Kind == ooxml.Text && field == "title":
				r.doc.Title += tok.Text
			case tok.Kind == ooxml.Text && field == "creator":
				r.doc.Author += tok.Text
			}
		}
	}
	for _, part := range []struct{ name, what string }{{"word/footnotes.xml", "Footnotes and endnotes"}, {"word/endnotes.xml", "Footnotes and endnotes"}, {"word/comments.xml", "Comments"}} {
		if data, ok, err := pkg.Read(part.name); err == nil && ok {
			sc := ooxml.NewScanner(data, MaxDepth)
			for {
				tok, more, err := sc.Next()
				if err != nil || !more {
					break
				}
				if tok.Kind == ooxml.Start && (tok.Name == "footnote" || tok.Name == "endnote" || tok.Name == "comment") && tok.Attr("type") == "" {
					r.doc.note(part.what + " are not converted.")
					break
				}
			}
		}
	}
	if len(r.doc.Blocks) == 0 {
		return nil, ErrEmpty
	}
	return r.doc, nil
}

// classify says what a paragraph style means.
type styleKind struct {
	heading int
	quote   bool
	code    bool
	bullet  bool
	number  bool
}

func (r *docxReader) classify(id string) styleKind {
	var k styleKind
	for depth := 0; id != "" && depth < 10; depth++ {
		s, ok := r.styles[id]
		name := s.name
		if !ok {
			name = strings.ToLower(id)
		}
		switch {
		case strings.HasPrefix(name, "heading ") || strings.HasPrefix(name, "heading") && len(name) == 8:
			if n, err := strconv.Atoi(strings.TrimSpace(name[7:])); err == nil && n >= 1 && k.heading == 0 {
				k.heading = min(n, 6)
			}
		case name == "title":
			if k.heading == 0 {
				k.heading = 1
			}
		case name == "subtitle":
			if k.heading == 0 {
				k.heading = 2
			}
		case name == "quote" || name == "intense quote" || name == "block text":
			k.quote = true
		case name == "code" || name == "source code" || name == "preformatted text" || name == "html preformatted" || name == "macro text" || name == "verbatim char":
			k.code = true
		case strings.HasPrefix(name, "list bullet"):
			k.bullet = true
		case strings.HasPrefix(name, "list number"):
			k.number = true
		}
		if !ok {
			break
		}
		id = s.basedOn
	}
	return k
}

func (r *docxReader) blocks(parent *ooxml.Node, depth int) ([]Block, error) {
	if depth > MaxNest {
		return nil, nil
	}
	var out []Block
	var items []listItem
	flush := func() {
		if len(items) > 0 {
			out = append(out, nestItems(items, 0)...)
			items = nil
		}
	}
	var walk func(n *ooxml.Node) error
	walk = func(n *ooxml.Node) error {
		for _, c := range n.Elements("") {
			switch c.Name {
			case "p":
				if err := r.paragraph(c, &out, &items, flush); err != nil {
					return err
				}
			case "tbl":
				flush()
				if t, ok := r.table(c); ok {
					out = append(out, t)
				}
			case "sdt":
				if content := c.Child("sdtContent"); content != nil {
					if err := walk(content); err != nil {
						return err
					}
				}
			case "customXml", "ins", "smartTag":
				if err := walk(c); err != nil {
					return err
				}
			}
			if len(out)+len(items) > MaxBlocks {
				return tooLarge("blocks", MaxBlocks)
			}
		}
		return nil
	}
	if err := walk(parent); err != nil {
		return nil, err
	}
	flush()
	return mergeQuotes(out), nil
}

// mergeQuotes joins neighbouring quote blocks, which is how Word has them: one
// styled paragraph after another.
func mergeQuotes(blocks []Block) []Block {
	var out []Block
	for _, b := range blocks {
		if n := len(out); n > 0 && b.Kind == Quote && out[n-1].Kind == Quote {
			out[n-1].Blocks = append(out[n-1].Blocks, b.Blocks...)
			continue
		}
		if n := len(out); n > 0 && b.Kind == Code && out[n-1].Kind == Code {
			out[n-1].Text += "\n" + b.Text
			continue
		}
		out = append(out, b)
	}
	return out
}

// nestItems turns the flat paragraphs of a list into lists inside lists.
func nestItems(items []listItem, level int) []Block {
	var out []Block
	i := 0
	for i < len(items) {
		first := items[i]
		cur := Block{Kind: Bullets}
		if first.ordered {
			cur.Kind, cur.Start = Numbered, first.start
			if cur.Start == 1 {
				cur.Start = 0
			}
		}
		for i < len(items) && items[i].level == level && items[i].ordered == first.ordered && (!first.ordered || items[i].numID == first.numID) {
			item := items[i].blocks
			i++
			j := i
			for j < len(items) && items[j].level > level {
				j++
			}
			if j > i {
				item = append(item, nestItems(items[i:j], level+1)...)
				i = j
			}
			cur.Items = append(cur.Items, item)
		}
		out = append(out, cur)
	}
	return out
}

func (r *docxReader) paragraph(p *ooxml.Node, out *[]Block, items *[]listItem, flush func()) error {
	ppr := p.Child("pPr")
	style := r.classify(ppr.Child("pStyle").Attr("val"))
	inlines, images, err := r.content(p)
	if err != nil {
		return err
	}
	raw := inlines
	inlines = trimInlines(inlines)
	empty := blank(inlines)

	// Lists.
	numPr := ppr.Child("numPr")
	numID := numPr.Child("numId").Attr("val")
	isList := numID != "" && numID != "0" || style.bullet || style.number
	if isList && !empty && style.heading == 0 {
		lvl, _ := strconv.Atoi(numPr.Child("ilvl").Attr("val"))
		info := lvlInfo{ordered: style.number, start: 1}
		if abs, ok := r.nums[numID]; ok {
			if l, ok := r.abstract[abs][lvl]; ok {
				info = l
			}
			if s, ok := r.overrides[numID][lvl]; ok {
				info.start = s
			}
		}
		lvl = min(max(lvl, 0), MaxNest-1)
		if n := len(*items); n == 0 {
			lvl = 0
		} else {
			lvl = min(lvl, (*items)[n-1].level+1)
		}
		*items = append(*items, listItem{level: lvl, ordered: info.ordered, start: info.start, numID: numID, blocks: []Block{{Kind: Paragraph, Inlines: inlines}}})
		for _, img := range images {
			(*items)[len(*items)-1].blocks = append((*items)[len(*items)-1].blocks, Block{Kind: Picture, Image: img})
		}
		return nil
	}
	flush()

	switch {
	case empty && len(images) == 0:
		if ppr.Child("pBdr").Child("bottom") != nil {
			*out = append(*out, Block{Kind: Rule})
		}
	case empty:
	case style.heading > 0:
		*out = append(*out, Block{Kind: Heading, Level: style.heading, Inlines: inlines})
	case style.code:
		*out = append(*out, Block{Kind: Code, Text: strings.TrimRight(plain(raw), " \r\n")})
	case style.quote:
		*out = append(*out, Block{Kind: Quote, Blocks: []Block{{Kind: Paragraph, Inlines: inlines}}})
	default:
		*out = append(*out, Block{Kind: Paragraph, Inlines: inlines})
	}
	for _, img := range images {
		*out = append(*out, Block{Kind: Picture, Image: img})
	}
	return nil
}

var monoFonts = []string{"courier", "consolas", "mono", "menlo", "monaco", "lucida console", "source code"}

// content reads the runs of a paragraph, and the pictures in them.
func (r *docxReader) content(p *ooxml.Node) ([]Inline, []*Image, error) {
	var inlines []Inline
	var images []*Image
	var walk func(n *ooxml.Node, link string) error
	walk = func(n *ooxml.Node, link string) error {
		for _, c := range n.Elements("") {
			switch c.Name {
			case "r":
				look := Inline{Link: link}
				if rpr := c.Child("rPr"); rpr != nil {
					look.Bold, look.Italic = on(rpr.Child("b")), on(rpr.Child("i"))
					if u := rpr.Child("u"); u != nil {
						look.Underline = on(u)
					}
					fonts := strings.ToLower(rpr.Child("rFonts").Attr("ascii") + " " + rpr.Child("rFonts").Attr("hAnsi"))
					for _, m := range monoFonts {
						look.Code = look.Code || strings.Contains(fonts, m)
					}
					if rs := strings.ToLower(rpr.Child("rStyle").Attr("val")); strings.Contains(rs, "code") || strings.Contains(rs, "verbatim") {
						look.Code = true
					}
				}
				var b strings.Builder
				for _, rc := range c.Elements("") {
					switch rc.Name {
					case "t":
						for _, t := range rc.Children {
							b.WriteString(t.Text)
						}
					case "tab":
						b.WriteByte('\t')
					case "br", "cr":
						if rc.Attr("type") != "page" && rc.Attr("type") != "column" {
							b.WriteByte('\n')
						}
					case "noBreakHyphen":
						b.WriteByte('-')
					case "drawing", "pict":
						if img, ok, err := r.picture(rc); err != nil {
							return err
						} else if ok {
							images = append(images, img)
						}
					}
				}
				if b.Len() > 0 {
					look.Text = b.String()
					inlines = append(inlines, look)
				}
			case "hyperlink":
				target := ""
				if id := c.Attr("id"); id != "" {
					if rl, ok := r.rels[id]; ok && rl.external {
						target = safeLink(rl.target)
					}
				}
				if err := walk(c, target); err != nil {
					return err
				}
			case "ins", "fldSimple", "smartTag", "sdt", "sdtContent", "customXml":
				if err := walk(c, link); err != nil {
					return err
				}
			case "del":
				r.doc.note("Tracked deletions were left out.")
			}
		}
		return nil
	}
	err := walk(p, "")
	return merge(inlines), images, err
}

// descendant finds the first element of that name below n.
func descendant(n *ooxml.Node, name string, depth int) *ooxml.Node {
	if n == nil || depth > MaxDepth {
		return nil
	}
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
		if found := descendant(c, name, depth+1); found != nil {
			return found
		}
	}
	return nil
}

// picture reads the picture of a drawing, if it is a PNG or JPEG of the package.
func (r *docxReader) picture(n *ooxml.Node) (*Image, bool, error) {
	if descendant(n, "txbxContent", 0) != nil {
		r.doc.note("Text boxes are not converted.")
	}
	id, alt := "", ""
	if blip := descendant(n, "blip", 0); blip != nil {
		id = blip.Attr("embed")
		alt = descendant(n, "docPr", 0).Attr("descr")
	} else if data := descendant(n, "imagedata", 0); data != nil {
		id = data.Attr("id")
	}
	rl, ok := r.rels[id]
	if id == "" || !ok || rl.external {
		return nil, false, nil
	}
	name := path.Clean("word/" + rl.target)
	if strings.HasPrefix(rl.target, "/") {
		name = strings.TrimPrefix(path.Clean(rl.target), "/")
	}
	data, found, err := r.pkg.Read(name)
	if err != nil {
		return nil, false, err
	}
	if !found {
		r.skipped++
		return nil, false, nil
	}
	if r.images++; r.images > MaxImages {
		return nil, false, tooLarge("pictures", MaxImages)
	}
	if r.imageBytes += len(data); r.imageBytes > MaxImageTotal {
		return nil, false, fmt.Errorf("the pictures of the document are more than %s", mibOf(MaxImageTotal))
	}
	img, err := newImage(data, alt)
	if err != nil {
		// A picture that cannot be read is left out, and counted.
		r.skipped++
		return nil, false, nil //nolint:nilerr // see above
	}
	return img, true, nil
}

func (r *docxReader) table(tbl *ooxml.Node) (Block, bool) {
	t := Block{Kind: Table}
	for i, tr := range tbl.Elements("tr") {
		var row [][]Inline
		for _, tc := range tr.Elements("tc") {
			var cell []Inline
			for _, p := range tc.Elements("p") {
				inlines, images, _ := r.content(p)
				r.skipped += len(images)
				if len(cell) > 0 {
					cell = append(cell, Inline{Text: "\n"})
				}
				cell = append(cell, inlines...)
			}
			row = append(row, trimInlines(cell))
			if span, err := strconv.Atoi(tc.Child("tcPr").Child("gridSpan").Attr("val")); err == nil {
				for range min(span, 64) - 1 {
					row = append(row, nil)
				}
			}
		}
		if len(row) > 0 {
			t.Rows = append(t.Rows, row)
		}
		if i == 0 && (tr.Child("trPr").Child("tblHeader") != nil || tbl.Child("tblPr").Child("tblLook").Attr("firstRow") == "1") {
			t.Header = true
		}
	}
	if t.Header && len(t.Rows) > 0 {
		// The writer makes the header bold; that is the look of a header, not text.
		for c, cell := range t.Rows[0] {
			t.Rows[0][c] = unbold(cell)
		}
	}
	return t, len(t.Rows) > 0
}
