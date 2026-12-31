package jwttool

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tokens and keys of RFC 7515 (appendix A), RFC 7519 (section 6.1) and
// RFC 8037 (appendix A), which every implementation has to agree on.
const (
	rfc7515HS256Token  = "eyJ0eXAiOiJKV1QiLA0KICJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ.dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	rfc7515HS256Key    = "AyM1SysPpbyDfgZld3umj1qzKObwVMkoqQ-EstJQLr_T-1qS0gZH75aKtMN3Yj0iPS4hcgUuTwjAzZr1Z9CAow"
	rfc7515ES256Token  = "eyJhbGciOiJFUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ.DtEhU3ljbEg8L38VWAfUAqOyKAM6-Xx-F4GawxaepmXFCgfTjDxw5djxLa8ISlSApmWQxfKTUJqPP3-Kg6NU1Q"
	rfc7515ES256JWK    = `{"kty":"EC","crv":"P-256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU","y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0","d":"jpsQnnGQmL-YBIffH1136cspYG6-0iY7X1fCE9-E9LI"}`
	rfc7519Unsecured   = "eyJhbGciOiJub25lIn0.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ."
	rfc8037Ed25519JWK  = `{"kty":"OKP","crv":"Ed25519","d":"nWGxne_9WmC6hEr0kuwsxERJxWl7MmkZcDusAxyuf2A","x":"11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}`
	rfc8037Ed25519Sign = "eyJhbGciOiJFZERTQSJ9.RXhhbXBsZSBvZiBFZDI1NTE5IHNpZ25pbmc.hgyY0il_MGCjP0JzlnLWG1PPOt7-09PGcvMg3AIbQR6dWbhijcNR4ki4iylGjg5BhVsPt9g7sVvpAr_MuM0KAg"
)

func mustParse(t *testing.T, text string) *Token {
	t.Helper()
	token, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return token
}

func TestClean(t *testing.T) {
	const token = "aaa.bbb.ccc"
	for name, input := range map[string]string{
		"bare":                token,
		"padded":              "  \n" + token + "\t\n",
		"bearer":              "Bearer " + token,
		"bearer in capitals":  "BEARER\t" + token,
		"authorization":       "Authorization: Bearer " + token,
		"authorization only":  "authorization:" + token,
		"quoted":              `"` + token + `"`,
		"single quoted":       "'" + token + "'",
		"quoted with bearer":  `"Bearer ` + token + `"`,
		"wrapped over lines":  "aaa.\nbbb.\r\n  ccc",
		"non-breaking spaces": "\u00a0" + token + "\u00a0",
		"space within":        "aa a.bb b.cc c",
	} {
		if got := Clean(input); got != token {
			t.Errorf("%s: Clean(%q) = %q, want %q", name, input, got, token)
		}
	}
	if Clean("Bearerx.y.z") != "Bearerx.y.z" {
		t.Error("a token that starts with the letters of the prefix lost them")
	}
	if Clean("   ") != "" {
		t.Error("white space is not empty")
	}
}

func TestParseRFCToken(t *testing.T) {
	token := mustParse(t, "Bearer "+rfc7515HS256Token)
	if token.Algorithm != "HS256" || token.Critical {
		t.Errorf("algorithm %q, critical %v", token.Algorithm, token.Critical)
	}
	if want := "{\"typ\":\"JWT\",\r\n \"alg\":\"HS256\"}"; string(token.HeaderJSON) != want {
		t.Errorf("header %q, want %q", token.HeaderJSON, want)
	}
	if want := "{\"iss\":\"joe\",\r\n \"exp\":1300819380,\r\n \"http://example.com/is_root\":true}"; string(token.PayloadJSON) != want {
		t.Errorf("payload %q, want %q", token.PayloadJSON, want)
	}
	if token.SigningInput() != rfc7515HS256Token[:strings.LastIndex(rfc7515HS256Token, ".")] || len(token.SignatureBytes) != 32 {
		t.Error("the signing input or the signature is wrong")
	}
	pretty, err := Pretty(token.PayloadJSON)
	if err != nil || pretty != "{\n  \"iss\": \"joe\",\n  \"exp\": 1300819380,\n  \"http://example.com/is_root\": true\n}" {
		t.Errorf("pretty payload %q (%v)", pretty, err)
	}
}

