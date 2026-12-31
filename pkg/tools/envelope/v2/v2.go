// Package envelopev2 implements LibreUtils LUE2 multi-AEAD authenticated
// encryption, Argon2id/PBKDF2/scrypt/HKDF key derivation, raw symmetric keys,
// keyfiles, detached Raw + IV mode, and auto-detected decryption across LUE2,
// LUE1, and legacy v1 payloads.
//
// It lives in a subpackage of pkg/tools/envelope so that pkg/tools/envelope
// and all host/site packages remain free of golang.org/x/crypto while
// cmd/wasm/crypto-hash compiles the full v2 engine.
package envelopev2

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/scrypt"

	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
)

const (
	v2FlagMask        byte = envelope.FlagIsFile | envelope.FlagHasAAD
	v2FixedHeaderSize      = 10

	saltSize              = 16
	nonceSize             = 12
	tagSize               = 16
	armorLineWidth        = 64
	keyfileHKDFInfoPrefix = "libreutils-lue2-keyfile-v1:"
)

// CipherID identifies an AEAD cipher supported by LUE2 and Raw mode.
type CipherID byte

const (
	CipherAES256GCM         CipherID = 1
	CipherXChaCha20Poly1305 CipherID = 2
	CipherChaCha20Poly1305  CipherID = 3
	CipherAES192GCM         CipherID = 4
	CipherAES128GCM         CipherID = 5
)

// Ciphers returns all supported AEAD ciphers in display order.
func Ciphers() []CipherID {
	return []CipherID{
		CipherAES256GCM,
		CipherXChaCha20Poly1305,
		CipherChaCha20Poly1305,
		CipherAES192GCM,
		CipherAES128GCM,
	}
}

// Valid reports whether c is a supported AEAD cipher.
func (c CipherID) Valid() bool {
	return c >= CipherAES256GCM && c <= CipherAES128GCM
}

// Slug returns the machine-readable identifier for c.
func (c CipherID) Slug() string {
	switch c {
	case CipherAES256GCM:
		return "aes-256-gcm"
	case CipherXChaCha20Poly1305:
		return "xchacha20-poly1305"
	case CipherChaCha20Poly1305:
		return "chacha20-poly1305"
	case CipherAES192GCM:
		return "aes-192-gcm"
	case CipherAES128GCM:
		return "aes-128-gcm"
	default:
		return ""
	}
}

// Label returns the human-readable name of c.
func (c CipherID) Label() string {
	switch c {
	case CipherAES256GCM:
		return "AES-256-GCM"
	case CipherXChaCha20Poly1305:
		return "XChaCha20-Poly1305"
	case CipherChaCha20Poly1305:
		return "ChaCha20-Poly1305"
	case CipherAES192GCM:
		return "AES-192-GCM"
	case CipherAES128GCM:
		return "AES-128-GCM"
	default:
		return "Unknown"
	}
}

// KeySize returns the symmetric key length in bytes required by c.
func (c CipherID) KeySize() int {
	switch c {
	case CipherAES256GCM, CipherXChaCha20Poly1305, CipherChaCha20Poly1305:
		return 32
	case CipherAES192GCM:
		return 24
	case CipherAES128GCM:
		return 16
	default:
		return 0
	}
}

// NonceSize returns the nonce length in bytes required by c.
func (c CipherID) NonceSize() int {
	switch c {
	case CipherXChaCha20Poly1305:
		return chacha20poly1305.NonceSizeX
	case CipherAES256GCM, CipherChaCha20Poly1305, CipherAES192GCM, CipherAES128GCM:
		return nonceSize
	default:
		return 0
	}
}

// ParseCipher resolves a cipher slug or display label to its CipherID.
func ParseCipher(name string) (CipherID, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "aes-256-gcm":
		return CipherAES256GCM, nil
	case "xchacha20-poly1305":
		return CipherXChaCha20Poly1305, nil
	case "chacha20-poly1305":
		return CipherChaCha20Poly1305, nil
	case "aes-192-gcm":
		return CipherAES192GCM, nil
	case "aes-128-gcm":
		return CipherAES128GCM, nil
	default:
		return 0, fmt.Errorf("%w: %q", ErrInvalidCipher, name)
	}
}

// KeyMode identifies how the symmetric encryption key was sourced.
type KeyMode byte

const (
	KeyModePassword      KeyMode = 1
	KeyModeRaw           KeyMode = 2
	KeyModeKeyfileHKDF   KeyMode = 3
	KeyModeKeyfileDirect KeyMode = 4
)

// Valid reports whether m is a supported key mode.
func (m KeyMode) Valid() bool {
	return m >= KeyModePassword && m <= KeyModeKeyfileDirect
}

// Slug returns the machine-readable name of m.
func (m KeyMode) Slug() string {
	switch m {
	case KeyModePassword:
		return "password"
	case KeyModeRaw:
		return "raw"
	case KeyModeKeyfileHKDF:
		return "keyfile-hkdf"
	case KeyModeKeyfileDirect:
		return "keyfile-direct"
	default:
		return ""
	}
}

// Label returns a human-readable description of m.
func (m KeyMode) Label() string {
	switch m {
	case KeyModePassword:
		return "Password"
	case KeyModeRaw:
		return "Raw key"
	case KeyModeKeyfileHKDF:
		return "Keyfile (HKDF-SHA256)"
	case KeyModeKeyfileDirect:
		return "Keyfile (direct)"
	default:
		return "Unknown"
	}
}

// ParseKeyMode resolves a UI/API key source name to its KeyMode.
// "keyfile" maps to KeyModeKeyfileHKDF as a sentinel; EncryptV2 automatically
// selects KeyModeKeyfileDirect when the keyfile matches the cipher key size.
func ParseKeyMode(name string) (KeyMode, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "password":
		return KeyModePassword, nil
	case "raw", "raw-key":
		return KeyModeRaw, nil
	case "keyfile", "keyfile-hkdf":
		return KeyModeKeyfileHKDF, nil
	case "keyfile-direct":
		return KeyModeKeyfileDirect, nil
	default:
		return 0, fmt.Errorf("%w: unknown key mode %q", ErrInvalidKey, name)
	}
}

