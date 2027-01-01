package httpheaders

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	engine "github.com/FumingPower3925/libreutils/pkg/tools/httpheaders"
)

func page() g.Node {
	buttons := make([]g.Node, len(engine.Samples))
	for i, s := range engine.Samples {
		buttons[i] = ui.Button("hh-sample-"+s.Key, s.Label, "secondary", h.Data("sample", s.Key))
	}
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Field("hh-input", "HTTP headers",
					h.Textarea(h.ID("hh-input"), h.Class("mono"), h.Rows("12"), h.SpellCheck("false"), h.AutoComplete("off"), g.Attr("autocapitalize", "off"),
						h.Placeholder("Paste a response or request, the output of curl -i, or plain Name: value lines")),
				),
				h.Div(h.Class("field"),
					h.Span(h.Class("hh-label"), g.Text("Load sample")),
					ui.Row(g.Group(buttons)),
				),
				ui.Row(
					ui.CopyButton("hh-input", "Copy headers"),
					ui.Button("hh-clear", "Clear", "quiet"),
				),
				ui.Status("hh-status"),
				h.P(h.ID("hh-verdict"), h.Class("hh-pill"), h.Data("state", "empty"), h.Role("status"), g.Text("Empty")),
				h.Ul(h.ID("hh-problems"), h.Class("hh-problems"), h.Aria("label", "Lines that are not headers"), ui.Hidden()),
			),
			ui.Panel(
				ui.Label("Security audit"),
				h.P(h.ID("hh-audit-note"), h.Class("hint"), g.Text("The audit grades the security headers of a response. Paste a response, or load a sample, to see it.")),
				h.Div(h.ID("hh-audit"), ui.Hidden(),
					h.Div(h.Class("hh-sets"),
						h.Div(
							h.Span(h.Class("hh-label"), g.Text("Security headers present")),
							h.Ul(h.ID("hh-present"), h.Class("hh-chips"), h.Aria("label", "Security headers present")),
						),
						h.Div(
							h.Span(h.Class("hh-label"), g.Text("Security headers missing")),
							h.Ul(h.ID("hh-missing"), h.Class("hh-chips"), h.Aria("label", "Security headers missing")),
						),
					),
					h.Ul(h.ID("hh-findings"), h.Class("hh-findings"), h.Aria("label", "Findings of the audit")),
				),
			),
			h.Section(h.ID("hh-headers-box"), h.Class("panel"), ui.Hidden(),
				ui.Label("Headers explained"),
				h.P(h.ID("hh-count"), h.Class("hint")),
				h.Ul(h.ID("hh-headers"), h.Class("hh-headers"), h.Aria("label", "The headers, explained")),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("What it reads"),
				ui.Spec(
					[2]string{"Input", "A response or request, curl -i output, or bare Name: value lines"},
					[2]string{"Explained", "CSP, HSTS, Cache-Control, Set-Cookie, CORS, Permissions-Policy, framing, ETag, Vary and more"},
					[2]string{"Audited", "Seven security headers, cookies, CORS and version banners, graded out of 100"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your headers are handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The text is read by a script in your browser. Nothing is sent, fetched or stored, and no address is requested.")),
					h.Li(g.Text("The audit judges only the headers you paste. A header that is missing from the paste counts as missing, and it cannot know whether the site is served over HTTPS.")),
					h.Li(g.Text("Cookie and Authorization values are shown as you pasted them and stay in your browser. Remove secrets such as session cookies and tokens before you share a paste with anyone.")),
					h.Li(g.Text("A line that is not a header is named with its line number, and the rest is still read.")),
				),
			),
		},
	)
}
