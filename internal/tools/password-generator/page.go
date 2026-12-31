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
	segments := make([]g.Node, 5)
	for i := range segments {
		segments[i] = h.Span(h.Class("strength-seg"))
	}
	return ui.Bench(
		ui.Panel(
			h.Label(h.For("pw-output"), h.Class("panel-label"), g.Text("Generated secret")),
			h.Div(h.Class("secret"),
				h.Input(h.Type("text"), h.ID("pw-output"), h.Class("mono secret-value"), h.ReadOnly(), h.AutoComplete("off"), h.SpellCheck("false")),
			),
			h.Div(h.Class("strength"),
				h.Div(h.ID("pw-strength"), h.Class("strength-bar"), h.Data("level", "0"), h.Aria("hidden", "true"), g.Group(segments)),
				h.P(h.Class("strength-readout"), g.Text("Entropy "), h.Strong(h.ID("pw-meter"), g.Text("–"))),
			),
			ui.Row(
				ui.Button("pw-regenerate", "Regenerate", "primary"),
				ui.CopyButton("pw-output", "Copy"),
			),
			ui.Hint(g.Text("Strength is computed from the rules the secret was drawn by, never guessed from the finished text. 72 bits and more resist offline guessing.")),
			ui.Status("pw-status"),
		),
		ui.Panel(
			ui.Label("Settings"),
			ui.Tabs("Kind of secret",
				ui.Tab{ID: "pw-tab-password", Label: "Password", Panel: g.Group{
					h.Div(h.Class("field"),
						h.Div(h.Class("field-head"),
							h.Label(h.For("pw-length"), g.Text("Length")),
							h.Output(h.ID("pw-length-value"), h.Class("readout"), h.For("pw-length"), g.Text(strconv.Itoa(password.DefaultLength))),
						),
						h.Input(h.Type("range"), h.ID("pw-length"), h.Min(strconv.Itoa(sliderMinLength)), h.Max(strconv.Itoa(sliderMaxLength)),
							h.Value(strconv.Itoa(password.DefaultLength))),
						h.Div(h.Class("range-scale"), h.Aria("hidden", "true"),
							h.Span(g.Text(strconv.Itoa(sliderMinLength))), h.Span(g.Text(strconv.Itoa(sliderMaxLength)))),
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
				ui.Tab{ID: "pw-tab-passphrase", Label: "Passphrase", Panel: g.Group{
					h.Div(h.Class("grid-2"),
						ui.Field("pp-words", "Number of words",
							h.Input(h.Type("number"), h.ID("pp-words"), h.Class("mono"), h.Min(strconv.Itoa(password.MinWords)), h.Max(strconv.Itoa(password.MaxWords)),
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
		),
	)
}