// KDFID identifies the key derivation function recorded in a LUE2 header.
type KDFID byte

const (
	KDFNone           KDFID = 0
	KDFArgon2id       KDFID = 1
	KDFPBKDF2SHA256V2 KDFID = 2
	KDFPBKDF2SHA512   KDFID = 3
	KDFScrypt         KDFID = 4
	KDFHKDFSHA256     KDFID = 5
)

// PasswordKDFs returns the password-based KDFs in display order.
func PasswordKDFs() []KDFID {
	return []KDFID{
		KDFArgon2id,
		KDFPBKDF2SHA256V2,
		KDFPBKDF2SHA512,
		KDFScrypt,
	}
}

// Valid reports whether k is a known KDF identifier.
func (k KDFID) Valid() bool {
	return k <= KDFHKDFSHA256
}

// Slug returns the machine-readable name of k.
func (k KDFID) Slug() string {
	switch k {
	case KDFNone:
		return "none"
	case KDFArgon2id:
		return "argon2id"
	case KDFPBKDF2SHA256V2:
		return "pbkdf2-sha256"
	case KDFPBKDF2SHA512:
		return "pbkdf2-sha512"
	case KDFScrypt:
		return "scrypt"
	case KDFHKDFSHA256:
		return "hkdf-sha256"
	default:
		return ""
	}
}

// Label returns the human-readable name of k.
func (k KDFID) Label() string {
	switch k {
	case KDFNone:
		return "None"
	case KDFArgon2id:
		return "Argon2id"
	case KDFPBKDF2SHA256V2:
		return "PBKDF2-HMAC-SHA256"
	case KDFPBKDF2SHA512:
		return "PBKDF2-HMAC-SHA512"
	case KDFScrypt:
		return "scrypt"
	case KDFHKDFSHA256:
		return "HKDF-SHA256"
	default:
		return "Unknown"
	}
}

// ParseKDF resolves a KDF slug or label to its KDFID.
func ParseKDF(name string) (KDFID, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "argon2id":
		return KDFArgon2id, nil
	case "pbkdf2-sha256", "pbkdf2-hmac-sha256":
		return KDFPBKDF2SHA256V2, nil
	case "pbkdf2-sha512", "pbkdf2-hmac-sha512":
		return KDFPBKDF2SHA512, nil
	case "scrypt":
		return KDFScrypt, nil
	case "none":
		return KDFNone, nil
	case "hkdf-sha256":
		return KDFHKDFSHA256, nil
	default:
		return 0, fmt.Errorf("%w: %q", ErrInvalidKDF, name)
	}
}

// KeyFormat names a text encoding for raw symmetric keys and nonces.
type KeyFormat string

const (
	KeyFormatHex       KeyFormat = "hex"
	KeyFormatBase64    KeyFormat = "base64"
	KeyFormatBase64URL KeyFormat = "base64url"
)

// OutputFormat names a text output encoding for encrypted payloads.
type OutputFormat string

const (
	OutputBase64    OutputFormat = "base64"
	OutputArmor     OutputFormat = "armor"
	OutputBase64URL OutputFormat = "base64url"
	OutputHex       OutputFormat = "hex"
	OutputRaw       OutputFormat = "raw"
)

var (
	// ErrInvalidCipher is returned for an unknown cipher identifier.
	ErrInvalidCipher = errors.New("unsupported cipher")
	// ErrInvalidKDF is returned for an unknown or mismatched KDF.
	ErrInvalidKDF = errors.New("unsupported key derivation function")
	// ErrInvalidKey is returned when a raw symmetric key or keyfile is missing or has the wrong length.
	ErrInvalidKey = errors.New("invalid key")
	// ErrInvalidNonce is returned when an explicit nonce has the wrong length or encoding.
	ErrInvalidNonce = errors.New("invalid nonce")
	// ErrKeyModeMismatch is returned when decrypting an envelope with the wrong key source.
	ErrKeyModeMismatch = errors.New("key mode does not match envelope")
)

// KDFParams holds optional KDF parameter overrides. Zero fields use defaults.
type KDFParams struct {
	Argon2Time      uint16
	Argon2MemoryKiB uint32
	Argon2Threads   uint8
	Iterations      uint32
	ScryptLogN      uint8
	ScryptR         uint8
	ScryptP         uint8
}

// EncryptV2Options configures LUE2 envelope encryption.
type EncryptV2Options struct {
	Cipher    CipherID
	KeyMode   KeyMode
	KDF       KDFID
	KDFParams KDFParams
	Password  string
	RawKey    []byte
	Keyfile   []byte
	AAD       []byte
	IsFile    bool
}

// DecryptV2Options supplies credentials and optional AAD for decryption.
type DecryptV2Options struct {
	Password string
	RawKey   []byte
	Keyfile  []byte
	AAD      []byte
}

// Metadata describes an encrypted envelope or decrypted result.
type Metadata struct {
	Format     string
	Cipher     string
	CipherID   CipherID
	KeyMode    string
	KDF        string
	KDFDetail  string
	IsFile     bool
	HasAAD     bool
	Filename   string
	MIMEType   string
	Iterations int
}

// DecryptResult holds decrypted bytes alongside verified envelope metadata.
type DecryptResult struct {
	Plaintext []byte
	Meta      Metadata
}

// IsEnvelopeV2 reports whether data begins with the LUE2 envelope magic.
func IsEnvelopeV2(data []byte) bool {
	return len(data) >= len(envelope.MagicV2) && string(data[:len(envelope.MagicV2)]) == envelope.MagicV2
}

