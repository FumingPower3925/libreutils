package jwtinspector

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/jwttool"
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
		`id="jwt-token"`, `id="jwt-sample"`, `id="jwt-segments"`, `id="jwt-verdict"`, `id="jwt-expiry"`, `id="jwt-header-json"`,
		`id="jwt-payload-json"`, `id="jwt-secret"`, `id="jwt-secret-encoded"`, `id="jwt-public"`, `id="jwt-claims-body"`,
		`id="jwt-sign-alg"`, `id="jwt-sign-header"`, `id="jwt-sign-payload"`, `id="jwt-sign-secret"`, `id="jwt-sign-random"`,
		`id="jwt-sign-private"`, `id="jwt-sign-keygen"`, `id="jwt-sign-output"`, `id="jwt-sign-inspect"`, `data-copy-target="jwt-sign-output"`,
		`data-exp-preset="900"`, `data-exp-preset="3600"`, `data-exp-preset="86400"`, `data-exp-preset="604800"`, `id="jwt-sign-iat"`,
		"Inspect &amp; verify", "Generate &amp; sign", "never sent anywhere",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}

// The menu of the page offers exactly what the Go reference implements, and
// the script supports the same.
func TestAlgorithmsMatchTheEngine(t *testing.T) {
	var menu []string
	for _, alg := range algorithms {
		menu = append(menu, alg.name)
	}
	slices.Sort(menu)
	if want := jwttool.Algorithms(); !slices.Equal(menu, want) {
		t.Errorf("the page offers %v, the engine implements %v", menu, want)
	}
}

type analysisCase struct {
	Payload string  `json:"payload"`
	NowMs   float64 `json:"nowMs"`
}

type secretCase struct {
	Text      string `json:"text"`
	Base64URL bool   `json:"base64url"`
}

type signCase struct {
	Alg     string `json:"alg"`
	Header  string `json:"header"`
	Payload string `json:"payload"`
	Key     string `json:"key"`
}

type verifyCase struct {
	Token     string `json:"token"`
	Secret    string `json:"secret"`
	Base64URL bool   `json:"base64url"`
	Key       string `json:"key"`
}

// jsToken is what the script reads out of a token.
type jsToken struct {
	Header        string `json:"header"`
	Payload       string `json:"payload"`
	Signature     string `json:"signature"`
	HeaderJSON    string `json:"headerJSON"`
	PayloadJSON   string `json:"payloadJSON"`
	HeaderPretty  string `json:"headerPretty"`
	PayloadPretty string `json:"payloadPretty"`
	HeaderCompact string `json:"headerCompact"`
	SignatureHex  string `json:"signatureHex"`
	Algorithm     string `json:"algorithm"`
	Critical      bool   `json:"critical"`
	SigningInput  string `json:"signingInput"`
}

type jsParsed struct {
	Value *jsToken `json:"value"`
	Error string   `json:"error"`
}

type jsOutcome struct {
	Value string `json:"value"`
	Error string `json:"error"`
}

type jsClaim struct {
	Name     string   `json:"name"`
	Meaning  string   `json:"meaning"`
	Value    string   `json:"value"`
	UTC      string   `json:"utc"`
	Relative string   `json:"relative"`
	Problem  string   `json:"problem"`
	Seconds  *float64 `json:"seconds"`
}

type jsAnalysis struct {
	Claims []jsClaim `json:"claims"`
	Status struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	} `json:"status"`
}

type jsVerdict struct {
	State   string `json:"state"`
	Message string `json:"message"`
}

type jsGenerated struct {
	Alg   string `json:"alg"`
	Error string `json:"error"`
	Value struct {
		PrivatePem string `json:"privatePem"`
		PublicPem  string `json:"publicPem"`
		Token      string `json:"token"`
		Own        string `json:"own"`
	} `json:"value"`
}

type jsAnswers struct {
	Algorithms []string `json:"algorithms"`
	Registered []struct {
		Name    string `json:"name"`
		Meaning string `json:"meaning"`
	} `json:"registered"`
	Clean  []string   `json:"clean"`
	Tokens []jsParsed `json:"tokens"`
	JSON   []struct {
		Pretty  string `json:"pretty"`
		Compact string `json:"compact"`
	} `json:"json"`
	Numbers []struct {
		Span     string `json:"span"`
		Relative string `json:"relative"`
		UTC      string `json:"utc"`
	} `json:"numbers"`
	Analyses      []jsAnalysis  `json:"analyses"`
	Secrets       []jsOutcome   `json:"secrets"`
	Signs         []jsOutcome   `json:"signs"`
	Verifies      []jsVerdict   `json:"verifies"`
	Generated     []jsGenerated `json:"generated"`
	SecretLengths []int         `json:"secretLengths"`
	PEM           string        `json:"pem"`
}

