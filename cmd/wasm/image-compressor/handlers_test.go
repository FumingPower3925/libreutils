//go:build js && wasm

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"strings"
	"testing"

	"golang.org/x/image/tiff"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
)

func samplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 255 / max(w-1, 1)),
				G: uint8(y * 255 / max(h-1, 1)),
				B: 160,
				A: uint8(100 + (x+y)%156),
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompressAndDecodeHandlers(t *testing.T) {
	src := samplePNG(t, 64, 48)

	// Quantized PNG via compress handler.
	res, err := wasmrt.Invoke(handlers, "compress", src, "png", 60, 32, 0)
	if err != nil {
		t.Fatalf("compress png: %v", err)
	}
	if res.Get("format").String() != "png" || res.Get("mime").String() != "image/png" {
		t.Errorf("format/mime = %q / %q", res.Get("format").String(), res.Get("mime").String())
	}
	if res.Get("width").Int() != 32 || res.Get("height").Int() != 24 || res.Get("origWidth").Int() != 64 {
		t.Errorf("dimensions = %dx%d from %dx%d", res.Get("width").Int(), res.Get("height").Int(), res.Get("origWidth").Int(), res.Get("origHeight").Int())
	}
	if res.Get("colors").Int() <= 0 || res.Get("colors").Int() > imagecompress.PNGColorsForQuality(60) {
		t.Errorf("colors = %d", res.Get("colors").Int())
	}
	if _, err := png.Decode(bytes.NewReader(wasmrt.GoBytes(res.Get("data")))); err != nil {
		t.Fatalf("output png does not decode: %v", err)
	}

	// Animated GIF via compress handler.
	pal := color.Palette{color.NRGBA{A: 0}, color.NRGBA{R: 200, G: 50, B: 50, A: 255}, color.NRGBA{R: 50, G: 180, B: 60, A: 255}}
	f0 := image.NewPaletted(image.Rect(0, 0, 20, 20), pal)
	f1 := image.NewPaletted(image.Rect(0, 0, 20, 20), pal)
	for i := range f0.Pix {
		f0.Pix[i] = 1
		f1.Pix[i] = 1
	}
	f1.SetColorIndex(5, 5, 2)
	var gifBuf bytes.Buffer
	if err := gif.EncodeAll(&gifBuf, &gif.GIF{
		Image:  []*image.Paletted{f0, f1},
		Delay:  []int{10, 10},
		Config: image.Config{ColorModel: pal, Width: 20, Height: 20},
	}); err != nil {
		t.Fatal(err)
	}
	gifRes, err := wasmrt.Invoke(handlers, "compress", gifBuf.Bytes(), "gif", 75, 0, 0)
	if err != nil {
		t.Fatalf("compress gif: %v", err)
	}
	if gifRes.Get("frames").Int() != 2 || gifRes.Get("format").String() != "gif" {
		t.Errorf("gif frames=%d fmt=%q", gifRes.Get("frames").Int(), gifRes.Get("format").String())
	}

	// TIFF decode handler.
	var tiffBuf bytes.Buffer
	img, _ := png.Decode(bytes.NewReader(src))
	if err := tiff.Encode(&tiffBuf, img, nil); err != nil {
		t.Fatal(err)
	}
	dec, err := wasmrt.Invoke(handlers, "decode", tiffBuf.Bytes(), 32, 0)
	if err != nil {
		t.Fatalf("decode tiff: %v", err)
	}
	if dec.Get("format").String() != "tiff" || dec.Get("width").Int() != 32 || dec.Get("height").Int() != 24 {
		t.Errorf("decode tiff: %dx%d fmt=%q", dec.Get("width").Int(), dec.Get("height").Int(), dec.Get("format").String())
	}
	rgba := wasmrt.GoBytes(dec.Get("rgba"))
	if len(rgba) != 32*24*4 {
		t.Errorf("rgba len = %d, want %d", len(rgba), 32*24*4)
	}

	// encodeRGBA handler (browser-decoded AVIF/SVG path).
	encRes, err := wasmrt.Invoke(handlers, "encodeRGBA", rgba, 32, 24, "ico", 80, 32, 32)
	if err != nil {
		t.Fatalf("encodeRGBA ico: %v", err)
	}
	if encRes.Get("format").String() != "ico" || encRes.Get("mime").String() != "image/x-icon" || encRes.Get("width").Int() != 32 {
		t.Errorf("encodeRGBA ico: fmt=%q mime=%q w=%d", encRes.Get("format").String(), encRes.Get("mime").String(), encRes.Get("width").Int())
	}
}

func TestHandlerErrors(t *testing.T) {
	if _, err := wasmrt.Invoke(handlers, "compress", []byte("not an image"), "png", 80, 0, 0); err == nil ||
		!strings.Contains(err.Error(), imagecompress.ErrUnsupportedFormat.Error()) {
		t.Errorf("bad input err = %v", err)
	}
	if _, err := wasmrt.Invoke(handlers, "decode", []byte("not an image"), 0, 0); err == nil {
		t.Error("decode accepted garbage")
	}
	if _, err := wasmrt.Invoke(handlers, "encodeRGBA", []byte{1, 2, 3}, 2, 2, "png", 80, 0, 0); err == nil {
		t.Error("encodeRGBA accepted mismatched buffer length")
	}
	if _, err := wasmrt.Invoke(handlers, "compress"); err == nil {
		t.Error("compress accepted missing arguments")
	}
}
