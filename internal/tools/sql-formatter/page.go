package sqlformatter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/sqlfmt"
)

func options(list []sqlfmt.Option) g.Node {
	return g.Map(list, func(o sqlfmt.Option) g.Node {
		return h.Option(h.Value(o.ID), g.Text(o.Label))
	})
}

func page() g.Node {
	return ui.Panel(
		h.Div(h.Class("toolbar"),
			ui.Row(
				ui.Field("sf-dialect", "Dialect",
					h.Select(h.ID("sf-dialect"), options(sqlfmt.Dialects())),
				),
				ui.Field("sf-mode", "Mode",
					h.Select(h.ID("sf-mode"), options(sqlfmt.Modes())),
				),
				ui.Field("sf-case", "Keywords",
					h.Select(h.ID("sf-case"), options(sqlfmt.KeywordCases())),
				),
				ui.Field("sf-indent", "Indent",
					h.Select(h.ID("sf-indent"), options(sqlfmt.Indents())),
				),
			),
			ui.Row(
				ui.Field("sf-sample-select", "Sample query",
					h.Select(h.ID("sf-sample-select"), g.Map(sqlfmt.Samples(), func(s sqlfmt.Sample) g.Node {
						return h.Option(h.Value(s.ID), g.Text(s.Label))
					})),
				),
				ui.Button("sf-load-sample", "Load sample", "secondary"),
				ui.Button("sf-clear", "Clear", "secondary"),
			),
		),
		ui.Status("sf-status"),
		h.Div(h.Class("grid-2 panes"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("sf-input"), g.Text("SQL input")),
					h.Span(h.ID("sf-input-size"), h.Class("pane-size"), g.Text("0 B")),
				),
				h.Textarea(h.ID("sf-input"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("Paste a SQL query here, or choose Load sample")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("sf-output"), g.Text("Output")),
					h.Span(h.Class("pane-tools"),
						h.Span(h.ID("sf-output-size"), h.Class("pane-size"), g.Text("0 B")),
						ui.CopyButton("sf-output", "Copy output"),
					),
				),
				h.Textarea(h.ID("sf-output"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false"),
					h.Placeholder("Formatted or minified SQL appears here")),
			),
		),
	)
}
