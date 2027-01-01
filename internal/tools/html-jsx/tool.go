// Package htmljsxtool is the HTML <-> JSX Converter tool: its catalog entry,
// its page and its script.
package htmljsxtool

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "html-jsx",
	Name:        "HTML to JSX Converter",
	Description: "Convert bidirectionally between HTML and React JSX: attributes, inline style objects, SVG props, void elements, comments and component wrappers.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"html", "jsx", "react", "tsx", "convert", "converter", "classname", "svg", "style", "component"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert HTML and JSX",
			Description: "Convert markup between HTML and React JSX (1 MiB cap).",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"HTML or JSX markup."},"direction":{"type":"string","description":"Direction: html-to-jsx or jsx-to-html (default html-to-jsx).","enum":["html-to-jsx","jsx-to-html"]},"wrap_component":{"type":"boolean","description":"Wrap output in a React functional component."},"component_name":{"type":"string","description":"Component name when wrap_component is true."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
