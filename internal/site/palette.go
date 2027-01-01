package site

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// indexEntry is one tool as the command palette sees it.
type indexEntry struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Keywords    []string `json:"keywords"`
	Path        string   `json:"path"`
}

// toolsIndex is the list of tools the command palette searches, written from
// the same catalog as the pages, so that a new tool shows up in it by itself.
func (gen *generator) toolsIndex() []byte {
	entries := make([]indexEntry, 0, len(gen.tools))
	for _, tool := range gen.tools {
		entries = append(entries, indexEntry{
			Slug: tool.Slug, Name: tool.Name, Description: tool.Description,
			Category: tool.Category.Label(), Keywords: tool.Keywords, Path: tool.Path(),
		})
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(entries); err != nil {
		panic(fmt.Sprintf("site: tools index: %v", err))
	}
	return buf.Bytes()
}
