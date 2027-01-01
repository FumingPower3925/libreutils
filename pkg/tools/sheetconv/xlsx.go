package sheetconv

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

// xmlPart reads an entry and scans it. A missing entry is not an error: ok
// is false.
func xmlPart(pkg *ooxml.Package, name string) (*ooxml.Scanner, bool, error) {
	data, ok, err := pkg.Read(name)
	if err != nil || !ok {
		return nil, ok, err
	}
	return ooxml.NewScanner(data, MaxDepth), true, nil
}

func badPart(name string, err error) error {
	return fmt.Errorf("%s: %w", name, err)
}

// --- Reading -----------------------------------------------------------------

func readXLSX(pkg *ooxml.Package) (*Workbook, error) {
	type sheetRef struct{ name, rid string }
	var refs []sheetRef
	date1904 := false

	sc, ok, err := xmlPart(pkg, "xl/workbook.xml")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotBook
	}
	for {
		tok, more, err := sc.Next()
		if err != nil {
			return nil, badPart("xl/workbook.xml", err)
		}
		if !more {
			break
		}
		if tok.Kind != ooxml.Start {
			continue
		}
		switch tok.Name {
		case "workbookPr":
			date1904 = tok.Attr("date1904") == "1" || tok.Attr("date1904") == "true"
		case "sheet":
			if len(refs) >= MaxSheets {
				return nil, tooMany("sheets", MaxSheets)
			}
			refs = append(refs, sheetRef{tok.Attr("name"), tok.Attr("id")})
		}
	}
	if len(refs) == 0 {
		return nil, errors.New("the workbook has no sheets")
	}

	// Where each sheet lives.
	targets := map[string]string{}
	if sc, ok, err := xmlPart(pkg, "xl/_rels/workbook.xml.rels"); err != nil {
		return nil, err
	} else if ok {
		for {
			tok, more, err := sc.Next()
			if err != nil {
				return nil, badPart("xl/_rels/workbook.xml.rels", err)
			}
			if !more {
				break
			}
			if tok.Kind == ooxml.Start && tok.Name == "Relationship" && strings.HasSuffix(tok.Attr("Type"), "/worksheet") {
				target := tok.Attr("Target")
				if strings.HasPrefix(target, "/") {
					target = strings.TrimPrefix(path.Clean(target), "/")
				} else {
					target = path.Clean("xl/" + target)
				}
				targets[tok.Attr("Id")] = target
			}
		}
	}

	shared, err := readSharedStrings(pkg)
	if err != nil {
		return nil, err
	}
	dateStyles, err := readDateStyles(pkg)
	if err != nil {
		return nil, err
	}

	wb := &Workbook{}
	cnt := &counter{}
	for i, ref := range refs {
		target := targets[ref.rid]
		if target == "" {
			target = "xl/worksheets/sheet" + strconv.Itoa(i+1) + ".xml"
		}
		rows, err := readWorksheet(pkg, target, shared, dateStyles, date1904, cnt)
		if err != nil {
			return nil, err
		}
		wb.Sheets = append(wb.Sheets, Sheet{Name: ref.name, Rows: rows})
	}
	wb.normalizeNames()
	if wb.Empty() {
		return nil, ErrEmpty
	}
	return wb, nil
}

// readSharedStrings reads xl/sharedStrings.xml: the text of every <si>,
// without the phonetic runs.
func readSharedStrings(pkg *ooxml.Package) ([]string, error) {
	sc, ok, err := xmlPart(pkg, "xl/sharedStrings.xml")
	if err != nil || !ok {
		return nil, err
	}
	var out []string
	var cur strings.Builder
	inSI, inT, phonetic := false, false, 0
	for {
		tok, more, err := sc.Next()
		if err != nil {
			return nil, badPart("xl/sharedStrings.xml", err)
		}
		if !more {
			return out, nil
		}
		switch tok.Kind {
		case ooxml.Start:
			switch tok.Name {
			case "si":
				if len(out) >= MaxStrings {
					return nil, tooMany("shared strings", MaxStrings)
				}
				inSI = true
				cur.Reset()
			case "rPh":
				phonetic++
			case "t":
				inT = inSI && phonetic == 0
			}
		case ooxml.End:
			switch tok.Name {
			case "si":
				out = append(out, cur.String())
				inSI = false
			case "rPh":
				phonetic--
			case "t":
				inT = false
			}
		case ooxml.Text:
			if inT {
				cur.WriteString(tok.Text)
			}
		}
	}
}

var (
	elapsed   = regexp.MustCompile(`(?i)\[(?:h+|m+|s+)\]`)
	quoted    = regexp.MustCompile(`"[^"]*"`)
	bracketed = regexp.MustCompile(`\[[^\]]*\]`)
	escaped   = regexp.MustCompile(`\\.|_.|\*.`)
	dateChars = regexp.MustCompile(`(?i)[dmyhs]`)
)

