package encodingconv

import (
	"bytes"
	"strings"
	"testing"
)

func TestBOMAndDetection(t *testing.T) {
	cases := []struct {
		name    string
		data    []byte
		wantEnc Encoding
		wantBOM BOM
		wantTxt string
	}{
		{
			name:    "ASCII",
			data:    []byte("Hello, world!\n"),
			wantEnc: EncodingASCII,
			wantBOM: BOMNone,
			wantTxt: "Hello, world!\n",
		},
		{
			name:    "UTF-8 no BOM",
			data:    []byte("Caf\xc3\xa8 \xe2\x82\xac\n"),
			wantEnc: EncodingUTF8,
			wantBOM: BOMNone,
			wantTxt: "Caf\u00e8 \u20ac\n",
		},
		{
			name:    "UTF-8 with BOM",
			data:    []byte{0xEF, 0xBB, 0xBF, 'H', 'i', '\r', '\n'},
			wantEnc: EncodingUTF8BOM,
			wantBOM: BOMUTF8,
			wantTxt: "Hi\r\n",
		},
		{
			name:    "UTF-16 LE BOM",
			data:    []byte{0xFF, 0xFE, 'A', 0x00, 0xAC, 0x20},
			wantEnc: EncodingUTF16LE,
			wantBOM: BOMUTF16LE,
			wantTxt: "A\u20AC",
		},
		{
			name:    "UTF-16 BE BOM",
			data:    []byte{0xFE, 0xFF, 0x00, 'A', 0x20, 0xAC},
			wantEnc: EncodingUTF16BE,
			wantBOM: BOMUTF16BE,
			wantTxt: "A\u20AC",
		},
		{
			name:    "UTF-32 LE BOM",
			data:    []byte{0xFF, 0xFE, 0x00, 0x00, 'A', 0x00, 0x00, 0x00, 0x80, 0xF6, 0x01, 0x00},
			wantEnc: EncodingUTF32LE,
			wantBOM: BOMUTF32LE,
			wantTxt: "A\U0001F680",
		},
		{
			name:    "UTF-32 BE BOM",
			data:    []byte{0x00, 0x00, 0xFE, 0xFF, 0x00, 0x00, 0x00, 'A'},
			wantEnc: EncodingUTF32BE,
			wantBOM: BOMUTF32BE,
			wantTxt: "A",
		},
		{
			name:    "Windows-1252 smart quotes and euro",
			data:    []byte{0x93, 'C', 'a', 'f', 0xE9, 0x94, ' ', 0x80, '5'},
			wantEnc: EncodingWin1252,
			wantBOM: BOMNone,
			wantTxt: "\u201CCaf\u00E9\u201D \u20AC5",
		},
		{
			name:    "ISO-8859-15 euro",
			data:    []byte{'P', 'r', 'i', 'c', 'e', ':', ' ', 0xA4, '9', '9'},
			wantEnc: EncodingISO885915,
			wantBOM: BOMNone,
			wantTxt: "Price: \u20AC99",
		},
		{
			name:    "ISO-8859-1 accented",
			data:    []byte{'C', 'a', 'f', 0xE9, ' ', 'c', 'a', 't', 'a', 'l', 0xE0},
			wantEnc: EncodingISO88591,
			wantBOM: BOMNone,
			wantTxt: "Caf\u00E9 catal\u00E0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep, err := Inspect(tc.data, EncodingAuto)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Detection.Encoding != tc.wantEnc {
				t.Errorf("encoding = %q, want %q (reason: %s)", rep.Detection.Encoding, tc.wantEnc, rep.Detection.Reason)
			}
			if rep.Detection.BOM != tc.wantBOM {
				t.Errorf("BOM = %q, want %q", rep.Detection.BOM, tc.wantBOM)
			}
			if rep.DecodedText != tc.wantTxt {
				t.Errorf("decoded = %q, want %q", rep.DecodedText, tc.wantTxt)
			}
		})
	}
}

func TestLineEndingDetection(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"single line", "None"},
		{"a\nb\nc\n", "LF"},
		{"a\r\nb\r\n", "CRLF"},
		{"a\rb\r", "CR"},
		{"a\r\nb\nc", "Mixed"},
	}
	for _, tc := range cases {
		style, _, _, _ := DetectLineEndings(tc.text)
		if style != tc.want {
			t.Errorf("DetectLineEndings(%q) = %q, want %q", tc.text, style, tc.want)
		}
	}
}

