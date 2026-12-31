package jwttool

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// jwk is the part of a JSON Web Key (RFC 7517, RFC 7518 section 6) that is
// read here.
type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	D   string `json:"d"`
	N   string `json:"n"`
	E   string `json:"e"`
	P   string `json:"p"`
	Q   string `json:"q"`
	K   string `json:"k"`
}

type jwkSet struct {
	Keys []jwk `json:"keys"`
}

// ParseSecret reads an HMAC secret: the UTF-8 bytes of text, or, when
// base64url is set, the bytes it encodes.
func ParseSecret(text string, base64url bool) ([]byte, error) {
	if !base64url {
		return []byte(text), nil
	}
	cleaned := strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimRight(Clean(text), "="))
	decoded, err := decodeSegment("secret", cleaned)
	if err != nil {
		return nil, errors.New("the secret is not valid Base64URL")
	}
	return decoded, nil
}

func b64Int(name, value string) (*big.Int, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("the key member %q is missing or not Base64URL", name)
	}
	return new(big.Int).SetBytes(raw), nil
}

func curveOf(name string) (elliptic.Curve, error) {
	switch name {
	case "P-256":
		return elliptic.P256(), nil
	case "P-384":
		return elliptic.P384(), nil
	case "P-521":
		return elliptic.P521(), nil
	}
	return nil, fmt.Errorf("unsupported curve %q", name)
}

// publicOf builds the public key a JWK describes.
func (k jwk) public() (any, error) {
	switch k.Kty {
	case "oct":
		return nil, errors.New("a symmetric (oct) key is a secret, not a public key")
	case "RSA":
		n, err := b64Int("n", k.N)
		if err != nil {
			return nil, err
		}
		e, err := b64Int("e", k.E)
		if err != nil {
			return nil, err
		}
		if !e.IsInt64() || e.Int64() < 3 || e.Int64() >= 1<<31 {
			return nil, errors.New("the RSA public exponent is out of range")
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
	case "EC":
		curve, err := curveOf(k.Crv)
		if err != nil {
			return nil, err
		}
		size := (curve.Params().BitSize + 7) / 8
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(x) != size {
			return nil, errors.New(`the key member "x" has the wrong length`)
		}
		y, err := base64.RawURLEncoding.DecodeString(k.Y)
		if err != nil || len(y) != size {
			return nil, errors.New(`the key member "y" has the wrong length`)
		}
		point := append(append([]byte{4}, x...), y...)
		public, err := ecdsa.ParseUncompressedPublicKey(curve, point)
		if err != nil {
			return nil, errors.New("the point is not on the curve")
		}
		return public, nil
	case "OKP":
		if k.Crv != "Ed25519" {
			return nil, fmt.Errorf("unsupported curve %q (only Ed25519)", k.Crv)
		}
		x, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(x) != ed25519.PublicKeySize {
			return nil, errors.New(`the key member "x" has the wrong length`)
		}
		return ed25519.PublicKey(x), nil
	}
	return nil, fmt.Errorf("unsupported key type %q", k.Kty)
}

// private builds the private key a JWK describes, or the secret of an oct key.
func (k jwk) private() (any, error) {
	switch k.Kty {
	case "oct":
		secret, err := base64.RawURLEncoding.DecodeString(k.K)
		if err != nil || len(secret) == 0 {
			return nil, errors.New(`the key member "k" is missing or not Base64URL`)
		}
		return secret, nil
	case "RSA":
		public, err := k.public()
		if err != nil {
			return nil, err
		}
		rsaPublic, _ := public.(*rsa.PublicKey)
		d, err := b64Int("d", k.D)
		if err != nil {
			return nil, errors.New("this RSA key has no private part (d)")
		}
		p, errP := b64Int("p", k.P)
		q, errQ := b64Int("q", k.Q)
		if errP != nil || errQ != nil {
			return nil, errors.New("the RSA key needs its primes (p and q) to be used for signing")
		}
		private := &rsa.PrivateKey{PublicKey: *rsaPublic, D: d, Primes: []*big.Int{p, q}}
		if err := private.Validate(); err != nil {
			return nil, errors.New("the RSA key is not consistent")
		}
		private.Precompute()
		return private, nil
	case "EC":
		curve, err := curveOf(k.Crv)
		if err != nil {
			return nil, err
		}
		d, err := base64.RawURLEncoding.DecodeString(k.D)
		if err != nil || len(d) == 0 {
			return nil, errors.New("this EC key has no private part (d)")
		}
		size := (curve.Params().BitSize + 7) / 8
		if len(d) > size {
			return nil, errors.New(`the key member "d" is too long`)
		}
		d = append(make([]byte, size-len(d)), d...)
		private, err := ecdsa.ParseRawPrivateKey(curve, d)
		if err != nil {
			return nil, errors.New("the EC private key is not valid")
		}
		return private, nil
	case "OKP":
		if k.Crv != "Ed25519" {
			return nil, fmt.Errorf("unsupported curve %q (only Ed25519)", k.Crv)
		}
		seed, err := base64.RawURLEncoding.DecodeString(k.D)
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, errors.New("this Ed25519 key has no private part (d)")
		}
		return ed25519.NewKeyFromSeed(seed), nil
	}
	return nil, fmt.Errorf("unsupported key type %q", k.Kty)
}

