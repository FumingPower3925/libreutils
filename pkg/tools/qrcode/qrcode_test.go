package qrcode

import (
	"strings"
	"testing"
)

func TestEncodeAndDecodeMatrixVersions(t *testing.T) {
	payloads := []struct {
		name  string
		text  string
		level Level
	}{
		{"v1-short", "https://libreutils.org", LevelM},
		{"v1-L", "Hello, world!", LevelL},
		{"v1-Q", "QR Test 123", LevelQ},
		{"v1-H", "High ECC", LevelH},
		{"utf8-multibyte", "Grüße, 世界! Café — Δx", LevelM},
		{"v7-plus", strings.Repeat("LibreUtils offline privacy QR test! ", 10), LevelM},
		{"v15-plus", strings.Repeat("0123456789abcdef", 45), LevelQ},
		{"v20-plus", strings.Repeat("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", 35), LevelH},
	}

	for _, tc := range payloads {
		t.Run(tc.name, func(t *testing.T) {
			code, err := Encode(tc.text, tc.level)
			if err != nil {
				t.Fatalf("Encode failed: %v", err)
			}
			res, err := DecodeMatrix(code.Modules, code.Size)
			if err != nil {
				t.Fatalf("DecodeMatrix failed (v=%d, mask=%d): %v", code.Version, code.Mask, err)
			}
			if res.Text != tc.text {
				t.Errorf("decoded %q, want %q", res.Text, tc.text)
			}
			if res.Version != code.Version || res.Level != code.Level || res.Mask != code.Mask {
				t.Errorf("meta got (v=%d, ec=%s, m=%d), want (v=%d, ec=%s, m=%d)",
					res.Version, res.Level, res.Mask, code.Version, code.Level, code.Mask)
			}
		})
	}
}

func TestReedSolomonErrorCorrection(t *testing.T) {
	// Encode at level H (up to 30% recovery) and flip several data modules.
	code, err := Encode("Error correction verification", LevelH)
	if err != nil {
		t.Fatal(err)
	}
	corrupted := make([]bool, len(code.Modules))
	copy(corrupted, code.Modules)
	// Flip 10 modules in the lower-right data area.
	for i := range 10 {
		x := code.Size - 1 - (i % 4)
		y := code.Size - 1 - (i / 4)
		corrupted[y*code.Size+x] = !corrupted[y*code.Size+x]
	}
	res, err := DecodeMatrix(corrupted, code.Size)
	if err != nil {
		t.Fatalf("DecodeMatrix failed on corrupted QR: %v", err)
	}
	if res.Text != "Error correction verification" {
		t.Errorf("got %q", res.Text)
	}
}

func TestDecodeRGBARoundTripAndInverted(t *testing.T) {
	text := "WIFI:T:WPA;S:LibreNet;P:s3cr3t\\;pass;;"
	code, err := Encode(text, LevelM)
	if err != nil {
		t.Fatal(err)
	}

	// Normal dark on light.
	rgba, w, h := code.RenderRGBA(6, 4, [4]byte{20, 21, 23, 255}, [4]byte{255, 255, 255, 255})
	res, err := DecodeRGBA(rgba, w, h)
	if err != nil {
		t.Fatalf("DecodeRGBA normal failed: %v", err)
	}
	if res.Text != text {
		t.Errorf("got %q, want %q", res.Text, text)
	}

	// Inverted light on dark.
	inv, w2, h2 := code.RenderRGBA(5, 4, [4]byte{245, 245, 245, 255}, [4]byte{18, 18, 20, 255})
	res2, err := DecodeRGBA(inv, w2, h2)
	if err != nil {
		t.Fatalf("DecodeRGBA inverted failed: %v", err)
	}
	if res2.Text != text {
		t.Errorf("inverted got %q, want %q", res2.Text, text)
	}

	// Non-QR blank image should fail cleanly.
	blank := make([]byte, 128*128*4)
	for i := range blank {
		blank[i] = 200
	}
	if _, err := DecodeRGBA(blank, 128, 128); err == nil {
		t.Error("expected error decoding blank non-QR image")
	}
}

func TestEncodeErrorsAndPresets(t *testing.T) {
	if _, err := Encode("", LevelM); err == nil {
		t.Error("expected error for empty payload")
	}
	if _, err := Encode(strings.Repeat("A", 3000), LevelL); err == nil {
		t.Error("expected error for oversized payload")
	}

	wifi, err := FormatWiFi("My;Net", "p:a\\s,s", "WPA", true)
	if err != nil {
		t.Fatal(err)
	}
	if wifi != `WIFI:T:WPA;S:My\;Net;P:p\:a\\s\,s;H:true;;` {
		t.Errorf("wifi = %q", wifi)
	}

	vcard, err := FormatVCard(Contact{Name: "Ada Lovelace", Org: "Analytical", Phone: "+1-555-0100", Email: "ada@example.org", URL: "https://example.org"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(vcard, "BEGIN:VCARD\nVERSION:3.0\nFN:Ada Lovelace") || !strings.HasSuffix(vcard, "END:VCARD") {
		t.Errorf("vcard = %q", vcard)
	}

	email, err := FormatEmail("hello@example.org", "Hi there!", "Line 1\nLine 2")
	if err != nil {
		t.Fatal(err)
	}
	if email != "mailto:hello@example.org?subject=Hi%20there!&body=Line%201%0ALine%202" {
		t.Errorf("email = %q", email)
	}

	code, err := Encode("svg-check", LevelL)
	if err != nil {
		t.Fatal(err)
	}
	svg := code.ToSVG(4, "#141517", "#ffffff")
	if !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, `viewBox="0 0 29 29"`) {
		t.Errorf("unexpected svg: %s", svg)
	}
}

func FuzzDecodeMatrix(f *testing.F) {
	code, _ := Encode("seed", LevelM)
	raw := make([]byte, len(code.Modules))
	for i, b := range code.Modules {
		if b {
			raw[i] = 1
		}
	}
	f.Add(raw, code.Size)
	f.Fuzz(func(t *testing.T, data []byte, dim int) {
		if dim < 21 || dim > 177 || (dim-17)%4 != 0 || len(data) < dim*dim {
			return
		}
		mods := make([]bool, dim*dim)
		for i := range mods {
			mods[i] = data[i]&1 != 0
		}
		_, _ = DecodeMatrix(mods, dim)
	})
}