func seg(s string) string { return jwttool.Encode([]byte(s)) }

func mustEncode(t *testing.T, alg, header, payload string, key any) string {
	t.Helper()
	token, err := jwttool.Sign(alg, []byte(header), []byte(payload), key)
	if err != nil {
		t.Fatalf("%s: %v", alg, err)
	}
	return token
}

type testKeys struct {
	rsa              *rsa.PrivateKey
	p256, p384, p521 *ecdsa.PrivateKey
	ed               ed25519.PrivateKey
}

func newKeys(t *testing.T) testKeys {
	t.Helper()
	var k testKeys
	var err error
	if k.rsa, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
		t.Fatal(err)
	}
	for _, key := range []struct {
		curve  elliptic.Curve
		target **ecdsa.PrivateKey
	}{{elliptic.P256(), &k.p256}, {elliptic.P384(), &k.p384}, {elliptic.P521(), &k.p521}} {
		if *key.target, err = ecdsa.GenerateKey(key.curve, rand.Reader); err != nil {
			t.Fatal(err)
		}
	}
	if _, k.ed, err = ed25519.GenerateKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	return k
}

func pemOf(t *testing.T, kind string, der []byte, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}))
}

func publicPEM(t *testing.T, key any) string {
	der, err := x509.MarshalPKIXPublicKey(key)
	return pemOf(t, "PUBLIC KEY", der, err)
}

func privatePEM(t *testing.T, key any) string {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	return pemOf(t, "PRIVATE KEY", der, err)
}

func b64(b []byte) string { return jwttool.Encode(b) }

