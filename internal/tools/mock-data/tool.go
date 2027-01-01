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
}
