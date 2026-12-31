// Package encryptiondecryption is the Encryption / Decryption tool: its
// catalog entry, its page and its script.
package encryptiondecryption

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. New data is encrypted by the browser's Web
// Crypto API; the Go module opens files written by earlier releases and
// stands in where Web Crypto is not available.
var Tool = registry.Tool{
	Slug:        "encryption-decryption",
	Name:        "Encryption / Decryption",
	Description: "Encrypt and decrypt text and files with AES-256-GCM and a password. The key is derived in your browser and nothing is uploaded.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWebCryptoWASM,
	Keywords:    []string{"encrypt", "decrypt", "aes", "aes-256-gcm", "pbkdf2", "password", "cipher", "secure", "lue"},
	Modules:     []registry.WASMModule{{Name: "crypto-hash", Actions: []string{"encrypt", "decrypt", "decryptLegacy"}}},
	Page:        page,
	Script:      script,
}
