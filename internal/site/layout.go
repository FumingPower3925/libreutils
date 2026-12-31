package site

import (
	"bytes"
	"encoding/json"
	"strings"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"
)

// page is one HTML page of the site.
type page struct {
	// Path is the address of the page: "/", "/about/" or "/404.html".
	Path        string
	Title       string
	Description string
	// Nav names the entry of the main navigation the page belongs to.
	Nav string
	// NoIndex keeps the page out of search engines and out of the sitemap.
	NoIndex bool
	// Assets is what the page's scripts need to know about its files.
	Assets pageAssets
	Body   g.Node
}

// wasmAsset names the WebAssembly binary and matching wasm_exec.js runtime
// script for one module.
type wasmAsset struct {
	URL  string `json:"url"`
	Exec string `json:"exec"`
}

// pageAssets is handed to the scripts of a page as a JSON data block. It is
// the only place the content-hashed names of scripts, modules and data files
// appear, so no script has to be rewritten when another file changes.
type pageAssets struct {
	// Module is the script of the page itself. It exports init(lu).
	Module string `json:"module,omitempty"`
	// Worker is the script a WebAssembly worker runs.
	Worker string `json:"worker,omitempty"`
	// WASM maps the modules the page may load to their binary and exec script addresses.
	WASM map[string]wasmAsset `json:"wasm,omitempty"`
	// Data maps the data files of the page's tool to their addresses.
	Data map[string]string `json:"data,omitempty"`
}

// file returns where the page is stored: a directory address is served from
// the index.html inside it.
func (p page) file() string {
	name := strings.TrimPrefix(p.Path, "/")
	if name == "" || strings.HasSuffix(name, "/") {
		return name + "index.html"
	}
	return name
}

const themeColor = "#613e9c"

