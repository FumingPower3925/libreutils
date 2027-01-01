package httpheaders

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	engine "github.com/FumingPower3925/libreutils/pkg/tools/httpheaders"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Everything the script needs from the page is there, and the page asks the
// script for nothing that is not.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, s := range engine.Samples {
		if !strings.Contains(html, `data-sample="`+s.Key+`"`) || !strings.Contains(html, s.Label) {
			t.Errorf("the page has no button for the sample %s", s.Key)
		}
	}
	for _, want := range []string{`id="hh-input"`, `id="hh-verdict"`, `id="hh-findings"`, `id="hh-headers"`, `id="hh-problems"`, `data-copy-target="hh-input"`, "Nothing is sent", "Security audit"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "fetch("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	if regexp.MustCompile(`https?://`).Match(Tool.Script) {
		for line := range strings.SplitSeq(string(Tool.Script), "\n") {
			// The examples in the explanations are the only addresses, and none is fetched.
			if strings.Contains(line, "http://") && strings.Contains(line, "fetch") {
				t.Errorf("the script may fetch an address: %s", line)
			}
		}
	}
}

// What the harness answers for one pasted text.
type result struct {
	Message   engine.Message     `json:"message"`
	Explained []engine.Explained `json:"explained"`
	Audit     engine.Audit       `json:"audit"`
}

type answer struct {
	Value any    `json:"value"`
	Error string `json:"error"`
}

