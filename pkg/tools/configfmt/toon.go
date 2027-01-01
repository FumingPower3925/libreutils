package configfmt

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// toonRow is a line of a TOON document that holds something. text starts col
// bytes into the line, and depth is its indentation in steps of two spaces.
type toonRow struct {
	start int
	col   int
	depth int
	text  string
}

type toonParser struct {
	s    string
	rows []toonRow
	i    int
}

// toonHeader is what a "key: value", "key[3]: a,b,c" or "key[2]{a,b}:" line
// says before its value.
type toonHeader struct {
	pos     int
	key     string
	hasKey  bool
	isArray bool
	n       int
	delim   byte
	fields  []string
	table   bool
	rest    string
	restPos int
}

func (r toonRow) pos() int { return r.start + r.col }

// parseTOON reads a TOON document.
func parseTOON(text string) *jsontree.Value {
	p := &toonParser{s: text}
	start := 0
	for line := range strings.SplitSeq(text, "\n") {
		if !isBlank(line) {
			indent := 0
			for indent < len(line) && line[indent] == ' ' {
				indent++
			}
			if line[indent] == '\t' {
				fail(start+indent, "Tabs cannot be used to indent TOON: use spaces")
			}
			if indent%2 != 0 {
				fail(start+indent, "The indentation must be a multiple of 2 spaces")
			}
			p.rows = append(p.rows, toonRow{start, indent, indent / 2, line[indent:]})
		}
		start += len(line) + 1
	}
	first := p.rows[0]
	if first.depth != 0 {
		fail(first.pos(), "The first line cannot be indented")
	}
	var root *jsontree.Value
	switch h, ok := p.keyLine(first); {
	case first.text[0] == '[':
		p.i++
		root = p.array(h, 0)
	case len(p.rows) == 1 && !ok:
		p.i++
		root = p.primitive(first.text, first.pos())
	default:
		root = p.object(0)
	}
	if p.i < len(p.rows) {
		fail(p.rows[p.i].pos(), "Unexpected content: its indentation does not match the lines above")
	}
	return root
}

// object reads the fields at the depth.
func (p *toonParser) object(depth int) *jsontree.Value {
	if depth > MaxDepth {
		fail(p.rows[p.i].pos(), "The document is nested too deeply")
	}
	obj := jsontree.NewObject()
	for p.i < len(p.rows) {
		row := p.rows[p.i]
		if row.depth < depth {
			break
		}
		if row.depth > depth {
			fail(row.pos(), "Unexpected indentation")
		}
		h, ok := p.keyLine(row)
		if !ok {
			fail(row.pos(), "Expected \"key: value\" here, but found %s", show(p.s, row.pos()))
		}
		if !h.hasKey {
			fail(row.pos(), "An array needs a key here: write it as \"key[N]: ...\"")
		}
		if obj.Get(h.key) != nil {
			fail(row.pos(), "The key %s is used twice", jsontree.Quote(h.key))
		}
		p.i++
		var val *jsontree.Value
		switch {
		case h.isArray:
			val = p.array(h, depth)
		case h.rest != "":
			val = p.primitive(h.rest, h.restPos)
		case p.i < len(p.rows) && p.rows[p.i].depth > depth:
			val = p.object(depth + 1)
		default:
			val = jsontree.NewObject()
		}
		obj.Set(h.key, val)
	}
	return obj
}

