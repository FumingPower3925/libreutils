package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func mustReadFile(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return data
}

func buildTar(t testing.TB, entries ...tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, hdr := range entries {
		h := hdr
		body := []byte(nil)
		if h.Typeflag == tar.TypeReg || h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
			body = bytes.Repeat([]byte("x"), int(h.Size))
		}
		if h.Mode == 0 && h.Typeflag != tar.TypeXGlobalHeader {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatalf("tar header %q: %v", h.Name, err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatalf("tar body %q: %v", h.Name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	return buf.Bytes()
}

func gzipBytes(t testing.TB, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(data); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return buf.Bytes()
}

type zipEntry struct {
	name  string
	data  string
	mode  fs.FileMode
	flags uint16
}

func buildZip(t testing.TB, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Store, Flags: e.flags}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("zip header %q: %v", e.name, err)
		}
		if _, err := w.Write([]byte(e.data)); err != nil {
			t.Fatalf("zip body %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func names(files []ExtractedFile) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Name
	}
	return out
}

func TestRoundTripFormats(t *testing.T) {
	inputs := []InputFile{
		{Name: "hello.txt", Data: []byte("Hello, LibreUtils!")},
		{Name: "nested/data.json", Data: []byte(`{"privacy":true,"zeroNpm":true}`)},
		{Name: "empty.bin", Data: nil},
	}

	for _, format := range []Format{FormatZIP, FormatTAR, FormatTarGz} {
		t.Run(string(format), func(t *testing.T) {
			blob, err := Create(inputs, format)
			if err != nil {
				t.Fatalf("Create(%s): %v", format, err)
			}
			if detected := DetectFormat("", blob); detected != format {
				t.Fatalf("DetectFormat by magic = %q, want %q", detected, format)
			}
			src := Source{Name: "test." + string(format), Data: blob}

			listed, err := List(src, Limits{})
			if err != nil {
				t.Fatalf("List(%s): %v", format, err)
			}
			if listed.Format != format || listed.Truncated || listed.Encrypted || len(listed.Skipped) != 0 {
				t.Fatalf("unexpected list result: %+v", listed)
			}
			if len(listed.Entries) != len(inputs) {
				t.Fatalf("List count = %d, want %d", len(listed.Entries), len(inputs))
			}
			for i, want := range inputs {
				e := listed.Entries[i]
				if e.Name != want.Name || e.Size != int64(len(want.Data)) || e.IsDir {
					t.Errorf("entry[%d] = %+v, want name %q size %d", i, e, want.Name, len(want.Data))
				}
				if e.ModTime == "" {
					t.Errorf("entry[%d] has no modification time", i)
				}
			}

			extracted, err := Extract(src, Limits{})
			if err != nil {
				t.Fatalf("Extract(%s): %v", format, err)
			}
			if extracted.Format != format || len(extracted.Files) != len(inputs) || len(extracted.Skipped) != 0 {
				t.Fatalf("unexpected extract result: format=%s files=%d skipped=%v", extracted.Format, len(extracted.Files), extracted.Skipped)
			}
			for i, want := range inputs {
				if extracted.Files[i].Name != want.Name {
					t.Errorf("file[%d].Name = %q, want %q", i, extracted.Files[i].Name, want.Name)
				}
				if !bytes.Equal(extracted.Files[i].Data, want.Data) {
					t.Errorf("file[%d].Data = %q, want %q", i, extracted.Files[i].Data, want.Data)
				}
			}
		})
	}

	t.Run("gz", func(t *testing.T) {
		single := []InputFile{{Name: "notes.txt", Data: bytes.Repeat([]byte("compress me "), 200)}}
		blob, err := Create(single, FormatGzip)
		if err != nil {
			t.Fatalf("Create(gz): %v", err)
		}
		if len(blob) >= len(single[0].Data) {
			t.Fatalf("gzip output (%d bytes) is not smaller than its input (%d bytes)", len(blob), len(single[0].Data))
		}
		src := Source{Name: "anything.gz", Data: blob}
		if detected := DetectFormat(src.Name, blob); detected != FormatGzip {
			t.Fatalf("DetectFormat = %q, want gz", detected)
		}
		listed, err := List(src, Limits{})
		if err != nil || len(listed.Entries) != 1 || listed.Entries[0].Size != int64(len(single[0].Data)) || listed.Entries[0].Name != "notes.txt" {
			t.Fatalf("List(gz) = %+v, err=%v", listed, err)
		}
		extracted, err := Extract(src, Limits{})
		if err != nil || len(extracted.Files) != 1 || !bytes.Equal(extracted.Files[0].Data, single[0].Data) || extracted.Files[0].Name != "notes.txt" {
			t.Fatalf("Extract(gz) mismatch: err=%v", err)
		}

		if _, err := Create(append(single, single...), FormatGzip); err == nil {
			t.Fatal("gzip with two files should be rejected")
		}
	})
}

func TestCreateValidatesAndDeduplicates(t *testing.T) {
	if _, err := Create(nil, FormatZIP); err == nil {
		t.Fatal("Create with no files should fail")
	}
	if _, err := Create([]InputFile{{Name: "../evil", Data: []byte("x")}}, FormatZIP); !errors.Is(err, ErrZipSlip) {
		t.Fatalf("Create with traversal name err = %v, want ErrZipSlip", err)
	}
	for _, format := range []Format{FormatUnknown, FormatRAR, Format7z} {
		if _, err := Create([]InputFile{{Name: "a", Data: []byte("x")}}, format); !errors.Is(err, ErrUnsupportedFormat) {
			t.Errorf("Create(%q) err = %v, want ErrUnsupportedFormat", format, err)
		}
	}
	wantCreatable := []Format{
		FormatZIP, FormatTarGz, FormatTarZst, FormatTarXz, FormatTarBz2, FormatTAR,
		FormatGzip, FormatZstd, FormatXz, FormatBzip2,
	}
	if !slices.Equal(CreatableFormats(), wantCreatable) {
		t.Errorf("CreatableFormats = %v, want %v", CreatableFormats(), wantCreatable)
	}

	// Same-named inputs (two photos both called IMG_0001.jpg) must all survive.
	blob, err := Create([]InputFile{
		{Name: "photo.jpg", Data: []byte("one")},
		{Name: "photo.jpg", Data: []byte("two")},
		{Name: "./photo.jpg", Data: []byte("three")},
		{Name: "README", Data: []byte("a")},
		{Name: "README", Data: []byte("b")},
	}, FormatZIP)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	res, err := Extract(Source{Data: blob}, Limits{})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	want := []string{"photo.jpg", "photo (2).jpg", "photo (3).jpg", "README", "README (2)"}
	if got := names(res.Files); !slices.Equal(got, want) || len(res.Skipped) != 0 {
		t.Fatalf("names = %v skipped = %v, want %v", got, res.Skipped, want)
	}

	// A gzip header cannot store non-Latin-1 names; creation must still work.
	gz, err := Create([]InputFile{{Name: "日本語.txt", Data: []byte("konnichiwa")}}, FormatGzip)
	if err != nil {
		t.Fatalf("Create(gz, non-Latin-1 name): %v", err)
	}
	out, err := Extract(Source{Name: "日本語.txt.gz", Data: gz}, Limits{})
	if err != nil || len(out.Files) != 1 || out.Files[0].Name != "日本語.txt" || string(out.Files[0].Data) != "konnichiwa" {
		t.Fatalf("Extract(gz, non-Latin-1) = %+v, %v", out, err)
	}
}

func TestBzip2Extraction(t *testing.T) {
	t.Run("single stream", func(t *testing.T) {
		data := mustReadFile(t, "testdata/hello.txt.bz2")
		src := Source{Name: "hello.txt.bz2", Data: data}
		if got := DetectFormat(src.Name, data); got != FormatBzip2 {
			t.Fatalf("DetectFormat = %q, want bz2", got)
		}
		listed, err := List(src, Limits{})
		if err != nil || len(listed.Entries) != 1 || listed.Entries[0].Name != "hello.txt" || listed.Entries[0].Size != 14 {
			t.Fatalf("List = %+v, %v", listed, err)
		}
		res, err := Extract(src, Limits{})
		if err != nil || len(res.Files) != 1 || res.Files[0].Name != "hello.txt" || string(res.Files[0].Data) != "Hello, bzip2!\n" {
			t.Fatalf("Extract = %+v, %v", res, err)
		}
		// Without a usable archive name the output still gets a name.
		anon, err := Extract(Source{Data: data}, Limits{})
		if err != nil || anon.Files[0].Name != "decompressed" {
			t.Fatalf("anonymous Extract = %+v, %v", anon, err)
		}
	})

	t.Run("tar.bz2", func(t *testing.T) {
		data := mustReadFile(t, "testdata/sample.tar.bz2")
		// The tar inside is recognised from its content, not only its name.
		for _, name := range []string{"sample.tar.bz2", "sample.tbz2", "mystery.bin", ""} {
			if got := DetectFormat(name, data); got != FormatTarBz2 {
				t.Fatalf("DetectFormat(%q) = %q, want tar.bz2", name, got)
			}
		}
		src := Source{Name: "sample.tar.bz2", Data: data}
		listed, err := List(src, Limits{})
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(listed.Entries) != 3 || listed.Entries[0].Name != "docs" || !listed.Entries[0].IsDir ||
			listed.Entries[1].Name != "docs/readme.txt" || listed.Entries[2].Name != "data.bin" || listed.Entries[2].Size != 2048 {
			t.Fatalf("entries = %+v", listed.Entries)
		}
		wantSkipped := []SkippedEntry{{Name: "link", Reason: "symbolic link"}}
		if !slices.Equal(listed.Skipped, wantSkipped) {
			t.Fatalf("List skipped = %v, want %v", listed.Skipped, wantSkipped)
		}

		res, err := Extract(src, Limits{})
		if err != nil {
			t.Fatalf("Extract: %v", err)
		}
		if got := names(res.Files); !slices.Equal(got, []string{"docs", "docs/readme.txt", "data.bin"}) {
			t.Fatalf("files = %v", got)
		}
		if string(res.Files[1].Data) != "LibreUtils bzip2 fixture\n" || !bytes.Equal(res.Files[2].Data, bytes.Repeat([]byte("A"), 2048)) {
			t.Fatal("extracted contents do not match the fixture")
		}
		if !slices.Equal(res.Skipped, wantSkipped) {
			t.Fatalf("Extract skipped = %v, want %v", res.Skipped, wantSkipped)
		}
	})

	t.Run("bomb is capped", func(t *testing.T) {
		data := mustReadFile(t, "testdata/zeros-3mb.bz2") // 49 bytes inflating to 3 MB
		src := Source{Name: "zeros.bz2", Data: data}
		small := Limits{MaxInflatedBytes: 64 << 10, MaxFileSize: 1 << 30, MaxTotalSize: 1 << 30}
		if _, err := List(src, small); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Fatalf("List err = %v, want ErrSizeLimitExceeded", err)
		}
		if _, err := Extract(src, small); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Fatalf("Extract err = %v, want ErrSizeLimitExceeded", err)
		}
		if _, err := Extract(src, Limits{MaxFileSize: 1 << 20}); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Fatalf("Extract with MaxFileSize err = %v, want ErrSizeLimitExceeded", err)
		}
		if res, err := List(src, Limits{}); err != nil || res.Entries[0].Size != 3_000_000 {
			t.Fatalf("List with default limits = %+v, %v", res, err)
		}
	})

	t.Run("corrupt", func(t *testing.T) {
		data := bytes.Clone(mustReadFile(t, "testdata/hello.txt.bz2"))
		data[len(data)/2] ^= 0xFF
		if _, err := Extract(Source{Name: "x.bz2", Data: data}, Limits{}); err == nil || errors.Is(err, ErrSizeLimitExceeded) {
			t.Fatalf("corrupt bzip2 err = %v, want a decoding error", err)
		}
		if _, err := Extract(Source{Name: "x.bz2", Data: []byte("not bzip2"), Format: FormatBzip2}, Limits{}); err == nil {
			t.Fatal("non-bzip2 data forced to bz2 should fail")
		}
	})
}

