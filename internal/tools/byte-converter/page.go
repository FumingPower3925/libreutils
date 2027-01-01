package byteconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/datasize"
)

// sample is one of the buttons that fill the size field.
type sample struct{ key, label string }

var samples = []sample{
	{"gb", "1 GB"},
	{"gib", "1 GiB"},
	{"cd", "CD, 700 MB"},
	{"dvd", "DVD, 4.7 GB"},
	{"drive", "2 TB drive"},
	{"movie", "50 GiB game"},
}

// speeds are the buttons that fill the speed field; the script holds the same
// list, in the same order, to read data-speed.
var speeds = []string{"10 Mbps", "100 Mbps", "1 Gbps", "10 Gbps"}

func unitOptions() g.Node {
	options := make([]g.Node, 0, len(datasize.Units))
	for _, name := range datasize.Names() {
		options = append(options, h.Option(h.Value(name), g.Text(name), g.If(name == "MB", h.Selected())))
	}
	return g.Group(options)
}

func page() g.Node {
	sampleButtons := make([]g.Node, len(samples))
	for i, s := range samples {
		sampleButtons[i] = ui.Button("bc-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}
	speedButtons := make([]g.Node, len(speeds))
	for i, s := range speeds {
		speedButtons[i] = ui.Button("bc-speed-"+string(rune('a'+i)), s, "secondary", h.Data("speed", string(rune('0'+i))))
	}
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Label("Size"),
				h.Div(h.Class("bc-inputs"),
					h.Div(h.Class("field"),
						h.Label(h.For("bc-size"), g.Text("Size, with its unit")),
						h.Input(h.Type("text"), h.ID("bc-size"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
							h.Placeholder("1.5 GB, 500 MiB or 100 Mb")),
					),
					h.Div(h.Class("field"),
						h.Label(h.For("bc-unit"), g.Text("Unit when none is typed")),
						h.Select(h.ID("bc-unit"), unitOptions()),
					),
				),
				h.Div(h.Class("field"),
					h.Span(h.Class("bc-label"), g.Text("Load sample")),
					ui.Row(g.Group(sampleButtons)),
				),
				ui.Row(
					ui.Button("bc-copy-all", "Copy all units", "secondary"),
					ui.Button("bc-clear", "Clear", "quiet"),
				),
				ui.Status("bc-status"),
				ui.Table("The size in every unit", "bc-body", "Step", "Decimal (1000), SI", "Binary (1024), IEC", "Bits (1000)"),
			),
			ui.Panel(
				ui.Label("1000 or 1024?"),
				ui.Hint(g.Text("Drive makers and networks count in thousands (KB, MB, GB). Memory and most operating systems count in powers of 1024 (KiB, MiB, GiB). The gap grows with every step.")),
				ui.Table("How much larger each binary unit is", "bc-gap-body", "Step", "Decimal", "Binary", "Binary is larger by"),
			),
			ui.Panel(
				ui.Label("Transfer time"),
				h.Div(h.Class("bc-inputs"),
					h.Div(h.Class("field"),
						h.Label(h.For("bc-speed"), g.Text("Speed")),
						h.Input(h.Type("text"), h.ID("bc-speed"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
							h.Placeholder("100 Mbps, 1 Gbps or 12 MB/s")),
					),
					h.Div(h.Class("field"),
						h.Label(h.For("bc-eff"), g.Text("Share of the speed that carries data, in percent")),
						h.Input(h.Type("text"), h.ID("bc-eff"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), h.Value("100")),
					),
				),
				ui.Row(g.Group(speedButtons)),
				h.P(h.ID("bc-time"), h.Class("bc-time mono"), h.Role("status"), h.Aria("label", "Transfer time")),
				ui.Status("bc-transfer-status"),
				ui.Table("Transfer time of the size at common speeds", "bc-times-body", "Speed", "Time"),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("What it reads"),
				ui.Spec(
					[2]string{"Decimal", "B, KB, MB, GB, TB, PB (powers of 1000)"},
					[2]string{"Binary", "KiB, MiB, GiB, TiB, PiB (powers of 1024)"},
					[2]string{"Bits", "b, Kb, Mb, Gb, Tb (powers of 1000)"},
					[2]string{"Speeds", "Any unit with ps or /s: Mbps, Gbps, MB/s"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your sizes are handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Sizes are converted by a script in your browser with exact fractions, not floating point. Nothing is sent or stored.")),
					h.Li(g.Text("Case matters where the meaning changes: MB is a megabyte, Mb is a megabit. Lower-case mb is refused as ambiguous, except in a speed such as mbps, which is read as megabits.")),
					h.Li(g.Text("A transfer time assumes the whole speed carries your data. Protocol overhead, latency and disks make real transfers slower, which is what the share of the speed is for.")),
				),
			),
		},
	)
}
