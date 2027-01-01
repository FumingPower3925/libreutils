// Package httpheaders is the HTTP Header Inspector tool: its catalog entry,
// its page and its script.
package httpheaders

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Headers are read, explained and graded by a
// browser script; pkg/tools/httpheaders is the Go reference the script is
// held to by the tests.
var Tool = registry.Tool{
	Slug:        "http-headers",
	Name:        "HTTP Header Inspector and Security Audit",
	Description: "Paste HTTP request or response headers to have each one explained, and grade CSP, HSTS, cookies, CORS and other security headers, right in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"http", "https", "header", "headers", "response", "request", "curl", "security", "audit", "csp", "content-security-policy", "hsts", "cors", "cookie", "set-cookie", "samesite", "httponly", "cache-control", "permissions-policy", "x-frame-options", "etag", "vary", "referrer-policy", "grade"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "inspect",
			Title:       "Inspect HTTP Headers",
			Description: "Parse raw HTTP request or response headers, explain directives, and grade security headers.",
			InputSchema: `{"type":"object","properties":{"raw":{"type":"string","description":"Raw HTTP header block."}},"required":["raw"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
