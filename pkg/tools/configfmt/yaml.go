package configfmt

import (
	"fmt"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// yamlLine is a line of the document. indent is where its content starts: the
// number of spaces in front of it, or the position after a "- " that has been
// read, so that "- key: value" continues as a mapping at that position.
type yamlLine struct {
	start  int
	text   string
	indent int
}

type yamlParser struct {
	text  string
	lines []yamlLine
	li    int
}

func isYAMLSpace(c byte) bool { return c == ' ' || c == '\t' }

func newYAMLParser(text string) *yamlParser {
	p := &yamlParser{text: text}
	start := 0
	for line := range strings.SplitSeq(text, "\n") {
		indent := 0
		for indent < len(line) && line[indent] == ' ' {
			indent++
		}
		p.lines = append(p.lines, yamlLine{start, line, indent})
		start += len(line) + 1
	}
	return p
}

// content is the part of the line that has not been read yet.
func (p *yamlParser) content(li int) string {
	l := p.lines[li]
	return l.text[l.indent:]
}

// pos is the position in the text of a column of a line.
func (p *yamlParser) pos(li, col int) int { return p.lines[li].start + col }

// skipBlank passes lines that hold nothing, or only a comment.
func (p *yamlParser) skipBlank() {
	for p.li < len(p.lines) {
		c := p.content(p.li)
		if !isBlank(c) && c[0] != '#' {
			return
		}
		p.li++
	}
}

// current passes blank lines and returns the line the next node starts on, or
// false at the end of the document.
func (p *yamlParser) current() (yamlLine, bool) {
	p.skipBlank()
	if p.li >= len(p.lines) {
		return yamlLine{}, false
	}
	l := p.lines[p.li]
	if l.text[l.indent] == '\t' {
		fail(p.pos(p.li, l.indent), "Tabs cannot be used to indent YAML: use spaces")
	}
	return l, true
}

func isSeqEntry(c string) bool {
	return c[0] == '-' && (len(c) == 1 || isYAMLSpace(c[1]))
}

func (p *yamlParser) enter(pos, depth int) {
	if depth > MaxDepth {
		fail(pos, "The document is nested too deeply")
	}
}

// indicator refuses the parts of YAML that this converter does not read.
func (p *yamlParser) indicator(pos int) {
	switch p.text[pos] {
	case '&':
		fail(pos, "Anchors (&) are not supported: write the value out in full")
	case '*':
		fail(pos, "Aliases (*) are not supported: write the value out in full")
	case '!':
		fail(pos, "Tags (!) are not supported: remove the tag")
	case '@', '`':
		fail(pos, "%s is reserved by YAML and cannot start a value: put the text in quotes", show(p.text, pos))
	case '%':
		if pos == 0 || p.text[pos-1] == '\n' {
			fail(pos, "Directives (%%) are not supported")
		}
	}
}

// parseYAML reads a YAML document.
func parseYAML(text string) *jsontree.Value {
	p := newYAMLParser(text)
	if l, ok := p.current(); ok {
		c := p.content(p.li)
		if l.indent == 0 && c[0] == '%' {
			fail(p.pos(p.li, 0), "Directives (%%) are not supported")
		}
		if isDocStart(c) && l.indent == 0 {
			j := 3
			for j < len(c) && isYAMLSpace(c[j]) {
				j++
			}
			if j == len(c) || c[j] == '#' {
				p.li++
			} else {
				p.lines[p.li].indent = j
			}
		}
	}
	root := p.block(-1, 0)
	if l, ok := p.current(); ok {
		c := p.content(p.li)
		switch {
		case l.indent == 0 && isDocStart(c):
			fail(p.pos(p.li, 0), "Only one document is supported: remove everything after the first \"---\"")
		case l.indent == 0 && c == "...":
			// The end of the document.
		default:
			fail(p.pos(p.li, l.indent), "Unexpected content: its indentation does not match the lines above")
		}
	}
	return root
}

// isMarker says that the line is a document marker ("---" or "..."), which
// ends the collection being read.
func isMarker(l yamlLine, c string) bool {
	return l.indent == 0 && (isDocStart(c) || c == "...")
}

func isDocStart(c string) bool {
	return strings.HasPrefix(c, "---") && (len(c) == 3 || isYAMLSpace(c[3]))
}

// block reads the node that starts on the current line, where parent is the
// indentation of the node that holds it.
func (p *yamlParser) block(parent, depth int) *jsontree.Value {
	l, ok := p.current()
	if !ok {
		return jsontree.NewNull()
	}
	p.enter(p.pos(p.li, l.indent), depth)
	c := p.content(p.li)
	if isSeqEntry(c) {
		return p.sequence(l.indent, depth)
	}
	if _, _, isKey := p.mappingKey(p.li, l.indent); isKey {
		return p.mapping(l.indent, depth)
	}
	return p.inline(p.li, l.indent, parent, depth)
}

// sequence reads the entries of a block sequence at the indentation.
func (p *yamlParser) sequence(ind, depth int) *jsontree.Value {
	list := jsontree.NewArray()
	for {
		l, ok := p.current()
		if !ok || l.indent < ind {
			break
		}
		if l.indent > ind {
			fail(p.pos(p.li, l.indent), "Unexpected indentation")
		}
		c := p.content(p.li)
		if !isSeqEntry(c) {
			break
		}
		j := l.indent + 1
		for j < len(l.text) && isYAMLSpace(l.text[j]) {
			j++
		}
		var item *jsontree.Value
		if j == len(l.text) || l.text[j] == '#' {
			p.li++
			if next, has := p.current(); has && next.indent > ind {
				item = p.block(ind, depth+1)
			} else {
				item = jsontree.NewNull()
			}
		} else {
			p.lines[p.li].indent = j
			item = p.block(ind, depth+1)
		}
		list.Items = append(list.Items, item)
	}
	return list
}

// mapping reads the pairs of a block mapping at the indentation.
func (p *yamlParser) mapping(ind, depth int) *jsontree.Value {
	obj := jsontree.NewObject()
	for {
		l, ok := p.current()
		if !ok || l.indent < ind {
			break
		}
		if l.indent > ind {
			fail(p.pos(p.li, l.indent), "Unexpected indentation")
		}
		if c := p.content(p.li); isSeqEntry(c) || isMarker(l, c) {
			break
		}
		keyPos := p.pos(p.li, l.indent)
		key, after, isKey := p.mappingKey(p.li, l.indent)
		if !isKey {
			fail(keyPos, "Expected \"key: value\" here, but found %s", show(p.text, keyPos))
		}
		if obj.Get(key) != nil {
			fail(keyPos, "The key %s is used twice", jsontree.Quote(key))
		}
		j := after
		for j < len(l.text) && isYAMLSpace(l.text[j]) {
			j++
		}
		var val *jsontree.Value
		if j == len(l.text) || l.text[j] == '#' {
			p.li++
			next, has := p.current()
			switch {
			case has && next.indent > ind:
				val = p.block(ind, depth+1)
			case has && next.indent == ind && isSeqEntry(p.content(p.li)):
				val = p.sequence(ind, depth+1)
			default:
				val = jsontree.NewNull()
			}
		} else {
			val = p.inline(p.li, j, ind, depth+1)
		}
		obj.Set(key, val)
	}
	return obj
}

// mappingKey reads the key a line starts with at the column. It returns the
// key and the column after its colon, or false when the line is not a
// "key: value" pair.
func (p *yamlParser) mappingKey(li, col int) (key string, after int, ok bool) {
	l := p.lines[li]
	s := l.text
	abs := p.pos(li, col)
	switch c := s[col]; c {
	case '"', '\'':
		var end int
		if c == '"' {
			key, end = p.doubleQuoted(abs)
		} else {
			key, end = p.singleQuoted(abs)
		}
		j := end - l.start
		for j < len(s) && isYAMLSpace(s[j]) {
			j++
		}
		if j < len(s) && s[j] == ':' && (j+1 == len(s) || isYAMLSpace(s[j+1]) || c == '"') {
			return key, j + 1, true
		}
		return "", 0, false
	case '[', '{':
		return "", 0, false
	case '?':
		if len(s) == col+1 || isYAMLSpace(s[col+1]) {
			fail(abs, "Complex keys (\"? \") are not supported: write the key as a plain or quoted string")
		}
	case '#':
		return "", 0, false
	case '&', '*', '!', '@', '`', '%':
		p.indicator(abs)
	}
	for j := col; j < len(s); j++ {
		if s[j] == '#' && j > col && isYAMLSpace(s[j-1]) {
			return "", 0, false
		}
		if s[j] == ':' && (j+1 == len(s) || isYAMLSpace(s[j+1])) {
			k := strings.TrimRight(s[col:j], " \t")
			if k == "" {
				fail(abs, "A key cannot be empty: put an empty key in quotes")
			}
			return k, j + 1, true
		}
	}
	return "", 0, false
}

// inline reads a value that starts at the column of a line, and moves to the
// line after it.
func (p *yamlParser) inline(li, col, parent, depth int) *jsontree.Value {
	l := p.lines[li]
	abs := p.pos(li, col)
	s := l.text
	p.enter(abs, depth)
	switch s[col] {
	case '|', '>':
		return p.blockScalar(li, col, parent)
	case '[', '{':
		f := &yamlFlow{p: p, pos: abs}
		v := f.value(depth)
		p.finish(f.pos)
		return v
	case '"', '\'':
		var str string
		var end int
		if s[col] == '"' {
			str, end = p.doubleQuoted(abs)
		} else {
			str, end = p.singleQuoted(abs)
		}
		p.finish(end)
		return jsontree.NewString(str)
	case '&', '*', '!', '@', '`', '%':
		p.indicator(abs)
	}
	end := len(s)
	for j := col; j < len(s); j++ {
		if s[j] == '#' && j > col && isYAMLSpace(s[j-1]) {
			end = j
			break
		}
	}
	word := strings.TrimRight(s[col:end], " \t")
	if isSeqEntry(word) {
		fail(abs, "Block sequence entries are not allowed here: put the list on its own lines")
	}
	for j := range len(word) {
		if word[j] == ':' && (j+1 == len(word) || isYAMLSpace(word[j+1])) {
			fail(abs+j, "Mapping values are not allowed here: put a key on its own line or quote the text")
		}
	}
	p.li = li + 1
	return resolvePlain(word)
}

// finish checks that nothing but a comment follows a value that ended at the
// position, and moves to the line after it.
func (p *yamlParser) finish(pos int) {
	m := p.li
	for m+1 < len(p.lines) && p.lines[m+1].start <= pos {
		m++
	}
	s := p.lines[m].text
	j := pos - p.lines[m].start
	spaced := false
	for j < len(s) && isYAMLSpace(s[j]) {
		j++
		spaced = true
	}
	if j < len(s) && (s[j] != '#' || !spaced) {
		fail(p.pos(m, j), "Unexpected %s after the end of the value", show(p.text, p.pos(m, j)))
	}
	p.li = m + 1
}

// doubleQuoted reads a double-quoted string that starts at the position. It
// returns the text and the position after the closing quote.
func (p *yamlParser) doubleQuoted(pos int) (string, int) {
	s := p.text
	var b strings.Builder
	i := pos + 1
	for {
		if i >= len(s) || s[i] == '\n' {
			fail(pos, "The quoted text is not closed on this line (quoted text cannot span lines)")
		}
		switch s[i] {
		case '"':
			return b.String(), i + 1
		case '\\':
			if i+1 >= len(s) || s[i+1] == '\n' {
				fail(i, "Unknown escape at the end of the line")
			}
			e := s[i+1]
			simple := strings.IndexByte("0abtnvfre \"/\\N_LP", e)
			if simple >= 0 {
				b.WriteString([]string{"\x00", "\a", "\b", "\t", "\n", "\v", "\f", "\r", "\x1b", " ", "\"", "/", "\\", "\u0085", "\u00a0", "\u2028", "\u2029"}[simple])
				i += 2
				continue
			}
			width := 0
			switch e {
			case 'x':
				width = 2
			case 'u':
				width = 4
			case 'U':
				width = 8
			}
			if width == 0 {
				fail(i, "Unknown escape %s", jsontree.Quote("\\"+at(s, i+1)))
			}
			code := 0
			for k := range width {
				if i+2+k >= len(s) || !isHexDigit(s[i+2+k]) {
					fail(i, "An escape %s needs %d hexadecimal digits", "\\"+string(e), width)
				}
				code = code*16 + hexValue(s[i+2+k])
			}
			if code > 0x10ffff || code >= 0xd800 && code <= 0xdfff {
				fail(i, "The escape %s is not a valid character", s[i:i+2+width])
			}
			b.WriteRune(rune(code))
			i += 2 + width
		default:
			size := len(at(s, i))
			b.WriteString(s[i : i+size])
			i += size
		}
	}
}

// singleQuoted reads a single-quoted string that starts at the position.
func (p *yamlParser) singleQuoted(pos int) (string, int) {
	s := p.text
	var b strings.Builder
	i := pos + 1
	for {
		if i >= len(s) || s[i] == '\n' {
			fail(pos, "The quoted text is not closed on this line (quoted text cannot span lines)")
		}
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				b.WriteByte('\'')
				i += 2
				continue
			}
			return b.String(), i + 1
		}
		size := len(at(s, i))
		b.WriteString(s[i : i+size])
		i += size
	}
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func hexValue(c byte) int {
	switch {
	case c >= 'a':
		return int(c-'a') + 10
	case c >= 'A':
		return int(c-'A') + 10
	}
	return int(c - '0')
}

