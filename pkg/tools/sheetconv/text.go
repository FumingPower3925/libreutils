package sheetconv

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

// Formats are the names Convert takes.
const (
	FormatXLSX = "xlsx"
	FormatODS  = "ods"
	FormatCSV  = "csv"
	FormatTSV  = "tsv"
	FormatJSON = "json"
	FormatMD   = "md"
)

// text is what a cell says in a text format.
func (c Cell) text() string {
	switch c.Kind {
	case Bool:
		if c.Value == "true" {
			return "TRUE"
		}
		return "FALSE"
	case Empty:
		return ""
	}
	return c.Value
}

func quoteField(s string, delimiter rune) string {
	if s == "" {
		return s
	}
	if strings.ContainsAny(s, "\"\r\n"+string(delimiter)) || s[0] == ' ' || s[0] == '\t' || s[len(s)-1] == ' ' || s[len(s)-1] == '\t' {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// WriteCSV writes a sheet as delimited text, every row as wide as the sheet.
func WriteCSV(s *Sheet, opt Options) string {
	delimiter := opt.Delimiter
	if delimiter == 0 {
		delimiter = ','
	}
	width := s.Width()
	var b strings.Builder
	if opt.BOM {
		b.WriteString("\ufeff")
	}
	for _, row := range s.Rows {
		for j := range width {
			if j > 0 {
				b.WriteRune(delimiter)
			}
			if j < len(row) {
				b.WriteString(quoteField(row[j].text(), delimiter))
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// jsonValue turns a cell into a JSON value.
func jsonValue(c Cell) *jsontree.Value {
	switch c.Kind {
	case Empty:
		return jsontree.NewNull()
	case Bool:
		return jsontree.NewBool(c.Value == "true")
	case Number:
		if jsonNum.MatchString(c.Value) {
			return jsontree.NewNumber(c.Value)
		}
	}
	return jsontree.NewString(c.Value)
}

// headerNames makes the first row into unique, non-empty keys.
func headerNames(row []Cell, width int) []string {
	names := make([]string, width)
	seen := map[string]bool{}
	for j := range width {
		name := ""
		if j < len(row) {
			name = row[j].text()
		}
		if name == "" {
			name = "column" + strconv.Itoa(j+1)
		}
		base := name
		for n := 2; seen[name]; n++ {
			name = base + "_" + strconv.Itoa(n)
		}
		seen[name] = true
		names[j] = name
	}
	return names
}

func sheetJSON(s *Sheet, opt Options) *jsontree.Value {
	width := s.Width()
	out := jsontree.NewArray()
	rows := s.Rows
	var names []string
	if opt.Objects && opt.Header && len(rows) > 0 {
		names = headerNames(rows[0], width)
		rows = rows[1:]
	} else if opt.Objects {
		names = make([]string, width)
		for j := range names {
			names[j] = colName(j)
		}
	}
	for _, row := range rows {
		if names != nil {
			obj := jsontree.NewObject()
			for j, name := range names {
				c := Cell{}
				if j < len(row) {
					c = row[j]
				}
				obj.Set(name, jsonValue(c))
			}
			out.Items = append(out.Items, obj)
			continue
		}
		arr := jsontree.NewArray()
		for j := range width {
			c := Cell{}
			if j < len(row) {
				c = row[j]
			}
			arr.Items = append(arr.Items, jsonValue(c))
		}
		out.Items = append(out.Items, arr)
	}
	return out
}

// WriteJSON writes one sheet, or with AllSheets every sheet, as JSON.
func WriteJSON(wb *Workbook, sheet int, opt Options) string {
	indent := ""
	if opt.Pretty {
		indent = "  "
	}
	if opt.AllSheets {
		obj := jsontree.NewObject()
		for i := range wb.Sheets {
			obj.Set(wb.Sheets[i].Name, sheetJSON(&wb.Sheets[i], opt))
		}
		return jsontree.Write(obj, indent) + "\n"
	}
	return jsontree.Write(sheetJSON(&wb.Sheets[sheet], opt), indent) + "\n"
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r\n", "<br>")
	s = strings.ReplaceAll(s, "\n", "<br>")
	return strings.ReplaceAll(s, "\r", "<br>")
}

// WriteMarkdown writes a sheet as a pipe table. The first row is the header
// when opt.Header is set; otherwise the columns are named A, B, C.
func WriteMarkdown(s *Sheet, opt Options) string {
	width := s.Width()
	if width == 0 {
		return ""
	}
	rows := s.Rows
	head := make([]string, width)
	if opt.Header && len(rows) > 0 {
		for j := range width {
			if j < len(rows[0]) {
				head[j] = mdCell(rows[0][j].text())
			}
		}
		rows = rows[1:]
	} else {
		for j := range head {
			head[j] = colName(j)
		}
	}
	right := make([]bool, width)
	for j := range width {
		numbers := 0
		for _, row := range rows {
			if j < len(row) && row[j].Kind == Number {
				numbers++
			} else if j < len(row) && row[j].Kind != Empty {
				numbers = -1 << 30
			}
		}
		right[j] = numbers > 0
	}
	var b strings.Builder
	line := func(cells []string) {
		b.WriteString("|")
		for _, c := range cells {
			b.WriteString(" " + c + " |")
		}
		b.WriteByte('\n')
	}
	line(head)
	sep := make([]string, width)
	for j := range sep {
		sep[j] = "---"
		if right[j] {
			sep[j] = "---:"
		}
	}
	line(sep)
	for _, row := range rows {
		cells := make([]string, width)
		for j := range width {
			if j < len(row) {
				cells[j] = mdCell(row[j].text())
			}
		}
		line(cells)
	}
	return b.String()
}

// Convert writes a workbook in one of the formats. Text formats write the
// sheet at index sheet; JSON may write all of them.
func Convert(wb *Workbook, format string, sheet int, opt Options) ([]byte, error) {
	if sheet < 0 || sheet >= len(wb.Sheets) {
		return nil, errors.New("there is no such sheet")
	}
	if err := CheckText(wb); err != nil {
		return nil, err
	}
	switch format {
	case FormatXLSX:
		return WriteXLSX(wb, opt)
	case FormatODS:
		return WriteODS(wb, opt)
	case FormatCSV:
		return []byte(WriteCSV(&wb.Sheets[sheet], opt)), nil
	case FormatTSV:
		opt.Delimiter = '\t'
		return []byte(WriteCSV(&wb.Sheets[sheet], opt)), nil
	case FormatJSON:
		return []byte(WriteJSON(wb, sheet, opt)), nil
	case FormatMD:
		return []byte(WriteMarkdown(&wb.Sheets[sheet], opt)), nil
	}
	return nil, fmt.Errorf("unknown format %q", format)
}

// ODS writing ---------------------------------------------------------------

const (
	odsMime = "application/vnd.oasis.opendocument.spreadsheet"
	odsNS   = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0" xmlns:xlink="http://www.w3.org/1999/xlink"`
)

// odsParagraphs writes text as paragraphs, keeping tabs and runs of spaces.
func odsParagraphs(s string) string {
	var b strings.Builder
	for line := range strings.SplitSeq(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n") {
		b.WriteString("<text:p>")
		i := 0
		for i < len(line) {
			switch line[i] {
			case ' ':
				j := i
				for j < len(line) && line[j] == ' ' {
					j++
				}
				if j-i == 1 && i > 0 && j < len(line) {
					b.WriteByte(' ')
				} else {
					b.WriteString(`<text:s text:c="` + strconv.Itoa(j-i) + `"/>`)
				}
				i = j
			case '\t':
				b.WriteString("<text:tab/>")
				i++
			default:
				j := i
				for j < len(line) && line[j] != ' ' && line[j] != '\t' {
					j++
				}
				b.WriteString(ooxml.Escape(line[i:j]))
				i = j
			}
		}
		b.WriteString("</text:p>")
	}
	return b.String()
}

// WriteODS writes a workbook as an OpenDocument spreadsheet.
func WriteODS(wb *Workbook, opt Options) ([]byte, error) {
	book := &Workbook{Sheets: append([]Sheet(nil), wb.Sheets...)}
	if len(book.Sheets) == 0 {
		book.Sheets = []Sheet{{Name: "Sheet1"}}
	}
	book.normalizeNames()

	var b strings.Builder
	b.WriteString(xmlHdr + `<office:document-content ` + odsNS + ` office:version="1.3"><office:automatic-styles>` +
		`<number:date-style style:name="N1"><number:year number:style="long"/><number:text>-</number:text><number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/></number:date-style>` +
		`<number:date-style style:name="N2"><number:year number:style="long"/><number:text>-</number:text><number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/><number:text> </number:text><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/><number:text>:</number:text><number:seconds number:style="long"/></number:date-style>` +
		`<number:time-style style:name="N3"><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/><number:text>:</number:text><number:seconds number:style="long"/></number:time-style>` +
		`<style:style style:name="ce1" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N1"/>` +
		`<style:style style:name="ce2" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N2"/>` +
		`<style:style style:name="ce3" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N3"/>` +
		`<style:style style:name="ce4" style:family="table-cell" style:parent-style-name="Default"><style:text-properties fo:font-weight="bold"/></style:style>` +
		`</office:automatic-styles><office:body><office:spreadsheet>`)
	for _, s := range book.Sheets {
		width := s.Width()
		b.WriteString(`<table:table table:name="` + ooxml.Escape(s.Name) + `">`)
		if width > 0 {
			b.WriteString(`<table:table-column table:number-columns-repeated="` + strconv.Itoa(width) + `"/>`)
		}
		for ri, row := range s.Rows {
			b.WriteString("<table:table-row>")
			empty := 0
			flush := func() {
				switch empty {
				case 0:
				case 1:
					b.WriteString("<table:table-cell/>")
				default:
					b.WriteString(`<table:table-cell table:number-columns-repeated="` + strconv.Itoa(empty) + `"/>`)
				}
				empty = 0
			}
			for _, c := range row {
				if c.Kind == Empty {
					empty++
					continue
				}
				flush()
				bold := ""
				if opt.Header && ri == 0 {
					bold = ` table:style-name="ce4"`
				}
				switch c.Kind {
				case Number:
					if isNumeral(c.Value) {
						b.WriteString(`<table:table-cell` + bold + ` office:value-type="float" office:value="` + c.Value + `"><text:p>` + ooxml.Escape(c.Value) + `</text:p></table:table-cell>`)
						continue
					}
				case Bool:
					b.WriteString(`<table:table-cell` + bold + ` office:value-type="boolean" office:boolean-value="` + c.Value + `"><text:p>` + c.text() + `</text:p></table:table-cell>`)
					continue
				case Date:
					if isoValue(c.Value) {
						attr, style := ` office:date-value="`+c.Value+`"`, "ce1"
						switch {
						case isoTime.MatchString(c.Value):
							attr = ` office:time-value="PT` + c.Value[0:2] + `H` + c.Value[3:5] + `M` + c.Value[6:8] + `S"`
							style = "ce3"
							b.WriteString(`<table:table-cell table:style-name="` + style + `" office:value-type="time"` + attr + `><text:p>` + c.Value + `</text:p></table:table-cell>`)
							continue
						case strings.Contains(c.Value, "T"):
							style = "ce2"
						}
						b.WriteString(`<table:table-cell table:style-name="` + style + `" office:value-type="date"` + attr + `><text:p>` + strings.Replace(c.Value, "T", " ", 1) + `</text:p></table:table-cell>`)
						continue
					}
				}
				b.WriteString(`<table:table-cell` + bold + ` office:value-type="string">` + odsParagraphs(c.Value) + `</table:table-cell>`)
			}
			if len(row) == 0 {
				b.WriteString("<table:table-cell/>")
			}
			b.WriteString("</table:table-row>")
		}
		b.WriteString("</table:table>")
	}
	b.WriteString("</office:spreadsheet></office:body></office:document-content>")

	meta := xmlHdr + `<office:document-meta ` + odsNS + ` office:version="1.3"><office:meta><meta:generator xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0">LibreUtils</meta:generator></office:meta></office:document-meta>`
	styles := xmlHdr + `<office:document-styles ` + odsNS + ` office:version="1.3"><office:styles><style:default-style style:family="table-cell"/><style:style style:name="Default" style:family="table-cell"/></office:styles></office:document-styles>`
	manifest := xmlHdr + `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="` + odsMime + `"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	return ooxml.Write([]ooxml.File{
		{Name: "mimetype", Data: []byte(odsMime), Store: true},
		{Name: "META-INF/manifest.xml", Data: []byte(manifest)},
		{Name: "content.xml", Data: []byte(b.String())},
		{Name: "styles.xml", Data: []byte(styles)},
		{Name: "meta.xml", Data: []byte(meta)},
	}, opt.Store)
}
