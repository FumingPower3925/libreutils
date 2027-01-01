// Package unicodeinspector is the Unicode Character Inspector tool: its
// catalog entry, its page and its script.
package unicodeinspector

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Unicode inspection, hidden-character detection
// and normalization comparison run locally in the browser; pkg/tools/unicodeinfo
// is the Go reference engine the script is held to by tests.
var Tool = registry.Tool{
	Slug:        "unicode-inspector",
	Name:        "Unicode Character Inspector",
	Description: "Inspect Unicode code points, UTF-8/UTF-16 encodings, blocks, scripts, escapes, hidden BiDi/homoglyph characters and NFC/NFD/NFKC/NFKD normalization.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"unicode", "utf8", "utf16", "codepoint", "inspector", "zwsp", "zwj", "invisible", "bidi", "trojan", "homoglyph", "confusable", "bom", "nfc", "nfd", "nfkc", "nfkd", "normalization", "escape", "entity", "emoji", "script", "block"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "inspect",
			Title:       "Inspect Unicode Text",
			Description: "Inspect code points, UTF-8/UTF-16 encodings, scripts, categories, and hidden/BiDi/homoglyph warnings.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Unicode text to inspect."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "normalize",
			Title:       "Normalize Unicode",
			Description: "Normalize text using UAX #15 NFC, NFD, NFKC, or NFKD.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Unicode text to normalize."},"form":{"type":"string","description":"Normalization form.","enum":["NFC","NFD","NFKC","NFKD"]}},"required":["text","form"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "strip_invisible",
			Title:       "Strip Invisible Characters",
			Description: "Remove invisible control and BiDi characters from text.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Text to sanitize."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
