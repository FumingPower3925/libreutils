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
}
