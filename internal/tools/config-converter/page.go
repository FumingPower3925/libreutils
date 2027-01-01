package configconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/configfmt"
)

func page() g.Node {
	from := []g.Node{h.Option(h.Value(configfmt.FormatAuto), h.Selected(), g.Text("Auto-detect"))}
	var to []g.Node
	for _, f := range configfmt.Formats() {
		from = append(from, h.Option(h.Value(f.ID), g.Text(f.Label)))
		opts := []g.Node{h.Value(f.ID), g.Text(f.Label)}
		if f.ID == configfmt.FormatYAML {
			opts = append(opts, h.Selected())
		}
		to = append(to, h.Option(opts...))
	}
	presets := make([]g.Node, 0, len(configfmt.Presets()))
	for _, p := range configfmt.Presets() {
		presets = append(presets, ui.Button("cc-preset-"+p.ID, p.Label, "secondary", h.Data("preset", p.ID)))
	}

	return ui.Bench(
		ui.Panel(
			h.Div(h.Class("toolbar"),
				ui.Field("cc-from", "From", h.Select(h.ID("cc-from"), g.Group(from))),
				ui.Field("cc-to", "To", h.Select(h.ID("cc-to"), g.Group(to))),
			),
			ui.Checkbox("cc-pretty", "Pretty: indent JSON, block style for YAML and TOML", true),
			h.Div(h.Class("field"),
				h.Span(h.Class("cc-label"), g.Text("Load sample")),
				ui.Row(g.Group(presets)),
			),
			ui.Row(
				ui.Button("cc-upload", "Upload file", "secondary"),
				ui.Button("cc-swap", "Use output as input", "secondary", h.Disabled()),
				ui.Button("cc-clear", "Clear", "quiet"),
				h.Input(h.Type("file"), h.ID("cc-file"), h.Accept(".json,.jsonc,.jsonl,.ndjson,.yaml,.yml,.toml,.toon,.txt,application/json,text/plain"), ui.Hidden(), h.TabIndex("-1"),
					h.Aria("label", "Choose a configuration file")),
			),
			h.Div(h.Class("grid-2 panes"),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("cc-input"), g.Text("Input")),
						h.Span(h.ID("cc-input-size"), h.Class("pane-size"), g.Text("0 lines · 0 B")),
					),
					h.Textarea(h.ID("cc-input"), h.Class("mono cc-textarea"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("Paste JSON, YAML, TOML or TOON here, or load a sample")),
				),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("cc-output"), g.Text("Output")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("cc-output-size"), h.Class("pane-size")),
							ui.CopyButton("cc-output", "Copy output"),
							ui.Button("cc-download", "Download", "secondary", h.Disabled()),
						),
					),
					h.Textarea(h.ID("cc-output"), h.Class("mono cc-textarea"), h.ReadOnly(), h.SpellCheck("false"),
						h.Placeholder("The result appears here")),
				),
			),
			ui.Status("cc-status"),
			h.P(h.ID("cc-summary"), h.Class("cc-summary"), h.Role("status"), ui.Hidden()),
		),
		g.Group{
			ui.Panel(
				ui.Label("What it reads and writes"),
				ui.Spec(
					[2]string{"JSON, JSONC", "Comments and trailing commas are read; JSON is written without them"},
					[2]string{"JSON Lines", "One value a line; an array is written as one line for each item"},
					[2]string{"YAML", "Maps, lists, flow style, quoted and block scalars, comments, one document"},
					[2]string{"TOML", "Tables, arrays of tables, inline tables, dotted keys and dates"},
					[2]string{"TOON", "Indented objects, inline arrays and tabular arrays such as items[2]{id,name}:"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("What is kept and what is not")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The conversion runs in a script in your browser. Nothing is uploaded, and a file you choose is read but never sent.")),
					h.Li(g.Text("Keys, their order and the digits of numbers are kept. Comments, anchors, aliases, tags and the style of the original are not: YAML anchors, aliases and tags are refused, and the error says where they are.")),
					h.Li(g.Text("TOML has no null and needs an object at the top. Converting an array or a null to TOML is an error that says so, with the line and column of the document it came from.")),
					h.Li(g.Text("TOML dates and times are written as text in the other formats, and YAML dates stay text. Infinity and NaN cannot be written in JSON and are refused.")),
					h.Li(g.Text("Auto-detect tries JSON, JSONC, JSON Lines, TOML, TOON and YAML in that order, and uses the first that reads the whole text. If none does, it reports the errors of the one the text looks most like.")),
					h.Li(g.Text("TOML output puts the plain values of a table before its sub-tables, because TOML needs them in that order.")),
				),
			),
		},
	)
}
