package imageconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

const accepted = ".png,.jpg,.jpeg,.webp,.avif,.gif,.bmp,.ico,.svg,image/*"

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			h.Div(h.Class("panel-head"),
				ui.Label("Images"),
				ui.Button("iconv-clear", "Clear all", "quiet", ui.Hidden()),
			),
			ui.Dropzone(
				"iconv-drop",
				"iconv-files",
				"Drop images here, or choose files",
				"PNG, JPEG, WebP, AVIF, GIF, BMP, ICO, and SVG. Up to 64 MiB and 64 megapixels per image.",
				h.Multiple(),
				h.Accept(accepted),
			),
			ui.Status("iconv-status"),

			h.Div(h.ID("iconv-queue-wrap"), h.Class("listing"), ui.Hidden(),
				h.Div(h.Class("listing-head"),
					h.Div(
						h.H2(h.ID("iconv-batch-title"), h.Class("listing-title")),
						h.P(h.ID("iconv-batch-summary"), h.Class("listing-summary")),
					),
					h.Div(h.Class("listing-actions"),
						ui.Button("iconv-convert-btn", "Convert all", "primary"),
						ui.Button("iconv-download-zip", "Download ZIP", "secondary", h.Disabled()),
					),
				),
				ui.Table("Batch image conversion queue", "iconv-table-body", "File", "Source", "Output", "Size / Delta", "Save"),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Conversion settings"),
				ui.Field("iconv-format", "Target format",
					h.Select(h.ID("iconv-format"),
						h.Option(h.Value("webp"), h.Selected(), g.Text("WebP (small, supports transparency)")),
						h.Option(h.Value("png"), g.Text("PNG (lossless, supports transparency)")),
						h.Option(h.Value("jpeg"), g.Text("JPEG (photos, opaque matte fill)")),
						h.Option(h.Value("avif"), g.Text("AVIF (modern high-efficiency)")),
						h.Option(h.Value("bmp"), g.Text("BMP (uncompressed 24/32-bit bitmap)")),
						h.Option(h.Value("ico"), g.Text("ICO (multi-size Windows/favicon icon)")),
					),
				),
				h.P(h.ID("iconv-format-note"), h.Class("hint"),
					g.Text("Canvas re-encoding automatically strips EXIF and camera metadata.")),

				h.Div(h.ID("iconv-quality-field"), h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("iconv-quality"), g.Text("Quality")),
						h.Output(h.ID("iconv-quality-value"), h.Class("readout"), h.For("iconv-quality"), g.Text("85")),
					),
					h.Input(h.Type("range"), h.ID("iconv-quality"), h.Min("1"), h.Max("100"), h.Value("85")),
					h.Div(h.Class("range-scale"), h.Aria("hidden", "true"), h.Span(g.Text("1")), h.Span(g.Text("100"))),
				),

				h.Div(h.ID("iconv-bmp-field"), h.Class("field"), ui.Hidden(),
					h.Label(h.For("iconv-bmp-depth"), g.Text("BMP bit depth")),
					h.Select(h.ID("iconv-bmp-depth"),
						h.Option(h.Value("24"), h.Selected(), g.Text("24-bit RGB (opaque, uses matte fill)")),
						h.Option(h.Value("32"), g.Text("32-bit RGBA (preserves alpha)")),
					),
				),

				h.Div(h.ID("iconv-ico-field"), h.Class("field"), ui.Hidden(),
					h.Label(h.For("iconv-ico-sizes"), g.Text("ICO sizes")),
					h.Select(h.ID("iconv-ico-sizes"),
						h.Option(h.Value("multi"), h.Selected(), g.Text("Multi-size (16, 32, 48, 256 px)")),
						h.Option(h.Value("256"), g.Text("Single 256x256 px")),
						h.Option(h.Value("64"), g.Text("Single 64x64 px")),
						h.Option(h.Value("48"), g.Text("Single 48x48 px")),
						h.Option(h.Value("32"), g.Text("Single 32x32 px")),
						h.Option(h.Value("16"), g.Text("Single 16x16 px")),
					),
				),

				h.Div(h.ID("iconv-matte-field"), h.Class("field"),
					h.Label(h.For("iconv-matte"), g.Text("Matte background color (for JPEG / 24-bit BMP)")),
					h.Div(h.Class("fav-color-row"),
						h.Input(h.Type("color"), h.ID("iconv-matte-picker"), h.Class("fav-picker"), h.Value("#ffffff"), h.Aria("label", "Pick matte background color")),
						h.Input(h.Type("text"), h.ID("iconv-matte"), h.Class("mono"), h.Value("#ffffff"), h.AutoComplete("off"), h.SpellCheck("false")),
					),
				),

				ui.Field("iconv-resize-mode", "Resize mode",
					h.Select(h.ID("iconv-resize-mode"),
						h.Option(h.Value("none"), h.Selected(), g.Text("Keep original dimensions")),
						h.Option(h.Value("fit"), g.Text("Fit within box (downscale only)")),
						h.Option(h.Value("contain"), g.Text("Contain in box (keep aspect)")),
						h.Option(h.Value("exact"), g.Text("Exact dimensions")),
					),
				),
				h.Div(h.ID("iconv-resize-fields"), h.Class("iconv-resize-box"), ui.Hidden(),
					h.Div(h.Class("grid-2"),
						ui.Field("iconv-width", "Width (px)",
							h.Input(h.Type("number"), h.ID("iconv-width"), h.Class("mono"), h.Min("1"), h.Max("16384"), h.Placeholder("Auto"), g.Attr("inputmode", "numeric")),
						),
						ui.Field("iconv-height", "Height (px)",
							h.Input(h.Type("number"), h.ID("iconv-height"), h.Class("mono"), h.Min("1"), h.Max("16384"), h.Placeholder("Auto"), g.Attr("inputmode", "numeric")),
						),
					),
					ui.Checkbox("iconv-lock-aspect", "Lock aspect ratio", true),
				),
			),
			ui.Panel(
				ui.Label("Capabilities & limits"),
				ui.Spec(
					[2]string{"Inputs", "PNG, JPEG, WebP, AVIF, GIF, BMP, ICO, SVG"},
					[2]string{"Outputs", "WebP, PNG, JPEG, AVIF, BMP (24/32-bit), ICO"},
					[2]string{"Metadata", "EXIF & ancillary chunks stripped on re-encode"},
					[2]string{"Bounds", "Max 16384 px per side, 64 MP, 64 MiB/file"},
					[2]string{"Export", "Individual download or local batch ZIP"},
				),
			),
		},
	)
}
