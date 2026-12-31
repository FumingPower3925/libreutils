// Package diffcheck implements a pure-Go line diff, intra-line word and
// character diff, and unified patch generator using only the standard library.
//
// The browser script in internal/tools/diff-checker/tool.js mirrors this
// package so both produce identical edits, inline spans and unified patches.
package diffcheck

import (
	"strconv"
	"strings"
	"unicode"
)

// DefaultContextLines is the standard number of unchanged context lines kept
// around each change in unified diffs and collapsed views.
const DefaultContextLines = 3

// maxInlineTokens bounds intra-line diffing so pathological minified lines
// remain responsive without freezing the caller.
const maxInlineTokens = 2048

// OpKind identifies what happened to a line between Original and Modified.
type OpKind string

const (
	OpEqual  OpKind = "equal"
	OpDelete OpKind = "delete"
	OpInsert OpKind = "insert"
)

// Options controls how lines are compared and formatted.
type Options struct {
	IgnoreWhitespace bool
	IgnoreCase       bool
	// ContextLines is the number of unchanged lines kept around each change in
	// unified patches. A negative value uses DefaultContextLines.
	ContextLines int
}

// LineOp is one line of the edit script.
type LineOp struct {
	Kind    OpKind `json:"kind"`
	OldLine int    `json:"oldLine"` // 1-based line number in original, or 0 for inserts
	NewLine int    `json:"newLine"` // 1-based line number in modified, or 0 for deletes
	Text    string `json:"text"`
}

// Span is a contiguous slice of text within a modified line, marked as either
// unchanged or changed.
type Span struct {
	Text    string `json:"text"`
	Changed bool   `json:"changed"`
}

// SideRow is one aligned row in a side-by-side diff view.
type SideRow struct {
	OldLine  int    `json:"oldLine"`            // 0 when right-only insertion
	NewLine  int    `json:"newLine"`            // 0 when left-only deletion
	OldKind  OpKind `json:"oldKind"`            // OpEqual, OpDelete, or "" when filler
	NewKind  OpKind `json:"newKind"`            // OpEqual, OpInsert, or "" when filler
	OldText  string `json:"oldText"`            // empty when filler
	NewText  string `json:"newText"`            // empty when filler
	OldSpans []Span `json:"oldSpans,omitempty"` // intra-line spans when paired
	NewSpans []Span `json:"newSpans,omitempty"` // intra-line spans when paired
}

// UnifiedRow is one row in a unified diff view, carrying optional intra-line
// spans when paired with a counterpart line in the same change block.
type UnifiedRow struct {
	Kind    OpKind `json:"kind"`
	OldLine int    `json:"oldLine"`
	NewLine int    `json:"newLine"`
	Text    string `json:"text"`
	Spans   []Span `json:"spans,omitempty"`
}

// Stats summarizes the line counts of a diff.
type Stats struct {
	Added     int  `json:"added"`
	Removed   int  `json:"removed"`
	Unchanged int  `json:"unchanged"`
	Identical bool `json:"identical"`
}

// Result holds the complete diff between Original and Modified.
type Result struct {
	Ops     []LineOp     `json:"ops"`
	Side    []SideRow    `json:"side"`
	Unified []UnifiedRow `json:"unified"`
	Stats   Stats        `json:"stats"`
}

// SplitLines normalizes CRLF and lone CR line endings to LF and splits text
// into lines, stripping a single trailing newline so POSIX text files do not
// produce a phantom empty line at the end. An empty string yields no lines.
func SplitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	return strings.Split(normalized, "\n")
}

// normalizeLine produces the comparison key for a single line under opts.
func normalizeLine(line string, opts Options) string {
	s := line
	if opts.IgnoreWhitespace {
		s = collapseSpaces(s)
	}
	if opts.IgnoreCase {
		s = strings.ToLower(s)
	}
	return s
}

func isLineSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\f' || b == '\v' || b == '\r'
}

// collapseSpaces trims leading/trailing horizontal whitespace and collapses
// internal runs to a single ASCII space.
func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	started := false
	for i := range len(s) {
		c := s[i]
		if isLineSpace(c) {
			if started {
				inSpace = true
			}
			continue
		}
		if inSpace {
			b.WriteByte(' ')
			inSpace = false
		}
		b.WriteByte(c)
		started = true
	}
	return b.String()
}

