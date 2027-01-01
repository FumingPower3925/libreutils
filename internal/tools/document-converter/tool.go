// Package documentconverter is the Document Converter tool: its catalog entry,
// its page and its script.
package documentconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Documents are read and written by a browser
// script; pkg/tools/docconv is the Go reference the script is held to by the
// tests.
var Tool = registry.Tool{
	Slug:        "document-converter",
	Name:        "Document Converter",
	Description: "Convert Word documents, PDFs, Markdown, HTML and plain text to one another, with a structure preview and notes on what was lost, right in your browser.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"document", "docx", "word", "pdf", "markdown", "html", "text", "txt", "convert", "converter", "office", "export", "import", "page", "paper", "a4", "letter", "heading", "table", "libreoffice"},
	Page:        page,
	Script:      script,
}
