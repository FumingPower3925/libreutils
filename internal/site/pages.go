package site

import (
	"path"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/registry"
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
	for _, tool := range gen.tools {
		gen.pages = append(gen.pages, gen.toolPage(tool))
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
	used := map[registry.Category]bool{}
	for _, tool := range gen.tools {
		used[tool.Category] = true
	}
	filter := func(id, label string, pressed bool) g.Node {
		state := "false"
		if pressed {
			state = "true"
		}
		return h.Button(h.Type("button"), h.Class("category-btn"), h.Data("category", id), h.Aria("pressed", state), g.Text(label))
	}
	filters := []g.Node{filter("all", "All", true)}
	for _, category := range registry.Categories() {
		if used[category] {
			filters = append(filters, filter(string(category), category.Label(), false))
		}
	}

	var cards []g.Node
	for _, tool := range gen.tools {
		cards = append(cards, h.Li(h.Data("category", string(tool.Category)), h.Data("search", tool.SearchText()),
			h.A(h.Class("tool-card"), h.Href(tool.Path()),
				h.Span(h.Class("tool-card-top"),
					h.Span(h.Class("badge"), g.Text(tool.Category.Label())),
				),
				h.H3(g.Text(tool.Name)),
				h.P(g.Text(tool.Description)),
			),
		))
	}

	return page{
		Path:        pathHome,
		Title:       Name + " — Privacy-first tools that run in your browser",
		Description: "Free, open-source tools for files, text and passwords that run entirely in your browser. Nothing is uploaded and nothing is tracked.",
		Nav:         "tools",
		Assets:      pageAssets{Module: gen.shared.home},
		Body: g.Group{
			h.Section(h.Class("hero"),
				h.P(h.Class("hero-badge"), g.Text("Runs entirely in your browser")),
				h.H1(h.Class("hero-title"), g.Text("Your privacy-first toolkit")),
				h.P(h.Class("hero-desc"), g.Text("Free, open-source tools for everyday jobs with files, text and passwords. Your data stays on your device: there is no upload, no account and no tracking.")),
				h.Ul(h.Class("hero-pillars"),
					h.Li(g.Text("No uploads")),
					h.Li(g.Text("No tracking")),
					h.Li(g.Text("Works offline")),
					h.Li(g.Text("Open source")),
				),
			),
			h.Div(h.Class("container"),
				h.H2(g.Text("Tools")),
				h.Div(h.Class("catalog-controls"),
					h.Div(
						h.Label(h.For("tool-search"), h.Class("sr-only"), g.Text("Search the tools")),
						h.Input(h.Type("search"), h.ID("tool-search"), h.Class("search-input"),
							h.Placeholder("Search, for example: zip, exif, sha256"), h.AutoComplete("off")),
					),
					h.Div(h.ID("category-nav"), h.Class("category-nav"), h.Role("group"), h.Aria("label", "Show one category"), g.Group(filters)),
				),
				h.P(h.ID("tools-count"), h.Class("sr-only"), h.Role("status")),
				h.Ul(h.ID("tools-grid"), h.Class("tools-grid"), g.Group(cards)),
				h.P(h.ID("tools-empty"), h.Class("empty-state"), g.Attr("hidden"), g.Text("No tool matches. Try another word or another category.")),
			),
		},
	}
}

// toolPage wraps a tool's own page in the frame every tool shares.
func (gen *generator) toolPage(tool registry.Tool) page {
	assets := pageAssets{Module: gen.scripts[tool.Slug], Data: gen.data[tool.Slug]}
	if len(tool.Modules) > 0 {
		assets.Worker = gen.shared.worker
		assets.WASM = map[string]wasmAsset{}
		for _, module := range tool.Modules {
			assets.WASM[module.Name] = gen.wasm[module.Name]
		}
	}
	return page{
		Path:        tool.Path(),
		Title:       tool.Name + " — " + Name,
		Description: tool.Description,
		Assets:      assets,
		Body: h.Div(h.Class("container-narrow"),
			h.Header(h.Class("tool-header"),
				h.Nav(h.Class("breadcrumb"), h.Aria("label", "Breadcrumb"),
					h.A(h.Href(pathHome), g.Text("All tools")),
					h.Span(h.Aria("hidden", "true"), g.Text(" / ")),
					h.Span(h.Aria("current", "page"), g.Text(tool.Name)),
				),
				h.H1(g.Text(tool.Name)),
				h.P(g.Text(tool.Description)),
				h.Div(h.Class("row"),
					h.Span(h.Class("badge"), g.Text(tool.Category.Label())),
				),
			),
			tool.Page(),
		),
	}
}

func (gen *generator) aboutPage() page {
	var engines []g.Node
	for _, tool := range gen.tools {
		engines = append(engines, h.Tr(
			h.Th(h.Scope("row"), h.A(h.Href(tool.Path()), g.Text(tool.Name))),
			h.Td(g.Text(tool.Engine.Label())),
		))
	}
	return page{
		Path:        pathAbout,
		Title:       "About — " + Name,
		Description: "How LibreUtils works: static pages, small scripts and Go WebAssembly that run on your device, with no uploads, no tracking and no accounts.",
		Nav:         "about",
		Body: h.Div(h.Class("container-narrow"),
			h.Header(h.Class("tool-header"),
				h.H1(g.Text("About "+Name)),
				h.P(g.Text("Small, free tools that do their work on your device and nowhere else.")),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("What it is")),
				h.P(g.Text(Name+" is a collection of tools for everyday jobs: cleaning metadata from a photo before sharing it, checking a download, packing a few files, generating a password. Many sites offer the same, but ask you to upload your files to do it. Here nothing is uploaded: the page you open contains the whole tool, and your files never leave your browser.")),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("How it works")),
				h.P(g.Text("The site is a set of plain HTML pages, generated ahead of time by a Go program. Each tool loads only its own small script. Where the work is heavy, it is done by Go code compiled to WebAssembly (using TinyGo v0.45.0 for crypto-hash and metadata-scrubber, and standard Go 1.27.5 for archive-manager), which runs in a background worker so the page stays responsive, and which is only downloaded when you first use that tool. Here is what each tool runs on:")),
				h.Div(h.Class("table-wrap"),
					h.Table(h.Class("data-table"),
						h.Caption(h.Class("sr-only"), g.Text("What each tool runs on")),
						h.THead(h.Tr(h.Th(h.Scope("col"), g.Text("Tool")), h.Th(h.Scope("col"), g.Text("Runs on")))),
						h.TBody(g.Group(engines)),
					),
				),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("Works offline")),
				h.P(g.Text("After your first visit the browser keeps a copy of the site, so every tool keeps working without a connection. You can also install the site as an app from your browser's menu. When a new version is published you are told, and it is only applied when you choose to reload.")),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("Check it yourself")),
				h.P(g.Text("You do not have to take any of this on trust. The complete source code is public, and the network tab of your browser's developer tools shows that using a tool sends nothing anywhere.")),
				h.P(h.A(h.Href(SourceURL), h.Rel("noopener noreferrer"), g.Text("Source code on GitHub"))),
			),
		),
	}
}

