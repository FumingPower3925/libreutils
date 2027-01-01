// Package globtool evaluates glob patterns (*, ?, **, [...], {...}) and
// .gitignore rule files (# comments, ! negation, leading/trailing /) against
// lists of file paths using a memoized linear-time matcher.
package globtool

import (
	"fmt"
	"strings"
)

// Limits to protect against pathological patterns or oversized input.
const (
	MaxInputBytes      = 1 << 20 // 1 MiB
	MaxBraceExpansions = 256
	MaxBraceDepth      = 8
)

// Modes.
const (
	ModeGlob      = "glob"
	ModeGitignore = "gitignore"
)

// Path match statuses.
const (
	StatusMatched    = "matched"
	StatusIgnored    = "ignored"
	StatusReincluded = "reincluded"
	StatusUnmatched  = "unmatched"
)

// Preset is a built-in sample configuration for the UI.
type Preset struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Mode     string `json:"mode"`
	Patterns string `json:"patterns"`
	Paths    string `json:"paths"`
}

// Options configures evaluation.
type Options struct {
	Mode            string `json:"mode"`
	CaseInsensitive bool   `json:"caseInsensitive"`
}

// PathResult is the evaluation outcome for one path line.
type PathResult struct {
	Path        string `json:"path"`
	Status      string `json:"status"`
	Matched     bool   `json:"matched"`
	RuleIndex   int    `json:"ruleIndex"`
	RuleText    string `json:"ruleText,omitempty"`
	Explanation string `json:"explanation"`
}

// Summary counts outcomes across all evaluated paths.
type Summary struct {
	Total      int `json:"total"`
	Matched    int `json:"matched"`
	Ignored    int `json:"ignored"`
	Reincluded int `json:"reincluded"`
	Unmatched  int `json:"unmatched"`
}

// Result is returned by Evaluate on success.
type Result struct {
	Mode      string       `json:"mode"`
	RuleCount int          `json:"ruleCount"`
	Summary   Summary      `json:"summary"`
	Results   []PathResult `json:"results"`
}

