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
	Description: "Remove hidden details such as location, camera, author and dates from photos, videos, audio and PDF files before you share them.",
	Category:    registry.CategoryPrivacy,
	Engine:      registry.EngineWASM,
	Keywords:    []string{"metadata", "exif", "gps", "location", "xmp", "iptc", "id3", "privacy", "strip", "remove", "clean", "photo", "pdf"},
	Modules:     []registry.WASMModule{{Name: "metadata-scrubber", Actions: []string{"scrub"}}},
	Page:        page,
	Script:      script,
}
