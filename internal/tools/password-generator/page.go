package passwordgenerator

import (
	"strconv"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/password"
)

// The range of the length slider. The engine accepts more; the slider keeps
// to lengths people actually use.
const (
	sliderMinLength = 8
	sliderMaxLength = 128
)

func page() g.Node {
	return ui.Panel(
		ui.Field("pw-output", "Generated secret",
			ui.Row(
				h.Input(h.Type("text"), h.ID("pw-output"), h.Class("mono grow"), h.ReadOnly(), h.AutoComplete("off"), h.SpellCheck("false")),
				ui.CopyButton("pw-output", "Copy"),
				ui.Button("pw-regenerate", "Regenerate", "primary"),
			),
		),
		ui.Hint(g.Text("Entropy: "), h.Strong(h.ID("pw-meter"), g.Text("–"))),
		ui.Tabs("Kind of secret",
			ui.Tab{ID: "pw-tab-password", Label: "Random password", Panel: g.Group{
				h.Div(h.Class("field"),
					h.Label(h.For("pw-length"), g.Text("Length: "), h.Output(h.ID("pw-length-value"), h.For("pw-length"), g.Text(strconv.Itoa(password.DefaultLength)))),
					h.Input(h.Type("range"), h.ID("pw-length"), h.Min(strconv.Itoa(sliderMinLength)), h.Max(strconv.Itoa(sliderMaxLength)),
						h.Value(strconv.Itoa(password.DefaultLength))),
				),
				h.FieldSet(h.Class("options"),
					h.Legend(g.Text("Characters to use")),
					ui.Checkbox("pw-lower", "Lowercase (a–z)", true),
					ui.Checkbox("pw-upper", "Uppercase (A–Z)", true),
					ui.Checkbox("pw-digits", "Digits (0–9)", true),
					ui.Checkbox("pw-symbols", "Symbols (!@#$…)", true),
					ui.Checkbox("pw-ambiguous", "Leave out look-alikes ("+password.AmbiguousChars+")", false),
				),
			}},
			ui.Tab{ID: "pw-tab-passphrase", Label: "Memorable passphrase", Panel: g.Group{
				h.Div(h.Class("grid-2"),
					ui.Field("pp-words", "Number of words",
						h.Input(h.Type("number"), h.ID("pp-words"), h.Min(strconv.Itoa(password.MinWords)), h.Max(strconv.Itoa(password.MaxWords)),
							h.Value(strconv.Itoa(password.DefaultWords)), g.Attr("inputmode", "numeric")),
					),
					ui.Field("pp-separator", "Separator",
						h.Input(h.Type("text"), h.ID("pp-separator"), h.Class("mono"), h.Value(password.DefaultSeparator),
							h.MaxLength(strconv.Itoa(password.MaxSeparatorLength)), h.AutoComplete("off"), h.SpellCheck("false")),
					),
				),
				h.FieldSet(h.Class("options"),
					h.Legend(g.Text("Options")),
					ui.Checkbox("pp-capitalize", "Capitalize each word", true),
					ui.Checkbox("pp-number", "Add a number", true),
				),
				ui.Hint(g.Textf("Words are drawn from a list of %d. Capital letters and the separator follow a fixed rule, so they add no strength.", password.WordCount())),
			}},
		),
		ui.Status("pw-status"),
	)
}
