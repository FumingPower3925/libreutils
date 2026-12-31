//go:build js && wasm

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
)

func TestCreateListExtract(t *testing.T) {
	inputs := []any{"notes/read me.txt", []byte("hello"), "data.bin", []byte{0, 1, 2, 3, 0xff}, "empty", []byte{}}
	for _, format := range archive.CreatableFormats() {
		if format == archive.FormatGzip {
			continue // one file only; see below
		}
		packed, err := wasmrt.Invoke(handlers, "create", append([]any{string(format)}, inputs...)...)
		if err != nil {
			t.Fatalf("%s: create: %v", format, err)
		}
		blob := wasmrt.GoBytes(packed.Get("data"))
		name := "bundle." + string(format)

		listing, err := wasmrt.Invoke(handlers, "list", name, blob)
		if err != nil {
			t.Fatalf("%s: list: %v", format, err)
		}
		if listing.Get("format").String() != string(format) || listing.Get("entries").Length() != 3 ||
			listing.Get("truncated").Bool() || listing.Get("encrypted").Bool() || listing.Get("skipped").Length() != 0 {
			t.Errorf("%s: unexpected listing with %d entries", format, listing.Get("entries").Length())
		}
		sizes := map[string]int{}
		for i := range listing.Get("entries").Length() {
			entry := listing.Get("entries").Index(i)
			sizes[entry.Get("name").String()] = entry.Get("size").Int()
			if entry.Get("isDir").Bool() || entry.Get("encrypted").Bool() {
				t.Errorf("%s: entry %q is flagged as a directory or as encrypted", format, entry.Get("name").String())
			}
		}
		if sizes["notes/read me.txt"] != 5 || sizes["data.bin"] != 5 || len(sizes) != 3 {
			t.Errorf("%s: listed sizes = %v", format, sizes)
		}

		unpacked, err := wasmrt.Invoke(handlers, "extract", name, blob)
		if err != nil {
			t.Fatalf("%s: extract: %v", format, err)
		}
		got := map[string]string{}
		for i := range unpacked.Get("files").Length() {
			file := unpacked.Get("files").Index(i)
			got[file.Get("name").String()] = string(wasmrt.GoBytes(file.Get("data")))
		}
		if got["notes/read me.txt"] != "hello" || got["data.bin"] != "\x00\x01\x02\x03\xff" || got["empty"] != "" || len(got) != 3 {
			t.Errorf("%s: extracted %q", format, got)
		}
	}

	packed, err := wasmrt.Invoke(handlers, "create", "gz", "single.txt", []byte("one file"))
	if err != nil {
		t.Fatal(err)
	}
	unpacked, err := wasmrt.Invoke(handlers, "extract", "single.txt.gz", wasmrt.GoBytes(packed.Get("data")))
	if err != nil {
		t.Fatal(err)
	}
	if file := unpacked.Get("files").Index(0); unpacked.Get("files").Length() != 1 ||
		file.Get("name").String() != "single.txt" || string(wasmrt.GoBytes(file.Get("data"))) != "one file" {
		t.Error("the gzip round trip did not return the one file")
	}
}

func TestBzip2IsRead(t *testing.T) {
	blob, err := os.ReadFile("../../../pkg/tools/archive/testdata/sample.tar.bz2")
	if err != nil {
		t.Fatal(err)
	}
	listing, err := wasmrt.Invoke(handlers, "list", "sample.tar.bz2", blob)
	if err != nil {
		t.Fatal(err)
	}
	if listing.Get("format").String() != "tar.bz2" || listing.Get("entries").Length() == 0 {
		t.Errorf("format %q with %d entries", listing.Get("format").String(), listing.Get("entries").Length())
	}
}

func TestArchiveErrors(t *testing.T) {
	for name, args := range map[string][]any{
		"no files":            {"zip"},
		"a name without data": {"zip", "a.txt"},
		"an unknown format":   {"rar", "a.txt", []byte("x")},
		"a read-only format":  {"tar.bz2", "a.txt", []byte("x")},
		"a traversal name":    {"zip", "../a.txt", []byte("x")},
		"data that is text":   {"zip", "a.txt", "x"},
		"a name that is data": {"zip", []byte("a.txt"), []byte("x")},
		"two files for gzip":  {"gz", "a.txt", []byte("x"), "b.txt", []byte("y")},
	} {
		if _, err := wasmrt.Invoke(handlers, "create", args...); err == nil {
			t.Errorf("create accepted %s", name)
		}
	}
	tooMany := []any{"zip"}
	for range maxCreateFiles + 1 {
		tooMany = append(tooMany, "f", []byte{})
	}
	if _, err := wasmrt.Invoke(handlers, "create", tooMany...); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("create with too many files gave %v", err)
	}

	for _, action := range []string{"list", "extract"} {
		if _, err := wasmrt.Invoke(handlers, action, "notes.txt", []byte("not an archive")); err == nil {
			t.Errorf("%s accepted a file that is no archive", action)
		}
		if _, err := wasmrt.Invoke(handlers, action, "a.zip"); err == nil {
			t.Errorf("%s accepted a call without data", action)
		}
	}
}

// A file name that hides its real extension behind a right-to-left override
// must not reach the page in that form.
func TestExtractedNamesAreSafeToShow(t *testing.T) {
	packed, err := wasmrt.Invoke(handlers, "create", "zip", "photo\u202egpj.exe", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	unpacked, err := wasmrt.Invoke(handlers, "extract", "a.zip", wasmrt.GoBytes(packed.Get("data")))
	if err != nil {
		t.Fatal(err)
	}
	if name := unpacked.Get("files").Index(0).Get("name").String(); strings.ContainsRune(name, '\u202e') {
		t.Errorf("extracted name %q still holds the override character", name)
	}
}
