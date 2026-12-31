package jsonfmt

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The query language is the part of JSONPath (RFC 9535) that people use:
//
//	$                      the whole document
//	.key  ['key']  ["key"] a member; several may be listed: ['a','b']
//	[0]  [-1]              an item of an array, -1 being the last
//	[1:3]  [::2]  [::-1]   a slice: start, end (excluded) and an optional step
//	.*  [*]                every member or item
//	..key  ..[*]  ..*      the same, in the value and everything inside it
//	[?(@.price < 10)]      the members or items for which the test holds
//
// A test compares what is found at a short path from @ (the item being
// looked at) with a number, a string, true, false, null or another such path,
// using == != < <= > >=, and combines tests with && || ! and parentheses. A
// path on its own, as in [?(@.isbn)], holds when something is there.

// PathError is a mistake in a query. Offset counts characters from 0.
type PathError struct {
	Message string
	Offset  int
}

func (e *PathError) Error() string {
	return fmt.Sprintf("position %d: %s", e.Offset+1, e.Message)
}

// Match is one value a query found.
type Match struct {
	// Path is where the value is, in the form [Path] gives to the tree view:
	// $.user.items[0].id or $['odd key'][1].
	Path string
	// Value is the value, written as the options ask.
	Value string
}

// QueryResult is what a query found, in document order.
type QueryResult struct {
	Matches []Match
	// Output is the values as one array, written as the options ask.
	Output string
}

type selectorKind uint8

const (
	selName selectorKind = iota
	selIndex
	selWildcard
	selSlice
	selFilter
)

type selector struct {
	kind       selectorKind
	name       string
	index      int
	start, end *int
	step       int
	filter     *expr
}

type segment struct {
	descendant bool
	selectors  []selector
}

type exprKind uint8

const (
	exprOr exprKind = iota
	exprAnd
	exprNot
	exprCompare
	exprExists
)

// operand is a literal (path == nil) or a path from @.
type operand struct {
	literal *node
	path    []selector
}

type expr struct {
	kind        exprKind
	left, right *expr
	op          string
	a, b        operand
}

type pathParser struct {
	s   []rune
	pos int
}

func (p *pathParser) fail(pos int, format string, args ...any) {
	panic(pathFailure{pos, fmt.Sprintf(format, args...)})
}

type pathFailure struct {
	pos int
	msg string
}

func (p *pathParser) peek() rune {
	if p.pos >= len(p.s) {
		return -1
	}
	return p.s[p.pos]
}

func (p *pathParser) unexpected(expect string) {
	if p.pos >= len(p.s) {
		p.fail(p.pos, "Unexpected end of the path, expected %s", expect)
	}
	p.fail(p.pos, "Unexpected %s, expected %s", show(p.s[p.pos]), expect)
}

func (p *pathParser) space() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\n' || p.s[p.pos] == '\r') {
		p.pos++
	}
}

func (p *pathParser) accept(s string) bool {
	r := []rune(s)
	if p.pos+len(r) > len(p.s) || string(p.s[p.pos:p.pos+len(r)]) != s {
		return false
	}
	p.pos += len(r)
	return true
}

func isNameRune(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c == '-' || c >= 0x80
}

func isDigitRune(c rune) bool { return c >= '0' && c <= '9' }

