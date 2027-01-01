// Package byteconverter is the Data Size and Byte Converter tool: its catalog
// entry, its page and its script.
package byteconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Sizes are converted by a browser script on exact
// fractions; pkg/tools/datasize is the Go reference the script is held to by
// the tests.
var Tool = registry.Tool{
	Slug:        "byte-converter",
	Name:        "Data Size and Byte Converter",
	Description: "Convert between KB and KiB, MB and MiB, GB and GiB and bits, see the 1000 against 1024 gap, and work out transfer times at any speed, in your browser.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"bytes", "byte", "bits", "bit", "size", "data", "storage", "kilobyte", "megabyte", "gigabyte", "terabyte", "petabyte", "kib", "mib", "gib", "tib", "si", "iec", "1000", "1024", "bandwidth", "mbps", "gbps", "transfer", "download", "speed", "time", "convert"},
	Page:        page,
	Script:      script,
}
