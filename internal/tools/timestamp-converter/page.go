package timestampconverter

import (
	"strings"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/timestamp"
)

// result is one line of the results table: a name, its value, and a button
// that copies the value. The script fills the value in.
func result(key, label string) g.Node {
	return h.Tr(
		h.Th(h.Scope("row"), g.Text(label)),
		h.Td(h.ID("tc-out-"+key), h.Class("mono tc-value"), g.Text("–")),
		h.Td(h.Class("cell-action"),
			h.Button(h.Type("button"), h.Class("btn btn-quiet"), h.Data("copy-target", "tc-out-"+key), h.Aria("label", "Copy "+label), g.Text("Copy"))),
	)
}

// shortName is a zone as a chip shows it: "America/New_York" is "New York".
func shortName(zone string) string {
	return strings.ReplaceAll(zone[strings.LastIndex(zone, "/")+1:], "_", " ")
}

// quick is a button that moves the moment being converted.
func quick(shift, label string) g.Node {
	return h.Button(h.Type("button"), h.Class("btn btn-secondary tc-quick"), h.Data("shift", shift), g.Text(label))
}

func page() g.Node {
	return g.Group([]g.Node{
		ui.Panel(
			h.Div(h.Class("tc-now"),
				h.Div(h.Class("tc-now-head"),
					ui.Label("Current Unix time"),
					h.Span(h.ID("tc-now-state"), h.Class("tc-live"), h.Data("state", "live"), g.Text("Live")),
				),
				h.Div(h.Class("tc-now-figures"),
					h.Div(h.Class("tc-now-main"),
						h.Span(h.ID("tc-now-sec"), h.Class("mono tc-now-sec"), g.Text("–")),
						h.Span(h.Class("tc-now-unit"), g.Text("seconds")),
					),
					h.Dl(h.Class("tc-now-more"),
						h.Div(h.Dt(g.Text("Milliseconds")), h.Dd(h.ID("tc-now-ms"), h.Class("mono"), g.Text("–"))),
						h.Div(h.Dt(g.Text("ISO 8601 (UTC)")), h.Dd(h.ID("tc-now-iso"), h.Class("mono"), g.Text("–"))),
					),
				),
				ui.Row(
					ui.Button("tc-pause", "Pause", "secondary", h.Aria("pressed", "false")),
					ui.CopyButton("tc-now-sec", "Copy seconds"),
					ui.CopyButton("tc-now-iso", "Copy ISO"),
					ui.Button("tc-use-now", "Use now", "primary"),
				),
			),
		),
		ui.Panel(
			ui.Label("Convert"),
			h.Div(h.Class("tc-zone"),
				ui.Field("tc-zone", "Time zone",
					h.Input(h.Type("text"), h.ID("tc-zone"), h.AutoComplete("off"), h.SpellCheck("false"), h.Value("Local"), h.Role("combobox"),
						g.Attr("list", "tc-zone-list"), h.Aria("describedby", "tc-zone-hint")),
					h.DataList(h.ID("tc-zone-list")),
				),
				h.Div(h.ID("tc-presets"), h.Class("tc-presets"), h.Role("group"), h.Aria("label", "Common time zones"),
					g.Map(timestamp.PresetZones(), func(zone string) g.Node {
						return h.Button(h.Type("button"), h.Class("btn btn-secondary tc-preset"), h.Data("zone", zone), h.Aria("pressed", "false"), g.Text(shortName(zone)))
					}),
				),
			),
			ui.Hint(h.Span(h.ID("tc-zone-hint"), g.Text("Dates without a zone are read in it, and local results use it. Type any IANA name, such as Africa/Cairo, or an offset such as UTC+05:30."))),
			ui.Status("tc-zone-status"),
			h.Div(h.Class("grid-2 tc-grid"),
				h.Div(h.Class("tc-card"),
					ui.Field("tc-input", "Timestamp or date",
						h.Input(h.Type("text"), h.ID("tc-input"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
							h.Placeholder("1767225600, 2026-01-01T00:00:00Z, Thu, 01 Jan 2026 00:00:00 +0000")),
					),
					ui.Field("tc-unit", "Unit of a bare number",
						h.Select(h.ID("tc-unit"), g.Map(timestamp.Units(), func(unit timestamp.UnitInfo) g.Node {
							return h.Option(h.Value(string(unit.ID)), g.Text(unit.Label))
						})),
					),
					ui.Status("tc-status"),
				),
				h.Div(h.Class("tc-card"),
					ui.Field("tc-datetime", "Date and time in the chosen zone",
						h.Input(h.Type("datetime-local"), h.ID("tc-datetime"), h.Step("0.001"), h.Min("0001-01-01T00:00"), h.Max("9999-12-31T23:59:59.999")),
					),
					h.Div(h.ID("tc-quick"), h.Class("tc-quicks"), h.Role("group"), h.Aria("label", "Move the moment"),
						quick("-1d", "−1d"), quick("-1h", "−1h"), quick("+1h", "+1h"), quick("+1d", "+1d"), quick("+7d", "+7d"),
						quick("day", "Start of day"), quick("month", "Start of month"),
					),
				),
			),
			h.Div(h.Class("table-wrap tc-results"),
				h.Table(h.Class("data-table"),
					h.Caption(h.Class("sr-only"), g.Text("The moment, spelled out")),
					h.THead(h.Tr(h.Th(h.Scope("col"), g.Text("Format")), h.Th(h.Scope("col"), g.Text("Value")), h.Th(h.Scope("col"), h.Span(h.Class("sr-only"), g.Text("Copy"))))),
					h.TBody(
						result("seconds", "Unix seconds"),
						result("milliseconds", "Unix milliseconds"),
						result("microseconds", "Unix microseconds"),
						result("nanoseconds", "Unix nanoseconds"),
						result("iso-utc", "ISO 8601, UTC"),
						result("iso-local", "ISO 8601, chosen zone"),
						result("rfc2822", "RFC 2822, chosen zone"),
						result("human-local", "Readable, chosen zone"),
						result("human-utc", "Readable, UTC"),
						result("relative", "Relative to now"),
						result("day-of-year", "Day of the year"),
						result("iso-week", "ISO week"),
						result("leap-year", "Leap year"),
					),
				),
			),
		),
		ui.Panel(
			ui.Label("World clock"),
			h.Div(h.Class("tc-add"),
				ui.Field("tc-add-zone", "Add a time zone",
					h.Input(h.Type("text"), h.ID("tc-add-zone"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("list", "tc-zone-list"),
						h.Placeholder("Asia/Dubai")),
				),
				ui.Row(
					ui.Button("tc-add", "Add", "secondary"),
					ui.Button("tc-reset-zones", "Reset zones", "secondary"),
				),
			),
			ui.Status("tc-world-status"),
			h.Div(h.Class("table-wrap tc-world"),
				h.Table(h.Class("data-table"),
					h.Caption(h.Class("sr-only"), g.Text("The moment in several time zones")),
					h.THead(h.Tr(
						h.Th(h.Scope("col"), g.Text("Time zone")), h.Th(h.Scope("col"), g.Text("Date and time")), h.Th(h.Scope("col"), g.Text("UTC offset")),
						h.Th(h.Scope("col"), g.Text("Against local")), h.Th(h.Scope("col"), g.Text("Day")), h.Th(h.Scope("col"), h.Span(h.Class("sr-only"), g.Text("Remove"))),
					)),
					h.TBody(h.ID("tc-world")),
				),
			),
		),
	})
}
