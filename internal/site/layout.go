package site

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/registry"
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
// the light theme (Tokyo Night Day).
const themeColor = "#e1e2e7"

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

	active, position, label := "", "~/libreutils", ""
	if p.Assets.Tool != "" {
		for i, tool := range gen.tools {
			if tool.Slug == p.Assets.Tool {
				active, position, label = tool.Slug, index(i)+" "+tool.Slug, tool.Name
			}
		}
	}
	if p.Path == pathNotFound {
		position, label = "~/libreutils/404", "Page not found"
	}
	shellMain := []g.Node{
		// Home carries its own, larger drop bar at the head of its content.
		g.If(p.Path != pathHome, dropBar(false)),
		h.Main(h.ID("main"), h.Class("site-main"), h.TabIndex("-1"), p.Body),
		siteFooter(),
	}

	document := h.Doctype(h.HTML(h.Lang("en"),
		h.Head(head...),
		h.Body(
			h.A(h.Class("skip-link"), h.Href("#main"), g.Text("Skip to the main content")),
			h.NoScript(h.P(h.Class("noscript-banner"),
				g.Text(Name+" works entirely in your browser, so its tools need JavaScript. Nothing you enter is sent anywhere."))),
			gen.siteHeader(p.Nav),
			h.Div(h.ID("shell"), h.Class("shell"),
				gen.sidebar(active),
				h.Div(h.Class("shell-main"), g.Group(shellMain)),
			),
			h.Div(h.ID("scrim"), h.Class("scrim"), g.Attr("hidden")),
			gen.statusline(position, label),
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

// toolCount is how many tools a page says it lists: the size of the catalog.
func (gen *generator) toolCount() string { return strconv.Itoa(len(gen.tools)) }

// siteHeader is the top bar of the shell: the name, the promise, and on the
// right the finder, the prose pages and the theme switch. Below 960 pixels
// it also holds the button that slides the tool list in.
func (gen *generator) siteHeader(active string) g.Node {
	link := func(href, label, id string) g.Node {
		return h.A(h.Class("nav-link"), h.Href(href), g.If(active == id, h.Aria("current", "page")), g.Text(label))
	}
	return h.Header(h.Class("site-header"),
		h.Div(h.Class("header-inner"),
			h.Button(h.Type("button"), h.ID("nav-toggle"), h.Class("bt nav-toggle"),
				h.Aria("controls", "sidebar"), h.Aria("expanded", "false"), h.Title("Show the list of tools"),
				h.Span(h.Class("nav-toggle-icon"), h.Aria("hidden", "true"), g.Text("☰")), g.Text(" Tools")),
			h.A(h.Class("brand"), h.Href("/"),
				h.Span(h.Class("brand-bar"), h.Aria("hidden", "true"), g.Text("▎")),
				h.Span(h.Class("brand-name"), g.Text(strings.ToUpper(Name))),
			),
			h.P(h.Class("header-tag"), g.Text(gen.toolCount()+" local tools · offline · files never leave this device")),
			h.P(h.Class("header-keys"), h.Aria("hidden", "true"),
				h.Kbd(h.Class("kbd"), g.Text("/")), g.Text(" find "),
				h.Kbd(h.Class("kbd"), g.Text("b")), g.Text(" sidebar "),
				h.Kbd(h.Class("kbd"), g.Text("j")), h.Kbd(h.Class("kbd"), g.Text("k")), g.Text(" move")),
			h.Nav(h.Class("site-nav"), h.Aria("label", "Main"),
				paletteTrigger(),
				link("/about/", "About", "about"),
				link("/legal/", "Legal", "legal"),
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

// paletteTrigger opens the Telescope finder, the command palette. Ctrl+K,
// Cmd+K and the / key open it too; the button is the way for a mouse.
func paletteTrigger() g.Node {
	return h.Button(h.Type("button"), h.ID("palette-open"), h.Class("bt palette-trigger"),
		h.Aria("haspopup", "dialog"), h.Aria("keyshortcuts", "/ Control+K Meta+K"), h.Title("Find a tool (/ or Ctrl+K)"),
		h.Span(h.Class("palette-trigger-key"), h.Aria("hidden", "true"), g.Text("/")),
		g.Text(" Find"),
	)
}

// dropBar is the smart intake of the shell: a file dropped on it, or chosen
// with Browse, opens the tool that fits it. The large one is the head of
// the home page, the small one sits above every other page.
func dropBar(hero bool) g.Node {
	class := "dropbar"
	if hero {
		class += " dropbar-hero"
	}
	return h.Div(h.ID("dropbar"), h.Class(class),
		h.Span(h.Class("dropbar-arrow"), h.Aria("hidden", "true"), g.Text("↓")),
		h.Strong(g.Text("DROP ANY FILE HERE")),
		h.Span(h.Class("dropbar-note"), g.Text("→ the right tool opens")),
		h.Span(h.Class("dropbar-types"), h.Aria("hidden", "true"), g.Text(".ogg .docx .pdf .json .jpg …")),
		h.Button(h.Type("button"), h.ID("dropbar-browse"), h.Class("bt dropbar-browse"), g.Text("Browse…")),
		h.Input(h.Type("file"), h.ID("dropbar-input"), h.Multiple(), h.Class("sr-only"), h.TabIndex("-1"), h.Aria("label", "Choose files; the tool that fits them opens")),
		h.P(h.ID("dropbar-status"), h.Class("dropbar-status"), h.Role("status")),
	)
}

// categoryShort is the four or five letters a category gets in the tool list.
var categoryShort = map[registry.Category]string{
	registry.CategoryFile: "FILE", registry.CategoryImage: "IMG", registry.CategoryText: "TEXT",
	registry.CategoryEncryption: "CRYPT", registry.CategoryPrivacy: "PRIV", registry.CategoryCompression: "COMP",
}

// categoryOrder is the order of the category buttons: the ones for files
// and media first, as in the catalog.
var categoryOrder = []registry.Category{
	registry.CategoryFile, registry.CategoryImage, registry.CategoryText,
	registry.CategoryEncryption, registry.CategoryPrivacy, registry.CategoryCompression,
}

// sidebar is the tool list every page shows on its left: all tools in the
// order of the catalog, written into the HTML so that it is there before any
// script runs. The tool of the page is marked; scripts add the filter, the
// collapse and the drawer of narrow screens.
func (gen *generator) sidebar(active string) g.Node {
	used := map[registry.Category]int{}
	for _, tool := range gen.tools {
		used[tool.Category]++
	}
	cat := func(id, label string, pressed bool, name string) g.Node {
		state := "false"
		if pressed {
			state = "true"
		}
		return h.Button(h.Type("button"), h.Class("side-cat"), h.Data("category", id), h.Aria("pressed", state), h.Title(name), g.Text(label))
	}
	cats := []g.Node{cat("all", "ALL", true, "All tools")}
	for _, category := range categoryOrder {
		if used[category] > 0 {
			cats = append(cats, cat(string(category), categoryShort[category], false, category.Label()))
		}
	}
	rows := make([]g.Node, 0, len(gen.tools))
	for i, tool := range gen.tools {
		rows = append(rows, h.Li(h.Class("side-item"), h.Data("category", string(tool.Category)),
			h.A(h.Class("side-row"), h.Href(tool.Path()), g.If(tool.Slug == active, h.Aria("current", "page")),
				h.Span(h.Class("side-num"), g.Text(index(i))),
				h.Span(h.Class("side-name"), g.Text(tool.Name)),
			)))
	}
	return h.Aside(h.ID("sidebar"), h.Class("sidebar"), h.Aria("label", "Tools"),
		h.Div(h.Class("frame side-frame"),
			h.H2(h.Class("frame-title"), g.Text("TOOLS ("), h.Span(h.ID("side-count"), g.Text(gen.toolCount())), g.Text(")")),
			h.Div(h.Class("side-search"),
				h.Label(h.Class("side-filter"), h.For("side-filter"),
					h.Span(h.Class("side-prompt"), h.Aria("hidden", "true"), g.Text("/")),
					h.Span(h.Class("sr-only"), g.Text("Filter the list of tools")),
					h.Input(h.Type("search"), h.ID("side-filter"), h.Class("side-input"), h.Placeholder("filter tools"),
						h.AutoComplete("off"), h.SpellCheck("false")),
				),
				h.Button(h.Type("button"), h.ID("side-collapse"), h.Class("bt bt-tight side-collapse"),
					h.Aria("controls", "sidebar"), h.Aria("keyshortcuts", "b"), h.Aria("label", "Collapse the list of tools"),
					h.Title("Collapse the list (b)"), g.Text("◀")),
			),
			h.Div(h.Class("side-cats"), h.Role("group"), h.Aria("label", "Show one category of tools"), g.Group(cats)),
			h.Ul(h.ID("side-list"), h.Class("side-list"), g.Group(rows)),
			h.P(h.ID("side-empty"), h.Class("side-empty"), g.Attr("hidden"), g.Text("No tool matches.")),
			h.P(h.Class("side-links"),
				h.A(h.Href("/about/"), g.Text("About")), g.Text(" · "), h.A(h.Href("/legal/"), g.Text("Legal"))),
		),
		// What is left of the list when it is collapsed: one button.
		h.Button(h.Type("button"), h.ID("side-expand"), h.Class("side-expand"),
			h.Aria("controls", "sidebar"), h.Aria("label", "Show the list of tools"), h.Title("Show the list (b)"),
			h.Span(h.Class("side-expand-label"), g.Text("TOOLS")), h.Span(h.Aria("hidden", "true"), g.Text("▶"))),
	)
}

// statusline is the powerline at the foot of the shell. It only says what is
// true: nothing is ever sent (0 B), and the mode, the layout and the position
// follow what the scripts do. The last segment reads LOCAL until a WebMCP
// host has really taken the page's tools; only then does a script make it
// read MCP:OK.
func (gen *generator) statusline(position, label string) g.Node {
	return h.Div(h.ID("statusline"), h.Class("statusline"), h.Role("group"), h.Aria("label", "Status"),
		h.Span(h.ID("sl-mode"), h.Class("sg sg-mode sg-l"), g.Text("NORMAL")),
		h.Span(h.Class("sg sg-l sg-pos"), g.Text(position)),
		h.Span(h.Class("sg sg-l sg-net"), g.Text("0 B NET")),
		h.Span(h.Class("sg sg-l sg-count"), g.Text(gen.toolCount()+" TOOLS")),
		h.Span(h.Class("sl-mid"), g.Text(label)),
		h.Span(h.ID("sl-layout"), h.Class("sg sg-r sg-layout"), g.Text("SPLIT")),
		h.Span(h.ID("sl-runtime"), h.Class("sg sg-r sg-mcp"), g.Text("LOCAL")),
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
