package svgoptimizer

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Dropzone("svg-dropzone", "svg-file", "Drop an SVG file or click to choose", "Processed locally. Raw SVG is never injected into the page DOM.",
				h.Accept(".svg,image/svg+xml")),
			ui.Field("svg-input", "SVG source",
				h.Textarea(h.ID("svg-input"), h.Class("mono"), h.Rows("9"), h.SpellCheck("false"),
					h.Placeholder(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">...</svg>`)),
			),
			ui.Row(
				ui.Button("svg-sample", "Load sample SVG", "secondary"),
				ui.Button("svg-clear", "Clear", "quiet"),
			),
			ui.Status("svg-status"),

			h.Div(h.ID("svg-stats"), h.Class("svg-stats mono"), ui.Hidden(),
				h.Span(h.ID("svg-before"), g.Text("Before: 0 B")),
				h.Span(h.ID("svg-after"), g.Text("After: 0 B")),
				h.Span(h.ID("svg-saved"), h.Class("svg-saved-badge"), g.Text("Saved: 0%")),
			),

			h.Div(h.Class("grid-2 svg-workspace"),
				h.Div(h.Class("svg-preview-col"),
					ui.Label("Safe preview"),
					h.Div(h.ID("svg-preview-frame"), h.Class("svg-preview-frame"),
						h.Img(h.ID("svg-preview-img"), h.Class("svg-preview-img"), h.Alt("Optimized SVG preview"), ui.Hidden()),
						h.P(h.ID("svg-preview-empty"), h.Class("hint"), g.Text("Paste or drop an SVG to preview it safely.")),
					),
				),
				h.Div(h.Class("svg-recolor-col"),
					ui.Label("Recolor extracted colors"),
					ui.Checkbox("svg-current-color", "Replace all fill/stroke colors with currentColor", false),
					h.Div(h.ID("svg-colors-list"), h.Class("svg-colors-list")),
					h.P(h.ID("svg-colors-empty"), h.Class("hint"), g.Text("Detected fill and stroke colors will appear here.")),
					ui.Row(
						ui.Button("svg-recolor-reset", "Reset colors", "quiet", h.Disabled()),
					),
				),
			),

			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("svg-output"), g.Text("Optimized SVG")),
					ui.Row(
						ui.CopyButton("svg-output", "Copy SVG"),
						ui.Button("svg-download", "Download .svg", "primary", h.Disabled()),
					),
				),
				h.Textarea(h.ID("svg-output"), h.Class("mono"), h.ReadOnly(), h.Rows("9"), h.SpellCheck("false"),
					h.Placeholder("Optimized SVG output appears here.")),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Optimization options"),
				ui.Checkbox("svg-opt-xml", "Remove XML declaration", true),
				ui.Checkbox("svg-opt-comments", "Remove XML comments", true),
				ui.Checkbox("svg-opt-meta", "Strip editor metadata (Inkscape, Figma, Sketch)", true),
				ui.Checkbox("svg-opt-empty", "Remove empty <defs> and <g> containers", true),
				ui.Checkbox("svg-opt-ws", "Collapse inter-tag whitespace", true),
				ui.Checkbox("svg-opt-dims", "Remove width/height (keep viewBox)", false),
				ui.Field("svg-opt-prec", "Decimal precision",
					h.Select(h.ID("svg-opt-prec"),
						h.Option(h.Value("-1"), g.Text("Keep original precision")),
						h.Option(h.Value("0"), g.Text("0 decimals")),
						h.Option(h.Value("1"), g.Text("1 decimal")),
						h.Option(h.Value("2"), h.Selected(), g.Text("2 decimals (recommended)")),
						h.Option(h.Value("3"), g.Text("3 decimals")),
						h.Option(h.Value("4"), g.Text("4 decimals")),
					),
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("Safety and optimization details")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Previews load via isolated image blob URLs so embedded scripts or event handlers in untrusted SVGs never execute in the page.")),
					h.Li(g.Text("Editor namespaces such as Inkscape, Sodipodi, Sketch, Figma, and RDF metadata are removed without altering visible vector geometry.")),
					h.Li(g.Text("Width and height attributes are only removed when a non-empty viewBox is present on the root <svg> element.")),
				),
			),
		},
	)
}
