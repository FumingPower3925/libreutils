package audioconverter

import (
	"fmt"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

const (
	// maxFileMiB is the largest single file the page accepts.
	maxFileMiB = 128
	// maxMinutes is the longest audio, once decoded, that the page takes.
	maxMinutes = 10
	// accepted lists audio extensions and MIME types for the file picker.
	accepted = ".mp3,.wav,.wave,.flac,.ogg,.oga,.opus,.m4a,.mp4,.aac,.webm,.weba,audio/*"
)

// format is a target format: the value the script reads, and the label on its button.
type format struct{ value, label string }

var formats = []format{
	{"mp3", "MP3"},
	{"ogg", "OGG (Opus)"},
	{"wav", "WAV"},
	{"flac", "FLAC"},
	{"webm", "WebM (Opus)"},
	{"m4a", "M4A (AAC)"},
}

func formatButtons() g.Node {
	buttons := make([]g.Node, 0, len(formats))
	for i, f := range formats {
		checked := "false"
		if i == 0 {
			checked = "true"
		}
		buttons = append(buttons, h.Button(h.Type("button"), h.Class("tab-btn"), h.Role("radio"), h.Aria("checked", checked),
			h.Data("format", f.value), g.Text(f.label)))
	}
	return h.Div(h.ID("ac-formats"), h.Class("tabs"), h.Role("radiogroup"), h.Aria("label", "Target format"), g.Group(buttons))
}

// options makes the options of a select from value and label pairs; the first is selected.
func options(pairs ...[2]string) g.Node {
	nodes := make([]g.Node, 0, len(pairs))
	for i, pair := range pairs {
		nodes = append(nodes, h.Option(h.Value(pair[0]), g.If(i == 0, h.Selected()), g.Text(pair[1])))
	}
	return g.Group(nodes)
}

func secondsField(id, label, placeholder string) g.Node {
	return ui.Field(id, label,
		h.Input(h.Type("number"), h.ID(id), h.Class("mono"), h.Min("0"), h.Step("0.01"), h.Placeholder(placeholder), g.Attr("inputmode", "decimal")),
	)
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			h.Div(h.Class("panel-head"),
				ui.Label("Audio"),
				ui.Row(
					ui.Button("ac-sample", "Load sample tone (WAV)", "secondary"),
					ui.Button("ac-clear", "Clear all", "quiet", ui.Hidden()),
				),
			),
			ui.Dropzone("ac-drop", "ac-file", "Drop audio files here, or choose them",
				fmt.Sprintf("MP3, WAV, FLAC, Ogg (Opus or Vorbis), M4A/AAC and WebM, up to %d MiB and %d minutes each.", maxFileMiB, maxMinutes),
				h.Multiple(), h.Accept(accepted)),
			ui.Status("ac-status"),

			// The file being worked on: what it is, what it looks like, what it sounds like.
			h.Div(h.ID("ac-source"), h.Class("preview"), ui.Hidden(),
				h.Div(h.Class("preview-head"),
					h.Div(
						h.H3(h.ID("ac-source-name"), h.Class("preview-title")),
						h.P(h.ID("ac-source-meta"), h.Class("preview-meta")),
					),
				),
				h.Dl(h.ID("ac-source-stats"), h.Class("stats")),
				h.Div(h.Class("ac-wave-frame"),
					h.Canvas(h.ID("ac-wave"), h.Class("ac-wave"), g.Attr("width", "960"), g.Attr("height", "160"), h.Role("img"), h.Aria("label", "Waveform of the audio, with the part that is kept marked")),
				),
				h.Audio(h.ID("ac-audio-in"), h.Class("preview-audio"), h.Controls(), h.Aria("label", "The original audio")),
			),

			// Several files: a list, one row each.
			h.Div(h.ID("ac-batch"), h.Class("listing"), ui.Hidden(),
				h.Div(h.Class("listing-head"),
					h.Div(
						h.H2(h.ID("ac-batch-title"), h.Class("listing-title")),
						h.P(h.ID("ac-batch-summary"), h.Class("listing-summary")),
					),
					h.Div(h.Class("listing-actions"),
						ui.Button("ac-download-zip", "Download all (.zip)", "primary", ui.Hidden()),
					),
				),
				ui.Table("Audio files", "ac-queue", "File", "Input", "Result", "Actions"),
			),

			// What the conversion made.
			h.Div(h.ID("ac-result"), h.Class("preview"), ui.Hidden(),
				h.Div(h.Class("preview-head"),
					h.Div(
						h.H3(h.ID("ac-result-name"), h.Class("preview-title")),
						h.P(h.ID("ac-result-meta"), h.Class("preview-meta")),
					),
					ui.Row(ui.Button("ac-download", "Download", "primary")),
				),
				h.Dl(h.ID("ac-result-stats"), h.Class("stats")),
				h.Audio(h.ID("ac-audio-out"), h.Class("preview-audio"), h.Controls(), h.Aria("label", "The converted audio")),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Output"),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"), h.Span(h.ID("ac-formats-label"), g.Text("Convert to"))),
					formatButtons(),
				),
				h.P(h.ID("ac-format-note"), h.Class("hint")),
				h.Div(h.ID("ac-bitrate-field"), h.Class("field"),
					h.Label(h.For("ac-bitrate"), g.Text("Bitrate")),
					h.Select(h.ID("ac-bitrate"), options(
						[2]string{"64", "64 kbps"}, [2]string{"96", "96 kbps"}, [2]string{"128", "128 kbps"}, [2]string{"160", "160 kbps"},
						[2]string{"192", "192 kbps"}, [2]string{"256", "256 kbps"}, [2]string{"320", "320 kbps"},
					)),
				),
				h.Div(h.ID("ac-depth-field"), h.Class("field"), ui.Hidden(),
					h.Label(h.For("ac-depth"), g.Text("Bit depth")),
					h.Select(h.ID("ac-depth"), options([2]string{"16", "16-bit"}, [2]string{"24", "24-bit"})),
				),
				h.Div(h.Class("grid-2"),
					ui.Field("ac-rate", "Sample rate",
						h.Select(h.ID("ac-rate"), options(
							[2]string{"0", "Original"}, [2]string{"48000", "48 kHz"}, [2]string{"44100", "44.1 kHz"},
							[2]string{"22050", "22.05 kHz"}, [2]string{"16000", "16 kHz"},
						)),
					),
					ui.Field("ac-channels", "Channels",
						h.Select(h.ID("ac-channels"), options([2]string{"0", "Original"}, [2]string{"2", "Stereo"}, [2]string{"1", "Mono"})),
					),
				),
				h.P(h.ID("ac-rate-note"), h.Class("hint")),
				h.Div(h.Class("grid-2"),
					secondsField("ac-trim-start", "Trim start (s)", "0"),
					secondsField("ac-trim-end", "Trim end (s)", "End"),
				),
				h.P(h.ID("ac-trim-note"), h.Class("hint"), g.Text("Keeps the part between the two times. Leave the end empty to keep everything after the start.")),
				ui.Checkbox("ac-normalize", "Normalise to −1 dBFS", false),
				ui.Row(ui.Button("ac-convert", "Convert", "primary", h.Disabled())),
			),
			ui.Panel(
				ui.Label("Formats"),
				ui.Spec(
					[2]string{"Inputs", "MP3, WAV, FLAC, Ogg Opus and Vorbis, M4A/AAC, WebM"},
					[2]string{"Outputs", "MP3, Ogg Opus, WAV, FLAC, WebM Opus, M4A AAC"},
					[2]string{"Encoders", "MP3, WAV and FLAC are written by this page; Opus and AAC by your browser"},
					[2]string{"Batch", "Several files with one-click ZIP export"},
					[2]string{"Per file", fmt.Sprintf("Up to %d MiB and %d minutes", maxFileMiB, maxMinutes)},
				),
				ui.Hint(g.Text("Everything happens in this tab. Your audio is never uploaded.")),
			),
		},
	)
}
