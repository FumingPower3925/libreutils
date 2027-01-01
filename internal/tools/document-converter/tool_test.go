package documentconverter

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/docconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Everything the script needs from the page is there.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, want := range []string{
		`id="dc-drop"`, `id="dc-file"`, `id="dc-input"`, `id="dc-format"`, `id="dc-page-size"`, `id="dc-preview"`, `id="dc-notes"`, `id="dc-banner"`, `id="dc-output"`, `id="dc-download"`,
		`value="pdf"`, `value="docx"`, `value="md"`, `value="html"`, `value="txt"`, `value="a4"`, `value="letter"`, "Nothing is uploaded",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "XMLHttpRequest", "WebSocket", "fetch(", "DOMParser", "syscall/js", "https://", "http://cdn"} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
}

func TestScriptParses(t *testing.T) {
	jstest.Check(t, "tool.js", Tool.Script, true)
}

// --- Fixtures ----------------------------------------------------------------

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func zip(files ...ooxml.File) []byte { return must(ooxml.Write(files, false)) }

func makePDF(objs []string, trailer string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R %s >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, trailer, x)
	return b.Bytes()
}

func stream(dict, body string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(body), body)
}

const helv = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"

func onePagePDF(content string, extra ...string) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> /XObject << /Im0 6 0 R /Fm0 7 0 R >> >> /Contents 4 0 R >>",
		stream("", content),
		helv,
	}
	return makePDF(append(objs, extra...), "")
}

func pixelPNG(w, h int) []byte {
	var b bytes.Buffer
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 128, 255})
		}
	}
	_ = png.Encode(&b, m)
	return b.Bytes()
}

func pixelJPEG(w, h int) []byte {
	var b bytes.Buffer
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.Set(x, y, color.RGBA{200, uint8(x * 255 / w), uint8(y * 255 / h), 255})
		}
	}
	_ = jpeg.Encode(&b, m, nil)
	return b.Bytes()
}

const sampleMD = `# Quarterly report

A paragraph with **bold**, *italic*, ` + "`code`" + ` and a [link](https://example.com/a?b=1).
It goes on a second line.

## Findings

- first point
- second point with **bold**
  - nested item
- third

1. one
2. two
3. three

> A quoted line
> that goes on.

` + "```go" + `
func main() {
	println("hi")
}
` + "```" + `

| Name | Qty | Price |
| --- | --- | --- |
| Apples | 3 | 1.20 |
| Pears | 10 | 0.80 |

---

Closing words with <b>inline html</b>, an &amp; entity and a hard  
break.
`

