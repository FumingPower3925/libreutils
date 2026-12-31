package encryptiondecryption

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPage(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`type="password"`, `autocomplete="new-password"`, `accept="` + legacyExtensions + `"`,
		"600,000 rounds", `id="enc-status"`, `id="enc-cipher"`, `id="enc-key-mode"`, `id="enc-kdf"`,
		`id="enc-output-format"`, `id="enc-raw-key-generate"`, `id="enc-raw-key-download"`,
		`id="enc-keyfile-drop"`, `id="enc-aad"`, "XChaCha20-Poly1305", "Argon2id", "ASCII Armor",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if thousands(1) != "1" || thousands(1000) != "1,000" || thousands(5_000_000) != "5,000,000" || thousands(123456) != "123,456" {
		t.Error("thousands groups digits wrongly")
	}
}

type sealCase struct {
	Plaintext  []byte   `json:"plaintext"`
	Password   string   `json:"password"`
	Iterations *float64 `json:"iterations"`
}

type openCase struct {
	name     string
	Envelope []byte `json:"envelope"`
	Password string `json:"password"`
}

type outcome struct {
	Value *[]byte `json:"value"`
	Error *string `json:"error"`
}

// The script and the engine must write the same format and refuse the same
// inputs: what one seals the other opens, in both directions.
func TestScriptMatchesEngine(t *testing.T) {
	iterations := func(n float64) *float64 { return &n }
	low := float64(envelope.MinIterations)

	seals := []sealCase{
		{Plaintext: []byte{}, Password: "pw", Iterations: &low},
		{Plaintext: []byte("x"), Password: "pw", Iterations: &low},
		{Plaintext: []byte("attack at dawn"), Password: "correct horse battery staple", Iterations: &low},
		{Plaintext: []byte("same input"), Password: "pw", Iterations: &low},
		{Plaintext: []byte("same input"), Password: "pw", Iterations: &low},
		{Plaintext: bytes.Repeat([]byte{0x00, 0xff, 0x80}, 30_000), Password: "pässwörd ✓ 🔐", Iterations: &low},
		{Plaintext: []byte("default work factor"), Password: strings.Repeat("long ", 200)},
		{Plaintext: []byte("highest count"), Password: "pw", Iterations: iterations(float64(envelope.MinIterations) + 1)},
		// Refused:
		{Plaintext: []byte("x"), Password: "", Iterations: &low},
		{Plaintext: []byte("x"), Password: "pw", Iterations: iterations(low - 1)},
		{Plaintext: []byte("x"), Password: "pw", Iterations: iterations(float64(envelope.MaxIterations) + 1)},
		{Plaintext: []byte("x"), Password: "pw", Iterations: iterations(20000.5)},
		{Plaintext: []byte("x"), Password: "pw", Iterations: iterations(0)},
	}
	const firstRefusedSeal = 8

	mustSeal := func(plaintext []byte, password string, n uint32) []byte {
		sealed, err := envelope.EncryptWithIterations(plaintext, password, n)
		if err != nil {
			t.Fatal(err)
		}
		return sealed
	}
	base := mustSeal([]byte("the quick brown fox"), "pw", envelope.MinIterations)
	altered := func(change func(b []byte)) []byte {
		b := bytes.Clone(base)
		change(b)
		return b
	}
	withIterations := func(n uint32) []byte {
		return altered(func(b []byte) { binary.BigEndian.PutUint32(b[6:10], n) })
	}

	opens := []openCase{
		{name: "round trip", Envelope: base, Password: "pw"},
		{name: "empty plaintext", Envelope: mustSeal(nil, "pw", envelope.MinIterations), Password: "pw"},
		{name: "one byte", Envelope: mustSeal([]byte{0}, "pw", envelope.MinIterations), Password: "pw"},
		{name: "binary", Envelope: mustSeal(bytes.Repeat([]byte{0xde, 0xad, 0xbe, 0xef}, 20_000), "pässwörd ✓ 🔐", envelope.MinIterations), Password: "pässwörd ✓ 🔐"},
		{name: "default work factor", Envelope: mustSeal([]byte("default"), "pw", envelope.DefaultIterations), Password: "pw"},
		{name: "wrong password", Envelope: base, Password: "PW"},
		{name: "empty password", Envelope: base, Password: ""},
		{name: "password with a trailing space", Envelope: base, Password: "pw "},
		{name: "too short", Envelope: base[:envelope.Overhead-1], Password: "pw"},
		{name: "header only", Envelope: base[:envelope.HeaderSize], Password: "pw"},
		{name: "empty", Envelope: []byte{}, Password: "pw"},
		{name: "wrong magic", Envelope: altered(func(b []byte) { b[3] = '2' }), Password: "pw"},
		{name: "future version", Envelope: altered(func(b []byte) { b[4] = 2 }), Password: "pw"},
		{name: "unknown key derivation", Envelope: altered(func(b []byte) { b[5] = 2 }), Password: "pw"},
		{name: "count below the floor", Envelope: withIterations(envelope.MinIterations - 1), Password: "pw"},
		{name: "count of zero", Envelope: withIterations(0), Password: "pw"},
		{name: "count above the ceiling", Envelope: withIterations(envelope.MaxIterations + 1), Password: "pw"},
		{name: "count at the top of the range", Envelope: withIterations(1<<32 - 1), Password: "pw"},
		{name: "count changed within range", Envelope: withIterations(envelope.MinIterations + 1), Password: "pw"},
		{name: "salt changed", Envelope: altered(func(b []byte) { b[10] ^= 1 }), Password: "pw"},
		{name: "nonce changed", Envelope: altered(func(b []byte) { b[26] ^= 1 }), Password: "pw"},
		{name: "ciphertext changed", Envelope: altered(func(b []byte) { b[envelope.HeaderSize] ^= 1 }), Password: "pw"},
		{name: "tag changed", Envelope: altered(func(b []byte) { b[len(b)-1] ^= 1 }), Password: "pw"},
		{name: "truncated by one byte", Envelope: base[:len(base)-1], Password: "pw"},
		{name: "one byte appended", Envelope: append(bytes.Clone(base), 0), Password: "pw"},
	}

	// Envelopes written by a browser, kept as fixtures by the engine.
	fixtureData, err := os.ReadFile("../../../pkg/tools/envelope/testdata/lue1_webcrypto.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Name           string `json:"name"`
		Password       string `json:"password"`
		EnvelopeBase64 string `json:"envelopeBase64"`
	}
	if err := json.Unmarshal(fixtureData, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range fixtures {
		raw, err := base64.StdEncoding.DecodeString(fixture.EnvelopeBase64)
		if err != nil {
			t.Fatal(err)
		}
		opens = append(opens, openCase{name: "fixture " + fixture.Name, Envelope: raw, Password: fixture.Password})
	}

	sniffs := map[string]string{
		base64.StdEncoding.EncodeToString(base):                        "envelope",
		"\ufeff \r\n\t" + base64.StdEncoding.EncodeToString(base):      "envelope",
		base64.StdEncoding.EncodeToString([]byte(`{"v":1,"alg":"x"}`)): "legacy",
		"\n" + base64.StdEncoding.EncodeToString([]byte(`{ "v": 1 }`)): "legacy",
		base64.StdEncoding.EncodeToString([]byte("{\n\t\"v\": 1\n}")):  "legacy",
		"e":               "unknown",
		"just some notes": "unknown",
		"":                "unknown",
		"   ":             "unknown",
		string(base):      "unknown",
		base64.StdEncoding.EncodeToString([]byte("LUE2 something else")): "unknown",
	}
	var sniffInputs [][]byte
	var sniffWant []string
	for input, want := range sniffs {
		sniffInputs = append(sniffInputs, []byte(input))
		sniffWant = append(sniffWant, want)
	}

	var response struct {
		Constants struct {
			Magic         string `json:"magic"`
			Version       byte   `json:"version"`
			KDF           byte   `json:"kdf"`
			Iterations    uint32 `json:"iterations"`
			MinIterations uint32 `json:"minIterations"`
			MaxIterations uint32 `json:"maxIterations"`
			HeaderSize    int    `json:"headerSize"`
			Overhead      int    `json:"overhead"`
			MaxFileBytes  int    `json:"maxFileBytes"`
		} `json:"constants"`
		Sealed  []outcome `json:"sealed"`
		Opened  []outcome `json:"opened"`
		Sniffed []string  `json:"sniffed"`
		Base64  []bool    `json:"base64"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"seal": seals, "open": opens, "sniff": sniffInputs,
		"base64": []string{"", "AA==", "AAA=", "AAAA", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xff, 0x00, 0x7f}, 40_000))},
	}, &response)

	c := response.Constants
	if c.Magic != envelope.Magic || c.Version != envelope.Version || c.KDF != envelope.KDFPBKDF2SHA256 ||
		c.Iterations != envelope.DefaultIterations || c.MinIterations != envelope.MinIterations || c.MaxIterations != envelope.MaxIterations ||
		c.HeaderSize != envelope.HeaderSize || c.Overhead != envelope.Overhead {
		t.Errorf("the script's constants %+v differ from the engine's", c)
	}
	if c.MaxFileBytes != maxFileMiB<<20 {
		t.Errorf("the script accepts files up to %d bytes, the page says %d MiB", c.MaxFileBytes, maxFileMiB)
	}

	// What the script seals, the engine opens.
	if len(response.Sealed) != len(seals) {
		t.Fatalf("got %d sealed results for %d cases", len(response.Sealed), len(seals))
	}
	for i, tc := range seals {
		got := response.Sealed[i]
		if i >= firstRefusedSeal {
			if got.Error == nil {
				t.Errorf("seal %d: the script accepted an empty password or a count out of range", i)
			}
			continue
		}
		if got.Value == nil {
			t.Errorf("seal %d: %s", i, *got.Error)
			continue
		}
		sealed := *got.Value
		plaintext, err := envelope.Decrypt(sealed, tc.Password)
		if err != nil || !bytes.Equal(plaintext, tc.Plaintext) {
			t.Errorf("seal %d: the engine cannot open what the script sealed: %v", i, err)
			continue
		}
		wantIterations := envelope.DefaultIterations
		if tc.Iterations != nil {
			wantIterations = uint32(*tc.Iterations)
		}
		if got := binary.BigEndian.Uint32(sealed[6:10]); got != wantIterations {
			t.Errorf("seal %d: header says %d rounds, want %d", i, got, wantIterations)
		}
		if len(sealed) != len(tc.Plaintext)+envelope.Overhead {
			t.Errorf("seal %d: %d bytes for %d bytes of plaintext", i, len(sealed), len(tc.Plaintext))
		}
	}
	// The same input sealed twice must not give the same salt or nonce.
	if a, b := response.Sealed[3].Value, response.Sealed[4].Value; a == nil || b == nil ||
		bytes.Equal((*a)[10:26], (*b)[10:26]) || bytes.Equal((*a)[26:38], (*b)[26:38]) {
		t.Error("two envelopes of the same input share a salt or a nonce")
	}

	// What the engine opens, the script opens; what it refuses, the script
	// refuses for the same reason.
	if len(response.Opened) != len(opens) {
		t.Fatalf("got %d opened results for %d cases", len(response.Opened), len(opens))
	}
	for i, tc := range opens {
		got := response.Opened[i]
		want, wantErr := envelope.Decrypt(tc.Envelope, tc.Password)
		switch {
		case wantErr == nil && got.Value == nil:
			t.Errorf("%s: the engine opens it, the script says %q", tc.name, *got.Error)
		case wantErr == nil && !bytes.Equal(*got.Value, want):
			t.Errorf("%s: the script returned other bytes than the engine", tc.name)
		case wantErr != nil && got.Error == nil:
			t.Errorf("%s: the engine refuses it (%v), the script opens it", tc.name, wantErr)
		case wantErr != nil:
			// The engine's message may add detail after the script's.
			reason, _, _ := strings.Cut(wantErr.Error(), ": iteration count")
			if !strings.HasPrefix(*got.Error, reason) {
				t.Errorf("%s: the script says %q, the engine %q", tc.name, *got.Error, wantErr)
			}
		}
	}

	for i, want := range sniffWant {
		if response.Sniffed[i] != want {
			t.Errorf("sniffText(%q) = %s, want %s", sniffInputs[i], response.Sniffed[i], want)
		}
	}
	for i, ok := range response.Base64 {
		if !ok {
			t.Errorf("Base64 case %d does not survive a round trip in the script", i)
		}
	}
}
