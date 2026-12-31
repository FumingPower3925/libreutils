// Package regextool provides a pure-Go deterministic regular expression AST
// parser, plain-English explainer, matcher, and replacer.
//
// The AST parser and explainer implement the ECMAScript RegExp grammar so the
// browser script (internal/tools/regex-tester/tool.js) and this Go engine
// produce identical explanation trees and syntax errors.
package regextool

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// MaxPatternLength caps the pattern length accepted by Explain, Test, and Replace.
	MaxPatternLength = 4096
	// MaxDepth caps group nesting depth to prevent pathological recursion.
	MaxDepth = 64
	// MaxMatches caps the number of matches returned by Test.
	MaxMatches = 500
	// MaxQuantifier caps numeric bounds inside {n,m} quantifiers.
	MaxQuantifier = 1_000_000
)

// FlagInfo describes one supported RegExp flag.
type FlagInfo struct {
	Flag        string `json:"flag"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

var supportedFlags = []FlagInfo{
	{Flag: "g", Label: "Global", Description: "Find all matches rather than stopping after the first"},
	{Flag: "i", Label: "Case-insensitive", Description: "Match uppercase and lowercase letters identically"},
	{Flag: "m", Label: "Multiline", Description: "Let ^ and $ match the start and end of each line"},
	{Flag: "s", Label: "DotAll", Description: "Let . match newline characters as well"},
	{Flag: "u", Label: "Unicode", Description: "Treat the pattern as a sequence of Unicode code points"},
}

// SupportedFlags returns the supported flags in canonical order.
func SupportedFlags() []FlagInfo {
	return slices.Clone(supportedFlags)
}

// Sample is a built-in example pattern with test input and replacement template.
type Sample struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Pattern     string `json:"pattern"`
	Flags       string `json:"flags"`
	Input       string `json:"input"`
	Replacement string `json:"replacement"`
}

var builtinSamples = []Sample{
	{
		ID:          "email",
		Label:       "Email address",
		Pattern:     `(?<user>[a-zA-Z0-9._%+-]+)@(?<domain>[a-zA-Z0-9.-]+\.[a-zA-Z]{2,})`,
		Flags:       "g",
		Input:       "Contact support@libreutils.org or security+reports@example.co.uk\nInvalid: not-an-email@, @missing-user.org, user@localhost\nTeam leads: alice.smith@acme-corp.io, bob_42@sub.domain.net",
		Replacement: "$<user> [at] $<domain>",
	},
	{
		ID:          "iso-date",
		Label:       "ISO 8601 date",
		Pattern:     `(?<year>\d{4})-(?<month>0[1-9]|1[0-2])-(?<day>0[1-9]|[12]\d|3[01])`,
		Flags:       "g",
		Input:       "Release dates:\nv0.1.0 shipped on 2025-11-04\nv0.2.0 shipped on 2026-03-19\nInvalid dates ignored: 2026-13-40, 2026-00-15\nNext milestone: 2026-12-31",
		Replacement: "$<day>/$<month>/$<year>",
	},
	{
		ID:          "semver",
		Label:       "Semantic version",
		Pattern:     `v?(?<major>0|[1-9]\d*)\.(?<minor>0|[1-9]\d*)\.(?<patch>0|[1-9]\d*)(?:-(?<prerelease>[0-9A-Za-z.-]+))?`,
		Flags:       "g",
		Input:       "Installed packages:\ncore v1.4.2\nparser 2.0.0-rc.1\ncli v0.12.8-beta.3\nlegacy 1.0 (not semver)",
		Replacement: "v$<major>.$<minor>.$<patch>",
	},
	{
		ID:          "log-line",
		Label:       "Access log line",
		Pattern:     `^(?<ip>\d{1,3}(?:\.\d{1,3}){3})\s+(?<method>GET|POST|PUT|DELETE)\s+(?<path>/\S*)\s+(?<status>[1-5]\d{2})\s+(?<ms>\d+)ms$`,
		Flags:       "gm",
		Input:       "192.0.2.14 GET /tools/regex-tester/ 200 12ms\n198.51.100.42 POST /api/export 201 84ms\n# comment line skipped\n203.0.113.7 DELETE /items/99 404 5ms",
		Replacement: "[$<status>] $<method> $<path> ($<ms>ms from $<ip>)",
	},
	{
		ID:          "url",
		Label:       "HTTP / HTTPS URL",
		Pattern:     `(?<scheme>https?)://(?<host>[a-zA-Z0-9.-]+)(?::(?<port>\d+))?(?<path>/[^\s?#]*)?`,
		Flags:       "gi",
		Input:       "Docs: https://libreutils.org/tools/regex-tester/\nLocal dev: http://127.0.0.1:8080/about/\nMirror: HTTPS://Example.ORG/downloads/archive.tar.gz\nNot matched: ftp://files.example.org/pub",
		Replacement: "$<scheme>://$<host>$<path>",
	},
}