// keyLine reads the start of a line. It returns false when the line has no
// colon, so that it is not a field.
func (p *toonParser) keyLine(row toonRow) (toonHeader, bool) {
	s := row.text
	base := row.pos()
	h := toonHeader{pos: base, delim: ','}
	i := 0
	switch s[0] {
	case '"':
		key, end := p.quoted(base)
		h.key, h.hasKey = key, true
		i = end - base
	case '[':
	default:
		for i < len(s) && s[i] != ':' && s[i] != '[' {
			i++
		}
		if i >= len(s) {
			return h, false
		}
		h.key, h.hasKey = strings.TrimRight(s[:i], " \t"), true
		if h.key == "" && s[i] == ':' {
			fail(base, "A key cannot be empty: put an empty key in quotes")
		}
	}
	if i < len(s) && s[i] == '[' {
		j := i + 1
		for j < len(s) && isDigitByte(s[j]) {
			j++
		}
		if j == i+1 || j-i-1 > 9 {
			fail(base+j, "Expected the number of items after \"[\"")
		}
		n, _ := strconv.Atoi(s[i+1 : j])
		h.isArray, h.n = true, n
		if j < len(s) && (s[j] == '|' || s[j] == '\t') {
			h.delim = s[j]
			j++
		}
		if j >= len(s) || s[j] != ']' {
			fail(base+j, "Expected \"]\" after the number of items")
		}
		j++
		if j < len(s) && s[j] == '{' {
			h.table = true
			end := j + 1
			for {
				for end < len(s) && s[end] == ' ' {
					end++
				}
				var name string
				if end < len(s) && s[end] == '"' {
					var stop int
					name, stop = p.quoted(base + end)
					end = stop - base
				} else {
					from := end
					for end < len(s) && s[end] != h.delim && s[end] != '}' {
						end++
					}
					name = strings.TrimRight(s[from:end], " ")
				}
				for _, f := range h.fields {
					if f == name {
						fail(base+j, "The field %s is listed twice", jsontree.Quote(name))
					}
				}
				h.fields = append(h.fields, name)
				if end < len(s) && s[end] == h.delim {
					end++
					continue
				}
				break
			}
			if end >= len(s) || s[end] != '}' {
				fail(base+end, "Expected \"}\" after the field names")
			}
			j = end + 1
		}
		i = j
	}
	if i >= len(s) || s[i] != ':' {
		if h.isArray {
			fail(base+i, "Expected \":\" after the array header")
		}
		return h, false
	}
	i++
	for i < len(s) && s[i] == ' ' {
		i++
	}
	h.rest = strings.TrimRight(s[i:], " \t")
	h.restPos = base + i
	return h, true
}

// array reads the items of an array whose header is on the line before the
// current one, at the depth.
func (p *toonParser) array(h toonHeader, depth int) *jsontree.Value {
	list := jsontree.NewArray()
	switch {
	case h.table:
		if h.rest != "" {
			fail(h.restPos, "A table header cannot have a value after its colon")
		}
		for p.i < len(p.rows) && p.rows[p.i].depth == depth+1 {
			row := p.rows[p.i]
			p.i++
			values := p.split(row.text, row.pos(), h.delim)
			if len(values) != len(h.fields) {
				fail(row.pos(), "Expected %d values in this row, but found %d", len(h.fields), len(values))
			}
			obj := jsontree.NewObject()
			for k, name := range h.fields {
				obj.Members = append(obj.Members, jsontree.Member{Key: name, Value: values[k]})
			}
			list.Items = append(list.Items, obj)
		}
		p.noDeeper(depth + 1)
		if len(list.Items) != h.n {
			fail(h.pos, "Expected %d rows, but found %d", h.n, len(list.Items))
		}
	case h.rest != "":
		list.Items = p.split(h.rest, h.restPos, h.delim)
		if len(list.Items) != h.n {
			fail(h.restPos, "Expected %d values, but found %d", h.n, len(list.Items))
		}
	default:
		for p.i < len(p.rows) && p.rows[p.i].depth == depth+1 {
			list.Items = append(list.Items, p.listItem(depth))
		}
		p.noDeeper(depth + 1)
		if len(list.Items) != h.n {
			fail(h.pos, "Expected %d items, but found %d", h.n, len(list.Items))
		}
	}
	return list
}

// noDeeper fails when the current line is indented further than the depth.
func (p *toonParser) noDeeper(depth int) {
	if p.i < len(p.rows) && p.rows[p.i].depth > depth {
		fail(p.rows[p.i].pos(), "Unexpected indentation")
	}
}

// listItem reads the item of a list whose hyphen is on the current line, one
// step deeper than the depth.
func (p *toonParser) listItem(depth int) *jsontree.Value {
	row := p.rows[p.i]
	if row.text != "-" && !strings.HasPrefix(row.text, "- ") {
		fail(row.pos(), "Expected a list item starting with \"-\", but found %s", show(p.s, row.pos()))
	}
	skip := 1
	for skip < len(row.text) && row.text[skip] == ' ' {
		skip++
	}
	content := row.text[skip:]
	if content == "" {
		p.i++
		return jsontree.NewObject()
	}
	// The rest of the line continues as a line of its own, one step deeper
	// than the hyphen, as the first field of an object does.
	p.rows[p.i] = toonRow{row.start, row.col + skip, depth + 2, content}
	h, ok := p.keyLine(p.rows[p.i])
	switch {
	case content[0] == '[':
		p.i++
		return p.array(h, depth+1)
	case ok:
		return p.object(depth + 2)
	}
	p.i++
	return p.primitive(content, p.rows[p.i-1].pos())
}