// isDateFormat says whether a number format shows dates or times.
func isDateFormat(id int, code string, custom bool) bool {
	if !custom {
		return id >= 14 && id <= 22 || id >= 27 && id <= 36 || id >= 45 && id <= 47 || id >= 50 && id <= 58
	}
	if elapsed.MatchString(code) {
		return true
	}
	code = quoted.ReplaceAllString(code, "")
	code = escaped.ReplaceAllString(code, "")
	code = bracketed.ReplaceAllString(code, "")
	return dateChars.MatchString(code)
}

// readDateStyles returns, for each cell format of xl/styles.xml, whether it
// shows a date.
func readDateStyles(pkg *ooxml.Package) ([]bool, error) {
	sc, ok, err := xmlPart(pkg, "xl/styles.xml")
	if err != nil || !ok {
		return nil, err
	}
	formats := map[int]string{}
	var styles []bool
	inXfs := false
	for {
		tok, more, err := sc.Next()
		if err != nil {
			return nil, badPart("xl/styles.xml", err)
		}
		if !more {
			return styles, nil
		}
		switch {
		case tok.Kind == ooxml.Start && tok.Name == "numFmt":
			if id, err := strconv.Atoi(tok.Attr("numFmtId")); err == nil {
				formats[id] = tok.Attr("formatCode")
			}
		case tok.Kind == ooxml.Start && tok.Name == "cellXfs":
			inXfs = true
		case tok.Kind == ooxml.End && tok.Name == "cellXfs":
			inXfs = false
		case tok.Kind == ooxml.Start && tok.Name == "xf" && inXfs:
			if len(styles) >= MaxStrings {
				return nil, tooMany("cell formats", MaxStrings)
			}
			id, _ := strconv.Atoi(tok.Attr("numFmtId"))
			code, custom := formats[id]
			styles = append(styles, isDateFormat(id, code, custom))
		}
	}
}

// readWorksheet reads one sheet.
func readWorksheet(pkg *ooxml.Package, name string, shared []string, dateStyles []bool, date1904 bool, cnt *counter) ([][]Cell, error) {
	sc, ok, err := xmlPart(pkg, name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("the workbook lists a sheet whose file %s is missing", name)
	}
	g := grid{n: cnt}
	rowNo, colNo := -1, -1
	var (
		inCell, inV, inT, inInline bool
		phonetic                   int
		ref, typ                   string
		style                      int
		v, inline                  strings.Builder
		hasInline                  bool
		cellRow, cellCol           int
	)
	finish := func() error {
		var c Cell
		val := strings.TrimSpace(v.String())
		switch typ {
		case "s":
			if n, err := strconv.Atoi(val); err == nil && n >= 0 && n < len(shared) && shared[n] != "" {
				c = Cell{Text, shared[n]}
			}
		case "inlineStr":
			if inline.Len() > 0 {
				c = Cell{Text, inline.String()}
			}
		case "str":
			if v.Len() > 0 {
				c = Cell{Text, v.String()}
			}
		case "b":
			switch val {
			case "1":
				c = Cell{Bool, "true"}
			case "0":
				c = Cell{Bool, "false"}
			}
		case "e":
			if val != "" {
				c = Cell{Text, val}
			}
		case "d":
			if isoValue(val) {
				c = Cell{Date, val}
			} else if val != "" {
				c = Cell{Text, val}
			}
		default:
			switch {
			case val == "":
				if hasInline && inline.Len() > 0 {
					c = Cell{Text, inline.String()}
				}
			case isNumeral(val):
				c = Cell{Number, val}
				if style >= 0 && style < len(dateStyles) && dateStyles[style] {
					f, _ := strconv.ParseFloat(val, 64)
					if iso, ok := SerialToISO(f, date1904); ok {
						c = Cell{Date, iso}
					}
				}
			default:
				c = Cell{Text, val}
			}
		}
		return g.put(cellRow, cellCol, c)
	}
	for {
		tok, more, err := sc.Next()
		if err != nil {
			return nil, badPart(name, err)
		}
		if !more {
			break
		}
		switch tok.Kind {
		case ooxml.Start:
			switch tok.Name {
			case "row":
				if n, err := strconv.Atoi(tok.Attr("r")); err == nil && n >= 1 {
					rowNo = n - 1
				} else {
					rowNo++
				}
				colNo = -1
			case "c":
				inCell, hasInline = true, false
				typ, style = tok.Attr("t"), -1
				if n, err := strconv.Atoi(tok.Attr("s")); err == nil {
					style = n
				}
				ref = tok.Attr("r")
				if ref != "" {
					r, c, ok := cellRef(ref)
					if !ok {
						return nil, fmt.Errorf("%s: %q is not a cell reference", name, ref)
					}
					cellRow, cellCol = r, c
					rowNo, colNo = r, c
				} else {
					colNo++
					cellRow, cellCol = max(rowNo, 0), colNo
				}
				v.Reset()
				inline.Reset()
			case "v":
				inV = inCell
			case "is":
				inInline, hasInline = inCell, true
			case "rPh":
				phonetic++
			case "t":
				inT = inInline && phonetic == 0
			}
		case ooxml.End:
			switch tok.Name {
			case "c":
				if inCell {
					if err := finish(); err != nil {
						return nil, err
					}
				}
				inCell = false
			case "v":
				inV = false
			case "is":
				inInline = false
			case "rPh":
				phonetic--
			case "t":
				inT = false
			}
		case ooxml.Text:
			switch {
			case inV:
				v.WriteString(tok.Text)
			case inT:
				inline.WriteString(tok.Text)
			}
		}
	}
	return g.finish()
}

