// Package cssunits is the CSS Unit Converter tool: its catalog entry, its
// page and its script.
package cssunits

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Lengths are converted by a browser script;
// pkg/tools/cssunit is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "css-units",
	Name:        "CSS Unit Converter and Fluid clamp() Calculator",
	Description: "Convert px, rem, em, %, pt, pc, cm, mm, in, vw, vh, vmin and vmax both ways, and build a fluid clamp() font size rule, right in your browser.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"css", "unit", "units", "converter", "px", "rem", "em", "pt", "vw", "vh", "vmin", "vmax", "percent", "pixel", "point", "pica", "inch", "centimeter", "millimeter", "viewport", "font", "size", "fluid", "clamp", "typography", "responsive", "dpi"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert CSS Units",
			Description: "Convert a CSS length across px, rem, em, %, pt, pc, cm, mm, in, vw, vh, vmin, and vmax.",
			InputSchema: `{"type":"object","properties":{"value":{"type":"number","description":"Numeric length value."},"from":{"type":"string","description":"Source CSS unit.","enum":["px","rem","em","%","pt","pc","cm","mm","in","vw","vh","vmin","vmax"]},"root_font":{"type":"number","description":"Root font size in px (default 16)."},"parent_font":{"type":"number","description":"Parent font size in px (default 16)."},"viewport_w":{"type":"number","description":"Viewport width in px (default 1440)."},"viewport_h":{"type":"number","description":"Viewport height in px (default 900)."},"dpi":{"type":"number","description":"Display DPI (default 96)."}},"required":["value","from"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "clamp",
			Title:       "Build Fluid clamp()",
			Description: "Calculate a fluid CSS clamp() rule and optionally evaluate it at a viewport width.",
			InputSchema: `{"type":"object","properties":{"min_size":{"type":"number","description":"Minimum size in px."},"max_size":{"type":"number","description":"Maximum size in px."},"min_viewport":{"type":"number","description":"Minimum viewport width in px."},"max_viewport":{"type":"number","description":"Maximum viewport width in px."},"root_font":{"type":"number","description":"Root font size in px (default 16)."},"sample_viewport":{"type":"number","description":"Optional viewport width in px at which to evaluate the clamp."}},"required":["min_size","max_size","min_viewport","max_viewport"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
