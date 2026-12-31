package regextester

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/regextool"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPageOffersEverySampleAndFlag(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()

	var offeredSamples []string
	for _, match := range regexp.MustCompile(`<option value="([^"]*)">([^<]*)</option>`).FindAllStringSubmatch(html, -1) {
		offeredSamples = append(offeredSamples, match[1]+"="+match[2])
	}
	var wantSamples []string
	for _, s := range regextool.Samples() {
		wantSamples = append(wantSamples, s.ID+"="+s.Label)
	}
	if strings.Join(offeredSamples, "|") != strings.Join(wantSamples, "|") {
		t.Errorf("page offers samples %v, engine has %v", offeredSamples, wantSamples)
	}

	for _, f := range regextool.SupportedFlags() {
		if !strings.Contains(html, `id="rx-flag-`+f.Flag+`"`) {
			t.Errorf("page lacks flag button for %q", f.Flag)
		}
	}
}

func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "new Function("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("script uses forbidden API %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("page contains an inline style")
	}
}

type explainCase struct {
	Pattern string `json:"pattern"`
	Flags   string `json:"flags"`
}

type testCase struct {
	Pattern string `json:"pattern"`
	Flags   string `json:"flags"`
	Input   string `json:"input"`
}

type replaceCase struct {
	Pattern     string `json:"pattern"`
	Flags       string `json:"flags"`
	Input       string `json:"input"`
	Replacement string `json:"replacement"`
}

type scriptSyntaxErr struct {
	Offset  int    `json:"offset"`
	Message string `json:"message"`
}

type explainResult struct {
	OK    *regextool.Explanation `json:"ok"`
	Error *scriptSyntaxErr       `json:"error"`
}

type matchResult struct {
	OK    *regextool.MatchResult `json:"ok"`
	Error *scriptSyntaxErr       `json:"error"`
}

type replaceResult struct {
	OK    *regextool.ReplaceResult `json:"ok"`
	Error *scriptSyntaxErr         `json:"error"`
}