func TestParseRefusesMalformedTokens(t *testing.T) {
	segment := func(s string) string { return Encode([]byte(s)) }
	good := segment(`{"alg":"HS256"}`) + "." + segment(`{"sub":"1"}`) + "." + segment("sig")
	for _, test := range []struct{ name, input, want string }{
		{"empty", "", "paste a token"},
		{"only white space", " \n ", "paste a token"},
		{"one part", "abc", "three parts"},
		{"two parts", "abc.def", "three parts"},
		{"four parts", "a.b.c.d", "three parts"},
		{"six parts", "a.b.c.d.e.f", "three parts"},
		{"encrypted", "a.b.c.d.e", "JWE"},
		{"empty header", "." + segment("{}") + ".eA", "may not be empty"},
		{"empty payload", segment("{}") + ".." + "x", "may not be empty"},
		{"standard base64", segment(`{"alg":"HS256"}`) + "+" + ".e30.eA", "standard Base64"},
		{"slash", "e30/.e30.eA", "standard Base64"},
		{"padding", "e30=.e30.eA", "padding"},
		{"odd characters", "e30!.e30.eA", "not Base64URL"},
		{"impossible length", "e.e30.eA", "impossible length"},
		{"header not json", segment("not json") + ".e30.eA", "header is not valid JSON"},
		{"payload not json", "e30." + segment("{oops") + ".eA", "payload is not valid JSON"},
		{"header array", segment("[1,2]") + ".e30.eA", "header is JSON, but not a JSON object"},
		{"payload string", "e30." + segment(`"text"`) + ".eA", "payload is JSON, but not a JSON object"},
		{"payload null", "e30." + segment("null") + ".eA", "payload is JSON, but not a JSON object"},
		{"header not utf-8", Encode([]byte{'{', '"', 0xff, 0xfe, '"', ':', '1', '}'}) + ".e30.eA", "not valid UTF-8"},
		{"bad signature", segment(`{"alg":"HS256"}`) + ".e30.!!!", "signature holds characters"},
	} {
		_, err := Parse(test.input)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: Parse(%q) = %v, want an error with %q", test.name, test.input, err, test.want)
		}
	}
	if _, err := Parse(good); err != nil {
		t.Errorf("the good token fails: %v", err)
	}
}

func TestParseKeepsHeadersWithoutAlg(t *testing.T) {
	for name, header := range map[string]string{"none": `{}`, "number": `{"alg":5}`, "null": `{"alg":null}`} {
		token := mustParse(t, Encode([]byte(header))+".e30.")
		if token.Algorithm != "" {
			t.Errorf("%s: algorithm %q", name, token.Algorithm)
		}
		if err := Verify(token, []byte("k")); err == nil || !strings.Contains(err.Error(), "no alg") {
			t.Errorf("%s: Verify = %v", name, err)
		}
	}
	critical := mustParse(t, Encode([]byte(`{"alg":"HS256","crit":["exp"],"exp":1}`))+".e30.eA")
	if !critical.Critical || !errors.Is(Verify(critical, []byte("k")), ErrCritical) {
		t.Error("a token with crit must not be verified")
	}
}

func TestRFC7515HS256(t *testing.T) {
	secret, err := ParseSecret(rfc7515HS256Key, true)
	if err != nil || len(secret) != 64 {
		t.Fatalf("secret: %v, %d bytes", err, len(secret))
	}
	token := mustParse(t, rfc7515HS256Token)
	if err := Verify(token, secret); err != nil {
		t.Fatalf("the RFC token does not verify: %v", err)
	}
	if err := Verify(token, []byte(rfc7515HS256Key)); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("the Base64URL text used as a UTF-8 secret: %v", err)
	}
	if err := Verify(token, []byte{}); !errors.Is(err, ErrNoKey) {
		t.Errorf("an empty secret: %v", err)
	}
	// Signing the same header and payload gives the same token.
	signed, err := Sign("HS256", token.HeaderJSON, token.PayloadJSON, secret)
	if err != nil {
		t.Fatal(err)
	}
	// Sign compacts the JSON, so the segments differ from the RFC's, but the
	// signature must be that of the compacted input.
	again := mustParse(t, signed)
	if err := Verify(again, secret); err != nil {
		t.Errorf("the token written by Sign does not verify: %v", err)
	}
	if string(again.HeaderJSON) != `{"typ":"JWT","alg":"HS256"}` {
		t.Errorf("signed header %q", again.HeaderJSON)
	}
}

func TestRFC7519UnsecuredToken(t *testing.T) {
	token := mustParse(t, rfc7519Unsecured)
	if !IsNone(token.Algorithm) || len(token.SignatureBytes) != 0 {
		t.Fatalf("algorithm %q, signature %d bytes", token.Algorithm, len(token.SignatureBytes))
	}
	if err := Verify(token, []byte("anything")); !errors.Is(err, ErrAlgNone) {
		t.Errorf("an unsecured token verified or failed for another reason: %v", err)
	}
	analysis := Analyze(token.PayloadJSON, time.Unix(1300819379, 0))
	if analysis.Status.Kind != StatusValid || analysis.Status.Text != "Valid · expires in 1s" {
		t.Errorf("status %+v", analysis.Status)
	}
}

