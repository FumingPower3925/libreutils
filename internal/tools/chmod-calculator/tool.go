// Package chmodcalculator is the Chmod Permissions Calculator tool: its
// catalog entry, its page and its script.
package chmodcalculator

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Modes are converted by a browser script;
// pkg/tools/chmodtool is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "chmod-calculator",
	Name:        "Chmod Permissions Calculator",
	Description: "Tick read, write and execute for owner, group and public, or type an octal or symbolic mode, and get the chmod command and a warning for unsafe modes.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"chmod", "permissions", "permission", "unix", "linux", "file", "octal", "symbolic", "rwx", "setuid", "setgid", "sticky", "umask", "755", "644", "777", "chown", "ls", "posix", "security"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "parse",
			Title:       "Calculate Chmod Permissions",
			Description: "Convert octal or symbolic Unix file modes, compute umask, chmod commands, and security warnings.",
			InputSchema: `{"type":"object","properties":{"mode":{"type":"string","description":"Octal mode (e.g. 755, 4755) or symbolic mode (e.g. rwxr-xr-x)."},"path":{"type":"string","description":"Target path for generated chmod commands (default file)."},"recursive":{"type":"boolean","description":"Include -R flag in generated commands."}},"required":["mode"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
