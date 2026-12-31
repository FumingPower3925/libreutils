package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateSiteHTMLAndAccessibility(t *testing.T) {
	outDir := t.TempDir()
	if err := generateSite(outDir); err != nil {
		t.Fatalf("generateSite: %v", err)
	}

	expectedPages := []string{
		"index.html",
		"about/index.html",
		"legal/index.html",
		"tools/text-encoder/index.html",
		"tools/password-generator/index.html",
		"tools/encryption-decryption/index.html",
		"tools/checksum-generator/index.html",
		"tools/metadata-scrubber/index.html",
		"tools/image-compressor/index.html",
		"tools/archive-manager/index.html",
	}

	for _, rel := range expectedPages {
		data, err := os.ReadFile(filepath.Join(outDir, rel))
		if err != nil {
			t.Fatalf("missing generated page %s: %v", rel, err)
		}
		htmlStr := string(data)

		// Verify semantic HTML5 document structure & a11y landmarks.
		checks := []string{
			"<!doctype html>",
			`<html lang="en">`,
			`<a class="skip-link" href="#main-content">`,
			`<header class="site-header">`,
			`<nav class="site-nav" aria-label="Main navigation">`,
			`<main id="main-content" class="site-main">`,
			`<footer class="site-footer">`,
			`href="/assets/styles.css"`,
			`src="/assets/app.js"`,
			`href="/manifest.json"`,
			`href="/favicon.svg"`,
		}
		for _, want := range checks {
			if !strings.Contains(htmlStr, want) {
				t.Errorf("%s missing required markup %q", rel, want)
			}
		}
	}

	// Verify home page links to all 7 tool pages.
	homeData, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	homeHTML := string(homeData)
	for _, tool := range toolCatalog {
		href := `href="/tools/` + tool.Slug + `/"`
		if !strings.Contains(homeHTML, href) {
			t.Errorf("index.html missing link %s", href)
		}
	}

	// Verify static and PWA assets exist.
	for _, asset := range []string{
		"assets/styles.css",
		"assets/app.js",
		"assets/wasm-worker.js",
		"manifest.json",
		"sw.js",
		"favicon.svg",
	} {
		info, err := os.Stat(filepath.Join(outDir, asset))
		if err != nil || info.Size() == 0 {
			t.Errorf("expected non-empty asset %s (err=%v)", asset, err)
		}
	}

	// Verify sw.js has deterministic build hash stamped, precaches wasm_exec.js, and uses waitUntil.
	swBytes, err := os.ReadFile(filepath.Join(outDir, "sw.js"))
	if err != nil {
		t.Fatalf("read sw.js: %v", err)
	}
	swText := string(swBytes)
	if strings.Contains(swText, "__BUILD_HASH__") {
		t.Error("sw.js still contains unreplaced __BUILD_HASH__ placeholder")
	}
	for _, want := range []string{"/assets/wasm_exec.js", "event.waitUntil("} {
		if !strings.Contains(swText, want) {
			t.Errorf("sw.js missing %q", want)
		}
	}

	// Verify passphrase minimum word count (min="5" value="6") and roving tabindex on tabs.
	pwPage, err := os.ReadFile(filepath.Join(outDir, "tools/password-generator/index.html"))
	if err != nil {
		t.Fatalf("read password-generator page: %v", err)
	}
	pwHTML := string(pwPage)
	for _, want := range []string{`min="5"`, `value="6"`, `tabindex="0"`, `tabindex="-1"`} {
		if !strings.Contains(pwHTML, want) {
			t.Errorf("password-generator page missing %q", want)
		}
	}
}
