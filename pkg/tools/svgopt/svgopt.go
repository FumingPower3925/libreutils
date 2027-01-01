// Package svgopt provides a safe, pure-Go XML/SVG optimizer and color
// extractor/remapper with zero external dependencies.
package svgopt

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	// MaxInputBytes caps the SVG input accepted by Optimize and ExtractColors.
	MaxInputBytes = 5 << 20
	maxNestDepth  = 256
)

// Options controls which optimization and recoloring passes run.
type Options struct {
	RemoveXMLDecl         bool              `json:"removeXMLDecl"`
	RemoveComments        bool              `json:"removeComments"`
	RemoveMetadata        bool              `json:"removeMetadata"`
	RemoveEmptyContainers bool              `json:"removeEmptyContainers"`
	CollapseWhitespace    bool              `json:"collapseWhitespace"`
	RemoveDimensions      bool              `json:"removeDimensions"`
	Precision             int               `json:"precision"` // -1 disables decimal trimming; 0..6 trims decimals
	RecolorMap            map[string]string `json:"recolorMap,omitempty"`
	UseCurrentColor       bool              `json:"useCurrentColor"`
}

// DefaultOptions returns the standard safe optimization defaults.
func DefaultOptions() Options {
	return Options{
		RemoveXMLDecl:         true,
		RemoveComments:        true,
		RemoveMetadata:        true,
		RemoveEmptyContainers: true,
		CollapseWhitespace:    true,
		RemoveDimensions:      false,
		Precision:             2,
	}
}

// Result holds the optimized SVG markup and savings statistics.
type Result struct {
	Output       string   `json:"output"`
	BeforeBytes  int      `json:"beforeBytes"`
	AfterBytes   int      `json:"afterBytes"`
	SavedBytes   int      `json:"savedBytes"`
	SavedPercent float64  `json:"savedPercent"`
	Colors       []string `json:"colors"`
}

type nodeKind int

const (
	kindElement nodeKind = iota
	kindText
	kindComment
	kindPI
	kindCDATA
)

type attr struct {
	name  string
	value string
}

type xmlNode struct {
	kind     nodeKind
	name     string
	attrs    []attr
	text     string
	children []*xmlNode
}

// Optimize parses, validates, optimizes, and optionally recolors an SVG document.
func Optimize(input string, opts Options) (Result, error) {
	if len(input) > MaxInputBytes {
		return Result{}, fmt.Errorf("SVG exceeds maximum size of %d bytes", MaxInputBytes)
	}
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return Result{}, errors.New("SVG input is empty")
	}
	doc, root, err := parseSVG(input)
	if err != nil {
		return Result{}, err
	}

	colors := collectColors(root)

	if opts.RemoveMetadata {
		stripMetadata(root)
	}
	if opts.Precision >= 0 {
		prec := min(opts.Precision, 6)
		trimNumbers(root, prec)
	}
	if opts.RemoveDimensions {
		removeRootDimensions(root)
	}
	if opts.UseCurrentColor || len(opts.RecolorMap) > 0 {
		applyRecolor(root, opts.RecolorMap, opts.UseCurrentColor)
	}
	if opts.RemoveEmptyContainers {
		pruneEmptyContainers(root)
	}

	var b strings.Builder
	for _, n := range doc {
		writeNode(&b, n, opts, true)
	}
	out := strings.TrimSpace(b.String())
	before := len(input)
	after := len(out)
	saved := before - after
	pct := 0.0
	if before > 0 {
		pct = math.Round(float64(saved)/float64(before)*1000) / 10
	}
	return Result{
		Output:       out,
		BeforeBytes:  before,
		AfterBytes:   after,
		SavedBytes:   saved,
		SavedPercent: pct,
		Colors:       colors,
	}, nil
}

// ExtractColors validates an SVG document and returns the sorted unique colors
// found in fill, stroke, and stop-color attributes.
func ExtractColors(input string) ([]string, error) {
	if len(input) > MaxInputBytes {
		return nil, fmt.Errorf("SVG exceeds maximum size of %d bytes", MaxInputBytes)
	}
	if strings.TrimSpace(input) == "" {
		return nil, errors.New("SVG input is empty")
	}
	_, root, err := parseSVG(input)
	if err != nil {
		return nil, err
	}
	return collectColors(root), nil
}

