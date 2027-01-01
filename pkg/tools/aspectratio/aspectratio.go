// Package aspectratio works out the aspect ratio of a width and a height and
// resizes one to match the other.
//
// The browser script in internal/tools/aspect-ratio is the twin of this
// package and the tests hold the two to each other.
package aspectratio

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// MaxDimension is the largest width or height the calculator takes.
const MaxDimension = 1_000_000

// Preset is a one-click size for the fields.
type Preset struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Width  int64  `json:"width"`
	Height int64  `json:"height"`
}

// Presets are the sizes on offer, in the order the page shows them.
var Presets = []Preset{
	{"16-9", "16:9 HD / 4K", 1920, 1080},
	{"9-16", "9:16 Vertical", 1080, 1920},
	{"4-3", "4:3", 1024, 768},
	{"1-1", "1:1 Square", 1080, 1080},
	{"4-5", "4:5 Portrait", 1080, 1350},
	{"21-9", "21:9 Ultrawide", 2560, 1080},
	{"3-2", "3:2 Photo", 1800, 1200},
	{"a4", "A4 Paper", 2480, 3508},
}

// Standard is a well-known ratio.
type Standard struct {
	Ratio string
	Name  string
	// Value is the width divided by the height.
	Value float64
}

var standards = []Standard{
	{"16:9", "Widescreen video (HD, 4K)", 16.0 / 9},
	{"9:16", "Vertical video", 9.0 / 16},
	{"4:3", "Classic screen and photo", 4.0 / 3},
	{"3:4", "Portrait 4:3", 3.0 / 4},
	{"1:1", "Square", 1},
	{"4:5", "Portrait post", 4.0 / 5},
	{"5:4", "Large-format photo", 5.0 / 4},
	{"21:9", "Ultrawide", 21.0 / 9},
	{"3:2", "35 mm photo", 3.0 / 2},
	{"2:3", "Portrait photo", 2.0 / 3},
	{"16:10", "Laptop screen", 16.0 / 10},
	{"2:1", "Wide banner", 2},
	{"1.414:1", "ISO paper (A4), landscape", 1.4142135623730951},
	{"1:1.414", "ISO paper (A4), portrait", 0.7071067811865476},
}

// Tolerance is how far, as a share of the standard, a ratio may be from it
// and still be called close.
const Tolerance = 0.02

// Closest names the standard ratio nearest to a size.
type Closest struct {
	// Ratio and Name are empty when no standard is within Tolerance.
	Ratio string `json:"ratio"`
	Name  string `json:"name"`
	// Exact is true when the simplified ratio is the standard itself.
	Exact bool `json:"exact"`
}

// Info is everything the page says about a width and a height.
type Info struct {
	Width  int64 `json:"width"`
	Height int64 `json:"height"`
	// GCD is the greatest common divisor of the two.
	GCD    int64  `json:"gcd"`
	RatioW int64  `json:"ratioW"`
	RatioH int64  `json:"ratioH"`
	Ratio  string `json:"ratio"`
	// Decimal is width divided by height, rounded to three decimals.
	Decimal     float64 `json:"decimal"`
	DecimalText string  `json:"decimalText"`
	// Megapixels is the pixel count in millions, rounded to three decimals.
	Megapixels     float64 `json:"megapixels"`
	MegapixelsText string  `json:"megapixelsText"`
	Orientation    string  `json:"orientation"`
	CSS            string  `json:"css"`
	Closest        Closest `json:"closest"`
}

