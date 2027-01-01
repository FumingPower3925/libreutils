// Package baseconverter is the Number Base Converter and Bit Visualizer tool:
// its catalog entry, its page and its script.
package baseconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Numbers are converted by a browser script on
// BigInt; pkg/tools/numbase is the Go reference the script is held to by the
// tests.
var Tool = registry.Tool{
	Slug:        "base-converter",
	Name:        "Number Base Converter and Bit Visualizer",
	Description: "Convert binary, octal, decimal, hexadecimal and any base from 2 to 36 without size limits, and flip the bits of an 8 to 64-bit value, in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"base", "radix", "binary", "octal", "decimal", "hex", "hexadecimal", "convert", "bigint", "bits", "bit", "twos", "complement", "endian", "endianness", "shift", "rotate", "byte", "integer", "64-bit", "128-bit"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Number Base",
			Description: "Convert arbitrary-precision integers between bases 2..36 with optional fixed-width bit layout.",
			InputSchema: `{"type":"object","properties":{"value":{"type":"string","description":"Integer value in from_base."},"from_base":{"type":"integer","description":"Source radix (2..36)."},"to_bases":{"type":"array","description":"Target radices (default [2, 8, 10, 16]).","items":{"type":"integer"}},"width":{"type":"integer","description":"Optional register bit width (8, 16, 32, or 64) for two's complement layout."}},"required":["value","from_base"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "bitwise",
			Title:       "Bitwise Operation",
			Description: "Apply shift, rotate, or bitwise NOT to a fixed-width integer register.",
			InputSchema: `{"type":"object","properties":{"value":{"type":"string","description":"Integer value in from_base."},"from_base":{"type":"integer","description":"Source radix (2..36)."},"width":{"type":"integer","description":"Register width: 8, 16, 32, or 64.","enum":[8,16,32,64]},"bitwise_op":{"type":"string","description":"Bitwise operation.","enum":["shl","shr","sar","rol","ror","not"]},"amount":{"type":"integer","description":"Shift/rotate bit count (ignored for not)."}},"required":["value","from_base","width","bitwise_op"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
