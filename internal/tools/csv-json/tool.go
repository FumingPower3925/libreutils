// Package csvjsonconverter is the CSV and JSON Converter tool: its catalog entry, its
// page and its script.
package csvjsonconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. The conversion is done by a browser script;
// pkg/tools/csvjson is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "csv-json",
	Name:        "CSV and JSON Converter",
	Description: "Convert CSV, TSV, semicolon and pipe separated data to JSON and back, with delimiter detection, type inference and a live table preview, in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"csv", "tsv", "json", "convert", "converter", "table", "delimiter", "semicolon", "pipe", "spreadsheet", "excel", "rfc4180", "flatten", "headers", "rows", "columns", "export"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "to_json",
			Title:       "CSV to JSON",
			Description: "Convert CSV, TSV, semicolon, or pipe-delimited text to JSON.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Delimited table text."},"delimiter":{"type":"string","description":"Field delimiter (',', ';', '\\t', '|'); empty auto-detects."},"header":{"type":"boolean","description":"Treat first row as column names (default true)."},"infer":{"type":"boolean","description":"Infer numbers, booleans, and null values."},"pretty":{"type":"boolean","description":"Pretty-print JSON output (default true)."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "from_json",
			Title:       "JSON to CSV",
			Description: "Flatten JSON arrays or objects into RFC 4180 delimited CSV.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"JSON array or object text."},"delimiter":{"type":"string","description":"Output field delimiter (default ',')."},"header":{"type":"boolean","description":"Write column header row (default true)."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