// DeriveKeyfileKey resolves a keyfile into an exact symmetric key for c.
// If len(keyfile) equals c.KeySize(), the bytes are copied and used directly
// (KeyModeKeyfileDirect); otherwise HKDF-SHA256 with cipher-scoped domain
// separation derives the key deterministically (KeyModeKeyfileHKDF).
func DeriveKeyfileKey(c CipherID, keyfile []byte) (key []byte, mode KeyMode, err error) {
	if !c.Valid() {
		return nil, 0, fmt.Errorf("%w: %d", ErrInvalidCipher, c)
	}
	if len(keyfile) == 0 {
		return nil, 0, fmt.Errorf("%w: keyfile must not be empty", ErrInvalidKey)
	}
	if len(keyfile) == c.KeySize() {
		return bytes.Clone(keyfile), KeyModeKeyfileDirect, nil
	}
	derived, err := hkdf.Key(sha256.New, keyfile, nil, keyfileHKDFInfoPrefix+c.Slug(), c.KeySize())
	if err != nil {
		return nil, 0, fmt.Errorf("derive keyfile key: %w", err)
	}
	return derived, KeyModeKeyfileHKDF, nil
}

// ParseKey decodes a key or nonce in hex, base64, or base64url and verifies its
// exact byte length when expectedLen > 0.
func ParseKey(encoded string, format KeyFormat, expectedLen int) ([]byte, error) {
	cleaned := stripASCIISpace(encoded)
	if cleaned == "" {
		return nil, fmt.Errorf("%w: value must not be empty", ErrInvalidKey)
	}
	var raw []byte
	var err error
	switch format {
	case KeyFormatHex:
		raw, err = hex.DecodeString(cleaned)
	case KeyFormatBase64:
		raw, err = base64.StdEncoding.DecodeString(cleaned)
		if err != nil && !strings.Contains(cleaned, "=") {
			raw, err = base64.RawStdEncoding.DecodeString(cleaned)
		}
	case KeyFormatBase64URL:
		raw, err = base64.RawURLEncoding.DecodeString(strings.TrimRight(cleaned, "="))
	default:
		return nil, fmt.Errorf("%w: unsupported key format %q", ErrInvalidKey, format)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: invalid %s encoding", ErrInvalidKey, format)
	}
	if expectedLen > 0 && len(raw) != expectedLen {
		return nil, fmt.Errorf("%w: got %d bytes, want %d bytes", ErrInvalidKey, len(raw), expectedLen)
	}
	return raw, nil
}

// FormatKey encodes raw key or nonce bytes as hex, base64, or base64url.
func FormatKey(raw []byte, format KeyFormat) (string, error) {
	switch format {
	case KeyFormatHex:
		return hex.EncodeToString(raw), nil
	case KeyFormatBase64:
		return base64.StdEncoding.EncodeToString(raw), nil
	case KeyFormatBase64URL:
		return base64.RawURLEncoding.EncodeToString(raw), nil
	default:
		return "", fmt.Errorf("%w: unsupported key format %q", ErrInvalidKey, format)
	}
}

// FormatEnvelope encodes a binary envelope as Base64, ASCII Armor, Base64URL, or Hex.
func FormatEnvelope(env []byte, format OutputFormat) (string, error) {
	switch format {
	case "", OutputBase64:
		return base64.StdEncoding.EncodeToString(env), nil
	case OutputBase64URL:
		return base64.RawURLEncoding.EncodeToString(env), nil
	case OutputHex:
		return hex.EncodeToString(env), nil
	case OutputArmor:
		b64 := base64.StdEncoding.EncodeToString(env)
		var b strings.Builder
		b.Grow(len(envelope.ArmorHeader) + len(envelope.ArmorFooter) + len(b64) + len(b64)/armorLineWidth + 4)
		b.WriteString(envelope.ArmorHeader)
		b.WriteByte('\n')
		for i := 0; i < len(b64); i += armorLineWidth {
			end := min(i+armorLineWidth, len(b64))
			b.WriteString(b64[i:end])
			b.WriteByte('\n')
		}
		b.WriteString(envelope.ArmorFooter)
		return b.String(), nil
	default:
		return "", fmt.Errorf("%w: unsupported output format %q", envelope.ErrInvalidEnvelope, format)
	}
}

// ParseEnvelopeText auto-detects ASCII Armor, Hex, Base64, or Base64URL text
// encoding of a LUE2 or LUE1 envelope and returns the decoded binary bytes.
func ParseEnvelopeText(text string) ([]byte, OutputFormat, error) {
	trimmed := strings.TrimPrefix(text, "\ufeff")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return nil, "", envelope.ErrInvalidEnvelope
	}

	// 1. ASCII Armor.
	if strings.Contains(trimmed, envelope.ArmorHeader) {
		_, after, ok := strings.Cut(trimmed, envelope.ArmorHeader)
		if !ok {
			return nil, "", fmt.Errorf("%w: malformed ASCII armor header", envelope.ErrInvalidEnvelope)
		}
		body, _, ok := strings.Cut(after, envelope.ArmorFooter)
		if !ok {
			return nil, "", fmt.Errorf("%w: missing ASCII armor footer", envelope.ErrInvalidEnvelope)
		}
		raw, err := base64.StdEncoding.DecodeString(stripASCIISpace(body))
		if err != nil {
			return nil, "", fmt.Errorf("%w: invalid ASCII armor base64", envelope.ErrInvalidEnvelope)
		}
		if !IsEnvelopeV2(raw) && !envelope.IsEnvelope(raw) {
			return nil, "", envelope.ErrInvalidEnvelope
		}
		return raw, OutputArmor, nil
	}

	compact := stripASCIISpace(trimmed)
	if compact == "" {
		return nil, "", envelope.ErrInvalidEnvelope
	}

	// 2. Hex (starts with "4c554532" = "LUE2" or "4c554531" = "LUE1").
	if len(compact) >= 8 && len(compact)%2 == 0 {
		prefix := strings.ToLower(compact[:8])
		if (prefix == "4c554532" || prefix == "4c554531") && isHexString(compact) {
			raw, err := hex.DecodeString(compact)
			if err == nil && (IsEnvelopeV2(raw) || envelope.IsEnvelope(raw)) {
				return raw, OutputHex, nil
			}
		}
	}

	// 3. Base64URL (contains '-' or '_', or unpadded Base64URL).
	if strings.ContainsAny(compact, "-_") {
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(compact, "="))
		if err != nil {
			return nil, "", fmt.Errorf("%w: invalid base64url", envelope.ErrInvalidEnvelope)
		}
		if !IsEnvelopeV2(raw) && !envelope.IsEnvelope(raw) {
			return nil, "", envelope.ErrInvalidEnvelope
		}
		return raw, OutputBase64URL, nil
	}

	// 4. Standard Base64 (also accepts unpadded Base64URL without '-'/'_').
	raw, err := base64.StdEncoding.DecodeString(compact)
	if err != nil && !strings.Contains(compact, "=") {
		raw, err = base64.RawStdEncoding.DecodeString(compact)
		if err == nil && (IsEnvelopeV2(raw) || envelope.IsEnvelope(raw)) {
			return raw, OutputBase64URL, nil
		}
	}
	if err != nil {
		return nil, "", fmt.Errorf("%w: invalid base64", envelope.ErrInvalidEnvelope)
	}
	if !IsEnvelopeV2(raw) && !envelope.IsEnvelope(raw) {
		return nil, "", envelope.ErrInvalidEnvelope
	}
	return raw, OutputBase64, nil
}

