package urltool

import (
	"strings"
	"unicode/utf8"
)

const upperHex = "0123456789ABCDEF"

// Character sets of the three encoders, as bytes that are written as they
// are. Everything else becomes %XX, once per byte of its UTF-8 form.
const (
	// componentSafe is what encodeURIComponent leaves alone.
	componentSafe = "-_.!~*'()"
	// uriSafe is what encodeURI leaves alone: componentSafe and the
	// delimiters that give a URL its shape.
	uriSafe = componentSafe + ";/?:@&=+$,#"
	// formSafe is what the application/x-www-form-urlencoded serializer of
	// the web platform leaves alone.
	formSafe = "*-._"
)

func encode(s, safe string, plus bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case isAlpha(c) || isDigit(c) || strings.IndexByte(safe, c) >= 0:
			b.WriteByte(c)
		case c == ' ' && plus:
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
		}
	}
	return b.String()
}

// EncodeURIComponent is what the encodeURIComponent function of JavaScript
// does: it escapes everything but letters, digits and -_.!~*'()
func EncodeURIComponent(s string) string { return encode(s, componentSafe, false) }

// EncodeURI is what encodeURI does: it also keeps ;/?:@&=+$,# so that a whole
// URL can be encoded without losing its shape.
func EncodeURI(s string) string { return encode(s, uriSafe, false) }

// EncodeForm is application/x-www-form-urlencoded: letters, digits and *-._
// are kept, a space is a plus sign, everything else is escaped.
func EncodeForm(s string) string { return encode(s, formSafe, true) }

// escapeAt reports whether s has a percent-escape at i, and its value.
func escapeAt(s string, i int) (byte, bool) {
	if i+2 < len(s) && s[i] == '%' && isHex(s[i+1]) && isHex(s[i+2]) {
		return unhex(s[i+1])<<4 | unhex(s[i+2]), true
	}
	return 0, false
}

func unhex(c byte) byte {
	switch {
	case isDigit(c):
		return c - '0'
	case c >= 'a':
		return c - 'a' + 10
	}
	return c - 'A' + 10
}

// decoded is the outcome of decoding, and what was wrong with the input.
type decoded struct {
	value string
	// badEscape: a % not followed by two hex digits.
	badEscape bool
	// badUTF8: escaped bytes that are not valid UTF-8.
	badUTF8 bool
}

// decode turns percent-escapes into the characters they stand for, and with
// plus a + into a space. It never fails: a % that starts no escape stays as
// it is, and so does every escape whose bytes are not valid UTF-8, so that
// nothing is lost and what was written can still be told apart.
func decode(s string, plus bool) decoded {
	var out strings.Builder
	var d decoded
	for i := 0; i < len(s); {
		if s[i] == '%' {
			start := i
			var run []byte
			for {
				b, ok := escapeAt(s, i)
				if !ok {
					break
				}
				run = append(run, b)
				i += 3
			}
			if len(run) == 0 {
				d.badEscape = true
				out.WriteByte('%')
				i++
				continue
			}
			for at := 0; at < len(run); {
				r, size := utf8.DecodeRune(run[at:])
				if r == utf8.RuneError && size <= 1 {
					d.badUTF8 = true
					out.WriteString(s[start+3*at : start+3*at+3])
					at++
					continue
				}
				out.Write(run[at : at+size])
				at += size
			}
			continue
		}
		if plus && s[i] == '+' {
			out.WriteByte(' ')
		} else {
			out.WriteByte(s[i])
		}
		i++
	}
	d.value = out.String()
	return d
}

// Decode is decodeURIComponent made forgiving: see decode. clean is false
// when something had to be left as written.
func Decode(s string) (value string, clean bool) {
	d := decode(s, false)
	return d.value, !d.badEscape && !d.badUTF8
}

// DecodeForm is Decode with plus signs read as spaces, as in a query string
// or a submitted form.
func DecodeForm(s string) (value string, clean bool) {
	d := decode(s, true)
	return d.value, !d.badEscape && !d.badUTF8
}
