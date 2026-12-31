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
// path pattern (or a host-scoped http/https URL pattern) followed by indented
// "Name: value" lines, one "*" wildcard per path pattern, and "! Name" lines
// that remove a header.
type Headers struct {
	rules []rule
}

type rule struct {
	host    string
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
			host, path, err := parsePattern(trimmed)
			if err != nil {
				return nil, fail("%s", err)
			}
			headers.rules = append(headers.rules, rule{host: host, pattern: path})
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

func parsePattern(pattern string) (host, path string, err error) {
	if strings.ContainsAny(pattern, " \t") {
		return "", "", fmt.Errorf("unsupported pattern %q", pattern)
	}
	if rest, ok := strings.CutPrefix(pattern, "https://"); ok {
		return parseURLPattern(pattern, rest)
	}
	if rest, ok := strings.CutPrefix(pattern, "http://"); ok {
		return parseURLPattern(pattern, rest)
	}
	if !strings.HasPrefix(pattern, "/") {
		return "", "", fmt.Errorf("a rule must start with a path beginning with /, got %q", pattern)
	}
	if err := validatePathPattern(pattern); err != nil {
		return "", "", err
	}
	return "", pattern, nil
}

func parseURLPattern(full, rest string) (host, path string, err error) {
	host, pathRest, ok := strings.Cut(rest, "/")
	if !ok || !validHostPattern(host) {
		return "", "", fmt.Errorf("unsupported pattern %q", full)
	}
	path = "/" + pathRest
	if err := validatePathPattern(path); err != nil {
		return "", "", err
	}
	return host, path, nil
}

func validatePathPattern(path string) error {
	switch {
	case strings.Count(path, "*") > 1:
		return fmt.Errorf("more than one * in %q", path)
	case strings.ContainsAny(path, ": \t"):
		return fmt.Errorf("unsupported pattern %q", path)
	}
	return nil
}

func validHostPattern(host string) bool {
	if host == "" {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "" {
			return false
		}
		if name, ok := strings.CutPrefix(label, ":"); ok {
			if !validName(name) {
				return false
			}
			continue
		}
		for _, c := range label {
			if !isHostChar(c) {
				return false
			}
		}
	}
	return true
}

func isHostChar(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-'
}

func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !isHostChar(c) && c != '_' {
			return false
		}
	}
	return true
}

func (r rule) matches(path string) bool {
	// Host-scoped rules (such as https://:project.pages.dev/*, which keeps
	// search engines from indexing the <project>.pages.dev deployment alias
	// while production is libreutils.org) do not apply on the local
	// development server.
	if r.host != "" {
		return false
	}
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
