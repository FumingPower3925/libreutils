// Package regextester is the Regex Tester and Explainer tool: its catalog
// entry, its page and its script.
package regextester

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "regex-tester",
	Name:        "Regex Tester and Explainer",
	Description: "Test regular expressions with live match and capture group highlights, replacement previews, and a plain-English pattern explainer in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"regex", "regexp", "regular", "expression", "pattern", "match", "capture", "group", "replace", "explain", "tester", "debugger", "flags"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "test",
			Title:       "Test Regex",
			Description: "Find all matches and capture groups of a regular expression against text.",
			InputSchema: `{"type":"object","properties":{"pattern":{"type":"string","description":"Regular expression pattern."},"flags":{"type":"string","description":"Regex flags (e.g. g, i, m, s, u)."},"text":{"type":"string","description":"Input text to match against."}},"required":["pattern","text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "replace",
			Title:       "Regex Replace",
			Description: "Replace regular expression matches using a replacement template.",
			InputSchema: `{"type":"object","properties":{"pattern":{"type":"string","description":"Regular expression pattern."},"flags":{"type":"string","description":"Regex flags."},"text":{"type":"string","description":"Input text."},"template":{"type":"string","description":"Replacement template (supports $&, $1, $<name>)."}},"required":["pattern","text","template"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "explain",
			Title:       "Explain Regex",
			Description: "Parse an ECMAScript regular expression into a plain-English AST explanation.",
			InputSchema: `{"type":"object","properties":{"pattern":{"type":"string","description":"Regular expression pattern."},"flags":{"type":"string","description":"Regex flags."}},"required":["pattern"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
