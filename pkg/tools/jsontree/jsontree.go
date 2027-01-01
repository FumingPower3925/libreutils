// Package jsontree reads JSON, and JSON with comments and trailing commas,
// into a tree that keeps what the text said: the order of the keys, and the
// digits of every number as they were written. It also writes such a tree
// back as JSON, compact or indented.
//
// It is the shared ground of the data converters (configfmt, csvjson and
// jsontypes). The browser runs a hand-written JavaScript twin of it inside
// each of those tools; their tests hold the twin to this package, including
// the text and the position of every error.
//
// The package is pure Go on top of the standard library.
package jsontree

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxDepth is how deeply arrays and objects may be nested.
const MaxDepth = 1000

// ErrInvalidText is returned when the input is not valid Unicode text.
var ErrInvalidText = errors.New("the input is not valid Unicode text")

// Kind is the type of a value.
type Kind uint8

// The kinds of value. DateTime is not JSON: the formats that have dates of
// their own (TOML) produce it, and JSON writes it as a string.
const (
	Null Kind = iota
	Bool
	Number
	String
	Array
	Object
	DateTime
)

// String is the name of the kind, shared with the browser script.
func (k Kind) String() string {
	return [...]string{"Null", "Boolean", "Number", "String", "Array", "Object", "DateTime"}[k]
}

// Member is one key of an object.
type Member struct {
	Key   string
	Value *Value
}

// Value is one node of a document. Bool, Number and DateTime keep their text
// in Raw; String holds the decoded text in Str.
type Value struct {
	Kind    Kind
	Raw     string
	Str     string
	Items   []*Value
	Members []Member

	// index finds a key without a search; it is rebuilt when it is stale.
	index map[string]int
}

// NewNull, NewBool and the other constructors make scalars and containers.
func NewNull() *Value               { return &Value{Kind: Null, Raw: "null"} }
func NewBool(b bool) *Value         { return &Value{Kind: Bool, Raw: fmt.Sprint(b)} }
func NewNumber(raw string) *Value   { return &Value{Kind: Number, Raw: raw} }
func NewString(s string) *Value     { return &Value{Kind: String, Str: s} }
func NewDateTime(raw string) *Value { return &Value{Kind: DateTime, Raw: raw} }
func NewArray(items ...*Value) *Value {
	return &Value{Kind: Array, Items: items}
}
func NewObject() *Value { return &Value{Kind: Object} }

// Get returns the member with the key, or nil.
func (v *Value) Get(key string) *Value {
	if i, ok := v.find(key); ok {
		return v.Members[i].Value
	}
	return nil
}

// find returns the position of a key.
func (v *Value) find(key string) (int, bool) {
	if len(v.Members) > 16 && len(v.index) != len(v.Members) {
		v.index = make(map[string]int, len(v.Members))
		for i := range v.Members {
			v.index[v.Members[i].Key] = i
		}
	}
	if len(v.Members) > 16 && len(v.index) == len(v.Members) {
		i, ok := v.index[key]
		return i, ok
	}
	for i := range v.Members {
		if v.Members[i].Key == key {
			return i, true
		}
	}
	return 0, false
}

// Set gives the key a value. A key that is already there keeps its place.
func (v *Value) Set(key string, value *Value) {
	if i, ok := v.find(key); ok {
		v.Members[i].Value = value
		return
	}
	v.Members = append(v.Members, Member{key, value})
	if v.index != nil {
		v.index[key] = len(v.Members) - 1
	}
}

// SyntaxError is a syntax error with its place in the input. Line and Column
// count from 1 and Column counts characters (code points).
type SyntaxError struct {
	Message string
	Line    int
	Column  int
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
}

// Options says which extensions of JSON to accept.
type Options struct {
	// Comments allows // and /* */ comments.
	Comments bool
	// TrailingCommas allows a comma before a closing bracket or brace.
	TrailingCommas bool
}

// Locate turns a byte position in text into a line and a column, both from 1.
func Locate(text string, pos int) (line, column int) {
	before := text[:pos]
	line = strings.Count(before, "\n") + 1
	start := strings.LastIndexByte(before, '\n') + 1
	return line, utf8.RuneCountInString(before[start:]) + 1
}

type failure struct {
	pos int
	msg string
}

type parser struct {
	s   string
	pos int
	opt Options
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

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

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
		case c == '/' && !p.opt.Comments:
			hint = " (comments are not allowed in JSON)"
		case c == '\'':
			hint = " (use double quotes for strings and keys)"
		case key && (isLetter(c) || c == '_' || c == '$' || isDigit(int(c))):
			hint = " (keys must be in double quotes)"
		}
	}
	p.fail(p.pos, "%s, expected %s%s", p.describe(), expect, hint)
}

// skip passes white space, and comments where they are allowed.
func (p *parser) skip() {
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		case '/':
			if !p.opt.Comments || p.pos+1 >= len(p.s) {
				return
			}
			switch p.s[p.pos+1] {
			case '/':
				end := strings.IndexByte(p.s[p.pos:], '\n')
				if end < 0 {
					p.pos = len(p.s)
				} else {
					p.pos += end
				}
			case '*':
				end := strings.Index(p.s[p.pos+2:], "*/")
				if end < 0 {
					p.fail(p.pos, "Unterminated comment")
				}
				p.pos += end + 4
			default:
				return
			}
		default:
			return
		}
	}
}

