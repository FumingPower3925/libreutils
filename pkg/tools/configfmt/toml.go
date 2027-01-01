package configfmt

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// How a table came to exist. A table can be defined once; some ways of making
// one leave it open to be extended.
const (
	tableHeader = iota + 1 // written as [name]
	tablePath              // made on the way to a longer [a.b.c] header
	tableDotted            // made by a dotted key, a.b = 1
	tableInline            // written as { a = 1 }
)

type tomlParser struct {
	s      string
	pos    int
	root   *jsontree.Value
	cur    *jsontree.Value
	kinds  map[*jsontree.Value]int
	tables map[*jsontree.Value]bool // arrays made by [[name]] headers
}

type tomlKey struct {
	name string
	pos  int
}

// parseTOML reads a TOML 1.0 document.
func parseTOML(text string) *jsontree.Value {
	p := &tomlParser{s: text, root: jsontree.NewObject(), kinds: map[*jsontree.Value]int{}, tables: map[*jsontree.Value]bool{}}
	p.cur = p.root
	for {
		p.skipLines()
		if p.pos >= len(p.s) {
			return p.root
		}
		if p.s[p.pos] == '[' {
			p.header()
		} else {
			keys := p.keyPath()
			p.equals()
			p.place(p.cur, keys, p.value(0))
		}
		p.endOfLine()
	}
}

func (p *tomlParser) unexpected(expect string) {
	fail(p.pos, "Unexpected %s, expected %s", show(p.s, p.pos), expect)
}

// skipSpaces passes spaces and tabs.
func (p *tomlParser) skipSpaces() {
	for p.pos < len(p.s) && isYAMLSpace(p.s[p.pos]) {
		p.pos++
	}
}

// skipLines passes white space, line breaks and comments.
func (p *tomlParser) skipLines() {
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case ' ', '\t', '\n':
			p.pos++
		case '#':
			p.comment()
		default:
			return
		}
	}
}

// comment passes a comment, which must not hold control characters.
func (p *tomlParser) comment() {
	for p.pos < len(p.s) && p.s[p.pos] != '\n' {
		if c := p.s[p.pos]; c < 0x20 && c != '\t' || c == 0x7f {
			fail(p.pos, "%s cannot be in a comment", show(p.s, p.pos))
		}
		p.pos++
	}
}

// endOfLine passes what may follow a value, and requires the end of the line.
func (p *tomlParser) endOfLine() {
	p.skipSpaces()
	if p.pos < len(p.s) && p.s[p.pos] == '#' {
		p.comment()
	}
	if p.pos < len(p.s) && p.s[p.pos] != '\n' {
		p.unexpected("the end of the line")
	}
}

func (p *tomlParser) equals() {
	p.skipSpaces()
	if p.pos >= len(p.s) || p.s[p.pos] != '=' {
		p.unexpected("\"=\"")
	}
	p.pos++
	p.skipSpaces()
}

