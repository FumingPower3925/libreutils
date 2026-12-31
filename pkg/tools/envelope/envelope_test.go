package envelope

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestDefaultsMatchPolicy(t *testing.T) {
	if DefaultIterations != 600_000 {
		t.Fatalf("DefaultIterations = %d, want the OWASP PBKDF2-HMAC-SHA256 figure 600000", DefaultIterations)
	}
	if MinIterations != 10_000 || MaxIterations != 5_000_000 {
		t.Fatalf("iteration bounds = [%d, %d], want [10000, 5000000]", MinIterations, MaxIterations)
	}
	if HeaderSize != 38 || Overhead != 54 {
		t.Fatalf("HeaderSize/Overhead = %d/%d, want 38/54", HeaderSize, Overhead)
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	plain := []byte("Zero-knowledge client-side encryption payload with UTF-8:こんにちは")
	pass := "correct horse battery staple"

	env1, err := EncryptWithIterations(plain, pass, MinIterations)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	env2, err := EncryptWithIterations(plain, pass, MinIterations)
	if err != nil {
		t.Fatalf("Encrypt #2: %v", err)
	}
	if bytes.Equal(env1, env2) {
		t.Fatal("encrypting identical plaintext produced identical envelopes (nonce/salt reuse)")
	}
	if len(env1) != len(plain)+Overhead {
		t.Fatalf("envelope length = %d, want plaintext + %d", len(env1), Overhead)
	}
	if !IsEnvelope(env1) || IsEnvelope([]byte("LUE")) || IsEnvelope([]byte("PK\x03\x04")) {
		t.Fatal("IsEnvelope misclassified its input")
	}

	got, err := Decrypt(env1, pass)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("Decrypt mismatch: got %q, want %q", got, plain)
	}

	// An empty plaintext is a valid message.
	empty, err := EncryptWithIterations(nil, pass, MinIterations)
	if err != nil {
		t.Fatalf("Encrypt(empty): %v", err)
	}
	if out, err := Decrypt(empty, pass); err != nil || len(out) != 0 {
		t.Fatalf("Decrypt(empty) = (%q, %v)", out, err)
	}
}

func TestEncryptWritesDefaultIterations(t *testing.T) {
	if testing.Short() {
		t.Skip("derives a key at the full default work factor")
	}
	env, err := Encrypt([]byte("default work factor"), "pw")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if got := binary.BigEndian.Uint32(env[6:10]); got != DefaultIterations {
		t.Fatalf("header iterations = %d, want %d", got, DefaultIterations)
	}
	if plain, err := Decrypt(env, "pw"); err != nil || string(plain) != "default work factor" {
		t.Fatalf("Decrypt = (%q, %v)", plain, err)
	}
}

// Envelopes written by the browser's Web Crypto path, including ones from
// before the default work factor was raised, must keep decrypting.
func TestDecryptWebCryptoEnvelopes(t *testing.T) {
	if testing.Short() {
		t.Skip("derives keys at production work factors")
	}
	raw, err := os.ReadFile("testdata/lue1_webcrypto.json")
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	var fixtures []struct {
		Name           string `json:"name"`
		Iterations     uint32 `json:"iterations"`
		Password       string `json:"password"`
		Plaintext      string `json:"plaintext"`
		EnvelopeBase64 string `json:"envelopeBase64"`
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatalf("parse fixtures: %v", err)
	}
	if len(fixtures) < 2 {
		t.Fatalf("expected at least 2 Web Crypto fixtures, got %d", len(fixtures))
	}
	sawOldDefault := false
	for _, f := range fixtures {
		t.Run(f.Name, func(t *testing.T) {
			env, err := base64.StdEncoding.DecodeString(f.EnvelopeBase64)
			if err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			if got := binary.BigEndian.Uint32(env[6:10]); got != f.Iterations {
				t.Fatalf("fixture header iterations = %d, want %d", got, f.Iterations)
			}
			plain, err := Decrypt(env, f.Password)
			if err != nil || string(plain) != f.Plaintext {
				t.Fatalf("Decrypt = (%q, %v), want %q", plain, err, f.Plaintext)
			}
			text, err := DecryptText("\n  "+f.EnvelopeBase64+"\r\n", f.Password)
			if err != nil || text != f.Plaintext {
				t.Fatalf("DecryptText with surrounding whitespace = (%q, %v)", text, err)
			}
		})
		sawOldDefault = sawOldDefault || f.Iterations == 310_000
	}
	if !sawOldDefault {
		t.Fatal("fixtures must include an envelope written at the previous 310000-iteration default")
	}
}

