package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/site"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

// write creates a file and the directories above it.
func write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tree returns every file below dir with the digest of its content, and
// every directory with an empty digest.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil || rel == "." {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			found[rel+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		found[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// names returns what a directory holds.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, entry := range entries {
		out = append(out, entry.Name())
	}
	return out
}

func TestCheckOutput(t *testing.T) {
	base := t.TempDir()
	// The temporary directory may itself be reached through a link.
	base, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	dir := func(name string, files ...string) string {
		full := filepath.Join(base, name)
		if err := os.MkdirAll(full, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			write(t, filepath.Join(full, file), "x")
		}
		return full
	}

	missing := filepath.Join(base, "missing", "deeper")
	empty := dir("empty")
	previous := dir("previous", sentinel, "index.html", "assets/core.js")
	foreign := dir("foreign", "holiday.jpg")
	module := dir("module", "go.mod", sentinel)
	repository := dir("repository", ".git/HEAD", sentinel)
	file := filepath.Join(base, "file")
	write(t, file, "x")
	marked := dir("marked", "notes.txt")
	// A directory named like the mark does not make a previous build.
	if err := os.Mkdir(filepath.Join(marked, sentinel), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		dir       string
		force     bool
		wantError string
	}{
		{name: "a directory that does not exist", dir: missing},
		{name: "an empty directory", dir: empty},
		{name: "a previous build", dir: previous},
		{name: "a previous build, forced", dir: previous, force: true},
		{name: "other files", dir: foreign, wantError: "was not made by this tool"},
		{name: "other files, forced", dir: foreign, force: true},
		{name: "a directory named like the mark", dir: marked, wantError: "was not made by this tool"},
		{name: "a module", dir: module, wantError: "go.mod"},
		{name: "a module, forced", dir: module, force: true, wantError: "go.mod"},
		{name: "a repository", dir: repository, wantError: ".git"},
		{name: "a repository, forced", dir: repository, force: true, wantError: ".git"},
		{name: "a file", dir: file, wantError: "not a directory"},
		{name: "a file, forced", dir: file, force: true, wantError: "not a directory"},
		{name: "no name", dir: "", wantError: "no name"},
		{name: "the root", dir: filepath.VolumeName(base) + string(filepath.Separator), wantError: "root of the file system"},
		{name: "the root, forced", dir: filepath.VolumeName(base) + string(filepath.Separator), force: true, wantError: "root of the file system"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := checkOutput(test.dir, test.force)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("checkOutput(%q, %v) = %q, %v; want an error with %q", test.dir, test.force, got, err, test.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("checkOutput(%q, %v): %v", test.dir, test.force, err)
			}
			if got != test.dir {
				t.Errorf("checkOutput(%q, %v) = %q, want the same path", test.dir, test.force, got)
			}
		})
	}

	t.Run("a link to a directory", func(t *testing.T) {
		link := filepath.Join(base, "link")
		if err := os.Symlink(previous, link); err != nil {
			t.Skipf("cannot make links here: %v", err)
		}
		got, err := checkOutput(link, false)
		if err != nil || got != previous {
			t.Errorf("checkOutput(%q) = %q, %v; want the directory behind the link, %q", link, got, err, previous)
		}
	})
}

// The directory the build runs in, and everything above it, would take the
// sources with it.
func TestCheckOutputProtectsTheWorkingDirectory(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(base, "project", "work")
	// The mark shows that even a directory the build made is not replaced
	// while the build is running in it.
	write(t, filepath.Join(base, "project", sentinel), "x")
	write(t, filepath.Join(work, sentinel), "x")
	t.Chdir(work)

	for _, dir := range []string{".", "..", "../..", work, filepath.Join(base, "project"), "../work", "sub/.."} {
		for _, force := range []bool{false, true} {
			if got, err := checkOutput(dir, force); err == nil || !strings.Contains(err.Error(), "is running in") {
				t.Errorf("checkOutput(%q, %v) = %q, %v; want it refused", dir, force, got, err)
			}
		}
	}
	for _, dir := range []string{"dist", "../other", filepath.Join(base, "elsewhere")} {
		if _, err := checkOutput(dir, false); err != nil {
			t.Errorf("checkOutput(%q): %v", dir, err)
		}
	}
}

