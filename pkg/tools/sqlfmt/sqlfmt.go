// Package sqlfmt formats and minifies SQL queries across Standard SQL,
// PostgreSQL, MySQL and SQLite dialects without corrupting string literals,
// quoted identifiers or comments.
package sqlfmt

import (
	"fmt"
	"strings"
)

// MaxInputBytes bounds the size of SQL text accepted in a single call.
const MaxInputBytes = 1 << 20 // 1 MiB

// Option describes a selectable choice exposed to the UI.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Sample is a built-in example SQL query.
type Sample struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Dialect string `json:"dialect"`
	SQL     string `json:"sql"`
}

// Options configures formatting and minification.
type Options struct {
	Dialect     string `json:"dialect"`
	Mode        string `json:"mode"`
	KeywordCase string `json:"keywordCase"`
	Indent      string `json:"indent"`
}

// Result is returned by Process on success.
type Result struct {
	Output      string `json:"output"`
	InputBytes  int    `json:"inputBytes"`
	OutputBytes int    `json:"outputBytes"`
	Statements  int    `json:"statements"`
	Tokens      int    `json:"tokens"`
}

// SyntaxError reports a lexical or parenthesis-balance failure with location.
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

// Dialects returns the supported SQL dialects in UI order.
func Dialects() []Option {
	return []Option{
		{ID: "standard", Label: "Standard SQL"},
		{ID: "postgresql", Label: "PostgreSQL"},
		{ID: "mysql", Label: "MySQL"},
		{ID: "sqlite", Label: "SQLite"},
	}
}

// Modes returns the supported transformation modes in UI order.
func Modes() []Option {
	return []Option{
		{ID: "format", Label: "Format (Pretty)"},
		{ID: "minify", Label: "Minify"},
	}
}

// KeywordCases returns the supported keyword casing options in UI order.
func KeywordCases() []Option {
	return []Option{
		{ID: "upper", Label: "UPPERCASE"},
		{ID: "lower", Label: "lowercase"},
		{ID: "preserve", Label: "Preserve"},
	}
}

// Indents returns the supported indentation widths in UI order.
func Indents() []Option {
	return []Option{
		{ID: "2", Label: "2 spaces"},
		{ID: "4", Label: "4 spaces"},
		{ID: "tab", Label: "Tabs"},
	}
}

// Samples returns representative queries across dialects.
func Samples() []Sample {
	return []Sample{
		{
			ID:      "cte-analytics",
			Label:   "CTE + Join Analytics",
			Dialect: "standard",
			SQL: `-- Monthly active orders summary
with active_orders as (select o.id, o.customer_id, o.total_cents, o.created_at from orders o where o.status in ('paid', 'shipped') and o.created_at between '2026-01-01' and '2026-12-31') select c.id, c.email, count(a.id) as order_count, sum(a.total_cents) / 100.0 as revenue_usd /* USD total */ from customers c inner join active_orders a on a.customer_id = c.id where c.country = 'US' and c.email not like '%@example.test' group by c.id, c.email having count(a.id) >= 2 order by revenue_usd desc, c.id asc limit 25;`,
		},
		{
			ID:      "pg-dollar",
			Label:   "PostgreSQL DDL + Dollar Quote",
			Dialect: "postgresql",
			SQL:     `create table if not exists audit_events (id bigserial primary key, actor text not null, payload jsonb not null default '{}'::jsonb, note text default $$contains 'quotes' and -- not a comment$$, created_at timestamptz not null default now()); insert into audit_events (actor, payload, note) values ('ops', '{"ok":true}'::jsonb, $msg$deploy "v0.6.0" complete$msg$) returning id, created_at;`,
		},
		{
			ID:      "mysql-upsert",
			Label:   "MySQL Backticks + Update",
			Dialect: "mysql",
			SQL:     "select `u`.`id`, `u`.`display_name`, coalesce(`p`.`tier`, 'free') as `plan` from `users` as `u` left join `plans` as `p` on `p`.`user_id` = `u`.`id` where `u`.`note` <> 'don\\'t touch /* keep */' order by `u`.`id` desc limit 10; update `users` set `last_seen` = now(), `active` = 1 where `id` = 42;",
		},
	}
}

type tokenKind int

const (
	tokWord tokenKind = iota
	tokNumber
	tokString
	tokQuotedIdent
	tokParam
	tokLineComment
	tokBlockComment
	tokOperator
	tokPunct
)

type token struct {
	kind   tokenKind
	raw    string
	upper  string
	offset int
	line   int
	col    int
}

