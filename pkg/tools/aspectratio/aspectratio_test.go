package aspectratio

import (
	"strings"
	"testing"
)

func TestAnalyze(t *testing.T) {
	for _, tc := range []struct {
		w, h                                        int64
		ratio, decimal, mp, orientation, css, close string
		exact                                       bool
	}{
		{1920, 1080, "16:9", "1.778", "2.074", "Landscape", "aspect-ratio: 16 / 9;", "16:9", true},
		{1080, 1920, "9:16", "0.563", "2.074", "Portrait", "aspect-ratio: 9 / 16;", "9:16", true},
		{1080, 1080, "1:1", "1", "1.166", "Square", "aspect-ratio: 1 / 1;", "1:1", true},
		{1024, 768, "4:3", "1.333", "0.786", "Landscape", "aspect-ratio: 4 / 3;", "4:3", true},
		{2560, 1080, "64:27", "2.37", "", "Landscape", "aspect-ratio: 64 / 27;", "21:9", false},
		{2480, 3508, "620:877", "0.707", "8.7", "Portrait", "aspect-ratio: 620 / 877;", "1:1.414", false},
		{1366, 768, "683:384", "1.779", "1.049", "Landscape", "aspect-ratio: 683 / 384;", "16:9", false},
		{7, 13, "7:13", "0.538", "< 0.001", "Portrait", "aspect-ratio: 7 / 13;", "", false},
	} {
		got, err := Analyze(tc.w, tc.h)
		if err != nil {
			t.Fatal(err)
		}
		if got.Ratio != tc.ratio || got.Orientation != tc.orientation || got.CSS != tc.css || got.Closest.Ratio != tc.close || got.Closest.Exact != tc.exact {
			t.Errorf("%dx%d: got %+v", tc.w, tc.h, got)
		}
		if tc.decimal != "" && got.DecimalText != tc.decimal {
			t.Errorf("%dx%d: decimal %s, want %s", tc.w, tc.h, got.DecimalText, tc.decimal)
		}
		if tc.mp != "" && got.MegapixelsText != tc.mp {
			t.Errorf("%dx%d: megapixels %s, want %s", tc.w, tc.h, got.MegapixelsText, tc.mp)
		}
		if got.GCD*got.RatioW != tc.w || got.GCD*got.RatioH != tc.h {
			t.Errorf("%dx%d: gcd %d does not divide out to %d:%d", tc.w, tc.h, got.GCD, got.RatioW, got.RatioH)
		}
	}
	if got, _ := Analyze(1920, 1080); got.Decimal != 1.778 || got.Megapixels != 2.074 || got.GCD != 120 || got.Closest.Name == "" {
		t.Errorf("1920x1080 is %+v", got)
	}
}

func TestPresetsKeepTheirRatio(t *testing.T) {
	want := map[string]string{"16-9": "16:9", "9-16": "9:16", "4-3": "4:3", "1-1": "1:1", "4-5": "4:5", "21-9": "64:27", "3-2": "3:2", "a4": "620:877"}
	if len(Presets) != len(want) {
		t.Fatalf("%d presets", len(Presets))
	}
	for _, p := range Presets {
		info, err := Analyze(p.Width, p.Height)
		if err != nil || info.Ratio != want[p.Key] || p.Label == "" {
			t.Errorf("preset %s is %+v (%v)", p.Key, info, err)
		}
		if info.Closest.Ratio == "" {
			t.Errorf("preset %s is close to no standard ratio", p.Key)
		}
	}
}

func TestParseDimension(t *testing.T) {
	for text, want := range map[string]int64{"1": 1, " 1920 ": 1920, "+5": 5, "007": 7, "1000000": 1000000} {
		if got, err := ParseDimension("width", text); err != nil || got != want {
			t.Errorf("ParseDimension(%q) = %d, %v", text, got, err)
		}
	}
	for text, want := range map[string]string{
		"":                               "enter the width",
		"  ":                             "enter the width",
		"abc":                            "is not a number",
		"12px":                           "is not a number",
		"0":                              "greater than zero",
		"-0":                             "greater than zero",
		"-5":                             "greater than zero",
		"1920.5":                         "whole number",
		"1e3":                            "whole number",
		".5":                             "whole number",
		"1000001":                        "at most 1000000",
		"123456789012345678901234567890": "at most 1000000",
		"NaN":                            "is not a number",
	} {
		_, err := ParseDimension("width", text)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseDimension(%q) gave %v, want %q", text, err, want)
		}
	}
}

func TestResize(t *testing.T) {
	h, err := HeightFor(1920, 1080, 1280)
	if err != nil || h != (Scaled{720, true}) {
		t.Errorf("HeightFor = %+v, %v", h, err)
	}
	h, _ = HeightFor(1920, 1080, 1000)
	if h != (Scaled{563, false}) {
		t.Errorf("1000 wide is %+v high", h)
	}
	w, err := WidthFor(1920, 1080, 540)
	if err != nil || w != (Scaled{960, true}) {
		t.Errorf("WidthFor = %+v, %v", w, err)
	}
	// Halves round up, and nothing shrinks to nothing.
	if got, _ := HeightFor(2, 1, 3); got != (Scaled{2, false}) {
		t.Errorf("3 wide at 2:1 is %+v", got)
	}
	if got, _ := HeightFor(1000000, 1, 1); got != (Scaled{1, false}) {
		t.Errorf("a sliver is %+v", got)
	}
	for _, bad := range []func() error{
		func() error { _, err := HeightFor(0, 1080, 100); return err },
		func() error { _, err := HeightFor(1920, -1, 100); return err },
		func() error { _, err := HeightFor(1920, 1080, 0); return err },
		func() error { _, err := WidthFor(1920, 1080, MaxDimension+1); return err },
		func() error { _, err := Analyze(0, 0); return err },
		func() error { _, err := Analyze(MaxDimension+1, 5); return err },
	} {
		if bad() == nil {
			t.Error("an impossible size was accepted")
		}
	}
}

func TestGCD(t *testing.T) {
	for _, tc := range [][3]int64{{1920, 1080, 120}, {7, 13, 1}, {12, 12, 12}, {1, 1000000, 1}} {
		if got := GCD(tc[0], tc[1]); got != tc[2] {
			t.Errorf("GCD(%d, %d) = %d", tc[0], tc[1], got)
		}
	}
}