func TestReplaceOutput(t *testing.T) {
	files := []site.File{
		{Path: "index.html", Data: []byte("<!doctype html>home")},
		{Path: "assets/tools/password-generator/wordlist.txt", Data: []byte("words")},
		{Path: "tools/text-encoder/index.html", Data: []byte("<!doctype html>tool")},
	}
	want := func() map[string]string {
		dir := t.TempDir()
		for _, file := range files {
			write(t, filepath.Join(dir, filepath.FromSlash(file.Path)), string(file.Data))
		}
		write(t, filepath.Join(dir, sentinel), sentinelText)
		return tree(t, dir)
	}()
	check := func(t *testing.T, parent, target string) {
		t.Helper()
		if got := tree(t, target); !mapsEqual(got, want) {
			t.Errorf("the output holds\n%v\nwant\n%v", got, want)
		}
		if got := names(t, parent); !slices.Equal(got, []string{filepath.Base(target)}) {
			t.Errorf("next to the output: %v; want nothing left behind", got)
		}
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm&0o055 != 0o055 {
			t.Errorf("the output has mode %v; a site must be readable by everyone", perm)
		}
	}

	t.Run("a new directory below directories that do not exist", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "a", "b")
		target := filepath.Join(parent, "dist")
		if err := replaceOutput(target, false, files); err != nil {
			t.Fatal(err)
		}
		check(t, parent, target)
	})

	t.Run("an empty directory", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "dist")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := replaceOutput(target, false, files); err != nil {
			t.Fatal(err)
		}
		check(t, parent, target)
	})

	t.Run("a previous build is replaced as a whole", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "dist")
		write(t, filepath.Join(target, sentinel), "an older mark")
		write(t, filepath.Join(target, "index.html"), "the old home page")
		write(t, filepath.Join(target, "assets", "core.0badc0de.js"), "a script no page uses any more")
		if err := replaceOutput(target, false, files); err != nil {
			t.Fatal(err)
		}
		check(t, parent, target)
	})

	t.Run("other files are kept", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "photos")
		write(t, filepath.Join(target, "holiday.jpg"), "irreplaceable")
		before := tree(t, parent)
		if err := replaceOutput(target, false, files); err == nil {
			t.Fatal("replaced a directory the build did not make")
		}
		if got := tree(t, parent); !mapsEqual(got, before) {
			t.Errorf("after the refusal:\n%v\nwant what was there:\n%v", got, before)
		}
	})

	t.Run("other files are replaced when forced", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "dist")
		write(t, filepath.Join(target, "leftover.txt"), "from another tool")
		if err := replaceOutput(target, true, files); err != nil {
			t.Fatal(err)
		}
		check(t, parent, target)
	})

	t.Run("a failed build keeps the previous site", func(t *testing.T) {
		for _, bad := range []site.File{
			{Path: "../escaped.html", Data: []byte("x")},
			{Path: "assets/../../escaped.html", Data: []byte("x")},
			{Path: sentinel, Data: []byte("x")},
			{Path: "index.html/inside-a-file", Data: []byte("x")},
		} {
			parent := t.TempDir()
			target := filepath.Join(parent, "dist")
			write(t, filepath.Join(target, sentinel), sentinelText)
			write(t, filepath.Join(target, "index.html"), "the site that works")
			before := tree(t, parent)
			if err := replaceOutput(target, false, append(slices.Clone(files), bad)); err == nil {
				t.Errorf("a site with the file %q was written", bad.Path)
			}
			if got := tree(t, parent); !mapsEqual(got, before) {
				t.Errorf("after failing on %q:\n%v\nwant what was there:\n%v", bad.Path, got, before)
			}
		}
	})
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if other, ok := b[key]; !ok || other != value {
			return false
		}
	}
	return true
}

