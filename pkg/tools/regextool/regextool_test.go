package regextool

import (
	"errors"
	"strings"
	"testing"
)

func TestParseFlags(t *testing.T) {
	got, err := ParseFlags("umig")
	if err != nil {
		t.Fatal(err)
	}
	if got != "gimu" {
		t.Fatalf("ParseFlags(umig) = %q, want gimu", got)
	}
	for _, bad := range []string{"gg", "x", "giy", "d"} {
		if _, err := ParseFlags(bad); err == nil {
			t.Errorf("ParseFlags(%q) succeeded, want error", bad)
		}
	}
}

func TestExplainConstructs(t *testing.T) {
	cases := []struct {
		name         string
		pattern      string
		flags        string
		wantGroups   int
		wantFirstKnd string
		wantSubstr   string
	}{
		{
			name:         "anchors multiline off",
			pattern:      `^hello$`,
			flags:        "",
			wantGroups:   0,
			wantFirstKnd: "anchor",
			wantSubstr:   "Start of string",
		},
		{
			name:         "anchors multiline on",
			pattern:      `^hello$`,
			flags:        "m",
			wantGroups:   0,
			wantFirstKnd: "anchor",
			wantSubstr:   "Start of line",
		},
		{
			name:         "dot without dotAll",
			pattern:      `.+`,
			flags:        "",
			wantGroups:   0,
			wantFirstKnd: "wildcard",
			wantSubstr:   "except line breaks, 1 or more times",
		},
		{
			name:         "dot with dotAll and lazy",
			pattern:      `.*?`,
			flags:        "s",
			wantGroups:   0,
			wantFirstKnd: "wildcard",
			wantSubstr:   "including newlines, 0 or more times (lazy, as few as possible)",
		},
		{
			name:         "named group and alternation",
			pattern:      `(?<scheme>https?)://(www\.)?example\.(?:org|com)`,
			flags:        "gi",
			wantGroups:   2,
			wantFirstKnd: "group",
			wantSubstr:   `Named capturing group #1 "scheme"`,
		},
		{
			name:         "lookarounds and backreferences",
			pattern:      `(?<=\b)(?<word>\w+)(?=\s+\k<word>|\s+\1)`,
			flags:        "g",
			wantGroups:   1,
			wantFirstKnd: "group",
			wantSubstr:   "Positive lookbehind",
		},
		{
			name:         "character class ranges and negation",
			pattern:      `[^a-z0-9_\s-]`,
			flags:        "",
			wantGroups:   0,
			wantFirstKnd: "charclass",
			wantSubstr:   "Any character except: 'a' to 'z', '0' to '9', '_', whitespace, '-'",
		},
		{
			name:         "unicode and hex escapes",
			pattern:      `\x41\u00e9\u{1F30D}\p{Letter}\cA`,
			flags:        "u",
			wantGroups:   0,
			wantFirstKnd: "escape",
			wantSubstr:   `Hex character U+0041 ("A")`,
		},
		{
			name:         "quantifier bounds",
			pattern:      `\d{2,4}`,
			flags:        "",
			wantGroups:   0,
			wantFirstKnd: "shorthand",
			wantSubstr:   "between 2 and 4 times",
		},
		{
			name:         "top level alternation",
			pattern:      `cat|dog|`,
			flags:        "",
			wantGroups:   0,
			wantFirstKnd: "alternation",
			wantSubstr:   "Match any one of 3 alternatives",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exp, err := Explain(tc.pattern, tc.flags)
			if err != nil {
				t.Fatalf("Explain(%q, %q): %v", tc.pattern, tc.flags, err)
			}
			if exp.GroupCount != tc.wantGroups {
				t.Errorf("GroupCount = %d, want %d", exp.GroupCount, tc.wantGroups)
			}
			if len(exp.Tokens) == 0 {
				t.Fatalf("expected non-empty tokens")
			}
			if exp.Tokens[0].Kind != tc.wantFirstKnd {
				t.Errorf("Tokens[0].Kind = %q, want %q", exp.Tokens[0].Kind, tc.wantFirstKnd)
			}
			if !strings.Contains(exp.Tokens[0].Summary, tc.wantSubstr) {
				t.Errorf("Tokens[0].Summary = %q, want substring %q", exp.Tokens[0].Summary, tc.wantSubstr)
			}
		})
	}
}

