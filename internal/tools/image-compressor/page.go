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
			h.Input(h.Type("number"), h.ID(id), h.Min("1"), h.Max(strconv.Itoa(maxDimension)), h.Placeholder("Keep"), g.Attr("inputmode", "numeric")),
		)
	}
	return ui.Panel(
		ui.Dropzone("ic-drop", "ic-file", "Drop an image here, or choose one",
			fmt.Sprintf("Any image your browser can show, up to %d MiB and %d megapixels.", maxFileMiB, imagecompress.DefaultMaxPixels/1_000_000),
			h.Accept("image/*")),
		h.Div(h.Class("grid-2"),
			ui.Field("ic-format", "Save as",
				h.Select(h.ID("ic-format"),
					h.Option(h.Value("jpeg"), h.Selected(), g.Text("JPEG (small, no transparency)")),
					h.Option(h.Value("webp"), g.Text("WebP (smaller, keeps transparency)")),
					h.Option(h.Value("png"), g.Text("PNG (lossless)")),
				),
			),
			h.Div(h.Class("field"),
				h.Label(h.For("ic-quality"), g.Text("Quality: "),
					h.Output(h.ID("ic-quality-value"), h.For("ic-quality"), g.Text(strconv.Itoa(imagecompress.DefaultQuality)))),
				h.Input(h.Type("range"), h.ID("ic-quality"), h.Min("1"), h.Max("100"), h.Value(strconv.Itoa(imagecompress.DefaultQuality))),
			),
			dimension("ic-max-width", "Largest width in pixels"),
			dimension("ic-max-height", "Largest height in pixels"),
		),
		ui.Hint(g.Text("An image is only ever made smaller, and keeps its proportions. PNG is lossless, so quality does not apply to it. Transparent areas turn white in a JPEG.")),
		ui.Status("ic-status"),
		h.Div(h.ID("ic-result"), h.Class("preview"), ui.Hidden(),
			h.Img(h.ID("ic-preview"), h.Alt("The compressed image")),
			ui.Row(ui.Button("ic-download", "Download", "primary")),
		),
	)
}
