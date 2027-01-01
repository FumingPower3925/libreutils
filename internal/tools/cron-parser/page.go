package cronparser

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/crontool"
)

// fields are the five parts of an expression, with what each allows.
var fields = []struct{ key, label, hint string }{
	{"minute", "Minute", "0-59"},
	{"hour", "Hour", "0-23"},
	{"dom", "Day of month", "1-31"},
	{"month", "Month", "1-12 or JAN-DEC"},
	{"dow", "Day of week", "0-7 or SUN-SAT"},
}

func fieldGrid() g.Node {
	cells := make([]g.Node, len(fields))
	for i, f := range fields {
		cells[i] = h.Div(h.Class("cr-field"),
			h.Label(h.For("cr-f-"+f.key), g.Text(f.label)),
			h.Input(h.Type("text"), h.ID("cr-f-"+f.key), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off")),
			h.Span(h.Class("hint cr-range"), g.Text(f.hint)),
			h.Span(h.ID("cr-m-"+f.key), h.Class("cr-meaning")),
		)
	}
	return h.Div(h.Class("cr-fields"), g.Group(cells))
}

func expressionPanel() g.Node {
	presets := make([]g.Node, len(crontool.Presets))
	for i, p := range crontool.Presets {
		presets[i] = ui.Button("cr-preset-"+p.Key, p.Label, "secondary", h.Data("preset", p.Key))
	}
	return g.Group{
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("cr-expr"), g.Text("Cron expression")),
				ui.CopyButton("cr-expr", "Copy"),
			),
			h.Input(h.Type("text"), h.ID("cr-expr"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
				h.Placeholder("*/15 9-17 * * 1-5 or @daily")),
		),
		h.Div(h.Class("field"),
			h.Span(h.Class("cr-label"), g.Text("Common schedules")),
			ui.Row(g.Group(presets)),
		),
		h.P(h.ID("cr-verdict"), h.Class("cr-pill"), h.Data("state", "empty"), h.Role("status"), g.Text("Empty")),
		ui.Status("cr-status"),
		h.P(h.ID("cr-description"), h.Class("cr-description"), h.Role("status")),
		ui.Label("Fields"),
		fieldGrid(),
		ui.Row(ui.Button("cr-clear", "Clear", "quiet")),
		ui.Label("Next 10 runs"),
		h.Div(h.Class("cr-when"),
			h.Div(h.Class("field"),
				h.Label(h.For("cr-zone"), g.Text("Read the schedule in")),
				h.Select(h.ID("cr-zone"),
					h.Option(h.Value("utc"), g.Text("UTC"), h.Selected()),
					h.Option(h.Value("local"), g.Text("My time zone")),
				),
			),
			h.Div(h.Class("field"),
				h.Label(h.For("cr-from"), g.Text("Start after (UTC, empty for now)")),
				h.Input(h.Type("text"), h.ID("cr-from"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), h.Placeholder("2027-01-01 10:00")),
			),
		),
		ui.Row(
			ui.Button("cr-now", "Use the current time", "secondary"),
			ui.Button("cr-copy-runs", "Copy runs", "secondary", h.Disabled()),
		),
		h.P(h.ID("cr-runs-note"), h.Class("hint")),
		ui.Table("The next ten times the schedule runs", "cr-runs-body", "#", "UTC", "Your time zone"),
	}
}

func crontabPanel() g.Node {
	return g.Group{
		ui.Field("cr-crontab", "Crontab",
			h.Textarea(h.ID("cr-crontab"), h.Class("mono"), h.Rows("10"), h.SpellCheck("false"), h.AutoComplete("off"), g.Attr("wrap", "off"),
				h.Placeholder("# m h dom mon dow command\n*/15 * * * * /usr/local/bin/sync")),
		),
		ui.Row(
			ui.Button("cr-cron-sample", "Load sample", "secondary"),
			ui.Button("cr-cron-clear", "Clear", "quiet"),
		),
		h.P(h.ID("cr-cron-summary"), h.Class("cr-summary"), h.Role("status")),
		ui.Table("Every line of the crontab that is not blank", "cr-cron-body", "Line", "Result", "Schedule", "Meaning", "Command"),
	}
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("What to check",
				ui.Tab{ID: "cr-tab-expression", Label: "Expression", Panel: expressionPanel()},
				ui.Tab{ID: "cr-tab-crontab", Label: "Crontab file", Panel: crontabPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("What it reads"),
				ui.Spec(
					[2]string{"Fields", "Minute, hour, day of month, month, day of week"},
					[2]string{"Syntax", "Numbers, lists 1,3, ranges 1-5, steps */15 and 1-30/5"},
					[2]string{"Names", "JAN-DEC and SUN-SAT in any case; 0 and 7 are Sunday"},
					[2]string{"Macros", "@yearly, @monthly, @weekly, @daily, @midnight, @hourly"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your schedules are handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Schedules are read and listed by a script in your browser. Nothing is sent, saved or run.")),
					h.Li(g.Text("When both the day of the month and the day of the week are restricted, cron runs the job on days that match either one. If one of them starts with an asterisk, both must match.")),
					h.Li(g.Text("A time that does not exist in your time zone, because the clocks go forward, is skipped, as cron does.")),
					h.Li(g.Text("Quartz extras such as ?, L, W and #, and a seconds or year field, are not standard cron and are reported as errors.")),
				),
			),
		},
	)
}
