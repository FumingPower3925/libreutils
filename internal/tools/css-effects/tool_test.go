package csseffects

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/csseffects"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	req := struct {
		Shadows   [][]csseffects.ShadowLayer `json:"shadows"`
		Gradients []csseffects.Gradient      `json:"gradients"`
		Reverses  []csseffects.Gradient      `json:"reverses"`
	}{
		Shadows: [][]csseffects.ShadowLayer{
			{{OffsetX: 0, OffsetY: 4, Blur: 12, Spread: -2, Color: "#141517", Opacity: 0.16, Inset: false}},
			{
				{OffsetX: 0, OffsetY: 2, Blur: 6, Spread: 0, Color: "#141517", Opacity: 0.08, Inset: false},
				{OffsetX: 0, OffsetY: 1, Blur: 3, Spread: 0, Color: "#000", Opacity: 1, Inset: true},
			},
			{},
			{{OffsetX: 0, OffsetY: 0, Blur: -2, Spread: 0, Color: "#000000", Opacity: 0.5}},
			{{OffsetX: 0, OffsetY: 0, Blur: 4, Spread: 0, Color: "#gggggg", Opacity: 0.5}},
			{{OffsetX: 0, OffsetY: 0, Blur: 4, Spread: 0, Color: "#000000", Opacity: 1.5}},
		},
		Gradients: []csseffects.Gradient{
			{
				Kind:  "linear",
				Angle: 135,
				Stops: []csseffects.GradientStop{{Color: "#c84326", Position: 0}, {Color: "#f8d57e", Position: 100}},
			},
			{
				Kind:  "radial",
				Angle: 0,
				Stops: []csseffects.GradientStop{{Color: "#fff", Position: 0}, {Color: "#dcdad2", Position: 100}},
			},
			{
				Kind:  "conic",
				Angle: 90,
				Stops: []csseffects.GradientStop{{Color: "#c84326", Position: 0}, {Color: "#1d5fa7", Position: 50}, {Color: "#c84326", Position: 100}},
			},
			{
				Kind:  "mesh",
				Angle: 0,
				Stops: []csseffects.GradientStop{{Color: "#000000", Position: 0}, {Color: "#ffffff", Position: 100}},
			},
			{
				Kind:  "linear",
				Angle: 45,
				Stops: []csseffects.GradientStop{{Color: "#000000", Position: 0}},
			},
			{
				Kind:  "linear",
				Angle: 45,
				Stops: []csseffects.GradientStop{{Color: "#000000", Position: 110}, {Color: "#ffffff", Position: 100}},
			},
		},
		Reverses: []csseffects.Gradient{
			{
				Kind:  "linear",
				Angle: 120,
				Stops: []csseffects.GradientStop{
					{Color: "#c84326", Position: 10},
					{Color: "#1d5fa7", Position: 80},
				},
			},
		},
	}

	var got struct {
		Shadows []struct {
			Value *csseffects.CSSOutput `json:"value"`
			Error string                `json:"error"`
		} `json:"shadows"`
		Gradients []struct {
			Value *csseffects.CSSOutput `json:"value"`
			Error string                `json:"error"`
		} `json:"gradients"`
		Reverses []csseffects.Gradient `json:"reverses"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	for i, layers := range req.Shadows {
		want, err := csseffects.FormatShadow(layers)
		res := got.Shadows[i]
		if err != nil {
			if res.Error != err.Error() {
				t.Errorf("Shadow(%d) err = %q, want %q", i, res.Error, err.Error())
			}
			continue
		}
		if res.Value == nil || !jsonEqual(*res.Value, want) {
			t.Errorf("Shadow(%d) mismatch:\n  JS: %+v (%q)\n  Go: %+v", i, res.Value, res.Error, want)
		}
	}

	for i, g := range req.Gradients {
		want, err := csseffects.FormatGradient(g)
		res := got.Gradients[i]
		if err != nil {
			if res.Error != err.Error() {
				t.Errorf("Gradient(%d) err = %q, want %q", i, res.Error, err.Error())
			}
			continue
		}
		if res.Value == nil || !jsonEqual(*res.Value, want) {
			t.Errorf("Gradient(%d) mismatch:\n  JS: %+v (%q)\n  Go: %+v", i, res.Value, res.Error, want)
		}
	}

	for i, g := range req.Reverses {
		want := csseffects.ReverseGradient(g)
		if !jsonEqual(got.Reverses[i], want) {
			t.Errorf("Reverse(%d) mismatch:\n  JS: %+v\n  Go: %+v", i, got.Reverses[i], want)
		}
	}
}

func jsonEqual(a, b any) bool {
	l, _ := json.Marshal(a)
	r, _ := json.Marshal(b)
	return bytes.Equal(l, r)
}
