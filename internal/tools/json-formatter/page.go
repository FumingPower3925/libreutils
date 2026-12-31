package jsonformatter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsonfmt"
)

// stat is one figure of the statistics bar; the script fills it in.
func stat(id, label string) g.Node {
	return h.Li(h.Span(h.Class("jf-stat-label"), g.Text(label)), h.Strong(h.ID("jf-stat-"+id), g.Text("–")))
}

func page() g.Node {
	return ui.Panel(
		h.Div(h.Class("toolbar"),
			ui.Field("jf-indent", "Layout",
				h.Select(h.ID("jf-indent"), g.Map(jsonfmt.Indents(), func(layout jsonfmt.Indent) g.Node {
					return h.Option(h.Value(layout.ID), g.Text(layout.Label))
				})),
			),
			ui.Row(
				ui.Checkbox("jf-sort", "Sort keys A–Z", false),
				ui.Button("jf-sample", "Load sample", "secondary"),
				ui.Button("jf-upload", "Upload .json", "secondary"),
				ui.Button("jf-clear", "Clear", "secondary"),
				h.Input(h.Type("file"), h.ID("jf-file"), h.Accept(".json,.txt,application/json,text/plain"), ui.Hidden(), h.TabIndex("-1"),
					h.Aria("label", "Choose a JSON file")),
			),
		),
		h.Div(h.Class("grid-2 panes jf-panes"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("jf-input"), g.Text("Input")),
					h.Span(h.ID("jf-input-size"), h.Class("pane-size"), g.Text("0 lines · 0 B")),
				),
				h.Textarea(h.ID("jf-input"), h.Class("mono jf-textarea"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("Paste JSON here, or load the sample")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Span(h.Class("field-title"), g.Text("Output")),
					h.Span(h.Class("pane-tools"),
						h.Span(h.ID("jf-output-size"), h.Class("pane-size")),
						ui.CopyButton("jf-output", "Copy output"),
						ui.Button("jf-download", "Download .json", "secondary", h.Disabled()),
					),
				),
				h.Ul(h.ID("jf-stats"), h.Class("jf-stats"), h.Aria("label", "Document statistics"),
					h.Li(h.Span(h.ID("jf-validity"), h.Class("jf-pill"), h.Data("state", "empty"), g.Text("Empty"))),
					stat("type", "Type"), stat("keys", "Keys"), stat("depth", "Depth"), stat("size", "Size"),
				),
				ui.Status("jf-status"),
				h.Pre(h.ID("jf-snippet"), h.Class("jf-snippet"), ui.Hidden()),
				ui.Tabs("Output view",
					ui.Tab{ID: "jf-tab-formatted", Label: "Formatted", Panel: h.Textarea(h.ID("jf-output"), h.Class("mono jf-textarea"), h.ReadOnly(),
						h.SpellCheck("false"), h.Aria("label", "Formatted JSON"), h.Placeholder("The result appears here"))},
					ui.Tab{ID: "jf-tab-tree", Label: "Tree", Panel: g.Group{
						ui.Row(
							ui.Button("jf-expand", "Expand all", "secondary", h.Disabled()),
							ui.Button("jf-collapse", "Collapse all", "secondary", h.Disabled()),
						),
						h.Div(h.ID("jf-tree"), h.Class("jf-tree"), h.Role("region"), h.Aria("label", "JSON tree"), h.TabIndex("0")),
					}},
					ui.Tab{ID: "jf-tab-query", Label: "Query", Panel: g.Group{
						ui.Field("jf-query", "JSONPath",
							h.Input(h.Type("text"), h.ID("jf-query"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
								h.Placeholder("$.shop.items[?(@.price < 10)]")),
						),
						ui.Hint(g.Text("Try "), h.Code(g.Text("$..name")), g.Text(", "), h.Code(g.Text("$.shop.items[0:2]")), g.Text(" or "),
							h.Code(g.Text("$.shop.items[?(@.inStock == true)]")), g.Text(".")),
						h.Div(h.Class("field"),
							h.Div(h.Class("field-head"),
								h.Label(h.For("jf-query-output"), g.Text("Matches")),
								h.Span(h.Class("pane-tools"),
									h.Span(h.ID("jf-query-count"), h.Class("pane-size"), g.Text("–")),
									ui.CopyButton("jf-query-output", "Copy result"),
								),
							),
							h.Textarea(h.ID("jf-query-output"), h.Class("mono jf-textarea"), h.ReadOnly(), h.SpellCheck("false"),
								h.Placeholder("The matching values appear here")),
						),
						ui.Status("jf-query-status"),
					}},
				),
			),
		),
	)
}
