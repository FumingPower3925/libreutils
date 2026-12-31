package textencode

import (
	"bytes"
	"encoding/base64"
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
	want := []string{
		"base64", "base64url", "url", "urlComponent", "html", "unicode", "hex", "binary",
		"json", "goc", "regex", "shell",
	}
	if !slices.Equal(Modes(), want) {
		t.Fatalf("Modes() = %v, want %v", Modes(), want)
	}
	for _, mode := range []string{"", "bogus", "BASE64", " base64", "urlcomponent", "rot13", "JSON"} {
		if _, err := Encode(mode, "hi"); !errors.Is(err, ErrUnsupportedMode) {
			t.Errorf("Encode(%q) err = %v, want ErrUnsupportedMode", mode, err)
		}
		if _, err := Decode(mode, "hi"); !errors.Is(err, ErrUnsupportedMode) {
			t.Errorf("Decode(%q) err = %v, want ErrUnsupportedMode", mode, err)
		}
	}
}

func TestEncodeWithOptions(t *testing.T) {
	// Base64URL with and without padding.
	if got, err := EncodeWithOptions(ModeBase64URL, "Hello, World!", Options{Base64URLPadding: false}); err != nil || got != "SGVsbG8sIFdvcmxkIQ" {
		t.Errorf("base64url unpadded = (%q, %v)", got, err)
	}
	if got, err := EncodeWithOptions(ModeBase64URL, "Hello, World!", Options{Base64URLPadding: true}); err != nil || got != "SGVsbG8sIFdvcmxkIQ==" {
		t.Errorf("base64url padded = (%q, %v)", got, err)
	}
	if got, err := EncodeWithOptions(ModeBase64URL, ">>>???", Options{Base64URLPadding: true}); err != nil || got != "Pj4-Pz8_" {
		t.Errorf("base64url padded exact multiple = (%q, %v)", got, err)
	}
	if back, err := Decode(ModeBase64URL, "SGVsbG8sIFdvcmxkIQ=="); err != nil || back != "Hello, World!" {
		t.Errorf("decode padded base64url = (%q, %v)", back, err)
	}

	// HTML named, hex and decimal styles.
	const sample = `<b>"A & B" — € 😀</b>`
	named, err := EncodeWithOptions(ModeHTML, sample, Options{HTMLStyle: HTMLStyleNamed})
	if err != nil || named != `&lt;b&gt;&#34;A &amp; B&#34; — € 😀&lt;/b&gt;` {
		t.Errorf("html named = (%q, %v)", named, err)
	}
	hexOut, err := EncodeWithOptions(ModeHTML, sample, Options{HTMLStyle: HTMLStyleHex})
	if err != nil || hexOut != `&#x3C;b&#x3E;&#x22;A &#x26; B&#x22; &#x2014; &#x20AC; &#x1F600;&#x3C;/b&#x3E;` {
		t.Errorf("html hex = (%q, %v)", hexOut, err)
	}
	decOut, err := EncodeWithOptions(ModeHTML, sample, Options{HTMLStyle: HTMLStyleDecimal})
	if err != nil || decOut != `&#60;b&#62;&#34;A &#38; B&#34; &#8212; &#8364; &#128512;&#60;/b&#62;` {
		t.Errorf("html decimal = (%q, %v)", decOut, err)
	}
	for _, encoded := range []string{named, hexOut, decOut} {
		if back, err := Decode(ModeHTML, encoded); err != nil || back != sample {
			t.Errorf("Decode(html, %q) = (%q, %v), want %q", encoded, back, err, sample)
		}
	}
	if _, err := EncodeWithOptions(ModeHTML, "hi", Options{HTMLStyle: "bogus"}); !errors.Is(err, ErrUnsupportedMode) {
		t.Errorf("invalid HTML style err = %v, want ErrUnsupportedMode", err)
	}
}

