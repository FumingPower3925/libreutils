// Package archivemanager is the Archive Manager tool: its catalog entry, its
// page and its script.
package archivemanager

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "archive-manager",
	Name:        "Archive Manager",
	Description: "Inspect, search, preview and extract ZIP, 7z, RAR, TAR, ZST, XZ and BZ2 archives, or pack password-protected archives locally on your device.",
	Category:    registry.CategoryCompression,
	Engine:      registry.EngineWASM,
	Keywords: []string{
		"archive", "zip", "unzip", "7z", "7zip", "rar", "tar", "gzip", "gz", "tgz",
		"bzip2", "bz2", "tbz2", "xz", "txz", "zstd", "zst", "tzst", "lz4", "brotli", "br",
		"extract", "compress", "pack", "preview", "password", "aes", "encrypted",
	},
	Modules: []registry.WASMModule{{
		Name:    "archive-manager",
		Actions: []string{"list", "extractOne", "previewOne", "extractOpen", "extractNext", "extractClose", "create"},
	}},
	Page:   page,
	Script: script,
}
