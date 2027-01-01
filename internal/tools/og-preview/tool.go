// Package ogpreview is the Open Graph / Meta Tag Previewer tool: its catalog
// entry, page, and browser script.
package ogpreview

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry for Open Graph / Meta Tag Previewer.
var Tool = registry.Tool{
	Slug:        "og-preview",
	Name:        "Open Graph Previewer",
	Description: "Parse, edit and validate Open Graph and Twitter Card meta tags, check character budgets and warnings, and preview social cards without network calls.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"open graph", "og", "meta", "metadata", "twitter", "card", "social", "preview", "linkedin", "slack", "unfurl", "seo", "head", "html"},
	Page:        page,
	Script:      script,
}
