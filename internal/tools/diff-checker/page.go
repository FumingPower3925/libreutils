package diffchecker

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return g.Group([]g.Node{
		ui.Panel(
			h.Div(h.Class("toolbar"),
				h.Div(h.Class("tabs diff-view-switch"), h.Role("group"), h.Aria("label", "Diff view mode"),
					h.Button(h.Type("button"), h.ID("dc-view-split"), h.Class("tab-btn"), h.Aria("pressed", "true"), g.Text("Side-by-side")),
					h.Button(h.Type("button"), h.ID("dc-view-unified"), h.Class("tab-btn"), h.Aria("pressed", "false"), g.Text("Unified")),
				),
				ui.Row(
					ui.Button("dc-swap", "Swap", "secondary"),
					ui.Button("dc-sample", "Load sample", "secondary"),
					ui.Button("dc-clear", "Clear", "secondary"),
				),
			),
			h.Div(h.Class("grid-2 panes"),
				h.Div(h.ID("dc-original-pane"), h.Class("field diff-pane"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("dc-original"), g.Text("Original")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("dc-original-file-tag"), h.Class("diff-file-tag"), ui.Hidden()),
							h.Span(h.ID("dc-original-meta"), h.Class("pane-size"), g.Text("0 lines")),
							ui.Button("dc-original-load", "Load file", "secondary"),
						),
					),
					h.Input(h.Type("file"), h.ID("dc-original-file"), ui.Hidden(), h.TabIndex("-1")),
					h.Textarea(h.ID("dc-original"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("Paste original text or drop a file here")),
				),
				h.Div(h.ID("dc-modified-pane"), h.Class("field diff-pane"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("dc-modified"), g.Text("Modified")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("dc-modified-file-tag"), h.Class("diff-file-tag"), ui.Hidden()),
							h.Span(h.ID("dc-modified-meta"), h.Class("pane-size"), g.Text("0 lines")),
							ui.Button("dc-modified-load", "Load file", "secondary"),
						),
					),
					h.Input(h.Type("file"), h.ID("dc-modified-file"), ui.Hidden(), h.TabIndex("-1")),
					h.Textarea(h.ID("dc-modified"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("Paste modified text or drop a file here")),
				),
			),
			h.Div(h.Class("diff-options"),
				ui.Checkbox("dc-ignore-ws", "Ignore whitespace", false),
				ui.Checkbox("dc-ignore-case", "Ignore case", false),
				ui.Checkbox("dc-show-unchanged", "Show unchanged lines", true),
			),
			ui.Status("dc-status"),
		),
		ui.Panel(
			h.Div(h.Class("panel-head diff-head"),
				h.Div(h.Class("diff-head-left"),
					ui.Label("Comparison"),
					h.Div(h.ID("dc-summary"), h.Class("diff-summary"), h.Aria("live", "polite")),
				),
				h.Div(h.Class("diff-actions"),
					ui.Button("dc-copy-patch", "Copy unified diff", "secondary", h.Disabled()),
					ui.Button("dc-download-patch", "Download .patch", "secondary", h.Disabled()),
				),
			),
			h.Div(h.ID("dc-output"), h.Class("diff-output")),
		),
	})
}
