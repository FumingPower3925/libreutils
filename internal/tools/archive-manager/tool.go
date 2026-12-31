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
	Description: "Look inside ZIP, TAR, GZIP and BZIP2 archives, extract their files, and pack new ZIP or TAR.GZ archives, all on your own device.",
	Category:    registry.CategoryCompression,
	Engine:      registry.EngineWASM,
	Keywords:    []string{"archive", "zip", "unzip", "tar", "gzip", "gz", "bzip2", "bz2", "tgz", "extract", "compress", "pack"},
	Modules:     []registry.WASMModule{{Name: "archive-manager", Actions: []string{"list", "extract", "create"}}},
	Page:        page,
	Script:      script,
}
