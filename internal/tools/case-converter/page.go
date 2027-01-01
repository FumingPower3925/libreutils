package caseconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/caseconv"
)

func output(c caseconv.Case) g.Node {
	id := "cc-out-" + c.Key
	return h.Div(h.Class("field cc-output"),
		h.Div(h.Class("field-head"),
			h.Label(h.For(id), g.Text(c.Label)),
			ui.CopyButton(id, "Copy"),
		),
		h.Textarea(h.ID(id), h.Class("mono"), h.ReadOnly(), h.Rows("1"), h.SpellCheck("false"), g.Attr("wrap", "off")),
	)
}

func page() g.Node {
	outputs := make([]g.Node, len(caseconv.Cases))
	for i, c := range caseconv.Cases {
		outputs[i] = output(c)
	}
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Field("cc-input", "Text, one item per line",
					h.Textarea(h.ID("cc-input"), h.Class("mono"), h.Rows("6"), h.SpellCheck("false"), h.AutoComplete("off"), g.Attr("autocapitalize", "off"),
						h.Placeholder("Café naïve, parseHTMLString, user_profile-page")),
				),
				ui.Row(
					ui.Button("cc-sample", "Load sample", "secondary"),
					ui.Button("cc-clear", "Clear", "quiet"),
				),
				h.P(h.ID("cc-empty"), h.Class("hint"), g.Text("Nothing to convert yet. Type or paste some text, one item per line, or load the sample.")),
				ui.Status("cc-status"),
				h.Ul(h.ID("cc-warnings"), h.Class("cc-warnings"), h.Aria("label", "Warnings about the text"), ui.Hidden()),
			),
			ui.Panel(
				ui.Label("Every case"),
				h.Div(h.Class("cc-outputs"), g.Group(outputs)),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("URL slug"),
				ui.Field("cc-sep", "Separator",
					h.Select(h.ID("cc-sep"),
						h.Option(h.Value("-"), h.Selected(), g.Text("Hyphen (-)")),
						h.Option(h.Value("_"), g.Text("Underscore (_)")),
					),
				),
				ui.Field("cc-max", "Maximum length",
					h.Input(h.Type("text"), h.ID("cc-max"), h.Class("mono"), g.Attr("inputmode", "numeric"), h.AutoComplete("off"), h.Placeholder("No limit")),
				),
				ui.Hint(g.Text("A slug is cut at a whole word when it is longer than the maximum.")),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How words are found")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Spaces, punctuation, underscores, hyphens and dots separate words, and so does a capital after a lower-case letter: userID is user and ID.")),
					h.Li(g.Text("A run of capitals ends before the last one when a lower-case letter follows: XMLHttpRequest is XML, Http and Request.")),
					h.Li(g.Text("A slug is ASCII only. Accented Latin letters are written without their accents, so Café naïve becomes cafe-naive. Other scripts cannot be written in a slug.")),
					h.Li(g.Text("Title Case and Sentence case keep the punctuation of text with spaces. A single word or identifier is split into words first.")),
					h.Li(g.Text("Everything is converted in your browser. Nothing is sent anywhere.")),
				),
			),
		},
	)
}