func parseSVG(input string) ([]*xmlNode, *xmlNode, error) {
	p := parser{src: input}
	nodes, err := p.parseNodes(0, "")
	if err != nil {
		return nil, nil, err
	}
	var root *xmlNode
	elemCount := 0
	for _, n := range nodes {
		if n.kind == kindElement {
			elemCount++
			root = n
		}
	}
	if elemCount == 0 || root == nil {
		return nil, nil, errors.New("no root <svg> element found")
	}
	if elemCount > 1 {
		return nil, nil, errors.New("SVG document must have a single root element")
	}
	local := localName(root.name)
	if !strings.EqualFold(local, "svg") {
		return nil, nil, fmt.Errorf("root element is <%s>, expected <svg>", root.name)
	}
	return nodes, root, nil
}

func localName(name string) string {
	if _, after, ok := strings.Cut(name, ":"); ok {
		return after
	}
	return name
}

type parser struct {
	src string
	pos int
}

func (p *parser) parseNodes(depth int, parentTag string) ([]*xmlNode, error) {
	if depth > maxNestDepth {
		return nil, errors.New("SVG nesting depth exceeds limit")
	}
	var nodes []*xmlNode
	for p.pos < len(p.src) {
		lt := strings.IndexByte(p.src[p.pos:], '<')
		if lt < 0 {
			text := p.src[p.pos:]
			p.pos = len(p.src)
			if parentTag == "" && strings.TrimSpace(text) != "" {
				return nil, errors.New("unexpected text outside root <svg> element")
			}
			if text != "" {
				nodes = append(nodes, &xmlNode{kind: kindText, text: text})
			}
			break
		}
		if lt > 0 {
			text := p.src[p.pos : p.pos+lt]
			p.pos += lt
			if parentTag == "" && strings.TrimSpace(text) != "" {
				return nil, errors.New("unexpected text outside root <svg> element")
			}
			nodes = append(nodes, &xmlNode{kind: kindText, text: text})
		}

		rem := p.src[p.pos:]
		switch {
		case strings.HasPrefix(rem, "<!--"):
			end := strings.Index(rem[4:], "-->")
			if end < 0 {
				return nil, errors.New("unclosed XML comment")
			}
			comment := rem[:4+end+3]
			p.pos += len(comment)
			nodes = append(nodes, &xmlNode{kind: kindComment, text: comment})
		case strings.HasPrefix(rem, "<![CDATA["):
			end := strings.Index(rem[9:], "]]>")
			if end < 0 {
				return nil, errors.New("unclosed CDATA section")
			}
			cdata := rem[:9+end+3]
			p.pos += len(cdata)
			nodes = append(nodes, &xmlNode{kind: kindCDATA, text: cdata})
		case strings.HasPrefix(rem, "<?"):
			end := strings.Index(rem[2:], "?>")
			if end < 0 {
				return nil, errors.New("unclosed XML processing instruction")
			}
			pi := rem[:2+end+2]
			p.pos += len(pi)
			nodes = append(nodes, &xmlNode{kind: kindPI, text: pi})
		case strings.HasPrefix(rem, "<!DOCTYPE") || strings.HasPrefix(rem, "<!doctype"):
			end := findDoctypeEnd(rem)
			if end < 0 {
				return nil, errors.New("unclosed DOCTYPE declaration")
			}
			p.pos += end + 1
		case strings.HasPrefix(rem, "</"):
			p.pos += 2
			endName, err := p.readName()
			if err != nil {
				return nil, errors.New("invalid closing tag name")
			}
			p.skipSpace()
			if p.pos >= len(p.src) || p.src[p.pos] != '>' {
				return nil, fmt.Errorf("malformed closing tag </%s>", endName)
			}
			p.pos++
			if parentTag == "" {
				return nil, fmt.Errorf("unexpected closing tag </%s>", endName)
			}
			if endName != parentTag {
				return nil, fmt.Errorf("mismatched closing tag </%s> for <%s>", endName, parentTag)
			}
			return nodes, nil
		default:
			elem, err := p.parseElement(depth)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, elem)
		}
	}
	if parentTag != "" {
		return nil, fmt.Errorf("unclosed tag <%s>", parentTag)
	}
	return nodes, nil
}

