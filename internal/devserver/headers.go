package devserver

import (
	"bufio"
	"bytes"
	"fmt"
	"net/http"
	"strings"
)

// Headers is a parsed _headers file: the format in which Cloudflare Pages is
// told which HTTP headers to send for which addresses. The local server
// applies the same file, so that what is tested locally is what is deployed.
//
// The supported subset is the one the site uses: comments, rules made of a
// path pattern followed by indented "Name: value" lines, one "*" wildcard per
// pattern, and "! Name" lines that remove a header.
type Headers struct {
	rules []rule
}

type rule struct {
	pattern string
	set     [][2]string
	remove  []string
}

// ParseHeaders reads a _headers file. Anything it does not understand is an
// error: a rule that is silently skipped would be a missing security header.
func ParseHeaders(data []byte) (*Headers, error) {
	headers := &Headers{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for number := 1; scanner.Scan(); number++ {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fail := func(format string, args ...any) error {
			return fmt.Errorf("_headers line %d: %s", number, fmt.Sprintf(format, args...))
		}

		if line[0] != ' ' && line[0] != '\t' {
			switch {
			case !strings.HasPrefix(trimmed, "/"):
				return nil, fail("a rule must start with a path beginning with /, got %q", trimmed)
			case strings.Count(trimmed, "*") > 1:
				return nil, fail("more than one * in %q", trimmed)
			case strings.ContainsAny(trimmed, ": \t"):
				return nil, fail("unsupported pattern %q", trimmed)
			}
			headers.rules = append(headers.rules, rule{pattern: trimmed})
			continue
		}

		if len(headers.rules) == 0 {
			return nil, fail("a header appears before any path")
		}
		current := &headers.rules[len(headers.rules)-1]
		if name, ok := strings.CutPrefix(trimmed, "!"); ok {
			name = strings.TrimSpace(name)
			if !validName(name) {
				return nil, fail("invalid header name %q", name)
			}
			current.remove = append(current.remove, name)
			continue
		}
		name, value, ok := strings.Cut(trimmed, ":")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || !validName(name) || value == "" {
			return nil, fail("expected \"Name: value\", got %q", trimmed)
		}
		current.set = append(current.set, [2]string{name, value})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("_headers: %w", err)
	}
	return headers, nil
}

func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func (r rule) matches(path string) bool {
	prefix, suffix, wildcard := strings.Cut(r.pattern, "*")
	if !wildcard {
		return path == r.pattern
	}
	return len(path) >= len(prefix)+len(suffix) && strings.HasPrefix(path, prefix) && strings.HasSuffix(path, suffix)
}

// Apply sets on header everything the rules say for the path. As on
// Cloudflare Pages, every matching rule applies, in the order of the file,
// and a header set by several of them gets their values joined by a comma.
func (h *Headers) Apply(path string, header http.Header) {
	if h == nil {
		return
	}
	for _, rule := range h.rules {
		if !rule.matches(path) {
			continue
		}
		for _, name := range rule.remove {
			header.Del(name)
		}
		for _, pair := range rule.set {
			if existing := header.Get(pair[0]); existing != "" {
				header.Set(pair[0], existing+", "+pair[1])
			} else {
				header.Set(pair[0], pair[1])
			}
		}
	}
}
