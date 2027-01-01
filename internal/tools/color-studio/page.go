package colorstudio

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func formatRow(id, label, placeholder string) g.Node {
	return h.Div(h.Class("clr-format-row"),
		h.Label(h.For(id), g.Text(label)),
		h.Input(h.Type("text"), h.ID(id), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
			h.Placeholder(placeholder)),
		ui.CopyButton(id, "Copy"),
	)
}

func convertPanel() g.Node {
	return g.Group{
		h.Div(h.Class("clr-top"),
			h.Div(h.Class("clr-swatch-box"),
				h.Canvas(h.ID("clr-swatch-canvas"), h.Class("clr-swatch-canvas"), g.Attr("width", "320"), g.Attr("height", "120"),
					h.Aria("label", "Current color preview")),
				h.P(h.ID("clr-swatch-caption"), h.Class("clr-swatch-caption mono"), g.Text("#c84326")),
			),
			h.Div(h.Class("clr-input-group"),
				ui.Field("clr-input", "Color input (HEX, RGB, HSL, HSV, CMYK, or OKLCH)",
					h.Div(h.Class("clr-picker-row"),
						h.Input(h.Type("color"), h.ID("clr-picker"), h.Class("clr-picker"), h.Value("#c84326"), h.Aria("label", "Pick color")),
						h.Input(h.Type("text"), h.ID("clr-input"), h.Class("mono"), h.Value("#c84326"), h.AutoComplete("off"), h.SpellCheck("false"),
							h.Placeholder("#c84326, rgb(200, 67, 38), oklch(0.58 0.18 33)")),
					),
				),
				ui.Row(
					ui.Button("clr-sample-coral", "Signal Coral", "secondary", h.Data("clr-sample", "#c84326")),
					ui.Button("clr-sample-ocean", "Ocean Blue", "secondary", h.Data("clr-sample", "#1d5fa7")),
					ui.Button("clr-sample-forest", "Forest Green", "secondary", h.Data("clr-sample", "#1d5e33")),
					ui.Button("clr-sample-alpha", "Translucent", "secondary", h.Data("clr-sample", "#3b82f6cc")),
				),
			),
		),
		ui.Status("clr-convert-status"),

		ui.Label("Color formats (edit any field to convert)"),
		h.Div(h.Class("clr-formats"),
			formatRow("clr-fmt-hex", "HEX", "#c84326"),
			formatRow("clr-fmt-hex8", "HEX8", "#c84326ff"),
			formatRow("clr-fmt-rgb", "RGB", "rgb(200, 67, 38)"),
			formatRow("clr-fmt-hsl", "HSL", "hsl(11, 68%, 47%)"),
			formatRow("clr-fmt-hsv", "HSV", "hsv(11, 81%, 78%)"),
			formatRow("clr-fmt-cmyk", "CMYK", "cmyk(0%, 67%, 81%, 22%)"),
			formatRow("clr-fmt-oklch", "OKLCH", "oklch(0.5800 0.1800 33.00)"),
		),

		ui.Label("Shades and tints"),
		h.Div(h.ID("clr-ramp"), h.Class("clr-ramp"), h.Aria("label", "Shades and tints swatches")),

		ui.Label("Color harmonies"),
		h.Div(h.ID("clr-harmonies"), h.Class("clr-harmonies")),
	}
}

func contrastBadge(id, label string) g.Node {
	return h.Div(h.Class("clr-wcag-item"),
		h.Span(h.Class("clr-wcag-label"), g.Text(label)),
		h.Span(h.ID(id), h.Class("clr-wcag-badge mono"), h.Data("state", "pass"), g.Text("Pass")),
	)
}