// SyntaxError reports a malformed glob pattern with 1-based line & column.
type SyntaxError struct {
	Detail string `json:"message"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

func (e *SyntaxError) Error() string {
	if e.Line > 0 && e.Column > 0 {
		return fmt.Sprintf("%s (line %d, column %d)", e.Detail, e.Line, e.Column)
	}
	return e.Detail
}

// Presets returns the built-in Go repo, Node/Web repo and .gitignore samples.
func Presets() []Preset {
	return []Preset{
		{
			ID:       "go-repo",
			Label:    "Go repo",
			Mode:     ModeGlob,
			Patterns: "**/*.go\n!**/*_test.go",
			Paths: strings.Join([]string{
				"cmd/build/main.go",
				"pkg/tools/globtool/globtool.go",
				"pkg/tools/globtool/globtool_test.go",
				"internal/site/styles.css",
				"README.md",
				"go.mod",
			}, "\n"),
		},
		{
			ID:       "node-web",
			Label:    "Node / Web repo",
			Mode:     ModeGlob,
			Patterns: "{src,packages}/**/*.{ts,tsx,css}\n!**/fixtures/**",
			Paths: strings.Join([]string{
				"src/index.ts",
				"src/components/Button.tsx",
				"src/styles/theme.css",
				"packages/ui/card.ts",
				"src/fixtures/mock.ts",
				"dist/bundle.js",
				"package.json",
			}, "\n"),
		},
		{
			ID:    "gitignore",
			Label: ".gitignore",
			Mode:  ModeGitignore,
			Patterns: strings.Join([]string{
				"# Build outputs and logs",
				"dist/",
				"*.log",
				"!important.log",
				"/local.env",
				"**/tmp/**",
			}, "\n"),
			Paths: strings.Join([]string{
				"dist/index.html",
				"dist/",
				"server.log",
				"logs/debug.log",
				"important.log",
				"local.env",
				"config/local.env",
				"cache/tmp/session.dat",
				"src/app.go",
			}, "\n"),
		},
	}
}

type rule struct {
	line     int
	raw      string
	negated  bool
	dirOnly  bool
	anchored bool
	expanded [][]globToken // brace-expanded compiled patterns
}

type tokKind int

const (
	tokLit tokKind = iota
	tokAnyChar
	tokStar
	tokGlobstar
	tokClass
)

type charRange struct {
	lo, hi rune
}

type globToken struct {
	kind    tokKind
	ch      rune
	negated bool
	ranges  []charRange
}

// Evaluate compiles patternText and evaluates every non-empty path in pathText.
func Evaluate(patternText, pathText string, opts Options) (Result, error) {
	if len(patternText) > MaxInputBytes || len(pathText) > MaxInputBytes {
		return Result{}, &SyntaxError{Detail: fmt.Sprintf("input exceeds %d bytes", MaxInputBytes)}
	}
	mode := ModeGlob
	if opts.Mode == ModeGitignore {
		mode = ModeGitignore
	}

	rules, err := parseRules(patternText, mode, opts.CaseInsensitive)
	if err != nil {
		return Result{}, err
	}

	var paths []string
	for rawLine := range strings.SplitSeq(pathText, "\n") {
		p := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
		if p == "" {
			continue
		}
		paths = append(paths, p)
	}

	res := Result{
		Mode:      mode,
		RuleCount: len(rules),
		Results:   make([]PathResult, 0, len(paths)),
	}
	res.Summary.Total = len(paths)

	for _, p := range paths {
		pr := evalPath(p, rules, mode, opts.CaseInsensitive)
		res.Results = append(res.Results, pr)
		switch pr.Status {
		case StatusMatched:
			res.Summary.Matched++
		case StatusIgnored:
			res.Summary.Ignored++
		case StatusReincluded:
			res.Summary.Reincluded++
		default:
			res.Summary.Unmatched++
		}
	}
	return res, nil
}

func trimTrailingUnescapedSpaces(s string) string {
	end := len(s)
	for end > 0 && s[end-1] == ' ' {
		// Count preceding backslashes
		bs := 0
		for k := end - 2; k >= 0 && s[k] == '\\'; k-- {
			bs++
		}
		if bs%2 == 1 {
			break
		}
		end--
	}
	return s[:end]
}

func parseRules(patternText, mode string, caseInsensitive bool) ([]rule, error) {
	var rules []rule
	lines := strings.Split(patternText, "\n")
	for idx, rawLine := range lines {
		lineNo := idx + 1
		line := strings.TrimRight(rawLine, "\r")
		if mode == ModeGitignore {
			line = trimTrailingUnescapedSpaces(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
		} else {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
		}

		raw := line
		pat := line
		negated := false
		if strings.HasPrefix(pat, "!") {
			negated = true
			pat = pat[1:]
		} else if strings.HasPrefix(pat, `\!`) || strings.HasPrefix(pat, `\#`) {
			pat = pat[1:]
		}

		dirOnly := false
		anchored := mode == ModeGlob
		if mode == ModeGitignore {
			if strings.HasSuffix(pat, "/") {
				dirOnly = true
				pat = strings.TrimSuffix(pat, "/")
			}
			if strings.HasPrefix(pat, "/") {
				anchored = true
				pat = strings.TrimPrefix(pat, "/")
			} else if strings.Contains(pat, "/") {
				anchored = true
			}
		}

		if pat == "" {
			return nil, &SyntaxError{Detail: "empty pattern", Line: lineNo, Column: 1}
		}

		expandedStrs, err := expandBraces(pat, lineNo, 0)
		if err != nil {
			return nil, err
		}
		compiled := make([][]globToken, 0, len(expandedStrs))
		for _, exp := range expandedStrs {
			toks, err := compileGlob(exp, lineNo, caseInsensitive)
			if err != nil {
				return nil, err
			}
			compiled = append(compiled, toks)
		}

		rules = append(rules, rule{
			line:     lineNo,
			raw:      raw,
			negated:  negated,
			dirOnly:  dirOnly,
			anchored: anchored,
			expanded: compiled,
		})
	}
	return rules, nil
}

