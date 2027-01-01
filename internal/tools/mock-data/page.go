package mockdata

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/mockdata"
)

func page() g.Node {
	presets := make([]g.Node, 0, len(mockdata.Presets()))
	for _, p := range mockdata.Presets() {
		presets = append(presets, ui.Button("md-preset-"+p.ID, p.Label, "secondary", h.Data("preset", p.ID)))
	}

	return ui.Bench(
		ui.Panel(
			ui.Label("Schema"),
			h.Div(h.Class("field"),
				h.Span(h.Class("md-label"), g.Text("Quick presets")),
				ui.Row(g.Group(presets)),
			),
			h.Ol(h.ID("md-fields"), h.Class("md-fields"), h.Aria("label", "Fields of each record")),
			ui.Row(
				ui.Button("md-add", "Add field", "secondary"),
				ui.Button("md-clear", "Remove all fields", "quiet"),
			),

			ui.Label("Settings"),
			h.Div(h.Class("md-settings"),
				ui.Field("md-count", "Rows (1 to 500)",
					h.Input(h.Type("number"), h.ID("md-count"), h.Class("mono"), h.Value("10"), h.Min("1"), h.Max("500"), h.Step("1"), h.AutoComplete("off")),
				),
				ui.Field("md-seed", "Seed",
					h.Div(h.Class("input-group"),
						h.Input(h.Type("text"), h.ID("md-seed"), h.Class("mono"), h.Value("42"), h.AutoComplete("off"), h.SpellCheck("false")),
						ui.Button("md-reseed", "New seed", "secondary"),
					),
				),
				ui.Field("md-format", "Output",
					h.Select(h.ID("md-format"),
						h.Option(h.Value("json"), h.Selected(), g.Text("JSON")),
						h.Option(h.Value("jsonl"), g.Text("JSON Lines")),
						h.Option(h.Value("csv"), g.Text("CSV")),
					),
				),
			),
			ui.Checkbox("md-pretty", "Indent the JSON", true),
			ui.Hint(g.Text("The same schema, rows and seed always give the same data, here and in the Go reference implementation. Write the seed down to make a data set again.")),

			h.Div(h.Class("field"),
				h.Div(h.Class("field-head md-head"),
					h.Label(h.For("md-output"), g.Text("Generated data")),
					h.Span(h.Class("pane-tools"),
						h.Span(h.ID("md-output-size"), h.Class("pane-size")),
						ui.CopyButton("md-output", "Copy output"),
						ui.Button("md-download", "Download", "secondary", h.Disabled()),
					),
				),
				h.Textarea(h.ID("md-output"), h.Class("mono md-textarea"), h.ReadOnly(), h.SpellCheck("false"), h.Placeholder("The data appears here")),
			),
			ui.Status("md-status"),
		),
		g.Group{
			ui.Panel(
				ui.Label("What it makes"),
				ui.Spec(
					[2]string{"Fields", "Names, e-mail, UUID v7, dates, numbers, places, URLs, IP addresses, sentences"},
					[2]string{"Rows", "1 to 500"},
					[2]string{"Formats", "JSON, JSON Lines, CSV"},
					[2]string{"Seed", "Any text: the same seed gives the same data"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How the data is made")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Everything is made by a script in your browser from the seed you give it. Nothing is sent anywhere.")),
					h.Li(g.Text("The values are invented from fixed lists. E-mail addresses and URLs are on domains that are reserved for examples, so they never reach a real mailbox or site.")),
					h.Li(g.Text("A data set with more rows starts with the rows of a smaller one, and UUID v7 values count up like real ones do.")),
					h.Li(g.Text("Do not use generated data in place of a real random source: the seed makes it predictable on purpose.")),
				),
			),
		},
	)
}
