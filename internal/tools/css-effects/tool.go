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
	Ops: []registry.Op{
		{
			Name:        "shadow",
			Title:       "Format Box Shadow",
			Description: "Validate and format multi-layer CSS box-shadow declarations.",
			InputSchema: `{"type":"object","properties":{"layers":{"type":"array","description":"Shadow layer objects ({offsetX, offsetY, blur, spread, color, opacity, inset}).","items":{"type":"object"}}},"required":["layers"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "gradient",
			Title:       "Format CSS Gradient",
			Description: "Validate and format CSS linear, radial, or conic gradients.",
			InputSchema: `{"type":"object","properties":{"kind":{"type":"string","description":"Gradient type.","enum":["linear","radial","conic"]},"angle":{"type":"number","description":"Angle in degrees."},"stops":{"type":"array","description":"Color stops ({color, position}).","items":{"type":"object"}},"reverse":{"type":"boolean","description":"Reverse gradient stop order."}},"required":["kind","stops"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
