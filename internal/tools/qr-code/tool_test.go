package qrcode

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	engine "github.com/FumingPower3925/libreutils/pkg/tools/qrcode"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

type qrCase struct {
	Text  string       `json:"text"`
	Level engine.Level `json:"level"`
}

type qrOut struct {
	Version int    `json:"version"`
	Size    int    `json:"size"`
	Level   string `json:"level"`
	Mask    int    `json:"mask"`
	Modules []bool `json:"modules"`
	Decoded string `json:"decoded"`
	SVGPath string `json:"svgPath"`
}

func TestScriptMatchesEngine(t *testing.T) {
	cases := []qrCase{
		{Text: "https://libreutils.org", Level: engine.LevelM},
		{Text: "Hello, world!", Level: engine.LevelL},
		{Text: "Grüße, 世界! Café", Level: engine.LevelQ},
		{Text: "WIFI:T:WPA;S:MyNet;P:s3cr3t;;", Level: engine.LevelH},
		{Text: strings.Repeat("LibreUtils QR parity test 1234567890 ", 8), Level: engine.LevelM},
		{Text: strings.Repeat("ABCDEF0123456789", 40), Level: engine.LevelQ},
	}

	var got struct {
		Results []qrOut `json:"results"`
		WiFi    string  `json:"wifi"`
		VCard   string  `json:"vcard"`
		Email   string  `json:"email"`
		RGBATxt string  `json:"rgbaDecoded"`
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &got)

	if len(got.Results) != len(cases) {
		t.Fatalf("got %d results, want %d", len(got.Results), len(cases))
	}
	for i, c := range cases {
		code, err := engine.Encode(c.Text, c.Level)
		if err != nil {
			t.Fatal(err)
		}
		want := qrOut{
			Version: code.Version,
			Size:    code.Size,
			Level:   string(code.Level),
			Mask:    code.Mask,
			Modules: code.Modules,
			Decoded: c.Text,
			SVGPath: code.ToSVGPath(4),
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(got.Results[i])
		if !reflect.DeepEqual(wantJSON, gotJSON) {
			t.Errorf("case %d (%q, %s) Go/JS mismatch:\n  want v=%d mask=%d\n   got v=%d mask=%d",
				i, c.Text, c.Level, want.Version, want.Mask, got.Results[i].Version, got.Results[i].Mask)
		}
	}

	wantWiFi, _ := engine.FormatWiFi("Home;5G", "p:a\\s,s", "WPA", true)
	if got.WiFi != wantWiFi {
		t.Errorf("WiFi mismatch: got %q, want %q", got.WiFi, wantWiFi)
	}
	wantVC, _ := engine.FormatVCard(engine.Contact{Name: "Ada", Org: "Lab", Phone: "+1", Email: "a@b.c", URL: "https://b.c"})
	if got.VCard != wantVC {
		t.Errorf("vCard mismatch: got %q, want %q", got.VCard, wantVC)
	}
	wantEm, _ := engine.FormatEmail("a@b.c", "Hi there!", "Line 1\nLine 2")
	if got.Email != wantEm {
		t.Errorf("Email mismatch: got %q, want %q", got.Email, wantEm)
	}
	if got.RGBATxt != "https://libreutils.org" {
		t.Errorf("JS decodeRGBA round-trip = %q, want %q", got.RGBATxt, "https://libreutils.org")
	}
}
