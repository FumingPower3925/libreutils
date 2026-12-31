package imagecompress

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
)

const (
	// maxGIFFrames caps the number of animation frames decoded in memory.
	maxGIFFrames = 2000
	// maxGIFTotalPixels caps width × height × frames across an animated GIF.
	maxGIFTotalPixels = 256_000_000
)

// compressGIF decodes an animated or static GIF with full disposal-method
// compositing, optionally downscales all frames, builds a shared quantized
// global palette, and writes delta-cropped sub-frames while preserving delays
// and loop count.
func compressGIF(data []byte, opts Options, maxPixels int) (*Result, error) {
	src, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode gif: %w", err)
	}
	if len(src.Image) == 0 {
		return nil, errors.New("gif contains no frames")
	}
	if len(src.Image) > maxGIFFrames {
		return nil, fmt.Errorf("%w: gif has %d frames (limit %d)", ErrImageTooLarge, len(src.Image), maxGIFFrames)
	}

	screenW, screenH := src.Config.Width, src.Config.Height
	if screenW <= 0 || screenH <= 0 {
		screenW = src.Image[0].Bounds().Dx()
		screenH = src.Image[0].Bounds().Dy()
	}
	if err := checkDimensions(screenW, screenH, maxPixels); err != nil {
		return nil, err
	}
	if int64(screenW)*int64(screenH) > int64(maxGIFTotalPixels)/int64(len(src.Image)) {
		return nil, fmt.Errorf("%w: animated gif exceeds total pixel budget", ErrImageTooLarge)
	}

	targetW, targetH := FitDimensions(screenW, screenH, opts.MaxWidth, opts.MaxHeight)
	needScale := targetW != screenW || targetH != screenH

	// Composite all frames onto the full logical screen honoring DisposalNone,
	// DisposalBackground and DisposalPrevious, downscaling immediately when
	// resizing to keep peak memory small.
	frames := make([]*image.NRGBA, len(src.Image))
	canvas := image.NewNRGBA(image.Rect(0, 0, screenW, screenH))
	screenRect := canvas.Bounds()
	var prevSaved []byte

	for i, frame := range src.Image {
		var disposal byte
		if i < len(src.Disposal) {
			disposal = src.Disposal[i]
		}
		clip := frame.Bounds().Intersect(screenRect)
		if disposal == gif.DisposalPrevious && !clip.Empty() {
			prevSaved = copyRect(canvas, clip, prevSaved)
		}

		overlayPaletted(canvas, frame, clip)

		var snapped *image.NRGBA
		if needScale {
			snapped = downscale(canvas, targetW, targetH)
		} else {
			snapped = cloneNRGBA(canvas)
		}
		snapBinaryAlpha(snapped)
		frames[i] = snapped

		switch disposal {
		case gif.DisposalBackground:
			clearRect(canvas, clip)
		case gif.DisposalPrevious:
			if !clip.Empty() {
				restoreRect(canvas, clip, prevSaved)
			}
		}
	}

	if len(frames) == 1 {
		var out bytes.Buffer
		colors, err := encodeStaticGIF(&out, frames[0], opts.Quality)
		if err != nil {
			return nil, err
		}
		return &Result{
			Data:         out.Bytes(),
			Format:       FormatGIF,
			OrigWidth:    screenW,
			OrigHeight:   screenH,
			Width:        targetW,
			Height:       targetH,
			OriginalSize: len(data),
			OutputSize:   out.Len(),
			Frames:       1,
			Colors:       colors,
		}, nil
	}

	// Build one shared global color table across all frames, reserving index 0
	// as transparent for both frame alpha and sub-frame delta cropping.
	maxColors := GIFColorsForQuality(opts.Quality)
	bins := buildHistogram(frames, true)
	palNRGBA := buildPaletteFromBins(bins, max(1, maxColors-1), true)
	globalPalette := toColorPalette(palNRGBA)
	lookup := newPaletteLookup(palNRGBA, 1)

	// Quantize each composited frame to palette indices (0 = transparent).
	pixelCount := targetW * targetH
	qFrames := make([][]uint8, len(frames))
	for i, f := range frames {
		idxBuf := make([]uint8, pixelCount)
		for y := range targetH {
			in := f.Pix[y*f.Stride : y*f.Stride+4*targetW]
			out := idxBuf[y*targetW : (y+1)*targetW]
			for x := range targetW {
				p := x * 4
				if in[p+3] < 128 {
					out[x] = 0
					continue
				}
				out[x] = lookup.lookup(in[p], in[p+1], in[p+2], 255)
			}
		}
		qFrames[i] = idxBuf
	}

	// Encode sub-frame delta bounding boxes using the shared global palette
	// slice so gif.EncodeAll writes zero local color tables.
	display := make([]uint8, pixelCount)
	outImages := make([]*image.Paletted, len(frames))
	outDelays := make([]int, len(frames))
	outDisposal := make([]byte, len(frames))

	for i, cur := range qFrames {
		if i < len(src.Delay) {
			outDelays[i] = max(0, src.Delay[i])
		}

		var next []uint8
		if i+1 < len(qFrames) {
			next = qFrames[i+1]
		}

		minX, minY := targetW, targetH
		maxX, maxY := -1, -1
		needsClear := false

		for y := range targetH {
			rowOff := y * targetW
			for x := range targetW {
				p := rowOff + x
				changed := cur[p] != display[p]
				clearNext := p < len(next) && next[p] == 0 && cur[p] != 0
				if clearNext {
					needsClear = true
				}
				if changed || clearNext {
					minX = min(minX, x)
					minY = min(minY, y)
					maxX = max(maxX, x)
					maxY = max(maxY, y)
				}
			}
		}

		if maxX < minX {
			// Frame is visually identical to display: emit a 1×1 transparent
			// overlay to preserve frame timing with minimal bytes.
			empty := image.NewPaletted(image.Rect(0, 0, 1, 1), globalPalette)
			empty.Pix[0] = 0
			outImages[i] = empty
			outDisposal[i] = gif.DisposalNone
			continue
		}

		rect := image.Rect(minX, minY, maxX+1, maxY+1)
		sub := image.NewPaletted(rect, globalPalette)

		for y := minY; y <= maxY; y++ {
			rowOff := y * targetW
			subRow := (y - minY) * sub.Stride
			for x := minX; x <= maxX; x++ {
				p := rowOff + x
				if cur[p] == display[p] {
					// Already on display: mark transparent for longer LZW runs.
					sub.Pix[subRow+(x-minX)] = 0
				} else {
					sub.Pix[subRow+(x-minX)] = cur[p]
				}
			}
		}

		outImages[i] = sub
		if needsClear {
			outDisposal[i] = gif.DisposalBackground
			for y := minY; y <= maxY; y++ {
				rowOff := y * targetW
				for x := minX; x <= maxX; x++ {
					display[rowOff+x] = 0
				}
			}
		} else {
			outDisposal[i] = gif.DisposalNone
			for y := minY; y <= maxY; y++ {
				rowOff := y * targetW
				for x := minX; x <= maxX; x++ {
					display[rowOff+x] = cur[rowOff+x]
				}
			}
		}
	}

	outGIF := &gif.GIF{
		Image:     outImages,
		Delay:     outDelays,
		LoopCount: src.LoopCount,
		Disposal:  outDisposal,
		Config: image.Config{
			ColorModel: globalPalette,
			Width:      targetW,
			Height:     targetH,
		},
		BackgroundIndex: 0,
	}

	var out bytes.Buffer
	if err := gif.EncodeAll(&out, outGIF); err != nil {
		return nil, fmt.Errorf("encode gif: %w", err)
	}

	return &Result{
		Data:         out.Bytes(),
		Format:       FormatGIF,
		OrigWidth:    screenW,
		OrigHeight:   screenH,
		Width:        targetW,
		Height:       targetH,
		OriginalSize: len(data),
		OutputSize:   out.Len(),
		Frames:       len(outImages),
		Colors:       len(globalPalette),
	}, nil
}

