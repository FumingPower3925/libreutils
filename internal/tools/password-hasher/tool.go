// Package passwordhasher is the Bcrypt / Argon2 Password Hash Generator &
// Verifier tool: its catalog entry, its page and its script.
package passwordhasher

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Argon2id, Argon2i, and Bcrypt hashing and
// constant-time verification run locally in the TinyGo crypto-hash WebAssembly
// worker; pkg/tools/passhash is the Go engine.
var Tool = registry.Tool{
	Slug:        "password-hasher",
	Name:        "Password Hasher",
	Description: "Generate and verify Argon2id, Argon2i, and Bcrypt password hashes in standard PHC and modular crypt formats locally via WebAssembly.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWASM,
	Keywords:    []string{"password", "hash", "bcrypt", "argon2", "argon2id", "argon2i", "phc", "kdf", "verify", "salt", "cost", "2a", "2b", "security"},
	Modules:     []registry.WASMModule{{Name: "crypto-hash", Actions: []string{"hashPassword", "verifyPassword"}}},
	Page:        page,
	Script:      script,
}
