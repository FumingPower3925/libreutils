package encodingconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

type sample struct{ key, label string }

var samples = []sample{
	{"win1252", "Windows-1252 (smart quotes and Euro)"},
	{"utf8bom", "UTF-8 with BOM (CRLF)"},
	{"utf16le", "UTF-16 LE with BOM"},
	{"mojibake", "Invalid UTF-8 bytes"},
}

func option(value, label string, selected bool) g.Node {
	return h.Option(h.Value(value), g.If(selected, h.Selected()), g.Text(label))
}

func stat(id, label, initial string) g.Node {
	return h.Div(h.Class("ec-stat"),
		h.Dt(h.Class("ec-stat-label"), g.Text(label)),
		h.Dd(h.ID(id), h.Class("ec-stat-value mono"), g.Text(initial)),
	)
}

func fileTab() g.Node {
	sampleBtns := make([]g.Node, len(samples))
	for i, s := range samples {
		sampleBtns[i] = ui.Button("ec-sample-"+s.key, s.label, "secondary", h.Data("sample", s.key))
	}
	return g.Group{
		ui.Dropzone("ec-dropzone", "ec-file", "Drop any text file here, or choose one", "Up to 20 MB; bytes stay on your device."),
		h.Div(h.Class("field"),
			h.Span(h.Class("ec-label"), g.Text("Or load a sample byte stream")),
			ui.Row(g.Group(sampleBtns)),
		),
	}
}

func hexTab() g.Node {
	return g.Group{
		ui.Field("ec-hex-input", "Hexadecimal bytes",
			h.Textarea(h.ID("ec-hex-input"), h.Class("mono"), h.Rows("4"), h.SpellCheck("false"),
				h.Placeholder("e.g. EF BB BF 43 61 66 C3 A9 0D 0A")),
		),
		ui.Row(
			ui.Button("ec-hex-load", "Inspect hex bytes", "primary"),
			ui.Button("ec-hex-clear", "Clear", "quiet"),
		),
	}
}

func base64Tab() g.Node {
	return g.Group{
		ui.Field("ec-b64-input", "Base64 bytes",
			h.Textarea(h.ID("ec-b64-input"), h.Class("mono"), h.Rows("4"), h.SpellCheck("false"),
				h.Placeholder("e.g. 77u/Q2Fmw6kNCg==")),
		),
		ui.Row(
			ui.Button("ec-b64-load", "Inspect Base64 bytes", "primary"),
			ui.Button("ec-b64-clear", "Clear", "quiet"),
		),
	}
}

