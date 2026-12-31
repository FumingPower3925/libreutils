package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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

func writeStaticAssets(outDir string, renderedPages map[string][]byte) error {
	// Compute deterministic content hash across rendered HTML pages and embedded assets.
	h := sha256.New()
	pageKeys := make([]string, 0, len(renderedPages))
	for k := range renderedPages {
		pageKeys = append(pageKeys, k)
	}
	sort.Strings(pageKeys)
	for _, k := range pageKeys {
		h.Write([]byte(k))
		h.Write([]byte{0})
		h.Write(renderedPages[k])
	}

	assetBytes := make(map[string][]byte, len(assetOutputs))
	for _, item := range assetOutputs {
		data, err := embeddedAssets.ReadFile(item.src)
		if err != nil {
			return fmt.Errorf("read embedded %s: %w", item.src, err)
		}
		assetBytes[item.src] = data
		h.Write([]byte(item.dst))
		h.Write([]byte{0})
		h.Write(data)
	}
	buildHash := hex.EncodeToString(h.Sum(nil))[:12]

	for _, item := range assetOutputs {
		data := assetBytes[item.src]
		if item.dst == "sw.js" {
			data = bytes.ReplaceAll(data, []byte("__BUILD_HASH__"), []byte(buildHash))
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
