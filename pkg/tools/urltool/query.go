package urltool

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Param is one parameter of a query string. Key and Value are decoded, with
// plus signs read as spaces; RawKey and RawValue are the text they came from.
type Param struct {
	Key, Value       string
	RawKey, RawValue string
	// HasValue tells "a=" and "a" apart: the second has no equals sign.
	HasValue bool
}

// ParseQuery splits a query string (without its question mark) at the
// ampersands, and each part at its first equals sign. Empty parts are
// skipped. Repeated names stay as separate parameters, in order.
func ParseQuery(query string) []Param {
	params := []Param{}
	if query == "" {
		return params
	}
	for part := range strings.SplitSeq(query, "&") {
		if part == "" {
			continue
		}
		var p Param
		p.RawKey, p.RawValue, p.HasValue = strings.Cut(part, "=")
		p.Key, _ = DecodeForm(p.RawKey)
		p.Value, _ = DecodeForm(p.RawValue)
		params = append(params, p)
	}
	return params
}

// QueryOptions says how BuildQuery writes parameters.
type QueryOptions struct {
	// PlusForSpace writes a space as + instead of %20.
	PlusForSpace bool
	// Reencode writes every parameter afresh. Without it a parameter whose
	// raw text still decodes to its key and value keeps that text, so that
	// editing one parameter leaves the others exactly as they were.
	Reencode bool
}

func encodeQueryPart(s string, plus bool) string {
	out := EncodeURIComponent(s)
	if plus {
		out = strings.ReplaceAll(out, "%20", "+")
	}
	return out
}

func rawOr(raw, decoded string, opts QueryOptions) string {
	if !opts.Reencode {
		if again, _ := DecodeForm(raw); again == decoded {
			return raw
		}
	}
	return encodeQueryPart(decoded, opts.PlusForSpace)
}

// BuildQuery writes parameters as a query string (without its question
// mark). A parameter with neither name nor value is left out.
func BuildQuery(params []Param, opts QueryOptions) string {
	parts := make([]string, 0, len(params))
	for _, p := range params {
		if p.Key == "" && p.Value == "" && !p.HasValue {
			continue
		}
		part := rawOr(p.RawKey, p.Key, opts)
		if p.HasValue {
			part += "=" + rawOr(p.RawValue, p.Value, opts)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "&")
}

// SortParams orders parameters by name, by code point, keeping the order of
// those that share one.
func SortParams(params []Param) []Param {
	sorted := append([]Param{}, params...)
	// An insertion sort is stable and the lists are short.
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j-1].Key > sorted[j].Key; j-- {
			sorted[j-1], sorted[j] = sorted[j], sorted[j-1]
		}
	}
	return sorted
}

