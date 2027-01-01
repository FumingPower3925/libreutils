package favicon

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"
)

func makePNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBuildMultiSizeICO(t *testing.T) {
	frames := []ICOFrame{
		{Width: 16, Height: 16, PNG: makePNG(t, 16, 16, color.RGBA{200, 67, 38, 255})},
		{Width: 32, Height: 32, PNG: makePNG(t, 32, 32, color.RGBA{200, 67, 38, 255})},
		{Width: 48, Height: 48, PNG: makePNG(t, 48, 48, color.RGBA{200, 67, 38, 255})},
	}
	ico, err := BuildICO(frames)
	if err != nil {
		t.Fatalf("BuildICO failed: %v", err)
	}
	if binary.LittleEndian.Uint16(ico[0:2]) != 0 || binary.LittleEndian.Uint16(ico[2:4]) != 1 || binary.LittleEndian.Uint16(ico[4:6]) != 3 {
		t.Fatalf("unexpected ICO header: %x", ico[:6])
	}
	for i, wantSide := range []int{16, 32, 48} {
		off := icoHeaderSize + i*icoEntrySize
		if int(ico[off]) != wantSide || int(ico[off+1]) != wantSide {
			t.Errorf("entry %d dims = %dx%d, want %dx%d", i, ico[off], ico[off+1], wantSide, wantSide)
		}
		size := binary.LittleEndian.Uint32(ico[off+8 : off+12])
		imgOff := binary.LittleEndian.Uint32(ico[off+12 : off+16])
		payload := ico[imgOff : imgOff+size]
		cfg, err := png.DecodeConfig(bytes.NewReader(payload))
		if err != nil || cfg.Width != wantSide || cfg.Height != wantSide {
			t.Errorf("entry %d PNG decode failed: %+v, %v", i, cfg, err)
		}
	}

	// Error paths
	if _, err := BuildICO(nil); err == nil {
		t.Error("expected error on empty frames")
	}
	if _, err := BuildICO([]ICOFrame{{Width: 16, Height: 16, PNG: []byte("not png")}}); err == nil {
		t.Error("expected error on invalid PNG frame")
	}
	if _, err := BuildICO([]ICOFrame{{Width: 0, Height: 16, PNG: frames[0].PNG}}); err == nil {
		t.Error("expected error on zero dimension")
	}
}

func TestBuildZipReadableByStdlib(t *testing.T) {
	p16 := makePNG(t, 16, 16, color.RGBA{10, 20, 30, 255})
	manifest, err := BuildManifest(ManifestOptions{
		Name:            "LibreUtils",
		ShortName:       "LU",
		ThemeColor:      "#c84326",
		BackgroundColor: "#ffffff",
		PathPrefix:      "/",
	})
	if err != nil {
		t.Fatal(err)
	}
	entries := []ZipEntry{
		{Name: "favicon-16x16.png", Data: p16},
		{Name: "site.webmanifest", Data: []byte(manifest)},
	}
	archive, err := BuildZip(entries)
	if err != nil {
		t.Fatalf("BuildZip failed: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("stdlib archive/zip failed to open archive: %v", err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("expected 2 files in zip, got %d", len(zr.File))
	}
	for i, f := range zr.File {
		if f.Name != entries[i].Name {
			t.Errorf("file %d name = %q, want %q", i, f.Name, entries[i].Name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, entries[i].Data) {
			t.Errorf("file %q data mismatch", f.Name)
		}
	}
}

func TestManifestAndHTMLTagsAndMonogram(t *testing.T) {
	raw, err := BuildManifest(ManifestOptions{
		Name:            "Design Kit",
		ShortName:       "Kit",
		ThemeColor:      "#123456",
		BackgroundColor: "#abcdef",
		PathPrefix:      "assets/icons",
	})
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if parsed["name"] != "Design Kit" || parsed["theme_color"] != "#123456" {
		t.Errorf("unexpected manifest fields: %+v", parsed)
	}
	tags := HTMLTags("assets/icons", "#123456")
	for _, want := range []string{
		`href="/assets/icons/favicon.ico"`,
		`href="/assets/icons/apple-touch-icon.png"`,
		`href="/assets/icons/site.webmanifest"`,
		`content="#123456"`,
	} {
		if !strings.Contains(tags, want) {
			t.Errorf("HTMLTags missing %s:\n%s", want, tags)
		}
	}

	if err := ValidateMonogram(MonogramOptions{Text: "LU", Shape: "rounded", Background: "#c84326", Foreground: "#ffffff"}); err != nil {
		t.Errorf("valid monogram rejected: %v", err)
	}
	if err := ValidateMonogram(MonogramOptions{Text: "", Shape: "rounded", Background: "#c84326", Foreground: "#ffffff"}); err == nil {
		t.Error("empty monogram accepted")
	}
	if err := ValidateMonogram(MonogramOptions{Text: "ABCDE", Shape: "rounded", Background: "#c84326", Foreground: "#ffffff"}); err == nil {
		t.Error("too-long monogram accepted")
	}
}