func TestAlgNoneIsNeverAccepted(t *testing.T) {
	for _, alg := range []string{"none", "None", "NONE", "nOnE"} {
		header := Encode([]byte(`{"alg":"` + alg + `"}`))
		for _, signature := range []string{"", "AAAA", Encode(make([]byte, 32))} {
			token := mustParse(t, header+".e30."+signature)
			for _, key := range []any{[]byte("secret"), []byte{}, nil, &rsa.PublicKey{}, ed25519.PublicKey{}} {
				if err := Verify(token, key); !errors.Is(err, ErrAlgNone) {
					t.Errorf("alg %q, signature %q, key %T: %v", alg, signature, key, err)
				}
			}
		}
		if _, err := Sign(alg, []byte(`{"alg":"`+alg+`"}`), []byte(`{}`), []byte("secret")); !errors.Is(err, ErrAlgNone) {
			t.Errorf("signing with alg %q: %v", alg, err)
		}
	}
	token := mustParse(t, Encode([]byte(`{"alg":"HS999"}`))+".e30.eA")
	if err := Verify(token, []byte("k")); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Errorf("an unknown algorithm: %v", err)
	}
}

func TestKeysMustSuitTheAlgorithm(t *testing.T) {
	keys := testKeys(t)
	// A public key can never serve as an HMAC secret, and a secret can never
	// stand in for a public key, which is what algorithm confusion needs.
	hmacToken, err := Sign("HS256", []byte(`{"alg":"HS256"}`), []byte(`{}`), []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []any{&keys.rsa.PublicKey, &keys.p256.PublicKey, keys.ed.Public()} {
		if err := Verify(mustParse(t, hmacToken), key); !errors.Is(err, ErrKeyMismatch) {
			t.Errorf("HS256 with a %T: %v", key, err)
		}
	}
	for alg, header := range map[string]string{"RS256": `{"alg":"RS256"}`, "PS256": `{"alg":"PS256"}`, "ES256": `{"alg":"ES256"}`, "EdDSA": `{"alg":"EdDSA"}`} {
		token := mustParse(t, Encode([]byte(header))+".e30."+Encode(make([]byte, 64)))
		if err := Verify(token, []byte("the public key as text")); !errors.Is(err, ErrKeyMismatch) {
			t.Errorf("%s with a secret: %v", alg, err)
		}
	}
	// The curve has to be the algorithm's own.
	signed, err := Sign("ES256", []byte(`{"alg":"ES256"}`), []byte(`{}`), keys.p256)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(mustParse(t, signed), &keys.p384.PublicKey); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("ES256 with a P-384 key: %v", err)
	}
	if _, err := Sign("ES256", []byte(`{"alg":"ES256"}`), []byte(`{}`), keys.p384); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("signing ES256 with a P-384 key: %v", err)
	}
	if _, err := Sign("RS256", []byte(`{"alg":"RS256"}`), []byte(`{}`), []byte("secret")); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("signing RS256 with a secret: %v", err)
	}
}

func TestRFC7515ES256(t *testing.T) {
	public, err := ParsePublicKey([]byte(rfc7515ES256JWK), "")
	if err != nil {
		t.Fatal(err)
	}
	token := mustParse(t, rfc7515ES256Token)
	if err := Verify(token, public); err != nil {
		t.Fatalf("the RFC 7515 ES256 token does not verify: %v", err)
	}
	private, err := ParsePrivateKey([]byte(rfc7515ES256JWK))
	if err != nil {
		t.Fatal(err)
	}
	signed, err := Sign("ES256", token.HeaderJSON, token.PayloadJSON, private)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(mustParse(t, signed), public); err != nil {
		t.Errorf("a token signed with the RFC key does not verify: %v", err)
	}
	// ES256 signatures are the 64 bytes of R and S, never DER.
	if n := len(mustParse(t, signed).SignatureBytes); n != 64 {
		t.Errorf("the signature is %d bytes", n)
	}
	tampered := token.Header + "." + Encode([]byte(`{"iss":"eve"}`)) + "." + token.Signature
	if err := Verify(mustParse(t, tampered), public); !errors.Is(err, ErrInvalidSignature) {
		t.Errorf("a changed payload: %v", err)
	}
}

func TestRFC8037Ed25519(t *testing.T) {
	public, err := ParsePublicKey([]byte(rfc8037Ed25519JWK), "")
	if err != nil {
		t.Fatal(err)
	}
	private, err := ParsePrivateKey([]byte(rfc8037Ed25519JWK))
	if err != nil {
		t.Fatal(err)
	}
	// The payload of the RFC example is text, not a JSON object, so it is not
	// a JWT; the key and the signature are still the standard's.
	cut := strings.LastIndex(rfc8037Ed25519Sign, ".")
	signingInput := rfc8037Ed25519Sign[:cut]
	raw, err := base64.RawURLEncoding.DecodeString(rfc8037Ed25519Sign[cut+1:])
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(public.(ed25519.PublicKey), []byte(signingInput), raw) {
		t.Fatal("the RFC 8037 signature does not verify under the parsed key")
	}
	if got := ed25519.Sign(private.(ed25519.PrivateKey), []byte(signingInput)); !bytes.Equal(got, raw) {
		t.Error("the private key does not give the signature of the RFC")
	}
	signed, err := Sign("EdDSA", []byte(`{"alg":"EdDSA"}`), []byte(`{"sub":"x"}`), private)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(mustParse(t, signed), public); err != nil {
		t.Errorf("EdDSA round trip: %v", err)
	}
}

