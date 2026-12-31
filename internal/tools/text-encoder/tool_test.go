package textencoder

import (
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

type parityCase struct {
	Op    string `json:"op"`
	Mode  string `json:"mode"`
	Input string `json:"input"`
}

type parityResult struct {
	Output *string `json:"output"`
	Error  *string `json:"error"`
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
}

// The browser script and the Go engine must agree on every input: the same
// output, or an error from both. This runs the script under Node.js on the
// shared vectors and on thousands of generated inputs.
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
		cases = append(cases, parityCase{"encode", v.Mode, v.Input})
	}
	for _, v := range vectors.Decode {
		cases = append(cases, parityCase{"decode", v.Mode, v.Input})
	}

	random := rand.New(rand.NewPCG(2858, 600_000))
	alphabet := []rune("aZ09 +/=&<>\"'%#?;:@$,~!*()-_.\\\n\t\x00\x7f\u0080\u00e9\u2713\ud7ff\ue000\ufffd\U0001F600\U0010FFFF{}")
	for _, mode := range textencode.Modes() {
		for range 1500 {
			var b strings.Builder
			for range 1 + random.IntN(9) {
				b.WriteString(fragments[mode][random.IntN(len(fragments[mode]))])
			}
			if utf8.ValidString(b.String()) {
				cases = append(cases, parityCase{"decode", mode, b.String()})
			}
		}
		for range 400 {
			var b strings.Builder
			for range random.IntN(12) {
				b.WriteRune(alphabet[random.IntN(len(alphabet))])
			}
			cases = append(cases, parityCase{"encode", mode, b.String()})
		}
	}

	var got struct {
		Modes   []string
		Results []parityResult
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &got)

	if !slices.Equal(got.Modes, textencode.Modes()) {
		t.Errorf("the script lists the modes %q, the engine %q", got.Modes, textencode.Modes())
	}
	if len(got.Results) != len(cases) {
		t.Fatalf("%d results for %d cases", len(got.Results), len(cases))
	}
	mismatches := 0
	for i, c := range cases {
		operation := textencode.Decode
		if c.Op == "encode" {
			operation = textencode.Encode
		}
		want, wantErr := operation(c.Mode, c.Input)
		result := got.Results[i]
		same := (wantErr != nil && result.Error != nil) || (wantErr == nil && result.Output != nil && *result.Output == want)
		if !same {
			if mismatches++; mismatches <= 20 {
				t.Errorf("%s %s %q:\n script: output=%s error=%s\n engine: %q, %v", c.Op, c.Mode, c.Input, quote(result.Output), quote(result.Error), want, wantErr)
			}
		}
	}
	if mismatches > 0 {
		t.Errorf("%d of %d cases differ", mismatches, len(cases))
	}
}

func quote(s *string) string {
	if s == nil {
		return "none"
	}
	return strings.ToValidUTF8(`"`+*s+`"`, "?")
}
