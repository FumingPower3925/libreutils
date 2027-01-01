// Package linetoolkit is the Line-Based Text Toolkit: its catalog entry,
// its page and its script.
package linetoolkit

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Line operations run locally in the browser;
// pkg/tools/linetool is the Go reference engine the script is held to by tests.
var Tool = registry.Tool{
	Slug:        "line-toolkit",
	Name:        "Line-Based Text Toolkit",
	Description: "Sort, naturally order, deduplicate, count frequencies, filter with regex, trim, wrap, number, split and join text lines with live before/after stats.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"line", "lines", "sort", "natural", "deduplicate", "dedup", "uniq", "frequency", "count", "filter", "grep", "regex", "trim", "blank", "prefix", "suffix", "wrap", "number", "join", "split", "text"},
	Page:        page,
	Script:      script,
	Ops: []registry.Op{
		{
			Name:        "transform",
			Title:       "Transform Lines",
			Description: "Split, trim, filter, sort, deduplicate, wrap, number, and join lines of text.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Input text."},"split_delimiter":{"type":"string","description":"Optional delimiter to split text into lines first."},"trim":{"type":"string","description":"Trim mode: none, both, leading, trailing.","enum":["none","both","leading","trailing"]},"remove_blank":{"type":"boolean","description":"Drop empty/whitespace-only lines."},"filter_mode":{"type":"string","description":"Filter mode: none, keep, remove.","enum":["none","keep","remove"]},"filter_pattern":{"type":"string","description":"Substring or regex pattern for filtering."},"filter_regex":{"type":"boolean","description":"Interpret filter_pattern as regex."},"filter_ignore_case":{"type":"boolean","description":"Match filter case-insensitively."},"sort":{"type":"string","description":"Sort mode: none, asc, desc, natural-asc, natural-desc, length-asc, length-desc, reverse.","enum":["none","asc","desc","natural-asc","natural-desc","length-asc","length-desc","reverse"]},"dedup":{"type":"string","description":"Dedup mode: none, unique-first, duplicates-only, unique-only, frequency.","enum":["none","unique-first","duplicates-only","unique-only","frequency"]},"ignore_case":{"type":"boolean","description":"Ignore case during sort/dedup."},"prefix":{"type":"string","description":"Prefix prepended to each line."},"suffix":{"type":"string","description":"Suffix appended to each line."},"number_mode":{"type":"string","description":"Line numbering: none, dot, colon, tab, padded.","enum":["none","dot","colon","tab","padded"]},"number_start":{"type":"integer","description":"Starting line number (default 1)."},"join_lines":{"type":"boolean","description":"Join output lines with join_delimiter instead of newline."},"join_delimiter":{"type":"string","description":"Delimiter used when join_lines is true."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
