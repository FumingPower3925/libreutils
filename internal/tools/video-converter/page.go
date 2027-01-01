package videoconverter

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

const acceptedVideos = ".mp4,.webm,.mov,.mkv,.m4v,.gif,video/*"

func formatPill(id, format, label string, active bool) g.Node {
	pressed := "false"
	if active {
		pressed = "true"
	}
	return h.Button(
		h.Type("button"),
		h.ID(id),
		h.Class("vc-pill"),
		h.Data("format", format),
		h.Aria("pressed", pressed),
		g.Text(label),
	)
}

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			h.Div(h.Class("panel-head"),
				ui.Label("Video"),
				h.Div(h.Class("vc-sample-row"),
					ui.Button("vc-sample", "Generate sample clip", "secondary"),
					ui.Button("vc-clear", "Clear", "quiet", ui.Hidden()),
				),
			),
			h.P(h.ID("vc-compat"), h.Class("vc-notice"), ui.Hidden()),
			ui.Dropzone(
				"vc-drop",
				"vc-file",
				"Drop a video file here, or choose one",
				"MP4, WebM, MOV, MKV or GIF. Runs locally with browser WebCodecs — nothing is uploaded.",
				h.Accept(acceptedVideos),
			),
			h.Div(h.ID("vc-meta-card"), ui.Hidden(),
				h.Dl(h.ID("vc-meta"), h.Class("stats")),
			),
			h.P(h.ID("vc-gif-warning"), h.Class("vc-notice"), ui.Hidden()),
			h.Div(h.ID("vc-progress-wrap"), h.Class("vc-progress"), ui.Hidden(),
				h.Div(h.Class("vc-progress-head"),
					h.Span(h.ID("vc-progress-label"), g.Text("Converting…")),
					h.Span(h.ID("vc-progress-pct"), h.Class("num"), g.Text("0%")),
				),
				h.Progress(h.ID("vc-progress"), h.Max("100"), h.Value("0")),
			),
			h.Div(h.Class("vc-actions"),
				ui.Button("vc-convert", "Convert", "primary", h.Disabled()),
				ui.Button("vc-cancel", "Cancel", "secondary", ui.Hidden()),
			),
			ui.Status("vc-status"),

			h.Div(h.ID("vc-previews"), h.Class("preview"), ui.Hidden(),
				h.Div(h.Class("compare-grid"),
					h.Figure(h.Class("compare-pane"),
						h.FigCaption(h.Class("compare-head"),
							h.Span(h.Class("compare-label"), g.Text("Original")),
							h.Span(h.ID("vc-in-meta"), h.Class("compare-meta")),
						),
						h.Div(h.Class("vc-media-frame"),
							h.Video(h.ID("vc-in-video"), h.Class("vc-video"), h.Controls(), h.PlaysInline(), h.Muted()),
						),
					),
					h.Figure(h.ID("vc-out-pane"), h.Class("compare-pane"), ui.Hidden(),
						h.FigCaption(h.Class("compare-head"),
							h.Span(h.Class("compare-label"), g.Text("Output")),
							h.Span(h.ID("vc-out-meta"), h.Class("compare-meta")),
						),
						h.Div(h.Class("vc-media-frame"),
							h.Video(h.ID("vc-out-video"), h.Class("vc-video"), h.Controls(), h.PlaysInline(), ui.Hidden()),
							h.Img(h.ID("vc-out-img"), h.Class("vc-gif-preview"), h.Alt("Converted animated GIF"), ui.Hidden()),
							h.Audio(h.ID("vc-out-audio"), h.Class("vc-audio"), h.Controls(), ui.Hidden()),
						),
					),
				),
			),

			h.Div(h.ID("vc-result"), h.Class("preview"), ui.Hidden(),
				h.Div(h.Class("preview-head"),
					h.Div(
						h.H3(h.ID("vc-result-name"), h.Class("preview-title")),
						h.P(h.ID("vc-result-meta"), h.Class("preview-meta")),
					),
					ui.Row(ui.Button("vc-download", "Download", "primary")),
				),
				h.Dl(h.ID("vc-result-stats"), h.Class("stats")),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Output settings"),
				h.Div(h.Class("field"),
					h.Span(h.Class("panel-label"), g.Text("Output format")),
					h.Div(h.ID("vc-formats"), h.Class("vc-pills"), h.Role("group"), h.Aria("label", "Output format"),
						formatPill("vc-fmt-mp4", "mp4", "MP4", true),
						formatPill("vc-fmt-webm", "webm", "WebM", false),
						formatPill("vc-fmt-gif", "gif", "Animated GIF", false),
						formatPill("vc-fmt-wav", "wav", "Audio (WAV)", false),
						formatPill("vc-fmt-ogg", "ogg", "Audio (OGG/Opus)", false),
					),
				),
				h.Div(h.ID("vc-video-opts"),
					h.Div(h.ID("vc-preset-wrap"),
						ui.Field("vc-preset", "Quality / compression",
							h.Select(h.ID("vc-preset"),
								h.Option(h.Value("high"), g.Text("High quality")),
								h.Option(h.Value("balanced"), h.Selected(), g.Text("Balanced")),
								h.Option(h.Value("compact"), g.Text("Compact")),
								h.Option(h.Value("tiny"), g.Text("Tiny (< 8 MB)")),
							),
						),
					),
					ui.Field("vc-res", "Resolution cap",
						h.Select(h.ID("vc-res"),
							h.Option(h.Value("original"), h.Selected(), g.Text("Original")),
							h.Option(h.Value("1080p"), g.Text("1080p (max 1920×1080)")),
							h.Option(h.Value("720p"), g.Text("720p (max 1280×720)")),
							h.Option(h.Value("480p"), g.Text("480p (max 854×480)")),
							h.Option(h.Value("360p"), g.Text("360p (max 640×360)")),
						),
					),
					ui.Field("vc-fps", "Frame rate cap",
						h.Select(h.ID("vc-fps"),
							h.Option(h.Value("0"), h.Selected(), g.Text("Original")),
							h.Option(h.Value("30"), g.Text("30 fps")),
							h.Option(h.Value("24"), g.Text("24 fps")),
							h.Option(h.Value("15"), g.Text("15 fps")),
						),
					),
					h.Div(h.ID("vc-strip-wrap"),
						ui.Checkbox("vc-strip-audio", "Strip audio (mute)", false),
					),
				),
				h.P(h.ID("vc-opts-hint"), h.Class("hint"),
					g.Text("MP4 encodes H.264 video with even dimensions. Choose WebM for VP9/VP8 + Opus or Animated GIF for short clips up to 30 seconds.")),
			),
			ui.Panel(
				ui.Label("Supported formats"),
				ui.Spec(
					[2]string{"Inputs", "MP4, WebM, MOV, MKV, GIF (H.264, VP9, VP8, AV1)"},
					[2]string{"Video out", "MP4 (H.264), WebM (VP9 / VP8 + Opus), Animated GIF"},
					[2]string{"Audio out", "WAV (16-bit PCM), OGG (Opus)"},
					[2]string{"GIF cap", "Up to 480 px, 15 fps, 30 seconds"},
					[2]string{"Not supported", "AVI, HEVC / H.265 (browser WebCodecs limit)"},
				),
			),
		},
	)
}
