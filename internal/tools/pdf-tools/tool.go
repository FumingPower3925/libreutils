// Package pdftools is the PDF Merge, Split & Rotate tool: its catalog entry,
// its page and its script.
package pdftools

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "pdf-tools",
	Name:        "PDF Merge, Split & Rotate",
	Description: "Merge multiple PDFs, reorder files, extract page ranges, split into separate files, and rotate pages 90, 180, or 270 degrees locally.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"pdf", "merge", "split", "extract", "rotate", "combine", "pages", "document", "file"},
	Page:        page,
	Script:      script,
}
