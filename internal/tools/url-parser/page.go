package urlparser

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// sample is one of the buttons that fill the URL bar.
type sample struct{ key, label string }

var samples = []sample{
	{"rest", "REST API"},
	{"oauth", "OAuth 2.0"},
	{"deeplink", "Deep link"},
	{"ipv6", "IPv6 and credentials"},
}

// component is one row of the components card: a field and the button that
// copies it.
func component(id, label, placeholder string, readonly bool) g.Node {
	return h.Div(h.Class("up-component"),
		h.Label(h.For(id), g.Text(label)),
		h.Input(h.Type("text"), h.ID(id), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
			g.If(placeholder != "", h.Placeholder(placeholder)), g.If(readonly, h.ReadOnly())),
		ui.CopyButton(id, "Copy"),
	)
}

// output is a read-only result of the encode and decode tab.
func output(id, label string) g.Node {
	return h.Div(h.Class("field"),
		h.Div(h.Class("field-head"),
			h.Label(h.For(id), g.Text(label)),
			ui.CopyButton(id, "Copy"),
		),
		h.Textarea(h.ID(id), h.Class("mono"), h.ReadOnly(), h.Rows("3"), h.SpellCheck("false")),
	)
}

func parsePanel() g.Node {
	buttons := make([]g.Node, len(samples))
	for i, s := range samples {
		buttons[i] = ui.Button("up-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}
	return g.Group{
		ui.Field("up-url", "URL",
			h.Textarea(h.ID("up-url"), h.Class("mono"), h.Rows("3"), h.SpellCheck("false"), h.AutoComplete("off"), g.Attr("autocapitalize", "off"),
				h.Placeholder("Paste a URL, such as https://example.com/path?name=value#section")),
		),
		h.Div(h.Class("field"),
			h.Span(h.Class("up-label"), g.Text("Load sample")),
			ui.Row(g.Group(buttons)),
		),
		ui.Row(
			ui.CopyButton("up-url", "Copy URL"),
			ui.Button("up-clear", "Clear", "quiet"),
		),
		h.P(h.ID("up-verdict"), h.Class("up-pill"), h.Data("state", "empty"), h.Role("status"), g.Text("Empty")),
		ui.Status("up-status"),
		h.Ul(h.ID("up-warnings"), h.Class("up-warnings"), h.Aria("label", "Warnings about this URL"), ui.Hidden()),

		ui.Label("Components"),
		h.Div(h.Class("up-components"),
			component("up-scheme", "Scheme", "https", false),
			component("up-username", "Username", "", false),
			component("up-password", "Password", "", false),
			component("up-host", "Hostname", "example.com", false),
			component("up-port", "Port", "443", false),
			component("up-path", "Pathname", "/", false),
			component("up-hash", "Hash", "section", false),
			component("up-query", "Query string", "", true),
			component("up-origin", "Origin", "", true),
		),
		h.Div(h.Class("field"),
			h.Span(h.Class("up-label"), g.Text("Path segments, decoded")),
			h.Ol(h.ID("up-segments"), h.Class("up-segments"), ui.Hidden()),
			h.P(h.ID("up-segments-empty"), h.Class("hint"), g.Text("The path has no segments.")),
		),

		ui.Label("Query parameters"),
		ui.Row(
			ui.Button("up-add", "Add parameter", "secondary", h.Disabled()),
			ui.Button("up-sort", "Sort A–Z", "secondary", h.Disabled()),
			ui.Button("up-copy-json", "Copy as JSON", "secondary", h.Disabled()),
			ui.Button("up-import-toggle", "Import JSON", "secondary", h.Disabled()),
			ui.Button("up-clear-params", "Clear params", "quiet", h.Disabled()),
		),
		ui.Checkbox("up-plus", "Write spaces as + instead of %20", false),
		h.Div(h.ID("up-import-box"), h.Class("up-import"), ui.Hidden(),
			ui.Field("up-import", "Parameters as a JSON object",
				h.Textarea(h.ID("up-import"), h.Class("mono"), h.Rows("6"), h.SpellCheck("false"),
					h.Placeholder("{\n  \"page\": \"2\",\n  \"tag\": [\"a\", \"b\"]\n}")),
			),
			ui.Row(ui.Button("up-import-apply", "Replace parameters", "primary")),
			ui.Status("up-import-status"),
		),
		ui.Table("Query parameters of the URL", "up-params-body", "Name", "Value", "As encoded in the URL", "Remove"),
		h.P(h.ID("up-params-empty"), h.Class("hint"), g.Text("This URL has no query parameters. Add one, or import them from JSON.")),
	}
}

func codecPanel() g.Node {
	return g.Group{
		ui.Field("up-codec-input", "Text",
			h.Textarea(h.ID("up-codec-input"), h.Class("mono"), h.Rows("4"), h.SpellCheck("false"), h.AutoComplete("off"),
				h.Placeholder("A query value to encode, or an encoded one to decode")),
		),
		ui.Row(
			ui.Button("up-codec-sample", "Load sample", "secondary"),
			ui.Button("up-codec-clear", "Clear", "quiet"),
		),
		ui.Status("up-codec-status"),
		h.Div(h.Class("grid-2 panes up-codec"),
			h.Div(
				ui.Label("Encoded"),
				output("up-enc-component", "encodeURIComponent"),
				output("up-enc-uri", "encodeURI"),
				output("up-enc-form", "Form encoding (application/x-www-form-urlencoded)"),
			),
			h.Div(
				ui.Label("Decoded"),
				output("up-dec-component", "decodeURIComponent"),
				output("up-dec-form", "Form decoding (+ is a space)"),
			),
		),
	}
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("What to do with a URL",
				ui.Tab{ID: "up-tab-parse", Label: "Parse and build", Panel: parsePanel()},
				ui.Tab{ID: "up-tab-codec", Label: "Encode and decode", Panel: codecPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("What it reads"),
				ui.Spec(
					[2]string{"Parts", "Scheme, user, password, host, port, path, query, fragment"},
					[2]string{"Hosts", "Names, IPv4 and [IPv6]"},
					[2]string{"Schemes", "http, https, ftp, ws, file, mailto and custom ones"},
					[2]string{"Query", "Repeated names kept in order"},
					[2]string{"Encoding", "UTF-8 percent-escapes and + for space"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your URL is handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The URL is read and rebuilt by a script in your browser. Nothing is sent, fetched or stored, and the address is never opened.")),
					h.Li(g.Text("Every part is kept exactly as you wrote it, so a URL comes back unchanged unless you edit it. Edit a parameter and only that one is written afresh.")),
					h.Li(g.Text("A URL can carry a password in its user information. It is flagged, because links like that leak into logs, history and referrers.")),
					h.Li(g.Text("Parts that cannot be decoded as UTF-8 stay as they are, and the warning names the problem instead of guessing.")),
				),
			),
		},
	)
}
