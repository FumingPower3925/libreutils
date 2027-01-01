// Package httpheaders reads pasted HTTP headers, explains each one and grades
// the security headers of a response.
//
// The browser script in internal/tools/http-headers is the twin of this
// package and the tests hold the two to each other. Nothing is fetched: the
// headers are text, and the audit judges the text alone.
package httpheaders

import (
	"errors"
	"strconv"
	"strings"
)

// ErrEmpty is returned for input without a single character that counts.
var ErrEmpty = errors.New("paste HTTP headers to inspect")

// Header is one header line, with its name as written.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	// Line is the line of the pasted text the header starts on, from one.
	Line int `json:"line"`
}

// Problem is a line that is not a well-formed header.
type Problem struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// Message is what was pasted: a response, a request or bare header lines.
type Message struct {
	// Kind is "response", "request" or "headers".
	Kind string `json:"kind"`
	// Start is the status line or the request line, when there is one.
	Start string `json:"start"`
	// Responses is how many responses the text held; the last one is read.
	Responses int       `json:"responses"`
	Headers   []Header  `json:"headers"`
	Problems  []Problem `json:"problems"`
}

// Get returns the first header of a name, ignoring case.
func (m Message) Get(name string) (Header, bool) {
	for _, h := range m.Headers {
		if lowerASCII(h.Name) == name {
			return h, true
		}
	}
	return Header{}, false
}

// All returns every header of a name, ignoring case.
func (m Message) All(name string) []Header {
	var out []Header
	for _, h := range m.Headers {
		if lowerASCII(h.Name) == name {
			out = append(out, h)
		}
	}
	return out
}

const space = " \t\r\n\f\v"

func trimASCII(s string) string { return strings.Trim(s, space) }

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// fields splits on runs of spaces and tabs.
func fields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' })
}

