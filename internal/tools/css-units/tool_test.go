package cssunits

import (
	"bytes"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/cssunit"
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
	for _, unit := range cssunit.Units {
		id := unitID(unit)
		for _, want := range []string{`id="cu-out-` + id + `"`, `data-copy-target="cu-out-` + id + `"`, `data-unit="` + unit + `"`, `<option value="` + unit + `"`} {
			if !strings.Contains(html, want) {
				t.Errorf("the page lacks %s for %s", want, unit)
			}
		}
	}
	for _, want := range []string{"Convert", "Fluid clamp()", `id="cu-clamp-value"`, `data-copy-target="cu-clamp-value"`, `data-copy-target="cu-clamp-rule"`, "Nothing is sent"} {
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
}

// The fields of the page start with the context the engine calls the default.
func TestPageStartsWithDefaultContext(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	c := cssunit.DefaultContext()
	for id, want := range map[string]string{"cu-root": cssunit.FormatNumber(c.RootFont), "cu-parent": cssunit.FormatNumber(c.ParentFont), "cu-vw": cssunit.FormatNumber(c.ViewportW), "cu-vh": cssunit.FormatNumber(c.ViewportH), "cu-dpi": cssunit.FormatNumber(c.DPI)} {
		if !regexp.MustCompile(`id="` + id + `"[^>]*value="` + want + `"`).MatchString(html) {
			t.Errorf("#%s does not start at %s", id, want)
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

type convertCase struct {
	Value   float64         `json:"value"`
	Unit    string          `json:"unit"`
	Context cssunit.Context `json:"context"`
}

type clampAtCase struct {
	Fluid    cssunit.Fluid `json:"fluid"`
	Viewport float64       `json:"viewport"`
}

type parityIn struct {
	Numbers  []string        `json:"numbers"`
	Formats  []float64       `json:"formats"`
	Converts []convertCase   `json:"converts"`
	Clamps   []cssunit.Fluid `json:"clamps"`
	ClampsAt []clampAtCase   `json:"clampsAt"`
}

type parityOut struct {
	Units    []string                  `json:"units"`
	Defaults cssunit.Context           `json:"defaults"`
	Numbers  []attempt[float64]        `json:"numbers"`
	Formats  []string                  `json:"formats"`
	Converts []attempt[cssunit.Result] `json:"converts"`
	Clamps   []attempt[cssunit.Clamp]  `json:"clamps"`
	ClampsAt []attempt[float64]        `json:"clampsAt"`
}

// The script and the Go engine agree on every answer and on every error.
func TestScriptMatchesEngine(t *testing.T) {
	var in parityIn
	in.Numbers = []string{"0", "16", " 12.5 ", "-3", ".5", "5.", "+2", "1e3", "1E-2", "", "   ", "abc", "12px", "inf", "NaN", "0x10", "1_000", "1e999", "--1", "1,5", "Infinity"}
	in.Formats = []float64{0, -0.00001, 1.5, 1.00004, 0.12345, -2.5, 1234567.891, 0.00005, 2.00005, 100, 1.0 / 3, 2.0 / 3}

	contexts := []cssunit.Context{
		cssunit.DefaultContext(),
		{RootFont: 20, ParentFont: 10, ViewportW: 1000, ViewportH: 500, DPI: 96},
		{RootFont: 10, ParentFont: 18, ViewportW: 375, ViewportH: 812, DPI: 326},
		{RootFont: 0, ParentFont: 16, ViewportW: 1440, ViewportH: 900, DPI: 96},
		{RootFont: 16, ParentFont: -1, ViewportW: 1440, ViewportH: 900, DPI: 96},
		{RootFont: 16, ParentFont: 16, ViewportW: 0, ViewportH: 900, DPI: 96},
		{RootFont: 16, ParentFont: 16, ViewportW: 1440, ViewportH: -5, DPI: 96},
		{RootFont: 16, ParentFont: 16, ViewportW: 1440, ViewportH: 900, DPI: 0},
	}
	for _, c := range contexts {
		for _, unit := range append(append([]string{}, cssunit.Units...), "furlong") {
			for _, value := range []float64{1, 16, -2.5, 0, 0.3333, 1234.5678} {
				in.Converts = append(in.Converts, convertCase{value, unit, c})
			}
		}
	}
	fluids := []cssunit.Fluid{
		{MinSize: 16, MaxSize: 24, MinViewport: 320, MaxViewport: 1280, RootFont: 16},
		{MinSize: 20, MaxSize: 20, MinViewport: 320, MaxViewport: 1280, RootFont: 16},
		{MinSize: 10, MaxSize: 20, MinViewport: 100, MaxViewport: 200, RootFont: 10},
		{MinSize: 16, MaxSize: 64, MinViewport: 320, MaxViewport: 640, RootFont: 16},
		{MinSize: 14, MaxSize: 18.5, MinViewport: 375, MaxViewport: 1920, RootFont: 16},
		{MinSize: 0, MaxSize: 24, MinViewport: 320, MaxViewport: 1280, RootFont: 16},
		{MinSize: 30, MaxSize: 24, MinViewport: 320, MaxViewport: 1280, RootFont: 16},
		{MinSize: 16, MaxSize: 24, MinViewport: 1280, MaxViewport: 320, RootFont: 16},
		{MinSize: 16, MaxSize: 24, MinViewport: 320, MaxViewport: 1280, RootFont: -16},
	}
	in.Clamps = fluids
	for _, f := range fluids {
		for _, viewport := range []float64{0, 320, 375, 800, 1280, 4000} {
			in.ClampsAt = append(in.ClampsAt, clampAtCase{f, viewport})
		}
	}

	var got parityOut
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	if !reflect.DeepEqual(got.Units, cssunit.Units) {
		t.Errorf("the script lists the units %v, the engine %v", got.Units, cssunit.Units)
	}
	if got.Defaults != cssunit.DefaultContext() {
		t.Errorf("the script starts from %+v, the engine from %+v", got.Defaults, cssunit.DefaultContext())
	}
	for i, text := range in.Numbers {
		want := attemptOf(cssunit.ParseNumber(text))
		if !reflect.DeepEqual(got.Numbers[i], want) {
			t.Errorf("ParseNumber(%q): script %+v, engine %+v", text, got.Numbers[i], want)
		}
	}
	for i, v := range in.Formats {
		if want := cssunit.FormatNumber(v); got.Formats[i] != want {
			t.Errorf("FormatNumber(%v): script %q, engine %q", v, got.Formats[i], want)
		}
	}
	for i, c := range in.Converts {
		want := attemptOf(cssunit.Convert(c.Value, c.Unit, c.Context))
		if !reflect.DeepEqual(got.Converts[i], want) {
			t.Errorf("Convert(%v, %s, %+v): script %+v, engine %+v", c.Value, c.Unit, c.Context, got.Converts[i], want)
		}
	}
	for i, f := range in.Clamps {
		want := attemptOf(cssunit.ClampRule(f))
		if !reflect.DeepEqual(got.Clamps[i], want) {
			t.Errorf("ClampRule(%+v): script %+v, engine %+v", f, got.Clamps[i], want)
		}
	}
	for i, c := range in.ClampsAt {
		want := attemptOf(cssunit.ClampAt(c.Fluid, c.Viewport))
		if !reflect.DeepEqual(got.ClampsAt[i], want) {
			t.Errorf("ClampAt(%+v, %v): script %+v, engine %+v", c.Fluid, c.Viewport, got.ClampsAt[i], want)
		}
	}
}

func TestScriptParses(t *testing.T) {
	jstest.Check(t, "css-units/tool.js", Tool.Script, true)
}
