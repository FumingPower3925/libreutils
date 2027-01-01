package csseffects

import (
	"strings"
	"testing"
)

func TestFormatShadow(t *testing.T) {
	out, err := FormatShadow([]ShadowLayer{
		{OffsetX: 0, OffsetY: 4, Blur: 12, Spread: -2, Color: "#141517", Opacity: 0.16, Inset: false},
		{OffsetX: 0, OffsetY: 1, Blur: 3, Spread: 0, Color: "#000", Opacity: 1, Inset: true},
	})
	if err != nil {
		t.Fatalf("FormatShadow failed: %v", err)
	}
	wantVal := "0 4px 12px -2px rgba(20, 21, 23, 0.16), inset 0 1px 3px 0 #000000"
	if out.Value != wantVal {
		t.Errorf("Value = %q, want %q", out.Value, wantVal)
	}
	if !strings.HasPrefix(out.Declaration, "box-shadow:\n  ") {
		t.Errorf("unexpected Declaration:\n%s", out.Declaration)
	}

	// Error cases
	if _, err := FormatShadow(nil); err == nil {
		t.Error("empty layers accepted")
	}
	if _, err := FormatShadow([]ShadowLayer{{Blur: -1, Color: "#000000", Opacity: 0.5}}); err == nil {
		t.Error("negative blur accepted")
	}
	if _, err := FormatShadow([]ShadowLayer{{Color: "#zzzzzz", Opacity: 0.5}}); err == nil {
		t.Error("invalid hex accepted")
	}
	if _, err := FormatShadow([]ShadowLayer{{Color: "#000000", Opacity: 1.5}}); err == nil {
		t.Error("opacity > 1 accepted")
	}
}

func TestFormatAndReverseGradient(t *testing.T) {
	g := Gradient{
		Kind:  "linear",
		Angle: 135,
		Stops: []GradientStop{
			{Color: "#c84326", Position: 0},
			{Color: "#f59e0b", Position: 100},
		},
	}
	out, err := FormatGradient(g)
	if err != nil {
		t.Fatalf("FormatGradient failed: %v", err)
	}
	if out.Value != "linear-gradient(135deg, #c84326 0%, #f59e0b 100%)" {
		t.Errorf("Value = %q", out.Value)
	}
	if !strings.Contains(out.Declaration, "background-color: #c84326;") {
		t.Errorf("missing fallback color in:\n%s", out.Declaration)
	}

	rev := ReverseGradient(g)
	revOut, err := FormatGradient(rev)
	if err != nil {
		t.Fatal(err)
	}
	if revOut.Value != "linear-gradient(135deg, #f59e0b 0%, #c84326 100%)" {
		t.Errorf("reversed Value = %q", revOut.Value)
	}

	radial, err := FormatGradient(Gradient{Kind: "radial", Stops: g.Stops})
	if err != nil || !strings.HasPrefix(radial.Value, "radial-gradient(circle, ") {
		t.Errorf("radial = %+v, err=%v", radial, err)
	}
	conic, err := FormatGradient(Gradient{Kind: "conic", Angle: 90, Stops: g.Stops})
	if err != nil || !strings.HasPrefix(conic.Value, "conic-gradient(from 90deg, ") {
		t.Errorf("conic = %+v, err=%v", conic, err)
	}

	// Error cases
	if _, err := FormatGradient(Gradient{Kind: "mesh", Stops: g.Stops}); err == nil {
		t.Error("invalid kind accepted")
	}
	if _, err := FormatGradient(Gradient{Kind: "linear", Stops: g.Stops[:1]}); err == nil {
		t.Error("single stop accepted")
	}
	if _, err := FormatGradient(Gradient{Kind: "linear", Stops: []GradientStop{{Color: "#000000", Position: -5}, {Color: "#ffffff", Position: 100}}}); err == nil {
		t.Error("negative stop position accepted")
	}
}
