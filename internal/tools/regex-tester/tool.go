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
}
