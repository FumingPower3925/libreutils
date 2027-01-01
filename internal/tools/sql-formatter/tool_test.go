package sqlformatter

import (
	"errors"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/sqlfmt"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGoJSParity(t *testing.T) {
	type parityCase struct {
		Input       string `json:"input"`
		Dialect     string `json:"dialect"`
		Mode        string `json:"mode"`
		KeywordCase string `json:"keywordCase"`
		Indent      string `json:"indent"`
	}
	var cases []parityCase
	for _, s := range sqlfmt.Samples() {
		for _, mode := range []string{"format", "minify"} {
			for _, kw := range []string{"upper", "lower", "preserve"} {
				cases = append(cases, parityCase{
					Input: s.SQL, Dialect: s.Dialect, Mode: mode, KeywordCase: kw, Indent: "2",
				})
			}
		}
	}
	extra := []parityCase{
		{Input: "select a - -b from t where x between 1 and 2 and y = 'select -- keep'", Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "4"},
		{Input: "select a - -b from t /* drop */ -- drop", Dialect: "standard", Mode: "minify", KeywordCase: "lower", Indent: "tab"},
		{Input: "select $$hello 'world'$$::text, $1 from items;", Dialect: "postgresql", Mode: "format", KeywordCase: "upper", Indent: "2"},
		{Input: "select `col` from `tbl` # comment\nwhere `a` = 'it\\'s';", Dialect: "mysql", Mode: "minify", KeywordCase: "preserve", Indent: "2"},
		{Input: "SELECT 'unclosed", Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"},
		{Input: `SELECT "unclosed`, Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"},
		{Input: "SELECT `unclosed", Dialect: "mysql", Mode: "format", KeywordCase: "upper", Indent: "2"},
		{Input: "SELECT $$unclosed", Dialect: "postgresql", Mode: "format", KeywordCase: "upper", Indent: "2"},
		{Input: "SELECT /* unclosed", Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"},
		{Input: "SELECT (1 + 2", Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"},
		{Input: "SELECT 1)", Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"},
	}
	cases = append(cases, extra...)

	var out struct {
		Dialects     []sqlfmt.Option `json:"dialects"`
		Modes        []sqlfmt.Option `json:"modes"`
		KeywordCases []sqlfmt.Option `json:"keywordCases"`
		Indents      []sqlfmt.Option `json:"indents"`
		Samples      []sqlfmt.Sample `json:"samples"`
		Results      []struct {
			OK    *sqlfmt.Result      `json:"ok"`
			Error *sqlfmt.SyntaxError `json:"error"`
		} `json:"results"`
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &out)

	if len(out.Results) != len(cases) {
		t.Fatalf("got %d results, want %d", len(out.Results), len(cases))
	}
	for i, tc := range cases {
		goRes, goErr := sqlfmt.Process(tc.Input, sqlfmt.Options{
			Dialect:     tc.Dialect,
			Mode:        tc.Mode,
			KeywordCase: tc.KeywordCase,
			Indent:      tc.Indent,
		})
		js := out.Results[i]
		if goErr != nil {
			if js.Error == nil {
				t.Errorf("case %d: Go errored (%v) but JS succeeded (%+v)", i, goErr, js.OK)
				continue
			}
			if syn, ok := errors.AsType[*sqlfmt.SyntaxError](goErr); ok {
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
		if js.OK == nil || js.OK.Output != goRes.Output || js.OK.Statements != goRes.Statements || js.OK.Tokens != goRes.Tokens {
			t.Errorf("case %d mismatch:\nGo: %+v\nJS: %+v", i, goRes, js.OK)
		}
	}
}