func expandBraces(pat string, lineNo, depth int) ([]string, error) {
	if depth > MaxBraceDepth {
		return nil, &SyntaxError{Detail: fmt.Sprintf("brace nesting exceeds maximum depth %d", MaxBraceDepth), Line: lineNo, Column: 1}
	}

	// Find first unescaped '{' outside '[...]' and also reject unmatched '}'
	openIdx := -1
	inClass := false
	for i := 0; i < len(pat); i++ {
		if pat[i] == '\\' && i+1 < len(pat) {
			i++
			continue
		}
		if inClass {
			if pat[i] == ']' {
				inClass = false
			}
			continue
		}
		if pat[i] == '[' {
			inClass = true
			continue
		}
		if pat[i] == '{' {
			openIdx = i
			break
		}
		if pat[i] == '}' {
			return nil, &SyntaxError{Detail: "unexpected closing brace '}'", Line: lineNo, Column: i + 1}
		}
	}
	if openIdx < 0 {
		return []string{pat}, nil
	}

	// Find matching '}' and top-level ',' separators
	braceDepth := 0
	closeIdx := -1
	var splits []int
	inClass = false
	for i := openIdx; i < len(pat); i++ {
		if pat[i] == '\\' && i+1 < len(pat) {
			i++
			continue
		}
		if inClass {
			if pat[i] == ']' {
				inClass = false
			}
			continue
		}
		if pat[i] == '[' {
			inClass = true
			continue
		}
		switch pat[i] {
		case '{':
			braceDepth++
		case '}':
			braceDepth--
			if braceDepth == 0 {
				closeIdx = i
			}
		case ',':
			if braceDepth == 1 {
				splits = append(splits, i)
			}
		}
		if closeIdx >= 0 {
			break
		}
	}
	if closeIdx < 0 {
		return nil, &SyntaxError{Detail: "unclosed brace '{'", Line: lineNo, Column: openIdx + 1}
	}

	prefix := pat[:openIdx]
	suffix := pat[closeIdx+1:]
	var alts []string
	start := openIdx + 1
	for _, sp := range splits {
		alts = append(alts, pat[start:sp])
		start = sp + 1
	}
	alts = append(alts, pat[start:closeIdx])

	suffixExpanded, err := expandBraces(suffix, lineNo, depth)
	if err != nil {
		return nil, err
	}

	var results []string
	for _, alt := range alts {
		altExpanded, err := expandBraces(alt, lineNo, depth+1)
		if err != nil {
			return nil, err
		}
		for _, a := range altExpanded {
			for _, s := range suffixExpanded {
				results = append(results, prefix+a+s)
				if len(results) > MaxBraceExpansions {
					return nil, &SyntaxError{Detail: fmt.Sprintf("brace expansion exceeds limit of %d patterns", MaxBraceExpansions), Line: lineNo, Column: openIdx + 1}
				}
			}
		}
	}
	return results, nil
}

func foldRune(r rune, caseInsensitive bool) rune {
	if !caseInsensitive {
		return r
	}
	if r >= 'A' && r <= 'Z' {
		return r + 32
	}
	return r
}

func compileGlob(pat string, lineNo int, caseInsensitive bool) ([]globToken, error) {
	runes := []rune(pat)
	n := len(runes)
	var toks []globToken
	i := 0
	for i < n {
		r := runes[i]
		if r == '\\' {
			if i+1 >= n {
				return nil, &SyntaxError{Detail: "trailing escape backslash '\\'", Line: lineNo, Column: i + 1}
			}
			toks = append(toks, globToken{kind: tokLit, ch: foldRune(runes[i+1], caseInsensitive)})
			i += 2
			continue
		}
		if r == '?' {
			toks = append(toks, globToken{kind: tokAnyChar})
			i++
			continue
		}
		if r == '*' {
			if i+1 < n && runes[i+1] == '*' {
				for i < n && runes[i] == '*' {
					i++
				}
				// Collapse consecutive globstars
				if len(toks) == 0 || toks[len(toks)-1].kind != tokGlobstar {
					toks = append(toks, globToken{kind: tokGlobstar})
				}
				continue
			}
			toks = append(toks, globToken{kind: tokStar})
			i++
			continue
		}
		if r == '[' {
			startCol := i + 1
			i++
			if i >= n {
				return nil, &SyntaxError{Detail: "unclosed character class '['", Line: lineNo, Column: startCol}
			}
			neg := false
			if runes[i] == '!' || runes[i] == '^' {
				neg = true
				i++
			}
			var ranges []charRange
			closed := false
			for i < n {
				if runes[i] == ']' && len(ranges) > 0 {
					i++
					closed = true
					break
				}
				lo := runes[i]
				if lo == '\\' && i+1 < n {
					i++
					lo = runes[i]
				}
				if i+2 < n && runes[i+1] == '-' && runes[i+2] != ']' {
					hi := runes[i+2]
					step := 3
					if hi == '\\' && i+3 < n {
						hi = runes[i+3]
						step = 4
					}
					loF := foldRune(lo, caseInsensitive)
					hiF := foldRune(hi, caseInsensitive)
					if loF > hiF {
						return nil, &SyntaxError{Detail: fmt.Sprintf("invalid character range '%c-%c'", lo, hi), Line: lineNo, Column: startCol}
					}
					ranges = append(ranges, charRange{lo: loF, hi: hiF})
					i += step
					continue
				}
				loF := foldRune(lo, caseInsensitive)
				ranges = append(ranges, charRange{lo: loF, hi: loF})
				i++
			}
			if !closed {
				return nil, &SyntaxError{Detail: "unclosed character class '['", Line: lineNo, Column: startCol}
			}
			toks = append(toks, globToken{kind: tokClass, negated: neg, ranges: ranges})
			continue
		}
		toks = append(toks, globToken{kind: tokLit, ch: foldRune(r, caseInsensitive)})
		i++
	}
	return toks, nil
}

