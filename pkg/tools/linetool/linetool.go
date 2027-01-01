// Package linetool implements a composable line-based text workbench:
// split, trim, blank removal, substring/regex filtering, sorting (including
// natural numeric and line-length sorting), deduplication and frequency
// counting, prefix/suffix wrapping, line numbering, and joining.
//
// It uses only the Go standard library and serves as the reference engine
// for the browser script of the Line-Based Text Toolkit.
package linetool

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SortMode selects how lines are ordered.
type SortMode string

const (
	SortNone        SortMode = "none"
	SortAsc         SortMode = "asc"
	SortDesc        SortMode = "desc"
	SortNaturalAsc  SortMode = "natural-asc"
	SortNaturalDesc SortMode = "natural-desc"
	SortLengthAsc   SortMode = "length-asc"
	SortLengthDesc  SortMode = "length-desc"
	SortReverse     SortMode = "reverse"
)

// DedupMode selects how duplicate lines are handled.
type DedupMode string

const (
	DedupNone           DedupMode = "none"
	DedupUniqueFirst    DedupMode = "unique-first"
	DedupDuplicatesOnly DedupMode = "duplicates-only"
	DedupUniqueOnly     DedupMode = "unique-only"
	DedupFrequency      DedupMode = "frequency"
)

// TrimMode selects which ends of each line have whitespace removed.
type TrimMode string

const (
	TrimNone     TrimMode = "none"
	TrimBoth     TrimMode = "both"
	TrimLeading  TrimMode = "leading"
	TrimTrailing TrimMode = "trailing"
)

// FilterMode selects whether matching lines are kept or removed.
type FilterMode string

const (
	FilterNone   FilterMode = "none"
	FilterKeep   FilterMode = "keep"
	FilterRemove FilterMode = "remove"
)

// NumberMode selects how line numbers are prepended.
type NumberMode string

const (
	NumberNone   NumberMode = "none"
	NumberDot    NumberMode = "dot"
	NumberColon  NumberMode = "colon"
	NumberTab    NumberMode = "tab"
	NumberPadded NumberMode = "padded"
)

// Options configures the line transformation pipeline.
//
// Stages run in deterministic order:
//  1. Split (if SplitDelimiter is non-empty)
//  2. Trim & RemoveBlank
//  3. Filter (Keep or Remove by substring or regex)
//  4. Sort
//  5. Deduplicate / Frequency count
//  6. Wrap (Prefix/Suffix) & Number
//  7. Join (with JoinDelimiter if JoinLines is true, else "\n")
type Options struct {
	SplitDelimiter   string     `json:"splitDelimiter"`
	Trim             TrimMode   `json:"trim"`
	RemoveBlank      bool       `json:"removeBlank"`
	FilterMode       FilterMode `json:"filterMode"`
	FilterPattern    string     `json:"filterPattern"`
	FilterRegex      bool       `json:"filterRegex"`
	FilterIgnoreCase bool       `json:"filterIgnoreCase"`
	Sort             SortMode   `json:"sort"`
	Dedup            DedupMode  `json:"dedup"`
	IgnoreCase       bool       `json:"ignoreCase"`
	Prefix           string     `json:"prefix"`
	Suffix           string     `json:"suffix"`
	NumberMode       NumberMode `json:"numberMode"`
	NumberStart      int        `json:"numberStart"`
	JoinLines        bool       `json:"joinLines"`
	JoinDelimiter    string     `json:"joinDelimiter"`
}

// DefaultOptions returns options with no active transforms and NumberStart = 1.
func DefaultOptions() Options {
	return Options{
		Trim:        TrimNone,
		FilterMode:  FilterNone,
		Sort:        SortNone,
		Dedup:       DedupNone,
		NumberMode:  NumberNone,
		NumberStart: 1,
	}
}

// Stats summarizes before/after metrics for a Transform run.
type Stats struct {
	InputLines  int `json:"inputLines"`
	OutputLines int `json:"outputLines"`
	LineDelta   int `json:"lineDelta"`
	UniqueLines int `json:"uniqueLines"`
	BlankLines  int `json:"blankLines"`
	InputChars  int `json:"inputChars"`
	OutputChars int `json:"outputChars"`
}

