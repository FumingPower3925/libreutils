package svgoptimizer

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/svgopt"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	type optCase struct {
		Input   string         `json:"input"`
		Options svgopt.Options `json:"options"`
	}
	def := svgopt.DefaultOptions()
	noDims := def
	noDims.RemoveDimensions = true
	recolor := def
	recolor.RecolorMap = map[string]string{"#ff0000": "#123456", "blue": "#00aa88"}
	curColor := def
	curColor.UseCurrentColor = true

	sample := `<?xml version="1.0" encoding="UTF-8"?>
<!-- editor comment -->
<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" width="24" height="24" viewBox="0 0 24.000 24.000" inkscape:version="1.3">
  <metadata><rdf:RDF/></metadata>
  <defs></defs>
  <g></g>
  <g id="layer1">
    <path d="M 1.2345 2.500 L 10.000 -3.456" fill="#FF0000" stroke="blue"/>
  </g>
</svg>`

	req := struct {
		Cases []optCase `json:"cases"`
	}{
		Cases: []optCase{
			{Input: sample, Options: def},
			{Input: sample, Options: noDims},
			{Input: sample, Options: recolor},
			{Input: sample, Options: curColor},
			{Input: `<svg viewBox="0 0 10 10"><text x="1" y="2">Hello   World</text></svg>`, Options: def},
			{Input: "", Options: def},
			{Input: "<div>not svg</div>", Options: def},
			{Input: "<svg><rect></svg>", Options: def},
			{Input: `<svg><path d="M0 0/></svg>`, Options: def},
		},
	}

	var got struct {
		Cases []struct {
			Value *svgopt.Result `json:"value"`
			Error string         `json:"error"`
		} `json:"cases"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	for i, tc := range req.Cases {
		want, err := svgopt.Optimize(tc.Input, tc.Options)
		res := got.Cases[i]
		if err != nil {
			if res.Error != err.Error() {
				t.Errorf("case %d error = %q, want %q", i, res.Error, err.Error())
			}
			continue
		}
		if res.Value == nil {
			t.Errorf("case %d JS failed: %q", i, res.Error)
			continue
		}
		if !jsonEqual(*res.Value, want) {
			t.Errorf("case %d mismatch:\n  JS: %+v\n  Go: %+v", i, *res.Value, want)
		}
	}
}

func jsonEqual(a, b any) bool {
	l, _ := json.Marshal(a)
	r, _ := json.Marshal(b)
	return bytes.Equal(l, r)
}