func TestWrongPasswordAndTamperDetection(t *testing.T) {
	plain := []byte("classified notes")
	env, err := EncryptWithIterations(plain, "right-password", MinIterations)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	if _, err := Decrypt(env, "wrong-password"); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("wrong password err = %v, want ErrAuthFailed", err)
	}

	// Every header and ciphertext byte is authenticated.
	for _, idx := range []int{10, 25, 26, 30, 37, 38, len(env) - 1} {
		tampered := bytes.Clone(env)
		tampered[idx] ^= 0x01
		if _, err := Decrypt(tampered, "right-password"); !errors.Is(err, ErrAuthFailed) {
			t.Fatalf("tampered byte %d err = %v, want ErrAuthFailed", idx, err)
		}
	}

	// A lowered iteration count is authenticated too: it cannot be silently downgraded.
	downgraded := bytes.Clone(env)
	binary.BigEndian.PutUint32(downgraded[6:10], MinIterations+1)
	if _, err := Decrypt(downgraded, "right-password"); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("altered iteration count err = %v, want ErrAuthFailed", err)
	}

	tamperedMagic := bytes.Clone(env)
	tamperedMagic[0] = 'X'
	if _, err := Decrypt(tamperedMagic, "right-password"); !errors.Is(err, ErrInvalidEnvelope) {
		t.Fatalf("tampered magic err = %v, want ErrInvalidEnvelope", err)
	}

	for _, idx := range []int{4, 5} {
		bad := bytes.Clone(env)
		bad[idx] = 2
		if _, err := Decrypt(bad, "right-password"); !errors.Is(err, ErrUnsupportedHeader) {
			t.Fatalf("unknown version/KDF byte %d err = %v, want ErrUnsupportedHeader", idx, err)
		}
	}

	if _, err := Encrypt(plain, ""); !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("empty password err = %v, want ErrEmptyPassword", err)
	}
	if _, err := Decrypt(env, ""); !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("empty password on decrypt err = %v, want ErrEmptyPassword", err)
	}
	if _, err := Decrypt([]byte("LUE1short"), "pw"); !errors.Is(err, ErrInvalidEnvelope) {
		t.Fatalf("short envelope err = %v, want ErrInvalidEnvelope", err)
	}
	if _, err := Decrypt(env[:Overhead-1], "pw"); !errors.Is(err, ErrInvalidEnvelope) {
		t.Fatalf("truncated envelope err = %v, want ErrInvalidEnvelope", err)
	}
}

// A crafted header must not be able to request a trivial or an unbounded
// amount of key stretching.
func TestIterationBoundsEnforced(t *testing.T) {
	env, err := EncryptWithIterations([]byte("x"), "pw", MinIterations)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	for _, iter := range []uint32{0, 1, MinIterations - 1, MaxIterations + 1, 0xFFFFFFFF} {
		crafted := bytes.Clone(env)
		binary.BigEndian.PutUint32(crafted[6:10], iter)
		if _, err := Decrypt(crafted, "pw"); !errors.Is(err, ErrInvalidEnvelope) {
			t.Errorf("Decrypt with %d iterations err = %v, want ErrInvalidEnvelope", iter, err)
		}
		if _, err := EncryptWithIterations([]byte("x"), "pw", iter); err == nil {
			t.Errorf("EncryptWithIterations(%d) succeeded, want range error", iter)
		}
	}
}

