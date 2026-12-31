package envelope

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Legacy v1 payloads were written by the first LibreUtils release. A payload is
// the standard Base64 encoding of a JSON object:
//
//	{"v":1,"alg":"AES-256-GCM","salt":"<b64>","iv":"<b64>","data":"<b64>",
//	 "iter":100000,"filename":"photo.jpg","mimeType":"image/jpeg"}
//
// The key is PBKDF2-HMAC-SHA256(password, salt, iter) truncated to the AES key
// size named by alg, the cipher is AES-GCM with no additional authenticated
// data, and data is ciphertext followed by the 16-byte tag. filename and
// mimeType are optional and are not authenticated.
//
// Only decryption is supported: new data is always written as LUE1.
const (
	// LegacyMinIterations and LegacyMaxIterations bound the PBKDF2 count read
	// from a legacy payload. The original tool allowed any positive count, so
	// the floor is 1; the ceiling stops a crafted payload from hanging the CPU.
	LegacyMinIterations = 1
	LegacyMaxIterations = 10_000_000

	legacyMinSalt  = 8
	legacyMaxSalt  = 64
	legacyMinNonce = 1
	legacyMaxNonce = 64
)

var (
	// ErrLegacyUnsupportedCipher is returned for a legacy payload encrypted
	// with a cipher this build cannot decrypt.
	ErrLegacyUnsupportedCipher = errors.New("unsupported legacy cipher")
)

// LegacyResult is the outcome of decrypting a legacy v1 payload.
type LegacyResult struct {
	// Plaintext is the decrypted content.
	Plaintext []byte
	// Algorithm is the cipher named in the payload, such as "AES-192-GCM".
	Algorithm string
	// Iterations is the PBKDF2 count the payload was written with.
	Iterations int
	// Filename and MIMEType are the optional, unauthenticated hints stored
	// when a file was encrypted. Filename is reduced to a bare file name.
	Filename string
	MIMEType string
}

// IsLegacyV1 reports whether encoded looks like a legacy v1 payload: Base64
// text whose decoded form starts a JSON object. It is a cheap sniff used to
// pick a decryption path, not a validation.
func IsLegacyV1(encoded []byte) bool {
	head := stripASCIISpace(string(encoded[:min(len(encoded), 128)]))
	head = head[:len(head)&^3] // whole Base64 quanta only
	raw, err := base64.StdEncoding.DecodeString(head)
	if err != nil {
		return false
	}
	raw = bytes.TrimLeft(raw, " \t\r\n")
	return len(raw) > 0 && raw[0] == '{'
}

