package main

import (
	g "maragu.dev/gomponents"
	c "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"
)

type pageProps struct {
	Title       string
	Description string
	ActiveNav   string
	ToolSlug    string
	Body        g.Node
}

func renderPage(p pageProps) g.Node {
	return c.HTML5(c.HTML5Props{
		Title:       p.Title,
		Description: p.Description,
		Language:    "en",
		Head: []g.Node{
			h.Meta(h.Name("theme-color"), h.Content("#613E9C")),
			h.Link(h.Rel("manifest"), h.Href("/manifest.json")),
			h.Link(h.Rel("icon"), h.Href("/favicon.svg"), h.Type("image/svg+xml")),
			h.Link(h.Rel("stylesheet"), h.Href("/assets/styles.css")),
			h.Script(h.Src("/assets/app.js"), h.Defer()),
		},
		Body: []g.Node{
			g.Attr("data-tool", p.ToolSlug),
			h.A(h.Class("skip-link"), h.Href("#main-content"), g.Text("Skip to main content")),
			renderHeader(p.ActiveNav),
			h.Main(h.ID("main-content"), h.Class("site-main"), p.Body),
			renderFooter(),
		},
	})
}

func renderHeader(active string) g.Node {
	navLink := func(href, label, id string) g.Node {
		attrs := []g.Node{h.Class("nav-link"), h.Href(href)}
		if active == id {
			attrs = append(attrs, g.Attr("aria-current", "page"))
		}
		attrs = append(attrs, g.Text(label))
		return h.A(attrs...)
	}

	return h.Header(h.Class("site-header"),
		h.Div(h.Class("header-inner"),
			h.A(h.Class("brand"), h.Href("/"),
				h.Img(h.Class("brand-mark"), h.Src("/favicon.svg"), h.Alt(""), h.Width("28"), h.Height("28")),
				h.Span(g.Text("LibreUtils")),
			),
			h.Nav(h.Class("site-nav"), g.Attr("aria-label", "Main navigation"),
				navLink("/", "Tools", "home"),
				navLink("/about/", "About", "about"),
				navLink("/legal/", "Legal", "legal"),
				h.Button(
					h.Type("button"),
					h.ID("theme-toggle"),
					h.Class("theme-toggle"),
					g.Attr("aria-pressed", "false"),
					g.Text("Dark mode"),
				),
			),
		),
	)
}

func renderFooter() g.Node {
	return h.Footer(h.Class("site-footer"),
		h.Div(h.Class("footer-inner"),
			h.Span(g.Text("LibreUtils — 100% client-side, zero tracking, AGPL-3.0 open source.")),
			h.Div(h.Class("footer-links"),
				h.A(h.Href("/"), g.Text("All Tools")),
				h.A(h.Href("/about/"), g.Text("About")),
				h.A(h.Href("/legal/"), g.Text("Legal")),
				h.A(h.Href("https://github.com/FumingPower3925/libreutils"), h.Target("_blank"), h.Rel("noopener noreferrer"), g.Text("GitHub")),
			),
		),
	)
}

func renderToolShell(tool ToolMeta, workspace g.Node) g.Node {
	return h.Div(h.Class("container-narrow tool-workspace"),
		h.Header(h.Class("tool-header"),
			h.Nav(h.Class("breadcrumb"), g.Attr("aria-label", "Breadcrumb"),
				h.A(h.Href("/"), g.Text("Home")),
				g.Text(" / "),
				h.Span(g.Text(tool.Name)),
			),
			h.H1(g.Text(tool.Name)),
			h.P(g.Text(tool.Description)),
			h.Div(h.Class("row"), g.Attr("style", "margin-top:0.75rem;"),
				h.Span(h.Class("badge"), g.Text(tool.Category)),
				h.Span(h.Class("badge badge-engine"), g.Text(tool.EngineLabel)),
			),
		),
		workspace,
	)
}
