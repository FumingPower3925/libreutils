package jwtinspector

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

// algorithm is one entry of the signing menu.
type algorithm struct{ name, label string }

// algorithms lists what the page signs with, in the order of the menu. The
// tests hold the list to what the Go reference implements.
var algorithms = []algorithm{
	{"HS256", "HS256 · HMAC SHA-256"},
	{"HS384", "HS384 · HMAC SHA-384"},
	{"HS512", "HS512 · HMAC SHA-512"},
	{"RS256", "RS256 · RSA PKCS #1 SHA-256"},
	{"RS384", "RS384 · RSA PKCS #1 SHA-384"},
	{"RS512", "RS512 · RSA PKCS #1 SHA-512"},
	{"PS256", "PS256 · RSA-PSS SHA-256"},
	{"PS384", "PS384 · RSA-PSS SHA-384"},
	{"PS512", "PS512 · RSA-PSS SHA-512"},
	{"ES256", "ES256 · ECDSA P-256"},
	{"ES384", "ES384 · ECDSA P-384"},
	{"ES512", "ES512 · ECDSA P-521"},
	{"EdDSA", "EdDSA · Ed25519"},
}

// expiryPresets are the buttons that set exp, in seconds from now.
var expiryPresets = []struct {
	label   string
	seconds string
}{{"+15m", "900"}, {"+1h", "3600"}, {"+24h", "86400"}, {"+7d", "604800"}}

const (
	defaultHeader  = "{\n  \"alg\": \"HS256\",\n  \"typ\": \"JWT\"\n}"
	defaultPayload = "{\n  \"iss\": \"https://issuer.example\",\n  \"sub\": \"1234567890\",\n  \"name\": \"Jane Doe\"\n}"
)

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("What to do with a token",
				ui.Tab{ID: "jwt-tab-inspect", Label: "Inspect & verify", Panel: inspectPanel()},
				ui.Tab{ID: "jwt-tab-sign", Label: "Generate & sign", Panel: signPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Algorithms"),
				ui.Spec(
					[2]string{"HMAC", "HS256 · HS384 · HS512"},
					[2]string{"RSA PKCS #1", "RS256 · RS384 · RS512"},
					[2]string{"RSA-PSS", "PS256 · PS384 · PS512"},
					[2]string{"ECDSA", "ES256 · ES384 · ES512"},
					[2]string{"EdDSA", "Ed25519"},
					[2]string{"Keys", "PEM or JWK"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("How your token is handled")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Signatures are made and checked by your browser's own Web Crypto. Tokens, secrets and keys are never uploaded, stored or logged.")),
					h.Li(g.Text("A token with alg none is shown but never reported as valid: it has no signature to check.")),
					h.Li(g.Text("The key has to suit the algorithm in the header. A public key is never used as an HMAC secret, which is how algorithm confusion attacks work.")),
					h.Li(g.Text("exp, nbf and iat are seconds since 1970. They are shown in your time zone and in UTC, and the status follows the clock while the page is open.")),
					h.Li(g.Text("Reading a token is not trusting it. Decoding needs no key, so anyone can read what a token says; only a verified signature shows who wrote it.")),
				),
			),
		},
	)
}

func part(class, id, label string) g.Node {
	return h.Div(h.Class("field"),
		h.Div(h.Class("field-head"),
			h.Label(h.For(id), h.Class(class), g.Text(label)),
			ui.CopyButton(id, "Copy"),
		),
		h.Textarea(h.ID(id), h.Class("mono"), h.ReadOnly(), h.Rows("8"), h.SpellCheck("false")),
	)
}

