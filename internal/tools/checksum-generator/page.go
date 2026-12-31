package checksumgenerator

import (
	"slices"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
)

// algorithmLabels names every algorithm of the engine the way people write it.
var algorithmLabels = map[string]string{
	checksum.AlgoMD5:     "MD5",
	checksum.AlgoSHA1:    "SHA-1",
	checksum.AlgoSHA256:  "SHA-256",
	checksum.AlgoSHA384:  "SHA-384",
	checksum.AlgoSHA512:  "SHA-512",
	checksum.AlgoSHA3256: "SHA3-256",
	checksum.AlgoSHA3512: "SHA3-512",
}

// defaultAlgorithms are ticked when the page opens.
var defaultAlgorithms = []string{checksum.AlgoMD5, checksum.AlgoSHA1, checksum.AlgoSHA256, checksum.AlgoSHA512}

func page() g.Node {
	var boxes []g.Node
	for _, algorithm := range checksum.Algorithms() {
		boxes = append(boxes, ui.Checkbox("cs-algo-"+algorithm, algorithmLabels[algorithm], slices.Contains(defaultAlgorithms, algorithm),
			h.Data("algo", algorithm), h.Data("label", algorithmLabels[algorithm])))
	}
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Tabs("What to hash",
					ui.Tab{ID: "cs-tab-file", Label: "File", Panel: g.Group{
						ui.Dropzone("cs-drop", "cs-file", "Drop a file here, or choose one",
							"Any size. The file is read in pieces, so it never has to fit in memory."),
						h.Div(h.ID("cs-progress-row"), h.Class("row progress-row"), ui.Hidden(),
							h.Progress(h.ID("cs-progress"), h.Class("grow"), h.Max("1"), h.Value("0"), h.Aria("label", "Progress")),
							h.Span(h.ID("cs-progress-text"), h.Class("hint mono")),
							ui.Button("cs-cancel", "Cancel", "secondary"),
						),
					}},
					ui.Tab{ID: "cs-tab-text", Label: "Text", Panel: g.Group{
						ui.Field("cs-text", "Text", h.Textarea(h.ID("cs-text"), h.Class("mono"), h.Rows("5"), h.SpellCheck("false"))),
						ui.Row(ui.Button("cs-hash-text", "Compute checksums", "primary")),
					}},
				),
				ui.Status("cs-status"),
			),
			h.Section(h.ID("cs-result-panel"), h.Class("panel"), ui.Hidden(),
				h.H2(h.ID("cs-result-title"), h.Class("panel-label"), g.Text("Checksums")),
				ui.Table("Computed checksums", "cs-results", "Algorithm", "Checksum", "Copy"),
				h.Div(h.Class("verify"),
					ui.Field("cs-expected", "Compare with a checksum you were given",
						h.Input(h.Type("text"), h.ID("cs-expected"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
							h.Placeholder("Paste the expected checksum")),
					),
					ui.Status("cs-verify"),
				),
			),
		},
		ui.Panel(
			h.FieldSet(h.ID("cs-algorithms"), h.Class("options options-stack"),
				h.Legend(h.Class("panel-label"), g.Text("Algorithms")),
				g.Group(boxes),
			),
			ui.Hint(g.Text("MD5 and SHA-1 catch accidental damage but can be forged on purpose. To check that a download is genuine, use SHA-256 or stronger.")),
		),
	)
}
