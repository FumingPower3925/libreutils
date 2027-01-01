// Package sshkeygen is the SSH Key Generator & Fingerprint Viewer tool: its
// catalog entry, its page and its script.
package sshkeygen

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Key pairs are generated locally with Web Crypto
// and formatted in OpenSSH wire/PEM format; pkg/tools/sshkey is the Go
// reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "ssh-keygen",
	Name:        "SSH Key Generator & Fingerprint",
	Description: "Generate Ed25519, ECDSA, and RSA SSH keypairs locally, or inspect OpenSSH public keys for SHA-256 and MD5 fingerprints and ASCII randomart.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWebCrypto,
	Keywords:    []string{"ssh", "keygen", "ed25519", "ecdsa", "rsa", "openssh", "fingerprint", "sha256", "md5", "randomart", "authorized_keys", "public key", "private key"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "generate",
			Title:       "Generate SSH Keypair",
			Description: "Generate Ed25519, ECDSA, or RSA OpenSSH keys. Writes private key to a 0600 file at output_path by default unless inline_private is true.",
			InputSchema: `{"type":"object","properties":{"algorithm":{"type":"string","description":"Key algorithm (default ed25519)."},"comment":{"type":"string","description":"Optional public key comment."},"output_path":{"type":"string","description":"Path relative to root to save the 0600 private key."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."},"inline_private":{"type":"boolean","description":"Return private key text inline instead of requiring output_path (default false)."}}}`,
			Writes:      true,
		},
		{
			Name:        "inspect",
			Title:       "Inspect SSH Key",
			Description: "Compute SHA-256/MD5 fingerprints and randomart for an OpenSSH public key or private key file.",
			InputSchema: `{"type":"object","properties":{"public_key":{"type":"string","description":"OpenSSH public key line."},"private_key_path":{"type":"string","description":"Path relative to root of an OpenSSH PEM private key file."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