// Samples returns the built-in regex presets in display order.
func Samples() []Sample {
	return slices.Clone(builtinSamples)
}

// SyntaxError describes a syntax or validation error in a regex pattern or flags.
type SyntaxError struct {
	// Offset is the 0-based code-point offset into the pattern, or -1 for flag errors.
	Offset  int    `json:"offset"`
	Message string `json:"message"`
}

func (e *SyntaxError) Error() string {
	if e.Offset >= 0 {
		return fmt.Sprintf("position %d: %s", e.Offset+1, e.Message)
	}
	return e.Message
}

// Node is one explained unit in a regular expression AST.
type Node struct {
	Kind       string `json:"kind"`
	Token      string `json:"token"`
	Summary    string `json:"summary"`
	Quantifier string `json:"quantifier,omitempty"`
	GroupIndex int    `json:"groupIndex,omitempty"`
	GroupName  string `json:"groupName,omitempty"`
	Children   []Node `json:"children,omitempty"`
}

// Explanation is the full deterministic breakdown of a pattern and its flags.
type Explanation struct {
	Pattern    string     `json:"pattern"`
	Flags      string     `json:"flags"`
	FlagNotes  []FlagInfo `json:"flagNotes"`
	GroupCount int        `json:"groupCount"`
	Tokens     []Node     `json:"tokens"`
}

// ParseFlags validates flags and returns them in canonical order (gimsu).
func ParseFlags(flags string) (string, error) {
	seen := map[rune]bool{}
	for _, r := range flags {
		switch r {
		case 'g', 'i', 'm', 's', 'u':
			if seen[r] {
				return "", &SyntaxError{Offset: -1, Message: fmt.Sprintf("Duplicate flag %s", quoteText(string(r)))}
			}
			seen[r] = true
		default:
			return "", &SyntaxError{Offset: -1, Message: fmt.Sprintf("Unsupported flag %s (allowed: g, i, m, s, u)", quoteText(string(r)))}
		}
	}
	var b strings.Builder
	for _, info := range supportedFlags {
		r := rune(info.Flag[0])
		if seen[r] {
			b.WriteRune(r)
		}
	}
	return b.String(), nil
}

// Explain parses pattern with the given flags and returns a structured,
// plain-English AST explanation.
func Explain(pattern, flags string) (Explanation, error) {
	canonicalFlags, err := ParseFlags(flags)
	if err != nil {
		return Explanation{}, err
	}
	runes := []rune(pattern)
	if len(runes) > MaxPatternLength {
		return Explanation{}, &SyntaxError{
			Offset:  MaxPatternLength,
			Message: fmt.Sprintf("Pattern exceeds maximum length of %d characters", MaxPatternLength),
		}
	}

	flagNotes := make([]FlagInfo, 0, len(canonicalFlags))
	for _, info := range supportedFlags {
		if strings.Contains(canonicalFlags, info.Flag) {
			flagNotes = append(flagNotes, info)
		}
	}

	p := &astParser{
		src:       runes,
		multiline: strings.ContainsRune(canonicalFlags, 'm'),
		dotAll:    strings.ContainsRune(canonicalFlags, 's'),
		unicode:   strings.ContainsRune(canonicalFlags, 'u'),
		names:     map[string]bool{},
	}
	tokens, err := p.parseAlternation(0, false)
	if err != nil {
		return Explanation{}, err
	}
	if p.pos < len(p.src) {
		return Explanation{}, &SyntaxError{Offset: p.pos, Message: "Unmatched closing parenthesis ')'"}
	}

	return Explanation{
		Pattern:    pattern,
		Flags:      canonicalFlags,
		FlagNotes:  flagNotes,
		GroupCount: p.groupCount,
		Tokens:     tokens,
	}, nil
}

type astParser struct {
	src        []rune
	pos        int
	multiline  bool
	dotAll     bool
	unicode    bool
	groupCount int
	names      map[string]bool
}

