package certdecoder

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Dropzone("cert-drop", "cert-file", "Drop a certificate file here, or click to choose",
				"Accepts .pem, .crt, .cer, or .der files (single certificate or full chain, up to 1 MB).",
				h.Accept(".pem,.crt,.cer,.der,application/x-x509-ca-cert,application/pkix-cert")),
			ui.Field("cert-input", "Or paste PEM certificate (single or chain)",
				h.Textarea(h.ID("cert-input"), h.Class("mono"), h.Rows("7"), h.SpellCheck("false"), h.AutoComplete("off"),
					g.Attr("autocapitalize", "off"),
					h.Placeholder("-----BEGIN CERTIFICATE-----\n...\n-----END CERTIFICATE-----")),
			),
			ui.Row(
				ui.Button("cert-sample", "Load sample certificate", "secondary"),
				ui.Button("cert-clear", "Clear", "quiet"),
			),
			ui.Status("cert-status"),
			h.Div(h.ID("cert-output"), h.Class("cert-card"), ui.Hidden(),
				h.Div(h.ID("cert-chain-nav"), h.Class("cert-chain-nav"), ui.Hidden()),
				h.Div(h.Class("cert-pills"),
					h.Span(h.ID("cert-validity-pill"), h.Class("cert-pill"), h.Data("state", "info")),
					h.Span(h.ID("cert-ca-pill"), h.Class("cert-pill"), h.Data("state", "info")),
					h.Span(h.ID("cert-key-pill"), h.Class("cert-pill"), h.Data("state", "info")),
					h.Span(h.ID("cert-selfsigned-pill"), h.Class("cert-pill"), h.Data("state", "info"), ui.Hidden()),
				),
				ui.Label("Certificate details"),
				ui.Table("Decoded X.509 certificate fields", "cert-details-body", "Field", "Value"),
				ui.Label("Subject Alternative Names (SANs)"),
				h.Div(h.ID("cert-sans"), h.Class("cert-tags")),
				ui.Label("Key Usage & Extensions"),
				h.Div(h.ID("cert-usages"), h.Class("cert-tags")),
				ui.Label("Fingerprints"),
				h.Div(h.Class("cert-fp-row"),
					h.Span(h.Class("badge"), g.Text("SHA-256")),
					h.Code(h.ID("cert-fp-sha256"), h.Class("cert-fp-val")),
					ui.CopyButton("cert-fp-sha256", "Copy"),
				),
				h.Div(h.Class("cert-fp-row"),
					h.Span(h.Class("badge"), g.Text("SHA-1")),
					h.Code(h.ID("cert-fp-sha1"), h.Class("cert-fp-val")),
					ui.CopyButton("cert-fp-sha1", "Copy"),
				),
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Supported formats"),
				ui.Spec(
					[2]string{"PEM", "Single cert or full chain"},
					[2]string{"DER", "Binary .der / .cer / .crt"},
					[2]string{"Keys", "RSA · ECDSA · Ed25519"},
					[2]string{"Digests", "SHA-256 · SHA-1"},
					[2]string{"Limit", "Up to 32 certs, 1 MiB"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("Privacy & verification notes")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("ASN.1 DER decoding and SHA-256/SHA-1 fingerprints run entirely in your browser. Certificates are never uploaded.")),
					h.Li(g.Text("If you accidentally paste a private key, the decoder warns immediately and refuses to process it.")),
					h.Li(g.Text("This tool inspects certificate contents and validity dates; it does not check revocation (OCSP/CRL) or your system trust store.")),
				),
			),
		},
	)
}
