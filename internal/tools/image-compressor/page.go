package imagecompressor

import (
	"fmt"
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

const (
	// maxFileMiB is the largest single file the page accepts.
	maxFileMiB = 64
	// maxPixels matches imagecompress.DefaultMaxPixels (checked by tool_test.go
	// so the host build never imports pkg/tools/imagecompress or x/image).
	maxPixels = 64_000_000
	// defaultQuality matches imagecompress.DefaultQuality (checked by tool_test.go).
	defaultQuality = 82
	// maxDimension bounds the width and height fields.
	maxDimension = 16384
	// accepted lists image extensions and MIME types for the file picker.
	accepted = ".jpg,.jpeg,.png,.webp,.gif,.avif,.bmp,.tif,.tiff,.ico,.svg,image/*"
)

func compareGrid(beforeID, beforeMetaID, afterID, afterMetaID string) g.Node {
	return h.Div(h.Class("compare-grid"),
		h.Figure(h.Class("compare-pane"),
			h.FigCaption(h.Class("compare-head"),
				h.Span(h.Class("compare-label"), g.Text("Before")),
				h.Span(h.ID(beforeMetaID), h.Class("compare-meta")),
			),
			h.Div(h.Class("preview-frame"),
				h.Img(h.ID(beforeID), h.Alt("Original image")),
			),
		),
		h.Figure(h.Class("compare-pane"),
			h.FigCaption(h.Class("compare-head"),
				h.Span(h.Class("compare-label"), g.Text("After")),
				h.Span(h.ID(afterMetaID), h.Class("compare-meta")),
			),
			h.Div(h.Class("preview-frame"),
				h.Img(h.ID(afterID), h.Alt("Compressed image")),
			),
		),
	)
}

func page() g.Node {
	dimension := func(id, label string) g.Node {
		return ui.Field(id, label,
			h.Input(h.Type("number"), h.ID(id), h.Class("mono"), h.Min("1"), h.Max(strconv.Itoa(maxDimension)), h.Placeholder("Keep"), g.Attr("inputmode", "numeric")),
		)
	}
	return g.Group{
		ui.Bench(
			ui.Panel(
				h.Div(h.Class("panel-head"),
					ui.Label("Images"),
					ui.Button("ic-clear", "Clear all", "quiet", ui.Hidden()),
				),
				ui.Dropzone("ic-drop", "ic-file", "Drop images here, or choose them",
					fmt.Sprintf("JPEG, PNG, WebP, GIF (animated & static), AVIF, BMP, TIFF, ICO and SVG, up to %d MiB and %d megapixels each.", maxFileMiB, maxPixels/1_000_000),
					h.Multiple(), h.Accept(accepted)),
				ui.Status("ic-status"),

				// Multi-file batch queue (shown only when 2+ images are loaded).
				h.Div(h.ID("ic-batch"), h.Class("listing"), ui.Hidden(),
					h.Div(h.Class("listing-head"),
						h.Div(
							h.H2(h.ID("ic-batch-title"), h.Class("listing-title")),
							h.P(h.ID("ic-batch-summary"), h.Class("listing-summary")),
						),
						h.Div(h.Class("listing-actions"),
							ui.Button("ic-download-zip", "Download all (.zip)", "primary"),
						),
					),
					ui.Table("Compressed images", "ic-queue", "File", "Format", "Size", "Savings", "Actions"),
					h.Div(h.ID("ic-batch-pager"), h.Class("browser-pager"), ui.Hidden(),
						h.P(h.ID("ic-batch-more"), h.Class("hint")),
						ui.Row(ui.Button("ic-batch-toggle", "Show all", "secondary")),
					),
				),

				// Single-file Before / After comparison card (shown directly
				// below the dropzone only when 1 image is loaded).
				h.Div(h.ID("ic-result"), h.Class("preview"), ui.Hidden(),
					h.Div(h.ID("ic-result-head"), h.Class("preview-head"),
						h.Div(
							h.H3(h.ID("ic-result-name"), h.Class("preview-title")),
							h.P(h.ID("ic-result-meta"), h.Class("preview-meta")),
						),
						ui.Row(ui.Button("ic-download", "Download", "primary")),
					),
					h.Dl(h.ID("ic-stats"), h.Class("stats")),
					compareGrid("ic-before", "ic-before-meta", "ic-preview", "ic-after-meta"),
				),
			),
			g.Group{
				ui.Panel(
					ui.Label("Output"),
					ui.Field("ic-format", "Save as",
						h.Select(h.ID("ic-format"),
							h.Option(h.Value("auto"), h.Selected(), g.Text("Match input format")),
							h.Option(h.Value("webp"), g.Text("WebP (small, keeps transparency)")),
							h.Option(h.Value("jpeg"), g.Text("JPEG (photos, no transparency)")),
							h.Option(h.Value("png"), g.Text("PNG (palette-quantized, 100% lossless)")),
							h.Option(h.Value("gif"), g.Text("GIF (animated & static optimized)")),
							h.Option(h.Value("ico"), g.Text("ICO (square PNG favicon)")),
							h.Option(h.Value("bmp"), g.Text("BMP (uncompressed bitmap)")),
						),
					),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("ic-quality"), g.Text("Quality")),
							h.Output(h.ID("ic-quality-value"), h.Class("readout"), h.For("ic-quality"), g.Text(strconv.Itoa(defaultQuality))),
						),
						h.Input(h.Type("range"), h.ID("ic-quality"), h.Min("1"), h.Max("100"), h.Value(strconv.Itoa(defaultQuality))),
						h.Div(h.Class("range-scale"), h.Aria("hidden", "true"), h.Span(g.Text("1")), h.Span(g.Text("100"))),
					),
					h.P(h.ID("ic-quality-hint"), h.Class("hint"),
						g.Text("Keeps each image's format. PNG quantizes to 16–256 RGBA colors below 100%; GIF preserves animation.")),
					h.Div(h.ID("ic-ico-field"), h.Class("field"), ui.Hidden(),
						h.Label(h.For("ic-ico-size"), g.Text("Favicon size")),
						h.Select(h.ID("ic-ico-size"),
							h.Option(h.Value("256"), h.Selected(), g.Text("256×256 px")),
							h.Option(h.Value("64"), g.Text("64×64 px")),
							h.Option(h.Value("32"), g.Text("32×32 px")),
							h.Option(h.Value("16"), g.Text("16×16 px")),
						),
					),
					h.Div(h.Class("grid-2"),
						dimension("ic-max-width", "Largest width"),
						dimension("ic-max-height", "Largest height"),
					),
					ui.Hint(g.Text("Sizes are in pixels. Images are only ever made smaller and keep their proportions. Transparent areas turn white in JPEG and BMP.")),
				),
				ui.Panel(
					ui.Label("Formats"),
					ui.Spec(
						[2]string{"Inputs", "JPEG, PNG, WebP, GIF (animated & static), AVIF, BMP, TIFF, ICO, SVG"},
						[2]string{"Outputs", "WebP, JPEG, PNG (lossy & lossless), GIF, ICO, BMP (+ browser AVIF)"},
						[2]string{"Batch", "Multiple files with one-click ZIP export"},
						[2]string{"Per file", fmt.Sprintf("Up to %d MiB and %d megapixels", maxFileMiB, maxPixels/1_000_000)},
					),
				),
			},
		),
		// Hovering preview modal for multi-file mode (opened via showModal()).
		h.Dialog(h.ID("ic-modal"), h.Class("preview-modal"), h.Aria("labelledby", "ic-modal-name"),
			h.Div(h.Class("preview-modal-shell"),
				h.Div(h.Class("preview-head"),
					h.Div(
						h.H3(h.ID("ic-modal-name"), h.Class("preview-title")),
						h.P(h.ID("ic-modal-meta"), h.Class("preview-meta")),
					),
					ui.Row(
						ui.Button("ic-modal-download", "Download", "primary"),
						ui.Button("ic-modal-close", "Close", "quiet"),
					),
				),
				h.Div(h.Class("preview-body"),
					h.Dl(h.ID("ic-modal-stats"), h.Class("stats")),
					compareGrid("ic-modal-before", "ic-modal-before-meta", "ic-modal-preview", "ic-modal-after-meta"),
				),
			),
		),
	}
}