// keySet holds one key of every kind, made once: generating RSA keys is slow,
// most of all under WebAssembly.
type keySet struct {
	rsa              *rsa.PrivateKey
	p256, p384, p521 *ecdsa.PrivateKey
	ed               ed25519.PrivateKey
}

var (
	keysOnce sync.Once
	keys     keySet
)

func testKeys(t testing.TB) *keySet {
	t.Helper()
	keysOnce.Do(func() {
		var err error
		if keys.rsa, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			t.Fatal(err)
		}
		for curve, target := range map[elliptic.Curve]**ecdsa.PrivateKey{elliptic.P256(): &keys.p256, elliptic.P384(): &keys.p384, elliptic.P521(): &keys.p521} {
			if *target, err = ecdsa.GenerateKey(curve, rand.Reader); err != nil {
				t.Fatal(err)
			}
		}
		if _, keys.ed, err = ed25519.GenerateKey(rand.Reader); err != nil {
			t.Fatal(err)
		}
	})
	return &keys
}

// keyFor returns the key that signs with alg and the key that verifies it.
func (k *keySet) keyFor(alg string) (signing, verifying any) {
	switch alg[:2] {
	case "HS":
		secret := []byte("a secret that is long enough for " + alg)
		return secret, secret
	case "RS", "PS":
		return k.rsa, &k.rsa.PublicKey
	case "Ed":
		return k.ed, k.ed.Public()
	}
	switch alg {
	case "ES256":
		return k.p256, &k.p256.PublicKey
	case "ES384":
		return k.p384, &k.p384.PublicKey
	}
	return k.p521, &k.p521.PublicKey
}

func TestEveryAlgorithmSignsAndVerifies(t *testing.T) {
	keys := testKeys(t)
	algorithms := Algorithms()
	if len(algorithms) != 13 {
		t.Fatalf("algorithms: %v", algorithms)
	}
	for _, alg := range algorithms {
		signing, verifying := keys.keyFor(alg)
		header := []byte(`{ "alg" : "` + alg + `", "typ": "JWT" }`)
		payload := []byte("{\n  \"sub\": \"ünï ✓\",\n  \"n\": 1.50\n}")
		signed, err := Sign(alg, header, payload, signing)
		if err != nil {
			t.Errorf("%s: sign: %v", alg, err)
			continue
		}
		token := mustParse(t, signed)
		if string(token.HeaderJSON) != `{"alg":"`+alg+`","typ":"JWT"}` || string(token.PayloadJSON) != `{"sub":"ünï ✓","n":1.50}` {
			t.Errorf("%s: header %q, payload %q", alg, token.HeaderJSON, token.PayloadJSON)
		}
		if err := Verify(token, verifying); err != nil {
			t.Errorf("%s: verify: %v", alg, err)
		}

		// Any change to the signature or to what it covers is refused.
		flipped := append([]byte(nil), token.SignatureBytes...)
		flipped[0] ^= 1
		forged := token.Header + "." + token.Payload + "." + Encode(flipped)
		if err := Verify(mustParse(t, forged), verifying); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("%s: a flipped signature bit: %v", alg, err)
		}
		other := token.Header + "." + Encode([]byte(`{"sub":"eve"}`)) + "." + token.Signature
		if err := Verify(mustParse(t, other), verifying); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("%s: another payload: %v", alg, err)
		}
		truncated := token.Header + "." + token.Payload + "." + Encode(token.SignatureBytes[:len(token.SignatureBytes)-1])
		if err := Verify(mustParse(t, truncated), verifying); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("%s: a short signature: %v", alg, err)
		}
		empty := token.Header + "." + token.Payload + "."
		if err := Verify(mustParse(t, empty), verifying); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("%s: no signature: %v", alg, err)
		}
	}
}

func TestWrongKeysAreRefused(t *testing.T) {
	keys := testKeys(t)
	otherRSA, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherEC, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, otherEd, _ := ed25519.GenerateKey(rand.Reader)
	wrong := map[string]any{"HS256": []byte("another secret"), "RS256": &otherRSA.PublicKey, "PS256": &otherRSA.PublicKey, "ES256": &otherEC.PublicKey, "EdDSA": otherEd.Public()}
	for alg, key := range wrong {
		signing, _ := keys.keyFor(alg)
		signed, err := Sign(alg, []byte(`{"alg":"`+alg+`"}`), []byte(`{}`), signing)
		if err != nil {
			t.Fatal(err)
		}
		if err := Verify(mustParse(t, signed), key); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("%s with another key: %v", alg, err)
		}
	}
}

