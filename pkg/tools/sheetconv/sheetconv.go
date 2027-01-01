// Package sheetconv reads and writes spreadsheets: Excel workbooks (.xlsx),
// OpenDocument spreadsheets (.ods), CSV, TSV, JSON and Markdown tables.
//
// Every reader treats the file as hostile. A package is unpacked through
// pkg/tools/ooxml, which bounds the entry count, the unpacked size and the
// compression ratio; the XML is scanned without entities; and the number of
// rows, columns and cells is bounded, including the repeat counts of the
// OpenDocument format, which could otherwise turn a few bytes into billions of
// cells.
package sheetconv

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/pkg/tools/csvjson"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
	"github.com/FumingPower3925/libreutils/pkg/tools/ooxml"
)

// The bounds on what is read.
const (
	// MaxInput is the largest file, in bytes.
	MaxInput = 64 << 20
	// MaxSheets is the most sheets of a workbook.
	MaxSheets = 256
	// MaxRows and MaxCols are the limits of Excel itself.
	MaxRows = 1_048_576
	MaxCols = 16_384
	// MaxCells is the most cells that hold something.
	MaxCells = 1_000_000
	// MaxArea is the most cells of the used range of a sheet, empty ones
	// included, because writing a CSV spends one separator on each.
	MaxArea = 16_000_000
	// MaxStrings is the most shared strings of a workbook.
	MaxStrings = 2_000_000
	// MaxDepth is how deeply XML may nest.
	MaxDepth = 64
	// MaxRepeat is the largest repeat count of an OpenDocument row.
	MaxRepeat = MaxRows
	// MaxCellChars is the longest text of one cell, in UTF-16 code units (the
	// script counts the same way).
	MaxCellChars = 64 << 10
	// MaxTotalChars is the most characters of text all the cells of a workbook
	// hold together, repeated and shared ones counted each time they are used.
	MaxTotalChars = 16 << 20
)

// Limits is what a package may unpack to.
var Limits = ooxml.Limits{
	MaxArchive: MaxInput,
	MaxEntries: 4000,
	MaxEntry:   96 << 20,
	MaxTotal:   256 << 20,
	MaxRatio:   200,
}

// Kind is the type of a cell.
type Kind uint8

// The kinds of cell.
const (
	Empty Kind = iota
	Text
	Number
	Bool
	Date
)

// Cell is one cell. Number keeps the digits as they were written, Bool is
// "true" or "false", and Date is ISO 8601: YYYY-MM-DD, YYYY-MM-DDTHH:MM:SS or
// HH:MM:SS.
type Cell struct {
	Kind  Kind
	Value string
}

// Sheet is one table. Rows may be of different lengths; nothing in them is
// empty at the end.
type Sheet struct {
	Name string
	Rows [][]Cell
}

// Workbook is a list of sheets.
type Workbook struct {
	Sheets []Sheet
}

// Width is the number of columns of the widest row.
func (s *Sheet) Width() int {
	w := 0
	for _, row := range s.Rows {
		w = max(w, len(row))
	}
	return w
}

// CellCount is the number of cells that hold something.
func (s *Sheet) CellCount() int {
	n := 0
	for _, row := range s.Rows {
		for _, c := range row {
			if c.Kind != Empty {
				n++
			}
		}
	}
	return n
}

// Errors the readers share with the script.
var (
	ErrEmpty       = errors.New("the spreadsheet is empty: it has no cells with data")
	ErrNoText      = errors.New("the file is not valid UTF-8 text")
	ErrNotBook     = errors.New("this ZIP file is not a spreadsheet: it has neither xl/workbook.xml nor an OpenDocument content.xml")
	ErrNotODSSheet = errors.New("this OpenDocument file is not a spreadsheet")
)

func tooMany(what string, limit int) error {
	return fmt.Errorf("the workbook has more than %d %s; the limit is %d", limit, what, limit)
}

