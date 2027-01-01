// Package envcompare is the .env File Comparator tool: its catalog entry, its
// page and its script.
package envcompare

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "env-compare",
	Name:        ".env File Comparator",
	Description: "Compare two .env files locally to find missing, extra, and changed keys with masked values, duplicate warnings, and template export.",
	Category:    registry.CategoryPrivacy,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"env", "dotenv", "compare", "diff", "config", "secrets", "mask", "missing", "variables", "privacy"},
	Page:        page,
	Script:      script,
}