// Process validates, formats or minifies a SQL string according to opts.
func Process(input string, opts Options) (Result, error) {
	if len(input) > MaxInputBytes {
		return Result{}, &SyntaxError{Detail: fmt.Sprintf("input exceeds %d bytes", MaxInputBytes)}
	}
	dialect := normalizeDialect(opts.Dialect)
	mode := normalizeMode(opts.Mode)
	kwCase := normalizeKeywordCase(opts.KeywordCase)
	indentUnit := indentString(opts.Indent)

	tokens, err := tokenize(input, dialect)
	if err != nil {
		return Result{}, err
	}
	if err := validateBalance(tokens); err != nil {
		return Result{}, err
	}

	stmts := countStatements(tokens)
	var out string
	if mode == "minify" {
		out = minifyTokens(tokens, kwCase)
	} else {
		out = formatTokens(tokens, kwCase, indentUnit)
	}
	return Result{
		Output:      out,
		InputBytes:  len(input),
		OutputBytes: len(out),
		Statements:  stmts,
		Tokens:      len(tokens),
	}, nil
}

func normalizeDialect(d string) string {
	switch d {
	case "postgresql", "mysql", "sqlite":
		return d
	default:
		return "standard"
	}
}

func normalizeMode(m string) string {
	if m == "minify" {
		return "minify"
	}
	return "format"
}

func normalizeKeywordCase(c string) string {
	switch c {
	case "lower", "preserve":
		return c
	default:
		return "upper"
	}
}