func (gen *generator) renderPage(p page) ([]byte, error) {
	assets, err := json.Marshal(p.Assets)
	if err != nil {
		return nil, err
	}
	canonical := gen.origin + p.Path
	image := gen.origin + "/og-image.png"

	head := []g.Node{
		h.Meta(h.Charset("utf-8")),
		h.Meta(h.Name("viewport"), h.Content("width=device-width, initial-scale=1")),
	}
	if p.Path == "/" {
		// Old links of the form /#/tools/... are sent on before anything is shown.
		var slugs []string
		for _, tool := range gen.tools {
			slugs = append(slugs, tool.Slug)
		}
		head = append(head, h.Script(h.Src(gen.shared.legacyRedirect), h.Data("tools", strings.Join(slugs, " "))))
	}
	head = append(head,
		// Before the style sheet, so that the saved theme applies to the first paint.
		h.Script(h.Src(gen.shared.themeInit)),
		h.TitleEl(g.Text(p.Title)),
		h.Meta(h.Name("description"), h.Content(p.Description)),
		h.Meta(h.Name("color-scheme"), h.Content("light dark")),
		h.Meta(h.Name("theme-color"), h.Content(themeColor)),
		g.If(p.NoIndex, h.Meta(h.Name("robots"), h.Content("noindex"))),
		g.If(!p.NoIndex, h.Link(h.Rel("canonical"), h.Href(canonical))),
		h.Link(h.Rel("stylesheet"), h.Href(gen.shared.styles)),
		h.Link(h.Rel("icon"), h.Href("/favicon.svg"), h.Type("image/svg+xml")),
		h.Link(h.Rel("apple-touch-icon"), h.Href("/apple-touch-icon.png")),
		h.Link(h.Rel("manifest"), h.Href("/manifest.json")),
		h.Meta(g.Attr("property", "og:type"), h.Content("website")),
		h.Meta(g.Attr("property", "og:site_name"), h.Content(Name)),
		h.Meta(g.Attr("property", "og:title"), h.Content(p.Title)),
		h.Meta(g.Attr("property", "og:description"), h.Content(p.Description)),
		g.If(!p.NoIndex, h.Meta(g.Attr("property", "og:url"), h.Content(canonical))),
		h.Meta(g.Attr("property", "og:image"), h.Content(image)),
		h.Meta(g.Attr("property", "og:image:width"), h.Content("1200")),
		h.Meta(g.Attr("property", "og:image:height"), h.Content("630")),
		h.Meta(g.Attr("property", "og:image:alt"), h.Content(Name+" logo")),
		h.Meta(h.Name("twitter:card"), h.Content("summary_large_image")),
		h.Meta(h.Name("twitter:title"), h.Content(p.Title)),
		h.Meta(h.Name("twitter:description"), h.Content(p.Description)),
		h.Meta(h.Name("twitter:image"), h.Content(image)),
		// A data block, not a script: the browser does not run it. Marshal
		// escapes "<", so the block cannot be closed from inside.
		h.Script(h.Type("application/json"), h.ID("lu-assets"), g.Raw(string(assets))),
		h.Link(h.Rel("modulepreload"), h.Href(gen.shared.core)),
		g.If(p.Assets.Module != "", h.Link(h.Rel("modulepreload"), h.Href(p.Assets.Module))),
		h.Script(h.Type("module"), h.Src(gen.shared.core)),
	)

	document := h.Doctype(h.HTML(h.Lang("en"),
		h.Head(head...),
		h.Body(
			h.A(h.Class("skip-link"), h.Href("#main"), g.Text("Skip to the main content")),
			h.NoScript(h.P(h.Class("noscript-banner"),
				g.Text(Name+" works entirely in your browser, so its tools need JavaScript. Nothing you enter is sent anywhere."))),
			siteHeader(p.Nav),
			h.Main(h.ID("main"), h.Class("site-main"), h.TabIndex("-1"), p.Body),
			siteFooter(),
			// The announcement is separate from the notice: a live region
			// has to be in the page before something is written into it.
			h.P(h.ID("update-status"), h.Class("sr-only"), h.Role("status")),
			h.Div(h.ID("update-toast"), h.Class("toast"), g.Attr("hidden"),
				h.Span(g.Text("Update ready")),
				h.Button(h.Type("button"), h.Class("btn btn-primary"), g.Text("Reload")),
			),
		),
	))

	var buf bytes.Buffer
	if err := document.Render(&buf); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

func siteHeader(active string) g.Node {
	link := func(href, label, id string) g.Node {
		return h.A(h.Class("nav-link"), h.Href(href), g.If(active == id, h.Aria("current", "page")), g.Text(label))
	}
	return h.Header(h.Class("site-header"),
		h.Div(h.Class("header-inner"),
			h.A(h.Class("brand"), h.Href("/"),
				h.Img(h.Class("brand-mark"), h.Src("/favicon.svg"), h.Alt(""), h.Width("28"), h.Height("28")),
				h.Span(g.Text(Name)),
			),
			h.Nav(h.Class("site-nav"), h.Aria("label", "Main"),
				link("/", "Tools", "tools"),
				link("/about/", "About", "about"),
				link("/legal/", "Legal", "legal"),
				// The label stays the same; aria-pressed says whether it is on.
				h.Button(h.Type("button"), h.ID("theme-toggle"), h.Class("theme-toggle"), h.Aria("pressed", "false"), g.Text("Dark mode")),
			),
		),
	)
}

func siteFooter() g.Node {
	return h.Footer(h.Class("site-footer"),
		h.Div(h.Class("footer-inner"),
			h.Span(g.Text(Name+" is free software under the AGPL-3.0. Everything runs in your browser.")),
			h.Nav(h.Class("footer-links"), h.Aria("label", "Footer"),
				h.A(h.Href("/"), g.Text("All tools")),
				h.A(h.Href("/about/"), g.Text("About")),
				h.A(h.Href("/legal/"), g.Text("Legal and privacy")),
				h.A(h.Href(SourceURL), h.Rel("noopener noreferrer"), g.Text("Source code")),
			),
		),
	)
}