// Result holds the transformed output, resulting lines, and statistics.
type Result struct {
	Output string   `json:"output"`
	Lines  []string `json:"lines"`
	Stats  Stats    `json:"stats"`
}

// Transform applies the configured line pipeline to input.
func Transform(input string, opts Options) (Result, error) {
	if opts.Trim == "" {
		opts.Trim = TrimNone
	}
	if opts.FilterMode == "" {
		opts.FilterMode = FilterNone
	}
	if opts.Sort == "" {
		opts.Sort = SortNone
	}
	if opts.Dedup == "" {
		opts.Dedup = DedupNone
	}
	if opts.NumberMode == "" {
		opts.NumberMode = NumberNone
	}

	// Validate filter regex even when input is empty so users see errors immediately.
	var filterRe *regexp.Regexp
	if (opts.FilterMode == FilterKeep || opts.FilterMode == FilterRemove) && opts.FilterPattern != "" && opts.FilterRegex {
		pat := opts.FilterPattern
		if opts.FilterIgnoreCase {
			pat = "(?i)" + pat
		}
		var err error
		filterRe, err = regexp.Compile(pat)
		if err != nil {
			return Result{}, fmt.Errorf("invalid filter regex: %w", err)
		}
	}

	if err := validateModes(opts); err != nil {
		return Result{}, err
	}

	inputChars := utf8.RuneCountInString(input)
	if input == "" {
		return Result{
			Output: "",
			Lines:  []string{},
			Stats:  Stats{InputChars: inputChars},
		}, nil
	}

	lines := splitInputLines(input)
	inputLines := len(lines)

	// 1. Split by custom delimiter.
	if opts.SplitDelimiter != "" {
		expanded := make([]string, 0, len(lines))
		for _, line := range lines {
			expanded = append(expanded, strings.Split(line, opts.SplitDelimiter)...)
		}
		lines = expanded
	}

	// 2. Trim whitespace & remove blank lines.
	if opts.Trim != TrimNone || opts.RemoveBlank {
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			line = trimLine(line, opts.Trim)
			if opts.RemoveBlank && isBlank(line) {
				continue
			}
			kept = append(kept, line)
		}
		lines = kept
	}

	// 3. Filter lines.
	if (opts.FilterMode == FilterKeep || opts.FilterMode == FilterRemove) && opts.FilterPattern != "" {
		kept := make([]string, 0, len(lines))
		needle := opts.FilterPattern
		if !opts.FilterRegex && opts.FilterIgnoreCase {
			needle = foldLower(needle)
		}
		for _, line := range lines {
			var matched bool
			switch {
			case opts.FilterRegex:
				matched = filterRe.MatchString(line)
			case opts.FilterIgnoreCase:
				matched = strings.Contains(foldLower(line), needle)
			default:
				matched = strings.Contains(line, needle)
			}
			if (opts.FilterMode == FilterKeep && matched) || (opts.FilterMode == FilterRemove && !matched) {
				kept = append(kept, line)
			}
		}
		lines = kept
	}

	// 4. Sort lines.
	lines = sortLines(lines, opts.Sort, opts.IgnoreCase)

	// 5. Deduplicate / Frequency count.
	lines = dedupLines(lines, opts.Dedup, opts.IgnoreCase)

	// 6. Wrap with prefix/suffix and prepend line numbers.
	if opts.Prefix != "" || opts.Suffix != "" {
		for i, line := range lines {
			lines[i] = opts.Prefix + line + opts.Suffix
		}
	}
	if opts.NumberMode != NumberNone && len(lines) > 0 {
		lines = numberLines(lines, opts.NumberMode, opts.NumberStart)
	}

	// 7. Join lines.
	var output string
	if opts.JoinLines {
		output = strings.Join(lines, opts.JoinDelimiter)
	} else {
		output = strings.Join(lines, "\n")
	}

	// Compute stats on the resulting lines.
	uniqueSet := make(map[string]struct{}, len(lines))
	blankCount := 0
	for _, line := range lines {
		uniqueSet[line] = struct{}{}
		if isBlank(line) {
			blankCount++
		}
	}

	outputLines := len(lines)
	if opts.JoinLines && len(lines) > 0 {
		outputLines = len(splitInputLines(output))
	}

	return Result{
		Output: output,
		Lines:  lines,
		Stats: Stats{
			InputLines:  inputLines,
			OutputLines: outputLines,
			LineDelta:   outputLines - inputLines,
			UniqueLines: len(uniqueSet),
			BlankLines:  blankCount,
			InputChars:  inputChars,
			OutputChars: utf8.RuneCountInString(output),
		},
	}, nil
}

