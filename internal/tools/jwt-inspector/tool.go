// Package jwtinspector is the JWT Inspector & Signer tool: its catalog entry,
// its page and its script.
package jwtinspector

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Tokens are read, checked and signed by the
// browser's Web Crypto API; pkg/tools/jwttool is the Go reference the script
// is held to by the tests.
var Tool = registry.Tool{
	Slug:        "jwt-inspector",
	Name:        "JWT Inspector & Signer",
	Description: "Decode, verify and sign JSON Web Tokens with HMAC, RSA, ECDSA and EdDSA keys, and read exp, nbf and iat in plain time. Nothing leaves your browser.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWebCrypto,
	Keywords:    []string{"jwt", "jws", "token", "decode", "inspect", "verify", "sign", "generate", "hs256", "rs256", "es256", "eddsa", "hmac", "claims", "expiry", "bearer", "jwk", "pem", "oauth", "oidc"},
	Page:        page,
	Script:      script,
}
