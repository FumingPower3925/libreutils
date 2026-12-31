// Package jsonfmt formats, minifies, validates and queries JSON text.
//
// It is the reference implementation of the JSON Formatter tool. The browser
// runs an equivalent JavaScript implementation; testdata/vectors.json holds
// the cases both must agree on, and a test feeds both the same generated
// documents, paths and malformed inputs.
//
// The engine keeps the text of the document as it was written: numbers and
// strings are copied, never converted, so a 20-digit number or an escape such
// as \u00e9 comes out exactly as it went in, and the order of keys (and any
// repeated key) is preserved unless the keys are asked to be sorted. Parsing
// is strict RFC 8259: no comments, no trailing commas, no single quotes.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package jsonfmt

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// MaxDepth is how deeply arrays and objects may be nested.
const MaxDepth = 1000

// contextWidth is how many characters of the offending line an error shows.
const contextWidth = 100

var (
	// ErrInvalidText is returned when the input is not valid Unicode text.
	ErrInvalidText = errors.New("jsonfmt: the input is not valid Unicode text")
	// ErrInvalidIndent is returned for an indent that is not up to eight
	// spaces or tabs.
	ErrInvalidIndent = errors.New("jsonfmt: the indent must be up to eight spaces or tabs")
)

// Kind is the type of a JSON value.
type Kind uint8

// The kinds of value.
const (
	KindNull Kind = iota
	KindBool
	KindNumber
	KindString
	KindArray
	KindObject
)

// String is the name shown to people.
func (k Kind) String() string {
	return [...]string{"Null", "Boolean", "Number", "String", "Array", "Object"}[k]
}

// Indent names a way of laying out the output. The identifiers are shared
// with the web interface.
type Indent struct {
	ID, Label, Unit string
}

// Indents lists the layouts in display order. The unit of "min" is empty:
// the output has no white space at all.
func Indents() []Indent {
	return []Indent{
		{"2", "Format: 2 spaces", "  "},
		{"4", "Format: 4 spaces", "    "},
		{"tab", "Format: tab", "\t"},
		{"min", "Minify", ""},
	}
}

// Options say how to write a document.
type Options struct {
	// Indent is written once per level of nesting. Empty means minified.
	Indent string
	// SortKeys orders the keys of every object by code point, keeping repeated
	// keys in their original order.
	SortKeys bool
}

func (o Options) validate() error {
	if len(o.Indent) > 8 || strings.Trim(o.Indent, " \t") != "" {
		return ErrInvalidIndent
	}
	return nil
}

// Stats describe a document that was processed.
type Stats struct {
	InputBytes  int
	OutputBytes int
	// Keys counts the members of all objects, at every depth.
	Keys int
	// Depth is how deeply arrays and objects are nested: 0 for a scalar, 1
	// for a flat object or array.
	Depth int
	// Root is the type of the top-level value.
	Root string
}

// Result is a processed document.
type Result struct {
	Output string
	Stats  Stats
}

// SyntaxError is a JSON syntax error with its place in the input.
type SyntaxError struct {
	Message string
	// Offset counts characters (code points) from 0; Line and Column count
	// from 1, and a line ends at a line feed.
	Offset, Line, Column int
	// Context is the offending line, shortened around the error when it is
	// long, with tabs shown as spaces; Caret is the index of the offending
	// character in it.
	Context string
	Caret   int
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
}

type member struct {
	key, rawKey string
	value       *node
}

// node is one value of a document. Scalars keep their source text in raw.
type node struct {
	kind    Kind
	raw     string
	str     string
	items   []*node
	members []member
}

type failure struct {
	pos int
	msg string
}

type parser struct {
	s        string
	pos      int
	keys     int
	maxDepth int
}

func (p *parser) fail(pos int, format string, args ...any) {
	panic(failure{pos, fmt.Sprintf(format, args...)})
}