// Compare computes the shortest edit script, aligned side-by-side rows,
// unified rows with intra-line highlights, and summary statistics between
// original and modified.
func Compare(original, modified string, opts Options) Result {
	oldLines := SplitLines(original)
	newLines := SplitLines(modified)

	oldKeys := make([]string, len(oldLines))
	for i, line := range oldLines {
		oldKeys[i] = normalizeLine(line, opts)
	}
	newKeys := make([]string, len(newLines))
	for i, line := range newLines {
		newKeys[i] = normalizeLine(line, opts)
	}

	rawOps := myersDiff(oldKeys, newKeys)
	ops := make([]LineOp, 0, len(rawOps))
	var stats Stats
	for _, op := range rawOps {
		switch op.kind {
		case OpEqual:
			stats.Unchanged++
			ops = append(ops, LineOp{
				Kind:    OpEqual,
				OldLine: op.oldIdx + 1,
				NewLine: op.newIdx + 1,
				Text:    newLines[op.newIdx],
			})
		case OpDelete:
			stats.Removed++
			ops = append(ops, LineOp{
				Kind:    OpDelete,
				OldLine: op.oldIdx + 1,
				Text:    oldLines[op.oldIdx],
			})
		case OpInsert:
			stats.Added++
			ops = append(ops, LineOp{
				Kind:    OpInsert,
				NewLine: op.newIdx + 1,
				Text:    newLines[op.newIdx],
			})
		}
	}
	stats.Identical = stats.Added == 0 && stats.Removed == 0

	side, unified := buildViews(ops, oldLines, newLines, opts)
	return Result{
		Ops:     ops,
		Side:    side,
		Unified: unified,
		Stats:   stats,
	}
}

// buildViews constructs aligned side-by-side and unified rows, pairing
// corresponding deletes and inserts within each changed block for intra-line
// highlights.
func buildViews(ops []LineOp, oldLines, newLines []string, opts Options) ([]SideRow, []UnifiedRow) {
	side := make([]SideRow, 0, len(ops))
	unified := make([]UnifiedRow, 0, len(ops))

	i := 0
	for i < len(ops) {
		if ops[i].Kind == OpEqual {
			op := ops[i]
			oldText := oldLines[op.OldLine-1]
			newText := newLines[op.NewLine-1]
			side = append(side, SideRow{
				OldLine: op.OldLine,
				NewLine: op.NewLine,
				OldKind: OpEqual,
				NewKind: OpEqual,
				OldText: oldText,
				NewText: newText,
			})
			unified = append(unified, UnifiedRow{
				Kind:    OpEqual,
				OldLine: op.OldLine,
				NewLine: op.NewLine,
				Text:    newText,
			})
			i++
			continue
		}

		// Collect contiguous change block (already normalized: deletes then inserts).
		var dels, ins []LineOp
		for i < len(ops) && ops[i].Kind != OpEqual {
			if ops[i].Kind == OpDelete {
				dels = append(dels, ops[i])
			} else {
				ins = append(ins, ops[i])
			}
			i++
		}

		paired := min(len(dels), len(ins))
		delSpans := make([][]Span, len(dels))
		insSpans := make([][]Span, len(ins))
		for k := range paired {
			delSpans[k], insSpans[k] = DiffInline(dels[k].Text, ins[k].Text, opts)
		}

		rows := max(len(dels), len(ins))
		for k := range rows {
			var row SideRow
			if k < len(dels) {
				row.OldLine = dels[k].OldLine
				row.OldKind = OpDelete
				row.OldText = dels[k].Text
				row.OldSpans = delSpans[k]
			}
			if k < len(ins) {
				row.NewLine = ins[k].NewLine
				row.NewKind = OpInsert
				row.NewText = ins[k].Text
				row.NewSpans = insSpans[k]
			}
			side = append(side, row)
		}

		for k, d := range dels {
			unified = append(unified, UnifiedRow{
				Kind:    OpDelete,
				OldLine: d.OldLine,
				Text:    d.Text,
				Spans:   delSpans[k],
			})
		}
		for k, in := range ins {
			unified = append(unified, UnifiedRow{
				Kind:    OpInsert,
				NewLine: in.NewLine,
				Text:    in.Text,
				Spans:   insSpans[k],
			})
		}
	}

	return side, unified
}

// --- Myers O(ND) linear-space shortest edit script ---------------------------

type rawOp struct {
	kind   OpKind
	oldIdx int
	newIdx int
}

