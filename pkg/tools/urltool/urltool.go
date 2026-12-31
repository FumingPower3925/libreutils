// Package urltool is the reference engine of the URL Parser and Builder tool:
// it splits a URL into its components, puts them back together, reads and
// writes query strings, and percent-encodes and decodes text.
//
// It is plain Go with no dependencies, and it is hand-written rather than
// built on net/url so that every decision is spelled out once and the
// browser script (internal/tools/url-parser/tool.js) can make the same ones.
// The tests hold the two to each other, and hold this package to net/url
// wherever net/url has an answer.
//
// Text is handled as UTF-8, and the tests feed both engines valid Unicode
// only: a lone surrogate has no UTF-8 form, so a browser would replace it
// with U+FFFD where Go never sees one.
package urltool

import (
	"errors"
	"strings"
)

// URL is a URL split at the delimiters of RFC 3986, every component kept as
// it was written (percent-escapes are not decoded), so that String gives the
// input back. Only an empty port and an empty password are dropped: a colon
// with nothing after it does not survive.
type URL struct {
	Scheme string
	// HasAuthority is true when the scheme is followed by two slashes, even
	// if nothing follows them, as in file:///etc/hosts.
	HasAuthority bool
	Username     string
	Password     string
	// Host is as written: an IPv6 address keeps its brackets.
	Host        string
	Port        string
	Path        string
	HasQuery    bool
	Query       string
	HasFragment bool
	Fragment    string
}

// special lists the schemes that are always followed by an authority.
var special = map[string]string{"http": "80", "https": "443", "ws": "80", "wss": "443", "ftp": "21"}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isHex(c byte) bool   { return isDigit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// lower is strings.ToLower for ASCII letters only, which is what the browser
// script does too.
func lower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// trim removes ASCII white space from both ends.
func trim(s string) string { return strings.Trim(s, " \t\n\r\f\v") }

// validHostByte reports whether c may appear in a registered name. Bytes
// beyond ASCII are internationalized names and pass.
func validHostByte(c byte) bool {
	return c >= 0x80 || isAlpha(c) || isDigit(c) || strings.IndexByte("-._~%!$&'()*+,;=", c) >= 0
}

func validIPv6(s string) bool {
	if strings.Count(s, ":") < 2 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !isHex(c) && c != ':' && c != '.' {
			return false
		}
	}
	return true
}

// Parse splits input, ignoring white space around it. It follows the generic
// syntax of RFC 3986 and requires what each part needs to mean something: a
// scheme, an authority for the web schemes, a host unless the scheme is
// file, a numeric port. Characters that should be percent-encoded are not an
// error; Warnings reports them.
func Parse(input string) (URL, error) {
	var u URL
	rest := trim(input)
	if rest == "" {
		return u, errors.New("there is no URL to read")
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] < 0x20 || rest[i] == 0x7f {
			return u, errors.New("the URL contains control characters or line breaks")
		}
	}

	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return u, errors.New("the URL has no scheme: start it with something like https://")
	}
	scheme := rest[:colon]
	if scheme == "" || !isAlpha(scheme[0]) {
		return u, errors.New("the scheme must start with a letter")
	}
	for i := 1; i < len(scheme); i++ {
		if c := scheme[i]; !isAlpha(c) && !isDigit(c) && c != '+' && c != '-' && c != '.' {
			return u, errors.New("the scheme has a character a scheme cannot have")
		}
	}
	u.Scheme = scheme
	rest = rest[colon+1:]

	if i := strings.IndexByte(rest, '#'); i >= 0 {
		u.HasFragment, u.Fragment = true, rest[i+1:]
		rest = rest[:i]
	}
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		u.HasQuery, u.Query = true, rest[i+1:]
		rest = rest[:i]
	}

	_, isSpecial := special[lower(scheme)]
	if strings.HasPrefix(rest, "//") {
		u.HasAuthority = true
		rest = rest[2:]
		authority := rest
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			authority, rest = rest[:i], rest[i:]
		} else {
			rest = ""
		}
		if err := u.parseAuthority(authority); err != nil {
			return URL{}, err
		}
	} else if isSpecial {
		return URL{}, errors.New("a " + lower(scheme) + " URL needs // after the scheme")
	}
	u.Path = rest

	if u.Host == "" && u.HasAuthority && lower(u.Scheme) != "file" {
		return URL{}, errors.New("the host is empty")
	}
	return u, nil
}

