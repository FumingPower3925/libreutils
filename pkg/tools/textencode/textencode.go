// Package textencode converts text to and from common encodings: Base64,
// URL percent-encoding, HTML entities, Unicode escapes, hexadecimal and
// binary.
//
// It is the reference implementation of the Text Encoder tool. The browser
// runs an equivalent JavaScript implementation; testdata/vectors.json holds
// the cases both must agree on, byte for byte. Decoding is deliberately
// strict: input that is not a well-formed encoding is an error, never a guess.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package textencode

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"
)

// Supported encoding modes. The identifiers are shared with the web interface.
const (
	ModeBase64 = "base64"
	// ModeBase64URL is the URL-safe alphabet of RFC 4648 section 5, written
	// without padding.
	ModeBase64URL = "base64url"
	// ModeURL percent-encodes like JavaScript's encodeURI: characters with a
	// meaning in a whole URL, such as "/" and "?", are left alone.
	ModeURL = "url"
	// ModeURLComponent percent-encodes like JavaScript's encodeURIComponent.
	ModeURLComponent = "urlComponent"
	ModeHTML         = "html"
	// ModeUnicode writes every character as a \uXXXX or \u{X} escape.
	ModeUnicode = "unicode"
	ModeHex     = "hex"
	// ModeBinary writes every UTF-8 byte as eight binary digits.
	ModeBinary = "binary"
)

var (
	// ErrUnsupportedMode is returned when an unknown encoding mode is requested.
	ErrUnsupportedMode = errors.New("unsupported encoding mode")
	// ErrInvalidText is returned when the input is not valid Unicode text, or
	// when decoding produces bytes that are not valid UTF-8 text.
	ErrInvalidText = errors.New("not valid Unicode text")
	// ErrInvalidEncoding is returned when the input to Decode is not a
	// well-formed encoding for the requested mode.
	ErrInvalidEncoding = errors.New("invalid encoded input")
)

// Modes returns all supported encoding mode identifiers in display order.
func Modes() []string {
	return []string{ModeBase64, ModeBase64URL, ModeURL, ModeURLComponent, ModeHTML, ModeUnicode, ModeHex, ModeBinary}
}

// Characters left unescaped by percent-encoding, as defined by ECMAScript.
const (
	uriUnreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.!~*'()"
	uriReserved   = ";/?:@&=+$,#"
)

// Encode encodes input according to mode. The input must be valid UTF-8.
func Encode(mode, input string) (string, error) {
	if !isMode(mode) {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedMode, mode)
	}
	if !utf8.ValidString(input) {
		return "", fmt.Errorf("%w: the input is not valid UTF-8", ErrInvalidText)
	}
	switch mode {
	case ModeBase64:
		return base64.StdEncoding.EncodeToString([]byte(input)), nil
	case ModeBase64URL:
		return base64.RawURLEncoding.EncodeToString([]byte(input)), nil
	case ModeURL:
		return percentEncode(input, uriUnreserved+uriReserved), nil
	case ModeURLComponent:
		return percentEncode(input, uriUnreserved), nil
	case ModeHTML:
		return html.EscapeString(input), nil
	case ModeUnicode:
		return encodeUnicode(input), nil
	case ModeHex:
		return hex.EncodeToString([]byte(input)), nil
	default: // ModeBinary
		return encodeBinary(input), nil
	}
}

// Decode decodes input according to mode. The input must be valid UTF-8 and a
// well-formed encoding; the result is always valid UTF-8.
//
// Base64, hexadecimal and binary input may be wrapped or grouped with spaces,
// tabs and line breaks. Base64 is accepted with or without its "=" padding.
func Decode(mode, input string) (string, error) {
	if !isMode(mode) {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedMode, mode)
	}
	if !utf8.ValidString(input) {
		return "", fmt.Errorf("%w: the input is not valid UTF-8", ErrInvalidText)
	}
	switch mode {
	case ModeBase64:
		return decodeBase64(input, base64.StdEncoding, base64.RawStdEncoding)
	case ModeBase64URL:
		return decodeBase64(input, base64.URLEncoding, base64.RawURLEncoding)
	case ModeURL:
		return percentDecode(input, uriReserved)
	case ModeURLComponent:
		return percentDecode(input, "")
	case ModeHTML:
		return html.UnescapeString(input), nil
	case ModeUnicode:
		return decodeUnicode(input)
	case ModeHex:
		raw, err := hex.DecodeString(stripSpace(input))
		if err != nil {
			return "", fmt.Errorf("%w: hexadecimal needs an even number of the digits 0-9 and a-f", ErrInvalidEncoding)
		}
		return textFromBytes(raw)
	default: // ModeBinary
		return decodeBinary(input)
	}
}