func TestZipSlipBlocked(t *testing.T) {
	badPaths := []string{
		"../evil.txt",
		"foo/../../evil.txt",
		"/etc/passwd",
		`C:\Windows\win.ini`,
		`..\..\evil.txt`,
		"c:relative.txt",
		"a\x00b.txt",
	}

	for _, p := range badPaths {
		if _, err := SanitizePath(p); !errors.Is(err, ErrZipSlip) {
			t.Errorf("SanitizePath(%q) err = %v, want ErrZipSlip", p, err)
		}

		zipBlob := buildZip(t, zipEntry{name: "ok.txt", data: "fine"}, zipEntry{name: p, data: "pwn"})
		if _, err := Extract(Source{Data: zipBlob}, Limits{}); !errors.Is(err, ErrZipSlip) {
			t.Errorf("ZIP Extract(%q) err = %v, want ErrZipSlip", p, err)
		}
		// Listing must not fail: it shows the safe entries and flags the rest.
		listed, err := List(Source{Data: zipBlob}, Limits{})
		if err != nil || len(listed.Entries) != 1 || len(listed.Skipped) != 1 || listed.Skipped[0].Reason != "unsafe path" {
			t.Errorf("ZIP List(%q) = %+v, %v", p, listed, err)
		}

		// USTAR names are NUL-terminated C strings, so a raw NUL cannot be stored.
		if strings.ContainsRune(p, 0) {
			continue
		}
		tarBlob := buildTar(t, tar.Header{Name: p, Size: 3})
		if _, err := Extract(Source{Data: tarBlob, Format: FormatTAR}, Limits{}); !errors.Is(err, ErrZipSlip) {
			t.Errorf("TAR Extract(%q) err = %v, want ErrZipSlip", p, err)
		}
		tl, err := List(Source{Data: tarBlob, Format: FormatTAR}, Limits{})
		if err != nil || len(tl.Entries) != 0 || len(tl.Skipped) != 1 {
			t.Errorf("TAR List(%q) = %+v, %v", p, tl, err)
		}
	}

	for raw, want := range map[string]string{
		"a/b.txt":       "a/b.txt",
		"./a//b.txt":    "a/b.txt",
		`dir\file.txt`:  "dir/file.txt",
		"a/./b/c.txt":   "a/b/c.txt",
		"..hidden":      "..hidden",
		"trailing/dir/": "trailing/dir",
		"dots...txt":    "dots...txt",
	} {
		if got, err := SanitizePath(raw); err != nil || got != want {
			t.Errorf("SanitizePath(%q) = (%q, %v), want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", ".", "./", "..", "a/.."} {
		if _, err := SanitizePath(raw); !errors.Is(err, ErrZipSlip) {
			t.Errorf("SanitizePath(%q) err = %v, want ErrZipSlip", raw, err)
		}
	}
}

// Real-world source tarballs are full of symlinks. They must be skipped with
// a warning instead of failing the whole archive, and never materialised.
func TestSpecialEntriesAreSkippedNotFatal(t *testing.T) {
	tarBlob := buildTar(t,
		tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": "abc123"}},
		tar.Header{Typeflag: tar.TypeDir, Name: "./", Mode: 0o755},
		tar.Header{Typeflag: tar.TypeDir, Name: "project/", Mode: 0o755},
		tar.Header{Name: "project/main.go", Size: 12},
		tar.Header{Typeflag: tar.TypeSymlink, Name: "project/latest", Linkname: "/etc/passwd"},
		tar.Header{Typeflag: tar.TypeLink, Name: "project/hard", Linkname: "project/main.go"},
		tar.Header{Typeflag: tar.TypeChar, Name: "dev/null", Devmajor: 1, Devminor: 3},
		tar.Header{Typeflag: tar.TypeBlock, Name: "dev/sda", Devmajor: 8},
		tar.Header{Typeflag: tar.TypeFifo, Name: "run/pipe"},
		tar.Header{Name: "project/README.md", Size: 5},
	)

	wantSkipped := []SkippedEntry{
		{Name: "project/latest", Reason: "symbolic link"},
		{Name: "project/hard", Reason: "hard link"},
		{Name: "dev/null", Reason: "device node"},
		{Name: "dev/sda", Reason: "device node"},
		{Name: "run/pipe", Reason: "named pipe"},
	}
	wantNames := []string{"project", "project/main.go", "project/README.md"}

	for _, src := range []Source{
		{Name: "src.tar", Data: tarBlob},
		{Name: "src.tar.gz", Data: gzipBytes(t, tarBlob)},
	} {
		res, err := Extract(src, Limits{})
		if err != nil {
			t.Fatalf("Extract(%s): %v", src.Name, err)
		}
		if got := names(res.Files); !slices.Equal(got, wantNames) {
			t.Errorf("Extract(%s) files = %v, want %v", src.Name, got, wantNames)
		}
		if !slices.Equal(res.Skipped, wantSkipped) {
			t.Errorf("Extract(%s) skipped = %v, want %v", src.Name, res.Skipped, wantSkipped)
		}
		for _, f := range res.Files {
			if !f.IsDir && bytes.Contains(f.Data, []byte("passwd")) {
				t.Errorf("link target leaked into %q", f.Name)
			}
		}

		listed, err := List(src, Limits{})
		if err != nil {
			t.Fatalf("List(%s): %v", src.Name, err)
		}
		if len(listed.Entries) != len(wantNames) || !slices.Equal(listed.Skipped, wantSkipped) {
			t.Errorf("List(%s) = %d entries, skipped %v", src.Name, len(listed.Entries), listed.Skipped)
		}
	}

	zipBlob := buildZip(t,
		zipEntry{name: "./", mode: fs.ModeDir | 0o755},
		zipEntry{name: "docs/", mode: fs.ModeDir | 0o755},
		zipEntry{name: "docs/a.txt", data: "A"},
		zipEntry{name: "evil-link", data: "/etc/passwd", mode: fs.ModeSymlink | 0o777},
		zipEntry{name: "pipe", mode: fs.ModeNamedPipe | 0o644},
		zipEntry{name: "device", mode: fs.ModeDevice | 0o644},
		zipEntry{name: "socket", mode: fs.ModeSocket | 0o644},
	)
	res, err := Extract(Source{Data: zipBlob}, Limits{})
	if err != nil {
		t.Fatalf("ZIP Extract: %v", err)
	}
	if got := names(res.Files); !slices.Equal(got, []string{"docs", "docs/a.txt"}) {
		t.Errorf("ZIP files = %v", got)
	}
	wantZipSkipped := []SkippedEntry{
		{Name: "evil-link", Reason: "symbolic link"},
		{Name: "pipe", Reason: "named pipe"},
		{Name: "device", Reason: "device node"},
		{Name: "socket", Reason: "unsupported entry type"},
	}
	if !slices.Equal(res.Skipped, wantZipSkipped) {
		t.Errorf("ZIP skipped = %v, want %v", res.Skipped, wantZipSkipped)
	}
}

// A leading "./" directory entry, written by many tools, is the archive root
// and must not be mistaken for a traversal attempt.
func TestRootDirectoryEntriesAccepted(t *testing.T) {
	zipBlob := buildZip(t,
		zipEntry{name: "./", mode: fs.ModeDir | 0o755},
		zipEntry{name: "./a.txt", data: "A"},
		zipEntry{name: "./sub/", mode: fs.ModeDir | 0o755},
		zipEntry{name: "./sub/b.txt", data: "B"},
	)
	res, err := Extract(Source{Data: zipBlob}, Limits{})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if got := names(res.Files); !slices.Equal(got, []string{"a.txt", "sub", "sub/b.txt"}) {
		t.Fatalf("files = %v", got)
	}
	listed, err := List(Source{Data: zipBlob}, Limits{})
	if err != nil || len(listed.Entries) != 3 || len(listed.Skipped) != 0 {
		t.Fatalf("List = %+v, %v", listed, err)
	}
}

func TestDuplicatePathsFlagged(t *testing.T) {
	zipBlob := buildZip(t,
		zipEntry{name: "a.txt", data: "first"},
		zipEntry{name: "./a.txt", data: "second"},
		zipEntry{name: "dir/", mode: fs.ModeDir | 0o755},
		zipEntry{name: "dir/", mode: fs.ModeDir | 0o755},
		zipEntry{name: "dir//x", data: "one"},
		zipEntry{name: "dir/x", data: "two"},
	)
	res, err := Extract(Source{Data: zipBlob}, Limits{})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if got := names(res.Files); !slices.Equal(got, []string{"a.txt", "dir", "dir/x"}) {
		t.Fatalf("files = %v", got)
	}
	if string(res.Files[0].Data) != "first" || string(res.Files[2].Data) != "one" {
		t.Fatal("a later duplicate replaced the first entry")
	}
	want := []SkippedEntry{{Name: "a.txt", Reason: "duplicate path"}, {Name: "dir/x", Reason: "duplicate path"}}
	if !slices.Equal(res.Skipped, want) {
		t.Fatalf("skipped = %v, want %v", res.Skipped, want)
	}

	tarBlob := buildTar(t, tar.Header{Name: "same", Size: 1}, tar.Header{Name: "same", Size: 2})
	tres, err := Extract(Source{Data: tarBlob, Format: FormatTAR}, Limits{})
	if err != nil || len(tres.Files) != 1 || len(tres.Files[0].Data) != 1 || len(tres.Skipped) != 1 {
		t.Fatalf("TAR duplicate = %+v, %v", tres, err)
	}
}

func TestDisplayNameNeutralisesSpoofing(t *testing.T) {
	cases := map[string]string{
		"plain.txt":             "plain.txt",
		"invoice\u202efdp.exe":  "invoice_fdp.exe",
		"line\r\nbreak":         "line__break",
		"tab\there":             "tab_here",
		"\u2066iso\u2069late":   "_iso_late",
		"lrm\u200e rlm\u200f":   "lrm_ rlm_",
		"bad\xffutf8":           "bad_utf8",
		"bom\ufeffname":         "bom_name",
		"c1\u0085nel":           "c1_nel",
		"del\x7fete":            "del_ete",
		"unicode 日本語 🌍":         "unicode 日本語 🌍",
		"sep\u2028line":         "sep_line",
		"arabic\u061cmark":      "arabic_mark",
		"replacement\ufffdchar": "replacement_char",
	}
	for in, want := range cases {
		if got := DisplayName(in); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", in, got, want)
		}
	}

	blob := buildZip(t, zipEntry{name: "docs/invoice\u202efdp.exe", data: "MZ"}, zipEntry{name: "a\rb\nc.txt", data: "x"})
	res, err := Extract(Source{Data: blob}, Limits{})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if got := names(res.Files); !slices.Equal(got, []string{"docs/invoice_fdp.exe", "a_b_c.txt"}) {
		t.Fatalf("extracted names = %q", got)
	}
	listed, err := List(Source{Data: blob}, Limits{})
	if err != nil || listed.Entries[0].Name != "docs/invoice_fdp.exe" || listed.Entries[1].Name != "a_b_c.txt" {
		t.Fatalf("listed = %+v, %v", listed, err)
	}
}

func TestEncryptedZipDetected(t *testing.T) {
	blob := buildZip(t, zipEntry{name: "public.txt", data: "hello"}, zipEntry{name: "secret.txt", data: "ciphertext", flags: 0x1})
	listed, err := List(Source{Data: blob}, Limits{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !listed.Encrypted || listed.Entries[0].Encrypted || !listed.Entries[1].Encrypted {
		t.Fatalf("encryption flags wrong: %+v", listed)
	}
	if _, err := Extract(Source{Data: blob}, Limits{}); !errors.Is(err, ErrEncrypted) {
		t.Fatalf("Extract err = %v, want ErrEncrypted", err)
	}
}

func TestLimitsApplyToListAndExtract(t *testing.T) {
	if got := DefaultLimits(); got.MaxFiles != DefaultMaxFiles || got.MaxFileSize != DefaultMaxFileSize ||
		got.MaxTotalSize != DefaultMaxTotalSize || got.MaxInflatedBytes != DefaultMaxInflatedBytes {
		t.Fatalf("DefaultLimits = %+v", got)
	}

	t.Run("size caps", func(t *testing.T) {
		big := bytes.Repeat([]byte("A"), 4096)
		for _, format := range []Format{FormatZIP, FormatTAR, FormatTarGz, FormatGzip} {
			blob, err := Create([]InputFile{{Name: "big.bin", Data: big}}, format)
			if err != nil {
				t.Fatalf("Create(%s): %v", format, err)
			}
			src := Source{Data: blob, Format: format}
			if _, err := Extract(src, Limits{MaxTotalSize: 1024}); !errors.Is(err, ErrSizeLimitExceeded) {
				t.Errorf("%s: MaxTotalSize err = %v, want ErrSizeLimitExceeded", format, err)
			}
			if _, err := Extract(src, Limits{MaxFileSize: 512}); !errors.Is(err, ErrSizeLimitExceeded) {
				t.Errorf("%s: MaxFileSize err = %v, want ErrSizeLimitExceeded", format, err)
			}
			if res, err := Extract(src, Limits{MaxFileSize: 4096, MaxTotalSize: 4096}); err != nil || len(res.Files) != 1 {
				t.Errorf("%s: exact-fit extraction failed: %v", format, err)
			}
		}

		// The total is cumulative across files.
		multi, err := Create([]InputFile{{Name: "a", Data: big}, {Name: "b", Data: big}, {Name: "c", Data: big}}, FormatTAR)
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if _, err := Extract(Source{Data: multi, Format: FormatTAR}, Limits{MaxTotalSize: 10_000}); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Errorf("cumulative MaxTotalSize err = %v", err)
		}
	})

	t.Run("file count", func(t *testing.T) {
		files := make([]InputFile, 5)
		for i := range files {
			files[i] = InputFile{Name: fmt.Sprintf("f%d.txt", i), Data: []byte{byte('0' + i)}}
		}
		for _, format := range []Format{FormatZIP, FormatTAR, FormatTarGz} {
			blob, err := Create(files, format)
			if err != nil {
				t.Fatalf("Create(%s): %v", format, err)
			}
			src := Source{Data: blob, Format: format}
			if _, err := Extract(src, Limits{MaxFiles: 4}); !errors.Is(err, ErrFileLimitExceeded) {
				t.Errorf("%s: Extract MaxFiles err = %v, want ErrFileLimitExceeded", format, err)
			}
			if res, err := Extract(src, Limits{MaxFiles: 5}); err != nil || len(res.Files) != 5 {
				t.Errorf("%s: Extract at the limit failed: %v", format, err)
			}
			// Listing caps cleanly instead of failing or returning everything.
			listed, err := List(src, Limits{MaxFiles: 3})
			if err != nil || len(listed.Entries) != 3 || !listed.Truncated {
				t.Errorf("%s: List MaxFiles = %d entries truncated=%v err=%v", format, len(listed.Entries), listed != nil && listed.Truncated, err)
			}
			full, err := List(src, Limits{MaxFiles: 5})
			if err != nil || len(full.Entries) != 5 || full.Truncated {
				t.Errorf("%s: List at the limit = %+v, %v", format, full, err)
			}
		}
	})

	t.Run("skipped tar headers count toward MaxFiles", func(t *testing.T) {
		headers := make([]tar.Header, 0, 50)
		for i := range 50 {
			headers = append(headers, tar.Header{Typeflag: tar.TypeSymlink, Name: fmt.Sprintf("link%d", i), Linkname: "target"})
		}
		blob := buildTar(t, headers...)
		if _, err := Extract(Source{Data: blob, Format: FormatTAR}, Limits{MaxFiles: 10}); !errors.Is(err, ErrFileLimitExceeded) {
			t.Fatalf("Extract err = %v, want ErrFileLimitExceeded", err)
		}
		listed, err := List(Source{Data: blob, Format: FormatTAR}, Limits{MaxFiles: 10})
		if err != nil || !listed.Truncated || len(listed.Skipped) != 10 {
			t.Fatalf("List = %+v, %v", listed, err)
		}
	})

	t.Run("gzip bomb is capped while only skipping", func(t *testing.T) {
		// One 4 MiB entry that compresses to a few kilobytes. Listing never
		// keeps the data, yet must still stop inflating at the cap.
		blob := gzipBytes(t, buildTar(t, tar.Header{Name: "zeros.bin", Size: 4 << 20}, tar.Header{Name: "after.txt", Size: 1}))
		if len(blob) > 64<<10 {
			t.Fatalf("test archive is unexpectedly large: %d bytes", len(blob))
		}
		src := Source{Name: "bomb.tar.gz", Data: blob}
		tight := Limits{MaxInflatedBytes: 1 << 20, MaxFileSize: 1 << 30, MaxTotalSize: 1 << 30}
		if _, err := List(src, tight); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Errorf("List err = %v, want ErrSizeLimitExceeded", err)
		}
		if _, err := Extract(src, tight); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Errorf("Extract err = %v, want ErrSizeLimitExceeded", err)
		}
		// With room to spare the same archive lists fine.
		if res, err := List(src, Limits{}); err != nil || len(res.Entries) != 2 {
			t.Errorf("List with defaults = %+v, %v", res, err)
		}

		single := gzipBytes(t, make([]byte, 4<<20))
		if _, err := List(Source{Name: "zeros.gz", Data: single}, tight); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Errorf("single gzip List err = %v, want ErrSizeLimitExceeded", err)
		}
	})

	t.Run("inflate cap is exact", func(t *testing.T) {
		tarBlob := buildTar(t, tar.Header{Name: "a", Size: 100})
		src := Source{Data: gzipBytes(t, tarBlob), Format: FormatTarGz}
		if _, err := List(src, Limits{MaxInflatedBytes: int64(len(tarBlob))}); err != nil {
			t.Errorf("List at exactly the inflated size failed: %v", err)
		}
		if _, err := List(src, Limits{MaxInflatedBytes: int64(len(tarBlob)) - 1}); !errors.Is(err, ErrSizeLimitExceeded) {
			t.Errorf("List one byte under the inflated size err = %v", err)
		}
	})
}

