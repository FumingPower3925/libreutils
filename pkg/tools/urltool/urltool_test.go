package urltool

import (
	"fmt"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want URL
	}{
		{"https://example.com", URL{Scheme: "https", HasAuthority: true, Host: "example.com"}},
		{"  https://example.com/a/b?x=1&y=2#top \n", URL{Scheme: "https", HasAuthority: true, Host: "example.com", Path: "/a/b", HasQuery: true, Query: "x=1&y=2", HasFragment: true, Fragment: "top"}},
		{"http://user:p%40ss@host.test:8080/p", URL{Scheme: "http", HasAuthority: true, Username: "user", Password: "p%40ss", Host: "host.test", Port: "8080", Path: "/p"}},
		{"http://user@host", URL{Scheme: "http", HasAuthority: true, Username: "user", Host: "host"}},
		{"http://a:b@c@host/", URL{Scheme: "http", HasAuthority: true, Username: "a", Password: "b@c", Host: "host", Path: "/"}},
		{"http://[2001:db8::1]:8080/status", URL{Scheme: "http", HasAuthority: true, Host: "[2001:db8::1]", Port: "8080", Path: "/status"}},
		{"http://[::1]/", URL{Scheme: "http", HasAuthority: true, Host: "[::1]", Path: "/"}},
		{"myapp://open/item/42?ref=email#s", URL{Scheme: "myapp", HasAuthority: true, Host: "open", Path: "/item/42", HasQuery: true, Query: "ref=email", HasFragment: true, Fragment: "s"}},
		{"file:///etc/hosts", URL{Scheme: "file", HasAuthority: true, Path: "/etc/hosts"}},
		{"mailto:someone@example.com?subject=Hi", URL{Scheme: "mailto", Path: "someone@example.com", HasQuery: true, Query: "subject=Hi"}},
		{"urn:isbn:0451450523", URL{Scheme: "urn", Path: "isbn:0451450523"}},
		{"data:text/plain;base64,SGk=", URL{Scheme: "data", Path: "text/plain;base64,SGk="}},
		{"https://example.com?", URL{Scheme: "https", HasAuthority: true, Host: "example.com", HasQuery: true}},
		{"https://example.com#", URL{Scheme: "https", HasAuthority: true, Host: "example.com", HasFragment: true}},
		{"https://example.com/?a=b?c#d#e", URL{Scheme: "https", HasAuthority: true, Host: "example.com", Path: "/", HasQuery: true, Query: "a=b?c", HasFragment: true, Fragment: "d#e"}},
		{"HTTPS://EXAMPLE.com:0443/", URL{Scheme: "HTTPS", HasAuthority: true, Host: "EXAMPLE.com", Port: "0443", Path: "/"}},
		{"https://bücher.example/straße", URL{Scheme: "https", HasAuthority: true, Host: "bücher.example", Path: "/straße"}},
		{"https://example.com:/x", URL{Scheme: "https", HasAuthority: true, Host: "example.com", Path: "/x"}},
		{"https://u:@example.com/", URL{Scheme: "https", HasAuthority: true, Username: "u", Host: "example.com", Path: "/"}},
		{"git+ssh://git@github.com:22/owner/repo.git", URL{Scheme: "git+ssh", HasAuthority: true, Username: "git", Host: "github.com", Port: "22", Path: "/owner/repo.git"}},
		{"https://example.com/a b", URL{Scheme: "https", HasAuthority: true, Host: "example.com", Path: "/a b"}},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("Parse(%q)\n got %+v\nwant %+v", c.in, got, c.want)
		}
	}
}