func matchClass(tok globToken, r rune) bool {
	if r == '/' {
		return false
	}
	found := false
	for _, rg := range tok.ranges {
		if r >= rg.lo && r <= rg.hi {
			found = true
			break
		}
	}
	if tok.negated {
		return !found
	}
	return found
}

// matchTokens runs a memoized match of compiled glob tokens against path runes.
func matchTokens(toks []globToken, path []rune) bool {
	tn := len(toks)
	pn := len(path)
	// memo: 0 = unknown, 1 = false, 2 = true
	memo := make([]uint8, (tn+1)*(pn+1))

	var dp func(ti, pi int) bool
	dp = func(ti, pi int) bool {
		idx := ti*(pn+1) + pi
		if memo[idx] != 0 {
			return memo[idx] == 2
		}
		var ok bool
		switch {
		case ti == tn:
			ok = pi == pn
		case toks[ti].kind == tokGlobstar:
			switch {
			case ti+1 < tn && toks[ti+1].kind == tokLit && toks[ti+1].ch == '/' && dp(ti+2, pi):
				// Case 1: "**/..." matches zero directories (skip both "**" and following "/")
				ok = true
			case dp(ti+1, pi):
				// Match zero characters
				ok = true
			case pi < pn && dp(ti, pi+1):
				// Consume any character including '/'
				ok = true
			}
		case toks[ti].kind == tokStar:
			if dp(ti+1, pi) {
				ok = true
			} else if pi < pn && path[pi] != '/' && dp(ti, pi+1) {
				ok = true
			}
		case toks[ti].kind == tokAnyChar:
			ok = pi < pn && path[pi] != '/' && dp(ti+1, pi+1)
		case toks[ti].kind == tokClass:
			ok = pi < pn && matchClass(toks[ti], path[pi]) && dp(ti+1, pi+1)
		case toks[ti].kind == tokLit:
			ok = pi < pn && path[pi] == toks[ti].ch && dp(ti+1, pi+1)
		}
		if ok {
			memo[idx] = 2
		} else {
			memo[idx] = 1
		}
		return ok
	}
	return dp(0, 0)
}

func foldRunes(s string, caseInsensitive bool) []rune {
	r := []rune(s)
	if !caseInsensitive {
		return r
	}
	for i := range r {
		r[i] = foldRune(r[i], true)
	}
	return r
}

func matchRuleSingle(r rule, candidate string, caseInsensitive bool) bool {
	target := foldRunes(candidate, caseInsensitive)
	for _, toks := range r.expanded {
		if matchTokens(toks, target) {
			return true
		}
	}
	return false
}