func isHexString(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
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

// EncryptV2 seals plaintext into a versioned, self-describing LUE2 envelope.
//
// Binary layout:
//
//	[0:4]          Magic ("LUE2")
//	[4]            Version (0x02)
//	[5]            CipherID (1..5)
//	[6]            KeyMode (1=Password, 2=Raw, 3=Keyfile-HKDF, 4=Keyfile-Direct)
//	[7]            KDFID (0=None, 1=Argon2id, 2=PBKDF2-SHA256, 3=PBKDF2-SHA512, 4=scrypt, 5=HKDF-SHA256)
//	[8]            Flags (bit 0 = file, bit 1 = user AAD present)
//	[9]            KDFParamsLen (0..7)
//	[10:10+P]      KDFParams
//	[10+P:10+P+S]  Salt (16 bytes for Password mode; 0 otherwise)
//	[10+P+S:H]     Nonce (12 or 24 bytes depending on CipherID)
//	[H:]           AEAD ciphertext || 16-byte authentication tag
//
// The entire header (plus optional user AAD) is bound as AEAD additional
// authenticated data, so modifying any header byte fails authentication.
func EncryptV2(plaintext []byte, opts EncryptV2Options) ([]byte, Metadata, error) {
	c := opts.Cipher
	if c == 0 {
		c = CipherAES256GCM
	}
	if !c.Valid() {
		return nil, Metadata{}, fmt.Errorf("%w: %d", ErrInvalidCipher, c)
	}

	mode := opts.KeyMode
	if mode == 0 {
		mode = KeyModePassword
	}
	if !mode.Valid() {
		return nil, Metadata{}, fmt.Errorf("%w: %d", ErrInvalidKey, mode)
	}

	var (
		kdfID     KDFID
		kdfParams []byte
		kdfDetail string
		salt      []byte
		key       []byte
		err       error
	)

	switch mode {
	case KeyModePassword:
		if opts.Password == "" {
			return nil, Metadata{}, envelope.ErrEmptyPassword
		}
		kdfID = opts.KDF
		if kdfID == 0 {
			kdfID = KDFArgon2id
		}
		kdfParams, kdfDetail, err = encodeKDFParams(kdfID, opts.KDFParams)
		if err != nil {
			return nil, Metadata{}, err
		}
		salt = make([]byte, saltSize)
		rand.Read(salt)
		key, err = derivePasswordKey(kdfID, kdfParams, opts.Password, salt, c.KeySize())
		if err != nil {
			return nil, Metadata{}, err
		}
	case KeyModeRaw:
		if len(opts.RawKey) != c.KeySize() {
			return nil, Metadata{}, fmt.Errorf("%w: %s requires a %d-byte key, got %d bytes", ErrInvalidKey, c.Label(), c.KeySize(), len(opts.RawKey))
		}
		kdfID = KDFNone
		key = bytes.Clone(opts.RawKey)
	case KeyModeKeyfileHKDF, KeyModeKeyfileDirect:
		key, mode, err = DeriveKeyfileKey(c, opts.Keyfile)
		if err != nil {
			return nil, Metadata{}, err
		}
		if mode == KeyModeKeyfileDirect {
			kdfID = KDFNone
			kdfDetail = fmt.Sprintf("exact %d-byte key", c.KeySize())
		} else {
			kdfID = KDFHKDFSHA256
			kdfDetail = fmt.Sprintf("derived %d-byte key", c.KeySize())
		}
	}
	defer clear(key)

	var flags byte
	if opts.IsFile {
		flags |= envelope.FlagIsFile
	}
	if len(opts.AAD) > 0 {
		flags |= envelope.FlagHasAAD
	}

	nonceLen := c.NonceSize()
	headerLen := v2FixedHeaderSize + len(kdfParams) + len(salt) + nonceLen
	header := make([]byte, headerLen)
	copy(header[0:4], envelope.MagicV2)
	header[4] = envelope.VersionV2
	header[5] = byte(c)
	header[6] = byte(mode)
	header[7] = byte(kdfID)
	header[8] = flags
	header[9] = byte(len(kdfParams))
	pos := v2FixedHeaderSize
	copy(header[pos:], kdfParams)
	pos += len(kdfParams)
	copy(header[pos:], salt)
	pos += len(salt)
	nonce := make([]byte, nonceLen)
	rand.Read(nonce)
	copy(header[pos:], nonce)

	aead, err := newAEAD(c, key)
	if err != nil {
		return nil, Metadata{}, err
	}

	aeadAAD := buildV2AAD(header, opts.AAD)
	out := make([]byte, headerLen, headerLen+len(plaintext)+aead.Overhead())
	copy(out, header)
	sealed := aead.Seal(out, nonce, plaintext, aeadAAD)

	meta := Metadata{
		Format:    envelope.MagicV2,
		Cipher:    c.Label(),
		CipherID:  c,
		KeyMode:   mode.Slug(),
		KDF:       kdfID.Label(),
		KDFDetail: kdfDetail,
		IsFile:    opts.IsFile,
		HasAAD:    len(opts.AAD) > 0,
	}
	return sealed, meta, nil
}

type parsedV2 struct {
	cipher     CipherID
	keyMode    KeyMode
	kdfID      KDFID
	flags      byte
	kdfParams  []byte
	kdfDetail  string
	salt       []byte
	nonce      []byte
	header     []byte
	ciphertext []byte
}

func parseV2Header(env []byte) (parsedV2, error) {
	if len(env) < v2FixedHeaderSize || !IsEnvelopeV2(env) {
		return parsedV2{}, envelope.ErrInvalidEnvelope
	}
	if env[4] != envelope.VersionV2 {
		return parsedV2{}, envelope.ErrUnsupportedHeader
	}
	c := CipherID(env[5])
	if !c.Valid() {
		return parsedV2{}, fmt.Errorf("%w: unknown cipher %d", envelope.ErrUnsupportedHeader, env[5])
	}
	mode := KeyMode(env[6])
	if !mode.Valid() {
		return parsedV2{}, fmt.Errorf("%w: unknown key mode %d", envelope.ErrUnsupportedHeader, env[6])
	}
	kdfID := KDFID(env[7])
	if !kdfID.Valid() {
		return parsedV2{}, fmt.Errorf("%w: unknown KDF %d", envelope.ErrUnsupportedHeader, env[7])
	}
	flags := env[8]
	if flags&^v2FlagMask != 0 {
		return parsedV2{}, fmt.Errorf("%w: unknown flags 0x%02x", envelope.ErrUnsupportedHeader, flags)
	}
	paramsLen := int(env[9])
	expectedParamsLen, err := validateKeyModeAndKDF(mode, kdfID)
	if err != nil {
		return parsedV2{}, err
	}
	if paramsLen != expectedParamsLen {
		return parsedV2{}, fmt.Errorf("%w: KDF parameter length %d, want %d", envelope.ErrInvalidEnvelope, paramsLen, expectedParamsLen)
	}

	saltLen := 0
	if mode == KeyModePassword {
		saltLen = saltSize
	}
	nonceLen := c.NonceSize()
	headerLen := v2FixedHeaderSize + paramsLen + saltLen + nonceLen
	if len(env) < headerLen+tagSize {
		return parsedV2{}, envelope.ErrInvalidEnvelope
	}

	pos := v2FixedHeaderSize
	kdfParams := env[pos : pos+paramsLen]
	pos += paramsLen
	kdfDetail, err := validateKDFParams(kdfID, kdfParams, c.KeySize())
	if err != nil {
		return parsedV2{}, err
	}
	salt := env[pos : pos+saltLen]
	pos += saltLen
	nonce := env[pos : pos+nonceLen]

	return parsedV2{
		cipher:     c,
		keyMode:    mode,
		kdfID:      kdfID,
		flags:      flags,
		kdfParams:  kdfParams,
		kdfDetail:  kdfDetail,
		salt:       salt,
		nonce:      nonce,
		header:     env[:headerLen],
		ciphertext: env[headerLen:],
	}, nil
}

// Inspect reads the unencrypted header metadata of a LUE2 or LUE1 envelope
// without decrypting it.
func Inspect(env []byte) (Metadata, error) {
	if IsEnvelopeV2(env) {
		p, err := parseV2Header(env)
		if err != nil {
			return Metadata{}, err
		}
		return Metadata{
			Format:    envelope.MagicV2,
			Cipher:    p.cipher.Label(),
			CipherID:  p.cipher,
			KeyMode:   p.keyMode.Slug(),
			KDF:       p.kdfID.Label(),
			KDFDetail: p.kdfDetail,
			IsFile:    p.flags&envelope.FlagIsFile != 0,
			HasAAD:    p.flags&envelope.FlagHasAAD != 0,
		}, nil
	}
	if envelope.IsEnvelope(env) {
		if len(env) < envelope.Overhead {
			return Metadata{}, envelope.ErrInvalidEnvelope
		}
		if env[4] != envelope.Version || env[5] != envelope.KDFPBKDF2SHA256 {
			return Metadata{}, envelope.ErrUnsupportedHeader
		}
		iterations := binary.BigEndian.Uint32(env[6:10])
		if iterations < envelope.MinIterations || iterations > envelope.MaxIterations {
			return Metadata{}, fmt.Errorf("%w: iteration count %d outside [%d, %d]", envelope.ErrInvalidEnvelope, iterations, envelope.MinIterations, envelope.MaxIterations)
		}
		return Metadata{
			Format:     envelope.Magic,
			Cipher:     CipherAES256GCM.Label(),
			CipherID:   CipherAES256GCM,
			KeyMode:    KeyModePassword.Slug(),
			KDF:        KDFPBKDF2SHA256V2.Label(),
			KDFDetail:  fmt.Sprintf("%d rounds", iterations),
			Iterations: int(iterations),
		}, nil
	}
	return Metadata{}, envelope.ErrInvalidEnvelope
}

// DecryptV2 validates and opens a LUE2 binary envelope.
func DecryptV2(env []byte, opts DecryptV2Options) (*DecryptResult, error) {
	p, err := parseV2Header(env)
	if err != nil {
		return nil, err
	}

	var key []byte
	switch p.keyMode {
	case KeyModePassword:
		if opts.Password == "" {
			if len(opts.RawKey) > 0 || len(opts.Keyfile) > 0 {
				return nil, fmt.Errorf("%w: this envelope requires a password", ErrKeyModeMismatch)
			}
			return nil, envelope.ErrEmptyPassword
		}
		key, err = derivePasswordKey(p.kdfID, p.kdfParams, opts.Password, p.salt, p.cipher.KeySize())
		if err != nil {
			return nil, err
		}
	case KeyModeRaw, KeyModeKeyfileDirect:
		raw := opts.RawKey
		if len(raw) == 0 && len(opts.Keyfile) > 0 {
			raw = opts.Keyfile
		}
		if len(raw) == 0 {
			if opts.Password != "" {
				return nil, fmt.Errorf("%w: this envelope requires a %d-byte raw key or keyfile", ErrKeyModeMismatch, p.cipher.KeySize())
			}
			return nil, fmt.Errorf("%w: %s requires a %d-byte key", ErrInvalidKey, p.cipher.Label(), p.cipher.KeySize())
		}
		if len(raw) != p.cipher.KeySize() {
			return nil, fmt.Errorf("%w: %s requires a %d-byte key, got %d bytes", ErrInvalidKey, p.cipher.Label(), p.cipher.KeySize(), len(raw))
		}
		key = bytes.Clone(raw)
	case KeyModeKeyfileHKDF:
		if len(opts.Keyfile) == 0 {
			return nil, fmt.Errorf("%w: this envelope requires a keyfile", ErrKeyModeMismatch)
		}
		derived, err := hkdf.Key(sha256.New, opts.Keyfile, nil, keyfileHKDFInfoPrefix+p.cipher.Slug(), p.cipher.KeySize())
		if err != nil {
			return nil, fmt.Errorf("derive keyfile key: %w", err)
		}
		key = derived
	}
	defer clear(key)

	aead, err := newAEAD(p.cipher, key)
	if err != nil {
		return nil, err
	}

	aeadAAD := buildV2AAD(p.header, opts.AAD)
	plaintext, err := aead.Open(nil, p.nonce, p.ciphertext, aeadAAD)
	if err != nil {
		if p.flags&envelope.FlagHasAAD != 0 && len(opts.AAD) == 0 {
			return nil, fmt.Errorf("%w: this envelope requires Additional Authenticated Data (AAD)", envelope.ErrAuthFailed)
		}
		return nil, envelope.ErrAuthFailed
	}

	return &DecryptResult{
		Plaintext: plaintext,
		Meta: Metadata{
			Format:    envelope.MagicV2,
			Cipher:    p.cipher.Label(),
			CipherID:  p.cipher,
			KeyMode:   p.keyMode.Slug(),
			KDF:       p.kdfID.Label(),
			KDFDetail: p.kdfDetail,
			IsFile:    p.flags&envelope.FlagIsFile != 0,
			HasAAD:    p.flags&envelope.FlagHasAAD != 0,
		},
	}, nil
}

// DecryptAuto automatically detects and decrypts binary LUE2, binary LUE1,
// text-encoded LUE2/LUE1 (Base64, Base64URL, Hex, ASCII Armor), or legacy v1.
func DecryptAuto(input []byte, opts DecryptV2Options) (*DecryptResult, error) {
	if IsEnvelopeV2(input) {
		return DecryptV2(input, opts)
	}
	if envelope.IsEnvelope(input) {
		return decryptLUE1WithMeta(input, opts)
	}

	if raw, _, err := ParseEnvelopeText(string(input)); err == nil {
		if IsEnvelopeV2(raw) {
			return DecryptV2(raw, opts)
		}
		if envelope.IsEnvelope(raw) {
			return decryptLUE1WithMeta(raw, opts)
		}
	}

	if envelope.IsLegacyV1(input) {
		if opts.Password == "" && (len(opts.RawKey) > 0 || len(opts.Keyfile) > 0) {
			return nil, fmt.Errorf("%w: legacy v1 payloads require a password", ErrKeyModeMismatch)
		}
		if len(opts.AAD) > 0 {
			return nil, fmt.Errorf("%w: legacy v1 payloads do not support AAD", envelope.ErrAuthFailed)
		}
		res, err := envelope.DecryptLegacyV1(string(input), opts.Password)
		if err != nil {
			return nil, err
		}
		return &DecryptResult{
			Plaintext: res.Plaintext,
			Meta: Metadata{
				Format:     "Legacy v1",
				Cipher:     res.Algorithm,
				KeyMode:    KeyModePassword.Slug(),
				KDF:        KDFPBKDF2SHA256V2.Label(),
				KDFDetail:  fmt.Sprintf("%d rounds", res.Iterations),
				Filename:   res.Filename,
				MIMEType:   res.MIMEType,
				Iterations: res.Iterations,
				IsFile:     res.Filename != "",
			},
		}, nil
	}

	return nil, envelope.ErrInvalidEnvelope
}

func decryptLUE1WithMeta(env []byte, opts DecryptV2Options) (*DecryptResult, error) {
	if opts.Password == "" && (len(opts.RawKey) > 0 || len(opts.Keyfile) > 0) {
		return nil, fmt.Errorf("%w: LUE1 envelopes require a password", ErrKeyModeMismatch)
	}
	if len(opts.AAD) > 0 {
		return nil, fmt.Errorf("%w: LUE1 envelopes do not support external AAD", envelope.ErrAuthFailed)
	}
	plain, err := envelope.Decrypt(env, opts.Password)
	if err != nil {
		return nil, err
	}
	iterations := binary.BigEndian.Uint32(env[6:10])
	return &DecryptResult{
		Plaintext: plain,
		Meta: Metadata{
			Format:     envelope.Magic,
			Cipher:     CipherAES256GCM.Label(),
			CipherID:   CipherAES256GCM,
			KeyMode:    KeyModePassword.Slug(),
			KDF:        KDFPBKDF2SHA256V2.Label(),
			KDFDetail:  fmt.Sprintf("%d rounds", iterations),
			Iterations: int(iterations),
		},
	}, nil
}

// EncryptRaw encrypts plaintext directly with c, key, nonce, and optional AAD
// without any envelope header, for developer interoperability. If nonce is
// empty, a fresh random nonce of c.NonceSize() bytes is generated and returned.
func EncryptRaw(plaintext, key, nonce, aad []byte, c CipherID) (ciphertext, usedNonce []byte, err error) {
	if !c.Valid() {
		return nil, nil, fmt.Errorf("%w: %d", ErrInvalidCipher, c)
	}
	if len(key) != c.KeySize() {
		return nil, nil, fmt.Errorf("%w: %s requires a %d-byte key, got %d bytes", ErrInvalidKey, c.Label(), c.KeySize(), len(key))
	}
	if len(nonce) == 0 {
		usedNonce = make([]byte, c.NonceSize())
		rand.Read(usedNonce)
	} else {
		if len(nonce) != c.NonceSize() {
			return nil, nil, fmt.Errorf("%w: %s requires a %d-byte nonce, got %d bytes", ErrInvalidNonce, c.Label(), c.NonceSize(), len(nonce))
		}
		usedNonce = bytes.Clone(nonce)
	}
	aead, err := newAEAD(c, key)
	if err != nil {
		return nil, nil, err
	}
	return aead.Seal(nil, usedNonce, plaintext, aad), usedNonce, nil
}

// DecryptRaw decrypts raw AEAD ciphertext+tag with c, key, nonce, and optional AAD.
func DecryptRaw(ciphertext, key, nonce, aad []byte, c CipherID) ([]byte, error) {
	if !c.Valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidCipher, c)
	}
	if len(key) != c.KeySize() {
		return nil, fmt.Errorf("%w: %s requires a %d-byte key, got %d bytes", ErrInvalidKey, c.Label(), c.KeySize(), len(key))
	}
	if len(nonce) != c.NonceSize() {
		return nil, fmt.Errorf("%w: %s requires a %d-byte nonce, got %d bytes", ErrInvalidNonce, c.Label(), c.NonceSize(), len(nonce))
	}
	if len(ciphertext) < tagSize {
		return nil, envelope.ErrInvalidEnvelope
	}
	aead, err := newAEAD(c, key)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, envelope.ErrAuthFailed
	}
	return plain, nil
}

