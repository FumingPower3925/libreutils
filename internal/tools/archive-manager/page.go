package archivemanager

import (
	"fmt"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
)

// maxMiB is the largest archive the page opens, and the most it packs.
const maxMiB = 256

// formatLabels names the formats that can be written.
var formatLabels = map[archive.Format]string{
	archive.FormatZIP:   "ZIP (opens everywhere)",
	archive.FormatTarGz: "TAR.GZ (compressed tarball)",
	archive.FormatTAR:   "TAR (no compression)",
	archive.FormatGzip:  "GZ (one file, compressed)",
}

func page() g.Node {
	var formats []g.Node
	for _, format := range archive.CreatableFormats() {
		formats = append(formats, h.Option(h.Value(string(format)), g.Text(formatLabels[format])))
	}
	return ui.Bench(
		ui.Panel(
			ui.Tabs("What to do",
				ui.Tab{ID: "am-tab-open", Label: "Open an archive", Panel: g.Group{
					ui.Dropzone("am-drop", "am-file", "Drop an archive here, or choose one",
						fmt.Sprintf("ZIP, TAR, TAR.GZ, TAR.BZ2, GZ and BZ2, up to %d MiB.", maxMiB),
						h.Accept(".zip,.tar,.tgz,.gz,.tbz,.tbz2,.bz2,application/zip,application/gzip,application/x-tar,application/x-bzip2")),
					h.Div(h.ID("am-listing"), h.Class("listing"), ui.Hidden(),
						h.Div(h.Class("listing-head"),
							h.Div(
								h.H2(h.ID("am-title"), h.Class("listing-title")),
								h.P(h.ID("am-summary"), h.Class("listing-summary")),
							),
							ui.Button("am-extract", "Extract the files", "primary"),
						),
						h.Ul(h.ID("am-notices"), h.Class("notice-list")),
						ui.Table("Contents of the archive", "am-entries", "Name", "Size", "Packed", "Modified"),
						h.P(h.ID("am-more"), h.Class("hint"), ui.Hidden()),
						h.Div(h.ID("am-extracted"), h.Class("listing"), ui.Hidden(),
							ui.Label("Extracted files"),
							ui.Table("Extracted files", "am-files", "Name", "Size", "Save"),
							h.P(h.ID("am-files-more"), h.Class("hint"), ui.Hidden()),
						),
					),
				}},
				ui.Tab{ID: "am-tab-create", Label: "Create an archive", Panel: g.Group{
					ui.Dropzone("am-add-drop", "am-add-file", "Drop files here, or choose them",
						fmt.Sprintf("Up to %d MiB together.", maxMiB), h.Multiple()),
					h.Div(h.ID("am-queue-box"), h.Class("listing"), ui.Hidden(),
						ui.Table("Files to pack", "am-queue", "Name", "Size", "Remove"),
						h.P(h.ID("am-queue-summary"), h.Class("hint")),
					),
					h.Div(h.Class("grid-2"),
						ui.Field("am-format", "Format", h.Select(h.ID("am-format"), g.Group(formats))),
						ui.Field("am-name", "Name of the archive",
							h.Input(h.Type("text"), h.ID("am-name"), h.Placeholder("archive"), h.AutoComplete("off"), h.SpellCheck("false"), h.MaxLength("100"))),
					),
					ui.Row(
						ui.Button("am-create", "Create the archive", "primary", h.Disabled()),
						ui.Button("am-clear", "Remove all", "secondary", h.Disabled()),
					),
				}},
			),
			ui.Status("am-status"),
		),
		ui.Panel(
			ui.Label("Formats"),
			ui.Spec(
				[2]string{"Opens", "ZIP, TAR, TAR.GZ, TAR.BZ2, GZ, BZ2"},
				[2]string{"Creates", "ZIP, TAR, TAR.GZ, GZ"},
				[2]string{"Size", fmt.Sprintf("up to %d MiB", maxMiB)},
				[2]string{"Files packed", "up to 2,000"},
			),
			ui.Hint(g.Text("Links, devices and entries whose paths would land outside the archive are never unpacked. They are left out, and listed.")),
		),
	)
}
