package devserver

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testHeaders = `# comment
/*
  X-Content-Type-Options: nosniff
  Content-Security-Policy: default-src 'none'
  Access-Control-Allow-Origin: *

/assets/*
  Cache-Control: public, max-age=31536000, immutable
  ! Access-Control-Allow-Origin

/
  Cache-Control: no-cache
/tools/*
  Cache-Control: no-cache
/sw.js
  Cache-Control: no-cache
`

// site writes a small site into a new directory and returns a handler for it.
func site(t *testing.T) (*Handler, string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"index.html":                 "<h1>home</h1>",
		"404.html":                   "<h1>not found</h1>",
		"about/index.html":           "<h1>about</h1>",
		"tools/encoder/index.html":   "<h1>encoder</h1>",
		"assets/app.1234abcd.js":     "export const x = 1;",
		"assets/styles.1234abcd.css": "body{}",
		"wasm/mod.1234abcd.wasm":     "\x00asm",
		"sw.js":                      "// sw",
		"manifest.json":              "{}",
		"favicon.svg":                "<svg/>",
		"robots.txt":                 "User-agent: *",
		"data.bin":                   "\x01\x02",
		"_headers":                   testHeaders,
		".libreutils-build":          "sentinel",
		".well-known/secret.txt":     "hidden",
		"empty/.keep":                "",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	handler, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { handler.Close() })
	return handler, dir
}

func request(handler http.Handler, method, target string, header ...string) *http.Response {
	req := httptest.NewRequest(method, "http://example.test/", http.NoBody)
	// The path is set directly so that odd ones reach the handler as written.
	req.URL.Path, req.URL.RawQuery, _ = strings.Cut(target, "?")
	req.URL.RawPath = ""
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder.Result()
}