// quoted reads a quoted string that starts at the position and returns it and
// the position after it.
func (p *toonParser) quoted(pos int) (string, int) {
	s := p.s
	var b strings.Builder
	i := pos + 1
	for {
		if i >= len(s) || s[i] == '\n' {
			fail(pos, "The quoted text is not closed")
		}
		switch s[i] {
		case '"':
			return b.String(), i + 1
		case '\\':
			if i+1 < len(s) {
				if k := strings.IndexByte("\\\"nrt", s[i+1]); k >= 0 {
					b.WriteString([]string{"\\", "\"", "\n", "\r", "\t"}[k])
					i += 2
					continue
				}
			}
			fail(i, "Unknown escape %s", jsontree.Quote("\\"+at(s, min(i+1, len(s)-1))))
		default:
			size := len(at(s, i))
			b.WriteString(s[i : i+size])
			i += size
		}
	}
}

// split reads the values of a row or an inline array.
func (p *toonParser) split(text string, pos int, delim byte) []*jsontree.Value {
	var values []*jsontree.Value
	i := 0
	for {
		for i < len(text) && text[i] == ' ' {
			i++
		}
		if i < len(text) && text[i] == '"' {
			str, end := p.quoted(pos + i)
			i = end - pos
			for i < len(text) && text[i] == ' ' {
				i++
			}
			if i < len(text) && text[i] != delim {
				fail(pos+i, "Unexpected %s after the quoted text", show(p.s, pos+i))
			}
			values = append(values, jsontree.NewString(str))
		} else {
			from := i
			for i < len(text) && text[i] != delim {
				i++
			}
			values = append(values, p.primitive(strings.TrimRight(text[from:i], " "), pos+from))
		}
		if i >= len(text) {
			return values
		}
		i++
	}
}

// primitive reads a string, number, boolean or null.
func (p *toonParser) primitive(text string, pos int) *jsontree.Value {
	text = strings.TrimRight(text, " \t")
	if text == "" {
		return jsontree.NewString("")
	}
	if text[0] == '"' {
		str, end := p.quoted(pos)
		if end-pos != len(text) {
			fail(end, "Unexpected %s after the quoted text", show(p.s, end))
		}
		return jsontree.NewString(str)
	}
	switch text {
	case "true", "false":
		return jsontree.NewBool(text == "true")
	case "null":
		return jsontree.NewNull()
	}
	if toonNumber(text) {
		return jsontree.NewNumber(text)
	}
	return jsontree.NewString(text)
}

