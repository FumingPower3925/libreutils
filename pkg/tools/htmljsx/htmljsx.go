// Package htmljsx converts markup bidirectionally between HTML and React JSX,
// mapping HTML and SVG attributes, inline styles, void elements and comments
// while preserving data-* and aria-* attributes.
package htmljsx

import (
	"fmt"
	"strconv"
	"strings"
)

// MaxInputBytes bounds the markup size accepted in one call.
const MaxInputBytes = 1 << 20 // 1 MiB

// Direction constants.
const (
	DirHTMLToJSX = "html-to-jsx"
	DirJSXToHTML = "jsx-to-html"
)

// Options configures conversion.
type Options struct {
	Direction     string `json:"direction"`
	WrapComponent bool   `json:"wrapComponent"`
	ComponentName string `json:"componentName"`
}

// Result is returned by Convert on success.
type Result struct {
	Output         string `json:"output"`
	Direction      string `json:"direction"`
	AttrsConverted int    `json:"attrsConverted"`
	StylesParsed   int    `json:"stylesParsed"`
	CommentsMapped int    `json:"commentsMapped"`
}

// SyntaxError reports malformed or unclosed markup with source coordinates.
type SyntaxError struct {
	Detail string `json:"message"`
	Offset int    `json:"offset"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

func (e *SyntaxError) Error() string {
	if e.Line > 0 && e.Column > 0 {
		return fmt.Sprintf("%s (line %d, column %d)", e.Detail, e.Line, e.Column)
	}
	return e.Detail
}

// SampleHTML returns a rich HTML snippet demonstrating classes, styles, SVG,
// void elements, comments, and data-/aria- attributes.
func SampleHTML() string {
	return `<!-- Profile card -->
<div class="card" tabindex="0" data-testid="profile-card" aria-label="User card" style="color: #141517; margin-top: 8px; padding: 16px">
  <label for="username" class="label">Username</label>
  <input id="username" type="text" maxlength="32" readonly autocomplete="off">
  <br>
  <svg viewbox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
    <path d="M5 12h14"></path>
  </svg>
  <img src="/avatar.png" alt="Avatar">
</div>`
}

// SampleJSX returns a matching JSX snippet for JSX-to-HTML conversion.
func SampleJSX() string {
	return `{/* Profile card */}
<div className="card" tabIndex="0" data-testid="profile-card" aria-label="User card" style={{ color: "#141517", marginTop: "8px", padding: "16px" }}>
  <label htmlFor="username" className="label">Username</label>
  <input id="username" type="text" maxLength="32" readOnly autoComplete="off" />
  <br />
  <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
    <path d="M5 12h14"></path>
  </svg>
  <img src="/avatar.png" alt="Avatar" />
</div>`
}

// Convert converts input between HTML and JSX according to opts.
func Convert(input string, opts Options) (Result, error) {
	if len(input) > MaxInputBytes {
		return Result{}, &SyntaxError{Detail: fmt.Sprintf("input exceeds %d bytes", MaxInputBytes)}
	}
	dir := DirHTMLToJSX
	if opts.Direction == DirJSXToHTML {
		dir = DirJSXToHTML
	}
	if dir == DirJSXToHTML {
		return convertJSXToHTML(input)
	}
	return convertHTMLToJSX(input, opts.WrapComponent, opts.ComponentName)
}

func lineColAt(s string, offset int) (int, int) {
	line, col := 1, 1
	for i := 0; i < offset && i < len(s); i++ {
		if s[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

// lineTracker answers lineColAt for offsets that mostly grow, by continuing
// from the last answer instead of counting from the start each time. Converting
// a document with many tags therefore costs O(length), not O(length * tags).
type lineTracker struct {
	s         string
	off       int
	line, col int
}

func newLineTracker(s string) *lineTracker { return &lineTracker{s: s, line: 1, col: 1} }

func (t *lineTracker) at(offset int) (int, int) {
	if offset < t.off {
		t.off, t.line, t.col = 0, 1, 1
	}
	for ; t.off < offset && t.off < len(t.s); t.off++ {
		if t.s[t.off] == '\n' {
			t.line++
			t.col = 1
		} else {
			t.col++
		}
	}
	return t.line, t.col
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var htmlToJSXAttr = map[string]string{
	"class":               "className",
	"for":                 "htmlFor",
	"tabindex":            "tabIndex",
	"readonly":            "readOnly",
	"maxlength":           "maxLength",
	"minlength":           "minLength",
	"colspan":             "colSpan",
	"rowspan":             "rowSpan",
	"cellpadding":         "cellPadding",
	"cellspacing":         "cellSpacing",
	"autocomplete":        "autoComplete",
	"autofocus":           "autoFocus",
	"autoplay":            "autoPlay",
	"contenteditable":     "contentEditable",
	"crossorigin":         "crossOrigin",
	"datetime":            "dateTime",
	"enctype":             "encType",
	"formaction":          "formAction",
	"frameborder":         "frameBorder",
	"hreflang":            "hrefLang",
	"novalidate":          "noValidate",
	"spellcheck":          "spellCheck",
	"srcdoc":              "srcDoc",
	"srcset":              "srcSet",
	"usemap":              "useMap",
	"accesskey":           "accessKey",
	"allowfullscreen":     "allowFullScreen",
	"inputmode":           "inputMode",
	"referrerpolicy":      "referrerPolicy",
	"enterkeyhint":        "enterKeyHint",
	"popovertarget":       "popoverTarget",
	"onclick":             "onClick",
	"onchange":            "onChange",
	"oninput":             "onInput",
	"onsubmit":            "onSubmit",
	"onkeydown":           "onKeyDown",
	"onkeyup":             "onKeyUp",
	"onfocus":             "onFocus",
	"onblur":              "onBlur",
	"onmouseenter":        "onMouseEnter",
	"onmouseleave":        "onMouseLeave",
	"stroke-width":        "strokeWidth",
	"stroke-linecap":      "strokeLinecap",
	"stroke-linejoin":     "strokeLinejoin",
	"stroke-dasharray":    "strokeDasharray",
	"stroke-dashoffset":   "strokeDashoffset",
	"stroke-opacity":      "strokeOpacity",
	"stroke-miterlimit":   "strokeMiterlimit",
	"fill-rule":           "fillRule",
	"fill-opacity":        "fillOpacity",
	"clip-path":           "clipPath",
	"clip-rule":           "clipRule",
	"viewbox":             "viewBox",
	"preserveaspectratio": "preserveAspectRatio",
	"font-size":           "fontSize",
	"font-family":         "fontFamily",
	"font-weight":         "fontWeight",
	"text-anchor":         "textAnchor",
	"dominant-baseline":   "dominantBaseline",
	"stop-color":          "stopColor",
	"stop-opacity":        "stopOpacity",
	"xmlns:xlink":         "xmlnsXlink",
	"xlink:href":          "xlinkHref",
}

var jsxToHTMLAttr = func() map[string]string {
	m := make(map[string]string, len(htmlToJSXAttr))
	for k, v := range htmlToJSXAttr {
		m[v] = k
	}
	// Preserve canonical SVG viewBox casing in HTML output too (HTML parsers accept both, viewBox is standard SVG)
	m["viewBox"] = "viewBox"
	m["preserveAspectRatio"] = "preserveAspectRatio"
	return m
}()

var unitlessCSSProps = map[string]bool{
	"zIndex": true, "opacity": true, "lineHeight": true, "fontWeight": true,
	"flex": true, "flexGrow": true, "flexShrink": true, "order": true,
	"scale": true, "zoom": true, "columns": true, "columnCount": true,
	"fillOpacity": true, "strokeOpacity": true, "stopOpacity": true,
}

func mapAttrToJSX(name string) (string, bool) {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "data-") || strings.HasPrefix(lower, "aria-") {
		return name, false
	}
	if mapped, ok := htmlToJSXAttr[lower]; ok {
		return mapped, mapped != name
	}
	return name, false
}

func mapAttrToHTML(name string) (string, bool) {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "data-") || strings.HasPrefix(lower, "aria-") {
		return name, false
	}
	if mapped, ok := jsxToHTMLAttr[name]; ok {
		return mapped, mapped != name
	}
	return name, false
}

func cssPropToCamel(prop string) string {
	prop = strings.TrimSpace(prop)
	if strings.HasPrefix(prop, "--") {
		return prop
	}
	lower := strings.ToLower(prop)
	parts := strings.Split(lower, "-")
	var b strings.Builder
	first := true
	msPrefix := strings.HasPrefix(lower, "-ms-")
	for idx, p := range parts {
		if p == "" {
			continue
		}
		if first {
			first = false
			if strings.HasPrefix(lower, "-") && !msPrefix && idx == 1 {
				// -webkit-transform -> WebkitTransform, -moz- -> Moz
				b.WriteString(strings.ToUpper(p[:1]) + p[1:])
			} else {
				b.WriteString(p)
			}
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

func camelToCSSProp(prop string) string {
	if strings.HasPrefix(prop, "--") {
		return prop
	}
	var b strings.Builder
	for i := 0; i < len(prop); i++ {
		c := prop[i]
		if c >= 'A' && c <= 'Z' {
			if i > 0 || strings.HasPrefix(prop, "Webkit") || strings.HasPrefix(prop, "Moz") || strings.HasPrefix(prop, "O") {
				b.WriteByte('-')
			}
			b.WriteByte(c + 32)
		} else {
			b.WriteByte(c)
		}
	}
	if strings.HasPrefix(prop, "ms") && len(prop) > 2 && prop[2] >= 'A' && prop[2] <= 'Z' {
		return "-" + b.String()
	}
	return b.String()
}

func isValidJSIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 0 {
			if !isAlpha(c) && c != '_' && c != '$' {
				return false
			}
		} else if !isAlpha(c) && !isDigit(c) && c != '_' && c != '$' {
			return false
		}
	}
	return true
}

func styleStringToJSX(styleStr string) string {
	// Split declarations on ';' outside quotes/parens.
	var decls []string
	var cur strings.Builder
	inQuote := byte(0)
	paren := 0
	for i := 0; i < len(styleStr); i++ {
		c := styleStr[i]
		if inQuote != 0 {
			cur.WriteByte(c)
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			cur.WriteByte(c)
			continue
		}
		if c == '(' {
			paren++
			cur.WriteByte(c)
			continue
		}
		if c == ')' && paren > 0 {
			paren--
			cur.WriteByte(c)
			continue
		}
		if c == ';' && paren == 0 {
			decls = append(decls, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		decls = append(decls, cur.String())
	}

	var entries []string
	for _, decl := range decls {
		trimmed := strings.TrimSpace(decl)
		if trimmed == "" {
			continue
		}
		before, after, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		rawProp := strings.TrimSpace(before)
		rawVal := strings.TrimSpace(after)
		if rawProp == "" || rawVal == "" {
			continue
		}
		key := cssPropToCamel(rawProp)
		if !isValidJSIdent(key) {
			key = strconv.Quote(key)
		}
		entries = append(entries, fmt.Sprintf("%s: %s", key, strconv.Quote(rawVal)))
	}
	if len(entries) == 0 {
		return "{{}}"
	}
	return "{{ " + strings.Join(entries, ", ") + " }}"
}

func parseJSXStyleObject(expr string, baseOff int, fullInput string) (string, error) {
	inner := strings.TrimSpace(expr)
	if !strings.HasPrefix(inner, "{") || !strings.HasSuffix(inner, "}") {
		line, col := lineColAt(fullInput, baseOff)
		return "", &SyntaxError{Detail: "malformed JSX style object; expected style={{ ... }}", Offset: baseOff, Line: line, Column: col}
	}
	body := strings.TrimSpace(inner[1 : len(inner)-1])
	if body == "" {
		return "", nil
	}

	// Split entries on ',' outside quotes and nested parens/braces.
	var items []string
	var cur strings.Builder
	inQuote := byte(0)
	depth := 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		if inQuote != 0 {
			cur.WriteByte(c)
			if c == '\\' && i+1 < len(body) {
				i++
				cur.WriteByte(body[i])
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			cur.WriteByte(c)
			continue
		}
		if c == '(' || c == '{' || c == '[' {
			depth++
			cur.WriteByte(c)
			continue
		}
		if (c == ')' || c == '}' || c == ']') && depth > 0 {
			depth--
			cur.WriteByte(c)
			continue
		}
		if c == ',' && depth == 0 {
			items = append(items, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if inQuote != 0 {
		line, col := lineColAt(fullInput, baseOff)
		return "", &SyntaxError{Detail: "unclosed string in JSX style object", Offset: baseOff, Line: line, Column: col}
	}
	if cur.Len() > 0 {
		items = append(items, cur.String())
	}

	var decls []string
	for _, item := range items {
		t := strings.TrimSpace(item)
		if t == "" {
			continue
		}
		// Find ':' outside quotes
		colon := -1
		q := byte(0)
		for i := 0; i < len(t); i++ {
			c := t[i]
			if q != 0 {
				if c == '\\' && i+1 < len(t) {
					i++
					continue
				}
				if c == q {
					q = 0
				}
				continue
			}
			if c == '"' || c == '\'' {
				q = c
				continue
			}
			if c == ':' {
				colon = i
				break
			}
		}
		if colon < 0 {
			line, col := lineColAt(fullInput, baseOff)
			return "", &SyntaxError{Detail: "malformed property in JSX style object", Offset: baseOff, Line: line, Column: col}
		}
		rawKey := strings.TrimSpace(t[:colon])
		rawVal := strings.TrimSpace(t[colon+1:])
		if len(rawKey) >= 2 && ((rawKey[0] == '"' && rawKey[len(rawKey)-1] == '"') || (rawKey[0] == '\'' && rawKey[len(rawKey)-1] == '\'')) {
			rawKey = rawKey[1 : len(rawKey)-1]
		}
		cssProp := camelToCSSProp(rawKey)

		var cssVal string
		if len(rawVal) >= 2 && ((rawVal[0] == '"' && rawVal[len(rawVal)-1] == '"') || (rawVal[0] == '\'' && rawVal[len(rawVal)-1] == '\'')) {
			cssVal = unescapeJSString(rawVal[1 : len(rawVal)-1])
		} else if _, err := strconv.ParseFloat(rawVal, 64); err == nil {
			if rawVal == "0" || unitlessCSSProps[rawKey] {
				cssVal = rawVal
			} else {
				cssVal = rawVal + "px"
			}
		} else {
			cssVal = rawVal
		}
		decls = append(decls, fmt.Sprintf("%s: %s", cssProp, cssVal))
	}
	return strings.Join(decls, "; "), nil
}

func unescapeJSString(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

type attr struct {
	name      string
	hasValue  bool
	isJSXExpr bool
	quote     byte
	value     string
	offset    int
}

func parseAttrs(input string, start, end int) ([]attr, error) {
	var attrs []attr
	i := start
	for i < end {
		for i < end && isSpace(input[i]) {
			i++
		}
		if i >= end {
			break
		}
		if input[i] == '/' && i+1 == end {
			break
		}
		// JSX spread attribute {...props}
		if input[i] == '{' {
			exprEnd, err := scanBalancedBrace(input, i, end)
			if err != nil {
				return nil, err
			}
			attrs = append(attrs, attr{name: input[i:exprEnd], offset: i})
			i = exprEnd
			continue
		}
		nameStart := i
		for i < end && !isSpace(input[i]) && input[i] != '=' && input[i] != '/' && input[i] != '>' {
			i++
		}
		name := input[nameStart:i]
		if name == "" {
			line, col := lineColAt(input, i)
			return nil, &SyntaxError{Detail: "malformed attribute in tag", Offset: i, Line: line, Column: col}
		}
		for i < end && isSpace(input[i]) {
			i++
		}
		if i >= end || input[i] != '=' {
			attrs = append(attrs, attr{name: name, hasValue: false, offset: nameStart})
			continue
		}
		i++ // skip '='
		for i < end && isSpace(input[i]) {
			i++
		}
		if i >= end {
			line, col := lineColAt(input, nameStart)
			return nil, &SyntaxError{Detail: fmt.Sprintf("missing value for attribute %q", name), Offset: nameStart, Line: line, Column: col}
		}
		if input[i] == '"' || input[i] == '\'' {
			q := input[i]
			qOff := i
			i++
			valStart := i
			closed := false
			for i < end {
				if input[i] == q {
					closed = true
					break
				}
				i++
			}
			if !closed {
				line, col := lineColAt(input, qOff)
				return nil, &SyntaxError{Detail: "unclosed attribute quote", Offset: qOff, Line: line, Column: col}
			}
			val := input[valStart:i]
			i++ // skip closing quote
			attrs = append(attrs, attr{name: name, hasValue: true, quote: q, value: val, offset: nameStart})
			continue
		}
		if input[i] == '{' {
			exprEnd, err := scanBalancedBrace(input, i, end)
			if err != nil {
				return nil, err
			}
			attrs = append(attrs, attr{name: name, hasValue: true, isJSXExpr: true, value: input[i+1 : exprEnd-1], offset: nameStart})
			i = exprEnd
			continue
		}
		// Unquoted attribute value
		valStart := i
		for i < end && !isSpace(input[i]) && input[i] != '>' {
			i++
		}
		attrs = append(attrs, attr{name: name, hasValue: true, quote: '"', value: input[valStart:i], offset: nameStart})
	}
	return attrs, nil
}

func scanBalancedBrace(input string, start, limit int) (int, error) {
	depth := 0
	i := start
	for i < limit {
		c := input[i]
		if c == '"' || c == '\'' || c == '`' {
			q := c
			qOff := i
			i++
			closed := false
			for i < limit {
				if input[i] == '\\' && i+1 < limit {
					i += 2
					continue
				}
				if input[i] == q {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				line, col := lineColAt(input, qOff)
				return 0, &SyntaxError{Detail: "unclosed string inside JSX expression", Offset: qOff, Line: line, Column: col}
			}
			continue
		}
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1, nil
			}
		}
		i++
	}
	line, col := lineColAt(input, start)
	return 0, &SyntaxError{Detail: "unclosed JSX expression '{'", Offset: start, Line: line, Column: col}
}

