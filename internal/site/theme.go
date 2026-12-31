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
	// Fields: the well of a text input, a select or a text area. The page
	// itself sits on the warmer canvas, and panels on the card surface.
	{"bg", "#ffffff", "#121214"},
	{"canvas", "#f6f5f0", "#101113"},
	{"bg-card", "#fdfdfb", "#17191c"},
	{"bg-subtle", "#efeee8", "#1e2126"},
	{"bg-hover", "#e7e5de", "#262a30"},
	{"text", "#141517", "#eceae4"},
	{"text-secondary", "#45474d", "#bdbbb4"},
	{"text-muted", "#5c5e64", "#9d9b94"},
	// Hairlines divide; they are decoration and carry no meaning alone.
	{"border", "#dcdad2", "#2b2e34"},
	// The edge of a control, which has to be seen to be used.
	{"border-strong", "#7b7d83", "#73767d"},
	{"link", "#a8391f", "#ff9474"},
	{"focus", "#c84326", "#ff7f5c"},
	// The one signal colour: primary actions, the active marker, focus.
	{"primary", "#c84326", "#f2734d"},
	{"primary-hover", "#a8391f", "#ff9474"},
	{"on-primary", "#ffffff", "#141517"},
	{"accent-bg", "#f9ebe5", "#2b1913"},
	{"ok-bg", "#e5efe6", "#13251a"},
	{"ok-text", "#1d5e33", "#86d49f"},
	{"warn-bg", "#f8ecd2", "#2c2310"},
	{"warn-text", "#7d4207", "#efc066"},
	{"error-bg", "#f8e4e0", "#2f1614"},
	{"error-text", "#a0241b", "#ff9d90"},
	// Intra-line diff highlight washes: distinct from line backgrounds while
	// preserving full body-text contrast in both themes.
	{"diff-add-mark", "#bce0c2", "#1e462d"},
	{"diff-del-mark", "#f0bfb7", "#572320"},
	// Alternating regex match highlight washes: distinct for adjacent matches
	// while preserving full body-text contrast in both themes.
	{"rx-match-a", "#f5d4c5", "#5a2a1a"},
	{"rx-match-b", "#c5ddf2", "#1c3b57"},
	// Transparent overlays: the update notice's shadow and modal dialog backdrop.
	{"shadow", "#1415171a", "#00000080"},
	{"backdrop", "#14151773", "#000000b8"},
}

// textPairs lists every combination of text colour and background the style
// sheet uses. Each must reach the WCAG AA contrast for body text in both
// themes.
var textPairs = [][2]string{
	{"text", "bg"}, {"text", "canvas"}, {"text", "bg-subtle"}, {"text", "bg-card"}, {"text", "bg-hover"}, {"text", "accent-bg"},
	{"canvas", "text"}, {"bg-card", "text"},
	{"text-secondary", "bg"}, {"text-secondary", "canvas"}, {"text-secondary", "bg-subtle"}, {"text-secondary", "bg-card"},
	{"text-secondary", "bg-hover"}, {"text-secondary", "accent-bg"},
	{"text-muted", "bg"}, {"text-muted", "canvas"}, {"text-muted", "bg-subtle"}, {"text-muted", "bg-card"}, {"text-muted", "bg-hover"},
	{"link", "bg"}, {"link", "canvas"}, {"link", "bg-subtle"}, {"link", "bg-card"}, {"link", "bg-hover"}, {"link", "accent-bg"},
	{"on-primary", "primary"}, {"on-primary", "primary-hover"},
	{"text", "ok-bg"}, {"text-muted", "ok-bg"}, {"warn-text", "ok-bg"}, {"ok-text", "ok-bg"}, {"warn-text", "warn-bg"}, {"error-text", "error-bg"},
	{"text", "error-bg"}, {"text-muted", "error-bg"},
	{"text", "diff-add-mark"}, {"text", "diff-del-mark"},
	{"text", "rx-match-a"}, {"text", "rx-match-b"},
	{"ok-text", "bg-card"}, {"warn-text", "bg-card"}, {"error-text", "bg-card"},
}

// outlinePairs lists the colours that draw the edge of a control, or the
// focus ring, against the backgrounds they appear on. WCAG asks for a
// contrast of 3 there.
var outlinePairs = [][2]string{
	{"border-strong", "bg"}, {"border-strong", "canvas"}, {"border-strong", "bg-subtle"}, {"border-strong", "bg-card"},
	{"focus", "bg"}, {"focus", "canvas"}, {"focus", "bg-subtle"}, {"focus", "bg-card"}, {"focus", "accent-bg"},
	{"primary", "bg"}, {"primary", "canvas"}, {"primary", "bg-subtle"}, {"primary", "bg-card"}, {"primary", "accent-bg"},
	{"text", "bg-card"},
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