func inspectPanel() g.Node {
	return g.Group{
		ui.Field("jwt-token", "Token",
			h.Textarea(h.ID("jwt-token"), h.Class("mono"), h.Rows("5"), h.SpellCheck("false"), h.AutoComplete("off"),
				g.Attr("autocapitalize", "off"), h.Placeholder("Paste a JWT: header.payload.signature (a leading Bearer is fine)")),
		),
		ui.Row(
			ui.Button("jwt-sample", "Load sample", "secondary"),
			ui.Button("jwt-clear", "Clear", "quiet"),
		),
		ui.Status("jwt-status"),
		h.P(h.ID("jwt-segments"), h.Class("jwt-parts mono"), h.Aria("label", "The three parts of the token"), ui.Hidden()),
		h.Div(h.ID("jwt-result"), ui.Hidden(),
			h.Div(h.Class("jwt-pills"),
				h.P(h.ID("jwt-verdict"), h.Class("jwt-pill"), h.Data("state", "info"), h.Role("status")),
				h.P(h.ID("jwt-expiry"), h.Class("jwt-pill"), h.Data("state", "info")),
			),
			h.Div(h.Class("grid-2 panes"),
				part("jwt-part-header", "jwt-header-json", "Header"),
				part("jwt-part-payload", "jwt-payload-json", "Payload"),
			),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Span(h.Class("jwt-part-signature jwt-label"), g.Text("Signature")),
				),
				h.Div(h.ID("jwt-key-secret"), ui.Hidden(),
					ui.Field("jwt-secret", "Secret",
						h.Input(h.Type("text"), h.ID("jwt-secret"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
							g.Attr("autocapitalize", "off"), h.Placeholder("The shared secret the token was signed with")),
					),
					ui.Checkbox("jwt-secret-encoded", "The secret is Base64URL-encoded", false),
				),
				h.Div(h.ID("jwt-key-public"), ui.Hidden(),
					ui.Field("jwt-public", "Public key",
						h.Textarea(h.ID("jwt-public"), h.Class("mono"), h.Rows("6"), h.SpellCheck("false"), h.AutoComplete("off"),
							g.Attr("autocapitalize", "off"), h.Placeholder("-----BEGIN PUBLIC KEY-----  or a JWK, or a JWK Set")),
					),
				),
				h.P(h.ID("jwt-key-hint"), h.Class("hint")),
				ui.Status("jwt-key-status"),
			),
			ui.Label("Registered claims"),
			ui.Table("Registered claims of the payload", "jwt-claims-body", "Claim", "Value", "Meaning"),
			h.P(h.ID("jwt-claims-empty"), h.Class("hint"), ui.Hidden(), g.Text("This payload has none of the registered claims.")),
		),
	}
}

func signPanel() g.Node {
	options := make([]g.Node, len(algorithms))
	for i, alg := range algorithms {
		options[i] = h.Option(h.Value(alg.name), g.If(i == 0, h.Selected()), g.Text(alg.label))
	}
	presets := make([]g.Node, len(expiryPresets))
	for i, preset := range expiryPresets {
		presets[i] = h.Button(h.Type("button"), h.Class("btn btn-secondary"), h.Data("exp-preset", preset.seconds), g.Text(preset.label))
	}
	return g.Group{
		ui.Field("jwt-sign-alg", "Algorithm", h.Select(h.ID("jwt-sign-alg"), g.Group(options))),
		h.Div(h.Class("grid-2 panes"),
			ui.Field("jwt-sign-header", "Header",
				h.Textarea(h.ID("jwt-sign-header"), h.Class("mono"), h.Rows("8"), h.SpellCheck("false"), g.Text(defaultHeader)),
			),
			ui.Field("jwt-sign-payload", "Payload",
				h.Textarea(h.ID("jwt-sign-payload"), h.Class("mono"), h.Rows("8"), h.SpellCheck("false"), g.Text(defaultPayload)),
			),
		),
		h.Div(h.Class("field"),
			h.Span(h.Class("jwt-label"), g.Text("Set the expiry to now plus")),
			ui.Row(g.Group(presets), ui.Button("jwt-sign-iat", "Set iat to now", "quiet")),
		),
		h.Div(h.ID("jwt-sign-hmac"),
			ui.Field("jwt-sign-secret", "Secret",
				h.Input(h.Type("text"), h.ID("jwt-sign-secret"), h.Class("mono"), h.AutoComplete("off"), h.SpellCheck("false"),
					g.Attr("autocapitalize", "off"), h.Placeholder("The shared secret to sign with")),
			),
			ui.Row(ui.Button("jwt-sign-random", "Generate random secret", "secondary")),
		),
		h.Div(h.ID("jwt-sign-pair"), ui.Hidden(),
			ui.Field("jwt-sign-private", "Private key",
				h.Textarea(h.ID("jwt-sign-private"), h.Class("mono"), h.Rows("6"), h.SpellCheck("false"), h.AutoComplete("off"),
					g.Attr("autocapitalize", "off"), h.Placeholder("-----BEGIN PRIVATE KEY-----  (PKCS #8), or a private JWK")),
			),
			ui.Row(ui.Button("jwt-sign-keygen", "Generate test key pair", "secondary")),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("jwt-sign-public"), g.Text("Public key")),
					ui.CopyButton("jwt-sign-public", "Copy"),
				),
				h.Textarea(h.ID("jwt-sign-public"), h.Class("mono"), h.ReadOnly(), h.Rows("6"), h.SpellCheck("false"),
					h.Placeholder("Appears when a test key pair is generated")),
			),
		),
		h.Div(h.Class("field"),
			h.Div(h.Class("field-head"),
				h.Label(h.For("jwt-sign-output"), g.Text("Signed token")),
			),
			h.Textarea(h.ID("jwt-sign-output"), h.Class("mono"), h.ReadOnly(), h.Rows("5"), h.SpellCheck("false")),
		),
		ui.Row(
			ui.CopyButton("jwt-sign-output", "Copy JWT"),
			ui.Button("jwt-sign-inspect", "Inspect this token", "primary"),
		),
		ui.Hint(g.Text("Keys and secrets are used by your browser only. They are never sent anywhere, and nothing is saved when you leave the page.")),
		ui.Status("jwt-sign-status"),
	}
}
