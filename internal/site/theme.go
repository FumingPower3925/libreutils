package site

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// colorToken is one colour of the design, with its value in the light and in
// the dark theme. The style sheet refers to it as var(--lu-<name>).
type colorToken struct {
	name, light, dark string
}

// colorTokens is the whole palette. It is defined here, once, so that the
// two themes cannot drift apart and so that the contrast between the colours
// that are used together can be tested.
var colorTokens = []colorToken{
	{"bg", "#ffffff", "#121214"},
	{"bg-subtle", "#f5f4f8", "#1a1a1e"},
	{"bg-card", "#ffffff", "#1f1f24"},
	{"bg-hover", "#ebe8f2", "#2a2a31"},
	{"text", "#1d1d22", "#f1f1f4"},
	{"text-secondary", "#4f4f58", "#c8c8d0"},
	{"text-muted", "#63636d", "#a9a9b4"},
	{"border", "#dddde4", "#36363e"},
	{"border-strong", "#85858f", "#80808c"},
	{"link", "#5a3794", "#c9b8ec"},
	{"focus", "#613e9c", "#cdbcf2"},
	{"primary", "#613e9c", "#b9a2ea"},
	{"primary-hover", "#4f3182", "#cdbcf2"},
	{"on-primary", "#ffffff", "#17121f"},
	{"badge-bg", "#ebe6f3", "#322a45"},
	{"badge-text", "#4a2f76", "#d9ccf3"},
	{"ok-bg", "#e6f4e7", "#16301a"},
	{"ok-text", "#1e5c22", "#8fe296"},
	{"warn-bg", "#fdf0c8", "#3a2c0a"},
	{"warn-text", "#7a3a06", "#f6c858"},
	{"error-bg", "#fdeaea", "#3b1515"},
	{"error-text", "#a11d1d", "#ffa39b"},
	{"hero-a", "#f1edf8", "#221833"},
	{"hero-b", "#f8f6fb", "#141417"},
	{"brand-a", "#613e9c", "#c2abf2"},
	{"brand-b", "#b83018", "#ff9f88"},
	{"drop-bg", "#ece6f6", "#2b2140"},
	// The only colour with transparency: the tint of shadows.
	{"shadow", "#00000014", "#00000066"},
}

// textPairs lists every combination of text colour and background the style
// sheet uses. Each must reach the WCAG AA contrast for body text in both
// themes.
var textPairs = [][2]string{
	{"text", "bg"}, {"text", "bg-subtle"}, {"text", "bg-card"}, {"text", "bg-hover"}, {"text", "drop-bg"}, {"text", "hero-a"},
	{"text-secondary", "bg"}, {"text-secondary", "bg-subtle"}, {"text-secondary", "bg-card"}, {"text-secondary", "bg-hover"},
	{"text-secondary", "drop-bg"}, {"text-secondary", "hero-a"}, {"text-secondary", "hero-b"},
	{"text-muted", "bg"}, {"text-muted", "bg-subtle"}, {"text-muted", "bg-card"},
	{"link", "bg"}, {"link", "bg-subtle"}, {"link", "bg-card"},
	{"on-primary", "primary"}, {"on-primary", "primary-hover"},
	{"badge-text", "badge-bg"},
	{"ok-text", "ok-bg"}, {"warn-text", "warn-bg"}, {"error-text", "error-bg"},
	{"brand-a", "hero-a"}, {"brand-a", "hero-b"}, {"brand-b", "hero-a"}, {"brand-b", "hero-b"},
}

// outlinePairs lists the colours that draw the edge of a control, or the
// focus ring, against the backgrounds they appear on. WCAG asks for a
// contrast of 3 there.
var outlinePairs = [][2]string{
	{"border-strong", "bg"}, {"border-strong", "bg-subtle"}, {"border-strong", "bg-card"},
	{"focus", "bg"}, {"focus", "bg-subtle"}, {"focus", "bg-card"}, {"focus", "hero-a"},
	{"primary", "bg"}, {"primary", "bg-subtle"}, {"primary", "bg-card"},
}

const (
	minTextContrast    = 4.5
	minOutlineContrast = 3.0
)

func tokenValue(name string, dark bool) string {
	for _, token := range colorTokens {
		if token.name == name {
			if dark {
				return token.dark
			}
			return token.light
		}
	}
	panic("site: unknown colour token " + name)
}

// themeCSS writes the colour definitions: the light theme by default, the
// dark theme when it is chosen explicitly, and the dark theme when the
// system prefers it and nothing was chosen.
func themeCSS() string {
	declarations := func(dark bool) string {
		var b strings.Builder
		scheme := "light"
		if dark {
			scheme = "dark"
		}
		fmt.Fprintf(&b, "color-scheme:%s;", scheme)
		for _, token := range colorTokens {
			value := token.light
			if dark {
				value = token.dark
			}
			fmt.Fprintf(&b, "--lu-%s:%s;", token.name, value)
		}
		return b.String()
	}
	return ":root{" + declarations(false) + "}\n" +
		":root[data-theme=\"dark\"]{" + declarations(true) + "}\n" +
		"@media (prefers-color-scheme:dark){:root:not([data-theme=\"light\"]){" + declarations(true) + "}}\n"
}

// luminance returns the relative luminance of an opaque #rrggbb colour, as
// WCAG 2 defines it.
func luminance(hex string) (float64, error) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, fmt.Errorf("colour %q is not of the form #rrggbb", hex)
	}
	var channels [3]float64
	for i := range channels {
		value, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return 0, fmt.Errorf("colour %q: %w", hex, err)
		}
		c := float64(value) / 255
		if c <= 0.04045 {
			channels[i] = c / 12.92
		} else {
			channels[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2], nil
}

// contrast returns the WCAG contrast ratio of two opaque colours, from 1
// (the same) to 21 (black on white).
func contrast(a, b string) (float64, error) {
	la, err := luminance(a)
	if err != nil {
		return 0, err
	}
	lb, err := luminance(b)
	if err != nil {
		return 0, err
	}
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05), nil
}