func (p *pathParser) name() string {
	start := p.pos
	for p.pos < len(p.s) && isNameRune(p.s[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		p.unexpected("a name")
	}
	return string(p.s[start:p.pos])
}

func (p *pathParser) quoted() string {
	quote := p.s[p.pos]
	start := p.pos
	p.pos++
	var b strings.Builder
	for {
		if p.pos >= len(p.s) {
			p.fail(start, "Unterminated string")
		}
		c := p.s[p.pos]
		p.pos++
		switch {
		case c == quote:
			return b.String()
		case c < 0x20:
			p.fail(p.pos-1, "Unescaped control character U+%04X in a string", c)
		case c == '\\':
			if p.pos >= len(p.s) {
				p.fail(start, "Unterminated string")
			}
			e := p.s[p.pos]
			p.pos++
			switch e {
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
			case '/', '\\', '\'', '"':
				b.WriteRune(e)
			case 'u':
				if p.pos+4 > len(p.s) {
					p.fail(start, "Unterminated string")
				}
				digits := string(p.s[p.pos : p.pos+4])
				for i := range 4 {
					if r := p.s[p.pos+i]; r > 0x7f || !isHex(byte(r)) {
						p.fail(p.pos+i, `Invalid \u escape, expected 4 hexadecimal digits`)
					}
				}
				p.pos += 4
				r := hex4(digits)
				if r >= 0xd800 && r < 0xdc00 && p.pos+6 <= len(p.s) && p.s[p.pos] == '\\' && p.s[p.pos+1] == 'u' {
					ok := true
					for i := 2; i < 6; i++ {
						if r := p.s[p.pos+i]; r > 0x7f || !isHex(byte(r)) {
							ok = false
						}
					}
					if ok {
						if low := hex4(string(p.s[p.pos+2 : p.pos+6])); low >= 0xdc00 && low < 0xe000 {
							r = 0x10000 + (r-0xd800)<<10 + (low - 0xdc00)
							p.pos += 6
						}
					}
				}
				if r >= 0xd800 && r < 0xe000 {
					r = utf8.RuneError
				}
				b.WriteRune(r)
			default:
				p.fail(p.pos-2, "Invalid escape: a backslash followed by %s", show(e))
			}
		default:
			b.WriteRune(c)
		}
	}
}

// integer reads an optional minus sign and digits.
func (p *pathParser) integer() int {
	start := p.pos
	if p.peek() == '-' {
		p.pos++
	}
	digits := p.pos
	for isDigitRune(p.peek()) {
		p.pos++
	}
	if p.pos == digits {
		p.unexpected("a number")
	}
	if p.pos-digits > 15 {
		p.fail(start, "The number is too large")
	}
	n, _ := strconv.Atoi(string(p.s[start:p.pos]))
	return n
}

// selectorInBrackets reads one selector of a bracket.
func (p *pathParser) selectorInBrackets() selector {
	p.space()
	switch c := p.peek(); {
	case c == '*':
		p.pos++
		return selector{kind: selWildcard}
	case c == '\'' || c == '"':
		return selector{kind: selName, name: p.quoted()}
	case c == '?':
		p.pos++
		p.space()
		return selector{kind: selFilter, filter: p.or()}
	case c == '-' || c == ':' || isDigitRune(c):
		var first *int
		if c != ':' {
			n := p.integer()
			first = &n
			p.space()
			if p.peek() != ':' {
				return selector{kind: selIndex, index: n}
			}
		}
		s := selector{kind: selSlice, start: first, step: 1}
		p.pos++ // the first colon
		p.space()
		if c := p.peek(); c == '-' || isDigitRune(c) {
			n := p.integer()
			s.end = &n
			p.space()
		}
		if p.peek() == ':' {
			p.pos++
			p.space()
			if c := p.peek(); c == '-' || isDigitRune(c) {
				s.step = p.integer()
				p.space()
			}
		}
		return s
	}
	p.unexpected(`a key in quotes, a number, a slice, "*" or "?"`)
	return selector{}
}

func (p *pathParser) bracket() []selector {
	p.pos++ // the opening bracket
	var list []selector
	for {
		list = append(list, p.selectorInBrackets())
		p.space()
		switch p.peek() {
		case ',':
			p.pos++
		case ']':
			p.pos++
			return list
		default:
			p.unexpected(`"," or "]"`)
		}
	}
}

func (p *pathParser) segments() []segment {
	var list []segment
	for p.pos < len(p.s) {
		descendant := p.accept("..")
		var selectors []selector
		switch c := p.peek(); {
		case c == '[':
			selectors = p.bracket()
		case descendant && c == '*':
			p.pos++
			selectors = []selector{{kind: selWildcard}}
		case descendant && isNameRune(c):
			selectors = []selector{{kind: selName, name: p.name()}}
		case descendant:
			p.unexpected(`a name, "*" or "["`)
		case c == '.':
			p.pos++
			if p.peek() == '*' {
				p.pos++
				selectors = []selector{{kind: selWildcard}}
			} else {
				selectors = []selector{{kind: selName, name: p.name()}}
			}
		default:
			return list
		}
		list = append(list, segment{descendant, selectors})
	}
	return list
}

// --- tests inside [?( )] -----------------------------------------------------

func (p *pathParser) or() *expr {
	left := p.and()
	for {
		p.space()
		if !p.accept("||") {
			return left
		}
		p.space()
		left = &expr{kind: exprOr, left: left, right: p.and()}
	}
}

func (p *pathParser) and() *expr {
	left := p.unary()
	for {
		p.space()
		if !p.accept("&&") {
			return left
		}
		p.space()
		left = &expr{kind: exprAnd, left: left, right: p.unary()}
	}
}

func (p *pathParser) unary() *expr {
	switch p.peek() {
	case '!':
		p.pos++
		p.space()
		return &expr{kind: exprNot, left: p.unary()}
	case '(':
		p.pos++
		p.space()
		inner := p.or()
		p.space()
		if p.peek() != ')' {
			p.unexpected(`")"`)
		}
		p.pos++
		return inner
	}
	return p.comparison()
}

func (p *pathParser) comparison() *expr {
	a := p.operand()
	p.space()
	for _, op := range []string{"==", "!=", "<=", ">=", "<", ">"} {
		if p.accept(op) {
			p.space()
			return &expr{kind: exprCompare, op: op, a: a, b: p.operand()}
		}
	}
	if a.literal != nil {
		p.unexpected("a comparison such as ==, !=, <, <=, > or >=")
	}
	return &expr{kind: exprExists, a: a}
}

func (p *pathParser) operand() operand {
	switch c := p.peek(); {
	case c == '@':
		p.pos++
		start := p.pos
		segs := p.segments()
		var path []selector
		for _, seg := range segs {
			if seg.descendant || len(seg.selectors) != 1 || seg.selectors[0].kind != selName && seg.selectors[0].kind != selIndex {
				p.fail(start, "Only simple paths such as @.name or @['name'][0] work inside a test")
			}
			path = append(path, seg.selectors[0])
		}
		return operand{path: path}
	case c == '\'' || c == '"':
		s := p.quoted()
		return operand{literal: &node{kind: KindString, str: s}}
	case c == '-' || isDigitRune(c):
		start := p.pos
		if c == '-' {
			p.pos++
		}
		if !isDigitRune(p.peek()) {
			p.unexpected("a digit")
		}
		for isDigitRune(p.peek()) {
			p.pos++
		}
		if p.peek() == '.' {
			p.pos++
			if !isDigitRune(p.peek()) {
				p.unexpected("a digit")
			}
			for isDigitRune(p.peek()) {
				p.pos++
			}
		}
		if c := p.peek(); c == 'e' || c == 'E' {
			p.pos++
			if c := p.peek(); c == '+' || c == '-' {
				p.pos++
			}
			if !isDigitRune(p.peek()) {
				p.unexpected("a digit")
			}
			for isDigitRune(p.peek()) {
				p.pos++
			}
		}
		return operand{literal: &node{kind: KindNumber, raw: string(p.s[start:p.pos])}}
	case p.accept("true"):
		return operand{literal: &node{kind: KindBool, raw: "true"}}
	case p.accept("false"):
		return operand{literal: &node{kind: KindBool, raw: "false"}}
	case p.accept("null"):
		return operand{literal: &node{kind: KindNull, raw: "null"}}
	}
	p.unexpected(`"@", a number, a string, true, false or null`)
	return operand{}
}

func parsePath(path string) (segs []segment, err error) {
	p := &pathParser{s: []rune(path)}
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(pathFailure)
			if !ok {
				panic(r)
			}
			err = &PathError{Message: f.msg, Offset: f.pos}
		}
	}()
	if p.peek() != '$' {
		p.fail(0, `A path starts with "$"`)
	}
	p.pos++
	segs = p.segments()
	if p.pos < len(p.s) {
		p.unexpected(`".", "[" or the end of the path`)
	}
	return segs, nil
}