func isBareKey(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// keyPath reads a key, which may be dotted and may have quoted parts.
func (p *tomlParser) keyPath() []tomlKey {
	var keys []tomlKey
	for {
		p.skipSpaces()
		start := p.pos
		switch {
		case p.pos >= len(p.s):
			p.unexpected("a key")
		case p.s[p.pos] == '"':
			keys = append(keys, tomlKey{p.basicString(), start})
		case p.s[p.pos] == '\'':
			keys = append(keys, tomlKey{p.literalString(), start})
		case isBareKey(p.s[p.pos]):
			for p.pos < len(p.s) && isBareKey(p.s[p.pos]) {
				p.pos++
			}
			keys = append(keys, tomlKey{p.s[start:p.pos], start})
		default:
			p.unexpected("a key")
		}
		p.skipSpaces()
		if p.pos < len(p.s) && p.s[p.pos] == '.' {
			p.pos++
			continue
		}
		return keys
	}
}

// header reads [table] and [[array of tables]] and makes it the current table.
func (p *tomlParser) header() {
	p.pos++
	array := false
	if p.pos < len(p.s) && p.s[p.pos] == '[' {
		array = true
		p.pos++
	}
	keys := p.keyPath()
	p.skipSpaces()
	for range 1 + b2i(array) {
		if p.pos >= len(p.s) || p.s[p.pos] != ']' {
			p.unexpected("\"]\"")
		}
		p.pos++
	}
	t := p.root
	for _, k := range keys[:len(keys)-1] {
		t = p.step(t, k, true)
	}
	last := keys[len(keys)-1]
	child := t.Get(last.name)
	if array {
		var list *jsontree.Value
		switch {
		case child == nil:
			list = jsontree.NewArray()
			p.tables[list] = true
			t.Set(last.name, list)
		case child.Kind == jsontree.Array && p.tables[child]:
			list = child
		default:
			fail(last.pos, "The key %s is already defined, and it is not an array of tables", jsontree.Quote(last.name))
		}
		item := jsontree.NewObject()
		p.kinds[item] = tableHeader
		list.Items = append(list.Items, item)
		p.cur = item
		return
	}
	switch {
	case child == nil:
		child = jsontree.NewObject()
		p.kinds[child] = tableHeader
		t.Set(last.name, child)
	case child.Kind == jsontree.Object && p.kinds[child] == tablePath:
		p.kinds[child] = tableHeader
	case child.Kind == jsontree.Object:
		fail(last.pos, "The table %s is defined twice", jsontree.Quote(last.name))
	default:
		fail(last.pos, "The key %s is already defined, and it is not a table", jsontree.Quote(last.name))
	}
	p.cur = child
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// step goes into the table a key of a path names, making it if it is not
// there. The last table of an array of tables is the one that is entered.
func (p *tomlParser) step(t *jsontree.Value, k tomlKey, header bool) *jsontree.Value {
	child := t.Get(k.name)
	switch {
	case child == nil:
		child = jsontree.NewObject()
		if header {
			p.kinds[child] = tablePath
		} else {
			p.kinds[child] = tableDotted
		}
		t.Set(k.name, child)
		return child
	case child.Kind == jsontree.Array && p.tables[child] && header:
		return child.Items[len(child.Items)-1]
	case child.Kind == jsontree.Object:
		kind := p.kinds[child]
		if kind == tableInline || !header && kind == tableHeader {
			fail(k.pos, "The table %s cannot be extended here: it is already defined", jsontree.Quote(k.name))
		}
		return child
	}
	fail(k.pos, "The key %s is already defined, and it is not a table", jsontree.Quote(k.name))
	return nil
}

// place sets the value at the path of keys, relative to a table.
func (p *tomlParser) place(t *jsontree.Value, keys []tomlKey, val *jsontree.Value) {
	for _, k := range keys[:len(keys)-1] {
		t = p.step(t, k, false)
	}
	last := keys[len(keys)-1]
	if t.Get(last.name) != nil {
		fail(last.pos, "The key %s is defined twice", jsontree.Quote(last.name))
	}
	t.Set(last.name, val)
}

// value reads the value of a key.
func (p *tomlParser) value(depth int) *jsontree.Value {
	if depth > MaxDepth {
		fail(p.pos, "The document is nested too deeply")
	}
	if p.pos >= len(p.s) || p.s[p.pos] == '\n' {
		p.unexpected("a value")
	}
	switch c := p.s[p.pos]; c {
	case '"':
		if hasPrefixAt(p.s, p.pos, `"""`) {
			return jsontree.NewString(p.multilineBasic())
		}
		return jsontree.NewString(p.basicString())
	case '\'':
		if hasPrefixAt(p.s, p.pos, "'''") {
			return jsontree.NewString(p.multilineLiteral())
		}
		return jsontree.NewString(p.literalString())
	case '[':
		return p.array(depth)
	case '{':
		return p.inlineTable(depth)
	}
	start := p.pos
	if end := p.datetime(); end > start {
		p.pos = end
		return jsontree.NewDateTime(p.s[start:end])
	}
	for p.pos < len(p.s) && strings.IndexByte(" \t\n,]}#", p.s[p.pos]) < 0 {
		p.pos++
	}
	token := p.s[start:p.pos]
	if token == "" {
		p.unexpected("a value")
	}
	switch token {
	case "true", "false":
		return jsontree.NewBool(token == "true")
	case "inf", "+inf", "-inf", "nan", "+nan", "-nan":
		fail(start, "%s cannot be converted: JSON has no infinity or NaN", jsontree.Quote(token))
	}
	raw, ok := tomlNumber(token)
	if !ok {
		hint := ""
		if c := token[0]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			hint = ": text must be in quotes"
		}
		fail(start, "Invalid value %s%s", jsontree.Quote(token), hint)
	}
	return jsontree.NewNumber(raw)
}

// digitsFrom reads digits with single underscores between them, as far as
// they go, and returns the end and the digits without the underscores. An
// empty result means there were none, or the underscores were misplaced.
func digitsFrom(s string, i int, valid func(byte) bool) (int, string) {
	start := i
	var b strings.Builder
	for i < len(s) {
		switch {
		case valid(s[i]):
			b.WriteByte(s[i])
			i++
		case s[i] == '_' && i > start && valid(s[i-1]) && i+1 < len(s) && valid(s[i+1]):
			i++
		default:
			return i, b.String()
		}
	}
	return i, b.String()
}

// tomlNumber reads an integer in any of TOML's bases, or a float, and returns
// it as a decimal JSON number.
func tomlNumber(token string) (string, bool) {
	if len(token) > 2 && token[0] == '0' && (token[1] == 'x' || token[1] == 'o' || token[1] == 'b') {
		base, valid := 16, isHexDigit
		switch token[1] {
		case 'o':
			base, valid = 8, func(c byte) bool { return c >= '0' && c <= '7' }
		case 'b':
			base, valid = 2, func(c byte) bool { return c == '0' || c == '1' }
		}
		end, digits := digitsFrom(token, 2, valid)
		if end != len(token) || digits == "" {
			return "", false
		}
		n, ok := new(big.Int).SetString(digits, base)
		if !ok {
			return "", false
		}
		return n.String(), true
	}
	i := 0
	sign := ""
	switch token[0] {
	case '-':
		sign = "-"
		i++
	case '+':
		i++
	}
	end, intPart := digitsFrom(token, i, isDigitByte)
	if intPart == "" || len(intPart) > 1 && intPart[0] == '0' {
		return "", false
	}
	i = end
	raw := sign + intPart
	if i < len(token) && token[i] == '.' {
		end, frac := digitsFrom(token, i+1, isDigitByte)
		if frac == "" {
			return "", false
		}
		raw += "." + frac
		i = end
	}
	if i < len(token) && (token[i] == 'e' || token[i] == 'E') {
		j := i + 1
		expSign := ""
		if j < len(token) && (token[j] == '+' || token[j] == '-') {
			expSign = token[j : j+1]
			j++
		}
		end, exp := digitsFrom(token, j, isDigitByte)
		if exp == "" {
			return "", false
		}
		raw += token[i:i+1] + expSign + exp
		i = end
	}
	return raw, i == len(token)
}

// datetime returns the end of the date, time or date and time that starts at
// the position, or the position itself when there is none. It fails when
// what looks like one is not.
func (p *tomlParser) datetime() int {
	s := p.s
	start := p.pos
	digits := func(at, n int) bool {
		for k := range n {
			if at+k >= len(s) || !isDigitByte(s[at+k]) {
				return false
			}
		}
		return true
	}
	num := func(at, n int) int {
		v := 0
		for k := range n {
			v = v*10 + int(s[at+k]-'0')
		}
		return v
	}
	bad := func() {
		end := start
		for end < len(s) && strings.IndexByte(",]}#\n", s[end]) < 0 {
			end++
		}
		fail(start, "Invalid date or time %s", jsontree.Quote(strings.TrimRight(s[start:end], " \t")))
	}
	i := start
	hasDate := digits(i, 4) && i+4 < len(s) && s[i+4] == '-'
	hasTime := digits(i, 2) && i+2 < len(s) && s[i+2] == ':'
	if !hasDate && !hasTime {
		return start
	}
	if hasDate {
		if !digits(i, 4) || !digits(i+5, 2) || !digits(i+8, 2) || i+7 >= len(s) || s[i+4] != '-' || s[i+7] != '-' {
			bad()
		}
		year, month, day := num(i, 4), num(i+5, 2), num(i+8, 2)
		dim := []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			dim[1] = 29
		}
		if month < 1 || month > 12 || day < 1 || day > dim[month-1] {
			bad()
		}
		i += 10
		if i >= len(s) || s[i] != 'T' && s[i] != 't' && (s[i] != ' ' || !digits(i+1, 2) || i+3 >= len(s) || s[i+3] != ':') {
			return i
		}
		i++
	}
	if !digits(i, 2) || !digits(i+3, 2) || !digits(i+6, 2) || i+5 >= len(s) || s[i+2] != ':' || s[i+5] != ':' {
		bad()
	}
	if num(i, 2) > 23 || num(i+3, 2) > 59 || num(i+6, 2) > 60 {
		bad()
	}
	i += 8
	if i < len(s) && s[i] == '.' {
		j := i + 1
		for j < len(s) && isDigitByte(s[j]) {
			j++
		}
		if j == i+1 {
			bad()
		}
		i = j
	}
	if hasDate && i < len(s) {
		switch s[i] {
		case 'Z', 'z':
			i++
		case '+', '-':
			if !digits(i+1, 2) || !digits(i+4, 2) || i+3 >= len(s) || s[i+3] != ':' || num(i+1, 2) > 23 || num(i+4, 2) > 59 {
				bad()
			}
			i += 6
		}
	}
	if i < len(s) && strings.IndexByte(" \t\n,]}#", s[i]) < 0 {
		bad()
	}
	return i
}

