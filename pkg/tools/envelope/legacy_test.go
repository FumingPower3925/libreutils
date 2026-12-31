package envelope

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type legacyFixture struct {
	File            string `json:"file"`
	Algorithm       string `json:"algorithm"`
	Password        string `json:"password"`
	PlaintextBase64 string `json:"plaintextBase64"`
	Filename        string `json:"filename"`
	MIMEType        string `json:"mimeType"`
}

func loadLegacyFixtures(t *testing.T) []legacyFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/legacy_v1/fixtures.json")
	if err != nil {
		t.Fatalf("read legacy fixtures: %v", err)
	}
	var fixtures []legacyFixture
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatalf("parse legacy fixtures: %v", err)
	}
	return fixtures
}

// The fixtures were produced by Web Crypto with the exact payload layout of
// the first LibreUtils release, covering every AES key size it offered.
func TestDecryptLegacyV1Fixtures(t *testing.T) {
	fixtures := loadLegacyFixtures(t)
	seen := map[string]bool{}
	for _, f := range fixtures {
		t.Run(f.File, func(t *testing.T) {
			payload, err := os.ReadFile(filepath.Join("testdata", "legacy_v1", f.File))
			if err != nil {
				t.Fatalf("read payload: %v", err)
			}
			want, err := base64.StdEncoding.DecodeString(f.PlaintextBase64)
			if err != nil {
				t.Fatalf("decode expected plaintext: %v", err)
			}
			if !IsLegacyV1(payload) {
				t.Fatal("IsLegacyV1 = false for a legacy fixture")
			}

			res, err := DecryptLegacyV1(string(payload), f.Password)
			if err != nil {
				t.Fatalf("DecryptLegacyV1: %v", err)
			}
			if !bytes.Equal(res.Plaintext, want) {
				t.Fatalf("plaintext mismatch: got %q, want %q", res.Plaintext, want)
			}
			if res.Algorithm != f.Algorithm || res.Filename != f.Filename || res.MIMEType != f.MIMEType {
				t.Fatalf("metadata = (%q, %q, %q), want (%q, %q, %q)",
					res.Algorithm, res.Filename, res.MIMEType, f.Algorithm, f.Filename, f.MIMEType)
			}
			if res.Iterations < 100_000 {
				t.Fatalf("Iterations = %d, want the stored count", res.Iterations)
			}

			// Payloads survive the line wrapping and padding whitespace that
			// e-mail clients and editors add.
			wrapped := "  " + string(payload[:40]) + "\r\n" + string(payload[40:]) + "\n"
			if res2, err := DecryptLegacyV1(wrapped, f.Password); err != nil || !bytes.Equal(res2.Plaintext, want) {
				t.Fatalf("wrapped payload: err = %v", err)
			}

			if _, err := DecryptLegacyV1(string(payload), f.Password+"x"); !errors.Is(err, ErrAuthFailed) {
				t.Fatalf("wrong password err = %v, want ErrAuthFailed", err)
			}
		})
		seen[f.Algorithm] = true
	}
	for _, alg := range []string{"AES-128-GCM", "AES-192-GCM", "AES-256-GCM"} {
		if !seen[alg] {
			t.Errorf("no legacy fixture covers %s", alg)
		}
	}
}