func TestScriptMatchesEngine(t *testing.T) {
	explainCases := []explainCase{
		{"", ""},
		{"", "g"},
		{"^hello$", ""},
		{"^hello$", "m"},
		{".+?", ""},
		{".+?", "s"},
		{`https?://(www\.)?example\.(?:org|com)`, "gi"},
		{`(?<year>\d{4})-(?<month>0[1-9]|1[0-2])-(?<day>0[1-9]|[12]\d|3[01])`, "g"},
		{`(?<=\b)(?<word>\w+)(?=\s+\k<word>|\s+\1)`, "g"},
		{`(?<!foo)bar(?!baz)`, "u"},
		{`[^a-z0-9_\s\-\]]`, ""},
		{`[]`, ""},
		{`[^]`, ""},
		{`[\d-a]`, ""},
		{`[\d-a]`, "u"},
		{`\x41\u00e9\u{1F30D}\p{Letter}\P{Number}\cA\n\r\t\f\v\0\.\/\\`, "u"},
		{`a{3}|b{2,}|c{1,4}?|d{2,2}|e{1}`, ""},
		{`cat|dog|`, ""},
		{`{literal}`, ""},
		{`{literal}`, "u"},
		{`}`, ""},
		{`}`, "u"},
		{`]`, "u"},
		// Syntax errors
		{"(abc", ""},
		{"abc)", ""},
		{"[abc", ""},
		{"[z-a]", ""},
		{"*abc", ""},
		{"a++", ""},
		{"^*", ""},
		{"a{5,2}", ""},
		{"a{1000001}", ""},
		{`abc\`, ""},
		{"(?x)abc", ""},
		{"(?<>a)", ""},
		{"(?<1bad>a)", ""},
		{"(?<a>x)(?<a>y)", ""},
		{"(?<unterminated", ""},
		{`\x4`, ""},
		{`\u12`, ""},
		{`\u{110000}`, "u"},
		{`\p{bad!}`, "u"},
		{`\c1`, ""},
		{`\k<bad`, ""},
		{`\k<1bad>`, ""},
		{"abc", "gg"},
		{"abc", "z"},
		{strings.Repeat("(", regextool.MaxDepth+1) + strings.Repeat(")", regextool.MaxDepth+1), ""},
		{strings.Repeat("a", regextool.MaxPatternLength+1), ""},
	}

	var testCases []testCase
	var replaceCases []replaceCase

	// Include all built-in samples in explain, match, and replace parity.
	for _, s := range regextool.Samples() {
		explainCases = append(explainCases, explainCase{s.Pattern, s.Flags})
		testCases = append(testCases, testCase{s.Pattern, s.Flags, s.Input})
		replaceCases = append(replaceCases, replaceCase{s.Pattern, s.Flags, s.Input, s.Replacement})
	}

	// Curated match & replace parity cases (including Unicode, flags, zero-width, cap).
	testCases = append(testCases,
		testCase{`\b\w+\b`, "g", "alpha beta_2 gamma"},
		testCase{`^line\s+(\d+)$`, "gm", "line 1\nother\nline 20\nline 300"},
		testCase{`hello.world`, "s", "hello\nworld"},
		testCase{`hello.world`, "", "hello\nworld"},
		testCase{`café|über|世界`, "gi", "CAFÉ and 世界 and ÜBER"},
		testCase{`(\p{L}+)` /* handled below via ASCII/UTF-8 */, "", ""},
		testCase{`a*`, "g", "bb"},
		testCase{`x`, "g", strings.Repeat("x", regextool.MaxMatches+10)},
		testCase{`(?<k>[a-z]+)=(?<v>\d+)?`, "g", "a=1 b= c=42"},
	)
	// Remove placeholder with \p{L} without u flag (JS requires /u for \p{...}).
	testCases[len(testCases)-4] = testCase{`[A-Za-z]+`, "i", "One Two Three"}

	replaceCases = append(replaceCases,
		replaceCase{`(\w+)-(\d+)`, "g", "item-10 and box-22", "$2:$1 ($& $$)"},
		replaceCase{`(?<first>\w+) (?<last>\w+)`, "", "Ada Lovelace, Grace Hopper", "$<last>, $<first>"},
		replaceCase{`(?<first>\w+) (?<last>\w+)`, "g", "Ada Lovelace, Grace Hopper", "$<last>, $<first>"},
		replaceCase{`(\w+)`, "", "hello world", "[`$`:$`|':$']"},
		replaceCase{`none`, "g", "unchanged text", "X"},
	)

	// Randomized AST parity cases.
	rng := rand.New(rand.NewPCG(57, 115))
	atoms := []string{
		"a", "b", "foo", ".", "^", "$", `\b`, `\B`, `\d`, `\D`, `\w`, `\W`, `\s`, `\S`,
		`\n`, `\t`, `\.`, `\x41`, `\u00e9`, `[a-z]`, `[^0-9_]`, `[\s-]`, `(a|b)`, `(?:cd)`, `(?=e)`, `(?!f)`, `(?<=g)`, `(?<!h)`,
		"(", ")", "[", "]", `\`, `[z-a]`, `{3,1}`, `(?x)`,
	}
	quants := []string{"", "", "", "*", "+", "?", "*?", "+?", "{2}", "{1,3}", "{2,}?"}
	flagPool := []string{"", "g", "i", "m", "s", "u", "gm", "gi", "gmsu"}
	for range 250 {
		var b strings.Builder
		parts := 1 + rng.IntN(6)
		for i := range parts {
			if i > 0 && rng.IntN(5) == 0 {
				b.WriteByte('|')
			}
			b.WriteString(atoms[rng.IntN(len(atoms))])
			b.WriteString(quants[rng.IntN(len(quants))])
		}
		explainCases = append(explainCases, explainCase{
			Pattern: b.String(),
			Flags:   flagPool[rng.IntN(len(flagPool))],
		})
	}

	var got struct {
		Flags   []regextool.FlagInfo `json:"flags"`
		Samples []regextool.Sample   `json:"samples"`
		Limits  struct {
			MaxPatternLength int `json:"maxPatternLength"`
			MaxDepth         int `json:"maxDepth"`
			MaxMatches       int `json:"maxMatches"`
			MaxQuantifier    int `json:"maxQuantifier"`
		} `json:"limits"`
		Explained []explainResult `json:"explained"`
		Tested    []matchResult   `json:"tested"`
		Replaced  []replaceResult `json:"replaced"`
	}

	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"explain": explainCases,
		"test":    testCases,
		"replace": replaceCases,
	}, &got)

	if !reflect.DeepEqual(got.Flags, regextool.SupportedFlags()) {
		t.Errorf("flags mismatch:\n  js: %+v\n  go: %+v", got.Flags, regextool.SupportedFlags())
	}
	if !reflect.DeepEqual(got.Samples, regextool.Samples()) {
		t.Errorf("samples mismatch:\n  js: %+v\n  go: %+v", got.Samples, regextool.Samples())
	}
	if got.Limits.MaxPatternLength != regextool.MaxPatternLength ||
		got.Limits.MaxDepth != regextool.MaxDepth ||
		got.Limits.MaxMatches != regextool.MaxMatches ||
		got.Limits.MaxQuantifier != regextool.MaxQuantifier {
		t.Errorf("limits mismatch: js=%+v", got.Limits)
	}

	explainMismatches := 0
	validExplained, errExplained := 0, 0
	for i, c := range explainCases {
		want, err := regextool.Explain(c.Pattern, c.Flags)
		res := got.Explained[i]
		if err != nil {
			errExplained++
			syn, ok := errors.AsType[*regextool.SyntaxError](err)
			if !ok {
				t.Fatalf("case %d: unexpected error %T", i, err)
			}
			if res.Error == nil || res.Error.Offset != syn.Offset || res.Error.Message != syn.Message {
				if explainMismatches++; explainMismatches <= 10 {
					t.Errorf("explain error mismatch for %q /%s/:\n  js: %+v (ok=%+v)\n  go: %+v", c.Pattern, c.Flags, res.Error, res.OK, syn)
				}
			}
			continue
		}
		validExplained++
		wantJSON, _ := json.Marshal(normalizeExplanation(want))
		var gotJSON []byte
		if res.OK != nil {
			gotJSON, _ = json.Marshal(normalizeExplanation(*res.OK))
		}
		if !bytes.Equal(wantJSON, gotJSON) {
			if explainMismatches++; explainMismatches <= 10 {
				t.Errorf("explain mismatch for %q /%s/:\n  js: %s (err=%+v)\n  go: %s", c.Pattern, c.Flags, gotJSON, res.Error, wantJSON)
			}
		}
	}
	if explainMismatches > 0 {
		t.Errorf("%d explain parity mismatches", explainMismatches)
	}
	if validExplained < 40 || errExplained < 40 {
		t.Errorf("explain parity cases too one-sided: %d valid, %d errors", validExplained, errExplained)
	}

	for i, c := range testCases {
		want, err := regextool.Test(c.Pattern, c.Flags, c.Input)
		if err != nil {
			t.Fatalf("testCase %d (%q) Go error: %v", i, c.Pattern, err)
		}
		res := got.Tested[i]
		if res.Error != nil || res.OK == nil {
			t.Errorf("testCase %d (%q) JS failed: %+v", i, c.Pattern, res.Error)
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(*res.OK)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("match parity mismatch for %q /%s/:\n  js: %s\n  go: %s", c.Pattern, c.Flags, gotJSON, wantJSON)
		}
	}

	for i, c := range replaceCases {
		want, err := regextool.Replace(c.Pattern, c.Flags, c.Input, c.Replacement)
		if err != nil {
			t.Fatalf("replaceCase %d (%q) Go error: %v", i, c.Pattern, err)
		}
		res := got.Replaced[i]
		if res.Error != nil || res.OK == nil {
			t.Errorf("replaceCase %d (%q) JS failed: %+v", i, c.Pattern, res.Error)
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(*res.OK)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("replace parity mismatch for %q /%s/:\n  js: %s\n  go: %s", c.Pattern, c.Flags, gotJSON, wantJSON)
		}
	}
}

func normalizeExplanation(e regextool.Explanation) regextool.Explanation {
	if e.FlagNotes == nil {
		e.FlagNotes = []regextool.FlagInfo{}
	}
	if e.Tokens == nil {
		e.Tokens = []regextool.Node{}
	}
	return e
}
