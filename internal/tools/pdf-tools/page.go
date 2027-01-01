package pdftools

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return ui.Tabs("PDF operation",
		ui.Tab{
			ID:    "pdf-tab-merge",
			Label: "Merge PDFs",
			Panel: mergePanel(),
		},
		ui.Tab{
			ID:    "pdf-tab-split",
			Label: "Split & Rotate",
			Panel: splitPanel(),
		},
	)
}

func mergePanel() g.Node {
	return ui.Panel(
		ui.Label("Combine PDF files"),
		ui.Dropzone(
			"pdf-merge-drop",
			"pdf-merge-files",
			"Drop PDF files here or choose files",
			"Add two or more .pdf files. Reorder them below before merging into one PDF.",
			h.Accept(".pdf,application/pdf"),
			h.Multiple(),
		),
		h.Div(h.ID("pdf-merge-section"), h.Class("pdf-section"), ui.Hidden(),
			h.Div(h.Class("panel-head"),
				ui.Label("Files to merge"),
				h.Span(h.ID("pdf-merge-summary"), h.Class("pane-size")),
			),
			h.Ol(h.ID("pdf-merge-list"), h.Class("pdf-file-list")),
			ui.Row(
				ui.Button("pdf-merge-run", "Merge & download PDF", "primary", h.Disabled()),
				ui.Button("pdf-merge-clear", "Clear list", "secondary"),
			),
		),
		ui.Status("pdf-merge-status"),
	)
}

func splitPanel() g.Node {
	return ui.Panel(
		ui.Label("Extract, split & rotate pages"),
		ui.Dropzone(
			"pdf-split-drop",
			"pdf-split-file",
			"Drop a PDF file here or choose a file",
			"Inspect total pages, select ranges (e.g. 1-3, 5), rotate pages, and download.",
			h.Accept(".pdf,application/pdf"),
		),
		h.Div(h.ID("pdf-split-controls"), h.Class("pdf-section"), ui.Hidden(),
			h.Div(h.Class("panel-head"),
				ui.Label("Loaded document"),
				h.Span(h.ID("pdf-split-meta"), h.Class("pane-size")),
			),
			ui.Field("pdf-ranges", "Page ranges",
				h.Input(h.Type("text"), h.ID("pdf-ranges"), h.Class("mono"), h.Value("all"),
					h.Placeholder("all or e.g. 1-3, 5"), h.SpellCheck("false"), h.AutoComplete("off")),
			),
			ui.Hint(g.Text("Use \"all\", single pages (\"2, 5\"), ranges (\"1-3, 5\"), or reversed ranges (\"4-2\").")),
			h.Div(h.Class("pdf-rot-toolbar"),
				ui.Button("pdf-rot-all-90", "Rotate all +90°", "secondary"),
				ui.Button("pdf-rot-all-180", "Rotate all 180°", "secondary"),
				ui.Button("pdf-rot-all-270", "Rotate all +270°", "secondary"),
				ui.Button("pdf-rot-reset", "Reset rotations", "secondary"),
			),
			h.Ul(h.ID("pdf-pages-list"), h.Class("pdf-pages-list")),
			ui.Row(
				ui.Button("pdf-extract-btn", "Download PDF", "primary"),
				ui.Button("pdf-split-each-btn", "Split into separate PDFs", "secondary"),
				ui.Button("pdf-split-clear", "Clear file", "secondary"),
			),
			h.Div(h.ID("pdf-split-results"), h.Class("pdf-split-results"), ui.Hidden(),
				h.Div(h.Class("panel-head"),
					ui.Label("Split outputs"),
					ui.Button("pdf-split-download-all", "Download all", "secondary"),
				),
				h.Ul(h.ID("pdf-split-parts-list"), h.Class("pdf-file-list")),
			),
		),
		ui.Status("pdf-split-status"),
	)
}
