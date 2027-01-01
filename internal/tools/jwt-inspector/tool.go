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
	Ops: []registry.Op{
		{
			Name:        "decode",
			Title:       "Decode JWT",
			Description: "Decode a JWT header, payload, and claim timing analysis without verifying signature.",
			InputSchema: `{"type":"object","properties":{"token":{"type":"string","description":"Compact JWT string."}},"required":["token"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "verify",
			Title:       "Verify JWT",
			Description: "Verify a signed JWT using an HMAC secret (password/env/file) or PEM/JWK public key.",
			InputSchema: `{"type":"object","properties":{"token":{"type":"string","description":"Compact JWT string."},"password":{"type":"string","description":"HMAC secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"base64url_secret":{"type":"boolean","description":"Decode HMAC secret from base64url."},"public_key":{"type":"string","description":"PEM or JWK public key text."},"public_key_path":{"type":"string","description":"Path relative to root of PEM or JWK public key file."},"kid":{"type":"string","description":"Optional JWK key ID selector."}},"required":["token"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "sign",
			Title:       "Sign JWT",
			Description: "Sign a JWT payload using HS256/384/512, RS*/PS*, ES*, or EdDSA.",
			InputSchema: `{"type":"object","properties":{"algorithm":{"type":"string","description":"JWS algorithm (e.g. HS256, HS384, HS512, RS256, ES256, EdDSA)."},"payload":{"type":"string","description":"JSON payload object string."},"header":{"type":"string","description":"Optional extra JSON header object string."},"password":{"type":"string","description":"HMAC secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"base64url_secret":{"type":"boolean","description":"Decode HMAC secret from base64url."},"private_key":{"type":"string","description":"PEM private key text."},"private_key_path":{"type":"string","description":"Path relative to root of PEM private key file."}},"required":["algorithm","payload"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
