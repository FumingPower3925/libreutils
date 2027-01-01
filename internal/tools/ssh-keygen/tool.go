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
}
