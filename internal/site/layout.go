package site

import (
	"bytes"
	"encoding/json"
	"strings"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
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

// mcpOp is one browser-callable WebMCP operation emitted into lu-assets for
// pure text/data tool pages. Schemas come directly from registry.Tool.Ops.
type mcpOp struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	ReadOnly    bool            `json:"readOnly"`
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
	// Palette is the script of the command palette and Index the list of
	// tools it searches. Both are on every page and fetched on first use.
	Palette string `json:"palette,omitempty"`
	Index   string `json:"index,omitempty"`
	// Tool is the slug of the tool the page belongs to, so that the page can
	// be remembered in the list of recently used tools. It is empty on pages
	// that are not a tool.
	Tool string `json:"tool,omitempty"`
	// MCP lists the browser-callable WebMCP operations for pure text/data
	// tool pages. Empty on non-tool pages and binary/file tool pages.
	MCP []mcpOp `json:"mcp,omitempty"`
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

// themeColor tints the browser's own frame around the site: the canvas of
// the light theme.
const themeColor = "#f6f5f0"

func (gen *generator) renderPage(p page) ([]byte, error) {
	p.Assets.Palette, p.Assets.Index = gen.shared.palette, gen.shared.index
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

// brandMark is the favicon drawn inline: a carbon tile, the letter L and
// the signal dot. Its colours come from the style sheet, so it follows the
// theme.
func brandMark() g.Node {
	return h.SVG(h.Class("brand-mark"), g.Attr("viewBox", "0 0 100 100"), h.Aria("hidden", "true"), g.Attr("focusable", "false"),
		g.El("rect", h.Class("brand-tile"), g.Attr("width", "100"), g.Attr("height", "100"), g.Attr("rx", "14")),
		g.El("path", h.Class("brand-letter"), g.Attr("d", "M38 26V72H66")),
		g.El("circle", h.Class("brand-dot"), g.Attr("cx", "66"), g.Attr("cy", "34"), g.Attr("r", "7")),
	)
}

func siteHeader(active string) g.Node {
	link := func(href, label, id string) g.Node {
		return h.A(h.Class("nav-link"), h.Href(href), g.If(active == id, h.Aria("current", "page")), g.Text(label))
	}
	return h.Header(h.Class("site-header"),
		h.Div(h.Class("header-inner"),
			h.A(h.Class("brand"), h.Href("/"),
				brandMark(),
				h.Span(h.Class("brand-name"), g.Text(Name)),
			),
			h.Nav(h.Class("site-nav"), h.Aria("label", "Main"),
				link("/", "Tools", "tools"),
				link("/about/", "About", "about"),
				link("/legal/", "Legal", "legal"),
				paletteTrigger(),
				themeToggle(),
			),
		),
	)
}

const (
	// sunGlyph is an eight-ray sun on a 24 unit grid, shown in the dark theme.
	sunGlyph = "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"
	// moonGlyph is a crescent moon on a 24 unit grid, shown in the light theme.
	moonGlyph = "M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"
)

// themeToggle switches between the light and dark themes. Both icons are
// rendered inline so CSS shows the right one before any script runs: a sun
// while the page is dark, a moon while it is light.
func themeToggle() g.Node {
	return h.Button(h.Type("button"), h.ID("theme-toggle"), h.Class("theme-toggle"),
		h.Aria("label", "Switch to dark theme"), h.Title("Switch to dark theme"),
		ui.Glyph("theme-icon theme-icon-sun", sunGlyph),
		ui.Glyph("theme-icon theme-icon-moon", moonGlyph),
	)
}

// paletteTrigger opens the command palette. The shortcut shown is the one
// for other systems; the script swaps it for the Command key on an Apple device.
func paletteTrigger() g.Node {
	return h.Button(h.Type("button"), h.ID("palette-open"), h.Class("palette-trigger"),
		h.Aria("haspopup", "dialog"), h.Aria("keyshortcuts", "Control+K Meta+K"),
		ui.Glyph("palette-trigger-icon", "M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM15.5 15.5 20 20"),
		h.Span(g.Text("Search")),
		h.Kbd(h.Class("kbd palette-trigger-kbd"), h.Aria("hidden", "true"), g.Text("Ctrl K")),
	)
}

func siteFooter() g.Node {
	return h.Footer(h.Class("site-footer"),
		h.Div(h.Class("footer-inner"),
			h.Div(h.Class("footer-brand"),
				h.P(h.Class("footer-name"), g.Text(Name)),
				h.P(h.Class("footer-note"), g.Text("Free software under the "), h.A(h.Href("https://www.gnu.org/licenses/agpl-3.0.en.html"), h.Rel("noopener noreferrer"), g.Text("AGPL-3.0")), g.Text(". Every tool runs on your device; nothing you give it is sent anywhere.")),
			),
			h.Nav(h.Class("footer-links"), h.Aria("label", "Footer"),
				h.A(h.Href("/"), g.Text("All tools")),
				h.A(h.Href("/about/"), g.Text("About")),
				h.A(h.Href("/legal/"), g.Text("Legal and privacy")),
				h.A(h.Href(SourceURL), h.Rel("noopener noreferrer"), g.Text("Source code")),
			),
		),
	)
}
