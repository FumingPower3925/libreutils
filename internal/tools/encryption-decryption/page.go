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

// maxKeyfileMiB is the largest keyfile accepted for key derivation.
const maxKeyfileMiB = 64

// legacyExtensions are the file types the decryption picker offers: the
// current format first, then what earlier releases wrote.
const legacyExtensions = ".lue,.enc,.txt"

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			// Password key source (default).
			h.Div(h.ID("enc-key-password-group"),
				ui.Field("enc-password", "Password",
					h.Div(h.Class("input-group"),
						h.Input(h.Type("password"), h.ID("enc-password"), h.Class("grow"), h.AutoComplete("new-password"),
							h.SpellCheck("false"), g.Attr("autocapitalize", "off")),
						ui.Button("enc-password-show", "Show", "secondary", h.Aria("pressed", "false"), h.Aria("controls", "enc-password")),
					),
				),
				ui.Hint(g.Text("Nobody can recover the data without this password, and nobody can reset it. Keep it somewhere safe.")),
			),

			// Raw symmetric key source.
			h.Div(h.ID("enc-key-raw-group"), ui.Hidden(),
				h.Div(h.Class("field"),
					h.Div(h.Class("field-head"),
						h.Label(h.For("enc-raw-key"), g.Text("Symmetric key")),
						h.Span(h.ID("enc-raw-key-info"), h.Class("readout"), g.Text("32 bytes (256-bit)")),
					),
					h.Div(h.Class("input-group"),
						h.Input(h.Type("password"), h.ID("enc-raw-key"), h.Class("grow mono"), h.AutoComplete("off"),
							h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
							h.Placeholder("Paste or generate a 32-byte hex key")),
						ui.Button("enc-raw-key-show", "Show", "secondary", h.Aria("pressed", "false"), h.Aria("controls", "enc-raw-key")),
					),
				),
				ui.Row(
					h.Select(h.ID("enc-raw-key-format"), h.Class("key-format-select"), h.Aria("label", "Raw key encoding"),
						h.Option(h.Value("hex"), h.Selected(), g.Text("Hex")),
						h.Option(h.Value("base64"), g.Text("Base64")),
						h.Option(h.Value("base64url"), g.Text("Base64URL")),
					),
					ui.Button("enc-raw-key-generate", "Generate random key", "secondary"),
					ui.CopyButton("enc-raw-key", "Copy key"),
					ui.Button("enc-raw-key-download", "Download .key", "secondary"),
				),
				h.P(h.ID("enc-raw-key-hint"), h.Class("hint"),
					g.Text("Direct symmetric key with no KDF. Must match the selected cipher's exact key length (32 bytes for AES-256 / ChaCha20 / XChaCha20).")),
			),

			// Keyfile source.
			h.Div(h.ID("enc-key-keyfile-group"), h.Class("keyfile-zone"), ui.Hidden(),
				ui.Dropzone("enc-keyfile-drop", "enc-keyfile-input",
					"Drop a keyfile here, or choose one",
					fmt.Sprintf("Up to %d MiB. Exact cipher key length is used directly; any other size is derived deterministically via HKDF-SHA256.", maxKeyfileMiB),
				),
				ui.Row(
					h.P(h.ID("enc-keyfile-info"), h.Class("hint mono grow"), g.Text("No keyfile selected.")),
					ui.Button("enc-keyfile-clear", "Clear keyfile", "quiet", ui.Hidden()),
				),
			),

			// Work mode tabs: Text, Encrypt file, Decrypt file.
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
					h.Div(h.ID("enc-raw-nonce-row"), ui.Hidden(),
						h.Div(h.Class("field"),
							h.Div(h.Class("field-head"),
								h.Label(h.For("enc-raw-nonce"), g.Text("Nonce / IV (Raw detached mode)")),
								h.Span(h.ID("enc-nonce-len"), h.Class("readout"), g.Text("12 bytes (96-bit)")),
							),
							h.Div(h.Class("input-group"),
								h.Input(h.Type("text"), h.ID("enc-raw-nonce"), h.Class("grow mono"),
									h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
									h.Placeholder("Leave blank to generate on encrypt; required on decrypt")),
								ui.Button("enc-raw-nonce-generate", "Generate", "secondary"),
							),
						),
						ui.Row(
							h.Select(h.ID("enc-raw-nonce-format"), h.Class("key-format-select"), h.Aria("label", "Raw IV and ciphertext encoding"),
								h.Option(h.Value("hex"), h.Selected(), g.Text("Hex")),
								h.Option(h.Value("base64"), g.Text("Base64")),
							),
							ui.CopyButton("enc-raw-nonce", "Copy IV"),
						),
						ui.Hint(g.Text("Both the Nonce/IV and raw ciphertext use this encoding for OpenSSL, Python, Go, or Web Crypto interop.")),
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
					fmt.Sprintf("Up to %d MiB. Saved locally as a binary .lue envelope (LUE2) with the selected cipher and key mode.", maxFileMiB),
				)},
				ui.Tab{ID: "enc-tab-open", Label: "Decrypt a file", Panel: ui.Dropzone("enc-open-drop", "enc-open-input",
					"Drop an encrypted file here, or choose one",
					"Auto-detects LUE2, LUE1, ASCII armor, Base64/Hex, and legacy v1 files (.lue, .enc, .txt).",
					h.Accept(legacyExtensions),
				)},
			),

			// Optional Additional Authenticated Data (collapsed by default).
			h.Details(h.ID("enc-aad-details"), h.Class("details-inline"),
				h.Summary(g.Text("Advanced (AAD)")),
				ui.Field("enc-aad", "Additional Authenticated Data (optional)",
					h.Input(h.Type("text"), h.ID("enc-aad"), h.Class("mono"),
						h.SpellCheck("false"), g.Attr("autocapitalize", "off"),
						h.Placeholder("Optional context metadata bound to the authentication tag")),
				),
				ui.Hint(g.Text("Authenticated alongside the LUE2 header without being stored in the envelope. The exact same AAD must be supplied to decrypt.")),
			),

			h.P(h.ID("enc-detected"), h.Class("result-badge"), ui.Hidden()),
			ui.Status("enc-status"),
		),

		// Right-hand Settings & Format Spec column.
		g.Group{
			ui.Panel(
				ui.Label("Settings"),
				ui.Field("enc-cipher", "Cipher (AEAD)",
					h.Select(h.ID("enc-cipher"),
						h.Option(h.Value("aes-256-gcm"), h.Selected(), g.Text("AES-256-GCM")),
						h.Option(h.Value("xchacha20-poly1305"), g.Text("XChaCha20-Poly1305")),
						h.Option(h.Value("chacha20-poly1305"), g.Text("ChaCha20-Poly1305")),
						h.Option(h.Value("aes-192-gcm"), g.Text("AES-192-GCM")),
						h.Option(h.Value("aes-128-gcm"), g.Text("AES-128-GCM")),
					),
				),
				ui.Field("enc-key-mode", "Key source",
					h.Select(h.ID("enc-key-mode"),
						h.Option(h.Value("password"), h.Selected(), g.Text("Password / passphrase")),
						h.Option(h.Value("raw"), g.Text("Raw symmetric key")),
						h.Option(h.Value("keyfile"), g.Text("Keyfile")),
					),
				),
				h.Div(h.ID("enc-kdf-field"),
					ui.Field("enc-kdf", "Key derivation (KDF)",
						h.Select(h.ID("enc-kdf"),
							h.Option(h.Value("argon2id"), h.Selected(), g.Text("Argon2id (recommended)")),
							h.Option(h.Value("pbkdf2-sha256"), g.Text("PBKDF2-HMAC-SHA256")),
							h.Option(h.Value("pbkdf2-sha512"), g.Text("PBKDF2-HMAC-SHA512")),
							h.Option(h.Value("scrypt"), g.Text("scrypt")),
						),
					),
				),
				ui.Field("enc-output-format", "Text output format",
					h.Select(h.ID("enc-output-format"),
						h.Option(h.Value("base64"), h.Selected(), g.Text("Base64")),
						h.Option(h.Value("armor"), g.Text("ASCII Armor")),
						h.Option(h.Value("base64url"), g.Text("Base64URL")),
						h.Option(h.Value("hex"), g.Text("Hex")),
						h.Option(h.Value("raw"), g.Text("Raw + IV")),
					),
				),
			),
			ui.Panel(
				ui.Label("Format"),
				h.Dl(h.Class("spec"),
					h.Div(h.Dt(g.Text("Cipher")), h.Dd(h.ID("enc-spec-cipher"), g.Text("AES-256-GCM"))),
					h.Div(h.Dt(g.Text("Key / Nonce")), h.Dd(h.ID("enc-spec-sizes"), g.Text("256-bit / 96-bit"))),
					h.Div(h.Dt(g.Text("KDF")), h.Dd(h.ID("enc-spec-kdf"), g.Text("Argon2id (t=3, 32 MiB, p=1)"))),
					h.Div(h.Dt(g.Text("Container")), h.Dd(h.ID("enc-spec-container"), g.Text("LUE2 · Base64"))),
					h.Div(h.Dt(g.Text("Decrypt")), h.Dd(g.Text("Auto-detects LUE2, LUE1, v1"))),
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your data is protected")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Only authenticated (AEAD) ciphers are offered: AES-256-GCM, XChaCha20-Poly1305, ChaCha20-Poly1305, AES-192-GCM, and AES-128-GCM. Any alteration to the header, ciphertext, or AAD fails verification immediately.")),
					h.Li(g.Textf("Password mode defaults to Argon2id (t=%d, m=%d MiB, p=%d) with a fresh 16-byte random salt per message; PBKDF2-HMAC-SHA256 (%s rounds), PBKDF2-HMAC-SHA512 (%s rounds), and scrypt (N=%d, r=%d, p=%d) are also available.",
						envelope.DefaultArgon2Time, envelope.DefaultArgon2MemoryKiB/1024, envelope.DefaultArgon2Threads,
						thousands(envelope.DefaultIterations), thousands(envelope.DefaultPBKDF2SHA512Iterations),
						1<<envelope.DefaultScryptLogN, envelope.DefaultScryptR, envelope.DefaultScryptP)),
					h.Li(g.Text("Raw symmetric keys (Hex, Base64, or Base64URL) and local keyfiles skip password stretching. Keyfiles matching the exact cipher key length are used directly; other sizes are derived deterministically with domain-separated HKDF-SHA256.")),
					h.Li(g.Text("Every LUE2 envelope authenticates its complete header (plus any optional AAD). Decryption automatically recognizes LUE2, LUE1, ASCII Armor, Base64/Base64URL/Hex, and legacy v1 payloads.")),
					h.Li(g.Text("All cryptography runs locally in your browser via Go WebAssembly and Web Crypto. Nothing is ever uploaded.")),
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
