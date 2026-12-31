package uuidulidtool

import (
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/uuidulid"
)

var quantityPresets = []int{1, 5, 10, 25, 100}

func page() g.Node {
	return ui.Tabs("UUID and ULID mode",
		ui.Tab{ID: "uu-tab-generate", Label: "Generate", Panel: generatePanel()},
		ui.Tab{ID: "uu-tab-inspect", Label: "Inspect & Convert", Panel: inspectPanel()},
	)
}

func generatePanel() g.Node {
	presets := make([]g.Node, 0, len(quantityPresets))
	for _, n := range quantityPresets {
		s := strconv.Itoa(n)
		pressed := "false"
		if n == uuidulid.DefaultQuantity {
			pressed = "true"
		}
		presets = append(presets, h.Button(
			h.Type("button"),
			h.Class("btn btn-quiet uu-qty-preset"),
			h.Data("qty", s),
			h.Aria("pressed", pressed),
			g.Text(s),
		))
	}

	nsOptions := make([]g.Node, 0, len(uuidulid.Namespaces())+1)
	for _, ns := range uuidulid.Namespaces() {
		nsOptions = append(nsOptions, h.Option(h.Value(ns.ID), g.Text(ns.Label+" ("+ns.UUID[:8]+"…)")))
	}
	nsOptions = append(nsOptions, h.Option(h.Value("custom"), g.Text("Custom namespace UUID")))

	output := ui.Panel(
		h.Div(h.ID("uu-single-wrap"),
			h.Label(h.For("uu-output"), h.Class("panel-label"), g.Text("Generated identifier")),
			h.Div(h.Class("secret"),
				h.Input(h.Type("text"), h.ID("uu-output"), h.Class("mono secret-value uu-output-value"), h.ReadOnly(), h.AutoComplete("off"), h.SpellCheck("false")),
			),
			h.P(h.ID("uu-single-meta"), h.Class("uu-meta mono"), g.Text("–")),
			ui.Row(
				ui.Button("uu-regenerate", "Regenerate", "primary"),
				ui.CopyButton("uu-output", "Copy"),
				ui.Button("uu-inspect-single", "Inspect", "secondary"),
				ui.Button("uu-download-single", "Download .txt", "secondary"),
			),
		),
		h.Div(h.ID("uu-bulk-wrap"), ui.Hidden(),
			h.Div(h.Class("uu-bulk-head"),
				h.Div(
					ui.Label("Generated identifiers"),
					h.P(h.ID("uu-bulk-meta"), h.Class("uu-meta mono"), g.Text("–")),
				),
				h.Div(h.Class("uu-bulk-tools"),
					h.Select(h.ID("uu-export-format"), h.Class("uu-compact-select"), h.Aria("label", "Bulk export format"),
						g.Map(uuidulid.ExportFormats(), func(opt uuidulid.Option) g.Node {
							return h.Option(h.Value(opt.ID), g.Text(opt.Label))
						}),
					),
					ui.Button("uu-regenerate-bulk", "Regenerate", "primary"),
					ui.Button("uu-copy-all", "Copy all", "secondary"),
					ui.Button("uu-download-bulk", "Download .txt", "secondary"),
				),
			),
			h.Ol(h.ID("uu-bulk-list"), h.Class("uu-bulk-list"), h.Aria("label", "Generated identifiers")),
		),
		ui.Status("uu-gen-status"),
	)

	settings := ui.Panel(
		ui.Label("Settings"),
		ui.Field("uu-kind", "Format",
			h.Select(h.ID("uu-kind"), g.Map(uuidulid.Kinds(), func(opt uuidulid.Option) g.Node {
				return h.Option(h.Value(opt.ID), g.Text(opt.Label))
			})),
		),
		h.Div(h.ID("uu-qty-wrap"), h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("uu-qty"), g.Text("Quantity")),
				h.Output(h.ID("uu-qty-value"), h.Class("readout"), h.For("uu-qty"), g.Text(strconv.Itoa(uuidulid.DefaultQuantity))),
			),
			h.Input(h.Type("number"), h.ID("uu-qty"), h.Class("mono"),
				h.Min(strconv.Itoa(uuidulid.MinQuantity)), h.Max(strconv.Itoa(uuidulid.MaxQuantity)),
				h.Value(strconv.Itoa(uuidulid.DefaultQuantity)), g.Attr("inputmode", "numeric")),
			h.Div(h.Class("uu-qty-presets"), h.Role("group"), h.Aria("label", "Quantity presets"), g.Group(presets)),
		),
		h.Div(h.ID("uu-v5-fields"), ui.Hidden(),
			ui.Field("uu-ns", "Namespace", h.Select(h.ID("uu-ns"), g.Group(nsOptions))),
			h.Div(h.ID("uu-ns-custom-wrap"), ui.Hidden(),
				ui.Field("uu-ns-custom", "Custom namespace UUID",
					h.Input(h.Type("text"), h.ID("uu-ns-custom"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
						h.Placeholder(uuidulid.NamespaceDNS.String())),
				),
			),
			ui.Field("uu-name", "Name",
				h.Input(h.Type("text"), h.ID("uu-name"), h.Class("mono"), h.Value("www.example.com"), h.AutoComplete("off"), h.SpellCheck("false"),
					h.Placeholder("www.example.com")),
			),
		),
		h.Div(h.ID("uu-format-fields"),
			ui.Field("uu-style", "UUID format",
				h.Select(h.ID("uu-style"), g.Map(uuidulid.Styles(), func(opt uuidulid.Option) g.Node {
					return h.Option(h.Value(opt.ID), g.Text(opt.Label))
				})),
			),
			h.FieldSet(h.Class("options"),
				h.Legend(g.Text("Casing")),
				ui.Checkbox("uu-upper", "Uppercase (A–F)", false),
			),
		),
		h.P(h.ID("uu-kind-hint"), h.Class("hint"),
			g.Text("RFC 9562 time-ordered UUID. Monotonic within the same millisecond using Web Crypto.")),
	)

	return ui.Bench(output, settings)
}

