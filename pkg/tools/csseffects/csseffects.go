// Package csseffects validates and formats multi-layer CSS box-shadow and
// CSS linear/radial/conic gradient declarations with zero external dependencies.
package csseffects

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ShadowLayer represents one layer of a CSS box-shadow list.
type ShadowLayer struct {
	OffsetX float64 `json:"offsetX"`
	OffsetY float64 `json:"offsetY"`
	Blur    float64 `json:"blur"`
	Spread  float64 `json:"spread"`
	Color   string  `json:"color"`
	Opacity float64 `json:"opacity"`
	Inset   bool    `json:"inset"`
}

// GradientStop represents one color stop in a CSS gradient.
type GradientStop struct {
	Color    string  `json:"color"`
	Position float64 `json:"position"`
}

// Gradient describes a CSS linear, radial, or conic gradient.
type Gradient struct {
	Kind  string         `json:"kind"` // "linear", "radial", "conic"
	Angle float64        `json:"angle"`
	Stops []GradientStop `json:"stops"`
}

// CSSOutput holds the formatted CSS property value and complete declaration.
type CSSOutput struct {
	Value       string `json:"value"`
	Declaration string `json:"declaration"`
}

// ValidateHex validates a #rgb or #rrggbb hex string and returns RGB bytes
// plus the normalized lowercase #rrggbb form.
func ValidateHex(raw string) (r, g, b uint8, normalized string, err error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") {
		return 0, 0, 0, "", errors.New("color must start with #")
	}
	h := strings.ToLower(s[1:])
	if len(h) != 3 && len(h) != 6 {
		return 0, 0, 0, "", errors.New("hex color must have 3 or 6 digits")
	}
	for i := range len(h) {
		c := h[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return 0, 0, 0, "", errors.New("hex color contains non-hexadecimal characters")
		}
	}
	if len(h) == 3 {
		h = fmt.Sprintf("%c%c%c%c%c%c", h[0], h[0], h[1], h[1], h[2], h[2])
	}
	rv, _ := strconv.ParseUint(h[0:2], 16, 8)
	gv, _ := strconv.ParseUint(h[2:4], 16, 8)
	bv, _ := strconv.ParseUint(h[4:6], 16, 8)
	return uint8(rv), uint8(gv), uint8(bv), "#" + h, nil
}