func (p *parser) value(depth int, expect string) *Value {
	switch c := p.peek(); {
	case c == '{':
		return p.object(depth + 1)
	case c == '[':
		return p.array(depth + 1)
	case c == '"':
		return NewString(p.str())
	case c == '-' || isDigit(c):
		return p.number()
	case c == 't':
		return p.literal("true", Bool)
	case c == 'f':
		return p.literal("false", Bool)
	case c == 'n':
		return p.literal("null", Null)
	}
	p.unexpected(expect, false)
	return nil
}

func (p *parser) enter(depth int) {
	if depth > MaxDepth {
		p.fail(p.pos, "Nesting is deeper than %d levels", MaxDepth)
	}
}

// closing reads what follows an element of a container: a comma and the
// next element (returns false), or the closing bracket (returns true).
func (p *parser) closing(end byte) bool {
	switch c := p.peek(); {
	case c == ',':
		comma := p.pos
		p.pos++
		p.skip()
		if p.peek() == int(end) {
			if !p.opt.TrailingCommas {
				p.fail(comma, "Trailing comma is not allowed")
			}
			p.pos++
			return true
		}
		return false
	case c == int(end):
		p.pos++
		return true
	}
	p.unexpected(`"," or "`+string(end)+`"`, false)
	return true
}

func (p *parser) object(depth int) *Value {
	p.enter(depth)
	n := NewObject()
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
		key := p.str()
		p.skip()
		if p.peek() != ':' {
			p.unexpected(`":"`, false)
		}
		p.pos++
		p.skip()
		n.Set(key, p.value(depth, "a value"))
		p.skip()
		if p.closing('}') {
			return n
		}
	}
}

func (p *parser) array(depth int) *Value {
	p.enter(depth)
	n := NewArray()
	p.pos++
	p.skip()
	if p.peek() == ']' {
		p.pos++
		return n
	}
	expect := `a value or "]"`
	for {
		n.Items = append(n.Items, p.value(depth, expect))
		expect = "a value"
		p.skip()
		if p.closing(']') {
			return n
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

func (p *parser) number() *Value {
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
	return NewNumber(p.s[start:p.pos])
}

func (p *parser) literal(word string, kind Kind) *Value {
	for i := 0; i < len(word); i++ {
		if p.pos+i >= len(p.s) || p.s[p.pos+i] != word[i] {
			p.pos += i
			p.unexpected(`"`+word+`"`, false)
		}
	}
	p.pos += len(word)
	if kind == Null {
		return NewNull()
	}
	return &Value{Kind: kind, Raw: word}
}

// Parse reads one JSON document. Nothing but white space (and comments, with
// Options.Comments) may follow the value.
func Parse(text string, opt Options) (v *Value, err error) {
	if !utf8.ValidString(text) {
		return nil, ErrInvalidText
	}
	p := &parser{s: text, opt: opt}
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			line, column := Locate(text, f.pos)
			v, err = nil, &SyntaxError{Message: f.msg, Line: line, Column: column}
		}
	}()
	p.skip()
	root := p.value(0, "a value")
	p.skip()
	if p.pos < len(p.s) {
		p.fail(p.pos, "%s after the end of the value", p.describe())
	}
	return root, nil
}

// Quote writes s as a JSON string.
func Quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Write writes the value as JSON. An empty indent gives the compact form; any
// other gives one element per line, indented by it.
func Write(v *Value, indent string) string {
	var b strings.Builder
	write(&b, v, indent, 0)
	return b.String()
}

func newline(b *strings.Builder, indent string, level int) {
	b.WriteByte('\n')
	for range level {
		b.WriteString(indent)
	}
}

func write(b *strings.Builder, v *Value, indent string, level int) {
	switch v.Kind {
	case Null, Bool, Number:
		b.WriteString(v.Raw)
	case String:
		b.WriteString(Quote(v.Str))
	case DateTime:
		b.WriteString(Quote(v.Raw))
	case Array:
		if len(v.Items) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, item := range v.Items {
			if i > 0 {
				b.WriteByte(',')
			}
			if indent != "" {
				newline(b, indent, level+1)
			}
			write(b, item, indent, level+1)
		}
		if indent != "" {
			newline(b, indent, level)
		}
		b.WriteByte(']')
	case Object:
		if len(v.Members) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteByte('{')
		for i, m := range v.Members {
			if i > 0 {
				b.WriteByte(',')
			}
			if indent != "" {
				newline(b, indent, level+1)
			}
			b.WriteString(Quote(m.Key))
			b.WriteByte(':')
			if indent != "" {
				b.WriteByte(' ')
			}
			write(b, m.Value, indent, level+1)
		}
		if indent != "" {
			newline(b, indent, level)
		}
		b.WriteByte('}')
	}
}