func TestParseRefuses(t *testing.T) {
	cases := map[string]string{
		"":                           "there is no URL to read",
		"   \n":                      "there is no URL to read",
		"example.com/path":           "the URL has no scheme: start it with something like https://",
		"://example.com":             "the scheme must start with a letter",
		"1http://x":                  "the scheme must start with a letter",
		"ht tp://x":                  "the scheme has a character a scheme cannot have",
		"http:example.com":           "a http URL needs // after the scheme",
		"HTTPS:/x":                   "a https URL needs // after the scheme",
		"http://":                    "the host is empty",
		"http:///path":               "the host is empty",
		"http://:80/":                "the host is empty",
		"http://exa mple.com/":       "the host has a character a host cannot have",
		"http://a<b>/":               "the host has a character a host cannot have",
		"http://host:99999/":         "the port must be a number from 0 to 65535",
		"http://host:65536/":         "the port must be a number from 0 to 65535",
		"http://host:80a/":           "the port must be a number from 0 to 65535",
		"http://host:1234567/":       "the port must be a number from 0 to 65535",
		"http://[::1/":               "the IPv6 address is not valid",
		"http://[]/":                 "the IPv6 address is not valid",
		"http://[1.2.3.4]/":          "the IPv6 address is not valid",
		"http://[::g]/":              "the IPv6 address is not valid",
		"http://[::1]x/":             "only a port can follow an IPv6 address",
		"http://a:b:c/":              "the host has a character a host cannot have",
		"https://example.com/a\tb":   "the URL contains control characters or line breaks",
		"https://example.com/\x00":   "the URL contains control characters or line breaks",
		"https://example.com/a\nb":   "the URL contains control characters or line breaks",
		"https://example.com/\x7f":   "the URL contains control characters or line breaks",
		"https://user:pw@:80":        "the host is empty",
		"https://[::1]:99999/":       "the port must be a number from 0 to 65535",
		"https://exam\\ple.com/":     "the host has a character a host cannot have",
		"https://example.com:80:80/": "the host has a character a host cannot have",
	}
	for in, want := range cases {
		if _, err := Parse(in); err == nil || err.Error() != want {
			t.Errorf("Parse(%q) error = %v, want %q", in, err, want)
		}
	}
}

// Whatever Parse accepts comes back unchanged, but for the colons that
// carry nothing.
func TestStringRoundTrip(t *testing.T) {
	for _, in := range []string{
		"https://example.com", "https://example.com/", "https://example.com/a/b/", "https://example.com/?", "https://example.com/#",
		"https://u:p@example.com:8443/a%20b?x=%41&y=1+2#f%2Fg", "http://[2001:db8::1]:8080/s?v=1", "file:///a/b", "file://host/share",
		"mailto:a@b.c?subject=x%20y", "tel:+1-555-0100", "javascript:void(0)", "myapp://x", "myapp:", "a:b", "x://y?z", "x://y#z",
		"https://example.com/a b?c d#e f", "https://example.com//a///b", "ws://h:1/", "https://bücher.example/straße?q=ü#é",
		"https://example.com/%zz%2", "https://example.com/?a=1&&b=2&", "view-source:https://example.com/",
	} {
		u, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := u.String(); got != in {
			t.Errorf("String(Parse(%q)) = %q", in, got)
		}
	}
	for in, want := range map[string]string{
		"https://example.com:/":      "https://example.com/",
		"https://u:@example.com/":    "https://u@example.com/",
		"  https://example.com/a \n": "https://example.com/a",
	} {
		u, err := Parse(in)
		if err != nil || u.String() != want {
			t.Errorf("String(Parse(%q)) = %q, %v; want %q", in, u.String(), err, want)
		}
	}
}

func TestStringFromParts(t *testing.T) {
	cases := []struct {
		u    URL
		want string
	}{
		{URL{}, ""},
		{URL{Scheme: "https", HasAuthority: true, Host: "h", Path: "p"}, "https://h/p"},
		{URL{Scheme: "https", HasAuthority: true, Host: "h", Password: "pw"}, "https://:pw@h"},
		{URL{Scheme: "mailto", Path: "a@b"}, "mailto:a@b"},
		{URL{Scheme: "x", Path: "p", HasQuery: true, Query: "q", HasFragment: true, Fragment: "f"}, "x:p?q#f"},
		{URL{HasQuery: true, Query: "q"}, "?q"},
		{URL{Scheme: "https", HasAuthority: true, Host: "h", Port: "81"}, "https://h:81"},
	}
	for _, c := range cases {
		if got := c.u.String(); got != c.want {
			t.Errorf("String(%+v) = %q, want %q", c.u, got, c.want)
		}
	}
}