func isMode(mode string) bool {
	switch mode {
	case ModeBase64, ModeBase64URL, ModeURL, ModeURLComponent, ModeHTML, ModeUnicode, ModeHex, ModeBinary:
		return true
	}
	return false
}

// stripSpace removes the whitespace allowed inside Base64, hexadecimal and
// binary input: space, tab, carriage return and line feed.
func stripSpace(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		}
		return r
	}, s)
}

// textFromBytes returns decoded bytes as text, refusing anything that is not
// valid UTF-8 instead of silently replacing it.
func textFromBytes(raw []byte) (string, error) {
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("%w: the decoded bytes are not UTF-8 text", ErrInvalidText)
	}
	return string(raw), nil
}

func decodeBase64(input string, padded, unpadded *base64.Encoding) (string, error) {
	cleaned := stripSpace(input)
	enc := unpadded
	if strings.HasSuffix(cleaned, "=") {
		enc = padded
	}
	raw, err := enc.DecodeString(cleaned)
	if err != nil {
		return "", fmt.Errorf("%w: not Base64 in this alphabet, or wrongly padded", ErrInvalidEncoding)
	}
	return textFromBytes(raw)
}

const upperHex = "0123456789ABCDEF"

// percentEncode escapes every UTF-8 byte of s that is not in keep as %XX.
func percentEncode(s, keep string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		c := s[i]
		if c < utf8.RuneSelf && strings.IndexByte(keep, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperHex[c>>4])
		b.WriteByte(upperHex[c&0x0F])
	}
	return b.String()
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// hexOctet parses the two hexadecimal digits of a "%XX" escape at s[i:].
func hexOctet(s string, i int) (byte, bool) {
	if i+3 > len(s) || s[i] != '%' {
		return 0, false
	}
	hi, ok1 := unhex(s[i+1])
	lo, ok2 := unhex(s[i+2])
	return hi<<4 | lo, ok1 && ok2
}

// percentDecode implements the Decode operation of ECMAScript, which backs
// decodeURI and decodeURIComponent. Escapes must spell out valid UTF-8, and an
// escape that stands for a character in preserve is left exactly as written,
// because decoding it would change what the URL means.
func percentDecode(s, preserve string) (string, error) {
	malformed := fmt.Errorf("%w: malformed percent-encoding", ErrInvalidEncoding)
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '%' {
			b.WriteByte(s[i])
			i++
			continue
		}
		first, ok := hexOctet(s, i)
		if !ok {
			return "", malformed
		}
		if first < utf8.RuneSelf {
			if strings.IndexByte(preserve, first) >= 0 {
				b.WriteString(s[i : i+3])
			} else {
				b.WriteByte(first)
			}
			i += 3
			continue
		}

		// A multi-byte character: the lead byte announces how many escapes
		// belong together, and together they must be one valid code point.
		var octets [utf8.UTFMax]byte
		n := 0
		for mask := byte(0x80); first&mask != 0; mask >>= 1 {
			n++
		}
		if n == 1 || n > utf8.UTFMax {
			return "", malformed
		}
		for j := range n {
			octet, ok := hexOctet(s, i+3*j)
			if !ok {
				return "", malformed
			}
			octets[j] = octet
		}
		// DecodeRune reports an invalid sequence as a one-byte RuneError; a
		// genuine U+FFFD is three bytes long and passes.
		if _, size := utf8.DecodeRune(octets[:n]); size != n {
			return "", malformed
		}
		b.Write(octets[:n])
		i += 3 * n
	}
	return b.String(), nil
}

const lowerHex = "0123456789abcdef"

// encodeUnicode writes every code point as \uXXXX, or as \u{X…} beyond the
// Basic Multilingual Plane.
func encodeUnicode(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 6)
	for _, r := range s {
		if r <= 0xFFFF {
			b.WriteString(`\u`)
			for shift := 12; shift >= 0; shift -= 4 {
				b.WriteByte(lowerHex[r>>shift&0xF])
			}
			continue
		}
		b.WriteString(`\u{`)
		started := false
		for shift := 20; shift >= 0; shift -= 4 {
			if digit := r >> shift & 0xF; digit != 0 || started {
				b.WriteByte(lowerHex[digit])
				started = true
			}
		}
		b.WriteByte('}')
	}
	return b.String()
}

