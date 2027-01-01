// Package caseconverter is the Slug and Case Converter tool: its catalog
// entry, its page and its script.
package caseconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Text is converted by a browser script;
// pkg/tools/caseconv is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "case-converter",
	Name:        "Slug and Case Converter",
	Description: "Turn text into a URL slug, camelCase, snake_case, kebab-case, Title Case and every other case at once, line by line, with one-click copy.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"case", "converter", "slug", "slugify", "url", "camelcase", "pascalcase", "snake_case", "kebab-case", "screaming", "cobol", "dot", "path", "title", "sentence", "uppercase", "lowercase", "capitalize", "transliterate", "diacritics", "accents", "identifier", "naming", "batch"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Case and Slug",
			Description: "Convert lines into URL slugs, camelCase, snake_case, kebab-case, PascalCase, Title Case, and more.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Text to convert (one or more lines)."},"separator":{"type":"string","description":"Slug separator: '-' or '_' (default '-').","enum":["-","_"]},"max_length":{"type":"integer","description":"Maximum slug length (0 for unlimited)."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