func indentString(ind string) string {
	switch ind {
	case "4":
		return "    "
	case "tab":
		return "\t"
	default:
		return "  "
	}
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isIdentPart(b byte) bool {
	return isASCIIAlpha(b) || isASCIIDigit(b) || b == '$'
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isHexDigit(b byte) bool {
	return isASCIIDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func parseDollarTag(s string, pos int) (string, bool) {
	if pos >= len(s) || s[pos] != '$' {
		return "", false
	}
	j := pos + 1
	if j < len(s) && s[j] == '$' {
		return "$$", true
	}
	if j >= len(s) || !isASCIIAlpha(s[j]) {
		return "", false
	}
	j++
	for j < len(s) && (isASCIIAlpha(s[j]) || isASCIIDigit(s[j])) {
		j++
	}
	if j < len(s) && s[j] == '$' {
		return s[pos : j+1], true
	}
	return "", false
}

func tokenize(input, dialect string) ([]token, error) {
	var tokens []token
	n := len(input)
	i := 0
	line := 1
	col := 1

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
		if isSpace(b) {
			advance(1)
			continue
		}

		startOff, startLine, startCol := i, line, col

		// Line comment: --
		if b == '-' && i+1 < n && input[i+1] == '-' {
			advance(2)
			for i < n && input[i] != '\n' {
				advance(1)
			}
			raw := strings.TrimRight(input[startOff:i], "\r")
			tokens = append(tokens, token{kind: tokLineComment, raw: raw, offset: startOff, line: startLine, col: startCol})
			continue
		}

		// MySQL # line comment
		if dialect == "mysql" && b == '#' {
			advance(1)
			for i < n && input[i] != '\n' {
				advance(1)
			}
			raw := strings.TrimRight(input[startOff:i], "\r")
			tokens = append(tokens, token{kind: tokLineComment, raw: raw, offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Block comment: /* ... */
		if b == '/' && i+1 < n && input[i+1] == '*' {
			advance(2)
			depth := 1
			for i < n && depth > 0 {
				if dialect == "postgresql" && input[i] == '/' && i+1 < n && input[i+1] == '*' {
					depth++
					advance(2)
					continue
				}
				if input[i] == '*' && i+1 < n && input[i+1] == '/' {
					depth--
					advance(2)
					continue
				}
				advance(1)
			}
			if depth > 0 {
				return nil, &SyntaxError{
					Detail: "unclosed block comment",
					Offset: startOff,
					Line:   startLine,
					Column: startCol,
				}
			}
			tokens = append(tokens, token{kind: tokBlockComment, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Prefixed string literals: E'...', N'...', B'...', X'...', U&'...'
		if (b == 'E' || b == 'e' || b == 'N' || b == 'n' || b == 'B' || b == 'b' || b == 'X' || b == 'x') &&
			i+1 < n && input[i+1] == '\'' {
			allowBackslash := (b == 'E' || b == 'e') || dialect == "mysql"
			advance(2)
			closed := false
			for i < n {
				if allowBackslash && input[i] == '\\' && i+1 < n {
					advance(2)
					continue
				}
				if input[i] == '\'' {
					if i+1 < n && input[i+1] == '\'' {
						advance(2)
						continue
					}
					advance(1)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{
					Detail: "unclosed single-quoted string",
					Offset: startOff,
					Line:   startLine,
					Column: startCol,
				}
			}
			tokens = append(tokens, token{kind: tokString, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Single-quoted string
		if b == '\'' {
			allowBackslash := dialect == "mysql"
			advance(1)
			closed := false
			for i < n {
				if allowBackslash && input[i] == '\\' && i+1 < n {
					advance(2)
					continue
				}
				if input[i] == '\'' {
					if i+1 < n && input[i+1] == '\'' {
						advance(2)
						continue
					}
					advance(1)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{
					Detail: "unclosed single-quoted string",
					Offset: startOff,
					Line:   startLine,
					Column: startCol,
				}
			}
			tokens = append(tokens, token{kind: tokString, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Double-quoted identifier / string
		if b == '"' {
			allowBackslash := dialect == "mysql"
			advance(1)
			closed := false
			for i < n {
				if allowBackslash && input[i] == '\\' && i+1 < n {
					advance(2)
					continue
				}
				if input[i] == '"' {
					if i+1 < n && input[i+1] == '"' {
						advance(2)
						continue
					}
					advance(1)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{
					Detail: "unclosed double-quoted identifier",
					Offset: startOff,
					Line:   startLine,
					Column: startCol,
				}
			}
			tokens = append(tokens, token{kind: tokQuotedIdent, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Backtick-quoted identifier
		if b == '`' {
			advance(1)
			closed := false
			for i < n {
				if input[i] == '`' {
					if i+1 < n && input[i+1] == '`' {
						advance(2)
						continue
					}
					advance(1)
					closed = true
					break
				}
				advance(1)
			}
			if !closed {
				return nil, &SyntaxError{
					Detail: "unclosed backtick-quoted identifier",
					Offset: startOff,
					Line:   startLine,
					Column: startCol,
				}
			}
			tokens = append(tokens, token{kind: tokQuotedIdent, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Dollar-quoted string ($tag$...$tag$ or $$...$$) or positional parameter ($1)
		if b == '$' {
			if tag, ok := parseDollarTag(input, i); ok {
				advance(len(tag))
				endIdx := strings.Index(input[i:], tag)
				if endIdx < 0 {
					return nil, &SyntaxError{
						Detail: fmt.Sprintf("unclosed dollar-quoted string (%s)", tag),
						Offset: startOff,
						Line:   startLine,
						Column: startCol,
					}
				}
				advance(endIdx + len(tag))
				tokens = append(tokens, token{kind: tokString, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
				continue
			}
			if i+1 < n && isASCIIDigit(input[i+1]) {
				advance(2)
				for i < n && isASCIIDigit(input[i]) {
					advance(1)
				}
				tokens = append(tokens, token{kind: tokParam, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
				continue
			}
		}

		// Named parameters (:name, @name) and positional ?
		if b == '?' {
			// Check PostgreSQL JSONB ?| or ?& operators
			if dialect == "postgresql" && i+1 < n && (input[i+1] == '|' || input[i+1] == '&') {
				advance(2)
				tokens = append(tokens, token{kind: tokOperator, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
				continue
			}
			advance(1)
			tokens = append(tokens, token{kind: tokParam, raw: "?", offset: startOff, line: startLine, col: startCol})
			continue
		}
		if b == ':' && i+1 < n && input[i+1] == ':' {
			advance(2)
			tokens = append(tokens, token{kind: tokOperator, raw: "::", offset: startOff, line: startLine, col: startCol})
			continue
		}
		if b == ':' && i+1 < n && input[i+1] == '=' {
			advance(2)
			tokens = append(tokens, token{kind: tokOperator, raw: ":=", offset: startOff, line: startLine, col: startCol})
			continue
		}
		if (b == ':' || b == '@') && i+1 < n && isASCIIAlpha(input[i+1]) {
			advance(2)
			for i < n && (isASCIIAlpha(input[i]) || isASCIIDigit(input[i])) {
				advance(1)
			}
			tokens = append(tokens, token{kind: tokParam, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Numbers
		if isASCIIDigit(b) || (b == '.' && i+1 < n && isASCIIDigit(input[i+1])) {
			if b == '0' && i+1 < n && (input[i+1] == 'x' || input[i+1] == 'X') {
				advance(2)
				for i < n && isHexDigit(input[i]) {
					advance(1)
				}
			} else {
				hasDot := b == '.'
				advance(1)
				for i < n {
					switch {
					case isASCIIDigit(input[i]):
						advance(1)
					case !hasDot && input[i] == '.' && (i+1 >= n || input[i+1] != '.'):
						hasDot = true
						advance(1)
					default:
						goto doneNum
					}
				}
			doneNum:
				if i < n && (input[i] == 'e' || input[i] == 'E') {
					saveI := i
					k := i + 1
					if k < n && (input[k] == '+' || input[k] == '-') {
						k++
					}
					if k < n && isASCIIDigit(input[k]) {
						advance(k - saveI)
						for i < n && isASCIIDigit(input[i]) {
							advance(1)
						}
					}
				}
			}
			tokens = append(tokens, token{kind: tokNumber, raw: input[startOff:i], offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Words (identifiers and keywords)
		if isASCIIAlpha(b) || b >= 0x80 {
			advance(1)
			for i < n && (isIdentPart(input[i]) || input[i] >= 0x80) {
				advance(1)
			}
			raw := input[startOff:i]
			tokens = append(tokens, token{
				kind:   tokWord,
				raw:    raw,
				upper:  strings.ToUpper(raw),
				offset: startOff,
				line:   startLine,
				col:    startCol,
			})
			continue
		}

		// Punctuation
		if b == '(' || b == ')' || b == ',' || b == ';' || b == '.' || b == '[' || b == ']' {
			advance(1)
			tokens = append(tokens, token{kind: tokPunct, raw: string(b), offset: startOff, line: startLine, col: startCol})
			continue
		}

		// Multi-char operators
		if i+2 < n {
			tri := input[i : i+3]
			if tri == "->>" || tri == "#>>" || tri == "!~*" {
				advance(3)
				tokens = append(tokens, token{kind: tokOperator, raw: tri, offset: startOff, line: startLine, col: startCol})
				continue
			}
		}
		if i+1 < n {
			two := input[i : i+2]
			switch two {
			case "<=", ">=", "<>", "!=", "||", "&&", "->", "#>", "@>", "<@", "~*", "!~", "<<", ">>":
				advance(2)
				tokens = append(tokens, token{kind: tokOperator, raw: two, offset: startOff, line: startLine, col: startCol})
				continue
			}
		}

		// Single-char operator
		advance(1)
		tokens = append(tokens, token{kind: tokOperator, raw: string(b), offset: startOff, line: startLine, col: startCol})
	}

	return tokens, nil
}

func validateBalance(tokens []token) error {
	var stack []token
	for _, tok := range tokens {
		if tok.kind != tokPunct {
			continue
		}
		switch tok.raw {
		case "(":
			stack = append(stack, tok)
		case ")":
			if len(stack) == 0 {
				return &SyntaxError{
					Detail: "unexpected closing parenthesis ')'",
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
			Detail: "unclosed parenthesis '('",
			Offset: open.offset,
			Line:   open.line,
			Column: open.col,
		}
	}
	return nil
}

func countStatements(tokens []token) int {
	count := 0
	hasContent := false
	for _, tok := range tokens {
		if tok.kind == tokLineComment || tok.kind == tokBlockComment {
			continue
		}
		if tok.kind == tokPunct && tok.raw == ";" {
			if hasContent {
				count++
				hasContent = false
			}
			continue
		}
		hasContent = true
	}
	if hasContent {
		count++
	}
	return count
}

func applyCase(tok token, kwCase string, afterDot bool) string {
	if tok.kind != tokWord || afterDot || !sqlKeywords[tok.upper] {
		return tok.raw
	}
	switch kwCase {
	case "lower":
		return strings.ToLower(tok.raw)
	case "preserve":
		return tok.raw
	default:
		return tok.upper
	}
}

func isWordLike(k tokenKind) bool {
	return k == tokWord || k == tokNumber || k == tokString || k == tokQuotedIdent || k == tokParam
}

func minifyTokens(tokens []token, kwCase string) string {
	var b strings.Builder
	var prev *token
	for i := range tokens {
		tok := tokens[i]
		if tok.kind == tokLineComment || tok.kind == tokBlockComment {
			continue
		}
		afterDot := prev != nil && prev.kind == tokPunct && prev.raw == "."
		text := applyCase(tok, kwCase, afterDot)

		if prev != nil && needsMinifySpace(*prev, tok) {
			b.WriteByte(' ')
		}
		b.WriteString(text)
		prev = &tokens[i]
	}
	return b.String()
}

func needsMinifySpace(prev, cur token) bool {
	// Never add space around dot or PostgreSQL :: cast
	if (prev.kind == tokPunct && prev.raw == ".") || (cur.kind == tokPunct && cur.raw == ".") {
		return false
	}
	if (prev.kind == tokOperator && prev.raw == "::") || (cur.kind == tokOperator && cur.raw == "::") {
		return false
	}
	// No space before comma, semicolon, closing paren/bracket
	if cur.kind == tokPunct && (cur.raw == "," || cur.raw == ";" || cur.raw == ")" || cur.raw == "]") {
		return false
	}
	// No space after opening paren/bracket
	if prev.kind == tokPunct && (prev.raw == "(" || prev.raw == "[") {
		return false
	}
	// Space after comma or semicolon
	if prev.kind == tokPunct && (prev.raw == "," || prev.raw == ";") {
		return true
	}
	// Opening paren after keyword vs function name
	if cur.kind == tokPunct && cur.raw == "(" {
		if prev.kind == tokWord && parenSpaceKeywords[prev.upper] {
			return true
		}
		return false
	}
	// Closing paren followed by word-like
	if prev.kind == tokPunct && prev.raw == ")" {
		return isWordLike(cur.kind)
	}
	// Opening bracket after word/paren (array subscript)
	if cur.kind == tokPunct && cur.raw == "[" {
		return false
	}
	if prev.kind == tokPunct && prev.raw == "]" {
		return isWordLike(cur.kind)
	}
	// Word-like adjacent to word-like always needs space
	if isWordLike(prev.kind) && isWordLike(cur.kind) {
		return true
	}
	// Operators adjacent to operators: avoid merging into comments or multi-char ops
	if prev.kind == tokOperator && cur.kind == tokOperator {
		return true
	}
	// Operator adjacent to word-like: keep space around operators except unary sign after ( or , or operator
	if prev.kind == tokOperator || cur.kind == tokOperator {
		return true
	}
	return false
}

type parenMode int

const (
	parenInline parenMode = iota
	parenBlock
	parenSubquery
)

type parenFrame struct {
	mode         parenMode
	savedIndent  int
	savedClause  string
	savedBetween bool
}

func formatTokens(tokens []token, kwCase, indentUnit string) string {
	var b strings.Builder
	n := len(tokens)

	indent := 0
	lineStart := true
	clause := ""
	betweenPending := false
	var prevNonComment *token
	var parenStack []parenFrame

	writeIndent := func(level int) {
		for range level {
			b.WriteString(indentUnit)
		}
	}

	newline := func(level int) {
		// Trim trailing spaces on current line
		s := b.String()
		trimmed := strings.TrimRight(s, " ")
		if len(trimmed) != len(s) {
			b.Reset()
			b.WriteString(trimmed)
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		if level > 0 {
			writeIndent(level)
		}
		lineStart = true
	}

	writeText := func(text string) {
		b.WriteString(text)
		lineStart = false
	}

	// nextNonComment finds the index of the next non-comment token at or after idx.
	nextNonComment := func(idx int) int {
		for idx < n && (tokens[idx].kind == tokLineComment || tokens[idx].kind == tokBlockComment) {
			idx++
		}
		return idx
	}

	// matchWords checks if non-comment tokens starting at idx match upper words.
	matchWords := func(idx int, words ...string) (int, bool) {
		cur := idx
		for _, w := range words {
			if cur >= n || tokens[cur].kind != tokWord || tokens[cur].upper != w {
				return idx, false
			}
			cur++
		}
		return cur, true
	}

	isBlockParen := func(openIdx int) parenMode {
		first := nextNonComment(openIdx + 1)
		if first < n && tokens[first].kind == tokWord {
			u := tokens[first].upper
			if u == "SELECT" || u == "WITH" {
				return parenSubquery
			}
		}
		if clause == "CREATE_TABLE" && len(parenStack) == 0 {
			return parenBlock
		}
		return parenInline
	}

	i := 0
	for i < n {
		tok := tokens[i]

		// Line comment
		if tok.kind == tokLineComment {
			if !lineStart {
				b.WriteByte(' ')
			}
			writeText(tok.raw)
			next := nextNonComment(i + 1)
			if next < n {
				newline(indent)
			}
			i++
			continue
		}

		// Block comment
		if tok.kind == tokBlockComment {
			if !lineStart {
				b.WriteByte(' ')
			}
			writeText(tok.raw)
			i++
			continue
		}

		// Statement separator
		if tok.kind == tokPunct && tok.raw == ";" {
			writeText(";")
			clause = ""
			betweenPending = false
			prevNonComment = &tokens[i]
			next := nextNonComment(i + 1)
			if next < n {
				b.WriteString("\n\n")
				lineStart = true
				indent = 0
			}
			i++
			continue
		}

		// Opening parenthesis
		if tok.kind == tokPunct && tok.raw == "(" {
			mode := isBlockParen(i)
			needSpace := !lineStart && prevNonComment != nil &&
				(prevNonComment.kind == tokOperator ||
					(prevNonComment.kind == tokPunct && prevNonComment.raw == ",") ||
					(prevNonComment.kind == tokWord && (parenSpaceKeywords[prevNonComment.upper] || mode != parenInline)))
			if needSpace {
				b.WriteByte(' ')
			}
			writeText("(")
			frame := parenFrame{
				mode:         mode,
				savedIndent:  indent,
				savedClause:  clause,
				savedBetween: betweenPending,
			}
			parenStack = append(parenStack, frame)
			if mode == parenSubquery || mode == parenBlock {
				indent++
				clause = ""
				betweenPending = false
				newline(indent)
			}
			prevNonComment = &tokens[i]
			i++
			continue
		}

		// Closing parenthesis
		if tok.kind == tokPunct && tok.raw == ")" {
			var frame parenFrame
			if len(parenStack) > 0 {
				frame = parenStack[len(parenStack)-1]
				parenStack = parenStack[:len(parenStack)-1]
			}
			if frame.mode == parenSubquery || frame.mode == parenBlock {
				indent = frame.savedIndent
				clause = frame.savedClause
				betweenPending = frame.savedBetween
				newline(indent)
			}
			writeText(")")
			prevNonComment = &tokens[i]
			i++
			continue
		}

		// Comma
		if tok.kind == tokPunct && tok.raw == "," {
			writeText(",")
			inInline := len(parenStack) > 0 && parenStack[len(parenStack)-1].mode == parenInline
			inBlock := len(parenStack) > 0 && parenStack[len(parenStack)-1].mode == parenBlock
			if !inInline && (inBlock || clause == "SELECT" || clause == "GROUP_BY" || clause == "ORDER_BY" || clause == "SET" || clause == "WITH") {
				target := indent
				if !inBlock && clause != "WITH" {
					target = indent + 1
				}
				newline(target)
			}
			prevNonComment = &tokens[i]
			i++
			continue
		}

		// Dot or :: cast
		if (tok.kind == tokPunct && tok.raw == ".") || (tok.kind == tokOperator && tok.raw == "::") {
			writeText(tok.raw)
			prevNonComment = &tokens[i]
			i++
			continue
		}

		afterDot := prevNonComment != nil && prevNonComment.kind == tokPunct && prevNonComment.raw == "."
		inInline := len(parenStack) > 0 && parenStack[len(parenStack)-1].mode == parenInline

		// Multi-word and single-word clause breaks (outside inline parens and not after dot)
		if tok.kind == tokWord && !afterDot && !inInline {
			// Check multi-word top-level clauses first
			if handled, nextIdx := handleMultiWordClause(tokens, i, kwCase, &clause, &betweenPending, indent, lineStart, newline, writeText, matchWords); handled {
				prevNonComment = &tokens[nextIdx-1]
				i = nextIdx
				continue
			}

			switch tok.upper {
			case "WITH":
				if !lineStart {
					newline(indent)
				}
				writeText(applyCase(tok, kwCase, false))
				clause = "WITH"
				prevNonComment = &tokens[i]
				i++
				continue

			case "SELECT":
				if !lineStart {
					newline(indent)
				}
				writeText(applyCase(tok, kwCase, false))
				// Check DISTINCT
				if i+1 < n && tokens[i+1].kind == tokWord && tokens[i+1].upper == "DISTINCT" {
					b.WriteByte(' ')
					writeText(applyCase(tokens[i+1], kwCase, false))
					prevNonComment = &tokens[i+1]
					i += 2
				} else {
					prevNonComment = &tokens[i]
					i++
				}
				clause = "SELECT"
				next := nextNonComment(i)
				if next < n && tokens[next].raw != ";" && tokens[next].raw != ")" {
					newline(indent + 1)
				}
				continue

			case "FROM", "WHERE", "HAVING", "LIMIT", "OFFSET", "VALUES", "RETURNING", "SET", "UPDATE", "WINDOW":
				if tok.upper == "SET" && clause == "ON_CONFLICT" {
					// Stay inline after DO UPDATE SET
					b.WriteByte(' ')
					writeText(applyCase(tok, kwCase, false))
					clause = "SET"
					newline(indent + 1)
					prevNonComment = &tokens[i]
					i++
					continue
				}
				if tok.upper == "FROM" && clause == "DELETE" {
					b.WriteByte(' ')
					writeText(applyCase(tok, kwCase, false))
					clause = "FROM"
					prevNonComment = &tokens[i]
					i++
					continue
				}
				if !lineStart {
					newline(indent)
				}
				writeText(applyCase(tok, kwCase, false))
				clause = tok.upper
				betweenPending = false
				if tok.upper == "SET" {
					newline(indent + 1)
				}
				prevNonComment = &tokens[i]
				i++
				continue

			case "JOIN":
				if !lineStart {
					newline(indent)
				}
				writeText(applyCase(tok, kwCase, false))
				clause = "JOIN"
				prevNonComment = &tokens[i]
				i++
				continue

			case "ON":
				if clause == "JOIN" {
					newline(indent + 1)
					writeText(applyCase(tok, kwCase, false))
					clause = "ON"
					betweenPending = false
					prevNonComment = &tokens[i]
					i++
					continue
				}

			case "AND", "OR":
				if tok.upper == "AND" && betweenPending {
					betweenPending = false
				} else if clause == "WHERE" || clause == "HAVING" || clause == "ON" {
					newline(indent + 1)
					writeText(applyCase(tok, kwCase, false))
					prevNonComment = &tokens[i]
					i++
					continue
				}

			case "BETWEEN":
				betweenPending = true

			case "UNION", "INTERSECT", "EXCEPT":
				if !lineStart {
					newline(indent)
				}
				writeText(applyCase(tok, kwCase, false))
				if i+1 < n && tokens[i+1].kind == tokWord && tokens[i+1].upper == "ALL" {
					b.WriteByte(' ')
					writeText(applyCase(tokens[i+1], kwCase, false))
					prevNonComment = &tokens[i+1]
					i += 2
				} else {
					prevNonComment = &tokens[i]
					i++
				}
				clause = ""
				newline(indent)
				continue

			case "DELETE":
				if !lineStart {
					newline(indent)
				}
				writeText(applyCase(tok, kwCase, false))
				clause = "DELETE"
				prevNonComment = &tokens[i]
				i++
				continue

			case "WHEN", "ELSE":
				if !lineStart {
					newline(indent + 1)
				}
				writeText(applyCase(tok, kwCase, false))
				prevNonComment = &tokens[i]
				i++
				continue

			case "END":
				if !lineStart {
					newline(indent)
				}
				writeText(applyCase(tok, kwCase, false))
				prevNonComment = &tokens[i]
				i++
				continue
			}
		}

		// Regular token output with clean spacing
		text := applyCase(tok, kwCase, afterDot)
		if !lineStart && needsFormatSpace(prevNonComment, tok) {
			b.WriteByte(' ')
		}
		writeText(text)
		prevNonComment = &tokens[i]
		i++
	}

	return strings.TrimRight(b.String(), " \t\n")
}

func handleMultiWordClause(
	tokens []token,
	i int,
	kwCase string,
	clause *string,
	betweenPending *bool,
	indent int,
	lineStart bool,
	newline func(int),
	writeText func(string),
	matchWords func(int, ...string) (int, bool),
) (bool, int) {
	multiClauses := []struct {
		words  []string
		clause string
		subInd bool
	}{
		{[]string{"LEFT", "OUTER", "JOIN"}, "JOIN", false},
		{[]string{"RIGHT", "OUTER", "JOIN"}, "JOIN", false},
		{[]string{"FULL", "OUTER", "JOIN"}, "JOIN", false},
		{[]string{"INNER", "JOIN"}, "JOIN", false},
		{[]string{"LEFT", "JOIN"}, "JOIN", false},
		{[]string{"RIGHT", "JOIN"}, "JOIN", false},
		{[]string{"FULL", "JOIN"}, "JOIN", false},
		{[]string{"CROSS", "JOIN"}, "JOIN", false},
		{[]string{"NATURAL", "JOIN"}, "JOIN", false},
		{[]string{"GROUP", "BY"}, "GROUP_BY", false},
		{[]string{"ORDER", "BY"}, "ORDER_BY", false},
		{[]string{"INSERT", "INTO"}, "INSERT", false},
		{[]string{"ON", "CONFLICT"}, "ON_CONFLICT", false},
		{[]string{"CREATE", "TEMPORARY", "TABLE"}, "CREATE_TABLE", false},
		{[]string{"CREATE", "TEMP", "TABLE"}, "CREATE_TABLE", false},
		{[]string{"CREATE", "TABLE"}, "CREATE_TABLE", false},
	}

	for _, mc := range multiClauses {
		endIdx, ok := matchWords(i, mc.words...)
		if !ok {
			continue
		}
		if !lineStart {
			newline(indent)
		}
		var parts []string
		for k := i; k < endIdx; k++ {
			parts = append(parts, applyCase(tokens[k], kwCase, false))
		}
		writeText(strings.Join(parts, " "))
		*clause = mc.clause
		*betweenPending = false
		return true, endIdx
	}
	return false, i
}

func needsFormatSpace(prev *token, cur token) bool {
	if prev == nil {
		return false
	}
	if prev.kind == tokPunct && (prev.raw == "(" || prev.raw == "." || prev.raw == "[") {
		return false
	}
	if prev.kind == tokOperator && prev.raw == "::" {
		return false
	}
	if cur.kind == tokPunct && (cur.raw == "," || cur.raw == ";" || cur.raw == ")" || cur.raw == "." || cur.raw == "]") {
		return false
	}
	if cur.kind == tokPunct && cur.raw == "[" {
		return false
	}
	return true
}

var parenSpaceKeywords = map[string]bool{
	"AS":        true,
	"IN":        true,
	"NOT":       true,
	"AND":       true,
	"OR":        true,
	"WHERE":     true,
	"HAVING":    true,
	"ON":        true,
	"FROM":      true,
	"JOIN":      true,
	"SELECT":    true,
	"VALUES":    true,
	"SET":       true,
	"USING":     true,
	"CASE":      true,
	"WHEN":      true,
	"THEN":      true,
	"ELSE":      true,
	"CHECK":     true,
	"OVER":      true,
	"TABLE":     true,
	"INTO":      true,
	"RETURNING": true,
	"EXISTS":    true,
}

var sqlKeywords = map[string]bool{
	"ADD": true, "ALL": true, "ALTER": true, "ANALYZE": true, "AND": true,
	"ANY": true, "AS": true, "ASC": true, "AUTO_INCREMENT": true, "AUTOINCREMENT": true,
	"BEGIN": true, "BETWEEN": true, "BIGINT": true, "BIGSERIAL": true, "BLOB": true,
	"BOOL": true, "BOOLEAN": true, "BY": true, "BYTEA": true, "CASCADE": true,
	"CASE": true, "CAST": true, "CHAR": true, "CHARACTER": true, "CHECK": true,
	"COALESCE": true, "COLLATE": true, "COLUMN": true, "COMMIT": true, "CONFLICT": true,
	"CONSTRAINT": true, "CREATE": true, "CROSS": true, "CURRENT_DATE": true,
	"CURRENT_TIME": true, "CURRENT_TIMESTAMP": true, "DATE": true, "DECIMAL": true,
	"DEFAULT": true, "DELETE": true, "DESC": true, "DISTINCT": true, "DO": true,
	"DOUBLE": true, "DROP": true, "ELSE": true, "END": true, "ESCAPE": true,
	"EXCEPT": true, "EXISTS": true, "EXPLAIN": true, "FALSE": true, "FETCH": true,
	"FILTER": true, "FIRST": true, "FLOAT": true, "FOREIGN": true, "FROM": true,
	"FULL": true, "GRANT": true, "GROUP": true, "HAVING": true, "IF": true,
	"ILIKE": true, "IN": true, "INDEX": true, "INNER": true, "INSERT": true,
	"INT": true, "INTEGER": true, "INTERSECT": true, "INTO": true, "IS": true,
	"JOIN": true, "JSON": true, "JSONB": true, "KEY": true, "LAST": true,
	"LATERAL": true, "LEFT": true, "LIKE": true, "LIMIT": true, "MATCHED": true,
	"MERGE": true, "NATURAL": true, "NEXT": true, "NOT": true, "NOTHING": true,
	"NULL": true, "NULLIF": true, "NULLS": true, "NUMERIC": true, "OFFSET": true,
	"ON": true, "ONLY": true, "OR": true, "ORDER": true, "OUTER": true,
	"OVER": true, "PARTITION": true, "PRIMARY": true, "REAL": true, "RECURSIVE": true,
	"REFERENCES": true, "REPLACE": true, "RESTRICT": true, "RETURNING": true,
	"REVOKE": true, "RIGHT": true, "ROLLBACK": true, "ROW": true, "ROWS": true,
	"SELECT": true, "SERIAL": true, "SET": true, "SIMILAR": true, "SMALLINT": true,
	"SOME": true, "TABLE": true, "TEMP": true, "TEMPORARY": true, "TEXT": true,
	"THEN": true, "TIME": true, "TIMESTAMP": true, "TIMESTAMPTZ": true, "TINYINT": true,
	"TO": true, "TRANSACTION": true, "TRUE": true, "TRUNCATE": true, "UNION": true,
	"UNIQUE": true, "UPDATE": true, "USING": true, "UUID": true, "VALUES": true,
	"VARCHAR": true, "VIEW": true, "WHEN": true, "WHERE": true, "WINDOW": true,
	"WITH": true,
}