func legacyJSON(t *testing.T, fields map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// decodeFixture returns the JSON fields of the AES-256 text fixture so tests
// can alter one field at a time.
func decodeFixture(t *testing.T) map[string]any {
	t.Helper()
	payload, err := os.ReadFile("testdata/legacy_v1/aes256-text.txt")
	if err != nil {
		t.Fatalf("read payload: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(payload))
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("parse payload: %v", err)
	}
	return fields
}

func TestDecryptLegacyV1RejectsBadInput(t *testing.T) {
	const password = "correct horse battery staple"
	b64 := func(n int) string { return base64.StdEncoding.EncodeToString(make([]byte, n)) }

	mutate := func(key string, value any) string {
		fields := decodeFixture(t)
		if value == nil {
			delete(fields, key)
		} else {
			fields[key] = value
		}
		return legacyJSON(t, fields)
	}

	cases := []struct {
		name    string
		payload string
		want    error
	}{
		{"not base64", "!!! not base64 !!!", ErrInvalidEnvelope},
		{"empty", "", ErrInvalidEnvelope},
		{"base64 of non-JSON", base64.StdEncoding.EncodeToString([]byte("plain text")), ErrInvalidEnvelope},
		{"JSON array", base64.StdEncoding.EncodeToString([]byte(`[1,2,3]`)), ErrInvalidEnvelope},
		{"missing version", mutate("v", nil), ErrUnsupportedHeader},
		{"version 2", mutate("v", 2), ErrUnsupportedHeader},
		{"unknown cipher", mutate("alg", "AES-256-CBC"), ErrLegacyUnsupportedCipher},
		{"missing cipher", mutate("alg", nil), ErrLegacyUnsupportedCipher},
		{"chacha20", mutate("alg", "ChaCha20-Poly1305"), ErrLegacyUnsupportedCipher},
		{"missing iterations", mutate("iter", nil), ErrInvalidEnvelope},
		{"zero iterations", mutate("iter", 0), ErrInvalidEnvelope},
		{"negative iterations", mutate("iter", -5), ErrInvalidEnvelope},
		{"iterations above cap", mutate("iter", LegacyMaxIterations+1), ErrInvalidEnvelope},
		{"salt too short", mutate("salt", b64(7)), ErrInvalidEnvelope},
		{"salt too long", mutate("salt", b64(65)), ErrInvalidEnvelope},
		{"salt not base64", mutate("salt", "@@@@"), ErrInvalidEnvelope},
		{"empty iv", mutate("iv", ""), ErrInvalidEnvelope},
		{"iv too long", mutate("iv", b64(65)), ErrInvalidEnvelope},
		{"ciphertext shorter than tag", mutate("data", b64(15)), ErrInvalidEnvelope},
		{"ciphertext not base64", mutate("data", "%%%"), ErrInvalidEnvelope},
		{"wrong key size for data", mutate("alg", "AES-128-GCM"), ErrAuthFailed},
		{"altered salt", mutate("salt", b64(16)), ErrAuthFailed},
		{"altered iv", mutate("iv", b64(12)), ErrAuthFailed},
		{"altered iteration count", mutate("iter", 100_001), ErrAuthFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := DecryptLegacyV1(tc.payload, password)
			if !errors.Is(err, tc.want) || res != nil {
				t.Fatalf("DecryptLegacyV1 = (%v, %v), want error %v", res, err, tc.want)
			}
		})
	}

	if _, err := DecryptLegacyV1(mutate("v", 1), ""); !errors.Is(err, ErrEmptyPassword) {
		t.Fatalf("empty password err = %v, want ErrEmptyPassword", err)
	}
	// The ChaCha20 refusal must explain itself rather than report a bad password.
	_, err := DecryptLegacyV1(mutate("alg", "ChaCha20-Poly1305"), password)
	if err == nil || !strings.Contains(err.Error(), "ChaCha20-Poly1305") {
		t.Fatalf("ChaCha20 error = %v, want a message naming the cipher", err)
	}
}

func TestIsLegacyV1(t *testing.T) {
	lue1, err := EncryptWithIterations([]byte("x"), "pw", MinIterations)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	notLegacy := [][]byte{
		nil,
		[]byte("hello world"),
		lue1,
		[]byte(base64.StdEncoding.EncodeToString(lue1)),
		[]byte(base64.StdEncoding.EncodeToString([]byte("[1,2]"))),
	}
	for _, in := range notLegacy {
		if IsLegacyV1(in) {
			t.Errorf("IsLegacyV1(%q) = true, want false", in)
		}
	}
	pretty := base64.StdEncoding.EncodeToString([]byte("{\n  \"v\": 1\n}"))
	for _, in := range []string{legacyJSON(t, map[string]any{"v": 1}), "\n " + pretty, pretty[:10] + "\r\n" + pretty[10:]} {
		if !IsLegacyV1([]byte(in)) {
			t.Errorf("IsLegacyV1(%q) = false, want true", in)
		}
	}
}

func TestLegacyHintsAreSanitized(t *testing.T) {
	names := map[string]string{
		"report.pdf":                  "report.pdf",
		"../../etc/passwd":            "passwd",
		`C:\Users\me\secret.txt`:      "secret.txt",
		"invoice\u202efdp.exe":        "invoicefdp.exe",
		"line\r\nbreak.txt":           "linebreak.txt",
		"  spaced name.txt  ":         "spaced name.txt",
		"..":                          "",
		"dir/":                        "",
		"nul\x00byte.bin":             "nulbyte.bin",
		"bad\xff\xfeutf8.txt":         "badutf8.txt",
		strings.Repeat("a", 300):      strings.Repeat("a", 255),
		"emoji 🌍 ok.txt":              "emoji 🌍 ok.txt",
		"\u2066hidden\u2069.txt":      "hidden.txt",
		"zero\u200ewidth\u200f.txt":   "zerowidth.txt",
		"c1\u0085control.txt":         "c1control.txt",
		"arabic\u061cmark.txt":        "arabicmark.txt",
		"replacement\ufffdchar.txt":   "replacementchar.txt",
		"trailing/slash/then/name.md": "name.md",
	}
	for in, want := range names {
		if got := safeLegacyFilename(in); got != want {
			t.Errorf("safeLegacyFilename(%q) = %q, want %q", in, got, want)
		}
	}

	mimes := map[string]string{
		"image/jpeg":                      "image/jpeg",
		"application/vnd.ms-excel":        "application/vnd.ms-excel",
		"image/svg+xml":                   "image/svg+xml",
		" text/plain ":                    "text/plain",
		"text/html; charset=utf-8":        "",
		"text/html\r\nX-Injected: 1":      "",
		"noslash":                         "",
		"/leading":                        "",
		"trailing/":                       "",
		"two/slashes/here":                "",
		"":                                "",
		"a/" + strings.Repeat("b", 200):   "",
		"application/x-shockwave-flash\"": "",
	}
	for in, want := range mimes {
		if got := safeLegacyMIMEType(in); got != want {
			t.Errorf("safeLegacyMIMEType(%q) = %q, want %q", in, got, want)
		}
	}
}