// array reads [ ... ], which may span lines and hold comments.
func (p *tomlParser) array(depth int) *jsontree.Value {
	p.pos++
	list := jsontree.NewArray()
	for {
		p.skipLines()
		if p.pos < len(p.s) && p.s[p.pos] == ']' {
			p.pos++
			return list
		}
		list.Items = append(list.Items, p.value(depth+1))
		p.skipLines()
		switch {
		case p.pos < len(p.s) && p.s[p.pos] == ',':
			p.pos++
		case p.pos < len(p.s) && p.s[p.pos] == ']':
		default:
			p.unexpected("\",\" or \"]\"")
		}
	}
}

// inlineTable reads { a = 1, b = 2 }, which stays on one line.
func (p *tomlParser) inlineTable(depth int) *jsontree.Value {
	p.pos++
	obj := jsontree.NewObject()
	p.kinds[obj] = tableDotted
	p.skipSpaces()
	if p.pos < len(p.s) && p.s[p.pos] == '}' {
		p.pos++
		p.kinds[obj] = tableInline
		return obj
	}
	for {
		if p.pos < len(p.s) && p.s[p.pos] == '\n' {
			fail(p.pos, "An inline table must be written on one line")
		}
		keys := p.keyPath()
		p.equals()
		p.place(obj, keys, p.value(depth+1))
		p.skipSpaces()
		switch {
		case p.pos < len(p.s) && p.s[p.pos] == ',':
			p.pos++
		case p.pos < len(p.s) && p.s[p.pos] == '}':
			p.pos++
			p.kinds[obj] = tableInline
			return obj
		case p.pos < len(p.s) && p.s[p.pos] == '\n':
			fail(p.pos, "An inline table must be written on one line")
		default:
			p.unexpected("\",\" or \"}\"")
		}
	}
}

