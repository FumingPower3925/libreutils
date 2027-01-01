// Package aspectratiotool is the Aspect Ratio Calculator tool: its catalog
// entry, its page and its script.
package aspectratiotool

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Sizes are worked out by a browser script;
// pkg/tools/aspectratio is the Go reference the script is held to by the
// tests.
var Tool = registry.Tool{
	Slug:        "aspect-ratio",
	Name:        "Aspect Ratio Calculator",
	Description: "Simplify a width and height to an exact ratio like 16:9, see megapixels and orientation, resize proportionally and copy the CSS aspect-ratio rule.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"aspect", "ratio", "aspect-ratio", "resolution", "resize", "proportional", "scale", "screen", "video", "photo", "image", "width", "height", "megapixels", "orientation", "landscape", "portrait", "16:9", "4:3", "css", "gcd", "crop"},
	Page:        page,
	Script:      script,
}
