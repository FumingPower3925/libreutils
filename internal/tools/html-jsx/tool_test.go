package htmljsxtool

import (
	"errors"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/htmljsx"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGoJSParity(t *testing.T) {
	type parityCase struct {
		Input         string `json:"input"`
		Direction     string `json:"direction"`
		WrapComponent bool   `json:"wrapComponent"`
		ComponentName string `json:"componentName"`
	}
	cases := []parityCase{
		{Input: htmljsx.SampleHTML(), Direction: htmljsx.DirHTMLToJSX},
		{Input: htmljsx.SampleHTML(), Direction: htmljsx.DirHTMLToJSX, WrapComponent: true, ComponentName: "ProfileCard"},
		{Input: htmljsx.SampleJSX(), Direction: htmljsx.DirJSXToHTML},
		{Input: `<h1>A</h1><p class="b">C</p>`, Direction: htmljsx.DirHTMLToJSX, WrapComponent: true, ComponentName: "hero"},
		{Input: `<div style={{ marginTop: 12, zIndex: 5, color: 'red' }}>hi</div>`, Direction: htmljsx.DirJSXToHTML},
		{Input: `<div style="-webkit-transform: scale(1); --accent: #fff; margin-top: 8px"></div>`, Direction: htmljsx.DirHTMLToJSX},
		{Input: `<div><p>oops`, Direction: htmljsx.DirHTMLToJSX},
		{Input: `<div><span>oops</div>`, Direction: htmljsx.DirHTMLToJSX},
		{Input: `<!-- oops`, Direction: htmljsx.DirHTMLToJSX},
		{Input: `{/* oops`, Direction: htmljsx.DirJSXToHTML},
		{Input: `<div style={bad}></div>`, Direction: htmljsx.DirJSXToHTML},
		// Thousands of tags used to cost O(n squared) in line counting.
		{Input: strings.Repeat("<a></a>\n", 15_000), Direction: htmljsx.DirHTMLToJSX},
		{Input: strings.Repeat("<a></a>\n", 15_000), Direction: htmljsx.DirJSXToHTML},
		{Input: strings.Repeat("<a>\n", 3_000) + "</b>", Direction: htmljsx.DirHTMLToJSX},
		{Input: strings.Repeat("<a>\n", 3_000), Direction: htmljsx.DirJSXToHTML},
	}

	var out struct {
		Results []struct {
			OK    *htmljsx.Result      `json:"ok"`
			Error *htmljsx.SyntaxError `json:"error"`
		} `json:"results"`
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &out)

	for i, tc := range cases {
		goRes, goErr := htmljsx.Convert(tc.Input, htmljsx.Options{
			Direction:     tc.Direction,
			WrapComponent: tc.WrapComponent,
			ComponentName: tc.ComponentName,
		})
		js := out.Results[i]
		if goErr != nil {
			if js.Error == nil {
				t.Errorf("case %d: Go errored (%v) but JS succeeded", i, goErr)
				continue
			}
			if syn, ok := errors.AsType[*htmljsx.SyntaxError](goErr); ok {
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
		if js.OK == nil || js.OK.Output != goRes.Output || js.OK.AttrsConverted != goRes.AttrsConverted || js.OK.StylesParsed != goRes.StylesParsed || js.OK.CommentsMapped != goRes.CommentsMapped {
			t.Errorf("case %d mismatch:\nGo: %+v\nJS: %+v", i, goRes, js.OK)
		}
	}
}