// --- evaluation ---------------------------------------------------------------

func (n *node) number() float64 {
	f, _ := strconv.ParseFloat(n.raw, 64)
	return f
}

func equal(a, b *node) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case KindNull:
		return true
	case KindBool:
		return a.raw == b.raw
	case KindNumber:
		return a.number() == b.number()
	case KindString:
		return a.str == b.str
	case KindArray:
		if len(a.items) != len(b.items) {
			return false
		}
		for i := range a.items {
			if !equal(a.items[i], b.items[i]) {
				return false
			}
		}
		return true
	}
	if len(a.members) != len(b.members) {
		return false
	}
	for _, m := range a.members {
		found := false
		for _, o := range b.members {
			if o.key == m.key && equal(m.value, o.value) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func less(a, b *node) bool {
	switch {
	case a.kind == KindNumber && b.kind == KindNumber:
		return a.number() < b.number()
	case a.kind == KindString && b.kind == KindString:
		return a.str < b.str
	}
	return false
}

// walk follows a simple path from n. It returns nil when nothing is there.
func walk(n *node, path []selector) *node {
	for _, s := range path {
		if n == nil {
			return nil
		}
		switch {
		case s.kind == selName && n.kind == KindObject:
			var found *node
			for _, m := range n.members {
				if m.key == s.name {
					found = m.value
					break
				}
			}
			n = found
		case s.kind == selIndex && n.kind == KindArray:
			i := s.index
			if i < 0 {
				i += len(n.items)
			}
			if i < 0 || i >= len(n.items) {
				return nil
			}
			n = n.items[i]
		default:
			return nil
		}
	}
	return n
}

func (o operand) value(current *node) *node {
	if o.literal != nil {
		return o.literal
	}
	return walk(current, o.path)
}

func (e *expr) test(current *node) bool {
	switch e.kind {
	case exprOr:
		return e.left.test(current) || e.right.test(current)
	case exprAnd:
		return e.left.test(current) && e.right.test(current)
	case exprNot:
		return !e.left.test(current)
	case exprExists:
		return e.a.value(current) != nil
	}
	a, b := e.a.value(current), e.b.value(current)
	same := a == nil && b == nil || a != nil && b != nil && equal(a, b)
	switch e.op {
	case "==":
		return same
	case "!=":
		return !same
	}
	if a == nil || b == nil {
		return false
	}
	switch e.op {
	case "<":
		return less(a, b)
	case "<=":
		return less(a, b) || same
	case ">":
		return less(b, a)
	}
	return less(b, a) || same
}

type found struct {
	path string
	node *node
}

func plainKey(key string) bool {
	if key == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
		digit := i > 0 && c >= '0' && c <= '9'
		if !letter && !digit {
			return false
		}
	}
	return true
}

// KeyPath appends a key to a path: .key when it is a plain name, ['key']
// when it is not.
func KeyPath(path, key string) string {
	if plainKey(key) {
		return path + "." + key
	}
	var b strings.Builder
	b.WriteString(path)
	b.WriteString("['")
	for _, r := range key {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\'':
			b.WriteString(`\'`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString("']")
	return b.String()
}

// IndexPath appends an array index to a path.
func IndexPath(path string, index int) string {
	return path + "[" + strconv.Itoa(index) + "]"
}

func children(f found) []found {
	var out []found
	switch f.node.kind {
	case KindArray:
		for i, item := range f.node.items {
			out = append(out, found{IndexPath(f.path, i), item})
		}
	case KindObject:
		for _, m := range f.node.members {
			out = append(out, found{KeyPath(f.path, m.key), m.value})
		}
	}
	return out
}

func (s selector) apply(f found, out []found) []found {
	n := f.node
	switch s.kind {
	case selName:
		if n.kind == KindObject {
			for _, m := range n.members {
				if m.key == s.name {
					out = append(out, found{KeyPath(f.path, m.key), m.value})
				}
			}
		}
	case selIndex:
		if n.kind == KindArray {
			i := s.index
			if i < 0 {
				i += len(n.items)
			}
			if i >= 0 && i < len(n.items) {
				out = append(out, found{IndexPath(f.path, i), n.items[i]})
			}
		}
	case selWildcard:
		out = append(out, children(f)...)
	case selSlice:
		if n.kind != KindArray || s.step == 0 {
			break
		}
		length := len(n.items)
		norm := func(i int) int {
			if i >= 0 {
				return i
			}
			return length + i
		}
		if s.step > 0 {
			lower, upper := 0, length
			if s.start != nil {
				lower = min(max(norm(*s.start), 0), length)
			}
			if s.end != nil {
				upper = min(max(norm(*s.end), 0), length)
			}
			for i := lower; i < upper; i += s.step {
				out = append(out, found{IndexPath(f.path, i), n.items[i]})
			}
		} else {
			upper, lower := length-1, -1
			if s.start != nil {
				upper = min(max(norm(*s.start), -1), length-1)
			}
			if s.end != nil {
				lower = min(max(norm(*s.end), -1), length-1)
			}
			for i := upper; lower < i; i += s.step {
				out = append(out, found{IndexPath(f.path, i), n.items[i]})
			}
		}
	case selFilter:
		for _, child := range children(f) {
			if s.filter.test(child.node) {
				out = append(out, child)
			}
		}
	}
	return out
}

// descend lists a value and everything inside it, parents before children.
func descend(f found, out []found) []found {
	out = append(out, f)
	for _, child := range children(f) {
		out = descend(child, out)
	}
	return out
}

func evaluate(root *node, segs []segment) []found {
	current := []found{{"$", root}}
	for _, seg := range segs {
		var next []found
		for _, f := range current {
			targets := []found{f}
			if seg.descendant {
				targets = descend(f, nil)
			}
			for _, target := range targets {
				for _, s := range seg.selectors {
					next = s.apply(target, next)
				}
			}
		}
		current = next
	}
	return current
}

// Query finds the values a path selects in a document. A document that is
// not valid JSON gives a *SyntaxError, a path that is not valid a *PathError.
func Query(input, path string, opt Options) (QueryResult, error) {
	if err := opt.validate(); err != nil {
		return QueryResult{}, err
	}
	doc, err := parse(input)
	if err != nil {
		return QueryResult{}, err
	}
	segs, err := parsePath(path)
	if err != nil {
		return QueryResult{}, err
	}
	var result QueryResult
	list := &node{kind: KindArray}
	for _, f := range evaluate(doc.root, segs) {
		result.Matches = append(result.Matches, Match{f.path, render(f.node, opt)})
		list.items = append(list.items, f.node)
	}
	result.Output = render(list, opt)
	return result, nil
}
