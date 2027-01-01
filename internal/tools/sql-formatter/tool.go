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
	Ops: []registry.Op{
		{
			Name:        "format",
			Title:       "Format or Minify SQL",
			Description: "Format or minify Standard SQL, PostgreSQL, MySQL, or SQLite queries (1 MiB cap).",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"SQL query text."},"dialect":{"type":"string","description":"SQL dialect: standard, postgresql, mysql, sqlite.","enum":["standard","postgresql","mysql","sqlite"]},"mode":{"type":"string","description":"Mode: format or minify (default format).","enum":["format","minify"]},"keyword_case":{"type":"string","description":"Keyword casing: upper, lower, preserve.","enum":["upper","lower","preserve"]},"indent":{"type":"string","description":"Indent style: 2, 4, tab.","enum":["2","4","tab"]}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