func body(t *testing.T, res *http.Response) string {
	t.Helper()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAddresses(t *testing.T) {
	handler, _ := site(t)
	for _, tc := range []struct {
		target      string
		status      int
		contains    string // in the body, or the Location of a redirect
		contentType string
	}{
		{"/", 200, "home", "text/html; charset=utf-8"},
		{"/about/", 200, "about", "text/html; charset=utf-8"},
		{"/tools/encoder/", 200, "encoder", "text/html; charset=utf-8"},
		{"/assets/app.1234abcd.js", 200, "export", "text/javascript; charset=utf-8"},
		{"/assets/styles.1234abcd.css", 200, "body", "text/css; charset=utf-8"},
		{"/wasm/mod.1234abcd.wasm", 200, "asm", "application/wasm"},
		{"/manifest.json", 200, "{}", "application/json"},
		{"/favicon.svg", 200, "svg", "image/svg+xml"},
		{"/robots.txt", 200, "User-agent", "text/plain; charset=utf-8"},
		{"/data.bin", 200, "\x01\x02", "application/octet-stream"},
		// The address rules of the production host.
		{"/about", 308, "/about/", ""},
		{"/about?x=1", 308, "/about/?x=1", ""},
		{"/about/index.html", 308, "/about/", ""},
		{"/index.html", 308, "/", ""},
		{"/404.html", 308, "/404", ""},
		{"/404", 200, "not found", "text/html; charset=utf-8"},
		{"/about//", 308, "/about/", ""},
		{"/tools/../about/", 308, "/about/", ""},
		// Unknown addresses get the 404 page with the 404 status.
		{"/nope", 404, "not found", "text/html; charset=utf-8"},
		{"/tools/nope/", 404, "not found", "text/html; charset=utf-8"},
		{"/nope.html", 404, "not found", "text/html; charset=utf-8"},
		// Directories are never listed.
		{"/assets/", 404, "not found", "text/html; charset=utf-8"},
		{"/assets", 404, "not found", "text/html; charset=utf-8"},
		{"/empty/", 404, "not found", "text/html; charset=utf-8"},
		// Files that belong to the build, not to the site.
		{"/_headers", 404, "not found", "text/html; charset=utf-8"},
		{"/.libreutils-build", 404, "not found", "text/html; charset=utf-8"},
		{"/.well-known/secret.txt", 404, "not found", "text/html; charset=utf-8"},
		{"/empty/.keep", 404, "not found", "text/html; charset=utf-8"},
		// Attempts to leave the directory.
		{"/../../../etc/passwd", 308, "/etc/passwd", ""},
		{"/etc/passwd", 404, "not found", "text/html; charset=utf-8"},
		{"/..\\..\\secret", 404, "not found", "text/html; charset=utf-8"},
		{"/assets/app.1234abcd.js\x00.html", 404, "not found", "text/html; charset=utf-8"},
		{"//example.org/", 308, "/example.org/", ""},
	} {
		res := request(handler, http.MethodGet, tc.target)
		text := body(t, res)
		res.Body.Close()
		if res.StatusCode != tc.status {
			t.Errorf("GET %q: status %d, want %d", tc.target, res.StatusCode, tc.status)
			continue
		}
		if tc.status == 308 {
			if location := res.Header.Get("Location"); location != tc.contains {
				t.Errorf("GET %q: redirected to %q, want %q", tc.target, location, tc.contains)
			}
			continue
		}
		if !strings.Contains(text, tc.contains) {
			t.Errorf("GET %q: body %q, want it to contain %q", tc.target, text, tc.contains)
		}
		if got := res.Header.Get("Content-Type"); got != tc.contentType {
			t.Errorf("GET %q: content type %q, want %q", tc.target, got, tc.contentType)
		}
		if strings.Contains(text, "sentinel") || strings.Contains(text, "hidden") || strings.Contains(text, "root:") {
			t.Errorf("GET %q: leaked a file that must not be served", tc.target)
		}
	}
}

func TestMethods(t *testing.T) {
	handler, _ := site(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions, "PROPFIND"} {
		res := request(handler, method, "/")
		res.Body.Close()
		if res.StatusCode != http.StatusMethodNotAllowed || res.Header.Get("Allow") != "GET, HEAD" {
			t.Errorf("%s: status %d, Allow %q", method, res.StatusCode, res.Header.Get("Allow"))
		}
	}
	for _, target := range []string{"/", "/nope"} {
		res := request(handler, http.MethodHead, target)
		text := body(t, res)
		res.Body.Close()
		if text != "" {
			t.Errorf("HEAD %s returned a body: %q", target, text)
		}
		if res.Header.Get("Content-Length") == "" || res.Header.Get("Content-Type") == "" {
			t.Errorf("HEAD %s lacks the headers of the answer", target)
		}
	}
}

func TestHeadersAreApplied(t *testing.T) {
	handler, _ := site(t)
	for _, tc := range []struct {
		target       string
		cacheControl string
		corsAllowed  bool
	}{
		{"/", "no-cache", true},
		{"/tools/encoder/", "no-cache", true},
		{"/sw.js", "no-cache", true},
		{"/about/", "", true},
		{"/assets/app.1234abcd.js", "public, max-age=31536000, immutable", false},
		{"/wasm/mod.1234abcd.wasm", "", true},
		{"/nope", "", true},
		{"/about", "", true}, // also on a redirect
	} {
		res := request(handler, http.MethodGet, tc.target)
		res.Body.Close()
		if got := res.Header.Get("Cache-Control"); got != tc.cacheControl {
			t.Errorf("%s: Cache-Control %q, want %q", tc.target, got, tc.cacheControl)
		}
		if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Content-Security-Policy") != "default-src 'none'" {
			t.Errorf("%s: the headers for every address are missing", tc.target)
		}
		if got := res.Header.Get("Access-Control-Allow-Origin") != ""; got != tc.corsAllowed {
			t.Errorf("%s: Access-Control-Allow-Origin present = %v, want %v", tc.target, got, tc.corsAllowed)
		}
	}
}