// texts are documents in the text formats, to read in both implementations.
var texts = map[string]string{
	"sample.md":     sampleMD,
	"setext.md":     "Title\n=====\n\nSub\n---\n\ntext *a **b** c* and __u__ _x_ ~~gone~~ ***both***\n",
	"nested.md":     "1. a\n   - b\n     1. c\n2. d\n\n5. five\n6. six\n\n- [ ] task\n- [x] done\n",
	"table.md":      "a | b\n--|--\n1 | 2\n3 |\n\n| x |\n|---|\n| `a|b` |\n",
	"emphasis.md":   "*a*b **c*d* e**_ _f_g_ foo*bar* `` a`b `` \\*lit\\* a\\\nb\n",
	"links.md":      "[a](http://x.com \"t\") [b](<http://y.com/a b>) [c](javascript:alert(1)) <https://auto.link> <me@example.com> ![alt](http://img/x.png) [ref][r]\n\n[r]: http://ref.example/\n",
	"entities.md":   "&copy; &#169; &#x1F600; &nbsp;x &unknown; &amp;lt;\n",
	"fence.md":      "~~~\nnot *parsed*\n\tindented\n~~~\n\n    indented code\n    second\n\n```\nunclosed fence\n",
	"quote.md":      "> # head\n> - a\n> - b\n>\n> > inner\n\n> lazy\ncontinuation\n",
	"html in.md":    "<div>block</div>\n\n<script>alert(1)</script>\n\ntext <em>em</em> <span>s</span> <!-- c -->\n",
	"rules.md":      "***\n\n___\n\n- - -\n\ntext\n***\n",
	"image.md":      "![tiny](data:image/png;base64," + base64.StdEncoding.EncodeToString(pixelPNG(3, 2)) + ")\n\n![bad](data:image/png;base64,AAAA)\n",
	"unicode.md":    "# Ünïcödé 😀 日本語\n\nCafé — “quotes” … ‡\n",
	"crlf.md":       "# a\r\n\r\ntext\r\nmore\r\n\r\n- x\r\n- y\r\n",
	"empty list.md": "-\n- \n1.\n\ntext\n",
	"page.html":     "<!DOCTYPE html><html><head><title>T</title><style>p{}</style><script>x()</script></head><body><h1>Hi</h1><p>one <b>two</b> <i>three</i> <u>four</u> <code>five</code> <a href=\"https://a.com\">six</a></p><ul><li>a<ul><li>b</li></ul></li><li>c</li></ul><ol start=3><li>x</li></ol><table><tr><th>h</th><th>i</th></tr><tr><td>1</td><td><b>2</b></td></tr></table><pre><code class=\"language-go\">a\n  b</code></pre><blockquote><p>q</p></blockquote><hr><img src=\"https://x/y.png\" alt=\"pic\"></body></html>",
	"bad.html":      "<p>unclosed <b>bold <i>both</b> tail<p>next<br>line &amp; &lt;tag&gt; &#65; &bogus;<a href=\"javascript:x()\">bad</a><a href=\" HTTP://ok.com \">ok</a>",
	"attr.html":     "<p title='a>b' data-x=1>text</p><div><div><span>deep</span></div></div><textarea><b>raw</b></textarea><noscript>ns</noscript>",
	"frame.html":    "<iframe src=x>hidden</iframe><object>o</object><svg><text>s</text></svg><p>shown</p><!-- <p>comment</p> -->",
	"plain.txt":     "First paragraph\nstill first.\n\nSecond paragraph.  \n\n\n\n   Third\twith tab\n",
	"bom.txt":       "\ufeffHello\r\nWorld\r\n",
	"html.txt":      "<p>not parsed as html</p>\n",
	"long.txt":      strings.Repeat("word ", 200) + "\n\n" + strings.Repeat("x", 300),
	"blank.md":      "   \n\n",
	"odd.md":        "# \n\n#\n\n####### seven\n\n#nospace\n\n\\# escaped\n",
}

// --- Random documents ---------------------------------------------------------

