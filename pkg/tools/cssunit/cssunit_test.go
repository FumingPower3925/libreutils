package cssunit

import (
	"math"
	"strings"
	"testing"
)

func TestConvertDefaults(t *testing.T) {
	c := DefaultContext()
	got, err := Convert(16, "px", c)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"px": "16", "rem": "1", "em": "1", "%": "100", "pt": "12", "pc": "1", "cm": "0.4233", "mm": "4.2333", "in": "0.1667",
		"vw": "1.1111", "vh": "1.7778", "vmin": "1.7778", "vmax": "1.1111",
	}
	if len(got.Values) != len(Units) {
		t.Fatalf("%d values for %d units", len(got.Values), len(Units))
	}
	for i, v := range got.Values {
		if v.Unit != Units[i] {
			t.Errorf("value %d is %s, want %s", i, v.Unit, Units[i])
		}
		if v.Text != want[v.Unit] {
			t.Errorf("16px is %s%s, want %s", v.Text, v.Unit, want[v.Unit])
		}
	}
}

func TestConvertFromEveryUnit(t *testing.T) {
	c := Context{RootFont: 20, ParentFont: 10, ViewportW: 1000, ViewportH: 500, DPI: 96}
	for from, want := range map[string]float64{
		"px": 1, "rem": 20, "em": 10, "%": 0.1, "in": 96, "pt": 96.0 / 72, "pc": 16, "cm": 96 / 2.54, "mm": 96 / 25.4,
		"vw": 10, "vh": 5, "vmin": 5, "vmax": 10,
	} {
		px, err := ToPx(1, from, c)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(px-want) > 1e-9 {
			t.Errorf("1%s is %gpx, want %g", from, px, want)
		}
		back, err := FromPx(px, from, c)
		if err != nil || math.Abs(back-1) > 1e-9 {
			t.Errorf("1%s comes back as %g (%v)", from, back, err)
		}
	}
}

func TestPhysicalUnitsFollowDPI(t *testing.T) {
	c := DefaultContext()
	c.DPI = 192
	got, err := Convert(1, "in", c)
	if err != nil || got.Px != 192 {
		t.Fatalf("1in at 192 dpi is %v (%v)", got.Px, err)
	}
}

func TestParseNumber(t *testing.T) {
	for text, want := range map[string]float64{"12": 12, " -3.5 ": -3.5, ".5": 0.5, "5.": 5, "1e3": 1000, "+2": 2} {
		got, err := ParseNumber(text)
		if err != nil || got != want {
			t.Errorf("ParseNumber(%q) = %v, %v", text, got, err)
		}
	}
	for _, text := range []string{"", "  ", "abc", "12px", "inf", "NaN", "0x10", "1_000", "1e999", "--1", "1,5"} {
		if _, err := ParseNumber(text); err == nil {
			t.Errorf("ParseNumber(%q) succeeded", text)
		}
	}
}

func TestValidate(t *testing.T) {
	for name, mutate := range map[string]func(*Context){
		"root font size":   func(c *Context) { c.RootFont = 0 },
		"parent font size": func(c *Context) { c.ParentFont = -1 },
		"viewport width":   func(c *Context) { c.ViewportW = 0 },
		"viewport height":  func(c *Context) { c.ViewportH = math.NaN() },
		"DPI":              func(c *Context) { c.DPI = -96 },
	} {
		c := DefaultContext()
		mutate(&c)
		err := c.Validate()
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("a bad %s gave %v", name, err)
		}
		if _, err := Convert(1, "px", c); err == nil {
			t.Errorf("Convert accepted a bad %s", name)
		}
	}
	if _, err := Convert(1, "furlong", DefaultContext()); err == nil {
		t.Error("an unknown unit was accepted")
	}
	if _, err := Convert(math.MaxFloat64, "in", DefaultContext()); err == nil {
		t.Error("an overflowing value was accepted")
	}
}

func TestClampRule(t *testing.T) {
	got, err := ClampRule(Fluid{MinSize: 16, MaxSize: 24, MinViewport: 320, MaxViewport: 1280, RootFont: 16})
	if err != nil {
		t.Fatal(err)
	}
	if want := "clamp(1rem, 0.8333rem + 0.8333vw, 1.5rem)"; got.Value != want {
		t.Errorf("got %s, want %s", got.Value, want)
	}
	if want := "font-size: clamp(1rem, 0.8333rem + 0.8333vw, 1.5rem);"; got.Declaration != want {
		t.Errorf("got %s", got.Declaration)
	}

	// A fixed size has no slope, and a size that starts at the origin has no intercept.
	flat, _ := ClampRule(Fluid{MinSize: 20, MaxSize: 20, MinViewport: 320, MaxViewport: 1280, RootFont: 16})
	if want := "clamp(1.25rem, 1.25rem, 1.25rem)"; flat.Value != want {
		t.Errorf("got %s, want %s", flat.Value, want)
	}
	origin, _ := ClampRule(Fluid{MinSize: 10, MaxSize: 20, MinViewport: 100, MaxViewport: 200, RootFont: 10})
	if want := "clamp(1rem, 10vw, 2rem)"; origin.Value != want {
		t.Errorf("got %s, want %s", origin.Value, want)
	}
	negative, _ := ClampRule(Fluid{MinSize: 16, MaxSize: 64, MinViewport: 320, MaxViewport: 640, RootFont: 16})
	if want := "clamp(1rem, -2rem + 15vw, 4rem)"; negative.Value != want {
		t.Errorf("got %s, want %s", negative.Value, want)
	}
}

func TestClampRuleRejects(t *testing.T) {
	ok := Fluid{MinSize: 16, MaxSize: 24, MinViewport: 320, MaxViewport: 1280, RootFont: 16}
	for name, mutate := range map[string]func(*Fluid){
		"minimum font size":      func(f *Fluid) { f.MinSize = 0 },
		"maximum font size":      func(f *Fluid) { f.MaxSize = -1 },
		"minimum viewport width": func(f *Fluid) { f.MinViewport = 0 },
		"maximum viewport width": func(f *Fluid) { f.MaxViewport = math.NaN() },
		"root font size":         func(f *Fluid) { f.RootFont = 0 },
		"cannot be larger":       func(f *Fluid) { f.MinSize = 30 },
		"must be smaller":        func(f *Fluid) { f.MinViewport = 1280 },
	} {
		f := ok
		mutate(&f)
		if _, err := ClampRule(f); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestClampAt(t *testing.T) {
	f := Fluid{MinSize: 16, MaxSize: 24, MinViewport: 320, MaxViewport: 1280, RootFont: 16}
	for viewport, want := range map[float64]float64{100: 16, 320: 16, 800: 20, 1280: 24, 4000: 24} {
		got, err := ClampAt(f, viewport)
		if err != nil || got != want {
			t.Errorf("at %gpx the size is %v (%v), want %v", viewport, got, err, want)
		}
	}
}

func TestFormatNumber(t *testing.T) {
	for v, want := range map[float64]string{0: "0", -0.00001: "0", 1.5: "1.5", 1.00004: "1", 0.12345: "0.1235", -2.5: "-2.5", 1234567.891: "1234567.891"} {
		if got := FormatNumber(v); got != want {
			t.Errorf("FormatNumber(%v) = %s, want %s", v, got, want)
		}
	}
}
