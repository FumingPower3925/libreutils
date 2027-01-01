// Package encodingconverter is the Encoding Detector and Converter tool: its
// catalog entry, its page and its script.
package encodingconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Encoding detection, BOM/line-ending analysis,
// mojibake diagnostics and re-encoding run locally in the browser;
// pkg/tools/encodingconv is the Go reference engine the script is held to.
var Tool = registry.Tool{
	Slug:        "encoding-converter",
	Name:        "Encoding Detector and Converter",
	Description: "Detect BOM, UTF-8 validity, Windows-1252, ISO-8859-1/15, UTF-16/32 and line endings, inspect byte offsets, and convert text files locally.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"encoding", "charset", "detector", "converter", "utf8", "utf16", "utf32", "bom", "windows-1252", "cp1252", "latin1", "iso-8859-1", "iso-8859-15", "ascii", "mojibake", "crlf", "lf", "hex", "base64", "file"},
	Page:        page,
	Script:      script,
}