// escape reads the escape at the position, which is a backslash, and returns
// what it stands for.
func (p *tomlParser) escape() string {
	s := p.s
	if p.pos+1 >= len(s) {
		fail(p.pos, "Unknown escape at the end of the input")
	}
	e := s[p.pos+1]
	if i := strings.IndexByte("btnfr\"\\", e); i >= 0 {
		p.pos += 2
		return []string{"\b", "\t", "\n", "\f", "\r", "\"", "\\"}[i]
	}
	width := 0
	switch e {
	case 'u':
		width = 4
	case 'U':
		width = 8
	}
	if width == 0 {
		fail(p.pos, "Unknown escape %s", jsontree.Quote("\\"+at(s, p.pos+1)))
	}
	code := 0
	for k := range width {
		if p.pos+2+k >= len(s) || !isHexDigit(s[p.pos+2+k]) {
			fail(p.pos, "An escape %s needs %d hexadecimal digits", "\\"+string(e), width)
		}
		code = code*16 + hexValue(s[p.pos+2+k])
	}
	if code > 0x10ffff || code >= 0xd800 && code <= 0xdfff {
		fail(p.pos, "The escape %s is not a valid character", s[p.pos:p.pos+2+width])
	}
	p.pos += 2 + width
	return string(rune(code))
}

