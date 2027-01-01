// Package totpauthenticator is the TOTP / 2FA Authenticator & otpauth
// Inspector tool: its catalog entry, its page and its script.
package totpauthenticator

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. TOTP and HOTP codes are computed locally with
// Web Crypto HMAC; pkg/tools/totptool is the Go reference the script is held
// to by the tests.
var Tool = registry.Tool{
	Slug:        "totp-authenticator",
	Name:        "TOTP / 2FA Authenticator",
	Description: "Generate RFC 6238 TOTP and RFC 4226 HOTP 2FA codes, track live countdowns, and parse or build otpauth:// URIs locally with Web Crypto.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWebCrypto,
	Keywords:    []string{"totp", "hotp", "2fa", "mfa", "otp", "otpauth", "authenticator", "base32", "hmac", "rfc6238", "rfc4226", "token", "code"},
	Page:        page,
	Script:      script,
}
