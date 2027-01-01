package pdfconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return ui.Tabs("PDF converter operation",
		ui.Tab{
			ID:    "pdfc-tab-img2pdf",
			Label: "Images to PDF",
			Panel: imagesToPDFPanel(),
		},
		ui.Tab{
			ID:    "pdfc-tab-pdf2img",
			Label: "PDF to Images",
			Panel: pdfToImagesPanel(),
		},
		ui.Tab{
			ID:    "pdfc-tab-compress",
			Label: "PDF Compressor",
			Panel: compressPanel(),
		},
	)
}

func imagesToPDFPanel() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Label("Add images for PDF pages"),
			ui.Dropzone(
				"pdfc-i2p-drop",
				"pdfc-i2p-files",
				"Drop PNG, JPEG, or WebP images here",
				"Add one or more images, reorder pages below, then build a multi-page PDF locally.",
				h.Accept(".png,.jpg,.jpeg,.webp,image/png,image/jpeg,image/webp"),
				h.Multiple(),
			),
			h.Div(h.ID("pdfc-i2p-section"), h.Class("pdf-section"), ui.Hidden(),
				h.Div(h.Class("panel-head"),
					ui.Label("Pages order"),
					h.Span(h.ID("pdfc-i2p-summary"), h.Class("pane-size")),
				),
				h.Ol(h.ID("pdfc-i2p-list"), h.Class("pdf-file-list")),
				ui.Row(
					ui.Button("pdfc-i2p-build", "Build & download PDF", "primary", h.Disabled()),
					ui.Button("pdfc-i2p-clear", "Clear list", "secondary"),
				),
			),
			ui.Status("pdfc-i2p-status"),
		),
		ui.Panel(
			ui.Label("Page layout"),
			ui.Field("pdfc-page-size", "Page size",
				h.Select(h.ID("pdfc-page-size"),
					h.Option(h.Value("fit"), h.Selected(), g.Text("Fit to image")),
					h.Option(h.Value("a4"), g.Text("A4 (595 x 842 pt)")),
					h.Option(h.Value("letter"), g.Text("US Letter (612 x 792 pt)")),
				),
			),
			ui.Field("pdfc-orientation", "Orientation",
				h.Select(h.ID("pdfc-orientation"),
					h.Option(h.Value("auto"), h.Selected(), g.Text("Auto (match each image)")),
					h.Option(h.Value("portrait"), g.Text("Portrait")),
					h.Option(h.Value("landscape"), g.Text("Landscape")),
				),
			),
			ui.Field("pdfc-margin", "Margin",
				h.Select(h.ID("pdfc-margin"),
					h.Option(h.Value("none"), h.Selected(), g.Text("None (0 pt)")),
					h.Option(h.Value("small"), g.Text("Small (18 pt)")),
					h.Option(h.Value("normal"), g.Text("Normal (36 pt)")),
				),
			),
			ui.Hint(g.Text("JPEGs are embedded directly without recompression; PNGs use lossless FlateDecode with alpha mask support; WebP images are converted locally before embedding.")),
		),
	)
}

