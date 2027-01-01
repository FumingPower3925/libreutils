package mdtabletool

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/mdtable"
)

func page() g.Node {
	return ui.Tabs("Markdown Table mode",
		ui.Tab{ID: "mt-tab-editor", Label: "Table Editor", Panel: editorPanel()},
		ui.Tab{ID: "mt-tab-import", Label: "Import CSV / TSV / Markdown", Panel: importPanel()},
	)
}

func editorPanel() g.Node {
	presetButtons := make([]g.Node, 0, len(mdtable.Presets()))
	for _, p := range mdtable.Presets() {
		presetButtons = append(presetButtons, h.Button(
			h.Type("button"),
			h.Class("btn btn-quiet mt-preset"),
			h.Data("mt-preset", p.ID),
			g.Text(p.Label),
		))
	}

	return g.Group([]g.Node{
		ui.Panel(
			h.Div(h.Class("mt-toolbar"),
				h.Div(h.Class("mt-toolbar-group"),
					ui.Label("Editor"),
					ui.Row(
						ui.Button("mt-add-row", "+ Row", "secondary"),
						ui.Button("mt-del-row", "- Row", "secondary"),
						ui.Button("mt-add-col", "+ Column", "secondary"),
						ui.Button("mt-del-col", "- Column", "secondary"),
						ui.Button("mt-clear", "Clear cells", "secondary"),
					),
				),
				h.Div(h.Class("mt-toolbar-group"),
					ui.Label("Quick presets"),
					h.Div(h.Class("mt-presets"), h.Role("group"), h.Aria("label", "Table presets"), g.Group(presetButtons)),
				),
			),
			h.Div(h.Class("table-wrap mt-grid-wrap"),
				h.Table(h.ID("mt-grid"), h.Class("data-table mt-grid"),
					h.Caption(h.Class("sr-only"), g.Text("Interactive Markdown table editor")),
					h.THead(h.ID("mt-grid-head")),
					h.TBody(h.ID("mt-grid-body")),
				),
			),
			ui.Status("mt-status"),
		),
		ui.Panel(
			h.Div(h.Class("mt-output-head"),
				h.Div(
					ui.Label("Export output"),
					h.P(h.ID("mt-output-meta"), h.Class("mt-meta mono"), g.Text("–")),
				),
				h.Div(h.Class("mt-export-controls"),
					h.Label(h.For("mt-export-format"), h.Class("sr-only"), g.Text("Export format")),
					h.Select(h.ID("mt-export-format"), h.Class("mt-compact-select"),
						g.Map(mdtable.ExportFormats(), func(opt mdtable.Option) g.Node {
							return h.Option(h.Value(opt.ID), g.Text(opt.Label))
						}),
					),
					ui.CopyButton("mt-output", "Copy output"),
					ui.Button("mt-download", "Download", "secondary"),
				),
			),
			h.Pre(h.ID("mt-output"), h.Class("mt-output mono"), h.TabIndex("0"), h.Aria("label", "Exported table output")),
		),
	})
}

func importPanel() g.Node {
	return ui.Panel(
		ui.Label("Import existing table"),
		ui.Field("mt-import-format", "Input format",
			h.Select(h.ID("mt-import-format"), g.Map(mdtable.ImportFormats(), func(opt mdtable.Option) g.Node {
				return h.Option(h.Value(opt.ID), g.Text(opt.Label))
			})),
		),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("mt-import-input"), g.Text("Paste CSV, TSV, or Markdown table")),
				h.Span(h.Class("pane-tools"),
					ui.Button("mt-import-sample-md", "Sample Markdown", "secondary"),
					ui.Button("mt-import-sample-csv", "Sample CSV", "secondary"),
					ui.Button("mt-import-clear", "Clear", "secondary"),
				),
			),
			h.Textarea(h.ID("mt-import-input"), h.Class("mono mt-import-textarea"), h.Rows("8"), h.SpellCheck("false"),
				h.Placeholder("| Column A | Column B |\n| :--- | ---: |\n| Value 1 | 42 |"),
			),
		),
		ui.Row(
			ui.Button("mt-import-run", "Import into editor", "primary"),
		),
		ui.Status("mt-import-status"),
		ui.Hint(g.Text("Auto-detect inspects header separators for Markdown tables, tab counts for TSV, and RFC 4180 quoting for CSV.")),
	)
}
