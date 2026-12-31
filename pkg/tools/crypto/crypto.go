package crypto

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
	"io"
)

const (
	// EnvelopeMagic identifies a LibreUtils v1 encrypted envelope.
	EnvelopeMagic = "LUE1"
	// EnvelopeVersion is the current binary envelope format version.
	EnvelopeVersion byte = 1
	// KDFPBKDF2SHA256 identifies PBKDF2-HMAC-SHA256 key derivation.
	KDFPBKDF2SHA256 byte = 1

	// DefaultIterations is the default PBKDF2-HMAC-SHA256 iteration count.
	DefaultIterations uint32 = 310000
	// MinIterations is the minimum allowed PBKDF2 iteration count.
	MinIterations uint32 = 10000
	// MaxIterations caps PBKDF2 iterations to prevent DoS from crafted headers.
	MaxIterations uint32 = 5000000

	saltSize   = 16
	nonceSize  = 12
	keySize    = 32
	headerSize = 4 + 1 + 1 + 4 + saltSize + nonceSize // 38 bytes
)

var (
	ErrEmptyPassword     = errors.New("password must not be empty")
	ErrInvalidEnvelope   = errors.New("invalid encrypted envelope")
	ErrUnsupportedHeader = errors.New("unsupported envelope version or KDF")
	ErrAuthFailed        = errors.New("decryption failed: wrong password or tampered data")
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
//	[38:]   AES-256-GCM ciphertext || 16-byte authentication tag (header bound as AAD)
func EncryptWithIterations(plaintext []byte, password string, iterations uint32) ([]byte, error) {
	if password == "" {
		return nil, ErrEmptyPassword
	}
	if iterations < MinIterations || iterations > MaxIterations {
		return nil, fmt.Errorf("iterations %d out of allowed range [%d, %d]", iterations, MinIterations, MaxIterations)
	}

	header := make([]byte, headerSize)
	copy(header[0:4], EnvelopeMagic)
	header[4] = EnvelopeVersion
	header[5] = KDFPBKDF2SHA256
	binary.BigEndian.PutUint32(header[6:10], iterations)

	salt := header[10 : 10+saltSize]
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	nonce := header[10+saltSize : headerSize]
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}

	key, err := pbkdf2.Key(sha256.New, password, salt, int(iterations), keySize)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	out := make([]byte, headerSize, headerSize+len(plaintext)+gcm.Overhead())
	copy(out, header)
	out = gcm.Seal(out, nonce, plaintext, header)
	return out, nil
}

// Decrypt validates the binary envelope, derives the AES-256 key, and decrypts.
func Decrypt(envelope []byte, password string) ([]byte, error) {
	if password == "" {
		return nil, ErrEmptyPassword
	}
	if len(envelope) < headerSize+16 {
		return nil, ErrInvalidEnvelope
	}
	if string(envelope[0:4]) != EnvelopeMagic {
		return nil, ErrInvalidEnvelope
	}
	if envelope[4] != EnvelopeVersion || envelope[5] != KDFPBKDF2SHA256 {
		return nil, ErrUnsupportedHeader
	}

	iterations := binary.BigEndian.Uint32(envelope[6:10])
	if iterations < MinIterations || iterations > MaxIterations {
		return nil, ErrInvalidEnvelope
	}

	header := envelope[:headerSize]
	salt := envelope[10 : 10+saltSize]
	nonce := envelope[10+saltSize : headerSize]
	ciphertext := envelope[headerSize:]

	key, err := pbkdf2.Key(sha256.New, password, salt, int(iterations), keySize)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext, err := gcm.Open(nil, nonce, ciphertext, header)
	if err != nil {
		return nil, ErrAuthFailed
	}
	return plaintext, nil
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
func DecryptText(encoded, password string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("%w: invalid base64", ErrInvalidEnvelope)
	}
	plain, err := Decrypt(raw, password)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