func findDoctypeEnd(s string) int {
	inBracket := false
	var quote byte
	for i := range len(s) {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '[':
			inBracket = true
		case ']':
			inBracket = false
		case '>':
			if !inBracket {
				return i
			}
		}
	}
	return -1
}

func (p *parser) parseElement(depth int) (*xmlNode, error) {
	p.pos++ // skip '<'
	name, err := p.readName()
	if err != nil {
		return nil, errors.New("invalid XML tag name")
	}
	var attrs []attr
	seen := map[string]bool{}
	selfClosing := false
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("unclosed start tag <%s>", name)
		}
		if strings.HasPrefix(p.src[p.pos:], "/>") {
			p.pos += 2
			selfClosing = true
			break
		}
		if p.src[p.pos] == '>' {
			p.pos++
			break
		}
		aName, err := p.readName()
		if err != nil {
			return nil, fmt.Errorf("invalid attribute in <%s>", name)
		}
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != '=' {
			return nil, fmt.Errorf("missing '=' after attribute %q in <%s>", aName, name)
		}
		p.pos++
		p.skipSpace()
		if p.pos >= len(p.src) || (p.src[p.pos] != '"' && p.src[p.pos] != '\'') {
			return nil, fmt.Errorf("attribute %q in <%s> must be quoted", aName, name)
		}
		quote := p.src[p.pos]
		p.pos++
		start := p.pos
		for p.pos < len(p.src) && p.src[p.pos] != quote {
			p.pos++
		}
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("unclosed quote for attribute %q in <%s>", aName, name)
		}
		val := p.src[start:p.pos]
		p.pos++
		if !seen[aName] {
			seen[aName] = true
			attrs = append(attrs, attr{name: aName, value: val})
		}
	}

	elem := &xmlNode{kind: kindElement, name: name, attrs: attrs}
	if !selfClosing {
		children, err := p.parseNodes(depth+1, name)
		if err != nil {
			return nil, err
		}
		elem.children = children
	}
	return elem, nil
}

func (p *parser) skipSpace() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\r', '\n':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) readName() (string, error) {
	start := p.pos
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9' && p.pos > start) ||
			ch == '_' || ch == '-' || ch == ':' || ch == '.' {
			p.pos++
		} else {
			break
		}
	}
	if p.pos == start {
		return "", errors.New("empty name")
	}
	return p.src[start:p.pos], nil
}

var editorPrefixes = []string{"inkscape:", "sodipodi:", "sketch:", "figma:", "i:", "dc:", "cc:", "rdf:", "illustrator:"}
var editorXMLNS = map[string]bool{
	"xmlns:inkscape": true, "xmlns:sodipodi": true, "xmlns:sketch": true,
	"xmlns:dc": true, "xmlns:cc": true, "xmlns:rdf": true, "xmlns:i": true,
	"xmlns:figma": true, "xmlns:illustrator": true,
}

func isEditorName(name string) bool {
	lower := strings.ToLower(name)
	for _, pref := range editorPrefixes {
		if strings.HasPrefix(lower, pref) {
			return true
		}
	}
	return false
}

func stripMetadata(n *xmlNode) {
	if n.kind != kindElement {
		return
	}
	filteredAttrs := n.attrs[:0]
	for _, a := range n.attrs {
		lower := strings.ToLower(a.name)
		if isEditorName(lower) || editorXMLNS[lower] || lower == "data-name" || lower == "xml:space" {
			continue
		}
		filteredAttrs = append(filteredAttrs, a)
	}
	n.attrs = filteredAttrs

	filteredChildren := n.children[:0]
	for _, c := range n.children {
		if c.kind == kindElement {
			lower := strings.ToLower(c.name)
			if lower == "metadata" || isEditorName(lower) {
				continue
			}
			stripMetadata(c)
		}
		filteredChildren = append(filteredChildren, c)
	}
	n.children = filteredChildren
}

