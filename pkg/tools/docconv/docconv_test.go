package docconv

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

func mustDoc(t *testing.T, md string) *Document {
	t.Helper()
	d, err := ParseMarkdown(md)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func canon(t *testing.T, d *Document) string {
	t.Helper()
	cp := *d
	cp.Notes = nil
	b, err := json.Marshal(&cp)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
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

### Closing

Done.
`

func TestMarkdownBasics(t *testing.T) {
	d := mustDoc(t, sampleMD)
	var kinds []Kind
	for _, b := range d.Blocks {
		kinds = append(kinds, b.Kind)
	}
	want := []Kind{Heading, Paragraph, Heading, Bullets, Numbered, Quote, Code, Table, Rule, Heading, Paragraph}
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds = %v, want %v", kinds, want)
		}
	}
	p := d.Blocks[1].Inlines
	if !p[1].Bold || !p[3].Italic || !p[5].Code || p[7].Link != "https://example.com/a?b=1" {
		t.Fatalf("inlines: %+v", p)
	}
	if d.Blocks[3].Items[1][0].Inlines[1].Text != "bold" || d.Blocks[3].Items[1][0].Inlines[1].Bold != true {
		t.Fatalf("list item: %+v", d.Blocks[3].Items[1])
	}
	if len(d.Blocks[3].Items[1]) != 2 || d.Blocks[3].Items[1][1].Kind != Bullets {
		t.Fatalf("nested list: %+v", d.Blocks[3].Items[1])
	}
	if !d.Blocks[7].Header || len(d.Blocks[7].Rows) != 3 {
		t.Fatalf("table: %+v", d.Blocks[7])
	}
	if d.Blocks[6].Lang != "go" || !strings.Contains(d.Blocks[6].Text, "\tprintln") {
		t.Fatalf("code: %+v", d.Blocks[6])
	}
}

func TestEveryFormatRoundTrips(t *testing.T) {
	d := mustDoc(t, sampleMD)
	// Markdown, HTML and Word keep the whole model.
	for _, f := range []string{FormatMD, FormatHTML, FormatDOCX} {
		out, err := Convert(d, f, Options{Store: true})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		var back *Document
		switch f {
		case FormatMD:
			back, err = ParseMarkdown(string(out.Data))
		case FormatHTML:
			back, err = ParseHTML(string(out.Data))
			if back != nil {
				back.Title = ""
			}
		case FormatDOCX:
			back, err = ReadDOCX(out.Data)
		}
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		back.Title = d.Title
		if f == FormatDOCX {
			// Word has no place for the language of a code block.
			for i := range back.Blocks {
				if back.Blocks[i].Kind == Code {
					back.Blocks[i].Lang = d.Blocks[i].Lang
				}
			}
		}
		if canon(t, back) != canon(t, d) {
			t.Errorf("%s does not round trip:\n got %s\nwant %s", f, canon(t, back), canon(t, d))
		}
	}
}

func TestPDFRoundTrip(t *testing.T) {
	d := mustDoc(t, sampleMD)
	for _, size := range []string{"a4", "letter"} {
		out, err := Convert(d, FormatPDF, Options{PageSize: size, Store: true})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(out.Data, []byte("%PDF-1.4")) {
			t.Fatal("not a PDF")
		}
		back, err := ReadPDF(out.Data)
		if err != nil {
			t.Fatal(err)
		}
		var kinds []Kind
		for _, b := range back.Blocks {
			kinds = append(kinds, b.Kind)
		}
		t.Logf("%s: %v", size, kinds)
		t.Log(WriteText(back))
		// The compressed PDF reads the same.
		z, err := Convert(d, FormatPDF, Options{PageSize: size})
		if err != nil {
			t.Fatal(err)
		}
		back2, err := ReadPDF(z.Data)
		if err != nil {
			t.Fatal(err)
		}
		if canon(t, back) != canon(t, back2) {
			t.Error("compressed and stored PDFs read differently")
		}
	}
}

func TestErrors(t *testing.T) {
	if _, err := Read(nil, "x.md"); !errors.Is(err, ErrEmpty) {
		t.Error(err)
	}
	if _, err := Read([]byte("   \n"), "x.md"); !errors.Is(err, ErrEmpty) {
		t.Error(err)
	}
}

// --- Fixtures -------------------------------------------------------------------------

func zipOf(t *testing.T, files ...ooxml.File) []byte {
	t.Helper()
	data, err := ooxml.Write(files, false)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// makePDF builds a small PDF from its objects, with a good cross-reference table.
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

// onePagePDF has one page with the given content and any extra objects.
func onePagePDF(content, font string, extra ...string) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> /XObject << /Im0 6 0 R /Fm0 7 0 R >> >> /Contents 4 0 R >>",
		stream("", content),
		font,
	}
	return makePDF(append(objs, extra...), "")
}

const helv = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"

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

func TestMarkdownDetails(t *testing.T) {
	for _, tc := range []struct{ md, want string }{
		{"Setext\n======\n\ntext", `{"blocks":[{"kind":"heading","level":1,"inlines":[{"text":"Setext"}]},{"kind":"paragraph","inlines":[{"text":"text"}]}]}`},
		{"a\\*b\\*c and \\# not", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"a*b*c and # not"}]}]}`},
		{"line one  \nline two", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"line one\nline two"}]}]}`},
		{"see <https://example.com/x> now", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"see "},{"text":"https://example.com/x","link":"https://example.com/x"},{"text":" now"}]}]}`},
		{"[bad](javascript:alert(1)) link", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"bad link"}]}]}`},
		{"***both*** and __bold__ and _it_", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"both","bold":true,"italic":true},{"text":" and "},{"text":"bold","bold":true},{"text":" and "},{"text":"it","italic":true}]}]}`},
		{"snake_case_word and 2*3*4", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"snake_case_word and 2"},{"text":"3","italic":true},{"text":"4"}]}]}`},
		{"<!-- gone -->\n\nvisible", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"visible"}]}]}`},
		{"| a | b |\n|---|---|\n| x \\| y | z |", `{"blocks":[{"kind":"table","rows":[[[{"text":"a"}],[{"text":"b"}]],[[{"text":"x | y"}],[{"text":"z"}]]],"header":true}]}`},
		{"5. five\n6. six", `{"blocks":[{"kind":"numbered","items":[[{"kind":"paragraph","inlines":[{"text":"five"}]}],[{"kind":"paragraph","inlines":[{"text":"six"}]}]],"start":5}]}`},
		{"    indented code\n    more", `{"blocks":[{"kind":"code","text":"indented code\nmore"}]}`},
		{"a &amp; b &copy; &unknown; &#65;", `{"blocks":[{"kind":"paragraph","inlines":[{"text":"a \u0026 b © \u0026unknown; A"}]}]}`},
	} {
		d, err := ParseMarkdown(tc.md)
		if err != nil {
			t.Errorf("%q: %v", tc.md, err)
			continue
		}
		if got := canon(t, d); got != tc.want {
			t.Errorf("%q:\n got %s\nwant %s", tc.md, got, tc.want)
		}
	}
}

