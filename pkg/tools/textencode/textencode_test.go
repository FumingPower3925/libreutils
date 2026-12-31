package textencode

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

type vector struct {
	Mode   string  `json:"mode"`
	Input  string  `json:"input"`
	Output *string `json:"output"`
	Error  bool    `json:"error"`
}

type vectorFile struct {
	Description string   `json:"description"`
	Encode      []vector `json:"encode"`
	Decode      []vector `json:"decode"`
}

func loadVectors(t testing.TB) vectorFile {
	t.Helper()
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	// The file is plain ASCII so that invisible characters cannot hide in it.
	if i := slices.IndexFunc(raw, func(b byte) bool { return b >= utf8.RuneSelf }); i >= 0 {
		t.Fatalf("vectors.json holds a non-ASCII byte at offset %d; write it as a \\u escape", i)
	}
	var file vectorFile
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		t.Fatalf("parse vectors: %v", err)
	}
	return file
}

// The shared vectors are what keeps this package and the browser
// implementation identical: both are tested against the same file.
func TestSharedVectors(t *testing.T) {
	file := loadVectors(t)
	if len(file.Encode) < 100 || len(file.Decode) < 100 {
		t.Fatalf("vectors.json looks truncated: %d encode and %d decode cases", len(file.Encode), len(file.Decode))
	}

	covered := map[string]int{}
	for _, v := range file.Encode {
		if v.Output == nil || v.Error {
			t.Fatalf("encode case %q/%q needs an output and cannot be an error", v.Mode, v.Input)
		}
		covered[v.Mode]++
		got, err := Encode(v.Mode, v.Input)
		if err != nil || got != *v.Output {
			t.Errorf("Encode(%s, %q) = (%q, %v), want %q", v.Mode, v.Input, got, err, *v.Output)
			continue
		}
		back, err := Decode(v.Mode, got)
		if err != nil || back != v.Input {
			t.Errorf("Decode(%s, Encode(%q)) = (%q, %v), want the input back", v.Mode, v.Input, back, err)
		}
	}

	failures := map[string]int{}
	for _, v := range file.Decode {
		if v.Error == (v.Output != nil) {
			t.Fatalf("decode case %q/%q must have exactly one of output and error", v.Mode, v.Input)
		}
		covered[v.Mode]++
		got, err := Decode(v.Mode, v.Input)
		switch {
		case v.Error:
			failures[v.Mode]++
			if err == nil {
				t.Errorf("Decode(%s, %q) = %q, want an error", v.Mode, v.Input, got)
			} else if !errors.Is(err, ErrInvalidEncoding) && !errors.Is(err, ErrInvalidText) {
				t.Errorf("Decode(%s, %q) failed with an untyped error: %v", v.Mode, v.Input, err)
			}
		case err != nil || got != *v.Output:
			t.Errorf("Decode(%s, %q) = (%q, %v), want %q", v.Mode, v.Input, got, err, *v.Output)
		}
	}

	for _, mode := range Modes() {
		if covered[mode] < 20 {
			t.Errorf("mode %s has only %d vectors", mode, covered[mode])
		}
		// HTML unescaping never fails: unknown entities are left as written.
		if mode != ModeHTML && failures[mode] == 0 {
			t.Errorf("mode %s has no vector for malformed input", mode)
		}
	}
}

func TestModes(t *testing.T) {
	want := []string{"base64", "base64url", "url", "urlComponent", "html", "unicode", "hex", "binary"}
	if !slices.Equal(Modes(), want) {
		t.Fatalf("Modes() = %v, want %v", Modes(), want)
	}
	for _, mode := range []string{"", "bogus", "BASE64", " base64", "urlcomponent", "rot13"} {
		if _, err := Encode(mode, "hi"); !errors.Is(err, ErrUnsupportedMode) {
			t.Errorf("Encode(%q) err = %v, want ErrUnsupportedMode", mode, err)
		}
		if _, err := Decode(mode, "hi"); !errors.Is(err, ErrUnsupportedMode) {
			t.Errorf("Decode(%q) err = %v, want ErrUnsupportedMode", mode, err)
		}
	}
}

