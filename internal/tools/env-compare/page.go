package envcompare

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return g.Group([]g.Node{
		ui.Panel(
			h.Div(h.Class("toolbar"),
				ui.Row(
					ui.Button("ec-sample", "Load sample", "secondary"),
					ui.Button("ec-swap", "Swap sides", "secondary"),
					ui.Button("ec-clear", "Clear", "secondary"),
				),
				h.Div(h.Class("ec-options"),
					ui.Checkbox("ec-mask", "Mask secret values", true),
					ui.Checkbox("ec-sort", "Sort keys A-Z", false),
					ui.Checkbox("ec-export-values", "Include left values in template", false),
				),
			),
			h.Div(h.Class("grid-2 panes"),
				h.Div(h.ID("ec-left-pane"), h.Class("field ec-pane"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("ec-left"), g.Text("Left .env (baseline / .env.example)")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("ec-left-file-tag"), h.Class("ec-file-tag"), ui.Hidden()),
							h.Span(h.ID("ec-left-meta"), h.Class("pane-size"), g.Text("0 keys")),
							ui.Button("ec-left-load", "Load file", "secondary"),
						),
					),
					h.Input(h.Type("file"), h.ID("ec-left-file"), ui.Hidden(), h.TabIndex("-1")),
					h.Textarea(h.ID("ec-left"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("Paste .env.example or drop a .env file here")),
				),
				h.Div(h.ID("ec-right-pane"), h.Class("field ec-pane"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("ec-right"), g.Text("Right .env (target / .env.local)")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("ec-right-file-tag"), h.Class("ec-file-tag"), ui.Hidden()),
							h.Span(h.ID("ec-right-meta"), h.Class("pane-size"), g.Text("0 keys")),
							ui.Button("ec-right-load", "Load file", "secondary"),
						),
					),
					h.Input(h.Type("file"), h.ID("ec-right-file"), ui.Hidden(), h.TabIndex("-1")),
					h.Textarea(h.ID("ec-right"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("Paste .env.local or drop a .env file here")),
				),
			),
			ui.Status("ec-status"),
		),
		ui.Panel(
			h.Div(h.ID("ec-issues-panel"), h.Class("ec-issues"), ui.Hidden(),
				ui.Label("Parser diagnostics & duplicate warnings"),
				h.Ul(h.ID("ec-issues-list"), h.Class("ec-issues-list")),
			),
			h.Div(h.Class("panel-head ec-head"),
				h.Div(h.Class("ec-head-left"),
					ui.Label("Comparison"),
					h.Div(h.ID("ec-filters"), h.Class("ec-filters"), h.Role("group"), h.Aria("label", "Filter keys by status"),
						h.Button(h.Type("button"), h.Class("ec-filter-btn"), h.Data("env-filter", "all"), h.Aria("pressed", "true"), g.Text("All (0)")),
						h.Button(h.Type("button"), h.Class("ec-filter-btn"), h.Data("env-filter", "missing"), h.Aria("pressed", "false"), g.Text("Missing (0)")),
						h.Button(h.Type("button"), h.Class("ec-filter-btn"), h.Data("env-filter", "extra"), h.Aria("pressed", "false"), g.Text("Extra (0)")),
						h.Button(h.Type("button"), h.Class("ec-filter-btn"), h.Data("env-filter", "changed"), h.Aria("pressed", "false"), g.Text("Changed (0)")),
						h.Button(h.Type("button"), h.Class("ec-filter-btn"), h.Data("env-filter", "unchanged"), h.Aria("pressed", "false"), g.Text("Unchanged (0)")),
					),
				),
				h.Div(h.Class("ec-actions"),
					ui.Button("ec-copy-missing", "Copy missing .env", "secondary", h.Disabled()),
					ui.Button("ec-download-missing", "Download missing .env", "secondary", h.Disabled()),
				),
			),
			h.Div(h.ID("ec-output"), h.Class("ec-output")),
		),
	})
}
