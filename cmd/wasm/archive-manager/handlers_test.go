//go:build js && wasm

package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"syscall/js"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
)

func extractAllViaSession(t *testing.T, name string, data any) (map[string][]byte, int) {
	t.Helper()
	opened, err := wasmrt.Invoke(handlers, "extractOpen", name, data)
	if err != nil {
		t.Fatalf("extractOpen(%s): %v", name, err)
	}
	handle := opened.Get("handle").Int()
	defer func() {
		_, _ = wasmrt.Invoke(handlers, "extractClose", handle)
	}()

	got := map[string][]byte{}
	skipped := 0
	for {
		step, err := wasmrt.Invoke(handlers, "extractNext", handle)
		if err != nil {
			t.Fatalf("extractNext(%s): %v", name, err)
		}
		if step.Get("done").Bool() {
			skipped = step.Get("skipped").Length()
			break
		}
		if !step.Get("isDir").Bool() {
			got[step.Get("name").String()] = wasmrt.GoBytes(step.Get("data"))
		}
	}
	return got, skipped
}

func TestCreateListExtractAllFormats(t *testing.T) {
	inputs := []any{"notes/read me.txt", []byte("hello"), "data.bin", []byte{0, 1, 2, 3, 0xff}, "empty", []byte{}}
	for _, format := range archive.CreatableFormats() {
		if archive.IsSingleFileFormat(format) {
			continue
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

		one, err := wasmrt.Invoke(handlers, "extractOne", name, blob, "notes/read me.txt")
		if err != nil || string(wasmrt.GoBytes(one.Get("data"))) != "hello" {
			t.Fatalf("%s: extractOne = %v, %v", format, one, err)
		}

		prev, err := wasmrt.Invoke(handlers, "previewOne", name, blob, "notes/read me.txt", 3)
		if err != nil || !prev.Get("truncated").Bool() || string(wasmrt.GoBytes(prev.Get("data"))) != "hel" {
			t.Fatalf("%s: previewOne = %v, %v", format, prev, err)
		}

		got, skipped := extractAllViaSession(t, name, blob)
		if skipped != 0 || string(got["notes/read me.txt"]) != "hello" || string(got["data.bin"]) != "\x00\x01\x02\x03\xff" || len(got["empty"]) != 0 || len(got) != 3 {
			t.Errorf("%s: extracted %q (skipped=%d)", format, got, skipped)
		}
	}

	for _, format := range []archive.Format{archive.FormatGzip, archive.FormatZstd, archive.FormatXz, archive.FormatBzip2} {
		packed, err := wasmrt.Invoke(handlers, "create", string(format), "single.txt", []byte("one file"))
		if err != nil {
			t.Fatalf("%s: create: %v", format, err)
		}
		got, _ := extractAllViaSession(t, "single.txt."+string(format), wasmrt.GoBytes(packed.Get("data")))
		if string(got["single.txt"]) != "one file" || len(got) != 1 {
			t.Errorf("%s: single-file round trip got %q", format, got)
		}
	}
}

func TestFixtures7zRARAndBzip2(t *testing.T) {
	for _, tc := range []struct {
		path   string
		format string
		minLen int
	}{
		{"../../../pkg/tools/archive/testdata/sample.tar.bz2", "tar.bz2", 2},
		{"../../../pkg/tools/archive/testdata/sample.7z", "7z", 2},
		{"../../../pkg/tools/archive/testdata/sample.rar", "rar", 2},
	} {
		blob, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		listing, err := wasmrt.Invoke(handlers, "list", tc.path, blob)
		if err != nil {
			t.Fatalf("%s: list: %v", tc.format, err)
		}
		if listing.Get("format").String() != tc.format || listing.Get("entries").Length() < tc.minLen {
			t.Errorf("%s: format %q with %d entries", tc.format, listing.Get("format").String(), listing.Get("entries").Length())
		}
	}
}

func TestStreamingBridgeAndOver2000Files(t *testing.T) {
	// Mock worker streaming hooks on globalThis to test the File.slice() bridge
	// and output chunk streaming end-to-end inside Node.js WASM tests.
	files := map[int][]byte{}
	pinned := map[int]bool{}
	var streamed []byte

	readFn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		fid := args[0].Int()
		off := int(args[1].Float())
		target := args[2]
		src := files[fid]
		if off >= len(src) {
			return 0
		}
		n := min(target.Get("byteLength").Int(), len(src)-off)
		js.CopyBytesToJS(target.Call("subarray", 0, n), src[off:off+n])
		return n
	})
	defer readFn.Release()

	pinFn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		pinned[args[0].Int()] = true
		return nil
	})
	defer pinFn.Release()

	releaseFn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		delete(pinned, args[0].Int())
		return nil
	})
	defer releaseFn.Release()

	writeFn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		streamed = append(streamed, wasmrt.GoBytes(args[0])...)
		return nil
	})
	defer writeFn.Release()

	js.Global().Set("__luReadAt", readFn)
	js.Global().Set("__luPinFile", pinFn)
	js.Global().Set("__luReleaseFile", releaseFn)
	js.Global().Set("__luWriteChunk", writeFn)
	defer func() {
		js.Global().Delete("__luReadAt")
		js.Global().Delete("__luPinFile")
		js.Global().Delete("__luReleaseFile")
		js.Global().Delete("__luWriteChunk")
	}()

	// Pack 2,100 files via streaming create (proving the 2,000-file cap is gone).
	const count = 2100
	descriptors := js.Global().Get("Array").New(count)
	for i := range count {
		fid := i + 1
		body := fmt.Appendf(nil, "payload-%04d", i)
		files[fid] = body
		desc := js.Global().Get("Object").New()
		desc.Set("__luFileId", fid)
		desc.Set("name", fmt.Sprintf("dir/file-%04d.txt", i))
		desc.Set("size", len(body))
		descriptors.SetIndex(i, desc)
	}

	res, err := wasmrt.Invoke(handlers, "create", "zip", descriptors)
	if err != nil {
		t.Fatalf("streaming create(2100 files): %v", err)
	}
	if int(res.Get("totalBytes").Float()) != len(streamed) || len(streamed) == 0 {
		t.Fatalf("streamed %d bytes, reported %v", len(streamed), res.Get("totalBytes"))
	}

	// Now inspect and extract from the streamed archive via __luReadAt.
	const archiveID = 99999
	files[archiveID] = streamed
	arcDesc := js.Global().Get("Object").New()
	arcDesc.Set("__luFileId", archiveID)
	arcDesc.Set("name", "many.zip")
	arcDesc.Set("size", len(streamed))

	listing, err := wasmrt.Invoke(handlers, "list", "many.zip", arcDesc)
	if err != nil {
		t.Fatalf("streaming list: %v", err)
	}
	if listing.Get("entries").Length() != count || listing.Get("truncated").Bool() {
		t.Fatalf("listed %d entries, want %d", listing.Get("entries").Length(), count)
	}

	one, err := wasmrt.Invoke(handlers, "extractOne", "many.zip", arcDesc, "dir/file-2099.txt")
	if err != nil || string(wasmrt.GoBytes(one.Get("data"))) != "payload-2099" {
		t.Fatalf("streaming extractOne: %v, %v", one, err)
	}

	opened, err := wasmrt.Invoke(handlers, "extractOpen", "many.zip", arcDesc)
	if err != nil {
		t.Fatalf("streaming extractOpen: %v", err)
	}
	if !pinned[archiveID] {
		t.Error("extractOpen did not pin file handle")
	}
	handle := opened.Get("handle").Int()
	if _, err := wasmrt.Invoke(handlers, "extractClose", handle); err != nil {
		t.Fatalf("extractClose: %v", err)
	}
	if pinned[archiveID] {
		t.Error("extractClose did not release pinned file handle")
	}
}

