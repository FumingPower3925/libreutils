package diffcheck

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// lcsLen computes the exact length of the longest common subsequence in O(N*M)
// to verify Myers returns an optimal shortest edit script.
func lcsLen(a, b []string) int {
	n, m := len(a), len(b)
	prev := make([]int, m+1)
	curr := make([]int, m+1)
	for i := range n {
		for j := range m {
			if a[i] == b[j] {
				curr[j+1] = prev[j] + 1
			} else {
				curr[j+1] = max(prev[j+1], curr[j])
			}
		}
		prev, curr = curr, prev
		clear(curr)
	}
	return prev[m]
}

// reconstruct replays a diff's ops and verifies both original and modified line
// sequences match exactly (when exact comparison is used).
func verifyEditScript(t *testing.T, origLines, modLines []string, ops []LineOp) {
	t.Helper()
	var gotOld, gotNew []string
	oldNum, newNum := 0, 0
	for _, op := range ops {
		switch op.Kind {
		case OpEqual:
			oldNum++
			newNum++
			if op.OldLine != oldNum || op.NewLine != newNum {
				t.Fatalf("equal line numbers = (%d, %d), want (%d, %d)", op.OldLine, op.NewLine, oldNum, newNum)
			}
			gotOld = append(gotOld, op.Text)
			gotNew = append(gotNew, op.Text)
		case OpDelete:
			oldNum++
			if op.OldLine != oldNum || op.NewLine != 0 {
				t.Fatalf("delete line numbers = (%d, %d), want (%d, 0)", op.OldLine, op.NewLine, oldNum)
			}
			gotOld = append(gotOld, op.Text)
		case OpInsert:
			newNum++
			if op.OldLine != 0 || op.NewLine != newNum {
				t.Fatalf("insert line numbers = (%d, %d), want (0, %d)", op.OldLine, op.NewLine, newNum)
			}
			gotNew = append(gotNew, op.Text)
		default:
			t.Fatalf("unexpected op kind %q", op.Kind)
		}
	}
	if !slices.Equal(gotOld, origLines) {
		t.Fatalf("reconstructed original = %q, want %q", gotOld, origLines)
	}
	if !slices.Equal(gotNew, modLines) {
		t.Fatalf("reconstructed modified = %q, want %q", gotNew, modLines)
	}
}

