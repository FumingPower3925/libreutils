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
	Ops: []registry.Op{
		{
			Name:        "compare",
			Title:       "Compare .env Files",
			Description: "Compare two .env files for missing, extra, and changed keys with optional masking and template export.",
			InputSchema: `{"type":"object","properties":{"left":{"type":"string","description":"Baseline .env content."},"right":{"type":"string","description":"Target .env content."},"sort_keys":{"type":"boolean","description":"Sort diff rows alphabetically by key."},"mask_values":{"type":"boolean","description":"Mask secret values in diff output (default true)."},"include_values":{"type":"boolean","description":"Include baseline values in missing-key template."}},"required":["left","right"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