// blockScalar reads a literal (|) or folded (>) scalar whose header is at the
// column of the line, and moves past its lines.
func (p *yamlParser) blockScalar(li, col, parent int) *jsontree.Value {
	s := p.lines[li].text
	folded := s[col] == '>'
	chomp := byte('c')
	i := col + 1
	for i < len(s) && !isYAMLSpace(s[i]) {
		switch c := s[i]; {
		case c == '-' || c == '+':
			if chomp != 'c' {
				fail(p.pos(li, i), "A block scalar can have only one of \"-\" and \"+\"")
			}
			chomp = c
		case c >= '1' && c <= '9':
			fail(p.pos(li, i), "Indentation indicators on block scalars are not supported: remove the digit")
		default:
			fail(p.pos(li, i), "Unexpected %s in the header of a block scalar", show(p.text, p.pos(li, i)))
		}
		i++
	}
	for i < len(s) && isYAMLSpace(s[i]) {
		i++
	}
	if i < len(s) && s[i] != '#' {
		fail(p.pos(li, i), "Unexpected %s after the header of a block scalar", show(p.text, p.pos(li, i)))
	}

	// The indentation of the first line that holds something is the
	// indentation of them all.
	first := -1
	for m := li + 1; m < len(p.lines); m++ {
		if strings.Trim(p.lines[m].text, " ") != "" {
			first = p.lines[m].indent
			break
		}
	}
	var rows []string
	m := li + 1
	if first > parent {
		for ; m < len(p.lines); m++ {
			line := p.lines[m].text
			blank := strings.Trim(line, " ") == ""
			if !blank && p.lines[m].indent < first {
				break
			}
			if blank && len(line) <= first {
				rows = append(rows, "")
			} else {
				rows = append(rows, line[first:])
			}
		}
	} else {
		for ; m < len(p.lines) && strings.Trim(p.lines[m].text, " ") == ""; m++ {
			rows = append(rows, "")
		}
	}
	p.li = m
	trailing := 0
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
		trailing++
	}
	if len(rows) == 0 {
		if chomp == '+' {
			return jsontree.NewString(strings.Repeat("\n", trailing))
		}
		return jsontree.NewString("")
	}
	body := ""
	if folded {
		prevText, prevMore, blanks := false, false, 0
		for _, row := range rows {
			if row == "" {
				blanks++
				continue
			}
			more := isYAMLSpace(row[0])
			switch {
			case !prevText:
				body += strings.Repeat("\n", blanks)
			case !more && !prevMore && blanks == 0:
				body += " "
			case !more && !prevMore:
				body += strings.Repeat("\n", blanks)
			default:
				body += strings.Repeat("\n", blanks+1)
			}
			body += row
			prevText, prevMore, blanks = true, more, 0
		}
	} else {
		body = strings.Join(rows, "\n")
	}
	switch chomp {
	case 'c':
		body += "\n"
	case '+':
		body += "\n" + strings.Repeat("\n", trailing)
	}
	return jsontree.NewString(body)
}

