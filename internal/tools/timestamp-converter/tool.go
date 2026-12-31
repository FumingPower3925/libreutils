// Package timestampconverter is the Unix Timestamp and Time Zone Converter
// tool: its catalog entry, its page and its script.
package timestampconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "timestamp-converter",
	Name:        "Unix Timestamp and Time Zone Converter",
	Description: "Convert Unix timestamps and dates both ways, read epoch seconds to nanoseconds, and compare any moment across time zones right in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"unix", "timestamp", "epoch", "time", "date", "datetime", "timezone", "time zone", "utc", "iso 8601", "rfc 3339", "rfc 2822", "milliseconds", "nanoseconds", "world clock", "relative", "converter", "offset"},
	Page:        page,
	Script:      script,
}
