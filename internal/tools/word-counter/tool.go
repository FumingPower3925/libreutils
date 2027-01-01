// Package wordcounter is the Word and Character Counter tool: its catalog
// entry, its page and its script.
package wordcounter

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Text is measured by a browser script;
// pkg/tools/wordcount is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "word-counter",
	Name:        "Word and Character Counter",
	Description: "Count words, characters, bytes, sentences and paragraphs, get reading time and readability, and see top keywords and social character limits live.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"word", "words", "count", "counter", "character", "characters", "letter", "byte", "bytes", "utf-8", "grapheme", "sentence", "paragraph", "line", "reading", "time", "speaking", "flesch", "readability", "grade", "keyword", "frequency", "density", "seo", "limit", "sms", "tweet", "twitter", "meta", "description", "stop", "words"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "analyze",
			Title:       "Analyze Text",
			Description: "Count words, characters, UTF-8 bytes, graphemes, sentences, readability, and top keywords.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Text to analyze."},"ignore_common":{"type":"boolean","description":"Exclude common English stop words from top keywords (default true)."},"top_limit":{"type":"integer","description":"Maximum number of top keywords to return (default 10)."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