// textLen is the length of s in UTF-16 code units, as the script counts it.
func textLen(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func errCellChars() error {
	return fmt.Errorf("a cell holds more than %d characters of text", MaxCellChars)
}

func errTotalChars() error {
	return fmt.Errorf("the workbook holds more than %d characters of cell text; the limit is %d", MaxTotalChars, MaxTotalChars)
}

// counter holds what a workbook has used of its limits while it is read.
type counter struct {
	cells int
	chars int
}

// charge counts the text of a cell that is used times times, and refuses a cell
// that is too long and a workbook whose text is too much.
func (n *counter) charge(c Cell, times int) error {
	l := textLen(c.Value)
	if l > MaxCellChars {
		return errCellChars()
	}
	if n.chars += l * times; n.chars > MaxTotalChars {
		return errTotalChars()
	}
	return nil
}

// CheckText refuses a workbook with a cell of too much text, or too much text
// in all its cells, so that no output can grow beyond what the input looks like.
func CheckText(wb *Workbook) error {
	var n counter
	for _, sh := range wb.Sheets {
		for _, row := range sh.Rows {
			for _, c := range row {
				if c.Kind == Empty {
					continue
				}
				if err := n.charge(c, 1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// grid builds the rows of a sheet from cells put at positions, and holds the
// limits.
type grid struct {
	rows [][]Cell
	n    *counter
}

func (g *grid) put(row, col int, c Cell) error {
	if row >= MaxRows || col >= MaxCols {
		return fmt.Errorf("a cell lies beyond row %d or column %d, the limits of a sheet", MaxRows, MaxCols)
	}
	if c.Kind == Empty {
		return nil
	}
	if g.n.cells++; g.n.cells > MaxCells {
		return tooMany("cells", MaxCells)
	}
	if err := g.n.charge(c, 1); err != nil {
		return err
	}
	for len(g.rows) <= row {
		g.rows = append(g.rows, nil)
	}
	r := g.rows[row]
	if len(r) <= col {
		r = append(r, make([]Cell, col+1-len(r))...)
		g.rows[row] = r
	}
	r[col] = c
	return nil
}

// finish drops the empty end of every row and the empty rows at the bottom.
func (g *grid) finish() ([][]Cell, error) {
	rows := g.rows
	width := 0
	for i, r := range rows {
		n := len(r)
		for n > 0 && r[n-1].Kind == Empty {
			n--
		}
		rows[i] = r[:n]
		width = max(width, n)
	}
	for len(rows) > 0 && len(rows[len(rows)-1]) == 0 {
		rows = rows[:len(rows)-1]
	}
	if len(rows)*width > MaxArea {
		return nil, fmt.Errorf("the used range of a sheet is %d rows by %d columns, more than the %d cells the converter handles", len(rows), width, MaxArea)
	}
	return rows, nil
}

// --- Numbers and dates -----------------------------------------------------

var (
	numeral  = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)
	jsonNum  = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)
	isoDate  = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:T([0-9]{2}):([0-9]{2}):([0-9]{2}))?$`)
	isoTime  = regexp.MustCompile(`^([0-9]{2}):([0-9]{2}):([0-9]{2})$`)
	odsDate  = regexp.MustCompile(`^([0-9]{4,})-([0-9]{2})-([0-9]{2})(?:T([0-9]{2}):([0-9]{2}):([0-9]{2})(?:\.[0-9]+)?(?:Z|[+-][0-9]{2}:[0-9]{2})?)?$`)
	odsTime  = regexp.MustCompile(`^PT([0-9]+)H([0-9]+)M([0-9]+)(?:\.[0-9]+)?S$`)
	digitsIn = regexp.MustCompile(`[0-9]`)
)

// isNumeral reports whether s is a number as a spreadsheet writes it.
func isNumeral(s string) bool {
	if !numeral.MatchString(s) {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	return err == nil && !math.IsInf(f, 0) && !math.IsNaN(f)
}

// isPlainNumber reports whether s is a JSON number of at most 15 digits,
// which every reader holds exactly; the spreadsheet of a CSV takes only
// those as numbers.
func isPlainNumber(s string) bool {
	if !jsonNum.MatchString(s) {
		return false
	}
	mantissa := s
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		mantissa = s[:i]
	}
	return len(digitsIn.FindAllString(mantissa, -1)) <= 15
}

// daysFromCivil counts days from 1970-01-01 to a date of the proleptic
// Gregorian calendar.
func daysFromCivil(y, m, d int) int {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func civilFromDays(z int) (y, m, d int) {
	z += 719468
	era := z / 146097
	if z < 0 {
		era = (z - 146096) / 146097
	}
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y = yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = doy - (153*mp+2)/5 + 1
	m = mp + 3
	if m > 12 {
		m -= 12
	}
	if m <= 2 {
		y++
	}
	return y, m, d
}

func daysIn(y, m int) int {
	switch m {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// validDate checks the parts of a date and time.
func validDate(y, m, d, hh, mm, ss int) bool {
	return y >= 1 && m >= 1 && m <= 12 && d >= 1 && d <= daysIn(y, m) && hh < 24 && mm < 60 && ss < 60
}

// isoValue recognises a date, a date with a time, or a time, in the form the
// converter writes.
func isoValue(s string) bool {
	if m := isoDate.FindStringSubmatch(s); m != nil {
		return validDate(atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5]), atoi(m[6]))
	}
	if m := isoTime.FindStringSubmatch(s); m != nil {
		return atoi(m[1]) < 24 && atoi(m[2]) < 60 && atoi(m[3]) < 60
	}
	return false
}

// excelBase is the serial number of 1970-01-01 in the 1900 date system.
const excelBase = 25569

// SerialToISO turns a serial date of Excel into ISO 8601.
func SerialToISO(serial float64, date1904 bool) (string, bool) {
	if serial < 0 || serial >= 2958466 || math.IsNaN(serial) {
		return "", false
	}
	day := math.Floor(serial)
	secs := int(math.Floor((serial-day)*86400 + 0.5))
	n := int(day)
	if secs >= 86400 {
		n++
		secs -= 86400
	}
	clock := fmt.Sprintf("%02d:%02d:%02d", secs/3600, secs%3600/60, secs%60)
	var y, m, d int
	switch {
	case date1904:
		y, m, d = civilFromDays(n + daysFromCivil(1904, 1, 1))
	case n == 0:
		return clock, true
	case n == 60:
		// Excel counts a 29 February 1900 that never existed.
		y, m, d = 1900, 2, 29
	case n < 60:
		y, m, d = civilFromDays(n + daysFromCivil(1899, 12, 31))
	default:
		y, m, d = civilFromDays(n + daysFromCivil(1899, 12, 30))
	}
	date := fmt.Sprintf("%04d-%02d-%02d", y, m, d)
	if secs == 0 {
		return date, true
	}
	return date + "T" + clock, true
}

// isoToSerial turns ISO 8601 into a serial date of the 1900 system. The style
// is 1 for a date, 2 for a date with a time and 3 for a time. Dates before
// March 1900 have no serial number that means the same in every program.
func isoToSerial(s string) (text string, style int, ok bool) {
	if m := isoTime.FindStringSubmatch(s); m != nil {
		secs := atoi(m[1])*3600 + atoi(m[2])*60 + atoi(m[3])
		return trimFloat(float64(secs) / 86400), 3, true
	}
	m := isoDate.FindStringSubmatch(s)
	if m == nil {
		return "", 0, false
	}
	days := daysFromCivil(atoi(m[1]), atoi(m[2]), atoi(m[3])) + excelBase
	if days < 61 || days > 2958465 {
		return "", 0, false
	}
	if m[4] == "" {
		return strconv.Itoa(days), 1, true
	}
	secs := atoi(m[4])*3600 + atoi(m[5])*60 + atoi(m[6])
	return trimFloat(float64(days) + float64(secs)/86400), 2, true
}

// trimFloat writes a number with at most ten decimals and no trailing zeros.
func trimFloat(f float64) string {
	s := strconv.FormatFloat(f, 'f', 10, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// colName is the letters of a column: 0 is A, 26 is AA.
func colName(i int) string {
	var b []byte
	for i++; i > 0; i = (i - 1) / 26 {
		b = append([]byte{byte('A' + (i-1)%26)}, b...)
	}
	return string(b)
}

// cellRef reads A1, AA12 and $B$3. It returns false for anything else.
func cellRef(ref string) (row, col int, ok bool) {
	i := 0
	for i < len(ref) && (ref[i] == '$' || ref[i] >= 'A' && ref[i] <= 'Z' || ref[i] >= 'a' && ref[i] <= 'z') {
		i++
	}
	letters := strings.ToUpper(strings.ReplaceAll(ref[:i], "$", ""))
	digits := strings.ReplaceAll(ref[i:], "$", "")
	if letters == "" || len(letters) > 3 || digits == "" || len(digits) > 8 {
		return 0, 0, false
	}
	for _, c := range letters {
		col = col*26 + int(c-'A') + 1
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, 0, false
		}
		row = row*10 + int(c-'0')
	}
	if row < 1 {
		return 0, 0, false
	}
	return row - 1, col - 1, true
}

// --- Reading by content ----------------------------------------------------

// Read opens a file of any of the formats. The name only helps to tell the
// text formats apart.
func Read(data []byte, name string) (*Workbook, error) {
	if len(data) == 0 {
		return nil, ErrEmpty
	}
	if len(data) > MaxInput {
		return nil, fmt.Errorf("the file is %s; the limit is %s", ooxml.Mib(int64(len(data))), ooxml.Mib(MaxInput))
	}
	lower := strings.ToLower(name)
	isZip := len(data) >= 4 && string(data[:2]) == "PK"
	isOLE := len(data) >= 8 && string(data[:4]) == "\xD0\xCF\x11\xE0"
	if isZip || isOLE {
		return readPackage(data)
	}
	if strings.HasSuffix(lower, ".xlsx") || strings.HasSuffix(lower, ".ods") {
		return nil, ooxml.ErrNotZip
	}
	if !utf8.Valid(data) {
		return nil, ErrNoText
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	trimmed := strings.TrimLeft(text, " \t\r\n")
	if strings.HasSuffix(lower, ".json") || (!strings.HasSuffix(lower, ".csv") && !strings.HasSuffix(lower, ".tsv") && (strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{"))) {
		return ParseJSON(text)
	}
	delimiter := rune(0)
	if strings.HasSuffix(lower, ".tsv") {
		delimiter = '\t'
	}
	return ParseCSV(text, delimiter, true)
}

func readPackage(data []byte) (*Workbook, error) {
	pkg, err := ooxml.Open(data, Limits)
	if err != nil {
		return nil, err
	}
	switch {
	case pkg.Has("xl/workbook.xml"):
		return readXLSX(pkg)
	case pkg.Has("content.xml"):
		return readODS(pkg)
	}
	return nil, ErrNotBook
}

// ReadXLSX reads an Excel workbook.
func ReadXLSX(data []byte) (*Workbook, error) {
	pkg, err := ooxml.Open(data, Limits)
	if err != nil {
		return nil, err
	}
	return readXLSX(pkg)
}

// ReadODS reads an OpenDocument spreadsheet.
func ReadODS(data []byte) (*Workbook, error) {
	pkg, err := ooxml.Open(data, Limits)
	if err != nil {
		return nil, err
	}
	return readODS(pkg)
}

// --- Reading text ----------------------------------------------------------

// infer gives a field the type it looks like.
func infer(field string) Cell {
	s := strings.Trim(field, " \t")
	switch {
	case s == "":
		return Cell{}
	case strings.EqualFold(s, "true"):
		return Cell{Bool, "true"}
	case strings.EqualFold(s, "false"):
		return Cell{Bool, "false"}
	case isPlainNumber(s):
		return Cell{Number, s}
	case s == field && isoValue(s) && !isoTime.MatchString(s):
		return Cell{Date, s}
	}
	return Cell{Text, field}
}

// ParseCSV reads delimited text into one sheet. A zero delimiter is detected.
// With inferTypes, fields that look like numbers, booleans and ISO dates
// become those; a value such as 007 stays text.
func ParseCSV(text string, delimiter rune, inferTypes bool) (*Workbook, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	if strings.TrimSpace(text) == "" {
		return nil, ErrEmpty
	}
	if delimiter == 0 {
		delimiter = csvjson.DetectDelimiter(text)
	}
	records, err := csvjson.Parse(text, delimiter)
	if err != nil {
		return nil, err
	}
	sheet := Sheet{Name: "Sheet1"}
	cells := 0
	for _, record := range records {
		row := make([]Cell, len(record))
		for i, field := range record {
			switch {
			case field == "":
			case inferTypes:
				row[i] = infer(field)
			default:
				row[i] = Cell{Text, field}
			}
			if row[i].Kind != Empty {
				if cells++; cells > MaxCells {
					return nil, tooMany("cells", MaxCells)
				}
			}
		}
		if len(sheet.Rows) >= MaxRows {
			return nil, fmt.Errorf("the table has more than %d rows, the limit of a sheet", MaxRows)
		}
		sheet.Rows = append(sheet.Rows, row)
	}
	g := grid{rows: sheet.Rows}
	rows, err := g.finish()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrEmpty
	}
	sheet.Rows = rows
	return &Workbook{Sheets: []Sheet{sheet}}, nil
}

// jsonCell turns a JSON value into a cell.
func jsonCell(v *jsontree.Value) Cell {
	switch v.Kind {
	case jsontree.Null:
		return Cell{}
	case jsontree.Bool:
		return Cell{Bool, v.Raw}
	case jsontree.Number:
		return Cell{Number, v.Raw}
	case jsontree.String:
		if v.Str == "" {
			return Cell{Text, ""}
		}
		return Cell{Text, v.Str}
	}
	return Cell{Text, jsontree.Write(v, "")}
}

// jsonSheet reads an array of objects or an array of arrays.
func jsonSheet(name string, v *jsontree.Value, cells *int) (Sheet, error) {
	sheet := Sheet{Name: name}
	if v.Kind != jsontree.Array {
		return sheet, errors.New("JSON must be an array of objects, an array of arrays, or an object of those")
	}
	count := func(c Cell) error {
		if c.Kind != Empty {
			if *cells++; *cells > MaxCells {
				return tooMany("cells", MaxCells)
			}
		}
		return nil
	}
	if len(v.Items) > MaxRows {
		return sheet, fmt.Errorf("the table has more than %d rows, the limit of a sheet", MaxRows)
	}
	objects, arrays := 0, 0
	for _, item := range v.Items {
		switch item.Kind {
		case jsontree.Object:
			objects++
		case jsontree.Array:
			arrays++
		}
	}
	switch {
	case objects == len(v.Items) && objects > 0:
		var keys []string
		index := map[string]int{}
		for _, item := range v.Items {
			for _, m := range item.Members {
				if _, ok := index[m.Key]; !ok {
					index[m.Key] = len(keys)
					keys = append(keys, m.Key)
					if len(keys) > MaxCols {
						return sheet, fmt.Errorf("the objects have more than %d different keys, the column limit of a sheet", MaxCols)
					}
				}
			}
		}
		header := make([]Cell, len(keys))
		for i, k := range keys {
			header[i] = Cell{Text, k}
			if k == "" {
				header[i] = Cell{}
			}
		}
		sheet.Rows = append(sheet.Rows, header)
		for _, item := range v.Items {
			row := make([]Cell, len(keys))
			for _, m := range item.Members {
				row[index[m.Key]] = jsonCell(m.Value)
				if err := count(row[index[m.Key]]); err != nil {
					return sheet, err
				}
			}
			sheet.Rows = append(sheet.Rows, row)
		}
	case arrays == len(v.Items) && arrays > 0:
		for _, item := range v.Items {
			if len(item.Items) > MaxCols {
				return sheet, fmt.Errorf("a row has more than %d values, the column limit of a sheet", MaxCols)
			}
			row := make([]Cell, len(item.Items))
			for i, x := range item.Items {
				row[i] = jsonCell(x)
				if err := count(row[i]); err != nil {
					return sheet, err
				}
			}
			sheet.Rows = append(sheet.Rows, row)
		}
	case len(v.Items) == 0:
	default:
		return sheet, errors.New("the JSON array mixes objects, arrays and plain values; use only objects or only arrays")
	}
	g := grid{rows: sheet.Rows}
	rows, err := g.finish()
	sheet.Rows = rows
	return sheet, err
}

// ParseJSON reads an array of objects, an array of arrays, or an object
// whose values are such arrays, one sheet each.
func ParseJSON(text string) (*Workbook, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	if strings.TrimSpace(text) == "" {
		return nil, ErrEmpty
	}
	v, err := jsontree.Parse(text, jsontree.Options{})
	if err != nil {
		return nil, fmt.Errorf("the JSON is not valid: %w", err)
	}
	wb := &Workbook{}
	cells := 0
	switch v.Kind {
	case jsontree.Array:
		sheet, err := jsonSheet("Sheet1", v, &cells)
		if err != nil {
			return nil, err
		}
		wb.Sheets = append(wb.Sheets, sheet)
	case jsontree.Object:
		if len(v.Members) > MaxSheets {
			return nil, fmt.Errorf("the object has more than %d keys, the sheet limit", MaxSheets)
		}
		for _, m := range v.Members {
			sheet, err := jsonSheet(m.Key, m.Value, &cells)
			if err != nil {
				return nil, fmt.Errorf("%q: %w", m.Key, err)
			}
			wb.Sheets = append(wb.Sheets, sheet)
		}
	default:
		return nil, errors.New("JSON must be an array of objects, an array of arrays, or an object of those")
	}
	wb.normalizeNames()
	if wb.Empty() {
		return nil, ErrEmpty
	}
	return wb, nil
}

// Empty reports whether no sheet has a cell.
func (w *Workbook) Empty() bool {
	for i := range w.Sheets {
		if len(w.Sheets[i].Rows) > 0 {
			return false
		}
	}
	return true
}

// normalizeNames gives every sheet a name Excel accepts, and a different one.
func (w *Workbook) normalizeNames() {
	seen := map[string]bool{}
	for i := range w.Sheets {
		name := sheetName(w.Sheets[i].Name)
		if name == "" {
			name = "Sheet" + strconv.Itoa(i+1)
		}
		for n := 2; seen[strings.ToLower(name)]; n++ {
			suffix := " (" + strconv.Itoa(n) + ")"
			name = truncate(sheetName(w.Sheets[i].Name), 31-len(suffix)) + suffix
		}
		seen[strings.ToLower(name)] = true
		w.Sheets[i].Name = name
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// sheetName removes what Excel forbids in the name of a sheet.
func sheetName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) || r < 0x20 {
			return '_'
		}
		return r
	}, s)
	s = strings.Trim(truncate(s, 31), "'")
	return strings.TrimSpace(s)
}
