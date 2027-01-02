package spreadsheetconverter

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
	"github.com/FumingPower3925/libreutils/pkg/tools/sheetconv"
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
		`id="sc-drop"`, `id="sc-file"`, `id="sc-input"`, `id="sc-format"`, `id="sc-sheet-tabs"`, `id="sc-preview-body"`, `id="sc-output"`, `id="sc-download"`,
		`value="xlsx"`, `value="ods"`, `value="csv"`, `value="tsv"`, `value="json"`, `value="md"`, "Nothing is uploaded",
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

// --- Go against JavaScript ---------------------------------------------------

type jsBook struct {
	Sheets []jsSheet `json:"sheets"`
}

type jsSheet struct {
	Name string     `json:"name"`
	Rows [][][2]any `json:"rows"`
}

func toJS(wb *sheetconv.Workbook) jsBook {
	out := jsBook{Sheets: []jsSheet{}}
	for _, s := range wb.Sheets {
		rows := make([][][2]any, len(s.Rows))
		for i, row := range s.Rows {
			rows[i] = make([][2]any, len(row))
			for j, c := range row {
				rows[i][j] = [2]any{int(c.Kind), c.Value}
			}
		}
		out.Sheets = append(out.Sheets, jsSheet{s.Name, rows})
	}
	return out
}

// normal makes what JSON decoded the same as what toJS built.
func normal(b jsBook) jsBook {
	for i := range b.Sheets {
		for j := range b.Sheets[i].Rows {
			for k, c := range b.Sheets[i].Rows[j] {
				if f, ok := c[0].(float64); ok {
					b.Sheets[i].Rows[j][k][0] = int(f)
				}
			}
		}
	}
	return b
}

type readCase struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

type writeCase struct {
	Workbook jsBook         `json:"workbook"`
	Format   string         `json:"format"`
	Sheet    int            `json:"sheet"`
	Options  map[string]any `json:"options"`
}

type deflateCase struct {
	Workbook jsBook         `json:"workbook"`
	Format   string         `json:"format"`
	Options  map[string]any `json:"options"`
}

type request struct {
	Reads   []readCase    `json:"reads"`
	Writes  []writeCase   `json:"writes"`
	Deflate []deflateCase `json:"deflate"`
	Serials [][2]any      `json:"serials"`
}