// splitTrim splits at sep and trims each piece, dropping the empty ones.
func splitTrim(s, sep string) []string {
	var out []string
	for part := range strings.SplitSeq(s, sep) {
		if part = trimASCII(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// clip shortens text for a message, by characters.
func clip(s string) string {
	r := []rune(s)
	if len(r) > 60 {
		return string(r[:60]) + "..."
	}
	return s
}

// parseUint reads a whole number of at most fifteen digits.
func parseUint(s string) (int64, bool) {
	s = trimASCII(s)
	if s == "" || len(s) > 15 {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// humanDuration writes a number of seconds in the largest unit that holds it
// exactly.
func humanDuration(n int64) string {
	plural := func(k int64, unit string) string {
		s := strconv.FormatInt(k, 10) + " " + unit
		if k != 1 {
			s += "s"
		}
		return s
	}
	for _, u := range []struct {
		size int64
		name string
	}{{31536000, "year"}, {86400, "day"}, {3600, "hour"}, {60, "minute"}} {
		if n >= u.size && n%u.size == 0 {
			return plural(n/u.size, u.name)
		}
	}
	return plural(n, "second")
}

// secondsText is a duration as "N seconds (1 year)".
func secondsText(n int64) string {
	human := humanDuration(n)
	plain := strconv.FormatInt(n, 10) + " seconds"
	if n == 1 {
		plain = "1 second"
	}
	if human == plain {
		return plain
	}
	return plain + " (" + human + ")"
}

func isTokenChar(c byte) bool {
	switch {
	case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		return true
	}
	return strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}

func isToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isTokenChar(s[i]) {
			return false
		}
	}
	return true
}

// isDigit and isAlpha are ASCII only.
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// statusLine reads "HTTP/1.1 200 OK" and "HTTP/2 404".
func isStatusLine(line string) bool {
	if !strings.HasPrefix(line, "HTTP/") {
		return false
	}
	rest := line[5:]
	i := 0
	for i < len(rest) && (isDigit(rest[i]) || rest[i] == '.') {
		i++
	}
	if i == 0 || i >= len(rest) || (rest[i] != ' ' && rest[i] != '\t') {
		return false
	}
	code := trimASCII(rest[i:])
	if len(code) < 3 {
		return false
	}
	for j := range 3 {
		if !isDigit(code[j]) {
			return false
		}
	}
	return len(code) == 3 || code[3] == ' ' || code[3] == '\t'
}

// isRequestLine reads "GET /path HTTP/1.1".
func isRequestLine(line string) bool {
	parts := fields(line)
	if len(parts) != 3 {
		return false
	}
	for i := 0; i < len(parts[0]); i++ {
		if c := parts[0][i]; c < 'A' || c > 'Z' {
			return false
		}
	}
	if !strings.HasPrefix(parts[2], "HTTP/") || len(parts[2]) == 5 {
		return false
	}
	for i := 5; i < len(parts[2]); i++ {
		if c := parts[2][i]; !isDigit(c) && c != '.' {
			return false
		}
	}
	return true
}

// Parse reads pasted headers: a response or a request with its first line,
// the output of curl -i (of which the last response counts), or plain
// "Name: value" lines. What follows the blank line after the headers is a
// body and is ignored. A line that is not a header is reported in Problems
// and the rest is still read.
func Parse(raw string) (Message, error) {
	text := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	if trimASCII(text) == "" {
		return Message{}, ErrEmpty
	}
	lines := strings.Split(text, "\n")
	n := len(lines)
	msg := Message{Kind: "headers", Headers: []Header{}, Problems: []Problem{}}

	i := 0
	for i < n && trimASCII(lines[i]) == "" {
		i++
	}
	for {
		block := Message{Kind: "headers", Responses: msg.Responses, Headers: []Header{}, Problems: []Problem{}}
		if i < n {
			switch first := trimASCII(lines[i]); {
			case isStatusLine(first):
				block.Kind, block.Start = "response", first
				block.Responses++
				i++
			case isRequestLine(first):
				block.Kind, block.Start = "request", first
				i++
			}
		}
		for i < n {
			line := lines[i]
			number := i + 1
			i++
			if trimASCII(line) == "" {
				break
			}
			if line[0] == ' ' || line[0] == '\t' {
				if len(block.Headers) == 0 {
					block.Problems = append(block.Problems, Problem{number, "line " + strconv.Itoa(number) + " continues a header, but there is no header before it"})
					continue
				}
				last := &block.Headers[len(block.Headers)-1]
				last.Value = trimASCII(last.Value + " " + trimASCII(line))
				continue
			}
			from := 0
			if line[0] == ':' {
				from = 1
			}
			colon := strings.IndexByte(line[from:], ':')
			if colon < 0 {
				if from == 1 && (len(line) == 1 || line[1] == ' ' || line[1] == '\t') {
					block.Problems = append(block.Problems, Problem{number, "line " + strconv.Itoa(number) + " has no header name before the colon"})
					continue
				}
				block.Problems = append(block.Problems, Problem{number, "line " + strconv.Itoa(number) + " has no colon, so it is not a header: \"" + clip(trimASCII(line)) + "\""})
				continue
			}
			colon += from
			name, value := line[:colon], trimASCII(line[colon+1:])
			if spaced := strings.TrimRight(name, " \t"); spaced != name {
				block.Problems = append(block.Problems, Problem{number, "line " + strconv.Itoa(number) + ": there is a space before the colon in \"" + clip(spaced) + "\", which HTTP does not allow"})
				name = spaced
			}
			if !isToken(strings.TrimPrefix(name, ":")) {
				block.Problems = append(block.Problems, Problem{number, "line " + strconv.Itoa(number) + ": \"" + clip(name) + "\" is not a valid header name, because names cannot contain spaces or special characters"})
				continue
			}
			block.Headers = append(block.Headers, Header{Name: name, Value: value, Line: number})
		}
		msg = block
		// A redirect or an interim response leaves another one after it.
		if block.Kind == "response" && i < n && isStatusLine(trimASCII(lines[i])) {
			continue
		}
		break
	}
	return msg, nil
}
