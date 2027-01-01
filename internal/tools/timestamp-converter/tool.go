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
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Timestamp",
			Description: "Convert a Unix epoch timestamp or calendar date across IANA time zones.",
			InputSchema: `{"type":"object","properties":{"input":{"type":"string","description":"Unix timestamp (s/ms/us/ns) or date string."},"unit":{"type":"string","description":"Unit for bare numbers: auto, s, ms, us, ns.","enum":["auto","s","ms","us","ns"]},"zone":{"type":"string","description":"Reference IANA time zone (default UTC)."},"zones":{"type":"array","description":"Additional IANA time zones to compare.","items":{"type":"string"}}},"required":["input"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "now",
			Title:       "Current Timestamp",
			Description: "Return the current Unix timestamp and formatted time in requested IANA time zones.",
			InputSchema: `{"type":"object","properties":{"zone":{"type":"string","description":"Reference IANA time zone (default UTC)."},"zones":{"type":"array","description":"Additional IANA time zones to include.","items":{"type":"string"}}}}`,
			ReadOnly:    true,
		},
	},
}