func pdfToImagesPanel() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Label("Render PDF pages to images"),
			ui.Dropzone(
				"pdfc-p2i-drop",
				"pdfc-p2i-file",
				"Drop a PDF file here or choose a file",
				"Render pages locally using the built-in Canvas2D renderer and download individual images or a ZIP.",
				h.Accept(".pdf,application/pdf"),
			),
			h.Div(h.ID("pdfc-p2i-controls"), h.Class("pdf-section"), ui.Hidden(),
				h.Div(h.Class("panel-head"),
					ui.Label("Loaded document"),
					h.Span(h.ID("pdfc-p2i-meta"), h.Class("pane-size")),
				),
				ui.Row(
					ui.Button("pdfc-p2i-render", "Render pages", "primary"),
					ui.Button("pdfc-p2i-zip", "Download all (.zip)", "secondary", h.Disabled()),
					ui.Button("pdfc-p2i-clear", "Clear file", "quiet"),
				),
			),
			h.Div(h.ID("pdfc-p2i-warn"), h.Class("uc-banner"), ui.Hidden(),
				h.P(h.Class("uc-banner-title"), g.Text("Rendering notes")),
				h.Ul(h.ID("pdfc-p2i-warn-list"), h.Class("uc-warnings")),
			),
			h.Div(h.ID("pdfc-p2i-grid"), h.Class("pdfc-thumb-grid"), ui.Hidden()),
			ui.Status("pdfc-p2i-status"),
		),
		ui.Panel(
			ui.Label("Render settings"),
			ui.Field("pdfc-p2i-format", "Output format",
				h.Select(h.ID("pdfc-p2i-format"),
					h.Option(h.Value("png"), h.Selected(), g.Text("PNG (lossless)")),
					h.Option(h.Value("jpeg"), g.Text("JPEG (smaller files)")),
					h.Option(h.Value("webp"), g.Text("WebP (compact)")),
				),
			),
			ui.Field("pdfc-p2i-scale", "Scale / DPI",
				h.Select(h.ID("pdfc-p2i-scale"),
					h.Option(h.Value("1"), g.Text("1x (72 DPI)")),
					h.Option(h.Value("2"), h.Selected(), g.Text("2x (144 DPI)")),
					h.Option(h.Value("3"), g.Text("3x (216 DPI)")),
				),
			),
			ui.Field("pdfc-p2i-range", "Page range",
				h.Input(h.Type("text"), h.ID("pdfc-p2i-range"), h.Class("mono"), h.Value("all"),
					h.Placeholder("all or e.g. 1-3, 5"), h.SpellCheck("false"), h.AutoComplete("off")),
			),
			ui.Hint(g.Text("Supports embedded JPEG/Flate images, standard vector paths, and text streams. Exotic JBIG2/JPX/encrypted streams are reported clearly.")),
		),
	)
}

func compressPanel() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Label("Compress & optimize PDF"),
			ui.Dropzone(
				"pdfc-cmp-drop",
				"pdfc-cmp-file",
				"Drop a PDF file here or choose a file",
				"Strip metadata, prune unused objects, deflate streams, and recompress embedded images locally.",
				h.Accept(".pdf,application/pdf"),
			),
			h.Div(h.ID("pdfc-cmp-controls"), h.Class("pdf-section"), ui.Hidden(),
				h.Div(h.Class("panel-head"),
					ui.Label("Loaded document"),
					h.Span(h.ID("pdfc-cmp-meta"), h.Class("pane-size")),
				),
				ui.Row(
					ui.Button("pdfc-cmp-run", "Compress PDF", "primary"),
					ui.Button("pdfc-cmp-download", "Download compressed PDF", "secondary", h.Disabled()),
					ui.Button("pdfc-cmp-clear", "Clear file", "quiet"),
				),
			),
			h.Div(h.ID("pdfc-cmp-result"), h.Class("pdf-section"), ui.Hidden(),
				ui.Label("Compression summary"),
				h.Dl(h.ID("pdfc-cmp-stats"), h.Class("stats")),
			),
			ui.Status("pdfc-cmp-status"),
		),
		ui.Panel(
			ui.Label("Compression preset"),
			ui.Field("pdfc-cmp-preset", "Preset",
				h.Select(h.ID("pdfc-cmp-preset"),
					h.Option(h.Value("light"), g.Text("Light (85% JPEG, up to 200 DPI)")),
					h.Option(h.Value("balanced"), h.Selected(), g.Text("Balanced (70% JPEG, up to 150 DPI)")),
					h.Option(h.Value("maximum"), g.Text("Maximum (50% JPEG, up to 100 DPI)")),
				),
			),
			ui.Checkbox("pdfc-cmp-strip", "Strip metadata (/Info, XMP, thumbnails)", true),
			ui.Checkbox("pdfc-cmp-images", "Recompress embedded images", true),
			ui.Hint(g.Text("Unreferenced objects and incremental-save history are dropped, and the cross-reference table is rebuilt cleanly. Images with alpha masks are kept intact.")),
		),
	)
}
