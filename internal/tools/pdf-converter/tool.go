// Package pdfconverter is the Images <-> PDF Converter & PDF Compressor tool:
// its catalog entry, page markup, and browser script.
package pdfconverter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for PDF Converter & Compressor.
var Tool = registry.Tool{
	Slug:        "pdf-converter",
	Name:        "PDF Converter & Compressor",
	Description: "Build multi-page PDFs from PNG, JPEG, and WebP images, render PDF pages to PNG/JPEG/WebP images, and compress PDFs locally with metadata stripping.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"pdf", "convert", "compress", "images to pdf", "pdf to images", "png", "jpeg", "webp", "zip", "shrink", "optimize", "metadata", "document"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "images_to_pdf",
			Title:       "Build PDF from Images",
			Description: "Assemble JPEG and PNG images into a multi-page PDF with configurable layout.",
			InputSchema: `{"type":"object","properties":{"input_paths":{"type":"array","description":"List of JPEG/PNG image paths relative to root.","items":{"type":"string"}},"page_size":{"type":"string","description":"Page size: fit, a4, or letter (default fit).","enum":["fit","a4","letter"]},"orientation":{"type":"string","description":"Orientation: auto, portrait, or landscape (default auto).","enum":["auto","portrait","landscape"]},"margin":{"type":"string","description":"Margin: none, small, or normal (default none).","enum":["none","small","normal"]},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["input_paths"]}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "compress",
			Title:       "Compress PDF",
			Description: "Compress a PDF by stripping metadata, flate-compressing streams, and recompressing embedded images.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"preset":{"type":"string","description":"Preset: light, medium, or strong (default medium).","enum":["light","medium","strong"]},"strip_metadata":{"type":"boolean","description":"Strip PDF metadata (default true)."},"compress_streams":{"type":"boolean","description":"Flate-compress content streams (default true)."},"recompress_images":{"type":"boolean","description":"Recompress embedded raster images (default true)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "inspect",
			Title:       "Inspect PDF Pages",
			Description: "Inspect PDF pages, dimensions, content operators, and embedded image objects.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"ranges":{"type":"string","description":"Optional page range filter."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "pdf_to_images",
			Title:       "Render PDF to Images (Browser-Only)",
			Description: "Not available in native Go: returns unsupported_in_native because PDF rasterization requires browser Canvas.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"format":{"type":"string","description":"Requested output image format (png, jpeg, webp)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
