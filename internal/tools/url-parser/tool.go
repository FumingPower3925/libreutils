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
}
