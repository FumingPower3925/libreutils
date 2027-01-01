// Package mdtabletool is the Markdown Table Generator tool: its catalog entry,
// its page and its script.
package mdtabletool

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "markdown-table",
	Name:        "Markdown Table Generator",
	Description: "Build and edit Markdown tables in a live grid with column alignment, import CSV, TSV or Markdown tables, and export to aligned Markdown, HTML or CSV.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"markdown", "table", "generator", "csv", "tsv", "html", "editor", "grid", "gfm", "align", "import", "export"},
	Page:        page,
	Script:      script,
}