func TestBudgets(t *testing.T) {
	// Random bytes do not compress; zeros compress to almost nothing.
	random := func(n int) []byte {
		data := make([]byte, n)
		source := rand.NewChaCha8([32]byte{1})
		source.Read(data)
		return data
	}
	limit := size{raw: 64 << 10, gzip: 16 << 10}
	budgets := map[string]size{
		"small": limit,
		"edge":  limit,
		"zeros": limit,
		"noise": limit,
		"huge":  limit,
	}

	tests := []struct {
		name string
		file site.File
		want []string
	}{
		{name: "small", file: site.File{Path: "wasm/small.1a2b3c4d.wasm", Data: random(8 << 10)}},
		{name: "large but not a module", file: site.File{Path: "assets/big.1a2b3c4d.js", Data: random(128 << 10)}},
		{name: "exactly the budget as stored", file: site.File{Path: "wasm/edge.1a2b3c4d.wasm", Data: make([]byte, 64<<10)}},
		{
			name: "too large as stored",
			file: site.File{Path: "wasm/zeros.1a2b3c4d.wasm", Data: make([]byte, 64<<10+1)},
			want: []string{"wasm/zeros.1a2b3c4d.wasm is 64.0 KiB, over the budget of 64.0 KiB"},
		},
		{
			name: "too large compressed",
			file: site.File{Path: "wasm/noise.1a2b3c4d.wasm", Data: random(32 << 10)},
			want: []string{"wasm/noise.1a2b3c4d.wasm is 32.0 KiB compressed, over the budget of 16.0 KiB"},
		},
		{
			name: "too large both ways",
			file: site.File{Path: "wasm/huge.1a2b3c4d.wasm", Data: random(96 << 10)},
			want: []string{"is 96.0 KiB, over the budget of 64.0 KiB", "compressed, over the budget of 16.0 KiB"},
		},
		{
			name: "unconfigured module",
			file: site.File{Path: "wasm/unknown.1a2b3c4d.wasm", Data: random(1 << 10)},
			want: []string{"no configured size budget"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files := []site.File{{Path: "index.html", Data: []byte("home")}, test.file}
			err := checkBudgets(files, measure(files), budgets)
			if len(test.want) == 0 {
				if err != nil {
					t.Fatalf("checkBudgets: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("checkBudgets accepted the module")
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("checkBudgets: %v\nwant it to say %q", err, want)
				}
			}
		})
	}

	if goWasmBudget.raw != 14<<20 || goWasmBudget.gzip != 4<<20 {
		t.Errorf("the Go budget is %+v; want 14 MiB as stored and 4 MiB compressed", goWasmBudget)
	}
	if tinyGoWasmBudget.raw != 1<<20 || tinyGoWasmBudget.gzip != 400<<10 {
		t.Errorf("the TinyGo budget is %+v; want 1 MiB as stored and 400 KiB compressed", tinyGoWasmBudget)
	}
	gotBudgets, err := moduleBudgets(registry.Modules(tools.All))
	if err != nil {
		t.Fatalf("moduleBudgets: %v", err)
	}
	if gotBudgets["archive-manager"] != goWasmBudget {
		t.Errorf("archive-manager budget = %+v, want Go budget %+v", gotBudgets["archive-manager"], goWasmBudget)
	}
	for _, name := range []string{"crypto-hash", "image-compressor", "metadata-scrubber"} {
		if gotBudgets[name] != tinyGoWasmBudget {
			t.Errorf("%s budget = %+v, want TinyGo budget %+v", name, gotBudgets[name], tinyGoWasmBudget)
		}
	}
}

func TestTinyGoHelpers(t *testing.T) {
	if got := parseTinyGoVersion("tinygo version 0.45.0 linux/amd64 (using go version go1.27.5 and LLVM version 22.1.4)\n"); got != "0.45.0" {
		t.Errorf("parseTinyGoVersion = %q, want 0.45.0", got)
	}
	if got := parseTinyGoVersion("something else"); got != "" {
		t.Errorf("parseTinyGoVersion(garbage) = %q, want empty", got)
	}
	for _, bad := range []string{"/etc/passwd", "../escape", "tinygo/../../escape", "tinygo/../escape"} {
		if _, _, err := stripTopDir(bad); err == nil {
			t.Errorf("stripTopDir(%q) succeeded, want error", bad)
		}
	}
	if rel, ok, err := stripTopDir("tinygo/bin/tinygo"); err != nil || !ok || rel != "bin/tinygo" {
		t.Errorf("stripTopDir = %q, %v, %v", rel, ok, err)
	}

	// Build a valid tar.gz archive and verify downloadTinyGo checks SHA-256
	// before extracting and rejects mismatches.
	makeTarGz := func(entries map[string]string) ([]byte, string) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for name, body := range entries {
			if err := tw.WriteHeader(&tar.Header{
				Name: name,
				Mode: 0o755,
				Size: int64(len(body)),
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(buf.Bytes())
		return buf.Bytes(), hex.EncodeToString(sum[:])
	}

	goodData, goodDigest := makeTarGz(map[string]string{
		"tinygo/bin/tinygo":           "#!/bin/sh\n",
		"tinygo/targets/wasm_exec.js": "// tinygo\n",
	})
	badPathData, badPathDigest := makeTarGz(map[string]string{
		"tinygo/../../escaped.txt": "nope",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/good.tar.gz":
			_, _ = w.Write(goodData)
		case "/badpath.tar.gz":
			_, _ = w.Write(badPathData)
		case "/flaky.tar.gz":
			http.Error(w, "bad gateway", http.StatusBadGateway)
		case "/assets/12345":
			if r.Header.Get("Accept") != "application/octet-stream" {
				http.Error(w, "missing octet-stream accept header", http.StatusBadRequest)
				return
			}
			_, _ = w.Write(goodData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Valid download + SHA-256 verification + extraction.
	installDir := filepath.Join(t.TempDir(), "tinygo-0.45.0")
	if err := downloadTinyGo(t.Context(), srv.URL, "", tinyGoArchive{filename: "good.tar.gz", sha256: goodDigest}, installDir, io.Discard); err != nil {
		t.Fatalf("downloadTinyGo valid: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(installDir, "targets", "wasm_exec.js")); err != nil || string(data) != "// tinygo\n" {
		t.Errorf("extracted wasm_exec.js = %q, %v", data, err)
	}

	// Primary 502 falls back to the Releases API asset endpoint and still verifies SHA-256.
	fallbackDir := filepath.Join(t.TempDir(), "tinygo-fallback")
	if err := downloadTinyGo(t.Context(), srv.URL, srv.URL+"/assets", tinyGoArchive{filename: "flaky.tar.gz", assetID: "12345", sha256: goodDigest}, fallbackDir, io.Discard); err != nil {
		t.Fatalf("downloadTinyGo fallback: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(fallbackDir, "targets", "wasm_exec.js")); err != nil || string(data) != "// tinygo\n" {
		t.Errorf("fallback wasm_exec.js = %q, %v", data, err)
	}

	// Wrong SHA-256 must fail before extraction.
	mismatchDir := filepath.Join(t.TempDir(), "mismatch")
	if err := downloadTinyGo(t.Context(), srv.URL, "", tinyGoArchive{filename: "good.tar.gz", sha256: strings.Repeat("0", 64)}, mismatchDir, io.Discard); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Errorf("downloadTinyGo mismatch = %v, want SHA-256 mismatch", err)
	}
	if _, err := os.Stat(mismatchDir); err == nil {
		t.Error("mismatched archive created installDir")
	}

	// Path traversal in tar must fail.
	traversalDir := filepath.Join(t.TempDir(), "traversal")
	if err := downloadTinyGo(t.Context(), srv.URL, "", tinyGoArchive{filename: "badpath.tar.gz", sha256: badPathDigest}, traversalDir, io.Discard); err == nil || !strings.Contains(err.Error(), "unsafe archive path") {
		t.Errorf("downloadTinyGo traversal = %v, want unsafe archive path", err)
	}
}

func TestMeasureAndFormat(t *testing.T) {
	files := []site.File{
		{Path: "a", Data: nil},
		{Path: "b", Data: bytes.Repeat([]byte("libre"), 2000)},
	}
	sizes := measure(files)
	if sizes[0].raw != 0 || sizes[1].raw != 10000 {
		t.Errorf("measure: %+v", sizes)
	}
	if sizes[1].gzip <= 0 || sizes[1].gzip >= 200 {
		t.Errorf("ten thousand repetitive bytes compress to %d", sizes[1].gzip)
	}
	if again := measure(files); !slices.Equal(again, sizes) {
		t.Errorf("measuring twice gave %+v and %+v", sizes, again)
	}

	for n, want := range map[int]string{
		0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB",
		1<<20 - 1: "1024.0 KiB", 1 << 20: "1.00 MiB", 3 << 19: "1.50 MiB", 5 << 20: "5.00 MiB",
	} {
		if got := formatSize(n); got != want {
			t.Errorf("formatSize(%d) = %q, want %q", n, got, want)
		}
	}

	var out bytes.Buffer
	printReport(&out, files, sizes)
	for _, want := range []string{"Size", "Gzip", "File", " a\n", " b\n", "2 files", "9.8 KiB", "TinyGo: 1.00 MiB / 400.0 KiB compressed", "Go: 14.00 MiB / 4.00 MiB compressed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
}

func TestCommandLine(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantStatus int
		wantStderr string
	}{
		{name: "help", args: []string{"-h"}, wantStatus: 0, wantStderr: "Usage: go run ./cmd/build"},
		{name: "unknown flag", args: []string{"-watch"}, wantStatus: 2, wantStderr: "flag provided but not defined"},
		{name: "stray argument", args: []string{"dist"}, wantStatus: 2, wantStderr: `unexpected argument "dist"`},
		{name: "no output", args: []string{"-out", ""}, wantStatus: 2, wantStderr: "-out must name a directory"},
		{name: "nothing to do", args: []string{"-no-build"}, wantStatus: 2, wantStderr: "-no-build leaves nothing to do"},
		{name: "ensure-tinygo with serve", args: []string{"-ensure-tinygo", "-serve", "127.0.0.1:0"}, wantStatus: 2, wantStderr: "-ensure-tinygo cannot be combined"},
		{name: "ensure-tinygo with no-build", args: []string{"-ensure-tinygo", "-no-build"}, wantStatus: 2, wantStderr: "-ensure-tinygo cannot be combined"},
		{name: "serving a directory that is not there", args: []string{"-no-build", "-serve", "127.0.0.1:0", "-out", filepath.Join(t.TempDir(), "missing")}, wantStatus: 1, wantStderr: "build: "},
		{name: "an output that must not be replaced", args: []string{"-out", "."}, wantStatus: 1, wantStderr: "cannot be the output directory"},
		{name: "an output that must not be replaced, forced", args: []string{"-out", ".", "-force"}, wantStatus: 1, wantStderr: "cannot be the output directory"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(t.Context(), test.args, &stdout, &stderr)
			if status != test.wantStatus {
				t.Errorf("run(%q) = %d, want %d\nstderr: %s", test.args, status, test.wantStatus, stderr.String())
			}
			if !strings.Contains(stderr.String(), test.wantStderr) {
				t.Errorf("run(%q) wrote %q, want it to say %q", test.args, stderr.String(), test.wantStderr)
			}
		})
	}

	// The flags the documentation promises.
	var stderr bytes.Buffer
	run(t.Context(), []string{"-h"}, io.Discard, &stderr)
	for _, flag := range []string{"-out", "-serve", "-no-build", "-site-url", "-force", "-ensure-tinygo"} {
		if !strings.Contains(stderr.String(), "  "+flag+" ") && !strings.Contains(stderr.String(), "  "+flag+"\n") {
			t.Errorf("the usage does not describe %s:\n%s", flag, stderr.String())
		}
	}
	if !strings.Contains(stderr.String(), `(default "dist")`) || !strings.Contains(stderr.String(), site.DefaultURL) {
		t.Errorf("the usage does not show the defaults:\n%s", stderr.String())
	}
}

// lockedBuffer is a buffer that the server may write while the test reads.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestServe(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "index.html"), "<!doctype html>home")
	write(t, filepath.Join(dir, "404.html"), "<!doctype html>nothing here")
	write(t, filepath.Join(dir, "_headers"), "/*\n  X-Content-Type-Options: nosniff\n")

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stdout lockedBuffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"-no-build", "-serve", "127.0.0.1:0", "-out", dir}, &stdout, io.Discard)
	}()

	address := regexp.MustCompile(`http://127\.0\.0\.1:\d+/`)
	var base string
	for deadline := time.Now().Add(10 * time.Second); base == ""; {
		if base = address.FindString(stdout.String()); base == "" {
			if time.Now().After(deadline) {
				t.Fatalf("the server did not say where it listens: %q", stdout.String())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	if strings.Contains(stdout.String(), "Warning") {
		t.Errorf("a server on this machine only needs no warning: %q", stdout.String())
	}

	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"":         {http.StatusOK, "home"},
		"missing":  {http.StatusNotFound, "nothing here"},
		"_headers": {http.StatusNotFound, "nothing here"},
	} {
		response, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != want.status || !strings.Contains(string(body), want.body) {
			t.Errorf("GET /%s = %d %q, want %d with %q", path, response.StatusCode, body, want.status, want.body)
		}
		if got := response.Header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("GET /%s: the headers of the site were not applied (X-Content-Type-Options = %q)", path, got)
		}
	}

	cancel()
	select {
	case status := <-done:
		if status != 0 {
			t.Errorf("the server stopped with status %d, want 0", status)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop when asked")
	}
	if res, err := http.Get(base); err == nil {
		res.Body.Close()
		t.Error("the server still answers after it was stopped")
	}
}

func TestServeRejectsBadAddresses(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "index.html"), "home")
	for _, addr := range []string{"8080", "localhost", "127.0.0.1:port"} {
		if err := serve(t.Context(), dir, addr, io.Discard); err == nil {
			t.Errorf("serve at %q did not fail", addr)
		}
	}
}

// A few packages of the standard library are large, and a single import puts
// one into a module that every user of the tool then downloads: encoding/json
// alone adds about 1.7 MiB. TinyGo modules must leave every one of them out;
// archive-manager intentionally uses bodgit/sevenzip (whose transitive deps
// reference net/http, regexp and encoding/json) and is strictly isolated from
// all other modules and packages.
func TestModulesLeaveOutLargePackages(t *testing.T) {
	large := []string{
		"encoding/gob", "encoding/json", "encoding/xml", "html/template", "net/http",
		"regexp", "testing", "text/template",
	}
	archiveAllowed := map[string]bool{
		"encoding/json": true, // via sevenzip -> expvar
		"net/http":      true, // via sevenzip -> afero & brotli
		"regexp":        true, // via sevenzip -> afero
	}
	archiveCodecs := []string{
		"github.com/ulikunitz/xz",
		"github.com/yeka/zip",
		"github.com/klauspost/compress",
		"github.com/bodgit/sevenzip",
		"github.com/nwaples/rardecode/v2",
		"github.com/dsnet/compress",
		"github.com/pierrec/lz4/v4",
		"github.com/andybalholm/brotli",
	}
	tc, err := findGoToolchain(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, module := range registry.Modules(tools.All) {
		cmd := exec.CommandContext(t.Context(), tc.goCommand, "list", "-deps",
			"-f", `{{.ImportPath}} {{join .Imports " "}}`, modulePath+"/cmd/wasm/"+module)
		cmd.Dir = tc.source
		cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list for %s: %v", module, err)
		}
		// packages holds every package the module is made of; importers, for
		// each of them, the packages of this repository that import it.
		packages := map[string]bool{}
		importers := map[string][]string{}
		for line := range strings.Lines(string(out)) {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			packages[fields[0]] = true
			if own, ok := strings.CutPrefix(fields[0], modulePath+"/"); ok {
				for _, imported := range fields[1:] {
					importers[imported] = append(importers[imported], own)
				}
			}
		}
		if len(packages) < 20 {
			t.Fatalf("go list for %s named only %d packages:\n%s", module, len(packages), out)
		}
		for name := range packages {
			if isHashPackage(name) && module != "crypto-hash" {
				t.Errorf("the module %s includes %s, which only crypto-hash may carry", module, name)
			}
		}
		for _, name := range large {
			if !packages[name] {
				continue
			}
			if module == "archive-manager" && archiveAllowed[name] {
				continue
			}
			// metadata-scrubber uses encoding/xml's non-reflecting RawToken
			// decoder for XMP, SVG, OOXML and OpenDocument metadata while
			// remaining within the TinyGo size budget.
			if module == "metadata-scrubber" && name == "encoding/xml" {
				continue
			}
			by := "the standard library"
			if len(importers[name]) > 0 {
				by = strings.Join(importers[name], ", ")
			}
			t.Errorf("the module %s includes %s, imported by %s", module, name, by)
		}
		if module != "archive-manager" {
			for pkg := range packages {
				for _, codec := range archiveCodecs {
					if pkg == codec || strings.HasPrefix(pkg, codec+"/") {
						t.Errorf("non-archive module %s must not depend on %s", module, pkg)
					}
				}
			}
		}
		if module != "image-compressor" {
			for pkg := range packages {
				if pkg == "golang.org/x/image" || strings.HasPrefix(pkg, "golang.org/x/image/") {
					t.Errorf("non-image module %s must not depend on %s", module, pkg)
				}
			}
		}
	}

	// Enforce that cmd/build, internal/site and all tool page packages never
	// compile any archive or image codec module either.
	isolated := []string{
		modulePath + "/cmd/build",
		modulePath + "/internal/site",
		modulePath + "/internal/ui",
		modulePath + "/internal/registry",
		modulePath + "/pkg/tools/checksum/algorithms",
	}
	for _, tool := range tools.All {
		isolated = append(isolated, modulePath+"/internal/tools/"+tool.Slug)
	}
	for _, target := range isolated {
		cmd := exec.CommandContext(t.Context(), tc.goCommand, "list", "-deps", "-f", "{{.ImportPath}}", target)
		cmd.Dir = tc.source
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list for %s: %v", target, err)
		}
		for line := range strings.Lines(string(out)) {
			pkg := strings.TrimSpace(line)
			for _, codec := range archiveCodecs {
				if pkg == codec || strings.HasPrefix(pkg, codec+"/") {
					t.Errorf("%s must not depend on archive codec %s", target, pkg)
				}
			}
			if isHashPackage(pkg) {
				t.Errorf("%s must not depend on hash package %s", target, pkg)
			}
			if pkg == "golang.org/x/image" || strings.HasPrefix(pkg, "golang.org/x/image/") {
				t.Errorf("%s must not depend on image codec %s", target, pkg)
			}
		}
	}
}

// hashPackagePrefixes are the third-party packages behind the checksum
// algorithms that the standard library does not have. They add tens of
// kibibytes to a module, so only the checksum engine may import them, and
// only crypto-hash may carry it.
var hashPackagePrefixes = []string{
	"lukechampine.com/blake3",
	"golang.org/x/crypto/blake2b",
	"golang.org/x/crypto/blake2s",
	"golang.org/x/crypto/ripemd160",
	"github.com/cespare/xxhash",
}

func isHashPackage(importPath string) bool {
	return slices.ContainsFunc(hashPackagePrefixes, func(prefix string) bool {
		return importPath == prefix || strings.HasPrefix(importPath, prefix+"/")
	})
}

// Everything that imports a hash package directly, in any build and in any
// test, is the checksum engine; the site generator and the other tools stay
// clear of them.
func TestHashPackagesStayInTheChecksumEngine(t *testing.T) {
	tc, err := findGoToolchain(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	const engine = modulePath + "/pkg/tools/checksum"
	for _, env := range [][]string{nil, {"GOOS=js", "GOARCH=wasm"}} {
		cmd := exec.CommandContext(t.Context(), tc.goCommand, "list", "-test", "-e", "-f",
			`{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}`, "./...")
		cmd.Dir = tc.source
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list %v: %v", env, err)
		}
		found := 0
		for line := range strings.Lines(string(out)) {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			// "pkg [pkg.test]" is the package as the tests see it.
			importer, _, _ := strings.Cut(fields[0], " [")
			for _, imported := range fields[1:] {
				if !isHashPackage(imported) {
					continue
				}
				found++
				if importer != engine && importer != modulePath+"/cmd/wasm/crypto-hash" {
					t.Errorf("%s imports %s; only pkg/tools/checksum and cmd/wasm/crypto-hash may", importer, imported)
				}
			}
		}
		if found == 0 {
			t.Errorf("no package imports a hash package (%v): the check looks at nothing", env)
		}
	}

	// The site generator and its shared pieces must not carry them at all.
	for _, pkg := range []string{"internal/site", "internal/registry", "internal/ui", "internal/wasmrt"} {
		cmd := exec.CommandContext(t.Context(), tc.goCommand, "list", "-e", "-deps", "./"+pkg)
		cmd.Dir = tc.source
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list %s: %v", pkg, err)
		}
		for line := range strings.Lines(string(out)) {
			if isHashPackage(strings.TrimSpace(line)) {
				t.Errorf("%s depends on %s", pkg, strings.TrimSpace(line))
			}
		}
	}
}

