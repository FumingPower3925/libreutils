package main

import (
	"fmt"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"
)

func renderHomePage() g.Node {
	body := g.Group{
		h.Section(h.Class("hero"),
			h.Span(h.Class("hero-badge"), g.Text("100% Private & Client-Side")),
			h.H1(h.Class("hero-title"), g.Text("Your Privacy-First Toolkit")),
			h.P(h.Class("hero-desc"),
				g.Text("Free, open-source web tools built with Go, gomponents, and lazy-loaded WebAssembly. No server uploads, no tracking, no ads, and zero npm runtime dependencies."),
			),
			h.Div(h.Class("hero-pillars"),
				h.Span(g.Text("Zero Server Uploads")),
				h.Span(g.Text("Offline-Ready PWA")),
				h.Span(g.Text("Lazy Go WASM Workers")),
				h.Span(g.Text("AGPL-3.0 Open Source")),
			),
		),
		h.Div(h.Class("container"),
			h.Div(h.Class("catalog-controls"),
				h.Div(
					h.Label(h.For("tool-search"), h.Class("sr-only"), g.Text("Search tools")),
					h.Input(
						h.Type("search"),
						h.ID("tool-search"),
						h.Class("search-input"),
						h.Placeholder("Search tools (e.g. exif, base64, zip, sha256)..."),
						g.Attr("autocomplete", "off"),
					),
				),
				h.Div(h.Class("category-nav"), g.Attr("role", "group"), g.Attr("aria-label", "Filter tools by category"),
					g.Map(categories, func(cat CategoryMeta) g.Node {
						cls := "category-btn"
						pressed := "false"
						if cat.ID == "all" {
							cls += " active"
							pressed = "true"
						}
						return h.Button(
							h.Type("button"),
							h.Class(cls),
							g.Attr("data-category", cat.ID),
							g.Attr("aria-pressed", pressed),
							g.Text(cat.Name),
						)
					}),
				),
			),
			h.H2(g.Attr("style", "margin:0 0 1.25rem;"), g.Text("Available Tools")),
			h.Div(h.Class("tools-grid"), h.ID("tools-grid"),
				g.Map(toolCatalog, func(t ToolMeta) g.Node {
					searchText := fmt.Sprintf("%s %s %s %s", t.Name, t.Description, t.Category, t.Keywords)
					return h.A(
						h.Class("tool-card"),
						h.Href("/tools/"+t.Slug+"/"),
						g.Attr("data-category", t.Category),
						g.Attr("data-search", searchText),
						h.Div(h.Class("tool-card-top"),
							h.Span(h.Class("badge"), g.Text(t.Category)),
							h.Span(h.Class("badge badge-engine"), g.Text(t.EngineLabel)),
						),
						h.H3(g.Text(t.Name)),
						h.P(g.Text(t.Description)),
					)
				}),
			),
			h.Div(h.ID("tools-empty"), h.Class("empty-state hidden"),
				h.P(g.Text("No tools match your search or category filter.")),
			),
		),
	}

	return renderPage(pageProps{
		Title:       "LibreUtils — Privacy-First Browser Tools",
		Description: "Free, open-source, 100% client-side privacy tools powered by Go, gomponents, and lazy WebAssembly.",
		ActiveNav:   "home",
		ToolSlug:    "home",
		Body:        body,
	})
}

func renderAboutPage() g.Node {
	body := h.Div(h.Class("container-narrow"),
		h.Header(h.Class("tool-header"),
			h.H1(g.Text("About LibreUtils")),
			h.P(g.Text("Privacy-first, open-source web tools that run strictly on your device.")),
		),
		h.Section(h.Class("panel"),
			h.H2(g.Text("Architecture")),
			h.P(g.Text("LibreUtils is statically pre-rendered in Go using gomponents. Lightweight tools (Text Encoder, Password Generator, Image Compressor) run immediately with small vanilla JavaScript and zero WebAssembly downloads. Heavy binary tools (Metadata Scrubber, Archive Manager, Checksum & Crypto fallback) lazily load dedicated Go WebAssembly modules inside Web Workers so the UI stays responsive.")),
		),
		h.Section(h.Class("panel"),
			h.H2(g.Text("Privacy Guarantee")),
			h.Ul(
				h.Li(g.Text("100% client-side processing — files never leave your browser.")),
				h.Li(g.Text("No analytics, no cookies, no third-party CDNs, and no tracking scripts.")),
				h.Li(g.Text("Offline-capable Progressive Web App with cached static pages and WASM bundles.")),
				h.Li(g.Text("Licensed under AGPL-3.0 so every line of code remains open and auditable.")),
			),
		),
	)
	return renderPage(pageProps{
		Title:       "About — LibreUtils",
		Description: "Learn about LibreUtils' privacy-first Go + gomponents + lazy WASM architecture.",
		ActiveNav:   "about",
		Body:        body,
	})
}

