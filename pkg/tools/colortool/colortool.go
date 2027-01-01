// Package colortool provides pure-Go color parsing, bidirectional color-space
// conversion (HEX, RGB, HSL, HSV, CMYK, OKLCH), WCAG 2.1 contrast analysis
// with accessible suggestions, color harmonies, and median-cut image palette
// quantization.
package colortool

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// RGBA represents an 8-bit sRGB color with an 8-bit alpha channel.
type RGBA struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
	A uint8 `json:"a"`
}

// HSL holds hue in [0, 360) and saturation/lightness in [0, 100].
type HSL struct {
	H float64 `json:"h"`
	S float64 `json:"s"`
	L float64 `json:"l"`
}

// HSV holds hue in [0, 360) and saturation/value in [0, 100].
type HSV struct {
	H float64 `json:"h"`
	S float64 `json:"s"`
	V float64 `json:"v"`
}

// CMYK holds cyan, magenta, yellow, and key percentages in [0, 100].
type CMYK struct {
	C float64 `json:"c"`
	M float64 `json:"m"`
	Y float64 `json:"y"`
	K float64 `json:"k"`
}

// OKLCH holds perceptual lightness L in [0, 1], chroma C >= 0, and hue H in [0, 360).
type OKLCH struct {
	L float64 `json:"l"`
	C float64 `json:"c"`
	H float64 `json:"h"`
}

// Formats holds all formatted CSS string representations of a color.
type Formats struct {
	RGBA  RGBA   `json:"rgba"`
	Hex   string `json:"hex"`
	Hex8  string `json:"hex8"`
	RGB   string `json:"rgb"`
	HSL   string `json:"hsl"`
	HSV   string `json:"hsv"`
	CMYK  string `json:"cmyk"`
	OKLCH string `json:"oklch"`
}

// ContrastResult holds the WCAG 2.1 contrast evaluation for a foreground and
// background color pair.
type ContrastResult struct {
	Ratio      float64 `json:"ratio"`
	Formatted  string  `json:"formatted"`
	AANormal   bool    `json:"aaNormal"`
	AALarge    bool    `json:"aaLarge"`
	AAANormal  bool    `json:"aaaNormal"`
	AAALarge   bool    `json:"aaaLarge"`
	Suggestion string  `json:"suggestion"`
}

// Harmony is a named set of related colors.
type Harmony struct {
	Name   string   `json:"name"`
	Colors []string `json:"colors"`
}

// PaletteEntry is one dominant color extracted from an image.
type PaletteEntry struct {
	Hex   string  `json:"hex"`
	RGB   string  `json:"rgb"`
	OKLCH string  `json:"oklch"`
	Count int     `json:"count"`
	Share float64 `json:"share"`
}

// Parse parses a color string in HEX (#rgb, #rgba, #rrggbb, #rrggbbaa),
// rgb()/rgba(), hsl()/hsla(), hsv()/hsb(), cmyk(), or oklch() notation.
func Parse(input string) (RGBA, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return RGBA{}, errors.New("color value is empty")
	}
	if strings.HasPrefix(s, "#") {
		return parseHex(s)
	}
	lower := strings.ToLower(s)
	open := strings.IndexByte(lower, '(')
	if open > 0 && strings.HasSuffix(lower, ")") {
		fn := strings.TrimSpace(lower[:open])
		body := strings.TrimSpace(lower[open+1 : len(lower)-1])
		switch fn {
		case "rgb", "rgba":
			return parseRGB(body)
		case "hsl", "hsla":
			return parseHSL(body)
		case "hsv", "hsb":
			return parseHSV(body)
		case "cmyk":
			return parseCMYK(body)
		case "oklch":
			return parseOKLCH(body)
		default:
			return RGBA{}, fmt.Errorf("unsupported color function %q", fn)
		}
	}
	return RGBA{}, errors.New("invalid color format; use #hex, rgb(), hsl(), hsv(), cmyk(), or oklch()")
}