func page() g.Node {
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Tabs("Input source",
					ui.Tab{ID: "ec-tab-file", Label: "File or sample", Panel: fileTab()},
					ui.Tab{ID: "ec-tab-hex", Label: "Hex bytes", Panel: hexTab()},
					ui.Tab{ID: "ec-tab-b64", Label: "Base64 bytes", Panel: base64Tab()},
				),
				ui.Status("ec-status"),
			),
			h.Div(h.ID("ec-results"), ui.Hidden(),
				ui.Panel(
					ui.Label("Detection summary"),
					h.Dl(h.Class("ec-stats"), h.Aria("label", "Detected encoding metadata"),
						stat("ec-stat-encoding", "Detected encoding", "–"),
						stat("ec-stat-confidence", "Confidence", "–"),
						stat("ec-stat-bom", "BOM", "None"),
						stat("ec-stat-eol", "Line endings", "None"),
						stat("ec-stat-utf8", "Strict UTF-8", "–"),
						stat("ec-stat-issues", "Invalid / U+FFFD", "0"),
					),
					h.P(h.ID("ec-reason"), h.Class("hint")),
					ui.Field("ec-source-enc", "Decode preview as",
						h.Select(h.ID("ec-source-enc"),
							option("", "Auto-detected encoding", true),
							option("utf-8", "UTF-8", false),
							option("utf-8-bom", "UTF-8 with BOM", false),
							option("utf-16le", "UTF-16 LE", false),
							option("utf-16be", "UTF-16 BE", false),
							option("utf-32le", "UTF-32 LE", false),
							option("utf-32be", "UTF-32 BE", false),
							option("windows-1252", "Windows-1252", false),
							option("iso-8859-1", "ISO-8859-1 (Latin-1)", false),
							option("iso-8859-15", "ISO-8859-15 (Latin-9)", false),
							option("ascii", "ASCII", false),
						),
					),
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("ec-preview"), g.Text("Decoded text preview")),
							ui.CopyButton("ec-preview", "Copy text"),
						),
						h.Textarea(h.ID("ec-preview"), h.Class("mono"), h.Rows("6"), h.ReadOnly(), h.SpellCheck("false")),
					),
				),
				ui.Panel(
					ui.Label("Convert and download"),
					h.Div(h.Class("grid-2"),
						ui.Field("ec-target-enc", "Target encoding",
							h.Select(h.ID("ec-target-enc"),
								option("utf-8", "UTF-8 (no BOM)", true),
								option("utf-8-bom", "UTF-8 with BOM", false),
								option("utf-16le", "UTF-16 LE (with BOM)", false),
								option("utf-16be", "UTF-16 BE (with BOM)", false),
								option("windows-1252", "Windows-1252", false),
								option("iso-8859-1", "ISO-8859-1 (Latin-1)", false),
								option("iso-8859-15", "ISO-8859-15 (Latin-9)", false),
							),
						),
						ui.Field("ec-target-eol", "Line endings",
							h.Select(h.ID("ec-target-eol"),
								option("preserve", "Preserve original", true),
								option("lf", "LF (Unix / macOS)", false),
								option("crlf", "CRLF (Windows)", false),
							),
						),
					),
					h.P(h.ID("ec-lossy-banner"), h.Class("ec-lossy-banner"), h.Role("status"), ui.Hidden()),
					h.P(h.ID("ec-out-meta"), h.Class("hint mono")),
					ui.Row(
						ui.Button("ec-download", "Convert and download", "primary"),
					),
				),
				ui.Panel(
					ui.Label("Byte-level hex and mojibake diagnostics"),
					h.Div(h.ID("ec-hex-dump"), h.Class("ec-hex-dump mono"), h.Aria("label", "Hex dump of first 256 bytes")),
					ui.Table("Invalid UTF-8 and replacement character diagnostics", "ec-diags-body", "Offset", "Byte", "Kind", "Detail"),
					h.P(h.ID("ec-diags-empty"), h.Class("hint"), g.Text("No invalid UTF-8 bytes or U+FFFD replacement characters found.")),
				),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("Supported encodings"),
				ui.Spec(
					[2]string{"BOM detection", "UTF-8 BOM, UTF-16 LE/BE, UTF-32 LE/BE"},
					[2]string{"Unicode", "Strict UTF-8, UTF-16 LE/BE, UTF-32 LE/BE"},
					[2]string{"Legacy 8-bit", "Windows-1252, ISO-8859-1 (Latin-1), ISO-8859-15 (Latin-9), ASCII"},
					[2]string{"Line endings", "Detects LF, CRLF, CR, Mixed; converts to LF, CRLF or Preserve"},
					[2]string{"Lossy safety", "Warns and counts '?' replacements when target cannot encode a character"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How detection works")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Files and bytes are inspected and re-encoded 100% locally in your browser.")),
					h.Li(g.Text("BOMs are checked first (UTF-32 before UTF-16), followed by null-byte UTF-16/32 patterns, 7-bit ASCII, strict RFC 3629 UTF-8, and single-byte Windows-1252 vs ISO-8859-15 vs ISO-8859-1 heuristics.")),
					h.Li(g.Text("Switch Decode preview as to compare how the exact same bytes read under different encodings when diagnosing mojibake.")),
				),
			),
		},
	)
}
