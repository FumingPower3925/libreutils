// Package asciiart renders ASCII text banners in multiple built-in fonts,
// wraps text in Unicode or ASCII boxes with padding, alignment and titles,
// and converts indented outlines into directory trees.
//
// It uses only the Go standard library and mirrors the browser script in
// internal/tools/ascii-art/tool.js.
package asciiart

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits bound input size and padding for both native Go and browser callers.
const (
	MaxBannerLen = 200
	MaxBoxLines  = 500
	MaxTreeLines = 500
	MinPadding   = 0
	MaxPadding   = 6
	MaxVPadding  = 3
)

// Option describes one selectable value in a dropdown or preset group.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Fonts lists the built-in banner fonts.
func Fonts() []Option {
	return []Option{
		{ID: "standard", Label: "Standard / Block"},
		{ID: "slant", Label: "Slim / Slant"},
		{ID: "double", Label: "Double / Box"},
	}
}

// CommentStyles lists the optional source-code comment wrappers for banners.
func CommentStyles() []Option {
	return []Option{
		{ID: "none", Label: "None"},
		{ID: "slash", Label: "// Line comment"},
		{ID: "hash", Label: "# Hash comment"},
		{ID: "block", Label: "/* Block comment */"},
	}
}

// BoxStyles lists the supported Unicode and ASCII box border styles.
func BoxStyles() []Option {
	return []Option{
		{ID: "single", Label: "Single ┌─┐"},
		{ID: "double", Label: "Double ╔═╗"},
		{ID: "rounded", Label: "Rounded ╭─╮"},
		{ID: "heavy", Label: "Heavy ┏━┓"},
		{ID: "ascii", Label: "ASCII +-+"},
	}
}

// Alignments lists the text alignment modes inside a box.
func Alignments() []Option {
	return []Option{
		{ID: "left", Label: "Left"},
		{ID: "center", Label: "Center"},
		{ID: "right", Label: "Right"},
	}
}

// TreeStyles lists the branch connector styles for directory trees.
func TreeStyles() []Option {
	return []Option{
		{ID: "unicode", Label: "Unicode ├── / └──"},
		{ID: "ascii", Label: "ASCII |-- / \\--"},
	}
}

// BannerOptions configures Banner rendering.
type BannerOptions struct {
	Font    string `json:"font"`
	Comment string `json:"comment"`
}

// BannerResult holds a rendered banner along with line/width metrics and any
// diagnostic warning about unsupported non-ASCII characters.
type BannerResult struct {
	Output   string   `json:"output"`
	Lines    int      `json:"lines"`
	Width    int      `json:"width"`
	Replaced []string `json:"replaced"`
	Warning  string   `json:"warning"`
}

// RenderBanner renders text as multi-line ASCII art in the chosen font.
func RenderBanner(text string, opts BannerOptions) (BannerResult, error) {
	if opts.Font == "" {
		opts.Font = "standard"
	}
	if opts.Comment == "" {
		opts.Comment = "none"
	}
	switch opts.Font {
	case "standard", "slant", "double":
	default:
		return BannerResult{}, fmt.Errorf("unknown banner font %q", opts.Font)
	}
	switch opts.Comment {
	case "none", "slash", "hash", "block":
	default:
		return BannerResult{}, fmt.Errorf("unknown comment style %q", opts.Comment)
	}

	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if strings.TrimSpace(normalized) == "" {
		return BannerResult{}, errors.New("enter some text to render a banner")
	}
	if utf8.RuneCountInString(normalized) > MaxBannerLen {
		return BannerResult{}, fmt.Errorf("banner text exceeds the %d character limit", MaxBannerLen)
	}

	var replaced []string
	seenReplaced := map[rune]bool{}
	inputLines := strings.Split(normalized, "\n")
	var renderedBlocks []string

	for _, line := range inputLines {
		expanded := strings.ReplaceAll(line, "\t", "  ")
		if strings.TrimSpace(expanded) == "" {
			if len(renderedBlocks) > 0 {
				renderedBlocks = append(renderedBlocks, "")
			}
			continue
		}
		var glyphs []rune
		for _, r := range expanded {
			mapped := mapBannerRune(r)
			if mapped == 0 {
				if !seenReplaced[r] {
					seenReplaced[r] = true
					replaced = append(replaced, string(r))
				}
				mapped = '?'
			}
			glyphs = append(glyphs, mapped)
		}

		var blockLines []string
		switch opts.Font {
		case "standard":
			blockLines = renderStandardLine(glyphs)
		case "slant":
			blockLines = renderSlantLine(glyphs)
		case "double":
			blockLines = renderDoubleLine(glyphs)
		}
		renderedBlocks = append(renderedBlocks, strings.Join(blockLines, "\n"))
	}

	// Trim trailing blank blocks caused by trailing newlines.
	for len(renderedBlocks) > 0 && renderedBlocks[len(renderedBlocks)-1] == "" {
		renderedBlocks = renderedBlocks[:len(renderedBlocks)-1]
	}
	if len(renderedBlocks) == 0 {
		return BannerResult{}, errors.New("enter some text to render a banner")
	}

	raw := strings.Join(renderedBlocks, "\n\n")
	wrapped := wrapComment(raw, opts.Comment)
	outLines := strings.Split(wrapped, "\n")
	maxW := 0
	for _, l := range outLines {
		if w := utf8.RuneCountInString(l); w > maxW {
			maxW = w
		}
	}

	warning := ""
	if len(replaced) > 0 {
		noun := "character"
		if len(replaced) > 1 {
			noun = "characters"
		}
		warning = fmt.Sprintf("Replaced %d unsupported non-ASCII %s with \"?\" (%s).", len(replaced), noun, strings.Join(replaced, ", "))
	}

	return BannerResult{
		Output:   wrapped,
		Lines:    len(outLines),
		Width:    maxW,
		Replaced: replaced,
		Warning:  warning,
	}, nil
}