// yamlFlow reads flow collections ([a, b] and {a: b}), which may span lines.
type yamlFlow struct {
	p   *yamlParser
	pos int
}

func (f *yamlFlow) ws() {
	s := f.p.text
	for f.pos < len(s) {
		c := s[f.pos]
		switch {
		case c == ' ' || c == '\t' || c == '\n':
			f.pos++
		case c == '#' && (f.pos == 0 || s[f.pos-1] == ' ' || s[f.pos-1] == '\t' || s[f.pos-1] == '\n'):
			for f.pos < len(s) && s[f.pos] != '\n' {
				f.pos++
			}
		default:
			return
		}
	}
}

func (f *yamlFlow) unexpected(expect string) {
	fail(f.pos, "Unexpected %s, expected %s", show(f.p.text, f.pos), expect)
}

func (f *yamlFlow) value(depth int) *jsontree.Value {
	s := f.p.text
	f.ws()
	f.p.enter(f.pos, depth)
	if f.pos >= len(s) {
		f.unexpected("a value")
	}
	switch s[f.pos] {
	case '[':
		f.pos++
		list := jsontree.NewArray()
		for {
			f.ws()
			if f.pos < len(s) && s[f.pos] == ']' {
				f.pos++
				return list
			}
			list.Items = append(list.Items, f.value(depth+1))
			f.ws()
			switch {
			case f.pos < len(s) && s[f.pos] == ',':
				f.pos++
			case f.pos < len(s) && s[f.pos] == ']':
			default:
				f.unexpected("\",\" or \"]\"")
			}
		}
	case '{':
		f.pos++
		obj := jsontree.NewObject()
		for {
			f.ws()
			if f.pos < len(s) && s[f.pos] == '}' {
				f.pos++
				return obj
			}
			keyPos := f.pos
			var key string
			quoted := false
			switch {
			case f.pos >= len(s):
				f.unexpected("a key")
			case s[f.pos] == '"':
				key, f.pos = f.p.doubleQuoted(f.pos)
				quoted = true
			case s[f.pos] == '\'':
				key, f.pos = f.p.singleQuoted(f.pos)
				quoted = true
			default:
				f.p.indicator(f.pos)
				key = f.plain()
			}
			if obj.Get(key) != nil {
				fail(keyPos, "The key %s is used twice", jsontree.Quote(key))
			}
			f.ws()
			val := jsontree.NewNull()
			if f.pos < len(s) && s[f.pos] == ':' && (quoted || f.colonEnds(f.pos)) {
				f.pos++
				f.ws()
				if f.pos < len(s) && s[f.pos] != ',' && s[f.pos] != '}' {
					val = f.value(depth + 1)
				}
			}
			obj.Set(key, val)
			f.ws()
			switch {
			case f.pos < len(s) && s[f.pos] == ',':
				f.pos++
			case f.pos < len(s) && s[f.pos] == '}':
			default:
				f.unexpected("\",\" or \"}\"")
			}
		}
	case '"':
		str, end := f.p.doubleQuoted(f.pos)
		f.pos = end
		return jsontree.NewString(str)
	case '\'':
		str, end := f.p.singleQuoted(f.pos)
		f.pos = end
		return jsontree.NewString(str)
	}
	f.p.indicator(f.pos)
	return resolvePlain(f.plain())
}

