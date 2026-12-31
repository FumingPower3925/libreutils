package metadatascrubber

import (
	"fmt"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// maxFileMiB is the largest file the page accepts. The file and its cleaned
// copy are both held in memory.
const maxFileMiB = 256

// accepted lists what the file picker offers. The engine decides by content,
// not by name, so this is a convenience and not a check.
const accepted = ".jpg,.jpeg,.png,.webp,.mp4,.m4v,.mov,.m4a,.3gp,.mp3,.wav,.pdf," +
	"image/jpeg,image/png,image/webp,video/mp4,video/quicktime,audio/mp4,audio/mpeg,audio/wav,application/pdf"

func page() g.Node {
	return ui.Bench(
		g.Group{
			ui.Panel(
				h.Div(h.Class("panel-head"),
					ui.Label("Files"),
					ui.Button("ms-clear", "Clear the list", "quiet", ui.Hidden()),
				),
				ui.Dropzone("ms-drop", "ms-file", "Drop files here, or choose them",
					fmt.Sprintf("JPEG, PNG, WebP, MP4, MOV, M4A, MP3, WAV and PDF, up to %d MiB each.", maxFileMiB),
					h.Multiple(), h.Accept(accepted)),
				ui.Status("ms-status"),
			),
			h.Div(h.ID("ms-results"), h.Class("result-list")),
		},
		g.Group{
			ui.Panel(
				ui.Label("Formats"),
				ui.Spec(
					[2]string{"Images", "JPEG, PNG, WebP"},
					[2]string{"Video, audio", "MP4, MOV, M4A, MP3, WAV"},
					[2]string{"Documents", "PDF"},
					[2]string{"Per file", fmt.Sprintf("up to %d MiB", maxFileMiB)},
					[2]string{"Re-encoding", "never"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("What is removed, and what is not")),
				h.Ul(h.Class("ruled-list"),
					h.Li(h.Strong(g.Text("Photos: ")), g.Text("camera and phone details, the time and place a picture was taken, editing history, comments and embedded previews (EXIF, XMP, IPTC). The picture itself is not re-encoded, so it loses no quality. The colour profile and the rotation are kept, because the picture would look wrong without them.")),
					h.Li(h.Strong(g.Text("Video and audio: ")), g.Text("titles, authors, locations, device names, cover art and creation dates (MP4 tags, ID3, RIFF info). Some cameras record a track of positions or sensor readings next to the video; that cannot be removed without rebuilding the file, and you are warned when it is there.")),
					h.Li(h.Strong(g.Text("PDF: ")), g.Text("the document information (title, author, program) and the XMP description. Text on the pages, comments, hidden layers and earlier versions kept inside the file are not touched; you are warned when a file contains parts that could not be inspected.")),
					h.Li(h.Strong(g.Text("Not supported yet: ")), g.Text("HEIC, AVIF and camera raw files. They are refused instead of being passed through unchanged.")),
					h.Li(g.Text("A file is only called clean when everything that was recognised could be removed. Whatever is visible in the picture or written on the page still identifies you: check that too.")),
				),
			),
		},
	)
}
