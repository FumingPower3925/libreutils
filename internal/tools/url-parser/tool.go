// Package urlparser is the URL Parser and Builder tool: its catalog entry,
// its page and its script.
package urlparser

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. A URL is split, edited and written back by a
// browser script; pkg/tools/urltool is the Go reference the script is held to
// by the tests.
var Tool = registry.Tool{
	Slug:        "url-parser",
	Name:        "URL Parser and Builder",
	Description: "Split a URL into scheme, host, port, path, query and fragment, edit any part or query parameter, and encode or decode URL text, right in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"url", "uri", "parse", "parser", "builder", "query", "params", "parameters", "querystring", "percent", "encode", "decode", "encodeuricomponent", "urlencode", "hostname", "port", "path", "fragment", "hash", "origin", "link", "ipv6", "oauth"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "parse",
			Title:       "Parse URL",
			Description: "Split a URL into scheme, authority, path segments, query parameters, fragment, and warnings.",
			InputSchema: `{"type":"object","properties":{"url":{"type":"string","description":"URL to parse."}},"required":["url"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "build_query",
			Title:       "Build Query String",
			Description: "Build and optionally sort a URL query string from key/value parameter pairs.",
			InputSchema: `{"type":"object","properties":{"params":{"type":"array","description":"List of {key, value} query parameter objects.","items":{"type":"object","properties":{"key":{"type":"string"},"value":{"type":"string"}}}},"plus_for_space":{"type":"boolean","description":"Encode spaces as '+' instead of '%20'."},"reencode":{"type":"boolean","description":"Re-encode all parameter keys and values."},"sort":{"type":"boolean","description":"Sort parameters by key."}},"required":["params"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "encode_decode",
			Title:       "Percent-Encode or Decode",
			Description: "Percent-encode or decode URLs, components, or form values.",
			InputSchema: `{"type":"object","properties":{"action":{"type":"string","description":"Transform action.","enum":["encode_uri","encode_component","encode_form","decode","decode_form"]},"text":{"type":"string","description":"Text to transform."}},"required":["action","text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
