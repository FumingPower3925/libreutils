// Package favicongenerator is the Favicon Generator tool: its catalog entry,
// page, and browser script.
package favicongenerator

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for Favicon Generator.
var Tool = registry.Tool{
	Slug:        "favicon-generator",
	Name:        "Favicon Generator",
	Description: "Generate multi-size favicon.ico, PNG icons, apple-touch-icon, Android Chrome icons, site.webmanifest and HTML link tags from an image or monogram.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"favicon", "ico", "icon", "apple-touch-icon", "manifest", "webmanifest", "pwa", "monogram", "png", "zip", "bundle", "browser", "tab"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "build_ico",
			Title:       "Build favicon.ico",
			Description: "Resize a PNG/JPEG/WebP/GIF/BMP/TIFF source image and assemble a multi-size favicon.ico.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"sizes":{"type":"array","description":"Square icon sizes in px (default [16, 32, 48]).","items":{"type":"integer"}},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "build_bundle",
			Title:       "Build Favicon ZIP Bundle",
			Description: "Build a complete favicon ZIP bundle (favicon.ico, standard PNG sizes, site.webmanifest) and HTML tags from a source image.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"name":{"type":"string","description":"Application name for site.webmanifest."},"short_name":{"type":"string","description":"Short application name."},"theme_color":{"type":"string","description":"Theme hex color (e.g. #ffffff)."},"background_color":{"type":"string","description":"Background hex color (e.g. #ffffff)."},"path_prefix":{"type":"string","description":"URL path prefix for icons (default /)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "manifest",
			Title:       "Build Web Manifest",
			Description: "Generate a site.webmanifest JSON document.",
			InputSchema: `{"type":"object","properties":{"name":{"type":"string","description":"Application name."},"short_name":{"type":"string","description":"Short application name."},"theme_color":{"type":"string","description":"Theme hex color (e.g. #ffffff)."},"background_color":{"type":"string","description":"Background hex color (e.g. #ffffff)."},"path_prefix":{"type":"string","description":"URL path prefix (default /)."}},"required":["name"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "html_tags",
			Title:       "Generate Favicon HTML Tags",
			Description: "Generate HTML <link> and <meta> tags for favicons and web manifest.",
			InputSchema: `{"type":"object","properties":{"path_prefix":{"type":"string","description":"URL path prefix (default /)."},"theme_color":{"type":"string","description":"Optional theme hex color."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "monogram",
			Title:       "Validate Monogram (Rendering Browser-Only)",
			Description: "Validate monogram icon options; rendering a monogram requires browser Canvas2D and returns unsupported_in_native unless validate_only is true.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"1-2 character monogram text."},"shape":{"type":"string","description":"Icon shape: square, rounded, or circle.","enum":["square","rounded","circle"]},"background":{"type":"string","description":"Background hex color (e.g. #2563eb)."},"foreground":{"type":"string","description":"Foreground hex color (e.g. #ffffff)."},"validate_only":{"type":"boolean","description":"Only validate parameters without attempting Canvas rendering."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