func renderLegalPage() g.Node {
	body := h.Div(h.Class("container-narrow"),
		h.Header(h.Class("tool-header"),
			h.H1(g.Text("Legal & Dependencies")),
			h.P(g.Text("Licenses, minimal dependency manifest, and disclaimers for LibreUtils.")),
		),
		h.Section(h.Class("panel"),
			h.H2(g.Text("Project License: AGPL-3.0")),
			h.P(g.Text("LibreUtils is licensed under the GNU Affero General Public License v3.0. All processing occurs client-side without warranty; verify critical outputs before relying on them.")),
		),
		h.Section(h.Class("panel"),
			h.H2(g.Text("Dependencies")),
			h.Table(h.Class("data-table"),
				h.THead(h.Tr(
					h.Th(g.Text("Module")),
					h.Th(g.Text("License")),
					h.Th(g.Text("Purpose")),
				)),
				h.TBody(
					h.Tr(
						h.Td(h.A(h.Href("https://github.com/maragudk/gomponents"), h.Target("_blank"), h.Rel("noopener noreferrer"), g.Text("maragu.dev/gomponents"))),
						h.Td(g.Text("MIT")),
						h.Td(g.Text("Zero-transitive-dependency Go HTML5 static site generation")),
					),
					h.Tr(
						h.Td(g.Text("Go Standard Library")),
						h.Td(g.Text("BSD-3-Clause")),
						h.Td(g.Text("Pure-Go cryptography, archive, compression, image, and WebAssembly engines")),
					),
				),
			),
		),
	)
	return renderPage(pageProps{
		Title:       "Legal — LibreUtils",
		Description: "License, dependency manifest, and privacy statement for LibreUtils.",
		ActiveNav:   "legal",
		Body:        body,
	})
}

func renderToolPage(tool ToolMeta) g.Node {
	var workspace g.Node
	switch tool.Slug {
	case "text-encoder":
		workspace = renderTextEncoderWorkspace()
	case "password-generator":
		workspace = renderPasswordGeneratorWorkspace()
	case "encryption-decryption":
		workspace = renderCryptoWorkspace()
	case "checksum-generator":
		workspace = renderChecksumWorkspace()
	case "metadata-scrubber":
		workspace = renderMetadataScrubberWorkspace()
	case "image-compressor":
		workspace = renderImageCompressorWorkspace()
	case "archive-manager":
		workspace = renderArchiveManagerWorkspace()
	}

	return renderPage(pageProps{
		Title:       tool.Name + " — LibreUtils",
		Description: tool.Description,
		ActiveNav:   "",
		ToolSlug:    tool.Slug,
		Body:        renderToolShell(tool, workspace),
	})
}