func formatNum(v float64) string {
	r := math.Round(v*100) / 100
	if r == 0 {
		return "0"
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

func formatPx(v float64) string {
	s := formatNum(v)
	if s == "0" {
		return "0"
	}
	return s + "px"
}

// FormatShadow validates layers and builds the CSS box-shadow value and declaration.
func FormatShadow(layers []ShadowLayer) (CSSOutput, error) {
	if len(layers) == 0 {
		return CSSOutput{}, errors.New("at least one shadow layer is required")
	}
	parts := make([]string, 0, len(layers))
	for i, l := range layers {
		if math.IsNaN(l.OffsetX) || math.IsInf(l.OffsetX, 0) ||
			math.IsNaN(l.OffsetY) || math.IsInf(l.OffsetY, 0) ||
			math.IsNaN(l.Blur) || math.IsInf(l.Blur, 0) ||
			math.IsNaN(l.Spread) || math.IsInf(l.Spread, 0) {
			return CSSOutput{}, fmt.Errorf("shadow layer %d has an invalid numeric value", i+1)
		}
		if l.Blur < 0 {
			return CSSOutput{}, fmt.Errorf("shadow layer %d blur cannot be negative", i+1)
		}
		if math.IsNaN(l.Opacity) || math.IsInf(l.Opacity, 0) || l.Opacity < 0 || l.Opacity > 1 {
			return CSSOutput{}, fmt.Errorf("shadow layer %d opacity must be between 0 and 1", i+1)
		}
		r, g, b, norm, err := ValidateHex(l.Color)
		if err != nil {
			return CSSOutput{}, fmt.Errorf("shadow layer %d color: %w", i+1, err)
		}
		colorStr := norm
		op := math.Round(l.Opacity*100) / 100
		if op < 1 {
			colorStr = fmt.Sprintf("rgba(%d, %d, %d, %s)", r, g, b, formatNum(op))
		}
		var sb strings.Builder
		if l.Inset {
			sb.WriteString("inset ")
		}
		sb.WriteString(formatPx(l.OffsetX))
		sb.WriteByte(' ')
		sb.WriteString(formatPx(l.OffsetY))
		sb.WriteByte(' ')
		sb.WriteString(formatPx(l.Blur))
		sb.WriteByte(' ')
		sb.WriteString(formatPx(l.Spread))
		sb.WriteByte(' ')
		sb.WriteString(colorStr)
		parts = append(parts, sb.String())
	}
	val := strings.Join(parts, ",\n  ")
	if len(parts) == 1 {
		return CSSOutput{
			Value:       parts[0],
			Declaration: "box-shadow: " + parts[0] + ";",
		}, nil
	}
	return CSSOutput{
		Value:       strings.Join(parts, ", "),
		Declaration: "box-shadow:\n  " + val + ";",
	}, nil
}

// FormatGradient validates a gradient and returns its CSS value and declaration
// including a solid background-color fallback.
func FormatGradient(g Gradient) (CSSOutput, error) {
	if g.Kind != "linear" && g.Kind != "radial" && g.Kind != "conic" {
		return CSSOutput{}, fmt.Errorf("unsupported gradient type %q", g.Kind)
	}
	if math.IsNaN(g.Angle) || math.IsInf(g.Angle, 0) {
		return CSSOutput{}, errors.New("gradient angle is invalid")
	}
	if len(g.Stops) < 2 {
		return CSSOutput{}, errors.New("gradient requires at least 2 color stops")
	}

	stopStrs := make([]string, 0, len(g.Stops))
	firstColor := ""
	for i, st := range g.Stops {
		if math.IsNaN(st.Position) || math.IsInf(st.Position, 0) || st.Position < 0 || st.Position > 100 {
			return CSSOutput{}, fmt.Errorf("gradient stop %d position must be between 0%% and 100%%", i+1)
		}
		_, _, _, norm, err := ValidateHex(st.Color)
		if err != nil {
			return CSSOutput{}, fmt.Errorf("gradient stop %d color: %w", i+1, err)
		}
		if i == 0 {
			firstColor = norm
		}
		stopStrs = append(stopStrs, fmt.Sprintf("%s %s%%", norm, formatNum(st.Position)))
	}

	angle := math.Mod(g.Angle, 360)
	if angle < 0 {
		angle += 360
	}
	if angle >= 360 || angle == 0 {
		angle = 0
	}

	var val string
	switch g.Kind {
	case "linear":
		val = fmt.Sprintf("linear-gradient(%sdeg, %s)", formatNum(angle), strings.Join(stopStrs, ", "))
	case "radial":
		val = fmt.Sprintf("radial-gradient(circle, %s)", strings.Join(stopStrs, ", "))
	case "conic":
		val = fmt.Sprintf("conic-gradient(from %sdeg, %s)", formatNum(angle), strings.Join(stopStrs, ", "))
	}

	decl := fmt.Sprintf("background-color: %s;\nbackground-image: %s;", firstColor, val)
	return CSSOutput{
		Value:       val,
		Declaration: decl,
	}, nil
}

// ReverseGradient returns a copy of g with stops reversed and positions mirrored.
func ReverseGradient(g Gradient) Gradient {
	n := len(g.Stops)
	rev := make([]GradientStop, n)
	for i, st := range g.Stops {
		rev[n-1-i] = GradientStop{
			Color:    st.Color,
			Position: math.Round((100-st.Position)*100) / 100,
		}
	}
	return Gradient{
		Kind:  g.Kind,
		Angle: g.Angle,
		Stops: rev,
	}
}
