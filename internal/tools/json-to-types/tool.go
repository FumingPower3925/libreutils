// Package jsontotypes is the JSON to Types tool: its catalog entry, its page
// and its script.
package jsontotypes

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. The types are inferred by a browser script;
// pkg/tools/jsontypes is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "json-to-types",
	Name:        "JSON to Go, TypeScript and JSON Schema",
	Description: "Paste a JSON sample and get Go structs, TypeScript types or a JSON Schema, with optional and nullable fields worked out from every item, in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"json", "types", "go", "golang", "struct", "typescript", "interface", "schema", "jsonschema", "generate", "generator", "codegen", "infer", "quicktype", "omitempty", "optional", "nullable", "model", "dto"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "infer",
			Title:       "Infer Types from JSON",
			Description: "Infer Go structs, TypeScript types, or JSON Schema (draft 2020-12) from a JSON sample.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"JSON sample."},"target":{"type":"string","description":"Output target: go, typescript, json_schema, or all (default all).","enum":["go","typescript","json_schema","all"]},"root_name":{"type":"string","description":"Top-level type name (default Root)."},"inline":{"type":"boolean","description":"Inline nested object types."},"omit_empty":{"type":"boolean","description":"Add omitempty to optional Go struct tags."},"alias":{"type":"boolean","description":"Emit TypeScript type aliases instead of interfaces."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
