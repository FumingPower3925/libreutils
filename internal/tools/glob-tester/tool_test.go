package globtester

import (
	"errors"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/globtool"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGoJSParity(t *testing.T) {
	type parityCase struct {
		Patterns        string `json:"patterns"`
		Paths           string `json:"paths"`
		Mode            string `json:"mode"`
		CaseInsensitive bool   `json:"caseInsensitive"`
	}
	var cases []parityCase
	for _, p := range globtool.Presets() {
		cases = append(cases, parityCase{Patterns: p.Patterns, Paths: p.Paths, Mode: p.Mode})
	}
	cases = append(cases,
		parityCase{Patterns: "file[!0-9].TXT", Paths: "filea.txt\nfile5.txt", Mode: globtool.ModeGlob, CaseInsensitive: true},
		parityCase{Patterns: "src/[abc", Paths: "src/a", Mode: globtool.ModeGlob},
		parityCase{Patterns: "src/[z-a]", Paths: "src/a", Mode: globtool.ModeGlob},
		parityCase{Patterns: "src/{a,b", Paths: "src/a", Mode: globtool.ModeGlob},
		parityCase{Patterns: "src/a,b}", Paths: "src/a", Mode: globtool.ModeGlob},
		// Hostile sizes: these used to overflow the stack or allocate a table of
		// pattern length times path length.
		parityCase{Patterns: strings.Repeat("{a}", 15_000), Paths: "a", Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("{a}", globtool.MaxBraceGroups), Paths: strings.Repeat("a", globtool.MaxBraceGroups), Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("{a}", globtool.MaxBraceGroups+1), Paths: "a", Mode: globtool.ModeGlob},
		parityCase{Patterns: "x{1,2}y{a,b}z\n{a,{b,c}}d", Paths: "x2ybz\nad\ncd\nxd", Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("{a,b}", 9), Paths: "a", Mode: globtool.ModeGlob},
		parityCase{Patterns: "pre{a,b}{c", Paths: "a", Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("a", 15_000), Paths: strings.Repeat("a", 15_000), Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("[a-b]", 15_000), Paths: strings.Repeat("a", 15_000), Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("?", 15_000), Paths: strings.Repeat("a", 15_000) + "\n" + strings.Repeat("a", 14_999) + "/", Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("a*", 1_400) + "a", Paths: strings.Repeat("a", 3_000), Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("a**", 1_000), Paths: strings.Repeat("a", 3_000) + "\n" + strings.Repeat("a", 2_999) + "b", Mode: globtool.ModeGlob},
		// Over the limit on tokens times characters: the same size error in both.
		parityCase{Patterns: strings.Repeat("a*", 7_000) + "a", Paths: strings.Repeat("a", 15_000), Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("a**", 5_000), Paths: strings.Repeat("a", 15_000), Mode: globtool.ModeGlob},
		parityCase{Patterns: strings.Repeat("[a-b]", 15_000) + "/**/x", Paths: strings.Repeat("a", 15_000) + "/q/x", Mode: globtool.ModeGlob},
	)

	var out struct {
		Presets []globtool.Preset `json:"presets"`
		Results []struct {
			OK    *globtool.Result      `json:"ok"`
			Error *globtool.SyntaxError `json:"error"`
		} `json:"results"`
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &out)

	for i, tc := range cases {
		gRes, gErr := globtool.Evaluate(tc.Patterns, tc.Paths, globtool.Options{
			Mode:            tc.Mode,
			CaseInsensitive: tc.CaseInsensitive,
		})
		js := out.Results[i]
		if gErr != nil {
			if js.Error == nil {
				t.Errorf("case %d: Go errored (%v), JS succeeded", i, gErr)
				continue
			}
			var syn *globtool.SyntaxError
			if errors.As(gErr, &syn) && (js.Error.Detail != syn.Detail || js.Error.Line != syn.Line || js.Error.Column != syn.Column) {
				t.Errorf("case %d error mismatch:\nGo: %+v\nJS: %+v", i, syn, js.Error)
			}
			continue
		}
		if js.Error != nil {
			t.Errorf("case %d: Go ok, JS errored: %+v", i, js.Error)
			continue
		}
		if js.OK.Summary != gRes.Summary || len(js.OK.Results) != len(gRes.Results) {
			t.Errorf("case %d summary mismatch:\nGo: %+v\nJS: %+v", i, gRes.Summary, js.OK.Summary)
			continue
		}
		for k := range gRes.Results {
			if js.OK.Results[k] != gRes.Results[k] {
				t.Errorf("case %d path[%d] mismatch:\nGo: %+v\nJS: %+v", i, k, gRes.Results[k], js.OK.Results[k])
			}
		}
	}
}