// peek returns the byte at the position, or -1 at the end of the input.
func (p *parser) peek() int {
	if p.pos >= len(p.s) {
		return -1
	}
	return int(p.s[p.pos])
}

func isDigit(c int) bool { return c >= '0' && c <= '9' }

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// show names a character for a message: itself in quotes, or its code point
// when it cannot be seen.
func show(c rune) string {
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

// describe says what is at the position.
func (p *parser) describe() string {
	if p.pos >= len(p.s) {
		return "Unexpected end of input"
	}
	c, _ := utf8.DecodeRuneInString(p.s[p.pos:])
	return "Unexpected " + show(c)
}

func (p *parser) unexpected(expect string, key bool) {
	hint := ""
	if p.pos < len(p.s) {
		c := p.s[p.pos]
		switch {
		case c == '/':
			hint = " (comments are not allowed in JSON)"
		case c == '\'':
			hint = " (use double quotes for strings and keys)"
		case key && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$' || isDigit(int(c))):
			hint = " (keys must be in double quotes)"
		}
	}
	p.fail(p.pos, "%s, expected %s%s", p.describe(), expect, hint)
}

func (p *parser) skip() {
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) value(depth int, expect string) *node {
	switch c := p.peek(); {
	case c == '{':
		return p.object(depth + 1)
	case c == '[':
		return p.array(depth + 1)
	case c == '"':
		start := p.pos
		str := p.str()
		return &node{kind: KindString, raw: p.s[start:p.pos], str: str}
	case c == '-' || isDigit(c):
		return p.number()
	case c == 't':
		return p.literal("true", KindBool)
	case c == 'f':
		return p.literal("false", KindBool)
	case c == 'n':
		return p.literal("null", KindNull)
	}
	p.unexpected(expect, false)
	return nil
}

func (p *parser) enter(depth int) {
	if depth > MaxDepth {
		p.fail(p.pos, "Nesting is deeper than %d levels", MaxDepth)
	}
	p.maxDepth = max(p.maxDepth, depth)
}

func (p *parser) object(depth int) *node {
	p.enter(depth)
	n := &node{kind: KindObject}
	p.pos++
	p.skip()
	if p.peek() == '}' {
		p.pos++
		return n
	}
	for first := true; ; first = false {
		if p.peek() != '"' {
			if first {
				p.unexpected(`a string key or "}"`, true)
			}
			p.unexpected("a string key", true)
		}
		start := p.pos
		key := p.str()
		raw := p.s[start:p.pos]
		p.skip()
		if p.peek() != ':' {
			p.unexpected(`":"`, false)
		}
		p.pos++
		p.skip()
		value := p.value(depth, "a value")
		p.keys++
		n.members = append(n.members, member{key, raw, value})
		p.skip()
		switch p.peek() {
		case ',':
			comma := p.pos
			p.pos++
			p.skip()
			if p.peek() == '}' {
				p.fail(comma, "Trailing comma is not allowed")
			}
		case '}':
			p.pos++
			return n
		default:
			p.unexpected(`"," or "}"`, false)
		}
	}
}

func (p *parser) array(depth int) *node {
	p.enter(depth)
	n := &node{kind: KindArray}
	p.pos++
	p.skip()
	if p.peek() == ']' {
		p.pos++
		return n
	}
	expect := `a value or "]"`
	for {
		n.items = append(n.items, p.value(depth, expect))
		expect = "a value"
		p.skip()
		switch p.peek() {
		case ',':
			comma := p.pos
			p.pos++
			p.skip()
			if p.peek() == ']' {
				p.fail(comma, "Trailing comma is not allowed")
			}
		case ']':
			p.pos++
			return n
		default:
			p.unexpected(`"," or "]"`, false)
		}
	}
}

// str reads a string and returns its decoded text.
func (p *parser) str() string {
	start := p.pos
	p.pos++
	escaped := false
	for {
		if p.pos >= len(p.s) {
			p.fail(start, "Unterminated string")
		}
		c := p.s[p.pos]
		switch {
		case c == '"':
			p.pos++
			raw := p.s[start+1 : p.pos-1]
			if !escaped {
				return raw
			}
			return unescape(raw)
		case c < 0x20:
			p.fail(p.pos, "Unescaped control character U+%04X in a string", c)
		case c == '\\':
			escaped = true
			p.pos++
			if p.pos >= len(p.s) {
				p.fail(start, "Unterminated string")
			}
			switch p.s[p.pos] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				p.pos++
			case 'u':
				for i := 1; i <= 4; i++ {
					if p.pos+i >= len(p.s) {
						p.fail(start, "Unterminated string")
					}
					if !isHex(p.s[p.pos+i]) {
						p.fail(p.pos+i, `Invalid \u escape, expected 4 hexadecimal digits`)
					}
				}
				p.pos += 5
			default:
				c, _ := utf8.DecodeRuneInString(p.s[p.pos:])
				p.fail(p.pos-1, "Invalid escape: a backslash followed by %s", show(c))
			}
		default:
			p.pos++
		}
	}
}

