package metadatascrubber

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// accepted lists what the file picker offers. The engine decides by content,
// not by name, so this is a convenience and not a check.
const accepted = ".jpg,.jpeg,.png,.webp,.gif,.svg,.tif,.tiff,.heic,.heif,.avif," +
	".mp4,.m4v,.mov,.m4a,.3gp,.mkv,.webm,.mp3,.wav,.flac,.ogg,.oga,.opus," +
	".pdf,.docx,.xlsx,.pptx,.odt,.ods,.odp," +
	"image/jpeg,image/png,image/webp,image/gif,image/svg+xml,image/tiff,image/heic,image/heif,image/avif," +
	"video/mp4,video/quicktime,video/x-matroska,video/webm," +
	"audio/mp4,audio/mpeg,audio/wav,audio/flac,audio/ogg,audio/opus," +
	"application/pdf," +
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document," +
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet," +
	"application/vnd.openxmlformats-officedocument.presentationml.presentation," +
	"application/vnd.oasis.opendocument.text," +
	"application/vnd.oasis.opendocument.spreadsheet," +
	"application/vnd.oasis.opendocument.presentation"

func page() g.Node {
	return ui.Bench(
		g.Group{
			ui.Panel(
				h.Div(h.Class("panel-head"),
					ui.Label("Files"),
					ui.Button("ms-clear", "Clear the list", "quiet", ui.Hidden()),
				),
				ui.Dropzone("ms-drop", "ms-file", "Drop files here, or choose them",
					"Photos (JPEG, PNG, WebP, GIF, SVG, TIFF, HEIC, AVIF), video & audio (MP4, MOV, MKV, WebM, MP3, WAV, FLAC, OGG) and documents (PDF, DOCX, XLSX, PPTX, ODT/ODS/ODP). Large video and audio containers stream directly without loading the full media into memory.",
					h.Multiple(), h.Accept(accepted)),
				ui.Status("ms-status"),
			),
			h.Section(h.ID("ms-summary-panel"), h.Class("panel"), ui.Hidden(),
				h.Div(h.Class("ms-summary-head"),
					h.Div(
						ui.Label("Queue"),
						h.P(h.ID("ms-aggregate"), h.Class("ms-aggregate")),
					),
					ui.Button("ms-download-all", "Download all cleaned (.zip)", "primary", ui.Hidden()),
				),
				h.Div(h.ID("ms-queue-search"), h.Class("ms-queue-search"), ui.Hidden(),
					h.Label(h.For("ms-search"), h.Class("sr-only"), g.Text("Filter the queue")),
					h.Input(h.Type("search"), h.ID("ms-search"),
						h.Placeholder("Filter by file name or format"), h.AutoComplete("off"), h.SpellCheck("false")),
				),
				h.Div(h.Class("table-wrap ms-table-wrap"),
					h.Table(h.Class("data-table ms-table"),
						h.Caption(h.Class("sr-only"), g.Text("Processed files")),
						h.THead(h.Tr(
							h.Th(h.Scope("col"), g.Text("File")),
							h.Th(h.Scope("col"), g.Text("Format")),
							h.Th(h.Scope("col"), g.Text("Size")),
							h.Th(h.Scope("col"), g.Text("Stripped")),
							h.Th(h.Scope("col"), g.Text("Status")),
							h.Th(h.Scope("col"), g.Text("Actions")),
						)),
						h.TBody(h.ID("ms-results")),
					),
				),
				h.P(h.ID("ms-empty-filter"), h.Class("hint"), ui.Hidden(), g.Text("No files match your filter.")),
				h.Div(h.ID("ms-pager"), h.Class("ms-pager"), ui.Hidden(),
					h.P(h.ID("ms-more"), h.Class("hint")),
					ui.Row(
						ui.Button("ms-show-more", "Show more", "secondary", ui.Hidden()),
						ui.Button("ms-show-all", "Show all", "secondary", ui.Hidden()),
						ui.Button("ms-collapse", "Collapse to top 10", "quiet", ui.Hidden()),
					),
				),
			),
			// With one file the inspector sits here as the single result card;
			// with several it moves into the dialog below.
			h.Section(h.ID("ms-single"), h.Class("panel"), ui.Hidden(),
				h.Div(h.ID("ms-inspector"), h.Class("ms-inspector"),
					h.Div(h.Class("ms-inspector-head"),
						h.Div(h.Class("ms-inspector-heading"),
							ui.Label("Result", h.ID("ms-inspector-label")),
							h.Div(h.Class("ms-inspector-titlebar"),
								h.H2(h.ID("ms-inspector-name"), h.Class("ms-inspector-title")),
								h.Span(h.ID("ms-inspector-pill"), h.Class("ms-pill"), ui.Hidden()),
							),
							h.P(h.ID("ms-inspector-meta"), h.Class("ms-inspector-meta")),
						),
						ui.Row(
							ui.Button("ms-inspector-download", "Download cleaned file", "primary", ui.Hidden()),
							ui.Button("ms-inspector-close", "Close", "secondary", ui.Hidden()),
						),
					),
					h.P(h.ID("ms-inspector-status"), h.Class("status"), ui.Hidden()),
					h.Div(h.ID("ms-inspector-warnings")),
					h.Div(h.ID("ms-inspector-filter-wrap"), h.Class("ms-filter-wrap"), ui.Hidden(),
						h.Label(h.For("ms-inspector-filter"), h.Class("sr-only"), g.Text("Filter metadata entries")),
						h.Input(h.Type("search"), h.ID("ms-inspector-filter"),
							h.Placeholder("Filter by category, tag, or value (e.g. GPS, Author, Software)"),
							h.AutoComplete("off"), h.SpellCheck("false")),
					),
					h.Div(h.ID("ms-inspector-table-wrap"), h.Class("table-wrap"), ui.Hidden(),
						h.Table(h.Class("data-table ms-meta-table"),
							h.Caption(h.Class("sr-only"), g.Text("Removed metadata values")),
							h.THead(h.Tr(
								h.Th(h.Scope("col"), g.Text("Category")),
								h.Th(h.Scope("col"), g.Text("Tag")),
								h.Th(h.Scope("col"), g.Text("Removed value")),
							)),
							h.TBody(h.ID("ms-inspector-tbody")),
						),
					),
					h.P(h.ID("ms-inspector-empty"), h.Class("hint"), ui.Hidden()),
					h.Div(h.ID("ms-inspector-kept")),
				),
			),
			h.Dialog(h.ID("ms-dialog"), h.Class("ms-dialog"), h.Aria("labelledby", "ms-inspector-name")),
		},
		g.Group{
			ui.Panel(
				ui.Label("Formats"),
				ui.Spec(
					[2]string{"Images", "JPEG, PNG, WebP, GIF, SVG, TIFF, HEIC, AVIF"},
					[2]string{"Video", "MP4, MOV, MKV, WebM"},
					[2]string{"Audio", "M4A, MP3, WAV, FLAC, OGG, Opus"},
					[2]string{"Documents", "PDF, DOCX, XLSX, PPTX, ODT, ODS, ODP"},
					[2]string{"Large media", "Streamed in chunks (multi-GB)"},
					[2]string{"Re-encoding", "Never"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("What is removed, and what is not")),
				h.Ul(h.Class("ruled-list"),
					h.Li(h.Strong(g.Text("Photos & graphics: ")), g.Text("EXIF camera details, GPS coordinates and altitude, timestamps, XMP, IPTC, PNG text chunks, GIF comments, SVG metadata/editor attributes, and TIFF private tags. HEIC and AVIF metadata items are zeroed in place so image item offsets and rotation stay intact. Colour profiles, rotation and GIF animation loops are kept.")),
					h.Li(h.Strong(g.Text("Video & audio: ")), g.Text("MP4/MOV/M4A tags and timestamps, MKV/WebM Info and Tags (replaced with exact-size Void elements so SeekHead and Cues stay valid), MP3 ID3v1/v2, WAV INFO/bext/ID3, FLAC Vorbis comments and cover art, and OGG Opus/Vorbis comment headers. Large MP4, MKV, WebM, WAV and FLAC files stream via File.slice() without loading media data into memory. Interleaved camera telemetry tracks are flagged with a warning.")),
					h.Li(h.Strong(g.Text("PDF & Office documents: ")), g.Text("PDF document info (/Title, /Author, /Creator, dates), XMP streams and embedded JPEG metadata; Office Open XML (DOCX, XLSX, PPTX) core, app and custom properties plus thumbnails; OpenDocument (ODT, ODS, ODP) meta.xml and thumbnails. Visible page text, hidden PDF layers and earlier PDF incremental saves are not touched; you are warned when parts could not be inspected.")),
					h.Li(h.Strong(g.Text("Not supported: ")), g.Text("proprietary camera raw files (CR3, NEF, ARW, DNG) and plain ZIP archives. They are refused instead of being passed through unchanged.")),
					h.Li(g.Text("A file is only called clean when everything that was recognised could be removed. Whatever is visible in the picture or written on the page still identifies you: check that too.")),
				),
			),
		},
	)
}
