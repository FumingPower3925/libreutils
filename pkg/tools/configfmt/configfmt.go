// Package configfmt converts configuration and data documents between JSON,
// JSON with comments (JSONC), JSON Lines, YAML, TOML and TOON.
//
// It is the reference implementation of the Config Format Converter tool. The
// browser runs an equivalent JavaScript implementation, and a test feeds both
// the same generated documents and compares every byte of the output and every
// error message.
//
// Every format is read into the tree of package jsontree and written from it,
// so what travels between formats is what they share: objects with ordered
// keys, arrays, strings, numbers (with the digits they were written with),
// booleans, null and, from TOML, dates. Comments, anchors and the style a
// document was written in do not travel.
//
// YAML is read as the part of YAML 1.2 that configuration files use: block
// and flow collections, plain, quoted and block scalars, comments and a single
// document. Anchors, aliases, tags, complex keys and several documents are
// refused with an error that says where they are. TOML is read as TOML 1.0.
// TOON is read as its version 3 format: indentation, inline and tabular
// arrays, and list items.
//
// The package is pure Go on top of the standard library.
package configfmt

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// The formats. The identifiers are shared with the web interface.
const (
	FormatAuto  = "auto"
	FormatJSON  = "json"
	FormatJSONC = "jsonc"
	FormatJSONL = "jsonl"
	FormatYAML  = "yaml"
	FormatTOML  = "toml"
	FormatTOON  = "toon"
)

// Info describes a format.
type Info struct {
	ID        string
	Label     string
	Extension string
	MIME      string
}

// Formats lists the formats the converter reads and writes, in the order the
// interface offers them.
func Formats() []Info {
	return []Info{
		{FormatJSON, "JSON", "json", "application/json"},
		{FormatJSONC, "JSONC (JSON with comments)", "jsonc", "application/json"},
		{FormatJSONL, "JSON Lines", "jsonl", "application/x-ndjson"},
		{FormatYAML, "YAML", "yaml", "application/yaml"},
		{FormatTOML, "TOML", "toml", "application/toml"},
		{FormatTOON, "TOON", "toon", "text/plain"},
	}
}

// Options are the settings of a conversion.
type Options struct {
	// Pretty writes JSON indented and YAML and TOML in block style. Without
	// it JSON is compact, YAML is written as flow collections on one line and
	// TOML uses inline tables. It changes nothing for JSON Lines and TOON.
	Pretty bool
}

// Error is a problem with the input, with its place when it has one. Line and
// Column count from 1, and Column counts characters (code points); both are 0
// for a problem that is not in one place.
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

// failure is what the parsers stop with: a message and the byte position it
// is about. The entry points turn it into an Error.
type failure struct {
	pos int
	msg string
}

func fail(pos int, format string, args ...any) {
	panic(failure{pos, fmt.Sprintf(format, args...)})
}

// unwritable is a value the output format cannot hold.
type unwritable struct{ msg string }

func cannot(format string, args ...any) {
	panic(unwritable{fmt.Sprintf(format, args...)})
}

// MaxDepth is how deeply documents may be nested.
const MaxDepth = jsontree.MaxDepth

// normalize removes a byte order mark and turns every line break into LF.
func normalize(text string) string {
	text = strings.TrimPrefix(text, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

// isBlank says that there is nothing but white space.
func isBlank(s string) bool {
	for i := range len(s) {
		if c := s[i]; c != ' ' && c != '\t' && c != '\n' {
			return false
		}
	}
	return true
}

// at returns the character that starts at the byte, as a string.
func at(s string, i int) string {
	_, size := utf8.DecodeRuneInString(s[i:])
	return s[i : i+size]
}

// show names the character at a position for a message: itself in quotes, or
// its code point when it cannot be seen.
func show(s string, pos int) string {
	if pos >= len(s) {
		return "end of input"
	}
	c, _ := utf8.DecodeRuneInString(s[pos:])
	invisible := c < 0x20 || c >= 0x7f && c <= 0xa0 || c == 0xad || c >= 0x2000 && c <= 0x200f ||
		c >= 0x2028 && c <= 0x202f || c >= 0x205f && c <= 0x206f || c == 0x3000 || c == 0xfeff || c >= 0xfff0 && c <= 0xffff
	if invisible {
		return fmt.Sprintf("character U+%04X", c)
	}
	if c == '"' {
		return `'"'`
	}
	return `"` + string(c) + `"`
}

// locateError is jsontree.Locate, as an Error.
func locateError(text string, pos int, msg string) *Error {
	line, column := jsontree.Locate(text, pos)
	return &Error{Message: msg, Line: line, Column: column}
}

// capture runs a parser and turns what it stops with into an Error.
func capture(text string, parse func() *jsontree.Value) (v *jsontree.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			v, err = nil, locateError(text, f.pos, f.msg)
		}
	}()
	return parse(), nil
}

// emptyError is the answer to input that holds nothing.
func emptyError() error {
	return &Error{Message: "Nothing to convert: the input is empty"}
}

// Parse reads a document of the format, which must be one of the formats and
// not "auto".
func Parse(text, format string) (*jsontree.Value, error) {
	if !utf8.ValidString(text) {
		return nil, &Error{Message: "The input is not valid Unicode text"}
	}
	text = normalize(text)
	if isBlank(text) {
		return nil, emptyError()
	}
	switch format {
	case FormatJSON, FormatJSONC:
		return parseJSON(text, format == FormatJSONC)
	case FormatJSONL:
		return parseJSONL(text)
	case FormatYAML:
		return capture(text, func() *jsontree.Value { return parseYAML(text) })
	case FormatTOML:
		return capture(text, func() *jsontree.Value { return parseTOML(text) })
	case FormatTOON:
		return capture(text, func() *jsontree.Value { return parseTOON(text) })
	}
	return nil, &Error{Message: "The format " + jsontree.Quote(format) + " is not known"}
}

