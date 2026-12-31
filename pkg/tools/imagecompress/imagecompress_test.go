package imagecompress

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestCompressAndResize(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 4), B: 180, A: 255})
		}
	}

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}

	res, err := Compress(pngBuf.Bytes(), Options{
		Format:   FormatJPEG,
		Quality:  75,
		MaxWidth: 60,
	})
	if err != nil {
		t.Fatalf("Compress to JPEG: %v", err)
	}
	if res.Format != FormatJPEG || res.Width != 60 || res.Height != 30 {
		t.Fatalf("unexpected JPEG result: %dx%d fmt=%s", res.Width, res.Height, res.Format)
	}
	if _, err := jpeg.Decode(bytes.NewReader(res.Data)); err != nil {
		t.Fatalf("decode compressed JPEG: %v", err)
	}

	resPNG, err := Compress(pngBuf.Bytes(), Options{
		Format:    FormatPNG,
		MaxHeight: 30,
	})
	if err != nil {
		t.Fatalf("Compress to PNG: %v", err)
	}
	if resPNG.Format != FormatPNG || resPNG.Width != 60 || resPNG.Height != 30 {
		t.Fatalf("unexpected PNG result: %dx%d fmt=%s", resPNG.Width, resPNG.Height, resPNG.Format)
	}
	if _, err := png.Decode(bytes.NewReader(resPNG.Data)); err != nil {
		t.Fatalf("decode compressed PNG: %v", err)
	}
}
