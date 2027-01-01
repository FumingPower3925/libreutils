package mcptools

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"image"
	"image/color"
	"image/png"
	"math/big"
	"testing"
	"time"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/tools"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
	"github.com/FumingPower3925/libreutils/pkg/tools/audioconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
	"github.com/FumingPower3925/libreutils/pkg/tools/qrcode"
	"github.com/FumingPower3925/libreutils/pkg/tools/videoconv"
)

func TestAll57ToolsRegisteredAndSchemasValid(t *testing.T) {
	if len(tools.All) != 57 {
		t.Fatalf("expected 57 tools in catalog, got %d", len(tools.All))
	}
	catalog := Catalog()
	if len(catalog) != len(tools.All) {
		t.Fatalf("Catalog has %d adapters, want %d", len(catalog), len(tools.All))
	}

	sb, err := mcp.OpenSandbox(t.TempDir(), 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sb.Close() }()

	registered, err := BuildTools(sb, Config{Mode: ModeFull})
	if err != nil {
		t.Fatalf("BuildTools(full): %v", err)
	}
	if len(registered) != 57 {
		t.Fatalf("BuildTools(full) returned %d tools, want 57", len(registered))
	}

	for i, tool := range tools.All {
		if len(tool.Ops) == 0 {
			t.Errorf("tool %q defines no Ops", tool.Slug)
			continue
		}
		a, ok := catalog[tool.Slug]
		if !ok {
			t.Errorf("tool %q missing from mcptools.Catalog()", tool.Slug)
			continue
		}
		if registered[i].Def.Name != tool.MCPName() {
			t.Errorf("tool %d name = %q, want %q", i, registered[i].Def.Name, tool.MCPName())
		}
		if registered[i].Def.Annotations == nil || registered[i].Def.Annotations.OpenWorldHint {
			t.Errorf("tool %q must have annotations with openWorldHint=false", tool.Slug)
		}
		var schema map[string]any
		if err := json.Unmarshal(registered[i].Def.InputSchema, &schema); err != nil {
			t.Errorf("tool %q synthesized invalid JSON schema: %v", tool.Slug, err)
		}
		if schema["type"] != "object" {
			t.Errorf("tool %q synthesized schema type = %v, want object", tool.Slug, schema["type"])
		}

		// 1:1 op coverage between registry.Tool.Ops and Adapter.Ops.
		opSet := make(map[string]bool, len(tool.Ops))
		for _, op := range tool.Ops {
			opSet[op.Name] = true
			if _, ok := a.Ops[op.Name]; !ok {
				t.Errorf("tool %q op %q has no handler", tool.Slug, op.Name)
			}
		}
		for opName := range a.Ops {
			if !opSet[opName] {
				t.Errorf("tool %q handler %q not declared in registry.Tool.Ops", tool.Slug, opName)
			}
		}
	}
}

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestQRPNG(t *testing.T, text string) []byte {
	t.Helper()
	code, err := qrcode.Encode(text, qrcode.LevelM)
	if err != nil {
		t.Fatal(err)
	}
	pix, w, h := code.RenderRGBA(6, 4, [4]byte{0, 0, 0, 255}, [4]byte{255, 255, 255, 255})
	img := &image.NRGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestWAV(t *testing.T) []byte {
	t.Helper()
	samples := make([]float32, 4410) // 0.1s at 44.1kHz
	for i := range samples {
		if (i/50)%2 == 0 {
			samples[i] = 0.25
		} else {
			samples[i] = -0.25
		}
	}
	data, err := audioconv.EncodeWAV([][]float32{samples}, 44100, 16)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func makeTestGIF(t *testing.T) []byte {
	t.Helper()
	rgba := make([]byte, 4*4*4)
	for i := 0; i < len(rgba); i += 4 {
		rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = 200, 50, 50, 255
	}
	data, err := videoconv.EncodeGIF(4, 4, []videoconv.GIFFrame{{RGBA: rgba, DelayCs: 10}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func makeTestCertPEM(t *testing.T) string {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test.libreutils.org"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		DNSNames:     []string{"test.libreutils.org"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestAll57ToolsHappyAndErrorPaths(t *testing.T) {
	rootDir := t.TempDir()
	sb, err := mcp.OpenSandbox(rootDir, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sb.Close() }()

	// Seed sandbox test fixtures for file/media tools.
	samplePDF := pdftool.BuildSamplePDF([]pdftool.SamplePage{
		{Text: "Page One", Width: 612, Height: 792},
		{Text: "Page Two", Width: 612, Height: 792},
	})
	pngBytes := makeTestPNG(t, 16, 16)
	qrPNG := makeTestQRPNG(t, "https://libreutils.org")
	wavBytes := makeTestWAV(t)
	gifBytes := makeTestGIF(t)
	certPEM := makeTestCertPEM(t)
	zipBytes, err := archive.Create([]archive.InputFile{
		{Name: "hello.txt", Data: []byte("hello archive")},
	}, archive.FormatZIP)
	if err != nil {
		t.Fatal(err)
	}

	writeFixture := func(name string, data []byte) {
		t.Helper()
		if _, err := sb.WriteFile(name, data, mcp.WriteOptions{Overwrite: true}); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture("a.pdf", samplePDF)
	writeFixture("b.pdf", samplePDF)
	writeFixture("img.png", pngBytes)
	writeFixture("qr.png", qrPNG)
	writeFixture("clip.wav", wavBytes)
	writeFixture("anim.gif", gifBytes)
	writeFixture("bundle.zip", zipBytes)
	writeFixture("note.txt", []byte("hello file"))

	registered, err := BuildTools(sb, Config{Mode: ModeFull})
	if err != nil {
		t.Fatal(err)
	}
	srv := mcp.NewServer(mcp.ServerOptions{Version: "test"}, registered)

	call := func(toolName string, args map[string]any) (bool, map[string]any) {
		t.Helper()
		reqObj := map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      toolName,
				"arguments": args,
			},
		}
		rawReq, _ := json.Marshal(reqObj)
		rawResp := srv.ProcessMessage(t.Context(), rawReq)
		var resp mcp.Response
		if err := json.Unmarshal(rawResp, &resp); err != nil {
			t.Fatalf("%s: bad JSON response: %v", toolName, err)
		}
		if resp.Error != nil {
			t.Fatalf("%s: unexpected RPC error: %+v", toolName, resp.Error)
		}
		resMap, _ := resp.Result.(map[string]any)
		isErr, _ := resMap["isError"].(bool)
		sc, _ := resMap["structuredContent"].(map[string]any)
		return isErr, sc
	}

	errCode := func(sc map[string]any) string {
		e, _ := sc["error"].(map[string]any)
		c, _ := e["code"].(string)
		return c
	}

	type testCase struct {
		happy    map[string]any
		errArgs  map[string]any
		wantCode string // empty means any non-empty error code
	}

	cases := map[string]testCase{
		// Group 1: Core Text & Data (12)
		"json-formatter": {
			happy:   map[string]any{"operation": "format", "text": `{"b":1,"a":2}`, "sort_keys": true},
			errArgs: map[string]any{"operation": "format", "text": `{bad`},
		},
		"diff-checker": {
			happy:   map[string]any{"operation": "unified_patch", "original": "a\nb\n", "modified": "a\nc\n"},
			errArgs: map[string]any{"operation": "bogus"},
		},
		"text-encoder": {
			happy:   map[string]any{"operation": "encode", "mode": "base64", "text": "hello"},
			errArgs: map[string]any{"operation": "decode", "mode": "base64", "text": "!!!not-base64!!!"},
		},
		"regex-tester": {
			happy:   map[string]any{"operation": "test", "pattern": `\d+`, "flags": "g", "text": "a1 b22"},
			errArgs: map[string]any{"operation": "test", "pattern": `[unclosed`, "text": "abc"},
		},
		"url-parser": {
			happy:   map[string]any{"operation": "parse", "url": "https://example.com/a/b?x=1#top"},
			errArgs: map[string]any{"operation": "parse", "url": ""},
		},
		"timestamp-converter": {
			happy:   map[string]any{"operation": "convert", "input": "1700000000", "zone": "America/New_York"},
			errArgs: map[string]any{"operation": "convert", "input": "not-a-date"},
		},
		"uuid-ulid": {
			happy:   map[string]any{"operation": "generate", "kind": "uuidv7", "count": 2},
			errArgs: map[string]any{"operation": "inspect", "input": "not-a-uuid"},
		},
		"word-counter": {
			happy:    map[string]any{"text": "Hello world from LibreUtils."},
			errArgs:  map[string]any{"text": "Hello world", "top_limit": -1},
			wantCode: mcp.CodeInvalidInput,
		},
		"csv-json": {
			happy:   map[string]any{"operation": "to_json", "text": "name,age\nAda,36", "infer": true},
			errArgs: map[string]any{"operation": "from_json", "text": "{bad json"},
		},
		"config-converter": {
			happy:   map[string]any{"operation": "convert", "text": "a: 1\nb: true\n", "from": "yaml", "to": "json"},
			errArgs: map[string]any{"operation": "convert", "text": "a: 1", "to": "unknown_fmt"},
		},
		"sql-formatter": {
			happy:   map[string]any{"text": "select id,name from users where id=1", "dialect": "postgresql"},
			errArgs: map[string]any{"text": ""},
		},
		"code-formatter": {
			happy:   map[string]any{"text": "function f(x){return x+1;}", "language": "js"},
			errArgs: map[string]any{"text": "x", "language": "cobol"},
		},

		// Group 2: Dev & Text Utilities (16)
		"markdown-table": {
			happy:   map[string]any{"text": "a,b\n1,2", "from": "csv", "to": "markdown"},
			errArgs: map[string]any{"text": "", "from": "csv", "to": "markdown"},
		},
		"case-converter": {
			happy:   map[string]any{"text": "XMLHttpRequest"},
			errArgs: map[string]any{"text": "hello", "separator": "invalid"},
		},
		"line-toolkit": {
			happy:   map[string]any{"text": "b\na\nb", "sort": "asc", "dedup": "unique-first"},
			errArgs: map[string]any{"text": "a\nb", "filter_mode": "keep", "filter_regex": true, "filter_pattern": "[bad"},
		},
		"json-to-types": {
			happy:   map[string]any{"text": `{"id":1,"name":"Ada"}`, "target": "go", "root_name": "User"},
			errArgs: map[string]any{"text": "{bad", "target": "go"},
		},
		"cron-parser": {
			happy:   map[string]any{"operation": "parse", "expression": "*/15 * * * *", "count": 3},
			errArgs: map[string]any{"operation": "parse", "expression": "99 * * * *"},
		},
		"env-compare": {
			happy:   map[string]any{"left": "A=1\nB=2\n", "right": "A=1\nC=3\n"},
			errArgs: map[string]any{"operation": "invalid"},
		},
		"og-preview": {
			happy:   map[string]any{"operation": "generate", "title": "LibreUtils", "description": "Offline tools"},
			errArgs: map[string]any{"operation": "parse", "html": ""},
		},
		"html-jsx": {
			happy:   map[string]any{"text": `<div class="x"><br></div>`, "direction": "html-to-jsx"},
			errArgs: map[string]any{"text": ""},
		},
		"mock-data": {
			happy:   map[string]any{"fields": []map[string]any{{"name": "id", "type": "uuid"}, {"name": "email", "type": "email"}}, "count": 2, "seed": "s1"},
			errArgs: map[string]any{"fields": []map[string]any{}},
		},
		"http-headers": {
			happy:   map[string]any{"raw": "HTTP/1.1 200 OK\nContent-Type: text/plain\n"},
			errArgs: map[string]any{"raw": ""},
		},
		"glob-tester": {
			happy:   map[string]any{"patterns": "**/*.go", "paths": "main.go\nREADME.md"},
			errArgs: map[string]any{"patterns": "", "paths": "main.go"},
		},
		"unicode-inspector": {
			happy:   map[string]any{"operation": "normalize", "text": "e\u0301", "form": "NFC"},
			errArgs: map[string]any{"operation": "normalize", "text": "a", "form": "NOPE"},
		},
		"encoding-converter": {
			happy:   map[string]any{"operation": "inspect", "text": "hello\nworld"},
			errArgs: map[string]any{"operation": "convert", "text": "hello", "target_encoding": "unknown-enc"},
		},
		"binary-decoder": {
			happy:   map[string]any{"operation": "encode_msgpack", "json_text": `{"ok":true}`},
			errArgs: map[string]any{"operation": "decode_msgpack", "input_hex": "zz"},
		},
		"lorem-ipsum": {
			happy:   map[string]any{"operation": "generate_text", "unit": "sentences", "count": 2, "seed": "demo"},
			errArgs: map[string]any{"operation": "generate_text", "unit": "invalid_unit", "count": 2},
		},
		"ascii-art": {
			happy:   map[string]any{"operation": "box", "text": "Hello", "title": "Hi"},
			errArgs: map[string]any{"operation": "banner", "text": ""},
		},

		// Group 3: Design & Systems (9)
		"color-studio": {
			happy:   map[string]any{"operation": "contrast", "foreground": "#000000", "background": "#ffffff"},
			errArgs: map[string]any{"operation": "convert", "color": "not-a-color"},
		},
		"svg-optimizer": {
			happy:   map[string]any{"operation": "optimize", "svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><!-- hi --><rect width="10" height="10" fill="#ff0000"/></svg>`},
			errArgs: map[string]any{"operation": "optimize", "svg": ""},
		},
		"css-effects": {
			happy:   map[string]any{"operation": "gradient", "kind": "linear", "angle": 90, "stops": []map[string]any{{"color": "#ff0000", "position": 0}, {"color": "#0000ff", "position": 100}}},
			errArgs: map[string]any{"operation": "shadow", "layers": []map[string]any{}},
		},
		"css-units": {
			happy:   map[string]any{"operation": "convert", "value": 16, "from": "px"},
			errArgs: map[string]any{"operation": "convert", "value": 16, "from": "furlongs"},
		},
		"aspect-ratio": {
			happy:   map[string]any{"operation": "analyze", "width": 1920, "height": 1080},
			errArgs: map[string]any{"operation": "analyze", "width": 0, "height": 1080},
		},
		"subnet-calculator": {
			happy:   map[string]any{"operation": "calculate", "cidr": "192.168.1.0/24"},
			errArgs: map[string]any{"operation": "calculate", "cidr": "999.999.999.999/24"},
		},
		"chmod-calculator": {
			happy:   map[string]any{"mode": "755", "path": "run.sh"},
			errArgs: map[string]any{"mode": "9999"},
		},
		"byte-converter": {
			happy:   map[string]any{"value": "1 GB", "rate": "100 Mbps"},
			errArgs: map[string]any{"value": "not-a-size"},
		},
		"base-converter": {
			happy:   map[string]any{"operation": "convert", "value": "ff", "from_base": 16, "width": 8},
			errArgs: map[string]any{"operation": "convert", "value": "ff", "from_base": 99},
		},

		// Group 4: Crypto, Secrets & Auth (8)
		"jwt-inspector": {
			happy:   map[string]any{"operation": "sign", "algorithm": "HS256", "payload": `{"sub":"u1"}`, "password": "test-key-value"},
			errArgs: map[string]any{"operation": "decode", "token": "not.a.jwt.at.all"},
		},
		"cert-decoder": {
			happy:   map[string]any{"pem": certPEM},
			errArgs: map[string]any{"pem": "not a certificate"},
		},
		"ssh-keygen": {
			happy:   map[string]any{"operation": "generate", "algorithm": "ed25519", "output_path": "id_test"},
			errArgs: map[string]any{"operation": "generate", "algorithm": "ed25519"}, // missing output_path and inline_private=false
		},
		"password-hasher": {
			happy:   map[string]any{"operation": "hash", "password": "test-password", "algorithm": "bcrypt", "bcrypt_cost": 4},
			errArgs: map[string]any{"operation": "parse", "hash": "not-a-hash"},
		},
		"password-generator": {
			happy:   map[string]any{"operation": "passphrase", "words": 5},
			errArgs: map[string]any{"operation": "password", "length": 1}, // below minimum length
		},
		"totp-authenticator": {
			happy:   map[string]any{"operation": "hotp", "secret": "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", "counter": 0},
			errArgs: map[string]any{"operation": "parse_uri", "uri": "https://not-otpauth"},
		},
		"checksum-generator": {
			happy:   map[string]any{"operation": "hash", "input_path": "note.txt", "algorithms": []string{"sha256", "blake3"}},
			errArgs: map[string]any{"operation": "hash", "text": "hi", "algorithms": []string{"nonexistent-hash"}},
		},
		"encryption-decryption": {
			happy:   map[string]any{"operation": "encrypt", "text": "hello secret", "password": "pw", "kdf": "pbkdf2-sha256"},
			errArgs: map[string]any{"operation": "decrypt", "text": "corrupt", "password": "pw"},
		},

		// Group 5: Fully Native File Tools (6)
		"pdf-tools": {
			happy:   map[string]any{"operation": "merge", "input_paths": []string{"a.pdf", "b.pdf"}, "output_path": "merged.pdf"},
			errArgs: map[string]any{"operation": "inspect", "input_base64": base64.StdEncoding.EncodeToString([]byte("not a pdf"))},
		},
		"document-converter": {
			happy:   map[string]any{"text": "# Title\n\nParagraph.", "source_name": "doc.md", "target_format": "html"},
			errArgs: map[string]any{"text": "# Title", "source_name": "doc.md", "target_format": "rtf"},
		},
		"spreadsheet-converter": {
			happy:   map[string]any{"text": "a,b\n1,2", "source_name": "s.csv", "target_format": "md"},
			errArgs: map[string]any{"text": "a,b\n1,2", "source_name": "s.csv", "target_format": "numbers"},
		},
		"archive-manager": {
			happy:   map[string]any{"operation": "list", "input_path": "bundle.zip"},
			errArgs: map[string]any{"operation": "extract_one", "input_path": "bundle.zip", "entry_name": "missing.txt"},
		},
		"qr-code": {
			happy:   map[string]any{"operation": "decode", "input_path": "qr.png"},
			errArgs: map[string]any{"operation": "decode", "input_path": "img.png"}, // blank image has no QR
		},
		"metadata-scrubber": {
			happy:   map[string]any{"operation": "scrub", "input_path": "img.png", "output_path": "clean.png"},
			errArgs: map[string]any{"operation": "scrub", "input_path": "note.txt"},
		},

		// Group 6: Partial File/Media Tools (5) + Inspect-Only (1)
		"audio-converter": {
			happy:    map[string]any{"operation": "convert", "input_path": "clip.wav", "target_format": "flac", "output_path": "clip.flac"},
			errArgs:  map[string]any{"operation": "convert", "input_path": "clip.wav", "target_format": "opus"},
			wantCode: mcp.CodeUnsupportedInNative,
		},
		"image-compressor": {
			happy:    map[string]any{"input_path": "img.png", "format": "jpeg", "quality": 80, "output_path": "img.jpg"},
			errArgs:  map[string]any{"input_path": "img.png", "format": "webp"},
			wantCode: mcp.CodeUnsupportedInNative,
		},
		"image-converter": {
			happy:    map[string]any{"input_path": "img.png", "target_format": "ico", "ico_sizes": []int{16, 32}, "output_path": "img.ico"},
			errArgs:  map[string]any{"input_path": "img.png", "target_format": "avif"},
			wantCode: mcp.CodeUnsupportedInNative,
		},
		"pdf-converter": {
			happy:    map[string]any{"operation": "images_to_pdf", "input_paths": []string{"img.png"}, "output_path": "from_img.pdf"},
			errArgs:  map[string]any{"operation": "pdf_to_images", "input_path": "a.pdf", "format": "png"},
			wantCode: mcp.CodeUnsupportedInNative,
		},
		"favicon-generator": {
			happy:    map[string]any{"operation": "build_ico", "input_path": "img.png", "sizes": []int{16, 32}, "output_path": "favicon.ico"},
			errArgs:  map[string]any{"operation": "monogram", "text": "LU"},
			wantCode: mcp.CodeUnsupportedInNative,
		},
		"video-converter": {
			happy:    map[string]any{"operation": "inspect", "input_path": "anim.gif"},
			errArgs:  map[string]any{"operation": "transcode", "input_path": "anim.gif", "target_format": "mp4"},
			wantCode: mcp.CodeUnsupportedInNative,
		},
	}

	if len(cases) != len(tools.All) {
		t.Fatalf("test cases cover %d tools, want %d", len(cases), len(tools.All))
	}

	for _, tool := range tools.All {
		tc, ok := cases[tool.Slug]
		if !ok {
			t.Errorf("missing test case for %q", tool.Slug)
			continue
		}
		t.Run(tool.Slug, func(t *testing.T) {
			isErr, sc := call(tool.MCPName(), tc.happy)
			if isErr {
				t.Errorf("happy path failed for %s: %+v", tool.Slug, sc)
			}
			isErr, sc = call(tool.MCPName(), tc.errArgs)
			if !isErr {
				t.Errorf("error path unexpectedly succeeded for %s: %+v", tool.Slug, sc)
			}
			gotCode := errCode(sc)
			if gotCode == "" {
				t.Errorf("error path for %s returned no machine-readable error code: %+v", tool.Slug, sc)
			}
			if tc.wantCode != "" && gotCode != tc.wantCode {
				t.Errorf("error path for %s code = %q, want %q (%+v)", tool.Slug, gotCode, tc.wantCode, sc)
			}
		})
	}
}

func TestModesCategoriesAndCompactFlow(t *testing.T) {
	sb, err := mcp.OpenSandbox(t.TempDir(), 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sb.Close() }()

	t.Run("categories filter", func(t *testing.T) {
		reg, err := BuildTools(sb, Config{
			Mode:       ModeFull,
			Categories: []registry.Category{registry.CategoryCompression, registry.CategoryPrivacy},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(reg) != 3 {
			t.Fatalf("got %d tools for compression+privacy, want 3", len(reg))
		}
	})

	t.Run("compact mode with pin", func(t *testing.T) {
		reg, err := BuildTools(sb, Config{
			Mode: ModeCompact,
			Pin:  []string{"json-formatter", "checksum_generator"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(reg) != 5 {
			t.Fatalf("got %d tools in compact+2 pins, want 5", len(reg))
		}
		srv := mcp.NewServer(mcp.ServerOptions{Version: "test"}, reg)

		// 1. list_tools
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_tools","arguments":{"query":"video"}}}`))
		var resp mcp.Response
		_ = json.Unmarshal(raw, &resp)
		resMap, _ := resp.Result.(map[string]any)
		if resMap["isError"] == true {
			t.Fatalf("list_tools failed: %v", resMap)
		}

		// 2. describe_tool
		raw = srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"describe_tool","arguments":{"tool":"video-converter"}}}`))
		_ = json.Unmarshal(raw, &resp)
		resMap, _ = resp.Result.(map[string]any)
		sc, _ := resMap["structuredContent"].(map[string]any)
		if sc["support"] != string(SupportInspectOnly) {
			t.Errorf("video-converter support = %v, want inspect-only", sc["support"])
		}

		// 3. run_tool
		raw = srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run_tool","arguments":{"tool":"json-formatter","operation":"format","input":{"text":"{\"a\":1}","indent":""}}}}`))
		_ = json.Unmarshal(raw, &resp)
		resMap, _ = resp.Result.(map[string]any)
		if resMap["isError"] == true {
			t.Fatalf("run_tool failed: %v", resMap)
		}
	})
}