func parseHex(s string) (RGBA, error) {
	h := s[1:]
	for i := range len(h) {
		if !isHexDigit(h[i]) {
			return RGBA{}, errors.New("hex color contains non-hexadecimal characters")
		}
	}
	switch len(h) {
	case 3:
		r := hexNib(h[0]) * 17
		g := hexNib(h[1]) * 17
		b := hexNib(h[2]) * 17
		return RGBA{R: r, G: g, B: b, A: 255}, nil
	case 4:
		r := hexNib(h[0]) * 17
		g := hexNib(h[1]) * 17
		b := hexNib(h[2]) * 17
		a := hexNib(h[3]) * 17
		return RGBA{R: r, G: g, B: b, A: a}, nil
	case 6:
		r := hexNib(h[0])<<4 | hexNib(h[1])
		g := hexNib(h[2])<<4 | hexNib(h[3])
		b := hexNib(h[4])<<4 | hexNib(h[5])
		return RGBA{R: r, G: g, B: b, A: 255}, nil
	case 8:
		r := hexNib(h[0])<<4 | hexNib(h[1])
		g := hexNib(h[2])<<4 | hexNib(h[3])
		b := hexNib(h[4])<<4 | hexNib(h[5])
		a := hexNib(h[6])<<4 | hexNib(h[7])
		return RGBA{R: r, G: g, B: b, A: a}, nil
	default:
		return RGBA{}, errors.New("hex color must have 3, 4, 6, or 8 digits")
	}
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func hexNib(b byte) uint8 {
	switch {
	case b >= '0' && b <= '9':
		return b - '0'
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	default:
		return b - 'A' + 10
	}
}

// splitFuncArgs splits CSS color function arguments supporting both comma
// syntax ("r, g, b, a") and modern space-with-slash syntax ("r g b / a").
func splitFuncArgs(body string) (main []string, alpha string, err error) {
	if strings.TrimSpace(body) == "" {
		return nil, "", errors.New("color arguments are empty")
	}
	if strings.Contains(body, ",") {
		if strings.Contains(body, "/") {
			return nil, "", errors.New("cannot mix commas and '/' in color syntax")
		}
		parts := strings.Split(body, ",")
		for i, p := range parts {
			t := strings.TrimSpace(p)
			if t == "" {
				return nil, "", fmt.Errorf("empty argument at position %d", i+1)
			}
			main = append(main, t)
		}
		return main, "", nil
	}
	if left, right, hasSlash := strings.Cut(body, "/"); hasSlash {
		if strings.Contains(right, "/") {
			return nil, "", errors.New("multiple '/' separators in color syntax")
		}
		main = strings.Fields(left)
		alpha = strings.TrimSpace(right)
		if alpha == "" || len(strings.Fields(alpha)) != 1 {
			return nil, "", errors.New("invalid alpha value after '/'")
		}
		return main, alpha, nil
	}
	return strings.Fields(body), "", nil
}

func parseAlpha(tok string) (uint8, error) {
	if num, ok := strings.CutSuffix(tok, "%"); ok {
		v, err := strconv.ParseFloat(num, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return 0, errors.New("alpha percentage must be between 0% and 100%")
		}
		return clampByte(math.Round((v / 100) * 255)), nil
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
		return 0, errors.New("alpha must be between 0 and 1")
	}
	return clampByte(math.Round(v * 255)), nil
}

func parseFloatStrict(tok string) (float64, error) {
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid number %q", tok)
	}
	return v, nil
}

func parsePercentOrRange(tok string, maxVal float64) (float64, error) {
	if num, ok := strings.CutSuffix(tok, "%"); ok {
		v, err := parseFloatStrict(num)
		if err != nil {
			return 0, err
		}
		return v / 100 * maxVal, nil
	}
	return parseFloatStrict(tok)
}

