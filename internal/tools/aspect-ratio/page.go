package aspectratiotool

import (
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	engine "github.com/FumingPower3925/libreutils/pkg/tools/aspectratio"
)

// size is a text field for a whole number of pixels.
func size(id, label, value string) g.Node {
	return ui.Field(id, label,
		h.Input(h.Type("text"), h.ID(id), h.Class("mono"), h.Value(value), g.Attr("inputmode", "numeric"), h.AutoComplete("off"), h.SpellCheck("false")),
	)
}

// fact is one figure of the result.
func fact(id, label string) g.Node {
	return h.Div(h.Class("ar-fact"), h.Dt(g.Text(label)), h.Dd(h.ID(id), h.Class("mono"), g.Text("–")))
}

func page() g.Node {
	presets := make([]g.Node, len(engine.Presets))
	for i, p := range engine.Presets {
		presets[i] = ui.Button("ar-preset-"+p.Key, p.Label, "secondary", h.Data("preset", p.Key))
	}
	return ui.Bench(
		ui.Panel(
			h.Div(h.Class("ar-input"),
				size("ar-width", "Width (px)", strconv.FormatInt(engine.Presets[0].Width, 10)),
				size("ar-height", "Height (px)", strconv.FormatInt(engine.Presets[0].Height, 10)),
				h.Div(h.Class("ar-swap"), ui.Button("ar-swap", "Swap", "quiet")),
			),
			h.Div(h.Class("field"),
				h.Span(h.Class("ar-label"), g.Text("Presets")),
				ui.Row(g.Group(presets)),
			),
			ui.Status("ar-status"),
			h.Dl(h.Class("ar-facts"),
				fact("ar-ratio", "Ratio"),
				fact("ar-decimal", "Decimal ratio"),
				fact("ar-megapixels", "Megapixels"),
				fact("ar-orientation", "Orientation"),
				fact("ar-gcd", "Divided by (GCD)"),
				fact("ar-closest", "Closest standard"),
			),
			ui.Row(
				ui.CopyButton("ar-ratio", "Copy ratio"),
				ui.CopyButton("ar-decimal", "Copy decimal"),
			),
			h.Div(h.Class("ar-figure"),
				h.Canvas(h.ID("ar-canvas"), h.Class("ar-canvas"), g.Attr("width", "320"), g.Attr("height", "200"), h.Role("img"), h.Aria("label", "The shape of the frame")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("ar-css"), g.Text("CSS")),
					ui.CopyButton("ar-css", "Copy"),
				),
				h.Input(h.Type("text"), h.ID("ar-css"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false")),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Resize proportionally"),
				h.P(h.ID("ar-resize-hint"), h.Class("hint"), g.Text("Change one side and the other follows the ratio above.")),
				size("ar-new-width", "New width (px)", ""),
				size("ar-new-height", "New height (px)", ""),
				ui.Status("ar-resize-status"),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How the ratio is worked out")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Both sides are divided by their greatest common divisor, so 1920 by 1080 is exactly 16:9.")),
					h.Li(g.Text("The closest standard ratio is named when the size is within 2% of it, so 1366 by 768 reads as 16:9.")),
					h.Li(g.Text("A resized side is rounded to the nearest pixel, and the page says when it had to round.")),
					h.Li(g.Text("Everything is calculated in your browser. Nothing is sent anywhere.")),
				),
			),
		},
	)
}
