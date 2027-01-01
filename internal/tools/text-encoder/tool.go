// Package textencoder is the Text Encoder / Decoder tool: its catalog entry,
// its page and its script.
package textencoder

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// entities holds the named character references of HTML, as the script needs
// them to decode entities the way the Go engine does. tool_test.go keeps
// the table in step with the standard library.
//
//go:embed entities.json
var entities []byte

// entityRef holds the curated searchable HTML entity reference table shown in
// the HTML Entities tab. tool_test.go validates every entry against the
// standard library.
//
//go:embed entity-ref.json
var entityRef []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "text-encoder",
	Name:        "Text Encoder / Decoder",
	Description: "Encode and decode Base64, Base64URL, URL, HTML entities, Unicode, Hex, Binary, JSON/Go/Regex/Shell escapes, and File Data URIs in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords: []string{
		"base64", "base64url", "url", "percent", "html", "entities", "hex", "binary",
		"unicode", "escape", "unescape", "encode", "decode", "json", "go", "c", "regex",
		"shell", "posix", "datauri", "data-uri", "file", "reference",
	},
	Page:   page,
	Script: script,
	Data: []registry.DataAsset{
		{Name: "entities.json", Data: entities},
		{Name: "entity-ref.json", Data: entityRef},
	},
	Ops: []registry.Op{
		{
			Name:        "encode",
			Title:       "Encode Text",
			Description: "Encode text using Base64, Base64URL, URL, HTML, Unicode, hex, binary, JSON, Go, regex, or shell escaping.",
			InputSchema: `{"type":"object","properties":{"mode":{"type":"string","description":"Encoding mode (e.g. base64, base64url, url, html, unicode, hex, binary, json, go, regex, shell)."},"text":{"type":"string","description":"Plain text to encode."},"base64url_padding":{"type":"boolean","description":"Keep '=' padding for base64url mode."},"html_style":{"type":"string","description":"HTML entity style: named, hex, or decimal.","enum":["named","hex","decimal"]}},"required":["mode","text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "decode",
			Title:       "Decode Text",
			Description: "Strictly decode text from an encoding or escape format.",
			InputSchema: `{"type":"object","properties":{"mode":{"type":"string","description":"Encoding mode to decode from."},"text":{"type":"string","description":"Encoded text."}},"required":["mode","text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "detect_mime",
			Title:       "Detect MIME Type",
			Description: "Sniff MIME type and file extension from a file or base64 payload.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
