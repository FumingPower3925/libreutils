package cssunits

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/cssunit"
)

// unitID is the part of an element id that stands for a unit.
func unitID(unit string) string {
	if unit == "%" {
		return "percent"
	}
	return unit
}

// number is a text field for a decimal number.
func number(id, label, value string) g.Node {
	return ui.Field(id, label,
		h.Input(h.Type("text"), h.ID(id), h.Class("mono"), h.Value(value), g.Attr("inputmode", "decimal"), h.AutoComplete("off"), h.SpellCheck("false")),
	)
}

func resultRows() g.Node {
	rows := make([]g.Node, len(cssunit.Units))
	for i, unit := range cssunit.Units {
		id := "cu-out-" + unitID(unit)
		rows[i] = h.Tr(h.ID("cu-row-"+unitID(unit)), h.Data("unit", unit),
			h.Th(h.Scope("row"), h.Class("mono"), g.Text(unit)),
			h.Td(h.ID(id), h.Class("mono"), g.Text("–")),
			h.Td(h.Class("cu-actions"), ui.CopyButton(id, "Copy")),
		)
	}
	return h.Div(h.Class("table-wrap"),
		h.Table(h.Class("data-table"),
			h.Caption(h.Class("sr-only"), g.Text("The value in every unit")),
			h.THead(h.Tr(h.Th(h.Scope("col"), g.Text("Unit")), h.Th(h.Scope("col"), g.Text("Value")), h.Th(h.Scope("col"), h.Class("sr-only"), g.Text("Copy")))),
			h.TBody(h.ID("cu-results"), g.Group(rows)),
		),
	)
}

func convertPanel() g.Node {
	options := make([]g.Node, len(cssunit.Units))
	for i, unit := range cssunit.Units {
		options[i] = h.Option(h.Value(unit), g.If(unit == "px", h.Selected()), g.Text(unit))
	}
	return g.Group{
		h.Div(h.Class("cu-input"),
			number("cu-value", "Value", "16"),
			ui.Field("cu-unit", "Unit", h.Select(h.ID("cu-unit"), g.Group(options))),
		),
		ui.Status("cu-status"),
		resultRows(),
		h.P(h.ID("cu-note"), h.Class("hint")),
	}
}

func clampPanel() g.Node {
	return g.Group{
		h.Div(h.Class("cu-clamp-fields"),
			number("cu-cmin", "Minimum font size (px)", "16"),
			number("cu-cmax", "Maximum font size (px)", "24"),
			number("cu-cvmin", "Minimum viewport width (px)", "320"),
			number("cu-cvmax", "Maximum viewport width (px)", "1280"),
		),
		ui.Status("cu-clamp-status"),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("cu-clamp-value"), g.Text("clamp() value")),
				ui.CopyButton("cu-clamp-value", "Copy"),
			),
			h.Input(h.Type("text"), h.ID("cu-clamp-value"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false")),
		),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("cu-clamp-rule"), g.Text("CSS declaration")),
				ui.CopyButton("cu-clamp-rule", "Copy"),
			),
			h.Input(h.Type("text"), h.ID("cu-clamp-rule"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false")),
		),
		ui.Label("Size at a viewport width"),
		ui.Table("The font size the rule gives at common viewport widths", "cu-clamp-body", "Viewport", "Font size"),
	}
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("What to calculate",
				ui.Tab{ID: "cu-tab-convert", Label: "Convert", Panel: convertPanel()},
				ui.Tab{ID: "cu-tab-clamp", Label: "Fluid clamp()", Panel: clampPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Context"),
				ui.Hint(g.Text("Relative and physical units depend on where they are used. Every size is in CSS pixels.")),
				number("cu-root", "Root font size (px)", "16"),
				number("cu-parent", "Parent font size (px)", "16"),
				number("cu-vw", "Viewport width (px)", "1440"),
				number("cu-vh", "Viewport height (px)", "900"),
				number("cu-dpi", "DPI (pixels per inch)", "96"),
				ui.Row(ui.Button("cu-reset", "Reset context", "quiet")),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How units are converted")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("rem is the root font size. em and % are the parent font size, as they are for a font size.")),
					h.Li(g.Text("vw, vh, vmin and vmax are a hundredth of the viewport width, height, smaller side and larger side.")),
					h.Li(g.Text("in, cm, mm, pt and pc follow the DPI: 1in is that many pixels, 1pt is 1/72in and 1pc is 12pt.")),
					h.Li(g.Text("Everything is calculated in your browser. Nothing is sent anywhere.")),
				),
			),
		},
	)
}
