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
	Ops: []registry.Op{
		{
			Name:        "inspect",
			Title:       "Inspect Text Encoding",
			Description: "Detect BOM, UTF-8 validity, legacy encodings (Windows-1252, ISO-8859, UTF-16/32), and line endings.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Plain UTF-8 text input."},"input_hex":{"type":"string","description":"Hex-encoded raw bytes."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"input_path":{"type":"string","description":"Input file path relative to root."},"source_encoding":{"type":"string","description":"Optional source encoding override (e.g. utf-8, windows-1252, utf-16le)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "convert",
			Title:       "Convert Text Encoding",
			Description: "Convert text or binary bytes between character encodings and line-ending styles.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Plain UTF-8 text input."},"input_hex":{"type":"string","description":"Hex-encoded raw bytes."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"input_path":{"type":"string","description":"Input file path relative to root."},"source_encoding":{"type":"string","description":"Optional source encoding override."},"target_encoding":{"type":"string","description":"Target encoding (e.g. utf-8, utf-8-bom, utf-16le, utf-16be, windows-1252, iso-8859-1)."},"line_ending":{"type":"string","description":"Target line endings: preserve, lf, crlf, cr.","enum":["preserve","lf","crlf","cr"]},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["target_encoding"]}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
