package imagecompress

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func encodePNG(t testing.TB, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

func encodeJPEG(t testing.TB, img image.Image, quality int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatalf("jpeg encode: %v", err)
	}
	return buf.Bytes()
}

func gradient(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 255 / max(w-1, 1)), G: uint8(y * 255 / max(h-1, 1)), B: 180, A: 255})
		}
	}
	return img
}

func decodePNG(t testing.TB, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	return img
}

func nrgbaAt(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

func TestCompressAndResize(t *testing.T) {
	src := encodePNG(t, gradient(120, 60))

	res, err := Compress(src, Options{Format: FormatJPEG, Quality: 75, MaxWidth: 60})
	if err != nil {
		t.Fatalf("Compress to JPEG: %v", err)
	}
	if res.Format != FormatJPEG || res.Width != 60 || res.Height != 30 || res.OrigWidth != 120 || res.OrigHeight != 60 {
		t.Fatalf("unexpected JPEG result: %+v", *res)
	}
	if res.OriginalSize != len(src) || res.OutputSize != len(res.Data) {
		t.Fatalf("sizes not reported correctly: %d/%d vs %d/%d", res.OriginalSize, res.OutputSize, len(src), len(res.Data))
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(res.Data))
	if err != nil || cfg.Width != 60 || cfg.Height != 30 {
		t.Fatalf("output JPEG config = %+v, %v", cfg, err)
	}

	resPNG, err := Compress(src, Options{Format: FormatPNG, MaxHeight: 30})
	if err != nil {
		t.Fatalf("Compress to PNG: %v", err)
	}
	if resPNG.Format != FormatPNG || resPNG.Width != 60 || resPNG.Height != 30 {
		t.Fatalf("unexpected PNG result: %dx%d fmt=%s", resPNG.Width, resPNG.Height, resPNG.Format)
	}
	if b := decodePNG(t, resPNG.Data).Bounds(); b.Dx() != 60 || b.Dy() != 30 {
		t.Fatalf("output PNG bounds = %v", b)
	}
}

func TestAutoFormatAndQuality(t *testing.T) {
	img := gradient(64, 64)
	pngIn, jpegIn := encodePNG(t, img), encodeJPEG(t, img, 95)

	for _, format := range []Format{"", FormatAuto} {
		if res, err := Compress(pngIn, Options{Format: format}); err != nil || res.Format != FormatPNG {
			t.Errorf("PNG in with format %q: %+v, %v", format, res, err)
		}
		if res, err := Compress(jpegIn, Options{Format: format}); err != nil || res.Format != FormatJPEG {
			t.Errorf("JPEG in with format %q: %+v, %v", format, res, err)
		}
	}

	low, err := Compress(jpegIn, Options{Quality: 10})
	if err != nil {
		t.Fatalf("quality 10: %v", err)
	}
	high, err := Compress(jpegIn, Options{Quality: 1000}) // clamped to 100
	if err != nil {
		t.Fatalf("quality 1000: %v", err)
	}
	def, err := Compress(jpegIn, Options{})
	if err != nil {
		t.Fatalf("default quality: %v", err)
	}
	if low.OutputSize >= def.OutputSize || def.OutputSize >= high.OutputSize {
		t.Fatalf("quality does not order output sizes: %d, %d, %d", low.OutputSize, def.OutputSize, high.OutputSize)
	}

	if _, err := Compress(pngIn, Options{Format: "webp"}); !errors.Is(err, ErrUnsupportedFormat) {
		t.Errorf("unknown output format err = %v, want ErrUnsupportedFormat", err)
	}
}

func TestRejectsBadInput(t *testing.T) {
	if _, err := Compress(nil, Options{}); !errors.Is(err, ErrEmptyInput) {
		t.Errorf("empty input err = %v, want ErrEmptyInput", err)
	}
	for _, data := range [][]byte{[]byte("plain text"), {0x00}, []byte("SVG<svg/>")} {
		if _, err := Compress(data, Options{}); !errors.Is(err, ErrUnsupportedFormat) {
			t.Errorf("Compress(%q) err = %v, want ErrUnsupportedFormat", data, err)
		}
	}
	if _, err := Compress([]byte("GIF89a not really"), Options{}); err == nil {
		t.Error("corrupt GIF header was accepted")
	}
	valid := encodePNG(t, gradient(32, 32))
	if _, err := Compress(valid[:len(valid)/2], Options{}); err == nil {
		t.Error("truncated PNG was accepted")
	}
	jpegData := encodeJPEG(t, gradient(32, 32), 80)
	if _, err := Compress(jpegData[:len(jpegData)/2], Options{}); err == nil {
		t.Error("truncated JPEG was accepted")
	}
}

// pngWithDimensions rewrites the IHDR of a valid PNG to declare other
// dimensions, fixing the chunk checksum so the header itself stays valid.
func pngWithDimensions(t testing.TB, data []byte, w, h uint32) []byte {
	t.Helper()
	out := bytes.Clone(data)
	const ihdr = 8 + 8 // signature, then chunk length and type
	if string(out[12:16]) != "IHDR" {
		t.Fatal("PNG does not start with IHDR")
	}
	binary.BigEndian.PutUint32(out[ihdr:], w)
	binary.BigEndian.PutUint32(out[ihdr+4:], h)
	binary.BigEndian.PutUint32(out[ihdr+13:], crc32.ChecksumIEEE(out[12:ihdr+13]))
	return out
}

// A few hundred bytes can declare a multi-gigapixel image. It must be turned
// away from the header alone, before the decoder allocates anything.
func TestPixelLimitIsCheckedBeforeDecoding(t *testing.T) {
	tiny := encodePNG(t, gradient(4, 4))
	for _, dims := range [][2]uint32{{100_000, 100_000}, {8001, 8000}, {65_535, 65_535}, {64_000_001, 1}, {1, 64_000_001}, {1 << 30, 1 << 30}, {0x7FFFFFFF, 0x7FFFFFFF}} {
		bomb := pngWithDimensions(t, tiny, dims[0], dims[1])
		if len(bomb) > 1024 {
			t.Fatalf("test input is %d bytes, expected a tiny file", len(bomb))
		}
		// Dimensions whose product no longer fits the decoder's own
		// arithmetic are refused by the decoder itself, with its own error.
		beyondDecoder := uint64(dims[0])*uint64(dims[1]) >= 1<<60
		allocs := testing.AllocsPerRun(1, func() {
			_, err := Compress(bomb, Options{})
			if err == nil || (!beyondDecoder && !errors.Is(err, ErrImageTooLarge)) {
				t.Errorf("%dx%d err = %v, want ErrImageTooLarge", dims[0], dims[1], err)
			}
		})
		if allocs > 64 {
			t.Errorf("%dx%d rejected only after %v allocations", dims[0], dims[1], allocs)
		}
	}

	// Exactly at the default limit the header check lets the image through
	// (decoding then fails here only because the pixel data is not there).
	atLimit := pngWithDimensions(t, tiny, 8000, 8000)
	if _, err := Compress(atLimit, Options{}); err == nil || errors.Is(err, ErrImageTooLarge) {
		t.Errorf("8000x8000 err = %v, want a decode error past the pixel check", err)
	}

	img := encodePNG(t, gradient(100, 100))
	if _, err := Compress(img, Options{MaxPixels: 9_999}); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("MaxPixels 9999 err = %v, want ErrImageTooLarge", err)
	}
	if _, err := Compress(img, Options{MaxPixels: 10_000}); err != nil {
		t.Errorf("MaxPixels 10000 err = %v, want success", err)
	}
	// A caller cannot disable the ceiling by asking for an absurd limit.
	huge := pngWithDimensions(t, tiny, 40_000, 40_000)
	if _, err := Compress(huge, Options{MaxPixels: int(^uint(0) >> 1)}); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("huge MaxPixels err = %v, want ErrImageTooLarge", err)
	}
}

