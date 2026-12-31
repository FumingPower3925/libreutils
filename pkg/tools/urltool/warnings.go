package urltool

import "strings"

// Warning is something about a URL that is legal to write but worth a second
// look. Code is stable; Message is for people.
type Warning struct {
	Code    string
	Message string
}

// The codes of Warnings, in the order Warnings lists them.
const (
	WarnCredentials = "credentials"
	WarnBadEscape   = "bad-escape"
	WarnBadUTF8     = "invalid-utf8"
	WarnUnsafe      = "unsafe-chars"
	WarnMixed       = "mixed-encoding"
)

// Not credentials, whatever the words in them suggest.
//
//nolint:gosec // G101 reads the word password in the text
var explanations = map[string]string{
	WarnCredentials: "The URL carries a user name or password. Anyone who sees the link can read them, and they end up in logs and history.",
	WarnBadEscape:   "A % is not followed by two hex digits, so it is not a valid percent-escape.",
	WarnBadUTF8:     "A percent-escape stands for bytes that are not valid UTF-8 text.",
	WarnUnsafe:      "Some characters (spaces, quotes, angle brackets or letters beyond ASCII) are written as they are and should be percent-encoded.",
	WarnMixed:       "The encoding is mixed: the URL has both percent-escapes and raw characters beyond ASCII, or escapes in capitals and in lower case.",
}

// unsafeByte reports whether c should have been percent-encoded when it
// appears as itself in the user information, path, query or fragment.
func unsafeByte(c byte) bool {
	return c >= 0x80 || c <= 0x20 || c == 0x7f || strings.IndexByte(`"<>\^`+"`{|}", c) >= 0
}

// Warnings inspects a URL for credentials and for encoding that is broken,
// unsafe or inconsistent, and lists what it finds in a fixed order.
func (u URL) Warnings() []Warning {
	has := map[string]bool{}
	flag := func(code string) { has[code] = true }
	if u.Username != "" || u.Password != "" {
		flag(WarnCredentials)
	}

	var rawHigh, escHigh, upper, lowerCase bool
	for _, part := range []string{u.Username, u.Password, u.Path, u.Query, u.Fragment} {
		d := decode(part, false)
		if d.badEscape {
			flag(WarnBadEscape)
		}
		if d.badUTF8 {
			flag(WarnBadUTF8)
		}
		for i := 0; i < len(part); i++ {
			c := part[i]
			if b, ok := escapeAt(part, i); ok {
				if b >= 0x80 {
					escHigh = true
				}
				for _, h := range []byte{part[i+1], part[i+2]} {
					if h >= 'a' && h <= 'f' {
						lowerCase = true
					} else if h >= 'A' && h <= 'F' {
						upper = true
					}
				}
				i += 2
				continue
			}
			if unsafeByte(c) {
				flag(WarnUnsafe)
			}
			if c >= 0x80 {
				rawHigh = true
			}
		}
	}
	if rawHigh && escHigh || upper && lowerCase {
		flag(WarnMixed)
	}

	warnings := []Warning{}
	for _, code := range []string{WarnCredentials, WarnBadEscape, WarnBadUTF8, WarnUnsafe, WarnMixed} {
		if has[code] {
			warnings = append(warnings, Warning{Code: code, Message: explanations[code]})
		}
	}
	return warnings
}