func TestExplainLiteralCoalescing(t *testing.T) {
	exp, err := Explain(`https?`, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(exp.Tokens) != 2 {
		t.Fatalf("got %d tokens, want 2: %+v", len(exp.Tokens), exp.Tokens)
	}
	if exp.Tokens[0].Kind != "literal" || exp.Tokens[0].Token != "http" {
		t.Errorf("token[0] = %+v, want literal http", exp.Tokens[0])
	}
	if exp.Tokens[1].Kind != "literal" || exp.Tokens[1].Token != "s?" || exp.Tokens[1].Quantifier != "?" {
		t.Errorf("token[1] = %+v, want literal s?", exp.Tokens[1])
	}
}

func TestExplainSyntaxErrors(t *testing.T) {
	bad := []struct {
		pattern string
		flags   string
		substr  string
	}{
		{"(abc", "", "Unclosed group"},
		{"abc)", "", "Unmatched closing parenthesis"},
		{"[abc", "", "Unclosed character class"},
		{"[z-a]", "", "range out of order"},
		{"*abc", "", "Nothing to repeat"},
		{"a++", "", "Nothing to repeat"},
		{"^*", "", "Nothing to repeat"},
		{"a{5,2}", "", "Quantifier range out of order"},
		{`abc\`, "", "Trailing backslash"},
		{"(?x)abc", "", "Invalid group specifier"},
		{"(?<>a)", "", "Invalid capture group name"},
		{"(?<a>x)(?<a>y)", "", "Duplicate capture group name"},
		{`\x4`, "", "Incomplete hex escape"},
		{`\u{110000}`, "u", "out of range"},
		{`\k<1bad>`, "", "Invalid backreference name"},
		{`{foo}`, "u", "Lone quantifier bracket"},
		{strings.Repeat("(", MaxDepth+1) + strings.Repeat(")", MaxDepth+1), "", "maximum depth"},
		{strings.Repeat("a", MaxPatternLength+1), "", "maximum length"},
	}
	for _, tc := range bad {
		_, err := Explain(tc.pattern, tc.flags)
		if err == nil {
			t.Errorf("Explain(%q, %q) succeeded, want error containing %q", tc.pattern, tc.flags, tc.substr)
			continue
		}
		syn, ok := errors.AsType[*SyntaxError](err)
		if !ok {
			t.Errorf("Explain(%q): error %T is not *SyntaxError", tc.pattern, err)
			continue
		}
		if !strings.Contains(syn.Message, tc.substr) {
			t.Errorf("Explain(%q): message %q does not contain %q", tc.pattern, syn.Message, tc.substr)
		}
	}
}

func TestMatchAndReplace(t *testing.T) {
	res, err := Test(`(?<year>\d{4})-(?<month>\d{2})-(?<day>\d{2})`, "g", "Dates: 2025-11-04 and 2026-12-31.")
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalCount != 2 || res.Truncated || res.GroupCount != 3 {
		t.Fatalf("unexpected match result: %+v", res)
	}
	if res.Matches[0].Value != "2025-11-04" || res.Matches[0].Start != 7 || res.Matches[0].End != 17 {
		t.Errorf("match[0] = %+v", res.Matches[0])
	}
	if res.Matches[0].Groups[0].Name != "year" || res.Matches[0].Groups[0].Value != "2025" {
		t.Errorf("group[0] = %+v", res.Matches[0].Groups[0])
	}

	rep, err := Replace(`(?<year>\d{4})-(?<month>\d{2})-(?<day>\d{2})`, "g", "Dates: 2025-11-04 and 2026-12-31.", "$<day>/$<month>/$<year> ($& $$)")
	if err != nil {
		t.Fatal(err)
	}
	want := "Dates: 04/11/2025 (2025-11-04 $) and 31/12/2026 (2026-12-31 $)."
	if rep.Output != want || rep.Replacements != 2 {
		t.Errorf("Replace = %q (%d), want %q (2)", rep.Output, rep.Replacements, want)
	}
}

func TestZeroLengthAndCapSafety(t *testing.T) {
	// Zero-width match should never infinite-loop.
	res, err := Test(`a*`, "g", "bb")
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalCount != 3 {
		t.Errorf("a* on bb: got %d matches, want 3", res.TotalCount)
	}

	// Cap at MaxMatches.
	big := strings.Repeat("x", MaxMatches+25)
	capped, err := Test(`x`, "g", big)
	if err != nil {
		t.Fatal(err)
	}
	if !capped.Truncated || capped.TotalCount != MaxMatches || len(capped.Matches) != MaxMatches {
		t.Errorf("expected truncation at %d, got truncated=%v len=%d", MaxMatches, capped.Truncated, len(capped.Matches))
	}
}

func TestBuiltinSamplesValid(t *testing.T) {
	for _, s := range Samples() {
		exp, err := Explain(s.Pattern, s.Flags)
		if err != nil {
			t.Errorf("sample %q Explain failed: %v", s.ID, err)
		}
		if len(exp.Tokens) == 0 {
			t.Errorf("sample %q produced no explanation tokens", s.ID)
		}
		res, err := Test(s.Pattern, s.Flags, s.Input)
		if err != nil {
			t.Errorf("sample %q Test failed: %v", s.ID, err)
		}
		if res.TotalCount == 0 {
			t.Errorf("sample %q matched nothing on its own input", s.ID)
		}
		rep, err := Replace(s.Pattern, s.Flags, s.Input, s.Replacement)
		if err != nil {
			t.Errorf("sample %q Replace failed: %v", s.ID, err)
		}
		if rep.Replacements != res.TotalCount {
			t.Errorf("sample %q replacements %d != matches %d", s.ID, rep.Replacements, res.TotalCount)
		}
	}
}

func FuzzExplain(f *testing.F) {
	for _, s := range Samples() {
		f.Add(s.Pattern, s.Flags)
	}
	for _, seed := range []string{
		"", "^$", `\b\w+\b`, `(?<name>[a-z]+)\k<name>`, `(?=foo)(?!bar)(?<=baz)(?<!qux)`,
		`[a-z0-9\-]+?`, `(((a|b)*)+)`, `a{1,3}?`, `\x41\u00e9\u{1f600}\p{L}`,
		"[z-a]", "(unclosed", "a++", `trailing\`,
	} {
		f.Add(seed, "gimsu")
		f.Add(seed, "")
	}
	f.Fuzz(func(t *testing.T, pattern, flags string) {
		exp, err := Explain(pattern, flags)
		if err != nil {
			if _, ok := errors.AsType[*SyntaxError](err); !ok {
				t.Fatalf("unexpected error type %T: %v", err, err)
			}
			return
		}
		if exp.Pattern != pattern {
			t.Fatalf("pattern mismatch")
		}
	})
}