func TestArchiveErrors(t *testing.T) {
	for name, args := range map[string][]any{
		"no files":            {"zip"},
		"a name without data": {"zip", "a.txt"},
		"an unknown format":   {"rar", "a.txt", []byte("x")},
		"a read-only format":  {"7z", "a.txt", []byte("x")},
		"a traversal name":    {"zip", "../a.txt", []byte("x")},
		"data that is text":   {"zip", "a.txt", "x"},
		"a name that is data": {"zip", []byte("a.txt"), []byte("x")},
		"two files for gzip":  {"gz", "a.txt", []byte("x"), "b.txt", []byte("y")},
		"two files for zstd":  {"zst", "a.txt", []byte("x"), "b.txt", []byte("y")},
	} {
		if _, err := wasmrt.Invoke(handlers, "create", args...); err == nil {
			t.Errorf("create accepted %s", name)
		}
	}

	for _, action := range []string{"list", "extractOpen"} {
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
	got, _ := extractAllViaSession(t, "a.zip", wasmrt.GoBytes(packed.Get("data")))
	for name := range got {
		if strings.ContainsRune(name, '\u202e') {
			t.Errorf("extracted name %q still holds the override character", name)
		}
	}
}

func TestPasswordsAndCompressionLevels(t *testing.T) {
	const pw = "wasm-secret-password"
	payload := []byte(strings.Repeat("compressible-wasm-line-0123456789\n", 400))

	// Compression levels: Store vs Best on ZIP.
	stored, err := wasmrt.Invoke(handlers, "create", "zip", wasmrt.Object{"level": "store"}, "log.txt", payload)
	if err != nil {
		t.Fatalf("create store zip: %v", err)
	}
	best, err := wasmrt.Invoke(handlers, "create", "zip", wasmrt.Object{"level": "best"}, "log.txt", payload)
	if err != nil {
		t.Fatalf("create best zip: %v", err)
	}
	if len(wasmrt.GoBytes(stored.Get("data"))) <= len(wasmrt.GoBytes(best.Get("data")))*4 {
		t.Fatalf("expected store zip (%dB) to be much larger than best (%dB)",
			len(wasmrt.GoBytes(stored.Get("data"))), len(wasmrt.GoBytes(best.Get("data"))))
	}

	// XZ Maximum (16 MiB dict) works cleanly inside WASM memory bounds.
	xzBest, err := wasmrt.Invoke(handlers, "create", "xz", wasmrt.Object{"level": "best"}, "log.txt", payload)
	if err != nil {
		t.Fatalf("create best xz: %v", err)
	}
	xzOut, err := wasmrt.Invoke(handlers, "extractOne", "log.txt.xz", wasmrt.GoBytes(xzBest.Get("data")), "log.txt")
	if err != nil || !bytes.Equal(wasmrt.GoBytes(xzOut.Get("data")), payload) {
		t.Fatalf("extractOne best xz: err=%v", err)
	}

	// Password-protected AES-256 ZIP round-trip via WASM handlers.
	encRes, err := wasmrt.Invoke(handlers, "create", "zip", wasmrt.Object{"level": "default", "password": pw}, "secret.txt", []byte("vault contents"))
	if err != nil {
		t.Fatalf("create encrypted zip: %v", err)
	}
	encBlob := wasmrt.GoBytes(encRes.Get("data"))

	// List without password reports encrypted=true, unlocked=false.
	listed, err := wasmrt.Invoke(handlers, "list", "vault.zip", encBlob)
	if err != nil || !listed.Get("encrypted").Bool() || listed.Get("unlocked").Bool() {
		t.Fatalf("list encrypted zip: %v, %v", listed, err)
	}
	// Preview / extract without password return ERR_PASSWORD_REQUIRED.
	if _, err := wasmrt.Invoke(handlers, "previewOne", "vault.zip", encBlob, "secret.txt", 1024); err == nil || !strings.HasPrefix(err.Error(), "ERR_PASSWORD_REQUIRED:") {
		t.Fatalf("previewOne(no pw) err = %v, want ERR_PASSWORD_REQUIRED", err)
	}
	// Wrong password returns ERR_WRONG_PASSWORD.
	if _, err := wasmrt.Invoke(handlers, "list", "vault.zip", encBlob, "wrong"); err == nil || !strings.HasPrefix(err.Error(), "ERR_WRONG_PASSWORD:") {
		t.Fatalf("list(wrong pw) err = %v, want ERR_WRONG_PASSWORD", err)
	}
	// Right password lists, previews, extracts single, and extracts session cleanly.
	unlocked, err := wasmrt.Invoke(handlers, "list", "vault.zip", encBlob, pw)
	if err != nil || !unlocked.Get("unlocked").Bool() {
		t.Fatalf("list(right pw): %v, %v", unlocked, err)
	}
	prev, err := wasmrt.Invoke(handlers, "previewOne", "vault.zip", encBlob, "secret.txt", 5, pw)
	if err != nil || !prev.Get("truncated").Bool() || string(wasmrt.GoBytes(prev.Get("data"))) != "vault" {
		t.Fatalf("previewOne(right pw): %v, %v", prev, err)
	}
	one, err := wasmrt.Invoke(handlers, "extractOne", "vault.zip", encBlob, "secret.txt", pw)
	if err != nil || string(wasmrt.GoBytes(one.Get("data"))) != "vault contents" {
		t.Fatalf("extractOne(right pw): %v, %v", one, err)
	}

	opened, err := wasmrt.Invoke(handlers, "extractOpen", "vault.zip", encBlob, pw)
	if err != nil {
		t.Fatalf("extractOpen(right pw): %v", err)
	}
	handle := opened.Get("handle").Int()
	defer func() { _, _ = wasmrt.Invoke(handlers, "extractClose", handle) }()
	step, err := wasmrt.Invoke(handlers, "extractNext", handle)
	if err != nil || step.Get("done").Bool() || string(wasmrt.GoBytes(step.Get("data"))) != "vault contents" {
		t.Fatalf("extractNext(right pw): %v, %v", step, err)
	}

	// Encrypted RAR reports structured ERR_PASSWORD_REQUIRED.
	encRAR, err := os.ReadFile("../../../pkg/tools/archive/testdata/encrypted.rar")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wasmrt.Invoke(handlers, "list", "encrypted.rar", encRAR); err == nil || !strings.HasPrefix(err.Error(), "ERR_PASSWORD_REQUIRED:") {
		t.Fatalf("list(encrypted.rar) err = %v, want ERR_PASSWORD_REQUIRED", err)
	}
}
