// Package diffchecker is the Diff Checker tool: its catalog entry, its page
// and its script.
package diffchecker

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "diff-checker",
	Name:        "Diff Checker",
	Description: "Compare two texts or files side by side or unified with inline word highlights, whitespace and case toggles, and unified .patch export.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"diff", "compare", "patch", "unified", "side-by-side", "merge", "text", "lines", "changes", "myers"},
	Page:        page,
	Script:      script,
}
