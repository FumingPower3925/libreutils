// Package checksumgenerator is the Checksum Generator tool: its catalog
// entry, its page and its script.
package checksumgenerator

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "checksum-generator",
	Name:        "Checksum Generator",
	Description: "Compute and verify MD5, SHA-1, SHA-2 and SHA-3 checksums of text and of files of any size, without the file ever leaving your device.",
	Category:    registry.CategoryFile,
	Engine:      registry.EngineWASM,
	Keywords:    []string{"checksum", "hash", "digest", "md5", "sha1", "sha256", "sha512", "sha3", "verify", "integrity"},
	Modules:     []registry.WASMModule{{Name: "crypto-hash", Actions: []string{"hashInit", "hashUpdate", "hashFinal", "hashAbort"}}},
	Page:        page,
	Script:      script,
}
