// Package codefmt beautifies and minifies HTML, CSS and JavaScript using
// dedicated lexers so string literals, template literals, regex literals,
// comments, raw HTML elements (<pre>, <script>, <style>) and CSS calc()
// expressions are never mangled.
package codefmt

import (
	"fmt"
	"math"
	"strings"
)

// MaxInputBytes bounds the input size accepted in a single call.
const MaxInputBytes = 1 << 20 // 1 MiB

// MaxTemplateDepth bounds how deeply template literals may nest inside the
// ${...} of one another before the formatter gives up with a syntax error.
const MaxTemplateDepth = 64

// Option describes a UI choice.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Sample is a built-in example snippet for one language.
type Sample struct {
	Language string `json:"language"`
	Label    string `json:"label"`
	Code     string `json:"code"`
}

// Options configures formatting or minification.
type Options struct {
	Language string `json:"language"`
	Mode     string `json:"mode"`
	Indent   string `json:"indent"`
}

// Result is returned by Process on success.
type Result struct {
	Output       string  `json:"output"`
	InputBytes   int     `json:"inputBytes"`
	OutputBytes  int     `json:"outputBytes"`
	DeltaBytes   int     `json:"deltaBytes"`
	SavedPercent float64 `json:"savedPercent"`
}

// SyntaxError reports a lexical or block-balance error with location.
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

// Languages returns the supported languages in UI order.
func Languages() []Option {
	return []Option{
		{ID: "html", Label: "HTML"},
		{ID: "css", Label: "CSS"},
		{ID: "js", Label: "JavaScript (JS)"},
	}
}

// Modes returns the supported modes in UI order.
func Modes() []Option {
	return []Option{
		{ID: "beautify", Label: "Beautify"},
		{ID: "minify", Label: "Minify"},
	}
}

// Indents returns the supported indent sizes in UI order.
func Indents() []Option {
	return []Option{
		{ID: "2", Label: "2 spaces"},
		{ID: "4", Label: "4 spaces"},
	}
}

// Samples returns one representative snippet per language.
func Samples() []Sample {
	return []Sample{
		{
			Language: "html",
			Label:    "HTML Sample",
			Code: `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Demo</title><style>.card{width:calc(100% - 2rem);padding:1rem;}</style></head><body><!-- hero --><main class="card"><h1>Hello</h1><p>Keep <strong>inline</strong> spacing.</p><pre>  line 1
    line 2  </pre></main><script>const msg=` + "`hi ${1 + 2}`" + `;const re=/[a-z]+\/test/gi;console.log(msg,re);</script></body></html>`,
		},
		{
			Language: "css",
			Label:    "CSS Sample",
			Code: `/* Layout grid */
.layout { display: grid; width: calc(100% - 2rem); gap: calc(0.5rem + 4px); background: url(https://example.invalid/bg.svg); }
@media (min-width: 48rem) { .layout { grid-template-columns: 1fr 2fr; } .layout a:hover { text-decoration: underline; } }`,
		},
		{
			Language: "js",
			Label:    "JavaScript Sample",
			Code: `// Filter items safely
export function filterItems(items, query) {
  const pattern = /^[a-z0-9_/-]+$/i;
  /* ignore blanks */
  return items.filter((item) => {
    const label = ` + "`${item.id}: ${item.name}`" + `;
    return pattern.test(item.slug) && label.toLowerCase().includes(query.toLowerCase());
  });
}`,
		},
	}
}

// Process beautifies or minifies HTML, CSS or JavaScript.
func Process(input string, opts Options) (Result, error) {
	if len(input) > MaxInputBytes {
		return Result{}, &SyntaxError{Detail: fmt.Sprintf("input exceeds %d bytes", MaxInputBytes)}
	}
	lang := normalizeLang(opts.Language)
	mode := normalizeMode(opts.Mode)
	indentUnit := "  "
	if opts.Indent == "4" {
		indentUnit = "    "
	}

	var (
		out string
		err error
	)
	switch lang {
	case "html":
		out, err = processHTML(input, mode, indentUnit)
	case "css":
		out, err = processCSS(input, mode, indentUnit)
	case "js":
		out, err = processJS(input, mode, indentUnit)
	}
	if err != nil {
		return Result{}, err
	}

	inBytes := len(input)
	outBytes := len(out)
	delta := inBytes - outBytes
	saved := 0.0
	if inBytes > 0 {
		saved = math.Round((float64(delta)/float64(inBytes))*1000) / 10
	}
	return Result{
		Output:       out,
		InputBytes:   inBytes,
		OutputBytes:  outBytes,
		DeltaBytes:   delta,
		SavedPercent: saved,
	}, nil
}

func normalizeLang(l string) string {
	switch l {
	case "css", "js":
		return l
	default:
		return "html"
	}
}