func mapBannerRune(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return r - ('a' - 'A')
	}
	if r >= 0x20 && r <= 0x7E {
		return r
	}
	return 0
}

func renderStandardLine(glyphs []rune) []string {
	var rows [5]strings.Builder
	for i, r := range glyphs {
		g := standardGlyphs[r]
		for row := range 5 {
			if i > 0 {
				rows[row].WriteByte(' ')
			}
			rows[row].WriteString(g[row])
		}
	}
	out := make([]string, 5)
	for row := range 5 {
		out[row] = strings.TrimRight(rows[row].String(), " ")
	}
	return out
}

func renderSlantLine(glyphs []rune) []string {
	var rows [5]strings.Builder
	for row := range 5 {
		rows[row].WriteString(strings.Repeat(" ", 4-row))
	}
	for i, r := range glyphs {
		g := slantGlyphs[r]
		for row := range 5 {
			if i > 0 {
				rows[row].WriteByte(' ')
			}
			rows[row].WriteString(g[row])
		}
	}
	out := make([]string, 5)
	for row := range 5 {
		out[row] = strings.TrimRight(rows[row].String(), " ")
	}
	return out
}

func renderDoubleLine(glyphs []rune) []string {
	// Build a unified 5-row boolean bitmap with 2-column spacing between glyphs
	// so every character's right-hand shadow has room to breathe cleanly.
	var grid [5][]bool
	for i, r := range glyphs {
		g := standardGlyphs[r]
		if i > 0 {
			for row := range 5 {
				grid[row] = append(grid[row], false, false)
			}
		}
		for row := range 5 {
			for col := range len(g[row]) {
				grid[row] = append(grid[row], g[row][col] == '#')
			}
		}
	}
	width := len(grid[0])
	lit := func(r, c int) bool {
		return r >= 0 && r < 5 && c >= 0 && c < width && grid[r][c]
	}

	out := make([]string, 6)
	for r := range 6 {
		var b strings.Builder
		for c := range width + 1 {
			if lit(r, c) {
				b.WriteRune('█')
				continue
			}
			left := lit(r, c-1)
			up := lit(r-1, c)
			upLeft := lit(r-1, c-1)
			switch {
			case left && up:
				b.WriteRune('╔')
			case left && !upLeft:
				b.WriteRune('╗')
			case left && upLeft:
				b.WriteRune('║')
			case up && !upLeft:
				b.WriteRune('╚')
			case up && upLeft:
				b.WriteRune('═')
			case upLeft:
				b.WriteRune('╝')
			default:
				b.WriteByte(' ')
			}
		}
		out[r] = strings.TrimRight(b.String(), " ")
	}
	return out
}

func wrapComment(text, style string) string {
	lines := strings.Split(text, "\n")
	switch style {
	case "none":
		return text
	case "slash":
		out := make([]string, len(lines))
		for i, l := range lines {
			if l == "" {
				out[i] = "//"
			} else {
				out[i] = "// " + l
			}
		}
		return strings.Join(out, "\n")
	case "hash":
		out := make([]string, len(lines))
		for i, l := range lines {
			if l == "" {
				out[i] = "#"
			} else {
				out[i] = "# " + l
			}
		}
		return strings.Join(out, "\n")
	case "block":
		out := make([]string, 0, len(lines)+2)
		out = append(out, "/*")
		for _, l := range lines {
			// Neutralize accidental block-comment terminators inside art.
			safe := strings.ReplaceAll(l, "*/", "* /")
			if safe == "" {
				out = append(out, " *")
			} else {
				out = append(out, " * "+safe)
			}
		}
		out = append(out, " */")
		return strings.Join(out, "\n")
	default:
		return text
	}
}