func TestFitDimensions(t *testing.T) {
	for _, tc := range []struct {
		w, h, maxW, maxH int
		wantW, wantH     int
	}{
		{120, 60, 0, 0, 120, 60},
		{120, 60, 60, 0, 60, 30},
		{120, 60, 0, 30, 60, 30},
		{120, 60, 100, 10, 20, 10},
		{120, 60, 500, 500, 120, 60}, // never enlarged
		{120, 60, -1, -1, 120, 60},
		{1000, 1, 10, 0, 10, 1}, // never collapses to zero
		{1, 1000, 0, 10, 1, 10},
		{3, 3, 2, 0, 2, 2},
		{4000, 3000, 1920, 1080, 1440, 1080},
		{1001, 999, 1000, 0, 1000, 998},
	} {
		w, h := FitDimensions(tc.w, tc.h, tc.maxW, tc.maxH)
		if w != tc.wantW || h != tc.wantH {
			t.Errorf("FitDimensions(%d, %d, %d, %d) = %dx%d, want %dx%d", tc.w, tc.h, tc.maxW, tc.maxH, w, h, tc.wantW, tc.wantH)
		}
		if (tc.maxW > 0 && w > tc.maxW) || (tc.maxH > 0 && h > tc.maxH) || w < 1 || h < 1 {
			t.Errorf("FitDimensions(%d, %d, %d, %d) = %dx%d is out of bounds", tc.w, tc.h, tc.maxW, tc.maxH, w, h)
		}
	}
}

