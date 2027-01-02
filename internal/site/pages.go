package site

import (
	"encoding/json"
	"path"
	"strconv"
	"strings"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/ui"
)

const (
	pathHome     = "/"
	pathAbout    = "/about/"
	pathLegal    = "/legal/"
	pathNotFound = "/404.html"
)

// addPages renders every page and stores it.
func (gen *generator) addPages() error {
	gen.pages = []page{gen.homePage(), gen.aboutPage(), gen.legalPage(), gen.notFoundPage()}
	for i, tool := range gen.tools {
		gen.pages = append(gen.pages, gen.toolPage(i, tool))
	}
	for _, p := range gen.pages {
		html, err := gen.renderPage(p)
		if err != nil {
			return err
		}
		gen.add(p.file(), html)
	}
	return nil
}

func (gen *generator) homePage() page {
	// Only categories that have a tool get a filter button.
	used := map[registry.Category]int{}
	for _, tool := range gen.tools {
		used[tool.Category]++
	}
	filter := func(id, label string, pressed bool, n int) g.Node {
		state := "false"
		if pressed {
			state = "true"
		}
		return h.Button(h.Type("button"), h.Class("category-btn"), h.Data("category", id), h.Aria("pressed", state),
			g.Text(label), h.Span(h.Class("category-count"), h.Aria("hidden", "true"), g.Text(strconv.Itoa(n))))
	}
	filters := []g.Node{filter("all", "All", true, len(gen.tools))}
	for _, category := range registry.Categories() {
		if used[category] > 0 {
			filters = append(filters, filter(string(category), category.Label(), false, used[category]))
		}
	}

	var cards []g.Node
	for i, tool := range gen.tools {
		cards = append(cards, h.Li(h.Data("category", string(tool.Category)), h.Data("slug", tool.Slug), h.Data("search", tool.SearchText()),
			h.A(h.Class("tool-card"), h.Href(tool.Path()),
				h.Span(h.Class("tool-card-head"),
					h.Span(h.Class("tool-index"), g.Text(index(i))),
					toolGlyph(tool.Slug, "tool-icon"),
				),
				h.H3(h.Class("tool-name"), g.Text(tool.Name)),
				h.P(h.Class("tool-desc"), g.Text(tool.Description)),
				h.Span(h.Class("tool-card-foot"),
					h.Span(h.Class("badge"), g.Text(tool.Category.Label())),
					ui.Glyph("tool-arrow", arrowGlyph),
				),
			),
		))
	}
	total := index(len(gen.tools) - 1)

	principle := func(label, text string) g.Node {
		return h.Li(h.Class("principle"), h.H3(h.Class("principle-label"), g.Text(label)), h.P(g.Text(text)))
	}

	return page{
		Path:        pathHome,
		Title:       Name + " — Privacy-first tools that run in your browser",
		Description: "Free, open-source tools for files, text and passwords that run entirely in your browser. Nothing is uploaded and nothing is tracked.",
		Nav:         "tools",
		Assets:      pageAssets{Module: gen.shared.home},
		Body: g.Group{
			dropBar(true),
			h.Section(h.Class("intro"),
				h.P(h.Class("eyebrow"), g.Text("Index of "+total+" tools · runs in your browser")),
				h.H1(h.Class("intro-title"), g.Text("Exact little tools for files, text and secrets.")),
				h.P(h.Class("intro-lead"), g.Text("Scrub a photo before you share it, verify a download, pack an archive, make a passphrase. Each tool works inside this tab: there is no upload, no account and no tracking.")),
			),
			// Filled in by home.js from the recently used tools, and shown only
			// when there is at least one.
			h.Section(h.ID("recent"), h.Class("recent"), g.Attr("hidden"), h.Aria("labelledby", "recent-title"),
				h.Div(h.Class("recent-inner"),
					h.H2(h.ID("recent-title"), h.Class("recent-label"), g.Text("Recently used")),
					h.Ul(h.ID("recent-list"), h.Class("recent-list")),
					h.Button(h.Type("button"), h.ID("recent-clear"), h.Class("btn btn-quiet recent-clear"), g.Text("Clear")),
				),
			),
			h.Section(h.Class("catalog frame"), h.Aria("labelledby", "catalog-title"),
				h.H2(h.ID("catalog-title"), h.Class("frame-title"), g.Text("EVERYDAY INDEX")),
				h.Div(h.Class("catalog-bar"),
					h.Div(h.Class("search-box"),
						h.Label(h.For("tool-search"), h.Class("sr-only"), g.Text("Search the tools")),
						h.Span(h.Class("search-prompt"), h.Aria("hidden", "true"), g.Text("/")),
						h.Input(h.Type("search"), h.ID("tool-search"), h.Class("search-input"),
							h.Placeholder("Search: zip, exif, sha256"), h.AutoComplete("off"), h.SpellCheck("false")),
					),
					h.Div(h.ID("category-nav"), h.Class("category-nav"), h.Role("group"), h.Aria("label", "Show one category"), g.Group(filters)),
					h.P(h.ID("tools-tally"), h.Class("catalog-tally"), h.Aria("hidden", "true"), g.Text(total+" / "+total)),
				),
				h.P(h.ID("tools-count"), h.Class("sr-only"), h.Role("status")),
				h.Ul(h.ID("tools-grid"), h.Class("tools-grid"), g.Group(cards)),
				h.P(h.ID("tools-empty"), h.Class("empty-state"), g.Attr("hidden"), g.Text("No tool matches. Try another word or another category.")),
			),
			h.Section(h.Class("principles frame"), h.Aria("labelledby", "principles-title"),
				h.H2(h.ID("principles-title"), h.Class("frame-title"), g.Text("PRINCIPLES")),
				h.Ul(h.Class("principle-list"),
					principle("Local", "Files and text are processed by your browser, in this tab. The security policy of the site does not let a page contact any other address."),
					principle("Private", "No account, no cookies, no analytics and nothing loaded from other sites. Your browser remembers only your choice of theme, whether the tool list is collapsed and, as shortcuts on this page, the last few tools you opened, which one click clears."),
					principle("Offline", "After the first visit your browser keeps the whole site, so every tool goes on working without a connection."),
					principle("Open", "Free software under the AGPL-3.0. Read the source, or watch the network tab while you use a tool."),
					principle("Agents", "libreutils-mcp serves all "+total+" tools to an AI agent over stdio, offline. Browsers that offer WebMCP get the same tools registered by the page itself."),
				),
			),
		},
	}
}