// selectJWK reads one key from JWK JSON, or from a JWK Set: the one the kid
// names, or the only one there is.
func selectJWK(data []byte, kid string) (jwk, error) {
	var set jwkSet
	if err := json.Unmarshal(data, &set); err != nil {
		return jwk{}, errors.New("the key is not valid JSON")
	}
	if set.Keys == nil {
		var single jwk
		if err := json.Unmarshal(data, &single); err != nil || single.Kty == "" {
			return jwk{}, errors.New(`the JSON is not a key: it has no "kty"`)
		}
		return single, nil
	}
	for _, key := range set.Keys {
		if kid != "" && key.Kid == kid {
			return key, nil
		}
	}
	switch {
	case len(set.Keys) == 1 && (kid == "" || set.Keys[0].Kid == ""):
		return set.Keys[0], nil
	case kid != "":
		return jwk{}, fmt.Errorf("the key set has no key with kid %q", kid)
	case len(set.Keys) == 0:
		return jwk{}, errors.New("the key set is empty")
	}
	return jwk{}, fmt.Errorf("the key set has %d keys and the token names none by kid", len(set.Keys))
}

func isJSON(data []byte) bool {
	return strings.HasPrefix(strings.TrimSpace(string(data)), "{")
}

// ParsePublicKey reads a key to verify with: a PEM "PUBLIC KEY" (PKIX) or
// "RSA PUBLIC KEY" (PKCS #1), or a JWK, or a JWK Set from
// which kid selects. The result is *rsa.PublicKey, *ecdsa.PublicKey or
// ed25519.PublicKey. For an HMAC secret use ParseSecret.
func ParsePublicKey(data []byte, kid string) (any, error) {
	if isJSON(data) {
		key, err := selectJWK(data, kid)
		if err != nil {
			return nil, err
		}
		return key.public()
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("the key is neither PEM (-----BEGIN PUBLIC KEY-----) nor a JWK")
	}
	switch block.Type {
	case "PUBLIC KEY":
		key, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, errors.New("the PUBLIC KEY block is not a valid key")
		}
		return key, nil
	case "RSA PUBLIC KEY":
		key, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, errors.New("the RSA PUBLIC KEY block is not a valid key")
		}
		return key, nil
	case "PRIVATE KEY", "RSA PRIVATE KEY", "EC PRIVATE KEY":
		return nil, errors.New("this is a private key; paste the public key to verify with")
	}
	return nil, fmt.Errorf("unsupported PEM block %q", block.Type)
}

// ParsePrivateKey reads a key to sign with: a PEM "PRIVATE KEY" (PKCS #8),
// "RSA PRIVATE KEY" (PKCS #1) or "EC PRIVATE KEY" (SEC 1), or a private JWK.
// The result is *rsa.PrivateKey, *ecdsa.PrivateKey, ed25519.PrivateKey or,
// for an oct JWK, the secret as []byte.
func ParsePrivateKey(data []byte) (any, error) {
	if isJSON(data) {
		key, err := selectJWK(data, "")
		if err != nil {
			return nil, err
		}
		return key.private()
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("the key is neither PEM (-----BEGIN PRIVATE KEY-----) nor a JWK")
	}
	switch block.Type {
	case "PRIVATE KEY":
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("the PRIVATE KEY block is not a valid PKCS #8 key")
		}
		return key, nil
	case "RSA PRIVATE KEY":
		key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("the RSA PRIVATE KEY block is not a valid key")
		}
		return key, nil
	case "EC PRIVATE KEY":
		key, err := x509.ParseECPrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("the EC PRIVATE KEY block is not a valid key")
		}
		return key, nil
	case "PUBLIC KEY", "RSA PUBLIC KEY":
		return nil, errors.New("this is a public key; signing needs the private key")
	}
	return nil, fmt.Errorf("unsupported PEM block %q", block.Type)
}