func TestDownscaleAveragesArea(t *testing.T) {
	// A one-pixel checkerboard halves to flat mid-grey. Sampling single
	// pixels, as nearest-neighbour or bilinear scaling does at this ratio,
	// would give stripes or solid black or white instead.
	checker := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			v := uint8(0)
			if (x+y)%2 == 0 {
				v = 255
			}
			checker.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	half := downscale(checker, 4, 4)
	for i := 0; i < len(half.Pix); i += 4 {
		if got := [4]uint8(half.Pix[i : i+4]); got != [4]uint8{128, 128, 128, 255} {
			t.Fatalf("checkerboard pixel %d = %v, want mid-grey", i/4, got)
		}
	}

	// 3 pixels into 2: each output pixel covers one and a half source
	// pixels, weighted 2:1 and 1:2.
	row := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	row.SetNRGBA(0, 0, color.NRGBA{R: 30, A: 255})
	row.SetNRGBA(1, 0, color.NRGBA{R: 90, A: 255})
	row.SetNRGBA(2, 0, color.NRGBA{R: 240, A: 255})
	two := downscale(row, 2, 1)
	if two.Pix[0] != 50 || two.Pix[4] != 190 { // (2·30+90)/3 and (90+2·240)/3
		t.Fatalf("3→2 downscale = %d, %d, want 50, 190", two.Pix[0], two.Pix[4])
	}

	// Unequal ratios on each axis and a single output pixel.
	one := downscale(gradient(7, 5), 1, 1)
	var sum [3]int
	g := gradient(7, 5)
	for i := 0; i < len(g.Pix); i += 4 {
		sum[0] += int(g.Pix[i])
		sum[1] += int(g.Pix[i+1])
		sum[2] += int(g.Pix[i+2])
	}
	for c := range 3 {
		if want := uint8((sum[c] + 17) / 35); one.Pix[c] != want {
			t.Errorf("channel %d of the 1x1 average = %d, want %d", c, one.Pix[c], want)
		}
	}

	// Same size in, same pixels out.
	same := downscale(g, 7, 5)
	if !bytes.Equal(same.Pix, g.Pix) {
		t.Error("downscale to the same size changed pixels")
	}
}

// The hidden colour of a fully transparent pixel must not leak into its
// visible neighbours: red next to "transparent green" stays pure red.
func TestDownscaleWeightsColourByAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 0})
	got := downscale(img, 1, 1)
	if want := (color.NRGBA{R: 255, G: 0, B: 0, A: 128}); got.NRGBAAt(0, 0) != want {
		t.Fatalf("pixel = %+v, want %+v", got.NRGBAAt(0, 0), want)
	}

	transparent := downscale(image.NewNRGBA(image.Rect(0, 0, 4, 4)), 2, 2)
	for _, v := range transparent.Pix {
		if v != 0 {
			t.Fatal("fully transparent image did not stay fully transparent")
		}
	}

	// End to end through lossless PNG: the alpha channel survives a resize.
	big := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			big.SetNRGBA(x, y, color.NRGBA{R: 10, G: 200, B: 30, A: uint8(60 * x)})
		}
	}
	res, err := Compress(encodePNG(t, big), Options{Quality: 100, MaxWidth: 2})
	if err != nil {
		t.Fatalf("Compress: %v", err)
	}
	out := decodePNG(t, res.Data)
	if c := nrgbaAt(out, 1, 0); c.A != 150 || c.R != 10 || c.G != 200 || c.B != 30 {
		t.Fatalf("resized translucent pixel = %+v, want {10 200 30 150}", c)
	}
	if c := nrgbaAt(out, 0, 0); c.A != 30 || c.G != 200 {
		t.Fatalf("resized translucent pixel = %+v, want alpha 30 and the visible colour", c)
	}
}

func TestJPEGOutputIsFlattenedOnWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			switch {
			case x < 16 && y < 16:
				img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 0, B: 0, A: 0}) // invisible, with a hidden colour
			case x >= 16 && y < 16:
				img.SetNRGBA(x, y, color.NRGBA{A: 128}) // half-transparent black
			default:
				img.SetNRGBA(x, y, color.NRGBA{R: 20, G: 40, B: 220, A: 255})
			}
		}
	}

	for _, opts := range []Options{{Format: FormatJPEG, Quality: 95}, {Format: FormatJPEG, Quality: 95, MaxWidth: 16}} {
		res, err := Compress(encodePNG(t, img), opts)
		if err != nil {
			t.Fatalf("Compress: %v", err)
		}
		out, err := jpeg.Decode(bytes.NewReader(res.Data))
		if err != nil {
			t.Fatalf("decode output: %v", err)
		}
		q := res.Width / 4 // centre of the top-left quadrant
		if c := nrgbaAt(out, q, q); c.R < 245 || c.G < 245 || c.B < 245 {
			t.Errorf("width %d: transparent area became %+v, want white", res.Width, c)
		}
		if c := nrgbaAt(out, 3*q, q); c.R < 117 || c.R > 137 || c.G < 117 || c.G > 137 || c.B < 117 || c.B > 137 {
			t.Errorf("width %d: half-transparent black became %+v, want mid-grey", res.Width, c)
		}
		if c := nrgbaAt(out, q, 3*q); c.B < 200 || c.R > 50 {
			t.Errorf("width %d: opaque blue became %+v", res.Width, c)
		}
	}
}

