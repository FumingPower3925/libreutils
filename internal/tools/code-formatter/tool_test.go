package codeformatter

import (
	"errors"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/codefmt"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGoJSParity(t *testing.T) {
	type parityCase struct {
		Input    string `json:"input"`
		Language string `json:"language"`
		Mode     string `json:"mode"`
		Indent   string `json:"indent"`
	}
	var cases []parityCase
	for _, s := range codefmt.Samples() {
		for _, mode := range []string{"beautify", "minify"} {
			for _, ind := range []string{"2", "4"} {
				cases = append(cases, parityCase{Input: s.Code, Language: s.Language, Mode: mode, Indent: ind})
			}
		}
	}
	cases = append(cases,
		parityCase{Input: `.a { width: calc(100% - 2rem); content: "/* keep */"; }`, Language: "css", Mode: "minify", Indent: "2"},
		parityCase{Input: `const x = a / b; const r = /a\/b/gi; const t = ` + "`${a + 1}`" + `;`, Language: "js", Mode: "minify", Indent: "2"},
		parityCase{Input: `<div><!-- oops`, Language: "html", Mode: "beautify", Indent: "2"},
		parityCase{Input: `<div><p>hi</div>`, Language: "html", Mode: "beautify", Indent: "2"},
		parityCase{Input: `.a { color: "oops; }`, Language: "css", Mode: "minify", Indent: "2"},
		parityCase{Input: `.a { color: red;`, Language: "css", Mode: "beautify", Indent: "2"},
		parityCase{Input: `const x = "oops;`, Language: "js", Mode: "beautify", Indent: "2"},
		parityCase{Input: "const t = `oops", Language: "js", Mode: "minify", Indent: "2"},
		parityCase{Input: `const r = /oops`, Language: "js", Mode: "minify", Indent: "2"},
		parityCase{Input: `function f() { return 1;`, Language: "js", Mode: "beautify", Indent: "2"},
		// Nesting far beyond the limit, exactly at it and just past it.
		parityCase{Input: strings.Repeat("`${", 100), Language: "js", Mode: "beautify", Indent: "2"},
		parityCase{Input: strings.Repeat("`${", 20_000), Language: "js", Mode: "minify", Indent: "2"},
		parityCase{Input: nestedTemplate(codefmt.MaxTemplateDepth + 1), Language: "js", Mode: "minify", Indent: "2"},
		parityCase{Input: nestedTemplate(codefmt.MaxTemplateDepth + 2), Language: "js", Mode: "minify", Indent: "2"},
		// Thousands of selectors that each need a look ahead.
		parityCase{Input: strings.Repeat("a:hover, b:focus, c::before { color: red }\n", 3_000), Language: "css", Mode: "beautify", Indent: "2"},
		parityCase{Input: strings.Repeat("a :hover, b (x, y), c::before { color: red }\n", 3_000), Language: "css", Mode: "minify", Indent: "2"},
		parityCase{Input: strings.Repeat("(", 5_000) + "a { b: c }", Language: "css", Mode: "beautify", Indent: "2"},
	)

	var out struct {
		Samples map[string]string `json:"samples"`
		Results []struct {
			OK    *codefmt.Result      `json:"ok"`
			Error *codefmt.SyntaxError `json:"error"`
		} `json:"results"`
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &out)

	if len(out.Results) != len(cases) {
		t.Fatalf("got %d results, want %d", len(out.Results), len(cases))
	}
	for i, tc := range cases {
		goRes, goErr := codefmt.Process(tc.Input, codefmt.Options{
			Language: tc.Language,
			Mode:     tc.Mode,
			Indent:   tc.Indent,
		})
		js := out.Results[i]
		if goErr != nil {
			if js.Error == nil {
				t.Errorf("case %d: Go errored (%v) but JS succeeded", i, goErr)
				continue
			}
			if syn, ok := errors.AsType[*codefmt.SyntaxError](goErr); ok {
				if js.Error.Detail != syn.Detail || js.Error.Line != syn.Line || js.Error.Column != syn.Column {
					t.Errorf("case %d: error mismatch:\nGo: %+v\nJS: %+v", i, syn, js.Error)
				}
			}
			continue
		}
		if js.Error != nil {
			t.Errorf("case %d: Go succeeded but JS errored: %+v", i, js.Error)
			continue
		}
		if js.OK == nil || js.OK.Output != goRes.Output || js.OK.SavedPercent != goRes.SavedPercent {
			t.Errorf("case %d mismatch:\nGo: %+v\nJS: %+v", i, goRes, js.OK)
		}
	}
}

// nestedTemplate is a well-formed template literal nested depth levels deep.
func nestedTemplate(depth int) string {
	return strings.Repeat("`${", depth) + "1" + strings.Repeat("}`", depth)
}
