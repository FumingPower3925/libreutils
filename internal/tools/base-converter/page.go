package baseconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// sample is one of the buttons that fill the number fields.
type sample struct{ key, label string }

var samples = []sample{
	{"byte", "255"},
	{"magic", "0xDEADBEEF"},
	{"u64", "2^64 - 1"},
	{"u128", "2^128 - 1"},
	{"negative", "-1"},
}

// operation is one of the buttons that act on the register.
type operation struct{ key, label, name string }

var operations = []operation{
	{"shl", "<<", "Shift left"},
	{"shr", ">>", "Shift right"},
	{"sar", ">> signed", "Shift right keeping the sign"},
	{"rol", "Rotate left", "Rotate left"},
	{"ror", "Rotate right", "Rotate right"},
	{"not", "NOT", "Invert every bit"},
}

// numberField is a number in one base with the button that copies it.
func numberField(id, label string) g.Node {
	return h.Div(h.Class("field"),
		h.Div(h.Class("field-head"),
			h.Label(h.For(id), g.Text(label)),
			ui.CopyButton(id, "Copy"),
		),
		h.Input(h.Type("text"), h.ID(id), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off")),
	)
}

func readout(id, term string) g.Node {
	return h.Div(h.Dt(g.Text(term)), h.Dd(h.ID(id), h.Class("mono nb-readout")))
}

func page() g.Node {
	sampleButtons := make([]g.Node, len(samples))
	for i, s := range samples {
		sampleButtons[i] = ui.Button("nb-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}
	opButtons := make([]g.Node, len(operations))
	for i, o := range operations {
		opButtons[i] = ui.Button("nb-op-"+o.key, o.label, "secondary", h.Data("op", o.key), h.Title(o.name), h.Aria("label", o.name))
	}
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Label("Number"),
				h.Div(h.Class("grid-2"),
					numberField("nb-bin", "Binary (base 2)"),
					numberField("nb-oct", "Octal (base 8)"),
					numberField("nb-dec", "Decimal (base 10)"),
					numberField("nb-hex", "Hexadecimal (base 16)"),
				),
				h.Div(h.Class("nb-custom"),
					h.Div(h.Class("field"),
						h.Label(h.For("nb-base"), g.Text("Custom base")),
						h.Input(h.Type("number"), h.ID("nb-base"), h.Class("mono"), h.Min("2"), h.Max("36"), h.Step("1"), h.Value("36")),
					),
					numberField("nb-custom", "Number in the custom base"),
				),
				h.Div(h.Class("field"),
					h.Span(h.Class("nb-label"), g.Text("Load sample")),
					ui.Row(g.Group(sampleButtons)),
				),
				ui.Row(
					ui.Checkbox("nb-group", "Group binary and hexadecimal digits in fours", false),
					ui.Button("nb-clear", "Clear", "quiet"),
				),
				ui.Status("nb-status"),
			),
			ui.Panel(
				ui.Label("Bit visualizer"),
				h.Div(h.Class("row"),
					h.Div(h.Class("field"),
						h.Label(h.For("nb-width"), g.Text("Register width")),
						h.Select(h.ID("nb-width"),
							h.Option(h.Value("8"), g.Text("8 bits")),
							h.Option(h.Value("16"), g.Text("16 bits")),
							h.Option(h.Value("32"), g.Text("32 bits"), h.Selected()),
							h.Option(h.Value("64"), g.Text("64 bits")),
						),
					),
					h.Div(h.Class("field"),
						h.Label(h.For("nb-amount"), g.Text("Shift or rotate by")),
						h.Input(h.Type("number"), h.ID("nb-amount"), h.Class("mono"), h.Min("0"), h.Max("64"), h.Step("1"), h.Value("1")),
					),
				),
				h.Div(h.ID("nb-bits"), h.Class("nb-bits")),
				h.P(h.ID("nb-note"), h.Class("hint"), ui.Hidden()),
				ui.Row(g.Group(opButtons)),
				h.Dl(h.Class("spec"),
					readout("nb-unsigned", "Unsigned"),
					readout("nb-signed", "Signed (two's complement)"),
					readout("nb-be", "Bytes, big-endian"),
					readout("nb-le", "Bytes, little-endian"),
				),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("What it reads"),
				ui.Spec(
					[2]string{"Bases", "2 to 36: binary, octal, decimal, hexadecimal and any other"},
					[2]string{"Size", "No limit but 4,096 digits; exact, not floating point"},
					[2]string{"Prefixes", "0b, 0o and 0x for their base; a sign; spaces and underscores"},
					[2]string{"Registers", "8, 16, 32 and 64 bits, two's complement"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your numbers are handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Numbers are read and written by a script in your browser with exact integer arithmetic. Nothing is sent or stored.")),
					h.Li(g.Text("A digit that does not belong to the base is named, with its position, instead of being skipped.")),
					h.Li(g.Text("Click a bit to flip it. A negative number is shown in a register as its two's complement, and a number too large for the register is cut to its low bits, with a note.")),
					h.Li(g.Text("Little-endian is the byte order of x86 and ARM processors in memory; big-endian is the network byte order.")),
				),
			),
		},
	)
}
