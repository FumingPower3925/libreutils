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
	Ops: []registry.Op{
		{
			Name:        "generate",
			Title:       "Generate UUID/ULID",
			Description: "Generate one or more UUID (v3, v4, v5, v7) or ULID identifiers.",
			InputSchema: `{"type":"object","properties":{"kind":{"type":"string","description":"Identifier kind (default uuidv4).","enum":["uuidv4","uuidv7","uuidv5","uuidv3","ulid"]},"count":{"type":"integer","description":"Number of IDs to generate (1..1000, default 1)."},"namespace":{"type":"string","description":"Namespace UUID or alias (dns, url, oid, x500) for v3/v5."},"name":{"type":"string","description":"Input name for deterministic v3/v5 UUIDs."},"style":{"type":"string","description":"UUID style: plain, compact, braces, urn.","enum":["plain","compact","braces","urn"]},"uppercase":{"type":"boolean","description":"Format hex digits in uppercase."},"export_format":{"type":"string","description":"Batch export format: newline, json, csv, sql.","enum":["newline","json","csv","sql"]}}}`,
			ReadOnly:    true,
		},
		{
			Name:        "inspect",
			Title:       "Inspect UUID/ULID",
			Description: "Validate and inspect a UUID or ULID (version, variant, embedded timestamp, fields).",
			InputSchema: `{"type":"object","properties":{"input":{"type":"string","description":"UUID or ULID string to inspect."}},"required":["input"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "convert",
			Title:       "Convert UUID and ULID",
			Description: "Convert between UUID and ULID representations.",
			InputSchema: `{"type":"object","properties":{"input":{"type":"string","description":"UUID or ULID string to convert."},"to":{"type":"string","description":"Target format: uuid or ulid.","enum":["uuid","ulid"]}},"required":["input","to"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