func newAEAD(c CipherID, key []byte) (cipher.AEAD, error) {
	switch c {
	case CipherAES256GCM, CipherAES192GCM, CipherAES128GCM:
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("init AES: %w", err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, fmt.Errorf("init GCM: %w", err)
		}
		return gcm, nil
	case CipherXChaCha20Poly1305:
		return chacha20poly1305.NewX(key)
	case CipherChaCha20Poly1305:
		return chacha20poly1305.New(key)
	default:
		return nil, fmt.Errorf("%w: %d", ErrInvalidCipher, c)
	}
}

func validateKeyModeAndKDF(mode KeyMode, kdfID KDFID) (int, error) {
	switch mode {
	case KeyModePassword:
		switch kdfID {
		case KDFArgon2id:
			return 7, nil
		case KDFPBKDF2SHA256V2, KDFPBKDF2SHA512:
			return 4, nil
		case KDFScrypt:
			return 3, nil
		default:
			return 0, fmt.Errorf("%w: KDF %d is invalid for password mode", envelope.ErrUnsupportedHeader, kdfID)
		}
	case KeyModeRaw, KeyModeKeyfileDirect:
		if kdfID != KDFNone {
			return 0, fmt.Errorf("%w: direct key mode must use KDFNone", envelope.ErrUnsupportedHeader)
		}
		return 0, nil
	case KeyModeKeyfileHKDF:
		if kdfID != KDFHKDFSHA256 {
			return 0, fmt.Errorf("%w: keyfile HKDF mode must use HKDF-SHA256", envelope.ErrUnsupportedHeader)
		}
		return 0, nil
	default:
		return 0, envelope.ErrUnsupportedHeader
	}
}

