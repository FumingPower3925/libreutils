package imgconv

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"
)

func TestSniffFormat(t *testing.T) {
	avifSample := make([]byte, 24)
	binary.BigEndian.PutUint32(avifSample[0:4], 24)
	copy(avifSample[4:8], "ftyp")
	copy(avifSample[8:12], "mif1")
	copy(avifSample[16:20], "avif")

	bmpSample := make([]byte, 54)
	bmpSample[0], bmpSample[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(bmpSample[14:18], 40)

	icoSample := make([]byte, 22)
	icoSample[2] = 1
	icoSample[4] = 1

	cases := []struct {
		name string
		data []byte
		want Format
	}{
		{"empty", nil, FormatUnknown},
		{"text", []byte("hello world"), FormatUnknown},
		{"png", append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, make([]byte, 16)...), FormatPNG},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}, FormatJPEG},
		{"webp", []byte("RIFF\x24\x00\x00\x00WEBPVP8 "), FormatWebP},
		{"avif", avifSample, FormatAVIF},
		{"gif87", []byte("GIF87a\x01\x00\x01\x00"), FormatGIF},
		{"gif89", []byte("GIF89a\x01\x00\x01\x00"), FormatGIF},
		{"bmp", bmpSample, FormatBMP},
		{"ico", icoSample, FormatICO},
		{"svg-direct", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"></svg>`), FormatSVG},
		{"svg-xml-bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte("<?xml version=\"1.0\"?>\n<svg width=\"8\" height=\"8\"/>")...), FormatSVG},
		{"html-not-svg", []byte("<html><body>hello</body></html>"), FormatUnknown},
		{"binary-nul", []byte("<svg\x00bad>"), FormatUnknown},
	}

	for _, tc := range cases {
		if got := SniffFormat(tc.data); got != tc.want {
			t.Errorf("SniffFormat(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestParseHexColor(t *testing.T) {
	c, err := ParseHexColor(" #C84326 ")
	if err != nil {
		t.Fatal(err)
	}
	if c != (RGBA{200, 67, 38, 255}) {
		t.Fatalf("got %+v, want {200 67 38 255}", c)
	}
	if got := FormatHexColor(c); got != "#c84326" {
		t.Errorf("FormatHexColor = %q, want #c84326", got)
	}
	for _, bad := range []string{"", "#fff", "ffffff", "#12345g", "#1234567"} {
		if _, err := ParseHexColor(bad); err == nil {
			t.Errorf("ParseHexColor(%q) expected error", bad)
		}
	}
}

func TestCalculateResize(t *testing.T) {
	cases := []struct {
		name         string
		srcW, srcH   int
		opts         ResizeOptions
		wantW, wantH int
		wantErr      bool
	}{
		{"none", 800, 600, ResizeOptions{Mode: "none"}, 800, 600, false},
		{"fit-down", 1000, 500, ResizeOptions{Mode: "fit", Width: 400, Height: 400}, 400, 200, false},
		{"fit-no-upscale", 200, 100, ResizeOptions{Mode: "fit", Width: 800, Height: 800}, 200, 100, false},
		{"contain-upscale", 200, 100, ResizeOptions{Mode: "contain", Width: 800, Height: 800}, 800, 400, false},
		{"exact-lock-w", 1200, 800, ResizeOptions{Mode: "exact", Width: 300, LockAspect: true}, 300, 200, false},
		{"exact-lock-h", 1200, 800, ResizeOptions{Mode: "exact", Height: 200, LockAspect: true}, 300, 200, false},
		{"exact-free", 1200, 800, ResizeOptions{Mode: "exact", Width: 500, Height: 500, LockAspect: false}, 500, 500, false},
		{"bad-zero-src", 0, 100, ResizeOptions{Mode: "none"}, 0, 0, true},
		{"bad-neg", 100, 100, ResizeOptions{Mode: "fit", Width: -10}, 0, 0, true},
		{"bad-oversized", 100, 100, ResizeOptions{Mode: "exact", Width: MaxDimension + 1}, 0, 0, true},
		{"bad-exact-empty", 100, 100, ResizeOptions{Mode: "exact"}, 0, 0, true},
		{"bad-megapixels", 10000, 10000, ResizeOptions{Mode: "none"}, 0, 0, true},
	}

	for _, tc := range cases {
		w, h, err := CalculateResize(tc.srcW, tc.srcH, tc.opts)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: expected error, got %dx%d", tc.name, w, h)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error: %v", tc.name, err)
			continue
		}
		if w != tc.wantW || h != tc.wantH {
			t.Errorf("%s: got %dx%d, want %dx%d", tc.name, w, h, tc.wantW, tc.wantH)
		}
	}
}

