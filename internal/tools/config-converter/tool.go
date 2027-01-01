// Package configconverter is the Config Format Converter tool: its catalog
// entry, its page and its script.
package configconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. The conversion is done by a browser script;
// pkg/tools/configfmt is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "config-converter",
	Name:        "Config Format Converter",
	Description: "Convert between JSON, JSONC, JSON Lines, YAML, TOML and TOON in your browser, with format detection and errors that name the line and column.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"yaml", "toml", "json", "jsonc", "jsonl", "toon", "convert", "converter", "config", "configuration", "kubernetes", "cargo", "yml", "ndjson", "json lines", "format", "transform", "detect", "comments"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Config Format",
			Description: "Convert between JSON, JSONC, JSON Lines, YAML, TOML, and TOON.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Configuration document text."},"from":{"type":"string","description":"Source format (default auto).","enum":["auto","json","jsonc","jsonl","yaml","toml","toon"]},"to":{"type":"string","description":"Target format.","enum":["json","jsonc","jsonl","yaml","toml","toon"]},"pretty":{"type":"boolean","description":"Pretty/block-style output (default true)."}},"required":["text","to"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "detect",
			Title:       "Detect Config Format",
			Description: "Detect whether a text snippet is JSON, JSONC, JSONL, YAML, TOML, or TOON.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Configuration document text."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