func (gen *generator) legalPage() page {
	license := func(title, file string) g.Node {
		return h.Details(
			h.Summary(g.Text(title)),
			h.Pre(h.Class("license-text"), h.TabIndex("0"), g.Text(string(mustRead(path.Join("licenses", file))))),
		)
	}
	return page{
		Path:        pathLegal,
		Title:       "Legal and privacy — " + Name,
		Description: "License, privacy statement and third-party notices for LibreUtils: free software under the AGPL-3.0 that processes everything on your device.",
		Nav:         "legal",
		Body: h.Div(h.Class("container-narrow"),
			h.Header(h.Class("tool-header"),
				h.H1(g.Text("Legal and privacy")),
				h.P(g.Text("The license of "+Name+", what happens to your data, and the software it is built on.")),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("License")),
				h.P(g.Text(Name+" is free software: you may use, study, share and change it under the terms of the GNU Affero General Public License, version 3 (AGPL-3.0). If you run a changed version as a website, that license asks you to offer your users its source code, as this site does:")),
				h.P(h.A(h.Href(SourceURL), h.Rel("noopener noreferrer"), g.Text("Source code of "+Name))),
				h.P(g.Text("The software is provided without warranty of any kind. Check results that matter before you rely on them, and keep the originals of files you process.")),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("Privacy")),
				h.Ul(
					h.Li(g.Text("The files and text you give to a tool are processed on your device. They are not sent to this site or to anyone else.")),
					h.Li(g.Text("There are no accounts, no cookies, no analytics, no advertising, and no scripts or fonts from other sites.")),
					h.Li(g.Text("Your browser stores two things for this site: your choice of light or dark theme, and a copy of the site's own files so that it works offline. Clearing the site data in your browser removes both.")),
					h.Li(g.Text("The pages are delivered by a hosting provider, currently Cloudflare Pages. As with any website, the provider sees the internet address a request comes from and the browser that sent it, and may log them. "+Name+" adds no tracking of its own.")),
				),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("Third-party software")),
				h.P(g.Text(Name+" has no JavaScript dependencies. It is built with the following software:")),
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
								h.Td(g.Text("Compiled into the WebAssembly modules, together with the Go script that starts archive-manager (wasm_exec.js).")),
							),
							h.Tr(
								h.Th(h.Scope("row"), h.A(h.Href("https://tinygo.org/"), h.Rel("noopener noreferrer"), g.Text("TinyGo runtime and wasm_exec.js"))),
								h.Td(g.Text("BSD-3-Clause")),
								h.Td(g.Text("Compiles crypto-hash and metadata-scrubber to WebAssembly, together with its runtime and wasm_exec.js.")),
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
								h.Th(h.Scope("row"), h.A(h.Href("https://www.gomponents.com/"), h.Rel("noopener noreferrer"), g.Text("gomponents"))),
								h.Td(g.Text("MIT")),
								h.Td(g.Text("Generates the pages when the site is built. It is not part of what your browser downloads.")),
							),
						),
					),
				),
				license("License of the Go standard library and runtime", "go.txt"),
				license("License of TinyGo", "tinygo.txt"),
				license("License of LLVM compiler-rt", "llvm-compiler-rt.txt"),
				license("License of wasi-libc, cloudlibc and musl", "wasi-libc.txt"),
				license("License of gomponents", "gomponents.txt"),
			),
		),
	}
}

func (gen *generator) notFoundPage() page {
	var tools []g.Node
	for _, tool := range gen.tools {
		tools = append(tools, h.Li(h.A(h.Href(tool.Path()), g.Text(tool.Name))))
	}
	return page{
		Path:        pathNotFound,
		Title:       "Page not found — " + Name,
		Description: "This page does not exist. Go back to the LibreUtils catalog of privacy-first tools that run in your browser.",
		NoIndex:     true,
		Body: h.Div(h.Class("container-narrow"),
			h.Header(h.Class("tool-header"),
				h.H1(g.Text("Page not found")),
				h.P(g.Text("There is nothing at this address. It may have been mistyped, or the page may have moved.")),
			),
			h.Section(h.Class("panel"),
				h.H2(g.Text("Looking for a tool?")),
				h.Ul(g.Group(tools)),
				h.P(h.A(h.Href(pathHome), g.Text("Back to all tools"))),
			),
		),
	}
}
