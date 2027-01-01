// Package mockdata is the JSON Mock Data Generator tool: its catalog entry,
// its page and its script.
package mockdata

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. The data is made by a browser script;
// pkg/tools/mockdata is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "mock-data",
	Name:        "JSON Mock Data Generator",
	Description: "Build a schema of fields and generate realistic test data as JSON, JSON Lines or CSV, with a seed that makes every data set reproducible, in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"mock", "fake", "faker", "dummy", "sample", "test", "data", "generator", "random", "seed", "json", "jsonl", "csv", "schema", "fixture", "uuid", "name", "email", "seeded", "deterministic"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "generate",
			Title:       "Generate Mock Data",
			Description: "Generate 1 to 500 rows of realistic fake data from a field schema as JSON, JSONL, or CSV.",
			InputSchema: `{"type":"object","properties":{"fields":{"type":"array","description":"Schema field definitions ({name, type, min?, max?, decimals?, values?}).","items":{"type":"object"}},"count":{"type":"integer","description":"Number of rows (1..500, default 10)."},"seed":{"type":"string","description":"Optional seed string for deterministic output."},"format":{"type":"string","description":"Output format: json, jsonl, or csv (default json).","enum":["json","jsonl","csv"]},"pretty":{"type":"boolean","description":"Pretty-print JSON output (default true)."}},"required":["fields"]}`,
			ReadOnly:    true,
		},
	},
}