// colonEnds says that the colon at the position ends a plain scalar.
func (f *yamlFlow) colonEnds(i int) bool {
	s := f.p.text
	return i+1 >= len(s) || strings.IndexByte(" \t\n,[]{}", s[i+1]) >= 0
}

// plain reads a plain scalar inside a flow collection.
func (f *yamlFlow) plain() string {
	s := f.p.text
	i := f.pos
	for i < len(s) {
		c := s[i]
		if strings.IndexByte(",[]{}\n", c) >= 0 || c == ':' && f.colonEnds(i) || c == '#' && i > f.pos && isYAMLSpace(s[i-1]) {
			break
		}
		i++
	}
	word := strings.TrimRight(s[f.pos:i], " \t")
	if word == "" {
		f.unexpected("a value")
	}
	f.pos = i
	return word
}

// resolvePlain gives a plain scalar the type the YAML 1.2 core schema gives
// it: null, booleans and decimal numbers; everything else is a string.
func resolvePlain(word string) *jsontree.Value {
	switch word {
	case "", "~", "null", "Null", "NULL":
		return jsontree.NewNull()
	case "true", "True", "TRUE":
		return jsontree.NewBool(true)
	case "false", "False", "FALSE":
		return jsontree.NewBool(false)
	}
	if raw, ok := yamlNumber(word); ok {
		return jsontree.NewNumber(raw)
	}
	return jsontree.NewString(word)
}

