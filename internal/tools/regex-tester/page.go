package regextester

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/regextool"
)

func stat(id, label string) g.Node {
	return h.Li(h.Span(h.Class("rx-stat-label"), g.Text(label)), h.Strong(h.ID("rx-stat-"+id), g.Text("–")))
}

func refSection(title string, items [][2]string) g.Node {
	rows := make([]g.Node, 0, len(items))
	for _, item := range items {
		rows = append(rows, h.Div(h.Dt(h.Code(g.Text(item[0]))), h.Dd(g.Text(item[1]))))
	}
	return h.Div(h.Class("rx-ref-group"),
		h.H3(g.Text(title)),
		h.Dl(h.Class("rx-ref-list"), g.Group(rows)),
	)
}

func page() g.Node {
	flags := regextool.SupportedFlags()
	samples := regextool.Samples()

	flagButtons := make([]g.Node, 0, len(flags))
	for _, f := range flags {
		pressed := "false"
		if f.Flag == "g" {
			pressed = "true"
		}
		flagButtons = append(flagButtons, h.Button(
			h.Type("button"),
			h.ID("rx-flag-"+f.Flag),
			h.Class("rx-flag-btn"),
			h.Data("flag", f.Flag),
			h.Aria("pressed", pressed),
			h.Aria("label", f.Label+" flag ("+f.Flag+")"),
			h.Title(f.Label+" ("+f.Flag+"): "+f.Description),
			g.Text(f.Flag),
		))
	}

	return g.Group{
		ui.Panel(
			h.Div(h.Class("toolbar"),
				ui.Field("rx-preset", "Sample",
					h.Select(h.ID("rx-preset"), g.Map(samples, func(s regextool.Sample) g.Node {
						return h.Option(h.Value(s.ID), g.Text(s.Label))
					})),
				),
				ui.Row(
					ui.Button("rx-sample", "Load sample", "secondary"),
					ui.Button("rx-copy-pattern", "Copy pattern", "secondary"),
					ui.Button("rx-clear", "Clear", "secondary"),
				),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("rx-pattern"), g.Text("Regular expression")),
					h.Span(h.ID("rx-flags-readout"), h.Class("pane-size"), g.Text("Flags: g")),
				),
				h.Div(h.Class("rx-pattern-bar"),
					h.Div(h.Class("rx-pattern-wrap"),
						h.Span(h.Class("rx-delim"), h.Aria("hidden", "true"), g.Text("/")),
						h.Input(
							h.Type("text"),
							h.ID("rx-pattern"),
							h.Class("mono rx-pattern-input"),
							h.AutoComplete("off"),
							h.SpellCheck("false"),
							h.Placeholder("Enter a regex pattern, e.g. (?<year>\\d{4})-(\\d{2})-(\\d{2})"),
						),
						h.Span(h.Class("rx-delim"), h.Aria("hidden", "true"), g.Text("/")),
					),
					h.Div(h.Class("rx-flags"), h.Role("group"), h.Aria("label", "Regex flags"), g.Group(flagButtons)),
				),
			),
			h.Ul(h.ID("rx-stats"), h.Class("rx-stats"), h.Aria("label", "Match summary"),
				h.Li(h.Span(h.ID("rx-validity"), h.Class("rx-pill"), h.Data("state", "empty"), g.Text("Empty"))),
				stat("matches", "Matches"),
				stat("groups", "Groups"),
				stat("flags", "Flags"),
			),
			ui.Status("rx-status"),
			h.Pre(h.ID("rx-snippet"), h.Class("rx-snippet"), ui.Hidden()),
			h.Div(h.Class("grid-2 panes rx-panes"),
				h.Div(h.Class("rx-left"),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("rx-input"), g.Text("Test string")),
							h.Span(h.ID("rx-input-size"), h.Class("pane-size"), g.Text("0 lines · 0 B")),
						),
						h.Textarea(
							h.ID("rx-input"),
							h.Class("mono rx-textarea"),
							h.SpellCheck("false"),
							h.AutoComplete("off"),
							h.Placeholder("Paste or type text to test against the pattern, or load a sample"),
						),
					),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Span(h.Class("field-title"), g.Text("Highlighted matches")),
							h.Span(h.ID("rx-highlight-note"), h.Class("pane-size"), g.Text("0 matches")),
						),
						h.Div(
							h.ID("rx-highlight"),
							h.Class("rx-highlight"),
							h.Role("region"),
							h.Aria("label", "Highlighted matches"),
							h.TabIndex("0"),
						),
					),
				),
				h.Div(h.Class("rx-right"),
					ui.Tabs("Regex output",
						ui.Tab{
							ID:    "rx-tab-matches",
							Label: "Matches",
							Panel: g.Group{
								h.Div(h.Class("rx-matches-head"),
									h.Span(h.ID("rx-matches-summary"), h.Class("pane-size"), g.Text("No matches")),
									ui.Button("rx-copy-matches", "Copy all matches", "secondary", h.Disabled()),
								),
								h.Div(
									h.ID("rx-matches"),
									h.Class("rx-matches"),
									h.Role("region"),
									h.Aria("label", "Match details"),
									h.TabIndex("0"),
								),
							},
						},
						ui.Tab{
							ID:    "rx-tab-replace",
							Label: "Replace",
							Panel: g.Group{
								ui.Field("rx-replace", "Replacement template",
									h.Input(
										h.Type("text"),
										h.ID("rx-replace"),
										h.Class("mono"),
										h.AutoComplete("off"),
										h.SpellCheck("false"),
										h.Placeholder("e.g. $<day>/$<month>/$<year> or [$1]"),
									),
								),
								ui.Hint(
									g.Text("Use "), h.Code(g.Text("$&")), g.Text(" for the full match, "),
									h.Code(g.Text("$1")), g.Text(" for numbered groups, "),
									h.Code(g.Text("$<name>")), g.Text(" for named groups, and "),
									h.Code(g.Text("$$")), g.Text(" for a literal dollar sign."),
								),
								h.Div(h.Class("field"),
									h.Div(h.Class("field-head"),
										h.Label(h.For("rx-replace-output"), g.Text("Replaced output")),
										h.Span(h.Class("pane-tools"),
											h.Span(h.ID("rx-replace-count"), h.Class("pane-size"), g.Text("–")),
											ui.CopyButton("rx-replace-output", "Copy replaced"),
										),
									),
									h.Textarea(
										h.ID("rx-replace-output"),
										h.Class("mono rx-textarea"),
										h.ReadOnly(),
										h.SpellCheck("false"),
										h.Placeholder("The replaced text appears here"),
									),
								),
							},
						},
						ui.Tab{
							ID:    "rx-tab-explain",
							Label: "Explain",
							Panel: g.Group{
								h.Div(h.ID("rx-explain-flags"), h.Class("rx-explain-flags"), ui.Hidden()),
								h.Div(
									h.ID("rx-explain"),
									h.Class("rx-explain"),
									h.Role("region"),
									h.Aria("label", "Pattern explanation"),
									h.TabIndex("0"),
								),
							},
						},
					),
				),
			),
		),
		h.Details(h.Class("panel rx-ref"),
			h.Summary(g.Text("Quick reference")),
			h.Div(h.Class("rx-ref-grid"),
				refSection("Anchors & boundaries", [][2]string{
					{"^", "Start of string (or line with m)"},
					{"$", "End of string (or line with m)"},
					{`\b`, "Word boundary"},
					{`\B`, "Non-word boundary"},
				}),
				refSection("Character classes", [][2]string{
					{".", "Any character (newlines too with s)"},
					{`\d / \D`, "Digit (0-9) / non-digit"},
					{`\w / \W`, "Word char (A-Z, a-z, 0-9, _) / non-word"},
					{`\s / \S`, "Whitespace / non-whitespace"},
					{"[a-z]", "Any character in set or range"},
					{"[^a-z]", "Any character not in set"},
				}),
				refSection("Quantifiers", [][2]string{
					{"*", "0 or more times"},
					{"+", "1 or more times"},
					{"?", "0 or 1 time (optional)"},
					{"{n}", "Exactly n times"},
					{"{n,m}", "Between n and m times"},
					{"*? / +?", "Lazy (match as few as possible)"},
				}),
				refSection("Groups & lookarounds", [][2]string{
					{"(abc)", "Capturing group"},
					{"(?<name>abc)", "Named capturing group"},
					{"(?:abc)", "Non-capturing group"},
					{"a|b", "Alternation (match a or b)"},
					{"(?=abc)", "Positive lookahead"},
					{"(?!abc)", "Negative lookahead"},
					{"(?<=abc)", "Positive lookbehind"},
					{"(?<!abc)", "Negative lookbehind"},
				}),
				refSection("Flags", [][2]string{
					{"g", "Global: find all matches"},
					{"i", "Case-insensitive matching"},
					{"m", "Multiline ^ and $"},
					{"s", "DotAll: . matches newlines"},
					{"u", "Unicode code-point mode"},
				}),
				refSection("Replacement tokens", [][2]string{
					{"$&", "Entire matched substring"},
					{"$1, $2", "Numbered capture group"},
					{"$<name>", "Named capture group"},
					{"$` / $'", "Text before / after match"},
					{"$$", "Literal $ character"},
				}),
			),
		),
	}
}
