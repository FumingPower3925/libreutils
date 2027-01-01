// Package imageconverter is the Batch Image Format Converter tool: its catalog
// entry, workspace page, and browser script.
package imageconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for Batch Image Format Converter.
var Tool = registry.Tool{
	Slug:        "image-converter",
	Name:        "Batch Image Format Converter",
	Description: "Convert batches of images between PNG, JPEG, WebP, AVIF, BMP, and multi-size ICO locally with resize, matte fill, EXIF stripping, and ZIP download.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"image", "convert", "batch", "png", "jpeg", "jpg", "webp", "avif", "bmp", "ico", "svg", "gif", "resize", "zip", "exif", "format"},
	Page:        page,
	Script:      script,
}
