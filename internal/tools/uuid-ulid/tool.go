// Package uuidulidtool is the UUID / ULID Generator tool: its catalog entry,
// its page and its script.
package uuidulidtool

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "uuid-ulid",
	Name:        "UUID / ULID Generator",
	Description: "Generate monotonic UUID v7, UUID v4, UUID v5 and ULIDs with Web Crypto, inspect versions and timestamps, and convert losslessly between UUID and ULID.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineWebCrypto,
	Keywords:    []string{"uuid", "ulid", "guid", "uuidv7", "uuidv4", "uuidv5", "identifier", "rfc9562", "crockford", "base32", "monotonic", "timestamp", "inspect", "convert", "generator"},
	Page:        page,
	Script:      script,
}
