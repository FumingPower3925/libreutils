package sheetconv

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

func sample() *Workbook {
	return &Workbook{Sheets: []Sheet{
		{Name: "People", Rows: [][]Cell{
			{{Text, "name"}, {Text, "age"}, {Text, "joined"}, {Text, "active"}, {Text, "note"}},
			{{Text, "Ada"}, {Number, "36"}, {Date, "1915-12-10"}, {Bool, "true"}, {Text, "line one\nline two"}},
			{{Text, "Bob <b> & \"co\""}, {Number, "-1.5e3"}, {Date, "2024-02-29T13:45:10"}, {Bool, "false"}, {Text, "  padded  "}},
			{{Text, "Zoë 😀"}, {}, {Date, "08:30:00"}, {}, {Text, "tab\there"}},
			nil,
			{{}, {}, {}, {}, {Text, "far"}},
		}},
		{Name: "Second", Rows: [][]Cell{{{Text, "x"}}, {{Number, "0.1"}}}},
	}}
}

func TestDates(t *testing.T) {
	for _, tc := range []struct {
		serial   float64
		is1904   bool
		want     string
		wantBack string
	}{
		{1, false, "1900-01-01", ""},
		{59, false, "1900-02-28", ""},
		{60, false, "1900-02-29", ""},
		{61, false, "1900-03-01", "61"},
		{25569, false, "1970-01-01", "25569"},
		{45351.5, false, "2024-02-29T12:00:00", "45351.5"},
		{45351.999999, false, "2024-03-01", ""},
		{0.5, false, "12:00:00", "0.5"},
		{0, false, "00:00:00", ""},
		{0, true, "1904-01-01", ""},
		{1462, false, "1904-01-01", ""},
	} {
		got, ok := SerialToISO(tc.serial, tc.is1904)
		if !ok || got != tc.want {
			t.Errorf("SerialToISO(%v, %v) = %q, %v; want %q", tc.serial, tc.is1904, got, ok, tc.want)
		}
		if tc.wantBack != "" {
			if back, _, ok := isoToSerial(got); !ok || back != tc.wantBack {
				t.Errorf("isoToSerial(%q) = %q, %v; want %q", got, back, ok, tc.wantBack)
			}
		}
	}
	for _, bad := range []float64{-1, 3e6} {
		if _, ok := SerialToISO(bad, false); ok {
			t.Errorf("serial %v was accepted", bad)
		}
	}
	if _, _, ok := isoToSerial("1899-12-31"); ok {
		t.Error("a date before March 1900 was given a serial number")
	}
	for _, s := range []string{"2024-02-30", "2023-02-29", "2024-13-01", "2024-01-01T24:00:00"} {
		if isoValue(s) {
			t.Errorf("%q is not a date", s)
		}
	}
}

func TestColumnNames(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA", 16383: "XFD"} {
		if got := colName(i); got != want {
			t.Errorf("colName(%d) = %q, want %q", i, got, want)
		}
		if r, c, ok := cellRef(want + "7"); !ok || r != 6 || c != i {
			t.Errorf("cellRef(%s7) = %d, %d, %v", want, r, c, ok)
		}
	}
	for _, bad := range []string{"", "A", "1", "A0", "AAAA1", "A1B", "A-1"} {
		if _, _, ok := cellRef(bad); ok {
			t.Errorf("cellRef(%q) was accepted", bad)
		}
	}
}

func normalized(w *Workbook) *Workbook {
	out := &Workbook{}
	for _, s := range w.Sheets {
		rows := make([][]Cell, len(s.Rows))
		for i, r := range s.Rows {
			n := len(r)
			for n > 0 && r[n-1].Kind == Empty {
				n--
			}
			rows[i] = append([]Cell{}, r[:n]...)
		}
		for len(rows) > 0 && len(rows[len(rows)-1]) == 0 {
			rows = rows[:len(rows)-1]
		}
		out.Sheets = append(out.Sheets, Sheet{s.Name, rows})
	}
	return out
}