// --- Box Drawing -------------------------------------------------------------

type boxChars struct {
	tl, t, tr string
	l, r      string
	bl, b, br string
}

var boxCharset = map[string]boxChars{
	"single":  {tl: "┌", t: "─", tr: "┐", l: "│", r: "│", bl: "└", b: "─", br: "┘"},
	"double":  {tl: "╔", t: "═", tr: "╗", l: "║", r: "║", bl: "╚", b: "═", br: "╝"},
	"rounded": {tl: "╭", t: "─", tr: "╮", l: "│", r: "│", bl: "╰", b: "─", br: "╯"},
	"heavy":   {tl: "┏", t: "━", tr: "┓", l: "┃", r: "┃", bl: "┗", b: "━", br: "┛"},
	"ascii":   {tl: "+", t: "-", tr: "+", l: "|", r: "|", bl: "+", b: "-", br: "+"},
}

// BoxOptions configures Box Drawing rendering.
type BoxOptions struct {
	Style    string `json:"style"`
	Padding  int    `json:"padding"`
	VPadding int    `json:"vPadding"`
	Align    string `json:"align"`
	Title    string `json:"title"`
}

// BoxResult holds a rendered box along with line and column counts.
type BoxResult struct {
	Output string `json:"output"`
	Lines  int    `json:"lines"`
	Width  int    `json:"width"`
}

// RenderBox wraps multi-line text inside a Unicode or ASCII box.
func RenderBox(text string, opts BoxOptions) (BoxResult, error) {
	if opts.Style == "" {
		opts.Style = "single"
	}
	if opts.Align == "" {
		opts.Align = "left"
	}
	chars, ok := boxCharset[opts.Style]
	if !ok {
		return BoxResult{}, fmt.Errorf("unknown box style %q", opts.Style)
	}
	switch opts.Align {
	case "left", "center", "right":
	default:
		return BoxResult{}, fmt.Errorf("unknown alignment %q", opts.Align)
	}
	if opts.Padding < MinPadding || opts.Padding > MaxPadding {
		return BoxResult{}, fmt.Errorf("horizontal padding must be between %d and %d", MinPadding, MaxPadding)
	}
	if opts.VPadding < 0 || opts.VPadding > MaxVPadding {
		return BoxResult{}, fmt.Errorf("vertical padding must be between 0 and %d", MaxVPadding)
	}

	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if strings.TrimSpace(normalized) == "" {
		return BoxResult{}, errors.New("enter text to wrap in a box")
	}

	rawLines := strings.Split(normalized, "\n")
	if len(rawLines) > MaxBoxLines {
		return BoxResult{}, fmt.Errorf("box input exceeds the %d line limit", MaxBoxLines)
	}

	contentLines := make([]string, len(rawLines))
	maxContent := 0
	for i, line := range rawLines {
		expanded := strings.ReplaceAll(line, "\t", "  ")
		contentLines[i] = expanded
		if w := utf8.RuneCountInString(expanded); w > maxContent {
			maxContent = w
		}
	}

	innerWidth := maxContent + 2*opts.Padding
	title := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(opts.Title, "\r", " "), "\n", " "))
	if title != "" {
		// Top border format: tl + t + " " + title + " " + t... + tr
		minForTitle := utf8.RuneCountInString(title) + 4
		if innerWidth < minForTitle {
			innerWidth = minForTitle
		}
	}

	var topBorder string
	if title == "" {
		topBorder = chars.tl + strings.Repeat(chars.t, innerWidth) + chars.tr
	} else {
		titleRunes := utf8.RuneCountInString(title)
		rest := innerWidth - titleRunes - 3
		topBorder = chars.tl + chars.t + " " + title + " " + strings.Repeat(chars.t, rest) + chars.tr
	}
	bottomBorder := chars.bl + strings.Repeat(chars.b, innerWidth) + chars.br
	emptyRow := chars.l + strings.Repeat(" ", innerWidth) + chars.r

	outLines := make([]string, 0, len(contentLines)+2+2*opts.VPadding)
	outLines = append(outLines, topBorder)
	for range opts.VPadding {
		outLines = append(outLines, emptyRow)
	}

	usableWidth := innerWidth - 2*opts.Padding
	padSide := strings.Repeat(" ", opts.Padding)
	for _, line := range contentLines {
		lineW := utf8.RuneCountInString(line)
		gap := usableWidth - lineW
		var aligned string
		switch opts.Align {
		case "center":
			leftGap := gap / 2
			rightGap := gap - leftGap
			aligned = strings.Repeat(" ", leftGap) + line + strings.Repeat(" ", rightGap)
		case "right":
			aligned = strings.Repeat(" ", gap) + line
		default:
			aligned = line + strings.Repeat(" ", gap)
		}
		outLines = append(outLines, chars.l+padSide+aligned+padSide+chars.r)
	}

	for range opts.VPadding {
		outLines = append(outLines, emptyRow)
	}
	outLines = append(outLines, bottomBorder)

	return BoxResult{
		Output: strings.Join(outLines, "\n"),
		Lines:  len(outLines),
		Width:  innerWidth + 2,
	}, nil
}

