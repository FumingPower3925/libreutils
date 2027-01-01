package svgopt

import (
	"strings"
	"testing"
)

func TestOptimizeCleansAndSavesBytes(t *testing.T) {
	raw := `<?xml version="1.0" encoding="UTF-8"?>
<!-- Generator: Inkscape 1.3 -->
<svg xmlns="http://www.w3.org/2000/svg" xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" width="24" height="24" viewBox="0 0 24.0000 24.0000" inkscape:version="1.3">
  <metadata><rdf:RDF><cc:Work/></rdf:RDF></metadata>
  <defs></defs>
  <g></g>
  <g id="icon">
    <path d="M 1.23456 2.5000 L 10.0000 20.1299" fill="#FF0000" stroke="#000"/>
  </g>
</svg>`

	opts := DefaultOptions()
	opts.RemoveDimensions = true
	res, err := Optimize(raw, opts)
	if err != nil {
		t.Fatalf("Optimize failed: %v", err)
	}
	if res.AfterBytes >= res.BeforeBytes || res.SavedBytes <= 0 || res.SavedPercent <= 0 {
		t.Errorf("expected byte savings, got %+v", res)
	}
	for _, unwanted := range []string{"<?xml", "<!--", "inkscape", "<metadata", "<defs", "width=", "height=", "1.23456"} {
		if strings.Contains(res.Output, unwanted) {
			t.Errorf("optimized output still contains %q:\n%s", unwanted, res.Output)
		}
	}
	if !strings.Contains(res.Output, `viewBox="0 0 24 24"`) {
		t.Errorf("expected trimmed viewBox, got:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, `d="M 1.23 2.5 L 10 20.13"`) {
		t.Errorf("expected trimmed path coordinates, got:\n%s", res.Output)
	}
	if len(res.Colors) != 2 || res.Colors[0] != "#000000" || res.Colors[1] != "#ff0000" {
		t.Errorf("extracted colors = %v, want [#000000 #ff0000]", res.Colors)
	}
}

func TestRecolorAndCurrentColor(t *testing.T) {
	raw := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect fill="#ff0000" stroke="blue" width="20" height="20"/><circle fill="none" stroke="#F00" cx="12" cy="12" r="5"/></svg>`

	opts := DefaultOptions()
	opts.RecolorMap = map[string]string{
		"#ff0000": "#123456",
		"blue":    "#abcdef",
	}
	res, err := Optimize(raw, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, `fill="#123456"`) || !strings.Contains(res.Output, `stroke="#abcdef"`) || !strings.Contains(res.Output, `stroke="#123456"`) {
		t.Errorf("recolor did not remap expected attributes:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, `fill="none"`) {
		t.Errorf("fill=none should remain unchanged:\n%s", res.Output)
	}

	opts2 := DefaultOptions()
	opts2.UseCurrentColor = true
	res2, err := Optimize(raw, opts2)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(res2.Output, `currentColor`) != 3 {
		t.Errorf("expected 3 currentColor replacements:\n%s", res2.Output)
	}
}

func TestOptimizeRejectsInvalidInputs(t *testing.T) {
	bad := []string{
		"",
		"   ",
		"hello world",
		"<div>not svg</div>",
		"<svg><path></svg>",
		`<svg><path d="M0 0"></path>`,
		`<svg><path d="M0 0/></svg>`,
		`<svg><!-- unclosed`,
		`<svg attr=unquoted/>`,
		`<svg/><svg/>`,
	}
	for _, input := range bad {
		if _, err := Optimize(input, DefaultOptions()); err == nil {
			t.Errorf("Optimize(%q) succeeded, want error", input)
		}
	}
}