// myersDiff computes a shortest edit script between a and b using Myers'
// linear-space divide-and-conquer algorithm, then canonicalizes contiguous
// change runs so deletes precede inserts.
func myersDiff(a, b []string) []rawOp {
	var ops []rawOp
	diffRange(a, 0, len(a), b, 0, len(b), &ops)
	normalizeChangeBlocks(ops)
	return ops
}

func diffRange(a []string, aOff, n int, b []string, bOff, m int, out *[]rawOp) {
	// Trim common prefix.
	prefix := 0
	for prefix < n && prefix < m && a[aOff+prefix] == b[bOff+prefix] {
		*out = append(*out, rawOp{kind: OpEqual, oldIdx: aOff + prefix, newIdx: bOff + prefix})
		prefix++
	}
	aOff += prefix
	bOff += prefix
	n -= prefix
	m -= prefix

	// Trim common suffix.
	suffix := 0
	for suffix < n && suffix < m && a[aOff+n-1-suffix] == b[bOff+m-1-suffix] {
		suffix++
	}
	n -= suffix
	m -= suffix

	switch {
	case n == 0:
		for j := range m {
			*out = append(*out, rawOp{kind: OpInsert, newIdx: bOff + j})
		}
	case m == 0:
		for i := range n {
			*out = append(*out, rawOp{kind: OpDelete, oldIdx: aOff + i})
		}
	default:
		sx, sy, ex, ey := findMiddleSnake(a, aOff, n, b, bOff, m)
		diffRange(a, aOff, sx, b, bOff, sy, out)
		for k := range ex - sx {
			*out = append(*out, rawOp{kind: OpEqual, oldIdx: aOff + sx + k, newIdx: bOff + sy + k})
		}
		diffRange(a, aOff+ex, n-ex, b, bOff+ey, m-ey, out)
	}

	// Emit trimmed common suffix.
	for k := range suffix {
		*out = append(*out, rawOp{kind: OpEqual, oldIdx: aOff + n + k, newIdx: bOff + m + k})
	}
}

// findMiddleSnake locates the middle snake (sx, sy) -> (ex, ey) in [0..n] x [0..m]
// using Myers' bidirectional O(ND) search in O(N+M) space.
func findMiddleSnake(a []string, aOff, n int, b []string, bOff, m int) (sx, sy, ex, ey int) {
	delta := n - m
	odd := (delta & 1) != 0
	maxD := (n + m + 1) / 2
	offset := maxD
	size := 2*maxD + 1

	vf := make([]int, size)
	vb := make([]int, size)
	for i := range size {
		vf[i] = -1
		vb[i] = -1
	}

	for d := 0; d <= maxD; d++ {
		// Forward pass.
		for k := -d; k <= d; k += 2 {
			var x int
			if d == 0 {
				x = 0
			} else {
				xDown := -1
				if k < d && vf[offset+k+1] >= 0 {
					cand := vf[offset+k+1]
					if cand-k <= m {
						xDown = cand
					}
				}
				xRight := -1
				if k > -d && vf[offset+k-1] >= 0 {
					cand := vf[offset+k-1] + 1
					if cand <= n {
						xRight = cand
					}
				}
				if xDown < 0 && xRight < 0 {
					vf[offset+k] = -1
					continue
				}
				if xRight >= 0 && (xDown < 0 || xRight > xDown) {
					x = xRight
				} else {
					x = xDown
				}
			}
			y := x - k
			startX, startY := x, y
			for x < n && y < m && a[aOff+x] == b[bOff+y] {
				x++
				y++
			}
			vf[offset+k] = x
			if odd {
				c := delta - k
				if c >= -(d-1) && c <= d-1 {
					bx := vb[offset+c]
					if bx >= 0 && x+bx >= n {
						return startX, startY, x, y
					}
				}
			}
		}

		// Backward pass (symmetric coordinates from (n, m) towards (0, 0)).
		for c := -d; c <= d; c += 2 {
			var bx int
			if d == 0 {
				bx = 0
			} else {
				bxDown := -1
				if c < d && vb[offset+c+1] >= 0 {
					cand := vb[offset+c+1]
					if cand-c <= m {
						bxDown = cand
					}
				}
				bxRight := -1
				if c > -d && vb[offset+c-1] >= 0 {
					cand := vb[offset+c-1] + 1
					if cand <= n {
						bxRight = cand
					}
				}
				if bxDown < 0 && bxRight < 0 {
					vb[offset+c] = -1
					continue
				}
				if bxRight >= 0 && (bxDown < 0 || bxRight > bxDown) {
					bx = bxRight
				} else {
					bx = bxDown
				}
			}
			by := bx - c
			startBX, startBY := bx, by
			for bx < n && by < m && a[aOff+n-1-bx] == b[bOff+m-1-by] {
				bx++
				by++
			}
			vb[offset+c] = bx
			if !odd {
				k := delta - c
				if k >= -d && k <= d {
					fx := vf[offset+k]
					if fx >= 0 && fx+bx >= n {
						return n - bx, m - by, n - startBX, m - startBY
					}
				}
			}
		}
	}

	// Unreachable for valid inputs, but guarantees progress defensively.
	return 0, 0, 0, 0
}