func TestDetectMIMEAndDataURI(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 13}
	jpgBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}
	gifBytes := []byte("GIF89a\x01\x00\x01\x00")
	webpBytes := []byte("RIFF\x10\x00\x00\x00WEBP")
	pdfBytes := []byte("%PDF-1.7\n%...")
	zipBytes := []byte{'P', 'K', 0x03, 0x04, 0x14, 0x00}
	svgBytes := []byte("\uFEFF<!-- comment -->\n<?xml version=\"1.0\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")
	// SVG > 1024 bytes with a multi-byte character straddling offset 1024.
	longSVG := append([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><!--`), bytes.Repeat([]byte("a"), 980)...)
	longSVG = append(longSVG, []byte("ééé--></svg>")...)
	txtBytes := []byte("Hello, LibreUtils ✓")
	binBytes := []byte{0x00, 0xFF, 0xFE, 0x01}

	cases := []struct {
		name     string
		data     []byte
		wantMIME string
		wantExt  string
	}{
		{"png", pngBytes, "image/png", ".png"},
		{"jpeg", jpgBytes, "image/jpeg", ".jpg"},
		{"gif", gifBytes, "image/gif", ".gif"},
		{"webp", webpBytes, "image/webp", ".webp"},
		{"pdf", pdfBytes, "application/pdf", ".pdf"},
		{"zip", zipBytes, "application/zip", ".zip"},
		{"svg", svgBytes, "image/svg+xml", ".svg"},
		{"long-svg", longSVG, "image/svg+xml", ".svg"},
		{"text", txtBytes, "text/plain", ".txt"},
		{"bin", binBytes, "application/octet-stream", ".bin"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mime, ext := DetectMIME(tc.data)
			if mime != tc.wantMIME || ext != tc.wantExt {
				t.Errorf("DetectMIME = (%q, %q), want (%q, %q)", mime, ext, tc.wantMIME, tc.wantExt)
			}
			// Round-trip through Data URI.
			uri := EncodeDataURI(mime, tc.data)
			decoded, err := DecodeDataInput(uri)
			if err != nil {
				t.Fatalf("DecodeDataInput(uri): %v", err)
			}
			if !bytes.Equal(decoded.Data, tc.data) || decoded.MIMEType != tc.wantMIME || decoded.Extension != tc.wantExt || decoded.MIMESource != "data-uri" || !decoded.IsDataURI {
				t.Errorf("decoded URI = %+v", decoded)
			}
			// Round-trip through raw Base64 (magic detection).
			rawB64 := base64.StdEncoding.EncodeToString(tc.data)
			decodedRaw, err := DecodeDataInput(rawB64)
			if err != nil {
				t.Fatalf("DecodeDataInput(raw): %v", err)
			}
			if !bytes.Equal(decodedRaw.Data, tc.data) || decodedRaw.MIMEType != tc.wantMIME || decodedRaw.Extension != tc.wantExt || decodedRaw.MIMESource != "magic" || decodedRaw.IsDataURI {
				t.Errorf("decoded raw = %+v", decodedRaw)
			}
			// Round-trip through raw Base64URL (magic detection).
			rawB64URL := base64.RawURLEncoding.EncodeToString(tc.data)
			decodedURL, err := DecodeDataInput(rawB64URL)
			if err != nil {
				t.Fatalf("DecodeDataInput(rawURL): %v", err)
			}
			if !bytes.Equal(decodedURL.Data, tc.data) || decodedURL.MIMEType != tc.wantMIME {
				t.Errorf("decoded rawURL = %+v", decodedURL)
			}
		})
	}

	// Data URI with charset parameter and Data URI with omitted MIME type.
	d1, err := DecodeDataInput("data:text/plain;charset=utf-8;base64,SGVsbG8=")
	if err != nil || string(d1.Data) != "Hello" || d1.MIMEType != "text/plain" || d1.Extension != ".txt" {
		t.Errorf("charset Data URI = (%+v, %v)", d1, err)
	}
	d2, err := DecodeDataInput("data:;base64," + base64.StdEncoding.EncodeToString(pngBytes))
	if err != nil || !bytes.Equal(d2.Data, pngBytes) || d2.MIMEType != "image/png" || d2.MIMESource != "magic" {
		t.Errorf("empty-MIME Data URI = (%+v, %v)", d2, err)
	}
	d3, err := DecodeDataInput("data:text/plain,Hello%20World%21")
	if err != nil || string(d3.Data) != "Hello World!" || d3.MIMEType != "text/plain" {
		t.Errorf("percent Data URI = (%+v, %v)", d3, err)
	}

	// Error cases.
	for _, bad := range []string{"", "   ", "data:image/png;base64", "data:bad mime;base64,SGVsbG8=", "data:text/plain,%ZZ", "not!valid!base64"} {
		if _, err := DecodeDataInput(bad); !errors.Is(err, ErrInvalidEncoding) {
			t.Errorf("DecodeDataInput(%q) err = %v, want ErrInvalidEncoding", bad, err)
		}
	}
	if _, err := DecodeDataInput("\xff"); !errors.Is(err, ErrInvalidText) {
		t.Errorf("DecodeDataInput(invalid UTF-8) err = %v, want ErrInvalidText", err)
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
		ModeBase64: "/w==", ModeBase64URL: "_w", ModeHex: "ff", ModeBinary: "11111111", ModeGoC: `\xff`,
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
	// Also test option variants.
	for _, tc := range []struct {
		mode string
		opts Options
	}{
		{ModeBase64URL, Options{Base64URLPadding: true}},
		{ModeHTML, Options{HTMLStyle: HTMLStyleHex}},
		{ModeHTML, Options{HTMLStyle: HTMLStyleDecimal}},
	} {
		enc, err := EncodeWithOptions(tc.mode, sample, tc.opts)
		if err != nil {
			t.Fatalf("EncodeWithOptions(%s, %+v): %v", tc.mode, tc.opts, err)
		}
		dec, err := Decode(tc.mode, enc)
		if err != nil || dec != sample {
			t.Errorf("round trip through %s (%+v) failed: err=%v", tc.mode, tc.opts, err)
		}
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, seed := range []string{"", "Hello, World!", "✓ 😀", "a%20b&amp;<>\\u0041", "\x00\x7f", `it's a "test" $HOME (a+b)*\n`} {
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
