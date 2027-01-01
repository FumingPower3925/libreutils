package wordcounter

import (
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/wordcount"
)

// tiles are the figures shown under the text, with the id of the element
// that holds each.
var tiles = [][2]string{
	{"wc-words", "Words"},
	{"wc-chars", "Characters"},
	{"wc-chars-nospace", "Characters, no spaces"},
	{"wc-bytes", "UTF-8 bytes"},
	{"wc-graphemes", "Graphemes"},
	{"wc-runes", "Runes"},
	{"wc-sentences", "Sentences"},
	{"wc-paragraphs", "Paragraphs"},
	{"wc-lines", "Lines"},
	{"wc-reading", "Reading time"},
	{"wc-speaking", "Speaking time"},
	{"wc-flesch", "Flesch reading ease"},
	{"wc-grade", "Grade level"},
}

func tile(id, label string) g.Node {
	return h.Div(h.Class("wc-tile"),
		h.Dt(g.Text(label)),
		h.Dd(h.ID(id), h.Class("mono"), g.Text("0")),
		g.If(id == "wc-flesch", h.Span(h.ID("wc-flesch-label"), h.Class("wc-tile-note"), g.Text("Needs a sentence"))),
	)
}

func limits() g.Node {
	rows := make([]g.Node, len(wordcount.Limits))
	for i, l := range wordcount.Limits {
		id := "wc-limit-" + l.Key
		rows[i] = h.Li(h.ID(id+"-row"), h.Class("wc-limit"), h.Data("state", "ok"),
			h.Label(h.For(id), g.Text(l.Label)),
			h.Progress(h.ID(id), g.Attr("max", strconv.Itoa(l.Max)), g.Attr("value", "0")),
			h.Span(h.ID(id+"-text"), h.Class("wc-limit-text mono"), g.Text("0 / "+strconv.Itoa(l.Max))),
		)
	}
	return h.Ul(h.Class("wc-limits"), g.Group(rows))
}

func page() g.Node {
	cells := make([]g.Node, len(tiles))
	for i, t := range tiles {
		cells[i] = tile(t[0], t[1])
	}
	return ui.Bench(
		ui.Panel(
			ui.Field("wc-input", "Text",
				h.Textarea(h.ID("wc-input"), h.Rows("10"), h.SpellCheck("false"), h.Placeholder("Type or paste text to count it")),
			),
			ui.Row(
				ui.Button("wc-sample", "Load sample", "secondary"),
				ui.Button("wc-copy", "Copy stats summary", "secondary"),
				ui.Button("wc-clear", "Clear", "quiet"),
			),
			ui.Status("wc-status"),
			h.P(h.ID("wc-empty"), h.Class("hint"), g.Text("Nothing to count yet. Type or paste some text, or load the sample.")),
			h.Dl(h.Class("wc-tiles"), g.Group(cells)),
			ui.Label("Top keywords"),
			ui.Checkbox("wc-stopwords", "Ignore common English words and numbers", true),
			ui.Table("The words used most often", "wc-keywords-body", "#", "Word", "Count", "Share of words"),
			h.P(h.ID("wc-keywords-empty"), h.Class("hint"), g.Text("No words to list yet.")),
			h.P(h.ID("wc-keywords-note"), h.Class("hint")),
		),
		g.Group{
			ui.Panel(
				ui.Label("Character limits"),
				ui.Hint(g.Text("Counted in graphemes, the characters as you see them. Some platforms count a little differently.")),
				limits(),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How the text is counted")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("A word is a run of letters and digits. An apostrophe or hyphen between them keeps one word, as in don't and well-known.")),
					h.Li(g.Text("Reading time assumes 225 words a minute and speaking time 135.")),
					h.Li(g.Text("Flesch reading ease and the grade level are estimates for English text, from the length of sentences and the syllables of words.")),
					h.Li(g.Text("The text is counted in your browser. Nothing is sent or stored.")),
				),
			),
		},
	)
}
