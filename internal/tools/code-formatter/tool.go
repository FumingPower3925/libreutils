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
}
