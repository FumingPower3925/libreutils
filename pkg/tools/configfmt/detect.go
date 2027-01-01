package configfmt

import (
	"regexp"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

var (
	tomlAssignment = regexp.MustCompile(`^[ \t]*("[^"\n]*"|'[^'\n]*'|[A-Za-z0-9_-]+)([ \t]*\.[ \t]*("[^"\n]*"|'[^'\n]*'|[A-Za-z0-9_-]+))*[ \t]*=`)
	toonHeaderLine = regexp.MustCompile(`^[ \t]*(- )?("[^"\n]*"|[^ \t:\[\]"\n]*)\[[0-9]+[|\t]?\](\{[^\n]*\})?:`)
)

// Detect guesses the format of a document. It is the first of the formats, in
// the order JSON, JSONC, JSON Lines, TOML, TOON and YAML, that reads the whole
// text. When none does, it is the one that the text looks most like, so that
// the error the converter shows is the one that is likely to help.
func Detect(text string) string {
	t := normalize(text)
	if _, err := jsontree.Parse(t, jsontree.Options{}); err == nil {
		return FormatJSON
	}
	if _, err := jsontree.Parse(t, jsontree.Options{Comments: true, TrailingCommas: true}); err == nil {
		return FormatJSONC
	}
	if looksJSONL(t) {
		return FormatJSONL
	}
	lines := strings.Split(t, "\n")
	toml, toon := false, false
	for _, line := range lines {
		toml = toml || tomlAssignment.MatchString(line)
		toon = toon || toonHeaderLine.MatchString(line)
	}
	if toml && reads(t, parseTOML) {
		return FormatTOML
	}
	if toon && reads(t, parseTOON) {
		return FormatTOON
	}
	if v, err := capture(t, func() *jsontree.Value { return parseYAML(t) }); err == nil && (!toml || v.Kind != jsontree.String) {
		return FormatYAML
	}
	first := strings.TrimLeft(t, " \t\n")
	switch {
	case toml:
		return FormatTOML
	case toon:
		return FormatTOON
	case opensEveryLine(t):
		return FormatJSONL
	case strings.HasPrefix(first, "{") || strings.HasPrefix(first, "["):
		return FormatJSON
	}
	return FormatYAML
}

// reads says that the parser reads the whole text. A text that is nothing but
// a line of text reads as YAML, but a line that looks like TOML is more
// likely a TOML mistake, which Detect checks for.
func reads(text string, parse func(string) *jsontree.Value) bool {
	if isBlank(text) {
		return false
	}
	_, err := capture(text, func() *jsontree.Value { return parse(text) })
	return err == nil
}

// opensEveryLine says that the text is several lines that each start an
// object or an array, as the lines of JSON Lines do.
func opensEveryLine(text string) bool {
	count := 0
	for line := range strings.SplitSeq(text, "\n") {
		if isBlank(line) {
			continue
		}
		if first := strings.TrimLeft(line, " \t"); first[0] != '{' && first[0] != '[' {
			return false
		}
		count++
	}
	return count >= 2
}

// looksJSONL says that the text is several lines, each an object or an array.
func looksJSONL(text string) bool {
	if !opensEveryLine(text) {
		return false
	}
	for line := range strings.SplitSeq(text, "\n") {
		if isBlank(line) {
			continue
		}
		if _, err := jsontree.Parse(line, jsontree.Options{}); err != nil {
			return false
		}
	}
	return true
}

// Preset is a sample document.
type Preset struct {
	ID     string
	Label  string
	Format string
	// To is the format the sample is best shown converted to.
	To   string
	Text string
}

// Presets lists the samples the interface offers as a quick start.
func Presets() []Preset {
	return []Preset{
		{"api", "API config", FormatJSON, FormatYAML, `{
  "name": "orders-api",
  "version": "2.4.1",
  "server": {
    "host": "0.0.0.0",
    "port": 8080,
    "tls": false
  },
  "database": {
    "url": "postgres://db.internal:5432/orders",
    "pool": { "min": 2, "max": 20 },
    "timeout": 2.5
  },
  "features": ["search", "exports", "webhooks"],
  "limits": [
    { "route": "/orders", "perMinute": 600 },
    { "route": "/exports", "perMinute": 30 }
  ],
  "owner": null
}
`},
		{"kubernetes", "Kubernetes YAML", FormatYAML, FormatJSON, `# A deployment, trimmed to the parts that matter
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  labels:
    app: web
    tier: frontend
spec:
  replicas: 3
  selector:
    matchLabels:
      app: web
  template:
    spec:
      containers:
        - name: web
          image: "registry.example.com/web:1.8.0"
          ports:
            - containerPort: 8080
          env:
            - name: LOG_LEVEL
              value: info
            - name: FEATURES
              value: "search,exports"
          command: ["/bin/web", "--port", "8080"]
          resources:
            limits: {cpu: 500m, memory: 256Mi}
      initContainers: []
  notes: |
    Rolled out by hand.
    Keep three replicas.
`},
		{"cargo", "Cargo.toml", FormatTOML, FormatYAML, `# A Rust package
[package]
name = "fastlog"
version = "0.3.2"
edition = "2021"
authors = ["Ada Lovelace <ada@example.com>"]
license = "MIT OR Apache-2.0"
publish = false

[dependencies]
serde = { version = "1.0", features = ["derive"] }
tokio = { version = "1.38", default-features = false, features = ["rt", "macros"] }

[dev-dependencies]
criterion = "0.5"

[[bin]]
name = "fastlog"
path = "src/main.rs"

[[bin]]
name = "fastlog-bench"
path = "src/bench.rs"

[profile.release]
opt-level = 3
lto = true
released = 2024-03-18
`},
		{"logs", "JSON Lines logs", FormatJSONL, FormatJSON, `{"ts":"2025-03-01T09:14:02Z","level":"info","msg":"server started","port":8080}
{"ts":"2025-03-01T09:14:07Z","level":"warn","msg":"slow query","ms":812,"table":"orders"}
{"ts":"2025-03-01T09:14:09Z","level":"error","msg":"upstream timed out","retry":true,"attempt":2}
`},
	}
}