// For URLs both can read, the components are the ones net/url finds.
func TestAgainstNetURL(t *testing.T) {
	for _, in := range []string{
		"https://example.com", "https://example.com/a/b?x=1&y=2#top", "http://user:pass@host.test:8080/p/q?z=%41#frag",
		"http://[2001:db8::1]:8080/status?v=1", "http://[::1]/", "ftp://files.example/pub/", "https://example.com/a%20b/c?d=e%26f",
		"myapp://open/item/42?ref=email#s", "mailto:someone@example.com", "file:///etc/hosts", "https://example.com/?", "wss://s.example:9000/socket",
	} {
		ours, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		theirs, err := url.Parse(in)
		if err != nil {
			t.Fatalf("net/url cannot read %q: %v", in, err)
		}
		pass, _ := theirs.User.Password()
		check := func(what, got, want string) {
			if got != want {
				t.Errorf("%s of %q: got %q, net/url says %q", what, in, got, want)
			}
		}
		check("scheme", ours.Scheme, theirs.Scheme)
		check("user", ours.Username, theirs.User.Username())
		check("password", ours.Password, pass)
		check("hostname", strings.Trim(ours.Host, "[]"), theirs.Hostname())
		check("port", ours.Port, theirs.Port())
		check("raw query", ours.Query, theirs.RawQuery)
		check("fragment", ours.Fragment, theirs.EscapedFragment())
		if theirs.Opaque != "" {
			check("opaque", ours.Path, theirs.Opaque)
		} else {
			check("path", ours.Path, theirs.EscapedPath())
		}
		check("string", ours.String(), theirs.String())

		wantQuery := theirs.Query()
		got := url.Values{}
		for _, p := range ParseQuery(ours.Query) {
			got.Add(p.Key, p.Value)
		}
		if fmt.Sprint(got) != fmt.Sprint(wantQuery) {
			t.Errorf("query of %q: got %v, net/url says %v", in, got, wantQuery)
		}
	}
}

func TestOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://Example.COM/a?b#c":    "https://example.com",
		"https://example.com:443/":     "https://example.com",
		"https://example.com:0443/":    "https://example.com",
		"https://example.com:8443/":    "https://example.com:8443",
		"http://example.com:80":        "http://example.com",
		"http://[2001:DB8::1]:8080/":   "http://[2001:db8::1]:8080",
		"http://example.com:0":         "http://example.com:0",
		"http://example.com:0000":      "http://example.com:0",
		"ftp://u:p@files.example:21/x": "ftp://files.example",
		"wss://s.example:9000":         "wss://s.example:9000",
		"myapp://open/x":               "null",
		"file:///etc/hosts":            "null",
		"mailto:a@b.c":                 "null",
	} {
		u, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q): %v", in, err)
			continue
		}
		if got := u.Origin(); got != want {
			t.Errorf("Origin(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPathSegments(t *testing.T) {
	for in, want := range map[string][]string{
		"https://h":                       {},
		"https://h/":                      {},
		"https://h/a/b/c":                 {"a", "b", "c"},
		"https://h//a///b/":               {"a", "b"},
		"https://h/a%20b/%E2%82%AC/%2F/x": {"a b", "€", "/", "x"},
		"https://h/%zz/%FF":               {"%zz", "%FF"},
		"mailto:a@b.c":                    {"a@b.c"},
	} {
		u, _ := Parse(in)
		if got := u.PathSegments(); !slices.Equal(got, want) {
			t.Errorf("PathSegments(%q) = %q, want %q", in, got, want)
		}
	}
}

// A built URL reads back as what it was built from, whatever the pieces.
func TestParseStringFuzz(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	pick := func(list ...string) string { return list[r.IntN(len(list))] }
	for range 4000 {
		u := URL{Scheme: pick("http", "https", "ftp", "myapp", "file", "git+ssh", "X-1.y"), HasAuthority: true}
		if u.Scheme != "file" || r.IntN(2) == 0 {
			u.Host = pick("example.com", "a", "[::1]", "[2001:db8::7]", "bücher.example", "h-1.test", "%41.test", "1.2.3.4")
		}
		if r.IntN(2) == 0 {
			u.Username = pick("u", "us%20er", "")
			u.Password = pick("p", "p%3Aw", "")
		}
		if r.IntN(2) == 0 {
			u.Port = pick("1", "80", "8080", "65535", "0443")
		}
		u.Path = pick("", "/", "/a", "/a/b/", "/a%20b", "/€", "//x", "/a b")
		if r.IntN(2) == 0 {
			u.HasQuery, u.Query = true, pick("", "a=1", "a=1&a=2&b", "q=%C3%A9+x", "a=b?c", "x=/")
		}
		if r.IntN(2) == 0 {
			u.HasFragment, u.Fragment = true, pick("", "top", "a?b", "a#b", "%zz")
		}
		text := u.String()
		got, err := Parse(text)
		if err != nil {
			t.Fatalf("Parse(%q) from %+v: %v", text, u, err)
		}
		if got != u {
			t.Fatalf("Parse(%q)\n got %+v\nwant %+v", text, got, u)
		}
	}
}