func contrastPanel() g.Node {
	return g.Group{
		h.Div(h.Class("grid-2 clr-contrast-inputs"),
			ui.Field("clr-fg", "Foreground (text)",
				h.Div(h.Class("clr-picker-row"),
					h.Input(h.Type("color"), h.ID("clr-fg-picker"), h.Class("clr-picker"), h.Value("#141517"), h.Aria("label", "Pick foreground color")),
					h.Input(h.Type("text"), h.ID("clr-fg"), h.Class("mono"), h.Value("#141517"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
			ui.Field("clr-bg", "Background",
				h.Div(h.Class("clr-picker-row"),
					h.Input(h.Type("color"), h.ID("clr-bg-picker"), h.Class("clr-picker"), h.Value("#f6f5f0"), h.Aria("label", "Pick background color")),
					h.Input(h.Type("text"), h.ID("clr-bg"), h.Class("mono"), h.Value("#f6f5f0"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
		),
		ui.Row(
			ui.Button("clr-swap", "Swap colors", "secondary"),
			ui.Button("clr-apply-suggest", "Apply accessible suggestion", "primary", ui.Hidden()),
		),
		ui.Status("clr-contrast-status"),

		h.Div(h.Class("clr-contrast-preview"),
			h.Canvas(h.ID("clr-contrast-canvas"), h.Class("clr-contrast-canvas"), g.Attr("width", "640"), g.Attr("height", "190"),
				h.Aria("label", "WCAG contrast typography preview")),
		),

		h.Div(h.Class("clr-contrast-summary"),
			h.Div(h.Class("clr-ratio-box"),
				h.Span(h.Class("clr-ratio-label"), g.Text("Contrast ratio")),
				h.Strong(h.ID("clr-ratio"), h.Class("clr-ratio-value mono"), g.Text("16.85:1")),
			),
			h.Div(h.Class("clr-wcag-grid"),
				contrastBadge("clr-aa-normal", "AA Normal (4.5:1)"),
				contrastBadge("clr-aa-large", "AA Large (3.0:1)"),
				contrastBadge("clr-aaa-normal", "AAA Normal (7.0:1)"),
				contrastBadge("clr-aaa-large", "AAA Large (4.5:1)"),
			),
		),
		h.P(h.ID("clr-suggest-note"), h.Class("hint"), ui.Hidden()),
	}
}

func palettePanel() g.Node {
	return g.Group{
		ui.Dropzone("clr-dropzone", "clr-file", "Drop an image to extract its palette", "PNG, JPEG, WebP, or GIF. Processed locally on a 2D canvas.",
			h.Accept("image/png,image/jpeg,image/webp,image/gif")),
		h.Div(h.Class("clr-palette-controls"),
			ui.Field("clr-palette-count", "Colors to extract",
				h.Select(h.ID("clr-palette-count"),
					h.Option(h.Value("6"), g.Text("6 colors")),
					h.Option(h.Value("8"), h.Selected(), g.Text("8 colors")),
					h.Option(h.Value("10"), g.Text("10 colors")),
					h.Option(h.Value("12"), g.Text("12 colors")),
				),
			),
			ui.Row(
				ui.CopyButton("clr-palette-css", "Copy CSS variables"),
				ui.Button("clr-palette-clear", "Clear", "quiet"),
			),
		),
		ui.Status("clr-palette-status"),
		h.Div(h.ID("clr-palette-preview-wrap"), h.Class("clr-palette-preview-wrap"), ui.Hidden(),
			h.Canvas(h.ID("clr-palette-canvas"), h.Class("clr-palette-canvas"), g.Attr("width", "480"), g.Attr("height", "200"),
				h.Aria("label", "Uploaded image thumbnail")),
		),
		h.Div(h.ID("clr-palette-grid"), h.Class("clr-palette-grid")),
		ui.Field("clr-palette-css", "CSS custom properties",
			h.Textarea(h.ID("clr-palette-css"), h.Class("mono"), h.ReadOnly(), h.Rows("6"), h.SpellCheck("false"),
				h.Placeholder("Drop an image above to generate CSS palette variables.")),
		),
	}
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("Color Studio workspaces",
				ui.Tab{ID: "clr-tab-convert", Label: "Convert & Harmonies", Panel: convertPanel()},
				ui.Tab{ID: "clr-tab-contrast", Label: "WCAG Contrast", Panel: contrastPanel()},
				ui.Tab{ID: "clr-tab-palette", Label: "Image Palette", Panel: palettePanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Color spaces & checks"),
				ui.Spec(
					[2]string{"Models", "HEX, HEX8, RGB, HSL, HSV, CMYK, OKLCH"},
					[2]string{"Perceptual", "Exact sRGB <-> Linear <-> OKLab <-> OKLCH"},
					[2]string{"Contrast", "WCAG 2.1 AA (4.5 / 3.0) & AAA (7.0 / 4.5)"},
					[2]string{"Palette", "Deterministic Canvas2D median-cut quantization"},
					[2]string{"Privacy", "100% local in your browser; nothing uploaded"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How OKLCH and contrast are computed")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("OKLCH conversions use Björn Ottosson's OKLab linear sRGB matrices so lightness and chroma reflect human perception.")),
					h.Li(g.Text("Semi-transparent foreground colors are alpha-composited over the background before computing WCAG 2.1 relative luminance.")),
					h.Li(g.Text("When a pair fails AA Normal (4.5:1), the suggestion adjusts OKLCH lightness while preserving hue and chroma to find the closest passing shade.")),
				),
			),
		},
	)
}
