package colorstudio

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/colortool"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	type contrastPair struct {
		FG colortool.RGBA `json:"fg"`
		BG colortool.RGBA `json:"bg"`
	}
	type paletteCase struct {
		Pixels []colortool.RGBA `json:"pixels"`
		Count  int              `json:"count"`
	}

	req := struct {
		Parses    []string         `json:"parses"`
		Contrasts []contrastPair   `json:"contrasts"`
		Ramps     []colortool.RGBA `json:"ramps"`
		Harmonies []colortool.RGBA `json:"harmonies"`
		Palettes  []paletteCase    `json:"palettes"`
	}{
		Parses: []string{
			"#c84326", "#f0a", "#f0a8", "#11223380", "#000000", "#ffffff",
			"rgb(200, 67, 38)", "rgba(200, 67, 38, 0.5)", "rgb(200 67 38 / 50%)",
			"hsl(11, 68%, 47%)", "hsla(210, 70%, 40%, 0.75)", "hsv(240, 100%, 100%)",
			"cmyk(0%, 67%, 81%, 22%)", "oklch(0.6280 0.2577 29.23)", "oklch(0.5 0.1 180 / 0.8)",
			"", "#12", "#zzzzzz", "rgb(300, 0, 0)", "oklch(2 0.1 10)", "invalid()",
		},
		Contrasts: []contrastPair{
			{FG: colortool.RGBA{R: 0, G: 0, B: 0, A: 255}, BG: colortool.RGBA{R: 255, G: 255, B: 255, A: 255}},
			{FG: colortool.RGBA{R: 20, G: 21, B: 23, A: 255}, BG: colortool.RGBA{R: 246, G: 245, B: 240, A: 255}},
			{FG: colortool.RGBA{R: 170, G: 170, B: 170, A: 255}, BG: colortool.RGBA{R: 255, G: 255, B: 255, A: 255}},
			{FG: colortool.RGBA{R: 200, G: 67, B: 38, A: 128}, BG: colortool.RGBA{R: 255, G: 255, B: 255, A: 255}},
			{FG: colortool.RGBA{R: 90, G: 90, B: 110, A: 255}, BG: colortool.RGBA{R: 20, G: 20, B: 25, A: 255}},
		},
		Ramps: []colortool.RGBA{
			{R: 200, G: 67, B: 38, A: 255},
			{R: 29, G: 95, B: 167, A: 255},
		},
		Harmonies: []colortool.RGBA{
			{R: 200, G: 67, B: 38, A: 255},
			{R: 29, G: 94, B: 51, A: 255},
		},
		Palettes: []paletteCase{
			{
				Pixels: []colortool.RGBA{
					{R: 220, G: 40, B: 30, A: 255}, {R: 220, G: 40, B: 30, A: 255}, {R: 220, G: 40, B: 30, A: 255},
					{R: 30, G: 120, B: 220, A: 255}, {R: 30, G: 120, B: 220, A: 255},
					{R: 40, G: 180, B: 90, A: 255},
					{R: 0, G: 0, B: 0, A: 0},
				},
				Count: 3,
			},
		},
	}

	var got struct {
		Parses []struct {
			Value *colortool.Formats `json:"value"`
			Error string             `json:"error"`
		} `json:"parses"`
		Contrasts []colortool.ContrastResult `json:"contrasts"`
		Ramps     [][]string                 `json:"ramps"`
		Harmonies [][]colortool.Harmony      `json:"harmonies"`
		Palettes  []struct {
			Entries []colortool.PaletteEntry `json:"entries"`
			CSS     string                   `json:"css"`
		} `json:"palettes"`
	}

	jstest.Run(t, "testdata/parity.mjs", req, &got)

	for i, s := range req.Parses {
		want, err := colortool.Parse(s)
		res := got.Parses[i]
		if err != nil {
			if res.Error != err.Error() {
				t.Errorf("Parse(%q) error = %q, want %q", s, res.Error, err.Error())
			}
			continue
		}
		if res.Value == nil {
			t.Errorf("Parse(%q) JS failed with %q", s, res.Error)
			continue
		}
		wantFmt := colortool.FormatAll(want)
		if !jsonEqual(*res.Value, wantFmt) {
			t.Errorf("FormatAll(%q):\n  JS: %+v\n  Go: %+v", s, *res.Value, wantFmt)
		}
	}

	for i, tc := range req.Contrasts {
		want := colortool.Contrast(tc.FG, tc.BG)
		if !jsonEqual(got.Contrasts[i], want) {
			t.Errorf("Contrast(%d):\n  JS: %+v\n  Go: %+v", i, got.Contrasts[i], want)
		}
	}

	for i, c := range req.Ramps {
		want := colortool.TintShadeRamp(c)
		if !jsonEqual(got.Ramps[i], want) {
			t.Errorf("TintShadeRamp(%d):\n  JS: %v\n  Go: %v", i, got.Ramps[i], want)
		}
	}

	for i, c := range req.Harmonies {
		want := colortool.Harmonies(c)
		if !jsonEqual(got.Harmonies[i], want) {
			t.Errorf("Harmonies(%d):\n  JS: %+v\n  Go: %+v", i, got.Harmonies[i], want)
		}
	}

	for i, pc := range req.Palettes {
		want := colortool.QuantizeMedianCut(pc.Pixels, pc.Count)
		wantCSS := colortool.PaletteCSSVariables(want)
		if !jsonEqual(got.Palettes[i].Entries, want) || got.Palettes[i].CSS != wantCSS {
			t.Errorf("Palette(%d):\n  JS: %+v\n  Go: %+v", i, got.Palettes[i], want)
		}
	}
}

func jsonEqual(a, b any) bool {
	l, _ := json.Marshal(a)
	r, _ := json.Marshal(b)
	return bytes.Equal(l, r)
}