// normalizeChangeBlocks reorders each contiguous run of deletes and inserts so
// deletes always appear before inserts, preserving exact order within each.
func normalizeChangeBlocks(ops []rawOp) {
	i := 0
	for i < len(ops) {
		if ops[i].kind == OpEqual {
			i++
			continue
		}
		start := i
		for i < len(ops) && ops[i].kind != OpEqual {
			i++
		}
		block := ops[start:i]
		var dels, ins []rawOp
		for _, op := range block {
			if op.kind == OpDelete {
				dels = append(dels, op)
			} else {
				ins = append(ins, op)
			}
		}
		copy(block, dels)
		copy(block[len(dels):], ins)
	}
}

// --- Intra-line word & character diff ----------------------------------------

type tokenClass uint8

const (
	tokenSingle tokenClass = iota
	tokenWord
	tokenSpace
)

func classifyRune(r rune) tokenClass {
	if r == ' ' || r == '\t' {
		return tokenSpace
	}
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
		return tokenWord
	}
	if r >= 0xC0 && r <= 0x024F && r != 0xD7 && r != 0xF7 {
		return tokenWord
	}
	return tokenSingle
}

// tokenizeLine splits a line into words, whitespace runs, and individual
// punctuation/symbol/CJK runes so edits align on natural boundaries.
func tokenizeLine(line string) []string {
	if line == "" {
		return nil
	}
	var tokens []string
	start := 0
	var prevClass tokenClass
	first := true
	for i, r := range line {
		cls := classifyRune(r)
		if first {
			prevClass = cls
			first = false
			continue
		}
		if cls == tokenSingle || prevClass == tokenSingle || cls != prevClass {
			tokens = append(tokens, line[start:i])
			start = i
			prevClass = cls
		}
	}
	tokens = append(tokens, line[start:])
	return tokens
}

// DiffInline computes intra-line highlight spans for a pair of modified lines.
// It performs a word-level Myers diff with character-level prefix/suffix
// refinement on single modified word pairs. If the lines share too little in
// common, it returns plain unmarked spans so the diff stays uncluttered.
func DiffInline(oldLine, newLine string, opts Options) ([]Span, []Span) {
	if oldLine == "" && newLine == "" {
		return nil, nil
	}
	if oldLine == "" {
		return nil, []Span{{Text: newLine, Changed: true}}
	}
	if newLine == "" {
		return []Span{{Text: oldLine, Changed: true}}, nil
	}

	oldToks := tokenizeLine(oldLine)
	newToks := tokenizeLine(newLine)
	if len(oldToks) > maxInlineTokens || len(newToks) > maxInlineTokens {
		return []Span{{Text: oldLine, Changed: false}}, []Span{{Text: newLine, Changed: false}}
	}

	oldKeys := make([]string, len(oldToks))
	for i, tok := range oldToks {
		oldKeys[i] = normalizeToken(tok, opts)
	}
	newKeys := make([]string, len(newToks))
	for i, tok := range newToks {
		newKeys[i] = normalizeToken(tok, opts)
	}

	ops := myersDiff(oldKeys, newKeys)
	var oldSpans, newSpans []Span

	i := 0
	for i < len(ops) {
		if ops[i].kind == OpEqual {
			oldSpans = appendSpan(oldSpans, oldToks[ops[i].oldIdx], false)
			newSpans = appendSpan(newSpans, newToks[ops[i].newIdx], false)
			i++
			continue
		}
		var dels, ins []rawOp
		for i < len(ops) && ops[i].kind != OpEqual {
			if ops[i].kind == OpDelete {
				dels = append(dels, ops[i])
			} else {
				ins = append(ins, ops[i])
			}
			i++
		}

		// Refine a 1-to-1 changed token pair at character level when both
		// tokens share a substantial common prefix or suffix.
		if len(dels) == 1 && len(ins) == 1 {
			os, ns, refined := refineTokenPair(oldToks[dels[0].oldIdx], newToks[ins[0].newIdx], opts)
			if refined {
				for _, s := range os {
					oldSpans = appendSpan(oldSpans, s.Text, s.Changed)
				}
				for _, s := range ns {
					newSpans = appendSpan(newSpans, s.Text, s.Changed)
				}
				continue
			}
		}

		for _, d := range dels {
			oldSpans = appendSpan(oldSpans, oldToks[d.oldIdx], true)
		}
		for _, in := range ins {
			newSpans = appendSpan(newSpans, newToks[in.newIdx], true)
		}
	}

	// Suppress noisy intra-line marks if almost the entire line changed.
	if !hasUsefulSimilarity(oldSpans, newSpans) {
		return []Span{{Text: oldLine, Changed: false}}, []Span{{Text: newLine, Changed: false}}
	}
	return oldSpans, newSpans
}

