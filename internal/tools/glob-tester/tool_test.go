package globtester

import (
	"errors"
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