// control refuses a character that a string cannot hold as it is.
func (p *tomlParser) control(newlines bool) {
	c := p.s[p.pos]
	if c < 0x20 && c != '\t' && (c != '\n' || !newlines) || c == 0x7f {
		fail(p.pos, "%s must be written as an escape", show(p.s, p.pos))
	}
}

func (p *tomlParser) basicString() string {
	start := p.pos
	p.pos++
	var b strings.Builder
	for {
		if p.pos >= len(p.s) || p.s[p.pos] == '\n' {
			fail(start, "The string is not closed on this line (use \"\"\" for a string that spans lines)")
		}
		switch p.s[p.pos] {
		case '"':
			p.pos++
			return b.String()
		case '\\':
			b.WriteString(p.escape())
		default:
			p.control(false)
			size := len(at(p.s, p.pos))
			b.WriteString(p.s[p.pos : p.pos+size])
			p.pos += size
		}
	}
}

func (p *tomlParser) literalString() string {
	start := p.pos
	p.pos++
	from := p.pos
	for {
		if p.pos >= len(p.s) || p.s[p.pos] == '\n' {
			fail(start, "The string is not closed on this line (use ''' for a string that spans lines)")
		}
		if p.s[p.pos] == '\'' {
			p.pos++
			return p.s[from : p.pos-1]
		}
		p.control(false)
		p.pos += len(at(p.s, p.pos))
	}
}

// quoteRun counts the quotes in a row that start at the position.
func (p *tomlParser) quoteRun(q byte) int {
	n := 0
	for p.pos+n < len(p.s) && p.s[p.pos+n] == q {
		n++
	}
	return n
}

func (p *tomlParser) multilineBasic() string {
	start := p.pos
	p.pos += 3
	if p.pos < len(p.s) && p.s[p.pos] == '\n' {
		p.pos++
	}
	var b strings.Builder
	for {
		if p.pos >= len(p.s) {
			fail(start, "The string is not closed: it needs a closing \"\"\"")
		}
		switch p.s[p.pos] {
		case '"':
			n := p.quoteRun('"')
			if n > 5 {
				fail(p.pos+5, "Too many quotes in a row")
			}
			if n < 3 {
				b.WriteString(strings.Repeat("\"", n))
				p.pos += n
				continue
			}
			b.WriteString(strings.Repeat("\"", n-3))
			p.pos += n
			return b.String()
		case '\\':
			j := p.pos + 1
			for j < len(p.s) && isYAMLSpace(p.s[j]) {
				j++
			}
			if j < len(p.s) && p.s[j] == '\n' {
				for j < len(p.s) && (isYAMLSpace(p.s[j]) || p.s[j] == '\n') {
					j++
				}
				p.pos = j
				continue
			}
			b.WriteString(p.escape())
		default:
			p.control(true)
			size := len(at(p.s, p.pos))
			b.WriteString(p.s[p.pos : p.pos+size])
			p.pos += size
		}
	}
}

func (p *tomlParser) multilineLiteral() string {
	start := p.pos
	p.pos += 3
	if p.pos < len(p.s) && p.s[p.pos] == '\n' {
		p.pos++
	}
	var b strings.Builder
	for {
		if p.pos >= len(p.s) {
			fail(start, "The string is not closed: it needs a closing '''")
		}
		if p.s[p.pos] == '\'' {
			n := p.quoteRun('\'')
			if n > 5 {
				fail(p.pos+5, "Too many quotes in a row")
			}
			if n < 3 {
				b.WriteString(strings.Repeat("'", n))
				p.pos += n
				continue
			}
			b.WriteString(strings.Repeat("'", n-3))
			p.pos += n
			return b.String()
		}
		p.control(true)
		size := len(at(p.s, p.pos))
		b.WriteString(p.s[p.pos : p.pos+size])
		p.pos += size
	}
}

// --- Writing ------------------------------------------------------------------