func validateModes(opts Options) error {
	switch opts.Trim {
	case TrimNone, TrimBoth, TrimLeading, TrimTrailing:
	default:
		return errors.New("unknown trim mode: " + string(opts.Trim))
	}
	switch opts.FilterMode {
	case FilterNone, FilterKeep, FilterRemove:
	default:
		return errors.New("unknown filter mode: " + string(opts.FilterMode))
	}
	switch opts.Sort {
	case SortNone, SortAsc, SortDesc, SortNaturalAsc, SortNaturalDesc, SortLengthAsc, SortLengthDesc, SortReverse:
	default:
		return errors.New("unknown sort mode: " + string(opts.Sort))
	}
	switch opts.Dedup {
	case DedupNone, DedupUniqueFirst, DedupDuplicatesOnly, DedupUniqueOnly, DedupFrequency:
	default:
		return errors.New("unknown deduplicate mode: " + string(opts.Dedup))
	}
	switch opts.NumberMode {
	case NumberNone, NumberDot, NumberColon, NumberTab, NumberPadded:
	default:
		return errors.New("unknown number mode: " + string(opts.NumberMode))
	}
	return nil
}

// splitInputLines normalizes CRLF and CR line endings to LF and strips a single
// trailing newline (if present) so pasted text with a final newline does not
// produce a phantom empty line.
func splitInputLines(input string) []string {
	if input == "" {
		return []string{}
	}
	normalized := strings.ReplaceAll(input, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	return strings.Split(normalized, "\n")
}

// isLineSpace matches ECMAScript whitespace characters (excluding line terminators \n)
// for exact parity between Go and JavaScript.
func isLineSpace(r rune) bool {
	switch r {
	case ' ', '\t', '\v', '\f', '\r', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return r >= '\u2000' && r <= '\u200a'
}

func trimLine(line string, mode TrimMode) string {
	switch mode {
	case TrimBoth:
		return strings.TrimFunc(line, isLineSpace)
	case TrimLeading:
		return strings.TrimLeftFunc(line, isLineSpace)
	case TrimTrailing:
		return strings.TrimRightFunc(line, isLineSpace)
	default:
		return line
	}
}

func isBlank(line string) bool {
	return strings.TrimFunc(line, isLineSpace) == ""
}

// foldLower performs simple 1-to-1 Unicode lowercasing so Go and JavaScript
// agree on every code point without context-sensitive sigma divergence.
func foldLower(s string) string {
	return strings.Map(unicode.ToLower, s)
}

func sortLines(lines []string, mode SortMode, ignoreCase bool) []string {
	if mode == SortNone || len(lines) < 2 {
		return lines
	}
	out := slices.Clone(lines)
	if mode == SortReverse {
		slices.Reverse(out)
		return out
	}

	key := func(s string) string {
		if ignoreCase {
			return foldLower(s)
		}
		return s
	}

	slices.SortStableFunc(out, func(a, b string) int {
		var cmp int
		switch mode {
		case SortAsc:
			cmp = strings.Compare(key(a), key(b))
		case SortDesc:
			cmp = strings.Compare(key(b), key(a))
		case SortNaturalAsc:
			cmp = CompareNatural(key(a), key(b))
		case SortNaturalDesc:
			cmp = CompareNatural(key(b), key(a))
		case SortLengthAsc:
			la, lb := utf8.RuneCountInString(a), utf8.RuneCountInString(b)
			if la != lb {
				cmp = la - lb
			} else {
				cmp = strings.Compare(key(a), key(b))
			}
		case SortLengthDesc:
			la, lb := utf8.RuneCountInString(a), utf8.RuneCountInString(b)
			if la != lb {
				cmp = lb - la
			} else {
				cmp = strings.Compare(key(a), key(b))
			}
		}
		return cmp
	})
	return out
}

// CompareNatural compares two strings with ASCII digit runs ordered numerically.
// Leading zeros break ties only after numeric value (fewer leading zeros first),
// and non-digit runs are compared by Unicode code point order.
func CompareNatural(a, b string) int {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		da := isASCIIDigit(a[ia])
		db := isASCIIDigit(b[ib])
		if da && db {
			ja := ia
			for ja < len(a) && isASCIIDigit(a[ja]) {
				ja++
			}
			jb := ib
			for jb < len(b) && isASCIIDigit(b[jb]) {
				jb++
			}
			if cmp := compareDigitRuns(a[ia:ja], b[ib:jb]); cmp != 0 {
				return cmp
			}
			ia, ib = ja, jb
			continue
		}
		ra, sa := utf8.DecodeRuneInString(a[ia:])
		rb, sb := utf8.DecodeRuneInString(b[ib:])
		if ra != rb {
			if ra < rb {
				return -1
			}
			return 1
		}
		ia += sa
		ib += sb
	}
	if ia < len(a) {
		return 1
	}
	if ib < len(b) {
		return -1
	}
	return 0
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func compareDigitRuns(a, b string) int {
	sa := strings.TrimLeft(a, "0")
	sb := strings.TrimLeft(b, "0")
	if len(sa) != len(sb) {
		if len(sa) < len(sb) {
			return -1
		}
		return 1
	}
	if sa != sb {
		if sa < sb {
			return -1
		}
		return 1
	}
	// Numerically equal: shorter raw representation (fewer leading zeros) first.
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return 0
}

func dedupLines(lines []string, mode DedupMode, ignoreCase bool) []string {
	if mode == DedupNone || len(lines) == 0 {
		return lines
	}

	type entry struct {
		first string
		count int
	}

	index := make(map[string]int, len(lines))
	entries := make([]entry, 0, len(lines))
	for _, line := range lines {
		k := line
		if ignoreCase {
			k = foldLower(line)
		}
		if pos, ok := index[k]; ok {
			entries[pos].count++
		} else {
			index[k] = len(entries)
			entries = append(entries, entry{first: line, count: 1})
		}
	}

	switch mode {
	case DedupUniqueFirst:
		out := make([]string, len(entries))
		for i, e := range entries {
			out[i] = e.first
		}
		return out

	case DedupDuplicatesOnly:
		out := make([]string, 0)
		for _, e := range entries {
			if e.count > 1 {
				out = append(out, e.first)
			}
		}
		return out

	case DedupUniqueOnly:
		out := make([]string, 0)
		for _, e := range entries {
			if e.count == 1 {
				out = append(out, e.first)
			}
		}
		return out

	case DedupFrequency:
		slices.SortStableFunc(entries, func(a, b entry) int {
			return b.count - a.count
		})
		maxCount := entries[0].count
		width := len(strconv.Itoa(maxCount))
		out := make([]string, len(entries))
		for i, e := range entries {
			num := strconv.Itoa(e.count)
			pad := strings.Repeat(" ", width-len(num))
			out[i] = pad + num + "  " + e.first
		}
		return out

	default:
		return lines
	}
}

func numberLines(lines []string, mode NumberMode, start int) []string {
	out := make([]string, len(lines))
	maxWidth := 2
	if mode == NumberPadded {
		firstW := len(strconv.Itoa(start))
		lastW := len(strconv.Itoa(start + len(lines) - 1))
		maxWidth = max(maxWidth, max(firstW, lastW))
	}
	for i, line := range lines {
		n := start + i
		s := strconv.Itoa(n)
		switch mode {
		case NumberDot:
			out[i] = s + ". " + line
		case NumberColon:
			out[i] = s + ": " + line
		case NumberTab:
			out[i] = s + "\t" + line
		case NumberPadded:
			if n < 0 {
				digits := s[1:]
				pad := ""
				if len(s) < maxWidth {
					pad = strings.Repeat("0", maxWidth-len(s))
				}
				out[i] = "-" + pad + digits + "  " + line
			} else {
				pad := ""
				if len(s) < maxWidth {
					pad = strings.Repeat("0", maxWidth-len(s))
				}
				out[i] = pad + s + "  " + line
			}
		default:
			out[i] = line
		}
	}
	return out
}
