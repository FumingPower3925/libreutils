// Package linetoolkit is the Line-Based Text Toolkit: its catalog entry,
// its page and its script.
package linetoolkit

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Line operations run locally in the browser;
// pkg/tools/linetool is the Go reference engine the script is held to by tests.
var Tool = registry.Tool{
	Slug:        "line-toolkit",
	Name:        "Line-Based Text Toolkit",
	Description: "Sort, naturally order, deduplicate, count frequencies, filter with regex, trim, wrap, number, split and join text lines with live before/after stats.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"line", "lines", "sort", "natural", "deduplicate", "dedup", "uniq", "frequency", "count", "filter", "grep", "regex", "trim", "blank", "prefix", "suffix", "wrap", "number", "join", "split", "text"},
	Page:        page,
	Script:      script,
}