func TestPNGPassThroughKeepsPixelFormat(t *testing.T) {
	pal := image.NewPaletted(image.Rect(0, 0, 16, 16), color.Palette{
		color.NRGBA{A: 0}, color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 128}, color.NRGBA{B: 255, A: 255},
	})
	for i := range pal.Pix {
		pal.Pix[i] = uint8(i % 4)
	}
	res, err := Compress(encodePNG(t, pal), Options{Quality: 100})
	if err != nil {
		t.Fatalf("Compress: %v", err)
	}
	out := decodePNG(t, res.Data)
	if _, ok := out.(*image.Paletted); !ok {
		t.Fatalf("paletted PNG came back as %T; re-encoding must not inflate it to truecolour", out)
	}
	for y := range 16 {
		for x := range 16 {
			if nrgbaAt(out, x, y) != nrgbaAt(pal, x, y) {
				t.Fatalf("pixel (%d,%d) changed in a lossless re-encode", x, y)
			}
		}
	}

	gray := image.NewGray(image.Rect(0, 0, 16, 16))
	for i := range gray.Pix {
		gray.Pix[i] = uint8(i)
	}
	res, err = Compress(encodePNG(t, gray), Options{Quality: 100})
	if err != nil {
		t.Fatalf("Compress: %v", err)
	}
	if out, ok := decodePNG(t, res.Data).(*image.Gray); !ok || !bytes.Equal(out.Pix, gray.Pix) {
		t.Fatal("greyscale PNG did not survive a lossless re-encode unchanged")
	}

	// Resizing a paletted image keeps its translucency exactly.
	small, err := Compress(encodePNG(t, pal), Options{Quality: 100, MaxWidth: 4})
	if err != nil {
		t.Fatalf("Compress resized: %v", err)
	}
	// Each 4×4 block holds four of every palette entry: alpha (0+255+128+255)/4.
	if c := nrgbaAt(decodePNG(t, small.Data), 0, 0); c.A != 160 {
		t.Fatalf("resized paletted alpha = %d, want 160", c.A)
	}
}

func TestToNRGBAIsExact(t *testing.T) {
	// 16-bit straight alpha: the high byte of each sample, even at alpha 1/255
	// where a detour through premultiplied colour would lose the colour.
	deep := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	deep.SetNRGBA64(0, 0, color.NRGBA64{R: 0x6400, G: 0xC8FF, B: 0x0101, A: 0x0100})
	deep.SetNRGBA64(1, 0, color.NRGBA64{R: 0xFFFF, G: 0x8000, B: 0x0000, A: 0xFFFF})
	got := toNRGBA(deep)
	if got.NRGBAAt(0, 0) != (color.NRGBA{R: 0x64, G: 0xC8, B: 0x01, A: 0x01}) || got.NRGBAAt(1, 0) != (color.NRGBA{R: 0xFF, G: 0x80, B: 0x00, A: 0xFF}) {
		t.Fatalf("NRGBA64 conversion = %+v, %+v", got.NRGBAAt(0, 0), got.NRGBAAt(1, 0))
	}

	// A sub-image is copied relative to its own origin.
	base := gradient(8, 8)
	sub := base.SubImage(image.Rect(2, 3, 6, 7)).(*image.NRGBA)
	conv := toNRGBA(sub)
	if conv.Bounds() != image.Rect(0, 0, 4, 4) || conv.NRGBAAt(0, 0) != base.NRGBAAt(2, 3) || conv.NRGBAAt(3, 3) != base.NRGBAAt(5, 6) {
		t.Fatalf("sub-image conversion is misaligned: bounds %v", conv.Bounds())
	}
	if toNRGBA(base) != base {
		t.Error("an NRGBA image at the origin should be used as is, not copied")
	}

	// Premultiplied input is un-premultiplied.
	pre := image.NewRGBA(image.Rect(0, 0, 1, 1))
	pre.SetRGBA(0, 0, color.RGBA{R: 64, G: 32, B: 0, A: 128})
	if c := toNRGBA(pre).NRGBAAt(0, 0); c.A != 128 || c.R < 126 || c.R > 128 || c.G < 62 || c.G > 64 {
		t.Fatalf("premultiplied conversion = %+v", c)
	}
}

func BenchmarkDownscale(b *testing.B) {
	src := gradient(2000, 1500)
	b.SetBytes(int64(len(src.Pix)))
	for b.Loop() {
		downscale(src, 640, 480)
	}
}
