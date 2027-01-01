package documentconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// formats are the choices of the output format, in the order shown.
var formats = [][2]string{
	{"pdf", "PDF (.pdf)"},
	{"docx", "Word document (.docx)"},
	{"md", "Markdown (.md)"},
	{"html", "HTML page (.html)"},
	{"txt", "Plain text (.txt)"},
}

// pageSizes are the paper sizes of a PDF or Word document.
var pageSizes = [][2]string{
	{"a4", "A4 (210 × 297 mm)"},
	{"letter", "US Letter (8.5 × 11 in)"},
}

func options(id, label string, choices [][2]string, attrs ...g.Node) g.Node {
	nodes := make([]g.Node, len(choices))
	for i, c := range choices {
		nodes[i] = h.Option(h.Value(c[0]), g.Text(c[1]))
	}
	return ui.Field(id, label, h.Select(h.ID(id), g.Group(attrs), g.Group(nodes)))
}

func page() g.Node {
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Label("Document"),
				ui.Dropzone("dc-drop", "dc-file", "Drop a document here or choose a file",
					"A .docx, .pdf, .md, .html or .txt file. Or paste Markdown, HTML or text below.",
					h.Accept(".docx,.pdf,.md,.markdown,.html,.htm,.txt,application/vnd.openxmlformats-officedocument.wordprocessingml.document,application/pdf,text/markdown,text/html,text/plain")),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("dc-input"), g.Text("Or paste Markdown, HTML or text")),
						h.Span(h.Class("pane-tools"),
							ui.Button("dc-sample-md", "Load sample Markdown", "secondary"),
							ui.Button("dc-sample-html", "Load sample HTML", "secondary"),
							ui.Button("dc-clear", "Clear", "quiet"),
						),
					),
					h.Textarea(h.ID("dc-input"), h.Class("mono dc-input"), h.SpellCheck("false"), h.AutoComplete("off"),
						h.Placeholder("# A title\n\nSome **bold** text and a list:\n\n- one\n- two")),
				),
				ui.Status("dc-status"),
			),
			ui.Panel(
				ui.Label("Preview"),
				h.Div(h.ID("dc-banner"), h.Class("dc-banner"), h.Role("alert"), ui.Hidden(),
					h.P(h.Class("dc-banner-title"), g.Text("This PDF has no text to convert")),
					h.P(g.Text("It looks like a scan or a set of pictures. Reading the letters of a picture needs optical character recognition, which this tool does not do, so it will not pretend to convert it. Run the file through an OCR tool first.")),
				),
				h.P(h.ID("dc-summary"), h.Class("dc-summary"), h.Role("status"), ui.Hidden()),
				h.Div(h.ID("dc-preview"), h.Class("dc-preview"), ui.Hidden()),
				h.P(h.ID("dc-preview-note"), h.Class("hint"), ui.Hidden()),
				h.P(h.ID("dc-preview-empty"), h.Class("hint"), g.Text("Choose or paste a document to see its structure here.")),
				h.Div(h.ID("dc-notes"), h.Class("dc-notes"), ui.Hidden(),
					h.P(h.Class("dc-notes-title"), g.Text("What did not carry over")),
					h.Ul(h.ID("dc-notes-list"), h.Class("dc-notes-list")),
				),
			),
			ui.Panel(
				ui.Label("Convert"),
				h.Div(h.Class("toolbar"),
					options("dc-format", "Convert to", formats),
					h.Div(h.ID("dc-page-field"), h.Class("dc-option"), options("dc-page-size", "Page size", pageSizes)),
				),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("dc-output"), g.Text("Result")),
						h.Span(h.Class("pane-tools"),
							h.Span(h.ID("dc-output-size"), h.Class("pane-size")),
							ui.Button("dc-copy", "Copy", "secondary", h.Disabled()),
							ui.Button("dc-download", "Download", "primary", h.Disabled()),
						),
					),
					h.Textarea(h.ID("dc-output"), h.Class("mono dc-output"), h.ReadOnly(), h.SpellCheck("false"),
						h.Placeholder("The converted text appears here. PDF and Word files are saved with Download.")),
					h.P(h.ID("dc-output-note"), h.Class("hint"), ui.Hidden()),
				),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("What it reads and writes"),
				ui.Spec(
					[2]string{"Reads", "DOCX, text-based PDF, Markdown, HTML and plain text"},
					[2]string{"Writes", "PDF, DOCX, Markdown, HTML and plain text"},
					[2]string{"Structure", "Headings, paragraphs, bold, italic, underline, code, links, lists, tables, quotes, code blocks and pictures"},
					[2]string{"PDF", "Guesses headings from font size, joins lines into paragraphs and finds simple tables"},
					[2]string{"Not done", "Scanned PDFs (no OCR), page layout, columns, fonts, colours and macros"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your file is handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The conversion runs in a script in your browser. Nothing is uploaded, and a file you choose is read but never sent.")),
					h.Li(g.Text("A Word document is a ZIP package, so it is unpacked with limits: at most 2,000 entries, 192 MiB once unpacked, and a compression ratio of 200 to 1. A file beyond them is refused as a possible zip bomb.")),
					h.Li(g.Text("The XML inside is read without entities, so a file cannot expand text or reach another file. A PDF is read with limits on its objects, pages and nesting, and a loop of objects that point to each other is cut off.")),
					h.Li(g.Text("Encrypted and password-protected PDFs, old binary .doc files and PDFs that hold only pictures are refused with a clear message instead of a wrong result.")),
					h.Li(g.Text("The preview is built from text only. A link is kept only when it is http, https, mailto or tel, and HTML you paste is never run: scripts, styles and frames are dropped.")),
					h.Li(g.Text("A PDF made here uses the standard Helvetica and Courier fonts, so letters outside Western European scripts become a question mark, and the page says so in the notes.")),
				),
			),
		},
	)
}
