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
}