// DecryptLegacyV1 decrypts a legacy v1 payload.
//
// It rejects anything that is not a version 1 payload, iteration counts
// outside [LegacyMinIterations, LegacyMaxIterations], salts outside 8..64
// bytes and ciphers other than AES-128/192/256-GCM. A wrong password or a
// modified payload returns ErrAuthFailed.
func DecryptLegacyV1(encoded, password string) (*LegacyResult, error) {
	if password == "" {
		return nil, ErrEmptyPassword
	}
	raw, err := decodeLegacyBase64(encoded)
	if err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("%w: payload is not valid Base64", ErrInvalidEnvelope)
	}

	p, ok := parseLegacyPayload(raw)
	if !ok {
		return nil, fmt.Errorf("%w: payload is not a legacy v1 JSON object", ErrInvalidEnvelope)
	}
	if !p.hasVersion || p.version != 1 {
		return nil, fmt.Errorf("%w: not a legacy version 1 payload", ErrUnsupportedHeader)
	}

	keyLen, err := legacyKeyLen(p.alg)
	if err != nil {
		return nil, err
	}
	if !p.hasIter || p.iter < LegacyMinIterations || p.iter > LegacyMaxIterations {
		return nil, fmt.Errorf("%w: iteration count outside [%d, %d]", ErrInvalidEnvelope, LegacyMinIterations, LegacyMaxIterations)
	}

	salt, err := decodeStdBase64(p.salt)
	if err != nil || len(salt) < legacyMinSalt || len(salt) > legacyMaxSalt {
		return nil, fmt.Errorf("%w: salt must be %d to %d bytes", ErrInvalidEnvelope, legacyMinSalt, legacyMaxSalt)
	}
	nonce, err := decodeStdBase64(p.iv)
	if err != nil || len(nonce) < legacyMinNonce || len(nonce) > legacyMaxNonce {
		return nil, fmt.Errorf("%w: IV must be %d to %d bytes", ErrInvalidEnvelope, legacyMinNonce, legacyMaxNonce)
	}
	ciphertext, err := decodeStdBase64(p.data)
	if err != nil || len(ciphertext) < tagSize {
		return nil, fmt.Errorf("%w: ciphertext is missing or truncated", ErrInvalidEnvelope)
	}
	// These three were the last things needed from the JSON text, which for
	// a large file is hundreds of megabytes, and they are parts of it: as
	// long as they are referred to, it cannot be freed. Letting go of them
	// here, before the key is derived, keeps the peak memory use down; so
	// does decrypting in place below.
	p.salt, p.iv, p.data = nil, nil, nil

	gcm, err := newGCM(password, salt, p.iter, keyLen, len(nonce))
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(ciphertext[:0], nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrAuthFailed
	}
	return &LegacyResult{
		Plaintext:  plaintext,
		Algorithm:  p.alg,
		Iterations: p.iter,
		Filename:   safeLegacyFilename(p.filename),
		MIMEType:   safeLegacyMIMEType(p.mimeType),
	}, nil
}

func legacyKeyLen(alg string) (int, error) {
	switch alg {
	case "AES-128-GCM":
		return 16, nil
	case "AES-192-GCM":
		return 24, nil
	case "AES-256-GCM":
		return 32, nil
	case "ChaCha20-Poly1305":
		return 0, fmt.Errorf("%w: ChaCha20-Poly1305 payloads cannot be decrypted here; only AES-128/192/256-GCM legacy payloads are supported", ErrLegacyUnsupportedCipher)
	default:
		return 0, fmt.Errorf("%w: %q", ErrLegacyUnsupportedCipher, alg)
	}
}

// decodeLegacyBase64 decodes standard Base64, ignoring the ASCII whitespace
// that editors, e-mail clients and copy and paste introduce.
func decodeLegacyBase64(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(stripASCIISpace(s))
}

// decodeStdBase64 decodes one of the Base64 fields of a payload.
func decodeStdBase64(text []byte) ([]byte, error) {
	out := make([]byte, base64.StdEncoding.DecodedLen(len(text)))
	n, err := base64.StdEncoding.Decode(out, text)
	return out[:n], err
}

func stripASCIISpace(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		}
		return r
	}, s)
}

// safeLegacyFilename reduces the unauthenticated filename hint to a bare,
// printable file name so it can never carry a path or control characters into
// a download prompt.
func safeLegacyFilename(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0:
			return -1 // C0, DEL and C1 control characters
		case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0x200e, r == 0x200f, r == 0x061c:
			return -1 // bidirectional overrides that can disguise an extension
		case r == '\ufffd':
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	name = strings.TrimSpace(name)
	if name == "." || name == ".." {
		return ""
	}
	if len(name) > 255 {
		name = strings.ToValidUTF8(name[:255], "")
	}
	return name
}

// safeLegacyMIMEType keeps the MIME hint only when it is a plain type/subtype.
func safeLegacyMIMEType(mime string) string {
	mime = strings.TrimSpace(mime)
	if len(mime) == 0 || len(mime) > 127 {
		return ""
	}
	slash := false
	for i := 0; i < len(mime); i++ {
		c := mime[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '+', c == '-', c == '_':
		case c == '/' && !slash && i > 0 && i < len(mime)-1:
			slash = true
		default:
			return ""
		}
	}
	if !slash {
		return ""
	}
	return mime
}
