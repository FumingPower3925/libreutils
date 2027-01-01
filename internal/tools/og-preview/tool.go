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
	Ops: []registry.Op{
		{
			Name:        "parse",
			Title:       "Parse Open Graph HTML",
			Description: "Parse and validate Open Graph and Twitter Card meta tags from an HTML snippet.",
			InputSchema: `{"type":"object","properties":{"html":{"type":"string","description":"HTML snippet containing meta tags."}},"required":["html"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "generate",
			Title:       "Generate Open Graph HTML",
			Description: "Generate and audit Open Graph and Twitter Card HTML meta tags from structured fields.",
			InputSchema: `{"type":"object","properties":{"title":{"type":"string","description":"Page title (og:title)."},"description":{"type":"string","description":"Page description (og:description)."},"url":{"type":"string","description":"Canonical URL (og:url)."},"image":{"type":"string","description":"Preview image URL (og:image)."},"image_alt":{"type":"string","description":"Image alt text (og:image:alt)."},"type":{"type":"string","description":"Open Graph type (e.g. website, article)."},"site_name":{"type":"string","description":"Site name (og:site_name)."},"twitter_card":{"type":"string","description":"Twitter card type (e.g. summary_large_image)."},"twitter_site":{"type":"string","description":"Twitter @handle."},"twitter_title":{"type":"string","description":"Twitter title override."},"twitter_description":{"type":"string","description":"Twitter description override."},"twitter_image":{"type":"string","description":"Twitter image URL override."}}}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
