package loremgen

import (
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"
)

// SizePreset describes one common placeholder image dimension preset.
type SizePreset struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// ColorPreset describes a curated background/foreground color pair.
type ColorPreset struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Background string `json:"background"`
	Foreground string `json:"foreground"`
}

// SizePresets returns common placeholder dimensions.
func SizePresets() []SizePreset {
	return []SizePreset{
		{ID: "og", Label: "1200×630 OG", Width: 1200, Height: 630},
		{ID: "classic", Label: "800×600", Width: 800, Height: 600},
		{ID: "square", Label: "400×400", Width: 400, Height: 400},
		{ID: "hd", Label: "1920×1080 HD", Width: 1920, Height: 1080},
		{ID: "card", Label: "640×360 Card", Width: 640, Height: 360},
	}
}

// ColorPresets returns curated high-contrast background/foreground pairs.
func ColorPresets() []ColorPreset {
	return []ColorPreset{
		{ID: "slate", Label: "Slate", Background: "#334155", Foreground: "#f8fafc"},
		{ID: "paper", Label: "Paper", Background: "#efeee8", Foreground: "#141517"},
		{ID: "midnight", Label: "Midnight", Background: "#0f172a", Foreground: "#e2e8f0"},
		{ID: "signal", Label: "Signal", Background: "#c84326", Foreground: "#ffffff"},
		{ID: "forest", Label: "Forest", Background: "#14532d", Foreground: "#f0fdf4"},
		{ID: "ocean", Label: "Ocean", Background: "#0c4a6e", Foreground: "#e0f2fe"},
		{ID: "sand", Label: "Sand", Background: "#fef3c7", Foreground: "#78350f"},
	}
}

// SVGOptions configures offline placeholder SVG generation.
type SVGOptions struct {
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Label      string `json:"label"`
	Background string `json:"background"`
	Foreground string `json:"foreground"`
	Guides     bool   `json:"guides"`
}

// SVGResult holds the generated SVG markup, its base64 Data URI and metadata.
type SVGResult struct {
	SVG     string `json:"svg"`
	DataURI string `json:"dataUri"`
	Label   string `json:"label"`
	Bytes   int    `json:"bytes"`
}

// GenerateSVG builds a standalone, zero-inline-style SVG placeholder image.
func GenerateSVG(opts SVGOptions) (SVGResult, error) {
	if opts.Width < MinDim || opts.Width > MaxDim {
		return SVGResult{}, fmt.Errorf("width must be between %d and %d pixels", MinDim, MaxDim)
	}
	if opts.Height < MinDim || opts.Height > MaxDim {
		return SVGResult{}, fmt.Errorf("height must be between %d and %d pixels", MinDim, MaxDim)
	}

	bg := strings.ToLower(strings.TrimSpace(opts.Background))
	if bg == "" {
		bg = "#334155"
	}
	fg := strings.ToLower(strings.TrimSpace(opts.Foreground))
	if fg == "" {
		fg = "#f8fafc"
	}
	if !isHexColor(bg) {
		return SVGResult{}, fmt.Errorf("background color %q must be a 6-digit hex color like #334155", opts.Background)
	}
	if !isHexColor(fg) {
		return SVGResult{}, fmt.Errorf("foreground color %q must be a 6-digit hex color like #f8fafc", opts.Foreground)
	}

	label := strings.TrimSpace(opts.Label)
	if label == "" {
		label = fmt.Sprintf("%d × %d", opts.Width, opts.Height)
	}

	// Scale typography cleanly so text stays legible inside the frame.
	minSide := min(opts.Width, opts.Height)
	fontSize := max(12, min(minSide/6, 96))
	labelRunes := utf8.RuneCountInString(label)
	if labelRunes > 0 {
		// Fit text inside ~84% of canvas width (approximate 0.62em char width).
		maxByWidth := (opts.Width * 84) / (labelRunes * 62)
		if maxByWidth < fontSize {
			fontSize = max(10, maxByWidth)
		}
	}

	escLabel := escapeXML(label)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		opts.Width, opts.Height, opts.Width, opts.Height, escLabel)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" fill="%s"/>`, bg)

	if opts.Guides {
		strokeW := max(1, minSide/240)
		inset := max(4, minSide/24)
		innerW := opts.Width - 2*inset
		innerH := opts.Height - 2*inset
		if innerW > 0 && innerH > 0 {
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="none" stroke="%s" stroke-opacity="0.24" stroke-width="%d"/>`,
				inset, inset, innerW, innerH, fg, strokeW)
			fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-opacity="0.14" stroke-width="%d"/>`,
				inset, inset, inset+innerW, inset+innerH, fg, strokeW)
			fmt.Fprintf(&b, `<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-opacity="0.14" stroke-width="%d"/>`,
				inset+innerW, inset, inset, inset+innerH, fg, strokeW)
		}
	}

	fmt.Fprintf(&b, `<text x="50%%" y="50%%" fill="%s" font-family="ui-monospace, SFMono-Regular, Menlo, Consolas, monospace" font-size="%d" font-weight="600" text-anchor="middle" dominant-baseline="central">%s</text>`,
		fg, fontSize, escLabel)
	b.WriteString(`</svg>`)

	svg := b.String()
	uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))

	return SVGResult{
		SVG:     svg,
		DataURI: uri,
		Label:   label,
		Bytes:   len(svg),
	}, nil
}

func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func escapeXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "'", "&#39;")
	return s
}