func findTagEnd(input string, start int, allowJSXBraces bool) (int, error) {
	n := len(input)
	i := start + 1
	for i < n {
		c := input[i]
		if c == '"' || c == '\'' {
			q := c
			qOff := i
			i++
			closed := false
			for i < n {
				if input[i] == q {
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				line, col := lineColAt(input, qOff)
				return 0, &SyntaxError{Detail: "unclosed attribute quote", Offset: qOff, Line: line, Column: col}
			}
			continue
		}
		if allowJSXBraces && c == '{' {
			next, err := scanBalancedBrace(input, i, n)
			if err != nil {
				return 0, err
			}
			i = next
			continue
		}
		if c == '>' {
			return i, nil
		}
		i++
	}
	line, col := lineColAt(input, start)
	return 0, &SyntaxError{Detail: "unclosed tag '<'", Offset: start, Line: line, Column: col}
}

type tagFrame struct {
	name   string
	offset int
	line   int
	col    int
}

func convertHTMLToJSX(input string, wrap bool, componentName string) (Result, error) {
	var out strings.Builder
	var stack []tagFrame
	rootElements := 0
	attrsConverted := 0
	stylesParsed := 0
	commentsMapped := 0

	n := len(input)
	i := 0
	tracker := newLineTracker(input)
	for i < n {
		if input[i] != '<' {
			start := i
			for i < n && input[i] != '<' {
				i++
			}
			out.WriteString(input[start:i])
			continue
		}

		start := i
		startLine, startCol := tracker.at(start)

		// HTML comment <!-- ... -->
		if strings.HasPrefix(input[i:], "<!--") {
			end := strings.Index(input[i+4:], "-->")
			if end < 0 {
				return Result{}, &SyntaxError{Detail: "unclosed HTML comment", Offset: start, Line: startLine, Column: startCol}
			}
			commentBody := strings.TrimSpace(input[i+4 : i+4+end])
			out.WriteString("{/* " + commentBody + " */}")
			commentsMapped++
			i = i + 4 + end + 3
			continue
		}

		// DOCTYPE — drop or keep comment? Skip DOCTYPE in JSX output since JSX does not allow <!DOCTYPE>
		if i+2 < n && input[i+1] == '!' {
			end := strings.IndexByte(input[i:], '>')
			if end < 0 {
				return Result{}, &SyntaxError{Detail: "unclosed HTML declaration", Offset: start, Line: startLine, Column: startCol}
			}
			i += end + 1
			continue
		}

		// Closing tag </tag>
		if i+1 < n && input[i+1] == '/' {
			end, err := findTagEnd(input, i, false)
			if err != nil {
				return Result{}, err
			}
			tagName := strings.TrimSpace(input[i+2 : end])
			if tagName == "" {
				return Result{}, &SyntaxError{Detail: "malformed closing tag", Offset: start, Line: startLine, Column: startCol}
			}
			if len(stack) == 0 {
				return Result{}, &SyntaxError{Detail: fmt.Sprintf("unexpected closing tag </%s>", tagName), Offset: start, Line: startLine, Column: startCol}
			}
			top := stack[len(stack)-1]
			if !strings.EqualFold(top.name, tagName) {
				return Result{}, &SyntaxError{
					Detail: fmt.Sprintf("mismatched closing tag </%s>, expected </%s>", tagName, top.name),
					Offset: start,
					Line:   startLine,
					Column: startCol,
				}
			}
			stack = stack[:len(stack)-1]
			out.WriteString("</" + top.name + ">")
			i = end + 1
			continue
		}

		// Opening tag
		end, err := findTagEnd(input, i, false)
		if err != nil {
			return Result{}, err
		}
		j := i + 1
		if j >= end || !isAlpha(input[j]) {
			return Result{}, &SyntaxError{Detail: "malformed opening tag", Offset: start, Line: startLine, Column: startCol}
		}
		nameStart := j
		for j < end && !isSpace(input[j]) && input[j] != '/' {
			j++
		}
		tagName := input[nameStart:j]
		lowerTag := strings.ToLower(tagName)

		attrEnd := end
		explicitSelfClose := false
		k := end - 1
		for k > j && isSpace(input[k]) {
			k--
		}
		if k >= j && input[k] == '/' {
			explicitSelfClose = true
			attrEnd = k
		}

		attrs, err := parseAttrs(input, j, attrEnd)
		if err != nil {
			return Result{}, err
		}

		if len(stack) == 0 {
			rootElements++
		}

		out.WriteByte('<')
		out.WriteString(tagName)
		for _, a := range attrs {
			out.WriteByte(' ')
			if strings.EqualFold(a.name, "style") && a.hasValue {
				out.WriteString("style=")
				out.WriteString(styleStringToJSX(a.value))
				stylesParsed++
				continue
			}
			mapped, changed := mapAttrToJSX(a.name)
			if changed {
				attrsConverted++
			}
			out.WriteString(mapped)
			if a.hasValue {
				q := a.quote
				if q == 0 {
					q = '"'
				}
				out.WriteByte('=')
				out.WriteByte(q)
				out.WriteString(a.value)
				out.WriteByte(q)
			}
		}

		isVoid := voidElements[lowerTag]
		if explicitSelfClose || isVoid {
			out.WriteString(" />")
		} else {
			out.WriteByte('>')
			stack = append(stack, tagFrame{name: tagName, offset: start, line: startLine, col: startCol})
		}
		i = end + 1
	}

	if len(stack) > 0 {
		open := stack[len(stack)-1]
		return Result{}, &SyntaxError{
			Detail: fmt.Sprintf("unclosed tag <%s>", open.name),
			Offset: open.offset,
			Line:   open.line,
			Column: open.col,
		}
	}

	resText := strings.TrimSpace(out.String())
	if wrap && resText != "" {
		name := sanitizeComponentName(componentName)
		body := resText
		if rootElements > 1 {
			body = "<>\n" + indentBlock(body, "  ") + "\n</>"
		}
		resText = fmt.Sprintf("export default function %s() {\n  return (\n%s\n  );\n}", name, indentBlock(body, "    "))
	}

	return Result{
		Output:         resText,
		Direction:      DirHTMLToJSX,
		AttrsConverted: attrsConverted,
		StylesParsed:   stylesParsed,
		CommentsMapped: commentsMapped,
	}, nil
}

func sanitizeComponentName(name string) string {
	trimmed := strings.TrimSpace(name)
	var b strings.Builder
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if isAlpha(c) || c == '_' || (b.Len() > 0 && isDigit(c)) {
			b.WriteByte(c)
		}
	}
	res := b.String()
	if res == "" {
		return "Component"
	}
	if res[0] >= 'a' && res[0] <= 'z' {
		res = strings.ToUpper(res[:1]) + res[1:]
	}
	return res
}

