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
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Table Format",
			Description: "Import CSV, TSV, or Markdown tables and export as aligned Markdown, compact Markdown, HTML, or CSV.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Input table text."},"from":{"type":"string","description":"Input format: auto, csv, tsv, or markdown (default csv).","enum":["auto","csv","tsv","markdown"]},"to":{"type":"string","description":"Output format: markdown-pretty, markdown-compact, html, or csv (default markdown-pretty).","enum":["markdown-pretty","markdown-compact","html","csv"]},"alignments":{"type":"array","description":"Optional per-column alignments (left, center, right).","items":{"type":"string","enum":["left","center","right"]}}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