func TestHTMLReader(t *testing.T) {
	src := `<!DOCTYPE html><html><head><title>My &amp; page</title><meta name="author" content="Ann"><style>p{color:red}</style><script>alert(1)</script></head>
<body><h1>Head <em>one</em></h1><p>Hello <b>bold</b> and <a href="https://x.example/a?b=1&amp;c=2">link</a>, <a href="javascript:alert(1)">evil</a>,
 <a href="data:text/html,x">data</a>.<br>Next&nbsp;line</p>
<ul><li>one<ul><li>inner</li></ul></li><li>two</li></ul>
<ol start="3"><li>three</li></ol>
<pre><code class="language-py">x = 1
  y = 2</code></pre>
<table><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr></tbody></table>
<blockquote><p>quote</p></blockquote><hr>
<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(pixelPNG(4, 3)) + `" alt="pic">
<img src="https://tracker.example/p.png" alt="remote">
<iframe src="https://evil.example"></iframe><script>document.write('x')</script><div onclick="x()">plain div</div></body></html>`
	d, err := ParseHTML(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "My & page" || d.Author != "Ann" {
		t.Errorf("title %q author %q", d.Title, d.Author)
	}
	text := WriteText(d)
	for _, bad := range []string{"alert", "evil.example", "color:red", "document.write", "tracker.example"} {
		if strings.Contains(text, bad) {
			t.Errorf("text contains %q:\n%s", bad, text)
		}
	}
	for _, good := range []string{"Head one", "Hello bold and link (https://x.example/a?b=1&c=2), evil, data.\nNext\u00a0line", "  - inner", "3. three", "A | B", "> quote", "[image: pic]", "remote", "plain div"} {
		if !strings.Contains(text, good) {
			t.Errorf("text lacks %q:\n%s", good, text)
		}
	}
	var hasImage, hasCode bool
	for _, b := range d.Blocks {
		if b.Kind == Picture && b.Image != nil && b.Image.Width == 4 {
			hasImage = true
		}
		if b.Kind == Code && b.Lang == "py" && b.Text == "x = 1\n  y = 2" {
			hasCode = true
		}
	}
	if !hasImage || !hasCode {
		t.Errorf("image %v code %v", hasImage, hasCode)
	}
	found := false
	for _, n := range d.Notes {
		if strings.Contains(n, "Links that do not start") {
			found = true
		}
	}
	if !found {
		t.Errorf("notes: %v", d.Notes)
	}
}

func TestHTMLOutputIsSafe(t *testing.T) {
	nasty := `<script>alert(1)</script>" onmouseover="x`
	d := &Document{Title: nasty, Author: nasty, Blocks: []Block{
		{Kind: Heading, Level: 1, Inlines: []Inline{{Text: nasty}}},
		{Kind: Paragraph, Inlines: []Inline{{Text: nasty, Link: "javascript:alert(1)"}, {Text: "ok", Link: "https://example.com/?a=\"><script>"}, {Text: "mail", Link: "mailto:a@b.example"}}},
		{Kind: Code, Text: nasty, Lang: `x" onload="y`},
		{Kind: Table, Rows: [][][]Inline{{{{Text: nasty}}}}},
		{Kind: Picture, Image: &Image{Data: pixelPNG(2, 2), Mime: "image/png", Width: 2, Height: 2, Alt: nasty}},
	}}
	out := WriteHTML(d)
	for _, bad := range []string{"<script", "javascript:", "style=", "onmouseover=\"", "onload=\"", "onerror"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, `href="mailto:a@b.example" rel="noopener noreferrer"`) {
		t.Error("mailto link missing")
	}
	// And it reads back as the same text.
	back, err := ParseHTML(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(WriteText(back), nasty) {
		t.Errorf("the text did not survive: %s", WriteText(back))
	}
}

func TestPicturesSurvive(t *testing.T) {
	d := &Document{Blocks: []Block{
		{Kind: Paragraph, Inlines: []Inline{{Text: "before"}}},
		{Kind: Picture, Image: must(newImage(pixelPNG(40, 30), "a png"))},
		{Kind: Picture, Image: must(newImage(pixelJPEG(50, 20), "a jpeg"))},
		{Kind: Paragraph, Inlines: []Inline{{Text: "after"}}},
	}}
	for _, f := range []string{FormatMD, FormatHTML, FormatDOCX, FormatPDF} {
		out, err := Convert(d, f, Options{Store: true})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		var back *Document
		switch f {
		case FormatMD:
			back, err = ParseMarkdown(string(out.Data))
		case FormatHTML:
			back, err = ParseHTML(string(out.Data))
		case FormatDOCX:
			back, err = ReadDOCX(out.Data)
		case FormatPDF:
			back, err = ReadPDF(out.Data)
			if err == nil && len(back.Blocks) != 2 {
				t.Errorf("pdf text: %v", back.Blocks)
			}
			if err == nil && !strings.Contains(strings.Join(back.Notes, "|"), "2 pictures") {
				t.Errorf("pdf notes: %v", back.Notes)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(back.Blocks) != 4 || back.Blocks[1].Image == nil || back.Blocks[2].Image == nil {
			t.Fatalf("%s: %+v", f, back.Blocks)
		}
		for i, want := range []*Image{d.Blocks[1].Image, d.Blocks[2].Image} {
			got := back.Blocks[i+1].Image
			if !bytes.Equal(got.Data, want.Data) || got.Width != want.Width || got.Height != want.Height || got.Mime != want.Mime {
				t.Errorf("%s: picture %d changed: %dx%d %s", f, i, got.Width, got.Height, got.Mime)
			}
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestPDFWriterDetails(t *testing.T) {
	// Many pages, wrapped long words, tables across pages, characters the fonts lack.
	var sb strings.Builder
	for i := range 400 {
		fmt.Fprintf(&sb, "Paragraph %d with enough words to wrap around the line and then some more words, plus a loooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooong word. Unicode: é ü 日本 😀 “quoted”.\n\n", i)
	}
	sb.WriteString("| a | b |\n|---|---|\n")
	for i := range 120 {
		fmt.Fprintf(&sb, "| row %d | %s |\n", i, strings.Repeat("cell text ", i%7+1))
	}
	sb.WriteString("\n```\n" + strings.Repeat("a very long line of code ", 20) + "\n" + strings.Repeat("x\n", 150) + "```\n")
	d := mustDoc(t, sb.String())
	out, err := Convert(d, FormatPDF, Options{Store: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Notes) == 0 || !strings.Contains(out.Notes[0], "replaced by ?") {
		t.Errorf("notes: %v", out.Notes)
	}
	back, err := ReadPDF(out.Data)
	if err != nil {
		t.Fatal(err)
	}
	text := WriteText(back)
	for _, want := range []string{"Paragraph 0 with", "Paragraph 399", "row 119", "Unicode: é ü ?? ? “quoted”.", "a very long line"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q", want)
		}
	}
	if n := strings.Count(string(out.Data), "/Type /Page "); n < 10 {
		t.Errorf("%d pages", n)
	}
	// It is deterministic.
	again, _ := Convert(d, FormatPDF, Options{Store: true})
	if !bytes.Equal(again.Data, out.Data) {
		t.Error("the PDF is not deterministic")
	}
	// Letter and A4 differ in the page box only.
	letter, _ := Convert(d, FormatPDF, Options{PageSize: "letter", Store: true})
	if !bytes.Contains(letter.Data, []byte("/MediaBox [0 0 612 792]")) || !bytes.Contains(out.Data, []byte("/MediaBox [0 0 595 842]")) {
		t.Error("page sizes")
	}
}

func TestDOCXHostile(t *testing.T) {
	doc := func(xml string) []byte {
		return zipOf(t, ooxml.File{Name: "word/document.xml", Data: []byte(xml)})
	}
	var many []ooxml.File
	for i := range 2500 {
		many = append(many, ooxml.File{Name: fmt.Sprintf("f%d", i), Data: []byte("x")})
	}
	encrypted := doc("<w:document/>")
	binary.LittleEndian.PutUint16(encrypted[6:], 1)
	central := bytes.LastIndex(encrypted, []byte{'P', 'K', 1, 2})
	binary.LittleEndian.PutUint16(encrypted[central+8:], 1)
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"not a zip":     {[]byte("PK\x03\x04 nope"), "not a ZIP-based"},
		"legacy doc":    {append([]byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"), make([]byte, 600)...), ".doc"},
		"zip bomb":      {zipOf(t, ooxml.File{Name: "word/document.xml", Data: make([]byte, 60<<20)}), "zip bomb"},
		"many entries":  {zipOf(t, many...), "2500 entries"},
		"encrypted":     {encrypted, "password"},
		"no document":   {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte("<x/>")}), "not a Word document"},
		"doctype":       {doc(`<!DOCTYPE x [<!ENTITY a "aaaa">]><w:document>&a;</w:document>`), "DOCTYPE"},
		"deep":          {doc(strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)), "nested"},
		"malformed":     {doc("<w:document><w:body><w:p></w:body>"), "not well formed"},
		"empty":         {doc(`<w:document xmlns:w="x"><w:body/></w:document>`), "empty"},
		"bad image rel": {doc(`<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>hi</w:t></w:r></w:p></w:body></w:document>`), ""},
	} {
		d, err := Read(tc.data, "x.docx")
		if tc.want == "" {
			if err != nil || d == nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %q does not mention %q", name, err, tc.want)
		}
	}
	if _, err := Read([]byte("plain text, not a docx"), "x.docx"); !errors.Is(err, ooxml.ErrNotZip) {
		t.Errorf("text named .docx: %v", err)
	}
	// Unsafe links and hidden content in a Word file.
	d, err := Read(zipOf(t,
		ooxml.File{Name: "word/document.xml", Data: []byte(`<w:document xmlns:w="w" xmlns:r="r"><w:body><w:p><w:hyperlink r:id="rId1"><w:r><w:t>click</w:t></w:r></w:hyperlink><w:del><w:r><w:delText>removed</w:delText></w:r></w:del></w:p></w:body></w:document>`)},
		ooxml.File{Name: "word/_rels/document.xml.rels", Data: []byte(`<Relationships><Relationship Id="rId1" Type="x/hyperlink" Target="javascript:alert(1)" TargetMode="External"/></Relationships>`)},
	), "x.docx")
	if err != nil {
		t.Fatal(err)
	}
	if d.Blocks[0].Inlines[0].Link != "" || strings.Contains(WriteText(d), "removed") {
		t.Errorf("%+v", d.Blocks[0])
	}
}

func TestPDFHostile(t *testing.T) {
	text := "BT /F1 12 Tf 72 700 Td (Hello PDF world) Tj ET"
	good := onePagePDF(text, helv, "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form /BBox [0 0 1 1]", "/Fm0 Do"))
	d, err := Read(good, "a.pdf")
	if err != nil || !strings.Contains(WriteText(d), "Hello PDF world") {
		t.Fatalf("%v %v", d, err)
	}
	encrypted := makePDF([]string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [] /Count 0 >>"}, "/Encrypt << /Filter /Standard /V 1 >>")
	cyclicTree := makePDF([]string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [2 0 R] /Count 1 >>"}, "")
	noPages := makePDF([]string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [] /Count 0 >>"}, "")
	selfForm := onePagePDF("/Fm0 Do BT /F1 12 Tf 72 700 Td (deep) Tj ET", helv, "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form /BBox [0 0 1 1] /Resources << /XObject << /Fm0 7 0 R >> >>", "/Fm0 Do /Fm0 Do BT /F1 12 Tf 72 600 Td (inside) Tj ET"))
	scanned := onePagePDF("q 612 0 0 792 0 0 cm /Im0 Do Q", helv, "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form", ""))
	emptyText := onePagePDF("BT /F1 12 Tf 72 700 Td ( ) Tj ET", helv, "<< /Type /XObject /Subtype /Image /Width 1 /Height 1 >>", stream("/Type /XObject /Subtype /Form", ""))
	for name, tc := range map[string]struct {
		data []byte
		want error
	}{
		"encrypted":   {encrypted, ErrEncrypt},
		"truncated":   {good[:len(good)/2], ErrCorrupt},
		"cyclic tree": {cyclicTree, ErrCorrupt},
		"no pages":    {noPages, ErrCorrupt},
		"garbage":     {append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{0xff, 0x00, 'x'}, 500)...), ErrCorrupt},
	} {
		_, err := ReadPDF(tc.data)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ReadPDF(selfForm); err != nil {
		t.Errorf("self-referencing form: %v", err)
	} else {
		d, _ := ReadPDF(selfForm)
		if !strings.Contains(WriteText(d), "deep") || !strings.Contains(strings.Join(d.Notes, "|"), "could not be read") {
			t.Errorf("self form: %s %v", WriteText(d), d.Notes)
		}
	}
	for name, data := range map[string][]byte{"scanned": scanned, "blank text": emptyText} {
		d, err := ReadPDF(data)
		if err != nil || !d.NoText || len(d.Blocks) != 0 {
			t.Errorf("%s: %v %+v", name, err, d)
			continue
		}
		if _, err := Convert(d, FormatMD, Options{}); !errors.Is(err, ErrScanned) {
			t.Errorf("%s convert: %v", name, err)
		}
	}
	if d, _ := ReadPDF(scanned); !strings.Contains(strings.Join(d.Notes, "|"), "scan") {
		t.Errorf("scanned notes: %v", d.Notes)
	}
}

func TestPDFFontsAndOperators(t *testing.T) {
	cmap := `/CIDInit /ProcSet findresource begin 12 dict begin begincmap
1 begincodespacerange <0000> <FFFF> endcodespacerange
2 beginbfchar <0001> <0048> <0002> <0069> endbfchar
1 beginbfrange <0003> <0005> <0041> endbfrange
endcmap`
	type0 := "<< /Type /Font /Subtype /Type0 /BaseFont /AAAAAA+Some-Bold /Encoding /Identity-H /DescendantFonts [6 0 R] /ToUnicode 7 0 R >>"
	content := `BT /F1 12 Tf 72 700 Td <00010002> Tj ET
BT /F1 12 Tf 72 680 Td <000300040005> Tj ET
BT /F2 12 Tf 1 0 0 1 72 660 Tm [(Ke) 20 (rn) -300 (ing)] TJ ET
BT /F2 12 Tf 72 640 Td 14 TL (Caf\351 \(ok\)) Tj T* (next line) Tj ET
q 2 0 0 2 0 0 cm BT /F2 6 Tf 20 200 Td (scaled) Tj ET Q
BI /W 1 /H 1 /BPC 8 /CS /G ID x EI
BT /F2 12 Tf 72 100 Td (after inline image) Tj ET`
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 8 0 R >>",
		type0,
		helv,
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Some-Bold /DW 500 /W [1 [600 400] 3 5 700] /FontDescriptor << /Flags 4 >> >>",
		stream("", cmap),
		stream("", content),
	}
	d, err := ReadPDF(makePDF(objs, ""))
	if err != nil {
		t.Fatal(err)
	}
	text := WriteText(d)
	for _, want := range []string{"Hi", "ABC", "Kern ing", "Café (ok)", "next line", "scaled", "after inline image"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestReadDispatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		kind Kind
	}{
		{"a.md", "# Title\n\ntext", Heading},
		{"a.html", "<h2>T</h2>", Heading},
		{"a.txt", "# not a heading", Paragraph},
		{"noname", "<!DOCTYPE html><html><body><h1>x</h1></body></html>", Heading},
		{"noname", "plain words", Paragraph},
	} {
		d, err := Read([]byte(tc.data), tc.name)
		if err != nil || d.Blocks[0].Kind != tc.kind {
			t.Errorf("%s %q: %v %+v", tc.name, tc.data, err, d)
		}
	}
	if _, err := Read([]byte{0xff, 0xfe, 0x00, 0x41}, "a.md"); !errors.Is(err, ErrNoText) {
		t.Errorf("binary: %v", err)
	}
	if _, err := Read(make([]byte, MaxText+1), "a.md"); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("huge text: %v", err)
	}
	if _, err := Convert(&Document{}, FormatMD, Options{}); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty convert: %v", err)
	}
	if _, err := Convert(mustDoc(t, "x"), "rtf", Options{}); err == nil {
		t.Error("unknown format")
	}
}

func TestDeepNesting(t *testing.T) {
	// Lists, quotes and tags nested far deeper than the limits must not blow up.
	md := strings.Repeat("> ", 500) + "deep\n\n"
	for i := range 300 {
		md += strings.Repeat("  ", i) + "- item\n"
	}
	if d, err := ParseMarkdown(md); err != nil || d == nil {
		t.Errorf("markdown: %v", err)
	}
	html := strings.Repeat("<div><blockquote><ul><li>", 400) + "deep" + strings.Repeat("</li></ul></blockquote></div>", 400)
	d, err := ParseHTML(html)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(WriteText(d), "deep") {
		t.Error("the text is gone")
	}
	for _, f := range []string{FormatPDF, FormatDOCX, FormatMD, FormatHTML, FormatTXT} {
		if _, err := Convert(d, f, Options{Store: true}); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func FuzzRead(f *testing.F) {
	d := mustDoc(&testing.T{}, sampleMD)
	for _, fm := range []string{FormatPDF, FormatDOCX, FormatHTML, FormatMD} {
		if out, err := Convert(d, fm, Options{Store: true}); err == nil {
			f.Add(out.Data)
		}
	}
	f.Add(onePagePDF("BT /F1 12 Tf 72 700 Td (x) Tj ET", helv, "<< >>", "<< >>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := Read(data, "")
		if err != nil || doc == nil || len(doc.Blocks) == 0 {
			return
		}
		for _, fm := range []string{FormatMD, FormatHTML, FormatTXT, FormatDOCX, FormatPDF} {
			if _, err := Convert(doc, fm, Options{Store: true}); err != nil && !strings.Contains(err.Error(), "too many") && !strings.Contains(err.Error(), "limit") {
				t.Fatalf("%s: %v", fm, err)
			}
		}
	})
}

// Text made of brackets, links that never close and reference lines must read
// in time that grows with the text, not with its square.
func TestHostileMarkdownIsLinear(t *testing.T) {
	cases := map[string]string{
		"brackets":   strings.Repeat("[", 80000),
		"images":     strings.Repeat("![a](b", 100000),
		"references": strings.Repeat("[a]: http://x\n", 50000) + strings.Repeat("[a] ", 50000),
		"titles":     strings.Repeat(`[a](b "`, 60000),
		"angle":      strings.Repeat("[a](<", 60000),
		"spaces":     "[a](" + strings.Repeat(" ", 200000),
	}
	for name, text := range cases {
		start := time.Now()
		if _, err := ParseMarkdown(text); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if d, limit := time.Since(start), raceSlowdown*500*time.Millisecond; d > limit {
			t.Errorf("%s took %v, want under %v", name, d, limit)
		}
	}
}

// A link that is there is still found among other text.
func TestLinksSurviveTheScanBudget(t *testing.T) {
	d := mustDoc(t, "See [the docs](https://example.com/a \"title\") and ![pic](x.png) for [more](<https://example.com/b>).")
	var links []string
	for _, b := range d.Blocks {
		for _, in := range b.Inlines {
			if in.Link != "" {
				links = append(links, in.Link)
			}
		}
	}
	if len(links) != 2 {
		t.Errorf("links = %v, want 2", links)
	}
}