func indentBlock(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n")
}

func convertJSXToHTML(input string) (Result, error) {
	var out strings.Builder
	var stack []tagFrame
	attrsConverted := 0
	stylesParsed := 0
	commentsMapped := 0

	n := len(input)
	i := 0
	tracker := newLineTracker(input)
	for i < n {
		// JSX comment {/* ... */}
		if input[i] == '{' {
			// Look ahead past optional spaces for /*
			j := i + 1
			for j < n && isSpace(input[j]) {
				j++
			}
			if j+1 < n && input[j] == '/' && input[j+1] == '*' {
				endComment := strings.Index(input[j+2:], "*/")
				if endComment < 0 {
					line, col := lineColAt(input, i)
					return Result{}, &SyntaxError{Detail: "unclosed JSX comment", Offset: i, Line: line, Column: col}
				}
				after := j + 2 + endComment + 2
				for after < n && isSpace(input[after]) {
					after++
				}
				if after >= n || input[after] != '}' {
					line, col := lineColAt(input, i)
					return Result{}, &SyntaxError{Detail: "unclosed JSX comment '}'", Offset: i, Line: line, Column: col}
				}
				body := strings.TrimSpace(input[j+2 : j+2+endComment])
				out.WriteString("<!-- " + body + " -->")
				commentsMapped++
				i = after + 1
				continue
			}
		}

		if input[i] != '<' {
			out.WriteByte(input[i])
			i++
			continue
		}

		start := i
		startLine, startCol := tracker.at(start)

		// JSX Fragment <> or </>
		if i+1 < n && input[i+1] == '>' {
			stack = append(stack, tagFrame{name: "", offset: start, line: startLine, col: startCol})
			i += 2
			continue
		}
		if strings.HasPrefix(input[i:], "</>") {
			if len(stack) == 0 || stack[len(stack)-1].name != "" {
				return Result{}, &SyntaxError{Detail: "unexpected closing fragment </>", Offset: start, Line: startLine, Column: startCol}
			}
			stack = stack[:len(stack)-1]
			i += 3
			continue
		}

		// HTML comment already present
		if strings.HasPrefix(input[i:], "<!--") {
			end := strings.Index(input[i+4:], "-->")
			if end < 0 {
				return Result{}, &SyntaxError{Detail: "unclosed HTML comment", Offset: start, Line: startLine, Column: startCol}
			}
			out.WriteString(input[start : i+4+end+3])
			i = i + 4 + end + 3
			continue
		}

		// Closing tag </tag>
		if i+1 < n && input[i+1] == '/' {
			end, err := findTagEnd(input, i, false)
			if err != nil {
				return Result{}, err
			}
			tagName := strings.TrimSpace(input[i+2 : end])
			if tagName == "" {
				return Result{}, &SyntaxError{Detail: "malformed closing tag", Offset: start, Line: startLine, Column: startCol}
			}
			if len(stack) == 0 {
				return Result{}, &SyntaxError{Detail: fmt.Sprintf("unexpected closing tag </%s>", tagName), Offset: start, Line: startLine, Column: startCol}
			}
			top := stack[len(stack)-1]
			if top.name != tagName {
				return Result{}, &SyntaxError{
					Detail: fmt.Sprintf("mismatched closing tag </%s>, expected </%s>", tagName, top.name),
					Offset: start,
					Line:   startLine,
					Column: startCol,
				}
			}
			stack = stack[:len(stack)-1]
			out.WriteString("</" + tagName + ">")
			i = end + 1
			continue
		}

		// Opening tag
		end, err := findTagEnd(input, i, true)
		if err != nil {
			return Result{}, err
		}
		j := i + 1
		if j >= end || !isAlpha(input[j]) {
			return Result{}, &SyntaxError{Detail: "malformed opening tag", Offset: start, Line: startLine, Column: startCol}
		}
		nameStart := j
		for j < end && !isSpace(input[j]) && input[j] != '/' {
			j++
		}
		tagName := input[nameStart:j]
		lowerTag := strings.ToLower(tagName)

		attrEnd := end
		explicitSelfClose := false
		k := end - 1
		for k > j && isSpace(input[k]) {
			k--
		}
		if k >= j && input[k] == '/' {
			explicitSelfClose = true
			attrEnd = k
		}

		attrs, err := parseAttrs(input, j, attrEnd)
		if err != nil {
			return Result{}, err
		}

		out.WriteByte('<')
		out.WriteString(tagName)
		for _, a := range attrs {
			out.WriteByte(' ')
			if a.name == "style" && a.hasValue && a.isJSXExpr {
				cssStr, err := parseJSXStyleObject(a.value, a.offset, input)
				if err != nil {
					return Result{}, err
				}
				out.WriteString(`style="`)
				out.WriteString(strings.ReplaceAll(cssStr, `"`, `&quot;`))
				out.WriteByte('"')
				stylesParsed++
				continue
			}
			mapped, changed := mapAttrToHTML(a.name)
			if changed {
				attrsConverted++
			}
			out.WriteString(mapped)
			if a.hasValue {
				if a.isJSXExpr {
					trimmedVal := strings.TrimSpace(a.value)
					if trimmedVal == "true" {
						// Boolean attribute in HTML: omit ="true"
						continue
					}
					if len(trimmedVal) >= 2 && ((trimmedVal[0] == '"' && trimmedVal[len(trimmedVal)-1] == '"') || (trimmedVal[0] == '\'' && trimmedVal[len(trimmedVal)-1] == '\'')) {
						out.WriteString(`="`)
						out.WriteString(unescapeJSString(trimmedVal[1 : len(trimmedVal)-1]))
						out.WriteByte('"')
					} else {
						out.WriteString(`="`)
						out.WriteString(trimmedVal)
						out.WriteByte('"')
					}
				} else {
					q := a.quote
					if q == 0 {
						q = '"'
					}
					out.WriteByte('=')
					out.WriteByte(q)
					out.WriteString(a.value)
					out.WriteByte(q)
				}
			}
		}

		isVoid := voidElements[lowerTag]
		if explicitSelfClose {
			if isVoid {
				out.WriteByte('>')
			} else {
				out.WriteString("></" + tagName + ">")
			}
		} else {
			out.WriteByte('>')
			if !isVoid {
				stack = append(stack, tagFrame{name: tagName, offset: start, line: startLine, col: startCol})
			}
		}
		i = end + 1
	}

	if len(stack) > 0 {
		open := stack[len(stack)-1]
		label := "<" + open.name + ">"
		if open.name == "" {
			label = "<>"
		}
		return Result{}, &SyntaxError{
			Detail: fmt.Sprintf("unclosed tag %s", label),
			Offset: open.offset,
			Line:   open.line,
			Column: open.col,
		}
	}

	return Result{
		Output:         strings.TrimSpace(out.String()),
		Direction:      DirJSXToHTML,
		AttrsConverted: attrsConverted,
		StylesParsed:   stylesParsed,
		CommentsMapped: commentsMapped,
	}, nil
}
