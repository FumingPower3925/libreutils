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
	Ops: []registry.Op{
		{
			Name:        "compare",
			Title:       "Compare Texts",
			Description: "Compute line-by-line diff operations and statistics between two texts.",
			InputSchema: `{"type":"object","properties":{"original":{"type":"string","description":"Original text."},"modified":{"type":"string","description":"Modified text."},"ignore_whitespace":{"type":"boolean","description":"Ignore whitespace differences."},"ignore_case":{"type":"boolean","description":"Compare lines case-insensitively."},"context_lines":{"type":"integer","description":"Context lines around changes (default 3)."}},"required":["original","modified"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "unified_patch",
			Title:       "Format Unified Patch",
			Description: "Generate a unified diff patch between two texts.",
			InputSchema: `{"type":"object","properties":{"original":{"type":"string","description":"Original text."},"modified":{"type":"string","description":"Modified text."},"old_name":{"type":"string","description":"Header filename for original text (default a/original)."},"new_name":{"type":"string","description":"Header filename for modified text (default b/modified)."},"ignore_whitespace":{"type":"boolean","description":"Ignore whitespace differences."},"ignore_case":{"type":"boolean","description":"Compare lines case-insensitively."},"context_lines":{"type":"integer","description":"Context lines around changes (default 3)."}},"required":["original","modified"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
