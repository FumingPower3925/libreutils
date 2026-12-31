package checksumgenerator

import (
	"fmt"
	"slices"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/checksum/algorithms"
)

// tier says how far a checksum can be trusted, as the page words it.
func tier(info algorithms.Info) string {
	switch info.Group {
	case algorithms.GroupFast:
		return "checksum"
	case algorithms.GroupLegacy:
		return "legacy"
	default:
		return "strong"
	}
}

// algorithmBox is the checkbox of one algorithm. The script reads everything
// it needs about the algorithm from these attributes, so the list of
// algorithms is written down once, in the checksum package.
func algorithmBox(info algorithms.Info) g.Node {
	return ui.Checkbox("cs-algo-"+info.ID, info.Label, slices.Contains(algorithms.Defaults(), info.ID),
		h.Data("algo", info.ID), h.Data("label", info.Label), h.Data("hexlen", fmt.Sprint(info.HexLen)),
		h.Data("tier", tier(info)), h.Data("group", info.Group))
}

func algorithmGroups() []g.Node {
	catalog := algorithms.Catalog()
	var out []g.Node
	for _, group := range algorithms.Groups() {
		var boxes []g.Node
		for _, info := range catalog {
			if info.Group == group.ID {
				boxes = append(boxes, algorithmBox(info))
			}
		}
		out = append(out, h.Div(h.Class("algo-group"), h.Role("group"), h.Aria("labelledby", "cs-group-"+group.ID),
			h.Div(h.Class("algo-group-head"),
				h.Span(h.ID("cs-group-"+group.ID), h.Class("algo-group-name"), g.Text(group.Label)),
				h.Button(h.Type("button"), h.ID("cs-group-toggle-"+group.ID), h.Class("btn btn-quiet"),
					h.Data("group-toggle", group.ID), g.Text("All")),
			),
			h.P(h.Class("hint algo-group-note"), g.Text(group.Note)),
			h.Div(h.Class("algo-grid"), g.Group(boxes)),
		))
	}
	return out
}

func page() g.Node {
	return ui.Bench(
		g.Group{
			ui.Panel(
				ui.Tabs("What to hash",
					ui.Tab{ID: "cs-tab-file", Label: "File", Panel: g.Group{
						ui.Dropzone("cs-drop", "cs-file", "Drop a file here, or choose one",
							"Any size. The file is read in pieces of 1 MiB, so it never has to fit in memory."),
						h.Div(h.ID("cs-progress-row"), h.Class("row progress-row"), ui.Hidden(),
							h.Progress(h.ID("cs-progress"), h.Class("grow"), h.Max("1"), h.Value("0"), h.Aria("label", "Progress")),
							h.Span(h.ID("cs-progress-text"), h.Class("hint mono")),
							ui.Button("cs-cancel", "Cancel", "secondary"),
						),
					}},
					ui.Tab{ID: "cs-tab-text", Label: "Text", Panel: g.Group{
						ui.Field("cs-text", "Text", h.Textarea(h.ID("cs-text"), h.Class("mono"), h.Rows("5"), h.SpellCheck("false"))),
						ui.Hint(g.Text("Checksums update as you type. The text is hashed as UTF-8, exactly as you see it.")),
					}},
				),
				ui.Status("cs-status"),
			),
			h.Section(h.ID("cs-result-panel"), h.Class("panel"), ui.Hidden(),
				h.Div(h.Class("result-head"),
					h.H2(h.ID("cs-result-title"), h.Class("panel-label"), g.Text("Checksums")),
					h.Div(h.Class("result-tools"),
						ui.Checkbox("cs-upper", "Uppercase", false),
						h.Button(h.Type("button"), h.ID("cs-copy-all"), h.Class("btn btn-secondary btn-small"), g.Text("Copy all")),
					),
				),
				ui.Table("Computed checksums", "cs-results", "Algorithm", "Checksum", "Copy"),
				h.Div(h.Class("verify"),
					ui.Field("cs-expected", "Compare with a checksum you were given",
						h.Input(h.Type("text"), h.ID("cs-expected"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
							h.Placeholder("Paste a checksum, or a line from a .sha256 file")),
					),
					ui.Hint(g.Text("Case and spaces do not matter. A line of sha256sum output, or SHA256 (file) = digest, works too: the algorithm is found from the length, and ticked and computed for you.")),
					ui.Status("cs-verify"),
				),
			),
		},
		g.Group{
			ui.Panel(
				ui.Label("Algorithms"),
				h.Div(h.Class("preset-row"), h.Role("group"), h.Aria("label", "Choose algorithms"),
					h.Button(h.Type("button"), h.ID("cs-preset-default"), h.Class("btn btn-secondary btn-small"), g.Text("Default")),
					h.Button(h.Type("button"), h.ID("cs-preset-all"), h.Class("btn btn-secondary btn-small"), g.Text("All")),
					h.Button(h.Type("button"), h.ID("cs-preset-none"), h.Class("btn btn-secondary btn-small"), g.Text("None")),
					h.Span(h.ID("cs-selected-count"), h.Class("hint mono preset-count")),
				),
				h.Div(h.ID("cs-algorithms"), g.Group(algorithmGroups())),
			),
			ui.Panel(
				ui.Label("Engine"),
				ui.Spec(
					[2]string{"Algorithms", fmt.Sprintf("%d, one pass for all", len(algorithms.Catalog()))},
					[2]string{"Files", "any size, in 1 MiB pieces"},
					[2]string{"Runs in", "a background worker"},
					[2]string{"Upload", "never"},
				),
				ui.Hint(g.Text("MD5, SHA-1 and the fast checksums catch accidental damage, but can be forged on purpose. To check that a download is genuine, use SHA-256, SHA3-256 or BLAKE3.")),
			),
		},
	)
}
