// Package spreadsheetconverter is the Spreadsheet Converter tool: its catalog
// entry, its page and its script.
package spreadsheetconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Workbooks are read and written by a browser
// script; pkg/tools/sheetconv is the Go reference the script is held to by
// the tests.
var Tool = registry.Tool{
	Slug:        "spreadsheet-converter",
	Name:        "Spreadsheet Converter",
	Description: "Convert XLSX and ODS spreadsheets to and from CSV, TSV, JSON and Markdown tables, with a sheet preview, right in your browser.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"spreadsheet", "excel", "xlsx", "ods", "opendocument", "libreoffice", "csv", "tsv", "json", "markdown", "table", "sheet", "workbook", "convert", "converter", "export", "import", "office"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Spreadsheet",
			Description: "Convert between XLSX, ODS, CSV, TSV, JSON, and Markdown tables.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"text":{"type":"string","description":"Inline CSV, TSV, or JSON spreadsheet text."},"source_name":{"type":"string","description":"Source filename hint (e.g. sheet.csv, book.xlsx, book.ods)."},"target_format":{"type":"string","description":"Target format.","enum":["xlsx","ods","csv","tsv","json","md"]},"sheet":{"type":"integer","description":"0-based sheet index to export (default 0)."},"header":{"type":"boolean","description":"Treat first row as header (default true)."},"delimiter":{"type":"string","description":"CSV delimiter character (default ',')."},"bom":{"type":"boolean","description":"Prepend UTF-8 BOM to CSV output."},"objects":{"type":"boolean","description":"Emit JSON rows as objects keyed by header."},"pretty":{"type":"boolean","description":"Pretty-print JSON output (default true)."},"all_sheets":{"type":"boolean","description":"Include all sheets in JSON export."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["target_format"]}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
