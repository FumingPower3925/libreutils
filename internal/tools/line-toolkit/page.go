package linetoolkit

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

type preset struct{ key, label string }

var presets = []preset{
	{"sort-dedup", "Sort A–Z and deduplicate"},
	{"frequency", "Frequency count (uniq -c)"},
	{"clean-lines", "Trim and drop blanks"},
	{"number-lines", "Number lines"},
}

func option(value, label string, selected bool) g.Node {
	return h.Option(h.Value(value), g.If(selected, h.Selected()), g.Text(label))
}

func stat(id, label string) g.Node {
	return h.Div(h.Class("lt-stat"),
		h.Dt(h.Class("lt-stat-label"), g.Text(label)),
		h.Dd(h.ID(id), h.Class("lt-stat-value mono"), g.Text("0")),
	)
}

func page() g.Node {
	presetBtns := make([]g.Node, len(presets))
	for i, p := range presets {
		presetBtns[i] = ui.Button("lt-preset-"+p.key, p.label, "secondary", h.Data("preset", p.key))
	}

	return ui.Bench(
		g.Group{
			ui.Panel(
				h.Dl(h.Class("lt-stats"), h.Aria("label", "Line statistics"),
					stat("lt-stat-in", "Input lines"),
					stat("lt-stat-out", "Output lines"),
					stat("lt-stat-delta", "Delta"),
					stat("lt-stat-unique", "Unique output"),
				),
				ui.Row(
					ui.Button("lt-sample", "Load sample", "secondary"),
					ui.Button("lt-use-output", "Use output as input", "secondary"),
					ui.Button("lt-reset", "Reset options", "secondary"),
					ui.Button("lt-clear", "Clear", "quiet"),
				),
				h.Div(h.Class("field"),
					h.Span(h.Class("lt-group-title"), g.Text("Quick presets")),
					ui.Row(g.Group(presetBtns)),
				),
				ui.Status("lt-status"),
				h.Div(h.Class("grid-2 panes"),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("lt-input"), g.Text("Input text")),
						),
						h.Textarea(h.ID("lt-input"), h.Class("mono"), h.Rows("12"), h.SpellCheck("false"),
							h.Placeholder("Paste or type text, one item per line")),
					),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("lt-output"), g.Text("Output text")),
							ui.CopyButton("lt-output", "Copy output"),
						),
						h.Textarea(h.ID("lt-output"), h.Class("mono"), h.Rows("12"), h.ReadOnly(), h.SpellCheck("false"),
							h.Placeholder("Transformed lines appear here")),
					),
				),
			),
			ui.Panel(
				ui.Label("Transform pipeline"),
				h.Div(h.Class("lt-controls"),
					h.Div(h.Class("lt-group"),
						h.H3(h.Class("lt-group-title"), g.Text("1. Sort and deduplicate")),
						ui.Field("lt-sort", "Sort order",
							h.Select(h.ID("lt-sort"),
								option("none", "Keep original order", true),
								option("asc", "A to Z (ascending)", false),
								option("desc", "Z to A (descending)", false),
								option("natural-asc", "Natural numeric (1 to 10)", false),
								option("natural-desc", "Natural numeric (10 to 1)", false),
								option("length-asc", "Line length (shortest first)", false),
								option("length-desc", "Line length (longest first)", false),
								option("reverse", "Reverse line order", false),
							),
						),
						ui.Field("lt-dedup", "Deduplicate",
							h.Select(h.ID("lt-dedup"),
								option("none", "Keep all lines", true),
								option("unique-first", "Remove duplicates (keep first)", false),
								option("duplicates-only", "Show only duplicate lines", false),
								option("unique-only", "Show unique-only lines", false),
								option("frequency", "Frequency count (uniq -c)", false),
							),
						),
						ui.Checkbox("lt-ignore-case", "Case-insensitive sort and deduplicate", false),
					),
					h.Div(h.Class("lt-group"),
						h.H3(h.Class("lt-group-title"), g.Text("2. Clean and filter")),
						ui.Field("lt-trim", "Trim whitespace",
							h.Select(h.ID("lt-trim"),
								option("none", "Do not trim", true),
								option("both", "Trim leading and trailing", false),
								option("leading", "Trim leading only", false),
								option("trailing", "Trim trailing only", false),
							),
						),
						ui.Checkbox("lt-remove-blank", "Remove blank lines", false),
						ui.Field("lt-filter-mode", "Filter lines",
							h.Select(h.ID("lt-filter-mode"),
								option("none", "No filter", true),
								option("keep", "Keep matching lines", false),
								option("remove", "Remove matching lines", false),
							),
						),
						ui.Field("lt-filter-pattern", "Filter pattern",
							h.Input(h.Type("text"), h.ID("lt-filter-pattern"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
								h.Placeholder("Substring or regular expression")),
						),
						h.Div(h.Class("lt-inline-checks"),
							ui.Checkbox("lt-filter-regex", "Regex", false),
							ui.Checkbox("lt-filter-case", "Ignore case", false),
						),
					),
					h.Div(h.Class("lt-group"),
						h.H3(h.Class("lt-group-title"), g.Text("3. Split, wrap, number and join")),
						ui.Field("lt-split", "Split lines on delimiter",
							h.Input(h.Type("text"), h.ID("lt-split"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
								h.Placeholder("Optional, e.g. , or ;")),
						),
						h.Div(h.Class("grid-2"),
							ui.Field("lt-prefix", "Prefix",
								h.Input(h.Type("text"), h.ID("lt-prefix"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
									h.Placeholder("Before each line")),
							),
							ui.Field("lt-suffix", "Suffix",
								h.Input(h.Type("text"), h.ID("lt-suffix"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
									h.Placeholder("After each line")),
							),
						),
						h.Div(h.Class("grid-2"),
							ui.Field("lt-number-mode", "Line numbers",
								h.Select(h.ID("lt-number-mode"),
									option("none", "None", true),
									option("dot", "1. line", false),
									option("colon", "1: line", false),
									option("tab", "1 + tab + line", false),
									option("padded", "01  line (zero-padded)", false),
								),
							),
							ui.Field("lt-number-start", "Start number",
								h.Input(h.Type("number"), h.ID("lt-number-start"), h.Class("mono"), h.Value("1")),
							),
						),
						ui.Checkbox("lt-join", "Join output lines with custom delimiter", false),
						ui.Field("lt-join-delim", "Join delimiter",
							h.Input(h.Type("text"), h.ID("lt-join-delim"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
								h.Value(", "), h.Placeholder(", ")),
						),
					),
				),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("Pipeline order"),
				ui.Spec(
					[2]string{"1. Split", "Optional split on a custom delimiter"},
					[2]string{"2. Clean", "Trim whitespace and remove blank lines"},
					[2]string{"3. Filter", "Keep or remove lines by substring or regex"},
					[2]string{"4. Sort", "Alphabetical, natural numeric, length or reverse"},
					[2]string{"5. Deduplicate", "Unique, duplicates only, unique only or frequency"},
					[2]string{"6. Wrap & number", "Prefix, suffix, line numbering and optional join"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("Notes")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Every transformation runs locally in your browser. Nothing is uploaded or stored.")),
					h.Li(g.Text("Use output as input lets you chain multiple passes in any order.")),
					h.Li(g.Text("Natural numeric sorting orders item2 before item10 regardless of digit count.")),
					h.Li(g.Text("CRLF and CR line endings are normalized to LF before processing.")),
				),
			),
		},
	)
}
