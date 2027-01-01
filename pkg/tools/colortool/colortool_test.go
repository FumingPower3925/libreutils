package colortool

import (
	"math"
	"strings"
	"testing"
)

func TestParseAndFormatRoundTrips(t *testing.T) {
	cases := []struct {
		input string
		want  RGBA
	}{
		{"#c84326", RGBA{200, 67, 38, 255}},
		{"#C84326", RGBA{200, 67, 38, 255}},
		{"#f0a", RGBA{255, 0, 170, 255}},
		{"#f0a8", RGBA{255, 0, 170, 136}},
		{"#11223380", RGBA{17, 34, 51, 128}},
		{"rgb(200, 67, 38)", RGBA{200, 67, 38, 255}},
		{"rgba(200, 67, 38, 0.5)", RGBA{200, 67, 38, 128}},
		{"rgb(200 67 38 / 50%)", RGBA{200, 67, 38, 128}},
		{"hsl(0, 100%, 50%)", RGBA{255, 0, 0, 255}},
		{"hsl(120deg 100% 50% / 1)", RGBA{0, 255, 0, 255}},
		{"hsv(240, 100%, 100%)", RGBA{0, 0, 255, 255}},
		{"cmyk(0%, 100%, 100%, 0%)", RGBA{255, 0, 0, 255}},
		{"cmyk(0%, 0%, 0%, 100%)", RGBA{0, 0, 0, 255}},
		{"oklch(1 0 0)", RGBA{255, 255, 255, 255}},
		{"oklch(0 0 0)", RGBA{0, 0, 0, 255}},
	}
	for _, tc := range cases {
		got, err := Parse(tc.input)
		if err != nil {
			t.Errorf("Parse(%q): unexpected error: %v", tc.input, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Parse(%q) = %+v, want %+v", tc.input, got, tc.want)
		}
	}
}

func TestOKLCHExactConversion(t *testing.T) {
	// Known OKLCH reference values for sRGB primaries and midtones.
	samples := []RGBA{
		{255, 0, 0, 255},
		{0, 255, 0, 255},
		{0, 0, 255, 255},
		{255, 255, 255, 255},
		{0, 0, 0, 255},
		{200, 67, 38, 255},
		{34, 139, 230, 255},
		{128, 128, 128, 255},
	}
	for _, c := range samples {
		ok := ToOKLCH(c)
		back := FromOKLCH(ok)
		if absDiff(c.R, back.R) > 1 || absDiff(c.G, back.G) > 1 || absDiff(c.B, back.B) > 1 {
			t.Errorf("OKLCH round-trip for %+v -> %+v -> %+v drifted", c, ok, back)
		}
	}
	// Pure red in OKLCH is approx L=0.62796, C=0.25768, H=29.23
	redOK := ToOKLCH(RGBA{255, 0, 0, 255})
	if math.Abs(redOK.L-0.628) > 0.002 || math.Abs(redOK.C-0.2577) > 0.002 || math.Abs(redOK.H-29.23) > 0.2 {
		t.Errorf("red OKLCH = %+v, want approx {0.628 0.2577 29.23}", redOK)
	}
}

func TestParseErrors(t *testing.T) {
	bad := []string{
		"", "   ", "#12", "#12345", "#gggggg", "rgb(256, 0, 0)", "rgb(1, 2)",
		"rgb(1, 2, 3 / 0.5)", "hsl(0, 101%, 50%)", "hsv(0, 50%, -1%)",
		"cmyk(0%, 0%, 0%)", "oklch(1.5 0.1 20)", "oklch(0.5 0.9 20)", "lab(50 20 10)", "notacolor",
	}
	for _, s := range bad {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", s)
		}
	}
}

func TestContrastAndSuggestion(t *testing.T) {
	black := RGBA{0, 0, 0, 255}
	white := RGBA{255, 255, 255, 255}
	res := Contrast(black, white)
	if res.Formatted != "21.00:1" || !res.AANormal || !res.AALarge || !res.AAANormal || !res.AAALarge {
		t.Errorf("black on white contrast = %+v", res)
	}
	if res.Suggestion != "" {
		t.Errorf("already passing pair returned suggestion %q", res.Suggestion)
	}

	// Failing pair: light gray on white
	failPair := Contrast(RGBA{170, 170, 170, 255}, white)
	if failPair.AANormal {
		t.Fatalf("expected #aaaaaa on #ffffff to fail AA normal, got %+v", failPair)
	}
	if failPair.Suggestion == "" {
		t.Fatal("expected accessible suggestion for failing pair")
	}
	suggested, err := Parse(failPair.Suggestion)
	if err != nil {
		t.Fatalf("invalid suggestion %q: %v", failPair.Suggestion, err)
	}
	if r := ContrastRatio(suggested, white); r < 4.5 {
		t.Errorf("suggestion %s achieves only %.2f:1, want >= 4.5:1", failPair.Suggestion, r)
	}
}

func TestRampAndHarmonies(t *testing.T) {
	base := RGBA{200, 67, 38, 255}
	ramp := TintShadeRamp(base)
	if len(ramp) != 9 || ramp[4] != "#c84326" {
		t.Errorf("unexpected ramp: %v", ramp)
	}
	harms := Harmonies(base)
	if len(harms) != 4 {
		t.Fatalf("expected 4 harmonies, got %d", len(harms))
	}
	if harms[0].Name != "Complementary" || len(harms[0].Colors) != 2 {
		t.Errorf("unexpected complementary harmony: %+v", harms[0])
	}
}

func TestQuantizeMedianCut(t *testing.T) {
	var pixels []RGBA
	for range 120 {
		pixels = append(pixels, RGBA{220, 40, 30, 255})
	}
	for range 80 {
		pixels = append(pixels, RGBA{30, 120, 220, 255})
	}
	for range 40 {
		pixels = append(pixels, RGBA{40, 180, 90, 255})
	}
	// Transparent pixels should be ignored.
	for range 50 {
		pixels = append(pixels, RGBA{0, 0, 0, 0})
	}
	entries := QuantizeMedianCut(pixels, 3)
	if len(entries) != 3 {
		t.Fatalf("expected 3 palette entries, got %d", len(entries))
	}
	if entries[0].Hex != "#dc281e" || entries[1].Hex != "#1e78dc" || entries[2].Hex != "#28b45a" {
		t.Errorf("unexpected palette order/colors: %+v", entries)
	}
	css := PaletteCSSVariables(entries)
	if !strings.Contains(css, "--palette-1: #dc281e;") {
		t.Errorf("unexpected CSS variables:\n%s", css)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
