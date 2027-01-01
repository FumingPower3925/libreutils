//go:build e2e

package e2e

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
	"github.com/FumingPower3925/libreutils/pkg/tools/sheetconv"
)

func TestSpreadsheetConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/spreadsheet-converter/")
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
	rows := func() [][]string {
		var list [][]string
		p.run(&list, `() => Array.from(document.querySelectorAll('#sc-preview-body > tr'), (tr) => Array.from(tr.cells, (cell) => cell.textContent))`)
		return list
	}
	noBadText := func(what string) {
		t.Helper()
		for _, bad := range []string{"NaN", "undefined", "[object"} {
			var page string
			p.run(&page, `() => document.querySelector('.bench').textContent + document.querySelector('#sc-output').value`)
			if strings.Contains(page, bad) {
				t.Errorf("%s: the page says %q", what, bad)
			}
		}
	}

	noProblems := func(what string) {
		t.Helper()
		if text, kind := p.status("#sc-status"); kind == "error" {
			t.Errorf("%s: the status is the error %q", what, text)
		}
		noBadText(what)
	}

	// Nothing is loaded yet.
	if !disabled("#sc-download") || !disabled("#sc-copy") || !hidden("#sc-preview") || !hidden("#sc-sheet-tabs") {
		t.Error("the page starts with a result")
	}

	// The sample workbook has two sheets, shown as tabs and as a table.
	p.click("#sc-sample-workbook")
	p.wait("the sample workbook", `() => document.querySelectorAll('#sc-sheet-tabs > button').length === 2`)
	if tabs := p.texts("#sc-sheet-tabs > button"); !reflect.DeepEqual(tabs, []string{"Sales", "Team"}) {
		t.Errorf("the tabs are %v", tabs)
	}
	if summary := p.text("#sc-summary"); !strings.Contains(summary, "2 sheets") || !strings.Contains(summary, "Sales: 5 rows × 6 columns") {
		t.Errorf("the summary is %q", summary)
	}
	sampleText := p.value("#sc-input")
	book, err := sheetconv.Read([]byte(sampleText), "a.json")
	if err != nil {
		t.Fatal(err)
	}
	table := rows()
	if len(table) != 5 || !reflect.DeepEqual(table[0], []string{"1", "region", "product", "units", "price", "shipped", "paid"}) || table[4][3] != "18" || table[3][5] != "2026-02-02T09:30:00" || table[2][6] != "FALSE" {
		t.Errorf("the preview is %v", table)
	}
	if !reflect.DeepEqual(p.texts("#sc-preview-head th"), []string{"#", "A", "B", "C", "D", "E", "F"}) {
		t.Errorf("the preview header is %v", p.texts("#sc-preview-head th"))
	}
	noProblems("sample workbook")

	// Every output format matches what the engine writes for the same cells.
	p.set("#sc-format", "csv")
	wantCSV := sheetconv.WriteCSV(&book.Sheets[0], sheetconv.Options{Header: true})
	p.wait("the CSV", `() => document.getElementById('sc-output').value !== ''`)
	if got := p.value("#sc-output"); got != wantCSV {
		t.Errorf("CSV is\n%q\nwant\n%q", got, wantCSV)
	}
	if got := lastCopiedAfter(p, "#sc-copy", lastCopied); got != wantCSV {
		t.Errorf("Copy gave %q", got)
	}
	p.set("#sc-delimiter", ";")
	if got := p.value("#sc-output"); got != sheetconv.WriteCSV(&book.Sheets[0], sheetconv.Options{Delimiter: ';'}) {
		t.Errorf("semicolon CSV is %q", got)
	}
	p.click("#sc-bom")
	if got := p.value("#sc-output"); !strings.HasPrefix(got, "\ufeff") {
		t.Error("no byte order mark")
	}
	p.click("#sc-bom")
	p.set("#sc-format", "tsv")
	if got := p.value("#sc-output"); !strings.Contains(got, "region\tproduct\tunits") {
		t.Errorf("TSV is %q", got)
	}
	p.set("#sc-format", "md")
	if got, want := p.value("#sc-output"), sheetconv.WriteMarkdown(&book.Sheets[0], sheetconv.Options{Header: true}); got != want || !strings.Contains(got, "| ---: |") {
		t.Errorf("Markdown is\n%s\nwant\n%s", got, want)
	}
	p.set("#sc-format", "json")
	p.wait("the JSON options", `() => !document.getElementById('sc-json-field').hidden`)
	if got, want := p.value("#sc-output"), sheetconv.WriteJSON(book, 0, sheetconv.Options{Header: true, Objects: true, Pretty: true}); got != want {
		// The shape starts as objects and indented, with the header row on.
		t.Errorf("JSON is\n%s\nwant\n%s", got, want)
	}
	p.set("#sc-json-shape", "rows")
	p.click("#sc-pretty")
	if got, want := p.value("#sc-output"), sheetconv.WriteJSON(book, 0, sheetconv.Options{Header: true}); got != want {
		t.Errorf("JSON rows are\n%s\nwant\n%s", got, want)
	}
	p.click("#sc-all-sheets")
	if got, want := p.value("#sc-output"), sheetconv.WriteJSON(book, 0, sheetconv.Options{Header: true, AllSheets: true}); got != want {
		t.Errorf("JSON of all sheets is\n%s\nwant\n%s", got, want)
	}
	p.click("#sc-all-sheets")
	p.click("#sc-pretty")
	p.set("#sc-json-shape", "objects")

	// A second sheet changes the output and the file name.
	p.click("#sc-sheet-tabs > button:nth-child(2)")
	p.wait("the second sheet", `() => document.querySelector('#sc-preview-body > tr > td').textContent === 'Name'`)
	if got, want := p.value("#sc-output"), sheetconv.WriteJSON(book, 1, sheetconv.Options{Header: true, Objects: true, Pretty: true}); got != want {
		t.Errorf("JSON of the second sheet is\n%s\nwant\n%s", got, want)
	}
	name, data := p.download(func() { p.click("#sc-download") })
	if name != "spreadsheet-Team.json" || string(data) != p.value("#sc-output") {
		t.Errorf("the download is %q with %q", name, data)
	}

	// Excel and OpenDocument files are read back by the engine.
	for _, format := range []string{"xlsx", "ods"} {
		p.set("#sc-format", format)
		p.wait("the "+format+" file", `() => document.getElementById('sc-output-note').textContent.includes('is ready')`)
		if !disabled("#sc-copy") || p.value("#sc-output") != "" {
			t.Errorf("%s: a binary file is offered as text", format)
		}
		name, data := p.download(func() { p.click("#sc-download") })
		if name != "spreadsheet."+format {
			t.Errorf("the %s download is named %q", format, name)
		}
		got, err := sheetconv.Read(data, name)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if !reflect.DeepEqual(got.Sheets, book.Sheets) {
			t.Errorf("%s: the file reads back as\n%v\nwant\n%v", format, got.Sheets, book.Sheets)
		}
		if format == "xlsx" {
			pkg, err := ooxml.Open(data, sheetconv.Limits)
			if err != nil || !pkg.Has("[Content_Types].xml") || !pkg.Has("xl/sharedStrings.xml") || !bytes.HasPrefix(data, []byte("PK")) {
				t.Errorf("the workbook is not a complete package: %v %v", pkg, err)
			}
		} else if !bytes.Contains(data[:120], []byte("mimetypeapplication/vnd.oasis.opendocument.spreadsheet")) {
			t.Error("the mimetype entry is not first and stored")
		}
	}

	// A file is read from the drop zone, and the page reads Excel's own layout.
	file := tempFile(t, "Quarter 1.xlsx", must2(sheetconv.Convert(book, "xlsx", 0, sheetconv.Options{Header: true})))
	p.click("#sc-clear")
	p.choose("#sc-drop", file)
	p.wait("the uploaded workbook", `() => document.querySelectorAll('#sc-sheet-tabs > button').length === 2`)
	if !strings.Contains(p.text("#sc-status"), "Quarter 1.xlsx") {
		t.Errorf("the status is %q", p.text("#sc-status"))
	}
	p.set("#sc-format", "csv")
	p.set("#sc-delimiter", ",")
	name, data = p.download(func() { p.click("#sc-download") })
	if name != "Quarter_1-Sales.csv" || string(data) != wantCSV {
		t.Errorf("the CSV download is %q: %q", name, data)
	}
	noProblems("uploaded workbook")

	// Pasted CSV is typed, paginated and converted.
	var csv strings.Builder
	csv.WriteString("id,name,joined,ok,zip\n")
	for i := 1; i <= 120; i++ {
		fmt.Fprintf(&csv, "%d,Person %d,2026-01-%02d,%v,0%04d\n", i, i, i%28+1, i%2 == 0, i)
	}
	p.fill("#sc-input", csv.String())
	p.wait("the pasted CSV", `() => document.getElementById('sc-page-info').textContent.startsWith('Rows 1 to 50 of 121')`)
	if !disabled("#sc-prev") || disabled("#sc-next") {
		t.Error("the pager starts wrong")
	}
	p.click("#sc-next")
	p.click("#sc-next")
	p.wait("the last page", `() => document.getElementById('sc-page-info').textContent === 'Rows 101 to 121 of 121'`)
	if !disabled("#sc-next") || len(rows()) != 21 {
		t.Errorf("the last page has %d rows", len(rows()))
	}
	p.set("#sc-format", "json")
	var parsed struct{ Data string }
	p.run(&parsed.Data, `() => document.getElementById('sc-output').value`)
	if !strings.Contains(parsed.Data, `"zip": "00007"`) || !strings.Contains(parsed.Data, `"ok": true`) || !strings.Contains(parsed.Data, `"joined": "2026-01-08"`) {
		t.Errorf("types are not kept: %.300s", parsed.Data)
	}
	p.click("#sc-infer")
	p.wait("untyped reading", `() => document.getElementById('sc-output').value.includes('"ok": "true"')`)
	p.click("#sc-infer")

	// Failure paths: each is said plainly, nothing is converted, nothing is NaN.
	bomb := must2(ooxml.Write([]ooxml.File{
		{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)},
		{Name: "xl/worksheets/sheet1.xml", Data: make([]byte, 60<<20)},
	}, false))
	encrypted := must2(ooxml.Write([]ooxml.File{{Name: "xl/workbook.xml", Data: []byte("<workbook/>")}}, false))
	binary.LittleEndian.PutUint16(encrypted[bytes.LastIndex(encrypted, []byte{'P', 'K', 1, 2})+8:], 1)
	odsBomb := must2(ooxml.Write([]ooxml.File{
		{Name: "mimetype", Data: []byte("application/vnd.oasis.opendocument.spreadsheet"), Store: true},
		{Name: "content.xml", Data: []byte(`<o:c xmlns:o="o" xmlns:table="t" xmlns:text="x"><o:spreadsheet><table:table table:name="S"><table:table-row table:number-rows-repeated="999999999"><table:table-cell table:number-columns-repeated="999999"><text:p>x</text:p></table:table-cell></table:table-row></table:table></o:spreadsheet></o:c>`)},
	}, false))
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"bomb.xlsx", bomb, "zip bomb"},
		{"locked.xlsx", encrypted, "password-protected"},
		{"legacy.xlsx", append([]byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"), make([]byte, 600)...), "legacy binary format"},
		{"text.xlsx", []byte("this is not a spreadsheet"), "not a ZIP-based document"},
		{"repeats.ods", odsBomb, "beyond the limit"},
		{"empty.csv", []byte("  \n"), "spreadsheet is empty"},
		{"broken.json", []byte(`{"a": [1, 2`), "JSON is not valid"},
		{"words.docx", must2(ooxml.Write([]ooxml.File{{Name: "word/document.xml", Data: []byte("<w/>")}}, false)), "not a spreadsheet"},
	} {
		p.choose("#sc-drop", tempFile(t, tc.name, tc.data))
		p.waitFor(waitTimeout, tc.name+" to be refused", `(want) => document.querySelector('#sc-status .status-error').textContent.includes(want)`, tc.want)
		text, kind := p.status("#sc-status")
		if kind != "error" || strings.ContainsAny(text, "\n") {
			t.Errorf("%s: the status is %q (%s)", tc.name, text, kind)
		}
		if !disabled("#sc-download") || !hidden("#sc-preview") || p.value("#sc-output") != "" {
			t.Errorf("%s: a result is still offered", tc.name)
		}
		noBadText(tc.name)
	}
	p.fill("#sc-input", "[{\"a\":")
	p.wait("bad pasted JSON", `() => document.querySelector('#sc-status .status-error').textContent.includes('JSON is not valid')`)
	p.click("#sc-sample-csv")
	p.wait("the sample CSV", `() => document.querySelector('#sc-status .status-error').textContent === '' && !document.getElementById('sc-preview').hidden`)
	if got := rows(); len(got) != 4 || got[3][1] != "Gizmo, large" || got[1][4] != "2026-03-01" {
		t.Errorf("the sample CSV reads as %v", got)
	}
	p.noInlineStyles()

	// A loaded workbook still fits a narrow screen.
	p.viewport(320, 640, true)
	p.open(baseURL + "/tools/spreadsheet-converter/")
	p.click("#sc-sample-workbook")
	p.wait("the sample workbook", `() => document.querySelectorAll('#sc-sheet-tabs > button').length === 2`)
	p.set("#sc-format", "json")
	if wide := overflow(p); wide != "" {
		t.Errorf("a loaded workbook at 320 pixels: %s", wide)
	}
}

func must2[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// lastCopiedAfter clicks a copy button and returns what it copied.
func lastCopiedAfter(p *page, button string, last func() string) string {
	p.t.Helper()
	p.click(button)
	return last()
}