func parseAngle(tok string) (float64, error) {
	if num, ok := strings.CutSuffix(tok, "deg"); ok {
		return parseFloatStrict(num)
	}
	if num, ok := strings.CutSuffix(tok, "turn"); ok {
		v, err := parseFloatStrict(num)
		return v * 360, err
	}
	if num, ok := strings.CutSuffix(tok, "rad"); ok {
		v, err := parseFloatStrict(num)
		return v * 180 / math.Pi, err
	}
	if num, ok := strings.CutSuffix(tok, "grad"); ok {
		v, err := parseFloatStrict(num)
		return v * 0.9, err
	}
	return parseFloatStrict(tok)
}

func parseRGB(body string) (RGBA, error) {
	main, alphaTok, err := splitFuncArgs(body)
	if err != nil {
		return RGBA{}, err
	}
	if alphaTok == "" && len(main) == 4 {
		alphaTok = main[3]
		main = main[:3]
	}
	if len(main) != 3 {
		return RGBA{}, errors.New("rgb() requires 3 color channels (and optional alpha)")
	}
	var ch [3]uint8
	for i, tok := range main {
		v, err := parsePercentOrRange(tok, 255)
		if err != nil || v < 0 || v > 255 {
			return RGBA{}, errors.New("RGB channels must be between 0 and 255")
		}
		ch[i] = clampByte(math.Round(v))
	}
	a := uint8(255)
	if alphaTok != "" {
		a, err = parseAlpha(alphaTok)
		if err != nil {
			return RGBA{}, err
		}
	}
	return RGBA{R: ch[0], G: ch[1], B: ch[2], A: a}, nil
}

func parseHSL(body string) (RGBA, error) {
	main, alphaTok, err := splitFuncArgs(body)
	if err != nil {
		return RGBA{}, err
	}
	if alphaTok == "" && len(main) == 4 {
		alphaTok = main[3]
		main = main[:3]
	}
	if len(main) != 3 {
		return RGBA{}, errors.New("hsl() requires hue, saturation, and lightness")
	}
	h, err := parseAngle(main[0])
	if err != nil {
		return RGBA{}, errors.New("invalid HSL hue")
	}
	s, err := parsePercentOrRange(main[1], 100)
	if err != nil || s < 0 || s > 100 {
		return RGBA{}, errors.New("HSL saturation must be between 0% and 100%")
	}
	l, err := parsePercentOrRange(main[2], 100)
	if err != nil || l < 0 || l > 100 {
		return RGBA{}, errors.New("HSL lightness must be between 0% and 100%")
	}
	a := uint8(255)
	if alphaTok != "" {
		a, err = parseAlpha(alphaTok)
		if err != nil {
			return RGBA{}, err
		}
	}
	c := FromHSL(HSL{H: normHue(h), S: s, L: l})
	c.A = a
	return c, nil
}

func parseHSV(body string) (RGBA, error) {
	main, alphaTok, err := splitFuncArgs(body)
	if err != nil {
		return RGBA{}, err
	}
	if alphaTok == "" && len(main) == 4 {
		alphaTok = main[3]
		main = main[:3]
	}
	if len(main) != 3 {
		return RGBA{}, errors.New("hsv() requires hue, saturation, and value")
	}
	h, err := parseAngle(main[0])
	if err != nil {
		return RGBA{}, errors.New("invalid HSV hue")
	}
	s, err := parsePercentOrRange(main[1], 100)
	if err != nil || s < 0 || s > 100 {
		return RGBA{}, errors.New("HSV saturation must be between 0% and 100%")
	}
	v, err := parsePercentOrRange(main[2], 100)
	if err != nil || v < 0 || v > 100 {
		return RGBA{}, errors.New("HSV value must be between 0% and 100%")
	}
	a := uint8(255)
	if alphaTok != "" {
		a, err = parseAlpha(alphaTok)
		if err != nil {
			return RGBA{}, err
		}
	}
	c := FromHSV(HSV{H: normHue(h), S: s, V: v})
	c.A = a
	return c, nil
}