var (
	wholePattern   = regexp.MustCompile(`^[+-]?[0-9]+$`)
	decimalPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+\.[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$|^[+-]?[0-9]+[eE][+-]?[0-9]+$`)
)

// ParseDimension reads a width or a height. What is the word the error uses
// for it, such as "width".
func ParseDimension(what, s string) (int64, error) {
	s = strings.Trim(s, " \t\r\n")
	switch {
	case s == "":
		return 0, fmt.Errorf("enter the %s", what)
	case decimalPattern.MatchString(s):
		return 0, fmt.Errorf("the %s must be a whole number of pixels", what)
	case !wholePattern.MatchString(s):
		return 0, fmt.Errorf("the %s %q is not a number", what, s)
	}
	digits := strings.TrimLeft(s, "+-")
	if strings.HasPrefix(s, "-") && strings.Trim(digits, "0") != "" {
		return 0, fmt.Errorf("the %s must be greater than zero", what)
	}
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return 0, fmt.Errorf("the %s must be greater than zero", what)
	}
	if len(digits) > 9 {
		return 0, fmt.Errorf("the %s must be at most %d", what, MaxDimension)
	}
	v, _ := strconv.ParseInt(digits, 10, 64)
	if v > MaxDimension {
		return 0, fmt.Errorf("the %s must be at most %d", what, MaxDimension)
	}
	return v, nil
}

func checkPair(w, h int64) error {
	if w < 1 || w > MaxDimension {
		return fmt.Errorf("the width must be between 1 and %d", MaxDimension)
	}
	if h < 1 || h > MaxDimension {
		return fmt.Errorf("the height must be between 1 and %d", MaxDimension)
	}
	return nil
}

// GCD is the greatest common divisor of two positive numbers.
func GCD(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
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

func formatNumber(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Analyze describes a width and a height.
func Analyze(w, h int64) (Info, error) {
	if err := checkPair(w, h); err != nil {
		return Info{}, err
	}
	gcd := GCD(w, h)
	info := Info{Width: w, Height: h, GCD: gcd, RatioW: w / gcd, RatioH: h / gcd}
	info.Ratio = strconv.FormatInt(info.RatioW, 10) + ":" + strconv.FormatInt(info.RatioH, 10)
	value := float64(w) / float64(h)
	info.Decimal = Round(value, 3)
	info.DecimalText = formatNumber(info.Decimal)
	info.Megapixels = Round(float64(w)*float64(h)/1e6, 3)
	info.MegapixelsText = formatNumber(info.Megapixels)
	if info.Megapixels == 0 {
		info.MegapixelsText = "< 0.001"
	}
	switch {
	case w > h:
		info.Orientation = "Landscape"
	case w < h:
		info.Orientation = "Portrait"
	default:
		info.Orientation = "Square"
	}
	info.CSS = "aspect-ratio: " + strconv.FormatInt(info.RatioW, 10) + " / " + strconv.FormatInt(info.RatioH, 10) + ";"

	best := math.Inf(1)
	for _, s := range standards {
		if d := math.Abs(value-s.Value) / s.Value; d <= Tolerance && d < best {
			best = d
			info.Closest = Closest{Ratio: s.Ratio, Name: s.Name, Exact: s.Ratio == info.Ratio}
		}
	}
	return info, nil
}

// Scaled is a dimension worked out from the other one.
type Scaled struct {
	// Value is the dimension in pixels, rounded to the nearest pixel and
	// never below one.
	Value int64 `json:"value"`
	// Exact is true when no rounding was needed.
	Exact bool `json:"exact"`
}

func scale(other, of, to int64) Scaled {
	num := to * other
	q := max((2*num+of)/(2*of), 1)
	return Scaled{Value: q, Exact: num%of == 0}
}

// HeightFor is the height that keeps the ratio of w by h at a new width.
func HeightFor(w, h, newWidth int64) (Scaled, error) {
	if err := checkPair(w, h); err != nil {
		return Scaled{}, err
	}
	if newWidth < 1 || newWidth > MaxDimension {
		return Scaled{}, fmt.Errorf("the width must be between 1 and %d", MaxDimension)
	}
	return scale(h, w, newWidth), nil
}

// WidthFor is the width that keeps the ratio of w by h at a new height.
func WidthFor(w, h, newHeight int64) (Scaled, error) {
	if err := checkPair(w, h); err != nil {
		return Scaled{}, err
	}
	if newHeight < 1 || newHeight > MaxDimension {
		return Scaled{}, fmt.Errorf("the height must be between 1 and %d", MaxDimension)
	}
	return scale(w, h, newHeight), nil
}

// ErrEmpty is what the page says while the fields are empty.
var ErrEmpty = errors.New("enter a width and a height")