func encodeKDFParams(kdfID KDFID, p KDFParams) ([]byte, string, error) {
	switch kdfID {
	case KDFArgon2id:
		t := p.Argon2Time
		if t == 0 {
			t = envelope.DefaultArgon2Time
		}
		m := p.Argon2MemoryKiB
		if m == 0 {
			m = envelope.DefaultArgon2MemoryKiB
		}
		th := p.Argon2Threads
		if th == 0 {
			th = envelope.DefaultArgon2Threads
		}
		if t < envelope.MinArgon2Time || t > envelope.MaxArgon2Time {
			return nil, "", fmt.Errorf("%w: Argon2id time %d outside [%d, %d]", envelope.ErrInvalidEnvelope, t, envelope.MinArgon2Time, envelope.MaxArgon2Time)
		}
		if m < envelope.MinArgon2MemoryKiB || m > envelope.MaxArgon2MemoryKiB {
			return nil, "", fmt.Errorf("%w: Argon2id memory %d KiB outside [%d, %d]", envelope.ErrInvalidEnvelope, m, envelope.MinArgon2MemoryKiB, envelope.MaxArgon2MemoryKiB)
		}
		if th < envelope.MinArgon2Threads || th > envelope.MaxArgon2Threads {
			return nil, "", fmt.Errorf("%w: Argon2id threads %d outside [%d, %d]", envelope.ErrInvalidEnvelope, th, envelope.MinArgon2Threads, envelope.MaxArgon2Threads)
		}
		buf := make([]byte, 7)
		binary.BigEndian.PutUint16(buf[0:2], t)
		binary.BigEndian.PutUint32(buf[2:6], m)
		buf[6] = th
		return buf, formatArgon2Detail(t, m, th), nil

	case KDFPBKDF2SHA256V2:
		iter := p.Iterations
		if iter == 0 {
			iter = envelope.DefaultIterations
		}
		if iter < envelope.MinIterations || iter > envelope.MaxIterations {
			return nil, "", fmt.Errorf("%w: iteration count %d outside [%d, %d]", envelope.ErrInvalidEnvelope, iter, envelope.MinIterations, envelope.MaxIterations)
		}
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, iter)
		return buf, fmt.Sprintf("%d rounds", iter), nil

	case KDFPBKDF2SHA512:
		iter := p.Iterations
		if iter == 0 {
			iter = envelope.DefaultPBKDF2SHA512Iterations
		}
		if iter < envelope.MinIterations || iter > envelope.MaxIterations {
			return nil, "", fmt.Errorf("%w: iteration count %d outside [%d, %d]", envelope.ErrInvalidEnvelope, iter, envelope.MinIterations, envelope.MaxIterations)
		}
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, iter)
		return buf, fmt.Sprintf("%d rounds", iter), nil

	case KDFScrypt:
		logN := p.ScryptLogN
		if logN == 0 {
			logN = envelope.DefaultScryptLogN
		}
		r := p.ScryptR
		if r == 0 {
			r = envelope.DefaultScryptR
		}
		pr := p.ScryptP
		if pr == 0 {
			pr = envelope.DefaultScryptP
		}
		if err := checkScryptBounds(logN, r, pr); err != nil {
			return nil, "", err
		}
		return []byte{logN, r, pr}, fmt.Sprintf("N=%d, r=%d, p=%d", 1<<logN, r, pr), nil

	default:
		return nil, "", fmt.Errorf("%w: KDF %d is not a password KDF", ErrInvalidKDF, kdfID)
	}
}

