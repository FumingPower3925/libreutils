// Package cssunit converts between CSS length units and builds fluid
// clamp() rules.
//
// Everything is measured through the CSS pixel: a value is turned into pixels
// for the context it is used in (the root and parent font sizes, the
// viewport and the resolution) and from pixels into any other unit. The
// browser script in internal/tools/css-units is the twin of this package and
// the tests hold the two to each other.
package cssunit

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Units lists every unit the converter knows, in the order it shows them.
var Units = []string{"px", "rem", "em", "%", "pt", "pc", "cm", "mm", "in", "vw", "vh", "vmin", "vmax"}

// Context is what relative and physical units are measured against.
type Context struct {
	// RootFont is the font size of the root element in pixels: what 1rem is.
	RootFont float64 `json:"rootFont"`
	// ParentFont is the font size of the parent element in pixels: what 1em
	// and 100% are when the value is used for a font size.
	ParentFont float64 `json:"parentFont"`
	// ViewportW and ViewportH are the viewport in pixels: what 100vw and
	// 100vh are.
	ViewportW float64 `json:"viewportW"`
	ViewportH float64 `json:"viewportH"`
	// DPI is the number of pixels in one inch.
	DPI float64 `json:"dpi"`
}

// DefaultContext is the context of a desktop browser with default settings.
func DefaultContext() Context {
	return Context{RootFont: 16, ParentFont: 16, ViewportW: 1440, ViewportH: 900, DPI: 96}
}

// numberPattern is a plain decimal number, with an optional exponent.
var numberPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// ParseNumber reads a decimal number. Words such as inf, hexadecimal and
// digit separators are not numbers here.
func ParseNumber(s string) (float64, error) {
	s = strings.Trim(s, " \t\r\n")
	if s == "" {
		return 0, errors.New("enter a number")
	}
	if !numberPattern.MatchString(s) {
		return 0, fmt.Errorf("%q is not a number", s)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("%q is too large", s)
	}
	return v, nil
}

// Validate reports the first setting that cannot be used, in words.
func (c Context) Validate() error {
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"root font size", c.RootFont},
		{"parent font size", c.ParentFont},
		{"viewport width", c.ViewportW},
		{"viewport height", c.ViewportH},
		{"DPI", c.DPI},
	} {
		if !(field.value > 0) || math.IsInf(field.value, 0) {
			return fmt.Errorf("the %s must be a number greater than zero", field.name)
		}
	}
	return nil
}

// pxPer is the number of CSS pixels in one of the unit, for the context. The
// second result is false for an unknown unit.
func pxPer(unit string, c Context) (float64, bool) {
	switch unit {
	case "px":
		return 1, true
	case "rem":
		return c.RootFont, true
	case "em":
		return c.ParentFont, true
	case "%":
		return c.ParentFont / 100, true
	case "in":
		return c.DPI, true
	case "pt":
		return c.DPI / 72, true
	case "pc":
		return c.DPI / 6, true
	case "cm":
		return c.DPI / 2.54, true
	case "mm":
		return c.DPI / 25.4, true
	case "vw":
		return c.ViewportW / 100, true
	case "vh":
		return c.ViewportH / 100, true
	case "vmin":
		return math.Min(c.ViewportW, c.ViewportH) / 100, true
	case "vmax":
		return math.Max(c.ViewportW, c.ViewportH) / 100, true
	}
	return 0, false
}

// ToPx turns a value in a unit into CSS pixels.
func ToPx(value float64, unit string, c Context) (float64, error) {
	if err := c.Validate(); err != nil {
		return 0, err
	}
	per, ok := pxPer(unit, c)
	if !ok {
		return 0, fmt.Errorf("unknown unit %q", unit)
	}
	return value * per, nil
}

// FromPx turns CSS pixels into a value in a unit.
func FromPx(px float64, unit string, c Context) (float64, error) {
	if err := c.Validate(); err != nil {
		return 0, err
	}
	per, ok := pxPer(unit, c)
	if !ok {
		return 0, fmt.Errorf("unknown unit %q", unit)
	}
	return px / per, nil
}

// Value is one line of a conversion: a number and its unit.
type Value struct {
	Unit string  `json:"unit"`
	Num  float64 `json:"value"`
	// Text is Num written as the page shows it: rounded to four decimals,
	// without trailing zeros.
	Text string `json:"text"`
}

// Result is a value written in every unit.
type Result struct {
	Px     float64 `json:"px"`
	Values []Value `json:"values"`
}

