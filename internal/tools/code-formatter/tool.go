// Package codeformatter is the JavaScript / CSS / HTML Minifier & Beautifier
// tool: its catalog entry, its page and its script.
package codeformatter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "code-formatter",
	Name:        "JavaScript, CSS & HTML Formatter",
	Description: "Beautify or minify HTML, CSS and JavaScript locally with lexer-safe handling of strings, templates, regexes, calc() and raw tags plus byte savings.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"html", "css", "javascript", "js", "minify", "minifier", "beautify", "beautifier", "format", "formatter", "pretty", "compress"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "format",
			Title:       "Format or Minify Code",
			Description: "Beautify or minify JavaScript, CSS, or HTML using lexer-safe formatting (1 MiB cap).",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Source code text."},"language":{"type":"string","description":"Language: js, css, or html.","enum":["js","css","html"]},"mode":{"type":"string","description":"Mode: beautify or minify (default beautify).","enum":["beautify","minify"]},"indent":{"type":"string","description":"Indent style: 2, 4, tab.","enum":["2","4","tab"]}},"required":["text","language"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