func normalizeMode(m string) string {
	if m == "minify" {
		return "minify"
	}
	return "beautify"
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

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// -----------------------------------------------------------------------------
// CSS Engine
// -----------------------------------------------------------------------------

type cssTokKind int

const (
	cssComment cssTokKind = iota
	cssString
	cssURL
	cssAtRule
	cssWord
	cssNumber
	cssPunct
	cssOp
	cssSpace
)

type cssToken struct {
	kind   cssTokKind
	raw    string
	offset int
	line   int
	col    int
}

func lexCSS(input string) ([]cssToken, error) {
	var tokens []cssToken
	n := len(input)
	i := 0
	line, col := 1, 1

	advance := func(count int) {
		for range count {
			if input[i] == '\n' {
				line++
				col = 1
			} else {
				col++
			}
			i++
		}
	}

	for i < n {
		b := input[i]
		startOff, startLine, startCol := i, line, col

		// Whitespace
		if isSpace(b) {
			for i < n && isSpace(input[i]) {
				advance(1)
			}
			tokens = append(tokens, cssToken{kind: cssSpace, raw: " ", offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Block comment /* ... */
		if b == '/' && i+1 < n && input[i+1] == '*' {
			advance(2)
			closed := false
			for i < n {
				if input[i] == '*' && i+1 < n && input[i+1] == '/' {
					advance(2)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{Detail: "unclosed CSS comment", Offset: startOff, Line: startLine, Column: startCol}
			}
			tokens = append(tokens, cssToken{kind: cssComment, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// String "..." or '...'
		if b == '"' || b == '\'' {
			quote := b
			advance(1)
			closed := false
			for i < n {
				if input[i] == '\\' && i+1 < n {
					advance(2)
					continue
				}
				if input[i] == quote {
					advance(1)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{Detail: "unclosed CSS string", Offset: startOff, Line: startLine, Column: startCol}
			}
			tokens = append(tokens, cssToken{kind: cssString, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// url(...)
		if (b == 'u' || b == 'U') && i+4 <= n && strings.EqualFold(input[i:i+4], "url(") {
			advance(4)
			for i < n && isSpace(input[i]) {
				advance(1)
			}
			if i < n && (input[i] == '"' || input[i] == '\'') {
				q := input[i]
				advance(1)
				closedQ := false
				for i < n {
					if input[i] == '\\' && i+1 < n {
						advance(2)
						continue
					}
					if input[i] == q {
						advance(1)
						closedQ = true
						break
					}
					advance(1)
				}
				if !closedQ {
					return nil, &SyntaxError{Detail: "unclosed string inside url()", Offset: startOff, Line: startLine, Column: startCol}
				}
				for i < n && isSpace(input[i]) {
					advance(1)
				}
				if i >= n || input[i] != ')' {
					return nil, &SyntaxError{Detail: "unclosed url()", Offset: startOff, Line: startLine, Column: startCol}
				}
				advance(1)
			} else {
				closed := false
				for i < n {
					if input[i] == '\\' && i+1 < n {
						advance(2)
						continue
					}
					if input[i] == ')' {
						advance(1)
						closed = true
						break
					}
					advance(1)
				}
				if !closed {
					return nil, &SyntaxError{Detail: "unclosed url()", Offset: startOff, Line: startLine, Column: startCol}
				}
			}
			tokens = append(tokens, cssToken{kind: cssURL, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// @at-rule
		if b == '@' && i+1 < n && (isAlpha(input[i+1]) || input[i+1] == '-' || input[i+1] == '_') {
			advance(1)
			for i < n && (isAlpha(input[i]) || isDigit(input[i]) || input[i] == '-' || input[i] == '_') {
				advance(1)
			}
			tokens = append(tokens, cssToken{kind: cssAtRule, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Punctuation
		if b == '{' || b == '}' || b == '(' || b == ')' || b == '[' || b == ']' || b == ':' || b == ';' || b == ',' {
			advance(1)
			tokens = append(tokens, cssToken{kind: cssPunct, raw: string(b), offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Operators
		if b == '+' || b == '*' || b == '/' || b == '>' || b == '~' || b == '=' || b == '!' || b == '|' || b == '^' || b == '$' {
			advance(1)
			tokens = append(tokens, cssToken{kind: cssOp, raw: string(b), offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Minus: operator if surrounded by spaces or standalone, otherwise start of ident/custom prop/negative number
		if b == '-' {
			if i+1 < n && (input[i+1] == '-' || isAlpha(input[i+1]) || isDigit(input[i+1]) || input[i+1] == '.') {
				// Could be --var, -webkit-foo, -10px
				advance(1)
				for i < n && !isSpace(input[i]) && !isCSSDelim(input[i]) {
					advance(1)
				}
				tokens = append(tokens, cssToken{kind: cssWord, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
				continue
			}
			advance(1)
			tokens = append(tokens, cssToken{kind: cssOp, raw: "-", offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Word / Number / Selector atom
		advance(1)
		for i < n && !isSpace(input[i]) && !isCSSDelim(input[i]) {
			if input[i] == '\\' && i+1 < n {
				advance(2)
				continue
			}
			advance(1)
		}
		tokens = append(tokens, cssToken{kind: cssWord, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
	}

	return tokens, nil
}

func isCSSDelim(b byte) bool {
	switch b {
	case '{', '}', '(', ')', '[', ']', ':', ';', ',', '"', '\'', '/', '*', '+', '>', '~', '=':
		return true
	}
	return false
}

func validateCSSBalance(tokens []cssToken) error {
	var stack []cssToken
	match := map[string]string{")": "(", "}": "{", "]": "["}
	for _, tok := range tokens {
		if tok.kind != cssPunct {
			continue
		}
		switch tok.raw {
		case "{", "(", "[":
			stack = append(stack, tok)
		case "}", ")", "]":
			if len(stack) == 0 || stack[len(stack)-1].raw != match[tok.raw] {
				return &SyntaxError{
					Detail: fmt.Sprintf("unexpected '%s' in CSS", tok.raw),
					Offset: tok.offset,
					Line:   tok.line,
					Column: tok.col,
				}
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		open := stack[len(stack)-1]
		return &SyntaxError{
			Detail: fmt.Sprintf("unclosed '%s' in CSS", open.raw),
			Offset: open.offset,
			Line:   open.line,
			Column: open.col,
		}
	}
	return nil
}

func isMathFunc(name string) bool {
	switch strings.ToLower(name) {
	case "calc", "min", "max", "clamp":
		return true
	}
	return false
}

// cssBlockStarts answers, for every token position, whether a '{' comes before
// the next ';' or '}' at parenthesis depth 0 when reading on from that token.
// One backward pass fills the whole table, so each later lookup is O(1) instead
// of a scan to the end of the rule (which made selector-heavy CSS quadratic).
type cssBlockStarts []bool

func newCSSBlockStarts(tokens []cssToken) cssBlockStarts {
	n := len(tokens)
	// closeOf[k] is the ')' matching the '(' at k, or -1 when there is none.
	closeOf := make([]int, n)
	var open []int
	for k, t := range tokens {
		closeOf[k] = -1
		if t.kind != cssPunct {
			continue
		}
		switch t.raw {
		case "(":
			open = append(open, k)
		case ")":
			if len(open) > 0 {
				closeOf[open[len(open)-1]] = k
				open = open[:len(open)-1]
			}
		}
	}
	res := make(cssBlockStarts, n+1)
	for k := n - 1; k >= 0; k-- {
		t := tokens[k]
		res[k] = res[k+1]
		if t.kind != cssPunct {
			continue
		}
		switch t.raw {
		case "(":
			// Everything up to the matching ')' is inside parentheses; an
			// unmatched '(' swallows the rest of the input.
			if closeOf[k] >= 0 {
				res[k] = res[closeOf[k]+1]
			} else {
				res[k] = false
			}
		case "{":
			res[k] = true
		case ";", "}":
			res[k] = false
		}
	}
	return res
}

// at reports whether the tokens from idx on begin a block rather than a declaration.
func (r cssBlockStarts) at(idx int) bool {
	return idx >= 0 && idx < len(r) && r[idx]
}

func processCSS(input, mode, indentUnit string) (string, error) {
	tokens, err := lexCSS(input)
	if err != nil {
		return "", err
	}
	if err := validateCSSBalance(tokens); err != nil {
		return "", err
	}
	if mode == "minify" {
		return minifyCSS(tokens), nil
	}
	return beautifyCSS(tokens, indentUnit), nil
}

func minifyCSS(tokens []cssToken) string {
	// Filter out comments, track spaces cleanly.
	var clean []cssToken
	for _, t := range tokens {
		if t.kind == cssComment {
			continue
		}
		if t.kind == cssSpace && len(clean) > 0 && clean[len(clean)-1].kind == cssSpace {
			continue
		}
		clean = append(clean, t)
	}
	for len(clean) > 0 && clean[0].kind == cssSpace {
		clean = clean[1:]
	}
	for len(clean) > 0 && clean[len(clean)-1].kind == cssSpace {
		clean = clean[:len(clean)-1]
	}

	var b strings.Builder
	var mathStack []bool
	inMath := func() bool {
		for _, m := range mathStack {
			if m {
				return true
			}
		}
		return false
	}

	n := len(clean)
	blockStart := newCSSBlockStarts(clean)
	for i := range n {
		t := clean[i]
		if t.kind == cssPunct && t.raw == "(" {
			isM := i > 0 && clean[i-1].kind == cssWord && isMathFunc(clean[i-1].raw)
			mathStack = append(mathStack, isM)
			b.WriteByte('(')
			continue
		}
		if t.kind == cssPunct && t.raw == ")" {
			if len(mathStack) > 0 {
				mathStack = mathStack[:len(mathStack)-1]
			}
			b.WriteByte(')')
			continue
		}
		if t.kind == cssPunct && t.raw == ";" {
			// Drop redundant semicolon immediately before '}'
			next := i + 1
			for next < n && clean[next].kind == cssSpace {
				next++
			}
			if next < n && clean[next].kind == cssPunct && clean[next].raw == "}" {
				continue
			}
			b.WriteByte(';')
			continue
		}
		if t.kind == cssSpace {
			if i == 0 || i+1 >= n {
				continue
			}
			prev := clean[i-1]
			next := clean[i+1]
			// Always preserve spaces around + and - (and * /) inside calc/min/max/clamp!
			if inMath() && ((prev.kind == cssOp && (prev.raw == "+" || prev.raw == "-" || prev.raw == "*" || prev.raw == "/")) ||
				(next.kind == cssOp && (next.raw == "+" || next.raw == "-" || next.raw == "*" || next.raw == "/"))) {
				b.WriteByte(' ')
				continue
			}
			// Drop spaces adjacent to structural punctuation
			if prev.kind == cssPunct && (prev.raw == "{" || prev.raw == "}" || prev.raw == ";" || prev.raw == "," || prev.raw == ":" || prev.raw == "(" || prev.raw == "[") {
				continue
			}
			if next.kind == cssPunct && (next.raw == "{" || next.raw == "}" || next.raw == ";" || next.raw == "," || next.raw == ")" || next.raw == "]") {
				continue
			}
			// Drop space around selector combinators > ~ + (outside math)
			if !inMath() && ((prev.kind == cssOp && (prev.raw == ">" || prev.raw == "~" || prev.raw == "+")) ||
				(next.kind == cssOp && (next.raw == ">" || next.raw == "~" || next.raw == "+"))) {
				continue
			}
			// Space before ':' only if in selector? Never drop space before pseudo-class like `div :hover`!
			if next.kind == cssPunct && next.raw == ":" {
				// If in a declaration block (not followed by '{'), drop space before ':'
				if !blockStart.at(i + 1) {
					continue
				}
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteString(t.raw)
	}
	return b.String()
}

func beautifyCSS(tokens []cssToken, indentUnit string) string {
	blockStart := newCSSBlockStarts(tokens)
	var b strings.Builder
	indent := 0
	lineStart := true
	inDecl := false
	var mathStack []bool
	inMath := func() bool {
		for _, m := range mathStack {
			if m {
				return true
			}
		}
		return false
	}

	writeIndent := func(level int) {
		for range level {
			b.WriteString(indentUnit)
		}
	}
	newline := func(level int) {
		s := b.String()
		trimmed := strings.TrimRight(s, " ")
		if len(trimmed) != len(s) {
			b.Reset()
			b.WriteString(trimmed)
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		writeIndent(level)
		lineStart = true
	}

	n := len(tokens)
	for i := range n {
		t := tokens[i]
		if t.kind == cssSpace {
			if lineStart || i+1 >= n {
				continue
			}
			next := tokens[i+1]
			if next.kind == cssPunct && (next.raw == ";" || next.raw == "," || next.raw == ")" || next.raw == "}" || next.raw == "]") {
				continue
			}
			// Avoid double spaces
			s := b.String()
			if s != "" && s[len(s)-1] != ' ' && s[len(s)-1] != '(' && s[len(s)-1] != '[' {
				b.WriteByte(' ')
			}
			continue
		}
		if t.kind == cssComment {
			if !lineStart {
				b.WriteByte(' ')
			}
			b.WriteString(t.raw)
			lineStart = false
			// Put next token on a new line if comment was at top level or between rules/declarations
			newline(indent)
			continue
		}
		if t.kind == cssPunct && t.raw == "(" {
			isM := i > 0 && tokens[i-1].kind == cssWord && isMathFunc(tokens[i-1].raw)
			mathStack = append(mathStack, isM)
			b.WriteByte('(')
			lineStart = false
			continue
		}
		if t.kind == cssPunct && t.raw == ")" {
			if len(mathStack) > 0 {
				mathStack = mathStack[:len(mathStack)-1]
			}
			b.WriteByte(')')
			lineStart = false
			continue
		}
		if t.kind == cssPunct && t.raw == "{" {
			s := b.String()
			if !lineStart && s != "" && s[len(s)-1] != ' ' {
				b.WriteByte(' ')
			}
			b.WriteByte('{')
			indent++
			inDecl = false
			newline(indent)
			continue
		}
		if t.kind == cssPunct && t.raw == "}" {
			if indent > 0 {
				indent--
			}
			inDecl = false
			newline(indent)
			b.WriteByte('}')
			lineStart = false
			// Look ahead for more non-space tokens
			next := i + 1
			for next < n && tokens[next].kind == cssSpace {
				next++
			}
			if next < n {
				switch {
				case tokens[next].kind == cssPunct && tokens[next].raw == "}":
					// Closing outer block next
				case indent == 0:
					b.WriteString("\n\n")
					lineStart = true
				default:
					newline(indent)
				}
			}
			continue
		}
		if t.kind == cssPunct && t.raw == ";" {
			b.WriteByte(';')
			inDecl = false
			next := i + 1
			for next < n && tokens[next].kind == cssSpace {
				next++
			}
			if next < n && (tokens[next].kind != cssPunct || tokens[next].raw != "}") {
				newline(indent)
			}
			continue
		}
		if t.kind == cssPunct && t.raw == ":" {
			b.WriteByte(':')
			lineStart = false
			// Add space after ':' in declarations (or media query parens like (min-width: 48rem))
			if len(mathStack) > 0 || (indent > 0 && !blockStart.at(i+1)) {
				inDecl = true
				b.WriteByte(' ')
			}
			continue
		}
		if t.kind == cssPunct && t.raw == "," {
			b.WriteByte(',')
			lineStart = false
			switch {
			case inDecl || len(mathStack) > 0:
				b.WriteByte(' ')
			case blockStart.at(i + 1):
				newline(indent)
			default:
				b.WriteByte(' ')
			}
			continue
		}
		if t.kind == cssOp && inMath() {
			s := b.String()
			if s != "" && s[len(s)-1] != ' ' && s[len(s)-1] != '(' {
				b.WriteByte(' ')
			}
			b.WriteString(t.raw)
			b.WriteByte(' ')
			lineStart = false
			continue
		}
		b.WriteString(t.raw)
		lineStart = false
	}

	return strings.TrimRight(b.String(), " \t\n")
}

// -----------------------------------------------------------------------------
// JavaScript Engine
// -----------------------------------------------------------------------------

type jsTokKind int

const (
	jsWord jsTokKind = iota
	jsNumber
	jsString
	jsTemplate
	jsRegex
	jsLineComment
	jsBlockComment
	jsOp
	jsPunct
)

type jsToken struct {
	kind           jsTokKind
	raw            string
	offset         int
	line           int
	col            int
	precededByLine bool
}

var jsRegexPrevKeywords = map[string]bool{
	"return": true, "case": true, "throw": true, "in": true, "instanceof": true,
	"typeof": true, "void": true, "delete": true, "new": true, "of": true,
	"await": true, "yield": true, "do": true, "else": true,
}

func canStartRegex(prev *jsToken) bool {
	if prev == nil {
		return true
	}
	switch prev.kind {
	case jsOp:
		return prev.raw != "++" && prev.raw != "--"
	case jsPunct:
		return prev.raw == "(" || prev.raw == "[" || prev.raw == "{" || prev.raw == "," || prev.raw == ";" || prev.raw == ":"
	case jsWord:
		return jsRegexPrevKeywords[prev.raw]
	default:
		return false
	}
}

func isJSIdentStart(b byte) bool {
	return isAlpha(b) || b == '_' || b == '$' || b >= 0x80
}

func isJSIdentPart(b byte) bool {
	return isJSIdentStart(b) || isDigit(b)
}

func lexJS(input string) ([]jsToken, error) {
	var tokens []jsToken
	n := len(input)
	i := 0
	line, col := 1, 1
	sawNewline := false
	var lastSig *jsToken

	advance := func(count int) {
		for range count {
			if input[i] == '\n' {
				line++
				col = 1
			} else {
				col++
			}
			i++
		}
	}

	var scanTemplate func(startOff, startLine, startCol, nest int) error
	scanTemplate = func(startOff, startLine, startCol, nest int) error {
		// input[i] is '`'
		if nest > MaxTemplateDepth {
			return &SyntaxError{Detail: fmt.Sprintf("template literals nested deeper than %d levels", MaxTemplateDepth), Offset: startOff, Line: startLine, Column: startCol}
		}
		advance(1)
		for i < n {
			if input[i] == '\\' && i+1 < n {
				advance(2)
				continue
			}
			if input[i] == '`' {
				advance(1)
				return nil
			}
			if input[i] == '$' && i+1 < n && input[i+1] == '{' {
				advance(2)
				depth := 1
				for i < n && depth > 0 {
					c := input[i]
					if c == '\\' && i+1 < n {
						advance(2)
						continue
					}
					if c == '\'' || c == '"' {
						q := c
						qOff, qLine, qCol := i, line, col
						advance(1)
						closed := false
						for i < n {
							if input[i] == '\\' && i+1 < n {
								advance(2)
								continue
							}
							if input[i] == '\n' {
								break
							}
							if input[i] == q {
								advance(1)
								closed = true
								break
							}
							advance(1)
						}
						if !closed {
							return &SyntaxError{Detail: "unclosed string literal in template expression", Offset: qOff, Line: qLine, Column: qCol}
						}
						continue
					}
					if c == '`' {
						if err := scanTemplate(i, line, col, nest+1); err != nil {
							return err
						}
						continue
					}
					if c == '/' && i+1 < n && input[i+1] == '/' {
						advance(2)
						for i < n && input[i] != '\n' {
							advance(1)
						}
						continue
					}
					if c == '/' && i+1 < n && input[i+1] == '*' {
						cOff, cLine, cCol := i, line, col
						advance(2)
						closed := false
						for i < n {
							if input[i] == '*' && i+1 < n && input[i+1] == '/' {
								advance(2)
								closed = true
								break
							}
							advance(1)
						}
						if !closed {
							return &SyntaxError{Detail: "unclosed block comment", Offset: cOff, Line: cLine, Column: cCol}
						}
						continue
					}
					switch c {
					case '{':
						depth++
					case '}':
						depth--
					}
					advance(1)
				}
				if depth > 0 {
					return &SyntaxError{Detail: "unclosed template expression '${'", Offset: startOff, Line: startLine, Column: startCol}
				}
				continue
			}
			advance(1)
		}
		return &SyntaxError{Detail: "unclosed template literal", Offset: startOff, Line: startLine, Column: startCol}
	}

	for i < n {
		b := input[i]
		if isSpace(b) {
			if b == '\n' || b == '\r' {
				sawNewline = true
			}
			advance(1)
			continue
		}

		startOff, startLine, startCol := i, line, col
		preNL := sawNewline
		sawNewline = false

		// Line comment //
		if b == '/' && i+1 < n && input[i+1] == '/' {
			advance(2)
			for i < n && input[i] != '\n' {
				advance(1)
			}
			raw := strings.TrimRight(input[startOff:i], "\r")
			tokens = append(tokens, jsToken{kind: jsLineComment, raw: raw, offset: startOff, line: startLine, col: startCol, precededByLine: preNL})
			continue
		}

		// Block comment /* ... */
		if b == '/' && i+1 < n && input[i+1] == '*' {
			advance(2)
			closed := false
			for i < n {
				if input[i] == '*' && i+1 < n && input[i+1] == '/' {
					advance(2)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{Detail: "unclosed JavaScript block comment", Offset: startOff, Line: startLine, Column: startCol}
			}
			tokens = append(tokens, jsToken{kind: jsBlockComment, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol, precededByLine: preNL})
			continue
		}

		// Regex literal /.../flags
		if b == '/' && canStartRegex(lastSig) {
			advance(1)
			inClass := false
			closed := false
			for i < n {
				if input[i] == '\n' || input[i] == '\r' {
					break
				}
				if input[i] == '\\' && i+1 < n && input[i+1] != '\n' && input[i+1] != '\r' {
					advance(2)
					continue
				}
				if input[i] == '[' {
					inClass = true
					advance(1)
					continue
				}
				if input[i] == ']' {
					inClass = false
					advance(1)
					continue
				}
				if input[i] == '/' && !inClass {
					advance(1)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{Detail: "unclosed regular expression literal", Offset: startOff, Line: startLine, Column: startCol}
			}
			for i < n && isAlpha(input[i]) {
				advance(1)
			}
			tok := jsToken{kind: jsRegex, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
			tokens = append(tokens, tok)
			lastSig = &tokens[len(tokens)-1]
			continue
		}

		// String literal
		if b == '"' || b == '\'' {
			quote := b
			advance(1)
			closed := false
			for i < n {
				if input[i] == '\\' && i+1 < n {
					advance(2)
					continue
				}
				if input[i] == '\n' {
					break
				}
				if input[i] == quote {
					advance(1)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{Detail: "unclosed JavaScript string literal", Offset: startOff, Line: startLine, Column: startCol}
			}
			tok := jsToken{kind: jsString, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
			tokens = append(tokens, tok)
			lastSig = &tokens[len(tokens)-1]
			continue
		}

		// Template literal
		if b == '`' {
			if err := scanTemplate(startOff, startLine, startCol, 0); err != nil {
				return nil, err
			}
			tok := jsToken{kind: jsTemplate, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
			tokens = append(tokens, tok)
			lastSig = &tokens[len(tokens)-1]
			continue
		}

		// Numbers
		if isDigit(b) || (b == '.' && i+1 < n && isDigit(input[i+1])) {
			advance(1)
			for i < n && (isDigit(input[i]) || isAlpha(input[i]) || input[i] == '_' || input[i] == '.') {
				if (input[i] == 'e' || input[i] == 'E') && i+1 < n && (input[i+1] == '+' || input[i+1] == '-') {
					advance(2)
					continue
				}
				advance(1)
			}
			tok := jsToken{kind: jsNumber, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
			tokens = append(tokens, tok)
			lastSig = &tokens[len(tokens)-1]
			continue
		}

		// Identifiers / keywords
		if isJSIdentStart(b) {
			advance(1)
			for i < n && isJSIdentPart(input[i]) {
				advance(1)
			}
			tok := jsToken{kind: jsWord, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
			tokens = append(tokens, tok)
			lastSig = &tokens[len(tokens)-1]
			continue
		}

		// Punctuation
		if b == '{' || b == '}' || b == '(' || b == ')' || b == '[' || b == ']' || b == ';' || b == ',' || b == ':' {
			advance(1)
			tok := jsToken{kind: jsPunct, raw: string(b), offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
			tokens = append(tokens, tok)
			lastSig = &tokens[len(tokens)-1]
			continue
		}

		// Multi-char operators
		if op := matchJSOp(input, i); op != "" {
			advance(len(op))
			kind := jsOp
			if op == "." {
				kind = jsPunct
			}
			tok := jsToken{kind: kind, raw: op, offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
			tokens = append(tokens, tok)
			lastSig = &tokens[len(tokens)-1]
			continue
		}

		advance(1)
		tok := jsToken{kind: jsOp, raw: string(b), offset: startOff, line: startLine, col: startCol, precededByLine: preNL}
		tokens = append(tokens, tok)
		lastSig = &tokens[len(tokens)-1]
	}

	return tokens, nil
}

func matchJSOp(s string, pos int) string {
	rem := s[pos:]
	for _, op := range []string{
		">>>=",
		"===", "!==", ">>>", "<<=", ">>=", "**=", "&&=", "||=", "??=", "...",
		"=>", "?.", "??", "&&", "||", "==", "!=", "<=", ">=", "++", "--", "**", "<<", ">>",
		"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=",
	} {
		if strings.HasPrefix(rem, op) {
			return op
		}
	}
	return string(s[pos])
}

func validateJSBalance(tokens []jsToken) error {
	var stack []jsToken
	match := map[string]string{")": "(", "}": "{", "]": "["}
	for _, tok := range tokens {
		if tok.kind != jsPunct {
			continue
		}
		switch tok.raw {
		case "{", "(", "[":
			stack = append(stack, tok)
		case "}", ")", "]":
			if len(stack) == 0 || stack[len(stack)-1].raw != match[tok.raw] {
				return &SyntaxError{
					Detail: fmt.Sprintf("unexpected '%s' in JavaScript", tok.raw),
					Offset: tok.offset,
					Line:   tok.line,
					Column: tok.col,
				}
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		open := stack[len(stack)-1]
		return &SyntaxError{
			Detail: fmt.Sprintf("unclosed '%s' in JavaScript", open.raw),
			Offset: open.offset,
			Line:   open.line,
			Column: open.col,
		}
	}
	return nil
}

func processJS(input, mode, indentUnit string) (string, error) {
	tokens, err := lexJS(input)
	if err != nil {
		return "", err
	}
	if err := validateJSBalance(tokens); err != nil {
		return "", err
	}
	if mode == "minify" {
		return minifyJS(tokens), nil
	}
	return beautifyJS(tokens, indentUnit), nil
}

func isJSWordLike(k jsTokKind) bool {
	return k == jsWord || k == jsNumber
}

func minifyJS(tokens []jsToken) string {
	var b strings.Builder
	var prev *jsToken
	for i := range tokens {
		tok := tokens[i]
		if tok.kind == jsLineComment || tok.kind == jsBlockComment {
			continue
		}
		if prev != nil {
			if needsJSMinifyNewline(*prev, tok) {
				b.WriteByte('\n')
			} else if needsJSMinifySpace(*prev, tok) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(tok.raw)
		prev = &tokens[i]
	}
	return b.String()
}

func needsJSMinifyNewline(prev, cur jsToken) bool {
	if !cur.precededByLine {
		return false
	}
	// Preserve ASI boundaries when original source had a newline without semicolon
	if prev.kind == jsWord && (prev.raw == "return" || prev.raw == "throw" || prev.raw == "break" || prev.raw == "continue" || prev.raw == "yield") {
		if cur.kind != jsPunct || (cur.raw != ";" && cur.raw != "}" && cur.raw != ")") {
			return true
		}
	}
	// Statement boundary after value / closing delimiter when next token starts a new statement
	if prev.kind == jsWord || prev.kind == jsNumber || prev.kind == jsString || prev.kind == jsTemplate || prev.kind == jsRegex ||
		(prev.kind == jsPunct && (prev.raw == ")" || prev.raw == "]" || prev.raw == "}")) ||
		(prev.kind == jsOp && (prev.raw == "++" || prev.raw == "--")) {
		if cur.kind == jsWord && cur.raw != "else" && cur.raw != "catch" && cur.raw != "finally" && cur.raw != "while" && cur.raw != "in" && cur.raw != "instanceof" && cur.raw != "of" {
			// Avoid breaking `else\nif` or `export\nfunction` — wait: if prev is keyword like `export`, `const`, `let`, `var`, `return`, `async`, `function`, `class`, `new`, `await`, `typeof`, `void`, `delete`, `case`, `import`, `from`, `as`, `if`, `else`, `try`, `catch`, `finally`, `for`, `while`, `switch`
			if prev.kind == jsWord && jsNonTerminatingKeywords[prev.raw] {
				return false
			}
			return true
		}
	}
	return false
}

var jsNonTerminatingKeywords = map[string]bool{
	"const": true, "let": true, "var": true, "function": true, "class": true,
	"export": true, "default": true, "import": true, "from": true, "as": true,
	"async": true, "await": true, "new": true, "typeof": true, "void": true,
	"delete": true, "in": true, "instanceof": true, "of": true, "case": true,
	"else": true, "do": true, "try": true, "catch": true, "finally": true,
	"if": true, "for": true, "while": true, "switch": true, "extends": true,
	"static": true, "get": true, "set": true,
}

func needsJSMinifySpace(prev, cur jsToken) bool {
	if isJSWordLike(prev.kind) && isJSWordLike(cur.kind) {
		return true
	}
	if prev.kind == jsWord && (cur.kind == jsString || cur.kind == jsTemplate || cur.kind == jsRegex) {
		return prev.raw == "return" || prev.raw == "throw" || prev.raw == "case" || prev.raw == "in" || prev.raw == "of" || prev.raw == "typeof" || prev.raw == "void" || prev.raw == "delete" || prev.raw == "new" || prev.raw == "from" || prev.raw == "import" || prev.raw == "export" || prev.raw == "default"
	}
	if (prev.kind == jsString || prev.kind == jsTemplate || prev.kind == jsRegex) && isJSWordLike(cur.kind) {
		return true
	}
	// Prevent merging +/+ -> ++, -/- -> --, / /regex/ -> //
	if prev.kind == jsOp && cur.kind == jsOp {
		a, c := prev.raw[len(prev.raw)-1], cur.raw[0]
		if (a == '+' && c == '+') || (a == '-' && c == '-') || (a == '/' && (c == '/' || c == '*')) {
			return true
		}
	}
	if prev.kind == jsOp && prev.raw == "/" && cur.kind == jsRegex {
		return true
	}
	return false
}

var jsControlKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "with": true,
}

var jsSpaceOpBinary = map[string]bool{
	"=": true, "+=": true, "-=": true, "*=": true, "/=": true, "%=": true,
	"==": true, "!=": true, "===": true, "!==": true, "<": true, ">": true,
	"<=": true, ">=": true, "&&": true, "||": true, "??": true, "=>": true,
	"+": true, "-": true, "*": true, "/": true, "%": true, "**": true,
	"&": true, "|": true, "^": true, "<<": true, ">>": true, ">>>": true,
	"?": true,
}

func isUnaryJS(prev *jsToken, op string) bool {
	if op != "+" && op != "-" && op != "!" && op != "~" {
		return false
	}
	if prev == nil {
		return true
	}
	if prev.kind == jsOp && prev.raw != "++" && prev.raw != "--" {
		return true
	}
	if prev.kind == jsPunct && prev.raw != ")" && prev.raw != "]" && prev.raw != "}" {
		return true
	}
	if prev.kind == jsWord && (jsRegexPrevKeywords[prev.raw] || jsNonTerminatingKeywords[prev.raw]) {
		return true
	}
	return false
}

func beautifyJS(tokens []jsToken, indentUnit string) string {
	var b strings.Builder
	indent := 0
	parenDepth := 0
	lineStart := true
	var prev *jsToken

	writeIndent := func(level int) {
		for range level {
			b.WriteString(indentUnit)
		}
	}
	newline := func(level int) {
		s := b.String()
		trimmed := strings.TrimRight(s, " ")
		if len(trimmed) != len(s) {
			b.Reset()
			b.WriteString(trimmed)
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		writeIndent(level)
		lineStart = true
	}

	n := len(tokens)
	for i := range n {
		tok := tokens[i]

		if tok.kind == jsLineComment {
			if !lineStart {
				b.WriteByte(' ')
			}
			b.WriteString(tok.raw)
			lineStart = false
			if i+1 < n {
				newline(indent)
			}
			continue
		}
		if tok.kind == jsBlockComment {
			if !lineStart {
				b.WriteByte(' ')
			}
			b.WriteString(tok.raw)
			lineStart = false
			if i+1 < n && tokens[i+1].precededByLine {
				newline(indent)
			}
			continue
		}

		if tok.kind == jsPunct && tok.raw == "(" {
			if !lineStart && prev != nil && ((prev.kind == jsWord && (jsControlKeywords[prev.raw] || jsNonTerminatingKeywords[prev.raw])) || (prev.kind == jsOp && jsSpaceOpBinary[prev.raw])) {
				b.WriteByte(' ')
			}
			parenDepth++
			b.WriteByte('(')
			lineStart = false
			prev = &tokens[i]
			continue
		}
		if tok.kind == jsPunct && tok.raw == ")" {
			if parenDepth > 0 {
				parenDepth--
			}
			b.WriteByte(')')
			lineStart = false
			prev = &tokens[i]
			continue
		}
		if tok.kind == jsPunct && tok.raw == "{" {
			if !lineStart && prev != nil && (prev.kind != jsPunct || (prev.raw != "(" && prev.raw != "[")) {
				b.WriteByte(' ')
			}
			b.WriteByte('{')
			lineStart = false
			prev = &tokens[i]
			// Keep empty `{}` on one line
			if i+1 < n && tokens[i+1].kind == jsPunct && tokens[i+1].raw == "}" {
				continue
			}
			indent++
			newline(indent)
			continue
		}
		if tok.kind == jsPunct && tok.raw == "}" {
			if prev != nil && prev.kind == jsPunct && prev.raw == "{" {
				b.WriteByte('}')
				lineStart = false
				prev = &tokens[i]
				continue
			}
			if indent > 0 {
				indent--
			}
			newline(indent)
			b.WriteByte('}')
			lineStart = false
			prev = &tokens[i]
			if i+1 < n {
				nxt := tokens[i+1]
				switch {
				case nxt.kind == jsPunct && (nxt.raw == ";" || nxt.raw == "," || nxt.raw == ")" || nxt.raw == "]"):
					// Stay inline before closing punctuation
				case nxt.kind == jsWord && (nxt.raw == "else" || nxt.raw == "catch" || nxt.raw == "finally" || nxt.raw == "while"):
					b.WriteByte(' ')
				default:
					newline(indent)
				}
			}
			continue
		}
		if tok.kind == jsPunct && tok.raw == ";" {
			b.WriteByte(';')
			lineStart = false
			prev = &tokens[i]
			if parenDepth > 0 {
				b.WriteByte(' ')
			} else if i+1 < n && (tokens[i+1].kind != jsPunct || tokens[i+1].raw != "}") {
				newline(indent)
			}
			continue
		}
		if tok.kind == jsPunct && tok.raw == "," {
			b.WriteString(", ")
			lineStart = false
			prev = &tokens[i]
			continue
		}
		if tok.kind == jsPunct && tok.raw == ":" {
			b.WriteString(": ")
			lineStart = false
			prev = &tokens[i]
			continue
		}
		if tok.kind == jsPunct && (tok.raw == "." || tok.raw == "[" || tok.raw == "]") {
			b.WriteString(tok.raw)
			lineStart = false
			prev = &tokens[i]
			continue
		}

		// Operators
		if tok.kind == jsOp {
			if tok.raw == "++" || tok.raw == "--" || tok.raw == "?." || tok.raw == "..." || isUnaryJS(prev, tok.raw) {
				if !lineStart && prev != nil && prev.kind == jsWord && (prev.raw == "return" || prev.raw == "throw" || prev.raw == "case" || prev.raw == "yield") {
					b.WriteByte(' ')
				}
				b.WriteString(tok.raw)
				lineStart = false
				prev = &tokens[i]
				continue
			}
			if jsSpaceOpBinary[tok.raw] {
				if !lineStart {
					s := b.String()
					if s != "" && s[len(s)-1] != ' ' {
						b.WriteByte(' ')
					}
				}
				b.WriteString(tok.raw)
				b.WriteByte(' ')
				lineStart = false
				prev = &tokens[i]
				continue
			}
		}

		// Word / literal / regex / template
		if !lineStart && prev != nil {
			s := b.String()
			lastCh := byte(0)
			if s != "" {
				lastCh = s[len(s)-1]
			}
			prevTightOp := prev.kind == jsOp && (prev.raw == "!" || prev.raw == "~" || prev.raw == "++" || prev.raw == "--" || prev.raw == "?." || prev.raw == "..." || isUnaryJS(nil, prev.raw))
			if lastCh != ' ' && lastCh != '(' && lastCh != '[' && lastCh != '.' && !prevTightOp {
				if isJSWordLike(prev.kind) || prev.kind == jsPunct && prev.raw == ")" {
					b.WriteByte(' ')
				}
			}
		}
		b.WriteString(tok.raw)
		lineStart = false
		prev = &tokens[i]
	}

	return strings.TrimRight(b.String(), " \t\n")
}

// -----------------------------------------------------------------------------
// HTML Engine
// -----------------------------------------------------------------------------

type htmlTokKind int

const (
	htmlDoctype htmlTokKind = iota
	htmlComment
	htmlOpenTag
	htmlCloseTag
	htmlSelfCloseTag
	htmlRawElement // <pre>, <textarea>, <script>, <style>
	htmlText
)

type htmlToken struct {
	kind     htmlTokKind
	tag      string // lower-case tag name for tag/raw tokens
	raw      string // full tag text or text content
	openTag  string // for htmlRawElement
	inner    string // for htmlRawElement
	closeTag string // for htmlRawElement
	offset   int
	line     int
	col      int
}

var htmlVoidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var htmlRawTags = map[string]bool{
	"pre": true, "textarea": true, "script": true, "style": true,
}

var htmlInlineTags = map[string]bool{
	"a": true, "abbr": true, "b": true, "bdi": true, "bdo": true, "br": true,
	"cite": true, "code": true, "data": true, "dfn": true, "em": true, "i": true,
	"kbd": true, "mark": true, "q": true, "s": true, "samp": true, "small": true,
	"span": true, "strong": true, "sub": true, "sup": true, "time": true, "u": true,
	"var": true, "wbr": true,
}

func lexHTML(input string) ([]htmlToken, error) {
	var tokens []htmlToken
	n := len(input)
	i := 0

	for i < n {
		if input[i] != '<' {
			start := i
			for i < n && input[i] != '<' {
				i++
			}
			line, col := lineColAt(input, start)
			tokens = append(tokens, htmlToken{kind: htmlText, raw: input[start:i], offset: start, line: line, col: col})
			continue
		}

		start := i
		startLine, startCol := lineColAt(input, start)

		// Comment <!-- ... -->
		if strings.HasPrefix(input[i:], "<!--") {
			end := strings.Index(input[i+4:], "-->")
			if end < 0 {
				return nil, &SyntaxError{Detail: "unclosed HTML comment", Offset: start, Line: startLine, Column: startCol}
			}
			i = i + 4 + end + 3
			tokens = append(tokens, htmlToken{kind: htmlComment, raw: input[start:i], offset: start, line: startLine, col: startCol})
			continue
		}

		// DOCTYPE <!DOCTYPE ...>
		if i+2 < n && input[i+1] == '!' {
			end := strings.IndexByte(input[i:], '>')
			if end < 0 {
				return nil, &SyntaxError{Detail: "unclosed HTML declaration", Offset: start, Line: startLine, Column: startCol}
			}
			i += end + 1
			tokens = append(tokens, htmlToken{kind: htmlDoctype, raw: input[start:i], offset: start, line: startLine, col: startCol})
			continue
		}

		// Closing tag </tag>
		if i+1 < n && input[i+1] == '/' {
			j := i + 2
			for j < n && isSpace(input[j]) {
				j++
			}
			nameStart := j
			for j < n && !isSpace(input[j]) && input[j] != '>' {
				j++
			}
			tagName := strings.ToLower(input[nameStart:j])
			for j < n && isSpace(input[j]) {
				j++
			}
			if j >= n || input[j] != '>' || tagName == "" {
				return nil, &SyntaxError{Detail: "malformed or unclosed HTML closing tag", Offset: start, Line: startLine, Column: startCol}
			}
			i = j + 1
			tokens = append(tokens, htmlToken{kind: htmlCloseTag, tag: tagName, raw: "</" + tagName + ">", offset: start, line: startLine, col: startCol})
			continue
		}

		// Opening tag <tag ...>
		j := i + 1
		if j >= n || !isAlpha(input[j]) {
			return nil, &SyntaxError{Detail: "unexpected '<' in HTML", Offset: start, Line: startLine, Column: startCol}
		}
		nameStart := j
		for j < n && (isAlpha(input[j]) || isDigit(input[j]) || input[j] == '-' || input[j] == ':') {
			j++
		}
		tagName := strings.ToLower(input[nameStart:j])
		closed := false
		for j < n {
			if input[j] == '"' || input[j] == '\'' {
				q := input[j]
				qLine, qCol := lineColAt(input, j)
				qOff := j
				j++
				qClosed := false
				for j < n {
					if input[j] == q {
						j++
						qClosed = true
						break
					}
					j++
				}
				if !qClosed {
					return nil, &SyntaxError{Detail: "unclosed HTML attribute quote", Offset: qOff, Line: qLine, Column: qCol}
				}
				continue
			}
			if input[j] == '>' {
				j++
				closed = true
				break
			}
			j++
		}
		if !closed {
			return nil, &SyntaxError{Detail: fmt.Sprintf("unclosed HTML tag <%s>", tagName), Offset: start, Line: startLine, Column: startCol}
		}
		rawTag := input[start:j]
		i = j

		// Raw content elements (<pre>, <textarea>, <script>, <style>)
		if htmlRawTags[tagName] && !strings.HasSuffix(strings.TrimSpace(rawTag[:len(rawTag)-1]), "/") {
			closeNeedle := "</" + tagName
			lowerRest := strings.ToLower(input[i:])
			found := -1
			searchFrom := 0
			for {
				idx := strings.Index(lowerRest[searchFrom:], closeNeedle)
				if idx < 0 {
					break
				}
				abs := searchFrom + idx
				after := abs + len(closeNeedle)
				// Must be followed by optional spaces and '>'
				k := after
				for k < len(lowerRest) && isSpace(lowerRest[k]) {
					k++
				}
				if k < len(lowerRest) && lowerRest[k] == '>' {
					found = abs
					closeEnd := k + 1
					inner := input[i : i+found]
					closeRaw := "</" + tagName + ">"
					i += closeEnd
					tokens = append(tokens, htmlToken{
						kind:     htmlRawElement,
						tag:      tagName,
						openTag:  normalizeTagSpaces(rawTag),
						inner:    inner,
						closeTag: closeRaw,
						offset:   start,
						line:     startLine,
						col:      startCol,
					})
					break
				}
				searchFrom = after
			}
			if found < 0 {
				return nil, &SyntaxError{Detail: fmt.Sprintf("unclosed <%s> element", tagName), Offset: start, Line: startLine, Column: startCol}
			}
			continue
		}

		isSelfClose := strings.HasSuffix(strings.TrimSpace(rawTag[:len(rawTag)-1]), "/") || htmlVoidTags[tagName]
		kind := htmlOpenTag
		if isSelfClose {
			kind = htmlSelfCloseTag
		}
		tokens = append(tokens, htmlToken{
			kind:   kind,
			tag:    tagName,
			raw:    normalizeTagSpaces(rawTag),
			offset: start,
			line:   startLine,
			col:    startCol,
		})
	}

	return tokens, nil
}

func normalizeTagSpaces(tag string) string {
	// Collapse whitespace outside quoted attribute values inside a single tag.
	var b strings.Builder
	inQuote := byte(0)
	prevSpace := false
	for i := 0; i < len(tag); i++ {
		c := tag[i]
		if inQuote != 0 {
			b.WriteByte(c)
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			prevSpace = false
			b.WriteByte(c)
			continue
		}
		if isSpace(c) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if c == '>' && prevSpace {
			// Drop space directly before '>' unless it is ' />'
			s := b.String()
			if s != "" && s[len(s)-1] == ' ' {
				b.Reset()
				b.WriteString(s[:len(s)-1])
			}
		}
		prevSpace = false
		b.WriteByte(c)
	}
	return b.String()
}

func validateHTMLBalance(tokens []htmlToken) error {
	var stack []htmlToken
	for _, tok := range tokens {
		switch tok.kind {
		case htmlOpenTag:
			stack = append(stack, tok)
		case htmlCloseTag:
			if len(stack) == 0 {
				return &SyntaxError{
					Detail: fmt.Sprintf("unexpected closing tag </%s>", tok.tag),
					Offset: tok.offset,
					Line:   tok.line,
					Column: tok.col,
				}
			}
			top := stack[len(stack)-1]
			if top.tag != tok.tag {
				return &SyntaxError{
					Detail: fmt.Sprintf("mismatched closing tag </%s>, expected </%s>", tok.tag, top.tag),
					Offset: tok.offset,
					Line:   tok.line,
					Column: tok.col,
				}
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		open := stack[len(stack)-1]
		return &SyntaxError{
			Detail: fmt.Sprintf("unclosed HTML tag <%s>", open.tag),
			Offset: open.offset,
			Line:   open.line,
			Column: open.col,
		}
	}
	return nil
}

func collapseSpaces(s string) string {
	var b strings.Builder
	inSp := false
	for i := 0; i < len(s); i++ {
		if isSpace(s[i]) {
			if !inSp {
				b.WriteByte(' ')
				inSp = true
			}
		} else {
			inSp = false
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func isScriptJS(openTag string) bool {
	lower := strings.ToLower(openTag)
	if !strings.Contains(lower, "type=") {
		return true
	}
	return strings.Contains(lower, "javascript") || strings.Contains(lower, "module") || strings.Contains(lower, "ecmascript")
}

func processHTML(input, mode, indentUnit string) (string, error) {
	tokens, err := lexHTML(input)
	if err != nil {
		return "", err
	}
	if err := validateHTMLBalance(tokens); err != nil {
		return "", err
	}
	if mode == "minify" {
		return minifyHTML(tokens)
	}
	return beautifyHTML(tokens, indentUnit)
}

func minifyHTML(tokens []htmlToken) (string, error) {
	var b strings.Builder
	for i, tok := range tokens {
		switch tok.kind {
		case htmlComment:
			continue
		case htmlDoctype, htmlOpenTag, htmlCloseTag, htmlSelfCloseTag:
			b.WriteString(tok.raw)
		case htmlRawElement:
			inner := tok.inner
			if tok.tag == "style" && strings.TrimSpace(inner) != "" {
				m, err := processCSS(inner, "minify", "  ")
				if err != nil {
					return "", err
				}
				inner = m
			} else if tok.tag == "script" && strings.TrimSpace(inner) != "" && isScriptJS(tok.openTag) {
				m, err := processJS(inner, "minify", "  ")
				if err != nil {
					return "", err
				}
				inner = m
			}
			b.WriteString(tok.openTag)
			b.WriteString(inner)
			b.WriteString(tok.closeTag)
		case htmlText:
			collapsed := collapseSpaces(tok.raw)
			if collapsed == " " {
				// Keep single space only between inline elements
				prevInline := i > 0 && ((tokens[i-1].kind == htmlCloseTag || tokens[i-1].kind == htmlOpenTag || tokens[i-1].kind == htmlSelfCloseTag) && htmlInlineTags[tokens[i-1].tag])
				nextInline := i+1 < len(tokens) && ((tokens[i+1].kind == htmlOpenTag || tokens[i+1].kind == htmlCloseTag || tokens[i+1].kind == htmlSelfCloseTag) && htmlInlineTags[tokens[i+1].tag])
				if prevInline || nextInline {
					b.WriteByte(' ')
				}
				continue
			}
			// Trim leading space after non-inline open/close tag and trailing space before non-inline open/close tag
			if strings.HasPrefix(collapsed, " ") && (i == 0 || !htmlInlineTags[tokens[i-1].tag]) {
				collapsed = collapsed[1:]
			}
			if strings.HasSuffix(collapsed, " ") && (i+1 >= len(tokens) || !htmlInlineTags[tokens[i+1].tag]) {
				collapsed = collapsed[:len(collapsed)-1]
			}
			b.WriteString(collapsed)
		}
	}
	return b.String(), nil
}

func indentLines(text, prefix string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n")
}

func beautifyHTML(tokens []htmlToken, indentUnit string) (string, error) {
	var lines []string
	indent := 0
	pad := func(level int) string {
		return strings.Repeat(indentUnit, level)
	}

	n := len(tokens)
	for i := 0; i < n; i++ {
		tok := tokens[i]
		switch tok.kind {
		case htmlDoctype, htmlComment, htmlSelfCloseTag:
			lines = append(lines, pad(indent)+tok.raw)
		case htmlRawElement:
			if tok.tag == "pre" || tok.tag == "textarea" {
				// Preserve inner content 100% verbatim!
				lines = append(lines, pad(indent)+tok.openTag+tok.inner+tok.closeTag)
				continue
			}
			if strings.TrimSpace(tok.inner) == "" {
				lines = append(lines, pad(indent)+tok.openTag+tok.closeTag)
				continue
			}
			inner := tok.inner
			if tok.tag == "style" {
				f, err := processCSS(inner, "beautify", indentUnit)
				if err != nil {
					return "", err
				}
				inner = f
			} else if tok.tag == "script" && isScriptJS(tok.openTag) {
				f, err := processJS(inner, "beautify", indentUnit)
				if err != nil {
					return "", err
				}
				inner = f
			}
			lines = append(lines, pad(indent)+tok.openTag)
			lines = append(lines, indentLines(inner, pad(indent+1)))
			lines = append(lines, pad(indent)+tok.closeTag)
		case htmlOpenTag:
			// Check if this tag only contains text/inline tags before its matching close tag
			if !htmlInlineTags[tok.tag] {
				if closeIdx, ok := findInlineRunEnd(tokens, i); ok {
					var inline strings.Builder
					inline.WriteString(pad(indent))
					inline.WriteString(tok.raw)
					for k := i + 1; k < closeIdx; k++ {
						if tokens[k].kind == htmlText {
							inline.WriteString(collapseSpaces(tokens[k].raw))
						} else {
							inline.WriteString(tokens[k].raw)
						}
					}
					inline.WriteString(tokens[closeIdx].raw)
					lines = append(lines, inline.String())
					i = closeIdx
					continue
				}
			}
			lines = append(lines, pad(indent)+tok.raw)
			indent++
		case htmlCloseTag:
			if indent > 0 {
				indent--
			}
			lines = append(lines, pad(indent)+tok.raw)
		case htmlText:
			trimmed := strings.TrimSpace(collapseSpaces(tok.raw))
			if trimmed != "" {
				lines = append(lines, pad(indent)+trimmed)
			}
		}
	}
	return strings.Join(lines, "\n"), nil
}

func findInlineRunEnd(tokens []htmlToken, openIdx int) (int, bool) {
	openTag := tokens[openIdx].tag
	depth := 1
	for k := openIdx + 1; k < len(tokens); k++ {
		t := tokens[k]
		switch t.kind {
		case htmlText:
			continue
		case htmlOpenTag:
			if !htmlInlineTags[t.tag] {
				return 0, false
			}
			depth++
		case htmlSelfCloseTag:
			if !htmlInlineTags[t.tag] {
				return 0, false
			}
		case htmlCloseTag:
			depth--
			if depth == 0 {
				return k, t.tag == openTag
			}
			if !htmlInlineTags[t.tag] {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	return 0, false
}
