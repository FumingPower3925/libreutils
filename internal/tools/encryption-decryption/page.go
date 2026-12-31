package encryptiondecryption

import (
	"fmt"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
)

// maxFileMiB is the largest file the page accepts. The whole file is held in
// memory while it is encrypted or decrypted.
const maxFileMiB = 256

// legacyExtensions are the file types the decryption picker offers: the
// current format first, then what earlier releases wrote.
const legacyExtensions = ".lue,.enc,.txt"

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Field("enc-password", "Password",
				h.Div(h.Class("input-group"),
					h.Input(h.Type("password"), h.ID("enc-password"), h.Class("grow"), h.AutoComplete("new-password"),
						h.SpellCheck("false"), g.Attr("autocapitalize", "off")),
					ui.Button("enc-password-show", "Show", "secondary", h.Aria("pressed", "false"), h.Aria("controls", "enc-password")),
				),
			),
			ui.Hint(g.Text("Nobody can recover the data without this password, and nobody can reset it. Keep it somewhere safe.")),
			ui.Tabs("What to work on",
				ui.Tab{ID: "enc-tab-text", Label: "Text", Panel: g.Group{
					h.Div(h.Class("grid-2 panes"),
						ui.Field("enc-text", "Text to encrypt, or encrypted text to decrypt",
							h.Textarea(h.ID("enc-text"), h.Rows("8"), h.SpellCheck("false")),
						),
						ui.Field("enc-result", "Result",
							h.Textarea(h.ID("enc-result"), h.Class("mono"), h.Rows("8"), h.ReadOnly(), h.SpellCheck("false")),
						),
					),
					ui.Row(
						ui.Button("enc-text-encrypt", "Encrypt", "primary"),
						ui.Button("enc-text-decrypt", "Decrypt", "secondary"),
						h.Span(h.Class("row-spacer")),
						ui.CopyButton("enc-result", "Copy result"),
					),
				}},
				ui.Tab{ID: "enc-tab-file", Label: "Encrypt a file", Panel: ui.Dropzone("enc-file-drop", "enc-file-input",
					"Drop a file here, or choose one",
					fmt.Sprintf("Up to %d MiB. The encrypted copy is saved next to your downloads with .lue added to its name.", maxFileMiB),
				)},
				ui.Tab{ID: "enc-tab-open", Label: "Decrypt a file", Panel: ui.Dropzone("enc-open-drop", "enc-open-input",
					"Drop an encrypted file here, or choose one",
					"Files ending in .lue, and the .enc and .txt files written by earlier versions of LibreUtils.",
					h.Accept(legacyExtensions),
				)},
			),
			ui.Status("enc-status"),
		),
		g.Group{
			ui.Panel(
				ui.Label("Format"),
				ui.Spec(
					[2]string{"Cipher", "AES-256-GCM"},
					[2]string{"Key", "PBKDF2-HMAC-SHA256"},
					[2]string{"Rounds", thousands(envelope.DefaultIterations)},
					[2]string{"Salt", "random, per message"},
					[2]string{"Container", "LUE1"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your data is protected")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("The data is encrypted with AES-256-GCM, which also detects any later change to it.")),
					h.Li(g.Textf("The key comes from your password through PBKDF2-HMAC-SHA256 with %s rounds and a fresh random salt, which slows down guessing.",
						thousands(envelope.DefaultIterations))),
					h.Li(g.Text("Encryption runs in your browser's own cryptography (Web Crypto). Where a browser does not offer it, the same format is produced by Go code compiled to WebAssembly.")),
					h.Li(g.Text("Files encrypted with earlier versions of LibreUtils are opened by that Go code and keep their original name.")),
					h.Li(g.Text("The format, called LUE1, is documented with the source code, so the data can be decrypted without this site.")),
				),
			),
		},
	)
}

// thousands writes n with a comma between groups of three digits.
func thousands(n uint32) string {
	digits := fmt.Sprint(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}
