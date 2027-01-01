// Package csseffects is the Box Shadow & CSS Gradient Generator tool: its
// catalog entry, page, and browser script.
package csseffects

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for Box Shadow & CSS Gradient Generator.
var Tool = registry.Tool{
	Slug:        "css-effects",
	Name:        "CSS Box Shadow & Gradient",
	Description: "Build multi-layer CSS box shadows and linear, radial or conic gradients with live canvas previews, presets, and copy-ready CSS declarations.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"css", "box-shadow", "shadow", "elevation", "inset", "gradient", "linear-gradient", "radial-gradient", "conic-gradient", "design", "ui", "stops"},
	Page:        page,
	Script:      script,
}
