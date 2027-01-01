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
	Ops: []registry.Op{
		{
			Name:        "totp",
			Title:       "Generate TOTP Code",
			Description: "Generate RFC 6238 TOTP code (and adjacent window) for a Base32 secret.",
			InputSchema: `{"type":"object","properties":{"secret":{"type":"string","description":"Base32-encoded shared secret."},"unix_sec":{"type":"integer","description":"Optional Unix timestamp in seconds (defaults to now)."},"period":{"type":"integer","description":"Time step in seconds (default 30)."},"digits":{"type":"integer","description":"Code digits: 6, 7, or 8 (default 6)."},"algorithm":{"type":"string","description":"HMAC algorithm: SHA1, SHA256, SHA512 (default SHA1).","enum":["SHA1","SHA256","SHA512"]}},"required":["secret"]}`,
			ReadOnly:    true,
		},
		{
			Name:        "hotp",
			Title:       "Generate HOTP Code",
			Description: "Generate an RFC 4226 counter-based HOTP code.",
			InputSchema: `{"type":"object","properties":{"secret":{"type":"string","description":"Base32-encoded shared secret."},"counter":{"type":"integer","description":"Counter value (>= 0)."},"digits":{"type":"integer","description":"Code digits (default 6)."},"algorithm":{"type":"string","description":"HMAC algorithm: SHA1, SHA256, SHA512 (default SHA1).","enum":["SHA1","SHA256","SHA512"]}},"required":["secret","counter"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "parse_uri",
			Title:       "Parse otpauth URI",
			Description: "Parse and validate an otpauth:// URI.",
			InputSchema: `{"type":"object","properties":{"uri":{"type":"string","description":"otpauth:// URI string."}},"required":["uri"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "build_uri",
			Title:       "Build otpauth URI",
			Description: "Build an otpauth:// URI from TOTP/HOTP parameters.",
			InputSchema: `{"type":"object","properties":{"type":{"type":"string","description":"OTP type: totp or hotp (default totp).","enum":["totp","hotp"]},"issuer":{"type":"string","description":"Issuer name."},"account":{"type":"string","description":"Account label."},"secret":{"type":"string","description":"Base32 secret."},"algorithm":{"type":"string","description":"HMAC algorithm (default SHA1).","enum":["SHA1","SHA256","SHA512"]},"digits":{"type":"integer","description":"Code digits (default 6)."},"period":{"type":"integer","description":"TOTP period in seconds (default 30)."},"counter":{"type":"integer","description":"HOTP counter."}},"required":["account","secret"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