func inspectPanel() g.Node {
	return ui.Panel(
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("uu-inspect-input"), g.Text("UUID or ULID")),
				h.Span(h.Class("pane-tools"),
					ui.Button("uu-inspect-sample", "Load sample", "secondary"),
					ui.Button("uu-inspect-clear", "Clear", "secondary"),
				),
			),
			h.Input(h.Type("text"), h.ID("uu-inspect-input"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
				h.Placeholder("Paste any UUID (v1–v8, compact, URN, braced) or 26-character ULID")),
		),
		h.Div(h.Class("uu-inspect-bar"),
			h.Span(h.ID("uu-validity"), h.Class("uu-pill"), h.Data("state", "empty"), g.Text("Empty")),
			h.Strong(h.ID("uu-type-label"), h.Class("uu-type-label"), g.Text("Waiting for input")),
			h.Span(h.ID("uu-type-summary"), h.Class("uu-type-summary")),
		),
		ui.Status("uu-inspect-status"),
		h.Div(h.ID("uu-inspect-result"), ui.Hidden(),
			h.Div(h.Class("uu-inspect-grid"),
				h.Div(h.Class("uu-inspect-col"),
					ui.Label("Metadata"),
					h.Dl(h.ID("uu-meta-spec"), h.Class("spec uu-spec")),
				),
				h.Div(h.Class("uu-inspect-col"),
					ui.Label("Canonical & converted forms"),
					h.Dl(h.ID("uu-forms-list"), h.Class("uu-forms")),
				),
			),
			h.Div(h.Class("uu-layout-section"),
				ui.Label("128-bit hex byte layout"),
				h.Div(h.ID("uu-byte-grid"), h.Class("uu-byte-grid"), h.Role("list"), h.Aria("label", "Hex byte layout")),
				h.Ul(h.ID("uu-byte-legend"), h.Class("uu-byte-legend"), h.Aria("label", "Byte field legend")),
			),
		),
	)
}