func normalizeToken(tok string, opts Options) string {
	s := tok
	if opts.IgnoreWhitespace && isAllSpaces(s) {
		s = " "
	}
	if opts.IgnoreCase {
		s = strings.ToLower(s)
	}
	return s
}

func isAllSpaces(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] != ' ' && s[i] != '\t' {
			return false
		}
	}
	return true
}

func refineTokenPair(oldTok, newTok string, opts Options) ([]Span, []Span, bool) {
	oldRunes := []rune(oldTok)
	newRunes := []rune(newTok)
	minLen := min(len(oldRunes), len(newRunes))
	if minLen < 4 {
		return nil, nil, false
	}

	eqRune := func(a, b rune) bool {
		if a == b {
			return true
		}
		if opts.IgnoreCase {
			return unicode.ToLower(a) == unicode.ToLower(b)
		}
		return false
	}

	prefix := 0
	for prefix < minLen && eqRune(oldRunes[prefix], newRunes[prefix]) {
		prefix++
	}
	suffix := 0
	for suffix < minLen-prefix && eqRune(oldRunes[len(oldRunes)-1-suffix], newRunes[len(newRunes)-1-suffix]) {
		suffix++
	}

	common := prefix + suffix
	if common < 2 || common*2 < minLen {
		return nil, nil, false
	}

	var os, ns []Span
	if prefix > 0 {
		os = append(os, Span{Text: string(oldRunes[:prefix]), Changed: false})
		ns = append(ns, Span{Text: string(newRunes[:prefix]), Changed: false})
	}
	if mid := oldRunes[prefix : len(oldRunes)-suffix]; len(mid) > 0 {
		os = append(os, Span{Text: string(mid), Changed: true})
	}
	if mid := newRunes[prefix : len(newRunes)-suffix]; len(mid) > 0 {
		ns = append(ns, Span{Text: string(mid), Changed: true})
	}
	if suffix > 0 {
		os = append(os, Span{Text: string(oldRunes[len(oldRunes)-suffix:]), Changed: false})
		ns = append(ns, Span{Text: string(newRunes[len(newRunes)-suffix:]), Changed: false})
	}
	return os, ns, true
}

func appendSpan(spans []Span, text string, changed bool) []Span {
	if text == "" {
		return spans
	}
	if n := len(spans); n > 0 && spans[n-1].Changed == changed {
		spans[n-1].Text += text
		return spans
	}
	return append(spans, Span{Text: text, Changed: changed})
}

func hasUsefulSimilarity(oldSpans, newSpans []Span) bool {
	countNonSpace := func(spans []Span) (same, total int) {
		for _, s := range spans {
			for _, r := range s.Text {
				if r == ' ' || r == '\t' {
					continue
				}
				total++
				if !s.Changed {
					same++
				}
			}
		}
		return same, total
	}
	oldSame, oldTotal := countNonSpace(oldSpans)
	newSame, newTotal := countNonSpace(newSpans)
	maxTotal := max(oldTotal, newTotal)
	if maxTotal <= 4 {
		return true
	}
	same := min(oldSame, newSame)
	return same*4 >= maxTotal
}

// --- Unified .patch generator ------------------------------------------------

// Hunk is one contiguous group of changes with surrounding unchanged context.
type Hunk struct {
	OldStart int      `json:"oldStart"`
	OldCount int      `json:"oldCount"`
	NewStart int      `json:"newStart"`
	NewCount int      `json:"newCount"`
	Lines    []LineOp `json:"lines"`
}