func hex4(s string) rune {
	var r rune
	for i := range 4 {
		c := s[i]
		switch {
		case c >= 'a':
			c = c - 'a' + 10
		case c >= 'A':
			c = c - 'A' + 10
		default:
			c -= '0'
		}
		r = r<<4 | rune(c)
	}
	return r
}

// unescape decodes the inside of a string whose escapes are well formed. A
// half of a surrogate pair that has no partner becomes U+FFFD.
func unescape(raw string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		switch raw[i] {
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'u':
			r := hex4(raw[i+1:])
			i += 4
			switch {
			case r >= 0xd800 && r < 0xdc00:
				if i+7 <= len(raw) && raw[i+1] == '\\' && raw[i+2] == 'u' {
					if low := hex4(raw[i+3:]); low >= 0xdc00 && low < 0xe000 {
						r = 0x10000 + (r-0xd800)<<10 + (low - 0xdc00)
						i += 6
						break
					}
				}
				r = utf8.RuneError
			case r >= 0xdc00 && r < 0xe000:
				r = utf8.RuneError
			}
			b.WriteRune(r)
		default:
			b.WriteByte(raw[i])
		}
	}
	return b.String()
}

func (p *parser) number() *node {
	start := p.pos
	if p.peek() == '-' {
		p.pos++
		if !isDigit(p.peek()) {
			p.unexpected(`a digit after "-"`, false)
		}
	}
	if p.peek() == '0' {
		p.pos++
		if isDigit(p.peek()) {
			p.fail(p.pos, "Leading zeros are not allowed in numbers")
		}
	}
	for isDigit(p.peek()) {
		p.pos++
	}
	if p.peek() == '.' {
		p.pos++
		if !isDigit(p.peek()) {
			p.unexpected(`a digit after "."`, false)
		}
		for isDigit(p.peek()) {
			p.pos++
		}
	}
	if c := p.peek(); c == 'e' || c == 'E' {
		p.pos++
		if c := p.peek(); c == '+' || c == '-' {
			p.pos++
		}
		if !isDigit(p.peek()) {
			p.unexpected("a digit in the exponent", false)
		}
		for isDigit(p.peek()) {
			p.pos++
		}
	}
	return &node{kind: KindNumber, raw: p.s[start:p.pos]}
}

func (p *parser) literal(word string, kind Kind) *node {
	for i := 0; i < len(word); i++ {
		if p.pos+i >= len(p.s) || p.s[p.pos+i] != word[i] {
			p.pos += i
			p.unexpected(`"`+word+`"`, false)
		}
	}
	p.pos += len(word)
	return &node{kind: kind, raw: word}
}

