package htmljsxtool

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/htmljsx"
)

func page() g.Node {
	return ui.Panel(
		h.Div(h.Class("toolbar"),
			ui.Row(
				ui.Field("hj-direction", "Direction",
					h.Select(h.ID("hj-direction"),
						h.Option(h.Value(htmljsx.DirHTMLToJSX), g.Text("HTML to JSX")),
						h.Option(h.Value(htmljsx.DirJSXToHTML), g.Text("JSX to HTML")),
					),
				),
				ui.Checkbox("hj-wrap", "Wrap in React component", false),
				ui.Field("hj-component-name", "Component name",
					h.Input(h.Type("text"), h.ID("hj-component-name"), h.Class("mono"), h.Value("Component"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
			),
			ui.Row(
				ui.Button("hj-swap", "Swap", "secondary"),
				ui.Button("hj-sample", "Load sample", "secondary"),
				ui.Button("hj-clear", "Clear", "secondary"),
			),
		),
		ui.Status("hj-status"),
		h.Div(h.Class("grid-2 panes"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("hj-input"), h.ID("hj-input-label"), g.Text("HTML input")),
					h.Span(h.ID("hj-input-size"), h.Class("pane-size"), g.Text("0 B")),
				),
				h.Textarea(h.ID("hj-input"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("Paste HTML or JSX here, or choose Load sample")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("hj-output"), h.ID("hj-output-label"), g.Text("JSX output")),
					h.Span(h.Class("pane-tools"),
						h.Span(h.ID("hj-output-size"), h.Class("pane-size"), g.Text("0 B")),
						ui.CopyButton("hj-output", "Copy output"),
					),
				),
				h.Textarea(h.ID("hj-output"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false"),
					h.Placeholder("Converted markup appears here")),
			),
		),
	)
}
