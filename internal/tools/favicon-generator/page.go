package favicongenerator

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func monogramPanel() g.Node {
	return g.Group{
		h.Div(h.Class("grid-2 fav-mono-grid"),
			ui.Field("fav-text", "Letter, monogram, or symbol (1-4 chars)",
				h.Input(h.Type("text"), h.ID("fav-text"), h.Value("LU"), h.MaxLength("4"), h.AutoComplete("off"), h.SpellCheck("false"),
					h.Placeholder("LU")),
			),
			ui.Field("fav-shape", "Icon shape",
				h.Select(h.ID("fav-shape"),
					h.Option(h.Value("rounded"), h.Selected(), g.Text("Rounded square")),
					h.Option(h.Value("square"), g.Text("Square")),
					h.Option(h.Value("circle"), g.Text("Circle")),
				),
			),
		),
		h.Div(h.Class("grid-2 fav-mono-grid"),
			ui.Field("fav-bg", "Background color",
				h.Div(h.Class("fav-color-row"),
					h.Input(h.Type("color"), h.ID("fav-bg-picker"), h.Class("fav-picker"), h.Value("#c84326"), h.Aria("label", "Pick icon background color")),
					h.Input(h.Type("text"), h.ID("fav-bg"), h.Class("mono"), h.Value("#c84326"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
			ui.Field("fav-fg", "Text color",
				h.Div(h.Class("fav-color-row"),
					h.Input(h.Type("color"), h.ID("fav-fg-picker"), h.Class("fav-picker"), h.Value("#ffffff"), h.Aria("label", "Pick icon text color")),
					h.Input(h.Type("text"), h.ID("fav-fg"), h.Class("mono"), h.Value("#ffffff"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
		),
		h.Div(h.Class("field"),
			h.Span(h.Class("fav-sub-label"), g.Text("Color presets")),
			ui.Row(
				ui.Button("fav-preset-coral", "Signal Coral", "secondary", h.Data("fav-preset", "#c84326|#ffffff")),
				ui.Button("fav-preset-carbon", "Carbon Ink", "secondary", h.Data("fav-preset", "#141517|#f6f5f0")),
				ui.Button("fav-preset-ocean", "Ocean", "secondary", h.Data("fav-preset", "#1d5fa7|#ffffff")),
				ui.Button("fav-preset-forest", "Forest", "secondary", h.Data("fav-preset", "#1d5e33|#ffffff")),
			),
		),
	}
}

func uploadPanel() g.Node {
	return g.Group{
		ui.Dropzone("fav-dropzone", "fav-file", "Drop an image to generate favicons", "PNG, JPEG, SVG, or WebP. Square images 512x512 or larger work best.",
			h.Accept("image/png,image/jpeg,image/webp,image/svg+xml")),
		ui.Row(
			ui.Button("fav-upload-clear", "Clear uploaded image", "quiet", h.Disabled()),
		),
	}
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("Icon source",
				ui.Tab{ID: "fav-tab-monogram", Label: "Monogram / Letter", Panel: monogramPanel()},
				ui.Tab{ID: "fav-tab-upload", Label: "Upload Image", Panel: uploadPanel()},
			),
			ui.Status("fav-status"),

			ui.Label("Live preview"),
			h.Div(h.Class("fav-previews"),
				h.Div(h.Class("fav-preview-card"),
					h.Span(h.Class("fav-sub-label"), g.Text("Browser tabs (light and dark)")),
					h.Canvas(h.ID("fav-preview-tabs"), h.Class("fav-preview-canvas"), g.Attr("width", "360"), g.Attr("height", "124"),
						h.Aria("label", "Light and dark browser tab favicon preview")),
				),
				h.Div(h.Class("fav-preview-card fav-preview-home-card"),
					h.Span(h.Class("fav-sub-label"), g.Text("Home screen icon")),
					h.Canvas(h.ID("fav-preview-home"), h.Class("fav-preview-home"), g.Attr("width", "160"), g.Attr("height", "160"),
						h.Aria("label", "Home screen app icon preview")),
				),
			),

			ui.Row(
				ui.Button("fav-download-zip", "Download .zip bundle", "primary"),
				ui.CopyButton("fav-html-tags", "Copy HTML tags"),
			),

			ui.Label("Generated files"),
			ui.Table("Generated favicon package files", "fav-files-body", "File", "Contents / Size", "Bytes", "Save"),

			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("fav-html-tags"), g.Text("HTML <head> tags")),
					ui.CopyButton("fav-html-tags", "Copy"),
				),
				h.Textarea(h.ID("fav-html-tags"), h.Class("mono"), h.ReadOnly(), h.Rows("7"), h.SpellCheck("false")),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Manifest & HTML settings"),
				ui.Field("fav-app-name", "Site / App name",
					h.Input(h.Type("text"), h.ID("fav-app-name"), h.Value("My Website"), h.AutoComplete("off")),
				),
				ui.Field("fav-short-name", "Short name",
					h.Input(h.Type("text"), h.ID("fav-short-name"), h.Value("Site"), h.AutoComplete("off")),
				),
				ui.Field("fav-prefix", "Icon path prefix",
					h.Input(h.Type("text"), h.ID("fav-prefix"), h.Class("mono"), h.Value("/"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
				ui.Field("fav-theme-color", "Manifest theme color",
					h.Input(h.Type("text"), h.ID("fav-theme-color"), h.Class("mono"), h.Value("#c84326"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
				ui.Field("fav-manifest-bg", "Manifest background color",
					h.Input(h.Type("text"), h.ID("fav-manifest-bg"), h.Class("mono"), h.Value("#ffffff"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
			ui.Panel(
				ui.Label("Bundle contents"),
				ui.Spec(
					[2]string{"favicon.ico", "Multi-size ICO (16x16, 32x32, 48x48 PNG)"},
					[2]string{"Browser PNGs", "16x16 and 32x32"},
					[2]string{"Apple", "apple-touch-icon.png (180x180)"},
					[2]string{"Android / PWA", "192x192 and 512x512 + site.webmanifest"},
					[2]string{"Archive", "Standard ZIP built locally in your browser"},
				),
			),
		},
	)
}