// The checksum engine, natively and as the crypto-hash module, depends on
// exactly the audited modules and nothing else outside this repository and the
// standard library.
func TestCryptoHashModulesAreAudited(t *testing.T) {
	allowed := map[string]bool{
		"golang.org/x/crypto":           true,
		"golang.org/x/sys":              true,
		"lukechampine.com/blake3":       true,
		"github.com/klauspost/cpuid/v2": true,
		"github.com/cespare/xxhash/v2":  true,
	}
	tc, err := findGoToolchain(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// The module only builds for WebAssembly; the engine builds anywhere.
	for _, build := range []struct {
		env     []string
		targets []string
	}{
		{nil, []string{"./pkg/tools/checksum"}},
		{[]string{"GOOS=js", "GOARCH=wasm"}, []string{"./cmd/wasm/crypto-hash", "./pkg/tools/checksum"}},
	} {
		env := build.env
		args := append([]string{"list", "-deps", "-f", "{{if .Module}}{{.Module.Path}}{{end}}"}, build.targets...)
		cmd := exec.CommandContext(t.Context(), tc.goCommand, args...)
		cmd.Dir = tc.source
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list %v: %v", env, err)
		}
		seen := map[string]bool{}
		for line := range strings.Lines(string(out)) {
			if module := strings.TrimSpace(line); module != "" && module != modulePath {
				seen[module] = true
			}
		}
		for module := range seen {
			if !allowed[module] {
				t.Errorf("the checksum engine depends on %s (%v), which is not an audited hash module", module, env)
			}
		}
		if !seen["lukechampine.com/blake3"] || !seen["golang.org/x/crypto"] || !seen["github.com/cespare/xxhash/v2"] {
			t.Errorf("the checksum engine lost a hash module (%v): the check looks at nothing; saw %v", env, seen)
		}
	}
}

