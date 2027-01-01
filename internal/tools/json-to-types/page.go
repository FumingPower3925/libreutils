package jsontotypes

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// sample is one of the buttons that fill the input.
type sample struct{ key, label string }

var samples = []sample{
	{"api", "API response"},
	{"events", "Events (merged fields)"},
	{"order", "Order with nested objects"},
	{"config", "Configuration"},
}

// output is one of the tabs: the generated text and the button that copies it.
func output(id, label string) g.Node {
	return g.Group{
		h.Div(h.Class("field-head"),
			h.Label(h.For(id), g.Text(label)),
			h.Span(h.Class("pane-tools"),
				h.Span(h.ID(id+"-size"), h.Class("pane-size")),
				ui.CopyButton(id, "Copy "+label),
			),
		),
		h.Textarea(h.ID(id), h.Class("mono jt-textarea"), h.ReadOnly(), h.SpellCheck("false"), h.Placeholder("The result appears here")),
	}
}

func page() g.Node {
	buttons := make([]g.Node, len(samples))
	for i, s := range samples {
		buttons[i] = ui.Button("jt-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}

	return ui.Bench(
		ui.Panel(
			h.Div(h.Class("toolbar"),
				ui.Field("jt-root", "Root type name",
					h.Input(h.Type("text"), h.ID("jt-root"), h.Class("mono"), h.Value("Root"), h.AutoComplete("off"), h.SpellCheck("false"), h.Placeholder("Root")),
				),
				ui.Field("jt-nested", "Nested objects",
					h.Select(h.ID("jt-nested"),
						h.Option(h.Value("separate"), h.Selected(), g.Text("Separate named types")),
						h.Option(h.Value("inline"), g.Text("Inline, where used")),
					),
				),
			),
			ui.Row(
				ui.Checkbox("jt-omitempty", "Go: omitempty on optional and nullable fields", true),
				ui.Checkbox("jt-alias", "TypeScript: type aliases instead of interfaces", false),
			),
			h.Div(h.Class("field"),
				h.Span(h.Class("jt-label"), g.Text("Load sample")),
				ui.Row(g.Group(buttons)),
			),
			ui.Row(ui.Button("jt-clear", "Clear", "quiet")),
			h.Div(h.Class("grid-2 panes"),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("jt-input"), g.Text("JSON sample")),
						h.Span(h.ID("jt-input-size"), h.Class("pane-size"), g.Text("0 lines · 0 B")),
					),
					h.Textarea(h.ID("jt-input"), h.Class("mono jt-textarea"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("Paste a JSON document here, or load a sample")),
					ui.Status("jt-status"),
				),
				h.Div(h.Class("field"),
					ui.Tabs("Generated types",
						ui.Tab{ID: "jt-tab-go", Label: "Go", Panel: output("jt-out-go", "Go")},
						ui.Tab{ID: "jt-tab-ts", Label: "TypeScript", Panel: output("jt-out-ts", "TypeScript")},
						ui.Tab{ID: "jt-tab-schema", Label: "JSON Schema", Panel: output("jt-out-schema", "JSON Schema")},
					),
				),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("What it infers"),
				ui.Spec(
					[2]string{"Arrays", "All items merged into one type"},
					[2]string{"Optional", "Keys missing from some items"},
					[2]string{"Nullable", "Values that are null in some items"},
					[2]string{"Formats", "Dates, times, UUIDs, e-mail addresses and URLs"},
					[2]string{"Draft", "JSON Schema 2020-12"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your sample is handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The sample is read and the types are written by a script in your browser. Nothing is uploaded or stored.")),
					h.Li(g.Text("A number written without a fraction or exponent is an integer; if the same place also holds a fraction, it is a float. A place that holds different types becomes any in Go and a union in TypeScript.")),
					h.Li(g.Text("A sample only shows what it holds: a field that is always there in your sample is written as required, so give it several items to see which ones are optional.")),
					h.Li(g.Text("Go names follow the conventions of the language: user_id and userId both become UserID, and a list called items holds Item values.")),
				),
			),
		},
	)
}
