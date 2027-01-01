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
	Ops: []registry.Op{
		{
			Name:        "compress",
			Title:       "Compress Image",
			Description: "Compress and resize JPEG, PNG, WebP (decode), GIF, BMP, TIFF, or ICO to JPEG, PNG, GIF, ICO, or BMP. WebP/AVIF output and SVG rasterization are browser-only.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"format":{"type":"string","description":"Output format: auto, jpeg, png, gif, ico, bmp (webp/avif return unsupported_in_native)."},"quality":{"type":"integer","description":"Quality 1..100 (default 82)."},"max_width":{"type":"integer","description":"Optional maximum width (proportional downscale only)."},"max_height":{"type":"integer","description":"Optional maximum height (proportional downscale only)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