func (p *astParser) parseAlternation(depth int, insideGroup bool) ([]Node, error) {
	first, err := p.parseSequence(depth, insideGroup)
	if err != nil {
		return nil, err
	}
	if p.pos >= len(p.src) || p.src[p.pos] != '|' {
		return first, nil
	}
	branches := [][]Node{first}
	for p.pos < len(p.src) && p.src[p.pos] == '|' {
		p.pos++ // consume '|'
		next, err := p.parseSequence(depth, insideGroup)
		if err != nil {
			return nil, err
		}
		branches = append(branches, next)
	}
	children := make([]Node, len(branches))
	for i, branch := range branches {
		summary := fmt.Sprintf("Alternative %d", i+1)
		if len(branch) == 0 {
			summary = fmt.Sprintf("Alternative %d (matches empty string)", i+1)
		}
		children[i] = Node{
			Kind:     "branch",
			Token:    fmt.Sprintf("#%d", i+1),
			Summary:  summary,
			Children: branch,
		}
	}
	return []Node{{
		Kind:     "alternation",
		Token:    "|",
		Summary:  fmt.Sprintf("Match any one of %d alternatives", len(branches)),
		Children: children,
	}}, nil
}

func (p *astParser) parseSequence(depth int, insideGroup bool) ([]Node, error) {
	var raw []Node
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch == '|' {
			break
		}
		if ch == ')' {
			if insideGroup {
				break
			}
			return nil, &SyntaxError{Offset: p.pos, Message: "Unmatched closing parenthesis ')'"}
		}
		node, quantifiable, err := p.parseAtom(depth)
		if err != nil {
			return nil, err
		}
		qTok, qDesc, hasQ, err := p.parseQuantifier()
		if err != nil {
			return nil, err
		}
		if hasQ {
			if !quantifiable {
				return nil, &SyntaxError{Offset: p.pos - len([]rune(qTok)), Message: "Nothing to repeat"}
			}
			node.Token += qTok
			node.Quantifier = qTok
			node.Summary += ", " + qDesc
			// A second quantifier directly after a quantified atom is invalid.
			if p.pos < len(p.src) {
				next := p.src[p.pos]
				if next == '*' || next == '+' || next == '?' {
					return nil, &SyntaxError{Offset: p.pos, Message: "Nothing to repeat"}
				}
				if next == '{' {
					saved := p.pos
					if _, _, ok, qErr := p.tryBraceQuantifier(); qErr != nil {
						return nil, qErr
					} else if ok {
						return nil, &SyntaxError{Offset: saved, Message: "Nothing to repeat"}
					}
					p.pos = saved
				}
			}
		}
		raw = append(raw, node)
	}
	return coalesceLiterals(raw), nil
}

