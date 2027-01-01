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
	Ops: []registry.Op{
		{
			Name:        "hash",
			Title:       "Hash Password",
			Description: "Hash a password with Argon2id, Argon2i, or Bcrypt (supports password_env and password_file).",
			InputSchema: `{"type":"object","properties":{"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"algorithm":{"type":"string","description":"Algorithm: argon2id, argon2i, or bcrypt (default argon2id).","enum":["argon2id","argon2i","bcrypt"]},"memory_kib":{"type":"integer","description":"Argon2 memory in KiB."},"time":{"type":"integer","description":"Argon2 iterations."},"threads":{"type":"integer","description":"Argon2 parallelism."},"key_len":{"type":"integer","description":"Argon2 derived key length in bytes."},"bcrypt_cost":{"type":"integer","description":"Bcrypt cost factor (4..31)."}}}`,
			ReadOnly:    true,
		},
		{
			Name:        "verify",
			Title:       "Verify Password Hash",
			Description: "Verify a password against a PHC Argon2 or modular Bcrypt hash.",
			InputSchema: `{"type":"object","properties":{"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"hash":{"type":"string","description":"Encoded PHC or Bcrypt hash string."}},"required":["hash"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "parse",
			Title:       "Parse Password Hash",
			Description: "Inspect algorithm and parameters of an encoded Argon2 or Bcrypt hash.",
			InputSchema: `{"type":"object","properties":{"hash":{"type":"string","description":"Encoded PHC or Bcrypt hash string."}},"required":["hash"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