func TestSignRefusesInconsistentInput(t *testing.T) {
	secret := []byte("secret")
	for name, test := range map[string]struct {
		alg, header, payload string
		want                 string
	}{
		"header names another alg": {"HS256", `{"alg":"HS384"}`, `{}`, "must be"},
		"header without alg":       {"HS256", `{"typ":"JWT"}`, `{}`, "must be"},
		"header with crit":         {"HS256", `{"alg":"HS256","crit":["x"]}`, `{}`, "crit"},
		"header not json":          {"HS256", `{alg`, `{}`, "header is not valid JSON"},
		"payload not json":         {"HS256", `{"alg":"HS256"}`, `{`, "payload is not valid JSON"},
		"payload not an object":    {"HS256", `{"alg":"HS256"}`, `[1]`, "not a JSON object"},
		"unknown algorithm":        {"HS999", `{"alg":"HS999"}`, `{}`, "unsupported"},
		"no algorithm":             {"", `{"alg":""}`, `{}`, "no alg"},
	} {
		if _, err := Sign(test.alg, []byte(test.header), []byte(test.payload), secret); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v, want an error with %q", name, err, test.want)
		}
	}
	if _, err := Sign("HS256", []byte(`{"alg":"HS256"}`), []byte(`{}`), []byte{}); err == nil {
		t.Error("an empty secret signed")
	}
}

func TestSecrets(t *testing.T) {
	if got, _ := ParseSecret("héllo", false); string(got) != "héllo" {
		t.Errorf("UTF-8 secret %q", got)
	}
	// Base64URL secrets are read leniently: padding and the standard alphabet.
	for _, text := range []string{"c2VjcmV0", "c2VjcmV0 ", " c2Vj\ncmV0", "c2VjcmV0=="} {
		if got, err := ParseSecret(text, true); err != nil || string(got) != "secret" {
			t.Errorf("ParseSecret(%q) = %q, %v", text, got, err)
		}
	}
	if got, err := ParseSecret("-_-_", true); err != nil || len(got) != 3 {
		t.Errorf("URL alphabet: %v %v", got, err)
	}
	if got, err := ParseSecret("+/+/", true); err != nil || len(got) != 3 {
		t.Errorf("standard alphabet: %v %v", got, err)
	}
	if _, err := ParseSecret("not base64!", true); err == nil {
		t.Error("garbage was a Base64URL secret")
	}
}

