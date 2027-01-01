//go:build e2e

package e2e

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/docconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

func TestDocumentConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/document-converter/")
	lastCopied := recordClipboard(t, p)

	disabled := func(selector string) bool {
		var off bool
		p.run(&off, `(selector) => document.querySelector(selector).disabled`, selector)
		return off
	}
	hidden := func(selector string) bool {
		var off bool
		p.run(&off, `(selector) => document.querySelector(selector).hidden`, selector)
		return off
	}
	noBadText := func(what string) {
		t.Helper()
		var page string
		p.run(&page, `() => document.querySelector('.bench').textContent + document.querySelector('#dc-output').value`)
		for _, bad := range []string{"NaN", "undefined", "[object"} {
			if strings.Contains(page, bad) {
				t.Errorf("%s: the page says %q", what, bad)
			}
		}
	}
	noProblems := func(what string) {
		t.Helper()
		if text, kind := p.status("#dc-status"); kind == "error" {
			t.Errorf("%s: the status is the error %q", what, text)
		}
		noBadText(what)
	}
	ready := func(format string) {
		t.Helper()
		p.wait("the "+format+" file", `() => document.getElementById('dc-output-note').textContent.includes('is ready')`)
	}

	// Nothing is loaded yet.
	if !disabled("#dc-download") || !disabled("#dc-copy") || !hidden("#dc-preview") || !hidden("#dc-banner") || !hidden("#dc-notes") {
		t.Error("the page starts with a result")
	}

	// The sample is read into a structure preview and a summary.
	p.click("#dc-sample-md")
	p.wait("the sample", `() => !document.getElementById('dc-preview').hidden && !document.getElementById('dc-download').disabled`)
	source := p.value("#dc-input")
	doc, err := docconv.ParseMarkdown(source)
	if err != nil {
		t.Fatal(err)
	}
	if h1 := p.texts("#dc-preview h1"); len(h1) != 1 || h1[0] != "Quarterly report" {
		t.Errorf("the preview headings are %v", h1)
	}
	if n := len(p.texts("#dc-preview table tr")); n != 4 {
		t.Errorf("the preview table has %d rows", n)
	}
	stats := doc.Stats()
	if summary := p.text("#dc-summary"); !strings.Contains(summary, fmt.Sprintf("%d words", stats.Words)) || !strings.Contains(summary, "1 table") || !strings.Contains(summary, "4 headings") {
		t.Errorf("the summary is %q", summary)
	}
	var links int
	p.run(&links, `() => document.querySelectorAll('#dc-preview a, #dc-preview script, #dc-preview img, #dc-preview [href]').length`)
	if links != 0 {
		t.Errorf("the preview holds %d links or active elements", links)
	}
	noProblems("sample")

	// PDF is the default target, A4 first and then Letter.
	ready("PDF")
	name, data := p.download(func() { p.click("#dc-download") })
	if name != "document.pdf" || !bytes.HasPrefix(data, []byte("%PDF-1.4")) || !bytes.Contains(data, []byte("595 842")) {
		t.Errorf("the PDF download is %q (%.40q)", name, data)
	}
	back, err := docconv.Read(data, name)
	if err != nil || !strings.Contains(docconv.WriteText(back), "Quarterly report") || !strings.Contains(docconv.WriteText(back), "North") {
		t.Errorf("the PDF reads back as %v (%v)", docconv.WriteText(back), err)
	}
	p.set("#dc-page-size", "letter")
	ready("Letter PDF")
	_, data = p.download(func() { p.click("#dc-download") })
	if !bytes.Contains(data, []byte("612 792")) || bytes.Contains(data, []byte("595 842")) {
		t.Error("the Letter PDF has the wrong page size")
	}
	if !disabled("#dc-copy") || p.value("#dc-output") != "" {
		t.Error("a binary file is offered as text")
	}

	// Word: read back by the engine to the same structure.
	p.set("#dc-format", "docx")
	ready("Word")
	name, data = p.download(func() { p.click("#dc-download") })
	if name != "document.docx" {
		t.Errorf("the Word download is named %q", name)
	}
	word, err := docconv.Read(data, name)
	if err != nil {
		t.Fatal(err)
	}
	// A Word file has no language for a code block; everything else comes back.
	if got, want := docconv.WriteMarkdown(word), strings.Replace(docconv.WriteMarkdown(doc), "```js", "```", 1); got != want {
		at := 0
		for at < len(got) && at < len(want) && got[at] == want[at] {
			at++
		}
		t.Errorf("the Word file reads back differently from byte %d: %q, want %q", at, got[max(0, at-30):min(len(got), at+30)], want[max(0, at-30):min(len(want), at+30)])
	}
	if pkg, err := ooxml.Open(data, docconv.Limits); err != nil || !pkg.Has("[Content_Types].xml") || !pkg.Has("word/document.xml") || !pkg.Has("word/styles.xml") {
		t.Errorf("the Word file is not a complete package: %v", err)
	}

	// The text formats match the engine and can be copied.
	for _, tc := range []struct{ format, want string }{
		{"md", docconv.WriteMarkdown(doc)},
		{"html", docconv.WriteHTML(doc)},
		{"txt", docconv.WriteText(doc)},
	} {
		p.set("#dc-format", tc.format)
		p.wait("the "+tc.format, `(want) => document.getElementById('dc-output').value.length > 0 && document.getElementById('dc-output').value.startsWith(want.slice(0, 20))`, tc.want)
		if got := p.value("#dc-output"); got != tc.want {
			t.Errorf("%s is\n%q\nwant\n%q", tc.format, got, tc.want)
		}
		if disabled("#dc-copy") {
			t.Errorf("%s cannot be copied", tc.format)
		}
		if got := lastCopiedAfter(p, "#dc-copy", lastCopied); got != tc.want {
			t.Errorf("Copy of %s gave %q", tc.format, got)
		}
		name, data := p.download(func() { p.click("#dc-download") })
		if name != "document."+tc.format || string(data) != tc.want {
			t.Errorf("the %s download is %q", tc.format, name)
		}
	}
	p.set("#dc-format", "html")
	if got := p.value("#dc-output"); strings.Contains(got, "<script") || strings.Contains(got, "style=") || !strings.Contains(got, "<h1>Quarterly report</h1>") {
		t.Errorf("the HTML is not the safe page: %.300s", got)
	}

	// Files are read from the drop zone, and the name carries over.
	wordFile := tempFile(t, "Annual Report.docx", must2(docconv.Convert(doc, docconv.FormatDOCX, docconv.Options{})).Data)
	p.click("#dc-clear")
	if !hidden("#dc-preview") || !disabled("#dc-download") {
		t.Error("Clear leaves a result")
	}
	p.choose("#dc-drop", wordFile)
	p.wait("the uploaded Word file", `() => !document.getElementById('dc-preview').hidden`)
	if !strings.Contains(p.text("#dc-status"), "Annual Report.docx") {
		t.Errorf("the status is %q", p.text("#dc-status"))
	}
	p.set("#dc-format", "md")
	p.wait("Markdown", `() => document.getElementById('dc-output').value.includes('# Quarterly report')`)
	name, data = p.download(func() { p.click("#dc-download") })
	if name != "Annual_Report.md" || string(data) != docconv.WriteMarkdown(word) {
		t.Errorf("the Markdown download is %q: %.80q", name, data)
	}
	noProblems("uploaded Word file")

	pdfFile := tempFile(t, "slides.pdf", must2(docconv.Convert(doc, docconv.FormatPDF, docconv.Options{})).Data)
	p.choose("#dc-drop", pdfFile)
	p.wait("the uploaded PDF", `() => document.getElementById('dc-status').textContent.includes('slides.pdf') && !document.getElementById('dc-preview').hidden`)
	p.set("#dc-format", "txt")
	p.wait("the PDF text", `() => document.getElementById('dc-output').value.includes('Quarterly report')`)
	noProblems("uploaded PDF")

	htmlFile := tempFile(t, "page.html", []byte(`<h1>Hello</h1><p>one <b>two</b><script>alert(1)</script></p>`))
	p.choose("#dc-drop", htmlFile)
	p.wait("the uploaded HTML", `() => document.getElementById('dc-output').value.includes('Hello')`)
	if got := p.value("#dc-output"); strings.Contains(got, "alert") {
		t.Errorf("a script survived: %q", got)
	}

	// Pasted HTML and plain text are read too.
	p.click("#dc-sample-html")
	p.wait("the sample HTML", `() => document.querySelector('#dc-preview h1') && document.querySelector('#dc-preview h1').textContent === 'Meeting notes'`)
	p.set("#dc-format", "pdf")
	ready("the HTML sample as PDF")
	noProblems("sample HTML")

	// Failure paths: each is said plainly, nothing is converted, nothing is NaN.
	bomb := must2(ooxml.Write([]ooxml.File{{Name: "word/document.xml", Data: make([]byte, 60<<20)}}, false))
	encryptedDoc := must2(ooxml.Write([]ooxml.File{{Name: "word/document.xml", Data: []byte("<w:document/>")}}, false))
	binary.LittleEndian.PutUint16(encryptedDoc[bytes.LastIndex(encryptedDoc, []byte{'P', 'K', 1, 2})+8:], 1)
	encryptedPDF := pdfOf([]string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [] /Count 0 >>"}, "/Encrypt << /Filter /Standard /V 1 >>")
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"bomb.docx", bomb, "zip bomb"},
		{"locked.docx", encryptedDoc, "password"},
		{"corrupt.docx", []byte("PK\x03\x04 but not a package"), "not a ZIP-based"},
		{"text.docx", []byte("this is not a Word file"), "not a ZIP-based"},
		{"legacy.docx", append([]byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"), make([]byte, 600)...), ".doc"},
		{"locked.pdf", encryptedPDF, "encrypted"},
		{"broken.pdf", []byte("%PDF-1.4\nnot really a pdf at all"), "damaged"},
		{"text.pdf", []byte("plain text"), "not a PDF"},
		{"empty.txt", []byte("  \n"), "empty"},
		{"binary.md", []byte{0xff, 0xfe, 0x00, 0x01}, "not valid UTF-8"},
		{"huge.txt", bytes.Repeat([]byte("a"), 65<<20), "the limit for this tool"},
	} {
		p.choose("#dc-drop", tempFile(t, tc.name, tc.data))
		p.waitFor(waitTimeout, tc.name+" to be refused", `(want) => document.querySelector('#dc-status .status-error').textContent.includes(want)`, tc.want)
		text, kind := p.status("#dc-status")
		if kind != "error" || strings.ContainsAny(text, "\n") {
			t.Errorf("%s: the status is %q (%s)", tc.name, text, kind)
		}
		if !disabled("#dc-download") || !hidden("#dc-preview") || p.value("#dc-output") != "" {
			t.Errorf("%s: a result is still offered", tc.name)
		}
		noBadText(tc.name)
	}

	// A PDF of pictures only is named for what it is.
	scanned := must2(docconv.Read(onePageScan(), "scan.pdf"))
	if !scanned.NoText {
		t.Fatal("the fixture is not a scan")
	}
	p.choose("#dc-drop", tempFile(t, "scan.pdf", onePageScan()))
	p.wait("the scan banner", `() => !document.getElementById('dc-banner').hidden`)
	if banner := p.text("#dc-banner"); !strings.Contains(banner, "no text") || !strings.Contains(banner, "optical character recognition") {
		t.Errorf("the banner is %q", banner)
	}
	if !disabled("#dc-download") || !hidden("#dc-preview") || !hidden("#dc-summary") {
		t.Error("a scan is offered for conversion")
	}
	p.click("#dc-sample-md")
	p.wait("the banner to go", `() => document.getElementById('dc-banner').hidden`)

	// Pasted text in Markdown with an unsafe link never becomes one.
	p.fill("#dc-input", "[click](javascript:alert(1)) and <script>alert(2)</script> text\n")
	p.wait("the unsafe paste", `() => document.getElementById('dc-notes').textContent.includes('Raw HTML')`)
	var active int
	p.run(&active, `() => document.querySelectorAll('#dc-preview a, #dc-preview script').length`)
	if active != 0 || hidden("#dc-notes") || !strings.Contains(p.text("#dc-notes"), "Raw HTML") {
		t.Errorf("the preview holds %d active elements; the notes say %q", active, p.text("#dc-notes"))
	}
	p.noInlineStyles()

	// A loaded document still fits a narrow screen.
	p.viewport(320, 640, true)
	p.open(baseURL + "/tools/document-converter/")
	p.click("#dc-sample-md")
	p.wait("the sample", `() => !document.getElementById('dc-preview').hidden`)
	if wide := overflow(p); wide != "" {
		t.Errorf("a loaded document at 320 pixels: %s", wide)
	}
	p.set("#dc-format", "html")
	p.wait("the HTML", `() => document.getElementById('dc-output').value.startsWith('<!DOCTYPE html>')`)
	if wide := overflow(p); wide != "" {
		t.Errorf("the HTML result at 320 pixels: %s", wide)
	}
}

// onePageScan is a PDF whose page is a picture and nothing else.
func onePageScan() []byte {
	content := "q 612 0 0 792 0 0 cm /Im0 Do Q"
	return pdfOf([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im0 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length 1 >>\nstream\n\x80\nendstream",
	}, "")
}

// pdfOf builds a small PDF from its objects, with a good cross-reference table.
func pdfOf(objs []string, trailer string) []byte {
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