var numericAttrs = map[string]bool{
	"x": true, "y": true, "x1": true, "y1": true, "x2": true, "y2": true,
	"cx": true, "cy": true, "r": true, "rx": true, "ry": true,
	"width": true, "height": true, "stroke-width": true, "stroke-miterlimit": true,
	"opacity": true, "fill-opacity": true, "stroke-opacity": true,
	"viewbox": true, "points": true, "d": true, "transform": true,
}

func trimNumbers(n *xmlNode, prec int) {
	if n.kind != kindElement {
		return
	}
	for i := range n.attrs {
		if numericAttrs[strings.ToLower(n.attrs[i].name)] {
			n.attrs[i].value = trimDecimalsInString(n.attrs[i].value, prec)
		}
	}
	for _, c := range n.children {
		trimNumbers(c, prec)
	}
}

func trimDecimalsInString(s string, prec int) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		ch := s[i]
		isSign := (ch == '-' || ch == '+') && i+1 < len(s) && (isDigit(s[i+1]) || s[i+1] == '.')
		if isDigit(ch) || isSign || (ch == '.' && i+1 < len(s) && isDigit(s[i+1])) {
			start := i
			if ch == '-' || ch == '+' {
				i++
			}
			for i < len(s) && isDigit(s[i]) {
				i++
			}
			hasDot := false
			if i < len(s) && s[i] == '.' {
				hasDot = true
				i++
				for i < len(s) && isDigit(s[i]) {
					i++
				}
			}
			hasExp := false
			if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
				j := i + 1
				if j < len(s) && (s[j] == '+' || s[j] == '-') {
					j++
				}
				if j < len(s) && isDigit(s[j]) {
					hasExp = true
					i = j
					for i < len(s) && isDigit(s[i]) {
						i++
					}
				}
			}
			tok := s[start:i]
			if hasDot && !hasExp {
				v, err := strconv.ParseFloat(tok, 64)
				if err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
					b.WriteString(formatFixedTrimmed(v, prec))
					continue
				}
			}
			b.WriteString(tok)
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func formatFixedTrimmed(v float64, prec int) string {
	pow := math.Pow(10, float64(prec))
	r := math.Round(v*pow) / pow
	if r == 0 {
		return "0"
	}
	s := strconv.FormatFloat(r, 'f', prec, 64)
	if prec > 0 && strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

func removeRootDimensions(root *xmlNode) {
	hasViewBox := false
	for _, a := range root.attrs {
		if strings.EqualFold(a.name, "viewBox") && strings.TrimSpace(a.value) != "" {
			hasViewBox = true
			break
		}
	}
	if !hasViewBox {
		return
	}
	filtered := root.attrs[:0]
	for _, a := range root.attrs {
		if strings.EqualFold(a.name, "width") || strings.EqualFold(a.name, "height") {
			continue
		}
		filtered = append(filtered, a)
	}
	root.attrs = filtered
}

func pruneEmptyContainers(n *xmlNode) bool {
	if n.kind != kindElement {
		return false
	}
	kept := n.children[:0]
	for _, c := range n.children {
		if c.kind == kindElement {
			if pruneEmptyContainers(c) {
				continue
			}
		}
		kept = append(kept, c)
	}
	n.children = kept

	lower := strings.ToLower(localName(n.name))
	if lower != "defs" && lower != "g" {
		return false
	}
	for _, c := range n.children {
		if c.kind == kindElement || c.kind == kindCDATA {
			return false
		}
		if c.kind == kindText && strings.TrimSpace(c.text) != "" {
			return false
		}
	}
	if lower == "defs" {
		return true
	}
	// Prune <g> only when it has no id attribute.
	for _, a := range n.attrs {
		if strings.EqualFold(a.name, "id") {
			return false
		}
	}
	return true
}

func normalizeSVGColor(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	lower := strings.ToLower(s)
	if lower == "none" || lower == "transparent" || lower == "inherit" || lower == "currentcolor" || strings.HasPrefix(lower, "url(") {
		return "", false
	}
	if strings.HasPrefix(lower, "#") {
		h := lower[1:]
		if len(h) == 3 && isHexStr(h) {
			return fmt.Sprintf("#%c%c%c%c%c%c", h[0], h[0], h[1], h[1], h[2], h[2]), true
		}
		if len(h) == 6 && isHexStr(h) {
			return "#" + h, true
		}
		return "", false
	}
	if isASCIIAlpha(lower) {
		return lower, true
	}
	if strings.HasPrefix(lower, "rgb(") && strings.HasSuffix(lower, ")") {
		return lower, true
	}
	return "", false
}

func isHexStr(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func isASCIIAlpha(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

var colorAttrs = map[string]bool{
	"fill":       true,
	"stroke":     true,
	"stop-color": true,
}

func collectColors(n *xmlNode) []string {
	set := map[string]bool{}
	var walk func(*xmlNode)
	walk = func(cur *xmlNode) {
		if cur.kind != kindElement {
			return
		}
		for _, a := range cur.attrs {
			if colorAttrs[strings.ToLower(a.name)] {
				if norm, ok := normalizeSVGColor(a.value); ok {
					set[norm] = true
				}
			}
		}
		for _, c := range cur.children {
			walk(c)
		}
	}
	walk(n)
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

func applyRecolor(n *xmlNode, recolorMap map[string]string, useCurrentColor bool) {
	normMap := make(map[string]string, len(recolorMap))
	for k, v := range recolorMap {
		if nk, ok := normalizeSVGColor(k); ok {
			normMap[nk] = strings.TrimSpace(v)
		}
	}
	var walk func(*xmlNode)
	walk = func(cur *xmlNode) {
		if cur.kind != kindElement {
			return
		}
		for i := range cur.attrs {
			if !colorAttrs[strings.ToLower(cur.attrs[i].name)] {
				continue
			}
			norm, ok := normalizeSVGColor(cur.attrs[i].value)
			if !ok {
				continue
			}
			if useCurrentColor {
				cur.attrs[i].value = "currentColor"
			} else if repl, has := normMap[norm]; has && repl != "" {
				cur.attrs[i].value = repl
			}
		}
		for _, c := range cur.children {
			walk(c)
		}
	}
	walk(n)
}

func writeNode(b *strings.Builder, n *xmlNode, opts Options, isTop bool) {
	switch n.kind {
	case kindPI:
		if opts.RemoveXMLDecl && strings.HasPrefix(strings.ToLower(n.text), "<?xml") {
			return
		}
		b.WriteString(n.text)
		if !opts.CollapseWhitespace {
			b.WriteByte('\n')
		}
	case kindComment:
		if opts.RemoveComments {
			return
		}
		b.WriteString(n.text)
	case kindCDATA:
		b.WriteString(n.text)
	case kindText:
		if isTop {
			return
		}
		if opts.CollapseWhitespace {
			t := collapseSpaces(n.text)
			if t == "" {
				return
			}
			b.WriteString(t)
		} else {
			b.WriteString(n.text)
		}
	case kindElement:
		b.WriteByte('<')
		b.WriteString(n.name)
		for _, a := range n.attrs {
			b.WriteByte(' ')
			b.WriteString(a.name)
			b.WriteString(`="`)
			b.WriteString(escapeAttr(a.value))
			b.WriteByte('"')
		}
		hasVisibleChild := false
		for _, c := range n.children {
			if c.kind == kindComment && opts.RemoveComments {
				continue
			}
			if c.kind == kindText && opts.CollapseWhitespace && strings.TrimSpace(c.text) == "" {
				continue
			}
			hasVisibleChild = true
			break
		}
		if !hasVisibleChild {
			b.WriteString("/>")
			return
		}
		b.WriteByte('>')
		preserveText := strings.EqualFold(localName(n.name), "text") || strings.EqualFold(localName(n.name), "tspan")
		for _, c := range n.children {
			if preserveText && c.kind == kindText {
				b.WriteString(c.text)
			} else {
				writeNode(b, c, opts, false)
			}
		}
		b.WriteString("</")
		b.WriteString(n.name)
		b.WriteByte('>')
	}
}

func collapseSpaces(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return strings.Join(fields, " ")
}

func escapeAttr(s string) string {
	return strings.ReplaceAll(s, `"`, "&quot;")
}
