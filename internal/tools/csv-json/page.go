package csvjsonconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/csvjson"
)

// sample is one of the buttons that fill the input.
type sample struct{ key, label string }

var samples = []sample{
	{"people", "People (CSV)"},
	{"european", "Semicolon (EU)"},
	{"quoted", "Quotes and line breaks"},
	{"nested", "Nested JSON"},
}

func page() g.Node {
	delimiters := []g.Node{h.Option(h.Value("auto"), h.Selected(), g.Text("Auto-detect"))}
	for _, d := range csvjson.Delimiters() {
		delimiters = append(delimiters, h.Option(h.Value(d.ID), g.Text(d.Label)))
	}
	buttons := make([]g.Node, len(samples))
	for i, s := range samples {
		buttons[i] = ui.Button("cj-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}

	return ui.Bench(
		ui.Panel(
			h.Div(h.Class("toolbar"),
				ui.Field("cj-mode", "Convert",
					h.Select(h.ID("cj-mode"),
						h.Option(h.Value("csv"), h.Selected(), g.Text("CSV to JSON")),
						h.Option(h.Value("json"), g.Text("JSON to CSV")),
					),
				),
				ui.Field("cj-delimiter", "Delimiter", h.Select(h.ID("cj-delimiter"), g.Group(delimiters))),
			),
			ui.Row(
				ui.Checkbox("cj-header", "First row is the header", true),
				ui.Checkbox("cj-infer", "Detect numbers, booleans and null", true),
				ui.Checkbox("cj-pretty", "Indent the JSON", true),
			),
			h.Div(h.Class("field"),
				h.Span(h.Class("cj-label"), g.Text("Load sample")),
				ui.Row(g.Group(buttons)),
			),
			ui.Row(
				ui.Button("cj-upload", "Upload file", "secondary"),
				ui.Button("cj-swap", "Use output as input", "secondary", h.Disabled()),
				ui.Button("cj-clear", "Clear", "quiet"),
				h.Input(h.Type("file"), h.ID("cj-file"), h.Accept(".csv,.tsv,.txt,.json,text/csv,text/plain,application/json"), ui.Hidden(), h.TabIndex("-1"),
					h.Aria("label", "Choose a CSV or JSON file")),
			),
			h.Div(h.Class("grid-2 panes"),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("cj-input"), g.Text("Input")),
						h.Span(h.ID("cj-input-size"), h.Class("pane-size"), g.Text("0 lines · 0 B")),
					),
					h.Textarea(h.ID("cj-input"), h.Class("mono cj-textarea"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("Paste CSV or JSON here, or load a sample")),
				),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("cj-output"), g.Text("Output")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("cj-output-size"), h.Class("pane-size")),
							ui.CopyButton("cj-output", "Copy output"),
							ui.Button("cj-download", "Download", "secondary", h.Disabled()),
						),
					),
					h.Textarea(h.ID("cj-output"), h.Class("mono cj-textarea"), h.ReadOnly(), h.SpellCheck("false"),
						h.Placeholder("The result appears here")),
				),
			),
			ui.Status("cj-status"),
			h.P(h.ID("cj-summary"), h.Class("cj-summary"), h.Role("status"), ui.Hidden()),
			h.Div(h.ID("cj-preview"), ui.Hidden(),
				ui.Label("Table preview"),
				h.Div(h.Class("table-wrap"),
					h.Table(h.Class("data-table cj-table"),
						h.Caption(h.Class("sr-only"), g.Text("The rows of the table, as read")),
						h.THead(h.ID("cj-preview-head")),
						h.TBody(h.ID("cj-preview-body")),
					),
				),
				h.P(h.ID("cj-preview-note"), h.Class("hint")),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("What it does"),
				ui.Spec(
					[2]string{"CSV", "RFC 4180: quotes, doubled quotes, line breaks inside fields"},
					[2]string{"Delimiters", "Comma, semicolon, tab and pipe, or detected"},
					[2]string{"Types", "Numbers, booleans and null, or everything as text"},
					[2]string{"JSON to CSV", "An array of objects, nested keys joined by dots"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your data is handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The conversion runs in a script in your browser. Nothing is uploaded, and a file you choose is read but never sent.")),
					h.Li(g.Text("Numbers keep the digits you wrote, and a value such as 007 stays text because turning it into a number would change it. A number with more than 15 digits stays text too.")),
					h.Li(g.Text("Converting JSON to CSV, an object inside an object becomes a column named by its path, such as user.name, and an array becomes user.tags.0, user.tags.1.")),
					h.Li(g.Text("Rows are written with line feed endings. A field is quoted when it holds the delimiter, a quote, a line break or spaces at either end.")),
				),
			),
		},
	)
}