// describe names the kind of a value for a message.
func describe(v *jsontree.Value) string {
	switch v.Kind {
	case jsontree.Array:
		return "an array"
	case jsontree.String:
		return "a string"
	case jsontree.Number:
		return "a number"
	case jsontree.Bool:
		return "a boolean"
	case jsontree.DateTime:
		return "a date"
	case jsontree.Object:
		return "an object"
	}
	return "null"
}

func writeTOML(v *jsontree.Value, pretty bool) string {
	if v.Kind != jsontree.Object {
		cannot("TOML needs an object at the top, but this document is %s", describe(v))
	}
	w := &tomlWriter{}
	if !pretty {
		for _, m := range v.Members {
			w.b.WriteString(tomlKeyText(m.Key) + " = " + tomlInline(m.Value, tomlPath("", m.Key)) + "\n")
		}
		return w.b.String()
	}
	w.table(nil, v, "", false)
	return w.b.String()
}

type tomlWriter struct {
	b       strings.Builder
	started bool
}

// tomlPath extends the path of a value, for the messages.
func tomlPath(path, key string) string {
	if path == "" {
		return tomlKeyText(key)
	}
	return path + "." + tomlKeyText(key)
}

func isTable(v *jsontree.Value) bool {
	return v.Kind == jsontree.Object && len(v.Members) > 0
}

func isTableArray(v *jsontree.Value) bool {
	if v.Kind != jsontree.Array || len(v.Items) == 0 {
		return false
	}
	for _, item := range v.Items {
		if item.Kind != jsontree.Object {
			return false
		}
	}
	return true
}

// table writes a table: its plain members first, then its sub-tables, which
// TOML needs to come after. path is the name of the table with its dots.
func (w *tomlWriter) table(names []string, obj *jsontree.Value, path string, arrayItem bool) {
	var direct, nested []jsontree.Member
	for _, m := range obj.Members {
		if isTable(m.Value) || isTableArray(m.Value) {
			nested = append(nested, m)
		} else {
			direct = append(direct, m)
		}
	}
	if len(names) > 0 && (len(direct) > 0 || arrayItem) {
		if w.started {
			w.b.WriteByte('\n')
		}
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = tomlKeyText(n)
		}
		if arrayItem {
			w.b.WriteString("[[" + strings.Join(parts, ".") + "]]\n")
		} else {
			w.b.WriteString("[" + strings.Join(parts, ".") + "]\n")
		}
	}
	for _, m := range direct {
		w.b.WriteString(tomlKeyText(m.Key) + " = " + tomlInline(m.Value, tomlPath(path, m.Key)) + "\n")
		w.started = true
	}
	for _, m := range nested {
		child := append(append([]string{}, names...), m.Key)
		childPath := tomlPath(path, m.Key)
		if m.Value.Kind == jsontree.Object {
			w.table(child, m.Value, childPath, false)
			continue
		}
		for i, item := range m.Value.Items {
			w.table(child, item, fmt.Sprintf("%s[%d]", childPath, i), true)
		}
	}
	if len(names) > 0 {
		w.started = true
	}
}

// tomlKeyText writes a key, in quotes when it is not a bare key.
func tomlKeyText(k string) string {
	if k == "" {
		return `""`
	}
	for i := range len(k) {
		if !isBareKey(k[i]) {
			return tomlQuote(k)
		}
	}
	return k
}

// tomlQuote writes a string as a basic string.
func tomlQuote(s string) string {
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
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// tomlInline writes a value on one line.
func tomlInline(v *jsontree.Value, path string) string {
	switch v.Kind {
	case jsontree.Null:
		cannot("TOML has no null, and %s is null: remove it or give it a value", jsontree.Quote(path))
	case jsontree.Bool, jsontree.Number, jsontree.DateTime:
		return v.Raw
	case jsontree.String:
		return tomlQuote(v.Str)
	case jsontree.Array:
		parts := make([]string, len(v.Items))
		for i, item := range v.Items {
			parts[i] = tomlInline(item, fmt.Sprintf("%s[%d]", path, i))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	parts := make([]string, len(v.Members))
	for i, m := range v.Members {
		parts[i] = tomlKeyText(m.Key) + " = " + tomlInline(m.Value, tomlPath(path, m.Key))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}