func isDigitByte(c byte) bool { return c >= '0' && c <= '9' }

// yamlNumber reads a decimal integer or float and returns it as a JSON
// number. Numbers with leading zeros, and the other notations of YAML
// (0x, 0o, .inf, 1_000), stay strings.
func yamlNumber(s string) (string, bool) {
	i := 0
	sign := ""
	switch s[0] {
	case '-':
		sign = "-"
		i++
	case '+':
		i++
	}
	intStart := i
	for i < len(s) && isDigitByte(s[i]) {
		i++
	}
	intPart := s[intStart:i]
	frac, hasDot := "", false
	if i < len(s) && s[i] == '.' {
		hasDot = true
		i++
		fracStart := i
		for i < len(s) && isDigitByte(s[i]) {
			i++
		}
		frac = s[fracStart:i]
	}
	if intPart == "" && frac == "" {
		return "", false
	}
	exp := ""
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		expSign := ""
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			if s[j] == '-' {
				expSign = "-"
			}
			j++
		}
		digitsStart := j
		for j < len(s) && isDigitByte(s[j]) {
			j++
		}
		if j == digitsStart {
			return "", false
		}
		exp = "e" + expSign + s[digitsStart:j]
		i = j
	}
	if i != len(s) {
		return "", false
	}
	if len(intPart) > 1 && intPart[0] == '0' {
		return "", false
	}
	if intPart == "" {
		intPart = "0"
	}
	raw := sign + intPart
	if hasDot {
		if frac == "" {
			frac = "0"
		}
		raw += "." + frac
	}
	return raw + exp, true
}

