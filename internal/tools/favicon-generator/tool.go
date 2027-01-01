// Package favicongenerator is the Favicon Generator tool: its catalog entry,
// page, and browser script.
package favicongenerator

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for Favicon Generator.
var Tool = registry.Tool{
	Slug:        "favicon-generator",
	Name:        "Favicon Generator",
	Description: "Generate multi-size favicon.ico, PNG icons, apple-touch-icon, Android Chrome icons, site.webmanifest and HTML link tags from an image or monogram.",
	Category:    registry.CategoryImage,
	Engine:      registry.EngineCanvas,
	Keywords:    []string{"favicon", "ico", "icon", "apple-touch-icon", "manifest", "webmanifest", "pwa", "monogram", "png", "zip", "bundle", "browser", "tab"},
	Page:        page,
	Script:      script,
}