func TestRoundTrips(t *testing.T) {
	want := normalized(sample())
	for _, format := range []string{FormatXLSX, FormatODS} {
		for _, store := range []bool{true, false} {
			data, err := Convert(sample(), format, 0, Options{Header: true, Store: store})
			if err != nil {
				t.Fatal(err)
			}
			got, err := Read(data, "book."+format)
			if err != nil {
				t.Fatalf("%s (store %v): %v", format, store, err)
			}
			if !reflect.DeepEqual(normalized(got), want) {
				t.Errorf("%s (store %v) does not read back as written:\n got %+v\nwant %+v", format, store, got, want)
			}
		}
	}
	a, _ := Convert(sample(), FormatXLSX, 0, Options{})
	b, _ := Convert(sample(), FormatXLSX, 0, Options{})
	if !bytes.Equal(a, b) {
		t.Error("the same workbook gave two different files")
	}
	ods, _ := Convert(sample(), FormatODS, 0, Options{})
	if !bytes.HasPrefix(ods, []byte("PK\x03\x04\x14\x00\x00\x00\x00\x00")) || !bytes.Contains(ods[:100], []byte("mimetypeapplication/vnd.oasis.opendocument.spreadsheet")) {
		t.Error("the mimetype is not the first entry, stored")
	}
}