// --- Writing ------------------------------------------------------------------

func writeYAML(v *jsontree.Value, pretty bool) string {
	if !pretty {
		return yamlFlowText(v) + "\n"
	}
	var w yamlWriter
	if v.Kind == jsontree.Object && len(v.Members) > 0 || v.Kind == jsontree.Array && len(v.Items) > 0 {
		w.block(v, 0, false)
		return w.b.String()
	}
	return yamlScalar(v, false) + "\n"
}

type yamlWriter struct{ b strings.Builder }

func (w *yamlWriter) pad(n int) {
	w.b.WriteString(strings.Repeat(" ", n))
}

func isContainer(v *jsontree.Value) bool {
	return v.Kind == jsontree.Object && len(v.Members) > 0 || v.Kind == jsontree.Array && len(v.Items) > 0
}

// block writes the members or items of a collection, one to a line, at the
// indentation. With first, the first line is not indented: it follows a "- ".
func (w *yamlWriter) block(v *jsontree.Value, indent int, first bool) {
	if v.Kind == jsontree.Object {
		for i, m := range v.Members {
			if !first || i != 0 {
				w.pad(indent)
			}
			w.b.WriteString(yamlString(m.Key, false) + ":")
			w.after(m.Value, indent)
		}
		return
	}
	for i, item := range v.Items {
		if !first || i != 0 {
			w.pad(indent)
		}
		w.b.WriteString("-")
		if isContainer(item) {
			w.b.WriteByte(' ')
			w.block(item, indent+2, true)
		} else {
			w.after(item, indent)
		}
	}
}

// after writes what follows a "key:" or a "-" that is at the indentation.
func (w *yamlWriter) after(v *jsontree.Value, indent int) {
	switch {
	case isContainer(v):
		w.b.WriteByte('\n')
		w.block(v, indent+2, false)
	case v.Kind == jsontree.String && literalOK(v.Str):
		w.literal(v.Str, indent+2)
	default:
		w.b.WriteString(" " + yamlScalar(v, false) + "\n")
	}
}

