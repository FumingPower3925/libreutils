// Package certdecoder is the SSL/TLS Certificate Decoder tool: its catalog
// entry, its page and its script.
package certdecoder

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. X.509 PEM/DER parsing runs in pure JavaScript and
// fingerprints use Web Crypto SHA-256 and SHA-1; pkg/tools/certtool is the Go
// reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "cert-decoder",
	Name:        "SSL/TLS Certificate Decoder",
	Description: "Decode X.509 SSL/TLS PEM and DER certificates or chains locally: view subject, issuer, SANs, key usage, validity countdown, and fingerprints.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWebCrypto,
	Keywords:    []string{"ssl", "tls", "x509", "certificate", "cert", "pem", "der", "crt", "cer", "asn1", "san", "fingerprint", "expiry", "chain", "ca", "https"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "decode",
			Title:       "Decode X.509 Certificate",
			Description: "Decode PEM or DER X.509 certificates and chains with SANs, validity, and fingerprints.",
			InputSchema: `{"type":"object","properties":{"pem":{"type":"string","description":"PEM-encoded certificate(s)."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"input_path":{"type":"string","description":"Input file path relative to root."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
