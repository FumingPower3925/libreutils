// Package csvjson converts between CSV (RFC 4180, with comma, semicolon, tab
// and pipe as delimiters) and JSON.
//
// It is the reference implementation of the CSV and JSON Converter tool. The
// browser runs an equivalent JavaScript implementation, and a test feeds both
// the same generated tables and documents and compares every byte of the
// output and every error message.
//
// Reading CSV follows RFC 4180: fields in double quotes may hold delimiters
// and line breaks, and a doubled quote stands for one quote. Lines may end in
// LF, CRLF or CR, a line break at the very end is not a row, and a row that
// is nothing at all is skipped. Going from JSON to CSV, nested objects and
// arrays are flattened into columns named by the path to the value, joined
// by dots: user.name, tags.0.
//
// The package is pure Go on top of the standard library.
package csvjson

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// Delimiter is a way of separating the fields of a row. The identifiers are
// shared with the web interface.
type Delimiter struct {
	ID    string
	Label string
	Char  rune
}

// Delimiters lists the delimiters the converter reads and writes, comma
// first. The web interface adds "auto" in front of them.
func Delimiters() []Delimiter {
	return []Delimiter{
		{"comma", "Comma ( , )", ','},
		{"semicolon", "Semicolon ( ; )", ';'},
		{"tab", "Tab (TSV)", '\t'},
		{"pipe", "Pipe ( | )", '|'},
	}
}

// Options are the settings of a conversion.
type Options struct {
	// Delimiter is the field separator, or 0 to detect it when reading and
	// to use a comma when writing.
	Delimiter rune
	// Header says that the first row of the CSV holds the names of the
	// columns. When writing, it says that the names are written as a row.
	Header bool
	// Infer turns fields that look like numbers, booleans and null into JSON
	// values of those types. Without it every field is a string.
	Infer bool
	// Pretty indents the JSON, with two spaces; otherwise it is compact.
	Pretty bool
}

// MaxColumns bounds how wide a table may be.
const MaxColumns = 5000

// Error is a problem in the CSV text, with its place.
type Error struct {
	Message string
	Line    int
	Column  int
}

func (e *Error) Error() string {
	if e.Line == 0 {
		return e.Message
	}
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
}

// problem is an error about the input as a whole, not about a place in it.
func problem(format string, args ...any) error {
	return &Error{Message: fmt.Sprintf(format, args...)}
}

func isDelimiter(r rune) bool {
	for _, d := range Delimiters() {
		if d.Char == r {
			return true
		}
	}
	return false
}

// DetectDelimiter guesses the delimiter of CSV text: the candidate that splits
// the first rows into the same number of fields, most of all.
func DetectDelimiter(text string) rune {
	text = strings.TrimPrefix(text, "\ufeff")
	candidates := Delimiters()
	counts := make([][]int, len(candidates))
	current := make([]int, len(candidates))
	inQuote, lines, seen := false, 0, false
	flush := func() {
		if seen {
			for i := range candidates {
				counts[i] = append(counts[i], current[i])
			}
			lines++
		}
		for i := range current {
			current[i] = 0
		}
		seen = false
	}
	for i := 0; i < len(text) && i < 8192 && lines < 20; i++ {
		c := text[i]
		switch {
		case c == '"':
			inQuote = !inQuote
			seen = true
		case inQuote:
			seen = true
		case c == '\n' || c == '\r':
			if c == '\r' && i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			flush()
		default:
			seen = true
			for j, d := range candidates {
				if rune(c) == d.Char {
					current[j]++
				}
			}
		}
	}
	flush()
	best, bestScore := candidates[0].Char, 0
	for i, d := range candidates {
		// The commonest non-zero count, the larger one on a tie.
		tally := map[int]int{}
		mode, modeLines := 0, 0
		for _, n := range counts[i] {
			if n == 0 {
				continue
			}
			tally[n]++
			if tally[n] > modeLines || tally[n] == modeLines && n > mode {
				mode, modeLines = n, tally[n]
			}
		}
		if score := modeLines*1000 + mode; score > bestScore {
			best, bestScore = d.Char, score
		}
	}
	return best
}

