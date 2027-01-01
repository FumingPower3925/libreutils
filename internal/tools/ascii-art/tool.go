// Package asciiarttool is the ASCII Art & Box Drawing Generator tool: its
// catalog entry, its page and its script.
package asciiarttool

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry.
var Tool = registry.Tool{
	Slug:        "ascii-art",
	Name:        "ASCII Art & Box Drawing Generator",
	Description: "Render big ASCII text banners in three crisp fonts, wrap text in Unicode or ASCII boxes with titles, and turn indented outlines into directory trees.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"ascii", "art", "banner", "figlet", "box", "drawing", "unicode", "tree", "directory", "comment", "text", "generator"},
	Page:        page,
	Script:      script,
}