// fileDropzoneTools lists the 12 binary/file tools whose primary workflow is
// browser file uploads rather than in-page text WebMCP execution. Their pages
// still register catalog discovery tools (search_tools, open_tool).
var fileDropzoneTools = map[string]bool{
	"archive-manager":       true,
	"audio-converter":       true,
	"document-converter":    true,
	"favicon-generator":     true,
	"image-compressor":      true,
	"image-converter":       true,
	"metadata-scrubber":     true,
	"pdf-converter":         true,
	"pdf-tools":             true,
	"qr-code":               true,
	"spreadsheet-converter": true,
	"video-converter":       true,
}

func webMCPOps(tool registry.Tool) []mcpOp {
	if fileDropzoneTools[tool.Slug] || len(tool.Ops) == 0 {
		return nil
	}
	ops := make([]mcpOp, 0, len(tool.Ops))
	for _, op := range tool.Ops {
		ops = append(ops, mcpOp{
			Name:        op.Name,
			Title:       op.Title,
			Description: op.Description,
			InputSchema: json.RawMessage(op.InputSchema),
			ReadOnly:    op.ReadOnly,
		})
	}
	return ops
}

// toolPage wraps a tool's own page in the frame every tool shares.
func (gen *generator) toolPage(i int, tool registry.Tool) page {
	assets := pageAssets{
		Module: gen.scripts[tool.Slug],
		Data:   gen.data[tool.Slug],
		Tool:   tool.Slug,
		MCP:    webMCPOps(tool),
	}
	if len(tool.Modules) > 0 {
		assets.Worker = gen.shared.worker
		assets.WASM = map[string]wasmAsset{}
		for _, module := range tool.Modules {
			assets.WASM[module.Name] = gen.wasm[module.Name]
		}
	}
	// The neighbours in the catalog, for the buttons beside the path.
	pager := func(class, label string, at int, glyph string) g.Node {
		if at < 0 || at >= len(gen.tools) {
			return h.Span(h.Class("bt bt-tight pager-end"), h.Aria("hidden", "true"), g.Text(glyph))
		}
		return h.A(h.Class("bt bt-tight "+class), h.Href(gen.tools[at].Path()), h.Rel(map[string]string{"pager-prev": "prev", "pager-next": "next"}[class]),
			h.Aria("label", label+": "+gen.tools[at].Name), h.Title(label+": "+gen.tools[at].Name), g.Text(glyph))
	}
	return page{
		Path:        tool.Path(),
		Title:       tool.Name + " — " + Name,
		Description: tool.Description,
		Assets:      assets,
		Body: h.Div(h.Class("container tool-page"),
			h.Header(h.Class("tool-header"),
				h.Div(h.Class("tool-bar"),
					h.Nav(h.Class("breadcrumb"), h.Aria("label", "Breadcrumb"),
						h.A(h.Href(pathHome), g.Text("~/libreutils")),
						h.Span(h.Class("breadcrumb-sep"), h.Aria("hidden", "true"), g.Text("/")),
						h.Span(h.Aria("current", "page"), g.Text(tool.Slug)),
					),
					h.Span(h.Class("badge"), g.Text(tool.Category.Label())),
					h.Div(h.Class("pager"),
						h.Span(h.Class("pager-pos"), g.Text(index(i)+"/"+gen.toolCount())),
						pager("pager-prev", "Previous tool", i-1, "‹"),
						pager("pager-next", "Next tool", i+1, "›"),
					),
				),
				h.P(h.Class("tool-lede"), g.Text(tool.Description)),
			),
			h.Section(h.Class("frame tool-frame"), h.Aria("labelledby", "tool-title"),
				h.Div(h.ID("tool-title"), h.Class("frame-title tool-title"),
					h.Span(h.Class("tool-index"), g.Text(index(i))),
					h.Span(h.Class("tool-title-dot"), h.Aria("hidden", "true"), g.Text("·")),
					h.H1(g.Text(tool.Name)),
				),
				tool.Page(),
			),
		),
	}
}

