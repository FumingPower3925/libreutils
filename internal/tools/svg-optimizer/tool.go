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
	Ops: []registry.Op{
		{
			Name:        "optimize",
			Title:       "Optimize SVG",
			Description: "Optimize, clean, trim precision, and remap colors in SVG markup (5 MiB cap).",
			InputSchema: `{"type":"object","properties":{"svg":{"type":"string","description":"SVG markup."},"remove_xml_decl":{"type":"boolean","description":"Remove XML declaration."},"remove_comments":{"type":"boolean","description":"Remove XML comments."},"remove_metadata":{"type":"boolean","description":"Remove metadata elements."},"remove_empty_containers":{"type":"boolean","description":"Remove empty groups/containers."},"collapse_whitespace":{"type":"boolean","description":"Collapse redundant whitespace."},"remove_dimensions":{"type":"boolean","description":"Remove width/height attributes when viewBox exists."},"precision":{"type":"integer","description":"Decimal precision 0..6, or -1 to disable."},"recolor_map":{"type":"object","description":"Map of source color strings to replacement colors."},"use_current_color":{"type":"boolean","description":"Replace fills/strokes with currentColor."}},"required":["svg"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "extract_colors",
			Title:       "Extract SVG Colors",
			Description: "Extract unique color values referenced in an SVG document.",
			InputSchema: `{"type":"object","properties":{"svg":{"type":"string","description":"SVG markup."}},"required":["svg"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
