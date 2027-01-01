package loremtool

import (
	"fmt"
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/loremgen"
)

var countPresets = []int{1, 3, 5, 10}

func page() g.Node {
	return ui.Tabs("Placeholder generator mode",
		ui.Tab{ID: "li-tab-text", Label: "Placeholder Text", Panel: textPanel()},
		ui.Tab{ID: "li-tab-image", Label: "Placeholder SVG Image", Panel: imagePanel()},
	)
}

func textPanel() g.Node {
	presets := make([]g.Node, 0, len(countPresets))
	for _, n := range countPresets {
		s := strconv.Itoa(n)
		pressed := "false"
		if n == 3 {
			pressed = "true"
		}
		presets = append(presets, h.Button(
			h.Type("button"),
			h.Class("btn btn-quiet li-preset"),
			h.Data("li-count", s),
			h.Aria("pressed", pressed),
			g.Text(s),
		))
	}

	output := ui.Panel(
		h.Div(h.Class("li-output-head"),
			ui.Label("Generated copy"),
			h.P(h.ID("li-text-meta"), h.Class("li-meta mono"), g.Text("–")),
		),
		ui.Status("li-text-status"),
		h.Textarea(h.ID("li-text-output"), h.Class("mono li-textarea"), h.Rows("12"), h.ReadOnly(), h.SpellCheck("false"),
			h.Aria("label", "Generated placeholder text"),
		),
		ui.Row(
			ui.Button("li-text-regen", "Regenerate", "primary"),
			ui.CopyButton("li-text-output", "Copy output"),
			ui.Button("li-text-download", "Download .txt", "secondary"),
		),
	)

	settings := ui.Panel(
		ui.Label("Text settings"),
		ui.Field("li-corpus", "Copy style",
			h.Select(h.ID("li-corpus"), g.Map(loremgen.Corpora(), func(opt loremgen.Option) g.Node {
				return h.Option(h.Value(opt.ID), g.Text(opt.Label))
			})),
		),
		ui.Field("li-unit", "Unit",
			h.Select(h.ID("li-unit"), g.Map(loremgen.Units(), func(opt loremgen.Option) g.Node {
				return h.Option(h.Value(opt.ID), g.Text(opt.Label))
			})),
		),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("li-count"), g.Text("Count")),
				h.Span(h.ID("li-count-range"), h.Class("li-range mono"), g.Text("1–50")),
			),
			h.Input(h.Type("number"), h.ID("li-count"), h.Class("mono"),
				h.Min(strconv.Itoa(loremgen.MinCount)), h.Max(strconv.Itoa(loremgen.MaxWords)),
				h.Value("3"), g.Attr("inputmode", "numeric")),
			h.Div(h.Class("li-presets"), h.Role("group"), h.Aria("label", "Count presets"), g.Group(presets)),
		),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("li-seed"), g.Text("Seed (optional)")),
				ui.Button("li-seed-clear", "Random", "secondary"),
			),
			h.Input(h.Type("text"), h.ID("li-seed"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
				h.Placeholder("Enter any seed for deterministic copy")),
		),
		h.FieldSet(h.Class("options"),
			h.Legend(g.Text("Formatting")),
			ui.Checkbox("li-start-classic", "Start with \"Lorem ipsum dolor sit amet…\"", true),
			ui.Checkbox("li-wrap-html", "Wrap in HTML (<p> / <ul>)", false),
		),
	)

	return ui.Bench(output, settings)
}

