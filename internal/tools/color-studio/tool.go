// Package colorstudio is the Color Converter, WCAG Contrast & Image Palette
// Studio tool: its catalog entry, page, and browser script.
package colorstudio

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for Color Studio.
var Tool = registry.Tool{
	Slug:        "color-studio",
	Name:        "Color Studio",
	Description: "Convert HEX, RGB, HSL, HSV, CMYK and OKLCH colors, check WCAG 2.1 contrast with accessible suggestions, and extract image palettes locally.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"color", "colour", "hex", "rgb", "hsl", "hsv", "cmyk", "oklch", "oklab", "wcag", "contrast", "accessibility", "a11y", "palette", "swatch", "harmony", "shades", "tints", "quantize", "css"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Color",
			Description: "Convert a CSS color across HEX, RGB, HSL, HSV, CMYK, and OKLCH with harmonies and tint/shade ramp.",
			InputSchema: `{"type":"object","properties":{"color":{"type":"string","description":"Color string (HEX, rgb(), hsl(), oklch(), etc.)."}},"required":["color"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "contrast",
			Title:       "Check WCAG Contrast",
			Description: "Compute WCAG 2.1 contrast ratio between foreground and background colors and suggest accessible alternatives.",
			InputSchema: `{"type":"object","properties":{"foreground":{"type":"string","description":"Foreground color."},"background":{"type":"string","description":"Background color."},"target_ratio":{"type":"number","description":"Target WCAG ratio for suggestion (default 4.5)."}},"required":["foreground","background"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
