package sshkeygen

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("SSH key workspace",
				ui.Tab{ID: "ssh-tab-generate", Label: "Generate key pair", Panel: generatePanel()},
				ui.Tab{ID: "ssh-tab-inspect", Label: "Inspect & fingerprint", Panel: inspectPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Supported keys"),
				ui.Spec(
					[2]string{"Generate", "Ed25519 · ECDSA P-256/384 · RSA 2048/4096"},
					[2]string{"Inspect", "Ed25519 · ECDSA P-256/384/521 · RSA"},
					[2]string{"Format", "OpenSSH private key & authorized_keys"},
					[2]string{"Digests", "SHA-256 · MD5 · Randomart"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("Security & local generation")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Key pairs are generated locally using your browser's Web Crypto API. Private keys never leave your device.")),
					h.Li(g.Text("Generated OpenSSH private keys are unencrypted for immediate inspection; protect them with ssh-keygen -p after saving if needed.")),
					h.Li(g.Text("Ed25519 is recommended for new SSH keys: fast, compact, and resistant to common implementation pitfalls.")),
					h.Li(g.Text("The 17x9 ASCII randomart uses OpenSSH's Drunken Bishop algorithm over the SHA-256 public key digest.")),
				),
			),
		},
	)
}

func generatePanel() g.Node {
	return g.Group{
		h.Div(h.Class("grid-2"),
			ui.Field("ssh-alg", "Key type",
				h.Select(h.ID("ssh-alg"),
					h.Option(h.Value("ed25519"), h.Selected(), g.Text("Ed25519 (recommended)")),
					h.Option(h.Value("ecdsa-p256"), g.Text("ECDSA P-256")),
					h.Option(h.Value("ecdsa-p384"), g.Text("ECDSA P-384")),
					h.Option(h.Value("rsa-2048"), g.Text("RSA 2048-bit")),
					h.Option(h.Value("rsa-4096"), g.Text("RSA 4096-bit")),
				),
			),
			ui.Field("ssh-comment", "Comment (optional)",
				h.Input(h.Type("text"), h.ID("ssh-comment"), h.AutoComplete("off"), h.SpellCheck("false"),
					h.Placeholder("user@host")),
			),
		),
		ui.Row(
			ui.Button("ssh-generate", "Generate key pair", "primary"),
		),
		ui.Status("ssh-gen-status"),
		h.Div(h.ID("ssh-gen-result"), h.Class("ssh-result"), ui.Hidden(),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("ssh-pub-out"), g.Text("Public key (authorized_keys)")),
					h.Div(h.Class("pane-tools"),
						ui.CopyButton("ssh-pub-out", "Copy"),
						ui.Button("ssh-pub-download", "Download .pub", "secondary"),
					),
				),
				h.Textarea(h.ID("ssh-pub-out"), h.Class("mono"), h.ReadOnly(), h.Rows("3"), h.SpellCheck("false")),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("ssh-priv-out"), g.Text("OpenSSH private key")),
					h.Div(h.Class("pane-tools"),
						ui.CopyButton("ssh-priv-out", "Copy"),
						ui.Button("ssh-priv-download", "Download private key", "secondary"),
					),
				),
				h.Textarea(h.ID("ssh-priv-out"), h.Class("mono"), h.ReadOnly(), h.Rows("8"), h.SpellCheck("false")),
			),
			ui.Label("Fingerprints"),
			h.Div(h.Class("ssh-fp-grid"),
				h.Div(h.Class("ssh-fp-row"),
					h.Span(h.Class("badge"), g.Text("SHA-256")),
					h.Code(h.ID("ssh-gen-sha256"), h.Class("ssh-fp-val")),
					ui.CopyButton("ssh-gen-sha256", "Copy"),
				),
				h.Div(h.Class("ssh-fp-row"),
					h.Span(h.Class("badge"), g.Text("MD5")),
					h.Code(h.ID("ssh-gen-md5"), h.Class("ssh-fp-val")),
					ui.CopyButton("ssh-gen-md5", "Copy"),
				),
			),
			ui.Label("Randomart"),
			h.Pre(h.ID("ssh-gen-art"), h.Class("ssh-randomart mono")),
		),
	}
}

func inspectPanel() g.Node {
	return g.Group{
		ui.Field("ssh-inspect-input", "OpenSSH public key",
			h.Textarea(h.ID("ssh-inspect-input"), h.Class("mono"), h.Rows("4"), h.SpellCheck("false"), h.AutoComplete("off"),
				g.Attr("autocapitalize", "off"),
				h.Placeholder("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... user@host")),
		),
		ui.Row(
			ui.Button("ssh-inspect-sample", "Load sample key", "secondary"),
			ui.Button("ssh-inspect-clear", "Clear", "quiet"),
		),
		ui.Status("ssh-inspect-status"),
		h.Div(h.ID("ssh-inspect-result"), h.Class("ssh-result"), ui.Hidden(),
			ui.Label("Key metadata"),
			ui.Table("Inspected OpenSSH public key metadata", "ssh-inspect-table", "Property", "Value"),
			ui.Label("Fingerprints"),
			h.Div(h.Class("ssh-fp-grid"),
				h.Div(h.Class("ssh-fp-row"),
					h.Span(h.Class("badge"), g.Text("SHA-256")),
					h.Code(h.ID("ssh-inspect-sha256"), h.Class("ssh-fp-val")),
					ui.CopyButton("ssh-inspect-sha256", "Copy"),
				),
				h.Div(h.Class("ssh-fp-row"),
					h.Span(h.Class("badge"), g.Text("MD5")),
					h.Code(h.ID("ssh-inspect-md5"), h.Class("ssh-fp-val")),
					ui.CopyButton("ssh-inspect-md5", "Copy"),
				),
			),
			ui.Label("Randomart"),
			h.Pre(h.ID("ssh-inspect-art"), h.Class("ssh-randomart mono")),
		),
	}
}