// --- Writing -----------------------------------------------------------------

// Options are the settings of a conversion.
type Options struct {
	// Header says that the first row holds names: the workbook freezes and
	// bolds it, and JSON objects take their keys from it.
	Header bool
	// Store leaves a ZIP package uncompressed, which makes it the same bytes
	// in every implementation.
	Store bool
	// Delimiter is the field separator of CSV output; a comma by default.
	Delimiter rune
	// BOM puts a byte order mark before CSV text, so that Excel reads UTF-8.
	BOM bool
	// Objects writes JSON as an array of objects rather than of arrays.
	Objects bool
	// Pretty indents JSON.
	Pretty bool
	// AllSheets writes every sheet to JSON, under its name.
	AllSheets bool
}

const (
	nsMain = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	nsRel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	xmlHdr = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

// needsPreserve says whether a text node keeps its white space only with
// xml:space="preserve".
func needsPreserve(s string) bool {
	return s != strings.TrimSpace(s) || strings.Contains(s, "\n") || strings.Contains(s, "  ") || strings.Contains(s, "\t")
}

// columnWidth guesses a width from the first rows of a column.
func columnWidths(s *Sheet) []int {
	widths := make([]int, s.Width())
	for i, row := range s.Rows {
		if i >= 500 {
			break
		}
		for j, c := range row {
			n := 0
			for _, r := range c.Value {
				if r == '\n' {
					break
				}
				n++
			}
			widths[j] = max(widths[j], n)
		}
	}
	for j, n := range widths {
		widths[j] = min(60, max(8, n+2))
	}
	return widths
}

// WriteXLSX writes a workbook as an Excel file.
func WriteXLSX(wb *Workbook, opt Options) ([]byte, error) {
	book := &Workbook{Sheets: append([]Sheet(nil), wb.Sheets...)}
	if len(book.Sheets) == 0 {
		book.Sheets = []Sheet{{Name: "Sheet1"}}
	}
	book.normalizeNames()

	var strs []string
	index := map[string]int{}
	refs := 0
	sst := func(s string) int {
		refs++
		if i, ok := index[s]; ok {
			return i
		}
		index[s] = len(strs)
		strs = append(strs, s)
		return len(strs) - 1
	}

	files := []ooxml.File{{Name: "[Content_Types].xml"}, {Name: "_rels/.rels"}, {Name: "xl/workbook.xml"}, {Name: "xl/_rels/workbook.xml.rels"}, {Name: "xl/styles.xml"}, {Name: "xl/sharedStrings.xml"}}
	var sheetFiles []ooxml.File
	for si := range book.Sheets {
		s := &book.Sheets[si]
		var b strings.Builder
		b.WriteString(xmlHdr + `<worksheet xmlns="` + nsMain + `">`)
		width := s.Width()
		if len(s.Rows) > 0 && width > 0 {
			b.WriteString(`<dimension ref="A1:` + colName(width-1) + strconv.Itoa(len(s.Rows)) + `"/>`)
		}
		b.WriteString(`<sheetViews><sheetView workbookViewId="0"`)
		if si == 0 {
			b.WriteString(` tabSelected="1"`)
		}
		if opt.Header && len(s.Rows) > 1 {
			b.WriteString(`><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/><selection pane="bottomLeft"/></sheetView></sheetViews>`)
		} else {
			b.WriteString(`/></sheetViews>`)
		}
		b.WriteString(`<sheetFormatPr defaultRowHeight="15"/>`)
		if width > 0 {
			b.WriteString("<cols>")
			for j, w := range columnWidths(s) {
				n := strconv.Itoa(j + 1)
				b.WriteString(`<col min="` + n + `" max="` + n + `" width="` + strconv.Itoa(w) + `" customWidth="1"/>`)
			}
			b.WriteString("</cols>")
		}
		b.WriteString("<sheetData>")
		for ri, row := range s.Rows {
			if len(row) == 0 {
				continue
			}
			rn := strconv.Itoa(ri + 1)
			b.WriteString(`<row r="` + rn + `">`)
			for ci, c := range row {
				if c.Kind == Empty {
					continue
				}
				at := colName(ci) + rn
				bold := ""
				if opt.Header && ri == 0 {
					bold = ` s="4"`
				}
				switch {
				case c.Kind == Number && isNumeral(c.Value):
					b.WriteString(`<c r="` + at + `"` + bold + `><v>` + c.Value + `</v></c>`)
				case c.Kind == Bool:
					v := "0"
					if c.Value == "true" {
						v = "1"
					}
					b.WriteString(`<c r="` + at + `"` + bold + ` t="b"><v>` + v + `</v></c>`)
				case c.Kind == Date:
					if serial, style, ok := isoToSerial(c.Value); ok {
						b.WriteString(`<c r="` + at + `" s="` + strconv.Itoa(style) + `"><v>` + serial + `</v></c>`)
						break
					}
					fallthrough
				default:
					b.WriteString(`<c r="` + at + `"` + bold + ` t="s"><v>` + strconv.Itoa(sst(c.Value)) + `</v></c>`)
				}
			}
			b.WriteString("</row>")
		}
		b.WriteString("</sheetData></worksheet>")
		sheetFiles = append(sheetFiles, ooxml.File{Name: "xl/worksheets/sheet" + strconv.Itoa(si+1) + ".xml", Data: []byte(b.String())})
	}

	// The parts that list the sheets.
	var types, rels, sheets, bookRels strings.Builder
	types.WriteString(xmlHdr + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	bookRels.WriteString(xmlHdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	sheets.WriteString(xmlHdr + `<workbook xmlns="` + nsMain + `" xmlns:r="` + nsRel + `"><bookViews><workbookView/></bookViews><sheets>`)
	for i, s := range book.Sheets {
		n := strconv.Itoa(i + 1)
		types.WriteString(`<Override PartName="/xl/worksheets/sheet` + n + `.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`)
		bookRels.WriteString(`<Relationship Id="rId` + n + `" Type="` + nsRel + `/worksheet" Target="worksheets/sheet` + n + `.xml"/>`)
		sheets.WriteString(`<sheet name="` + ooxml.Escape(s.Name) + `" sheetId="` + n + `" r:id="rId` + n + `"/>`)
	}
	k := len(book.Sheets)
	types.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/><Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/></Types>`)
	bookRels.WriteString(`<Relationship Id="rId` + strconv.Itoa(k+1) + `" Type="` + nsRel + `/styles" Target="styles.xml"/><Relationship Id="rId` + strconv.Itoa(k+2) + `" Type="` + nsRel + `/sharedStrings" Target="sharedStrings.xml"/></Relationships>`)
	sheets.WriteString(`</sheets></workbook>`)
	rels.WriteString(xmlHdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + nsRel + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`)

	var sstXML strings.Builder
	sstXML.WriteString(xmlHdr + `<sst xmlns="` + nsMain + `" count="` + strconv.Itoa(refs) + `" uniqueCount="` + strconv.Itoa(len(strs)) + `">`)
	for _, s := range strs {
		if needsPreserve(s) {
			sstXML.WriteString(`<si><t xml:space="preserve">` + ooxml.Escape(s) + `</t></si>`)
		} else {
			sstXML.WriteString(`<si><t>` + ooxml.Escape(s) + `</t></si>`)
		}
	}
	sstXML.WriteString("</sst>")

	const styles = xmlHdr + `<styleSheet xmlns="` + nsMain + `"><numFmts count="3"><numFmt numFmtId="164" formatCode="yyyy\-mm\-dd"/><numFmt numFmtId="165" formatCode="yyyy\-mm\-dd\ hh:mm:ss"/><numFmt numFmtId="166" formatCode="hh:mm:ss"/></numFmts>` +
		`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="5"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
		`<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
		`<xf numFmtId="166" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
		`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs>` +
		`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`

	files[0].Data = []byte(types.String())
	files[1].Data = []byte(rels.String())
	files[2].Data = []byte(sheets.String())
	files[3].Data = []byte(bookRels.String())
	files[4].Data = []byte(styles)
	files[5].Data = []byte(sstXML.String())
	return ooxml.Write(append(files, sheetFiles...), opt.Store)
}