func marshalPEM(t *testing.T, kind string, der []byte, err error) []byte {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

func b64(b []byte) string { return Encode(b) }

func TestPEMKeys(t *testing.T) {
	keys := testKeys(t)
	cases := []struct {
		alg     string
		signing any
		public  []byte
		private [][]byte
	}{}
	{
		spki, err := x509.MarshalPKIXPublicKey(&keys.rsa.PublicKey)
		pkcs8, err8 := x509.MarshalPKCS8PrivateKey(keys.rsa)
		cases = append(cases, struct {
			alg     string
			signing any
			public  []byte
			private [][]byte
		}{"RS256", keys.rsa, marshalPEM(t, "PUBLIC KEY", spki, err), [][]byte{
			marshalPEM(t, "PRIVATE KEY", pkcs8, err8),
			marshalPEM(t, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(keys.rsa), nil),
		}})
	}
	{
		spki, err := x509.MarshalPKIXPublicKey(&keys.p384.PublicKey)
		pkcs8, err8 := x509.MarshalPKCS8PrivateKey(keys.p384)
		sec1, err1 := x509.MarshalECPrivateKey(keys.p384)
		cases = append(cases, struct {
			alg     string
			signing any
			public  []byte
			private [][]byte
		}{"ES384", keys.p384, marshalPEM(t, "PUBLIC KEY", spki, err), [][]byte{
			marshalPEM(t, "PRIVATE KEY", pkcs8, err8), marshalPEM(t, "EC PRIVATE KEY", sec1, err1),
		}})
	}
	{
		spki, err := x509.MarshalPKIXPublicKey(keys.ed.Public())
		pkcs8, err8 := x509.MarshalPKCS8PrivateKey(keys.ed)
		cases = append(cases, struct {
			alg     string
			signing any
			public  []byte
			private [][]byte
		}{"EdDSA", keys.ed, marshalPEM(t, "PUBLIC KEY", spki, err), [][]byte{marshalPEM(t, "PRIVATE KEY", pkcs8, err8)}})
	}
	for _, test := range cases {
		public, err := ParsePublicKey(test.public, "")
		if err != nil {
			t.Fatalf("%s: %v", test.alg, err)
		}
		for _, pemText := range test.private {
			private, err := ParsePrivateKey(pemText)
			if err != nil {
				t.Fatalf("%s: %v", test.alg, err)
			}
			signed, err := Sign(test.alg, []byte(`{"alg":"`+test.alg+`"}`), []byte(`{"a":1}`), private)
			if err != nil {
				t.Fatalf("%s: %v", test.alg, err)
			}
			if err := Verify(mustParse(t, signed), public); err != nil {
				t.Errorf("%s: %v", test.alg, err)
			}
			// A private key is never taken for a public one, nor the reverse.
			if _, err := ParsePublicKey(pemText, ""); err == nil || !strings.Contains(err.Error(), "private key") {
				t.Errorf("%s: a private key was read as a public one: %v", test.alg, err)
			}
		}
		if _, err := ParsePrivateKey(test.public); err == nil || !strings.Contains(err.Error(), "public key") {
			t.Errorf("%s: a public key was read as a private one: %v", test.alg, err)
		}
	}

	// PKCS #1 public keys.
	pkcs1 := marshalPEM(t, "RSA PUBLIC KEY", x509.MarshalPKCS1PublicKey(&keys.rsa.PublicKey), nil)
	if got, err := ParsePublicKey(pkcs1, ""); err != nil || !got.(*rsa.PublicKey).Equal(&keys.rsa.PublicKey) {
		t.Errorf("PKCS #1: %v", err)
	}

	for name, text := range map[string]string{
		"nothing":       "",
		"text":          "hello",
		"unknown block": "-----BEGIN THING-----\nAAAA\n-----END THING-----\n",
		"broken key":    "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n",
	} {
		if _, err := ParsePublicKey([]byte(text), ""); err == nil {
			t.Errorf("%s was accepted as a public key", name)
		}
		if _, err := ParsePrivateKey([]byte(text)); err == nil {
			t.Errorf("%s was accepted as a private key", name)
		}
	}
}

func TestJWKKeys(t *testing.T) {
	keys := testKeys(t)
	rsaJWK := func(withPrivate bool) string {
		pub := keys.rsa.PublicKey
		out := map[string]string{"kty": "RSA", "n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes())}
		if withPrivate {
			out["d"], out["p"], out["q"] = b64(keys.rsa.D.Bytes()), b64(keys.rsa.Primes[0].Bytes()), b64(keys.rsa.Primes[1].Bytes())
		}
		data, _ := json.Marshal(out)
		return string(data)
	}
	ecJWK := func(key *ecdsa.PrivateKey, crv string, size int, withPrivate bool) string {
		point, err := key.PublicKey.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{"kty": "EC", "crv": crv, "x": b64(point[1 : 1+size]), "y": b64(point[1+size:])}
		if withPrivate {
			d, err := key.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			out["d"] = b64(d)
		}
		data, _ := json.Marshal(out)
		return string(data)
	}
	edJWK := func(withPrivate bool) string {
		out := map[string]string{"kty": "OKP", "crv": "Ed25519", "x": b64(keys.ed.Public().(ed25519.PublicKey))}
		if withPrivate {
			out["d"] = b64(keys.ed.Seed())
		}
		data, _ := json.Marshal(out)
		return string(data)
	}
	for _, test := range []struct{ alg, public, private string }{
		{"RS256", rsaJWK(false), rsaJWK(true)},
		{"PS384", rsaJWK(false), rsaJWK(true)},
		{"ES256", ecJWK(keys.p256, "P-256", 32, false), ecJWK(keys.p256, "P-256", 32, true)},
		{"ES384", ecJWK(keys.p384, "P-384", 48, false), ecJWK(keys.p384, "P-384", 48, true)},
		{"ES512", ecJWK(keys.p521, "P-521", 66, false), ecJWK(keys.p521, "P-521", 66, true)},
		{"EdDSA", edJWK(false), edJWK(true)},
	} {
		public, err := ParsePublicKey([]byte(test.public), "")
		if err != nil {
			t.Fatalf("%s: %v", test.alg, err)
		}
		private, err := ParsePrivateKey([]byte(test.private))
		if err != nil {
			t.Fatalf("%s: %v", test.alg, err)
		}
		signed, err := Sign(test.alg, []byte(`{"alg":"`+test.alg+`"}`), []byte(`{}`), private)
		if err != nil {
			t.Fatalf("%s: %v", test.alg, err)
		}
		if err := Verify(mustParse(t, signed), public); err != nil {
			t.Errorf("%s: %v", test.alg, err)
		}
		// A private JWK also serves as a public key.
		if again, err := ParsePublicKey([]byte(test.private), ""); err != nil {
			t.Errorf("%s: a private JWK as a public key: %v", test.alg, err)
		} else if err := Verify(mustParse(t, signed), again); err != nil {
			t.Errorf("%s: %v", test.alg, err)
		}
		if _, err := ParsePrivateKey([]byte(test.public)); err == nil {
			t.Errorf("%s: a public JWK signed", test.alg)
		}
	}

	// A symmetric JWK is a secret, never a public key.
	oct := `{"kty":"oct","k":"` + rfc7515HS256Key + `"}`
	if secret, err := ParsePrivateKey([]byte(oct)); err != nil || len(secret.([]byte)) != 64 {
		t.Errorf("oct key: %v", err)
	}
	if _, err := ParsePublicKey([]byte(oct), ""); err == nil {
		t.Error("an oct JWK was taken for a public key")
	}

	// Key sets.
	first, second := ecJWK(keys.p256, "P-256", 32, false), rsaJWK(false)
	first = strings.Replace(first, `{`, `{"kid":"one",`, 1)
	second = strings.Replace(second, `{`, `{"kid":"two",`, 1)
	set := `{"keys":[` + first + `,` + second + `]}`
	if got, err := ParsePublicKey([]byte(set), "two"); err != nil || got.(*rsa.PublicKey) == nil {
		t.Errorf("kid two: %v", err)
	}
	if got, err := ParsePublicKey([]byte(set), "one"); err != nil || got.(*ecdsa.PublicKey) == nil {
		t.Errorf("kid one: %v", err)
	}
	for _, kid := range []string{"", "three"} {
		if _, err := ParsePublicKey([]byte(set), kid); err == nil {
			t.Errorf("kid %q picked a key out of two", kid)
		}
	}
	if _, err := ParsePublicKey([]byte(`{"keys":[`+first+`]}`), ""); err != nil {
		t.Errorf("a set of one: %v", err)
	}
	if _, err := ParsePublicKey([]byte(`{"keys":[]}`), ""); err == nil {
		t.Error("an empty set gave a key")
	}

	for name, text := range map[string]string{
		"not json":        `{"kty":`,
		"no kty":          `{"n":"AQAB"}`,
		"unknown kty":     `{"kty":"XYZ"}`,
		"rsa without n":   `{"kty":"RSA","e":"AQAB"}`,
		"rsa huge e":      `{"kty":"RSA","n":"AQAB","e":"_____w"}`,
		"unknown curve":   `{"kty":"EC","crv":"P-192","x":"AA","y":"AA"}`,
		"short x":         `{"kty":"EC","crv":"P-256","x":"AA","y":"AA"}`,
		"point off curve": `{"kty":"EC","crv":"P-256","x":"` + b64(make([]byte, 32)) + `","y":"` + b64(make([]byte, 32)) + `"}`,
		"unknown OKP":     `{"kty":"OKP","crv":"X25519","x":"AA"}`,
		"short ed25519 x": `{"kty":"OKP","crv":"Ed25519","x":"AA"}`,
	} {
		if _, err := ParsePublicKey([]byte(text), ""); err == nil {
			t.Errorf("%s was accepted as a public key", name)
		}
	}
}

func TestPretty(t *testing.T) {
	for _, test := range []struct{ in, want string }{
		{`{}`, "{}"},
		{`{"a":1}`, "{\n  \"a\": 1\n}"},
		{` { "b" : [ 1 , 2.50 , { } , [ ] ] , "a":"x y" } `, "{\n  \"b\": [\n    1,\n    2.50,\n    {},\n    []\n  ],\n  \"a\": \"x y\"\n}"},
		{`{"9":1,"1":2}`, "{\n  \"9\": 1,\n  \"1\": 2\n}"},
		{`{"big":12345678901234567890}`, "{\n  \"big\": 12345678901234567890\n}"},
		{`{"s":"a\u00e9\n\""}`, "{\n  \"s\": \"a\\u00e9\\n\\\"\"\n}"},
	} {
		if got, err := Pretty([]byte(test.in)); err != nil || got != test.want {
			t.Errorf("Pretty(%q) = %q, %v; want %q", test.in, got, err, test.want)
		}
	}
	if _, err := Pretty([]byte(`{`)); err == nil {
		t.Error("broken JSON was indented")
	}
}

func TestSpansAndDates(t *testing.T) {
	for _, test := range []struct {
		seconds float64
		want    string
	}{
		{0, "0s"}, {0.9, "0s"}, {1, "1s"}, {59, "59s"}, {60, "1m"}, {61, "1m 1s"}, {3599, "59m 59s"}, {3600, "1h"},
		{8040, "2h 14m"}, {8099, "2h 14m"}, {86399, "23h 59m"}, {86400, "1d"}, {3*86400 + 4*3600 + 59, "3d 4h"},
		{3*86400 + 59, "3d"}, {400 * 86400, "400d"}, {-8040, "2h 14m"},
	} {
		if got := FormatSpan(test.seconds); got != test.want {
			t.Errorf("FormatSpan(%v) = %q, want %q", test.seconds, got, test.want)
		}
	}
	if FormatRelative(8040) != "in 2h 14m" || FormatRelative(-259200) != "3d ago" || FormatRelative(0) != "in 0s" {
		t.Error("FormatRelative is wrong")
	}
	for seconds, want := range map[float64]string{
		0: "1970-01-01 00:00:00 UTC", 1516239022: "2018-01-18 01:30:22 UTC", 1516239022.9: "2018-01-18 01:30:22 UTC",
		-1: "1969-12-31 23:59:59 UTC", -0.5: "1969-12-31 23:59:59 UTC", 253402300799: "9999-12-31 23:59:59 UTC", -62135596800: "0001-01-01 00:00:00 UTC",
	} {
		if got := FormatUTC(seconds); got != want {
			t.Errorf("FormatUTC(%v) = %q, want %q", seconds, got, want)
		}
	}
}

func TestAnalyze(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for _, test := range []struct {
		name, payload, kind, text string
	}{
		{"valid", `{"exp":1700008040}`, StatusValid, "Valid · expires in 2h 14m"},
		{"expires within a second", `{"exp":1700000001}`, StatusValid, "Valid · expires in 1s"},
		{"expires now", `{"exp":1700000000}`, StatusExpired, "Expired 0s ago"},
		{"expired", `{"exp":1699740800}`, StatusExpired, "Expired 3d ago"},
		{"not yet valid", `{"nbf":1700003600,"exp":1700090000}`, StatusNotYetValid, "Not yet valid · starts in 1h"},
		{"valid since nbf", `{"nbf":1699999000,"exp":1700000100}`, StatusValid, "Valid · expires in 1m 40s"},
		{"valid from nbf", `{"nbf":1700000000,"exp":1700000100}`, StatusValid, "Valid · expires in 1m 40s"},
		{"no expiry", `{"sub":"x"}`, StatusNoExpiry, "No expiry: the token has no exp claim"},
		{"only iat", `{"iat":1700000000}`, StatusNoExpiry, "No expiry: the token has no exp claim"},
		{"fractional exp", `{"exp":1700000010.5}`, StatusValid, "Valid · expires in 10s"},
		{"exp as text", `{"exp":"1700000010"}`, StatusInvalid, "Cannot tell: exp is not a valid date"},
		{"exp as null", `{"exp":null}`, StatusInvalid, "Cannot tell: exp is not a valid date"},
		{"exp out of range", `{"exp":1e15}`, StatusInvalid, "Cannot tell: exp is not a valid date"},
		{"nbf as boolean", `{"nbf":true,"exp":1700000100}`, StatusInvalid, "Cannot tell: nbf is not a valid date"},
		{"bad iat only", `{"iat":"yesterday","exp":1700000100}`, StatusValid, "Valid · expires in 1m 40s"},
		{"not an object", `[1]`, StatusInvalid, "The payload is not a JSON object"},
	} {
		if got := Analyze([]byte(test.payload), now).Status; got.Kind != test.kind || got.Text != test.text {
			t.Errorf("%s: status %+v, want %s %q", test.name, got, test.kind, test.text)
		}
	}

	analysis := Analyze([]byte(`{"jti":"abc","custom":1,"exp":1700008040,"aud":["a","b"],"iss":"me","nbf":1699999000,"iat":"x","sub":"s"}`), now)
	var names []string
	for _, claim := range analysis.Claims {
		names = append(names, claim.Name)
	}
	if strings.Join(names, " ") != "iss sub aud exp nbf iat jti" {
		t.Fatalf("claims shown: %v", names)
	}
	byName := map[string]Claim{}
	for _, claim := range analysis.Claims {
		byName[claim.Name] = claim
		if claim.Meaning == "" || claim.Meaning != Meaning(claim.Name) {
			t.Errorf("%s has the meaning %q", claim.Name, claim.Meaning)
		}
	}
	if c := byName["aud"]; c.Value != "a, b" || c.UTC != "" {
		t.Errorf("aud: %+v", c)
	}
	if c := byName["exp"]; c.Value != "1700008040" || c.UTC != FormatUTC(1700008040) || c.Relative != "in 2h 14m" || c.Problem != "" {
		t.Errorf("exp: %+v", c)
	}
	if c := byName["nbf"]; c.Relative != "16m 40s ago" {
		t.Errorf("nbf: %+v", c)
	}
	if c := byName["iat"]; c.Problem == "" || c.UTC != "" || c.Value != "x" {
		t.Errorf("iat: %+v", c)
	}
	if got := Analyze([]byte(`{"aud":{"a":[1, 2]}}`), now).Claims[0].Value; got != `{"a":[1,2]}` {
		t.Errorf("an object claim reads %q", got)
	}
	if Meaning("custom") != "" || len(RegisteredClaims()) != 7 {
		t.Error("only the seven registered claims have a meaning")
	}
}