func validateKDFParams(kdfID KDFID, raw []byte, keyLen int) (string, error) {
	switch kdfID {
	case KDFNone:
		return fmt.Sprintf("exact %d-byte key", keyLen), nil
	case KDFHKDFSHA256:
		return fmt.Sprintf("derived %d-byte key", keyLen), nil
	case KDFArgon2id:
		t := binary.BigEndian.Uint16(raw[0:2])
		m := binary.BigEndian.Uint32(raw[2:6])
		th := raw[6]
		if t < envelope.MinArgon2Time || t > envelope.MaxArgon2Time ||
			m < envelope.MinArgon2MemoryKiB || m > envelope.MaxArgon2MemoryKiB ||
			th < envelope.MinArgon2Threads || th > envelope.MaxArgon2Threads {
			return "", fmt.Errorf("%w: Argon2id parameters out of bounds", envelope.ErrInvalidEnvelope)
		}
		return formatArgon2Detail(t, m, th), nil
	case KDFPBKDF2SHA256V2, KDFPBKDF2SHA512:
		iter := binary.BigEndian.Uint32(raw[0:4])
		if iter < envelope.MinIterations || iter > envelope.MaxIterations {
			return "", fmt.Errorf("%w: iteration count %d outside [%d, %d]", envelope.ErrInvalidEnvelope, iter, envelope.MinIterations, envelope.MaxIterations)
		}
		return fmt.Sprintf("%d rounds", iter), nil
	case KDFScrypt:
		logN, r, pr := raw[0], raw[1], raw[2]
		if err := checkScryptBounds(logN, r, pr); err != nil {
			return "", err
		}
		return fmt.Sprintf("N=%d, r=%d, p=%d", 1<<logN, r, pr), nil
	default:
		return "", envelope.ErrUnsupportedHeader
	}
}