func joinSpans(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func TestEdgeCases(t *testing.T) {
	t.Run("both empty", func(t *testing.T) {
		res := Compare("", "", Options{})
		if !res.Stats.Identical || res.Stats.Added != 0 || res.Stats.Removed != 0 || res.Stats.Unchanged != 0 {
			t.Fatalf("stats = %+v", res.Stats)
		}
		if len(res.Ops) != 0 || len(res.Side) != 0 || len(res.Unified) != 0 {
			t.Fatalf("expected empty views, got ops=%d side=%d unified=%d", len(res.Ops), len(res.Side), len(res.Unified))
		}
		if patch := FormatUnifiedPatch("", "", "", "", Options{}); patch != "" {
			t.Fatalf("expected empty patch, got %q", patch)
		}
	})

	t.Run("identical multiline", func(t *testing.T) {
		text := "alpha\nbeta\ngamma\n"
		res := Compare(text, text, Options{})
		if !res.Stats.Identical || res.Stats.Unchanged != 3 || res.Stats.Added != 0 || res.Stats.Removed != 0 {
			t.Fatalf("stats = %+v", res.Stats)
		}
		if patch := FormatUnifiedPatch(text, text, "", "", Options{}); patch != "" {
			t.Fatalf("expected empty patch, got %q", patch)
		}
	})

	t.Run("empty to content", func(t *testing.T) {
		res := Compare("", "line one\nline two\n", Options{})
		if res.Stats.Identical || res.Stats.Added != 2 || res.Stats.Removed != 0 || res.Stats.Unchanged != 0 {
			t.Fatalf("stats = %+v", res.Stats)
		}
		wantPatch := "--- a/original\n+++ b/modified\n@@ -0,0 +1,2 @@\n+line one\n+line two\n"
		if got := FormatUnifiedPatch("", "line one\nline two\n", "", "", Options{}); got != wantPatch {
			t.Fatalf("patch =\n%s\nwant:\n%s", got, wantPatch)
		}
	})

	t.Run("content to empty", func(t *testing.T) {
		res := Compare("only line", "", Options{})
		if res.Stats.Identical || res.Stats.Removed != 1 || res.Stats.Added != 0 {
			t.Fatalf("stats = %+v", res.Stats)
		}
		wantPatch := "--- a/original\n+++ b/modified\n@@ -1 +0,0 @@\n-only line\n"
		if got := FormatUnifiedPatch("only line", "", "", "", Options{}); got != wantPatch {
			t.Fatalf("patch =\n%s\nwant:\n%s", got, wantPatch)
		}
	})

	t.Run("CRLF vs LF normalized", func(t *testing.T) {
		a := "first\r\nsecond\r\nthird\r\n"
		b := "first\nsecond\nthird\n"
		res := Compare(a, b, Options{})
		if !res.Stats.Identical || res.Stats.Unchanged != 3 {
			t.Fatalf("CRLF vs LF should be identical, got %+v", res.Stats)
		}
	})

	t.Run("lone CR normalized", func(t *testing.T) {
		res := Compare("a\rb\rc", "a\nb\nc", Options{})
		if !res.Stats.Identical || res.Stats.Unchanged != 3 {
			t.Fatalf("CR vs LF should be identical, got %+v", res.Stats)
		}
	})

	t.Run("unicode and emoji", func(t *testing.T) {
		a := "Grüße, 世界! 🌍\nline two\n日本語テスト"
		b := "Grüße, 世界! 🌎\nline two\n日本語テスト!"
		res := Compare(a, b, Options{})
		verifyEditScript(t, SplitLines(a), SplitLines(b), res.Ops)
		if res.Stats.Added != 2 || res.Stats.Removed != 2 || res.Stats.Unchanged != 1 {
			t.Fatalf("stats = %+v", res.Stats)
		}
		// Check intra-line spans reconstruct exact UTF-8 lines.
		for _, row := range res.Side {
			if len(row.OldSpans) > 0 && joinSpans(row.OldSpans) != row.OldText {
				t.Errorf("old spans %q != %q", joinSpans(row.OldSpans), row.OldText)
			}
			if len(row.NewSpans) > 0 && joinSpans(row.NewSpans) != row.NewText {
				t.Errorf("new spans %q != %q", joinSpans(row.NewSpans), row.NewText)
			}
		}
	})
}

func TestOptionsWhitespaceAndCase(t *testing.T) {
	a := "  Hello   World\t\nkeep me\nOld   Value"
	b := "hello world\nKEEP ME\nNew Value"

	strict := Compare(a, b, Options{})
	if strict.Stats.Added != 3 || strict.Stats.Removed != 3 {
		t.Fatalf("strict stats = %+v", strict.Stats)
	}

	wsOnly := Compare(a, b, Options{IgnoreWhitespace: true})
	if wsOnly.Stats.Unchanged != 0 {
		t.Fatalf("whitespace-only stats = %+v", wsOnly.Stats)
	}

	caseOnly := Compare(a, b, Options{IgnoreCase: true})
	if caseOnly.Stats.Unchanged != 1 || caseOnly.Stats.Added != 2 || caseOnly.Stats.Removed != 2 {
		t.Fatalf("case-only stats = %+v", caseOnly.Stats)
	}

	both := Compare(a, b, Options{IgnoreWhitespace: true, IgnoreCase: true})
	if both.Stats.Unchanged != 2 || both.Stats.Added != 1 || both.Stats.Removed != 1 {
		t.Fatalf("both options stats = %+v", both.Stats)
	}
}

func TestInlineHighlights(t *testing.T) {
	t.Run("word edit", func(t *testing.T) {
		oldSpans, newSpans := DiffInline("const port = 8080;", "const port = 9090;", Options{})
		if joinSpans(oldSpans) != "const port = 8080;" || joinSpans(newSpans) != "const port = 9090;" {
			t.Fatalf("spans do not reconstruct lines: %+v / %+v", oldSpans, newSpans)
		}
		var oldChanged, newChanged string
		for _, s := range oldSpans {
			if s.Changed {
				oldChanged += s.Text
			}
		}
		for _, s := range newSpans {
			if s.Changed {
				newChanged += s.Text
			}
		}
		if oldChanged != "8080" || newChanged != "9090" {
			t.Fatalf("changed tokens = (%q, %q), want (8080, 9090)", oldChanged, newChanged)
		}
	})

	t.Run("character refinement inside single identifier", func(t *testing.T) {
		oldSpans, newSpans := DiffInline("endpoint: v1_prod_east", "endpoint: v1_prod_west", Options{})
		var oldChanged, newChanged string
		for _, s := range oldSpans {
			if s.Changed {
				oldChanged += s.Text
			}
		}
		for _, s := range newSpans {
			if s.Changed {
				newChanged += s.Text
			}
		}
		if oldChanged != "ea" || newChanged != "we" {
			t.Fatalf("refined changed = (%q, %q), want (ea, we)", oldChanged, newChanged)
		}
	})

	t.Run("unrelated lines suppress noisy marks", func(t *testing.T) {
		oldSpans, newSpans := DiffInline("completely unrelated alpha beta", "zzzzz qqqqq 12345 67890", Options{})
		for _, s := range oldSpans {
			if s.Changed {
				t.Fatalf("expected unmarked span for unrelated old line, got %+v", oldSpans)
			}
		}
		for _, s := range newSpans {
			if s.Changed {
				t.Fatalf("expected unmarked span for unrelated new line, got %+v", newSpans)
			}
		}
	})
}

func TestMultiHunkUnifiedPatch(t *testing.T) {
	var oldLines, newLines []string
	for i := 1; i <= 25; i++ {
		line := fmt.Sprintf("line %02d unchanged content", i)
		oldLines = append(oldLines, line)
		switch i {
		case 2:
			newLines = append(newLines, "line 02 edited content")
		case 18:
			newLines = append(newLines, line)
			newLines = append(newLines, "line 18b newly inserted")
		case 24:
			// deleted
		default:
			newLines = append(newLines, line)
		}
	}

	orig := strings.Join(oldLines, "\n") + "\n"
	mod := strings.Join(newLines, "\n") + "\n"
	patch := FormatUnifiedPatch(orig, mod, "config.old.yml", "config.new.yml", Options{ContextLines: 3})

	if !strings.HasPrefix(patch, "--- a/config.old.yml\n+++ b/config.new.yml\n") {
		t.Fatalf("unexpected header:\n%s", patch)
	}
	if strings.Count(patch, "@@ ") != 2 {
		t.Fatalf("expected 2 hunks, got:\n%s", patch)
	}
	if !strings.Contains(patch, "@@ -1,5 +1,5 @@\n") {
		t.Fatalf("missing first hunk header:\n%s", patch)
	}
	if !strings.Contains(patch, "@@ -16,10 +16,10 @@\n") {
		t.Fatalf("missing second hunk header:\n%s", patch)
	}
}

func TestMyersOptimalAgainstLCSOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	vocab := []string{"a", "b", "c", "d", "e", ""}

	for trial := range 600 {
		n := rng.IntN(22)
		m := rng.IntN(22)
		a := make([]string, n)
		b := make([]string, m)
		for i := range n {
			a[i] = vocab[rng.IntN(len(vocab))]
		}
		for j := range m {
			b[j] = vocab[rng.IntN(len(vocab))]
		}
		orig := strings.Join(a, "\n")
		mod := strings.Join(b, "\n")
		// Avoid empty-string vs single-empty-line ambiguity by testing SplitLines outputs directly.
		res := Compare(orig, mod, Options{})
		origLines := SplitLines(orig)
		modLines := SplitLines(mod)
		verifyEditScript(t, origLines, modLines, res.Ops)

		wantEqual := lcsLen(origLines, modLines)
		if res.Stats.Unchanged != wantEqual {
			t.Fatalf("trial %d: unchanged=%d, LCS=%d (a=%q b=%q)", trial, res.Stats.Unchanged, wantEqual, origLines, modLines)
		}
		wantEdits := len(origLines) + len(modLines) - 2*wantEqual
		if gotEdits := res.Stats.Added + res.Stats.Removed; gotEdits != wantEdits {
			t.Fatalf("trial %d: edits=%d, want optimal %d", trial, gotEdits, wantEdits)
		}
	}
}