func parseJSON(text string, relaxed bool) (*jsontree.Value, error) {
	v, err := jsontree.Parse(text, jsontree.Options{Comments: relaxed, TrailingCommas: relaxed})
	if err != nil {
		return nil, fromSyntax(err, 0)
	}
	return v, nil
}

// fromSyntax turns an error of package jsontree into an Error, moving it down
// by the lines that come before the text it read.
func fromSyntax(err error, lines int) error {
	if se, ok := err.(*jsontree.SyntaxError); ok { //nolint:errorlint // the parser returns it as it is
		return &Error{Message: se.Message, Line: se.Line + lines, Column: se.Column}
	}
	return err
}

// parseJSONL reads one JSON value from each line that is not blank.
func parseJSONL(text string) (*jsontree.Value, error) {
	list := jsontree.NewArray()
	for i, line := range strings.Split(text, "\n") {
		if isBlank(line) {
			continue
		}
		v, err := jsontree.Parse(line, jsontree.Options{})
		if err != nil {
			return nil, fromSyntax(err, i)
		}
		list.Items = append(list.Items, v)
	}
	return list, nil
}

// Write writes the tree in the format, which must be one of the formats and
// not "auto". The output ends with a line break, unless it is empty.
func Write(v *jsontree.Value, format string, pretty bool) (out string, err error) {
	defer func() {
		if r := recover(); r != nil {
			u, ok := r.(unwritable)
			if !ok {
				panic(r)
			}
			out, err = "", &Error{Message: u.msg}
		}
	}()
	switch format {
	case FormatJSON, FormatJSONC:
		indent := ""
		if pretty {
			indent = "  "
		}
		return jsontree.Write(v, indent) + "\n", nil
	case FormatJSONL:
		return writeJSONL(v), nil
	case FormatYAML:
		return writeYAML(v, pretty), nil
	case FormatTOML:
		return writeTOML(v, pretty), nil
	case FormatTOON:
		return writeTOON(v), nil
	}
	return "", &Error{Message: "The format " + jsontree.Quote(format) + " is not known"}
}

// writeJSONL writes each item of an array as a line; any other value is one
// line.
func writeJSONL(v *jsontree.Value) string {
	if v.Kind != jsontree.Array {
		return jsontree.Write(v, "") + "\n"
	}
	var b strings.Builder
	for _, item := range v.Items {
		b.WriteString(jsontree.Write(item, ""))
		b.WriteByte('\n')
	}
	return b.String()
}

func knownFormat(id string) bool {
	for _, f := range Formats() {
		if f.ID == id {
			return true
		}
	}
	return false
}

// Result is the outcome of a conversion. From is the format the input was
// read as, which is the detected one when the conversion asked for "auto".
type Result struct {
	Output string
	From   string
}

// Convert reads the text as the format from (or detects it, with "auto") and
// writes it in the format to.
func Convert(text, from, to string, o Options) (Result, error) {
	res := Result{From: from}
	if from != FormatAuto && !knownFormat(from) {
		return res, &Error{Message: "The format " + jsontree.Quote(from) + " is not known"}
	}
	if !knownFormat(to) {
		return res, &Error{Message: "The format " + jsontree.Quote(to) + " is not known"}
	}
	if from == FormatAuto {
		if !utf8.ValidString(text) {
			return res, &Error{Message: "The input is not valid Unicode text"}
		}
		if isBlank(normalize(text)) {
			return res, emptyError()
		}
		res.From = Detect(text)
	}
	v, err := Parse(text, res.From)
	if err != nil {
		return res, err
	}
	out, err := Write(v, to, o.Pretty)
	if err != nil {
		var e *Error
		if asError(err, &e) && e.Line == 0 {
			line, column := jsontree.Locate(normalize(text), rootStart(normalize(text), res.From))
			e.Line, e.Column = line, column
		}
		return res, err
	}
	res.Output = out
	return res, nil
}

func asError(err error, target **Error) bool {
	e, ok := err.(*Error) //nolint:errorlint // Write returns it as it is
	if ok {
		*target = e
	}
	return ok
}

// rootStart is the position at which the top value of a document starts: the
// first thing that is not white space, a comment or a YAML document marker.
func rootStart(text, format string) int {
	pos := 0
	for pos < len(text) {
		rest := text[pos:]
		switch {
		case rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\n':
			pos++
		case format == FormatJSONC && strings.HasPrefix(rest, "//"),
			(format == FormatYAML || format == FormatTOML) && rest[0] == '#':
			pos += lineLength(rest)
		case format == FormatJSONC && strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				return pos
			}
			pos += end + 4
		case format == FormatYAML && strings.HasPrefix(rest, "---") && (len(rest) == 3 || rest[3] == ' ' || rest[3] == '\n'):
			pos += 3
		default:
			return pos
		}
	}
	return len(text)
}

// lineLength is the length of the first line of s, without its line break.
func lineLength(s string) int {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return i
	}
	return len(s)
}

// hasPrefixAt says that the text has the prefix at the position.
func hasPrefixAt(s string, pos int, prefix string) bool {
	return strings.HasPrefix(s[pos:], prefix)
}
