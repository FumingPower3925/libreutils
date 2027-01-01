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
}
