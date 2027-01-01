package favicongenerator

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/favicon"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func makePNG(t *testing.T, side int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestScriptMatchesEngine(t *testing.T) {
	p16 := makePNG(t, 16, color.RGBA{200, 67, 38, 255})
	p32 := makePNG(t, 32, color.RGBA{200, 67, 38, 255})
	p48 := makePNG(t, 48, color.RGBA{200, 67, 38, 255})

	frames := []favicon.ICOFrame{
		{Width: 16, Height: 16, PNG: p16},
		{Width: 32, Height: 32, PNG: p32},
		{Width: 48, Height: 48, PNG: p48},
	}
	wantICO, err := favicon.BuildICO(frames)
	if err != nil {
		t.Fatal(err)
	}

	manifestStr, err := favicon.BuildManifest(favicon.ManifestOptions{
		Name: "LibreUtils", ShortName: "LU", ThemeColor: "#c84326", BackgroundColor: "#ffffff", PathPrefix: "/",
	})
	if err != nil {
		t.Fatal(err)
	}
	zipEntries := []favicon.ZipEntry{
		{Name: "favicon.ico", Data: wantICO},
		{Name: "favicon-16x16.png", Data: p16},
		{Name: "site.webmanifest", Data: []byte(manifestStr)},
	}
	wantZip, err := favicon.BuildZip(zipEntries)
	if err != nil {
		t.Fatal(err)
	}

	type b64Frame struct {
		Width  int    `json:"width"`
		Height int    `json:"height"`
		PNG    string `json:"png"`
	}
	type b64Entry struct {
		Name string `json:"name"`
		Data string `json:"data"`
	}
	type tagCase struct {
		Prefix string `json:"prefix"`
		Theme  string `json:"theme"`
	}

	req := struct {
		ICOFrames  []b64Frame                `json:"icoFrames"`
		ZipEntries []b64Entry                `json:"zipEntries"`
		Manifests  []favicon.ManifestOptions `json:"manifests"`
		Tags       []tagCase                 `json:"tags"`
		Monograms  []favicon.MonogramOptions `json:"monograms"`
	}{
		ICOFrames: []b64Frame{
			{16, 16, base64.StdEncoding.EncodeToString(p16)},
			{32, 32, base64.StdEncoding.EncodeToString(p32)},
			{48, 48, base64.StdEncoding.EncodeToString(p48)},
		},
		ZipEntries: []b64Entry{
			{"favicon.ico", base64.StdEncoding.EncodeToString(wantICO)},
			{"favicon-16x16.png", base64.StdEncoding.EncodeToString(p16)},
			{"site.webmanifest", base64.StdEncoding.EncodeToString([]byte(manifestStr))},
		},
		Manifests: []favicon.ManifestOptions{
			{Name: "LibreUtils", ShortName: "LU", ThemeColor: "#c84326", BackgroundColor: "#ffffff", PathPrefix: "/"},
			{Name: "Docs", ShortName: "", ThemeColor: "#123456", BackgroundColor: "#abcdef", PathPrefix: "static/icons"},
			{Name: "Bad", ThemeColor: "#xyz", BackgroundColor: "#ffffff"},
		},
		Tags: []tagCase{
			{"/", "#c84326"},
			{"assets/fav", "#123456"},
			{"", "invalid"},
		},
		Monograms: []favicon.MonogramOptions{
			{Text: "LU", Shape: "rounded", Background: "#c84326", Foreground: "#ffffff"},
			{Text: "", Shape: "circle", Background: "#000000", Foreground: "#ffffff"},
			{Text: "12345", Shape: "square", Background: "#000000", Foreground: "#ffffff"},
			{Text: "A", Shape: "triangle", Background: "#000000", Foreground: "#ffffff"},
		},
	}

	var got struct {
		ICO struct {
			Value string `json:"value"`
			Error string `json:"error"`
		} `json:"ico"`
		Zip struct {
			Value string `json:"value"`
			Error string `json:"error"`
		} `json:"zip"`
		Manifests []struct {
			Value string `json:"value"`
			Error string `json:"error"`
		} `json:"manifests"`
		Tags      []string `json:"tags"`
		Monograms []struct {
			Value bool   `json:"value"`
			Error string `json:"error"`
		} `json:"monograms"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	gotICO, err := base64.StdEncoding.DecodeString(got.ICO.Value)
	if err != nil || !bytes.Equal(gotICO, wantICO) {
		t.Fatalf("ICO bytes mismatch: err=%v jsLen=%d goLen=%d", err, len(gotICO), len(wantICO))
	}
	gotZip, err := base64.StdEncoding.DecodeString(got.Zip.Value)
	if err != nil || !bytes.Equal(gotZip, wantZip) {
		t.Fatalf("ZIP bytes mismatch: err=%v jsLen=%d goLen=%d", err, len(gotZip), len(wantZip))
	}

	for i, m := range req.Manifests {
		want, err := favicon.BuildManifest(m)
		if err != nil {
			if got.Manifests[i].Error != err.Error() {
				t.Errorf("Manifest(%d) err = %q, want %q", i, got.Manifests[i].Error, err.Error())
			}
			continue
		}
		if got.Manifests[i].Value != want {
			t.Errorf("Manifest(%d) mismatch:\nJS:\n%s\nGo:\n%s", i, got.Manifests[i].Value, want)
		}
	}
	for i, tc := range req.Tags {
		want := favicon.HTMLTags(tc.Prefix, tc.Theme)
		if got.Tags[i] != want {
			t.Errorf("HTMLTags(%d) mismatch:\nJS:\n%s\nGo:\n%s", i, got.Tags[i], want)
		}
	}
	for i, m := range req.Monograms {
		err := favicon.ValidateMonogram(m)
		if err != nil {
			if got.Monograms[i].Error != err.Error() {
				t.Errorf("ValidateMonogram(%d) err = %q, want %q", i, got.Monograms[i].Error, err.Error())
			}
		} else if !got.Monograms[i].Value {
			t.Errorf("ValidateMonogram(%d) failed in JS: %q", i, got.Monograms[i].Error)
		}
	}
}