func ruleMatchesPath(r rule, rawPath, mode string, caseInsensitive bool) bool {
	// Normalize leading "./"
	p := strings.TrimPrefix(rawPath, "./")
	isDir := strings.HasSuffix(p, "/")
	clean := strings.TrimSuffix(p, "/")
	if clean == "" {
		return false
	}

	if mode == ModeGlob {
		return matchRuleSingle(r, clean, caseInsensitive) || (isDir && matchRuleSingle(r, p, caseInsensitive))
	}

	// .gitignore matching:
	// Collect candidate prefixes:
	// - if dirOnly: only directories (clean itself if isDir, plus all strict parent directories)
	// - if !dirOnly: clean itself, plus for positive rules all strict parent directories
	matchTarget := func(target string) bool {
		if r.anchored {
			return matchRuleSingle(r, target, caseInsensitive)
		}
		// Unanchored matches basename or full path
		if matchRuleSingle(r, target, caseInsensitive) {
			return true
		}
		if _, after, ok := strings.CutLast(target, "/"); ok {
			return matchRuleSingle(r, after, caseInsensitive)
		}
		return false
	}

	if r.dirOnly {
		if isDir && matchTarget(clean) {
			return true
		}
		// Check ancestor directories (e.g. "dist/" ignores "dist/index.html")
		parts := strings.Split(clean, "/")
		for k := 1; k < len(parts); k++ {
			anc := strings.Join(parts[:k], "/")
			if matchTarget(anc) {
				return true
			}
		}
		return false
	}

	if matchTarget(clean) {
		return true
	}
	if !r.negated {
		parts := strings.Split(clean, "/")
		for k := 1; k < len(parts); k++ {
			anc := strings.Join(parts[:k], "/")
			if matchTarget(anc) {
				return true
			}
		}
	}
	return false
}

func evalPath(rawPath string, rules []rule, mode string, caseInsensitive bool) PathResult {
	if mode == ModeGitignore {
		ignored := false
		everIgnored := false
		ruleIdx := 0
		ruleText := ""
		for _, r := range rules {
			if !ruleMatchesPath(r, rawPath, mode, caseInsensitive) {
				continue
			}
			if r.negated {
				if ignored {
					ignored = false
					ruleIdx = r.line
					ruleText = r.raw
				}
			} else {
				ignored = true
				everIgnored = true
				ruleIdx = r.line
				ruleText = r.raw
			}
		}
		if ignored {
			return PathResult{
				Path:        rawPath,
				Status:      StatusIgnored,
				Matched:     true,
				RuleIndex:   ruleIdx,
				RuleText:    ruleText,
				Explanation: fmt.Sprintf("Ignored by rule #%d (%s)", ruleIdx, ruleText),
			}
		}
		if everIgnored && ruleIdx > 0 {
			return PathResult{
				Path:        rawPath,
				Status:      StatusReincluded,
				Matched:     false,
				RuleIndex:   ruleIdx,
				RuleText:    ruleText,
				Explanation: fmt.Sprintf("Re-included by rule #%d (%s)", ruleIdx, ruleText),
			}
		}
		return PathResult{
			Path:        rawPath,
			Status:      StatusUnmatched,
			Matched:     false,
			RuleIndex:   0,
			Explanation: "Not ignored",
		}
	}

	// Standard glob mode
	matched := false
	excluded := false
	ruleIdx := 0
	ruleText := ""
	for _, r := range rules {
		if !ruleMatchesPath(r, rawPath, mode, caseInsensitive) {
			continue
		}
		if r.negated {
			if matched {
				matched = false
				excluded = true
				ruleIdx = r.line
				ruleText = r.raw
			}
		} else {
			matched = true
			excluded = false
			ruleIdx = r.line
			ruleText = r.raw
		}
	}
	if matched {
		return PathResult{
			Path:        rawPath,
			Status:      StatusMatched,
			Matched:     true,
			RuleIndex:   ruleIdx,
			RuleText:    ruleText,
			Explanation: fmt.Sprintf("Matched by pattern #%d (%s)", ruleIdx, ruleText),
		}
	}
	if excluded && ruleIdx > 0 {
		return PathResult{
			Path:        rawPath,
			Status:      StatusIgnored,
			Matched:     false,
			RuleIndex:   ruleIdx,
			RuleText:    ruleText,
			Explanation: fmt.Sprintf("Excluded by negation #%d (%s)", ruleIdx, ruleText),
		}
	}
	return PathResult{
		Path:        rawPath,
		Status:      StatusUnmatched,
		Matched:     false,
		RuleIndex:   0,
		Explanation: "No match",
	}
}
