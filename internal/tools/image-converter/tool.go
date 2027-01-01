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
	Ops: []registry.Op{
		{
			Name:        "convert",
			Title:       "Convert Image Format",
			Description: "Convert JPEG, PNG, WebP (decode), GIF, BMP, TIFF, or ICO to PNG, JPEG, GIF, BMP, or multi-size ICO. WebP/AVIF output and SVG rasterization are browser-only.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"target_format":{"type":"string","description":"Target format: png, jpeg, gif, bmp, ico (webp/avif return unsupported_in_native)."},"quality":{"type":"integer","description":"Quality 1..100 for JPEG/PNG/GIF (default 90)."},"resize_mode":{"type":"string","description":"Resize mode: none, fit, contain, exact.","enum":["none","fit","contain","exact"]},"width":{"type":"integer","description":"Target width in pixels."},"height":{"type":"integer","description":"Target height in pixels."},"lock_aspect":{"type":"boolean","description":"Preserve aspect ratio when resizing."},"matte":{"type":"string","description":"Hex matte background color for opaque outputs (e.g. #ffffff)."},"ico_sizes":{"type":"array","description":"Square pixel sizes for multi-size ICO (default [16, 32, 48]).","items":{"type":"integer"}},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["target_format"]}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