func parseCMYK(body string) (RGBA, error) {
	main, alphaTok, err := splitFuncArgs(body)
	if err != nil {
		return RGBA{}, err
	}
	if len(main) != 4 {
		return RGBA{}, errors.New("cmyk() requires cyan, magenta, yellow, and key values")
	}
	var vals [4]float64
	for i, tok := range main {
		v, err := parsePercentOrRange(tok, 100)
		if err != nil || v < 0 || v > 100 {
			return RGBA{}, errors.New("CMYK values must be between 0% and 100%")
		}
		vals[i] = v
	}
	a := uint8(255)
	if alphaTok != "" {
		a, err = parseAlpha(alphaTok)
		if err != nil {
			return RGBA{}, err
		}
	}
	c := FromCMYK(CMYK{C: vals[0], M: vals[1], Y: vals[2], K: vals[3]})
	c.A = a
	return c, nil
}

func parseOKLCH(body string) (RGBA, error) {
	main, alphaTok, err := splitFuncArgs(body)
	if err != nil {
		return RGBA{}, err
	}
	if alphaTok == "" && len(main) == 4 {
		alphaTok = main[3]
		main = main[:3]
	}
	if len(main) != 3 {
		return RGBA{}, errors.New("oklch() requires lightness, chroma, and hue")
	}
	l, err := parsePercentOrRange(main[0], 1)
	if err != nil || l < 0 || l > 1 {
		return RGBA{}, errors.New("OKLCH lightness must be between 0 and 1")
	}
	cVal, err := parsePercentOrRange(main[1], 0.4)
	if err != nil || cVal < 0 || cVal > 0.5 {
		return RGBA{}, errors.New("OKLCH chroma must be between 0 and 0.5")
	}
	h, err := parseAngle(main[2])
	if err != nil {
		return RGBA{}, errors.New("invalid OKLCH hue")
	}
	a := uint8(255)
	if alphaTok != "" {
		a, err = parseAlpha(alphaTok)
		if err != nil {
			return RGBA{}, err
		}
	}
	c := FromOKLCH(OKLCH{L: l, C: cVal, H: normHue(h)})
	c.A = a
	return c, nil
}

func normHue(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	if h >= 360 || h == 0 {
		return 0
	}
	return h
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ToHSL converts an sRGB color to HSL.
func ToHSL(c RGBA) HSL {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	mx := max(r, max(g, b))
	mn := min(r, min(g, b))
	d := mx - mn
	l := (mx + mn) / 2
	var h, s float64
	if d > 0 {
		if l > 0.5 {
			s = d / (2 - mx - mn)
		} else {
			s = d / (mx + mn)
		}
		switch mx {
		case r:
			h = (g - b) / d
			if g < b {
				h += 6
			}
		case g:
			h = (b-r)/d + 2
		default:
			h = (r-g)/d + 4
		}
		h *= 60
	}
	return HSL{H: normHue(h), S: s * 100, L: l * 100}
}

// FromHSL converts HSL to sRGB (opaque).
func FromHSL(hsl HSL) RGBA {
	h := normHue(hsl.H) / 360
	s := clamp01(hsl.S / 100)
	l := clamp01(hsl.L / 100)
	if s == 0 {
		v := clampByte(math.Round(l * 255))
		return RGBA{R: v, G: v, B: v, A: 255}
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	hue2rgb := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6.0:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3.0:
			return p + (q-p)*(2.0/3.0-t)*6
		default:
			return p
		}
	}
	return RGBA{
		R: clampByte(math.Round(hue2rgb(h+1.0/3.0) * 255)),
		G: clampByte(math.Round(hue2rgb(h) * 255)),
		B: clampByte(math.Round(hue2rgb(h-1.0/3.0) * 255)),
		A: 255,
	}
}

// ToHSV converts sRGB to HSV.
func ToHSV(c RGBA) HSV {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	mx := max(r, max(g, b))
	mn := min(r, min(g, b))
	d := mx - mn
	var h, s float64
	if mx > 0 {
		s = d / mx
	}
	if d > 0 {
		switch mx {
		case r:
			h = (g - b) / d
			if g < b {
				h += 6
			}
		case g:
			h = (b-r)/d + 2
		default:
			h = (r-g)/d + 4
		}
		h *= 60
	}
	return HSV{H: normHue(h), S: s * 100, V: mx * 100}
}

