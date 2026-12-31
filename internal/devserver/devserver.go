// Package devserver serves a built site from disk for local use and for the
// end-to-end tests. It behaves like the production host, Cloudflare Pages,
// where that matters to the site: it applies the site's _headers file, uses
// the same address rules (/about/ for about/index.html, /404 for 404.html),
// and answers unknown addresses with 404.html and status 404.
//
// It is deliberately small and strict: read-only, GET and HEAD only, no
// directory listings, no hidden files, nothing outside the directory it was
// given, and timeouts on every connection.
package devserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

// maxFileSize bounds what is read into memory to answer one request.
const maxFileSize = 64 << 20

// contentTypes covers the kinds of files the site consists of. The table is
// fixed, so that answers do not depend on what the machine's MIME database
// happens to say.
var contentTypes = map[string]string{
	".css":   "text/css; charset=utf-8",
	".html":  "text/html; charset=utf-8",
	".ico":   "image/x-icon",
	".js":    "text/javascript; charset=utf-8",
	".json":  "application/json",
	".png":   "image/png",
	".svg":   "image/svg+xml",
	".txt":   "text/plain; charset=utf-8",
	".wasm":  "application/wasm",
	".xml":   "application/xml",
	".map":   "application/json",
	".woff2": "font/woff2",
}

// Handler serves one directory.
type Handler struct {
	root    *os.Root
	headers *Headers
}

// New returns a handler for the site in dir. The _headers file of the site,
// if there is one, is read once, here.
func New(dir string) (*Handler, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	handler := &Handler{root: root}
	data, err := root.ReadFile("_headers")
	switch {
	case err == nil:
		if handler.headers, err = ParseHeaders(data); err != nil {
			root.Close()
			return nil, err
		}
	case !errors.Is(err, fs.ErrNotExist):
		root.Close()
		return nil, err
	}
	return handler, nil
}

// Close releases the directory.
func (h *Handler) Close() error {
	return h.root.Close()
}

// hidden reports whether an address names something that is part of the
// build but not of the site: the hosting configuration and dot files.
func hidden(clean string) bool {
	for segment := range strings.SplitSeq(strings.Trim(clean, "/"), "/") {
		if strings.HasPrefix(segment, ".") || segment == "_headers" || segment == "_redirects" {
			return true
		}
	}
	return false
}

// read returns the content of a regular file inside the root.
func (h *Handler) read(name string) ([]byte, bool) {
	file, err := h.root.Open(name)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileSize {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize))
	return data, err == nil
}

func (h *Handler) isDir(name string) bool {
	info, err := h.root.Stat(name)
	return err == nil && info.IsDir()
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	requested := r.URL.Path
	h.headers.Apply(requested, w.Header())

	clean := path.Clean("/" + requested)
	if strings.HasSuffix(requested, "/") && clean != "/" {
		clean += "/"
	}
	if strings.ContainsAny(requested, "\\\x00") || hidden(clean) {
		h.notFound(w, r)
		return
	}
	if clean != requested {
		h.redirect(w, r, clean)
		return
	}

	name := strings.TrimPrefix(clean, "/")
	switch {
	case clean == "/" || strings.HasSuffix(clean, "/"):
		// A directory address is its index page, or nothing: directories
		// are never listed.
		if data, ok := h.read(name + "index.html"); ok {
			h.serve(w, r, "index.html", data, http.StatusOK)
			return
		}
	case strings.HasSuffix(clean, "/index.html"):
		h.redirect(w, r, strings.TrimSuffix(clean, "index.html"))
		return
	case strings.HasSuffix(clean, ".html"):
		// Pages are addressed without the extension.
		if _, ok := h.read(name); ok {
			h.redirect(w, r, strings.TrimSuffix(clean, ".html"))
			return
		}
	case h.isDir(name):
		if _, ok := h.read(name + "/index.html"); ok {
			h.redirect(w, r, clean+"/")
			return
		}
	default:
		if data, ok := h.read(name); ok {
			h.serve(w, r, name, data, http.StatusOK)
			return
		}
		if data, ok := h.read(name + ".html"); ok {
			h.serve(w, r, name+".html", data, http.StatusOK)
			return
		}
	}
	h.notFound(w, r)
}

func (h *Handler) redirect(w http.ResponseWriter, r *http.Request, target string) {
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	// A location that does not start with a single slash could name another host.
	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		h.notFound(w, r)
		return
	}
	//nolint:gosec // G710: target is validated to be a single-slash relative path
	http.Redirect(w, r, target, http.StatusPermanentRedirect)
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	if data, ok := h.read("404.html"); ok {
		h.serve(w, r, "404.html", data, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", contentTypes[".txt"])
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, "404 page not found\n")
	}
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request, name string, data []byte, status int) {
	contentType, known := contentTypes[strings.ToLower(path.Ext(name))]
	if !known {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	if status != http.StatusOK {
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		w.WriteHeader(status)
		if r.Method != http.MethodHead {
			//nolint:gosec // G705: serves static site files read from the build output directory
			_, _ = w.Write(data)
		}
		return
	}
	// An entity tag lets the browser re-check a file without fetching it
	// again, which is what "Cache-Control: no-cache" asks it to do.
	sum := sha256.Sum256(data)
	w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:12])+`"`)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

// Listen opens the address the server will use. An address without a host,
// such as ":8080", means this machine only: a development server has no
// business being reachable from the network unless that is asked for
// explicitly, for example with "0.0.0.0:8080".
func Listen(addr string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("listen address %q: %w", addr, err)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return (&net.ListenConfig{}).Listen(context.Background(), "tcp", net.JoinHostPort(host, port))
}

// IsLoopback reports whether a listener can only be reached from this machine.
func IsLoopback(listener net.Listener) bool {
	tcp, ok := listener.Addr().(*net.TCPAddr)
	return ok && tcp.IP.IsLoopback()
}

// NewServer wraps a handler in an HTTP server with limits on how long a
// client may take over each part of a request, and on the size of its headers.
func NewServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
}