func TestDetectFormat(t *testing.T) {
	zipBlob := buildZip(t, zipEntry{name: "a", data: "x"})
	tarBlob := buildTar(t, tar.Header{Name: "a", Size: 1})
	emptyZip := []byte("PK\x05\x06" + strings.Repeat("\x00", 18))

	cases := []struct {
		name string
		data []byte
		want Format
	}{
		{"x.zip", zipBlob, FormatZIP},
		{"misnamed.tar", zipBlob, FormatZIP},
		{"empty.zip", emptyZip, FormatZIP},
		{"x.tar", tarBlob, FormatTAR},
		{"noext", tarBlob, FormatTAR},
		{"x.tar.gz", gzipBytes(t, tarBlob), FormatTarGz},
		{"x.TGZ", gzipBytes(t, []byte("not a tar")), FormatTarGz},
		{"sniffed.gz", gzipBytes(t, tarBlob), FormatTarGz},
		{"x.gz", gzipBytes(t, []byte("plain")), FormatGzip},
		{"x.bz2", []byte("BZh9" + "garbage"), FormatBzip2},
		{"x.tbz", []byte("BZh1" + "garbage"), FormatTarBz2},
		{"x.zip", []byte("no magic"), FormatZIP},
		{"x.tar", []byte("no magic"), FormatTAR},
		{"x.tar.bz2", []byte("no magic"), FormatTarBz2},
		{"x.bz", []byte("no magic"), FormatBzip2},
		{"x.txt", []byte("no magic"), FormatUnknown},
		{"", nil, FormatUnknown},
		{"x.gz", nil, FormatGzip},
	}
	for _, tc := range cases {
		if got := DetectFormat(tc.name, tc.data); got != tc.want {
			t.Errorf("DetectFormat(%q, %d bytes) = %q, want %q", tc.name, len(tc.data), got, tc.want)
		}
	}

	for _, fn := range []func() error{
		func() error { _, err := List(Source{Name: "x.txt", Data: []byte("plain text")}, Limits{}); return err },
		func() error {
			_, err := Extract(Source{Name: "x.txt", Data: []byte("plain text")}, Limits{})
			return err
		},
	} {
		if err := fn(); !errors.Is(err, ErrUnsupportedFormat) {
			t.Errorf("unsupported input err = %v, want ErrUnsupportedFormat", err)
		}
	}
}