func zipOf(t *testing.T, files ...ooxml.File) []byte {
	t.Helper()
	data, err := ooxml.Write(files, false)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReadsWhatExcelWrites(t *testing.T) {
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	data := zipOf(t,
		ooxml.File{Name: "[Content_Types].xml", Data: []byte(`<Types/>`)},
		ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook ` + ns + `><workbookPr date1904="0"/><sheets><sheet name="Data" sheetId="3" r:id="rId7"/><sheet name="More/Bad:Name" sheetId="4" r:id="rId8"/></sheets></workbook>`)},
		ooxml.File{Name: "xl/_rels/workbook.xml.rels", Data: []byte(`<Relationships><Relationship Id="rId7" Type="http://x/worksheet" Target="worksheets/a.xml"/><Relationship Id="rId8" Type="http://x/worksheet" Target="/xl/worksheets/b.xml"/></Relationships>`)},
		ooxml.File{Name: "xl/sharedStrings.xml", Data: []byte(`<sst ` + ns + `><si><t>Hello</t></si><si><r><t>Rich </t></r><r><rPr/><t>text</t></r><rPh><t>PHONETIC</t></rPh></si><si><t xml:space="preserve"> a &amp; b </t></si></sst>`)},
		ooxml.File{Name: "xl/styles.xml", Data: []byte(`<styleSheet ` + ns + `><numFmts count="1"><numFmt numFmtId="170" formatCode="[$-409]d\-mmm\-yy;@"/></numFmts><cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="170"/><xf numFmtId="4"/></cellXfs></styleSheet>`)},
		ooxml.File{Name: "xl/worksheets/a.xml", Data: []byte(`<worksheet ` + ns + `><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c><c r="AA1" t="inlineStr"><is><t>inline</t></is></c></row>
<row r="3"><c r="A3" s="1"><v>45351</v></c><c r="B3" s="2"><v>45351.75</v></c><c r="C3" s="3"><v>12.50</v></c><c r="D3" t="b"><v>1</v></c><c r="E3" t="b"><v>0</v></c><c r="F3" t="e"><v>#DIV/0!</v></c></row>
<row><c t="str"><f>A1&amp;"x"</f><v>Helloworld</v></c><c><f>1+1</f><v>2</v></c><c t="s"><v>2</v></c><c t="s"><v>99</v></c></row>
</sheetData></worksheet>`)},
		ooxml.File{Name: "xl/worksheets/b.xml", Data: []byte(`<worksheet ` + ns + `><sheetData><row r="2"><c r="B2"><v>1E-3</v></c></row></sheetData></worksheet>`)},
	)
	wb, err := ReadXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	want := &Workbook{Sheets: []Sheet{
		{Name: "Data", Rows: [][]Cell{
			{{Text, "Hello"}, {}, {Text, "Rich text"}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {}, {Text, "inline"}},
			nil,
			{{Date, "2024-02-29"}, {Date, "2024-02-29T18:00:00"}, {Number, "12.50"}, {Bool, "true"}, {Bool, "false"}, {Text, "#DIV/0!"}},
			{{Text, "Helloworld"}, {Number, "2"}, {Text, " a & b "}},
		}},
		{Name: "More_Bad_Name", Rows: [][]Cell{nil, {{}, {Number, "1E-3"}}}},
	}}
	if !reflect.DeepEqual(wb, want) {
		t.Errorf("read %+v\nwant %+v", wb, want)
	}
}

func odsDoc(body string) []byte {
	return zipOfNoT(ooxml.File{Name: "mimetype", Data: []byte(odsMime), Store: true},
		ooxml.File{Name: "content.xml", Data: []byte(`<office:document-content xmlns:office="o" xmlns:table="t" xmlns:text="x"><office:body><office:spreadsheet>` + body + `</office:spreadsheet></office:body></office:document-content>`)})
}

func zipOfNoT(files ...ooxml.File) []byte {
	data, _ := ooxml.Write(files, false)
	return data
}

func TestODSRepeats(t *testing.T) {
	wb, err := ReadODS(odsDoc(`<table:table table:name="S">
<table:table-column table:number-columns-repeated="1024"/>
<table:table-row><table:table-cell office:value-type="string"><text:p>a</text:p><text:p>b<text:s text:c="2"/>c<text:tab/>d<text:line-break/>e</text:p></table:table-cell><table:table-cell table:number-columns-repeated="2" office:value-type="float" office:value="7"><text:p>7</text:p></table:table-cell><table:table-cell table:number-columns-repeated="16380"/></table:table-row>
<table:table-row table:number-rows-repeated="2"><table:table-cell office:value-type="boolean" office:boolean-value="true"/><table:covered-table-cell/><table:table-cell office:value-type="date" office:date-value="2024-01-31T10:00:00.000"/></table:table-row>
<table:table-row table:number-rows-repeated="5"><table:table-cell table:number-columns-repeated="1000"/></table:table-row>
<table:table-row><table:table-cell><office:annotation><text:p>hidden</text:p></office:annotation></table:table-cell><table:table-cell office:value-type="time" office:time-value="PT25H30M05S"/></table:table-row>
<table:table-row table:number-rows-repeated="1048000"><table:table-cell table:number-columns-repeated="16384"/></table:table-row>
</table:table>`))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]Cell{
		{{Text, "a\nb  c\td\ne"}, {Number, "7"}, {Number, "7"}},
		{{Bool, "true"}, {}, {Date, "2024-01-31T10:00:00"}},
		{{Bool, "true"}, {}, {Date, "2024-01-31T10:00:00"}},
		nil, nil, nil, nil, nil,
		{{}, {Date, "25:30:05"}},
	}
	if !reflect.DeepEqual(wb.Sheets[0].Rows, want) {
		t.Errorf("read %+v\nwant %+v", wb.Sheets[0].Rows, want)
	}
	if wb.Sheets[0].Rows[8][1].Kind != Date {
		t.Error("time cell lost")
	}
}

func TestODSRepeatBombs(t *testing.T) {
	for name, body := range map[string]string{
		"rows":       `<table:table-row table:number-rows-repeated="999999999"><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"rows huge":  `<table:table-row table:number-rows-repeated="99999999999999999999"><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"cols":       `<table:table-row><table:table-cell table:number-columns-repeated="999999" office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"empty rows": `<table:table-row table:number-rows-repeated="2000000"/>`,
		"not number": `<table:table-row table:number-rows-repeated="-3"><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"cells":      `<table:table-row table:number-rows-repeated="1048576"><table:table-cell table:number-columns-repeated="16384" office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
		"rows past":  `<table:table-row table:number-rows-repeated="1048576"/><table:table-row><table:table-cell office:value-type="string"><text:p>x</text:p></table:table-cell></table:table-row>`,
	} {
		_, err := ReadODS(odsDoc(`<table:table table:name="S">` + body + `</table:table>`))
		if err == nil {
			t.Errorf("%s: a repeat bomb was read", name)
		} else if testing.Verbose() {
			t.Logf("%s: %v", name, err)
		}
	}
}

func TestHostilePackages(t *testing.T) {
	bigZeros := func(n int) []byte { return make([]byte, n) }
	oneFile := func(name string, data []byte) []byte { return zipOf(t, ooxml.File{Name: name, Data: data}) }
	var many []ooxml.File
	for i := range 5000 {
		many = append(many, ooxml.File{Name: fmt.Sprintf("f%d.txt", i), Data: []byte("x")})
	}
	encrypted := zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte("<workbook/>")})
	encrypted[6] |= 1 // local header flags
	central := bytes.LastIndex(encrypted, []byte{'P', 'K', 1, 2})
	binary.LittleEndian.PutUint16(encrypted[central+8:], 1)

	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"not a zip":         {[]byte("PK\x03\x04 but not really"), "not a ZIP-based document"},
		"legacy":            {append([]byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"), make([]byte, 600)...), "legacy binary format"},
		"truncated":         {zipOf(t, ooxml.File{Name: "a", Data: []byte("abc")})[:30], "not a ZIP-based document"},
		"zip bomb":          {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)}, ooxml.File{Name: "xl/worksheets/sheet1.xml", Data: bigZeros(60 << 20)}), ""},
		"huge entry":        {oneFile("xl/workbook.xml", bigZeros(100<<20)), "unpacks to more than 96 MiB"},
		"too many entries":  {zipOf(t, many...), "lists 5000 entries"},
		"encrypted":         {encrypted, "password-protected"},
		"not a spreadsheet": {oneFile("word/document.xml", []byte("<w/>")), "not a spreadsheet"},
		"doctype":           {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<?xml version="1.0"?><!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;&lol;&lol;">]><workbook>&lol2;</workbook>`)}), "declares a DOCTYPE"},
		"no sheets":         {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets/></workbook>`)}), "no sheets"},
		"empty":             {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)}, ooxml.File{Name: "xl/worksheets/sheet1.xml", Data: []byte(`<worksheet><sheetData/></worksheet>`)}), "spreadsheet is empty"},
		"missing sheet":     {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)}), "is missing"},
		"bad reference":     {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)}, ooxml.File{Name: "xl/worksheets/sheet1.xml", Data: []byte(`<worksheet><sheetData><row><c r="ZZZZ9"><v>1</v></c></row></sheetData></worksheet>`)}), "not a cell reference"},
		"far cell":          {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<workbook><sheets><sheet name="A" id="r1"/></sheets></workbook>`)}, ooxml.File{Name: "xl/worksheets/sheet1.xml", Data: []byte(`<worksheet><sheetData><row r="1"><c r="XFE1"><v>1</v></c></row></sheetData></worksheet>`)}), "beyond row"},
		"deep xml":          {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(strings.Repeat("<a>", 200) + strings.Repeat("</a>", 200))}), "nested more than 64"},
		"mismatched xml":    {zipOf(t, ooxml.File{Name: "xl/workbook.xml", Data: []byte(`<a><b></a>`)}), "not well formed"},
	} {
		_, err := Read(tc.data, "book.xlsx")
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %q does not mention %q", name, err, tc.want)
		}
		if name == "zip bomb" && !strings.Contains(err.Error(), "possible zip bomb") {
			t.Errorf("%s: error %q", name, err)
		}
	}
	if _, err := Read(nil, "a.xlsx"); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty input: %v", err)
	}
	if _, err := Read([]byte("not a zip"), "a.xlsx"); !errors.Is(err, ooxml.ErrNotZip) {
		t.Errorf("a text file named .xlsx: %v", err)
	}
}

