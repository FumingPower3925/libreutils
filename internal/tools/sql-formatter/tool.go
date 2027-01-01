// Package sqlformatter is the SQL Formatter & Minifier tool: its catalog entry,
// its page and its script.
package sqlformatter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "sql-formatter",
	Name:        "SQL Formatter & Minifier",
	Description: "Format or minify SQL across Standard SQL, PostgreSQL, MySQL and SQLite with keyword casing, indent options and safe string and comment lexing.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"sql", "format", "formatter", "beautify", "pretty", "minify", "postgresql", "mysql", "sqlite", "cte", "query"},
	Page:        page,
	Script:      script,
}
