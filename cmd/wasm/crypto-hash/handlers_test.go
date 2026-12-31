//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
)

func TestStreamingChecksum(t *testing.T) {
	data := bytes.Repeat([]byte("libreutils "), 5000)
	started, err := wasmrt.Invoke(handlers, "hashInit", "sha256", "MD5", "sha3-512")
	if err != nil {
		t.Fatal(err)
	}
	handle := started.Get("handle").Int()
	if got := started.Get("algorithms").Length(); got != 3 {
		t.Fatalf("hashInit reported %d algorithms, want 3", got)
	}
	for start := 0; start < len(data); start += 7001 {
		progress, err := wasmrt.Invoke(handlers, "hashUpdate", handle, data[start:min(start+7001, len(data))])
		if err != nil {
			t.Fatal(err)
		}
		if want := min(start+7001, len(data)); progress.Get("size").Int() != want {
			t.Fatalf("size after update = %d, want %d", progress.Get("size").Int(), want)
		}
	}
	final, err := wasmrt.Invoke(handlers, "hashFinal", handle)
	if err != nil {
		t.Fatal(err)
	}
	if final.Get("size").Int() != len(data) {
		t.Errorf("final size = %d, want %d", final.Get("size").Int(), len(data))
	}
	for _, algorithm := range []string{"sha256", "md5", "sha3-512"} {
		want, _ := checksum.Hash(algorithm, data)
		if got := final.Get("digests").Get(algorithm).String(); got != want {
			t.Errorf("%s = %s, want %s", algorithm, got, want)
		}
	}

	// The handle is gone after the final call.
	for _, action := range []string{"hashUpdate", "hashFinal"} {
		if _, err := wasmrt.Invoke(handlers, action, handle, []byte("x")); err == nil {
			t.Errorf("%s worked on a finished checksum", action)
		}
	}
	if len(hashes) != 0 {
		t.Errorf("%d checksums are still held", len(hashes))
	}
}

func TestChecksumErrors(t *testing.T) {
	for name, args := range map[string][]any{
		"no algorithm":      {},
		"unknown algorithm": {"sha256", "crc32"},
		"not a string":      {7},
	} {
		if _, err := wasmrt.Invoke(handlers, "hashInit", args...); err == nil {
			t.Errorf("hashInit accepted %s", name)
		}
	}
	if _, err := wasmrt.Invoke(handlers, "hashUpdate", 999, []byte("x")); err == nil {
		t.Error("hashUpdate accepted an unknown handle")
	}
	if _, err := wasmrt.Invoke(handlers, "hashUpdate", "1", []byte("x")); err == nil {
		t.Error("hashUpdate accepted a handle that is not a number")
	}

	started, err := wasmrt.Invoke(handlers, "hashInit", "sha1")
	if err != nil {
		t.Fatal(err)
	}
	handle := started.Get("handle").Int()
	if _, err := wasmrt.Invoke(handlers, "hashUpdate", handle, "text"); err == nil {
		t.Error("hashUpdate accepted a string as a chunk")
	}
	if _, err := wasmrt.Invoke(handlers, "hashUpdate", handle, make([]byte, maxChunk+1)); err == nil {
		t.Error("hashUpdate accepted a chunk over the limit")
	}
	// Aborting forgets the checksum; aborting again changes nothing.
	for range 2 {
		if _, err := wasmrt.Invoke(handlers, "hashAbort", handle); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := wasmrt.Invoke(handlers, "hashFinal", handle); err == nil {
		t.Error("hashFinal worked on an aborted checksum")
	}

	// A page that never finishes its checksums runs into the cap.
	var handles []int
	for range maxHashes {
		started, err := wasmrt.Invoke(handlers, "hashInit", "md5")
		if err != nil {
			t.Fatal(err)
		}
		handles = append(handles, started.Get("handle").Int())
	}
	if _, err := wasmrt.Invoke(handlers, "hashInit", "md5"); err == nil {
		t.Error("hashInit went past the cap on checksums in progress")
	}
	for _, handle := range handles {
		wasmrt.Invoke(handlers, "hashAbort", handle)
	}
	if len(hashes) != 0 {
		t.Errorf("%d checksums are still held", len(hashes))
	}
}

func TestEncryptDecrypt(t *testing.T) {
	plaintext := []byte("attack at dawn \x00\xff")
	sealed, err := wasmrt.Invoke(handlers, "encrypt", plaintext, "pässword")
	if err != nil {
		t.Fatal(err)
	}
	blob := wasmrt.GoBytes(sealed.Get("data"))
	if !envelope.IsEnvelope(blob) || len(blob) != len(plaintext)+envelope.Overhead {
		t.Fatalf("encrypt did not return a LUE1 envelope (%d bytes)", len(blob))
	}
	// The module and the package must agree in both directions.
	if direct, err := envelope.Decrypt(blob, "pässword"); err != nil || !bytes.Equal(direct, plaintext) {
		t.Errorf("the package could not open the module's envelope: %v", err)
	}
	opened, err := wasmrt.Invoke(handlers, "decrypt", blob, "pässword")
	if err != nil || !bytes.Equal(wasmrt.GoBytes(opened.Get("data")), plaintext) {
		t.Errorf("decrypt did not return the plaintext: %v", err)
	}
	if _, err := wasmrt.Invoke(handlers, "decrypt", blob, "wrong"); err == nil || !strings.Contains(err.Error(), "wrong password") {
		t.Errorf("a wrong password gave %v", err)
	}
	if _, err := wasmrt.Invoke(handlers, "encrypt", plaintext, ""); err == nil {
		t.Error("encrypt accepted an empty password")
	}
	if _, err := wasmrt.Invoke(handlers, "decrypt", []byte("not an envelope"), "pw"); err == nil {
		t.Error("decrypt accepted bytes that are no envelope")
	}
	if _, err := wasmrt.Invoke(handlers, "encrypt", "text", "pw"); err == nil {
		t.Error("encrypt accepted a string as data")
	}
}

func TestDecryptLegacy(t *testing.T) {
	const dir = "../../../pkg/tools/envelope/testdata/legacy_v1/"
	index, err := os.ReadFile(dir + "fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		File     string `json:"file"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(index, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) < 3 {
		t.Fatalf("only %d legacy fixtures", len(fixtures))
	}
	for _, fixture := range fixtures {
		payload, err := os.ReadFile(dir + fixture.File)
		if err != nil {
			t.Fatal(err)
		}
		want, err := envelope.DecryptLegacyV1(string(payload), fixture.Password)
		if err != nil {
			t.Fatalf("%s: %v", fixture.File, err)
		}
		got, err := wasmrt.Invoke(handlers, "decryptLegacy", payload, fixture.Password)
		if err != nil {
			t.Errorf("%s: %v", fixture.File, err)
			continue
		}
		if !bytes.Equal(wasmrt.GoBytes(got.Get("data")), want.Plaintext) ||
			got.Get("filename").String() != want.Filename || got.Get("mimeType").String() != want.MIMEType ||
			got.Get("algorithm").String() != want.Algorithm || got.Get("iterations").Int() != want.Iterations {
			t.Errorf("%s: the module and the package disagree", fixture.File)
		}
		if _, err := wasmrt.Invoke(handlers, "decryptLegacy", payload, fixture.Password+"x"); err == nil {
			t.Errorf("%s: a wrong password was accepted", fixture.File)
		}
	}
}