func TestBMPRoundTrip24And32(t *testing.T) {
	// 3x2 image with opaque, semi-transparent, and fully transparent pixels.
	w, h := 3, 2
	rgba := []byte{
		255, 0, 0, 255, 0, 255, 0, 128, 0, 0, 255, 0,
		10, 20, 30, 255, 40, 50, 60, 200, 70, 80, 90, 255,
	}
	matte := RGBA{255, 255, 255, 255}

	bmp32, err := EncodeBMP(w, h, rgba, 32, matte)
	if err != nil {
		t.Fatal(err)
	}
	if SniffFormat(bmp32) != FormatBMP {
		t.Fatalf("SniffFormat(bmp32) = %q, want bmp", SniffFormat(bmp32))
	}
	dec32, err := DecodeBMP(bmp32)
	if err != nil {
		t.Fatal(err)
	}
	if dec32.Width != w || dec32.Height != h || dec32.BitsPerPixel != 32 || !bytes.Equal(dec32.RGBA, rgba) {
		t.Fatalf("32-bit BMP round-trip mismatch: got %+v", dec32)
	}

	bmp24, err := EncodeBMP(w, h, rgba, 24, matte)
	if err != nil {
		t.Fatal(err)
	}
	dec24, err := DecodeBMP(bmp24)
	if err != nil {
		t.Fatal(err)
	}
	if dec24.Width != w || dec24.Height != h || dec24.BitsPerPixel != 24 {
		t.Fatalf("24-bit BMP metadata mismatch: %+v", dec24)
	}
	// Pixel (2, 0) had alpha 0 -> must match matte (255,255,255,255).
	p2 := dec24.RGBA[2*4 : 3*4]
	if !bytes.Equal(p2, []byte{255, 255, 255, 255}) {
		t.Errorf("transparent pixel on white matte = %v, want [255 255 255 255]", p2)
	}
	// Pixel (0, 0) had opaque red -> must remain (255,0,0,255).
	if !bytes.Equal(dec24.RGBA[0:4], []byte{255, 0, 0, 255}) {
		t.Errorf("opaque pixel = %v, want [255 0 0 255]", dec24.RGBA[0:4])
	}

	// Corrupt/truncated BMP must fail cleanly.
	if _, err := DecodeBMP(bmp24[:30]); err == nil {
		t.Error("expected error for truncated BMP")
	}
}

func makeSamplePNG(t *testing.T, side int, c color.RGBA) []byte {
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

func TestBuildICOAndZip(t *testing.T) {
	p16 := makeSamplePNG(t, 16, color.RGBA{200, 67, 38, 255})
	p32 := makeSamplePNG(t, 32, color.RGBA{20, 120, 200, 255})
	p256 := makeSamplePNG(t, 256, color.RGBA{30, 140, 60, 255})

	ico, err := BuildICO([]ICOFrame{
		{Width: 16, Height: 16, PNG: p16},
		{Width: 32, Height: 32, PNG: p32},
		{Width: 256, Height: 256, PNG: p256},
	})
	if err != nil {
		t.Fatal(err)
	}
	if SniffFormat(ico) != FormatICO {
		t.Fatalf("SniffFormat(ico) = %q, want ico", SniffFormat(ico))
	}
	// Third entry encodes 256 as 0.
	if ico[6+2*16] != 0 || ico[6+2*16+1] != 0 {
		t.Errorf("256px ICO entry should encode 0x0, got %dx%d", ico[6+2*16], ico[6+2*16+1])
	}

	// Test both Store and Deflate ZIP modes against archive/zip.
	repeating := bytes.Repeat([]byte("BMP-REPEAT-DATA-"), 200)
	entries := []ZipEntry{
		{Name: "icon.ico", Data: ico},
		{Name: "raw.bmp", Data: repeating},
	}
	for _, method := range []ZipMethod{ZipStore, ZipDeflate} {
		zdata, err := BuildZip(entries, method)
		if err != nil {
			t.Fatalf("BuildZip(%d): %v", method, err)
		}
		zr, err := zip.NewReader(bytes.NewReader(zdata), int64(len(zdata)))
		if err != nil {
			t.Fatalf("zip.NewReader(%d): %v", method, err)
		}
		if len(zr.File) != 2 {
			t.Fatalf("zip(%d) file count = %d, want 2", method, len(zr.File))
		}
		for i, f := range zr.File {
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
				t.Errorf("zip(%d) entry %q content mismatch", method, f.Name)
			}
		}
	}
}

func TestOutputFilename(t *testing.T) {
	if got := OutputFilename("photo.PNG", FormatJPEG); got != "photo.jpg" {
		t.Errorf("got %q, want photo.jpg", got)
	}
	if got := OutputFilename("dir/nested/logo.svg", FormatICO); got != "logo.ico" {
		t.Errorf("got %q, want logo.ico", got)
	}
	if got := OutputFilename("", FormatWebP); got != "image.webp" {
		t.Errorf("got %q, want image.webp", got)
	}
}
