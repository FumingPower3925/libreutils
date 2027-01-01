package mcptools

import (
	"bytes"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

var fileDropzoneSlugs = map[string]bool{
	"archive-manager":       true,
	"audio-converter":       true,
	"document-converter":    true,
	"favicon-generator":     true,
	"image-compressor":      true,
	"image-converter":       true,
	"metadata-scrubber":     true,
	"pdf-converter":         true,
	"pdf-tools":             true,
	"qr-code":               true,
	"spreadsheet-converter": true,
	"video-converter":       true,
}

func TestWebMCPGroupAParityAndExports(t *testing.T) {
	type jsCase struct {
		Slug       string         `json:"slug"`
		ScriptPath string         `json:"scriptPath"`
		Op         string         `json:"op"`
		HappyArgs  map[string]any `json:"happyArgs"`
		ErrOp      string         `json:"errOp"`
		ErrArgs    map[string]any `json:"errArgs"`
	}
	type paritySpec struct {
		op          string
		happy       map[string]any
		errOp       string
		errArgs     map[string]any
		compareKeys []string // top-level JSON keys that must match Go mcptools output
	}

	certPEM := makeTestCertPEM(t)
	specs := map[string]paritySpec{
		"json-formatter": {
			op: "format", happy: map[string]any{"text": `{"b":1,"a":2}`, "indent": "  ", "sort_keys": true},
			errOp: "format", errArgs: map[string]any{"text": "{bad"},
			compareKeys: []string{"output"},
		},
		"diff-checker": {
			op: "unified_patch", happy: map[string]any{"original": "a\nb\n", "modified": "a\nc\n"},
			errOp: "", compareKeys: []string{"patch"},
		},
		"text-encoder": {
			op: "encode", happy: map[string]any{"mode": "base64", "text": "hello"},
			errOp: "decode", errArgs: map[string]any{"mode": "base64", "text": "!!!bad!!!"},
			compareKeys: []string{"output"},
		},
		"regex-tester": {
			op: "replace", happy: map[string]any{"pattern": `\d+`, "flags": "g", "text": "a1 b22", "template": "#"},
			errOp: "test", errArgs: map[string]any{"pattern": "[unclosed", "text": "abc"},
			compareKeys: []string{"output"},
		},
		"url-parser": {
			op: "parse", happy: map[string]any{"url": "https://example.com/a/b?x=1#top"},
			errOp: "parse", errArgs: map[string]any{"url": ""},
			compareKeys: []string{"normalized", "origin"},
		},
		"timestamp-converter": {
			op: "convert", happy: map[string]any{"input": "1700000000", "zone": "UTC"},
			errOp: "convert", errArgs: map[string]any{"input": "not-a-date"},
			compareKeys: []string{"epoch_s", "epoch_ms"},
		},
		"uuid-ulid": {
			op: "convert", happy: map[string]any{"input": "018f2b7e-8b9c-7000-8000-000000000001", "to": "ulid"},
			errOp: "inspect", errArgs: map[string]any{"input": "not-a-uuid"},
			compareKeys: []string{"output"},
		},
		"word-counter": {
			op: "analyze", happy: map[string]any{"text": "Hello world from LibreUtils."},
			errOp: "analyze", errArgs: map[string]any{"text": "Hello world", "top_limit": -1},
			compareKeys: []string{"summary"},
		},
		"csv-json": {
			op: "to_json", happy: map[string]any{"text": "name,age\nAda,36", "infer": true},
			errOp: "from_json", errArgs: map[string]any{"text": "{bad"},
			compareKeys: []string{"json"},
		},
		"config-converter": {
			op: "convert", happy: map[string]any{"text": "a: 1\nb: true\n", "from": "yaml", "to": "json"},
			errOp: "convert", errArgs: map[string]any{"text": "a: 1", "to": "nope"},
			compareKeys: []string{"output"},
		},
		"sql-formatter": {
			op: "format", happy: map[string]any{"text": "select id,name from users where id=1", "dialect": "postgresql"},
			errOp: "format", errArgs: map[string]any{"text": ""},
			compareKeys: []string{"output"},
		},
		"code-formatter": {
			op: "format", happy: map[string]any{"text": "function f(x){return x+1;}", "language": "js"},
			errOp: "format", errArgs: map[string]any{"text": "x", "language": "cobol"},
			compareKeys: []string{"output"},
		},
		"markdown-table": {
			op: "convert", happy: map[string]any{"text": "a,b\n1,2", "from": "csv", "to": "markdown-pretty"},
			errOp: "convert", errArgs: map[string]any{"text": ""},
			compareKeys: []string{"output"},
		},
		"case-converter": {
			op: "convert", happy: map[string]any{"text": "XMLHttpRequest"},
			errOp: "convert", errArgs: map[string]any{"text": ""},
		},
		"line-toolkit": {
			op: "transform", happy: map[string]any{"text": "b\na\nb", "sort": "asc", "dedup": "unique-first"},
			errOp: "transform", errArgs: map[string]any{"text": "a", "filter_mode": "keep", "filter_regex": true, "filter_pattern": "[bad"},
			compareKeys: []string{"output"},
		},
		"json-to-types": {
			op: "infer", happy: map[string]any{"text": `{"id":1,"name":"Ada"}`, "target": "go", "root_name": "User"},
			errOp: "infer", errArgs: map[string]any{"text": "{bad", "target": "go"},
			compareKeys: []string{"go"},
		},
		"cron-parser": {
			op: "parse", happy: map[string]any{"expression": "*/15 * * * *", "count": 2, "from": "2026-01-01T00:00:00Z"},
			errOp: "parse", errArgs: map[string]any{"expression": "99 * * * *"},
			compareKeys: []string{"description"},
		},
		"env-compare": {
			op: "compare", happy: map[string]any{"left": "A=1\nB=2\n", "right": "A=1\nC=3\n"},
			compareKeys: []string{"missing_template"},
		},
		"og-preview": {
			op: "generate", happy: map[string]any{"title": "LibreUtils", "description": "Offline tools"},
			errOp: "parse", errArgs: map[string]any{"html": ""},
			compareKeys: []string{"html"},
		},
		"html-jsx": {
			op: "convert", happy: map[string]any{"text": `<div class="x"><br></div>`, "direction": "html-to-jsx"},
			errOp: "convert", errArgs: map[string]any{"text": ""},
			compareKeys: []string{"output"},
		},
		"mock-data": {
			op: "generate", happy: map[string]any{"fields": []map[string]any{{"name": "id", "type": "uuid"}, {"name": "email", "type": "email"}}, "count": 2, "seed": "s1"},
			errOp: "generate", errArgs: map[string]any{"fields": []map[string]any{}},
			compareKeys: []string{"output"},
		},
		"http-headers": {
			op: "inspect", happy: map[string]any{"raw": "HTTP/1.1 200 OK\nContent-Type: text/plain\n"},
			errOp: "inspect", errArgs: map[string]any{"raw": ""},
		},
		"glob-tester": {
			op: "evaluate", happy: map[string]any{"patterns": "**/*.go", "paths": "main.go\nREADME.md"},
			errOp: "evaluate", errArgs: map[string]any{"patterns": "", "paths": "main.go"},
		},
		"unicode-inspector": {
			op: "normalize", happy: map[string]any{"text": "e\u0301", "form": "NFC"},
			errOp: "normalize", errArgs: map[string]any{"text": "a", "form": "NOPE"},
			compareKeys: []string{"output"},
		},
		"encoding-converter": {
			op: "inspect", happy: map[string]any{"text": "hello\nworld"},
			errOp: "convert", errArgs: map[string]any{"text": "hello", "target_encoding": "nope"},
		},
		"binary-decoder": {
			op: "encode_msgpack", happy: map[string]any{"json_text": `{"ok":true}`},
			errOp: "decode_msgpack", errArgs: map[string]any{"input_hex": "zz"},
			compareKeys: []string{"hex", "base64"},
		},
		"lorem-ipsum": {
			op: "generate_text", happy: map[string]any{"corpus": "lorem", "unit": "sentences", "count": 2, "seed": "demo"},
			errOp: "generate_text", errArgs: map[string]any{"unit": "nope"},
			compareKeys: []string{"output"},
		},
		"ascii-art": {
			op: "box", happy: map[string]any{"text": "Hello", "title": "Hi"},
			errOp: "banner", errArgs: map[string]any{"text": ""},
			compareKeys: []string{"output"},
		},
		"color-studio": {
			op: "convert", happy: map[string]any{"color": "#2563eb"},
			errOp: "convert", errArgs: map[string]any{"color": "not-a-color"},
			compareKeys: []string{"hex", "hex8"},
		},
		"svg-optimizer": {
			op: "optimize", happy: map[string]any{"svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><!-- hi --><rect width="10" height="10" fill="#ff0000"/></svg>`},
			errOp: "optimize", errArgs: map[string]any{"svg": ""},
			compareKeys: []string{"output"},
		},
		"css-effects": {
			op: "gradient", happy: map[string]any{"kind": "linear", "angle": 90, "stops": []map[string]any{{"color": "#ff0000", "position": 0}, {"color": "#0000ff", "position": 100}}},
			errOp: "shadow", errArgs: map[string]any{"layers": []map[string]any{}},
			compareKeys: []string{"declaration"},
		},
		"css-units": {
			op: "clamp", happy: map[string]any{"min_size": 16, "max_size": 32, "min_viewport": 320, "max_viewport": 1280},
			errOp: "convert", errArgs: map[string]any{"value": 16, "from": "furlongs"},
		},
		"aspect-ratio": {
			op: "analyze", happy: map[string]any{"width": 1920, "height": 1080},
			errOp: "analyze", errArgs: map[string]any{"width": 0, "height": 1080},
			compareKeys: []string{"ratio", "orientation"},
		},
		"subnet-calculator": {
			op: "calculate", happy: map[string]any{"cidr": "192.168.1.0/24"},
			errOp: "calculate", errArgs: map[string]any{"cidr": "999.999.999.999/24"},
			compareKeys: []string{"network", "broadcast"},
		},
		"chmod-calculator": {
			op: "parse", happy: map[string]any{"mode": "755", "path": "run.sh"},
			errOp: "parse", errArgs: map[string]any{"mode": "9999"},
			compareKeys: []string{"octal", "symbolic", "umask"},
		},
		"byte-converter": {
			op: "convert", happy: map[string]any{"value": "1 GB", "rate": "100 Mbps"},
			errOp: "convert", errArgs: map[string]any{"value": "not-a-size"},
			compareKeys: []string{"transfer_duration"},
		},
		"base-converter": {
			op: "convert", happy: map[string]any{"value": "ff", "from_base": 16, "width": 8},
			errOp: "convert", errArgs: map[string]any{"value": "ff", "from_base": 99},
		},
		"jwt-inspector": {
			op: "sign", happy: map[string]any{"algorithm": "HS256", "payload": `{"sub":"u1"}`, "password": "test-key-value"},
			errOp: "decode", errArgs: map[string]any{"token": "not.a.jwt"},
			compareKeys: []string{"token"},
		},
		"cert-decoder": {
			op: "decode", happy: map[string]any{"pem": certPEM},
			errOp: "decode", errArgs: map[string]any{"pem": "not-a-cert"},
			compareKeys: []string{"count"},
		},
		"ssh-keygen": {
			op: "generate", happy: map[string]any{"algorithm": "ed25519", "comment": "test@local"},
			errOp: "inspect", errArgs: map[string]any{"public_key": "not-a-key"},
		},
		"password-hasher": {
			op: "parse", happy: map[string]any{"hash": "$argon2id$v=19$m=65536,t=3,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"},
			errOp: "parse", errArgs: map[string]any{"hash": "not-a-hash"},
			compareKeys: []string{"family"},
		},
		"password-generator": {
			op: "password", happy: map[string]any{"length": 16},
			errOp: "password", errArgs: map[string]any{"length": 1},
		},
		"totp-authenticator": {
			op: "hotp", happy: map[string]any{"secret": "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", "counter": 0},
			errOp: "parse_uri", errArgs: map[string]any{"uri": "https://not-otpauth"},
			compareKeys: []string{"code", "formatted"},
		},
		"checksum-generator": {
			op: "hash", happy: map[string]any{"text": "hello", "algorithms": []string{"sha256"}},
			errOp: "hash", errArgs: map[string]any{"algorithms": []string{"sha256"}},
		},
		"encryption-decryption": {
			op: "encrypt", happy: map[string]any{"text": "hello", "password": "pw", "iterations": 10000},
			errOp: "decrypt", errArgs: map[string]any{"text": "corrupt", "password": "pw"},
		},
	}

	var cases []jsCase
	wantOps := map[string][]string{}
	for _, tool := range tools.All {
		if fileDropzoneSlugs[tool.Slug] {
			continue
		}
		sp, ok := specs[tool.Slug]
		if !ok {
			t.Fatalf("missing parity spec for Group A tool %q", tool.Slug)
		}
		scriptPath, err := filepath.Abs(filepath.Join("..", "tools", tool.Slug, "tool.js"))
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, jsCase{
			Slug:       tool.Slug,
			ScriptPath: scriptPath,
			Op:         sp.op,
			HappyArgs:  sp.happy,
			ErrOp:      sp.errOp,
			ErrArgs:    sp.errArgs,
		})
		names := make([]string, len(tool.Ops))
		for i, op := range tool.Ops {
			names[i] = op.Name
		}
		slices.Sort(names)
		wantOps[tool.Slug] = names
	}
	if len(cases) != 45 {
		t.Fatalf("expected 45 Group A tools, got %d", len(cases))
	}

	var out struct {
		Results []struct {
			Slug     string         `json:"slug"`
			HasMCP   bool           `json:"hasMCP"`
			Keys     []string       `json:"keys"`
			HappyOK  bool           `json:"happyOK"`
			HappyOut map[string]any `json:"happyOut"`
			HappyErr string         `json:"happyErr"`
			ErrThrew bool           `json:"errThrew"`
		} `json:"results"`
	}
	jstest.Run(t, filepath.Join("testdata", "webmcp_harness.mjs"), map[string]any{"cases": cases}, &out)

	sb, err := mcp.OpenSandbox(t.TempDir(), 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sb.Close() }()
	reg, err := BuildTools(sb, Config{Mode: ModeFull})
	if err != nil {
		t.Fatal(err)
	}
	srv := mcp.NewServer(mcp.ServerOptions{Version: "test"}, reg)

	for _, r := range out.Results {
		t.Run(r.Slug, func(t *testing.T) {
			if !r.HasMCP {
				t.Fatalf("%s does not export mcp", r.Slug)
			}
			if !slices.Equal(r.Keys, wantOps[r.Slug]) {
				t.Errorf("%s mcp keys = %v, want %v", r.Slug, r.Keys, wantOps[r.Slug])
			}
			if !r.HappyOK {
				t.Fatalf("%s JS happy call failed: %s", r.Slug, r.HappyErr)
			}
			sp := specs[r.Slug]
			if sp.errOp != "" && !r.ErrThrew {
				t.Errorf("%s JS error call did not throw", r.Slug)
			}

			if len(sp.compareKeys) > 0 {
				goArgs := make(map[string]any, len(sp.happy)+1)
				maps.Copy(goArgs, sp.happy)
				if len(wantOps[r.Slug]) > 1 {
					goArgs["operation"] = sp.op
				}
				reqBytes, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"method":  "tools/call",
					"params":  map[string]any{"name": toMCPName(r.Slug), "arguments": goArgs},
				})
				respBytes := srv.ProcessMessage(t.Context(), reqBytes)
				var resp mcp.Response
				if err := json.Unmarshal(respBytes, &resp); err != nil {
					t.Fatal(err)
				}
				resMap, _ := resp.Result.(map[string]any)
				if resMap["isError"] == true {
					t.Fatalf("%s Go call failed: %v", r.Slug, resMap)
				}
				goSC, _ := resMap["structuredContent"].(map[string]any)
				for _, key := range sp.compareKeys {
					jsVal, jsOK := lookupFold(r.HappyOut, key)
					goVal, goOK := lookupFold(goSC, key)
					if !jsOK || !goOK {
						t.Errorf("%s missing key %q (jsOK=%v goOK=%v)", r.Slug, key, jsOK, goOK)
						continue
					}
					gotJSON, _ := json.Marshal(jsVal)
					wantJSON, _ := json.Marshal(goVal)
					if !bytes.Equal(gotJSON, wantJSON) {
						t.Errorf("%s parity mismatch on %q:\n  JS: %s\n  Go: %s", r.Slug, key, gotJSON, wantJSON)
					}
				}
			}
		})
	}
}

func lookupFold(m map[string]any, key string) (any, bool) {
	if v, ok := m[key]; ok {
		return v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}

func toMCPName(slug string) string {
	for _, tool := range tools.All {
		if tool.Slug == slug {
			return tool.MCPName()
		}
	}
	return slug
}
