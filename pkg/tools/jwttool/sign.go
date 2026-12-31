package jwttool

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/asn1"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
)

type family int

const (
	familyHMAC family = iota
	familyRSA
	familyPSS
	familyECDSA
	familyEdDSA
)

type spec struct {
	family family
	hash   crypto.Hash
	curve  elliptic.Curve
	// size is the length in bytes of one half of an ECDSA signature.
	size int
}

var specs = map[string]spec{
	"HS256": {family: familyHMAC, hash: crypto.SHA256},
	"HS384": {family: familyHMAC, hash: crypto.SHA384},
	"HS512": {family: familyHMAC, hash: crypto.SHA512},
	"RS256": {family: familyRSA, hash: crypto.SHA256},
	"RS384": {family: familyRSA, hash: crypto.SHA384},
	"RS512": {family: familyRSA, hash: crypto.SHA512},
	"PS256": {family: familyPSS, hash: crypto.SHA256},
	"PS384": {family: familyPSS, hash: crypto.SHA384},
	"PS512": {family: familyPSS, hash: crypto.SHA512},
	"ES256": {family: familyECDSA, hash: crypto.SHA256, curve: elliptic.P256(), size: 32},
	"ES384": {family: familyECDSA, hash: crypto.SHA384, curve: elliptic.P384(), size: 48},
	"ES512": {family: familyECDSA, hash: crypto.SHA512, curve: elliptic.P521(), size: 66},
	"EdDSA": {family: familyEdDSA},
}

