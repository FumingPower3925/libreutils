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
	algorithmNames := []string{"sha256", "MD5", "sha3-512", "blake3", "BLAKE2b-256", "xxhash64", "crc64-ecma", "ripemd160", "fnv1a-128"}
	started, err := wasmrt.Invoke(handlers, "hashInit", algorithmNames[0], algorithmNames[1], algorithmNames[2], algorithmNames[3], algorithmNames[4], algorithmNames[5], algorithmNames[6], algorithmNames[7], algorithmNames[8])
	if err != nil {
		t.Fatal(err)
	}
	handle := started.Get("handle").Int()
	if got := started.Get("algorithms").Length(); got != len(algorithmNames) {
		t.Fatalf("hashInit reported %d algorithms, want %d", got, len(algorithmNames))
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
	for _, name := range algorithmNames {
		algorithm, _ := checksum.Canonical(name)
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

func TestHashText(t *testing.T) {
	text := []byte("The quick brown fox jumps over the lazy dog")
	got, err := wasmrt.Invoke(handlers, "hashText", text, "sha256", "xxhash64", "blake3")
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("size").Int() != len(text) {
		t.Errorf("size = %d, want %d", got.Get("size").Int(), len(text))
	}
	for _, algorithm := range []string{"sha256", "xxhash64", "blake3"} {
		want, _ := checksum.Hash(algorithm, text)
		if digest := got.Get("digests").Get(algorithm).String(); digest != want {
			t.Errorf("%s = %s, want %s", algorithm, digest, want)
		}
	}
	// The empty text is a valid input; unknown algorithms and wrong types are not.
	if _, err := wasmrt.Invoke(handlers, "hashText", []byte{}, "md5"); err != nil {
		t.Errorf("hashText of nothing: %v", err)
	}
	for name, args := range map[string][]any{
		"no algorithm":      {text},
		"unknown algorithm": {text, "nope"},
		"text, not bytes":   {"text", "md5"},
		"too large":         {make([]byte, maxChunk+1), "md5"},
	} {
		if _, err := wasmrt.Invoke(handlers, "hashText", args...); err == nil {
			t.Errorf("hashText accepted %s", name)
		}
	}
	if len(hashes) != 0 {
		t.Errorf("hashText left %d checksums in progress", len(hashes))
	}
}

func TestChecksumErrors(t *testing.T) {
	for name, args := range map[string][]any{
		"no algorithm":      {},
		"unknown algorithm": {"sha256", "crc16"},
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

func TestEncryptDecryptV2(t *testing.T) {
	empty := []byte{}
	plaintext := []byte("v2 wasm payload — こんにちは 🔐")
	aad := []byte("header:context")

	// 1. XChaCha20-Poly1305 + Argon2id + ASCII Armor.
	enc, err := wasmrt.Invoke(handlers, "encrypt",
		plaintext, "xchacha20-poly1305", "password", "argon2id",
		"correct horse battery staple", empty, empty, aad, 0, "armor", empty,
	)
	if err != nil {
		t.Fatalf("encrypt xchacha20+argon2id: %v", err)
	}
	armor := enc.Get("text").String()
	if !strings.HasPrefix(armor, envelope.ArmorHeader) {
		t.Fatalf("expected ASCII armor, got %q", armor)
	}
	if enc.Get("cipher").String() != "XChaCha20-Poly1305" || enc.Get("kdf").String() != "Argon2id" {
		t.Fatalf("unexpected encrypt metadata: cipher=%s kdf=%s", enc.Get("cipher").String(), enc.Get("kdf").String())
	}
	dec, err := wasmrt.Invoke(handlers, "decrypt",
		[]byte(armor), "", "password", "correct horse battery staple", empty, empty, aad, 0, empty,
	)
	if err != nil {
		t.Fatalf("decrypt xchacha20+argon2id: %v", err)
	}
	if !bytes.Equal(wasmrt.GoBytes(dec.Get("data")), plaintext) {
		t.Fatalf("decrypted plaintext mismatch")
	}
	if dec.Get("format").String() != "LUE2" || dec.Get("cipher").String() != "XChaCha20-Poly1305" || dec.Get("kdf").String() != "Argon2id" || !dec.Get("hasAAD").Bool() {
		t.Errorf("unexpected decrypt metadata")
	}
	// Missing AAD must fail.
	if _, err := wasmrt.Invoke(handlers, "decrypt",
		[]byte(armor), "", "password", "correct horse battery staple", empty, empty, empty, 0, empty,
	); err == nil {
		t.Error("decrypt accepted missing AAD")
	}

	// 2. AES-256-GCM + Raw Key + Base64URL + AAD.
	rawKey := bytes.Repeat([]byte{0x42}, 32)
	encRawEnv, err := wasmrt.Invoke(handlers, "encrypt",
		plaintext, "aes-256-gcm", "raw", "", "", rawKey, empty, aad, 0, "base64url", empty,
	)
	if err != nil {
		t.Fatalf("encrypt raw key: %v", err)
	}
	decRawEnv, err := wasmrt.Invoke(handlers, "decrypt",
		[]byte(encRawEnv.Get("text").String()), "", "raw", "", rawKey, empty, aad, 0, empty,
	)
	if err != nil || !bytes.Equal(wasmrt.GoBytes(decRawEnv.Get("data")), plaintext) {
		t.Fatalf("decrypt raw key: %v", err)
	}

	// 3. Keyfile (arbitrary length -> HKDF-SHA256) + ChaCha20-Poly1305 + binary file.
	keyfile := bytes.Repeat([]byte("my-local-keyfile-secret"), 8)
	encKF, err := wasmrt.Invoke(handlers, "encrypt",
		plaintext, "chacha20-poly1305", "keyfile", "", "", empty, keyfile, empty, 1, "", empty,
	)
	if err != nil {
		t.Fatalf("encrypt keyfile: %v", err)
	}
	if encKF.Get("keyMode").String() != "keyfile-hkdf" || encKF.Get("kdf").String() != "HKDF-SHA256" {
		t.Errorf("keyfile meta = (%s, %s)", encKF.Get("keyMode").String(), encKF.Get("kdf").String())
	}
	decKF, err := wasmrt.Invoke(handlers, "decrypt",
		wasmrt.GoBytes(encKF.Get("data")), "", "keyfile", "", empty, keyfile, empty, 0, empty,
	)
	if err != nil || !bytes.Equal(wasmrt.GoBytes(decKF.Get("data")), plaintext) || !decKF.Get("isFile").Bool() {
		t.Fatalf("decrypt keyfile: %v", err)
	}

	// 4. Raw + IV detached mode (auto nonce + AAD) with AES-192-GCM.
	key192 := bytes.Repeat([]byte{0x19}, 24)
	encDet, err := wasmrt.Invoke(handlers, "encrypt",
		plaintext, "aes-192-gcm", "raw", "", "", key192, empty, aad, 0, "raw", empty,
	)
	if err != nil {
		t.Fatalf("encrypt raw+iv: %v", err)
	}
	ct := wasmrt.GoBytes(encDet.Get("data"))
	nonce := wasmrt.GoBytes(encDet.Get("nonce"))
	if len(nonce) != 12 {
		t.Fatalf("nonce len = %d, want 12", len(nonce))
	}
	decDet, err := wasmrt.Invoke(handlers, "decrypt",
		ct, "aes-192-gcm", "raw", "", key192, empty, aad, 1, nonce,
	)
	if err != nil || !bytes.Equal(wasmrt.GoBytes(decDet.Get("data")), plaintext) {
		t.Fatalf("decrypt raw+iv: %v", err)
	}

	// Raw + IV with password mode must be refused.
	if _, err := wasmrt.Invoke(handlers, "encrypt",
		plaintext, "aes-256-gcm", "password", "argon2id", "pw", empty, empty, empty, 0, "raw", empty,
	); err == nil {
		t.Error("raw+iv accepted password mode")
	}

	// 5. scrypt + AES-128-GCM + Hex.
	encScrypt, err := wasmrt.Invoke(handlers, "encrypt",
		plaintext, "aes-128-gcm", "password", "scrypt", "pw-scrypt", empty, empty, empty, 0, "hex", empty,
	)
	if err != nil {
		t.Fatalf("encrypt scrypt: %v", err)
	}
	decScrypt, err := wasmrt.Invoke(handlers, "decrypt",
		[]byte(encScrypt.Get("text").String()), "", "password", "pw-scrypt", empty, empty, empty, 0, empty,
	)
	if err != nil || !bytes.Equal(wasmrt.GoBytes(decScrypt.Get("data")), plaintext) || decScrypt.Get("kdf").String() != "scrypt" {
		t.Fatalf("decrypt scrypt: %v", err)
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	// Argon2id round trip.
	res, err := wasmrt.Invoke(handlers, "hashPassword", "my-strong-passphrase", "argon2id", 4096, 2, 1, 32, 0)
	if err != nil {
		t.Fatalf("hashPassword argon2id: %v", err)
	}
	argonHash := res.Get("hash").String()
	if !strings.HasPrefix(argonHash, "$argon2id$v=19$m=4096,t=2,p=1$") {
		t.Fatalf("unexpected argon2id hash: %q", argonHash)
	}
	okRes, err := wasmrt.Invoke(handlers, "verifyPassword", "my-strong-passphrase", argonHash)
	if err != nil || !okRes.Get("match").Bool() {
		t.Fatalf("verifyPassword argon2id match: err=%v", err)
	}
	badRes, err := wasmrt.Invoke(handlers, "verifyPassword", "wrong-password", argonHash)
	if err != nil || badRes.Get("match").Bool() {
		t.Fatalf("verifyPassword argon2id mismatch: err=%v", err)
	}

	// Bcrypt round trip.
	bcRes, err := wasmrt.Invoke(handlers, "hashPassword", "bcrypt-secret", "bcrypt-2b", 0, 0, 0, 0, 6)
	if err != nil {
		t.Fatalf("hashPassword bcrypt: %v", err)
	}
	bcHash := bcRes.Get("hash").String()
	if !strings.HasPrefix(bcHash, "$2b$06$") {
		t.Fatalf("unexpected bcrypt hash: %q", bcHash)
	}
	bcOk, err := wasmrt.Invoke(handlers, "verifyPassword", "bcrypt-secret", bcHash)
	if err != nil || !bcOk.Get("match").Bool() {
		t.Fatalf("verifyPassword bcrypt match: err=%v", err)
	}
	bcBad, err := wasmrt.Invoke(handlers, "verifyPassword", "nope", bcHash)
	if err != nil || bcBad.Get("match").Bool() {
		t.Fatalf("verifyPassword bcrypt mismatch: err=%v", err)
	}

	// Error cases.
	if _, err := wasmrt.Invoke(handlers, "hashPassword", "", "argon2id", 4096, 2, 1, 32, 0); err == nil {
		t.Error("hashPassword accepted empty password")
	}
	if _, err := wasmrt.Invoke(handlers, "verifyPassword", "pw", "$invalid$hash"); err == nil {
		t.Error("verifyPassword accepted malformed hash")
	}
}