// --- Indented Text -> Directory Tree -----------------------------------------

// TreeOptions configures Directory Tree conversion.
type TreeOptions struct {
	Style string `json:"style"`
}

// TreeResult holds a rendered directory tree and its structure metrics.
type TreeResult struct {
	Output  string `json:"output"`
	Nodes   int    `json:"nodes"`
	Depth   int    `json:"depth"`
	Warning string `json:"warning"`
}

type treeNode struct {
	label    string
	children []*treeNode
}

// RenderTree converts indented text lines into a Unicode or ASCII directory tree.
func RenderTree(text string, opts TreeOptions) (TreeResult, error) {
	if opts.Style == "" {
		opts.Style = "unicode"
	}
	var branchMid, branchLast, pipeVert, pipeEmpty string
	switch opts.Style {
	case "unicode":
		branchMid = "├── "
		branchLast = "└── "
		pipeVert = "│   "
		pipeEmpty = "    "
	case "ascii":
		branchMid = "|-- "
		branchLast = "\\-- "
		pipeVert = "|   "
		pipeEmpty = "    "
	default:
		return TreeResult{}, fmt.Errorf("unknown tree style %q", opts.Style)
	}

	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	rawLines := strings.Split(normalized, "\n")

	type item struct {
		indent int
		label  string
	}
	var items []item
	for _, raw := range rawLines {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		indent := measureIndent(raw)
		items = append(items, item{indent: indent, label: strings.TrimSpace(raw)})
	}
	if len(items) == 0 {
		return TreeResult{}, errors.New("enter indented lines to build a directory tree")
	}
	if len(items) > MaxTreeLines {
		return TreeResult{}, fmt.Errorf("tree input exceeds the %d line limit", MaxTreeLines)
	}

	type stackFrame struct {
		indent int
		node   *treeNode
	}

	roots := []*treeNode{}
	stack := []stackFrame{}
	warning := ""
	maxDepth := 1

	for _, it := range items {
		node := &treeNode{label: it.label}
		for len(stack) > 0 && it.indent <= stack[len(stack)-1].indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			if it.indent > 0 && len(roots) == 0 && warning == "" {
				warning = "First line was indented; treated as root level."
			}
			roots = append(roots, node)
		} else {
			parent := stack[len(stack)-1].node
			parent.children = append(parent.children, node)
		}
		stack = append(stack, stackFrame{indent: it.indent, node: node})
		if len(stack) > maxDepth {
			maxDepth = len(stack)
		}
	}

	var lines []string
	var walk func(nodes []*treeNode, prefix string, isRoot bool)
	walk = func(nodes []*treeNode, prefix string, isRoot bool) {
		for i, n := range nodes {
			last := i == len(nodes)-1
			if isRoot && len(roots) == 1 {
				lines = append(lines, n.label)
				walk(n.children, "", false)
				continue
			}
			if last {
				lines = append(lines, prefix+branchLast+n.label)
				walk(n.children, prefix+pipeEmpty, false)
			} else {
				lines = append(lines, prefix+branchMid+n.label)
				walk(n.children, prefix+pipeVert, false)
			}
		}
	}
	walk(roots, "", true)

	return TreeResult{
		Output:  strings.Join(lines, "\n"),
		Nodes:   len(items),
		Depth:   maxDepth,
		Warning: warning,
	}, nil
}

func measureIndent(line string) int {
	cols := 0
	for _, r := range line {
		switch r {
		case ' ':
			cols++
		case '\t':
			cols += 2
		default:
			return cols
		}
	}
	return cols
}