// literalOK says that a string can be written as a literal block scalar.
func literalOK(s string) bool {
	if !strings.Contains(s, "\n") || s[0] == ' ' || s[0] == '\t' || s[0] == '\n' {
		return false
	}
	for _, r := range s {
		if r < 0x20 && r != '\n' && r != '\t' || r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x2029 || r == 0xfeff {
			return false
		}
	}
	return true
}

func (w *yamlWriter) literal(s string, indent int) {
	trailing := 0
	for trailing < len(s) && s[len(s)-1-trailing] == '\n' {
		trailing++
	}
	header := "|"
	switch {
	case trailing == 0:
		header = "|-"
	case trailing > 1:
		header = "|+"
	}
	w.b.WriteString(" " + header + "\n")
	for line := range strings.SplitSeq(s[:len(s)-trailing], "\n") {
		if line != "" {
			w.pad(indent)
			w.b.WriteString(line)
		}
		w.b.WriteByte('\n')
	}
	for range max(trailing-1, 0) {
		w.b.WriteByte('\n')
	}
}

// yamlFlowText writes a value as a flow collection on one line.
func yamlFlowText(v *jsontree.Value) string {
	switch v.Kind {
	case jsontree.Array:
		parts := make([]string, len(v.Items))
		for i, item := range v.Items {
			parts[i] = yamlFlowText(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case jsontree.Object:
		parts := make([]string, len(v.Members))
		for i, m := range v.Members {
			parts[i] = yamlString(m.Key, true) + ": " + yamlFlowText(m.Value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return yamlScalar(v, true)
}

// yamlScalar writes a scalar or an empty collection.
func yamlScalar(v *jsontree.Value, flow bool) string {
	switch v.Kind {
	case jsontree.Null, jsontree.Bool, jsontree.Number, jsontree.DateTime:
		return v.Raw
	case jsontree.String:
		return yamlString(v.Str, flow)
	case jsontree.Array:
		return "[]"
	}
	return "{}"
}

// yamlString writes a string, in quotes when it would be read as anything
// else or would not be read at all.
func yamlString(s string, flow bool) string {
	if yamlNeedsQuotes(s, flow) {
		return yamlQuote(s)
	}
	return s
}

func yamlNeedsQuotes(s string, flow bool) bool {
	if s == "" || isYAMLSpace(s[0]) || isYAMLSpace(s[len(s)-1]) {
		return true
	}
	for _, r := range s {
		if r < 0x20 || r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x2029 || r == 0xfeff {
			return true
		}
		if flow && strings.ContainsRune(",[]{}:", r) {
			return true
		}
	}
	if resolvePlain(s).Kind != jsontree.String {
		return true
	}
	switch s {
	case "y", "Y", "n", "N", "yes", "Yes", "YES", "no", "No", "NO", "on", "On", "ON", "off", "Off", "OFF":
		return true
	}
	if strings.IndexByte("?:,[]{}#&*!|>'\"%@`", s[0]) >= 0 || s[0] == '-' && (len(s) == 1 || s[1] == ' ' || strings.HasPrefix(s, "---")) {
		return true
	}
	if strings.HasPrefix(s, "...") || strings.Contains(s, ": ") || strings.Contains(s, " #") || strings.HasSuffix(s, ":") {
		return true
	}
	return yamlNumberLike(s)
}

// yamlNumberLike says that another YAML reader could take the string for a
// number, a date or a time.
func yamlNumberLike(s string) bool {
	i := 0
	if s[0] == '-' || s[0] == '+' {
		i++
	}
	if i >= len(s) {
		return false
	}
	if !isDigitByte(s[i]) && s[i] != '.' {
		return false
	}
	for ; i < len(s); i++ {
		if strings.IndexByte("0123456789_.eE+-:xXoObBabcdefABCDEF", s[i]) < 0 {
			lower := asciiLower(s)
			return strings.HasPrefix(lower, ".inf") || strings.HasPrefix(lower, ".nan")
		}
	}
	return true
}

// yamlQuote writes a string in double quotes.
func yamlQuote(s string) string {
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
		case r < 0x20 || r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x2029 || r == 0xfeff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// asciiLower lower-cases the ASCII letters of s.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
