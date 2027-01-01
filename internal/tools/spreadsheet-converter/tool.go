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
}
