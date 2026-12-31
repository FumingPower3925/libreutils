package archivemanager

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

type creatableFormat struct {
	id    string
	label string
}

// creatableFormats lists the formats offered in the Create tab in display
// order. tool_test.go enforces 1:1 parity with archive.CreatableFormats() so
// the host build (cmd/build) stays completely free of archive codec imports.
var creatableFormats = []creatableFormat{
	{id: "zip", label: "ZIP (opens everywhere)"},
	{id: "tar.gz", label: "TAR.GZ (gzip tarball)"},
	{id: "tar.zst", label: "TAR.ZST (Zstandard tarball)"},
	{id: "tar.xz", label: "TAR.XZ (XZ tarball)"},
	{id: "tar.bz2", label: "TAR.BZ2 (bzip2 tarball)"},
	{id: "tar", label: "TAR (no compression)"},
	{id: "gz", label: "GZ (one file, gzip)"},
	{id: "zst", label: "ZST (one file, Zstandard)"},
	{id: "xz", label: "XZ (one file, XZ)"},
	{id: "bz2", label: "BZ2 (one file, bzip2)"},
}

const searchGlyph = "M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM15.5 15.5 20 20"

func page() g.Node {
	var formats []g.Node
	for _, format := range creatableFormats {
		formats = append(formats, h.Option(h.Value(format.id), g.Text(format.label)))
	}
	return ui.Bench(
		ui.Panel(
			ui.Tabs("What to do",
				ui.Tab{ID: "am-tab-open", Label: "Open an archive", Panel: g.Group{
					ui.Dropzone("am-drop", "am-file", "Drop an archive here, or choose one",
						"ZIP, 7z, RAR, TAR, TAR.GZ, TAR.ZST, TAR.XZ, TAR.BZ2, TAR.LZ4, GZ, ZST, XZ, BZ2, LZ4 and BR.",
						h.Accept(".zip,.7z,.rar,.tar,.tgz,.gz,.tbz,.tbz2,.tb2,.bz2,.bz,.txz,.xz,.tzst,.zst,.zstd,.tlz4,.lz4,.br,application/zip,application/x-7z-compressed,application/vnd.rar,application/gzip,application/x-tar,application/x-bzip2,application/x-xz,application/zstd")),
					h.Div(h.ID("am-unlock"), h.Class("unlock-box"), ui.Hidden(),
						h.Div(h.Class("unlock-head"),
							h.H2(h.ID("am-unlock-title"), h.Class("unlock-title")),
							h.P(h.ID("am-unlock-desc"), h.Class("hint")),
						),
						h.Div(h.Class("unlock-controls"),
							ui.Field("am-unlock-password", "Archive password",
								h.Div(h.Class("input-group"),
									h.Input(h.Type("password"), h.ID("am-unlock-password"), h.Class("grow"),
										h.AutoComplete("off"), h.SpellCheck("false"), g.Attr("autocapitalize", "off")),
									ui.Button("am-unlock-show", "Show", "secondary", h.Aria("pressed", "false"), h.Aria("controls", "am-unlock-password")),
								),
							),
							ui.Row(
								ui.Button("am-unlock-submit", "Unlock archive", "primary"),
								ui.Button("am-unlock-cancel", "Clear", "secondary"),
							),
						),
						h.P(h.ID("am-unlock-error"), h.Class("status status-error"), h.Role("alert"), ui.Hidden()),
					),
					h.Div(h.ID("am-listing"), h.Class("listing"), ui.Hidden(),
						h.Div(h.Class("listing-head"),
							h.Div(
								h.H2(h.ID("am-title"), h.Class("listing-title")),
								h.P(h.ID("am-summary"), h.Class("listing-summary")),
							),
							h.Div(h.Class("listing-actions"),
								ui.Button("am-extract-folder", "Extract to folder", "primary", ui.Hidden()),
								ui.Button("am-extract", "Extract all", "primary"),
							),
						),
						h.Div(h.ID("am-confirm"), h.Class("confirm-box"), ui.Hidden(),
							h.P(h.ID("am-confirm-text"), h.Class("status status-warn")),
							ui.Row(
								ui.Button("am-confirm-go", "Extract anyway", "primary"),
								ui.Button("am-confirm-cancel", "Cancel", "secondary"),
							),
						),
						h.Ul(h.ID("am-notices"), h.Class("notice-list")),
						h.Div(h.Class("browser-bar"),
							h.Div(h.Class("browser-search"),
								h.Label(h.For("am-search"), h.Class("sr-only"), g.Text("Filter archive entries")),
								ui.Glyph("search-icon", searchGlyph),
								h.Input(h.Type("search"), h.ID("am-search"), h.Class("search-input"),
									h.Placeholder("Filter by path or filename"), h.AutoComplete("off"), h.SpellCheck("false")),
								h.Button(h.Type("button"), h.ID("am-search-clear"), h.Class("search-clear"), h.Aria("label", "Clear filter"), ui.Hidden(), g.Text("Clear")),
							),
							h.Div(h.Class("browser-sort"),
								h.Label(h.For("am-sort"), g.Text("Sort")),
								h.Select(h.ID("am-sort"),
									h.Option(h.Value("size"), g.Text("Largest")),
									h.Option(h.Value("name"), g.Text("Name")),
									h.Option(h.Value("path"), g.Text("Path")),
								),
							),
							h.P(h.ID("am-match-count"), h.Class("browser-tally"), h.Aria("live", "polite")),
						),
						ui.Table("Contents of the archive", "am-entries", "Name", "Size", "Packed", "Modified", "Actions"),
						h.P(h.ID("am-empty-filter"), h.Class("hint"), ui.Hidden(), g.Text("No entries match your filter.")),
						h.Div(h.ID("am-pager"), h.Class("browser-pager"), ui.Hidden(),
							h.P(h.ID("am-more"), h.Class("hint")),
							ui.Row(
								ui.Button("am-show-more", "Show 50 more", "secondary", ui.Hidden()),
								ui.Button("am-show-all", "Show all", "secondary", ui.Hidden()),
								ui.Button("am-collapse", "Collapse to top 5", "quiet", ui.Hidden()),
							),
						),
						h.Div(h.ID("am-extracted"), h.Class("listing"), ui.Hidden(),
							ui.Label("Extracted files"),
							ui.Table("Extracted files", "am-files", "Name", "Size", "Save"),
							h.Div(h.ID("am-files-pager"), h.Class("browser-pager"), ui.Hidden(),
								h.P(h.ID("am-files-more"), h.Class("hint")),
								ui.Row(
									ui.Button("am-files-show-more", "Show 50 more", "secondary", ui.Hidden()),
								),
							),
						),
					),
					h.Dialog(h.ID("am-preview"), h.Class("preview-modal"), h.Aria("labelledby", "am-preview-name"),
						h.Div(h.Class("preview-modal-shell"),
							h.Div(h.Class("preview-head"),
								h.Div(
									h.H3(h.ID("am-preview-name"), h.Class("preview-title")),
									h.P(h.ID("am-preview-meta"), h.Class("preview-meta")),
								),
								ui.Row(
									ui.Button("am-preview-download", "Download file", "secondary"),
									ui.Button("am-preview-close", "Close", "quiet"),
								),
							),
							h.P(h.ID("am-preview-notice"), h.Class("status status-warn"), ui.Hidden()),
							h.Div(h.ID("am-preview-body"), h.Class("preview-body")),
						),
					),
				}},
				ui.Tab{ID: "am-tab-create", Label: "Create an archive", Panel: g.Group{
					ui.Dropzone("am-add-drop", "am-add-file", "Drop files here, or choose them",
						"Streamed directly in your browser without a fixed file-count or size cap.", h.Multiple()),
					h.Div(h.ID("am-queue-box"), h.Class("listing"), ui.Hidden(),
						ui.Table("Files to pack", "am-queue", "Name", "Size", "Remove"),
						h.P(h.ID("am-queue-summary"), h.Class("hint")),
					),
					h.Div(h.Class("grid-2"),
						ui.Field("am-format", "Format", h.Select(h.ID("am-format"), g.Group(formats))),
						ui.Field("am-name", "Name of the archive",
							h.Input(h.Type("text"), h.ID("am-name"), h.Placeholder("archive"), h.AutoComplete("off"), h.SpellCheck("false"), h.MaxLength("100"))),
					),
					h.Div(h.Class("grid-2"),
						ui.Field("am-level", "Compression level",
							h.Select(h.ID("am-level"),
								h.Option(h.Value("store"), g.Text("Store (no compression)")),
								h.Option(h.Value("fast"), g.Text("Fast")),
								h.Option(h.Value("default"), h.Selected(), g.Text("Balanced (default)")),
								h.Option(h.Value("best"), g.Text("Maximum")),
							),
							h.P(h.ID("am-level-note"), h.Class("hint field-note"), ui.Hidden(), g.Text("TAR archives are stored uncompressed.")),
						),
						ui.Field("am-create-password", "Password (optional, AES-256)",
							h.Div(h.Class("input-group"),
								h.Input(h.Type("password"), h.ID("am-create-password"), h.Class("grow"),
									h.Placeholder("Leave blank for no password"),
									h.AutoComplete("new-password"), h.SpellCheck("false"), g.Attr("autocapitalize", "off")),
								ui.Button("am-create-password-show", "Show", "secondary", h.Aria("pressed", "false"), h.Aria("controls", "am-create-password")),
							),
							h.P(h.ID("am-password-note"), h.Class("hint field-note"), ui.Hidden(), g.Text("Password encryption is built into ZIP (AES-256).")),
						),
					),
					ui.Row(
						ui.Button("am-create", "Create the archive", "primary", h.Disabled()),
						ui.Button("am-create-save", "Save stream to file", "secondary", h.Disabled(), ui.Hidden()),
						ui.Button("am-clear", "Remove all", "secondary", h.Disabled()),
					),
				}},
			),
			ui.Status("am-status"),
		),
		ui.Panel(
			ui.Label("Formats"),
			ui.Spec(
				[2]string{"Opens", "ZIP, 7z, RAR, TAR, TAR.GZ, TAR.ZST, TAR.XZ, TAR.BZ2, TAR.LZ4, GZ, ZST, XZ, BZ2, LZ4, BR"},
				[2]string{"Creates", "ZIP (optional AES-256), TAR, TAR.GZ, TAR.ZST, TAR.XZ, TAR.BZ2, GZ, ZST, XZ, BZ2"},
				[2]string{"Streaming", "File.slice() in a worker; bounded only by browser memory"},
				[2]string{"Safety", "ZIP (AES-256), 7z & RAR password unlock; blocks path traversal, links & devices"},
			),
			ui.Hint(g.Text("Links, devices and entries whose paths would land outside the archive are never unpacked. They are left out, and listed.")),
		),
	)
}