func checkScryptBounds(logN, r, p uint8) error {
	if logN < envelope.MinScryptLogN || logN > envelope.MaxScryptLogN {
		return fmt.Errorf("%w: scrypt log2(N)=%d outside [%d, %d]", envelope.ErrInvalidEnvelope, logN, envelope.MinScryptLogN, envelope.MaxScryptLogN)
	}
	if r < envelope.MinScryptR || r > envelope.MaxScryptR {
		return fmt.Errorf("%w: scrypt r=%d outside [%d, %d]", envelope.ErrInvalidEnvelope, r, envelope.MinScryptR, envelope.MaxScryptR)
	}
	if p < envelope.MinScryptP || p > envelope.MaxScryptP {
		return fmt.Errorf("%w: scrypt p=%d outside [%d, %d]", envelope.ErrInvalidEnvelope, p, envelope.MinScryptP, envelope.MaxScryptP)
	}
	mem := uint64(128) * (uint64(1) << logN) * uint64(r) * uint64(p)
	if mem > envelope.MaxScryptMemory {
		return fmt.Errorf("%w: scrypt memory cost %d exceeds %d bytes", envelope.ErrInvalidEnvelope, mem, envelope.MaxScryptMemory)
	}
	return nil
}

func formatArgon2Detail(t uint16, m uint32, th uint8) string {
	if m%1024 == 0 {
		return fmt.Sprintf("t=%d, m=%d MiB, p=%d", t, m/1024, th)
	}
	return fmt.Sprintf("t=%d, m=%d KiB, p=%d", t, m, th)
}

func derivePasswordKey(kdfID KDFID, params []byte, password string, salt []byte, keyLen int) ([]byte, error) {
	switch kdfID {
	case KDFArgon2id:
		t := uint32(binary.BigEndian.Uint16(params[0:2]))
		m := binary.BigEndian.Uint32(params[2:6])
		th := params[6]
		return argon2.IDKey([]byte(password), salt, t, m, th, uint32(keyLen)), nil
	case KDFPBKDF2SHA256V2:
		iter := int(binary.BigEndian.Uint32(params[0:4]))
		return pbkdf2.Key(sha256.New, password, salt, iter, keyLen)
	case KDFPBKDF2SHA512:
		iter := int(binary.BigEndian.Uint32(params[0:4]))
		return pbkdf2.Key(sha512.New, password, salt, iter, keyLen)
	case KDFScrypt:
		n := 1 << params[0]
		r := int(params[1])
		p := int(params[2])
		return scrypt.Key([]byte(password), salt, n, r, p, keyLen)
	default:
		return nil, fmt.Errorf("%w: KDF %d", ErrInvalidKDF, kdfID)
	}
}

func buildV2AAD(header, userAAD []byte) []byte {
	if len(userAAD) == 0 {
		return header
	}
	out := make([]byte, len(header)+4+len(userAAD))
	copy(out, header)
	binary.BigEndian.PutUint32(out[len(header):len(header)+4], uint32(len(userAAD)))
	copy(out[len(header)+4:], userAAD)
	return out
}
