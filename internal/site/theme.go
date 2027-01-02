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
	// itself sits on the canvas, and panels on the recessed card surface.
	{"bg", "#e1e2e7", "#1a1b26"},
	{"canvas", "#e1e2e7", "#1a1b26"},
	{"bg-card", "#d5d6db", "#16161e"},
	{"bg-subtle", "#d5d6db", "#16161e"},
	{"bg-hover", "#c4c8da", "#24283b"},
	{"text", "#2b3048", "#c0caf5"},
	{"text-secondary", "#313d75", "#a9b1d6"},
	{"text-muted", "#445287", "#8b94bd"},
	// Decoration only: rules, separators and the dotted frame of a drop
	// bar. It never carries text, so it is not held to the text contrast.
	{"dim", "#6172b0", "#565f89"},
	// Hairlines divide; they are decoration and carry no meaning alone.
	{"border", "#a8aecb", "#3b4261"},
	// The edge of a control, which has to be seen to be used.
	{"border-strong", "#6c76a7", "#5b6591"},
	{"link", "#1549a0", "#7aa2f7"},
	{"focus", "#1549a0", "#7aa2f7"},
	// The one signal colour: primary actions, the active marker, focus.
	{"primary", "#2a76e0", "#7aa2f7"},
	{"primary-hover", "#4c90ee", "#9ab8ff"},
	{"on-primary", "#05070f", "#1a1b26"},
	{"accent-bg", "#d3d9ef", "#24283b"},
	{"ok-bg", "#cfdcc0", "#1f2b22"},
	{"ok-text", "#455b2c", "#9ece6a"},
	{"warn-bg", "#e3d5ba", "#2d2718"},
	{"warn-text", "#68502e", "#e0af68"},
	{"error-bg", "#ebc9d0", "#2f1c26"},
	{"error-text", "#aa0837", "#f7768e"},
	// Intra-line diff highlight washes: distinct from line backgrounds while
	// preserving full body-text contrast in both themes.
	{"diff-add-mark", "#bfd8a8", "#26402f"},
	{"diff-del-mark", "#efb5c0", "#4a2431"},
	// Alternating regex match highlight washes: distinct for adjacent matches
	// while preserving full body-text contrast in both themes.
	{"rx-match-a", "#ebd3a6", "#4a3a1f"},
	{"rx-match-b", "#b7cbf3", "#26354f"},
	// Transparent overlays: the update notice's shadow and modal dialog backdrop.
	{"shadow", "#2b30481a", "#00000080"},
	{"backdrop", "#2b304873", "#0b0c12cc"},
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
	// The statusline and the tool list of the shell.
	{"text", "border"}, {"canvas", "ok-text"}, {"warn-text", "canvas"}, {"warn-text", "bg-hover"},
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
