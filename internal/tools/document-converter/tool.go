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
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Document",
			Description: "Convert between DOCX, PDF (text extraction / PDF output), Markdown, HTML, and plain text.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"text":{"type":"string","description":"Inline Markdown, HTML, or plain text document."},"source_name":{"type":"string","description":"Source filename hint for format detection (e.g. doc.md, doc.html, doc.docx)."},"target_format":{"type":"string","description":"Target format.","enum":["docx","pdf","html","md","txt"]},"page_size":{"type":"string","description":"Page size for PDF/DOCX output: a4 or letter.","enum":["a4","letter"]},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["target_format"]}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