func renderTextEncoderWorkspace() g.Node {
	return h.Div(h.Class("panel"),
		h.Div(h.Class("field"),
			h.Label(h.For("te-mode"), g.Text("Format")),
			h.Select(h.ID("te-mode"),
				h.Option(h.Value("base64"), g.Text("Base64 (Standard)")),
				h.Option(h.Value("base64url"), g.Text("Base64URL (URL-safe)")),
				h.Option(h.Value("url"), g.Text("URL Percent-Encoding")),
				h.Option(h.Value("html"), g.Text("HTML Entities")),
				h.Option(h.Value("hex"), g.Text("Hexadecimal")),
				h.Option(h.Value("unicode"), g.Text("Unicode Escapes (\\uXXXX)")),
			),
		),
		h.Div(h.Class("grid-2"),
			h.Div(h.Class("field"),
				h.Label(h.For("te-input"), g.Text("Input")),
				h.Textarea(h.ID("te-input"), h.Class("mono"), h.Placeholder("Enter text to encode or decode...")),
			),
			h.Div(h.Class("field"),
				h.Label(h.For("te-output"), g.Text("Output")),
				h.Textarea(h.ID("te-output"), h.Class("mono"), h.ReadOnly(), h.Placeholder("Result appears here...")),
			),
		),
		h.Div(h.Class("row"),
			h.Button(h.Type("button"), h.ID("te-encode"), h.Class("btn btn-primary"), g.Text("Encode")),
			h.Button(h.Type("button"), h.ID("te-decode"), h.Class("btn btn-primary"), g.Text("Decode")),
			h.Button(h.Type("button"), h.ID("te-swap"), h.Class("btn btn-secondary"), g.Text("Swap")),
			h.Button(h.Type("button"), h.Class("btn btn-secondary"), g.Attr("data-copy-target", "#te-output"), g.Text("Copy Output")),
			h.Button(h.Type("button"), h.ID("te-clear"), h.Class("btn btn-secondary"), g.Text("Clear")),
		),
		h.Div(h.ID("te-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
	)
}

func renderPasswordGeneratorWorkspace() g.Node {
	return h.Div(h.Class("panel"),
		h.Div(h.Class("field"),
			h.Label(h.For("pw-output"), g.Text("Generated Secret")),
			h.Div(h.Class("row"),
				h.Input(h.Type("text"), h.ID("pw-output"), h.Class("mono"), h.ReadOnly(), g.Attr("style", "flex:1;min-width:220px;")),
				h.Button(h.Type("button"), h.Class("btn btn-secondary"), g.Attr("data-copy-target", "#pw-output"), g.Text("Copy")),
			),
			h.Div(g.Attr("style", "font-size:0.875rem;color:var(--lu-text-secondary);"),
				g.Text("Estimated entropy: "),
				h.Strong(h.ID("pw-meter"), g.Text("-")),
			),
		),
		h.Div(h.Class("tabs"), g.Attr("role", "tablist"), g.Attr("aria-label", "Generator mode"),
			h.Button(h.Type("button"), h.Class("tab-btn"), g.Attr("role", "tab"), g.Attr("aria-selected", "true"), h.TabIndex("0"), g.Attr("aria-controls", "tab-password"), g.Text("Random Password")),
			h.Button(h.Type("button"), h.Class("tab-btn"), g.Attr("role", "tab"), g.Attr("aria-selected", "false"), h.TabIndex("-1"), g.Attr("aria-controls", "tab-passphrase"), g.Text("Memorable Passphrase")),
		),
		h.Div(h.ID("tab-password"), g.Attr("role", "tabpanel"),
			h.Div(h.Class("field"),
				h.Label(h.For("pw-length"), g.Text("Length: "), h.Span(h.ID("pw-length-val"), g.Text("20"))),
				h.Input(h.Type("range"), h.ID("pw-length"), h.Min("8"), h.Max("64"), h.Value("20")),
			),
			h.Div(h.Class("row"), g.Attr("style", "margin-bottom:1rem;"),
				h.Label(h.Class("checkbox-row"), h.Input(h.Type("checkbox"), h.ID("pw-lower"), h.Checked()), g.Text("Lowercase (a-z)")),
				h.Label(h.Class("checkbox-row"), h.Input(h.Type("checkbox"), h.ID("pw-upper"), h.Checked()), g.Text("Uppercase (A-Z)")),
				h.Label(h.Class("checkbox-row"), h.Input(h.Type("checkbox"), h.ID("pw-digits"), h.Checked()), g.Text("Digits (0-9)")),
				h.Label(h.Class("checkbox-row"), h.Input(h.Type("checkbox"), h.ID("pw-symbols"), h.Checked()), g.Text("Symbols (!@#$)")),
				h.Label(h.Class("checkbox-row"), h.Input(h.Type("checkbox"), h.ID("pw-ambiguous")), g.Text("Exclude ambiguous (Il1O0)")),
			),
			h.Button(h.Type("button"), h.ID("pw-generate"), h.Class("btn btn-primary"), g.Text("Generate Password")),
		),
		h.Div(h.ID("tab-passphrase"), h.Class("hidden"), g.Attr("role", "tabpanel"),
			h.Div(h.Class("grid-2"),
				h.Div(h.Class("field"),
					h.Label(h.For("pp-words"), g.Text("Word count (min 5)")),
					h.Input(h.Type("number"), h.ID("pp-words"), h.Min("5"), h.Max("12"), h.Value("6")),
				),
				h.Div(h.Class("field"),
					h.Label(h.For("pp-sep"), g.Text("Separator")),
					h.Input(h.Type("text"), h.ID("pp-sep"), h.Value("-")),
				),
			),
			h.Div(h.Class("row"), g.Attr("style", "margin-bottom:1rem;"),
				h.Label(h.Class("checkbox-row"), h.Input(h.Type("checkbox"), h.ID("pp-cap"), h.Checked()), g.Text("Capitalize words")),
				h.Label(h.Class("checkbox-row"), h.Input(h.Type("checkbox"), h.ID("pp-num"), h.Checked()), g.Text("Include number")),
			),
			h.Button(h.Type("button"), h.ID("pp-generate"), h.Class("btn btn-primary"), g.Text("Generate Passphrase")),
		),
		h.Div(h.ID("pw-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
	)
}

func renderCryptoWorkspace() g.Node {
	return h.Div(h.Class("panel"),
		h.Div(h.Class("tabs"), g.Attr("role", "tablist"), g.Attr("aria-label", "Encryption input type"),
			h.Button(h.Type("button"), h.Class("tab-btn"), g.Attr("role", "tab"), g.Attr("aria-selected", "true"), h.TabIndex("0"), g.Attr("aria-controls", "cr-tab-text"), g.Text("Text")),
			h.Button(h.Type("button"), h.Class("tab-btn"), g.Attr("role", "tab"), g.Attr("aria-selected", "false"), h.TabIndex("-1"), g.Attr("aria-controls", "cr-tab-file"), g.Text("File")),
		),
		h.Div(h.ID("cr-tab-text"), g.Attr("role", "tabpanel"),
			h.Div(h.Class("field"),
				h.Label(h.For("cr-password"), g.Text("Password (PBKDF2-SHA256, 310,000 iterations)")),
				h.Input(h.Type("password"), h.ID("cr-password"), h.Placeholder("Enter a strong passphrase")),
			),
			h.Div(h.Class("grid-2"),
				h.Div(h.Class("field"),
					h.Label(h.For("cr-input"), g.Text("Plaintext or Base64 LUE1 Envelope")),
					h.Textarea(h.ID("cr-input"), h.Class("mono"), h.Placeholder("Enter plaintext to encrypt or Base64 envelope to decrypt...")),
				),
				h.Div(h.Class("field"),
					h.Label(h.For("cr-output"), g.Text("Result")),
					h.Textarea(h.ID("cr-output"), h.Class("mono"), h.ReadOnly()),
				),
			),
			h.Div(h.Class("row"),
				h.Button(h.Type("button"), h.ID("cr-encrypt-text"), h.Class("btn btn-primary"), g.Text("Encrypt (AES-256-GCM)")),
				h.Button(h.Type("button"), h.ID("cr-decrypt-text"), h.Class("btn btn-accent"), g.Text("Decrypt")),
				h.Button(h.Type("button"), h.Class("btn btn-secondary"), g.Attr("data-copy-target", "#cr-output"), g.Text("Copy Result")),
			),
			h.Div(h.ID("cr-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
		),
		h.Div(h.ID("cr-tab-file"), h.Class("hidden"), g.Attr("role", "tabpanel"),
			h.Div(h.Class("field"),
				h.Label(h.For("cr-file-password"), g.Text("File Password")),
				h.Input(h.Type("password"), h.ID("cr-file-password"), h.Placeholder("Enter passphrase")),
			),
			h.Div(h.ID("cr-dropzone"), h.Class("dropzone"), h.TabIndex("0"), g.Attr("role", "button"), g.Attr("aria-label", "Select file to encrypt or decrypt"),
				h.P(g.Text("Drop a file here or click to select")),
				h.P(h.ID("cr-file-name"), g.Attr("style", "color:var(--lu-text-muted);margin:0;"), g.Text("No file selected")),
				h.Input(h.Type("file"), h.ID("cr-file-input")),
			),
			h.Div(h.Class("row"), g.Attr("style", "margin-top:1rem;"),
				h.Button(h.Type("button"), h.ID("cr-encrypt-file"), h.Class("btn btn-primary"), g.Text("Encrypt & Download .lue")),
				h.Button(h.Type("button"), h.ID("cr-decrypt-file"), h.Class("btn btn-accent"), g.Text("Decrypt & Download")),
			),
			h.Div(h.ID("cr-file-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
		),
	)
}

func renderChecksumWorkspace() g.Node {
	return g.Group{
		h.Div(h.Class("panel"),
			h.Div(h.Class("field"),
				h.Label(h.For("cs-text"), g.Text("Hash Text")),
				h.Textarea(h.ID("cs-text"), h.Class("mono"), h.Placeholder("Type or paste text to hash...")),
			),
			h.Div(h.Class("row"), g.Attr("style", "margin-bottom:1.25rem;"),
				h.Button(h.Type("button"), h.ID("cs-hash-text"), h.Class("btn btn-primary"), g.Text("Compute All Digests")),
			),
			h.Div(h.ID("cs-dropzone"), h.Class("dropzone"), h.TabIndex("0"), g.Attr("role", "button"), g.Attr("aria-label", "Select a file to hash"),
				h.P(g.Text("Or drop any file here to compute MD5, SHA-1, SHA-256, SHA-384, SHA-512, SHA3-256, and SHA3-512")),
				h.Input(h.Type("file"), h.ID("cs-file-input")),
			),
			h.Div(h.ID("cs-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
		),
		h.Div(h.Class("panel"),
			h.H2(g.Text("Digests")),
			h.Table(h.Class("data-table"),
				h.THead(h.Tr(
					h.Th(g.Text("Algorithm")),
					h.Th(g.Text("Hex Digest")),
					h.Th(g.Text("Action")),
				)),
				h.TBody(h.ID("cs-results")),
			),
			h.Div(h.Class("field"), g.Attr("style", "margin-top:1.25rem;"),
				h.Label(h.For("cs-verify-input"), g.Text("Verify Against Expected Checksum")),
				h.Input(h.Type("text"), h.ID("cs-verify-input"), h.Class("mono"), h.Placeholder("Paste expected hex digest to verify...")),
			),
			h.Div(h.ID("cs-verify-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
		),
	}
}

func renderMetadataScrubberWorkspace() g.Node {
	return g.Group{
		h.Div(h.Class("panel"),
			h.P(g.Attr("style", "margin-top:0;color:var(--lu-text-secondary);font-size:0.9rem;"),
				g.Text("Supported formats: JPEG (EXIF/XMP/IPTC/COM), PNG (tEXt/zTXt/iTXt/eXIf/tIME), WebP (EXIF/XMP), MP4/M4A/MOV (udta/meta/free/uuid + header timestamps with stco/co64/tfra offset repair), MP3 (ID3v2/ID3v1/APEv2), WAV (LIST/INFO/id3/bext/iXML/_PMX/cart), and PDF (resolved /Info dict & XMP /Metadata stream; note: metadata inside compressed PDF 1.5+ /ObjStm streams cannot be redacted losslessly without rewriting streams)."),
			),
			h.Div(h.ID("ms-dropzone"), h.Class("dropzone"), h.TabIndex("0"), g.Attr("role", "button"), g.Attr("aria-label", "Select files to scrub metadata"),
				h.P(g.Text("Drop files here or click to scrub metadata locally in Go WebAssembly")),
				h.P(g.Attr("style", "color:var(--lu-text-muted);font-size:0.85rem;margin:0;"), g.Text("WASM engine loads lazily on demand in a background Web Worker.")),
				h.Input(h.Type("file"), h.ID("ms-file-input"), h.Multiple()),
			),
			h.Div(h.ID("ms-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
		),
		h.Div(h.ID("ms-results")),
	}
}

func renderImageCompressorWorkspace() g.Node {
	return g.Group{
		h.Div(h.Class("panel"),
			h.Div(h.Class("grid-2"),
				h.Div(h.Class("field"),
					h.Label(h.For("ic-format"), g.Text("Output Format")),
					h.Select(h.ID("ic-format"),
						h.Option(h.Value("image/webp"), g.Text("WebP")),
						h.Option(h.Value("image/jpeg"), g.Text("JPEG")),
						h.Option(h.Value("image/png"), g.Text("PNG")),
					),
				),
				h.Div(h.Class("field"),
					h.Label(h.For("ic-quality"), g.Text("Quality: "), h.Span(h.ID("ic-quality-val"), g.Text("80%"))),
					h.Input(h.Type("range"), h.ID("ic-quality"), h.Min("10"), h.Max("100"), h.Value("80")),
				),
			),
			h.Div(h.Class("grid-2"),
				h.Div(h.Class("field"),
					h.Label(h.For("ic-max-width"), g.Text("Max Width (px, optional)")),
					h.Input(h.Type("number"), h.ID("ic-max-width"), h.Min("0"), h.Placeholder("Original")),
				),
				h.Div(h.Class("field"),
					h.Label(h.For("ic-max-height"), g.Text("Max Height (px, optional)")),
					h.Input(h.Type("number"), h.ID("ic-max-height"), h.Min("0"), h.Placeholder("Original")),
				),
			),
			h.Div(h.ID("ic-dropzone"), h.Class("dropzone"), h.TabIndex("0"), g.Attr("role", "button"), g.Attr("aria-label", "Select image to compress"),
				h.P(g.Text("Drop a JPEG, PNG, or WebP image here or click to browse")),
				h.Input(h.Type("file"), h.ID("ic-file-input"), h.Accept("image/jpeg,image/png,image/webp")),
			),
			h.Div(h.Class("row"), g.Attr("style", "margin-top:1rem;"),
				h.Button(h.Type("button"), h.ID("ic-compress"), h.Class("btn btn-primary"), g.Text("Re-compress")),
			),
			h.Div(h.ID("ic-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
		),
		h.Div(h.ID("ic-result"), h.Class("panel hidden"),
			h.Div(h.Class("row"), g.Attr("style", "justify-content:space-between;margin-bottom:0.75rem;"),
				h.Strong(h.ID("ic-stats")),
				h.Button(h.Type("button"), h.ID("ic-download"), h.Class("btn btn-primary btn-sm"), g.Text("Download Image")),
			),
			h.Img(h.ID("ic-preview"), h.Class("preview-img"), h.Alt("Compressed image preview")),
		),
	}
}

func renderArchiveManagerWorkspace() g.Node {
	return h.Div(h.Class("panel"),
		h.Div(h.Class("tabs"), g.Attr("role", "tablist"), g.Attr("aria-label", "Archive operation"),
			h.Button(h.Type("button"), h.Class("tab-btn"), g.Attr("role", "tab"), g.Attr("aria-selected", "true"), h.TabIndex("0"), g.Attr("aria-controls", "am-tab-inspect"), g.Text("Inspect & Extract")),
			h.Button(h.Type("button"), h.Class("tab-btn"), g.Attr("role", "tab"), g.Attr("aria-selected", "false"), h.TabIndex("-1"), g.Attr("aria-controls", "am-tab-create"), g.Text("Create Archive")),
		),
		h.Div(h.ID("am-tab-inspect"), g.Attr("role", "tabpanel"),
			h.Div(h.ID("am-dropzone"), h.Class("dropzone"), h.TabIndex("0"), g.Attr("role", "button"), g.Attr("aria-label", "Select archive to inspect"),
				h.P(g.Text("Drop a .zip, .tar, .tar.gz / .tgz, or .gz archive here")),
				h.Input(h.Type("file"), h.ID("am-file-input"), h.Accept(".zip,.tar,.gz,.tgz")),
			),
			h.Div(h.ID("am-inspect-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
			h.Table(h.Class("data-table"), g.Attr("style", "margin-top:1rem;"),
				h.THead(h.Tr(
					h.Th(g.Text("Entry")),
					h.Th(g.Text("Uncompressed")),
					h.Th(g.Text("Compressed")),
				)),
				h.TBody(h.ID("am-entries")),
			),
			h.Div(h.Class("row"), g.Attr("style", "margin-top:1rem;"),
				h.Button(h.Type("button"), h.ID("am-extract-btn"), h.Class("btn btn-primary hidden"), g.Text("Extract All Files")),
			),
			h.Div(h.ID("am-extracted"), g.Attr("style", "margin-top:1rem;")),
		),
		h.Div(h.ID("am-tab-create"), h.Class("hidden"), g.Attr("role", "tabpanel"),
			h.Div(h.Class("field"),
				h.Label(h.For("am-create-format"), g.Text("Archive Format")),
				h.Select(h.ID("am-create-format"),
					h.Option(h.Value("zip"), g.Text("ZIP (.zip)")),
					h.Option(h.Value("tar.gz"), g.Text("TAR + Gzip (.tar.gz)")),
					h.Option(h.Value("tar"), g.Text("TAR (.tar)")),
					h.Option(h.Value("gz"), g.Text("Gzip single file (.gz)")),
				),
			),
			h.Div(h.ID("am-create-dropzone"), h.Class("dropzone"), h.TabIndex("0"), g.Attr("role", "button"), g.Attr("aria-label", "Select files to archive"),
				h.P(g.Text("Drop one or more files here to package into an archive")),
				h.Input(h.Type("file"), h.ID("am-create-input"), h.Multiple()),
			),
			h.Ul(h.ID("am-create-list")),
			h.Button(h.Type("button"), h.ID("am-create-btn"), h.Class("btn btn-primary"), g.Text("Create & Download Archive")),
			h.Div(h.ID("am-create-status"), h.Class("status hidden"), g.Attr("role", "status"), g.Attr("aria-live", "polite")),
		),
	)
}
