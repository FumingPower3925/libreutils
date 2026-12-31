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
}