func TestRevalidation(t *testing.T) {
	handler, dir := site(t)
	first := request(handler, http.MethodGet, "/sw.js")
	first.Body.Close()
	tag := first.Header.Get("ETag")
	if tag == "" {
		t.Fatal("no ETag")
	}
	again := request(handler, http.MethodGet, "/sw.js", "If-None-Match", tag)
	again.Body.Close()
	if again.StatusCode != http.StatusNotModified {
		t.Errorf("an unchanged file was sent again: status %d", again.StatusCode)
	}
	// The file is read on every request, so a rebuilt site is served at once.
	if err := os.WriteFile(filepath.Join(dir, "sw.js"), []byte("// new"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed := request(handler, http.MethodGet, "/sw.js", "If-None-Match", tag)
	changedBody := body(t, changed)
	changed.Body.Close()
	if changed.StatusCode != http.StatusOK || changedBody != "// new" || changed.Header.Get("ETag") == tag {
		t.Errorf("a changed file was not sent: status %d", changed.StatusCode)
	}
	partial := request(handler, http.MethodGet, "/assets/app.1234abcd.js", "Range", "bytes=0-5")
	partialBody := body(t, partial)
	partial.Body.Close()
	if partial.StatusCode != http.StatusPartialContent || partialBody != "export" {
		t.Errorf("range request: status %d", partial.StatusCode)
	}
}

func TestLinksOutOfTheDirectoryAreNotFollowed(t *testing.T) {
	handler, dir := site(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("top secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "leak.txt")); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(dir, "leakdir")); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/leak.txt", "/leakdir/secret.txt", "/leakdir/"} {
		res := request(handler, http.MethodGet, target)
		text := body(t, res)
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound || strings.Contains(text, "top secret") {
			t.Errorf("GET %s: status %d, body %q", target, res.StatusCode, text)
		}
	}
}

func TestWithoutHeadersOrNotFoundPage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("home"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer handler.Close()
	res := request(handler, http.MethodGet, "/")
	if res.StatusCode != 200 || body(t, res) != "home" {
		t.Errorf("status %d", res.StatusCode)
	}
	res.Body.Close()
	res = request(handler, http.MethodGet, "/nope")
	if res.StatusCode != 404 || !strings.Contains(body(t, res), "404") {
		t.Errorf("status %d", res.StatusCode)
	}
	res.Body.Close()

	if _, err := New(filepath.Join(dir, "missing")); err == nil {
		t.Error("New accepted a directory that does not exist")
	}
	if err := os.WriteFile(filepath.Join(dir, "_headers"), []byte("  X: orphan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir); err == nil {
		t.Error("New accepted a _headers file it cannot parse")
	}
}

func TestParseHeaders(t *testing.T) {
	for name, input := range map[string]string{
		"header before a path":  "  X-A: 1\n",
		"pattern without slash": "assets/*\n  X-A: 1\n",
		"two wildcards":         "/*/x/*\n  X-A: 1\n",
		"placeholder":           "/tools/:slug\n  X-A: 1\n",
		"unsupported scheme":    "ftp://example.org/*\n  X-A: 1\n",
		"url without path":      "https://example.org\n  X-A: 1\n",
		"url bad host":          "https://*.pages.dev/*\n  X-A: 1\n",
		"url empty placeholder": "https://:.pages.dev/*\n  X-A: 1\n",
		"no colon":              "/*\n  X-A 1\n",
		"no value":              "/*\n  X-A:\n",
		"bad name":              "/*\n  X A: 1\n",
		"bad name to remove":    "/*\n  ! X A\n",
	} {
		if _, err := ParseHeaders([]byte(input)); err == nil {
			t.Errorf("%s: accepted %q", name, input)
		}
	}

	headers, err := ParseHeaders([]byte("/*\n  X-A: one\n\n/x/*\n\tX-A: two\n  X-B: b\n/x/y\n  ! X-B\n/*.js\n  X-JS: yes\nhttps://:project.pages.dev/*\n  X-Robots-Tag: noindex\n"))
	if err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string][3]string{
		"/":       {"one", "", ""},
		"/x/":     {"one, two", "b", ""}, // values of several rules are joined
		"/x/y":    {"one, two", "", ""},  // removed again by a later rule
		"/x":      {"one", "", ""},
		"/a/b.js": {"one", "", "yes"},
	} {
		got := http.Header{}
		headers.Apply(target, got)
		if got.Get("X-A") != want[0] || got.Get("X-B") != want[1] || got.Get("X-JS") != want[2] {
			t.Errorf("%s: %v, want %v", target, got, want)
		}
		if got.Get("X-Robots-Tag") != "" {
			t.Errorf("%s: host-scoped rule leaked into local response: %q", target, got.Get("X-Robots-Tag"))
		}
	}
	var none *Headers
	none.Apply("/", http.Header{}) // a site without a _headers file
}

func TestListenDefaultsToThisMachine(t *testing.T) {
	listener, err := Listen(":0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if !IsLoopback(listener) {
		t.Errorf("an address without a host listens on %s", listener.Addr())
	}
	if _, err := Listen("no-port"); err == nil {
		t.Error("Listen accepted an address without a port")
	}
}

func TestServerHasTimeouts(t *testing.T) {
	handler, _ := site(t)
	server := NewServer(handler)
	if server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.WriteTimeout <= 0 || server.IdleTimeout <= 0 || server.MaxHeaderBytes <= 0 {
		t.Errorf("a limit is missing: %+v", server)
	}

	listener, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve(listener)
	defer server.Close()

	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get("http://" + listener.Addr().String() + "/about")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusPermanentRedirect {
		t.Errorf("status %d over a real connection", res.StatusCode)
	}

	// A raw request that tries to climb out with an encoded path.
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(conn, "GET /%2e%2e/%2e%2e/etc/passwd HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	raw, _ := io.ReadAll(conn)
	if strings.Contains(string(raw), "root:") || !strings.HasPrefix(string(raw), "HTTP/1.1 308") {
		t.Errorf("an encoded traversal was answered with:\n%s", raw)
	}
}
