package imagecompress

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func makeAnimatedGIF(t testing.TB, w, h, frameCount int) []byte {
	t.Helper()
	// Build a rich 256-color palette (simulating an unoptimized GIF with full
	// frames and redundant local palettes).
	pal := make(color.Palette, 256)
	for i := range 256 {
		pal[i] = color.RGBA{
			R: uint8((i * 7) % 256),
			G: uint8((i * 13) % 256),
			B: uint8((i * 23) % 256),
			A: 255,
		}
	}
	pal[0] = color.RGBA{R: 25, G: 35, B: 50, A: 255}
	pal[1] = color.RGBA{R: 220, G: 60, B: 40, A: 255}

	g := &gif.GIF{
		LoopCount: 2,
		Config:    image.Config{Width: w, Height: h},
	}
	for f := range frameCount {
		// Each frame gets a fresh palette copy so EncodeAll writes redundant
		// local color tables and full canvas frames, matching unoptimized GIFs.
		framePal := make(color.Palette, len(pal))
		copy(framePal, pal)
		framePal[255] = color.RGBA{R: uint8(f * 10), G: 200, B: 100, A: 255}

		img := image.NewPaletted(image.Rect(0, 0, w, h), framePal)
		for y := range h {
			for x := range w {
				// Textured static background.
				idx := uint8(((x/4 + y/4) % 60) + 2)
				img.SetColorIndex(x, y, idx)
			}
		}
		// Small moving bright red square across the canvas.
		sx := 10 + f*10
		sy := 10 + (f%4)*10
		for y := sy; y < min(sy+24, h); y++ {
			for x := sx; x < min(sx+24, w); x++ {
				img.SetColorIndex(x, y, 1)
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 8+f)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatalf("encode test gif: %v", err)
	}
	return buf.Bytes()
}

func TestAnimatedGIFOptimizeAndResize(t *testing.T) {
	orig := makeAnimatedGIF(t, 200, 140, 10)

	// Optimize at same dimensions with palette reduction + delta cropping.
	res, err := Compress(orig, Options{Format: FormatGIF, Quality: 50})
	if err != nil {
		t.Fatalf("Compress animated GIF: %v", err)
	}
	if res.Format != FormatGIF || res.Frames != 10 || res.Width != 200 || res.Height != 140 {
		t.Fatalf("unexpected GIF result: fmt=%s frames=%d %dx%d", res.Format, res.Frames, res.Width, res.Height)
	}
	if res.Colors > GIFColorsForQuality(50) || res.Colors < 2 {
		t.Errorf("GIF colors = %d, want 2..%d", res.Colors, GIFColorsForQuality(50))
	}
	savings := 100.0 * float64(len(orig)-len(res.Data)) / float64(len(orig))
	if savings < 30.0 {
		t.Errorf("animated GIF savings = %.1f%% (%d -> %d bytes), want >= 30%%", savings, len(orig), len(res.Data))
	}

	decoded, err := gif.DecodeAll(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode optimized GIF: %v", err)
	}
	if len(decoded.Image) != 10 || decoded.LoopCount != 2 {
		t.Fatalf("decoded frames=%d loop=%d, want 10 and 2", len(decoded.Image), decoded.LoopCount)
	}
	for i, d := range decoded.Delay {
		if d != 8+i {
			t.Errorf("frame %d delay = %d, want %d", i, d, 8+i)
		}
	}
	// Frames 1..9 should be delta-cropped smaller than the full 200x140 canvas.
	cropped := 0
	for i := 1; i < len(decoded.Image); i++ {
		b := decoded.Image[i].Bounds()
		if b.Dx() < 200 || b.Dy() < 140 {
			cropped++
		}
	}
	if cropped == 0 {
		t.Error("expected sub-frame delta cropping on animated GIF frames")
	}

	// Resize all frames of the animated GIF cleanly.
	resized, err := Compress(orig, Options{Format: FormatGIF, Quality: 60, MaxWidth: 100})
	if err != nil {
		t.Fatalf("Compress resized animated GIF: %v", err)
	}
	if resized.Width != 100 || resized.Height != 70 || resized.Frames != 10 {
		t.Fatalf("resized GIF = %dx%d frames=%d, want 100x70 frames=10", resized.Width, resized.Height, resized.Frames)
	}
	if resized.OutputSize >= res.OutputSize {
		t.Errorf("resized GIF (%d B) was not smaller than full-size optimized GIF (%d B)", resized.OutputSize, res.OutputSize)
	}
	decResized, err := gif.DecodeAll(bytes.NewReader(resized.Data))
	if err != nil || len(decResized.Image) != 10 || decResized.Config.Width != 100 || decResized.Config.Height != 70 {
		t.Fatalf("decoded resized GIF = %+v, %v", decResized, err)
	}

	// Converting animated GIF to static PNG/JPEG/BMP/ICO produces frame 0.
	for _, format := range []Format{FormatPNG, FormatJPEG, FormatBMP, FormatICO} {
		conv, err := Compress(orig, Options{Format: format, Quality: 75})
		if err != nil {
			t.Errorf("GIF -> %s failed: %v", format, err)
			continue
		}
		if conv.Format != format || conv.Frames != 1 || len(conv.Data) == 0 {
			t.Errorf("GIF -> %s unexpected result: fmt=%s frames=%d len=%d", format, conv.Format, conv.Frames, len(conv.Data))
		}
	}
}

func TestAnimatedGIFDisposalMethods(t *testing.T) {
	// Frame 0: solid red square at (0,0)-(16,16), DisposalBackground.
	// Frame 1: solid blue square at (16,0)-(32,16) on transparent background, DisposalPrevious.
	// Frame 2: green square at (0,16)-(16,32) on transparent background, DisposalNone.
	pal := color.Palette{
		color.NRGBA{A: 0},
		color.NRGBA{R: 255, G: 0, B: 0, A: 255},
		color.NRGBA{R: 0, G: 0, B: 255, A: 255},
		color.NRGBA{R: 0, G: 255, B: 0, A: 255},
	}
	makeFrame := func(rect image.Rectangle, idx uint8) *image.Paletted {
		f := image.NewPaletted(rect, pal)
		for i := range f.Pix {
			f.Pix[i] = idx
		}
		return f
	}
	src := &gif.GIF{
		Image: []*image.Paletted{
			makeFrame(image.Rect(0, 0, 16, 16), 1),
			makeFrame(image.Rect(16, 0, 32, 16), 2),
			makeFrame(image.Rect(0, 16, 16, 32), 3),
		},
		Delay:    []int{10, 10, 10},
		Disposal: []byte{gif.DisposalBackground, gif.DisposalPrevious, gif.DisposalNone},
		Config:   image.Config{ColorModel: pal, Width: 32, Height: 32},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, src); err != nil {
		t.Fatal(err)
	}

	res, err := Compress(buf.Bytes(), Options{Format: FormatGIF, Quality: 90})
	if err != nil {
		t.Fatalf("Compress disposal GIF: %v", err)
	}
	out, err := gif.DecodeAll(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("DecodeAll output: %v", err)
	}
	if len(out.Image) != 3 {
		t.Fatalf("got %d frames, want 3", len(out.Image))
	}

	// Re-composite the output GIF to verify exact visual behavior.
	canvas := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	var snapshots []*image.NRGBA
	for i, f := range out.Image {
		clip := f.Bounds().Intersect(canvas.Bounds())
		var saved []byte
		if out.Disposal[i] == gif.DisposalPrevious {
			saved = copyRect(canvas, clip, nil)
		}
		overlayPaletted(canvas, f, clip)
		snapshots = append(snapshots, cloneNRGBA(canvas))
		switch out.Disposal[i] {
		case gif.DisposalBackground:
			clearRect(canvas, clip)
		case gif.DisposalPrevious:
			restoreRect(canvas, clip, saved)
		}
	}

	// Frame 0: red at (4,4), transparent at (20,4).
	if c := snapshots[0].NRGBAAt(4, 4); c.R < 240 || c.A != 255 {
		t.Errorf("frame 0 (4,4) = %+v, want red", c)
	}
	if c := snapshots[0].NRGBAAt(20, 4); c.A != 0 {
		t.Errorf("frame 0 (20,4) = %+v, want transparent", c)
	}
	// Frame 1: frame 0 was disposed to background -> (4,4) is transparent, (20,4) is blue.
	if c := snapshots[1].NRGBAAt(4, 4); c.A != 0 {
		t.Errorf("frame 1 (4,4) = %+v, want transparent after DisposalBackground", c)
	}
	if c := snapshots[1].NRGBAAt(20, 4); c.B < 240 || c.A != 255 {
		t.Errorf("frame 1 (20,4) = %+v, want blue", c)
	}
	// Frame 2: frame 1 was disposed to previous -> (20,4) is transparent again, (4,20) is green.
	if c := snapshots[2].NRGBAAt(20, 4); c.A != 0 {
		t.Errorf("frame 2 (20,4) = %+v, want transparent after DisposalPrevious", c)
	}
	if c := snapshots[2].NRGBAAt(4, 20); c.G < 240 || c.A != 255 {
		t.Errorf("frame 2 (4,20) = %+v, want green", c)
	}
}

func TestLossyPNGQuantizationWithAlpha(t *testing.T) {
	// Rich photographic-style gradient + soft semi-transparent radial vignette.
	const w, h = 256, 256
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx := float64(x) - 128
			dy := float64(y) - 128
			dist := math.Hypot(dx, dy)
			alpha := uint8(255)
			switch {
			case dist > 115:
				alpha = 0
			case dist > 75:
				alpha = uint8(math.Round(255 * (115 - dist) / 40))
			}
			r := uint8((x*255/w + int(30*math.Sin(float64(y)/12))) & 0xff)
			g := uint8((y*255/h + int(30*math.Cos(float64(x)/14))) & 0xff)
			b := uint8(((x ^ y) + 80) & 0xff)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: alpha})
		}
	}
	rawPNG := encodePNG(t, img)

	// Quality 100 = lossless BestCompression.
	lossless, err := Compress(rawPNG, Options{Format: FormatPNG, Quality: 100})
	if err != nil {
		t.Fatalf("lossless PNG: %v", err)
	}
	if lossless.Colors != 0 {
		t.Errorf("lossless PNG reported %d colors, want 0", lossless.Colors)
	}

	// Quantized PNG at 90, 75, 50, 25 should all decode as *image.Paletted,
	// preserve transparency, and save 50%+ bytes over 32-bit RGBA.
	prevSize := lossless.OutputSize
	for _, tc := range []struct {
		quality   int
		maxColors int
	}{
		{90, 256},
		{75, 128},
		{50, 64},
		{25, 32},
	} {
		res, err := Compress(rawPNG, Options{Format: FormatPNG, Quality: tc.quality})
		if err != nil {
			t.Fatalf("PNG quality %d: %v", tc.quality, err)
		}
		if res.Colors <= 0 || res.Colors > tc.maxColors {
			t.Errorf("quality %d: colors = %d, want 1..%d", tc.quality, res.Colors, tc.maxColors)
		}
		dec, err := png.Decode(bytes.NewReader(res.Data))
		if err != nil {
			t.Fatalf("decode quantized PNG q=%d: %v", tc.quality, err)
		}
		palImg, ok := dec.(*image.Paletted)
		if !ok {
			t.Fatalf("quality %d: decoded as %T, want *image.Paletted", tc.quality, dec)
		}
		if len(palImg.Palette) > tc.maxColors {
			t.Errorf("quality %d: palette len %d > %d", tc.quality, len(palImg.Palette), tc.maxColors)
		}
		// Transparent corner stays fully transparent.
		if c := nrgbaAt(palImg, 4, 4); c.A != 0 {
			t.Errorf("quality %d: transparent corner alpha = %d, want 0", tc.quality, c.A)
		}
		// Center stays opaque.
		if c := nrgbaAt(palImg, 128, 128); c.A != 255 {
			t.Errorf("quality %d: opaque center alpha = %d, want 255", tc.quality, c.A)
		}
		// Semi-transparent ring preserves intermediate alpha (tRNS).
		semi := nrgbaAt(palImg, 128+95, 128) // dist=95 -> orig alpha ~128
		if semi.A < 80 || semi.A > 180 {
			t.Errorf("quality %d: semi-transparent ring alpha = %d, want ~128", tc.quality, semi.A)
		}
		if res.OutputSize >= prevSize {
			t.Errorf("quality %d: size %d >= previous %d", tc.quality, res.OutputSize, prevSize)
		}
		prevSize = res.OutputSize
	}

	// Verify real 50%+ reduction at default quality 82.
	def, err := Compress(rawPNG, Options{Format: FormatPNG})
	if err != nil {
		t.Fatalf("default PNG: %v", err)
	}
	savings := 100.0 * float64(len(rawPNG)-def.OutputSize) / float64(len(rawPNG))
	if savings < 50.0 {
		t.Errorf("lossy PNG savings at default quality = %.1f%% (%d -> %d bytes), want >= 50%%", savings, len(rawPNG), def.OutputSize)
	}
}