func (u *URL) parseAuthority(authority string) error {
	hostPort := authority
	if userinfo, rest, found := strings.CutLast(authority, "@"); found {
		hostPort = rest
		u.Username, u.Password, _ = strings.Cut(userinfo, ":")
	}

	port := ""
	switch {
	case strings.HasPrefix(hostPort, "["):
		end := strings.IndexByte(hostPort, ']')
		if end < 0 || !validIPv6(hostPort[1:end]) {
			return errors.New("the IPv6 address is not valid")
		}
		u.Host = hostPort[:end+1]
		after := hostPort[end+1:]
		if after != "" {
			if after[0] != ':' {
				return errors.New("only a port can follow an IPv6 address")
			}
			port = after[1:]
		}
	default:
		host := hostPort
		if i := strings.LastIndexByte(hostPort, ':'); i >= 0 {
			host, port = hostPort[:i], hostPort[i+1:]
		}
		for i := 0; i < len(host); i++ {
			if !validHostByte(host[i]) {
				return errors.New("the host has a character a host cannot have")
			}
		}
		u.Host = host
	}

	if port != "" {
		if len(port) > 5 {
			return errors.New("the port must be a number from 0 to 65535")
		}
		n := 0
		for i := 0; i < len(port); i++ {
			if !isDigit(port[i]) {
				return errors.New("the port must be a number from 0 to 65535")
			}
			n = n*10 + int(port[i]-'0')
		}
		if n > 65535 {
			return errors.New("the port must be a number from 0 to 65535")
		}
		u.Port = port
	}
	return nil
}

// String puts the URL back together. A path that does not start with a slash
// gets one when an authority precedes it, and a password only shows if there
// is a user name or a password to show.
func (u URL) String() string {
	var b strings.Builder
	if u.Scheme != "" {
		b.WriteString(u.Scheme)
		b.WriteByte(':')
	}
	if u.HasAuthority {
		b.WriteString("//")
		if u.Username != "" || u.Password != "" {
			b.WriteString(u.Username)
			if u.Password != "" {
				b.WriteByte(':')
				b.WriteString(u.Password)
			}
			b.WriteByte('@')
		}
		b.WriteString(u.Host)
		if u.Port != "" {
			b.WriteByte(':')
			b.WriteString(u.Port)
		}
		if u.Path != "" && u.Path[0] != '/' {
			b.WriteByte('/')
		}
	}
	b.WriteString(u.Path)
	if u.HasQuery {
		b.WriteByte('?')
		b.WriteString(u.Query)
	}
	if u.HasFragment {
		b.WriteByte('#')
		b.WriteString(u.Fragment)
	}
	return b.String()
}

// Origin is what a browser calls the origin: scheme, host and port, with the
// port left out when it is the scheme's own. Only the web schemes have one;
// everything else is "null".
func (u URL) Origin() string {
	scheme := lower(u.Scheme)
	def, ok := special[scheme]
	if !ok || u.Host == "" {
		return "null"
	}
	origin := scheme + "://" + lower(u.Host)
	if u.Port != "" {
		port := strings.TrimLeft(u.Port, "0")
		if port == "" {
			port = "0"
		}
		if port != def {
			origin += ":" + port
		}
	}
	return origin
}

// PathSegments lists the segments of the path, percent-decoded, without the
// empty ones that slashes at either end or doubled slashes make.
func (u URL) PathSegments() []string {
	segments := []string{}
	for segment := range strings.SplitSeq(u.Path, "/") {
		if segment == "" {
			continue
		}
		decoded, _ := Decode(segment)
		segments = append(segments, decoded)
	}
	return segments
}