// TestBuild compiles the real modules and builds the whole site, twice.
func TestBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles the WebAssembly modules")
	}
	parent := t.TempDir()
	target := filepath.Join(parent, "dist")

	var stdout, stderr bytes.Buffer
	if status := run(t.Context(), []string{"-out", target, "-site-url", "https://example.org"}, &stdout, &stderr); status != 0 {
		t.Fatalf("the build failed with status %d:\n%s", status, stderr.String())
	}
	first := tree(t, target)

	for _, name := range []string{
		sentinel, "index.html", "404.html", "_headers", "robots.txt", "sitemap.xml", "manifest.json", "sw.js",
		"favicon.svg", "icon-192.png", "icon-512.png", "icon-maskable-512.png", "apple-touch-icon.png", "og-image.png",
		"about/index.html", "legal/index.html",
	} {
		if _, ok := first[name]; !ok {
			t.Errorf("the site has no %s", name)
		}
	}
	for _, tool := range tools.All {
		if _, ok := first["tools/"+tool.Slug+"/index.html"]; !ok {
			t.Errorf("the site has no page for %s", tool.Slug)
		}
	}

	// Every module the tools use is there, under a name made from its
	// content, and within its compiler's budget.
	budgets, err := moduleBudgets(registry.Modules(tools.All))
	if err != nil {
		t.Fatal(err)
	}
	hashed := regexp.MustCompile(`^wasm/([a-z0-9-]+)\.[0-9a-f]{8}\.wasm$`)
	var modules []string
	for name := range first {
		if !strings.HasPrefix(name, "wasm/") || name == "wasm/" {
			continue
		}
		match := hashed.FindStringSubmatch(name)
		if match == nil {
			t.Errorf("unexpected file %s", name)
			continue
		}
		modules = append(modules, match[1])
		data, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(data, []byte("\x00asm")) {
			t.Errorf("%s is not a WebAssembly module", name)
		}
		if got := site.HashedName(match[1]+".wasm", data); "wasm/"+got != name {
			t.Errorf("%s is not named after its content (%s)", name, got)
		}
		limit := budgets[match[1]]
		if len(data) > limit.raw || gzipSize(data) > limit.gzip {
			t.Errorf("%s is over its budget: %s, %s compressed (limit %s, %s compressed)",
				name, formatSize(len(data)), formatSize(gzipSize(data)), formatSize(limit.raw), formatSize(limit.gzip))
		}
	}
	// Both Go and TinyGo wasm_exec scripts must be emitted.
	var hasGoExec, hasTinyGoExec bool
	for name := range first {
		if strings.HasPrefix(name, "assets/wasm_exec-go.") && strings.HasSuffix(name, ".js") {
			hasGoExec = true
		}
		if strings.HasPrefix(name, "assets/wasm_exec-tinygo.") && strings.HasSuffix(name, ".js") {
			hasTinyGoExec = true
		}
	}
	if !hasGoExec || !hasTinyGoExec {
		t.Errorf("missing hashed wasm_exec scripts: go=%v tinygo=%v", hasGoExec, hasTinyGoExec)
	}
	slices.Sort(modules)
	if want := registry.Modules(tools.All); !slices.Equal(modules, want) {
		t.Errorf("the site has the modules %v, want %v", modules, want)
	}

	sitemap, err := os.ReadFile(filepath.Join(target, "sitemap.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(sitemap, []byte("https://example.org/tools/")) || bytes.Contains(sitemap, []byte("libreutils.org")) {
		t.Errorf("the sitemap does not use the address given with -site-url:\n%s", sitemap)
	}
	for _, want := range []string{"Compiling 4 WebAssembly modules", "sw.js", "files", "The site is in " + target} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("the build did not report %q:\n%s", want, stdout.String())
		}
	}

	// A second build replaces the first, removes what does not belong, and
	// gives the same bytes.
	write(t, filepath.Join(target, "assets", "stale.js"), "left over from an older build")
	stdout.Reset()
	stderr.Reset()
	if status := run(t.Context(), []string{"-out", target, "-site-url", "https://example.org"}, &stdout, &stderr); status != 0 {
		t.Fatalf("the second build failed with status %d:\n%s", status, stderr.String())
	}
	if second := tree(t, target); !mapsEqual(first, second) {
		for name, sum := range second {
			if first[name] != sum {
				t.Errorf("%s differs between two builds", name)
			}
		}
		for name := range first {
			if _, ok := second[name]; !ok {
				t.Errorf("%s is missing from the second build", name)
			}
		}
	}
	if got := names(t, parent); !slices.Equal(got, []string{"dist"}) {
		t.Errorf("next to the output: %v; want nothing left behind", got)
	}
}
