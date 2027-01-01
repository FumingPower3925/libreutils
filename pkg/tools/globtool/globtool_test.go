package globtool

import (
	"errors"
	"strings"
	"testing"
)

func TestStandardGlobFeatures(t *testing.T) {
	paths := strings.Join([]string{
		"src/app.ts",
		"src/components/Button.tsx",
		"packages/ui/card.css",
		"src/fixtures/mock.ts",
		"src/test1.js",
		"src/testA.js",
		"README.md",
	}, "\n")

	res, err := Evaluate("{src,packages}/**/*.{ts,tsx,css}\nsrc/test[0-9].js\n!**/fixtures/**", paths, Options{Mode: ModeGlob})
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]PathResult{}
	for _, r := range res.Results {
		byPath[r.Path] = r
	}
	if byPath["src/app.ts"].Status != StatusMatched {
		t.Errorf("src/app.ts = %+v", byPath["src/app.ts"])
	}
	if byPath["src/components/Button.tsx"].Status != StatusMatched {
		t.Errorf("Button.tsx = %+v", byPath["src/components/Button.tsx"])
	}
	if byPath["packages/ui/card.css"].Status != StatusMatched {
		t.Errorf("card.css = %+v", byPath["packages/ui/card.css"])
	}
	if byPath["src/fixtures/mock.ts"].Status != StatusIgnored || byPath["src/fixtures/mock.ts"].RuleIndex != 3 {
		t.Errorf("fixtures/mock.ts should be excluded by rule 3, got %+v", byPath["src/fixtures/mock.ts"])
	}
	if byPath["src/test1.js"].Status != StatusMatched {
		t.Errorf("test1.js = %+v", byPath["src/test1.js"])
	}
	if byPath["src/testA.js"].Status != StatusUnmatched {
		t.Errorf("testA.js = %+v", byPath["src/testA.js"])
	}
	if byPath["README.md"].Status != StatusUnmatched {
		t.Errorf("README.md = %+v", byPath["README.md"])
	}
}

func TestGitignoreRules(t *testing.T) {
	preset := Presets()[2]
	res, err := Evaluate(preset.Patterns, preset.Paths, Options{Mode: ModeGitignore})
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]PathResult{}
	for _, r := range res.Results {
		byPath[r.Path] = r
	}
	if byPath["dist/index.html"].Status != StatusIgnored || byPath["dist/index.html"].RuleIndex != 2 {
		t.Errorf("dist/index.html = %+v", byPath["dist/index.html"])
	}
	if byPath["important.log"].Status != StatusReincluded || byPath["important.log"].RuleIndex != 4 {
		t.Errorf("important.log = %+v", byPath["important.log"])
	}
	if byPath["local.env"].Status != StatusIgnored || byPath["local.env"].RuleIndex != 5 {
		t.Errorf("local.env = %+v", byPath["local.env"])
	}
	if byPath["config/local.env"].Status != StatusUnmatched {
		t.Errorf("config/local.env should not be ignored by anchored /local.env: %+v", byPath["config/local.env"])
	}
	if byPath["cache/tmp/session.dat"].Status != StatusIgnored || byPath["cache/tmp/session.dat"].RuleIndex != 6 {
		t.Errorf("cache/tmp/session.dat = %+v", byPath["cache/tmp/session.dat"])
	}
	if byPath["src/app.go"].Status != StatusUnmatched {
		t.Errorf("src/app.go = %+v", byPath["src/app.go"])
	}
}

func TestCharacterClassNegationAndCaseInsensitive(t *testing.T) {
	res, err := Evaluate("file[!0-9].TXT", "filea.txt\nfile5.txt", Options{Mode: ModeGlob, CaseInsensitive: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Results[0].Status != StatusMatched || res.Results[1].Status != StatusUnmatched {
		t.Errorf("unexpected results: %+v", res.Results)
	}
}

func TestSyntaxErrors(t *testing.T) {
	cases := []struct {
		name    string
		pat     string
		wantSub string
	}{
		{"unclosed bracket", "src/[abc", "unclosed character class"},
		{"reversed range", "src/[z-a]", "invalid character range"},
		{"unclosed brace", "src/{a,b", "unclosed brace"},
		{"unexpected closing brace", "src/a,b}", "unexpected closing brace"},
		{"trailing backslash", `src\`, "trailing escape"},
	}
	for _, tc := range cases {
		_, err := Evaluate(tc.pat, "src/a", Options{Mode: ModeGlob})
		if err == nil {
			t.Errorf("%s: expected error", tc.name)
			continue
		}
		var syn *SyntaxError
		if !errors.As(err, &syn) {
			t.Errorf("%s: expected *SyntaxError, got %T", tc.name, err)
			continue
		}
		if !strings.Contains(syn.Detail, tc.wantSub) {
			t.Errorf("%s: got %q, want %q", tc.name, syn.Detail, tc.wantSub)
		}
	}
}

func FuzzEvaluate(f *testing.F) {
	for _, p := range Presets() {
		f.Add(p.Patterns, p.Paths)
	}
	f.Fuzz(func(t *testing.T, pats, paths string) {
		_, _ = Evaluate(pats, paths, Options{Mode: ModeGlob})
		_, _ = Evaluate(pats, paths, Options{Mode: ModeGitignore, CaseInsensitive: true})
	})
}