// A JavaScript string can hold half of a surrogate pair and a Go string can
// hold bytes that are not UTF-8. Neither is text, and both implementations
// refuse it rather than encode a replacement character the user never typed.
func TestRejectsTextThatIsNotUnicode(t *testing.T) {
	for _, bad := range []string{"\xff", "ok\xc3", "\xed\xa0\x80", "a\xc0\xafb", "\xf4\x90\x80\x80"} {
		for _, mode := range Modes() {
			if _, err := Encode(mode, bad); !errors.Is(err, ErrInvalidText) {
				t.Errorf("Encode(%s, %q) err = %v, want ErrInvalidText", mode, bad, err)
			}
			if _, err := Decode(mode, bad); !errors.Is(err, ErrInvalidText) {
				t.Errorf("Decode(%s, %q) err = %v, want ErrInvalidText", mode, bad, err)
			}
		}
	}

	// Decoded bytes must be text too. Each input spells the lone byte 0xFF.
	for mode, input := range map[string]string{
		ModeBase64: "/w==", ModeBase64URL: "_w", ModeHex: "ff", ModeBinary: "11111111",
	} {
		if _, err := Decode(mode, input); !errors.Is(err, ErrInvalidText) {
			t.Errorf("Decode(%s, %q) err = %v, want ErrInvalidText", mode, input, err)
		}
	}
	// A lone surrogate written as an escape can never become a character.
	for _, input := range []string{`\uD800`, `\uDFFF`, `\uD83D`, `\uDE00 tail`, `\u{D800}`, `\U0000DC00`} {
		if got, err := Decode(ModeUnicode, input); !errors.Is(err, ErrInvalidEncoding) {
			t.Errorf("Decode(unicode, %q) = (%q, %v), want ErrInvalidEncoding", input, got, err)
		}
	}
	for _, input := range []string{"%ED%A0%80", "%ED%BF%BF"} {
		if _, err := Decode(ModeURLComponent, input); !errors.Is(err, ErrInvalidEncoding) {
			t.Errorf("Decode(urlComponent, %q) err = %v, want ErrInvalidEncoding", input, err)
		}
	}
}

func TestRoundTripEveryCodePointClass(t *testing.T) {
	var all strings.Builder
	for r := rune(0); r <= 0x2FF; r++ {
		all.WriteRune(r)
	}
	for _, r := range []rune{0x7FF, 0x800, 0xD7FF, 0xE000, 0xFFFD, 0xFFFF, 0x10000, 0x1F600, 0x10FFFF} {
		all.WriteRune(r)
	}
	sample := all.String()

	for _, mode := range Modes() {
		enc, err := Encode(mode, sample)
		if err != nil {
			t.Fatalf("Encode(%s): %v", mode, err)
		}
		if !utf8.ValidString(enc) {
			t.Errorf("Encode(%s) produced invalid UTF-8", mode)
		}
		dec, err := Decode(mode, enc)
		if err != nil || dec != sample {
			t.Errorf("round trip through %s failed: err=%v", mode, err)
		}
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, seed := range []string{"", "Hello, World!", "✓ 😀", "a%20b&amp;<>\\u0041", "\x00\x7f"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		for _, mode := range Modes() {
			enc, err := Encode(mode, input)
			if !utf8.ValidString(input) {
				if !errors.Is(err, ErrInvalidText) {
					t.Fatalf("Encode(%s, %q) accepted invalid UTF-8: %v", mode, input, err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("Encode(%s, %q): %v", mode, input, err)
			}
			dec, err := Decode(mode, enc)
			if err != nil || dec != input {
				t.Fatalf("Decode(%s, Encode(%q)) = (%q, %v)", mode, input, dec, err)
			}
			// Decoding arbitrary text must fail cleanly or return valid text.
			if out, err := Decode(mode, input); err == nil && !utf8.ValidString(out) {
				t.Fatalf("Decode(%s, %q) returned invalid UTF-8", mode, input)
			}
		}
	})
}