// generic turns a value into what decoding its JSON gives, so that it can be
// compared with what the script printed.
func generic(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type parityIn struct {
	Texts     []string        `json:"texts"`
	Headers   []engine.Header `json:"headers"`
	Durations []int64         `json:"durations"`
}

type parityOut struct {
	Samples         []engine.Sample `json:"samples"`
	SecurityHeaders []string        `json:"securityHeaders"`
	EmptyError      string          `json:"emptyError"`
	Parses          []answer        `json:"parses"`
	Explains        []any           `json:"explains"`
	Durations       [][2]string     `json:"durations"`
}

var (
	lines = []string{
		"HTTP/2 200", "HTTP/1.1 404 Not Found", "HTTP/1.1 100 Continue", "HTTP/2", "HTTP/ 200", "HTTP/2.0 2000", "GET / HTTP/1.1", "POST /a/b?c=d HTTP/2", "get / HTTP/1.1", "GET / HTTP",
		"Content-Type: text/html; charset=utf-8", "Content-Type: application/json", "Content-Type: multipart/form-data; boundary=----x", "Content-Length: 1843", "Content-Length: many",
		"Cache-Control: public, max-age=31536000, immutable", "Cache-Control: no-store", "Cache-Control: max-age=abc, private", "Cache-Control: max-stale",
		"Strict-Transport-Security: max-age=63072000; includeSubDomains; preload", "Strict-Transport-Security: max-age=300", "Strict-Transport-Security: max-age=0", "Strict-Transport-Security: preload", "strict-transport-security: max-age=\"31536000\"",
		"Content-Security-Policy: default-src 'self'", "Content-Security-Policy: default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https: data: *; frame-ancestors *",
		"Content-Security-Policy: script-src 'nonce-abc' 'strict-dynamic'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'unsafe-inline'", "Content-Security-Policy: img-src 'self' *.cdn.example.com blob:",
		"Content-Security-Policy-Report-Only: default-src 'self'; report-uri /csp", "Content-Security-Policy: ;;", "Content-Security-Policy:",
		"X-Content-Type-Options: nosniff", "X-Content-Type-Options: sniff", "X-Frame-Options: DENY", "X-Frame-Options: SAMEORIGIN", "X-Frame-Options: ALLOW-FROM https://a.example", "X-Frame-Options: nope",
		"Referrer-Policy: no-referrer", "Referrer-Policy: unsafe-url, strict-origin", "Referrer-Policy: bogus", "Referrer-Policy: origin, bogus",
		"Permissions-Policy: camera=(), microphone=(self), geolocation=*, fullscreen=(self \"https://a.example\")", "Permissions-Policy: interest-cohort=()", "Permissions-Policy:",
		"Cross-Origin-Opener-Policy: same-origin", "Cross-Origin-Opener-Policy: unsafe-none", "Cross-Origin-Embedder-Policy: require-corp", "Cross-Origin-Resource-Policy: cross-origin",
		"Set-Cookie: sid=abc; Path=/; Secure; HttpOnly; SameSite=Lax", "Set-Cookie: a=b", "Set-Cookie: t=1; SameSite=None", "Set-Cookie: t=1; SameSite=None; Secure; Partitioned", "Set-Cookie: __Host-x=1; Secure; Path=/; SameSite=Strict; HttpOnly",
		"Set-Cookie: __Host-x=1; Secure; Domain=a.example", "Set-Cookie: __Secure-y=1", "Set-Cookie: novalue", "Set-Cookie: k=v; Max-Age=soon; Expires=Thu, 21 Oct 2027 07:28:00 GMT; Priority=High; Weird=1",
		"Access-Control-Allow-Origin: *", "Access-Control-Allow-Origin: https://app.example.com", "Access-Control-Allow-Origin: null", "Access-Control-Allow-Origin: app.example.com",
		"Access-Control-Allow-Credentials: true", "Access-Control-Allow-Credentials: false", "Access-Control-Allow-Methods: GET, POST", "Access-Control-Allow-Headers: *", "Access-Control-Expose-Headers: X-Total", "Access-Control-Max-Age: 600", "Access-Control-Request-Method: PUT", "Access-Control-Request-Headers: content-type, x-a",
		"Vary: Origin", "Vary: Accept-Encoding, Cookie, Custom", "Vary: *", "ETag: \"abc\"", "ETag: W/\"abc\"", "ETag: abc",
		"Server: nginx", "Server: Apache/2.4.41", "X-Powered-By: PHP/8.3", "X-AspNet-Version: 4.0", "X-XSS-Protection: 0", "X-XSS-Protection: 1; mode=block", "X-Custom: 1", "Date: Tue, 15 Nov 1994 08:12:31 GMT",
		"Cookie: a=1; b=2", "Authorization: Basic dXNlcjpwYXNz", "Authorization: Bearer abc", "Content-Disposition: attachment; filename=\"a.pdf\"", "Content-Disposition: inline",
		"no colon here", ": no name", "Bad Name: x", "Spaced : y", ":status: 200", ":path: /", "::", "  folded continuation", "\tcontinued", "", "", "body text: after a blank line", "Ünicode-Name: värde", "X-Empty:",
	}
)

func randomTexts(rng *rand.Rand, n int) []string {
	var out []string
	for range n {
		var b strings.Builder
		for range rng.IntN(12) + 1 {
			b.WriteString(lines[rng.IntN(len(lines))])
			b.WriteString([]string{"\n", "\r\n", "\n", "\n"}[rng.IntN(4)])
		}
		out = append(out, b.String())
	}
	return out
}

// The script and the Go engine give the same answer for the same text, word
// for word: the parse, every explanation and the whole audit.
func TestScriptMatchesEngine(t *testing.T) {
	in := parityIn{Durations: []int64{0, 1, 59, 60, 61, 3600, 86400, 604800, 15552000, 31536000, 63072000, 31536001, 999999999999999}}
	for _, s := range engine.Samples {
		in.Texts = append(in.Texts, s.Text)
	}
	in.Texts = append(in.Texts, "", "  \n\t\r\n", "\n\nHTTP/2 200\n", "HTTP/1.1 301 Moved\r\nLocation: /\r\n\r\nHTTP/2 200\r\nServer: a\r\n\r\nbody", "HTTP/1.1 100 Continue\n\nHTTP/1.1 200 OK\nA: b\n\nHTTP/1.1 500 Oops\nC: d",
		"GET / HTTP/1.1\nHost: example.com\nAuthorization: Bearer x\n", "Content-Security-Policy: default-src 'self';\n  img-src data:\nX: y", "nonsense", strings.Repeat("y", 100), "x: y\n"+strings.Repeat("z", 100)+" no colon")
	rng := rand.New(rand.NewPCG(3, 5))
	in.Texts = append(in.Texts, randomTexts(rng, 500)...)

	names := []string{
		"content-security-policy", "content-security-policy-report-only", "strict-transport-security", "cache-control", "set-cookie", "access-control-allow-origin", "access-control-allow-credentials",
		"access-control-allow-methods", "access-control-allow-headers", "access-control-expose-headers", "access-control-request-method", "access-control-request-headers", "access-control-max-age",
		"permissions-policy", "x-frame-options", "x-content-type-options", "etag", "vary", "referrer-policy", "content-type", "content-length", "server", "x-powered-by",
		"cross-origin-opener-policy", "cross-origin-embedder-policy", "cross-origin-resource-policy", "x-xss-protection", "cookie", "authorization", "content-disposition", "date", "X-Custom", "Unknown", ":status",
	}
	values := []string{""}
	for _, l := range lines {
		if _, v, ok := strings.Cut(l, ": "); ok {
			values = append(values, v)
		}
	}
	values = append(values, "*", "0", "true", "null", "W/", "  spaced  ", "a;b;c", "a,b,c", "=", ";", ",", "max-age=", "\"\"", "\"quoted\"", "ÀÉÎ", "日本語 text; x=ü")
	for _, name := range names {
		for _, value := range values {
			in.Headers = append(in.Headers, engine.Header{Name: name, Value: value, Line: 1})
		}
	}

	var got parityOut
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	if !reflect.DeepEqual(got.Samples, engine.Samples) {
		t.Errorf("the script offers other samples than the engine")
	}
	if !slices.Equal(got.SecurityHeaders, engine.SecurityHeaders) {
		t.Errorf("the script audits %v, the engine %v", got.SecurityHeaders, engine.SecurityHeaders)
	}
	if got.EmptyError != engine.ErrEmpty.Error() {
		t.Errorf("the script says %q for empty input, the engine %q", got.EmptyError, engine.ErrEmpty)
	}
	for i, text := range in.Texts {
		var want answer
		if m, err := engine.Parse(text); err != nil {
			want.Error = err.Error()
		} else {
			want.Value = generic(t, result{m, engine.ExplainAll(m), engine.RunAudit(m)})
		}
		if !reflect.DeepEqual(got.Parses[i], want) {
			g, _ := json.MarshalIndent(got.Parses[i], "", " ")
			w, _ := json.MarshalIndent(want, "", " ")
			t.Errorf("text %q differs:\nscript %s\nengine %s", text, firstDiff(g, w), firstDiff(w, g))
			if t.Failed() {
				break
			}
		}
	}
	bad := 0
	for i, h := range in.Headers {
		if want := generic(t, engine.Explain(h)); !reflect.DeepEqual(got.Explains[i], want) {
			if bad++; bad <= 5 {
				t.Errorf("Explain(%q, %q): script %v, engine %v", h.Name, h.Value, got.Explains[i], want)
			}
		}
	}
	for i, n := range in.Durations {
		if got.Durations[i][0] == "" || got.Durations[i][1] == "" {
			t.Errorf("no duration for %d", n)
		}
	}
}

// firstDiff shows the neighbourhood of the first difference between two texts.
func firstDiff(a, b []byte) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	from := max(0, i-80)
	return fmt.Sprintf("...%s", a[from:min(len(a), i+160)])
}

func TestScriptParses(t *testing.T) {
	jstest.Check(t, "http-headers/tool.js", Tool.Script, true)
}
