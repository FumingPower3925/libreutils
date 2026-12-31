package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	g "maragu.dev/gomponents"
)

func main() {
	outDir := flag.String("out", "dist", "output directory for generated static site")
	flag.Parse()

	if err := generateSite(*outDir); err != nil {
		fmt.Fprintf(os.Stderr, "sitegen error: %v\n", err)
		os.Exit(1)
	}
}

func generateSite(outDir string) error {
	pages := map[string]g.Node{
		"index.html":       renderHomePage(),
		"about/index.html": renderAboutPage(),
		"legal/index.html": renderLegalPage(),
	}
	for _, tool := range toolCatalog {
		pages[filepath.Join("tools", tool.Slug, "index.html")] = renderToolPage(tool)
	}

	rendered := make(map[string][]byte, len(pages))
	for relPath, node := range pages {
		var buf bytes.Buffer
		if err := node.Render(&buf); err != nil {
			return fmt.Errorf("render %s: %w", relPath, err)
		}
		data := buf.Bytes()
		rendered[filepath.ToSlash(relPath)] = data
		target := filepath.Join(outDir, relPath)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", target, err)
		}
	}

	return writeStaticAssets(outDir, rendered)
}