func imagePanel() g.Node {
	sizeButtons := make([]g.Node, 0, len(loremgen.SizePresets()))
	for i, p := range loremgen.SizePresets() {
		pressed := "false"
		if i == 0 {
			pressed = "true"
		}
		sizeButtons = append(sizeButtons, h.Button(
			h.Type("button"),
			h.Class("btn btn-quiet li-preset"),
			h.Data("li-size", fmt.Sprintf("%dx%d", p.Width, p.Height)),
			h.Aria("pressed", pressed),
			g.Text(p.Label),
		))
	}

	colorButtons := make([]g.Node, 0, len(loremgen.ColorPresets()))
	for i, c := range loremgen.ColorPresets() {
		pressed := "false"
		if i == 0 {
			pressed = "true"
		}
		colorButtons = append(colorButtons, h.Button(
			h.Type("button"),
			h.Class("btn btn-quiet li-preset"),
			h.Data("li-palette", c.ID),
			h.Aria("pressed", pressed),
			g.Text(c.Label),
		))
	}

	preview := ui.Panel(
		h.Div(h.Class("li-output-head"),
			ui.Label("Image preview"),
			h.P(h.ID("li-img-meta"), h.Class("li-meta mono"), g.Text("–")),
		),
		ui.Status("li-img-status"),
		h.Div(h.Class("li-preview-stage"),
			h.Img(h.ID("li-img-preview"), h.Class("li-img-preview"), h.Alt("Placeholder image preview")),
		),
		ui.Field("li-img-uri", "SVG Data URI",
			h.Input(h.Type("text"), h.ID("li-img-uri"), h.Class("mono"), h.ReadOnly(), h.AutoComplete("off"), h.SpellCheck("false")),
		),
		ui.Row(
			ui.Button("li-img-dl-svg", "Download SVG", "primary"),
			ui.Button("li-img-dl-png", "Download PNG", "secondary"),
			ui.CopyButton("li-img-uri", "Copy Data URI"),
			ui.Button("li-img-copy-svg", "Copy SVG", "secondary"),
		),
	)

	settings := ui.Panel(
		ui.Label("Image settings"),
		h.Div(h.Class("field"),
			h.Label(h.For("li-img-w"), g.Text("Preset sizes")),
			h.Div(h.Class("li-presets"), h.Role("group"), h.Aria("label", "Image size presets"), g.Group(sizeButtons)),
		),
		h.Div(h.Class("li-dim-grid"),
			ui.Field("li-img-w", "Width (px)",
				h.Input(h.Type("number"), h.ID("li-img-w"), h.Class("mono"),
					h.Min(strconv.Itoa(loremgen.MinDim)), h.Max(strconv.Itoa(loremgen.MaxDim)), h.Value("1200"), g.Attr("inputmode", "numeric")),
			),
			ui.Field("li-img-h", "Height (px)",
				h.Input(h.Type("number"), h.ID("li-img-h"), h.Class("mono"),
					h.Min(strconv.Itoa(loremgen.MinDim)), h.Max(strconv.Itoa(loremgen.MaxDim)), h.Value("630"), g.Attr("inputmode", "numeric")),
			),
		),
		ui.Field("li-img-label", "Custom label (optional)",
			h.Input(h.Type("text"), h.ID("li-img-label"), h.AutoComplete("off"), h.Placeholder("Defaults to width × height")),
		),
		h.Div(h.Class("field"),
			h.Label(h.For("li-img-bg"), g.Text("Color presets")),
			h.Div(h.Class("li-presets"), h.Role("group"), h.Aria("label", "Color palette presets"), g.Group(colorButtons)),
		),
		h.Div(h.Class("li-color-grid"),
			h.Div(h.Class("field"),
				h.Label(h.For("li-img-bg"), g.Text("Background")),
				h.Div(h.Class("li-color-row"),
					h.Input(h.Type("color"), h.ID("li-img-bg-picker"), h.Class("li-color-picker"), h.Value("#334155"), h.Aria("label", "Background color picker")),
					h.Input(h.Type("text"), h.ID("li-img-bg"), h.Class("mono"), h.Value("#334155"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
			h.Div(h.Class("field"),
				h.Label(h.For("li-img-fg"), g.Text("Foreground")),
				h.Div(h.Class("li-color-row"),
					h.Input(h.Type("color"), h.ID("li-img-fg-picker"), h.Class("li-color-picker"), h.Value("#f8fafc"), h.Aria("label", "Foreground color picker")),
					h.Input(h.Type("text"), h.ID("li-img-fg"), h.Class("mono"), h.Value("#f8fafc"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
		),
		h.FieldSet(h.Class("options"),
			h.Legend(g.Text("Overlay")),
			ui.Checkbox("li-img-guides", "Show wireframe guides", true),
		),
	)

	return ui.Bench(preview, settings)
}
