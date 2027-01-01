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
}