// hexRun parses exactly n hexadecimal digits at s[i:], n being at most 8.
// A value too large for a rune, which eight digits can spell, comes back as
// one past the last code point so that the caller rejects it; letting it wrap
// around to a negative number would turn it into a replacement character.
func hexRun(s string, i, n int) (rune, bool) {
	if i+n > len(s) {
		return 0, false
	}
	var v uint32
	for _, c := range []byte(s[i : i+n]) {
		digit, ok := unhex(c)
		if !ok {
			return 0, false
		}
		v = v<<4 | uint32(digit)
	}
	if v > utf8.MaxRune {
		return utf8.MaxRune + 1, true
	}
	return rune(v), true
}

func isSurrogate(r rune) bool {
	return r >= 0xD800 && r <= 0xDFFF
}

// decodeUnicode replaces \uXXXX, \u{X…} and \UXXXXXXXX escapes in one pass,
// so the output of one escape is never read as the start of another. A
// \uD83D\uDE00 style surrogate pair becomes one character. Every \u or \U
// must begin a complete escape of a real character: a truncated escape, a
// value above U+10FFFF or a surrogate without its partner is an error.
// Other backslash sequences are left as they are.
func decodeUnicode(s string) (string, error) {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '\\' || i+1 >= len(s) || (s[i+1] != 'u' && s[i+1] != 'U') {
			b.WriteByte(s[i])
			i++
			continue
		}

		var r rune
		next := 0
		switch {
		case s[i+1] == 'U':
			v, ok := hexRun(s, i+2, 8)
			if !ok {
				return "", fmt.Errorf("%w: \\U needs exactly 8 hexadecimal digits", ErrInvalidEncoding)
			}
			r, next = v, i+10
		case i+2 < len(s) && s[i+2] == '{':
			j := i + 3
			for ; j < len(s); j++ {
				digit, ok := unhex(s[j])
				if !ok {
					break
				}
				if r = r<<4 | rune(digit); r > utf8.MaxRune {
					return "", fmt.Errorf("%w: \\u{…} is beyond U+10FFFF", ErrInvalidEncoding)
				}
			}
			if j == i+3 || j >= len(s) || s[j] != '}' {
				return "", fmt.Errorf("%w: \\u{…} needs hexadecimal digits and a closing brace", ErrInvalidEncoding)
			}
			next = j + 1
		default:
			v, ok := hexRun(s, i+2, 4)
			if !ok {
				return "", fmt.Errorf("%w: \\u needs exactly 4 hexadecimal digits", ErrInvalidEncoding)
			}
			r, next = v, i+6
			if r >= 0xD800 && r <= 0xDBFF {
				// A high surrogate is only meaningful with its low partner.
				low, ok := rune(0), false
				if next+1 < len(s) && s[next] == '\\' && s[next+1] == 'u' {
					low, ok = hexRun(s, next+2, 4)
				}
				if !ok || low < 0xDC00 || low > 0xDFFF {
					return "", fmt.Errorf("%w: \\u%04x is half of a surrogate pair", ErrInvalidEncoding, r)
				}
				r, next = 0x10000+(r-0xD800)<<10+(low-0xDC00), next+6
			}
		}
		if isSurrogate(r) || r > utf8.MaxRune {
			return "", fmt.Errorf("%w: U+%04X is not a character", ErrInvalidEncoding, r)
		}
		b.WriteRune(r)
		i = next
	}
	return b.String(), nil
}

// encodeBinary writes each UTF-8 byte as eight binary digits, with a space
// between bytes.
func encodeBinary(s string) string {
	if s == "" {
		return ""
	}
	out := make([]byte, 0, len(s)*9-1)
	for i := range len(s) {
		if i > 0 {
			out = append(out, ' ')
		}
		for bit := 7; bit >= 0; bit-- {
			out = append(out, '0'+s[i]>>bit&1)
		}
	}
	return string(out)
}

func decodeBinary(input string) (string, error) {
	bits := stripSpace(input)
	if len(bits)%8 != 0 {
		return "", fmt.Errorf("%w: binary needs groups of 8 digits", ErrInvalidEncoding)
	}
	raw := make([]byte, len(bits)/8)
	for i := range len(bits) {
		switch bits[i] {
		case '0':
		case '1':
			raw[i/8] |= 0x80 >> (i % 8)
		default:
			return "", fmt.Errorf("%w: binary uses only the digits 0 and 1", ErrInvalidEncoding)
		}
	}
	return textFromBytes(raw)
}