// quote writes a JSON string. Unlike encoding/json it leaves <, > and & and
// every character beyond ASCII as they are.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// ParamsJSON writes parameters as a JSON object indented by two spaces. A
// name that repeats becomes a list, and a parameter without an equals sign
// is null. Names keep the order in which they first appear.
func ParamsJSON(params []Param) string {
	var names []string
	values := map[string][]Param{}
	for _, p := range params {
		if p.Key == "" && p.Value == "" && !p.HasValue {
			continue
		}
		if _, seen := values[p.Key]; !seen {
			names = append(names, p.Key)
		}
		values[p.Key] = append(values[p.Key], p)
	}
	if len(names) == 0 {
		return "{}"
	}
	scalar := func(p Param) string {
		if !p.HasValue {
			return "null"
		}
		return quote(p.Value)
	}
	var b strings.Builder
	b.WriteString("{\n")
	for i, name := range names {
		b.WriteString("  " + quote(name) + ": ")
		list := values[name]
		if len(list) == 1 {
			b.WriteString(scalar(list[0]))
		} else {
			b.WriteString("[\n")
			for j, p := range list {
				b.WriteString("    " + scalar(p))
				if j < len(list)-1 {
					b.WriteByte(',')
				}
				b.WriteByte('\n')
			}
			b.WriteString("  ]")
		}
		if i < len(names)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteByte('}')
	return b.String()
}

// jsonReader reads the small part of JSON that parameters use: one object
// whose values are text, numbers, true, false, null or lists of those.
type jsonReader struct {
	s string
	i int
}

func (r *jsonReader) space() {
	for r.i < len(r.s) && strings.IndexByte(" \t\n\r", r.s[r.i]) >= 0 {
		r.i++
	}
}

func (r *jsonReader) unexpected() error {
	if r.i >= len(r.s) {
		return errors.New("the JSON ends too early")
	}
	c, _ := utf8.DecodeRuneInString(r.s[r.i:])
	// Printable ASCII is shown as itself and everything else by its code
	// point, so that the browser script can say exactly the same.
	if c >= 0x20 && c <= 0x7e {
		if c == '"' || c == '\\' {
			return fmt.Errorf(`the JSON has an unexpected "\%c"`, c)
		}
		return fmt.Errorf(`the JSON has an unexpected "%c"`, c)
	}
	return fmt.Errorf("the JSON has an unexpected character U+%04X", c)
}

func (r *jsonReader) take(c byte) bool {
	r.space()
	if r.i < len(r.s) && r.s[r.i] == c {
		r.i++
		return true
	}
	return false
}

func (r *jsonReader) hex4() (rune, bool) {
	if r.i+4 > len(r.s) {
		return 0, false
	}
	var n rune
	for _, c := range []byte(r.s[r.i : r.i+4]) {
		if !isHex(c) {
			return 0, false
		}
		n = n<<4 | rune(unhex(c))
	}
	r.i += 4
	return n, true
}

func (r *jsonReader) str() (string, error) {
	r.space()
	if r.i >= len(r.s) || r.s[r.i] != '"' {
		return "", r.unexpected()
	}
	r.i++
	var b strings.Builder
	for {
		if r.i >= len(r.s) {
			return "", errors.New("the JSON ends too early")
		}
		c := r.s[r.i]
		switch {
		case c == '"':
			r.i++
			return b.String(), nil
		case c < 0x20:
			return "", r.unexpected()
		case c != '\\':
			b.WriteByte(c)
			r.i++
			continue
		}
		r.i++
		if r.i >= len(r.s) {
			return "", errors.New("the JSON ends too early")
		}
		esc := r.s[r.i]
		r.i++
		switch esc {
		case '"', '\\', '/':
			b.WriteByte(esc)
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
			n, ok := r.hex4()
			if !ok {
				r.i--
				return "", r.unexpected()
			}
			if n >= 0xD800 && n < 0xDC00 && strings.HasPrefix(r.s[r.i:], `\u`) {
				save := r.i
				r.i += 2
				if low, ok := r.hex4(); ok && low >= 0xDC00 && low < 0xE000 {
					n = 0x10000 + (n-0xD800)<<10 + (low - 0xDC00)
				} else {
					r.i = save
				}
			}
			if n >= 0xD800 && n < 0xE000 {
				n = utf8.RuneError
			}
			b.WriteRune(n)
		default:
			r.i--
			return "", r.unexpected()
		}
	}
}

// scalar reads one value of a parameter: its text and whether it has one.
func (r *jsonReader) scalar() (value string, has bool, err error) {
	r.space()
	if r.i >= len(r.s) {
		return "", false, r.unexpected()
	}
	switch c := r.s[r.i]; {
	case c == '"':
		value, err = r.str()
		return value, true, err
	case c == '-' || isDigit(c):
		start := r.i
		if r.s[r.i] == '-' {
			r.i++
		}
		digits := func() int {
			n := 0
			for r.i < len(r.s) && isDigit(r.s[r.i]) {
				r.i++
				n++
			}
			return n
		}
		if r.i < len(r.s) && r.s[r.i] == '0' {
			r.i++
		} else if digits() == 0 {
			return "", false, r.unexpected()
		}
		if r.i < len(r.s) && r.s[r.i] == '.' {
			r.i++
			if digits() == 0 {
				return "", false, r.unexpected()
			}
		}
		if r.i < len(r.s) && (r.s[r.i] == 'e' || r.s[r.i] == 'E') {
			r.i++
			if r.i < len(r.s) && (r.s[r.i] == '+' || r.s[r.i] == '-') {
				r.i++
			}
			if digits() == 0 {
				return "", false, r.unexpected()
			}
		}
		return r.s[start:r.i], true, nil
	default:
		for _, word := range []string{"true", "false", "null"} {
			if strings.HasPrefix(r.s[r.i:], word) {
				r.i += len(word)
				if word == "null" {
					return "", false, nil
				}
				return word, true, nil
			}
		}
		if c == '{' || c == '[' {
			return "", false, errors.New("a value must be text, a number, true, false, null or a list of those")
		}
		return "", false, r.unexpected()
	}
}

// ParseParamsJSON reads parameters from a JSON object such as
// {"page": 2, "tag": ["a", "b"], "flag": null}: a list repeats the name and
// null leaves the value out. Numbers keep the digits as written.
func ParseParamsJSON(text string) ([]Param, error) {
	r := &jsonReader{s: text}
	if !r.take('{') {
		r.space()
		if r.i < len(r.s) {
			return nil, errors.New(`expected a JSON object such as {"page": "2"}`)
		}
		return nil, errors.New("there is no JSON to read")
	}
	params := []Param{}
	add := func(key, value string, has bool) {
		params = append(params, Param{Key: key, Value: value, HasValue: has})
	}
	if !r.take('}') {
		for {
			key, err := r.str()
			if err != nil {
				return nil, err
			}
			if !r.take(':') {
				return nil, r.unexpected()
			}
			if r.take('[') {
				if !r.take(']') {
					for {
						value, has, err := r.scalar()
						if err != nil {
							return nil, err
						}
						add(key, value, has)
						if r.take(']') {
							break
						}
						if !r.take(',') {
							return nil, r.unexpected()
						}
					}
				}
			} else {
				value, has, err := r.scalar()
				if err != nil {
					return nil, err
				}
				add(key, value, has)
			}
			if r.take('}') {
				break
			}
			if !r.take(',') {
				return nil, r.unexpected()
			}
		}
	}
	r.space()
	if r.i < len(r.s) {
		return nil, r.unexpected()
	}
	return params, nil
}