func TestTIFFBMPICORoundTripAndConversion(t *testing.T) {
	src := gradient(120, 80)

	// TIFF input -> PNG, JPEG, BMP, ICO, GIF + Decode.
	var tiffBuf bytes.Buffer
	if err := tiff.Encode(&tiffBuf, src, &tiff.Options{Compression: tiff.Deflate}); err != nil {
		t.Fatalf("encode tiff: %v", err)
	}
	if DetectFormat(tiffBuf.Bytes()) != FormatTIFF {
		t.Fatalf("DetectFormat(tiff) = %q", DetectFormat(tiffBuf.Bytes()))
	}
	dec, err := Decode(tiffBuf.Bytes(), Options{MaxWidth: 60})
	if err != nil {
		t.Fatalf("Decode TIFF: %v", err)
	}
	if dec.Format != FormatTIFF || dec.OrigWidth != 120 || dec.OrigHeight != 80 || dec.Width != 60 || dec.Height != 40 || len(dec.RGBA) != 60*40*4 {
		t.Fatalf("unexpected TIFF decode: %+v (len=%d)", dec, len(dec.RGBA))
	}
	for _, outFmt := range []Format{FormatPNG, FormatJPEG, FormatGIF, FormatBMP, FormatICO} {
		res, err := Compress(tiffBuf.Bytes(), Options{Format: outFmt, Quality: 80})
		if err != nil {
			t.Errorf("TIFF -> %s: %v", outFmt, err)
			continue
		}
		if res.Format != outFmt || len(res.Data) == 0 {
			t.Errorf("TIFF -> %s unexpected result", outFmt)
		}
	}

	// BMP round-trip.
	var bmpBuf bytes.Buffer
	if err := bmp.Encode(&bmpBuf, src); err != nil {
		t.Fatalf("encode bmp: %v", err)
	}
	bmpRes, err := Compress(bmpBuf.Bytes(), Options{Format: FormatBMP, MaxWidth: 60})
	if err != nil {
		t.Fatalf("BMP -> BMP: %v", err)
	}
	bmpDec, err := bmp.Decode(bytes.NewReader(bmpRes.Data))
	if err != nil || bmpDec.Bounds().Dx() != 60 || bmpDec.Bounds().Dy() != 40 {
		t.Fatalf("decoded BMP = %v, %v", bmpDec, err)
	}

	// ICO encode (PNG-in-ICO, non-square input centered on square favicon) and decode back.
	icoRes, err := Compress(encodePNG(t, src), Options{Format: FormatICO, Quality: 85, MaxWidth: 64, MaxHeight: 64})
	if err != nil {
		t.Fatalf("PNG -> ICO: %v", err)
	}
	if icoRes.Width != 64 || icoRes.Height != 64 || DetectFormat(icoRes.Data) != FormatICO {
		t.Fatalf("unexpected ICO result: %dx%d fmt=%s", icoRes.Width, icoRes.Height, DetectFormat(icoRes.Data))
	}
	icoBack, err := Compress(icoRes.Data, Options{Format: FormatPNG, Quality: 100})
	if err != nil {
		t.Fatalf("ICO -> PNG: %v", err)
	}
	icoImg := decodePNG(t, icoBack.Data)
	if icoImg.Bounds().Dx() != 64 || icoImg.Bounds().Dy() != 64 {
		t.Fatalf("round-tripped ICO bounds = %v, want 64x64", icoImg.Bounds())
	}
	// Top-left padding of 120x80 centered in 64x64 (scaled to 64x43 -> y pad ~10) is transparent.
	if c := nrgbaAt(icoImg, 10, 2); c.A != 0 {
		t.Errorf("ICO square padding alpha = %d, want 0", c.A)
	}
	if c := nrgbaAt(icoImg, 32, 32); c.A != 255 {
		t.Errorf("ICO center alpha = %d, want 255", c.A)
	}

	// EncodeNRGBA directly (the browser-decoded AVIF / SVG path).
	fromRGBA, err := EncodeNRGBA(src, Options{Format: FormatGIF, Quality: 65, MaxWidth: 60})
	if err != nil {
		t.Fatalf("EncodeNRGBA -> GIF: %v", err)
	}
	if fromRGBA.Format != FormatGIF || fromRGBA.Width != 60 || fromRGBA.Height != 40 {
		t.Fatalf("EncodeNRGBA result: %+v", fromRGBA)
	}
}

