package csseffects

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func shadowPanel() g.Node {
	return g.Group{
		h.Div(h.Class("fx-stage-wrap"),
			h.Canvas(h.ID("fx-shadow-canvas"), h.Class("fx-canvas"), g.Attr("width", "640"), g.Attr("height", "280"),
				h.Aria("label", "Live multi-layer box-shadow preview")),
		),
		ui.Row(
			ui.Button("fx-shadow-add", "Add layer", "primary"),
			ui.Button("fx-shadow-surface", "Toggle dark backdrop", "secondary"),
			ui.Button("fx-shadow-preset-soft", "Soft Card", "secondary", h.Data("fx-shadow-preset", "soft")),
			ui.Button("fx-shadow-preset-modal", "Floating Modal", "secondary", h.Data("fx-shadow-preset", "modal")),
			ui.Button("fx-shadow-preset-brutal", "Hard Brutalist", "secondary", h.Data("fx-shadow-preset", "brutal")),
			ui.Button("fx-shadow-preset-inset", "Inset Well", "secondary", h.Data("fx-shadow-preset", "inset")),
		),
		ui.Status("fx-shadow-status"),

		ui.Label("Shadow layers"),
		h.Div(h.ID("fx-shadow-layers"), h.Class("fx-list")),

		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("fx-shadow-css"), g.Text("CSS declaration")),
				ui.CopyButton("fx-shadow-css", "Copy CSS"),
			),
			h.Textarea(h.ID("fx-shadow-css"), h.Class("mono"), h.ReadOnly(), h.Rows("5"), h.SpellCheck("false")),
		),
	}
}

func gradientPanel() g.Node {
	return g.Group{
		h.Div(h.Class("fx-stage-wrap"),
			h.Canvas(h.ID("fx-grad-canvas"), h.Class("fx-canvas"), g.Attr("width", "640"), g.Attr("height", "260"),
				h.Aria("label", "Live CSS gradient preview")),
		),
		h.Div(h.Class("grid-2 fx-grad-controls"),
			ui.Field("fx-grad-kind", "Gradient type",
				h.Select(h.ID("fx-grad-kind"),
					h.Option(h.Value("linear"), h.Selected(), g.Text("Linear (linear-gradient)")),
					h.Option(h.Value("radial"), g.Text("Radial (radial-gradient)")),
					h.Option(h.Value("conic"), g.Text("Conic (conic-gradient)")),
				),
			),
			h.Div(h.ID("fx-grad-angle-wrap"), h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("fx-grad-angle"), g.Text("Angle")),
					h.Span(h.ID("fx-grad-angle-val"), h.Class("mono fx-angle-val"), g.Text("135deg")),
				),
				h.Input(h.Type("range"), h.ID("fx-grad-angle"), h.Min("0"), h.Max("360"), h.Value("135")),
			),
		),
		ui.Row(
			ui.Button("fx-grad-add", "Add stop", "primary"),
			ui.Button("fx-grad-reverse", "Reverse stops", "secondary"),
			ui.Button("fx-grad-preset-sunset", "Sunset", "secondary", h.Data("fx-grad-preset", "sunset")),
			ui.Button("fx-grad-preset-ocean", "Ocean", "secondary", h.Data("fx-grad-preset", "ocean")),
			ui.Button("fx-grad-preset-paper", "Paper", "secondary", h.Data("fx-grad-preset", "paper")),
			ui.Button("fx-grad-preset-conic", "Spectrum", "secondary", h.Data("fx-grad-preset", "conic")),
		),
		ui.Status("fx-grad-status"),

		ui.Label("Color stops"),
		h.Div(h.ID("fx-grad-stops"), h.Class("fx-list")),

		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("fx-grad-css"), g.Text("CSS declaration (with fallback)")),
				ui.CopyButton("fx-grad-css", "Copy CSS"),
			),
			h.Textarea(h.ID("fx-grad-css"), h.Class("mono"), h.ReadOnly(), h.Rows("4"), h.SpellCheck("false")),
		),
	}
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("CSS effect builder",
				ui.Tab{ID: "fx-tab-shadow", Label: "Box Shadow", Panel: shadowPanel()},
				ui.Tab{ID: "fx-tab-gradient", Label: "CSS Gradient", Panel: gradientPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Effect reference"),
				ui.Spec(
					[2]string{"Box shadow", "Multi-layer offset, blur, spread, alpha & inset"},
					[2]string{"Gradients", "linear-gradient, radial-gradient, conic-gradient"},
					[2]string{"Preview", "Rendered directly on HTML5 2D Canvas"},
					[2]string{"Fallback", "Includes solid background-color fallback"},
					[2]string{"CSP", "Zero inline styles; 100% offline"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("Layering shadows and CSS gradient angles")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Natural elevation combines a tight contact shadow with a wider ambient shadow at lower opacity.")),
					h.Li(g.Text("CSS linear-gradient angles start at 0deg pointing upwards (bottom to top) and rotate clockwise: 90deg runs left to right, 135deg runs top-left to bottom-right.")),
					h.Li(g.Text("Gradient declarations emit a solid background-color from the first stop before background-image as a safe fallback.")),
				),
			),
		},
	)
}
