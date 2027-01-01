package unicodeinspector

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

type sample struct{ key, label string }

var samples = []sample{
	{"mixed", "Catalan, CJK and Emoji ZWJ"},
	{"hidden", "Trojan Source BiDi and ZWSP"},
	{"norm", "Homoglyphs and Normalization"},
}

func stat(id, label string) g.Node {
	return h.Div(h.Class("uc-stat"),
		h.Dt(h.Class("uc-stat-label"), g.Text(label)),
		h.Dd(h.ID(id), h.Class("uc-stat-value mono"), g.Text("0")),
	)
}

func charsPanel() g.Node {
	return g.Group{
		ui.Checkbox("uc-only-flagged", "Show only invisible, BiDi or homoglyph characters", false),
		ui.Table("Unicode code points in the input", "uc-chars-body",
			"#", "Glyph", "Code point", "UTF-8", "UTF-16", "Block / Script", "Category", "HTML", "Go / JS escape",
		),
		h.P(h.ID("uc-chars-empty"), h.Class("hint"), g.Text("Paste or load sample text above to inspect every code point.")),
	}
}

func normPanel() g.Node {
	return g.Group{
		h.P(h.Class("hint"), g.Text("Compare canonical (NFC, NFD) and compatibility (NFKC, NFKD) Unicode normalization forms side-by-side.")),
		h.Div(h.ID("uc-norm-grid"), h.Class("uc-norm-grid"), ui.Hidden()),
		h.P(h.ID("uc-norm-empty"), h.Class("hint"), g.Text("Enter text above to compare NFC, NFD, NFKC and NFKD forms.")),
	}
}

func page() g.Node {
	sampleBtns := make([]g.Node, len(samples))
	for i, s := range samples {
		sampleBtns[i] = ui.Button("uc-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}

	return ui.Bench(
		ui.Panel(
			ui.Field("uc-input", "Text to inspect",
				h.Textarea(h.ID("uc-input"), h.Class("mono"), h.Rows("4"), h.SpellCheck("false"),
					h.Placeholder("Paste any text: ASCII, accented characters, CJK, emoji ZWJ sequences, zero-width or BiDi characters")),
			),
			h.Div(h.Class("field"),
				h.Span(h.Class("uc-label"), g.Text("Load sample")),
				ui.Row(g.Group(sampleBtns)),
			),
			ui.Row(
				ui.CopyButton("uc-input", "Copy text"),
				ui.Button("uc-strip", "Strip invisible chars", "primary", h.Disabled()),
				ui.Button("uc-clear", "Clear", "quiet"),
			),
			h.Dl(h.Class("uc-stats"), h.Aria("label", "Text summary"),
				stat("uc-stat-cps", "Code points"),
				stat("uc-stat-utf8", "UTF-8 bytes"),
				stat("uc-stat-utf16", "UTF-16 units"),
				stat("uc-stat-inv", "Invisible / BiDi"),
				stat("uc-stat-homo", "Homoglyphs"),
			),
			h.Div(h.ID("uc-banner"), h.Class("uc-banner"), h.Role("region"), h.Aria("label", "Hidden and confusable character warnings"), ui.Hidden(),
				h.P(h.Class("uc-banner-title"), g.Text("Hidden or confusable characters detected")),
				h.Ul(h.ID("uc-warnings"), h.Class("uc-warnings")),
			),
			ui.Status("uc-status"),
			ui.Tabs("Unicode inspection views",
				ui.Tab{ID: "uc-tab-chars", Label: "Code points", Panel: charsPanel()},
				ui.Tab{ID: "uc-tab-norm", Label: "Normalization (NFC / NFD / NFKC / NFKD)", Panel: normPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("What it detects"),
				ui.Spec(
					[2]string{"Encodings", "Code point, UTF-8 hex bytes and UTF-16 code units"},
					[2]string{"Metadata", "Unicode block, script, general category, HTML and Go/JS escapes"},
					[2]string{"BiDi / Trojan Source", "RLO, LRO, RLE, LRE, PDF, RLI, LRI, FSI, PDI, LRM, RLM"},
					[2]string{"Invisible", "ZWSP, ZWNJ, ZWJ, WJ, SHY, BOM (U+FEFF) and Tag chars"},
					[2]string{"Homoglyphs", "Cyrillic and Greek lookalikes mixed with Latin text"},
					[2]string{"Normalization", "Side-by-side NFC, NFD, NFKC and NFKD comparison"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("About invisible and confusable text")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Everything runs locally in your browser. Nothing is transmitted or stored.")),
					h.Li(g.Text("Bidirectional override characters such as RLO (U+202E) can reverse rendered characters in editors and terminals, enabling Trojan Source attacks.")),
					h.Li(g.Text("Mixed-script homoglyphs replace ASCII letters with visually identical Cyrillic or Greek letters.")),
					h.Li(g.Text("Strip invisible chars removes zero-width characters, BiDi controls, BOMs and Unicode Tag characters while preserving visible text.")),
				),
			),
		},
	)
}