// docSection is one part of a prose page: its label in the margin and its
// text beside it.
func docSection(title string, children ...g.Node) g.Node {
	return h.Section(h.Class("doc-section"),
		h.H2(h.Class("doc-label"), g.Text(title)),
		h.Div(h.Class("doc-body"), g.Group(children)),
	)
}

func docHeader(kicker, title, lede string) g.Node {
	return h.Header(h.Class("doc-header"),
		h.P(h.Class("eyebrow"), g.Text(kicker)),
		h.H1(g.Text(title)),
		h.P(h.Class("doc-lede"), g.Text(lede)),
	)
}

func (gen *generator) aboutPage() page {
	var engines []g.Node
	for i, tool := range gen.tools {
		module := "None"
		if len(tool.Modules) > 0 {
			var names []string
			for _, m := range tool.Modules {
				names = append(names, m.Name)
			}
			module = strings.Join(names, ", ")
		}
		engines = append(engines, h.Tr(
			h.Td(h.Class("num"), g.Text(index(i))),
			h.Th(h.Scope("row"), h.A(h.Href(tool.Path()), g.Text(tool.Name))),
			h.Td(g.Text(tool.Engine.Label())),
			h.Td(h.Class("mono"), g.Text(module)),
		))
	}
	return page{
		Path:        pathAbout,
		Title:       "About — " + Name,
		Description: "How LibreUtils works: static pages, small scripts and Go WebAssembly that run on your device, with no uploads, no tracking and no accounts.",
		Nav:         "about",
		Body: h.Div(h.Class("container doc"),
			docHeader("About", "About "+Name, "Small, free tools that do their work on your device and nowhere else."),
			docSection("What it is",
				h.P(g.Text(Name+" is a collection of tools for everyday jobs: inspecting and removing metadata from photos, videos, audio, PDF and Office documents before sharing them, checking a download, packing a few files, generating a password. Many sites offer the same, but ask you to upload your files to do it. Here nothing is uploaded: the page you open contains the whole tool, and your files never leave your browser.")),
			),
			docSection("How it works",
				h.P(g.Text("The site is a set of plain HTML pages, generated ahead of time by a Go program. Each tool loads only its own small script. Where the work is heavy—including AES-GCM, ChaCha20-Poly1305, XChaCha20-Poly1305, Argon2id, PBKDF2, scrypt, 25 checksums, image optimization, metadata scrubbing, and archive handling—it is done by Go code compiled to WebAssembly (using TinyGo v0.45.0 for crypto-hash, image-compressor and metadata-scrubber, and standard Go 1.27.5 for archive-manager), which runs in a background worker so the page stays responsive, and which is only downloaded when you first use that tool. Image Compressor pairs browser-native canvas codecs for JPEG, WebP, AVIF and SVG with its lazy-loaded TinyGo module for animated GIF optimization, lossy RGBA palette-quantized PNG, TIFF, BMP and ICO. Archive Manager and Checksum Generator read files incrementally via File.slice() inside their workers, so large archives (ZIP, 7z, RAR, TAR, ZST, XZ, BZ2, LZ4, BR) are inspected, unlocked with a password where encrypted (ZIP AES-256/ZipCrypto, 7z, RAR), and extracted—or packed with configurable compression levels and optional AES-256 ZIP encryption—and files of any size are hashed, without fixed size caps or whole-file copies in memory. Here is what each tool runs on:")),
				h.Div(h.Class("table-wrap"),
					h.Table(h.Class("data-table spec-table"),
						h.Caption(h.Class("sr-only"), g.Text("What each tool runs on")),
						h.THead(h.Tr(
							h.Th(h.Scope("col"), h.Class("num"), g.Text("No.")),
							h.Th(h.Scope("col"), g.Text("Tool")),
							h.Th(h.Scope("col"), g.Text("Runs on")),
							h.Th(h.Scope("col"), g.Text("WebAssembly module")),
						)),
						h.TBody(g.Group(engines)),
					),
				),
			),
			docSection("Works offline",
				h.P(g.Text("After your first visit the browser keeps a copy of the site, so every tool keeps working without a connection. You can also install the site as an app from your browser's menu. When a new version is published you are told, and it is only applied when you choose to reload.")),
			),
			docSection("Check it yourself",
				h.P(g.Text("You do not have to take any of this on trust. The complete source code is public, and the network tab of your browser's developer tools shows that using a tool sends nothing anywhere.")),
				h.P(h.A(h.Class("link-arrow"), h.Href(SourceURL), h.Rel("noopener noreferrer"), g.Text("Source code on GitHub"))),
			),
		),
	}
}

