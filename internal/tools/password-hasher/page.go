package passwordhasher

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/FumingPower3925/libreutils/internal/ui"
)

func page() g.Node {
	return ui.Bench(
		ui.Panel(
			ui.Tabs("Password hasher mode",
				ui.Tab{ID: "ph-tab-generate", Label: "Generate hash", Panel: generatePanel()},
				ui.Tab{ID: "ph-tab-verify", Label: "Verify & inspect", Panel: verifyPanel()},
			),
		),
		g.Group{
			ui.Panel(
				ui.Label("Supported formats"),
				ui.Spec(
					[2]string{"Argon2id", "$argon2id$v=19$m=...,t=...,p=...$salt$hash"},
					[2]string{"Argon2i", "$argon2i$v=19$m=...,t=...,p=...$salt$hash"},
					[2]string{"Bcrypt", "$2b$ / $2a$ / $2y$ (cost 4–14)"},
					[2]string{"Execution", "Local WebAssembly worker"},
				),
			),
			h.Details(h.Class("panel"),
				h.Summary(g.Text("Algorithm guidance")),
				h.Ul(h.Class("ruled-list"),
					h.Li(g.Text("Argon2id is the modern OWASP recommendation for password hashing, combining side-channel resistance with memory hardness.")),
					h.Li(g.Text("Bcrypt truncates or rejects inputs over 72 bytes. This tool refuses passwords longer than 72 bytes in Bcrypt mode rather than silently truncating them.")),
					h.Li(g.Text("Every generated hash uses a fresh cryptographically random salt. Passwords and hashes never leave your browser.")),
				),
			),
		},
	)
}

func generatePanel() g.Node {
	return g.Group{
		ui.Field("ph-alg", "Algorithm",
			h.Select(h.ID("ph-alg"),
				h.Option(h.Value("argon2id"), h.Selected(), g.Text("Argon2id (recommended · PHC v19)")),
				h.Option(h.Value("argon2i"), g.Text("Argon2i (PHC v19)")),
				h.Option(h.Value("bcrypt-2b"), g.Text("Bcrypt ($2b$)")),
				h.Option(h.Value("bcrypt-2a"), g.Text("Bcrypt ($2a$)")),
			),
		),
		ui.Field("ph-password", "Password",
			h.Div(h.Class("input-group"),
				h.Input(h.Type("password"), h.ID("ph-password"), h.AutoComplete("new-password"),
					h.Placeholder("Enter password to hash")),
				ui.Button("ph-pw-toggle", "Show", "secondary"),
			),
		),
		h.Div(h.ID("ph-argon2-params"),
			h.Div(h.Class("grid-2"),
				ui.Field("ph-memory", "Memory (KiB)",
					h.Input(h.Type("number"), h.ID("ph-memory"), h.Class("mono"), h.Min("64"), h.Max("131072"), h.Step("64"), h.Value("19456")),
				),
				ui.Field("ph-time", "Iterations (t)",
					h.Input(h.Type("number"), h.ID("ph-time"), h.Class("mono"), h.Min("1"), h.Max("20"), h.Value("2")),
				),
			),
			h.Div(h.Class("grid-2"),
				ui.Field("ph-threads", "Parallelism (p)",
					h.Input(h.Type("number"), h.ID("ph-threads"), h.Class("mono"), h.Min("1"), h.Max("4"), h.Value("1")),
				),
				ui.Field("ph-keylen", "Hash length (bytes)",
					h.Input(h.Type("number"), h.ID("ph-keylen"), h.Class("mono"), h.Min("16"), h.Max("64"), h.Value("32")),
				),
			),
		),
		h.Div(h.ID("ph-bcrypt-params"), ui.Hidden(),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("ph-cost"), g.Text("Bcrypt cost factor (4–14)")),
					h.Output(h.ID("ph-cost-readout"), h.Class("readout"), h.For("ph-cost"), g.Text("10")),
				),
				h.Input(h.Type("range"), h.ID("ph-cost"), h.Min("4"), h.Max("14"), h.Value("10")),
				h.Div(h.Class("range-scale"), h.Aria("hidden", "true"),
					h.Span(g.Text("4")), h.Span(g.Text("9")), h.Span(g.Text("14")),
				),
			),
		),
		ui.Row(
			ui.Button("ph-generate", "Generate hash", "primary"),
			ui.Button("ph-clear", "Clear", "quiet"),
		),
		ui.Status("ph-gen-status"),
		h.Div(h.ID("ph-gen-result"), ui.Hidden(),
			h.P(h.ID("ph-gen-summary"), h.Class("ph-summary mono")),
			h.Div(h.Class("field"),
				h.Div(h.Class("field-head"),
					h.Label(h.For("ph-hash-out"), g.Text("Encoded hash")),
					ui.CopyButton("ph-hash-out", "Copy hash"),
				),
				h.Textarea(h.ID("ph-hash-out"), h.Class("mono"), h.ReadOnly(), h.Rows("3"), h.SpellCheck("false")),
			),
			ui.Row(
				ui.Button("ph-send-verify", "Verify this hash", "secondary"),
			),
		),
	}
}

func verifyPanel() g.Node {
	return g.Group{
		ui.Field("ph-verify-hash", "Encoded hash (Argon2id, Argon2i, or Bcrypt)",
			h.Textarea(h.ID("ph-verify-hash"), h.Class("mono"), h.Rows("3"), h.SpellCheck("false"), h.AutoComplete("off"),
				g.Attr("autocapitalize", "off"),
				h.Placeholder("$argon2id$v=19$m=19456,t=2,p=1$...  or  $2b$10$...")),
		),
		h.P(h.ID("ph-parsed-summary"), h.Class("ph-summary mono"), ui.Hidden()),
		ui.Field("ph-verify-password", "Candidate password",
			h.Div(h.Class("input-group"),
				h.Input(h.Type("password"), h.ID("ph-verify-password"), h.AutoComplete("off"),
					h.Placeholder("Enter password to verify against the hash")),
				ui.Button("ph-verify-pw-toggle", "Show", "secondary"),
			),
		),
		ui.Row(
			ui.Button("ph-verify-btn", "Verify password", "primary"),
			ui.Button("ph-verify-sample", "Load sample", "secondary"),
			ui.Button("ph-verify-clear", "Clear", "quiet"),
		),
		h.P(h.ID("ph-verdict"), h.Class("ph-verdict"), h.Data("state", "info"), h.Role("status"), ui.Hidden()),
		ui.Status("ph-verify-status"),
	}
}
