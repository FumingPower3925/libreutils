package envelope

import "unicode/utf8"

// legacyPayload is the JSON object of a legacy v1 payload. The Base64 fields
// are kept as they were written; they are decoded where they are used.
type legacyPayload struct {
	version    int
	hasVersion bool
	iter       int
	hasIter    bool
	alg        string
	salt       []byte
	iv         []byte
	data       []byte
	filename   string
	mimeType   string
}

// The fields of a payload, as bits, to notice one that is written twice.
const (
	legacyFieldVersion = 1 << iota
	legacyFieldAlg
	legacyFieldSalt
	legacyFieldIV
	legacyFieldData
	legacyFieldIter
	legacyFieldFilename
	legacyFieldMIMEType
)

// legacyMaxDepth bounds how deeply the values of unknown fields may nest.
const legacyMaxDepth = 16

// parseLegacyPayload reads the JSON object of a legacy v1 payload and
// reports whether it is one.
//
// It is a JSON reader for this one shape of document. The general reader of
// the standard library would do the job in three lines, and add about 1.7 MiB
// to the WebAssembly module that decrypts in the browser: more than half as
// much again, downloaded by everyone, for a format that is only ever read.
//
// The reader is strict where the format is known: the document must be one
// object, v and iter must be whole numbers, the other known fields must be
// strings, and no known field may appear twice. A known field that is null
// counts as absent. Fields it does not know may hold any JSON value and are
// skipped. The Base64 fields of the result share memory with raw.
func parseLegacyPayload(raw []byte) (legacyPayload, bool) {
	var p legacyPayload
	r := jsonReader{data: raw}
	if !r.accept('{') {
		return p, false
	}
	seen := 0
	for first := true; !r.accept('}'); first = false {
		if !first && !r.accept(',') {
			return p, false
		}
		key, ok := r.text()
		if !ok || !r.accept(':') {
			return p, false
		}
		field := p.field(string(key))
		if field == 0 {
			if !r.skip(0) {
				return p, false
			}
			continue
		}
		if seen&field != 0 {
			return p, false
		}
		seen |= field
		if r.peek() == 'n' {
			if !r.literal("null") {
				return p, false
			}
			continue
		}
		if !p.read(field, &r) {
			return p, false
		}
	}
	r.space()
	return p, r.pos == len(r.data)
}

// field returns the bit of a known field, or 0.
func (p *legacyPayload) field(key string) int {
	switch key {
	case "v":
		return legacyFieldVersion
	case "alg":
		return legacyFieldAlg
	case "salt":
		return legacyFieldSalt
	case "iv":
		return legacyFieldIV
	case "data":
		return legacyFieldData
	case "iter":
		return legacyFieldIter
	case "filename":
		return legacyFieldFilename
	case "mimeType":
		return legacyFieldMIMEType
	}
	return 0
}

// read reads the value of a known field.
func (p *legacyPayload) read(field int, r *jsonReader) bool {
	switch field {
	case legacyFieldVersion:
		p.version, p.hasVersion = r.whole()
		return p.hasVersion
	case legacyFieldIter:
		p.iter, p.hasIter = r.whole()
		return p.hasIter
	}
	text, ok := r.text()
	if !ok {
		return false
	}
	switch field {
	case legacyFieldAlg:
		p.alg = string(text)
	case legacyFieldSalt:
		p.salt = text
	case legacyFieldIV:
		p.iv = text
	case legacyFieldData:
		p.data = text
	case legacyFieldFilename:
		p.filename = string(text)
	case legacyFieldMIMEType:
		p.mimeType = string(text)
	}
	return true
}

// jsonReader reads JSON values from data, front to back.
type jsonReader struct {
	data []byte
	pos  int
}

// space passes over white space.
func (r *jsonReader) space() {
	for r.pos < len(r.data) {
		switch r.data[r.pos] {
		case ' ', '\t', '\r', '\n':
			r.pos++
		default:
			return
		}
	}
}

// peek returns the next byte that is not white space, or 0 at the end.
func (r *jsonReader) peek() byte {
	r.space()
	if r.pos < len(r.data) {
		return r.data[r.pos]
	}
	return 0
}

// accept consumes c if it is the next byte that is not white space.
func (r *jsonReader) accept(c byte) bool {
	if r.peek() != c || r.pos >= len(r.data) {
		return false
	}
	r.pos++
	return true
}

// literal consumes one of the words true, false and null.
func (r *jsonReader) literal(word string) bool {
	r.space()
	if len(r.data)-r.pos < len(word) || string(r.data[r.pos:r.pos+len(word)]) != word {
		return false
	}
	r.pos += len(word)
	return true
}

// text reads a string. Unless the string has escapes, the result is a part
// of the input and nothing is copied: the ciphertext of a large file is a
// single string of hundreds of megabytes.
func (r *jsonReader) text() ([]byte, bool) {
	if !r.accept('"') {
		return nil, false
	}
	start := r.pos
	for r.pos < len(r.data) {
		switch c := r.data[r.pos]; {
		case c == '"':
			r.pos++
			return r.data[start : r.pos-1], true
		case c == '\\':
			return r.escaped(start)
		case c < 0x20:
			return nil, false
		}
		r.pos++
	}
	return nil, false
}