// locate turns a position in s (a byte index) into a SyntaxError.
func locate(s string, pos int, message string) *SyntaxError {
	before := s[:pos]
	lineStart := strings.LastIndexByte(before, '\n') + 1
	lineEnd := len(s)
	if i := strings.IndexByte(s[lineStart:], '\n'); i >= 0 {
		lineEnd = lineStart + i
	}
	line := []rune(strings.ReplaceAll(strings.TrimSuffix(s[lineStart:lineEnd], "\r"), "\t", " "))
	column := utf8.RuneCountInString(before[lineStart:])
	e := &SyntaxError{
		Message: message,
		Offset:  utf8.RuneCountInString(before),
		Line:    strings.Count(before, "\n") + 1,
		Column:  column + 1,
	}
	start := 0
	if len(line) > contextWidth {
		start = min(max(column-contextWidth*2/5, 0), len(line)-contextWidth)
		end := start + contextWidth
		context := string(line[start:end])
		e.Caret = column - start
		if start > 0 {
			context = "…" + context
			e.Caret++
		}
		if end < len(line) {
			context += "…"
		}
		e.Context = context
		return e
	}
	e.Context, e.Caret = string(line), column
	return e
}

type document struct {
	root     *node
	keys     int
	maxDepth int
}

func parse(input string) (doc document, err error) {
	if !utf8.ValidString(input) {
		return doc, ErrInvalidText
	}
	p := &parser{s: input}
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			err = locate(input, f.pos, f.msg)
		}
	}()
	p.skip()
	root := p.value(0, "a value")
	p.skip()
	if p.pos < len(p.s) {
		p.fail(p.pos, "%s after the end of the value", p.describe())
	}
	return document{root, p.keys, p.maxDepth}, nil
}

type writer struct {
	b      strings.Builder
	indent string
	sorted bool
}

func (w *writer) newline(level int) {
	if w.indent == "" {
		return
	}
	w.b.WriteByte('\n')
	for range level {
		w.b.WriteString(w.indent)
	}
}

func (w *writer) write(n *node, level int) {
	switch n.kind {
	case KindArray:
		if len(n.items) == 0 {
			w.b.WriteString("[]")
			return
		}
		w.b.WriteByte('[')
		for i, item := range n.items {
			if i > 0 {
				w.b.WriteByte(',')
			}
			w.newline(level + 1)
			w.write(item, level+1)
		}
		w.newline(level)
		w.b.WriteByte(']')
	case KindObject:
		if len(n.members) == 0 {
			w.b.WriteString("{}")
			return
		}
		members := n.members
		if w.sorted {
			members = slices.Clone(members)
			slices.SortStableFunc(members, func(a, b member) int { return strings.Compare(a.key, b.key) })
		}
		w.b.WriteByte('{')
		for i, m := range members {
			if i > 0 {
				w.b.WriteByte(',')
			}
			w.newline(level + 1)
			w.b.WriteString(m.rawKey)
			w.b.WriteByte(':')
			if w.indent != "" {
				w.b.WriteByte(' ')
			}
			w.write(m.value, level+1)
		}
		w.newline(level)
		w.b.WriteByte('}')
	default:
		w.b.WriteString(n.raw)
	}
}

func render(n *node, opt Options) string {
	w := &writer{indent: opt.Indent, sorted: opt.SortKeys}
	w.write(n, 0)
	return w.b.String()
}

// Process validates the input and writes it out as the options ask. A
// document that is not valid JSON gives a *SyntaxError.
func Process(input string, opt Options) (Result, error) {
	if err := opt.validate(); err != nil {
		return Result{}, err
	}
	doc, err := parse(input)
	if err != nil {
		return Result{}, err
	}
	out := render(doc.root, opt)
	return Result{Output: out, Stats: Stats{
		InputBytes:  len(input),
		OutputBytes: len(out),
		Keys:        doc.keys,
		Depth:       doc.maxDepth,
		Root:        doc.root.kind.String(),
	}}, nil
}