func (gen *generator) legalPage() page {
	license := func(title, file string) g.Node {
		return h.Details(h.Class("license"),
			h.Summary(g.Text(title)),
			h.Pre(h.Class("license-text"), h.TabIndex("0"), g.Text(string(mustRead(path.Join("licenses", file))))),
		)
	}
	return page{
		Path:        pathLegal,
		Title:       "Legal and privacy — " + Name,
		Description: "License, privacy statement and third-party notices for LibreUtils: free software under the AGPL-3.0 that processes everything on your device.",
		Nav:         "legal",
		Body: h.Div(h.Class("container doc"),
			docHeader("Legal", "Legal and privacy", "The license of "+Name+", what happens to your data, and the software it is built on."),
			docSection("License",
				h.P(g.Text(Name+" is free software: you may use, study, share and change it under the terms of the GNU Affero General Public License, version 3 (AGPL-3.0). If you run a changed version as a website, that license asks you to offer your users its source code, as this site does:")),
				h.P(h.A(h.Href(SourceURL), h.Rel("noopener noreferrer"), g.Text("Source code of "+Name))),
				h.P(g.Text("The software is provided without warranty of any kind. Check results that matter before you rely on them, and keep the originals of files you process.")),
			),
			docSection("Privacy",
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The files and text you give to a tool are processed on your device. They are not sent to this site or to anyone else.")),
					h.Li(g.Text("There are no accounts, no cookies, no analytics, no advertising, and no scripts or fonts from other sites.")),
					h.Li(g.Text("Your browser stores four things for this site: your choice of light or dark theme, whether the list of tools is collapsed, the names of the last six tools you opened so that the home page and the search can offer them again, and a copy of the site's own files so that it works offline. The list of recent tools never leaves your device, and the Clear button above the catalog on the home page empties it. A file you drop on the drop bar waits in your browser for the fraction of a second the next page needs to pick it up, and is then removed. Clearing the site data in your browser removes all of it.")),
					h.Li(g.Text("The pages are delivered by a hosting provider, currently Cloudflare Pages. As with any website, the provider sees the internet address a request comes from and the browser that sent it, and may log them. "+Name+" adds no tracking of its own.")),
				),
			),
			docSection("Third-party software",
				h.P(g.Text(Name+" has no JavaScript dependencies. It is built with the following software; every notice is shown in full below the table:")),
				h.Div(h.Class("table-wrap"),
					h.Table(h.Class("data-table"),
						h.Caption(h.Class("sr-only"), g.Text("Third-party software")),
						h.THead(h.Tr(
							h.Th(h.Scope("col"), g.Text("Software")),
							h.Th(h.Scope("col"), g.Text("License")),
							h.Th(h.Scope("col"), g.Text("Where it is used")),
						)),
						h.TBody(
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://go.dev/"), h.Rel("noopener noreferrer"), g.Text("Go standard library and runtime"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Compiled into the WebAssembly modules, including SHA-2, SHA-3, MD5, SHA-1, CRC and FNV, together with the Go script that starts archive-manager (wasm_exec.js).")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://tinygo.org/"), h.Rel("noopener noreferrer"), g.Text("TinyGo runtime and wasm_exec.js"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Compiles crypto-hash, image-compressor and metadata-scrubber to WebAssembly, together with its runtime and wasm_exec.js.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://llvm.org/"), h.Rel("noopener noreferrer"), g.Text("LLVM compiler-rt"))),
								h.Td(g.Text("Apache-2.0 WITH LLVM-exception")),
								h.Td(g.Text("Low-level compiler runtime routines linked into the TinyGo WebAssembly modules.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/WebAssembly/wasi-libc"), h.Rel("noopener noreferrer"), g.Text("wasi-libc (including cloudlibc and musl)"))),
								h.Td(g.Text("Apache-2.0 WITH LLVM-exception, BSD-2-Clause, MIT")),
								h.Td(g.Text("Minimal C runtime routines linked into the TinyGo WebAssembly modules.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://www.eff.org/deeplinks/2016/07/new-wordlists-random-passphrases"), h.Rel("noopener noreferrer"), g.Text("EFF Large Wordlist"))),
								h.Td(g.Text("CC-BY-3.0, Electronic Frontier Foundation")),
								h.Td(g.Text("The 7,776 words the Password Generator draws its passphrases from, with the dice numbers removed.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://pkg.go.dev/golang.org/x/crypto"), h.Rel("noopener noreferrer"), g.Text("golang.org/x/crypto (argon2, blake2b, blake2s, chacha20poly1305, pbkdf2, ripemd160, scrypt)"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Argon2id, scrypt, ChaCha20-Poly1305, XChaCha20-Poly1305, BLAKE2b-256, BLAKE2b-512, BLAKE2s-256 and RIPEMD-160 in the crypto-hash WebAssembly module (Encryption / Decryption and Checksum Generator), and PBKDF2 key derivation used by yeka/zip for WinZip AES-256 encryption in archive-manager.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/lukechampine/blake3"), h.Rel("noopener noreferrer"), g.Text("BLAKE3 for Go (lukechampine.com/blake3)"))),
								h.Td(g.Text("MIT")),
								h.Td(g.Text("BLAKE3 in the crypto-hash WebAssembly module, which the Checksum Generator uses.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/cespare/xxhash"), h.Rel("noopener noreferrer"), g.Text("xxhash (github.com/cespare/xxhash)"))),
								h.Td(g.Text("MIT")),
								h.Td(g.Text("xxHash64 in the crypto-hash WebAssembly module, which the Checksum Generator uses.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/klauspost/cpuid"), h.Rel("noopener noreferrer"), g.Text("golang.org/x/sys and klauspost/cpuid"))),
								h.Td(g.Text("BSD-3-Clause (x/sys), MIT (cpuid)")),
								h.Td(g.Text("Named by the packages above for processor-specific speedups on desktop builds. They are not compiled into the WebAssembly modules your browser downloads.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://www.gomponents.com/"), h.Rel("noopener noreferrer"), g.Text("gomponents"))),
								h.Td(g.Text("MIT")),
								h.Td(g.Text("Generates the pages when the site is built. It is not part of what your browser downloads.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/ulikunitz/xz"), h.Rel("noopener noreferrer"), g.Text("ulikunitz/xz"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Pure-Go XZ compression and decompression in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/yeka/zip"), h.Rel("noopener noreferrer"), g.Text("yeka/zip"))),
								h.Td(g.Text("MIT")),
								h.Td(g.Text("Pure-Go WinZip AES-256 and ZipCrypto encrypted ZIP reader and writer in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/klauspost/compress"), h.Rel("noopener noreferrer"), g.Text("klauspost/compress"))),
								h.Td(g.Text("BSD-3-Clause, Apache-2.0, MIT")),
								h.Td(g.Text("Pure-Go Zstandard compression and decompression in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/bodgit/sevenzip"), h.Rel("noopener noreferrer"), g.Text("bodgit/sevenzip (with bodgit/plumbing, bodgit/windows)"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Pure-Go 7-Zip reader in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/nwaples/rardecode"), h.Rel("noopener noreferrer"), g.Text("nwaples/rardecode/v2"))),
								h.Td(g.Text("BSD-2-Clause")),
								h.Td(g.Text("Pure-Go RAR4 and RAR5 reader in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/dsnet/compress"), h.Rel("noopener noreferrer"), g.Text("dsnet/compress"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Pure-Go bzip2 compression in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/pierrec/lz4"), h.Rel("noopener noreferrer"), g.Text("pierrec/lz4/v4"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Pure-Go LZ4 decompression in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/andybalholm/brotli"), h.Rel("noopener noreferrer"), g.Text("andybalholm/brotli"))),
								h.Td(g.Text("MIT")),
								h.Td(g.Text("Pure-Go Brotli decompression in the archive-manager WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/stangelandcl/ppmd"), h.Rel("noopener noreferrer"), g.Text("stangelandcl/ppmd"))),
								h.Td(g.Text("MIT")),
								h.Td(g.Text("PPMd decompression used by bodgit/sevenzip inside archive-manager.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/hashicorp/golang-lru"), h.Rel("noopener noreferrer"), g.Text("hashicorp/golang-lru/v2"))),
								h.Td(g.Text("MPL-2.0")),
								h.Td(g.Text("LRU cache used by bodgit/sevenzip inside archive-manager.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://github.com/spf13/afero"), h.Rel("noopener noreferrer"), g.Text("spf13/afero"))),
								h.Td(g.Text("Apache-2.0")),
								h.Td(g.Text("Filesystem abstraction used by bodgit/sevenzip inside archive-manager.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://go4.org/"), h.Rel("noopener noreferrer"), g.Text("go4.org"))),
								h.Td(g.Text("Apache-2.0")),
								h.Td(g.Text("Reader utilities used by bodgit/sevenzip inside archive-manager.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://pkg.go.dev/golang.org/x/image"), h.Rel("noopener noreferrer"), g.Text("golang.org/x/image"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Pure-Go TIFF, BMP and WebP codecs in the image-compressor WebAssembly module.")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://pkg.go.dev/golang.org/x/text"), h.Rel("noopener noreferrer"), g.Text("golang.org/x/text"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Unicode text utilities used by bodgit/sevenzip and spf13/afero inside archive-manager.")),
							),
						),
					),
				),
				h.Div(h.Class("license-list"),
					license("License of the EFF Large Wordlist", "eff-large-wordlist.txt"),
					license("License of the Go standard library and runtime", "go.txt"),
					license("License of TinyGo", "tinygo.txt"),
					license("License of LLVM compiler-rt", "llvm-compiler-rt.txt"),
					license("License of wasi-libc, cloudlibc and musl", "wasi-libc.txt"),
					license("License of golang.org/x/crypto, golang.org/x/image and golang.org/x/sys", "golang-x.txt"),
					license("License of BLAKE3 for Go", "blake3.txt"),
					license("License of xxhash", "xxhash.txt"),
					license("License of klauspost/cpuid", "cpuid.txt"),
					license("License of gomponents", "gomponents.txt"),
					license("License of ulikunitz/xz", "ulikunitz-xz.txt"),
					license("License of yeka/zip", "yeka-zip.txt"),
					license("License of klauspost/compress", "klauspost-compress.txt"),
					license("License of bodgit/sevenzip", "bodgit-sevenzip.txt"),
					license("License of bodgit/plumbing", "bodgit-plumbing.txt"),
					license("License of bodgit/windows", "bodgit-windows.txt"),
					license("License of nwaples/rardecode/v2", "rardecode.txt"),
					license("License of dsnet/compress", "dsnet-compress.txt"),
					license("License of pierrec/lz4/v4", "pierrec-lz4.txt"),
					license("License of andybalholm/brotli", "andybalholm-brotli.txt"),
					license("License of stangelandcl/ppmd", "stangelandcl-ppmd.txt"),
					license("License of hashicorp/golang-lru/v2", "hashicorp-golang-lru.txt"),
					license("License of spf13/afero", "spf13-afero.txt"),
					license("License of go4.org", "go4.txt"),
					license("License of golang.org/x/text", "golang-x-text.txt"),
				),
			),
		),
	}
}

func (gen *generator) notFoundPage() page {
	var tools []g.Node
	for i, tool := range gen.tools {
		tools = append(tools, h.Li(h.A(h.Href(tool.Path()),
			h.Span(h.Class("tool-index"), g.Text(index(i))),
			h.Span(g.Text(tool.Name)),
		)))
	}
	return page{
		Path:        pathNotFound,
		Title:       "Page not found — " + Name,
		Description: "This page does not exist. Go back to the LibreUtils catalog of privacy-first tools that run in your browser.",
		NoIndex:     true,
		Body: h.Div(h.Class("container doc"),
			h.Header(h.Class("doc-header"),
				h.P(h.Class("error-code"), h.Aria("hidden", "true"), g.Text("404")),
				h.H1(g.Text("Page not found")),
				h.P(h.Class("doc-lede"), g.Text("There is nothing at this address. It may have been mistyped, or the page may have moved.")),
			),
			docSection("Looking for a tool?",
				h.Ul(h.Class("index-list"), g.Group(tools)),
				h.P(h.A(h.Class("link-arrow"), h.Href(pathHome), g.Text("Back to all tools"))),
			),
		),
	}
}