func TestLargeMultiHunkFile(t *testing.T) {
	const total = 1200
	a := make([]string, total)
	b := make([]string, 0, total+20)
	for i := range total {
		line := fmt.Sprintf("record_%04d = value_%d", i, i*7)
		a[i] = line
		switch i % 200 {
		case 50:
			b = append(b, fmt.Sprintf("record_%04d = updated_%d", i, i*7))
		case 120:
			// deleted
		case 180:
			b = append(b, line, fmt.Sprintf("extra_after_%04d = true", i))
		default:
			b = append(b, line)
		}
	}
	orig := strings.Join(a, "\n")
	mod := strings.Join(b, "\n")
	res := Compare(orig, mod, Options{})
	verifyEditScript(t, a, b, res.Ops)
	if res.Stats.Added != 12 || res.Stats.Removed != 12 {
		t.Fatalf("unexpected large-file stats: %+v", res.Stats)
	}
	hunks := Hunks(res.Ops, 3)
	if len(hunks) != 18 {
		t.Fatalf("expected 18 hunks, got %d", len(hunks))
	}
}

func FuzzCompare(f *testing.F) {
	f.Add("", "")
	f.Add("hello\nworld", "hello\nworld!")
	f.Add("a\r\nb\r\nc", "a\nc\nd")
	f.Add("foo_bar_baz\n123", "foo_qux_baz\n124\nextra")

	f.Fuzz(func(t *testing.T, a, b string) {
		// Bound fuzz input size so individual cases stay fast.
		if len(a) > 8192 || len(b) > 8192 {
			return
		}
		res := Compare(a, b, Options{})
		origLines := SplitLines(a)
		modLines := SplitLines(b)
		verifyEditScript(t, origLines, modLines, res.Ops)
		if res.Stats.Added+res.Stats.Unchanged != len(modLines) {
			t.Fatalf("stats mismatch on modified: %+v vs %d", res.Stats, len(modLines))
		}
		if res.Stats.Removed+res.Stats.Unchanged != len(origLines) {
			t.Fatalf("stats mismatch on original: %+v vs %d", res.Stats, len(origLines))
		}
		for _, row := range res.Side {
			if len(row.OldSpans) > 0 && joinSpans(row.OldSpans) != row.OldText {
				t.Fatalf("old inline span corruption")
			}
			if len(row.NewSpans) > 0 && joinSpans(row.NewSpans) != row.NewText {
				t.Fatalf("new inline span corruption")
			}
		}
		patch := FormatUnifiedPatch(a, b, "a.txt", "b.txt", Options{})
		if res.Stats.Identical && patch != "" {
			t.Fatalf("identical inputs yielded non-empty patch")
		}
		if !res.Stats.Identical && !strings.Contains(patch, "@@ ") {
			t.Fatalf("non-identical inputs yielded patch without hunk header")
		}
	})
}
