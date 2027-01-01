package unicodeinfo

import (
	"slices"
	"strings"
	"testing"
)

func TestInspectEmpty(t *testing.T) {
	r := Inspect("")
	if r.CodePointCount != 0 || len(r.Chars) != 0 || len(r.Warnings) != 0 || len(r.Normalizations) != 0 {
		t.Fatalf("unexpected empty report: %+v", r)
	}
}

func TestInspectEmojiZWJAndCatalan(t *testing.T) {
	// Rocket + Catalan "ç" + CJK + family/man technologist ZWJ sequence
	input := "\U0001F680\u00E7\u4E2D\U0001F468\u200D\U0001F4BB"
	r := Inspect(input)
	if r.CodePointCount != 6 {
		t.Fatalf("CodePointCount = %d, want 6", r.CodePointCount)
	}

	rocket := r.Chars[0]
	if rocket.CodePoint != "U+1F680" || rocket.UTF8Hex != "F0 9F 9A 80" || rocket.UTF16Hex != "D83D DE80" {
		t.Errorf("rocket encoding = %+v", rocket)
	}
	if rocket.HTMLEntity != "&#x1F680;" || rocket.GoEscape != `\U0001F680` || rocket.JSEscape != `\u{1F680}` {
		t.Errorf("rocket escapes = %+v", rocket)
	}
	if rocket.Block != "Transport and Map Symbols" || rocket.Category != "Symbol" {
		t.Errorf("rocket metadata = block:%q cat:%q", rocket.Block, rocket.Category)
	}

	cedilla := r.Chars[1]
	if cedilla.CodePoint != "U+00E7" || cedilla.UTF8Hex != "C3 A7" || cedilla.Script != "Latin" || cedilla.Category != "Letter" {
		t.Errorf("cedilla = %+v", cedilla)
	}

	zwj := r.Chars[4]
	if !zwj.IsPill || zwj.Glyph != "[ZWJ]" || !zwj.Invisible {
		t.Errorf("zwj = %+v", zwj)
	}
}

func TestWarningsAndStripInvisible(t *testing.T) {
	// BOM + "p" + Cyrillic 'а' (U+0430) + "y" + ZWSP + RLO + "test"
	input := "\uFEFFp\u0430y\u200B\u202Etest"
	r := Inspect(input)
	if r.BOMCount != 1 || r.BidiCount != 1 || r.InvisibleCount != 3 || r.HomoglyphCount != 1 {
		t.Fatalf("counts = bom:%d bidi:%d inv:%d homo:%d", r.BOMCount, r.BidiCount, r.InvisibleCount, r.HomoglyphCount)
	}
	var codes []string
	for _, w := range r.Warnings {
		codes = append(codes, w.Code)
	}
	for _, want := range []string{WarnBidi, WarnBOM, WarnInvisible, WarnHomoglyph} {
		if !slices.Contains(codes, want) {
			t.Errorf("missing warning %q in %v", want, codes)
		}
	}

	stripped := StripInvisible(input)
	wantStripped := "p\u0430ytest"
	if stripped != wantStripped {
		t.Errorf("StripInvisible = %q, want %q", stripped, wantStripped)
	}
	r2 := Inspect(stripped)
	if r2.InvisibleCount != 0 || r2.BidiCount != 0 || r2.BOMCount != 0 {
		t.Errorf("stripped report still has invisible chars: %+v", r2)
	}
}

func TestPureCyrillicNoFalseHomoglyphWarning(t *testing.T) {
	// Pure Cyrillic word "привет" has no Latin letters, so should not trigger mixed-script homoglyph warning.
	r := Inspect("\u043F\u0440\u0438\u0432\u0435\u0442")
	if r.HomoglyphCount != 0 || len(r.Warnings) != 0 {
		t.Fatalf("unexpected homoglyph warning on pure Cyrillic: count=%d warnings=%+v", r.HomoglyphCount, r.Warnings)
	}
}

func TestNormalizeForms(t *testing.T) {
	cases := []struct {
		name string
		in   string
		nfc  string
		nfd  string
		nfkc string
		nfkd string
	}{
		{
			name: "decomposed cafe",
			in:   "cafe\u0301",
			nfc:  "caf\u00E9",
			nfd:  "cafe\u0301",
			nfkc: "caf\u00E9",
			nfkd: "cafe\u0301",
		},
		{
			name: "ligature and superscript",
			in:   "\uFB01\u00B2",
			nfc:  "\uFB01\u00B2",
			nfd:  "\uFB01\u00B2",
			nfkc: "fi2",
			nfkd: "fi2",
		},
		{
			name: "hangul syllable",
			in:   "\uD55C",
			nfc:  "\uD55C",
			nfd:  "\u1112\u1161\u11AB",
			nfkc: "\uD55C",
			nfkd: "\u1112\u1161\u11AB",
		},
		{
			name: "hangul jamo compose",
			in:   "\u1112\u1161\u11AB",
			nfc:  "\uD55C",
			nfd:  "\u1112\u1161\u11AB",
			nfkc: "\uD55C",
			nfkd: "\u1112\u1161\u11AB",
		},
		{
			name: "combining mark canonical order",
			in:   "a\u0301\u0323",
			nfc:  "\u1EA1\u0301",
			nfd:  "a\u0323\u0301",
			nfkc: "\u1EA1\u0301",
			nfkd: "a\u0323\u0301",
		},
		{
			name: "fullwidth ASCII and NBSP",
			in:   "\uFF21\u00A0\u212B",
			nfc:  "\uFF21\u00A0\u00C5",
			nfd:  "\uFF21\u00A0A\u030A",
			nfkc: "A \u00C5",
			nfkd: "A A\u030A",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Normalize(tc.in, FormNFC); got != tc.nfc {
				t.Errorf("NFC(%q) = %q, want %q", tc.in, got, tc.nfc)
			}
			if got := Normalize(tc.in, FormNFD); got != tc.nfd {
				t.Errorf("NFD(%q) = %q, want %q", tc.in, got, tc.nfd)
			}
			if got := Normalize(tc.in, FormNFKC); got != tc.nfkc {
				t.Errorf("NFKC(%q) = %q, want %q", tc.in, got, tc.nfkc)
			}
			if got := Normalize(tc.in, FormNFKD); got != tc.nfkd {
				t.Errorf("NFKD(%q) = %q, want %q", tc.in, got, tc.nfkd)
			}
		})
	}
}

func TestInspectNormalizationsTable(t *testing.T) {
	r := Inspect("e\u0301 \uFB01")
	if len(r.Normalizations) != 4 {
		t.Fatalf("got %d normalizations, want 4", len(r.Normalizations))
	}
	if r.Normalizations[0].Form != FormNFC || r.Normalizations[0].Text != "\u00E9 \uFB01" || r.Normalizations[0].SameAsInput {
		t.Errorf("NFC entry = %+v", r.Normalizations[0])
	}
	if r.Normalizations[1].Form != FormNFD || !r.Normalizations[1].SameAsInput {
		t.Errorf("NFD entry = %+v", r.Normalizations[1])
	}
	if r.Normalizations[2].Form != FormNFKC || r.Normalizations[2].Text != "\u00E9 fi" {
		t.Errorf("NFKC entry = %+v", r.Normalizations[2])
	}
	if !strings.Contains(r.Normalizations[3].HexPoints, "U+0065 U+0301") {
		t.Errorf("NFKD hex points = %q", r.Normalizations[3].HexPoints)
	}
}
