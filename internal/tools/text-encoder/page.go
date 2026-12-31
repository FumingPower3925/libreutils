package textencoder

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/textencode"
)

// modeLabels names every mode of the engine for the format menu.
var modeLabels = map[string]string{
	textencode.ModeBase64:       "Base64 (RFC 4648)",
	textencode.ModeBase64URL:    "Base64URL (URL-safe)",
	textencode.ModeURL:          "URL (whole address)",
	textencode.ModeURLComponent: "URL component (encodeURIComponent)",
	textencode.ModeHTML:         "HTML entities",
	textencode.ModeUnicode:      `Unicode escapes (\uXXXX)`,
	textencode.ModeHex:          "Hexadecimal",
	textencode.ModeBinary:       "Binary",
	textencode.ModeJSON:         "JSON string literal",
	textencode.ModeGoC:          "Go / C string literal",
	textencode.ModeRegex:        "Regex special characters",
	textencode.ModeShell:        "Shell POSIX (single-quoted)",
}

var encodingModes = []string{
	textencode.ModeBase64,
	textencode.ModeBase64URL,
	textencode.ModeURL,
	textencode.ModeURLComponent,
	textencode.ModeHTML,
	textencode.ModeUnicode,
	textencode.ModeHex,
	textencode.ModeBinary,
}

var escapeModes = []string{
	textencode.ModeJSON,
	textencode.ModeGoC,
	textencode.ModeRegex,
	textencode.ModeShell,
}

var entityCategories = []struct {
	id, label string
}{
	{"all", "All"},
	{"punctuation", "Punctuation"},
	{"currency", "Currency"},
	{"arrows", "Arrows"},
	{"math", "Math"},
	{"greek", "Greek"},
	{"symbols", "Symbols"},
	{"accents", "Accents"},
}

const searchGlyph = "M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM15.5 15.5 20 20"

func modeOptions(modes []string) g.Node {
	return g.Map(modes, func(mode string) g.Node {
		return h.Option(h.Value(mode), g.Text(modeLabels[mode]))
	})
}

func page() g.Node {
	return ui.Panel(
		ui.Tabs("Text encoder workspace",
			ui.Tab{ID: "te-tab-text", Label: "Text & Escape", Panel: textPanel()},
			ui.Tab{ID: "te-tab-file", Label: "File \u2194 Base64 / Data URI", Panel: filePanel()},
			ui.Tab{ID: "te-tab-entities", Label: "HTML Entities", Panel: entitiesPanel()},
		),
	)
}

func textPanel() g.Node {
	return g.Group{
		h.Div(h.Class("toolbar te-toolbar"),
			h.Div(h.Class("te-toolbar-fields"),
				ui.Field("te-mode", "Format",
					h.Select(h.ID("te-mode"),
						h.OptGroup(h.LabelAttr("Encodings"), modeOptions(encodingModes)),
						h.OptGroup(h.LabelAttr("Escape / Unescape"), modeOptions(escapeModes)),
					),
				),
				h.Div(h.ID("te-opt-b64url"), h.Class("te-toolbar-opt"), ui.Hidden(),
					ui.Checkbox("te-b64url-nopad", "No padding (=)", true),
				),
				h.Div(h.ID("te-opt-html"), h.Class("te-toolbar-opt"), ui.Hidden(),
					ui.Field("te-html-style", "Entity style",
						h.Select(h.ID("te-html-style"),
							h.Option(h.Value(textencode.HTMLStyleNamed), g.Text("Named (minimal)")),
							h.Option(h.Value(textencode.HTMLStyleHex), g.Text("Hex (&#x…;)")),
							h.Option(h.Value(textencode.HTMLStyleDecimal), g.Text("Decimal (&#…;)")),
						),
					),
				),
			),
			ui.Row(
				ui.Button("te-encode", "Encode", "primary"),
				ui.Button("te-decode", "Decode", "secondary"),
				ui.Button("te-swap", "Swap", "secondary"),
				ui.Button("te-clear", "Clear", "secondary"),
			),
		),
		h.Div(h.Class("grid-2 panes"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("te-input"), g.Text("Input")),
					h.Span(h.ID("te-input-size"), h.Class("pane-size"), g.Text("0 chars · 0 B")),
				),
				h.Textarea(h.ID("te-input"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("Text to encode, decode, escape, or unescape")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("te-output"), g.Text("Output")),
					h.Span(h.Class("pane-tools"),
						h.Span(h.ID("te-output-size"), h.Class("pane-size"), g.Text("0 chars · 0 B")),
						ui.CopyButton("te-output", "Copy output"),
					),
				),
				h.Textarea(h.ID("te-output"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false"),
					h.Placeholder("The result appears here")),
			),
		),
		ui.Status("te-status"),
		h.Details(h.ID("te-compare"), h.Class("details-inline"),
			h.Summary(g.Text("Compare all encodings")),
			h.P(h.ID("te-compare-empty"), h.Class("hint"), g.Text("Enter text above to compare encodings side by side.")),
			h.Div(h.ID("te-compare-wrap"), ui.Hidden(),
				ui.Table("Current input encoded in every format", "te-compare-body", "Format", "Encoded output", "Copy"),
			),
		),
	}
}

