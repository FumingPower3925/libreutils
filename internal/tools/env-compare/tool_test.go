package envcompare

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/envcmp"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

type parityCase struct {
	Left          string `json:"left"`
	Right         string `json:"right"`
	SortKeys      bool   `json:"sortKeys"`
	IncludeValues bool   `json:"includeValues"`
}

type parityResult struct {
	Comparison envcmp.Comparison `json:"comparison"`
	Template   string            `json:"template"`
}

func TestScriptMatchesEngine(t *testing.T) {
	cases := []parityCase{
		{Left: "", Right: ""},
		{
			Left:  "# comment\nAPP=demo\nexport PORT=8080 # inline\nEMPTY=\nSINGLE='a # b'\nDOUBLE=\"x\\ny\\t\\\"z\\\"\\\\\\$\"\n",
			Right: "APP=demo\nPORT=9090\nEXTRA=1\n",
		},
		{
			Left:          "Z_KEY=1\nA_KEY=hello world\nM_KEY=\"line1\nline2\"\n",
			Right:         "A_KEY=other\n",
			SortKeys:      true,
			IncludeValues: true,
		},
		{
			Left:  "DUP=1\nBADLINE\n=nokey\n123BAD=x\nDUP=2\nUNCLOSED=\"abc\n",
			Right: "DUP=2\nTRAIL='ok' extra\n",
		},
		{
			Left:  "\uFEFFWIN=1\r\nCR=2\r",
			Right: "WIN=1\nCR=3\n",
		},
	}

	var got struct {
		Results []parityResult `json:"results"`
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &got)

	if len(got.Results) != len(cases) {
		t.Fatalf("got %d results, want %d", len(got.Results), len(cases))
	}

	for i, c := range cases {
		cmp := envcmp.Compare(c.Left, c.Right, envcmp.Options{SortKeys: c.SortKeys})
		tmpl := envcmp.FormatMissingTemplate(cmp, c.IncludeValues)
		want := parityResult{Comparison: cmp, Template: tmpl}

		wantJSON, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		gotJSON, err := json.Marshal(got.Results[i])
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(wantJSON, gotJSON) {
			t.Errorf("case %d mismatch:\n  want: %s\n   got: %s", i, wantJSON, gotJSON)
		}
	}
}
