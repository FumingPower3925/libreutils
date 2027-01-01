package spreadsheetconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// formats are the choices of the output format, in the order shown.
var formats = [][2]string{
	{"xlsx", "Excel workbook (.xlsx)"},
	{"ods", "OpenDocument spreadsheet (.ods)"},
	{"csv", "CSV (.csv)"},
	{"tsv", "TSV (.tsv)"},
	{"json", "JSON (.json)"},
	{"md", "Markdown table (.md)"},
}

// delimiters are the separators CSV output may use.
var delimiters = [][2]string{
	{",", "Comma ( , )"},
	{";", "Semicolon ( ; )"},
	{"|", "Pipe ( | )"},
}

func options(id, label string, choices [][2]string, attrs ...g.Node) g.Node {
	nodes := make([]g.Node, len(choices))
	for i, c := range choices {
		nodes[i] = h.Option(h.Value(c[0]), g.Text(c[1]))
	}
	return ui.Field(id, label, h.Select(h.ID(id), g.Group(attrs), g.Group(nodes)))
}

func page() g.Node {
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Label("Spreadsheet"),
				ui.Dropzone("sc-drop", "sc-file", "Drop a spreadsheet here or choose a file",
					"An .xlsx, .ods, .csv, .tsv or .json file. Or paste CSV or JSON below.",
					h.Accept(".xlsx,.ods,.csv,.tsv,.txt,.json,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,application/vnd.oasis.opendocument.spreadsheet,text/csv,application/json")),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("sc-input"), g.Text("Or paste CSV, TSV or JSON")),
						h.Span(h.Class("pane-tools"),
							ui.Button("sc-sample-workbook", "Load sample workbook", "secondary"),
							ui.Button("sc-sample-csv", "Load sample CSV", "secondary"),
							ui.Button("sc-clear", "Clear", "quiet"),
						),
					),
					h.Textarea(h.ID("sc-input"), h.Class("mono sc-input"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("name,quantity,price\nWidget,4,9.99")),
				),
				ui.Checkbox("sc-infer", "Detect numbers, dates and booleans in CSV and TSV", true),
				ui.Status("sc-status"),
			),
			ui.Panel(
				ui.Label("Preview"),
				h.P(h.ID("sc-summary"), h.Class("sc-summary"), h.Role("status"), ui.Hidden()),
				h.Div(h.ID("sc-sheet-tabs"), h.Class("tabs sc-tabs"), h.Aria("label", "Sheets of the workbook"), ui.Hidden()),
				h.Div(h.ID("sc-preview"), ui.Hidden(),
					h.Div(h.Class("table-wrap"),
						h.Table(h.Class("data-table sc-table"),
							h.Caption(h.Class("sr-only"), g.Text("The cells of the selected sheet")),
							h.THead(h.ID("sc-preview-head")),
							h.TBody(h.ID("sc-preview-body")),
						),
					),
					ui.Row(
						ui.Button("sc-prev", "Previous rows", "secondary", h.Disabled()),
						ui.Button("sc-next", "Next rows", "secondary", h.Disabled()),
						h.Span(h.ID("sc-page-info"), h.Class("pane-size"), h.Role("status")),
					),
					h.P(h.ID("sc-preview-note"), h.Class("hint")),
				),
				h.P(h.ID("sc-preview-empty"), h.Class("hint"), g.Text("Choose or paste a spreadsheet to see its sheets here.")),
			),
			ui.Panel(
				ui.Label("Convert"),
				h.Div(h.Class("toolbar"),
					options("sc-format", "Convert to", formats),
					h.Div(h.ID("sc-delimiter-field"), h.Class("sc-option"), ui.Hidden(), options("sc-delimiter", "CSV delimiter", delimiters)),
					h.Div(h.ID("sc-json-field"), h.Class("sc-option"), ui.Hidden(), options("sc-json-shape", "JSON shape", [][2]string{{"objects", "Array of objects"}, {"rows", "Array of rows"}})),
				),
				ui.Row(
					ui.Checkbox("sc-header", "First row is a header", true),
					h.Div(h.ID("sc-pretty-field"), h.Class("sc-option"), ui.Hidden(), ui.Checkbox("sc-pretty", "Indent the JSON", true)),
					h.Div(h.ID("sc-all-field"), h.Class("sc-option"), ui.Hidden(), ui.Checkbox("sc-all-sheets", "All sheets, as an object", false, h.Disabled())),
					h.Div(h.ID("sc-bom-field"), h.Class("sc-option"), ui.Hidden(), ui.Checkbox("sc-bom", "Add a byte order mark for Excel", false)),
				),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("sc-output"), g.Text("Result")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("sc-output-size"), h.Class("pane-size")),
							ui.Button("sc-copy", "Copy", "secondary", h.Disabled()),
							ui.Button("sc-download", "Download", "primary", h.Disabled()),
						),
					),
					h.Textarea(h.ID("sc-output"), h.Class("mono sc-output"), h.ReadOnly(), h.SpellCheck("false"),
						h.Placeholder("The converted text appears here. Excel and OpenDocument files are saved with Download.")),
					h.P(h.ID("sc-output-note"), h.Class("hint"), ui.Hidden()),
				),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("What it reads and writes"),
				ui.Spec(
					[2]string{"Reads", "XLSX, ODS, CSV, TSV and JSON"},
					[2]string{"Writes", "XLSX, ODS, CSV, TSV, JSON and Markdown"},
					[2]string{"Excel", "Shared and inline strings, dates, booleans, cached formula values"},
					[2]string{"OpenDocument", "Sheets, repeated rows and columns, dates and times"},
					[2]string{"JSON", "An array of objects, an array of arrays, or sheets by name"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your file is handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The conversion runs in a script in your browser. Nothing is uploaded, and a file you choose is read but never sent.")),
					h.Li(g.Text("A spreadsheet is a ZIP package, so it is unpacked with limits: at most 4,000 entries, 256 MiB once unpacked, and a compression ratio of 200 to 1. A file beyond them is refused as a possible zip bomb.")),
					h.Li(g.Text("The XML inside is read without entities, so a file cannot expand text or reach another file. Repeat counts are capped, so that a few bytes cannot turn into millions of rows.")),
					h.Li(g.Text("A sheet may have up to 1,000,000 filled cells. The preview shows 50 rows at a time, and the first 10,000 rows of a sheet; the conversion covers all of them.")),
					h.Li(g.Text("Only the values are converted: formulas keep the result Excel saved, and formatting, charts, pictures and macros are left behind. Password-protected and legacy .xls files are refused.")),
					h.Li(g.Text("Numbers keep the digits you wrote. A value such as 007 or one with more than 15 digits stays text, because turning it into a number would change it.")),
				),
			),
		},
	)
}
