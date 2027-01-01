// Package encryptiondecryption is the Encryption / Decryption tool: its
// catalog entry, its page and its script.
package encryptiondecryption

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Authenticated encryption (AES-GCM, ChaCha20,
// XChaCha20) and key derivation (Argon2id, PBKDF2, scrypt, HKDF) run locally
// in the TinyGo WebAssembly worker alongside Web Crypto random key generation
// and LUE1 fast-path decryption.
var Tool = registry.Tool{
	Slug:        "encryption-decryption",
	Name:        "Encryption / Decryption",
	Description: "Encrypt and decrypt text and files with AES-GCM, ChaCha20, or XChaCha20 using Argon2id, PBKDF2, scrypt, raw keys, or keyfiles locally.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWebCryptoWASM,
	Keywords:    []string{"encrypt", "decrypt", "aes", "aes-256-gcm", "chacha20", "xchacha20", "argon2id", "pbkdf2", "scrypt", "hkdf", "keyfile", "aad", "armor", "password", "cipher", "secure", "lue", "lue2"},
	Modules:     []registry.WASMModule{{Name: "crypto-hash", Actions: []string{"encrypt", "decrypt", "decryptLegacy"}}},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "encrypt",
			Title:       "Encrypt Data",
			Description: "Encrypt text or files into an authenticated LUE2 envelope (supports password_env and password_file).",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Plaintext string to encrypt."},"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."},"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"cipher":{"type":"string","description":"AEAD cipher (e.g. aes-256-gcm, xchacha20-poly1305)."},"kdf":{"type":"string","description":"Key derivation function (argon2id, pbkdf2-sha256, pbkdf2-sha512, scrypt)."},"output_format":{"type":"string","description":"Text output encoding: base64, armor, hex, binary (default base64).","enum":["base64","armor","hex","binary"]},"aad":{"type":"string","description":"Optional additional authenticated data."}}}`,
			Writes:      true,
		},
		{
			Name:        "decrypt",
			Title:       "Decrypt Data",
			Description: "Decrypt LUE2, LUE1, or legacy v1 encrypted text or files (supports password_env and password_file).",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Encrypted text payload (base64, armor, hex, or legacy JSON)."},"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."},"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"aad":{"type":"string","description":"Optional additional authenticated data."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "inspect",
			Title:       "Inspect Encrypted Envelope",
			Description: "Read unencrypted header metadata (cipher, KDF, version) from a LUE2 envelope.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Encrypted text envelope."},"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