func TestConvertAndLossyWarning(t *testing.T) {
	src := []byte("Caf\xc3\xa9 \xe2\x82\xac \xf0\x9f\x9a\x80\r\nline2\r\n")

	// Convert UTF-8 CRLF -> UTF-8 with BOM LF
	res, err := Convert(src, EncodingAuto, EncodingUTF8BOM, LineEndingLF)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(res.Bytes, []byte{0xEF, 0xBB, 0xBF}) || res.LossyCount != 0 || res.LineEnding != "LF" {
		t.Fatalf("unexpected UTF-8 BOM convert: lossy=%d le=%q", res.LossyCount, res.LineEnding)
	}

	// Convert to Windows-1252: Euro (U+20AC) fits at 0x80, Rocket (U+1F680) is lossy -> '?'
	resWin, err := Convert(src, EncodingAuto, EncodingWin1252, LineEndingLF)
	if err != nil {
		t.Fatal(err)
	}
	if resWin.LossyCount != 1 || len(resWin.LossyChars) != 1 || resWin.LossyChars[0] != "U+1F680" {
		t.Fatalf("expected 1 lossy char U+1F680, got count=%d chars=%v", resWin.LossyCount, resWin.LossyChars)
	}
	if !bytes.Contains(resWin.Bytes, []byte{0x80}) {
		t.Fatalf("expected Euro 0x80 in Windows-1252 output: %x", resWin.Bytes)
	}

	// Convert to ISO-8859-1: both Euro and Rocket are lossy -> 2
	resLatin1, err := Convert(src, EncodingAuto, EncodingISO88591, LineEndingCRLF)
	if err != nil {
		t.Fatal(err)
	}
	if resLatin1.LossyCount != 2 || resLatin1.LineEnding != "CRLF" {
		t.Fatalf("expected 2 lossy chars and CRLF, got %d, %q", resLatin1.LossyCount, resLatin1.LineEnding)
	}

	// Convert to UTF-16 LE and inspect back
	resU16, err := Convert(src, EncodingAuto, EncodingUTF16LE, LineEndingPreserve)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Inspect(resU16.Bytes, EncodingAuto)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Detection.Encoding != EncodingUTF16LE || rep.DecodedText != string(src) {
		t.Fatalf("UTF-16 LE roundtrip failed: enc=%q text=%q", rep.Detection.Encoding, rep.DecodedText)
	}
}

func TestParseHexAndBase64(t *testing.T) {
	got, err := ParseHex("EF BB BF 48 69")
	if err != nil || !bytes.Equal(got, []byte{0xEF, 0xBB, 0xBF, 'H', 'i'}) {
		t.Fatalf("ParseHex = %x, %v", got, err)
	}
	got2, err := ParseHex("0x48, 0x69")
	if err != nil || !bytes.Equal(got2, []byte("Hi")) {
		t.Fatalf("ParseHex 0x = %x, %v", got2, err)
	}
	for _, bad := range []string{"", "   ", "ABC", "GG", "48 ZZ"} {
		if _, err := ParseHex(bad); err == nil {
			t.Errorf("ParseHex(%q) unexpectedly succeeded", bad)
		}
	}

	b64, err := ParseBase64("SGVsbG8=")
	if err != nil || string(b64) != "Hello" {
		t.Fatalf("ParseBase64 = %q, %v", b64, err)
	}
	for _, bad := range []string{"", "abc", "!!!!"} {
		if _, err := ParseBase64(bad); err == nil {
			t.Errorf("ParseBase64(%q) unexpectedly succeeded", bad)
		}
	}
}

func TestInvalidUTF8Diagnostics(t *testing.T) {
	// Invalid UTF-8 bytes 0xFF and 0xFE forced as UTF-8 override
	rep, err := Inspect([]byte{'o', 'k', 0xFF, '!', 0xC3, 0x28}, EncodingUTF8)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Detection.ValidUTF8 || rep.ReplacementCount != 2 || len(rep.Diagnostics) != 2 {
		t.Fatalf("unexpected diagnostics: valid=%v repl=%d diags=%+v", rep.Detection.ValidUTF8, rep.ReplacementCount, rep.Diagnostics)
	}
	if !strings.Contains(rep.DecodedText, "\uFFFD") {
		t.Errorf("expected replacement character in decoded text: %q", rep.DecodedText)
	}
}