func TestMalformedArchivesFailCleanly(t *testing.T) {
	valid := buildZip(t, zipEntry{name: "a", data: "hello"})
	for _, src := range []Source{
		{Data: valid[:len(valid)/2], Format: FormatZIP},
		{Data: []byte("PK\x03\x04truncated"), Format: FormatZIP},
		{Data: bytes.Repeat([]byte{0xAB}, 2048), Format: FormatTAR},
		{Data: []byte{0x1F, 0x8B, 0x08, 0x00}, Format: FormatGzip},
		{Data: []byte{0x1F, 0x8B, 0x08, 0x00}, Format: FormatTarGz},
		{Data: []byte("not gzip"), Format: FormatGzip},
	} {
		if _, err := List(src, Limits{}); err == nil {
			t.Errorf("List(%s, %q) succeeded on malformed input", src.Format, src.Data[:min(len(src.Data), 12)])
		}
		if _, err := Extract(src, Limits{}); err == nil {
			t.Errorf("Extract(%s, %q) succeeded on malformed input", src.Format, src.Data[:min(len(src.Data), 12)])
		}
	}
}

func FuzzArchive(f *testing.F) {
	files := []InputFile{{Name: "a.txt", Data: []byte("alpha")}, {Name: "dir/b.bin", Data: bytes.Repeat([]byte{7}, 300)}}
	for _, format := range []Format{FormatZIP, FormatTAR, FormatTarGz} {
		blob, err := Create(files, format)
		if err != nil {
			f.Fatalf("seed %s: %v", format, err)
		}
		f.Add(blob)
	}
	gz, err := Create(files[:1], FormatGzip)
	if err != nil {
		f.Fatalf("seed gz: %v", err)
	}
	f.Add(gz)
	for _, name := range []string{"testdata/hello.txt.bz2", "testdata/sample.tar.bz2", "testdata/zeros-3mb.bz2"} {
		f.Add(mustReadFile(f, name))
	}
	f.Add(buildTar(f, tar.Header{Typeflag: tar.TypeSymlink, Name: "l", Linkname: "/etc/passwd"}, tar.Header{Name: "../up", Size: 1}))
	f.Add(buildZip(f, zipEntry{name: "./"}, zipEntry{name: "x", data: "y", flags: 1}, zipEntry{name: "x", data: "z"}))
	f.Add([]byte{})

	limits := Limits{MaxFiles: 64, MaxFileSize: 1 << 16, MaxTotalSize: 1 << 18, MaxInflatedBytes: 1 << 20}
	formats := []Format{FormatUnknown, FormatZIP, FormatTAR, FormatTarGz, FormatTarBz2, FormatGzip, FormatBzip2}

	f.Fuzz(func(t *testing.T, data []byte) {
		for _, format := range formats {
			src := Source{Name: "fuzz", Data: data, Format: format}

			if listed, err := List(src, limits); err == nil {
				if len(listed.Entries)+len(listed.Skipped) > limits.MaxFiles {
					t.Fatalf("%s: List returned %d entries past MaxFiles", format, len(listed.Entries)+len(listed.Skipped))
				}
				for _, e := range listed.Entries {
					checkFuzzName(t, e.Name)
					if e.Size < 0 || e.CompressedSize < 0 {
						t.Fatalf("%s: negative size in %+v", format, e)
					}
				}
			}

			res, err := Extract(src, limits)
			if err != nil {
				continue
			}
			if len(res.Files) > limits.MaxFiles {
				t.Fatalf("%s: extracted %d files past MaxFiles", format, len(res.Files))
			}
			var total int64
			seen := map[string]bool{}
			for _, file := range res.Files {
				checkFuzzName(t, file.Name)
				if seen[file.Name] {
					t.Fatalf("%s: path %q extracted twice", format, file.Name)
				}
				seen[file.Name] = true
				if int64(len(file.Data)) > limits.MaxFileSize {
					t.Fatalf("%s: file %q is %d bytes, over MaxFileSize", format, file.Name, len(file.Data))
				}
				total += int64(len(file.Data))
			}
			if total > limits.MaxTotalSize {
				t.Fatalf("%s: extracted %d bytes, over MaxTotalSize", format, total)
			}
		}
	})
}

// checkFuzzName asserts that a returned entry name is a safe relative path.
func checkFuzzName(t *testing.T, name string) {
	t.Helper()
	if name == "" || !utf8.ValidString(name) {
		t.Fatalf("invalid entry name %q", name)
	}
	if strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		t.Fatalf("entry name %q is not a relative slash path", name)
	}
	for seg := range strings.SplitSeq(name, "/") {
		if seg == ".." || seg == "" || seg == "." {
			t.Fatalf("entry name %q has an unsafe segment %q", name, seg)
		}
	}
	for _, r := range name {
		if isUnsafeDisplayRune(r) {
			t.Fatalf("entry name %q keeps unsafe rune %U", name, r)
		}
	}
}