// Algorithms lists every algorithm that can be verified and signed.
func Algorithms() []string {
	names := make([]string, 0, len(specs))
	for name := range specs {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func digest(hash crypto.Hash, data []byte) []byte {
	switch hash {
	case crypto.SHA384:
		sum := sha512.Sum384(data)
		return sum[:]
	case crypto.SHA512:
		sum := sha512.Sum512(data)
		return sum[:]
	default:
		sum := sha256.Sum256(data)
		return sum[:]
	}
}

// lookup finds the spec of alg, refusing "none" with its own error.
func lookup(alg string) (spec, error) {
	if IsNone(alg) {
		return spec{}, ErrAlgNone
	}
	if alg == "" {
		return spec{}, errors.New("the header has no alg, so the algorithm is unknown")
	}
	found, ok := specs[alg]
	if !ok {
		return spec{}, fmt.Errorf("%w: %q", ErrUnsupportedAlgorithm, alg)
	}
	return found, nil
}

func mismatch(alg, want string) error {
	return fmt.Errorf("%w: %s needs %s", ErrKeyMismatch, alg, want)
}

// hmacSum computes the HMAC of data under secret.
func hmacSum(hash crypto.Hash, secret, data []byte) []byte {
	mac := hmac.New(hash.New, secret)
	mac.Write(data)
	return mac.Sum(nil)
}

// Verify checks the signature of token against key, which depends on the
// algorithm of the header: []byte for HS256, HS384 and HS512, *rsa.PublicKey
// for RS and PS, *ecdsa.PublicKey for ES and ed25519.PublicKey for EdDSA. A key
// of any other kind is refused, so a public key can never be used as an HMAC
// secret, and alg "none" is never accepted. It returns nil only when the
// signature is valid.
func Verify(token *Token, key any) error {
	s, err := lookup(token.Algorithm)
	if err != nil {
		return err
	}
	if token.Critical {
		return ErrCritical
	}
	input := []byte(token.SigningInput())
	signature := token.SignatureBytes
	switch s.family {
	case familyHMAC:
		secret, ok := key.([]byte)
		if !ok {
			return mismatch(token.Algorithm, "a secret")
		}
		if len(secret) == 0 {
			return ErrNoKey
		}
		if !hmac.Equal(signature, hmacSum(s.hash, secret, input)) {
			return ErrInvalidSignature
		}
		return nil
	case familyRSA, familyPSS:
		public, ok := key.(*rsa.PublicKey)
		if !ok {
			return mismatch(token.Algorithm, "an RSA public key")
		}
		var verr error
		if s.family == familyRSA {
			verr = rsa.VerifyPKCS1v15(public, s.hash, digest(s.hash, input), signature)
		} else {
			verr = rsa.VerifyPSS(public, s.hash, digest(s.hash, input), signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
		}
		if verr != nil {
			return ErrInvalidSignature
		}
		return nil
	case familyECDSA:
		public, ok := key.(*ecdsa.PublicKey)
		if !ok {
			return mismatch(token.Algorithm, "an EC public key")
		}
		if public.Curve != s.curve {
			return mismatch(token.Algorithm, "a key on curve "+s.curve.Params().Name)
		}
		if len(signature) != 2*s.size {
			return ErrInvalidSignature
		}
		der, err := asn1.Marshal(struct{ R, S *big.Int }{
			new(big.Int).SetBytes(signature[:s.size]), new(big.Int).SetBytes(signature[s.size:]),
		})
		if err != nil || !ecdsa.VerifyASN1(public, digest(s.hash, input), der) {
			return ErrInvalidSignature
		}
		return nil
	default:
		public, ok := key.(ed25519.PublicKey)
		if !ok {
			return mismatch(token.Algorithm, "an Ed25519 public key")
		}
		if len(public) != ed25519.PublicKeySize || !ed25519.Verify(public, input, signature) {
			return ErrInvalidSignature
		}
		return nil
	}
}

// Sign writes a token: header and payload are compacted and encoded, and the
// signature is made with key, of the kinds Verify takes in their private form
// ([]byte, *rsa.PrivateKey, *ecdsa.PrivateKey, ed25519.PrivateKey). The alg of
// the header has to be alg, so that what is signed is what the header says.
func Sign(alg string, headerJSON, payloadJSON []byte, key any) (string, error) {
	s, err := lookup(alg)
	if err != nil {
		return "", err
	}
	header, err := decodeObject("header", headerJSON)
	if err != nil {
		return "", err
	}
	if _, err := decodeObject("payload", payloadJSON); err != nil {
		return "", err
	}
	var headerAlg string
	if raw, ok := header["alg"]; !ok || json.Unmarshal(raw, &headerAlg) != nil || headerAlg != alg {
		return "", fmt.Errorf("the alg of the header must be %q to sign with %s", alg, alg)
	}
	if _, critical := header["crit"]; critical {
		return "", ErrCritical
	}
	compactHeader, err := Compact(headerJSON)
	if err != nil {
		return "", err
	}
	compactPayload, err := Compact(payloadJSON)
	if err != nil {
		return "", err
	}
	input := Encode([]byte(compactHeader)) + "." + Encode([]byte(compactPayload))

	var signature []byte
	switch s.family {
	case familyHMAC:
		secret, ok := key.([]byte)
		if !ok {
			return "", mismatch(alg, "a secret")
		}
		if len(secret) == 0 {
			return "", errors.New("enter a secret to sign with")
		}
		signature = hmacSum(s.hash, secret, []byte(input))
	case familyRSA, familyPSS:
		private, ok := key.(*rsa.PrivateKey)
		if !ok {
			return "", mismatch(alg, "an RSA private key")
		}
		sum := digest(s.hash, []byte(input))
		if s.family == familyRSA {
			signature, err = rsa.SignPKCS1v15(rand.Reader, private, s.hash, sum)
		} else {
			signature, err = rsa.SignPSS(rand.Reader, private, s.hash, sum, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
		}
		if err != nil {
			return "", err
		}
	case familyECDSA:
		private, ok := key.(*ecdsa.PrivateKey)
		if !ok {
			return "", mismatch(alg, "an EC private key")
		}
		if private.Curve != s.curve {
			return "", mismatch(alg, "a key on curve "+s.curve.Params().Name)
		}
		der, err := ecdsa.SignASN1(rand.Reader, private, digest(s.hash, []byte(input)))
		if err != nil {
			return "", err
		}
		var parts struct{ R, S *big.Int }
		if rest, err := asn1.Unmarshal(der, &parts); err != nil || len(rest) != 0 {
			return "", errors.New("the signature could not be encoded")
		}
		signature = make([]byte, 2*s.size)
		parts.R.FillBytes(signature[:s.size])
		parts.S.FillBytes(signature[s.size:])
	default:
		private, ok := key.(ed25519.PrivateKey)
		if !ok || len(private) != ed25519.PrivateKeySize {
			return "", mismatch(alg, "an Ed25519 private key")
		}
		signature = ed25519.Sign(private, []byte(input))
	}
	return input + "." + Encode(signature), nil
}
