package imagecompressor

import (
	"fmt"
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
)

const (
	// maxFileMiB is the largest file the page accepts.
	maxFileMiB = 64
	// maxDimension bounds the width and height fields.
	maxDimension = 16384
)

func page() g.Node {
	dimension := func(id, label string) g.Node {
		return ui.Field(id, label,
			h.Input(h.Type("number"), h.ID(id), h.Class("mono"), h.Min("1"), h.Max(strconv.Itoa(maxDimension)), h.Placeholder("Keep"), g.Attr("inputmode", "numeric")),
		)
	}
	return ui.Bench(
		ui.Panel(
			ui.Dropzone("ic-drop", "ic-file", "Drop an image here, or choose one",
				fmt.Sprintf("Any image your browser can show, up to %d MiB and %d megapixels.", maxFileMiB, imagecompress.DefaultMaxPixels/1_000_000),
				h.Accept("image/*")),
			ui.Status("ic-status"),
			h.Div(h.ID("ic-result"), h.Class("preview"), ui.Hidden(),
				h.Dl(h.ID("ic-stats"), h.Class("stats")),
				h.Div(h.Class("preview-frame"),
					h.Img(h.ID("ic-preview"), h.Alt("The compressed image")),
				),
				ui.Row(ui.Button("ic-download", "Download", "primary")),
			),
		),
		ui.Panel(
			ui.Label("Output"),
			ui.Field("ic-format", "Save as",
				h.Select(h.ID("ic-format"),
					h.Option(h.Value("jpeg"), h.Selected(), g.Text("JPEG (small, no transparency)")),
					h.Option(h.Value("webp"), g.Text("WebP (smaller, keeps transparency)")),
					h.Option(h.Value("png"), g.Text("PNG (lossless)")),
				),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("ic-quality"), g.Text("Quality")),
					h.Output(h.ID("ic-quality-value"), h.Class("readout"), h.For("ic-quality"), g.Text(strconv.Itoa(imagecompress.DefaultQuality))),
				),
				h.Input(h.Type("range"), h.ID("ic-quality"), h.Min("1"), h.Max("100"), h.Value(strconv.Itoa(imagecompress.DefaultQuality))),
				h.Div(h.Class("range-scale"), h.Aria("hidden", "true"), h.Span(g.Text("1")), h.Span(g.Text("100"))),
			),
			h.Div(h.Class("grid-2"),
				dimension("ic-max-width", "Largest width"),
				dimension("ic-max-height", "Largest height"),
			),
			ui.Hint(g.Text("Sizes are in pixels. An image is only ever made smaller, and keeps its proportions. PNG is lossless, so quality does not apply to it. Transparent areas turn white in a JPEG.")),
		),
	)
}
