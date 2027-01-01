package ogpreview

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func editorPanel() g.Node {
	return g.Group{
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("og-title"), g.Text("Title (og:title)")),
				h.Span(h.ID("og-title-budget"), h.Class("og-budget mono"), h.Data("state", "ok"), g.Text("0 / 60")),
			),
			h.Input(h.Type("text"), h.ID("og-title"), h.AutoComplete("off"),
				h.Placeholder("Concise page title (recommended 60 characters or fewer)")),
		),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("og-desc"), g.Text("Description (og:description)")),
				h.Span(h.ID("og-desc-budget"), h.Class("og-budget mono"), h.Data("state", "ok"), g.Text("0 / 160")),
			),
			h.Textarea(h.ID("og-desc"), h.Rows("3"),
				h.Placeholder("Summary shown beneath the title in link previews (recommended 160 characters or fewer)")),
		),
		h.Div(h.Class("grid-2 og-grid"),
			ui.Field("og-url", "Canonical URL (og:url)",
				h.Input(h.Type("text"), h.ID("og-url"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
					h.Placeholder("https://example.com/article")),
			),
			ui.Field("og-site", "Site name (og:site_name)",
				h.Input(h.Type("text"), h.ID("og-site"), h.AutoComplete("off"),
					h.Placeholder("Example Docs")),
			),
		),
		h.Div(h.Class("grid-2 og-grid"),
			ui.Field("og-image", "Image URL (og:image — metadata only, never fetched)",
				h.Input(h.Type("text"), h.ID("og-image"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
					h.Placeholder("https://example.com/og-cover.png")),
			),
			ui.Field("og-image-alt", "Image alt text (og:image:alt)",
				h.Input(h.Type("text"), h.ID("og-image-alt"), h.AutoComplete("off"),
					h.Placeholder("Diagram of the architecture")),
			),
		),
		h.Div(h.Class("og-grid-3"),
			ui.Field("og-type", "Type (og:type)",
				h.Select(h.ID("og-type"),
					h.Option(h.Value("website"), h.Selected(), g.Text("website")),
					h.Option(h.Value("article"), g.Text("article")),
					h.Option(h.Value("product"), g.Text("product")),
					h.Option(h.Value("profile"), g.Text("profile")),
				),
			),
			ui.Field("og-tw-card", "Twitter card (twitter:card)",
				h.Select(h.ID("og-tw-card"),
					h.Option(h.Value("summary_large_image"), h.Selected(), g.Text("summary_large_image")),
					h.Option(h.Value("summary"), g.Text("summary")),
				),
			),
			ui.Field("og-tw-site", "Twitter handle (twitter:site)",
				h.Input(h.Type("text"), h.ID("og-tw-site"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
					h.Placeholder("@example")),
			),
		),
		ui.Row(
			ui.Button("og-load-sample", "Load sample", "secondary"),
			ui.Button("og-clear", "Clear fields", "quiet"),
		),
		ui.Dropzone("og-img-dropzone", "og-img-file", "Optional: drop a local cover image for card previews",
			"Previews use your local file only. Remote og:image URLs are never fetched.",
			h.Accept("image/png,image/jpeg,image/webp,image/gif")),
		ui.Row(
			ui.Button("og-img-clear", "Remove local preview image", "quiet", h.Disabled()),
		),
	}
}

func importPanel() g.Node {
	return g.Group{
		ui.Field("og-html-input", "Paste HTML <head> or <meta> tags",
			h.Textarea(h.ID("og-html-input"), h.Class("mono"), h.Rows("9"), h.SpellCheck("false"),
				h.Placeholder(`<meta property="og:title" content="My Page">`+"\n"+`<meta property="og:description" content="...">`)),
		),
		ui.Row(
			ui.Button("og-parse-btn", "Parse HTML tags", "primary"),
			ui.Button("og-import-sample", "Insert sample HTML", "secondary"),
		),
		ui.Status("og-parse-status"),
	}
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("Metadata source",
				ui.Tab{ID: "og-tab-edit", Label: "Edit tags", Panel: editorPanel()},
				ui.Tab{ID: "og-tab-import", Label: "Paste HTML <head>", Panel: importPanel()},
			),
			ui.Status("og-status"),

			ui.Label("Validation and warnings"),
			h.Ul(h.ID("og-warnings"), h.Class("og-warnings")),
			h.P(h.ID("og-warnings-ok"), h.Class("og-ok-note"), ui.Hidden(), g.Text("All core Open Graph and Twitter Card checks passed.")),

			ui.Label("Social card previews"),
			h.Div(h.Class("og-cards-grid"),
				// 1. Generic Open Graph card
				h.Article(h.Class("og-card og-card-generic"),
					h.Span(h.Class("og-platform-label"), g.Text("Open Graph")),
					h.Div(h.Class("og-card-media"),
						h.Canvas(h.ID("og-canvas-generic"), h.Class("og-card-canvas"), g.Attr("width", "600"), g.Attr("height", "315"), h.Aria("hidden", "true")),
						h.Img(h.ID("og-img-generic"), h.Class("og-card-img"), h.Alt("Open Graph preview image"), ui.Hidden()),
					),
					h.Div(h.Class("og-card-body"),
						h.P(h.ID("og-gen-host"), h.Class("og-card-host mono")),
						h.H3(h.ID("og-gen-title"), h.Class("og-card-title")),
						h.P(h.ID("og-gen-desc"), h.Class("og-card-desc")),
					),
				),

				// 2. X / Twitter card
				h.Article(h.ID("og-card-twitter"), h.Class("og-card og-card-twitter"), h.Data("card", "summary_large_image"),
					h.Span(h.Class("og-platform-label"), g.Text("X / Twitter")),
					h.Div(h.Class("og-tw-shell"),
						h.Div(h.Class("og-card-media og-tw-media"),
							h.Canvas(h.ID("og-canvas-twitter"), h.Class("og-card-canvas"), g.Attr("width", "600"), g.Attr("height", "315"), h.Aria("hidden", "true")),
							h.Img(h.ID("og-img-twitter"), h.Class("og-card-img"), h.Alt("Twitter card preview image"), ui.Hidden()),
						),
						h.Div(h.Class("og-card-body"),
							h.P(h.ID("og-tw-host"), h.Class("og-card-host mono")),
							h.H3(h.ID("og-tw-title"), h.Class("og-card-title")),
							h.P(h.ID("og-tw-desc"), h.Class("og-card-desc")),
						),
					),
				),

				// 3. LinkedIn card
				h.Article(h.Class("og-card og-card-linkedin"),
					h.Span(h.Class("og-platform-label"), g.Text("LinkedIn")),
					h.Div(h.Class("og-card-media"),
						h.Canvas(h.ID("og-canvas-linkedin"), h.Class("og-card-canvas"), g.Attr("width", "600"), g.Attr("height", "315"), h.Aria("hidden", "true")),
						h.Img(h.ID("og-img-linkedin"), h.Class("og-card-img"), h.Alt("LinkedIn preview image"), ui.Hidden()),
					),
					h.Div(h.Class("og-card-body og-li-body"),
						h.H3(h.ID("og-li-title"), h.Class("og-card-title")),
						h.P(h.ID("og-li-host"), h.Class("og-card-host mono")),
					),
				),

				// 4. Slack unfurl
				h.Article(h.Class("og-card og-card-slack"),
					h.Span(h.Class("og-platform-label"), g.Text("Slack Unfurl")),
					h.Div(h.Class("og-slack-bar"),
						h.P(h.ID("og-sl-site"), h.Class("og-slack-site")),
						h.H3(h.ID("og-sl-title"), h.Class("og-slack-title")),
						h.P(h.ID("og-sl-desc"), h.Class("og-card-desc")),
						h.Div(h.Class("og-slack-media"),
							h.Canvas(h.ID("og-canvas-slack"), h.Class("og-card-canvas"), g.Attr("width", "480"), g.Attr("height", "252"), h.Aria("hidden", "true")),
							h.Img(h.ID("og-img-slack"), h.Class("og-card-img"), h.Alt("Slack unfurl preview image"), ui.Hidden()),
						),
					),
				),
			),

			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("og-generated"), g.Text("Generated HTML <meta> tags")),
					ui.CopyButton("og-generated", "Copy HTML"),
				),
				h.Textarea(h.ID("og-generated"), h.Class("mono"), h.ReadOnly(), h.Rows("11"), h.SpellCheck("false")),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Recommended specs"),
				ui.Spec(
					[2]string{"Title", "Up to 60 characters"},
					[2]string{"Description", "Up to 160 characters"},
					[2]string{"Image size", "1200 x 630 px (1.91:1 ratio)"},
					[2]string{"URLs", "Absolute https:// canonical links"},
					[2]string{"Network", "Zero remote fetches; 100% offline safe"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("Why remote og:image URLs are not fetched")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("LibreUtils enforces a strict Content Security Policy that forbids third-party image and network requests.")),
					h.Li(g.Text("Your og:image URL is validated and included in the generated HTML, while you can optionally drop a local file to preview how the cover crops.")),
				),
			),
		},
	)
}
