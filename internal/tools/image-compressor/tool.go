// Package imagecompressor is the Image Compressor tool: its catalog entry,
// its page and its script.
package imagecompressor

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Standard JPEG, WebP, AVIF and SVG paths use the
// browser's own canvas codecs; animated/static GIF optimization, lossy RGBA
// palette-quantized PNG, TIFF, BMP and ICO lazy-load the TinyGo module.
var Tool = registry.Tool{
	Slug:        "image-compressor",
	Name:        "Image Compressor",
	Description: "Compress, resize and convert JPEG, PNG, WebP, GIF, AVIF, BMP, TIFF, ICO and SVG images, including animated GIFs, lossy PNGs and batch ZIP export.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvasWASM,
	Keywords: []string{
		"image", "compress", "resize", "shrink", "jpeg", "jpg", "png", "webp",
		"gif", "animated", "avif", "bmp", "tiff", "ico", "favicon", "svg",
		"batch", "zip", "quantize", "quality", "optimize", "photo",
	},
	Modules: []registry.WASMModule{
		{Name: "image-compressor", Actions: []string{"compress", "decode", "encodeRGBA"}},
	},
	Page:   page,
	Script: script,
}
