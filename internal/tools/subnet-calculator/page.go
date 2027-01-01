package subnetcalculator

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// sample is one of the buttons that fill the address field.
type sample struct{ key, label string }

var samples = []sample{
	{"home", "192.168.1.42/24"},
	{"classA", "10.0.0.0/8"},
	{"private12", "172.16.5.4/12"},
	{"cgnat", "100.64.0.1/10"},
	{"ipv6", "2001:db8::1/64"},
	{"p2p", "192.168.1.5/31"},
}

func page() g.Node {
	buttons := make([]g.Node, len(samples))
	for i, s := range samples {
		buttons[i] = ui.Button("sn-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Label("Address or block"),
				ui.Field("sn-input", "IP address with a prefix length or a mask",
					h.Input(h.Type("text"), h.ID("sn-input"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
						h.Placeholder("192.168.1.42/24, 10.0.0.0 255.0.0.0 or 2001:db8::1/64")),
				),
				h.Div(h.Class("field"),
					h.Span(h.Class("sn-label"), g.Text("Load sample")),
					ui.Row(g.Group(buttons)),
				),
				h.P(h.ID("sn-verdict"), h.Class("sn-pill"), h.Data("state", "empty"), h.Role("status"), g.Text("Empty")),
				ui.Status("sn-status"),
				h.Div(h.Class("sn-selector"),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("sn-prefix"), g.Text("Prefix length")),
							h.Output(h.ID("sn-prefix-out"), h.Class("mono"), h.Aria("live", "polite")),
						),
						h.Input(h.Type("range"), h.ID("sn-prefix"), h.Min("0"), h.Max("32"), h.Step("1"), h.Value("24"), h.Disabled()),
					),
					h.Div(h.Class("field"),
						h.Label(h.For("sn-mask"), g.Text("Subnet mask")),
						h.Input(h.Type("text"), h.ID("sn-mask"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), h.Placeholder("255.255.255.0")),
					),
				),
				ui.Row(
					ui.Button("sn-copy-all", "Copy results", "secondary", h.Disabled()),
					ui.Button("sn-clear", "Clear", "quiet"),
				),
				h.Dl(h.ID("sn-results"), h.Class("spec")),
			),
			ui.Panel(
				ui.Label("Binary"),
				ui.Hint(g.Text("The network bits are shown solid and the host bits dimmed: the prefix length is where they meet.")),
				h.Div(h.ID("sn-binary"), h.Class("sn-binary")),
			),
			ui.Panel(
				ui.Label("Subnet splitter"),
				h.Div(h.Class("field"),
					h.Label(h.For("sn-split-count"), g.Text("Split into this many equal subnets (a power of two)")),
					h.Input(h.Type("text"), h.ID("sn-split-count"), h.Class("mono sn-count"), h.AutoComplete("off"), h.SpellCheck("false"), h.Value("4")),
				),
				ui.Row(ui.Button("sn-split-copy", "Copy subnets", "secondary", h.Disabled())),
				h.P(h.ID("sn-split-note"), h.Class("hint")),
				ui.Status("sn-split-status"),
				ui.Table("The subnets of the block", "sn-split-body", "#", "Subnet", "First host", "Last host", "Broadcast", "Usable"),
			),
			ui.Panel(
				ui.Label("Is it inside?"),
				ui.Field("sn-contains", "An address or a block to check against the block above",
					h.Input(h.Type("text"), h.ID("sn-contains"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
						h.Placeholder("192.168.1.77 or 192.168.1.128/25")),
				),
				h.P(h.ID("sn-contains-result"), h.Class("sn-pill"), h.Data("state", "empty"), h.Role("status")),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("What it reads"),
				ui.Spec(
					[2]string{"Forms", "192.168.1.0/24, 192.168.1.0 255.255.255.0, or a lone address"},
					[2]string{"IPv4", "Dotted quads; /31 as point to point, /32 as one host"},
					[2]string{"IPv6", "Any form, :: and embedded IPv4; written back in the shortest form"},
					[2]string{"Scopes", "RFC 1918, CGNAT, loopback, link-local, documentation, multicast, global"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your addresses are handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Everything is calculated by a script in your browser with exact integer arithmetic. Nothing is sent, looked up or stored, and no address is contacted.")),
					h.Li(g.Text("IPv4 blocks hold two fewer hosts than addresses: the network and the broadcast address. A /31 (RFC 3021) has two hosts and a /32 has one.")),
					h.Li(g.Text("IPv6 has no broadcast. The first address of a block is the subnet-router anycast address, so it is left out of the usable hosts, except in a /127 (RFC 6164) and a /128.")),
					h.Li(g.Text("A subnet mask that is not a run of ones followed by zeros is refused, and a wildcard mask such as 0.0.0.255 is named as one.")),
				),
			),
		},
	)
}