func randomDoc(r *rand.Rand, withImages bool) *docconv.Document {
	words := []string{"alpha", "beta", "gamma delta", "épsilon", "ünï", "日本語", "😀", "a", "I", "Wide WWWWW", "iiiii", "x,y", "—", "“q”", "€5", "tab\there", "lengthywordthatmustbebrokenacrosslinesbecauseitistoolongtofitinacellofatable" + strings.Repeat("z", 40), "(paren)", "back\\slash", "<&>", "©", "ÿ", "Ž", "~~", "*star*", "`tick`", "# hash", "1. one", "| bar |", "- dash"}
	links := []string{"", "", "", "https://example.com/a?b=1&c=2", "mailto:me@example.com", "http://x.org/(paren)"}
	word := func() string { return words[r.IntN(len(words))] }
	inlines := func(n int) []docconv.Inline {
		var out []docconv.Inline
		for range n {
			in := docconv.Inline{Text: word() + " "}
			switch r.IntN(8) {
			case 0:
				in.Bold = true
			case 1:
				in.Italic = true
			case 2:
				in.Code = true
			case 3:
				in.Underline = true
			case 4:
				in.Bold, in.Italic = true, true
			}
			in.Link = links[r.IntN(len(links))]
			out = append(out, in)
		}
		return out
	}
	var blocks func(depth, n int) []docconv.Block
	blocks = func(depth, n int) []docconv.Block {
		var out []docconv.Block
		for range n {
			k := r.IntN(10)
			if depth > 2 && k >= 3 && k <= 5 {
				k = 1
			}
			switch k {
			case 0:
				out = append(out, docconv.Block{Kind: docconv.Heading, Level: 1 + r.IntN(6), Inlines: inlines(1 + r.IntN(4))})
			case 1, 2:
				out = append(out, docconv.Block{Kind: docconv.Paragraph, Inlines: inlines(1 + r.IntN(40))})
			case 3:
				out = append(out, docconv.Block{Kind: docconv.Quote, Blocks: blocks(depth+1, 1+r.IntN(2))})
			case 4, 5:
				kind := docconv.Bullets
				start := 0
				if r.IntN(2) == 0 {
					kind = docconv.Numbered
					start = []int{0, 0, 3, 10}[r.IntN(4)]
				}
				var items [][]docconv.Block
				for range 1 + r.IntN(4) {
					items = append(items, blocks(depth+1, 1+r.IntN(2)))
				}
				out = append(out, docconv.Block{Kind: kind, Items: items, Start: start})
			case 6:
				var lines []string
				for range 1 + r.IntN(5) {
					lines = append(lines, strings.Repeat(" ", r.IntN(3)*2)+word()+" "+word()+strings.Repeat("=", r.IntN(90)))
				}
				out = append(out, docconv.Block{Kind: docconv.Code, Text: strings.Join(lines, "\n"), Lang: []string{"", "go", "js"}[r.IntN(3)]})
			case 7:
				var rows [][][]docconv.Inline
				cols := 1 + r.IntN(5)
				for range 1 + r.IntN(5) {
					var row [][]docconv.Inline
					for range cols {
						row = append(row, inlines(r.IntN(4)))
					}
					rows = append(rows, row)
				}
				out = append(out, docconv.Block{Kind: docconv.Table, Rows: rows, Header: r.IntN(2) == 0})
			case 8:
				out = append(out, docconv.Block{Kind: docconv.Rule})
			default:
				if withImages && depth == 0 {
					img := &docconv.Image{Data: pixelPNG(1+r.IntN(40), 1+r.IntN(40)), Mime: "image/png", Width: 7, Height: 5, Alt: word()}
					if r.IntN(2) == 0 {
						img = &docconv.Image{Data: pixelJPEG(4+r.IntN(30), 4+r.IntN(30)), Mime: "image/jpeg", Alt: word()}
					}
					out = append(out, docconv.Block{Kind: docconv.Picture, Image: img})
				} else {
					out = append(out, docconv.Block{Kind: docconv.Paragraph, Inlines: inlines(3)})
				}
			}
		}
		return out
	}
	return &docconv.Document{Title: word(), Author: word(), Blocks: blocks(0, 1+r.IntN(14))}
}

// fixDims gives the pictures their true size, as every reader does.
func fixDims(t *testing.T, doc *docconv.Document) {
	t.Helper()
	var walk func(bs []docconv.Block)
	walk = func(bs []docconv.Block) {
		for i := range bs {
			if img := bs[i].Image; img != nil {
				cfg, _, err := image.DecodeConfig(bytes.NewReader(img.Data))
				if err != nil {
					t.Fatal(err)
				}
				img.Width, img.Height = cfg.Width, cfg.Height
			}
			walk(bs[i].Blocks)
			for _, item := range bs[i].Items {
				walk(item)
			}
		}
	}
	walk(doc.Blocks)
}

// --- Go against JavaScript ---------------------------------------------------

type readCase struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

type writeCase struct {
	Doc      *docconv.Document `json:"doc"`
	Format   string            `json:"format"`
	PageSize string            `json:"pageSize"`
}

