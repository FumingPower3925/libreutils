// Package svgoptimizer is the SVG Optimizer & Recolor tool: its catalog entry,
// page, and browser script.
package svgoptimizer

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for SVG Optimizer & Recolor.
var Tool = registry.Tool{
	Slug:        "svg-optimizer",
	Name:        "SVG Optimizer & Recolor",
	Description: "Clean SVG markup, strip editor metadata, trim path precision, remap fill and stroke colors or switch to currentColor, and preview safely offline.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"svg", "optimize", "optimizer", "minify", "compress", "recolor", "currentcolor", "vector", "xml", "inkscape", "figma", "sketch", "viewbox", "path", "icon"},
	Page:        page,
	Script:      script,
}
