package httpheaders

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func mustParse(t *testing.T, text string) Message {
	t.Helper()
	m, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func names(m Message) []string {
	out := make([]string, len(m.Headers))
	for i, h := range m.Headers {
		out[i] = h.Name
	}
	return out
}

func TestParseKinds(t *testing.T) {
	for _, tc := range []struct {
		text, kind, start string
		headers           []string
	}{
		{"HTTP/2 200\nContent-Type: text/html\n", "response", "HTTP/2 200", []string{"Content-Type"}},
		{"HTTP/1.1 404 Not Found\r\nServer: nginx\r\nX-A: b\r\n\r\n<html>body: not a header</html>", "response", "HTTP/1.1 404 Not Found", []string{"Server", "X-A"}},
		{"GET /index.html HTTP/1.1\nHost: example.com\nAccept: */*", "request", "GET /index.html HTTP/1.1", []string{"Host", "Accept"}},
		{"Content-Type: text/plain\nX-One: 1", "headers", "", []string{"Content-Type", "X-One"}},
		{"\n\n  \nHTTP/1.0 301\nLocation: /next", "response", "HTTP/1.0 301", []string{"Location"}},
		{"HTTP/2 200\n:status: 200\nX-A: b", "response", "HTTP/2 200", []string{":status", "X-A"}},
		{"Name: value\n\tcontinued", "headers", "", []string{"Name"}},
	} {
		m := mustParse(t, tc.text)
		if m.Kind != tc.kind || m.Start != tc.start || !slices.Equal(names(m), tc.headers) {
			t.Errorf("%q: got %+v", tc.text, m)
		}
		if len(m.Problems) != 0 {
			t.Errorf("%q: problems %v", tc.text, m.Problems)
		}
	}
}

func TestParseCurlWithRedirect(t *testing.T) {
	m := mustParse(t, "HTTP/1.1 301 Moved Permanently\r\nLocation: https://example.com/\r\nServer: a\r\n\r\nHTTP/2 200\r\nContent-Type: text/html\r\n\r\n<!doctype html>\r\nHTTP/9 not: a header")
	if m.Kind != "response" || m.Start != "HTTP/2 200" || m.Responses != 2 || !slices.Equal(names(m), []string{"Content-Type"}) {
		t.Errorf("got %+v", m)
	}
	if m.Headers[0].Line != 6 {
		t.Errorf("the header is on line %d", m.Headers[0].Line)
	}
}

func TestParseFoldsContinuations(t *testing.T) {
	m := mustParse(t, "Content-Security-Policy: default-src 'self';\n  img-src data:\nX: y")
	if got := m.Headers[0].Value; got != "default-src 'self'; img-src data:" {
		t.Errorf("folded value %q", got)
	}
	if len(m.Headers) != 2 || m.Headers[1].Line != 3 {
		t.Errorf("got %+v", m.Headers)
	}
}

func TestParseProblems(t *testing.T) {
	m := mustParse(t, "Content-Type text/html\nGood: yes\n: no name\nBad Name: x\nSpaced : y\n continued before\n")
	want := []string{
		`line 1 has no colon, so it is not a header: "Content-Type text/html"`,
		"line 3 has no header name before the colon",
		`line 4: "Bad Name" is not a valid header name, because names cannot contain spaces or special characters`,
		`line 5: there is a space before the colon in "Spaced", which HTTP does not allow`,
	}
	var got []string
	for _, p := range m.Problems {
		got = append(got, p.Message)
	}
	if !slices.Equal(got, want) {
		t.Errorf("problems:\n%q\nwant\n%q", got, want)
	}
	if !slices.Equal(names(m), []string{"Good", "Spaced"}) {
		t.Errorf("headers %v", names(m))
	}

	// Without a single header, the problems are all there is.
	m = mustParse(t, "this is not\nan http message")
	if len(m.Headers) != 0 || len(m.Problems) != 2 || m.Kind != "headers" {
		t.Errorf("got %+v", m)
	}
	long := mustParse(t, strings.Repeat("x", 100))
	if !strings.Contains(long.Problems[0].Message, strings.Repeat("x", 60)+`..."`) {
		t.Errorf("a long line is not clipped: %q", long.Problems[0].Message)
	}
}

func TestParseEmpty(t *testing.T) {
	for _, text := range []string{"", "   ", "\n\r\n\t \n"} {
		if _, err := Parse(text); !errors.Is(err, ErrEmpty) {
			t.Errorf("Parse(%q) = %v", text, err)
		}
	}
}

func explain(name, value string) Explained { return Explain(Header{Name: name, Value: value, Line: 1}) }

func partText(e Explained, label string) (Part, bool) {
	for _, p := range e.Parts {
		if p.Label == label {
			return p, true
		}
	}
	return Part{}, false
}

func TestExplainCSP(t *testing.T) {
	e := explain("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' https://cdn.example.com *.example.org; img-src data: blob:; upgrade-insecure-requests; script-src 'none'; weird-src x")
	if !e.Known || !strings.Contains(e.Summary, "Limits where") {
		t.Errorf("summary %q", e.Summary)
	}
	want := []string{"default-src", "script-src", "img-src", "upgrade-insecure-requests", "script-src", "weird-src"}
	var got []string
	for _, p := range e.Parts {
		got = append(got, p.Label)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("directives %v", got)
	}
	script := e.Parts[1]
	if script.Level != LevelWarn || !strings.Contains(script.Text, "'unsafe-inline' (inline code)") || !strings.Contains(script.Text, "https://cdn.example.com (that address)") ||
		!strings.Contains(script.Text, "*.example.org (every subdomain of example.org)") || !strings.Contains(script.Text, "Risk: 'unsafe-inline' lets any inline script run") {
		t.Errorf("script-src: %+v", script)
	}
	if e.Parts[0].Level != "" || e.Parts[3].Text != "Turns http:// addresses of the page's resources into https://." {
		t.Errorf("default-src or upgrade: %+v %+v", e.Parts[0], e.Parts[3])
	}
	if e.Parts[4].Level != LevelWarn || !strings.Contains(e.Parts[4].Text, "Repeated") || !strings.Contains(e.Parts[5].Text, "does not know") {
		t.Errorf("repeat: %+v %+v", e.Parts[4], e.Parts[5])
	}
	// A nonce or a hash makes 'unsafe-inline' harmless, so it is not a risk.
	safe := explain("Content-Security-Policy", "script-src 'nonce-abc' 'unsafe-inline'")
	if safe.Parts[0].Level != "" {
		t.Errorf("a nonce with unsafe-inline is %+v", safe.Parts[0])
	}
}

func TestExplainHSTS(t *testing.T) {
	for _, tc := range []struct {
		value string
		level string
		text  string
	}{
		{"max-age=31536000; includeSubDomains; preload", LevelOK, "31536000 seconds (1 year)"},
		{"max-age=300", LevelWarn, "300 seconds (5 minutes)"},
		{"max-age=0", LevelBad, "switches HSTS off"},
		{"max-age=abc", LevelBad, "whole number"},
		{"max-age=\"63072000\"", LevelOK, "63072000 seconds (2 years)"},
	} {
		p, ok := partText(explain("Strict-Transport-Security", tc.value), "max-age")
		if !ok || p.Level != tc.level || !strings.Contains(p.Text, tc.text) {
			t.Errorf("%q: %+v", tc.value, p)
		}
	}
	none := explain("Strict-Transport-Security", "includeSubDomains")
	if p, _ := partText(none, "max-age"); p.Level != LevelBad || !strings.Contains(p.Text, "Missing") {
		t.Errorf("no max-age: %+v", none.Parts)
	}
	pre := explain("Strict-Transport-Security", "max-age=60; preload")
	if p, _ := partText(pre, "preload"); p.Level != LevelWarn {
		t.Errorf("preload without the conditions: %+v", p)
	}
	if p, _ := partText(explain("Strict-Transport-Security", "max-age=31536000"), "includeSubDomains"); !strings.Contains(p.Text, "not covered") {
		t.Errorf("missing includeSubDomains: %+v", p)
	}
}

func TestExplainCacheControl(t *testing.T) {
	e := explain("Cache-Control", "public, max-age=86400, s-maxage=abc, no-store, custom=1, immutable")
	want := map[string][2]string{
		"public":   {"", "Any cache may store"},
		"max-age":  {"", "86400 seconds (1 day)"},
		"s-maxage": {LevelWarn, "whole number of seconds"},
		"no-store": {"", "must not be stored"},
		"custom":   {"", "Value: 1."},
	}
	for label, w := range want {
		p, ok := partText(e, label)
		if !ok || p.Level != w[0] || !strings.Contains(p.Text, w[1]) {
			t.Errorf("%s: %+v", label, p)
		}
	}
}

func TestExplainSetCookie(t *testing.T) {
	e := explain("Set-Cookie", "id=a3fWa; Expires=Thu, 21 Oct 2027 07:28:00 GMT; Max-Age=3600; Domain=example.com; Path=/; SameSite=None; HttpOnly")
	if p, _ := partText(e, "Cookie"); !strings.Contains(p.Text, "Named id, with a value of 5 characters") {
		t.Errorf("cookie: %+v", p)
	}
	for label, want := range map[string]string{"max-age": "3600 seconds (1 hour)", "samesite": "Sent on every cross-site request", "httponly": "Hidden from JavaScript", "Secure": "Missing", "SameSite=None": "reject"} {
		if p, ok := partText(e, label); !ok || !strings.Contains(p.Text, want) {
			t.Errorf("%s: %+v", label, p)
		}
	}
	if p, _ := partText(e, "SameSite=None"); p.Level != LevelBad {
		t.Errorf("SameSite=None without Secure is %s", p.Level)
	}
	if p, ok := partText(e, "HttpOnly"); ok {
		t.Errorf("HttpOnly is set but reported missing: %+v", p)
	}
	prefix := explain("Set-Cookie", "__Host-sid=1; Secure; Path=/app; Domain=example.com")
	if p, ok := partText(prefix, "__Host- prefix"); !ok || p.Level != LevelBad {
		t.Errorf("__Host- cookie: %+v", prefix.Parts)
	}
	if p, _ := partText(explain("Set-Cookie", "novalue"), "Cookie"); p.Level != LevelBad {
		t.Errorf("a cookie without a pair: %+v", p)
	}
}

func TestExplainTheRest(t *testing.T) {
	for _, tc := range []struct {
		name, value, label, level, text string
	}{
		{"Access-Control-Allow-Origin", "*", "Any origin", "", "Every website"},
		{"Access-Control-Allow-Origin", "null", "null origin", LevelWarn, "Sandboxed"},
		{"Access-Control-Allow-Origin", "https://a.example", "Origin", LevelOK, "Only pages from https://a.example"},
		{"Access-Control-Allow-Origin", "a.example", "Origin", LevelBad, "not an origin"},
		{"Access-Control-Allow-Credentials", "true", "Credentials", "", "Cookies and HTTP authentication"},
		{"Access-Control-Allow-Credentials", "yes", "Credentials", LevelBad, "only valid value is true"},
		{"Access-Control-Allow-Methods", "GET, POST,,", "Methods", "", "Allowed: GET, POST."},
		{"Access-Control-Allow-Headers", "*", "Headers", "", "not honoured"},
		{"Access-Control-Max-Age", "7200", "max-age", "", "7200 seconds (2 hours)"},
		{"Permissions-Policy", `camera=(), geolocation=(self "https://maps.example"), usb=*, fancy=(self)`, "camera", LevelOK, "Controls the camera. Off for every origin"},
		{"Permissions-Policy", `camera=(), geolocation=(self "https://maps.example"), usb=*, fancy=(self)`, "geolocation", "", "Allowed for this origin, https://maps.example."},
		{"Permissions-Policy", `camera=(), geolocation=(self "https://maps.example"), usb=*, fancy=(self)`, "usb", LevelWarn, "every origin"},
		{"Permissions-Policy", `camera=(), geolocation=(self "https://maps.example"), usb=*, fancy=(self)`, "fancy", "", "A browser feature. Allowed for this origin."},
		{"X-Frame-Options", "deny", "DENY", LevelOK, "any frame"},
		{"X-Frame-Options", "ALLOW-FROM https://a", "ALLOW-FROM", LevelWarn, "Obsolete"},
		{"X-Frame-Options", "maybe", "Value", LevelBad, "DENY or SAMEORIGIN"},
		{"X-Content-Type-Options", "NoSniff", "nosniff", LevelOK, "declared type"},
		{"X-Content-Type-Options", "sniff", "Value", LevelWarn, "only valid value"},
		{"ETag", `W/"abc"`, "Weak", "", "equivalent"},
		{"ETag", `abc`, "Format", LevelWarn, "double quotes"},
		{"Vary", "Accept-Encoding, *", "Accept-Encoding", "", "compression the client supports"},
		{"Vary", "Accept-Encoding, *", "*", LevelWarn, "cannot reuse"},
		{"Referrer-Policy", "no-referrer, strict-origin-when-cross-origin", "Fallbacks", "", "last one it understands"},
		{"Referrer-Policy", "unsafe-url", "unsafe-url", LevelWarn, "leaks paths"},
		{"Referrer-Policy", "nope", "nope", LevelBad, "Not a valid policy"},
		{"Content-Type", "Text/HTML; charset=UTF-8", "Media type", "", "text/html."},
		{"Content-Type", "Text/HTML; charset=UTF-8", "charset", "", "decoded as UTF-8"},
		{"Content-Length", "1843", "Size", "", "1843 bytes."},
		{"Server", "nginx/1.25.3", "Version", LevelWarn, "known bugs"},
		{"Server", "cloudflare", "Software", "", "without a version"},
		{"X-Powered-By", "PHP/8.3", "Technology", LevelWarn, "Remove it"},
		{"Cross-Origin-Opener-Policy", "same-origin", "same-origin", "", "Only the same origin."},
		{"Cross-Origin-Embedder-Policy", "unsafe-none", "unsafe-none", LevelWarn, "protection is off"},
		{"Cross-Origin-Resource-Policy", "maybe", "Value", LevelBad, "Not a value this tool knows"},
		{"X-XSS-Protection", "1; mode=block", "1", LevelWarn, "Content-Security-Policy"},
		{"X-XSS-Protection", "0", "0", LevelOK, "recommended"},
		{"Cookie", "a=1; b=2; c", "Cookies", "", "Sends 3 cookies: a, b, c."},
		{"Authorization", "Basic dXNlcjpwYXNz", "Basic", LevelWarn, "not encryption"},
		{"Authorization", "Bearer abc", "Bearer", "", "Credentials of the Bearer scheme"},
		{"Content-Disposition", `attachment; filename="report.pdf"`, "filename", "", "report.pdf"},
	} {
		e := explain(tc.name, tc.value)
		p, ok := partText(e, tc.label)
		if !ok || p.Level != tc.level || !strings.Contains(p.Text, tc.text) {
			t.Errorf("%s: %s: got %+v (parts %+v)", tc.name, tc.value, p, e.Parts)
		}
	}
	// Headers without a special reading still get their summary.
	if e := explain("Date", "Tue, 15 Nov 1994 08:12:31 GMT"); !e.Known || len(e.Parts) != 0 || e.Summary != "When the response was generated." {
		t.Errorf("Date: %+v", e)
	}
	if e := explain("X-Request-Id", "abc"); !e.Known {
		t.Errorf("X-Request-Id: %+v", e)
	}
	if e := explain("X-Custom-Thing", "1"); e.Known || !strings.Contains(e.Summary, "extension header") {
		t.Errorf("X-Custom-Thing: %+v", e)
	}
	if e := explain("Custom", "1"); e.Known || !strings.Contains(e.Summary, "no explanation") {
		t.Errorf("Custom: %+v", e)
	}
	if e := explain(":status", "200"); !e.Known {
		t.Errorf(":status: %+v", e)
	}
}

func auditOf(t *testing.T, text string) Audit {
	t.Helper()
	return RunAudit(mustParse(t, text))
}

func findings(a Audit, check string) []Finding {
	var out []Finding
	for _, f := range a.Findings {
		if f.Check == check {
			out = append(out, f)
		}
	}
	return out
}

func TestAuditSamples(t *testing.T) {
	want := map[string]struct {
		score   int
		grade   string
		present int
	}{"hardened": {100, "A+", 7}, "insecure": {16, "F", 0}, "cors": {25, "F", 0}}
	if len(Samples) != len(want) {
		t.Fatalf("%d samples", len(Samples))
	}
	for _, s := range Samples {
		a := auditOf(t, s.Text)
		w := want[s.Key]
		if !a.Applicable || a.Score != w.score || a.Grade != w.grade || len(a.Present) != w.present || len(a.Present)+len(a.Missing) != len(SecurityHeaders) {
			t.Errorf("%s: %+v", s.Key, a)
		}
		m := mustParse(t, s.Text)
		if len(m.Problems) != 0 {
			t.Errorf("%s has problems %v", s.Key, m.Problems)
		}
	}
	a := auditOf(t, Samples[1].Text)
	for check, level := range map[string]string{"hsts": LevelBad, "csp": LevelBad, "nosniff": LevelBad, "framing": LevelBad, "referrer": LevelWarn, "cookies": LevelWarn, "cors": LevelBad, "disclosure": LevelWarn} {
		if got := findings(a, check); len(got) == 0 || got[0].Level != level {
			t.Errorf("insecure %s: %+v", check, got)
		}
	}
	if got := findings(a, "cookies"); len(got) != 4 || got[1].Title != "Cookie sessionid: Secure" {
		t.Errorf("cookie findings %+v", got)
	}
	if !strings.Contains(a.Headline, "Grade F, 16 of 100") {
		t.Errorf("headline %q", a.Headline)
	}
}

func TestAuditNotApplicable(t *testing.T) {
	for _, text := range []string{"GET / HTTP/1.1\nHost: a", "garbage"} {
		if a := auditOf(t, text); a.Applicable || a.Score != 0 || len(a.Findings) != 0 {
			t.Errorf("%q: %+v", text, a)
		}
	}
}

func TestAuditCSP(t *testing.T) {
	for _, tc := range []struct {
		csp, level, title string
		details           int
	}{
		{"default-src 'self'; object-src 'none'; base-uri 'self'", LevelOK, "Content-Security-Policy is enforced", 0},
		{"default-src 'self'", LevelOK, "Content-Security-Policy is enforced", 1},
		{"script-src 'self' 'unsafe-inline' 'unsafe-eval'; default-src 'none'; base-uri 'none'", LevelWarn, "risky sources", 2},
		{"default-src * data:; base-uri 'none'", LevelWarn, "risky sources", 2},
		{"img-src 'self'", LevelWarn, "risky sources", 3},
	} {
		a := auditOf(t, "HTTP/1.1 200 OK\nContent-Security-Policy: "+tc.csp)
		got := findings(a, "csp")
		if got[0].Level != tc.level || !strings.Contains(got[0].Title, tc.title) || len(got)-1 != tc.details {
			t.Errorf("%q: %+v", tc.csp, got)
		}
	}
	a := auditOf(t, "HTTP/1.1 200 OK\nContent-Security-Policy-Report-Only: default-src 'self'")
	if got := findings(a, "csp"); got[0].Level != LevelWarn || !strings.Contains(got[0].Title, "report-only") {
		t.Errorf("report only: %+v", got)
	}
}

func TestAuditOthers(t *testing.T) {
	for _, tc := range []struct {
		name, headers, check, level string
	}{
		{"hsts ok", "Strict-Transport-Security: max-age=31536000", "hsts", LevelOK},
		{"hsts short", "Strict-Transport-Security: max-age=3600", "hsts", LevelWarn},
		{"hsts off", "Strict-Transport-Security: max-age=0", "hsts", LevelBad},
		{"hsts junk", "Strict-Transport-Security: includeSubDomains", "hsts", LevelBad},
		{"nosniff wrong", "X-Content-Type-Options: sniff", "nosniff", LevelWarn},
		{"frame ancestors", "Content-Security-Policy: frame-ancestors 'self'", "framing", LevelOK},
		{"frame ancestors any", "Content-Security-Policy: frame-ancestors *", "framing", LevelWarn},
		{"xfo sameorigin", "X-Frame-Options: SAMEORIGIN", "framing", LevelOK},
		{"xfo allow-from", "X-Frame-Options: ALLOW-FROM https://a", "framing", LevelWarn},
		{"referrer unsafe", "Referrer-Policy: unsafe-url", "referrer", LevelWarn},
		{"referrer unknown", "Referrer-Policy: nope", "referrer", LevelWarn},
		{"referrer fallback", "Referrer-Policy: unsafe-url, same-origin", "referrer", LevelOK},
		{"permissions open", "Permissions-Policy: camera=*, microphone=()", "permissions", LevelWarn},
		{"permissions ok", "Permissions-Policy: camera=()", "permissions", LevelOK},
		{"coop none", "Cross-Origin-Opener-Policy: unsafe-none", "coop", LevelWarn},
		{"cookie none secure", "Set-Cookie: a=1; Secure; HttpOnly; SameSite=None", "cookies", LevelOK},
		{"cookie bad pair", "Set-Cookie: junk", "cookies", LevelBad},
		{"cookie prefix", "Set-Cookie: __Secure-a=1; HttpOnly; SameSite=Lax", "cookies", LevelBad},
		{"cors wildcard", "Access-Control-Allow-Origin: *", "cors", LevelOK},
		{"cors null", "Access-Control-Allow-Origin: null", "cors", LevelWarn},
		{"cors no vary", "Access-Control-Allow-Origin: https://a.example", "cors", LevelWarn},
		{"cors vary", "Access-Control-Allow-Origin: https://a.example\nVary: Accept, Origin", "cors", LevelOK},
		{"cors wildcard headers", "Access-Control-Allow-Origin: https://a.example\nVary: Origin\nAccess-Control-Allow-Credentials: true\nAccess-Control-Allow-Headers: *", "cors", LevelWarn},
		{"cors credentials alone", "Access-Control-Allow-Credentials: true", "cors", LevelInfo},
		{"banner", "X-AspNet-Version: 4.0.30319", "disclosure", LevelWarn},
		{"server without version", "Server: nginx", "disclosure", LevelOK},
	} {
		a := auditOf(t, "HTTP/1.1 200 OK\n"+tc.headers)
		got := findings(a, tc.check)
		if len(got) == 0 || got[0].Level != tc.level {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
	// Bare header lines are graded like a response.
	if a := auditOf(t, "Strict-Transport-Security: max-age=31536000"); !a.Applicable || !slices.Contains(a.Present, "Strict-Transport-Security") {
		t.Errorf("bare lines: %+v", a)
	}
}

func TestHumanDuration(t *testing.T) {
	for n, want := range map[int64]string{0: "0 seconds", 1: "1 second", 59: "59 seconds", 60: "1 minute", 90: "90 seconds", 3600: "1 hour", 86400: "1 day", 15552000: "180 days", 31536000: "1 year", 63072000: "2 years", 31536001: "31536001 seconds"} {
		if got := humanDuration(n); got != want {
			t.Errorf("humanDuration(%d) = %q, want %q", n, got, want)
		}
	}
	if secondsText(1) != "1 second" || secondsText(45) != "45 seconds" || secondsText(120) != "120 seconds (2 minutes)" {
		t.Errorf("secondsText: %q %q %q", secondsText(1), secondsText(45), secondsText(120))
	}
}
