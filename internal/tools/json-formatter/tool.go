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
	Ops: []registry.Op{
		{
			Name:        "format",
			Title:       "Format JSON",
			Description: "Format, minify, validate, or sort keys of a JSON document.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"JSON text to format or validate."},"indent":{"type":"string","description":"Indent string (e.g. '  ', '\\t'); empty minifies."},"sort_keys":{"type":"boolean","description":"Sort object keys lexicographically."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "query",
			Title:       "Query JSONPath",
			Description: "Evaluate a JSONPath expression against a JSON document.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"JSON text to query."},"path":{"type":"string","description":"JSONPath expression (e.g. $.items[*].name)."},"indent":{"type":"string","description":"Indent string for formatted match values."},"sort_keys":{"type":"boolean","description":"Sort object keys in output."}},"required":["text","path"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
