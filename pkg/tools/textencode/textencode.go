package textencode

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
)

// Supported encoding modes.
const (
	ModeBase64    = "base64"
	ModeBase64URL = "base64url"
	ModeURL       = "url"
	ModeHTML      = "html"
	ModeHex       = "hex"
	ModeUnicode   = "unicode"
)

// ErrUnsupportedMode is returned when an unknown encoding mode is requested.
var ErrUnsupportedMode = errors.New("unsupported encoding mode")

// Modes returns all supported encoding mode identifiers.
func Modes() []string {
	return []string{ModeBase64, ModeBase64URL, ModeURL, ModeHTML, ModeHex, ModeUnicode}
}

// Encode encodes input according to mode.
func Encode(mode, input string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeBase64:
		return base64.StdEncoding.EncodeToString([]byte(input)), nil
	case ModeBase64URL:
		return base64.RawURLEncoding.EncodeToString([]byte(input)), nil
	case ModeURL:
		return encodeURIComponent(input), nil
	case ModeHTML:
		return html.EscapeString(input), nil
	case ModeHex:
		return hex.EncodeToString([]byte(input)), nil
	case ModeUnicode:
		return encodeUnicode(input), nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedMode, mode)
	}
}

// Decode decodes input according to mode.
func Decode(mode, input string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeBase64:
		cleaned := strings.TrimSpace(input)
		raw, err := base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			raw, err = base64.RawStdEncoding.DecodeString(cleaned)
			if err != nil {
				return "", fmt.Errorf("invalid base64: %w", err)
			}
		}
		return string(raw), nil
	case ModeBase64URL:
		cleaned := strings.TrimSpace(input)
		raw, err := base64.RawURLEncoding.DecodeString(cleaned)
		if err != nil {
			raw, err = base64.URLEncoding.DecodeString(cleaned)
			if err != nil {
				return "", fmt.Errorf("invalid base64url: %w", err)
			}
		}
		return string(raw), nil
	case ModeURL:
		out, err := url.PathUnescape(input)
		if err != nil {
			return "", fmt.Errorf("invalid url encoding: %w", err)
		}
		return out, nil
	case ModeHTML:
		return html.UnescapeString(input), nil
	case ModeHex:
		cleaned := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
				return -1
			}
			return r
		}, input)
		raw, err := hex.DecodeString(cleaned)
		if err != nil {
			return "", fmt.Errorf("invalid hex: %w", err)
		}
		return string(raw), nil
	case ModeUnicode:
		return decodeUnicode(input)
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedMode, mode)
	}
}

// encodeURIComponent matches JavaScript encodeURIComponent (RFC 3986 + !'()*).
func encodeURIComponent(s string) string {
	const hexChars = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isURIComponentSafe(c) {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexChars[c>>4])
			b.WriteByte(hexChars[c&0x0F])
		}
	}
	return b.String()
}

func isURIComponentSafe(c byte) bool {
	if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
		return true
	}
	switch c {
	case '-', '_', '.', '!', '~', '*', '\'', '(', ')':
		return true
	default:
		return false
	}
}

func encodeUnicode(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 2)
	for _, r := range s {
		if r <= 0xFFFF {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			fmt.Fprintf(&b, "\\u{%x}", r)
		}
	}
	return b.String()
}

func decodeUnicode(s string) (string, error) {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'u':
				if i+2 < len(s) && s[i+2] == '{' {
					closeIdx := strings.IndexByte(s[i+3:], '}')
					if closeIdx < 1 {
						return "", errors.New("unterminated \\u{...} unicode escape")
					}
					hexStr := s[i+3 : i+3+closeIdx]
					cp, err := strconv.ParseUint(hexStr, 16, 32)
					if err != nil || cp > 0x10FFFF {
						return "", fmt.Errorf("invalid unicode code point %q", hexStr)
					}
					b.WriteRune(rune(cp))
					i = i + 3 + closeIdx + 1
					continue
				}
				if i+6 > len(s) {
					return "", errors.New("truncated \\uXXXX unicode escape")
				}
				cp, err := strconv.ParseUint(s[i+2:i+6], 16, 32)
				if err != nil {
					return "", fmt.Errorf("invalid \\uXXXX escape %q", s[i:i+6])
				}
				// Handle UTF-16 surrogate pairs (\uD800-\uDBFF followed by \uDC00-\uDFFF).
				if cp >= 0xD800 && cp <= 0xDBFF && i+12 <= len(s) && s[i+6] == '\\' && s[i+7] == 'u' {
					low, err2 := strconv.ParseUint(s[i+8:i+12], 16, 32)
					if err2 == nil && low >= 0xDC00 && low <= 0xDFFF {
						combined := 0x10000 + ((cp - 0xD800) << 10) + (low - 0xDC00)
						b.WriteRune(rune(combined))
						i += 12
						continue
					}
				}
				b.WriteRune(rune(cp))
				i += 6
				continue
			case 'U':
				if i+10 > len(s) {
					return "", errors.New("truncated \\UXXXXXXXX unicode escape")
				}
				cp, err := strconv.ParseUint(s[i+2:i+10], 16, 32)
				if err != nil || cp > 0x10FFFF {
					return "", fmt.Errorf("invalid \\UXXXXXXXX escape %q", s[i:i+10])
				}
				b.WriteRune(rune(cp))
				i += 10
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String(), nil
}
