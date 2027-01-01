// Package metadatascrubber is the Metadata Scrubber tool: its catalog entry,
// its page and its script.
package metadatascrubber

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "metadata-scrubber",
	Name:        "Metadata Scrubber",
	Description: "Inspect and remove location, camera, author and dates from photos, videos, audio, PDF and Office documents before you share them.",
	Category:    registry.CategoryPrivacy,
	Engine:      registry.EngineWASM,
	Keywords: []string{
		"metadata", "exif", "gps", "location", "xmp", "iptc", "id3", "privacy", "strip", "remove", "clean",
		"photo", "pdf", "heic", "avif", "tiff", "gif", "svg", "docx", "xlsx", "pptx", "odt", "flac", "ogg", "opus", "mkv", "webm",
	},
	Modules: []registry.WASMModule{{Name: "metadata-scrubber", Actions: []string{"scrub"}}},
	Page:    page,
	Script:  script,
	Ops: []registry.Op{
		{
			Name:        "detect",
			Title:       "Detect Media Format",
			Description: "Detect whether a file is a format recognized by the metadata scrubber.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "scrub",
			Title:       "Scrub File Metadata",
			Description: "Strip identifying EXIF, GPS, XMP, ID3, PDF, and Office metadata without re-encoding content.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}}}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
