package aspectratiotool

import (
	"bytes"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	engine "github.com/FumingPower3925/libreutils/pkg/tools/aspectratio"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Everything the script needs from the page is there, and the page asks the
// script for nothing that is not.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, p := range engine.Presets {
		if !strings.Contains(html, `data-preset="`+p.Key+`"`) || !strings.Contains(html, p.Label) {
			t.Errorf("the page has no button for the preset %s", p.Key)
		}
	}
	for _, want := range []string{`id="ar-canvas"`, `data-copy-target="ar-css"`, `data-copy-target="ar-ratio"`, `id="ar-new-width"`, `id="ar-new-height"`, "Nothing is sent"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	// The fields start with the first preset.
	first := engine.Presets[0]
	for id, want := range map[string]int64{"ar-width": first.Width, "ar-height": first.Height} {
		if !regexp.MustCompile(`id="` + id + `"[^>]*value="` + strconv.FormatInt(want, 10) + `"`).MatchString(html) {
			t.Errorf("#%s does not start at %d", id, want)
		}
	}
}

type attempt[T any] struct {
	Value *T     `json:"value"`
	Error string `json:"error"`
}

func attemptOf[T any](value T, err error) attempt[T] {
	if err != nil {
		return attempt[T]{Error: err.Error()}
	}
	return attempt[T]{Value: &value}
}

type parityIn struct {
	Dimensions []string   `json:"dimensions"`
	Analyses   [][2]int64 `json:"analyses"`
	Resizes    [][3]int64 `json:"resizes"`
	GCDs       [][2]int64 `json:"gcds"`
}

type parityOut struct {
	Presets   []engine.Preset          `json:"presets"`
	Max       int64                    `json:"max"`
	Tolerance float64                  `json:"tolerance"`
	Dims      []attempt[int64]         `json:"dimensions"`
	Analyses  []attempt[engine.Info]   `json:"analyses"`
	Heights   []attempt[engine.Scaled] `json:"heights"`
	Widths    []attempt[engine.Scaled] `json:"widths"`
	GCDs      []int64                  `json:"gcds"`
}

// The script and the Go engine agree on every answer and on every error.
func TestScriptMatchesEngine(t *testing.T) {
	in := parityIn{
		Dimensions: []string{"1", " 1920 ", "+5", "007", "1000000", "", "  ", "abc", "12px", "0", "-0", "-5", "1920.5", "1e3", ".5", "5.", "1000001", "123456789012345678901234567890", "NaN", "0x10", "1,000", "--1", "+-1", "000000000000001"},
		GCDs:       [][2]int64{{1920, 1080}, {7, 13}, {12, 12}, {1, 1000000}},
	}
	for _, p := range engine.Presets {
		in.Analyses = append(in.Analyses, [2]int64{p.Width, p.Height})
	}
	in.Analyses = append(in.Analyses, [2]int64{1366, 768}, [2]int64{7, 13}, [2]int64{1, 1}, [2]int64{1, 1000000}, [2]int64{1000000, 1}, [2]int64{1000000, 1000000},
		[2]int64{0, 5}, [2]int64{5, 0}, [2]int64{-1, 5}, [2]int64{1000001, 5}, [2]int64{5, 1000001}, [2]int64{1280, 720}, [2]int64{3840, 2160}, [2]int64{640, 480}, [2]int64{2048, 1536}, [2]int64{1600, 1000})
	in.Resizes = append(in.Resizes, [3]int64{1920, 1080, 1280}, [3]int64{1920, 1080, 1000}, [3]int64{1920, 1080, 540}, [3]int64{2, 1, 3}, [3]int64{1000000, 1, 1},
		[3]int64{0, 1080, 100}, [3]int64{1920, 1080, 0}, [3]int64{1920, 1080, 1000001}, [3]int64{1000000, 1000000, 1000000}, [3]int64{1, 1000000, 999999})
	rng := rand.New(rand.NewPCG(7, 11))
	for range 400 {
		w, h := rng.Int64N(engine.MaxDimension)+1, rng.Int64N(engine.MaxDimension)+1
		in.Analyses = append(in.Analyses, [2]int64{w, h})
		in.Resizes = append(in.Resizes, [3]int64{w, h, rng.Int64N(engine.MaxDimension) + 1})
		in.GCDs = append(in.GCDs, [2]int64{w, h})
	}
	for range 200 {
		// Sizes near a standard ratio, where the closeness decides.
		h := rng.Int64N(4000) + 100
		in.Analyses = append(in.Analyses, [2]int64{h * 16 / 9, h}, [2]int64{h*16/9 + 1, h}, [2]int64{h * 4 / 3, h}, [2]int64{h, h * 3 / 2})
	}

	var got parityOut
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	if !reflect.DeepEqual(got.Presets, engine.Presets) {
		t.Errorf("the script offers the presets %+v, the engine %+v", got.Presets, engine.Presets)
	}
	if got.Max != engine.MaxDimension || got.Tolerance != engine.Tolerance {
		t.Errorf("the script limits are %d and %v", got.Max, got.Tolerance)
	}
	for i, text := range in.Dimensions {
		if want := attemptOf(engine.ParseDimension("width", text)); !reflect.DeepEqual(got.Dims[i], want) {
			t.Errorf("ParseDimension(%q): script %+v, engine %+v", text, got.Dims[i], want)
		}
	}
	for i, a := range in.Analyses {
		if want := attemptOf(engine.Analyze(a[0], a[1])); !reflect.DeepEqual(got.Analyses[i], want) {
			t.Errorf("Analyze(%d, %d): script %+v, engine %+v", a[0], a[1], got.Analyses[i], want)
		}
	}
	for i, r := range in.Resizes {
		if want := attemptOf(engine.HeightFor(r[0], r[1], r[2])); !reflect.DeepEqual(got.Heights[i], want) {
			t.Errorf("HeightFor(%v): script %+v, engine %+v", r, got.Heights[i], want)
		}
		if want := attemptOf(engine.WidthFor(r[0], r[1], r[2])); !reflect.DeepEqual(got.Widths[i], want) {
			t.Errorf("WidthFor(%v): script %+v, engine %+v", r, got.Widths[i], want)
		}
	}
	for i, p := range in.GCDs {
		if want := engine.GCD(p[0], p[1]); got.GCDs[i] != want {
			t.Errorf("GCD(%d, %d): script %d, engine %d", p[0], p[1], got.GCDs[i], want)
		}
	}
}

func TestScriptParses(t *testing.T) {
	jstest.Check(t, "aspect-ratio/tool.js", Tool.Script, true)
}
