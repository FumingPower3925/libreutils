// Package ui holds the building blocks tool pages are made of, so that every
// tool gets the same markup, and with it the same accessibility behaviour,
// for the same kind of control.
//
// Nothing here writes a style attribute or an inline script: the site is
// served under a content security policy that allows neither.
package ui

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"
)

// Hidden is the boolean hidden attribute. Scripts show and hide elements by
// toggling it, never through a style.
func Hidden() g.Node {
	return g.Attr("hidden")
}

// Panel is a bordered section of a tool's workspace.
func Panel(children ...g.Node) g.Node {
	return h.Section(h.Class("panel"), g.Group(children))
}

// Label is the small heading that names a panel or a part of one.
func Label(text string, attrs ...g.Node) g.Node {
	return h.H2(h.Class("panel-label"), g.Group(attrs), g.Text(text))
}

// Bench lays a tool out as a workbench: the main work area, and beside it
// on wide screens (below it on narrow ones) a side column for settings or
// reference notes.
func Bench(main, side g.Node) g.Node {
	return h.Div(h.Class("bench"),
		h.Div(h.Class("bench-main"), main),
		h.Aside(h.Class("bench-side"), side),
	)
}

// Glyph is a line icon on a 24 unit grid, drawn by one path. It is
// decoration: assistive technology skips it, and its colour and stroke come
// from the style sheet.
func Glyph(class, path string) g.Node {
	return h.SVG(h.Class(class), g.Attr("viewBox", "0 0 24 24"), h.Aria("hidden", "true"), g.Attr("focusable", "false"),
		g.El("path", g.Attr("d", path)),
	)
}

// Spec is a list of terms and values, such as the limits of a tool.
func Spec(pairs ...[2]string) g.Node {
	items := make([]g.Node, 0, 2*len(pairs))
	for _, pair := range pairs {
		items = append(items, h.Div(h.Dt(g.Text(pair[0])), h.Dd(g.Text(pair[1]))))
	}
	return h.Dl(h.Class("spec"), g.Group(items))
}

// Field pairs a label with the control it names.
func Field(forID, label string, control ...g.Node) g.Node {
	return h.Div(h.Class("field"), h.Label(h.For(forID), g.Text(label)), g.Group(control))
}

// Hint is a line of secondary text.
func Hint(children ...g.Node) g.Node {
	return h.P(h.Class("hint"), g.Group(children))
}

// Row lays its children out side by side, wrapping on narrow screens.
func Row(children ...g.Node) g.Node {
	return h.Div(h.Class("row"), g.Group(children))
}

// Status is where a tool reports progress, results and errors. It holds two
// live regions that are always rendered, so that assistive technology has
// registered them before the first message arrives: a polite one for progress
// and results, and an assertive one for errors. Scripts fill it through
// lu.setStatus.
func Status(id string) g.Node {
	return h.Div(h.ID(id), h.Class("status-area"),
		h.P(h.Class("status"), h.Role("status")),
		h.P(h.Class("status status-error"), h.Role("alert")),
	)
}

// Button is a push button. Variant is "primary" or "secondary".
func Button(id, label, variant string, attrs ...g.Node) g.Node {
	return h.Button(h.Type("button"), g.If(id != "", h.ID(id)), h.Class("btn btn-"+variant), g.Group(attrs), g.Text(label))
}

// CopyButton copies the value or text of the element with the given id.
func CopyButton(targetID, label string) g.Node {
	return h.Button(h.Type("button"), h.Class("btn btn-secondary"), h.Data("copy-target", targetID), g.Text(label))
}

// Checkbox is a labelled checkbox.
func Checkbox(id, label string, checked bool, attrs ...g.Node) g.Node {
	return h.Label(h.Class("checkbox-row"),
		h.Input(h.Type("checkbox"), h.ID(id), g.If(checked, h.Checked()), g.Group(attrs)),
		h.Span(g.Text(label)),
	)
}

// dropGlyph is a tray with an arrow into it.
const dropGlyph = "M12 3.5v10.5M7.5 9.5 12 14l4.5-4.5M4 14.5v5.5h16v-5.5"

// Dropzone is an area that takes files by drag and drop, by click and from
// the keyboard. The file input inside it stays out of the tab order; the zone
// itself is the control. Scripts wire it up with lu.bindDropzone, which also
// names what was chosen last in the empty line at its foot.
func Dropzone(id, inputID, title, hint string, inputAttrs ...g.Node) g.Node {
	return h.Div(h.ID(id), h.Class("dropzone"), h.Role("button"), h.TabIndex("0"),
		g.If(hint != "", h.Aria("describedby", id+"-hint")),
		Glyph("dropzone-icon", dropGlyph),
		h.P(h.Class("dropzone-title"), g.Text(title)),
		g.If(hint != "", h.P(h.ID(id+"-hint"), h.Class("hint"), g.Text(hint))),
		h.P(h.Class("dropzone-file"), Hidden()),
		h.Input(h.Type("file"), h.ID(inputID), Hidden(), h.TabIndex("-1"), g.Group(inputAttrs)),
	)
}

// Tab is one tab of a Tabs group. ID names the panel.
type Tab struct {
	ID    string
	Label string
	Panel g.Node
}

// Tabs renders a tab list followed by its panels. Each tab controls its panel
// and each panel is labelled by its tab; the first tab starts selected.
// Scripts wire the group up with lu.bindTabs.
func Tabs(label string, tabs ...Tab) g.Node {
	buttons := make([]g.Node, 0, len(tabs))
	panels := make([]g.Node, 0, len(tabs))
	for i, tab := range tabs {
		selected, tabIndex := "false", "-1"
		if i == 0 {
			selected, tabIndex = "true", "0"
		}
		buttons = append(buttons, h.Button(h.Type("button"), h.ID(tab.ID+"-tab"), h.Class("tab-btn"), h.Role("tab"),
			h.Aria("selected", selected), h.Aria("controls", tab.ID), h.TabIndex(tabIndex), g.Text(tab.Label)))
		panels = append(panels, h.Div(h.ID(tab.ID), h.Class("tab-panel"), h.Role("tabpanel"), h.Aria("labelledby", tab.ID+"-tab"),
			g.If(i != 0, Hidden()), tab.Panel))
	}
	return h.Div(h.Class("tab-group"),
		h.Div(h.Class("tabs"), h.Role("tablist"), h.Aria("label", label), g.Group(buttons)),
		g.Group(panels),
	)
}

// Table is a data table that scrolls sideways inside its own box on narrow
// screens. Its body starts empty; scripts fill it.
func Table(caption, bodyID string, headers ...string) g.Node {
	cells := make([]g.Node, 0, len(headers))
	for _, header := range headers {
		cells = append(cells, h.Th(h.Scope("col"), g.Text(header)))
	}
	return h.Div(h.Class("table-wrap"),
		h.Table(h.Class("data-table"),
			h.Caption(h.Class("sr-only"), g.Text(caption)),
			h.THead(h.Tr(g.Group(cells))),
			h.TBody(h.ID(bodyID)),
		),
	)
}