func coalesceLiterals(nodes []Node) []Node {
	if len(nodes) == 0 {
		return nil
	}
	out := make([]Node, 0, len(nodes))
	for _, n := range nodes {
		if n.Kind == "literal" && n.Quantifier == "" && len(out) > 0 {
			prev := &out[len(out)-1]
			if prev.Kind == "literal" && prev.Quantifier == "" {
				prev.Token += n.Token
				prev.Summary = formatLiteralSummary(prev.Token)
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

func (p *astParser) parseAtom(depth int) (Node, bool, error) {
	start := p.pos
	ch := p.src[p.pos]
	switch ch {
	case '^':
		p.pos++
		summary := "Start of string"
		if p.multiline {
			summary = "Start of line"
		}
		return Node{Kind: "anchor", Token: "^", Summary: summary}, false, nil
	case '$':
		p.pos++
		summary := "End of string"
		if p.multiline {
			summary = "End of line"
		}
		return Node{Kind: "anchor", Token: "$", Summary: summary}, false, nil
	case '.':
		p.pos++
		summary := "Any character except line breaks"
		if p.dotAll {
			summary = "Any character including newlines"
		}
		return Node{Kind: "wildcard", Token: ".", Summary: summary}, true, nil
	case '*', '+', '?':
		return Node{}, false, &SyntaxError{Offset: start, Message: "Nothing to repeat"}
	case '{':
		saved := p.pos
		if _, _, ok, err := p.tryBraceQuantifier(); err != nil {
			return Node{}, false, err
		} else if ok {
			return Node{}, false, &SyntaxError{Offset: saved, Message: "Nothing to repeat"}
		}
		p.pos = saved
		if p.unicode {
			return Node{}, false, &SyntaxError{Offset: start, Message: "Lone quantifier bracket '{'"}
		}
		p.pos++
		return Node{Kind: "literal", Token: "{", Summary: formatLiteralSummary("{")}, true, nil
	case '}':
		if p.unicode {
			return Node{}, false, &SyntaxError{Offset: start, Message: "Lone quantifier bracket '}'"}
		}
		p.pos++
		return Node{Kind: "literal", Token: "}", Summary: formatLiteralSummary("}")}, true, nil
	case ']':
		if p.unicode {
			return Node{}, false, &SyntaxError{Offset: start, Message: "Lone character class bracket ']'"}
		}
		p.pos++
		return Node{Kind: "literal", Token: "]", Summary: formatLiteralSummary("]")}, true, nil
	case '[':
		node, err := p.parseCharClass()
		return node, true, err
	case '(':
		return p.parseGroup(depth)
	case '\\':
		return p.parseEscape()
	default:
		p.pos++
		s := string(ch)
		return Node{Kind: "literal", Token: s, Summary: formatLiteralSummary(s)}, true, nil
	}
}

func (p *astParser) parseGroup(depth int) (Node, bool, error) {
	start := p.pos
	if depth >= MaxDepth {
		return Node{}, false, &SyntaxError{Offset: start, Message: fmt.Sprintf("Group nesting exceeds maximum depth of %d", MaxDepth)}
	}
	p.pos++ // consume '('

	var (
		header       string
		summary      string
		groupIndex   int
		groupName    string
		quantifiable = true
	)

	if p.pos < len(p.src) && p.src[p.pos] == '?' {
		p.pos++
		if p.pos >= len(p.src) {
			return Node{}, false, &SyntaxError{Offset: start, Message: "Unterminated group"}
		}
		switch p.src[p.pos] {
		case ':':
			p.pos++
			header = "(?:...)"
			summary = "Non-capturing group"
		case '=':
			p.pos++
			header = "(?=...)"
			summary = "Positive lookahead (asserts what follows matches)"
			quantifiable = false
		case '!':
			p.pos++
			header = "(?!...)"
			summary = "Negative lookahead (asserts what follows does not match)"
			quantifiable = false
		case '<':
			p.pos++
			if p.pos >= len(p.src) {
				return Node{}, false, &SyntaxError{Offset: start, Message: "Unterminated group specifier"}
			}
			switch p.src[p.pos] {
			case '=':
				p.pos++
				header = "(?<=...)"
				summary = "Positive lookbehind (asserts what precedes matches)"
				quantifiable = false
			case '!':
				p.pos++
				header = "(?<!...)"
				summary = "Negative lookbehind (asserts what precedes does not match)"
				quantifiable = false
			default:
				nameStart := p.pos
				for p.pos < len(p.src) && p.src[p.pos] != '>' {
					p.pos++
				}
				if p.pos >= len(p.src) {
					return Node{}, false, &SyntaxError{Offset: nameStart, Message: "Unterminated named capture group"}
				}
				name := string(p.src[nameStart:p.pos])
				p.pos++ // consume '>'
				if !isValidGroupName(name) {
					return Node{}, false, &SyntaxError{Offset: nameStart, Message: fmt.Sprintf("Invalid capture group name %s", quoteText(name))}
				}
				if p.names[name] {
					return Node{}, false, &SyntaxError{Offset: nameStart, Message: fmt.Sprintf("Duplicate capture group name %s", quoteText(name))}
				}
				p.names[name] = true
				p.groupCount++
				groupIndex = p.groupCount
				groupName = name
				header = fmt.Sprintf("(?<%s>...)", name)
				summary = fmt.Sprintf("Named capturing group #%d %s", groupIndex, quoteText(name))
			}
		default:
			return Node{}, false, &SyntaxError{Offset: p.pos, Message: fmt.Sprintf("Invalid group specifier '(?%s'", string(p.src[p.pos]))}
		}
	} else {
		p.groupCount++
		groupIndex = p.groupCount
		header = "(...)"
		summary = fmt.Sprintf("Capturing group #%d", groupIndex)
	}

	children, err := p.parseAlternation(depth+1, true)
	if err != nil {
		return Node{}, false, err
	}
	if p.pos >= len(p.src) || p.src[p.pos] != ')' {
		return Node{}, false, &SyntaxError{Offset: start, Message: "Unclosed group '('"}
	}
	p.pos++ // consume ')'

	return Node{
		Kind:       "group",
		Token:      header,
		Summary:    summary,
		GroupIndex: groupIndex,
		GroupName:  groupName,
		Children:   children,
	}, quantifiable, nil
}

func (p *astParser) parseCharClass() (Node, error) {
	start := p.pos
	p.pos++ // consume '['
	negated := false
	if p.pos < len(p.src) && p.src[p.pos] == '^' {
		negated = true
		p.pos++
	}

	type classAtom struct {
		isSingle bool
		ch       rune
		desc     string
		pos      int
	}
	var items []string
	var prev *classAtom

	flushPrev := func() {
		if prev != nil {
			items = append(items, prev.desc)
			prev = nil
		}
	}

	for p.pos < len(p.src) && p.src[p.pos] != ']' {
		itemPos := p.pos
		if p.src[p.pos] == '-' && prev != nil && prev.isSingle && p.pos+1 < len(p.src) && p.src[p.pos+1] != ']' {
			p.pos++ // consume '-'
			endPos := p.pos
			endAtom, err := p.parseClassAtom(endPos)
			if err != nil {
				return Node{}, err
			}
			if !endAtom.isSingle {
				if p.unicode {
					return Node{}, &SyntaxError{Offset: itemPos, Message: "Invalid character class range"}
				}
				items = append(items, prev.desc, describeClassChar('-'), endAtom.desc)
				prev = nil
				continue
			}
			if prev.ch > endAtom.ch {
				return Node{}, &SyntaxError{Offset: itemPos, Message: fmt.Sprintf("Character class range out of order: %s-%s", describeClassChar(prev.ch), describeClassChar(endAtom.ch))}
			}
			items = append(items, fmt.Sprintf("%s to %s", describeClassChar(prev.ch), describeClassChar(endAtom.ch)))
			prev = nil
			continue
		}

		flushPrev()
		atom, err := p.parseClassAtom(itemPos)
		if err != nil {
			return Node{}, err
		}
		prev = &classAtom{isSingle: atom.isSingle, ch: atom.ch, desc: atom.desc, pos: itemPos}
	}
	flushPrev()

	if p.pos >= len(p.src) || p.src[p.pos] != ']' {
		return Node{}, &SyntaxError{Offset: start, Message: "Unclosed character class '['"}
	}
	p.pos++ // consume ']'

	token := string(p.src[start:p.pos])
	var summary string
	switch {
	case len(items) == 0 && negated:
		summary = "Any character including newlines"
	case len(items) == 0:
		summary = "Empty character class (matches nothing)"
	case negated:
		summary = "Any character except: " + strings.Join(items, ", ")
	default:
		summary = "Any character in: " + strings.Join(items, ", ")
	}
	return Node{Kind: "charclass", Token: token, Summary: summary}, nil
}

type parsedClassAtom struct {
	isSingle bool
	ch       rune
	desc     string
}

func (p *astParser) parseClassAtom(start int) (parsedClassAtom, error) {
	if p.src[p.pos] != '\\' {
		ch := p.src[p.pos]
		p.pos++
		return parsedClassAtom{isSingle: true, ch: ch, desc: describeClassChar(ch)}, nil
	}
	p.pos++ // consume '\'
	if p.pos >= len(p.src) {
		return parsedClassAtom{}, &SyntaxError{Offset: start, Message: "Trailing backslash at end of pattern"}
	}
	ch := p.src[p.pos]
	p.pos++
	switch ch {
	case 'd':
		return parsedClassAtom{desc: "digits (0-9)"}, nil
	case 'D':
		return parsedClassAtom{desc: "non-digits"}, nil
	case 'w':
		return parsedClassAtom{desc: "word characters"}, nil
	case 'W':
		return parsedClassAtom{desc: "non-word characters"}, nil
	case 's':
		return parsedClassAtom{desc: "whitespace"}, nil
	case 'S':
		return parsedClassAtom{desc: "non-whitespace"}, nil
	case 'b':
		return parsedClassAtom{isSingle: true, ch: '\b', desc: "backspace"}, nil
	case 'n':
		return parsedClassAtom{isSingle: true, ch: '\n', desc: "newline"}, nil
	case 'r':
		return parsedClassAtom{isSingle: true, ch: '\r', desc: "carriage return"}, nil
	case 't':
		return parsedClassAtom{isSingle: true, ch: '\t', desc: "tab"}, nil
	case 'f':
		return parsedClassAtom{isSingle: true, ch: '\f', desc: "form feed"}, nil
	case 'v':
		return parsedClassAtom{isSingle: true, ch: '\v', desc: "vertical tab"}, nil
	case '0':
		return parsedClassAtom{isSingle: true, ch: 0, desc: "null (U+0000)"}, nil
	case 'x':
		r, err := p.parseHexEscape(start, 2)
		if err != nil {
			return parsedClassAtom{}, err
		}
		return parsedClassAtom{isSingle: true, ch: r, desc: describeClassChar(r)}, nil
	case 'u':
		r, err := p.parseUnicodeEscape(start)
		if err != nil {
			return parsedClassAtom{}, err
		}
		return parsedClassAtom{isSingle: true, ch: r, desc: describeClassChar(r)}, nil
	case 'p', 'P':
		prop, err := p.parseUnicodeProperty(start)
		if err != nil {
			return parsedClassAtom{}, err
		}
		if ch == 'p' {
			return parsedClassAtom{desc: "Unicode property " + prop}, nil
		}
		return parsedClassAtom{desc: "non-Unicode property " + prop}, nil
	case 'c':
		r, err := p.parseControlEscape(start)
		if err != nil {
			return parsedClassAtom{}, err
		}
		return parsedClassAtom{isSingle: true, ch: r, desc: describeClassChar(r)}, nil
	default:
		return parsedClassAtom{isSingle: true, ch: ch, desc: describeClassChar(ch)}, nil
	}
}

func (p *astParser) parseEscape() (Node, bool, error) {
	start := p.pos
	p.pos++ // consume '\'
	if p.pos >= len(p.src) {
		return Node{}, false, &SyntaxError{Offset: start, Message: "Trailing backslash at end of pattern"}
	}
	ch := p.src[p.pos]
	p.pos++
	switch ch {
	case 'b':
		return Node{Kind: "anchor", Token: `\b`, Summary: "Word boundary"}, false, nil
	case 'B':
		return Node{Kind: "anchor", Token: `\B`, Summary: "Non-word boundary"}, false, nil
	case 'd':
		return Node{Kind: "shorthand", Token: `\d`, Summary: "Any digit (0-9)"}, true, nil
	case 'D':
		return Node{Kind: "shorthand", Token: `\D`, Summary: "Any non-digit character"}, true, nil
	case 'w':
		return Node{Kind: "shorthand", Token: `\w`, Summary: "Any word character (A-Z, a-z, 0-9, _)"}, true, nil
	case 'W':
		return Node{Kind: "shorthand", Token: `\W`, Summary: "Any non-word character"}, true, nil
	case 's':
		return Node{Kind: "shorthand", Token: `\s`, Summary: "Any whitespace character"}, true, nil
	case 'S':
		return Node{Kind: "shorthand", Token: `\S`, Summary: "Any non-whitespace character"}, true, nil
	case 'n':
		return Node{Kind: "escape", Token: `\n`, Summary: "Newline character"}, true, nil
	case 'r':
		return Node{Kind: "escape", Token: `\r`, Summary: "Carriage return character"}, true, nil
	case 't':
		return Node{Kind: "escape", Token: `\t`, Summary: "Tab character"}, true, nil
	case 'f':
		return Node{Kind: "escape", Token: `\f`, Summary: "Form feed character"}, true, nil
	case 'v':
		return Node{Kind: "escape", Token: `\v`, Summary: "Vertical tab character"}, true, nil
	case '0':
		return Node{Kind: "escape", Token: `\0`, Summary: "Null character (U+0000)"}, true, nil
	case '1', '2', '3', '4', '5', '6', '7', '8', '9':
		numStart := p.pos - 1
		for p.pos < len(p.src) && isASCIIDigit(p.src[p.pos]) {
			p.pos++
		}
		numStr := string(p.src[numStart:p.pos])
		return Node{
			Kind:    "backref",
			Token:   `\` + numStr,
			Summary: fmt.Sprintf("Backreference to capturing group #%s", numStr),
		}, true, nil
	case 'k':
		if p.pos >= len(p.src) || p.src[p.pos] != '<' {
			return Node{}, false, &SyntaxError{Offset: start, Message: "Invalid named backreference (expected \\k<name>)"}
		}
		p.pos++ // consume '<'
		nameStart := p.pos
		for p.pos < len(p.src) && p.src[p.pos] != '>' {
			p.pos++
		}
		if p.pos >= len(p.src) {
			return Node{}, false, &SyntaxError{Offset: start, Message: "Unterminated named backreference"}
		}
		name := string(p.src[nameStart:p.pos])
		p.pos++ // consume '>'
		if !isValidGroupName(name) {
			return Node{}, false, &SyntaxError{Offset: nameStart, Message: fmt.Sprintf("Invalid backreference name %s", quoteText(name))}
		}
		return Node{
			Kind:      "backref",
			Token:     string(p.src[start:p.pos]),
			Summary:   fmt.Sprintf("Backreference to named group %s", quoteText(name)),
			GroupName: name,
		}, true, nil
	case 'x':
		r, err := p.parseHexEscape(start, 2)
		if err != nil {
			return Node{}, false, err
		}
		return Node{
			Kind:    "escape",
			Token:   string(p.src[start:p.pos]),
			Summary: formatCodePointSummary("Hex character", r),
		}, true, nil
	case 'u':
		r, err := p.parseUnicodeEscape(start)
		if err != nil {
			return Node{}, false, err
		}
		return Node{
			Kind:    "escape",
			Token:   string(p.src[start:p.pos]),
			Summary: formatCodePointSummary("Unicode character", r),
		}, true, nil
	case 'p', 'P':
		prop, err := p.parseUnicodeProperty(start)
		if err != nil {
			return Node{}, false, err
		}
		summary := "Any character with Unicode property " + prop
		if ch == 'P' {
			summary = "Any character without Unicode property " + prop
		}
		return Node{
			Kind:    "shorthand",
			Token:   string(p.src[start:p.pos]),
			Summary: summary,
		}, true, nil
	case 'c':
		r, err := p.parseControlEscape(start)
		if err != nil {
			return Node{}, false, err
		}
		letter := unicode.ToUpper(p.src[p.pos-1])
		return Node{
			Kind:    "escape",
			Token:   string(p.src[start:p.pos]),
			Summary: fmt.Sprintf("Control character Ctrl+%c (U+%04X)", letter, r),
		}, true, nil
	default:
		return Node{
			Kind:    "escape",
			Token:   string(p.src[start:p.pos]),
			Summary: "Escaped literal " + describeLiteralChar(ch),
		}, true, nil
	}
}

func (p *astParser) parseHexEscape(start, width int) (rune, error) {
	if p.pos+width > len(p.src) {
		return 0, &SyntaxError{Offset: start, Message: "Incomplete hex escape"}
	}
	for i := range width {
		if !isASCIIHex(p.src[p.pos+i]) {
			return 0, &SyntaxError{Offset: start, Message: "Invalid hex escape"}
		}
	}
	val, err := strconv.ParseUint(string(p.src[p.pos:p.pos+width]), 16, 32)
	if err != nil {
		return 0, &SyntaxError{Offset: start, Message: "Invalid hex escape"}
	}
	p.pos += width
	return rune(val), nil
}

func (p *astParser) parseUnicodeEscape(start int) (rune, error) {
	if p.pos < len(p.src) && p.src[p.pos] == '{' {
		p.pos++ // consume '{'
		hexStart := p.pos
		for p.pos < len(p.src) && p.src[p.pos] != '}' {
			if !isASCIIHex(p.src[p.pos]) {
				return 0, &SyntaxError{Offset: start, Message: "Invalid Unicode escape"}
			}
			p.pos++
		}
		if p.pos >= len(p.src) || p.pos == hexStart {
			return 0, &SyntaxError{Offset: start, Message: "Invalid Unicode escape"}
		}
		raw := string(p.src[hexStart:p.pos])
		p.pos++ // consume '}'
		if len(raw) > 6 {
			return 0, &SyntaxError{Offset: start, Message: "Unicode code point out of range"}
		}
		val, err := strconv.ParseUint(raw, 16, 32)
		if err != nil || val > 0x10FFFF {
			return 0, &SyntaxError{Offset: start, Message: "Unicode code point out of range"}
		}
		return rune(val), nil
	}
	return p.parseHexEscape(start, 4)
}

func (p *astParser) parseUnicodeProperty(start int) (string, error) {
	if p.pos >= len(p.src) || p.src[p.pos] != '{' {
		return "", &SyntaxError{Offset: start, Message: "Invalid Unicode property escape"}
	}
	p.pos++ // consume '{'
	propStart := p.pos
	for p.pos < len(p.src) && p.src[p.pos] != '}' {
		r := p.src[p.pos]
		if !isASCIIAlphaNum(r) && r != '_' && r != '=' {
			return "", &SyntaxError{Offset: start, Message: "Invalid Unicode property escape"}
		}
		p.pos++
	}
	if p.pos >= len(p.src) || p.pos == propStart {
		return "", &SyntaxError{Offset: start, Message: "Invalid Unicode property escape"}
	}
	prop := string(p.src[propStart:p.pos])
	p.pos++ // consume '}'
	return prop, nil
}

func (p *astParser) parseControlEscape(start int) (rune, error) {
	if p.pos >= len(p.src) {
		return 0, &SyntaxError{Offset: start, Message: "Invalid control escape"}
	}
	r := p.src[p.pos]
	if !isASCIILetter(r) {
		return 0, &SyntaxError{Offset: start, Message: "Invalid control escape (expected \\cA through \\cZ)"}
	}
	p.pos++
	return r % 32, nil
}

func (p *astParser) parseQuantifier() (string, string, bool, error) {
	if p.pos >= len(p.src) {
		return "", "", false, nil
	}
	var tok, desc string
	switch p.src[p.pos] {
	case '*':
		p.pos++
		tok = "*"
		desc = "0 or more times"
	case '+':
		p.pos++
		tok = "+"
		desc = "1 or more times"
	case '?':
		p.pos++
		tok = "?"
		desc = "0 or 1 time (optional)"
	case '{':
		var ok bool
		var err error
		tok, desc, ok, err = p.tryBraceQuantifier()
		if err != nil || !ok {
			return "", "", false, err
		}
	default:
		return "", "", false, nil
	}
	if p.pos < len(p.src) && p.src[p.pos] == '?' {
		p.pos++
		tok += "?"
		desc += " (lazy, as few as possible)"
	}
	return tok, desc, true, nil
}

func (p *astParser) tryBraceQuantifier() (string, string, bool, error) {
	start := p.pos
	if start >= len(p.src) || p.src[start] != '{' {
		return "", "", false, nil
	}
	i := start + 1
	minStart := i
	for i < len(p.src) && isASCIIDigit(p.src[i]) {
		i++
	}
	if i == minStart || i >= len(p.src) {
		return "", "", false, nil
	}
	minStr := string(p.src[minStart:i])
	hasComma := false
	maxStr := ""
	if p.src[i] == ',' {
		hasComma = true
		i++
		maxStart := i
		for i < len(p.src) && isASCIIDigit(p.src[i]) {
			i++
		}
		maxStr = string(p.src[maxStart:i])
	}
	if i >= len(p.src) || p.src[i] != '}' {
		return "", "", false, nil
	}
	i++ // consume '}'

	minVal, err := parseQuantifierInt(minStr)
	if err != nil {
		return "", "", false, &SyntaxError{Offset: start, Message: "Quantifier value is too large"}
	}
	var desc string
	switch {
	case !hasComma:
		desc = fmt.Sprintf("exactly %d %s", minVal, pluralTime(minVal))
	case maxStr == "":
		desc = fmt.Sprintf("%d or more times", minVal)
	default:
		maxVal, err := parseQuantifierInt(maxStr)
		if err != nil {
			return "", "", false, &SyntaxError{Offset: start, Message: "Quantifier value is too large"}
		}
		if minVal > maxVal {
			return "", "", false, &SyntaxError{Offset: start, Message: fmt.Sprintf("Quantifier range out of order: {%d,%d}", minVal, maxVal)}
		}
		if minVal == maxVal {
			desc = fmt.Sprintf("exactly %d %s", minVal, pluralTime(minVal))
		} else {
			desc = fmt.Sprintf("between %d and %d times", minVal, maxVal)
		}
	}
	p.pos = i
	return string(p.src[start:i]), desc, true, nil
}

func parseQuantifierInt(s string) (int, error) {
	val, err := strconv.Atoi(s)
	if err != nil || val > MaxQuantifier {
		return 0, fmt.Errorf("quantifier %q exceeds %d", s, MaxQuantifier)
	}
	return val, nil
}

func quoteText(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\f':
			b.WriteString(`\f`)
		case '\b':
			b.WriteString(`\b`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func pluralTime(n int) string {
	if n == 1 {
		return "time"
	}
	return "times"
}

func formatLiteralSummary(s string) string {
	if s == " " {
		return "Literal space"
	}
	return "Literal " + quoteText(s)
}

func describeLiteralChar(ch rune) string {
	if ch == ' ' {
		return "space"
	}
	return quoteText(string(ch))
}

func describeClassChar(ch rune) string {
	switch ch {
	case ' ':
		return "space"
	case '\t':
		return "tab"
	case '\n':
		return "newline"
	case '\r':
		return "carriage return"
	case '\f':
		return "form feed"
	case '\v':
		return "vertical tab"
	case 0:
		return "null (U+0000)"
	default:
		if ch < 0x20 || ch == 0x7f {
			return fmt.Sprintf("U+%04X", ch)
		}
		return fmt.Sprintf("'%s'", string(ch))
	}
}

func formatCodePointSummary(prefix string, ch rune) string {
	if ch >= 0x20 && ch <= 0x7e {
		return fmt.Sprintf("%s U+%04X (%s)", prefix, ch, quoteText(string(ch)))
	}
	return fmt.Sprintf("%s U+%04X", prefix, ch)
}

func isASCIIDigit(r rune) bool { return r >= '0' && r <= '9' }
func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}
func isASCIIHex(r rune) bool {
	return isASCIIDigit(r) || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}
func isASCIIAlphaNum(r rune) bool {
	return isASCIIDigit(r) || isASCIILetter(r)
}

func isValidGroupName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if !isASCIILetter(r) && r != '_' && r != '$' {
				return false
			}
		} else {
			if !isASCIIAlphaNum(r) && r != '_' && r != '$' {
				return false
			}
		}
	}
	return true
}