// escaped finishes reading a string that began at start and has an escape at
// the current position.
func (r *jsonReader) escaped(start int) ([]byte, bool) {
	out := append([]byte(nil), r.data[start:r.pos]...)
	for r.pos < len(r.data) {
		c := r.data[r.pos]
		r.pos++
		switch {
		case c == '"':
			return out, true
		case c < 0x20:
			return nil, false
		case c != '\\':
			out = append(out, c)
			continue
		}
		if r.pos >= len(r.data) {
			return nil, false
		}
		c = r.data[r.pos]
		r.pos++
		switch c {
		case '"', '\\', '/':
			out = append(out, c)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			unit, ok := r.hex4()
			if !ok {
				return nil, false
			}
			out = utf8.AppendRune(out, r.pair(unit))
		default:
			return nil, false
		}
	}
	return nil, false
}

// hex4 reads the four hexadecimal digits of a \u escape.
func (r *jsonReader) hex4() (rune, bool) {
	if len(r.data)-r.pos < 4 {
		return 0, false
	}
	var unit rune
	for _, c := range r.data[r.pos : r.pos+4] {
		switch {
		case c >= '0' && c <= '9':
			unit = unit<<4 | rune(c-'0')
		case c >= 'a' && c <= 'f':
			unit = unit<<4 | rune(c-'a'+10)
		case c >= 'A' && c <= 'F':
			unit = unit<<4 | rune(c-'A'+10)
		default:
			return 0, false
		}
	}
	r.pos += 4
	return unit, true
}

// pair turns the UTF-16 unit of a \u escape into a character. A character
// outside the basic plane is written as two escapes, a high and a low
// surrogate; pair consumes the second when unit is the first. Half a pair is
// no character at all and becomes U+FFFD, the replacement character.
func (r *jsonReader) pair(unit rune) rune {
	const (
		highStart, lowStart, lowEnd = 0xd800, 0xdc00, 0xe000
	)
	if unit < highStart || unit >= lowEnd {
		return unit
	}
	if unit < lowStart && len(r.data)-r.pos >= 6 && r.data[r.pos] == '\\' && r.data[r.pos+1] == 'u' {
		saved := r.pos
		r.pos += 2
		if low, ok := r.hex4(); ok && low >= lowStart && low < lowEnd {
			return 0x10000 + (unit-highStart)<<10 + (low - lowStart)
		}
		// Not a low surrogate: leave it to be read on its own.
		r.pos = saved
	}
	return utf8.RuneError
}

// number passes over a number and returns the digits before any fraction or
// exponent. plain is false for a number that has a fraction or an exponent.
func (r *jsonReader) number() (digits []byte, negative, plain, ok bool) {
	r.space()
	if r.pos < len(r.data) && r.data[r.pos] == '-' {
		negative = true
		r.pos++
	}
	start := r.pos
	switch {
	case r.pos >= len(r.data):
		return nil, false, false, false
	case r.data[r.pos] == '0':
		r.pos++
	case r.data[r.pos] >= '1' && r.data[r.pos] <= '9':
		r.digits()
	default:
		return nil, false, false, false
	}
	digits = r.data[start:r.pos]
	plain = true
	if r.pos < len(r.data) && r.data[r.pos] == '.' {
		plain = false
		r.pos++
		if !r.digits() {
			return nil, false, false, false
		}
	}
	if r.pos < len(r.data) && (r.data[r.pos] == 'e' || r.data[r.pos] == 'E') {
		plain = false
		r.pos++
		if r.pos < len(r.data) && (r.data[r.pos] == '+' || r.data[r.pos] == '-') {
			r.pos++
		}
		if !r.digits() {
			return nil, false, false, false
		}
	}
	return digits, negative, plain, true
}

// digits passes over a run of digits and reports whether there was one.
func (r *jsonReader) digits() bool {
	start := r.pos
	for r.pos < len(r.data) && r.data[r.pos] >= '0' && r.data[r.pos] <= '9' {
		r.pos++
	}
	return r.pos > start
}

// whole reads a whole number: one with no fraction and no exponent. A number
// of more than nine digits is reported as a billion, which is beyond every
// limit a payload is held to and well inside an int on every platform.
func (r *jsonReader) whole() (int, bool) {
	digits, negative, plain, ok := r.number()
	if !ok || !plain {
		return 0, false
	}
	n := 1_000_000_000
	if len(digits) <= 9 {
		n = 0
		for _, c := range digits {
			n = n*10 + int(c-'0')
		}
	}
	if negative {
		n = -n
	}
	return n, true
}

// skip passes over one value of any kind.
func (r *jsonReader) skip(depth int) bool {
	switch c := r.peek(); {
	case c == '"':
		_, ok := r.text()
		return ok
	case c == '-' || c >= '0' && c <= '9':
		_, _, _, ok := r.number()
		return ok
	case c == 't':
		return r.literal("true")
	case c == 'f':
		return r.literal("false")
	case c == 'n':
		return r.literal("null")
	case c == '[' && depth < legacyMaxDepth:
		r.pos++
		for first := true; !r.accept(']'); first = false {
			if !first && !r.accept(',') {
				return false
			}
			if !r.skip(depth + 1) {
				return false
			}
		}
		return true
	case c == '{' && depth < legacyMaxDepth:
		r.pos++
		for first := true; !r.accept('}'); first = false {
			if !first && !r.accept(',') {
				return false
			}
			if _, ok := r.text(); !ok || !r.accept(':') || !r.skip(depth+1) {
				return false
			}
		}
		return true
	}
	return false
}
