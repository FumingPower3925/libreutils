// Package globtester is the Glob Pattern Tester tool: its catalog entry,
// its page and its script.
package globtester

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "glob-tester",
	Name:        "Glob Pattern & .gitignore Tester",
	Description: "Test glob patterns (*, ?, **, character classes, braces) and ordered .gitignore rules against file paths with matched, ignored and rule-index feedback.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"glob", "gitignore", "wildcard", "globstar", "pattern", "path", "match", "ignore", "brace", "files"},
	Page:        page,
	Script:      script,
}