func TestICODIBDecodeAndMalformedInputs(t *testing.T) {
	// Build a minimal valid 4x4 32-bit BGRA DIB-embedded ICO.
	const w, h = 4, 4
	dib := make([]byte, 40+w*h*4)
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], w)
	binary.LittleEndian.PutUint32(dib[8:12], h*2) // XOR + AND height
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	// Bottom-left pixel (row 0 in bottom-up DIB -> y=3): opaque green BGRA.
	dib[40+0] = 0
	dib[40+1] = 255
	dib[40+2] = 0
	dib[40+3] = 255

	var ico bytes.Buffer
	var hdr [22]byte
	binary.LittleEndian.PutUint16(hdr[2:4], 1)
	binary.LittleEndian.PutUint16(hdr[4:6], 1)
	hdr[6] = w
	hdr[7] = h
	binary.LittleEndian.PutUint16(hdr[10:12], 1)
	binary.LittleEndian.PutUint16(hdr[12:14], 32)
	binary.LittleEndian.PutUint32(hdr[14:18], uint32(len(dib)))
	binary.LittleEndian.PutUint32(hdr[18:22], 22)
	ico.Write(hdr[:])
	ico.Write(dib)

	res, err := Compress(ico.Bytes(), Options{Format: FormatPNG, Quality: 100})
	if err != nil {
		t.Fatalf("DIB ICO -> PNG: %v", err)
	}
	img := decodePNG(t, res.Data)
	if c := nrgbaAt(img, 0, 3); c != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Errorf("DIB ICO pixel (0,3) = %+v, want opaque green", c)
	}

	// Malformed inputs must return errors cleanly without panicking.
	badInputs := [][]byte{
		{0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 0xff, 0xff, 0xff, 0xff, 22, 0, 0, 0}, // ICO OOB offset
		{0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 10, 0, 0, 0, 22, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		[]byte("II*\x00\x08\x00\x00\x00\xff\xff"), // truncated TIFF
		[]byte("BM" + string(make([]byte, 30))),   // bogus BMP
		[]byte("RIFF\x10\x00\x00\x00WEBPtrunc"),   // truncated WebP
		[]byte("GIF89a\x10\x00\x10\x00\x80\x00\x00"),
	}
	for i, bad := range badInputs {
		if _, err := Compress(bad, Options{}); err == nil {
			t.Errorf("malformed input %d was accepted by Compress", i)
		}
		if _, err := Decode(bad, Options{}); err == nil {
			t.Errorf("malformed input %d was accepted by Decode", i)
		}
	}
}

func TestColorMappings(t *testing.T) {
	if PNGColorsForQuality(100) != 0 {
		t.Errorf("PNG q=100 = %d, want 0 (lossless)", PNGColorsForQuality(100))
	}
	for _, tc := range [][2]int{{90, 256}, {75, 128}, {50, 64}, {25, 32}, {1, 16}} {
		if got := PNGColorsForQuality(tc[0]); got != tc[1] {
			t.Errorf("PNGColorsForQuality(%d) = %d, want %d", tc[0], got, tc[1])
		}
		if got := GIFColorsForQuality(tc[0]); got != tc[1] {
			t.Errorf("GIFColorsForQuality(%d) = %d, want %d", tc[0], got, tc[1])
		}
	}
	if GIFColorsForQuality(100) != 256 {
		t.Errorf("GIF q=100 = %d, want 256", GIFColorsForQuality(100))
	}
}