type request struct {
	Reads   []readCase          `json:"reads"`
	Writes  []writeCase         `json:"writes"`
	Deflate []writeCase         `json:"deflate"`
	Stats   []*docconv.Document `json:"stats"`
}

type response struct {
	Reads []struct {
		Value *struct {
			Doc   any      `json:"doc"`
			Notes []string `json:"notes"`
		} `json:"value"`
		Error string `json:"error"`
	} `json:"reads"`
	Writes []struct {
		Value *struct {
			Data  string   `json:"data"`
			Notes []string `json:"notes"`
		} `json:"value"`
		Error string `json:"error"`
	} `json:"writes"`
	Deflated []struct {
		Value *struct{ Data string } `json:"value"`
		Error string                 `json:"error"`
	} `json:"deflated"`
	Stats   []docconv.Stats `json:"stats"`
	Samples map[string]struct {
		Text  string `json:"text"`
		Value any    `json:"value"`
		Error string `json:"error"`
	} `json:"samples"`
}

// strip is the canonical form of a document: what Go leaves out as empty is
// left out here too.
func strip(x any) any {
	switch v := x.(type) {
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			if e == nil {
				out[i] = []any{}
				continue
			}
			out[i] = strip(e)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range v {
			switch e := e.(type) {
			case nil:
				continue
			case bool:
				if !e {
					continue
				}
			case float64:
				if e == 0 {
					continue
				}
			case string:
				if e == "" {
					continue
				}
			case []any:
				if len(e) == 0 {
					continue
				}
			}
			out[k] = strip(e)
		}
		return out
	}
	return x
}

func canon(doc *docconv.Document) any {
	cp := *doc
	cp.Notes = nil
	var x any
	if err := json.Unmarshal(must(json.Marshal(&cp)), &x); err != nil {
		panic(err)
	}
	return strip(x)
}

