package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed assets/*
var embeddedAssets embed.FS

var assetOutputs = []struct {
	src string
	dst string
}{
	{src: "assets/styles.css", dst: "assets/styles.css"},
	{src: "assets/app.js", dst: "assets/app.js"},
	{src: "assets/wasm-worker.js", dst: "assets/wasm-worker.js"},
	{src: "assets/sw.js", dst: "sw.js"},
	{src: "assets/manifest.json", dst: "manifest.json"},
	{src: "assets/favicon.svg", dst: "favicon.svg"},
}

func writeStaticAssets(outDir string) error {
	for _, item := range assetOutputs {
		data, err := embeddedAssets.ReadFile(item.src)
		if err != nil {
			return fmt.Errorf("read embedded %s: %w", item.src, err)
		}
		target := filepath.Join(outDir, item.dst)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", target, err)
		}
	}
	return nil
}
