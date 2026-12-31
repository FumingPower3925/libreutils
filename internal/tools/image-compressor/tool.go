// Package imagecompressor is the Image Compressor tool: its catalog entry,
// its page and its script.
package imagecompressor

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Images are decoded and encoded by the browser's
// own codecs through a canvas, which is what its engine declaration says.
var Tool = registry.Tool{
	Slug:        "image-compressor",
	Name:        "Image Compressor",
	Description: "Shrink JPEG, PNG and WebP images by choosing the format, the quality and the largest size, using the image codecs built into your browser.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"image", "compress", "resize", "shrink", "jpeg", "jpg", "png", "webp", "quality", "optimize", "photo"},
	Page:        page,
	Script:      script,
}