// toonNumber says that the text is a number as TOON writes them: no plus
// sign, no leading zeros and no missing digits.
func toonNumber(s string) bool {
	i := 0
	if s[0] == '-' {
		i++
	}
	if i >= len(s) || !isDigitByte(s[i]) {
		return false
	}
	if s[i] == '0' {
		i++
	} else {
		for i < len(s) && isDigitByte(s[i]) {
			i++
		}
	}
	if i < len(s) && s[i] == '.' {
		i++
		from := i
		for i < len(s) && isDigitByte(s[i]) {
			i++
		}
		if i == from {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		from := i
		for i < len(s) && isDigitByte(s[i]) {
			i++
		}
		if i == from {
			return false
		}
	}
	return i == len(s)
}

// --- Writing ------------------------------------------------------------------

type toonOut struct {
	depth int
	text  string
}

func writeTOON(v *jsontree.Value) string {
	var lines []toonOut
	switch v.Kind {
	case jsontree.Object:
		lines = toonObject(v, 0)
	case jsontree.Array:
		lines = toonArray("", false, v, 0)
	default:
		return toonPrimitive(v) + "\n"
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(strings.Repeat("  ", l.depth) + l.text + "\n")
	}
	return b.String()
}

func toonObject(obj *jsontree.Value, depth int) []toonOut {
	var lines []toonOut
	for _, m := range obj.Members {
		key := toonKey(m.Key)
		switch m.Value.Kind {
		case jsontree.Object:
			lines = append(lines, toonOut{depth, key + ":"})
			if len(m.Value.Members) > 0 {
				lines = append(lines, toonObject(m.Value, depth+1)...)
			}
		case jsontree.Array:
			lines = append(lines, toonArray(m.Key, true, m.Value, depth)...)
		default:
			lines = append(lines, toonOut{depth, key + ": " + toonPrimitive(m.Value)})
		}
	}
	return lines
}

// toonArray writes an array: on one line when it holds only primitives, as a
// table when its items are objects with the same fields, and otherwise as a
// list.
func toonArray(key string, hasKey bool, arr *jsontree.Value, depth int) []toonOut {
	header := ""
	if hasKey {
		header = toonKey(key)
	}
	header += "[" + strconv.Itoa(len(arr.Items)) + "]"
	if len(arr.Items) == 0 {
		return []toonOut{{depth, header + ":"}}
	}
	primitives := true
	for _, item := range arr.Items {
		if item.Kind == jsontree.Object || item.Kind == jsontree.Array {
			primitives = false
		}
	}
	if primitives {
		parts := make([]string, len(arr.Items))
		for i, item := range arr.Items {
			parts[i] = toonPrimitive(item)
		}
		return []toonOut{{depth, header + ": " + strings.Join(parts, ",")}}
	}
	if fields, ok := toonFields(arr); ok {
		names := make([]string, len(fields))
		for i, f := range fields {
			names[i] = toonKey(f)
		}
		lines := []toonOut{{depth, header + "{" + strings.Join(names, ",") + "}:"}}
		for _, item := range arr.Items {
			parts := make([]string, len(fields))
			for i, f := range fields {
				parts[i] = toonPrimitive(item.Get(f))
			}
			lines = append(lines, toonOut{depth + 1, strings.Join(parts, ",")})
		}
		return lines
	}
	lines := []toonOut{{depth, header + ":"}}
	for _, item := range arr.Items {
		var inner []toonOut
		switch item.Kind {
		case jsontree.Object:
			if len(item.Members) == 0 {
				lines = append(lines, toonOut{depth + 1, "-"})
				continue
			}
			inner = toonObject(item, depth+2)
			inner[0].depth = depth + 1
		case jsontree.Array:
			inner = toonArray("", false, item, depth+1)
		default:
			lines = append(lines, toonOut{depth + 1, "- " + toonPrimitive(item)})
			continue
		}
		inner[0].text = "- " + inner[0].text
		lines = append(lines, inner...)
	}
	return lines
}

// toonFields returns the field names of an array of objects that all have the
// same fields, each holding a primitive.
func toonFields(arr *jsontree.Value) ([]string, bool) {
	first := arr.Items[0]
	if first.Kind != jsontree.Object || len(first.Members) == 0 {
		return nil, false
	}
	fields := make([]string, len(first.Members))
	for i, m := range first.Members {
		fields[i] = m.Key
	}
	for _, item := range arr.Items {
		if item.Kind != jsontree.Object || len(item.Members) != len(fields) {
			return nil, false
		}
		for _, f := range fields {
			v := item.Get(f)
			if v == nil || v.Kind == jsontree.Object || v.Kind == jsontree.Array {
				return nil, false
			}
		}
	}
	return fields, true
}

func toonPrimitive(v *jsontree.Value) string {
	switch v.Kind {
	case jsontree.String:
		return toonString(v.Str)
	case jsontree.DateTime:
		return toonString(v.Raw)
	}
	return v.Raw
}

// toonKey writes a key, in quotes unless it is a plain name.
func toonKey(k string) string {
	ok := k != "" && !isDigitByte(k[0]) && k[0] != '.'
	for i := 0; ok && i < len(k); i++ {
		c := k[i]
		ok = isBareKey(c) && c != '-' || c == '.'
	}
	if ok {
		return k
	}
	return toonQuote(k)
}

// toonString writes a string, in quotes when it could be read as anything
// else or would break the line.
func toonString(s string) string {
	if toonNeedsQuotes(s) {
		return toonQuote(s)
	}
	return s
}

func toonNeedsQuotes(s string) bool {
	if s == "" || s[0] == ' ' || s[0] == '\t' || s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[0] == '-' {
		return true
	}
	switch s {
	case "true", "false", "null":
		return true
	}
	for _, r := range s {
		if r < 0x20 || strings.ContainsRune(":\"\\,[]{}", r) {
			return true
		}
	}
	return toonNumberLike(s)
}

// toonNumberLike says that the string has the form of a number, leading zeros
// included.
func toonNumberLike(s string) bool {
	i := 0
	if s[0] == '-' {
		i++
	}
	from := i
	for i < len(s) && isDigitByte(s[i]) {
		i++
	}
	if i == from {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		from = i
		for i < len(s) && isDigitByte(s[i]) {
			i++
		}
		if i == from {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		from = i
		for i < len(s) && isDigitByte(s[i]) {
			i++
		}
		if i == from {
			return false
		}
	}
	return i == len(s)
}

func toonQuote(s string) string {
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
		case r < 0x20:
			cannot("TOON cannot hold %s: write it out as text or remove it", fmt.Sprintf("character U+%04X", r))
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