func publicJWK(t *testing.T, key any) string {
	t.Helper()
	var member map[string]string
	switch key := key.(type) {
	case *rsa.PublicKey:
		member = map[string]string{"kty": "RSA", "n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes())}
	case *ecdsa.PublicKey:
		size := (key.Curve.Params().BitSize + 7) / 8
		point, err := key.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		member = map[string]string{"kty": "EC", "crv": key.Curve.Params().Name, "x": b64(point[1 : 1+size]), "y": b64(point[1+size:])}
	case ed25519.PublicKey:
		member = map[string]string{"kty": "OKP", "crv": "Ed25519", "x": b64(key)}
	default:
		t.Fatalf("no JWK for %T", key)
	}
	data, err := json.Marshal(member)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const (
	sampleHeader  = `{"alg":"ALG","typ":"JWT"}`
	samplePayload = "{\n \"iss\": \"https://issuer.example\",\r\n \"sub\": \"ünï ✓ 🔐\",\n \"exp\": 1700000000.5, \"nested\": {\"a\": [1, 2.50, {}], \"b\": null}\n}"
)

// The script and the Go reference must clean, read, format, explain, sign
// and verify in the same way.
func TestScriptMatchesEngine(t *testing.T) {
	keys := newKeys(t)

	// Pasted text.
	cleans := []string{
		"", "  ", "aaa.bbb.ccc", " \n aaa.bbb.ccc \t", "Bearer aaa.bbb.ccc", "bearer\taaa.bbb.ccc", "BEARER   aaa.bbb.ccc",
		"Authorization: Bearer aaa.bbb.ccc", "authorization :aaa.bbb.ccc", `"aaa.bbb.ccc"`, `'aaa.bbb.ccc'`, `"Bearer aaa.bbb.ccc"`,
		"aaa.\nbbb.\r\n  ccc", "\u00a0aaa.bbb.ccc\u00a0", "Bearerx.y.z", "Bearer", "Bearer ", "bearer.x.y", "aaa . bbb . ccc", "\ufeffaaa.bbb.ccc",
		"aaa.bbb.ccc\u2003", "aaa.bbb.ccc\u0085", "\"\"", "a\"b", "Authorization: aaa", "Bearer Bearer aaa.bbb.ccc",
	}

	// Tokens, good and bad.
	good := seg(`{"alg":"HS256","typ":"JWT"}`) + "." + seg(`{"sub":"1","exp":1}`) + "." + seg("signature")
	tokens := []string{
		good, "Bearer " + good, good + "\n", "", "abc", "abc.def", "a.b.c.d", "a.b.c.d.e", "a.b.c.d.e.f", "." + seg("{}") + ".x", seg("{}") + ".." + "eA",
		seg(`{"alg":"HS256"}`) + "+.e30.eA", "e30/.e30.eA", "e30=.e30.eA", "e30!.e30.eA", "e.e30.eA", "e30.e30.e", "e30.e30.!",
		seg("not json") + ".e30.eA", "e30." + seg("{oops") + ".eA", seg("[1,2]") + ".e30.eA", "e30." + seg(`"text"`) + ".eA", "e30." + seg("null") + ".eA",
		seg("\ufeff{}") + ".e30.eA", jwttool.Encode([]byte{'{', '"', 0xff, 0xfe, '"', ':', '1', '}'}) + ".e30.eA", "e30." + jwttool.Encode([]byte{'{', '"', 0xc3, '"', ':', '1', '}'}) + ".eA",
		seg(`{"alg":"none"}`) + "." + seg(`{"a":1}`) + ".", seg(`{"alg":"None"}`) + ".e30.", seg(`{}`) + ".e30.", seg(`{"alg":5}`) + ".e30.", seg(`{"alg":null}`) + ".e30.",
		seg(`{"alg":"HS256","crit":["exp"],"exp":1}`) + ".e30.eA", seg(`{"alg":"RS256","kid":"k1"}`) + ".e30.eA",
		seg("{\"typ\":\"JWT\",\r\n \"alg\":\"HS256\"}") + "." + seg(samplePayload) + ".AAECAwQ",
		"eyJ0eXAiOiJKV1QiLA0KICJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ.dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk",
		"eyJhbGciOiJub25lIn0.eyJpc3MiOiJqb2UiLA0KICJleHAiOjEzMDA4MTkzODAsDQogImh0dHA6Ly9leGFtcGxlLmNvbS9pc19yb290Ijp0cnVlfQ.",
		seg(`{"9":1,"1":{"x":[]},"alg":"HS256"}`) + "." + seg(`{"big":12345678901234567890,"s":"a\u00e9\n\"","e":1E5}`) + ".eA",
	}

	docs := []string{
		`{}`, `[]`, `{"a":1}`, ` { "b" : [ 1 , 2.50 , { } , [ ] ] , "a":"x y" } `, `{"9":1,"1":2}`, `{"big":12345678901234567890}`,
		`{"s":"a\u00e9\n\""}`, `{"k":"v,:[]{}"}`, "{\n\t\"a\" :\r\n [ ] ,\"b\":{ \t }\n}", `[1,[2,[3,[]]],{"a":{"b":{}}}]`, `"text"`, `1.5e10`, `true`, `null`,
		`{"é":"ü","emoji":"🔐","esc":"\\\\"}`, `{"a":-0.0,"b":1e-7,"c":0.10}`,
	}

	numbers := []float64{0, 0.9, 1, 59, 60, 61, 3599, 3600, 8040, 8099, 86399, 86400, 3*86400 + 4*3600 + 59, 3*86400 + 59, 400 * 86400, -1, -59.5, -8040, -259200,
		1516239022, 1516239022.9, 253402300799, -62135596800, 1e9, -1e9, 1700000000.25}

	now := float64(1_700_000_000_000)
	analyses := []analysisCase{}
	for _, payload := range []string{
		`{"exp":1700008040}`, `{"exp":1700000001}`, `{"exp":1700000000}`, `{"exp":1699740800}`, `{"nbf":1700003600,"exp":1700090000}`,
		`{"nbf":1699999000,"exp":1700000100}`, `{"nbf":1700000000,"exp":1700000100}`, `{"sub":"x"}`, `{"iat":1700000000}`, `{"exp":1700000010.5}`,
		`{"exp":"1700000010"}`, `{"exp":null}`, `{"exp":1e15}`, `{"exp":1e400}`, `{"nbf":true,"exp":1700000100}`, `{"iat":"yesterday","exp":1700000100}`,
		`[1]`, `"x"`, `{"jti":"abc","custom":1,"exp":1700008040,"aud":["a","b"],"iss":"me","nbf":1699999000,"iat":1699000000,"sub":"s"}`,
		`{"aud":{"a":[1,2]}}`, `{"aud":[]}`, `{"aud":[["a"],"b",3]}`, `{"iss":null,"sub":false,"jti":7}`, `{"exp":-62135596801}`, `{"exp":253402300800}`,
		`{"exp":-62135596800,"iat":253402300799}`, `{"exp":1700000000.9999}`, `{"exp":1699999999.9999}`, `{"nbf":1700000000.1}`,
	} {
		analyses = append(analyses, analysisCase{Payload: payload, NowMs: now})
	}
	analyses = append(analyses, analysisCase{Payload: `{"exp":1700000000}`, NowMs: now + 999}, analysisCase{Payload: `{"exp":1700000001}`, NowMs: now + 999},
		analysisCase{Payload: `{"exp":1700000000}`, NowMs: now - 1})

	secrets := []secretCase{
		{"héllo", false}, {"", false}, {"c2VjcmV0", true}, {"c2VjcmV0 ", true}, {" c2Vj\ncmV0", true}, {"c2VjcmV0==", true}, {"-_-_", true}, {"+/+/", true},
		{"not base64!", true}, {"", true}, {"Bearer c2VjcmV0", true}, {"c", true}, {"AyM1SysPpbyDfgZld3umj1qzKObwVMkoqQ-EstJQLr_T-1qS0gZH75aKtMN3Yj0iPS4hcgUuTwjAzZr1Z9CAow", true},
	}

	// Signatures: the script signs what the engine signs. HMAC and PKCS #1
	// v1.5 signatures are deterministic, so the tokens are equal byte for byte.
	var signs []signCase
	for _, alg := range []string{"HS256", "HS384", "HS512"} {
		for _, payload := range []string{`{}`, samplePayload, `{"a":1}`} {
			signs = append(signs, signCase{alg, strings.ReplaceAll(sampleHeader, "ALG", alg), payload, "secret"}, signCase{alg, "{ \"alg\" : \"" + alg + "\" }", payload, "ünï ✓ secret"})
		}
	}
	rsaKey := privatePEM(t, keys.rsa)
	for _, alg := range []string{"RS256", "RS384", "RS512"} {
		signs = append(signs, signCase{alg, strings.ReplaceAll(sampleHeader, "ALG", alg), samplePayload, rsaKey})
	}
	firstRefusal := len(signs)
	signs = append(signs, []signCase{
		{"HS256", `{"alg":"HS384"}`, `{}`, "k"}, {"HS256", `{"typ":"JWT"}`, `{}`, "k"}, {"HS256", `{"alg":"HS256","crit":["x"]}`, `{}`, "k"},
		{"HS256", `{alg`, `{}`, "k"}, {"HS256", `{"alg":"HS256"}`, `{`, "k"}, {"HS256", `{"alg":"HS256"}`, `[1]`, "k"}, {"HS256", `[1]`, `{}`, "k"},
		{"HS999", `{"alg":"HS999"}`, `{}`, "k"}, {"", `{"alg":""}`, `{}`, "k"}, {"none", `{"alg":"none"}`, `{}`, "k"}, {"None", `{"alg":"None"}`, `{}`, "k"},
		{"HS256", `{"alg":"HS256"}`, `{}`, ""}, {"hs256", `{"alg":"hs256"}`, `{}`, "k"}, {"HS256", "\ufeff{\"alg\":\"HS256\"}", `{}`, "k"},
	}...)

	// Keys made by the engine: the script verifies every algorithm with the
	// key as PEM and as JWK, and refuses a changed token and a wrong key.
	secret := "a secret that is long enough"
	otherKeys := newKeys(t)
	type material struct {
		alg           string
		signing       any
		publicPEM     string
		publicJWK     string
		wrongPublic   string
		verifyingBody bool
	}
	var verifies []verifyCase
	var verifyWant []string
	add := func(c verifyCase, want string) {
		verifies = append(verifies, c)
		verifyWant = append(verifyWant, want)
	}
	for _, m := range []material{
		{"RS256", keys.rsa, publicPEM(t, &keys.rsa.PublicKey), publicJWK(t, &keys.rsa.PublicKey), publicPEM(t, &otherKeys.rsa.PublicKey), true},
		{"RS384", keys.rsa, publicPEM(t, &keys.rsa.PublicKey), publicJWK(t, &keys.rsa.PublicKey), publicPEM(t, &otherKeys.rsa.PublicKey), true},
		{"RS512", keys.rsa, publicPEM(t, &keys.rsa.PublicKey), publicJWK(t, &keys.rsa.PublicKey), publicPEM(t, &otherKeys.rsa.PublicKey), true},
		{"PS256", keys.rsa, publicPEM(t, &keys.rsa.PublicKey), publicJWK(t, &keys.rsa.PublicKey), publicPEM(t, &otherKeys.rsa.PublicKey), true},
		{"PS384", keys.rsa, publicPEM(t, &keys.rsa.PublicKey), publicJWK(t, &keys.rsa.PublicKey), publicPEM(t, &otherKeys.rsa.PublicKey), true},
		{"PS512", keys.rsa, publicPEM(t, &keys.rsa.PublicKey), publicJWK(t, &keys.rsa.PublicKey), publicPEM(t, &otherKeys.rsa.PublicKey), true},
		{"ES256", keys.p256, publicPEM(t, &keys.p256.PublicKey), publicJWK(t, &keys.p256.PublicKey), publicPEM(t, &otherKeys.p256.PublicKey), true},
		{"ES384", keys.p384, publicPEM(t, &keys.p384.PublicKey), publicJWK(t, &keys.p384.PublicKey), publicPEM(t, &otherKeys.p384.PublicKey), true},
		{"ES512", keys.p521, publicPEM(t, &keys.p521.PublicKey), publicJWK(t, &keys.p521.PublicKey), publicPEM(t, &otherKeys.p521.PublicKey), true},
		{"EdDSA", keys.ed, publicPEM(t, keys.ed.Public()), publicJWK(t, keys.ed.Public()), publicPEM(t, otherKeys.ed.Public()), true},
	} {
		header := strings.ReplaceAll(sampleHeader, "ALG", m.alg)
		token := mustEncode(t, m.alg, header, samplePayload, m.signing)
		parsed, err := jwttool.Parse(token)
		if err != nil {
			t.Fatal(err)
		}
		changed := parsed.Header + "." + seg(`{"sub":"eve"}`) + "." + parsed.Signature
		add(verifyCase{Token: token, Key: m.publicPEM}, "verified")
		add(verifyCase{Token: "Bearer " + token, Key: m.publicJWK}, "verified")
		add(verifyCase{Token: token, Key: `{"keys":[` + m.publicJWK + `]}`}, "verified")
		add(verifyCase{Token: changed, Key: m.publicPEM}, "invalid")
		add(verifyCase{Token: token, Key: m.wrongPublic}, "invalid")
		add(verifyCase{Token: token, Key: ""}, "unverified")
		add(verifyCase{Token: token, Key: "  \n"}, "unverified")
		add(verifyCase{Token: token, Secret: "the public key as text"}, "unverified")
		add(verifyCase{Token: parsed.Header + "." + parsed.Payload + "."}, "unverified")
		add(verifyCase{Token: parsed.Header + "." + parsed.Payload + ".", Key: m.publicPEM}, "invalid")
		add(verifyCase{Token: token, Key: privatePEM(t, m.signing)}, "error")
		add(verifyCase{Token: token, Key: "hello"}, "error")
	}
	// Algorithm confusion: a public key can never serve as a secret, and no
	// secret can stand in for a key.
	rsaPublic := publicPEM(t, &keys.rsa.PublicKey)
	confused := mustEncode(t, "HS256", `{"alg":"HS256"}`, `{}`, []byte(rsaPublic))
	add(verifyCase{Token: confused, Key: rsaPublic}, "unverified")
	add(verifyCase{Token: confused, Secret: rsaPublic}, "verified") // the caller chose to use the text as the secret
	rs256ByEC := mustEncode(t, "ES256", `{"alg":"ES256"}`, `{}`, keys.p256)
	add(verifyCase{Token: rs256ByEC, Key: publicPEM(t, &keys.p384.PublicKey)}, "error")
	add(verifyCase{Token: rs256ByEC, Key: rsaPublic}, "error")
	add(verifyCase{Token: rs256ByEC, Key: publicJWK(t, &keys.rsa.PublicKey)}, "error")
	add(verifyCase{Token: mustEncode(t, "RS256", `{"alg":"RS256"}`, `{}`, keys.rsa), Key: publicPEM(t, &keys.p256.PublicKey)}, "error")
	// HMAC.
	for _, alg := range []string{"HS256", "HS384", "HS512"} {
		token := mustEncode(t, alg, strings.ReplaceAll(sampleHeader, "ALG", alg), samplePayload, []byte(secret))
		encoded := b64([]byte(secret))
		add(verifyCase{Token: token, Secret: secret}, "verified")
		add(verifyCase{Token: token, Secret: encoded, Base64URL: true}, "verified")
		add(verifyCase{Token: token, Secret: encoded + "=", Base64URL: true}, "verified")
		add(verifyCase{Token: token, Secret: secret + " "}, "invalid")
		add(verifyCase{Token: token, Secret: encoded}, "invalid")
		add(verifyCase{Token: token, Secret: "!!", Base64URL: true}, "error")
		add(verifyCase{Token: token, Secret: ""}, "unverified")
		add(verifyCase{Token: token, Key: rsaPublic}, "unverified")
	}
	// Unsigned and unusual tokens.
	for _, alg := range []string{"none", "None", "NONE"} {
		add(verifyCase{Token: seg(`{"alg":"`+alg+`"}`) + "." + seg(`{}`) + ".", Secret: "k", Key: rsaPublic}, "none")
		add(verifyCase{Token: seg(`{"alg":"`+alg+`"}`) + "." + seg(`{}`) + ".AAAA", Secret: "k", Key: rsaPublic}, "none")
	}
	add(verifyCase{Token: seg(`{"alg":"HS999"}`) + "." + seg(`{}`) + ".eA", Secret: "k"}, "error")
	add(verifyCase{Token: seg(`{}`) + "." + seg(`{}`) + ".eA", Secret: "k"}, "error")
	add(verifyCase{Token: seg(`{"alg":"HS256","crit":["x"]}`) + "." + seg(`{}`) + ".eA", Secret: "k"}, "error")

	// What the engine says when a key is wrong, which the script says too.
	token := mustEncode(t, "ES256", `{"alg":"ES256"}`, `{}`, keys.p256)
	keyErrors := []string{
		"", "hello", rsaPublic[:40], privatePEM(t, keys.p256), "-----BEGIN THING-----\nAAAA\n-----END THING-----\n",
		`{"kty":`, `{"n":"AQAB"}`, `{"kty":"XYZ"}`, `{"keys":[]}`, `{"keys":[` + publicJWK(t, &keys.p256.PublicKey) + `,` + publicJWK(t, &keys.p256.PublicKey) + `]}`,
		`{"kty":"oct","k":"AAAA"}`,
	}
	for _, key := range keyErrors[1:] {
		add(verifyCase{Token: token, Key: key}, "error")
	}

	generate := []string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA", "HS256"}
	request := map[string]any{
		"clean": cleans, "tokens": tokens, "json": docs[:10], "numbers": numbers, "analyses": analyses, "secrets": secrets,
		"signs": signs, "verifies": verifies, "generate": generate, "payload": samplePayload, "randomSecrets": []string{"HS256", "HS384", "HS512"},
	}
	var got jsAnswers
	jstest.Run(t, "testdata/parity.mjs", request, &got)

	t.Run("algorithms", func(t *testing.T) {
		if want := jwttool.Algorithms(); !slices.Equal(got.Algorithms, want) {
			t.Errorf("the script supports %v, the engine %v", got.Algorithms, want)
		}
		names := jwttool.RegisteredClaims()
		if len(got.Registered) != len(names) {
			t.Fatalf("the script knows %d registered claims, the engine %d", len(got.Registered), len(names))
		}
		for i, claim := range got.Registered {
			if claim.Name != names[i] || claim.Meaning != jwttool.Meaning(names[i]) {
				t.Errorf("registered claim %d is %q (%q) in the script, %q (%q) in the engine", i, claim.Name, claim.Meaning, names[i], jwttool.Meaning(names[i]))
			}
		}
	})

	t.Run("clean", func(t *testing.T) {
		for i, text := range cleans {
			if want := jwttool.Clean(text); got.Clean[i] != want {
				t.Errorf("Clean(%q): the script says %q, the engine %q", text, got.Clean[i], want)
			}
		}
	})

	t.Run("parse", func(t *testing.T) {
		for i, text := range tokens {
			parsed := got.Tokens[i]
			want, err := jwttool.Parse(text)
			if err != nil {
				if parsed.Error != err.Error() {
					t.Errorf("Parse(%q): the script says %q, the engine %q", text, parsed.Error, err)
				}
				continue
			}
			if parsed.Value == nil {
				t.Errorf("Parse(%q): the script refuses it (%s), the engine reads it", text, parsed.Error)
				continue
			}
			js := parsed.Value
			pretty := func(data []byte) string {
				s, err := jwttool.Pretty(data)
				if err != nil {
					t.Fatalf("Pretty(%q): %v", data, err)
				}
				return s
			}
			compact, _ := jwttool.Compact(want.HeaderJSON)
			for name, pair := range map[string][2]string{
				"header": {js.Header, want.Header}, "payload": {js.Payload, want.Payload}, "signature": {js.Signature, want.Signature},
				"header JSON": {js.HeaderJSON, string(want.HeaderJSON)}, "payload JSON": {js.PayloadJSON, string(want.PayloadJSON)},
				"pretty header": {js.HeaderPretty, pretty(want.HeaderJSON)}, "pretty payload": {js.PayloadPretty, pretty(want.PayloadJSON)},
				"compact header": {js.HeaderCompact, compact}, "signature bytes": {js.SignatureHex, hex.EncodeToString(want.SignatureBytes)},
				"algorithm": {js.Algorithm, want.Algorithm}, "signing input": {js.SigningInput, want.SigningInput()},
			} {
				if pair[0] != pair[1] {
					t.Errorf("Parse(%q) %s: the script says %q, the engine %q", text, name, pair[0], pair[1])
				}
			}
			if js.Critical != want.Critical {
				t.Errorf("Parse(%q): critical is %v in the script, %v in the engine", text, js.Critical, want.Critical)
			}
		}
	})

	t.Run("json", func(t *testing.T) {
		for i, doc := range docs[:10] {
			pretty, err := jwttool.Pretty([]byte(doc))
			if err != nil {
				t.Fatal(err)
			}
			compact, err := jwttool.Compact([]byte(doc))
			if err != nil {
				t.Fatal(err)
			}
			if got.JSON[i].Pretty != pretty || got.JSON[i].Compact != compact {
				t.Errorf("%q: the script writes %q and %q, the engine %q and %q", doc, got.JSON[i].Pretty, got.JSON[i].Compact, pretty, compact)
			}
		}
	})

	t.Run("time", func(t *testing.T) {
		for i, seconds := range numbers {
			js := got.Numbers[i]
			if want := jwttool.FormatSpan(seconds); js.Span != want {
				t.Errorf("FormatSpan(%v): the script says %q, the engine %q", seconds, js.Span, want)
			}
			if want := jwttool.FormatRelative(seconds); js.Relative != want {
				t.Errorf("FormatRelative(%v): the script says %q, the engine %q", seconds, js.Relative, want)
			}
			if inRange := seconds >= -62135596800 && seconds <= 253402300799; inRange != (js.UTC != "") || (inRange && js.UTC != jwttool.FormatUTC(seconds)) {
				t.Errorf("FormatUTC(%v): the script says %q, the engine %q", seconds, js.UTC, jwttool.FormatUTC(seconds))
			}
		}
	})

	t.Run("claims", func(t *testing.T) {
		for i, c := range analyses {
			js := got.Analyses[i]
			want := jwttool.Analyze([]byte(c.Payload), time.UnixMilli(int64(c.NowMs)))
			if js.Status.Kind != want.Status.Kind || js.Status.Text != want.Status.Text {
				t.Errorf("%s at %v: the script says %+v, the engine %+v", c.Payload, c.NowMs, js.Status, want.Status)
			}
			if len(js.Claims) != len(want.Claims) {
				t.Errorf("%s: the script explains %d claims, the engine %d", c.Payload, len(js.Claims), len(want.Claims))
				continue
			}
			for j, claim := range want.Claims {
				jc := js.Claims[j]
				if jc.Name != claim.Name || jc.Meaning != claim.Meaning || jc.Value != claim.Value || jc.UTC != claim.UTC || jc.Relative != claim.Relative || jc.Problem != claim.Problem {
					t.Errorf("%s: claim %s is %+v in the script, %+v in the engine", c.Payload, claim.Name, jc, claim)
				}
			}
		}
	})

	t.Run("secrets", func(t *testing.T) {
		for i, c := range secrets {
			want, err := jwttool.ParseSecret(c.Text, c.Base64URL)
			js := got.Secrets[i]
			switch {
			case err != nil && js.Error != err.Error():
				t.Errorf("ParseSecret(%q, %v): the script says %q (%q), the engine %q", c.Text, c.Base64URL, js.Value, js.Error, err)
			case err == nil && (js.Error != "" || js.Value != hex.EncodeToString(want)):
				t.Errorf("ParseSecret(%q, %v): the script says %q (%q), the engine %x", c.Text, c.Base64URL, js.Value, js.Error, want)
			}
		}
	})

	t.Run("signing", func(t *testing.T) {
		for i, c := range signs {
			js := got.Signs[i]
			var key any = []byte(c.Key)
			if strings.HasPrefix(c.Alg, "RS") {
				key = keys.rsa
			}
			want, err := jwttool.Sign(c.Alg, []byte(c.Header), []byte(c.Payload), key)
			if i >= firstRefusal {
				if err == nil || js.Error != err.Error() {
					t.Errorf("Sign(%s, %s, %s): the script says %q (%s), the engine %v", c.Alg, c.Header, c.Payload, js.Value, js.Error, err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s: %v", c.Alg, err)
			}
			if js.Error != "" || js.Value != want {
				t.Errorf("Sign(%s, %s, %s): the script writes %q (%s), the engine %q", c.Alg, c.Header, c.Payload, js.Value, js.Error, want)
			}
			if strings.HasPrefix(c.Alg, "HS") {
				token, err := jwttool.Parse(js.Value)
				if err != nil {
					t.Fatal(err)
				}
				if err := jwttool.Verify(token, key); err != nil {
					t.Errorf("the engine does not accept what the script signed with %s: %v", c.Alg, err)
				}
			}
		}
	})

	t.Run("verifying", func(t *testing.T) {
		for i, c := range verifies {
			js := got.Verifies[i]
			if js.State != verifyWant[i] {
				t.Errorf("%d: %.60q with secret %q, key %.50q: the script says %s (%s), want %s", i, c.Token, c.Secret, c.Key, js.State, js.Message, verifyWant[i])
			}
		}
	})

	t.Run("key errors", func(t *testing.T) {
		start := len(verifies) - len(keyErrors) + 1
		for i, key := range keyErrors[1:] {
			js := got.Verifies[start+i]
			_, err := jwttool.ParsePublicKey([]byte(key), "")
			if err == nil {
				// The engine takes it (an oct key is a different case), the script must refuse it.
				continue
			}
			if js.Message != err.Error() {
				t.Errorf("key %.50q: the script says %q, the engine %q", key, js.Message, err)
			}
		}
	})

	t.Run("script keys", func(t *testing.T) {
		if len(got.Generated) != len(generate) {
			t.Fatalf("%d key pairs", len(got.Generated))
		}
		for _, g := range got.Generated {
			if strings.HasPrefix(g.Alg, "HS") {
				if g.Error == "" {
					t.Errorf("%s: the script made a key pair for a shared secret", g.Alg)
				}
				continue
			}
			if g.Error != "" {
				t.Errorf("%s: %s", g.Alg, g.Error)
				continue
			}
			if g.Value.Own != "verified" {
				t.Errorf("%s: the script does not verify its own token: %s", g.Alg, g.Value.Own)
			}
			public, err := jwttool.ParsePublicKey([]byte(g.Value.PublicPem), "")
			if err != nil {
				t.Errorf("%s: %v", g.Alg, err)
				continue
			}
			private, err := jwttool.ParsePrivateKey([]byte(g.Value.PrivatePem))
			if err != nil {
				t.Errorf("%s: %v", g.Alg, err)
				continue
			}
			token, err := jwttool.Parse(g.Value.Token)
			if err != nil {
				t.Errorf("%s: %v", g.Alg, err)
				continue
			}
			if err := jwttool.Verify(token, public); err != nil {
				t.Errorf("%s: the engine does not accept what the script signed: %v", g.Alg, err)
			}
			// The engine signs with the key the script made, for the script to verify.
			if _, err := jwttool.Sign(g.Alg, []byte(strings.ReplaceAll(sampleHeader, "ALG", g.Alg)), []byte("{}"), private); err != nil {
				t.Errorf("%s: the engine cannot sign with the script's private key: %v", g.Alg, err)
			}
			switch k := public.(type) {
			case *rsa.PublicKey:
				if k.N.BitLen() != 2048 || k.E != 65537 {
					t.Errorf("%s: an RSA key of %d bits and exponent %d", g.Alg, k.N.BitLen(), k.E)
				}
			case *ecdsa.PublicKey:
				if want := map[string]string{"ES256": "P-256", "ES384": "P-384", "ES512": "P-521"}[g.Alg]; k.Curve.Params().Name != want {
					t.Errorf("%s: a key on %s", g.Alg, k.Curve.Params().Name)
				}
			}
			if !strings.HasPrefix(g.Value.PrivatePem, "-----BEGIN PRIVATE KEY-----\n") || !strings.HasPrefix(g.Value.PublicPem, "-----BEGIN PUBLIC KEY-----\n") {
				t.Errorf("%s: the PEM text is %q", g.Alg, g.Value.PublicPem)
			}
		}
	})

	t.Run("random secrets and PEM", func(t *testing.T) {
		// 32, 48 and 64 random bytes in Base64URL: 43, 64 and 86 characters.
		if want := []int{43, 64, 86}; !slices.Equal(got.SecretLengths, want) {
			t.Errorf("random secrets are %v characters long, want %v", got.SecretLengths, want)
		}
		block, rest := pem.Decode([]byte(got.PEM))
		if block == nil || block.Type != "TEST" || len(rest) != 0 || len(block.Bytes) != 100 || !strings.HasSuffix(got.PEM, "-----END TEST-----\n") {
			t.Errorf("the PEM text is %q", got.PEM)
		}
		for line := range strings.SplitSeq(got.PEM, "\n") {
			if len(line) > 64 && !strings.HasPrefix(line, "-----") {
				t.Errorf("a PEM line of %d characters", len(line))
			}
		}
	})
}