func filePanel() g.Node {
	return g.Group{
		h.Div(h.Class("te-section"),
			ui.Label("File to Base64 / Data URI"),
			ui.Dropzone("te-file-drop", "te-file-input", "Drop a file here, or choose one",
				"Up to 20 MiB. Encoded locally in your browser; nothing is uploaded."),
			h.Div(h.Class("toolbar te-toolbar"),
				ui.Field("te-file-format", "Output format",
					h.Select(h.ID("te-file-format"),
						h.Option(h.Value("datauri"), g.Text("Data URI (data:<mime>;base64,…)")),
						h.Option(h.Value("base64"), g.Text("Raw Base64 (RFC 4648)")),
						h.Option(h.Value("base64url"), g.Text("Raw Base64URL (no padding)")),
						h.Option(h.Value("img"), g.Text(`HTML <img src="…">`)),
						h.Option(h.Value("css"), g.Text("CSS url(…)")),
					),
				),
				ui.Row(
					ui.Button("te-file-copy", "Copy output", "primary", h.Disabled()),
					ui.Button("te-file-download-txt", "Download .txt", "secondary", h.Disabled()),
					ui.Button("te-file-clear", "Clear", "quiet"),
				),
			),
			h.Div(h.ID("te-file-preview-wrap"), h.Class("te-preview"), ui.Hidden(),
				h.Div(h.Class("te-preview-thumb"),
					h.Img(h.ID("te-file-preview"), h.Class("te-preview-img"), h.Alt("Preview of selected image")),
				),
				h.Div(h.Class("te-preview-info"),
					h.P(h.ID("te-file-preview-name"), h.Class("te-preview-name mono")),
					h.P(h.ID("te-file-preview-meta"), h.Class("hint mono")),
				),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("te-file-output"), g.Text("Encoded output")),
					h.Span(h.ID("te-file-output-size"), h.Class("pane-size"), g.Text("0 chars")),
				),
				h.Textarea(h.ID("te-file-output"), h.Class("mono"), h.ReadOnly(), h.SpellCheck("false"),
					h.Placeholder("Drop or choose a file above to generate Base64 or a Data URI")),
			),
			ui.Status("te-file-status"),
		),
		h.Div(h.Class("te-section te-section-sep"),
			ui.Label("Base64 / Data URI to File"),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("te-b64file-input"), g.Text("Base64 or Data URI")),
					h.Span(h.ID("te-b64file-size"), h.Class("pane-size"), g.Text("0 chars")),
				),
				h.Textarea(h.ID("te-b64file-input"), h.Class("mono"), h.SpellCheck("false"), h.AutoComplete("off"),
					h.Placeholder("Paste raw Base64, Base64URL, or a data:<mime>;base64,… URI")),
			),
			h.Ul(h.ID("te-b64file-meta"), h.Class("jf-stats"), h.Aria("label", "Detected file details"), ui.Hidden(),
				h.Li(h.Span(h.Class("jf-stat-label"), g.Text("MIME")), h.Strong(h.ID("te-b64file-mime"), g.Text("–"))),
				h.Li(h.Span(h.Class("jf-stat-label"), g.Text("Detected from")), h.Strong(h.ID("te-b64file-source"), g.Text("–"))),
				h.Li(h.Span(h.Class("jf-stat-label"), g.Text("Decoded size")), h.Strong(h.ID("te-b64file-bytes"), g.Text("–"))),
			),
			h.Div(h.ID("te-b64file-preview-wrap"), h.Class("te-preview"), ui.Hidden(),
				h.Div(h.Class("te-preview-thumb"),
					h.Img(h.ID("te-b64file-preview"), h.Class("te-preview-img"), h.Alt("Preview of decoded image")),
				),
				h.Div(h.Class("te-preview-info"),
					h.P(h.ID("te-b64file-preview-meta"), h.Class("hint mono")),
				),
			),
			h.Div(h.Class("toolbar te-toolbar te-toolbar-plain"),
				ui.Field("te-b64file-name", "Download filename",
					h.Input(h.Type("text"), h.ID("te-b64file-name"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
						h.Placeholder("decoded.bin")),
				),
				ui.Row(
					ui.Button("te-b64file-download", "Download decoded file", "primary", h.Disabled()),
					ui.Button("te-b64file-clear", "Clear", "quiet"),
				),
			),
			ui.Status("te-b64file-status"),
		),
	}
}

func entitiesPanel() g.Node {
	catButtons := make([]g.Node, 0, len(entityCategories))
	for i, cat := range entityCategories {
		pressed := "false"
		if i == 0 {
			pressed = "true"
		}
		catButtons = append(catButtons, h.Button(
			h.Type("button"),
			h.Class("category-btn"),
			h.Data("entity-cat", cat.id),
			h.Aria("pressed", pressed),
			g.Text(cat.label),
		))
	}
	return g.Group{
		h.Div(h.Class("browser-bar"),
			h.Div(h.Class("browser-search"),
				h.Label(h.For("te-entity-search"), h.Class("sr-only"), g.Text("Search HTML entities")),
				ui.Glyph("search-icon", searchGlyph),
				h.Input(h.Type("search"), h.ID("te-entity-search"), h.Class("search-input"),
					h.Placeholder("Search symbol, name, code, or description (e.g. mdash, arrow, 8212, €)"),
					h.AutoComplete("off"), h.SpellCheck("false")),
				h.Button(h.Type("button"), h.ID("te-entity-search-clear"), h.Class("search-clear"),
					h.Aria("label", "Clear search"), ui.Hidden(), g.Text("Clear")),
			),
			h.P(h.ID("te-entity-tally"), h.Class("browser-tally"), h.Role("status")),
		),
		h.Div(h.ID("te-entity-cats"), h.Class("category-nav te-entity-cats"), h.Role("group"), h.Aria("label", "Entity categories"),
			g.Group(catButtons),
		),
		h.Div(h.ID("te-entity-table-wrap"), h.Class("te-entity-wrap"),
			ui.Table("Curated HTML entity reference", "te-entity-body", "Glyph", "Named", "Decimal", "Hex", "Description"),
		),
		h.P(h.ID("te-entity-empty"), h.Class("empty-state"), ui.Hidden(), g.Text("No HTML entities match that search.")),
		ui.Status("te-entity-status"),
	}
}