func TestScriptMatchesEngine(t *testing.T) {
	encode := func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
	var req request
	add := func(name string, data []byte) { req.Reads = append(req.Reads, readCase{name, encode(data)}) }

	for name, text := range texts {
		add(name, []byte(text))
	}
	add("nameless", []byte("# Pasted\n\ntext"))
	add("", []byte("<h1>Pasted html</h1><p>x</p>"))
	add("", []byte("<!doctype html><title>x</title><p>y"))
	add("bad.md", []byte("a\xff\xfeb"))
	add("empty.md", nil)
	add("bin.txt", []byte{0, 1, 2, 3, 0xff})

	// Documents from the two writers, in every format and both page sizes.
	docs := []*docconv.Document{must(docconv.ParseMarkdown(sampleMD)), must(docconv.ParseMarkdown(texts["nested.md"])), must(docconv.ParseMarkdown(texts["table.md"])), must(docconv.ParseMarkdown(texts["image.md"]))}
	r := rand.New(rand.NewPCG(5, 9))
	for range 24 {
		d := randomDoc(r, true)
		fixDims(t, d)
		docs = append(docs, d)
	}
	docs = append(docs, &docconv.Document{}, &docconv.Document{NoText: true})
	formats := []string{docconv.FormatPDF, docconv.FormatDOCX, docconv.FormatMD, docconv.FormatHTML, docconv.FormatTXT, "bogus"}
	type expected struct {
		out *docconv.Output
		err error
	}
	var want []expected
	for _, d := range docs {
		for _, format := range formats {
			for _, size := range []string{"a4", "letter"} {
				if size == "letter" && format != docconv.FormatPDF && format != docconv.FormatDOCX {
					continue
				}
				out, err := docconv.Convert(d, format, docconv.Options{PageSize: size, Store: true})
				req.Writes = append(req.Writes, writeCase{d, format, size})
				want = append(want, expected{out, err})
				if err == nil && (format == docconv.FormatPDF || format == docconv.FormatDOCX || format == docconv.FormatMD || format == docconv.FormatHTML) {
					add("out."+format, out.Data)
				}
			}
		}
	}
	for i, d := range docs {
		if i < 12 {
			req.Stats = append(req.Stats, d)
		}
	}
	var deflated []*docconv.Document
	for _, d := range docs[:10] {
		for _, format := range []string{docconv.FormatPDF, docconv.FormatDOCX} {
			req.Deflate = append(req.Deflate, writeCase{d, format, "a4"})
			deflated = append(deflated, d)
		}
	}

	// Hostile Word files.
	doc := func(x string) []byte { return zip(ooxml.File{Name: "word/document.xml", Data: []byte(x)}) }
	var many []ooxml.File
	for i := range 2500 {
		many = append(many, ooxml.File{Name: fmt.Sprintf("f%d", i), Data: []byte("x")})
	}
	encrypted := doc("<w:document/>")
	central := bytes.LastIndex(encrypted, []byte{'P', 'K', 1, 2})
	binary.LittleEndian.PutUint16(encrypted[central+8:], 1)
	wordNS := `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	body := func(x string) []byte {
		return doc(`<w:document ` + wordNS + `><w:body>` + x + `</w:body></w:document>`)
	}
	rich := zip(
		ooxml.File{Name: "word/document.xml", Data: []byte(`<w:document ` + wordNS + `><w:body>
<w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>Title</w:t></w:r></w:p>
<w:p><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">bold </w:t></w:r><w:r><w:rPr><w:i/><w:u w:val="single"/></w:rPr><w:t>it</w:t></w:r><w:r><w:tab/><w:t>a</w:t><w:br/><w:t>b</w:t></w:r><w:hyperlink r:id="rId1"><w:r><w:t>site</w:t></w:r></w:hyperlink><w:hyperlink r:id="rId2"><w:r><w:t>bad</w:t></w:r></w:hyperlink><w:del><w:r><w:delText>gone</w:delText></w:r></w:del></w:p>
<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>one</w:t></w:r></w:p>
<w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>nested</w:t></w:r></w:p>
<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>first</w:t></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>h1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>h2</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p><w:r><w:t>c1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>c2</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
<w:p><w:pPr><w:pStyle w:val="Code"/></w:pPr><w:r><w:t xml:space="preserve">  x = 1</w:t></w:r></w:p>
<w:p><w:pPr><w:pStyle w:val="Quote"/></w:pPr><w:r><w:t>quoted</w:t></w:r></w:p>
<w:p><w:r><w:drawing><wp:inline xmlns:wp="w" xmlns:a="a" xmlns:pic="p"><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="rId3"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>
<w:p><w:pPr><w:pBdr><w:bottom w:val="single"/></w:pBdr></w:pPr></w:p>
</w:body></w:document>`)},
		ooxml.File{Name: "word/_rels/document.xml.rels", Data: []byte(`<Relationships><Relationship Id="rId1" Type="x/hyperlink" Target="https://example.com" TargetMode="External"/><Relationship Id="rId2" Type="x/hyperlink" Target="javascript:alert(1)" TargetMode="External"/><Relationship Id="rId3" Type="x/image" Target="media/a.png"/></Relationships>`)},
		ooxml.File{Name: "word/numbering.xml", Data: []byte(`<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/></w:lvl></w:abstractNum><w:abstractNum w:abstractNumId="1"><w:lvl w:ilvl="0"><w:start w:val="4"/><w:numFmt w:val="decimal"/></w:lvl></w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num><w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num></w:numbering>`)},
		ooxml.File{Name: "word/media/a.png", Data: pixelPNG(5, 4)},
		ooxml.File{Name: "docProps/core.xml", Data: []byte(`<cp:coreProperties xmlns:cp="c" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>The title</dc:title><dc:creator>Someone</dc:creator></cp:coreProperties>`)},
	)
	for name, data := range map[string][]byte{
		"rich.docx":        rich,
		"zip bomb.docx":    zip(ooxml.File{Name: "word/document.xml", Data: make([]byte, 60<<20)}),
		"many.docx":        zip(many...),
		"encrypted.docx":   encrypted,
		"notword.docx":     zip(ooxml.File{Name: "xl/workbook.xml", Data: []byte("<x/>")}),
		"doctype.docx":     doc(`<!DOCTYPE x [<!ENTITY a "aaaa">]><w:document>&a;</w:document>`),
		"deep.docx":        doc(strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)),
		"malformed.docx":   doc("<w:document><w:body><w:p></w:body>"),
		"empty.docx":       doc(`<w:document xmlns:w="x"><w:body/></w:document>`),
		"text.docx":        []byte("plain text, not a docx"),
		"notzip.docx":      []byte("PK\x03\x04 nope"),
		"legacy.doc":       append([]byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"), make([]byte, 600)...),
		"hidden.docx":      body(`<w:p><w:r><w:t>shown</w:t></w:r><w:r><w:rPr><w:vanish/></w:rPr><w:t>hidden</w:t></w:r></w:p><w:p><w:r><w:fldChar w:fldCharType="begin"/><w:instrText>HYPERLINK "x"</w:instrText><w:fldChar w:fldCharType="separate"/><w:t>field</w:t><w:fldChar w:fldCharType="end"/></w:r></w:p>`),
		"merged.docx":      body(`<w:tbl><w:tr><w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr><w:p><w:r><w:t>wide</w:t></w:r></w:p></w:tc></w:tr><w:tr><w:tc><w:p><w:r><w:t>a</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>b</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`),
		"footnotes.docx":   zip(ooxml.File{Name: "word/document.xml", Data: []byte(`<w:document ` + wordNS + `><w:body><w:p><w:r><w:t>text</w:t></w:r><w:r><w:footnoteReference w:id="2"/></w:r></w:p></w:body></w:document>`)}, ooxml.File{Name: "word/footnotes.xml", Data: []byte(`<w:footnotes xmlns:w="w"><w:footnote w:id="2"><w:p><w:r><w:t>note</w:t></w:r></w:p></w:footnote></w:footnotes>`)}),
		"missing rel.docx": body(`<w:p><w:r><w:drawing><a:blip xmlns:a="a" xmlns:r="r" r:embed="rId9"/></w:drawing></w:r></w:p><w:p><w:r><w:t>after</w:t></w:r></w:p>`),
	} {
		add(name, data)
	}

	// Hostile PDFs.
	text := "BT /F1 12 Tf 72 700 Td (Hello PDF world) Tj ET"
	extra := []string{"<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form /BBox [0 0 1 1]", "/Fm0 Do")}
	good := onePagePDF(text, extra...)
	cmap := `/CIDInit /ProcSet findresource begin 12 dict begin begincmap
1 begincodespacerange <0000> <FFFF> endcodespacerange
2 beginbfchar <0001> <0048> <0002> <0069> endbfchar
1 beginbfrange <0003> <0005> <0041> endbfrange
endcmap`
	fonts := makePDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 8 0 R >>",
		"<< /Type /Font /Subtype /Type0 /BaseFont /AAAAAA+Some-Bold /Encoding /Identity-H /DescendantFonts [6 0 R] /ToUnicode 7 0 R >>",
		helv,
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Some-Bold /DW 500 /W [1 [600 400] 3 5 700] /FontDescriptor << /Flags 4 >> >>",
		stream("", cmap),
		stream("", "BT /F1 12 Tf 72 700 Td <00010002> Tj ET\nBT /F1 12 Tf 72 680 Td <000300040005> Tj ET\nBT /F2 12 Tf 1 0 0 1 72 660 Tm [(Ke) 20 (rn) -300 (ing)] TJ ET\nBT /F2 12 Tf 72 640 Td 14 TL (Caf\\351 \\(ok\\)) Tj T* (next line) Tj ET\nq 2 0 0 2 0 0 cm BT /F2 6 Tf 20 200 Td (scaled) Tj ET Q\nBI /W 1 /H 1 /BPC 8 /CS /G ID x EI\nBT /F2 12 Tf 72 100 Td (after inline image) Tj ET"),
	}, "")
	heads := onePagePDF("BT /F1 24 Tf 72 720 Td (Big title) Tj ET BT /F1 11 Tf 72 690 Td (Body text of the first paragraph) Tj 0 -13 Td (continues on this line) Tj 0 -30 Td (A second paragraph) Tj ET BT /F1 11 Tf 72 600 Td (1. one) Tj 0 -14 Td (2. two) Tj ET")
	for name, data := range map[string][]byte{
		"good.pdf":        good,
		"fonts.pdf":       fonts,
		"heads.pdf":       heads,
		"encrypted.pdf":   makePDF([]string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [] /Count 0 >>"}, "/Encrypt << /Filter /Standard /V 1 >>"),
		"truncated.pdf":   good[:len(good)/2],
		"cyclic.pdf":      makePDF([]string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [2 0 R] /Count 1 >>"}, ""),
		"nopages.pdf":     makePDF([]string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [] /Count 0 >>"}, ""),
		"garbage.pdf":     append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{0xff, 0x00, 'x'}, 500)...),
		"selfform.pdf":    onePagePDF("/Fm0 Do BT /F1 12 Tf 72 700 Td (deep) Tj ET", "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form /BBox [0 0 1 1] /Resources << /XObject << /Fm0 7 0 R >> >>", "/Fm0 Do /Fm0 Do BT /F1 12 Tf 72 600 Td (inside) Tj ET")),
		"scanned.pdf":     onePagePDF("q 612 0 0 792 0 0 cm /Im0 Do Q", "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form", "")),
		"blank text.pdf":  onePagePDF("BT /F1 12 Tf 72 700 Td ( ) Tj ET", "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form", "")),
		"notpdf.pdf":      []byte("just text"),
		"header only.pdf": []byte("%PDF-1.4\n"),
	} {
		add(name, data)
	}

	var got response
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	// Reading.
	if len(got.Reads) != len(req.Reads) {
		t.Fatalf("got %d reads for %d requests", len(got.Reads), len(req.Reads))
	}
	failures := 0
	for i, rc := range req.Reads {
		data := must(base64.StdEncoding.DecodeString(rc.Data))
		d, err := docconv.Read(data, rc.Name)
		js := got.Reads[i]
		switch {
		case err != nil && js.Error == "":
			t.Errorf("%s: Go says %q, the script reads it", rc.Name, err)
		case err == nil && js.Error != "":
			t.Errorf("%s: Go reads it, the script says %q", rc.Name, js.Error)
		case err != nil:
			if err.Error() != js.Error && failures < 8 {
				failures++
				t.Errorf("%s: Go says %q, the script says %q", rc.Name, err, js.Error)
			}
		default:
			if !reflect.DeepEqual(canon(d), js.Value.Doc) && failures < 8 {
				failures++
				a, _ := json.Marshal(canon(d))
				b, _ := json.Marshal(js.Value.Doc)
				t.Errorf("%s: the two read different documents:\n go %s\n js %s", rc.Name, clip(a), clip(b))
			}
			if strings.Join(d.Notes, "|") != strings.Join(js.Value.Notes, "|") && failures < 8 {
				failures++
				t.Errorf("%s: the notes differ:\n go %q\n js %q", rc.Name, d.Notes, js.Value.Notes)
			}
		}
	}

	// Writing: byte for byte.
	if len(got.Writes) != len(want) {
		t.Fatalf("got %d writes for %d requests", len(got.Writes), len(want))
	}
	failures = 0
	for i, w := range got.Writes {
		wc := req.Writes[i]
		if w.Error != "" || want[i].err != nil {
			if (w.Error != "") != (want[i].err != nil) || (want[i].err != nil && want[i].err.Error() != w.Error) {
				if failures < 6 {
					failures++
					t.Errorf("write %d (%s): Go error %v, script error %q", i, wc.Format, want[i].err, w.Error)
				}
			}
			continue
		}
		data := must(base64.StdEncoding.DecodeString(w.Value.Data))
		if !bytes.Equal(data, want[i].out.Data) && failures < 6 {
			failures++
			at := 0
			for at < len(data) && at < len(want[i].out.Data) && data[at] == want[i].out.Data[at] {
				at++
			}
			t.Errorf("write %d (%s, %s) differs at byte %d (go %d bytes, js %d):\n go %q\n js %q", i, wc.Format, wc.PageSize, at, len(want[i].out.Data), len(data), clipAt(want[i].out.Data, at), clipAt(data, at))
		}
		if strings.Join(w.Value.Notes, "|") != strings.Join(want[i].out.Notes, "|") && failures < 6 {
			failures++
			t.Errorf("write %d (%s): notes differ: go %q, js %q", i, wc.Format, want[i].out.Notes, w.Value.Notes)
		}
	}

	// What the browser deflates, Go reads back to the same document.
	for i, d := range got.Deflated {
		if d.Error != "" {
			t.Errorf("deflate %d: %s", i, d.Error)
			continue
		}
		dc := req.Deflate[i]
		back, err := docconv.Read(must(base64.StdEncoding.DecodeString(d.Value.Data)), "x."+dc.Format)
		ref := must(docconv.Convert(deflated[i], dc.Format, docconv.Options{PageSize: "a4", Store: true}))
		refDoc, rerr := docconv.Read(ref.Data, "x."+dc.Format)
		if (err != nil) != (rerr != nil) || (err == nil && !reflect.DeepEqual(canon(back), canon(refDoc))) {
			t.Errorf("deflate %d (%s): Go reads %v; want %v (%v, %v)", i, dc.Format, err, rerr, canon(back), canon(refDoc))
		}
	}

	// Counting.
	for i, s := range got.Stats {
		if want := req.Stats[i].Stats(); s != want {
			t.Errorf("stats %d: Go %+v, script %+v", i, want, s)
		}
	}

	// The samples on the page read, to the same documents.
	if len(got.Samples) < 2 {
		t.Error("the script has no samples")
	}
	for key, sample := range got.Samples {
		if sample.Error != "" {
			t.Errorf("sample %s: %s", key, sample.Error)
			continue
		}
		d, err := docconv.Read([]byte(sample.Text), "")
		if err != nil || !reflect.DeepEqual(canon(d), sample.Value) {
			t.Errorf("sample %s: the engines read it differently (%v)", key, err)
		}
		if len(d.Blocks) < 4 {
			t.Errorf("sample %s has only %d blocks", key, len(d.Blocks))
		}
	}
}

func clip(b []byte) string {
	if len(b) > 600 {
		return string(b[:600]) + "…"
	}
	return string(b)
}

func clipAt(b []byte, at int) string {
	from := max(0, at-60)
	to := min(len(b), at+60)
	return string(b[from:to])
}

// The script reads text that is made to make a reader slow as fast as the Go
// engine does: the time it takes grows with the text.
func TestHostileMarkdownIsLinear(t *testing.T) {
	var got map[string]struct {
		Ms    float64 `json:"ms"`
		Error string  `json:"error"`
	}
	jstest.Run(t, "testdata/hostile.mjs", nil, &got)
	if len(got) != 6 {
		t.Fatalf("the script answered %d cases, want 6", len(got))
	}
	for name, r := range got {
		if r.Error != "" {
			t.Errorf("%s: %s", name, r.Error)
		}
		if r.Ms > 500 {
			t.Errorf("%s took %.0f ms, want under 500", name, r.Ms)
		}
	}
}