func TestEncryptDecryptText(t *testing.T) {
	env, err := EncryptWithIterations([]byte("secret message"), "my-pass", MinIterations)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	b64 := base64.StdEncoding.EncodeToString(env)

	for _, in := range []string{b64, "  " + b64 + "  ", b64 + "\n", "\r\n\t" + b64 + "\r\n"} {
		plain, err := DecryptText(in, "my-pass")
		if err != nil || plain != "secret message" {
			t.Fatalf("DecryptText(%q) = (%q, %v), want %q", in, plain, err, "secret message")
		}
	}
	if _, err := DecryptText("not base64 at all!", "my-pass"); !errors.Is(err, ErrInvalidEnvelope) {
		t.Fatalf("DecryptText(garbage) err = %v, want ErrInvalidEnvelope", err)
	}
}

func TestEncryptText(t *testing.T) {
	if testing.Short() {
		t.Skip("derives a key at the full default work factor")
	}
	b64, err := EncryptText("round trip", "my-pass")
	if err != nil {
		t.Fatalf("EncryptText: %v", err)
	}
	if plain, err := DecryptText(b64, "my-pass"); err != nil || plain != "round trip" {
		t.Fatalf("DecryptText = (%q, %v)", plain, err)
	}
}

func FuzzDecrypt(f *testing.F) {
	valid, err := EncryptWithIterations([]byte("fuzz seed plaintext"), "fuzz-password", MinIterations)
	if err != nil {
		f.Fatalf("seed envelope: %v", err)
	}
	f.Add(valid, "fuzz-password")
	f.Add(valid, "other")
	f.Add(valid[:HeaderSize], "fuzz-password")
	f.Add([]byte("LUE1"), "pw")
	f.Add([]byte{}, "")
	legacy, err := os.ReadFile("testdata/legacy_v1/aes192-unicode.txt")
	if err != nil {
		f.Fatalf("read legacy seed: %v", err)
	}
	f.Add(legacy, "pässwörd-192 ✓")
	f.Add([]byte(base64.StdEncoding.EncodeToString([]byte(`{"v":1,"alg":"AES-256-GCM","salt":"AAAAAAAAAAA=","iv":"AAAAAAAAAAAAAAAA","data":"AAAAAAAAAAAAAAAAAAAAAAAA","iter":1}`))), "pw")
	f.Add([]byte(base64.StdEncoding.EncodeToString([]byte(`{"v":1,"alg":"ChaCha20-Poly1305","iter":99999999}`))), "pw")

	f.Fuzz(func(t *testing.T, data []byte, password string) {
		// Keep the key-stretching cost of a single input bounded so the fuzzer
		// explores parsing instead of timing out inside PBKDF2.
		if len(data) >= 10 && IsEnvelope(data) && binary.BigEndian.Uint32(data[6:10]) > 4*MinIterations {
			data = bytes.Clone(data) // fuzz inputs must not be modified in place
			binary.BigEndian.PutUint32(data[6:10], MinIterations)
		}

		plain, err := Decrypt(data, password)
		if err == nil {
			// Authentication succeeded, so the envelope must be well formed
			// and exactly Overhead bytes larger than its plaintext.
			if len(data) != len(plain)+Overhead {
				t.Fatalf("decrypted %d bytes from a %d-byte envelope", len(plain), len(data))
			}
		} else if plain != nil {
			t.Fatalf("Decrypt returned plaintext together with error %v", err)
		}

		if !legacyFuzzCostOK(data) {
			return
		}
		res, err := DecryptLegacyV1(string(data), password)
		if (err == nil) != (res != nil) {
			t.Fatalf("DecryptLegacyV1 returned (%v, %v)", res, err)
		}
	})
}

// legacyFuzzCostOK reports whether a legacy payload asks for few enough
// PBKDF2 iterations to be worth running inside the fuzzer.
func legacyFuzzCostOK(data []byte) bool {
	raw, err := decodeLegacyBase64(string(data))
	if err != nil {
		return true // rejected before any key derivation
	}
	var p struct {
		Iter *int `json:"iter"`
	}
	if json.Unmarshal(raw, &p) != nil || p.Iter == nil {
		return true
	}
	return *p.Iter <= 20_000
}