func TestTextFormats(t *testing.T) {
	wb, err := Read([]byte("name;qty;when;ok;code\nAda;3;2024-01-31;TRUE;007\n\"Bo;b\";1.50;2024-01-31T10:00:00;no;\n"), "a.csv")
	if err != nil {
		t.Fatal(err)
	}
	want := [][]Cell{
		{{Text, "name"}, {Text, "qty"}, {Text, "when"}, {Text, "ok"}, {Text, "code"}},
		{{Text, "Ada"}, {Number, "3"}, {Date, "2024-01-31"}, {Bool, "true"}, {Text, "007"}},
		{{Text, "Bo;b"}, {Number, "1.50"}, {Date, "2024-01-31T10:00:00"}, {Text, "no"}},
	}
	if !reflect.DeepEqual(wb.Sheets[0].Rows, want) {
		t.Fatalf("read %+v", wb.Sheets[0].Rows)
	}
	for format, golden := range map[string]string{
		FormatCSV: "name,qty,when,ok,code\nAda,3,2024-01-31,TRUE,007\nBo;b,1.50,2024-01-31T10:00:00,no,\n",
		FormatTSV: "name\tqty\twhen\tok\tcode\nAda\t3\t2024-01-31\tTRUE\t007\nBo;b\t1.50\t2024-01-31T10:00:00\tno\t\n",
		FormatMD:  "| name | qty | when | ok | code |\n| --- | ---: | --- | --- | --- |\n| Ada | 3 | 2024-01-31 | TRUE | 007 |\n| Bo;b | 1.50 | 2024-01-31T10:00:00 | no |  |\n",
		FormatJSON: `[
  {
    "name": "Ada",
    "qty": 3,
    "when": "2024-01-31",
    "ok": true,
    "code": "007"
  },
  {
    "name": "Bo;b",
    "qty": 1.50,
    "when": "2024-01-31T10:00:00",
    "ok": "no",
    "code": null
  }
]
`,
	} {
		got, err := Convert(wb, format, 0, Options{Header: true, Objects: true, Pretty: true})
		if err != nil || string(got) != golden {
			t.Errorf("%s: got %q, %v\nwant %q", format, got, err, golden)
		}
	}
	rows, _ := Convert(wb, FormatJSON, 0, Options{})
	if !strings.HasPrefix(string(rows), `[["name","qty","when","ok","code"],["Ada",3,`) {
		t.Errorf("rows as JSON: %s", rows)
	}
	bom, _ := Convert(wb, FormatCSV, 0, Options{BOM: true})
	if !bytes.HasPrefix(bom, []byte("\ufeff")) {
		t.Error("no byte order mark")
	}

	// JSON in: objects with missing keys, and arrays of arrays, and sheets.
	wb, err = Read([]byte(`[{"a":1,"b":"x"},{"b":null,"c":[1,2],"a":true}]`), "a.json")
	if err != nil {
		t.Fatal(err)
	}
	want = [][]Cell{
		{{Text, "a"}, {Text, "b"}, {Text, "c"}},
		{{Number, "1"}, {Text, "x"}},
		{{Bool, "true"}, {}, {Text, "[1,2]"}},
	}
	if !reflect.DeepEqual(wb.Sheets[0].Rows, want) {
		t.Errorf("JSON objects read as %+v", wb.Sheets[0].Rows)
	}
	wb, err = ParseJSON(`{"One":[[1,2],[3]],"Two":[{"k":"v"}]}`)
	if err != nil || len(wb.Sheets) != 2 || wb.Sheets[1].Name != "Two" {
		t.Errorf("sheets from JSON: %+v, %v", wb, err)
	}
	all := WriteJSON(wb, 0, Options{AllSheets: true})
	if all != `{"One":[[1,2],[3,null]],"Two":[["k"],["v"]]}`+"\n" {
		t.Errorf("all sheets as JSON: %s", all)
	}

	for text, want := range map[string]string{
		"":            "empty",
		"{":           "JSON is not valid",
		`[1,2]`:       "mixes",
		`[{"a":1},2]`: "mixes",
		`"text"`:      "array of objects",
		`[]`:          "empty",
		`[{}]`:        "empty",
		"a,b\n\"x":    "Unclosed quote",
	} {
		name := "a.json"
		if strings.HasPrefix(text, "a,b") {
			name = "a.csv"
		}
		if _, err := Read([]byte(text), name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
	if _, err := Read([]byte("a,b\n\xff\xfe"), "a.csv"); !errors.Is(err, ErrNoText) {
		t.Errorf("binary text: %v", err)
	}
}

func TestSheetNames(t *testing.T) {
	wb := &Workbook{Sheets: []Sheet{{Name: "a/b"}, {Name: "A_B"}, {Name: ""}, {Name: strings.Repeat("é", 40)}, {Name: "'quoted'"}}}
	wb.normalizeNames()
	var got []string
	for _, s := range wb.Sheets {
		got = append(got, s.Name)
	}
	want := []string{"a_b", "A_B (2)", "Sheet3", strings.Repeat("é", 31), "quoted"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
}

func FuzzRead(f *testing.F) {
	for _, format := range []string{FormatXLSX, FormatODS} {
		data, _ := Convert(sample(), format, 0, Options{})
		f.Add(data, "a."+format)
	}
	f.Add([]byte("a,b\n1,2\n"), "a.csv")
	f.Add([]byte(`[{"a":1}]`), "a.json")
	f.Fuzz(func(t *testing.T, data []byte, name string) {
		wb, err := Read(data, name)
		if err != nil {
			return
		}
		for _, format := range []string{FormatCSV, FormatJSON, FormatMD, FormatXLSX, FormatODS} {
			if _, err := Convert(wb, format, 0, Options{Header: true, Objects: true}); err != nil {
				t.Fatalf("%s: %v", format, err)
			}
		}
	})
}
