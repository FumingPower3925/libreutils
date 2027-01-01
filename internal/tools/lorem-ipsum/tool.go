// Package loremtool is the Lorem Ipsum & Placeholder Data Generator tool: its
// catalog entry, its page and its script.
package loremtool

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "lorem-ipsum",
	Name:        "Lorem Ipsum & Placeholder Data Generator",
	Description: "Generate deterministic Lorem Ipsum or plain English placeholder copy and create offline SVG or PNG placeholder images with custom dimensions and colors.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"lorem", "ipsum", "placeholder", "dummy", "text", "copy", "svg", "png", "image", "seed", "html", "generator"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "generate_text",
			Title:       "Generate Placeholder Text",
			Description: "Generate Lorem Ipsum or tech/product placeholder text with optional seed.",
			InputSchema: `{"type":"object","properties":{"corpus":{"type":"string","description":"Text corpus: lorem or english (default lorem).","enum":["lorem","english"]},"unit":{"type":"string","description":"Output unit: paragraphs, sentences, words, or bullets.","enum":["paragraphs","sentences","words","bullets"]},"count":{"type":"integer","description":"Number of units to generate (default 3)."},"start_classic":{"type":"boolean","description":"Start with 'Lorem ipsum dolor sit amet...'."},"wrap_html":{"type":"boolean","description":"Wrap units in HTML tags."},"seed":{"type":"string","description":"Optional seed for repeatable output."}}}`,
			ReadOnly:    true,
		},
		{
			Name:        "generate_svg",
			Title:       "Generate Placeholder SVG",
			Description: "Generate an offline placeholder SVG graphic with custom dimensions and colors.",
			InputSchema: `{"type":"object","properties":{"width":{"type":"integer","description":"Width in pixels (default 640)."},"height":{"type":"integer","description":"Height in pixels (default 360)."},"label":{"type":"string","description":"Optional center label."},"background":{"type":"string","description":"Background hex color."},"foreground":{"type":"string","description":"Foreground hex color."},"guides":{"type":"boolean","description":"Include diagonal guide lines."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
