package codeformatter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/codefmt"
)

func page() g.Node {
	langs := codefmt.Languages()
	return ui.Panel(
		h.Div(h.Class("toolbar"),
			ui.Row(
				h.Div(h.Class("field"),
					h.Span(h.Class("field-title"), g.Text("Language")),
					h.Div(h.Class("row"), h.Role("group"), h.Aria("label", "Language"),
						g.Map(langs, func(lang codefmt.Option) g.Node {
							pressed := "false"
							variant := "secondary"
							if lang.ID == "html" {
								pressed = "true"
								variant = "primary"
							}
							return ui.Button("cf-lang-"+lang.ID, lang.Label, variant,
								h.Data("lang", lang.ID),
								h.Aria("pressed", pressed),
							)
						}),
					),
				),
				ui.Field("cf-mode", "Mode",
					h.Select(h.ID("cf-mode"), g.Map(codefmt.Modes(), func(m codefmt.Option) g.Node {
						return h.Option(h.Value(m.ID), g.Text(m.Label))
					})),
				),
				ui.Field("cf-indent", "Indent",
					h.Select(h.ID("cf-indent"), g.Map(codefmt.Indents(), func(ind codefmt.Option) g.Node {
						return h.Option(h.Value(ind.ID), g.Text(ind.Label))
					})),
				),
			),
			ui.Row(
				ui.Button("cf-sample", "Load sample", "secondary"),
				ui.Button("cf-clear", "Clear", "secondary"),
			),
		),
		h.Ul(h.ID("cf-summary"), h.Class("cf-summary"), h.Aria("label", "Size summary"),
			h.Li(h.Span(h.Class("cf-stat-label"), g.Text("Before")), h.Strong(h.ID("cf-before"), g.Text("0 B"))),
			h.Li(h.Span(h.Class("cf-stat-label"), g.Text("After")), h.Strong(h.ID("cf-after"), g.Text("0 B"))),
			h.Li(h.Span(h.Class("cf-stat-label"), g.Text("Delta")), h.Strong(h.ID("cf-saved"), g.Text("0%"))),
		),
		ui.Status("cf-status"),
		h.Div(h.Class("grid-2 panes"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("cf-input"), g.Text("Source code")),
					h.Span(h.ID("cf-input-size"), h.Class("pane-size"), g.Text("0 B")),
				),
				h.Textarea(h.ID("cf-input"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("Paste HTML, CSS or JavaScript here, or choose Load sample")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("cf-output"), g.Text("Output")),
					h.Span(h.Class("pane-tools"),
						h.Span(h.ID("cf-output-size"), h.Class("pane-size"), g.Text("0 B")),
						ui.CopyButton("cf-output", "Copy output"),
					),
				),
				h.Textarea(h.ID("cf-output"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false"),
					h.Placeholder("Beautified or minified code appears here")),
			),
		),
	)
}
