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
	Ops: []registry.Op{
		{
			Name:        "banner",
			Title:       "Render ASCII Banner",
			Description: "Render text into a FIGlet-style ASCII banner with optional code comment prefix.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Banner text (max 200 chars)."},"font":{"type":"string","description":"Banner font name."},"comment":{"type":"string","description":"Optional comment wrapper style."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "box",
			Title:       "Render Text Box",
			Description: "Wrap text in a Unicode or ASCII box with padding, alignment, and optional title.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Text inside the box."},"style":{"type":"string","description":"Box border style."},"padding":{"type":"integer","description":"Horizontal padding."},"v_padding":{"type":"integer","description":"Vertical padding."},"align":{"type":"string","description":"Text alignment: left, center, right.","enum":["left","center","right"]},"title":{"type":"string","description":"Optional box title."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "tree",
			Title:       "Render Directory Tree",
			Description: "Convert an indented outline into a Unicode or ASCII directory tree.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Indented outline text."},"style":{"type":"string","description":"Tree style (unicode or ascii)."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