// FromHSV converts HSV to sRGB (opaque).
func FromHSV(hsv HSV) RGBA {
	h := normHue(hsv.H)
	s := clamp01(hsv.S / 100)
	v := clamp01(hsv.V / 100)
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return RGBA{
		R: clampByte(math.Round((r + m) * 255)),
		G: clampByte(math.Round((g + m) * 255)),
		B: clampByte(math.Round((b + m) * 255)),
		A: 255,
	}
}

// ToCMYK converts sRGB to CMYK.
func ToCMYK(c RGBA) CMYK {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	k := 1 - max(r, max(g, b))
	if k >= 1 {
		return CMYK{K: 100}
	}
	inv := 1 - k
	return CMYK{
		C: (1 - r - k) / inv * 100,
		M: (1 - g - k) / inv * 100,
		Y: (1 - b - k) / inv * 100,
		K: k * 100,
	}
}

// FromCMYK converts CMYK to sRGB (opaque).
func FromCMYK(cmyk CMYK) RGBA {
	c := clamp01(cmyk.C / 100)
	m := clamp01(cmyk.M / 100)
	y := clamp01(cmyk.Y / 100)
	k := clamp01(cmyk.K / 100)
	return RGBA{
		R: clampByte(math.Round(255 * (1 - c) * (1 - k))),
		G: clampByte(math.Round(255 * (1 - m) * (1 - k))),
		B: clampByte(math.Round(255 * (1 - y) * (1 - k))),
		A: 255,
	}
}

func srgbToLinear(u uint8) float64 {
	c := float64(u) / 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) uint8 {
	c = clamp01(c)
	var s float64
	if c <= 0.0031308 {
		s = 12.92 * c
	} else {
		s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
	}
	return clampByte(math.Round(s * 255))
}

// ToOKLCH converts sRGB to OKLCH using Björn Ottosson's exact OKLab matrices.
func ToOKLCH(c RGBA) OKLCH {
	lr := srgbToLinear(c.R)
	lg := srgbToLinear(c.G)
	lb := srgbToLinear(c.B)

	l := 0.4122214708*lr + 0.5363325363*lg + 0.0514459929*lb
	m := 0.2119034982*lr + 0.6806995451*lg + 0.1073969566*lb
	s := 0.0883024619*lr + 0.2817188376*lg + 0.6299787005*lb

	l_ := math.Cbrt(l)
	m_ := math.Cbrt(m)
	s_ := math.Cbrt(s)

	L := 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_
	a := 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_
	b := 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_

	C := math.Hypot(a, b)
	H := 0.0
	if C >= 1e-6 {
		H = normHue(math.Atan2(b, a) * 180 / math.Pi)
	} else {
		C = 0
	}
	return OKLCH{L: clamp01(L), C: C, H: H}
}

// FromOKLCH converts OKLCH back to sRGB (opaque), clamping out-of-gamut channels.
func FromOKLCH(ok OKLCH) RGBA {
	rad := ok.H * math.Pi / 180
	a := ok.C * math.Cos(rad)
	b := ok.C * math.Sin(rad)

	l_ := ok.L + 0.3963377774*a + 0.2158037573*b
	m_ := ok.L - 0.1055613458*a - 0.0638541728*b
	s_ := ok.L - 0.0894841775*a - 1.2914855480*b

	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_

	lr := +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	lg := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	lb := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s

	return RGBA{
		R: linearToSRGB(lr),
		G: linearToSRGB(lg),
		B: linearToSRGB(lb),
		A: 255,
	}
}

