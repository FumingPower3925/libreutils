package asciiarttool

import (
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/asciiart"
)

func page() g.Node {
	return ui.Tabs("ASCII Art mode",
		ui.Tab{ID: "aa-tab-banner", Label: "Banner / Big Text", Panel: bannerPanel()},
		ui.Tab{ID: "aa-tab-box", Label: "Box Drawing & Tree", Panel: boxTreePanel()},
	)
}

func bannerPanel() g.Node {
	main := ui.Panel(
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("aa-banner-input"), g.Text("Banner text")),
				h.Span(h.Class("pane-tools"),
					ui.Button("aa-banner-sample", "Sample", "secondary"),
					ui.Button("aa-banner-clear", "Clear", "secondary"),
				),
			),
			h.Textarea(h.ID("aa-banner-input"), h.Class("mono aa-textarea"), h.Rows("2"), h.SpellCheck("false"),
				h.Placeholder("Type ASCII text (letters, digits, punctuation)…"),
				g.Text("LIBRE"),
			),
		),
		ui.Status("aa-banner-status"),
		h.Div(h.Class("aa-output-head"),
			ui.Label("Preview"),
			h.P(h.ID("aa-banner-meta"), h.Class("aa-meta mono"), g.Text("–")),
		),
		h.Pre(h.ID("aa-banner-output"), h.Class("aa-preview mono"), h.TabIndex("0"), h.Aria("label", "Rendered ASCII banner")),
		ui.Row(
			ui.CopyButton("aa-banner-output", "Copy output"),
			ui.Button("aa-banner-download", "Download .txt", "secondary"),
		),
	)

	side := ui.Panel(
		ui.Label("Banner settings"),
		ui.Field("aa-font", "Font",
			h.Select(h.ID("aa-font"), g.Map(asciiart.Fonts(), func(opt asciiart.Option) g.Node {
				return h.Option(h.Value(opt.ID), g.Text(opt.Label))
			})),
		),
		ui.Field("aa-comment", "Comment wrapper",
			h.Select(h.ID("aa-comment"), g.Map(asciiart.CommentStyles(), func(opt asciiart.Option) g.Node {
				return h.Option(h.Value(opt.ID), g.Text(opt.Label))
			})),
		),
		ui.Hint(g.Text("Supports printable ASCII A–Z, 0–9 and punctuation. Non-ASCII characters trigger a warning and render as \"?\".")),
	)

	return ui.Bench(main, side)
}

func boxTreePanel() g.Node {
	main := ui.Panel(
		h.Div(h.Class("aa-mode-bar"), h.Role("group"), h.Aria("label", "Box or tree mode"),
			h.Button(h.Type("button"), h.ID("aa-mode-box"), h.Class("btn btn-quiet aa-mode-btn"),
				h.Data("aa-mode", "box"), h.Aria("pressed", "true"), g.Text("Box Drawing")),
			h.Button(h.Type("button"), h.ID("aa-mode-tree"), h.Class("btn btn-quiet aa-mode-btn"),
				h.Data("aa-mode", "tree"), h.Aria("pressed", "false"), g.Text("Directory Tree")),
		),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("aa-box-input"), h.ID("aa-box-input-label"), g.Text("Text to frame")),
				h.Span(h.Class("pane-tools"),
					ui.Button("aa-box-sample", "Sample", "secondary"),
					ui.Button("aa-box-clear", "Clear", "secondary"),
				),
			),
			h.Textarea(h.ID("aa-box-input"), h.Class("mono aa-textarea"), h.Rows("6"), h.SpellCheck("false"),
				h.Placeholder("Enter lines to wrap in a box or indented lines for a tree…"),
				g.Text("LibreUtils v0.6.0\nOffline, local-first tools\nZero external requests"),
			),
		),
		ui.Status("aa-box-status"),
		h.Div(h.Class("aa-output-head"),
			ui.Label("Preview"),
			h.P(h.ID("aa-box-meta"), h.Class("aa-meta mono"), g.Text("–")),
		),
		h.Pre(h.ID("aa-box-output"), h.Class("aa-preview mono"), h.TabIndex("0"), h.Aria("label", "Rendered box or directory tree")),
		ui.Row(
			ui.CopyButton("aa-box-output", "Copy output"),
			ui.Button("aa-box-download", "Download .txt", "secondary"),
		),
	)

	side := ui.Panel(
		ui.Label("Layout settings"),
		h.Div(h.ID("aa-box-settings"),
			ui.Field("aa-box-style", "Border style",
				h.Select(h.ID("aa-box-style"), g.Map(asciiart.BoxStyles(), func(opt asciiart.Option) g.Node {
					return h.Option(h.Value(opt.ID), g.Text(opt.Label))
				})),
			),
			ui.Field("aa-box-align", "Alignment",
				h.Select(h.ID("aa-box-align"), g.Map(asciiart.Alignments(), func(opt asciiart.Option) g.Node {
					return h.Option(h.Value(opt.ID), g.Text(opt.Label))
				})),
			),
			ui.Field("aa-box-title", "Top border title (optional)",
				h.Input(h.Type("text"), h.ID("aa-box-title"), h.AutoComplete("off"), h.Placeholder("e.g. Status")),
			),
			h.Div(h.Class("aa-pad-grid"),
				ui.Field("aa-box-pad", "Horizontal padding",
					h.Input(h.Type("number"), h.ID("aa-box-pad"), h.Class("mono"),
						h.Min(strconv.Itoa(asciiart.MinPadding)), h.Max(strconv.Itoa(asciiart.MaxPadding)), h.Value("1")),
				),
				ui.Field("aa-box-vpad", "Vertical padding",
					h.Input(h.Type("number"), h.ID("aa-box-vpad"), h.Class("mono"),
						h.Min("0"), h.Max(strconv.Itoa(asciiart.MaxVPadding)), h.Value("0")),
				),
			),
		),
		h.Div(h.ID("aa-tree-settings"), ui.Hidden(),
			ui.Field("aa-tree-style", "Branch style",
				h.Select(h.ID("aa-tree-style"), g.Map(asciiart.TreeStyles(), func(opt asciiart.Option) g.Node {
					return h.Option(h.Value(opt.ID), g.Text(opt.Label))
				})),
			),
			ui.Hint(g.Text("Indent child lines with spaces or tabs. Tabs count as two spaces.")),
		),
	)

	return ui.Bench(main, side)
}
