package textencoder

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/textencode"
)

// modeLabels names every mode of the engine for the format menu.
var modeLabels = map[string]string{
	textencode.ModeBase64:       "Base64",
	textencode.ModeBase64URL:    "Base64URL (URL-safe, no padding)",
	textencode.ModeURL:          "URL (a whole address)",
	textencode.ModeURLComponent: "URL component (one value inside an address)",
	textencode.ModeHTML:         "HTML entities",
	textencode.ModeUnicode:      `Unicode escapes (\uXXXX)`,
	textencode.ModeHex:          "Hexadecimal",
	textencode.ModeBinary:       "Binary",
}

func page() g.Node {
	return ui.Panel(
		h.Div(h.Class("toolbar"),
			ui.Field("te-mode", "Format",
				h.Select(h.ID("te-mode"), g.Map(textencode.Modes(), func(mode string) g.Node {
					return h.Option(h.Value(mode), g.Text(modeLabels[mode]))
				})),
			),
			ui.Row(
				ui.Button("te-encode", "Encode", "primary"),
				ui.Button("te-decode", "Decode", "secondary"),
				ui.Button("te-swap", "Swap", "secondary"),
				ui.Button("te-clear", "Clear", "secondary"),
			),
		),
		h.Div(h.Class("grid-2 panes"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("te-input"), g.Text("Input")),
					h.Span(h.ID("te-input-size"), h.Class("pane-size"), g.Text("0 chars · 0 B")),
				),
				h.Textarea(h.ID("te-input"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("Text to encode or decode")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("te-output"), g.Text("Output")),
					h.Span(h.Class("pane-tools"),
						h.Span(h.ID("te-output-size"), h.Class("pane-size"), g.Text("0 chars · 0 B")),
						ui.CopyButton("te-output", "Copy output"),
					),
				),
				h.Textarea(h.ID("te-output"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false"),
					h.Placeholder("The result appears here")),
			),
		),
		ui.Status("te-status"),
	)
}