// Hex returns #rrggbb in lowercase.
func (c RGBA) Hex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// Hex8 returns #rrggbbaa in lowercase.
func (c RGBA) Hex8() string {
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func formatAlphaStr(a uint8) string {
	v := math.Round(float64(a)/255*100) / 100
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// FormatAll returns all CSS color string representations for c.
func FormatAll(c RGBA) Formats {
	hsl := ToHSL(c)
	hsv := ToHSV(c)
	cmyk := ToCMYK(c)
	ok := ToOKLCH(c)

	rgbStr := fmt.Sprintf("rgb(%d, %d, %d)", c.R, c.G, c.B)
	hslStr := fmt.Sprintf("hsl(%.0f, %.0f%%, %.0f%%)", math.Round(hsl.H), math.Round(hsl.S), math.Round(hsl.L))
	okStr := fmt.Sprintf("oklch(%.4f %.4f %.2f)", ok.L, ok.C, ok.H)
	if c.A < 255 {
		aStr := formatAlphaStr(c.A)
		rgbStr = fmt.Sprintf("rgba(%d, %d, %d, %s)", c.R, c.G, c.B, aStr)
		hslStr = fmt.Sprintf("hsla(%.0f, %.0f%%, %.0f%%, %s)", math.Round(hsl.H), math.Round(hsl.S), math.Round(hsl.L), aStr)
		okStr = fmt.Sprintf("oklch(%.4f %.4f %.2f / %s)", ok.L, ok.C, ok.H, aStr)
	}
	hsvStr := fmt.Sprintf("hsv(%.0f, %.0f%%, %.0f%%)", math.Round(hsv.H), math.Round(hsv.S), math.Round(hsv.V))
	cmykStr := fmt.Sprintf("cmyk(%.0f%%, %.0f%%, %.0f%%, %.0f%%)", math.Round(cmyk.C), math.Round(cmyk.M), math.Round(cmyk.Y), math.Round(cmyk.K))

	return Formats{
		RGBA:  c,
		Hex:   c.Hex(),
		Hex8:  c.Hex8(),
		RGB:   rgbStr,
		HSL:   hslStr,
		HSV:   hsvStr,
		CMYK:  cmykStr,
		OKLCH: okStr,
	}
}

// RelativeLuminance returns the WCAG 2.1 relative luminance in [0, 1].
func RelativeLuminance(c RGBA) float64 {
	return 0.2126*srgbToLinear(c.R) + 0.7152*srgbToLinear(c.G) + 0.0722*srgbToLinear(c.B)
}

// CompositeOver blends fg over an opaque bg using standard source-over alpha.
func CompositeOver(fg, bg RGBA) RGBA {
	if fg.A == 255 {
		return fg
	}
	a := float64(fg.A) / 255
	inv := 1 - a
	return RGBA{
		R: clampByte(math.Round(float64(fg.R)*a + float64(bg.R)*inv)),
		G: clampByte(math.Round(float64(fg.G)*a + float64(bg.G)*inv)),
		B: clampByte(math.Round(float64(fg.B)*a + float64(bg.B)*inv)),
		A: 255,
	}
}

// ContrastRatio returns the WCAG 2.1 contrast ratio between fg and bg in [1, 21].
func ContrastRatio(fg, bg RGBA) float64 {
	eff := CompositeOver(fg, bg)
	l1 := RelativeLuminance(eff)
	l2 := RelativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// Contrast evaluates WCAG 2.1 contrast and produces a nearest accessible
// foreground suggestion (targeting AA Normal 4.5:1) when the pair fails AA Normal.
func Contrast(fg, bg RGBA) ContrastResult {
	ratio := ContrastRatio(fg, bg)
	rounded := math.Round(ratio*100) / 100
	res := ContrastResult{
		Ratio:     rounded,
		Formatted: fmt.Sprintf("%.2f:1", rounded),
		AANormal:  ratio >= 4.5,
		AALarge:   ratio >= 3.0,
		AAANormal: ratio >= 7.0,
		AAALarge:  ratio >= 4.5,
	}
	if !res.AANormal {
		res.Suggestion = SuggestAccessible(fg, bg, 4.5).Hex()
	}
	return res
}

// SuggestAccessible adjusts fg's OKLCH lightness (preserving hue and chroma)
// to find the closest opaque color that meets the target contrast ratio against bg.
func SuggestAccessible(fg, bg RGBA, target float64) RGBA {
	eff := CompositeOver(fg, bg)
	if ContrastRatio(eff, bg) >= target {
		return eff
	}
	base := ToOKLCH(eff)
	search := func(towardLight bool) (RGBA, float64, bool) {
		lo, hi := 0.0, base.L
		if towardLight {
			lo, hi = base.L, 1.0
		}
		var best RGBA
		found := false
		for range 24 {
			mid := (lo + hi) / 2
			cand := FromOKLCH(OKLCH{L: mid, C: base.C, H: base.H})
			if ContrastRatio(cand, bg) >= target {
				best = cand
				found = true
				if towardLight {
					hi = mid
				} else {
					lo = mid
				}
			} else {
				if towardLight {
					lo = mid
				} else {
					hi = mid
				}
			}
		}
		if !found {
			endL := 0.0
			if towardLight {
				endL = 1.0
			}
			endC := FromOKLCH(OKLCH{L: endL, C: 0, H: 0})
			if ContrastRatio(endC, bg) >= target {
				return endC, math.Abs(endL - base.L), true
			}
			return RGBA{}, 2, false
		}
		return best, math.Abs(ToOKLCH(best).L - base.L), true
	}

	lightC, lightDist, okLight := search(true)
	darkC, darkDist, okDark := search(false)
	switch {
	case okLight && okDark:
		if lightDist <= darkDist {
			return lightC
		}
		return darkC
	case okLight:
		return lightC
	case okDark:
		return darkC
	default:
		black := RGBA{R: 0, G: 0, B: 0, A: 255}
		white := RGBA{R: 255, G: 255, B: 255, A: 255}
		if ContrastRatio(white, bg) >= ContrastRatio(black, bg) {
			return white
		}
		return black
	}
}

// TintShadeRamp returns a 9-step ramp: 4 tints (lighter), the base color, and
// 4 shades (darker), as lowercase #rrggbb strings.
func TintShadeRamp(c RGBA) []string {
	mix := func(target uint8, t float64) string {
		r := clampByte(math.Round(float64(c.R) + (float64(target)-float64(c.R))*t))
		g := clampByte(math.Round(float64(c.G) + (float64(target)-float64(c.G))*t))
		b := clampByte(math.Round(float64(c.B) + (float64(target)-float64(c.B))*t))
		return RGBA{R: r, G: g, B: b, A: 255}.Hex()
	}
	return []string{
		mix(255, 0.8),
		mix(255, 0.6),
		mix(255, 0.4),
		mix(255, 0.2),
		c.Hex(),
		mix(0, 0.2),
		mix(0, 0.4),
		mix(0, 0.6),
		mix(0, 0.8),
	}
}

// Harmonies returns Complementary, Analogous, Triadic, and Split-Complementary
// color sets derived by rotating HSL hue.
func Harmonies(c RGBA) []Harmony {
	base := ToHSL(c)
	shift := func(deg float64) string {
		return FromHSL(HSL{H: normHue(base.H + deg), S: base.S, L: base.L}).Hex()
	}
	return []Harmony{
		{Name: "Complementary", Colors: []string{c.Hex(), shift(180)}},
		{Name: "Analogous", Colors: []string{shift(-30), c.Hex(), shift(30)}},
		{Name: "Triadic", Colors: []string{c.Hex(), shift(120), shift(240)}},
		{Name: "Split-Complementary", Colors: []string{c.Hex(), shift(150), shift(210)}},
	}
}

// QuantizeMedianCut extracts up to count dominant colors from RGBA pixels
// using deterministic median-cut quantization, skipping mostly transparent pixels.
func QuantizeMedianCut(pixels []RGBA, count int) []PaletteEntry {
	if count < 1 {
		count = 1
	}
	if count > 16 {
		count = 16
	}
	opaque := make([]RGBA, 0, len(pixels))
	for _, p := range pixels {
		if p.A >= 128 {
			opaque = append(opaque, RGBA{R: p.R, G: p.G, B: p.B, A: 255})
		}
	}
	if len(opaque) == 0 {
		return nil
	}

	type box struct {
		pixels []RGBA
	}
	boxBounds := func(b box) (ch int, span int, midVal uint8) {
		rMin, rMax := uint8(255), uint8(0)
		gMin, gMax := uint8(255), uint8(0)
		bMin, bMax := uint8(255), uint8(0)
		for _, p := range b.pixels {
			if p.R < rMin {
				rMin = p.R
			}
			if p.R > rMax {
				rMax = p.R
			}
			if p.G < gMin {
				gMin = p.G
			}
			if p.G > gMax {
				gMax = p.G
			}
			if p.B < bMin {
				bMin = p.B
			}
			if p.B > bMax {
				bMax = p.B
			}
		}
		dr, dg, db := int(rMax)-int(rMin), int(gMax)-int(gMin), int(bMax)-int(bMin)
		if dr >= dg && dr >= db {
			return 0, dr, uint8((int(rMin) + int(rMax)) / 2)
		}
		if dg >= db {
			return 1, dg, uint8((int(gMin) + int(gMax)) / 2)
		}
		return 2, db, uint8((int(bMin) + int(bMax)) / 2)
	}

	boxes := []box{{pixels: opaque}}
	for len(boxes) < count {
		bestIdx := -1
		bestSpan := 0
		bestCh := 0
		var bestMid uint8
		for i, b := range boxes {
			if len(b.pixels) < 2 {
				continue
			}
			ch, span, midVal := boxBounds(b)
			if span > bestSpan {
				bestSpan = span
				bestIdx = i
				bestCh = ch
				bestMid = midVal
			}
		}
		if bestIdx < 0 || bestSpan == 0 {
			break
		}
		target := boxes[bestIdx]
		var leftPix, rightPix []RGBA
		for _, p := range target.pixels {
			var v uint8
			switch bestCh {
			case 0:
				v = p.R
			case 1:
				v = p.G
			default:
				v = p.B
			}
			if v <= bestMid {
				leftPix = append(leftPix, p)
			} else {
				rightPix = append(rightPix, p)
			}
		}
		if len(leftPix) == 0 || len(rightPix) == 0 {
			break
		}
		boxes[bestIdx] = box{pixels: leftPix}
		boxes = append(boxes, box{pixels: rightPix})
	}

	total := float64(len(opaque))
	entries := make([]PaletteEntry, 0, len(boxes))
	for _, b := range boxes {
		if len(b.pixels) == 0 {
			continue
		}
		var sumR, sumG, sumB int
		for _, p := range b.pixels {
			sumR += int(p.R)
			sumG += int(p.G)
			sumB += int(p.B)
		}
		n := float64(len(b.pixels))
		avg := RGBA{
			R: clampByte(math.Round(float64(sumR) / n)),
			G: clampByte(math.Round(float64(sumG) / n)),
			B: clampByte(math.Round(float64(sumB) / n)),
			A: 255,
		}
		f := FormatAll(avg)
		entries = append(entries, PaletteEntry{
			Hex:   f.Hex,
			RGB:   f.RGB,
			OKLCH: f.OKLCH,
			Count: len(b.pixels),
			Share: math.Round(n/total*1000) / 10,
		})
	}
	slices.SortFunc(entries, func(a, b PaletteEntry) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Hex, b.Hex)
	})
	return entries
}

// PaletteCSSVariables formats extracted palette entries as CSS custom properties.
func PaletteCSSVariables(entries []PaletteEntry) string {
	var b strings.Builder
	b.WriteString(":root {\n")
	for i, e := range entries {
		fmt.Fprintf(&b, "  --palette-%d: %s;\n", i+1, e.Hex)
	}
	b.WriteString("}\n")
	return b.String()
}