// Parse reads CSV text into rows of fields. A row that is nothing at all is
// skipped.
func Parse(text string, delimiter rune) ([][]string, error) {
	if !utf8.ValidString(text) {
		return nil, jsontree.ErrInvalidText
	}
	text = strings.TrimPrefix(text, "\ufeff")
	fail := func(pos int, format string, args ...any) error {
		line, column := jsontree.Locate(text, pos)
		return &Error{fmt.Sprintf(format, args...), line, column}
	}
	var rows [][]string
	pos := 0
	for pos < len(text) {
		var row []string
		blank := true
		for {
			if pos < len(text) && text[pos] == '"' {
				blank = false
				start := pos
				pos++
				var b strings.Builder
				for {
					end := strings.IndexByte(text[pos:], '"')
					if end < 0 {
						return nil, fail(start, "Unclosed quote: this field opens with a double quote that is never closed")
					}
					b.WriteString(text[pos : pos+end])
					pos += end + 1
					if pos < len(text) && text[pos] == '"' {
						b.WriteByte('"')
						pos++
						continue
					}
					break
				}
				if pos < len(text) && rune(text[pos]) != delimiter && text[pos] != '\n' && text[pos] != '\r' {
					r, _ := utf8.DecodeRuneInString(text[pos:])
					return nil, fail(pos, "Unexpected %s after the closing quote, expected %s or the end of the row", describe(r), showDelimiter(delimiter))
				}
				row = append(row, b.String())
			} else {
				start := pos
				for pos < len(text) && rune(text[pos]) != delimiter && text[pos] != '\n' && text[pos] != '\r' {
					pos++
				}
				if pos > start {
					blank = false
				}
				row = append(row, text[start:pos])
			}
			if len(row) > MaxColumns {
				return nil, fail(pos, "A row has more than %d fields", MaxColumns)
			}
			if pos >= len(text) {
				break
			}
			if rune(text[pos]) == delimiter {
				blank = false
				pos++
				continue
			}
			if text[pos] == '\r' && pos+1 < len(text) && text[pos+1] == '\n' {
				pos++
			}
			pos++
			break
		}
		if !blank {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// showDelimiter names a delimiter for a message.
func showDelimiter(r rune) string {
	if r == '\t' {
		return "a tab"
	}
	return `"` + string(r) + `"`
}

// describe names a character for a message.
func describe(r rune) string {
	if r < 0x20 || r == 0x7f {
		return fmt.Sprintf("character U+%04X", r)
	}
	return `"` + string(r) + `"`
}

// Table is CSV text that has been read.
type Table struct {
	// Delimiter is the one used, whether it was given or detected.
	Delimiter rune
	// Headers are the column names, made unique; nil when the first row is
	// data.
	Headers []string
	// Rows are the fields of each data row as they were written.
	Rows [][]string
}

// Columns returns how many columns the table has.
func (t *Table) Columns() int {
	n := len(t.Headers)
	for _, row := range t.Rows {
		n = max(n, len(row))
	}
	return n
}

// names makes the column names: a name missing is "column N", and a name
// already taken gets _2, _3 and so on.
func names(header []string, columns int) []string {
	out := make([]string, columns)
	taken := map[string]bool{}
	for i := range out {
		name := ""
		if i < len(header) {
			name = header[i]
		}
		if name == "" {
			name = fmt.Sprintf("column %d", i+1)
		}
		unique := name
		for n := 2; taken[unique]; n++ {
			unique = fmt.Sprintf("%s_%d", name, n)
		}
		taken[unique] = true
		out[i] = unique
	}
	return out
}

// ReadTable reads CSV text as a table.
func ReadTable(text string, o Options) (*Table, error) {
	delimiter := o.Delimiter
	if delimiter == 0 {
		delimiter = DetectDelimiter(text)
	}
	if !isDelimiter(delimiter) {
		return nil, fmt.Errorf("csvjson: %q is not a delimiter this tool reads", delimiter)
	}
	rows, err := Parse(text, delimiter)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, problem("There is no data: the CSV has no rows")
	}
	t := &Table{Delimiter: delimiter, Rows: rows}
	if o.Header {
		t.Headers = rows[0]
		t.Rows = rows[1:]
		t.Headers = names(t.Headers, t.Columns())
	}
	return t, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// asciiLower lowers ASCII letters only.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// isNumber reports whether s is a JSON number of at most 15 digits, which
// every JSON reader holds exactly.
func isNumber(s string) bool {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	digits := 0
	switch {
	case i < len(s) && s[i] == '0':
		i++
		digits++
	case i < len(s) && isDigit(s[i]):
		for i < len(s) && isDigit(s[i]) {
			i++
			digits++
		}
	default:
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		if i >= len(s) || !isDigit(s[i]) {
			return false
		}
		for i < len(s) && isDigit(s[i]) {
			i++
			digits++
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if i >= len(s) || !isDigit(s[i]) {
			return false
		}
		for i < len(s) && isDigit(s[i]) {
			i++
		}
	}
	return i == len(s) && digits <= 15
}

// Infer gives a field the JSON type it looks like: empty and null are null,
// true and false are booleans, and a plain number is a number. Everything
// else stays text.
func Infer(field string) *jsontree.Value {
	s := strings.Trim(field, " \t")
	switch lower := asciiLower(s); {
	case s == "" || lower == "null":
		return jsontree.NewNull()
	case lower == "true":
		return jsontree.NewBool(true)
	case lower == "false":
		return jsontree.NewBool(false)
	case isNumber(s):
		return jsontree.NewNumber(s)
	}
	return jsontree.NewString(field)
}

// JSON writes the table as a JSON array: of objects when it has column names,
// of arrays when it has not.
func (t *Table) JSON(o Options) string {
	cell := func(row []string, i int) *jsontree.Value {
		field := ""
		if i < len(row) {
			field = row[i]
		}
		if o.Infer {
			return Infer(field)
		}
		return jsontree.NewString(field)
	}
	root := jsontree.NewArray()
	for _, row := range t.Rows {
		if t.Headers == nil {
			item := jsontree.NewArray()
			for i := range row {
				item.Items = append(item.Items, cell(row, i))
			}
			root.Items = append(root.Items, item)
			continue
		}
		item := jsontree.NewObject()
		for i, name := range t.Headers {
			item.Set(name, cell(row, i))
		}
		root.Items = append(root.Items, item)
	}
	indent := ""
	if o.Pretty {
		indent = "  "
	}
	return jsontree.Write(root, indent)
}

// ToJSON converts CSV text to JSON text, and returns the table it read.
func ToJSON(text string, o Options) (string, *Table, error) {
	t, err := ReadTable(text, o)
	if err != nil {
		return "", nil, err
	}
	out := t.JSON(o)
	return out, t, nil
}

// flatten adds the scalars of v to the row, under the path that leads to
// them.
func flatten(path string, v *jsontree.Value, add func(key, cell string)) {
	join := func(key string) string {
		if path == "" {
			return key
		}
		return path + "." + key
	}
	switch v.Kind {
	case jsontree.Object:
		if len(v.Members) == 0 && path != "" {
			add(path, "{}")
		}
		for _, m := range v.Members {
			flatten(join(m.Key), m.Value, add)
		}
	case jsontree.Array:
		if len(v.Items) == 0 {
			add(path, "[]")
		}
		for i, item := range v.Items {
			flatten(join(fmt.Sprint(i)), item, add)
		}
	case jsontree.Null:
		add(path, "")
	case jsontree.String:
		add(path, v.Str)
	default:
		add(path, v.Raw)
	}
}

// quoteField writes a field, in double quotes when it needs them.
func quoteField(s string, delimiter rune) string {
	if s == "" {
		return s
	}
	if strings.ContainsAny(s, "\"\r\n"+string(delimiter)) || s[0] == ' ' || s[0] == '\t' || s[len(s)-1] == ' ' || s[len(s)-1] == '\t' {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// describeKind names the kind of a JSON value for a message.
func describeKind(v *jsontree.Value) string {
	switch v.Kind {
	case jsontree.Object:
		return "an object"
	case jsontree.Array:
		return "an array"
	case jsontree.String:
		return "a string"
	case jsontree.Number:
		return "a number"
	case jsontree.Bool:
		return "a boolean"
	}
	return "null"
}

// FromJSON converts JSON text, an array, to CSV text. Objects become rows whose
// columns are the keys of all of them, in the order they first appear, with
// nested values flattened into dotted names. Arrays become rows of their own,
// and plain values rows of one field, named "value".
func FromJSON(text string, o Options) (string, error) {
	delimiter := o.Delimiter
	if delimiter == 0 {
		delimiter = ','
	}
	if !isDelimiter(delimiter) {
		return "", fmt.Errorf("csvjson: %q is not a delimiter this tool writes", delimiter)
	}
	root, err := jsontree.Parse(text, jsontree.Options{})
	if err != nil {
		return "", err
	}
	if root.Kind != jsontree.Array {
		return "", problem("JSON to CSV needs an array at the top, one item for each row, but the input is %s", describeKind(root))
	}
	if len(root.Items) == 0 {
		return "", problem("There is nothing to convert: the array is empty")
	}
	kind := func(v *jsontree.Value) string {
		switch v.Kind {
		case jsontree.Object:
			return "object"
		case jsontree.Array:
			return "array"
		}
		return "value"
	}
	first := kind(root.Items[0])
	for i, item := range root.Items {
		if kind(item) != first {
			return "", problem("Every item must be an object, or every item an array, or every item a plain value, but item %d is %s and item 1 is %s",
				i+1, describeKind(item), describeKind(root.Items[0]))
		}
	}

	var header []string
	column := map[string]int{}
	rows := make([]map[int]string, 0, len(root.Items))
	width := 0
	for _, item := range root.Items {
		cells := map[int]string{}
		add := func(key, cell string) {
			i, ok := column[key]
			if !ok {
				i = len(header)
				column[key] = i
				header = append(header, key)
			}
			cells[i] = cell
		}
		switch first {
		case "object":
			flatten("", item, add)
		case "array":
			for i, child := range item.Items {
				flatten(fmt.Sprint(i), child, add)
			}
		default:
			flatten("value", item, add)
		}
		rows = append(rows, cells)
		width = len(header)
		if width > MaxColumns {
			return "", problem("The table would have more than %d columns", MaxColumns)
		}
	}

	var b strings.Builder
	sep := string(delimiter)
	if first != "array" && o.Header {
		for i, name := range header {
			if i > 0 {
				b.WriteString(sep)
			}
			b.WriteString(quoteField(name, delimiter))
		}
		b.WriteByte('\n')
	}
	for _, cells := range rows {
		for i := range width {
			if i > 0 {
				b.WriteString(sep)
			}
			b.WriteString(quoteField(cells[i], delimiter))
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