func encodeStaticGIF(out *bytes.Buffer, src *image.NRGBA, quality int) (int, error) {
	snapped := cloneNRGBA(src)
	hasTrans := snapBinaryAlpha(snapped)

	maxColors := GIFColorsForQuality(quality)
	paletted := quantizeNRGBA(snapped, maxColors, quantizeOptions{
		dither:             true,
		reserveTransparent: hasTrans,
	})

	g := &gif.GIF{
		Image: []*image.Paletted{paletted},
		Delay: []int{0},
		Config: image.Config{
			ColorModel: paletted.Palette,
			Width:      snapped.Bounds().Dx(),
			Height:     snapped.Bounds().Dy(),
		},
	}
	if err := gif.EncodeAll(out, g); err != nil {
		return 0, fmt.Errorf("encode gif: %w", err)
	}
	return len(paletted.Palette), nil
}

func compositeFirstFrame(src *gif.GIF) *image.NRGBA {
	screenW, screenH := src.Config.Width, src.Config.Height
	if screenW <= 0 || screenH <= 0 {
		screenW = src.Image[0].Bounds().Dx()
		screenH = src.Image[0].Bounds().Dy()
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, screenW, screenH))
	clip := src.Image[0].Bounds().Intersect(canvas.Bounds())
	overlayPaletted(canvas, src.Image[0], clip)
	return canvas
}