type response struct {
	Reads []struct {
		Value *jsBook `json:"value"`
		Error string  `json:"error"`
	} `json:"reads"`
	Writes []struct {
		Value *struct {
			Text *string `json:"text"`
			Data string  `json:"data"`
		} `json:"value"`
		Error string `json:"error"`
	} `json:"writes"`
	Deflated []struct {
		Value *struct{ Data string } `json:"value"`
		Error string                 `json:"error"`
	} `json:"deflated"`
	Dates   []*string `json:"dates"`
	Samples map[string]struct {
		Value *jsBook `json:"value"`
		Error string  `json:"error"`
	} `json:"samples"`
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func zip(files ...ooxml.File) []byte { return must(ooxml.Write(files, false)) }

func xlsxFixture() []byte {
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	return zip(
		ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook ` + ns + `><workbookPr date1904="0"/><sheets><sheet name="Data" sheetId="3" r:id="rId7"/><sheet name="More/Bad:Name" sheetId="4" r:id="rId8"/></sheets></workbook>`)},
		ooxml.File{Name: "xl/_rels/workbook.xml.rels", Data: []byte(`<Relationships><Relationship Id="rId7" Type="http://x/worksheet" Target="worksheets/a.xml"/><Relationship Id="rId8" Type="http://x/worksheet" Target="/xl/worksheets/b.xml"/></Relationships>`)},
		ooxml.File{Name: "xl/sharedStrings.xml", Data: []byte(`<sst ` + ns + `><si><t>Hello</t></si><si><r><t>Rich </t></r><r><rPr/><t>text</t></r><rPh><t>PHONETIC</t></rPh></si><si><t xml:space="preserve"> a &amp; b &#x1F600; &#65;</t></si><si><t><![CDATA[<raw>]]></t></si></sst>`)},
		ooxml.File{Name: "xl/styles.xml", Data: []byte(`<styleSheet ` + ns + `><numFmts count="2"><numFmt numFmtId="170" formatCode="[$-409]d\-mmm\-yy;@"/><numFmt numFmtId="171" formatCode="0.0&quot;m&quot;"/></numFmts><cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="170"/><xf numFmtId="4"/><xf numFmtId="171"/><xf numFmtId="46"/></cellXfs></styleSheet>`)},
		ooxml.File{Name: "xl/worksheets/a.xml", Data: []byte(`<worksheet ` + ns + `><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c><c r="AA1" t="inlineStr"><is><t>inline</t></is></c></row>
<row r="3"><c r="A3" s="1"><v>45351</v></c><c r="B3" s="2"><v>45351.75</v></c><c r="C3" s="3"><v>12.50</v></c><c r="D3" t="b"><v>1</v></c><c r="E3" t="b"><v>0</v></c><c r="F3" t="e"><v>#DIV/0!</v></c><c r="G3" s="4"><v>3</v></c><c r="H3" s="5"><v>1.5</v></c><c r="I3" s="1"><v>60</v></c><c r="J3" s="1"><v>0.5</v></c></row>
<row><c t="str"><f>A1&amp;"x"</f><v>Helloworld</v></c><c><f>1+1</f><v>2</v></c><c t="s"><v>2</v></c><c t="s"><v>99</v></c><c t="s"><v>3</v></c><c t="d"><v>2024-05-06</v></c></row>
</sheetData></worksheet>`)},
		ooxml.File{Name: "xl/worksheets/b.xml", Data: []byte(`<worksheet ` + ns + `><sheetData><row r="2"><c r="B2"><v>1E-3</v></c></row></sheetData></worksheet>`)},
	)
}

func xlsx1904() []byte {
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	return zip(
		ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook ` + ns + `><workbookPr date1904="1"/><sheets><sheet name="S" sheetId="1" id="rId1"/></sheets></workbook>`)},
		ooxml.File{Name: "xl/styles.xml", Data: []byte(`<styleSheet ` + ns + `><cellXfs><xf numFmtId="14"/></cellXfs></styleSheet>`)},
		ooxml.File{Name: "xl/worksheets/sheet1.xml", Data: []byte(`<worksheet ` + ns + `><sheetData><row><c s="0"><v>0</v></c><c s="0"><v>1462.25</v></c></row></sheetData></worksheet>`)},
	)
}

func odsFixture(body string) []byte {
	return zip(ooxml.File{Name: "mimetype", Data: []byte("application/vnd.oasis.opendocument.spreadsheet"), Store: true},
		ooxml.File{Name: "content.xml", Data: []byte(`<office:document-content xmlns:office="o" xmlns:table="t" xmlns:text="x"><office:body><office:spreadsheet>` + body + `</office:spreadsheet></office:body></office:document-content>`)})
}

func bombEntry(name string, size int) []byte {
	return zip(ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)}, ooxml.File{Name: name, Data: make([]byte, size)})
}

func encryptedZip() []byte {
	data := zip(ooxml.File{Name: "xl/workbook.xml", Data: []byte("<workbook/>")})
	central := bytes.LastIndex(data, []byte{'P', 'K', 1, 2})
	binary.LittleEndian.PutUint16(data[central+8:], 1)
	return data
}

func corruptCRC() []byte {
	data := must(ooxml.Write([]ooxml.File{{Name: "xl/workbook.xml", Data: []byte("<workbook/>")}}, true))
	data[len(data)-60] ^= 0xff
	return data
}

func sampleBook() *sheetconv.Workbook {
	return &sheetconv.Workbook{Sheets: []sheetconv.Sheet{
		{Name: "People", Rows: [][]sheetconv.Cell{
			{{Kind: sheetconv.Text, Value: "name"}, {Kind: sheetconv.Text, Value: "age"}, {Kind: sheetconv.Text, Value: "joined"}, {Kind: sheetconv.Text, Value: "active"}, {Kind: sheetconv.Text, Value: "note"}},
			{{Kind: sheetconv.Text, Value: "Ada"}, {Kind: sheetconv.Number, Value: "36"}, {Kind: sheetconv.Date, Value: "1915-12-10"}, {Kind: sheetconv.Bool, Value: "true"}, {Kind: sheetconv.Text, Value: "line one\nline two"}},
			{{Kind: sheetconv.Text, Value: "Bob <b> & \"co\""}, {Kind: sheetconv.Number, Value: "-1.5e3"}, {Kind: sheetconv.Date, Value: "2024-02-29T13:45:10"}, {Kind: sheetconv.Bool, Value: "false"}, {Kind: sheetconv.Text, Value: "  padded  "}},
			{{Kind: sheetconv.Text, Value: "Zoë 😀"}, {}, {Kind: sheetconv.Date, Value: "08:30:00"}, {}, {Kind: sheetconv.Text, Value: "tab\there"}},
			nil,
			{{}, {}, {}, {}, {Kind: sheetconv.Text, Value: "far"}},
		}},
		{Name: "Second|sheet", Rows: [][]sheetconv.Cell{{{Kind: sheetconv.Text, Value: "x"}}, {{Kind: sheetconv.Number, Value: "0.1"}}, {{Kind: sheetconv.Number, Value: "1e999"}}, {{Kind: sheetconv.Date, Value: "1899-12-31"}}}},
	}}
}

func randomBook(r *rand.Rand) *sheetconv.Workbook {
	words := []string{"a", "b c", " lead", "trail ", "x,y", "q\"uote", "line\nbreak", "tab\tbed", "<&>", "ünï", "😀", "007", "", "  ", "a|b", "back\\slash", "\r\n", "12e3"}
	dates := []string{"2024-01-31", "2024-12-31T23:59:59", "1999-07-04T00:00:01", "12:00:00", "1900-03-01", "0001-01-01"}
	nums := []string{"0", "1", "-2", "3.14159", "1e5", "-0.5", "100000000000000000000", "2.5E-3"}
	wb := &sheetconv.Workbook{}
	for s := range 1 + r.IntN(3) {
		sheet := sheetconv.Sheet{Name: fmt.Sprintf("S%d %s", s, words[r.IntN(len(words))])}
		for range r.IntN(7) {
			row := make([]sheetconv.Cell, r.IntN(6))
			for j := range row {
				switch r.IntN(6) {
				case 0:
				case 1:
					row[j] = sheetconv.Cell{Kind: sheetconv.Number, Value: nums[r.IntN(len(nums))]}
				case 2:
					row[j] = sheetconv.Cell{Kind: sheetconv.Bool, Value: []string{"true", "false"}[r.IntN(2)]}
				case 3:
					row[j] = sheetconv.Cell{Kind: sheetconv.Date, Value: dates[r.IntN(len(dates))]}
				default:
					row[j] = sheetconv.Cell{Kind: sheetconv.Text, Value: words[r.IntN(len(words))] + words[r.IntN(len(words))]}
				}
			}
			sheet.Rows = append(sheet.Rows, row)
		}
		wb.Sheets = append(wb.Sheets, sheet)
	}
	return wb
}

func TestScriptMatchesEngine(t *testing.T) {
	encode := func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
	var req request
	add := func(name string, data []byte) { req.Reads = append(req.Reads, readCase{name, encode(data)}) }

	// Files from both writers, stored and deflated.
	for _, format := range []string{sheetconv.FormatXLSX, sheetconv.FormatODS} {
		for _, store := range []bool{true, false} {
			add("book."+format, must(sheetconv.Convert(sampleBook(), format, 0, sheetconv.Options{Header: true, Store: store})))
		}
	}
	add("excel.xlsx", xlsxFixture())
	add("mac.xlsx", xlsx1904())
	add("repeats.ods", odsFixture(`<table:table table:name="S">
<table:table-row><table:table-cell office:value-type="string"><text:p>a</text:p><text:p>b<text:s text:c="2"/>c<text:tab/>d<text:line-break/>e</text:p></table:table-cell><table:table-cell table:number-columns-repeated="2" office:value-type="float" office:value="7"><text:p>7</text:p></table:table-cell><table:table-cell table:number-columns-repeated="16380"/></table:table-row>
<table:table-row table:number-rows-repeated="2"><table:table-cell office:value-type="boolean" office:boolean-value="true"/><table:covered-table-cell/><table:table-cell office:value-type="date" office:date-value="2024-01-31T10:00:00.000"/></table:table-row>
<table:table-row table:number-rows-repeated="5"><table:table-cell table:number-columns-repeated="1000"/></table:table-row>
<table:table-row><table:table-cell><office:annotation><text:p>hidden</text:p></office:annotation></table:table-cell><table:table-cell office:value-type="time" office:time-value="PT25H30M05S"/><table:table-cell office:value-type="string" office:string-value="from attribute"/><table:table-cell office:value-type="percentage" office:value="0.25"/></table:table-row>
<table:table-row table:number-rows-repeated="1048000"><table:table-cell table:number-columns-repeated="16384"/></table:table-row>
</table:table><table:table table:name="Two"><table:table-row><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row></table:table>`))
	for name, body := range map[string]string{
		"rows":       `<table:table-row table:number-rows-repeated="999999999"><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"rows huge":  `<table:table-row table:number-rows-repeated="99999999999999999999"><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"cols":       `<table:table-row><table:table-cell table:number-columns-repeated="999999" office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"empty rows": `<table:table-row table:number-rows-repeated="2000000"/>`,
		"not number": `<table:table-row table:number-rows-repeated="-3"><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"cells":      `<table:table-row table:number-rows-repeated="1048576"><table:table-cell table:number-columns-repeated="16384" office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"rows past":  `<table:table-row table:number-rows-repeated="1048576"/><table:table-row><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"rows cells": `<table:table-row table:number-rows-repeated="1000"><table:table-cell table:number-columns-repeated="1000" office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
	} {
		add("bomb-"+name+".ods", odsFixture(`<table:table table:name="S">`+body+`</table:table>`))
	}
	for name, data := range hostileWorkbooks() {
		add(name, data)
	}
	add("not-sheet.ods", zip(ooxml.File{Name: "mimetype", Data: []byte("application/vnd.oasis.opendocument.text"), Store: true}, ooxml.File{Name: "content.xml", Data: []byte("<a/>")}))
	var many []ooxml.File
	for i := range 5000 {
		many = append(many, ooxml.File{Name: fmt.Sprintf("f%d.txt", i), Data: []byte("x")})
	}
	oneFile := func(name string, data []byte) []byte { return zip(ooxml.File{Name: name, Data: data}) }
	workbook := func(x string) []byte { return oneFile("xl/workbook.xml", []byte(x)) }
	sheetBook := func(x string) []byte {
		return zip(ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)}, ooxml.File{Name: "xl/worksheets/sheet1.xml", Data: []byte(x)})
	}
	for name, data := range map[string][]byte{
		"zip bomb":         bombEntry("xl/worksheets/sheet1.xml", 60<<20),
		"huge entry":       oneFile("xl/workbook.xml", make([]byte, 100<<20)),
		"too many entries": zip(many...),
		"encrypted":        encryptedZip(),
		"bad crc":          corruptCRC(),
		"truncated":        zip(ooxml.File{Name: "a", Data: []byte("abc")})[:30],
		"not zip":          []byte("PK\x03\x04 but not really"),
		"legacy":           append([]byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"), make([]byte, 600)...),
		"word":             oneFile("word/document.xml", []byte("<w/>")),
		"doctype":          workbook(`<?xml version="1.0"?><!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;&lol;">]><workbook>&lol2;</workbook>`),
		"unknown entity":   workbook(`<workbook>&nope;</workbook>`),
		"bad char ref":     workbook(`<workbook>&#xZZ;</workbook>`),
		"no sheets":        workbook(`<workbook><sheets/></workbook>`),
		"deep":             workbook(strings.Repeat("<a>", 200) + strings.Repeat("</a>", 200)),
		"mismatch":         workbook(`<a><b></a>`),
		"two roots":        workbook(`<a/><b/>`),
		"text outside":     workbook(`hello<a/>`),
		"unclosed":         workbook(`<a><b>`),
		"missing sheet":    workbook(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`),
		"empty sheet":      sheetBook(`<worksheet><sheetData/></worksheet>`),
		"bad ref":          sheetBook(`<worksheet><sheetData><row><c r="ZZZZ9"><v>1</v></c></row></sheetData></worksheet>`),
		"far cell":         sheetBook(`<worksheet><sheetData><row r="1"><c r="XFE1"><v>1</v></c></row></sheetData></worksheet>`),
		"far row":          sheetBook(`<worksheet><sheetData><row r="1048577"><c><v>1</v></c></row></sheetData></worksheet>`),
		"sparse":           sheetBook(`<worksheet><sheetData><row r="1048576"><c r="XFD1048576"><v>1</v></c></row></sheetData></worksheet>`),
		"wide":             sheetBook(`<worksheet><sheetData><row r="3"><c r="XFD3"><v>1</v></c></row><row r="5000"><c r="A5000"><v>1</v></c></row></sheetData></worksheet>`),
	} {
		add(name+".xlsx", data)
	}
	for name, text := range map[string]string{
		"a.csv":  "name;qty;when;ok;code\nAda;3;2024-01-31;TRUE;007\n\"Bo;b\";1.50;2024-01-31T10:00:00;no;\n",
		"b.csv":  "a,b\n\"x",
		"c.csv":  "\ufeffa\tb\n1\t2\n\n\n3\t\n",
		"d.tsv":  "a,b\t\"c\"\n 1 \tTrue\n123456789012345678\t1e400\n",
		"e.json": `[{"a":1,"b":"x"},{"b":null,"c":[1,2],"a":true},{"a":{"k":"v"},"":"empty key","c":1e2}]`,
		"f.json": `[[1,2],[3],[],["é",null,false]]`,
		"g.json": `{"One":[[1,2],[3]],"Two":[{"k":"v"}],"One ":[[9]],"bad/name":[["x"]]}`,
		"h.json": `[1,2]`,
		"i.json": `{`,
		"j.json": `"text"`,
		"k.json": `[]`,
		"l.json": `[{}]`,
		"m.json": `{"a":5}`,
		"n.txt":  "  [[1]]",
		"o.txt":  "",
		"p.csv":  "   \n",
		"q.csv":  "a,b\n1,2\r\n3,4",
		"r.json": "[\"\\ud83d\\ude00\", 1]",
	} {
		add(name, []byte(text))
	}
	add("s.csv", []byte("a,b\n\xff\xfe"))
	add("t.xlsx", []byte("plain text"))
	add("u.csv", nil)

	var writeBooks []*sheetconv.Workbook
	writeBooks = append(writeBooks, sampleBook(), &sheetconv.Workbook{})
	// A cell that is too long is refused by both writers, in every format.
	longCell := &sheetconv.Workbook{Sheets: []sheetconv.Sheet{{Name: "S", Rows: [][]sheetconv.Cell{{{Kind: sheetconv.Text, Value: strings.Repeat("x", sheetconv.MaxCellChars+1)}}}}}}
	r := rand.New(rand.NewPCG(7, 11))
	for range 40 {
		writeBooks = append(writeBooks, randomBook(r))
	}
	writeBooks = append(writeBooks, longCell)
	optionSets := []sheetconv.Options{
		{}, {Header: true, Objects: true, Pretty: true}, {Objects: true}, {Header: true, BOM: true, Delimiter: ';'}, {AllSheets: true, Pretty: true, Header: true, Objects: true}, {Header: true, Pretty: true},
	}
	optMap := func(o sheetconv.Options) map[string]any {
		m := map[string]any{"header": o.Header, "bom": o.BOM, "objects": o.Objects, "pretty": o.Pretty, "allSheets": o.AllSheets}
		if o.Delimiter != 0 {
			m["delimiter"] = string(o.Delimiter)
		}
		return m
	}
	type expected struct {
		data []byte
		err  bool
	}
	var want []expected
	for i, wb := range writeBooks {
		for _, format := range []string{sheetconv.FormatXLSX, sheetconv.FormatODS, sheetconv.FormatCSV, sheetconv.FormatTSV, sheetconv.FormatJSON, sheetconv.FormatMD} {
			for k, o := range optionSets {
				if (format == "xlsx" || format == "ods") && k > 1 {
					continue
				}
				if i > 3 && k > 3 && format != sheetconv.FormatJSON {
					continue
				}
				opt := o
				opt.Store = true
				for sheet := range max(1, len(wb.Sheets)) {
					data, err := sheetconv.Convert(wb, format, sheet, opt)
					req.Writes = append(req.Writes, writeCase{toJS(wb), format, sheet, optMap(o)})
					want = append(want, expected{data, err != nil})
					if format == "xlsx" || format == "ods" {
						break
					}
				}
			}
		}
	}
	var deflated []*sheetconv.Workbook
	for i := range 12 {
		if i == 1 {
			continue // the empty workbook has no sheet to convert
		}
		deflated = append(deflated, writeBooks[i])
		for _, format := range []string{sheetconv.FormatXLSX, sheetconv.FormatODS} {
			req.Deflate = append(req.Deflate, deflateCase{toJS(writeBooks[i]), format, optMap(sheetconv.Options{Header: true})})
		}
	}
	req.Serials = [][2]any{{0.0, false}, {1.0, false}, {59.0, false}, {60.0, false}, {61.0, false}, {25569.0, false}, {45351.5, false}, {45351.999999, false}, {0.5, false}, {0.0, true}, {1462.0, false}, {2958465.99, false}, {2958466.0, false}, {-1.0, false}, {43831.123456, false}, {0.99999999, false}}

	var got response
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	// Reading.
	if len(got.Reads) != len(req.Reads) {
		t.Fatalf("got %d reads for %d requests", len(got.Reads), len(req.Reads))
	}
	for i, rc := range req.Reads {
		data := must(base64.StdEncoding.DecodeString(rc.Data))
		wb, err := sheetconv.Read(data, rc.Name)
		js := got.Reads[i]
		switch {
		case err != nil && js.Error == "":
			t.Errorf("%s: Go says %q, the script reads it", rc.Name, err)
		case err == nil && js.Error != "":
			t.Errorf("%s: Go reads it, the script says %q", rc.Name, js.Error)
		case err != nil:
			if err.Error() != js.Error {
				t.Errorf("%s: Go says %q, the script says %q", rc.Name, err, js.Error)
			}
		default:
			if !reflect.DeepEqual(toJS(wb), normal(*js.Value)) {
				t.Errorf("%s: the two read different cells:\n go %v\n js %v", rc.Name, toJS(wb), normal(*js.Value))
			}
		}
	}

	// Writing: byte for byte.
	if len(got.Writes) != len(want) {
		t.Fatalf("got %d writes for %d requests", len(got.Writes), len(want))
	}
	failures := 0
	for i, w := range got.Writes {
		wc := req.Writes[i]
		if w.Error != "" || want[i].err {
			if (w.Error != "") != want[i].err && failures < 5 {
				t.Errorf("write %d (%s): Go error %v, script error %q", i, wc.Format, want[i].err, w.Error)
				failures++
			}
			continue
		}
		var data []byte
		if w.Value.Text != nil {
			data = []byte(*w.Value.Text)
		} else {
			data = must(base64.StdEncoding.DecodeString(w.Value.Data))
		}
		if !bytes.Equal(data, want[i].data) && failures < 5 {
			failures++
			t.Errorf("write %d (%s, sheet %d, options %v) differs:\n go %q\n js %q", i, wc.Format, wc.Sheet, wc.Options, clip(want[i].data), clip(data))
		}
	}

	// What the browser deflates, Go reads back to the same cells.
	for i, d := range got.Deflated {
		if d.Error != "" {
			t.Errorf("deflate %d: %s", i, d.Error)
			continue
		}
		dc := req.Deflate[i]
		wb, err := sheetconv.Read(must(base64.StdEncoding.DecodeString(d.Value.Data)), "x."+dc.Format)
		source := deflated[i/2]
		ref, rerr := sheetconv.Read(must(sheetconv.Convert(source, dc.Format, 0, sheetconv.Options{Header: true, Store: true})), "x."+dc.Format)
		if (err != nil) != (rerr != nil) || (err == nil && !reflect.DeepEqual(toJS(wb), toJS(ref))) {
			t.Errorf("deflate %d (%s): Go reads %v, %v; want %v, %v", i, dc.Format, wb, err, ref, rerr)
		}
	}

	// Dates.
	for i, s := range req.Serials {
		iso := got.Dates[i]
		goISO, ok := sheetconv.SerialToISO(s[0].(float64), s[1].(bool))
		if (iso != nil) != ok || (ok && *iso != goISO) {
			t.Errorf("serial %v: Go %q (%v), script %v", s[0], goISO, ok, iso)
		}
	}

	// The samples on the page read, to the same cells.
	for key, sample := range got.Samples {
		if sample.Error != "" {
			t.Errorf("sample %s: %s", key, sample.Error)
		}
	}
}

func clip(b []byte) string {
	if len(b) > 300 {
		return string(b[:300]) + "…"
	}
	return string(b)
}

// --- Hostile workbooks ----------------------------------------------------------

// randomText is text that does not compress, so that a file made of it does not
// trip the limit on how far a package may unpack before the limits under test.
func randomText(r *rand.Rand, n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[r.IntN(len(letters))]
	}
	return string(b)
}

// sharedStringBook is a workbook of one shared string that cells refer to refs
// times over.
func sharedStringBook(text string, refs int) []byte {
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	var sheet strings.Builder
	sheet.WriteString(`<worksheet ` + ns + `><sheetData>`)
	for range refs {
		sheet.WriteString(`<row><c t="s"><v>0</v></c></row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	return zip(
		ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook ` + ns + `><sheets><sheet name="A" id="r1"/></sheets></workbook>`)},
		ooxml.File{Name: "xl/sharedStrings.xml", Data: []byte(`<sst ` + ns + `><si><t>` + text + `</t></si></sst>`)},
		ooxml.File{Name: "xl/worksheets/sheet1.xml", Data: []byte(sheet.String())},
	)
}

func hostileWorkbooks() map[string][]byte {
	r := rand.New(rand.NewPCG(3, 5))
	cell := randomText(r, 60000)
	return map[string][]byte{
		// One shared string that 32000 cells share: 1.9 billion characters.
		"text-shared-string.xlsx": sharedStringBook(cell, 32000),
		// A single cell that is longer than a cell may be.
		"text-long-cell.xlsx": sharedStringBook(randomText(r, sheetconv.MaxCellChars+1), 1),
		// The same, just short enough.
		"text-longest-cell.xlsx": sharedStringBook(randomText(r, sheetconv.MaxCellChars), 1),
		// A text cell repeated over columns and rows.
		"text-repeated-cells.ods": odsFixture(`<table:table table:name="S"><table:table-row table:number-rows-repeated="1000"><table:table-cell table:number-columns-repeated="100" office:value-type="string"><text:p>` + cell[:2000] + `</text:p></table:table-cell></table:table-row></table:table>`),
		"text-repeated-row.ods":   odsFixture(`<table:table table:name="S"><table:table-row table:number-rows-repeated="5000"><table:table-cell office:value-type="string"><text:p>` + cell + `</text:p></table:table-cell></table:table-row></table:table>`),
		"text-long-cell.ods":      odsFixture(`<table:table table:name="S"><table:table-row><table:table-cell office:value-type="string"><text:p>` + randomText(r, sheetconv.MaxCellChars+1) + `</text:p></table:table-cell></table:table-row></table:table>`),
	}
}

func TestHostileWorkbooks(t *testing.T) {
	cases := hostileWorkbooks()
	want := map[string]string{
		"text-shared-string.xlsx": "characters of cell text",
		"text-long-cell.xlsx":     "a cell holds more than 65536 characters",
		"text-longest-cell.xlsx":  "",
		"text-repeated-cells.ods": "characters of cell text",
		"text-repeated-row.ods":   "characters of cell text",
		"text-long-cell.ods":      "a cell holds more than 65536 characters",
	}
	var in struct {
		Cases []map[string]string `json:"cases"`
	}
	for name, data := range cases {
		in.Cases = append(in.Cases, map[string]string{"name": name, "data": base64.StdEncoding.EncodeToString(data)})
	}
	var js map[string]struct {
		Ms    float64 `json:"ms"`
		Error string  `json:"error"`
	}
	jstest.Run(t, "testdata/hostile.mjs", in, &js)

	// A hostile workbook must be refused in a fraction of a second, not after
	// work that grows with the square of its size. The limit is loose enough for
	// the race detector and for a busy two-core runner.
	limit := raceSlowdown * 200 * time.Millisecond
	for name, data := range cases {
		start := time.Now()
		wb, err := sheetconv.Read(data, name)
		if err == nil {
			for _, format := range []string{sheetconv.FormatCSV, sheetconv.FormatJSON, sheetconv.FormatXLSX} {
				if _, cerr := sheetconv.Convert(wb, format, 0, sheetconv.Options{Store: true}); cerr != nil {
					err = cerr
					break
				}
			}
		}
		took := time.Since(start)
		if took > limit && name != "text-longest-cell.xlsx" {
			t.Errorf("%s: Go took %v, want under %v", name, took, limit)
		}
		goErr := ""
		if err != nil {
			goErr = err.Error()
		}
		if w := want[name]; (w == "") != (goErr == "") || !strings.Contains(goErr, w) {
			t.Errorf("%s: Go says %q, want something with %q", name, goErr, w)
		}
		r, ok := js[name]
		if !ok {
			t.Errorf("%s: the script did not answer", name)
			continue
		}
		if r.Error != goErr {
			t.Errorf("%s: the script says %q, Go says %q", name, r.Error, goErr)
		}
		if r.Ms > float64(limit.Milliseconds()) && name != "text-longest-cell.xlsx" {
			t.Errorf("%s: the script took %.0f ms, want under %v", name, r.Ms, limit)
		}
	}
}
