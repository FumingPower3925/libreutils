package regextool

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// CaptureGroup is one numbered (and optionally named) capture group within a match.
type CaptureGroup struct {
	Index   int    `json:"index"`
	Name    string `json:"name,omitempty"`
	Matched bool   `json:"matched"`
	Value   string `json:"value"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

// Match is one regex match in the test input. Start and End are 0-based Unicode
// code-point offsets into the input string.
type Match struct {
	Index  int            `json:"index"`
	Start  int            `json:"start"`
	End    int            `json:"end"`
	Value  string         `json:"value"`
	Groups []CaptureGroup `json:"groups"`
}

// MatchResult is the output of Test.
type MatchResult struct {
	Flags      string  `json:"flags"`
	Matches    []Match `json:"matches"`
	TotalCount int     `json:"totalCount"`
	Truncated  bool    `json:"truncated"`
	GroupCount int     `json:"groupCount"`
}

// ReplaceResult is the output of Replace.
type ReplaceResult struct {
	Flags        string `json:"flags"`
	Output       string `json:"output"`
	Replacements int    `json:"replacements"`
}

// Test runs pattern with flags against input using Go's linear-time RE2 engine.
// Matches are capped at MaxMatches to prevent unbounded output.
func Test(pattern, flags, input string) (MatchResult, error) {
	re, canonicalFlags, err := compileRE2(pattern, flags)
	if err != nil {
		return MatchResult{}, err
	}
	global := strings.ContainsRune(canonicalFlags, 'g')
	limit := 1
	if global {
		limit = MaxMatches + 1
	}

	rawMatches := re.FindAllStringSubmatchIndex(input, limit)
	truncated := global && len(rawMatches) > MaxMatches
	if truncated {
		rawMatches = rawMatches[:MaxMatches]
	}

	subexpNames := re.SubexpNames()
	groupCount := re.NumSubexp()
	byteToRune := buildByteToRuneTable(input)

	matches := make([]Match, 0, len(rawMatches))
	for i, loc := range rawMatches {
		groups := make([]CaptureGroup, 0, groupCount)
		for g := 1; g <= groupCount; g++ {
			gStart, gEnd := loc[2*g], loc[2*g+1]
			cg := CaptureGroup{
				Index: g,
				Name:  subexpNames[g],
				Start: -1,
				End:   -1,
			}
			if gStart >= 0 && gEnd >= 0 {
				cg.Matched = true
				cg.Value = input[gStart:gEnd]
				cg.Start = byteToRune[gStart]
				cg.End = byteToRune[gEnd]
			}
			groups = append(groups, cg)
		}
		matches = append(matches, Match{
			Index:  i + 1,
			Start:  byteToRune[loc[0]],
			End:    byteToRune[loc[1]],
			Value:  input[loc[0]:loc[1]],
			Groups: groups,
		})
	}

	return MatchResult{
		Flags:      canonicalFlags,
		Matches:    matches,
		TotalCount: len(matches),
		Truncated:  truncated,
		GroupCount: groupCount,
	}, nil
}

// Replace substitutes matches of pattern in input using JS-compatible
// replacement tokens ($$, $&, $`, $', $1..$99, $<name>).
func Replace(pattern, flags, input, template string) (ReplaceResult, error) {
	re, canonicalFlags, err := compileRE2(pattern, flags)
	if err != nil {
		return ReplaceResult{}, err
	}
	global := strings.ContainsRune(canonicalFlags, 'g')
	limit := 1
	if global {
		limit = -1
	}

	rawMatches := re.FindAllStringSubmatchIndex(input, limit)
	if len(rawMatches) == 0 {
		return ReplaceResult{
			Flags:        canonicalFlags,
			Output:       input,
			Replacements: 0,
		}, nil
	}

	subexpNames := re.SubexpNames()
	nameToIdx := map[string]int{}
	for idx, name := range subexpNames {
		if idx > 0 && name != "" {
			nameToIdx[name] = idx
		}
	}
	hasNamed := len(nameToIdx) > 0
	groupCount := re.NumSubexp()

	var out strings.Builder
	out.Grow(len(input))
	cursor := 0
	for _, loc := range rawMatches {
		out.WriteString(input[cursor:loc[0]])
		out.WriteString(expandReplacement(template, input, loc, groupCount, hasNamed, nameToIdx))
		cursor = loc[1]
	}
	out.WriteString(input[cursor:])

	return ReplaceResult{
		Flags:        canonicalFlags,
		Output:       out.String(),
		Replacements: len(rawMatches),
	}, nil
}

// expandReplacement implements ECMAScript GetSubstitution semantics for
// $$, $&, $`, $', $n, $nn, and $<name>.
func expandReplacement(template, input string, loc []int, groupCount int, hasNamed bool, nameToIdx map[string]int) string {
	var b strings.Builder
	b.Grow(len(template))
	for i := 0; i < len(template); i++ {
		if template[i] != '$' || i+1 >= len(template) {
			b.WriteByte(template[i])
			continue
		}
		next := template[i+1]
		switch {
		case next == '$':
			b.WriteByte('$')
			i++
		case next == '&':
			b.WriteString(input[loc[0]:loc[1]])
			i++
		case next == '`':
			b.WriteString(input[:loc[0]])
			i++
		case next == '\'':
			b.WriteString(input[loc[1]:])
			i++
		case next == '<' && hasNamed:
			closeIdx := strings.IndexByte(template[i+2:], '>')
			if closeIdx < 0 {
				b.WriteByte('$')
				continue
			}
			name := template[i+2 : i+2+closeIdx]
			if gIdx, ok := nameToIdx[name]; ok {
				gStart, gEnd := loc[2*gIdx], loc[2*gIdx+1]
				if gStart >= 0 && gEnd >= 0 {
					b.WriteString(input[gStart:gEnd])
				}
			}
			i += 2 + closeIdx
		case next >= '0' && next <= '9':
			if groupCount == 0 {
				b.WriteByte('$')
				continue
			}
			d1 := int(next - '0')
			// Check two-digit group index first when available.
			if i+2 < len(template) && template[i+2] >= '0' && template[i+2] <= '9' {
				d2 := int(template[i+2] - '0')
				two := d1*10 + d2
				if two >= 1 && two <= groupCount {
					gStart, gEnd := loc[2*two], loc[2*two+1]
					if gStart >= 0 && gEnd >= 0 {
						b.WriteString(input[gStart:gEnd])
					}
					i += 2
					continue
				}
			}
			if d1 >= 1 && d1 <= groupCount {
				gStart, gEnd := loc[2*d1], loc[2*d1+1]
				if gStart >= 0 && gEnd >= 0 {
					b.WriteString(input[gStart:gEnd])
				}
				i++
				continue
			}
			b.WriteByte('$')
		default:
			b.WriteByte('$')
		}
	}
	return b.String()
}

func compileRE2(pattern, flags string) (*regexp.Regexp, string, error) {
	canonicalFlags, err := ParseFlags(flags)
	if err != nil {
		return nil, "", err
	}
	if utf8.RuneCountInString(pattern) > MaxPatternLength {
		return nil, "", &SyntaxError{
			Offset:  MaxPatternLength,
			Message: fmt.Sprintf("Pattern exceeds maximum length of %d characters", MaxPatternLength),
		}
	}

	re2Pattern := translateNamedGroupsForRE2(pattern)
	var inline strings.Builder
	for _, r := range canonicalFlags {
		if r == 'i' || r == 'm' || r == 's' {
			inline.WriteRune(r)
		}
	}
	if inline.Len() > 0 {
		re2Pattern = "(?" + inline.String() + ")" + re2Pattern
	}
	re, err := regexp.Compile(re2Pattern)
	if err != nil {
		return nil, "", &SyntaxError{Offset: -1, Message: err.Error()}
	}
	return re, canonicalFlags, nil
}

// translateNamedGroupsForRE2 converts JS-style named capture groups (?<name>...)
// into Go RE2-style (?P<name>...) outside character classes and escapes.
func translateNamedGroupsForRE2(pattern string) string {
	var b strings.Builder
	b.Grow(len(pattern))
	inClass := false
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		if ch == '\\' && i+1 < len(pattern) {
			b.WriteByte(ch)
			b.WriteByte(pattern[i+1])
			i++
			continue
		}
		if inClass {
			if ch == ']' {
				inClass = false
			}
			b.WriteByte(ch)
			continue
		}
		if ch == '[' {
			inClass = true
			b.WriteByte(ch)
			continue
		}
		if ch == '(' && i+3 < len(pattern) && pattern[i+1] == '?' && pattern[i+2] == '<' {
			next := pattern[i+3]
			if next != '=' && next != '!' {
				b.WriteString("(?P<")
				i += 2
				continue
			}
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func buildByteToRuneTable(s string) []int {
	table := make([]int, len(s)+1)
	runeIdx := 0
	for byteIdx := range s {
		table[byteIdx] = runeIdx
		runeIdx++
	}
	table[len(s)] = runeIdx
	return table
}
