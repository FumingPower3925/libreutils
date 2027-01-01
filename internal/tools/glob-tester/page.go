package globtester

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/globtool"
)

func page() g.Node {
	return ui.Panel(
		h.Div(h.Class("toolbar"),
			ui.Row(
				ui.Field("gt-mode", "Mode",
					h.Select(h.ID("gt-mode"),
						h.Option(h.Value(globtool.ModeGlob), g.Text("Standard Glob")),
						h.Option(h.Value(globtool.ModeGitignore), g.Text(".gitignore Rules")),
					),
				),
				ui.Checkbox("gt-nocase", "Case-insensitive", false),
			),
			ui.Row(
				g.Map(globtool.Presets(), func(p globtool.Preset) g.Node {
					return ui.Button("gt-preset-"+p.ID, p.Label, "secondary", h.Data("preset", p.ID))
				}),
				ui.Button("gt-clear", "Clear", "secondary"),
			),
		),
		h.Div(h.Class("grid-2 panes"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("gt-patterns"), h.ID("gt-patterns-label"), g.Text("Glob patterns (one per line)")),
				),
				h.Textarea(h.ID("gt-patterns"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("e.g. **/*.go or {src,pkg}/**/*.{ts,tsx}")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("gt-paths"), g.Text("File paths (one per line)")),
				),
				h.Textarea(h.ID("gt-paths"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("cmd/build/main.go\nsrc/index.ts\ndist/bundle.js")),
			),
		),
		ui.Status("gt-status"),
		h.Ul(h.ID("gt-summary"), h.Class("gt-summary"), h.Aria("label", "Match summary"),
			h.Li(h.Span(h.Class("gt-stat-label"), g.Text("Total")), h.Strong(h.ID("gt-stat-total"), g.Text("0"))),
			h.Li(h.Span(h.Class("gt-stat-label"), g.Text("Matched")), h.Strong(h.ID("gt-stat-matched"), g.Text("0"))),
			h.Li(h.Span(h.Class("gt-stat-label"), g.Text("Ignored / Excluded")), h.Strong(h.ID("gt-stat-ignored"), g.Text("0"))),
			h.Li(h.Span(h.Class("gt-stat-label"), g.Text("Re-included")), h.Strong(h.ID("gt-stat-reincluded"), g.Text("0"))),
			h.Li(h.Span(h.Class("gt-stat-label"), g.Text("Unmatched")), h.Strong(h.ID("gt-stat-unmatched"), g.Text("0"))),
		),
		ui.Table("Glob pattern evaluation results", "gt-results", "Path", "Status", "Rule explanation"),
	)
}
