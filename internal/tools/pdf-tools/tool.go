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
	Ops: []registry.Op{
		{
			Name:        "inspect",
			Title:       "Inspect PDF",
			Description: "Inspect page count, sizes, rotations, and document info of a PDF file.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "merge",
			Title:       "Merge PDFs",
			Description: "Merge two or more PDF files in order into a single PDF.",
			InputSchema: `{"type":"object","properties":{"input_paths":{"type":"array","description":"List of PDF paths relative to root to merge.","items":{"type":"string"}},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["input_paths"]}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "extract",
			Title:       "Extract and Rotate PDF Pages",
			Description: "Extract page ranges and optionally rotate pages (90, 180, 270 degrees CW) into a new PDF.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"ranges":{"type":"string","description":"Page ranges (e.g. '1-3, 5'); empty selects all pages."},"rotations":{"type":"object","description":"Map of 1-based page numbers (as strings) to CW degrees (90, 180, 270)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "split",
			Title:       "Split PDF",
			Description: "Split a PDF into separate files by range segments or individual pages.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"ranges":{"type":"string","description":"Range specification (e.g. '1-2, 3-4')."},"rotations":{"type":"object","description":"Optional per-page CW rotations."},"split_each_page":{"type":"boolean","description":"Write each page to its own PDF file."},"output_dir":{"type":"string","description":"Directory relative to root for output PDF files."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["output_dir"]}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
