// Package jsonformatter is the JSON Formatter, Validator and Path Query tool:
// its catalog entry, its page and its script.
package jsonformatter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "json-formatter",
	Name:        "JSON Formatter, Validator and Path Query",
	Description: "Format, minify, validate and sort JSON, browse it as a collapsible tree, copy node paths and run JSONPath queries right in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"json", "format", "prettify", "beautify", "minify", "validate", "lint", "sort", "tree", "viewer", "jsonpath", "query", "path", "filter"},
	Page:        page,
	Script:      script,
}
