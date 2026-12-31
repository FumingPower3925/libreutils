package textencoder

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"go/build"
	"html"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/textencode"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestEveryModeHasALabel(t *testing.T) {
	for _, mode := range textencode.Modes() {
		if modeLabels[mode] == "" {
			t.Errorf("mode %q has no label in the format menu", mode)
		}
	}
	if len(modeLabels) != len(textencode.Modes()) {
		t.Errorf("%d labels for %d modes", len(modeLabels), len(textencode.Modes()))
	}
	listed := slices.Concat(encodingModes, escapeModes)
	if !slices.Equal(listed, textencode.Modes()) {
		t.Errorf("menu groups list %v, engine lists %v", listed, textencode.Modes())
	}
}

func entityTable(t *testing.T) map[string]string {
	t.Helper()
	var table map[string]string
	if err := json.Unmarshal(entities, &table); err != nil {
		t.Fatalf("entities.json: %v", err)
	}
	return table
}

// The script decodes HTML entities from entities.json and the Go engine with
// the standard library. Both must know the same names with the same meaning.
func TestEntityTableMatchesStandardLibrary(t *testing.T) {
	table := entityTable(t)
	for name, want := range table {
		if got := html.UnescapeString("&" + name); got != want {
			t.Errorf("&%s is %q in the standard library but %q in entities.json", name, got, want)
		}
	}

	// The standard library does not export its table, but its source does
	// list it. Compare the names, so that a Go release that learns or drops
	// an entity is noticed here.
	source, err := os.ReadFile(filepath.Join(build.Default.GOROOT, "src", "html", "entity.go"))
	if err != nil {
		t.Skipf("the standard library source is not available: %v", err)
	}
	listed := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?m)^\t\t"([A-Za-z0-9]+;?)":\s`).FindAllSubmatch(source, -1) {
		listed[string(match[1])] = true
	}
	if len(listed) < 2000 {
		t.Fatalf("found only %d entities in the standard library source; has its layout changed?", len(listed))
	}
	for name := range listed {
		if _, ok := table[name]; !ok {
			t.Errorf("the standard library knows &%s, entities.json does not", name)
		}
	}
	for name := range table {
		if !listed[name] {
			t.Errorf("entities.json has &%s, which the standard library does not list", name)
		}
	}
}

// Every entry in entity-ref.json must match Go's standard library HTML entity
// table, have a valid category, and be unique.
func TestEntityReferenceMatchesStandardLibrary(t *testing.T) {
	var rows [][]string
	if err := json.Unmarshal(entityRef, &rows); err != nil {
		t.Fatalf("entity-ref.json: %v", err)
	}
	if len(rows) < 150 || len(rows) > 260 {
		t.Fatalf("entity-ref.json has %d entries; want 150-260 curated entries", len(rows))
	}
	validCats := map[string]bool{}
	for _, c := range entityCategories {
		if c.id != "all" {
			validCats[c.id] = true
		}
	}
	seen := map[string]bool{}
	for i, row := range rows {
		if len(row) != 4 {
			t.Fatalf("row %d has %d fields, want 4", i, len(row))
		}
		name, glyph, cat, desc := row[0], row[1], row[2], row[3]
		if !strings.HasSuffix(name, ";") {
			t.Errorf("entity %q should end with ';'", name)
		}
		if seen[name] {
			t.Errorf("entity %q is listed twice in entity-ref.json", name)
		}
		seen[name] = true
		if !validCats[cat] {
			t.Errorf("entity %q has unknown category %q", name, cat)
		}
		if strings.TrimSpace(desc) == "" {
			t.Errorf("entity %q has an empty description", name)
		}
		if utf8.RuneCountInString(glyph) != 1 {
			t.Errorf("entity %q glyph %q should be one code point", name, glyph)
		}
		if got := html.UnescapeString("&" + name); got != glyph {
			t.Errorf("entity &%s: stdlib gives %q, entity-ref.json gives %q", name, got, glyph)
		}
	}
}

type parityOptions struct {
	Base64URLPadding bool   `json:"base64URLPadding,omitempty"`
	HTMLStyle        string `json:"htmlStyle,omitempty"`
}

type parityCase struct {
	Op      string        `json:"op"`
	Mode    string        `json:"mode"`
	Input   string        `json:"input"`
	Options parityOptions `json:"options"`
}

type parityResult struct {
	Output *string `json:"output"`
	Error  *string `json:"error"`
}

type dataParityResult struct {
	DataBase64 string  `json:"dataBase64"`
	MIMEType   string  `json:"mimeType"`
	Extension  string  `json:"extension"`
	MIMESource string  `json:"mimeSource"`
	IsDataURI  bool    `json:"isDataURI"`
	Error      *string `json:"error"`
}

// fragments are the building blocks of the random inputs for each mode:
// pieces that are almost, or exactly, valid encodings.
var fragments = map[string][]string{
	textencode.ModeHTML: {"&", "#", "x", "X", ";", "amp", "lt", "gt", "not", "notin", "notit", "AElig", "copy", "NotEqualTilde", "nGt", "nLt", "bne",
		"0", "1", "9", "65", "128", "159", "55296", "1114112", "4294967296", "99999999999", "a", "F", "g", " ", "é", "😀", "=", "&&", "&#", "&#x",
		"quot", "apos", "nbsp", "Aacute", "para", "sect", "middot", "frac12"},
	textencode.ModeUnicode: {`\`, "u", "U", "{", "}", "d83d", "de00", "D800", "DFFF", "0041", "00e9", "1f600", "0001F600", "00110000", "110000",
		"10ffff", "FFFFFFFF", "80000000", "0", "f", "g", " ", "é", `\u`, `\U`, `\u{`, `\\`},
	textencode.ModeBase64:       {"A", "Q", "=", "==", "+", "/", "-", "_", " ", "\n", "\t", "\r", "Zg", "Zm9v", "4pyT", "8J+YgA", "/w", "wyg", "é", "*"},
	textencode.ModeBase64URL:    {"A", "Q", "=", "==", "+", "/", "-", "_", " ", "\n", "Zg", "Zm9v", "4pyT", "8J-YgA", "_w", "wyg", "é"},
	textencode.ModeURL:          {"%", "2", "F", "f", "41", "C3", "A9", "E2", "9C", "93", "F0", "9F", "98", "80", "ED", "A0", "FF", "C0", "AF", "a", "/", "?", "#", " ", "+", "é", "%25", "%2F", "%3B", "%20"},
	textencode.ModeURLComponent: {"%", "2", "F", "f", "41", "C3", "A9", "E2", "9C", "93", "F0", "9F", "98", "80", "ED", "A0", "FF", "a", "/", "?", " ", "+", "é", "%25", "%2F", "%3b"},
	textencode.ModeHex:          {"0", "f", "F", "4", "1", "c3", "A9", "e2", "9c", "93", "ff", " ", "\n", "g", "x", "é", "\t"},
	textencode.ModeBinary:       {"0", "1", "01000001", "11000011", "10101001", "11111111", " ", "\n", "2", "é", "0100"},
	textencode.ModeJSON:         {`"`, `\`, `\"`, `\\`, `\/`, `\b`, `\f`, `\n`, `\r`, `\t`, `\u0041`, `\uD83D`, `\uDE00`, `\u00`, `\q`, "\n", "\x00", "a", "é", "😀"},
	textencode.ModeGoC:          {`"`, `\`, `\"`, `\\`, `\'`, `\?`, `\a`, `\b`, `\f`, `\n`, `\r`, `\t`, `\v`, `\x41`, `\xc3`, `\xa9`, `\xff`, `\u2713`, `\uD800`, `\U0001F600`, `\0`, `\033`, `\400`, `\q`, "\n", "a", "é"},
	textencode.ModeRegex:        {`\`, `\\`, `\.`, `\+`, `\*`, `\?`, `\(`, `\)`, `\|`, `\[`, `\]`, `\{`, `\}`, `\^`, `\$`, `\/`, `\-`, `\d`, `\w`, "a", ".", "*", "é", "😀"},
	textencode.ModeShell:        {"'", `"`, `\`, `\'`, `\"`, `\\`, `\$`, "\\`", "\\\n", " ", "\n", ";", "$", "`", "abc", "é", "😀", "''", `""`},
}

// The browser script and the Go engine must agree on every input: the same
// output, or an error from both. This runs the script under Node.js on the
// shared vectors, option variants, Data URI cases and thousands of generated inputs.
func TestScriptMatchesEngine(t *testing.T) {
	var cases []parityCase

	raw, err := os.ReadFile(filepath.FromSlash("../../../pkg/tools/textencode/testdata/vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Encode []struct{ Mode, Input string }
		Decode []struct{ Mode, Input string }
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	for _, v := range vectors.Encode {
		cases = append(cases, parityCase{Op: "encode", Mode: v.Mode, Input: v.Input})
	}
	for _, v := range vectors.Decode {
		cases = append(cases, parityCase{Op: "decode", Mode: v.Mode, Input: v.Input})
	}

	// Explicit option variants (padded Base64URL, HTML hex/decimal).
	for _, sample := range []string{"", "f", "fo", "foo", "Hello, World!", `<b>"A & B" — € 😀</b>`, "\x00\x7f\u0080\u009f\u00a0é✓😀"} {
		cases = append(cases,
			parityCase{Op: "encode", Mode: textencode.ModeBase64URL, Input: sample, Options: parityOptions{Base64URLPadding: true}},
			parityCase{Op: "encode", Mode: textencode.ModeHTML, Input: sample, Options: parityOptions{HTMLStyle: textencode.HTMLStyleHex}},
			parityCase{Op: "encode", Mode: textencode.ModeHTML, Input: sample, Options: parityOptions{HTMLStyle: textencode.HTMLStyleDecimal}},
		)
	}

	random := rand.New(rand.NewPCG(2858, 600_000))
	alphabet := []rune("aZ09 +/=&<>\"'%#?;:@$,~!*()-_.\\\n\t\r\x00\x07\x0b\x7f\u0080\u00e9\u2713\ud7ff\ue000\ufffd\U0001F600\U0010FFFF{}[]|^$`")
	for _, mode := range textencode.Modes() {
		for range 800 {
			var b strings.Builder
			for range 1 + random.IntN(9) {
				b.WriteString(fragments[mode][random.IntN(len(fragments[mode]))])
			}
			if utf8.ValidString(b.String()) {
				cases = append(cases, parityCase{Op: "decode", Mode: mode, Input: b.String()})
			}
		}
		for range 300 {
			var b strings.Builder
			for range random.IntN(12) {
				b.WriteRune(alphabet[random.IntN(len(alphabet))])
			}
			cases = append(cases, parityCase{Op: "encode", Mode: mode, Input: b.String()})
		}
	}

	// Data URI and raw Base64 MIME-detection parity cases.
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 13}
	jpgBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	gifBytes := []byte("GIF89a\x01\x00")
	webpBytes := []byte("RIFF\x10\x00\x00\x00WEBP")
	pdfBytes := []byte("%PDF-1.7\n")
	zipBytes := []byte{'P', 'K', 0x03, 0x04, 0x14, 0x00}
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><circle r="5"/></svg>`)
	dataCases := []string{
		textencode.EncodeDataURI("image/png", pngBytes),
		base64.StdEncoding.EncodeToString(pngBytes),
		base64.RawURLEncoding.EncodeToString(pngBytes),
		base64.StdEncoding.EncodeToString(jpgBytes),
		base64.StdEncoding.EncodeToString(gifBytes),
		base64.StdEncoding.EncodeToString(webpBytes),
		base64.StdEncoding.EncodeToString(pdfBytes),
		base64.StdEncoding.EncodeToString(zipBytes),
		base64.StdEncoding.EncodeToString(svgBytes),
		"data:text/plain;charset=utf-8;base64,SGVsbG8=",
		"data:;base64," + base64.StdEncoding.EncodeToString(pngBytes),
		"data:text/plain,Hello%20World%21",
		"SGVsbG8sIFdvcmxkIQ==",
		"/w==",
		"",
		"data:image/png;base64",
		"data:bad mime;base64,SGVsbG8=",
		"not!base64",
	}

	var got struct {
		Modes       []string           `json:"modes"`
		Results     []parityResult     `json:"results"`
		DataResults []dataParityResult `json:"dataResults"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"cases":     cases,
		"dataCases": dataCases,
	}, &got)

	if !slices.Equal(got.Modes, textencode.Modes()) {
		t.Errorf("the script lists the modes %q, the engine %q", got.Modes, textencode.Modes())
	}
	if len(got.Results) != len(cases) {
		t.Fatalf("%d results for %d cases", len(got.Results), len(cases))
	}
	mismatches := 0
	for i, c := range cases {
		var want string
		var wantErr error
		if c.Op == "encode" {
			want, wantErr = textencode.EncodeWithOptions(c.Mode, c.Input, textencode.Options{
				Base64URLPadding: c.Options.Base64URLPadding,
				HTMLStyle:        c.Options.HTMLStyle,
			})
		} else {
			want, wantErr = textencode.Decode(c.Mode, c.Input)
		}
		result := got.Results[i]
		same := (wantErr != nil && result.Error != nil) || (wantErr == nil && result.Output != nil && *result.Output == want)
		if !same {
			if mismatches++; mismatches <= 20 {
				t.Errorf("%s %s (%+v) %q:\n script: output=%s error=%s\n engine: %q, %v", c.Op, c.Mode, c.Options, c.Input, quote(result.Output), quote(result.Error), want, wantErr)
			}
		}
	}
	if mismatches > 0 {
		t.Errorf("%d of %d cases differ", mismatches, len(cases))
	}

	if len(got.DataResults) != len(dataCases) {
		t.Fatalf("%d dataResults for %d dataCases", len(got.DataResults), len(dataCases))
	}
	for i, input := range dataCases {
		want, wantErr := textencode.DecodeDataInput(input)
		res := got.DataResults[i]
		if wantErr != nil {
			if res.Error == nil {
				t.Errorf("dataCase %d (%q): script succeeded (%+v), engine failed (%v)", i, input, res, wantErr)
			}
			continue
		}
		if res.Error != nil {
			t.Errorf("dataCase %d (%q): script failed (%s), engine succeeded (%+v)", i, input, *res.Error, want)
			continue
		}
		gotBytes, err := base64.StdEncoding.DecodeString(res.DataBase64)
		if err != nil {
			t.Fatalf("dataCase %d: invalid base64 from harness: %v", i, err)
		}
		if !bytes.Equal(gotBytes, want.Data) || res.MIMEType != want.MIMEType || res.Extension != want.Extension || res.MIMESource != want.MIMESource || res.IsDataURI != want.IsDataURI {
			t.Errorf("dataCase %d (%q):\n script: %+v\n engine: %+v", i, input, res, want)
		}
	}
}

func quote(s *string) string {
	if s == nil {
		return "none"
	}
	return strings.ToValidUTF8(`"`+*s+`"`, "?")
}
