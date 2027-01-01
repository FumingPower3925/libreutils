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
	Ops: []registry.Op{
		{
			Name:        "evaluate",
			Title:       "Evaluate Globs or .gitignore",
			Description: "Test glob patterns or .gitignore rules against file paths.",
			InputSchema: `{"type":"object","properties":{"patterns":{"type":"string","description":"Glob pattern or newline-separated .gitignore rules."},"paths":{"type":"string","description":"Newline-separated file paths to test."},"mode":{"type":"string","description":"Matching mode: glob or gitignore (default glob).","enum":["glob","gitignore"]},"case_insensitive":{"type":"boolean","description":"Match patterns case-insensitively."}},"required":["patterns","paths"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
