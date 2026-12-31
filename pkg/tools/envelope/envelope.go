// Package envelope implements LibreUtils password-based authenticated
// encryption: the versioned binary "LUE1" envelope, plus decrypt-only support
// for the legacy v1 JSON payloads produced by earlier releases.
//
// The package is named envelope rather than crypto so that it never shadows
// the standard library crypto packages it is built on. It is pure Go with no
// syscall/js and no external modules.
package envelope

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const (
	// Magic identifies a LibreUtils v1 binary envelope.
	Magic = "LUE1"
	// Version is the current binary envelope format version.
	Version byte = 1
	// KDFPBKDF2SHA256 identifies PBKDF2-HMAC-SHA256 key derivation.
	KDFPBKDF2SHA256 byte = 1

	// DefaultIterations is the PBKDF2-HMAC-SHA256 work factor used for new
	// envelopes (the OWASP recommendation). The count is stored in the
	// header, so envelopes written with an older default still decrypt.
	DefaultIterations uint32 = 600_000
	// MinIterations is the minimum accepted PBKDF2 iteration count. It stops
	// a crafted header from downgrading key stretching to a trivial cost.
	MinIterations uint32 = 10_000
	// MaxIterations caps PBKDF2 iterations so a crafted header cannot pin
	// the CPU for hours.
	MaxIterations uint32 = 5_000_000

	saltSize  = 16
	nonceSize = 12
	keySize   = 32
	tagSize   = 16

	// HeaderSize is the length of the authenticated envelope header.
	HeaderSize = 4 + 1 + 1 + 4 + saltSize + nonceSize // 38 bytes
	// Overhead is how many bytes an envelope adds to its plaintext.
	Overhead = HeaderSize + tagSize
)

var (
	// ErrEmptyPassword is returned when no password is supplied.
	ErrEmptyPassword = errors.New("password must not be empty")
	// ErrInvalidEnvelope is returned for input that is not a well-formed envelope.
	ErrInvalidEnvelope = errors.New("invalid encrypted envelope")
	// ErrUnsupportedHeader is returned for an unknown envelope version or KDF.
	ErrUnsupportedHeader = errors.New("unsupported envelope version or KDF")
	// ErrAuthFailed is returned when authentication fails: the password is
	// wrong or the data was modified.
	ErrAuthFailed = errors.New("decryption failed: wrong password or tampered data")
)

// Encrypt encrypts plaintext with AES-256-GCM using a key derived from password
// via PBKDF2-HMAC-SHA256 with DefaultIterations.
func Encrypt(plaintext []byte, password string) ([]byte, error) {
	return EncryptWithIterations(plaintext, password, DefaultIterations)
}

// EncryptWithIterations encrypts plaintext into a versioned binary envelope:
//
//	[0:4]   Magic ("LUE1")
//	[4]     Version (0x01)
//	[5]     KDF ID (0x01 = PBKDF2-HMAC-SHA256)
//	[6:10]  Iterations (uint32 big-endian)
//	[10:26] Salt (16 bytes random)
//	[26:38] Nonce (12 bytes random)
//	[38:]   AES-256-GCM ciphertext || 16-byte authentication tag
//
// The whole 38-byte header is bound as additional authenticated data, so the
// iteration count, salt and nonce cannot be altered without detection.
func EncryptWithIterations(plaintext []byte, password string, iterations uint32) ([]byte, error) {
	if password == "" {
		return nil, ErrEmptyPassword
	}
	if iterations < MinIterations || iterations > MaxIterations {
		return nil, fmt.Errorf("iterations %d out of allowed range [%d, %d]", iterations, MinIterations, MaxIterations)
	}

	header := make([]byte, HeaderSize)
	copy(header[0:4], Magic)
	header[4] = Version
	header[5] = KDFPBKDF2SHA256
	binary.BigEndian.PutUint32(header[6:10], iterations)

	// crypto/rand.Read never returns an error: it aborts the program if the
	// operating system cannot supply randomness.
	salt := header[10 : 10+saltSize]
	rand.Read(salt)
	nonce := header[10+saltSize : HeaderSize]
	rand.Read(nonce)

	gcm, err := newGCM(password, salt, int(iterations), keySize, nonceSize)
	if err != nil {
		return nil, err
	}

	out := make([]byte, HeaderSize, HeaderSize+len(plaintext)+gcm.Overhead())
	copy(out, header)
	return gcm.Seal(out, nonce, plaintext, header), nil
}

// Decrypt validates the binary envelope, derives the AES-256 key, and decrypts.
func Decrypt(envelope []byte, password string) ([]byte, error) {
	if password == "" {
		return nil, ErrEmptyPassword
	}
	if len(envelope) < Overhead {
		return nil, ErrInvalidEnvelope
	}
	if string(envelope[0:4]) != Magic {
		return nil, ErrInvalidEnvelope
	}
	if envelope[4] != Version || envelope[5] != KDFPBKDF2SHA256 {
		return nil, ErrUnsupportedHeader
	}

	iterations := binary.BigEndian.Uint32(envelope[6:10])
	if iterations < MinIterations || iterations > MaxIterations {
		return nil, fmt.Errorf("%w: iteration count %d outside [%d, %d]", ErrInvalidEnvelope, iterations, MinIterations, MaxIterations)
	}

	header := envelope[:HeaderSize]
	salt := envelope[10 : 10+saltSize]
	nonce := envelope[10+saltSize : HeaderSize]
	ciphertext := envelope[HeaderSize:]

	gcm, err := newGCM(password, salt, int(iterations), keySize, nonceSize)
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, header)
	if err != nil {
		return nil, ErrAuthFailed
	}
	return plaintext, nil
}

// newGCM derives an AES key of keyLen bytes with PBKDF2-HMAC-SHA256 and wraps
// it in GCM using the given nonce length.
func newGCM(password string, salt []byte, iterations, keyLen, nonceLen int) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, keyLen)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("init AES: %w", err)
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, nonceLen)
	if err != nil {
		return nil, fmt.Errorf("init GCM: %w", err)
	}
	return gcm, nil
}

// IsEnvelope reports whether data starts with the LUE1 envelope magic.
func IsEnvelope(data []byte) bool {
	return len(data) >= len(Magic) && string(data[:len(Magic)]) == Magic
}

// EncryptText encrypts UTF-8 text and returns a standard Base64 encoded envelope.
func EncryptText(plaintext, password string) (string, error) {
	env, err := Encrypt([]byte(plaintext), password)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(env), nil
}

// DecryptText decodes a Base64 envelope and returns the decrypted UTF-8 text.
// Surrounding whitespace, such as the trailing newline left by a copy and
// paste, is ignored.
func DecryptText(encoded, password string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", fmt.Errorf("%w: invalid base64", ErrInvalidEnvelope)
	}
	plain, err := Decrypt(raw, password)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