// Convert writes value, given in from, in every unit.
func Convert(value float64, from string, c Context) (Result, error) {
	px, err := ToPx(value, from, c)
	if err != nil {
		return Result{}, err
	}
	if math.IsInf(px, 0) || math.IsNaN(px) {
		return Result{}, errors.New("the value is too large")
	}
	out := Result{Px: px, Values: make([]Value, 0, len(Units))}
	for _, unit := range Units {
		v, _ := FromPx(px, unit, c)
		out.Values = append(out.Values, Value{Unit: unit, Num: v, Text: FormatNumber(v)})
	}
	return out, nil
}

// Round rounds half away from zero to the given number of decimals.
func Round(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	r := math.Floor(math.Abs(v)*p+0.5) / p
	if v < 0 {
		r = -r
	}
	if r == 0 {
		return 0
	}
	return r
}

// FormatNumber writes v with at most four decimals and no trailing zeros.
func FormatNumber(v float64) string {
	return strconv.FormatFloat(Round(v, 4), 'f', -1, 64)
}

// Fluid describes a font size that grows with the viewport.
type Fluid struct {
	// MinSize and MaxSize are the smallest and largest font size in pixels.
	MinSize float64 `json:"minSize"`
	MaxSize float64 `json:"maxSize"`
	// MinViewport and MaxViewport are the viewport widths, in pixels, at
	// which the size is smallest and largest.
	MinViewport float64 `json:"minViewport"`
	MaxViewport float64 `json:"maxViewport"`
	// RootFont is what 1rem is, in pixels.
	RootFont float64 `json:"rootFont"`
}

// Validate reports the first setting that cannot be used, in words.
func (f Fluid) Validate() error {
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"minimum font size", f.MinSize},
		{"maximum font size", f.MaxSize},
		{"minimum viewport width", f.MinViewport},
		{"maximum viewport width", f.MaxViewport},
		{"root font size", f.RootFont},
	} {
		if !(field.value > 0) || math.IsInf(field.value, 0) {
			return fmt.Errorf("the %s must be a number greater than zero", field.name)
		}
	}
	if f.MinSize > f.MaxSize {
		return errors.New("the minimum font size cannot be larger than the maximum")
	}
	if f.MinViewport >= f.MaxViewport {
		return errors.New("the minimum viewport width must be smaller than the maximum")
	}
	return nil
}

// Clamp is a finished clamp() rule.
type Clamp struct {
	// Min and Max are the bounds in rem, Intercept is the constant part of
	// the preferred value in rem and Slope is its share of the viewport
	// width in vw.
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	Intercept float64 `json:"intercept"`
	Slope     float64 `json:"slope"`
	// Value is the clamp() expression and Declaration the font-size rule.
	Value       string `json:"value"`
	Declaration string `json:"declaration"`
}

// ClampRule builds the clamp(min, preferred, max) rule that moves linearly
// from MinSize at MinViewport to MaxSize at MaxViewport.
func ClampRule(f Fluid) (Clamp, error) {
	if err := f.Validate(); err != nil {
		return Clamp{}, err
	}
	slope := (f.MaxSize - f.MinSize) / (f.MaxViewport - f.MinViewport) // pixels per pixel
	interceptPx := f.MinSize - slope*f.MinViewport
	out := Clamp{
		Min:       Round(f.MinSize/f.RootFont, 4),
		Max:       Round(f.MaxSize/f.RootFont, 4),
		Intercept: Round(interceptPx/f.RootFont, 4),
		Slope:     Round(slope*100, 4),
	}
	var preferred string
	switch {
	case out.Slope == 0:
		preferred = strconv.FormatFloat(out.Intercept, 'f', -1, 64) + "rem"
	case out.Intercept == 0:
		preferred = strconv.FormatFloat(out.Slope, 'f', -1, 64) + "vw"
	default:
		preferred = strconv.FormatFloat(out.Intercept, 'f', -1, 64) + "rem + " + strconv.FormatFloat(out.Slope, 'f', -1, 64) + "vw"
	}
	out.Value = "clamp(" + strconv.FormatFloat(out.Min, 'f', -1, 64) + "rem, " + preferred + ", " + strconv.FormatFloat(out.Max, 'f', -1, 64) + "rem)"
	out.Declaration = "font-size: " + out.Value + ";"
	return out, nil
}

// ClampAt is the size in pixels the rule gives at a viewport width, rounded
// to two decimals.
func ClampAt(f Fluid, viewport float64) (float64, error) {
	if err := f.Validate(); err != nil {
		return 0, err
	}
	slope := (f.MaxSize - f.MinSize) / (f.MaxViewport - f.MinViewport)
	size := f.MinSize + slope*(viewport-f.MinViewport)
	return Round(math.Min(math.Max(size, f.MinSize), f.MaxSize), 2), nil
}