// Hunks groups a diff's line operations into standard unified diff hunks with
// contextLines unchanged lines around each change. Returns nil when identical.
func Hunks(ops []LineOp, contextLines int) []Hunk {
	if contextLines < 0 {
		contextLines = DefaultContextLines
	}

	// Locate indices of all changed operations.
	var changed []int
	for i, op := range ops {
		if op.Kind != OpEqual {
			changed = append(changed, i)
		}
	}
	if len(changed) == 0 {
		return nil
	}

	// Merge overlapping or adjacent context windows into hunk ranges [lo, hi].
	type span struct{ lo, hi int }
	var ranges []span
	for _, idx := range changed {
		lo := max(0, idx-contextLines)
		hi := min(len(ops)-1, idx+contextLines)
		if len(ranges) > 0 && lo <= ranges[len(ranges)-1].hi+1 {
			ranges[len(ranges)-1].hi = hi
		} else {
			ranges = append(ranges, span{lo: lo, hi: hi})
		}
	}

	hunks := make([]Hunk, 0, len(ranges))
	for _, r := range ranges {
		lines := ops[r.lo : r.hi+1]
		var oldCount, newCount int
		oldStart, newStart := 0, 0
		for _, op := range lines {
			if op.Kind != OpInsert {
				if oldStart == 0 {
					oldStart = op.OldLine
				}
				oldCount++
			}
			if op.Kind != OpDelete {
				if newStart == 0 {
					newStart = op.NewLine
				}
				newCount++
			}
		}
		// Standard POSIX rule for zero-length sides (pure insert / pure delete):
		// start line is the preceding line number (or 0 at start of file).
		if oldCount == 0 {
			oldStart = precedingOldLine(ops, r.lo)
		}
		if newCount == 0 {
			newStart = precedingNewLine(ops, r.lo)
		}
		hunks = append(hunks, Hunk{
			OldStart: oldStart,
			OldCount: oldCount,
			NewStart: newStart,
			NewCount: newCount,
			Lines:    lines,
		})
	}
	return hunks
}

func precedingOldLine(ops []LineOp, before int) int {
	for i := before - 1; i >= 0; i-- {
		if ops[i].OldLine > 0 {
			return ops[i].OldLine
		}
	}
	return 0
}

func precedingNewLine(ops []LineOp, before int) int {
	for i := before - 1; i >= 0; i-- {
		if ops[i].NewLine > 0 {
			return ops[i].NewLine
		}
	}
	return 0
}

// HunkHeader formats a hunk header such as "@@ -1,5 +1,6 @@".
func HunkHeader(h Hunk) string {
	return "@@ -" + formatRange(h.OldStart, h.OldCount) + " +" + formatRange(h.NewStart, h.NewCount) + " @@"
}

func formatRange(start, count int) string {
	if count == 1 {
		return strconv.Itoa(start)
	}
	return strconv.Itoa(start) + "," + strconv.Itoa(count)
}

func sanitizeHeaderName(name, fallback string) string {
	cleaned := strings.NewReplacer("\r", "", "\n", "", "\t", " ").Replace(strings.TrimSpace(name))
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

// FormatUnifiedPatch produces a standard unified diff suitable for `patch` or
// `git apply`. When opts.ContextLines is <= 0, DefaultContextLines (3) is used.
// Returns "" when there are no differences.
func FormatUnifiedPatch(original, modified, oldName, newName string, opts Options) string {
	res := Compare(original, modified, opts)
	ctx := opts.ContextLines
	if ctx <= 0 {
		ctx = DefaultContextLines
	}
	hunks := Hunks(res.Ops, ctx)
	if len(hunks) == 0 {
		return ""
	}
	from := sanitizeHeaderName(oldName, "original")
	to := sanitizeHeaderName(newName, "modified")

	var b strings.Builder
	b.WriteString("--- a/")
	b.WriteString(from)
	b.WriteString("\n+++ b/")
	b.WriteString(to)
	b.WriteByte('\n')

	for _, h := range hunks {
		b.WriteString(HunkHeader(h))
		b.WriteByte('\n')
		for _, op := range h.Lines {
			switch op.Kind {
			case OpEqual:
				b.WriteByte(' ')
			case OpDelete:
				b.WriteByte('-')
			case OpInsert:
				b.WriteByte('+')
			}
			b.WriteString(op.Text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}