func overlayPaletted(dst *image.NRGBA, frame *image.Paletted, clip image.Rectangle) {
	if clip.Empty() {
		return
	}
	palette := make([]color.NRGBA, len(frame.Palette))
	for i, c := range frame.Palette {
		if n, ok := c.(color.NRGBA); ok {
			palette[i] = n
		} else if n, ok := color.NRGBAModel.Convert(c).(color.NRGBA); ok {
			palette[i] = n
		}
	}
	fb := frame.Bounds()
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		srcRow := (y - fb.Min.Y) * frame.Stride
		dstRow := y * dst.Stride
		for x := clip.Min.X; x < clip.Max.X; x++ {
			idx := int(frame.Pix[srcRow+(x-fb.Min.X)])
			if idx >= len(palette) {
				continue
			}
			c := palette[idx]
			if c.A == 0 {
				continue
			}
			d := dstRow + x*4
			dst.Pix[d] = c.R
			dst.Pix[d+1] = c.G
			dst.Pix[d+2] = c.B
			dst.Pix[d+3] = c.A
		}
	}
}

func cloneNRGBA(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

func snapBinaryAlpha(img *image.NRGBA) bool {
	hasTrans := false
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] < 128 {
			img.Pix[i] = 0
			img.Pix[i+1] = 0
			img.Pix[i+2] = 0
			img.Pix[i+3] = 0
			hasTrans = true
		} else {
			img.Pix[i+3] = 255
		}
	}
	return hasTrans
}

func clearRect(img *image.NRGBA, rect image.Rectangle) {
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		start := y*img.Stride + rect.Min.X*4
		end := y*img.Stride + rect.Max.X*4
		clear(img.Pix[start:end])
	}
}

func copyRect(img *image.NRGBA, rect image.Rectangle, buf []byte) []byte {
	rowBytes := rect.Dx() * 4
	need := rowBytes * rect.Dy()
	if cap(buf) < need {
		buf = make([]byte, need)
	}
	buf = buf[:need]
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		srcStart := y*img.Stride + rect.Min.X*4
		dstStart := (y - rect.Min.Y) * rowBytes
		copy(buf[dstStart:dstStart+rowBytes], img.Pix[srcStart:srcStart+rowBytes])
	}
	return buf
}

func restoreRect(img *image.NRGBA, rect image.Rectangle, buf []byte) {
	rowBytes := rect.Dx() * 4
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		dstStart := y*img.Stride + rect.Min.X*4
		srcStart := (y - rect.Min.Y) * rowBytes
		copy(img.Pix[dstStart:dstStart+rowBytes], buf[srcStart:srcStart+rowBytes])
	}
}
