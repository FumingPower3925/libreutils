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
	Ops: []registry.Op{
		{
			Name:        "list",
			Title:       "List Archive Entries",
			Description: "List entries in ZIP, 7z, RAR, TAR, GZ, ZST, XZ, BZ2, LZ4, or Brotli archives.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"filename":{"type":"string","description":"Optional filename hint for format detection."},"format":{"type":"string","description":"Optional archive format override."},"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"max_files":{"type":"integer","description":"Maximum entries to list."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "extract_one",
			Title:       "Extract Single Entry",
			Description: "Extract one sanitized entry from an archive to a file or inline base64.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"filename":{"type":"string","description":"Optional filename hint."},"entry_name":{"type":"string","description":"Archive entry path to extract."},"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."},"max_bytes":{"type":"integer","description":"Optional byte cap for preview/extraction."}},"required":["entry_name"]}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "extract_all",
			Title:       "Extract Archive",
			Description: "Extract all archive entries safely into output_dir under root with path sanitization and size/count caps.",
			InputSchema: `{"type":"object","properties":{"input_path":{"type":"string","description":"Input file path relative to root."},"input_base64":{"type":"string","description":"Inline base64 input (up to inline limit)."},"filename":{"type":"string","description":"Optional filename hint."},"output_dir":{"type":"string","description":"Target directory relative to root."},"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."},"max_files":{"type":"integer","description":"Maximum entries to extract."},"max_total_bytes":{"type":"integer","description":"Maximum combined extracted bytes."}},"required":["output_dir"]}`,
			Idempotent:  true,
			Writes:      true,
		},
		{
			Name:        "create",
			Title:       "Create Archive",
			Description: "Create ZIP (with optional AES-256 password), TAR, TAR.GZ/ZST/XZ/BZ2, GZ, ZST, XZ, or BZ2 archives.",
			InputSchema: `{"type":"object","properties":{"input_paths":{"type":"array","description":"Files relative to root to include.","items":{"type":"string"}},"format":{"type":"string","description":"Archive format (zip, tar, tar.gz, tar.zst, tar.xz, tar.bz2, gz, zst, xz, bz2)."},"level":{"type":"string","description":"Compression level: store, fast, default, best.","enum":["store","fast","default","best"]},"password":{"type":"string","description":"Password or secret string."},"password_env":{"type":"string","description":"Name of environment variable holding the password/secret."},"password_file":{"type":"string","description":"Path relative to root of file containing the password/secret."},"output_path":{"type":"string","description":"Output file path relative to root."},"overwrite":{"type":"boolean","description":"Allow replacing an existing output file (default false)."},"create_dirs":{"type":"boolean","description":"Create missing parent directories for output_path (default false)."}},"required":["input_paths","format"]}`,
			Idempotent:  true,
			Writes:      true,
		},
	},
}
