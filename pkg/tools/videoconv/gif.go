package videoconv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

// GIFFrame is one RGBA frame to encode into an animated GIF.
type GIFFrame struct {
	RGBA    []byte // 4 * width * height bytes
	DelayCs int    // delay in centiseconds (1/100 s), clamped to >= 2
}

// GIFInfo summarizes an inspected GIF87a/GIF89a file.
type GIFInfo struct {
	Version     string
	Width       int
	Height      int
	FrameCount  int
	DurationSec float64
	HasNetscape bool
}

// EncodeGIF builds a deterministic GIF89a animated GIF using median-cut 256-color
// quantization and LZW compression, enforcing the hard 480px / 15fps / 30s caps.
func EncodeGIF(width, height int, frames []GIFFrame) ([]byte, error) {
	if width <= 0 || height <= 0 || width > MaxGIFDimension || height > MaxGIFDimension {
		return nil, fmt.Errorf("%w: GIF dimensions %dx%d exceed %dpx cap", ErrInvalidArg, width, height, MaxGIFDimension)
	}
	if len(frames) == 0 {
		return nil, fmt.Errorf("%w: at least one frame is required", ErrInvalidArg)
	}
	if len(frames) > MaxGIFFrames {
		return nil, ErrGIFTooLong
	}
	pixelCount := width * height
	totalCs := 0
	for i, f := range frames {
		if len(f.RGBA) != pixelCount*4 {
			return nil, fmt.Errorf("%w: frame %d RGBA length %d != %d", ErrInvalidArg, i, len(f.RGBA), pixelCount*4)
		}
		d := max(f.DelayCs, 2)
		totalCs += d
	}
	if float64(totalCs)/100.0 > MaxGIFDurationSec+0.5 {
		return nil, ErrGIFTooLong
	}

	palette := buildMedianCutPalette(frames, pixelCount, 256)

	var out bytes.Buffer
	out.WriteString("GIF89a")
	// Logical Screen Descriptor
	writeLE16(&out, uint16(width))
	writeLE16(&out, uint16(height))
	out.WriteByte(0xF7) // Global Color Table flag (1), color res (7), sort (0), size (7 -> 256)
	out.WriteByte(0)    // background color index
	out.WriteByte(0)    // pixel aspect ratio

	// Global Color Table (256 * 3 bytes)
	out.Write(palette)

	// Netscape 2.0 looping application extension (infinite loop)
	out.Write([]byte{
		0x21, 0xFF, 0x0B,
		'N', 'E', 'T', 'S', 'C', 'A', 'P', 'E', '2', '.', '0',
		0x03, 0x01, 0x00, 0x00, 0x00,
	})

	indices := make([]byte, pixelCount)
	for _, f := range frames {
		d := max(f.DelayCs, 2)
		// Graphic Control Extension
		out.Write([]byte{0x21, 0xF9, 0x04, 0x04, byte(d), byte(d >> 8), 0x00, 0x00})
		// Image Descriptor
		out.WriteByte(0x2C)
		writeLE16(&out, 0)
		writeLE16(&out, 0)
		writeLE16(&out, uint16(width))
		writeLE16(&out, uint16(height))
		out.WriteByte(0x00) // no local color table

		mapFrameToPalette(f.RGBA, palette, indices)
		out.WriteByte(8) // LZW minimum code size
		lzwData := encodeLZW(indices, 8)
		writeGIFSubBlocks(&out, lzwData)
	}

	out.WriteByte(0x3B) // GIF Trailer
	return out.Bytes(), nil
}

type rgbPixel struct {
	r, g, b byte
}

// buildMedianCutPalette produces a deterministic 256*3 RGB palette via median-cut.
func buildMedianCutPalette(frames []GIFFrame, pixelCount, maxColors int) []byte {
	totalPixels := len(frames) * pixelCount
	step := max(totalPixels/16384, 1)
	samples := make([]rgbPixel, 0, min(totalPixels, 16384))
	idx := 0
	for _, f := range frames {
		rgba := f.RGBA
		for p := range pixelCount {
			if idx%step == 0 {
				off := p * 4
				samples = append(samples, rgbPixel{r: rgba[off], g: rgba[off+1], b: rgba[off+2]})
			}
			idx++
		}
	}
	if len(samples) == 0 {
		return make([]byte, maxColors*3)
	}

	type bucket struct {
		pixels []rgbPixel
		ch     int
		span   int
	}
	measure := func(px []rgbPixel) (int, int) {
		minR, maxR := px[0].r, px[0].r
		minG, maxG := px[0].g, px[0].g
		minB, maxB := px[0].b, px[0].b
		for _, c := range px[1:] {
			if c.r < minR {
				minR = c.r
			}
			if c.r > maxR {
				maxR = c.r
			}
			if c.g < minG {
				minG = c.g
			}
			if c.g > maxG {
				maxG = c.g
			}
			if c.b < minB {
				minB = c.b
			}
			if c.b > maxB {
				maxB = c.b
			}
		}
		dr, dg, db := int(maxR)-int(minR), int(maxG)-int(minG), int(maxB)-int(minB)
		if dr >= dg && dr >= db {
			return 0, dr
		}
		if dg >= db {
			return 1, dg
		}
		return 2, db
	}

	ch, span := measure(samples)
	buckets := []bucket{{pixels: samples, ch: ch, span: span}}

	for len(buckets) < maxColors {
		bestIdx := -1
		bestSpan := 0
		bestCount := 0
		for i, bk := range buckets {
			if len(bk.pixels) < 2 || bk.span == 0 {
				continue
			}
			if bestIdx == -1 || bk.span > bestSpan || (bk.span == bestSpan && len(bk.pixels) > bestCount) {
				bestIdx = i
				bestSpan = bk.span
				bestCount = len(bk.pixels)
			}
		}
		if bestIdx == -1 {
			break
		}
		bk := buckets[bestIdx]
		splitCh := bk.ch
		slices.SortFunc(bk.pixels, func(a, b rgbPixel) int {
			var av, bv byte
			switch splitCh {
			case 0:
				av, bv = a.r, b.r
			case 1:
				av, bv = a.g, b.g
			default:
				av, bv = a.b, b.b
			}
			if av != bv {
				if av < bv {
					return -1
				}
				return 1
			}
			if a.r != b.r {
				if a.r < b.r {
					return -1
				}
				return 1
			}
			if a.g != b.g {
				if a.g < b.g {
					return -1
				}
				return 1
			}
			if a.b < b.b {
				return -1
			}
			if a.b > b.b {
				return 1
			}
			return 0
		})
		mid := len(bk.pixels) / 2
		leftPx := bk.pixels[:mid]
		rightPx := bk.pixels[mid:]
		lCh, lSpan := measure(leftPx)
		rCh, rSpan := measure(rightPx)
		buckets[bestIdx] = bucket{pixels: leftPx, ch: lCh, span: lSpan}
		buckets = append(buckets, bucket{pixels: rightPx, ch: rCh, span: rSpan})
	}

	palette := make([]byte, maxColors*3)
	for i, bk := range buckets {
		var sumR, sumG, sumB int
		for _, c := range bk.pixels {
			sumR += int(c.r)
			sumG += int(c.g)
			sumB += int(c.b)
		}
		n := len(bk.pixels)
		palette[i*3] = byte((sumR + n/2) / n)
		palette[i*3+1] = byte((sumG + n/2) / n)
		palette[i*3+2] = byte((sumB + n/2) / n)
	}
	return palette
}

func mapFrameToPalette(rgba, palette, out []byte) {
	// Small 15-bit RGB555 cache avoids scanning 256 palette entries for repeated colors.
	var cache [32768]int16
	for i := range cache {
		cache[i] = -1
	}
	nColors := len(palette) / 3
	for p := range out {
		off := p * 4
		r, g, b := int(rgba[off]), int(rgba[off+1]), int(rgba[off+2])
		key := ((r >> 3) << 10) | ((g >> 3) << 5) | (b >> 3)
		if cached := cache[key]; cached >= 0 {
			out[p] = byte(cached)
			continue
		}
		// Quantize representative RGB555 center so Go and JS cache results match identically.
		qr := (r &^ 7) | 4
		qg := (g &^ 7) | 4
		qb := (b &^ 7) | 4
		bestIdx := 0
		bestDist := 1 << 30
		for ci := range nColors {
			dr := qr - int(palette[ci*3])
			dg := qg - int(palette[ci*3+1])
			db := qb - int(palette[ci*3+2])
			d := dr*dr + dg*dg + db*db
			if d < bestDist {
				bestDist = d
				bestIdx = ci
				if d == 0 {
					break
				}
			}
		}
		cache[key] = int16(bestIdx)
		out[p] = byte(bestIdx)
	}
}

// encodeLZW encodes palette indices using standard GIF variable-width LSB-first LZW.
func encodeLZW(indices []byte, minCodeSize int) []byte {
	clearCode := 1 << minCodeSize
	eoiCode := clearCode + 1
	nextCode := eoiCode + 1
	codeSize := minCodeSize + 1

	const tableSize = 8192
	const tableMask = tableSize - 1
	keys := make([]int32, tableSize)
	vals := make([]int16, tableSize)
	resetTable := func() {
		for i := range keys {
			keys[i] = -1
		}
		nextCode = eoiCode + 1
		codeSize = minCodeSize + 1
	}
	resetTable()

	out := make([]byte, 0, len(indices)/2+16)
	var bitBuf uint32
	bitCount := 0
	emit := func(code int) {
		bitBuf |= uint32(code) << bitCount
		bitCount += codeSize
		for bitCount >= 8 {
			out = append(out, byte(bitBuf))
			bitBuf >>= 8
			bitCount -= 8
		}
	}

	emit(clearCode)
	if len(indices) == 0 {
		emit(eoiCode)
		if bitCount > 0 {
			out = append(out, byte(bitBuf))
		}
		return out
	}

	prefix := int(indices[0])
	for i := 1; i < len(indices); i++ {
		k := int(indices[i])
		pair := int32((prefix << 8) | k)
		h := int((uint32(pair)*2654435761)>>19) & tableMask
		found := -1
		for keys[h] != -1 {
			if keys[h] == pair {
				found = int(vals[h])
				break
			}
			h = (h + 1) & tableMask
		}
		if found >= 0 {
			prefix = found
			continue
		}
		emit(prefix)
		if nextCode < 4096 {
			keys[h] = pair
			vals[h] = int16(nextCode)
			if nextCode == (1<<codeSize) && codeSize < 12 {
				codeSize++
			}
			nextCode++
		} else {
			emit(clearCode)
			resetTable()
		}
		prefix = k
	}
	emit(prefix)
	emit(eoiCode)
	if bitCount > 0 {
		out = append(out, byte(bitBuf))
	}
	return out
}

func writeGIFSubBlocks(out *bytes.Buffer, data []byte) {
	for len(data) > 0 {
		n := min(len(data), 255)
		out.WriteByte(byte(n))
		out.Write(data[:n])
		data = data[n:]
	}
	out.WriteByte(0)
}

func writeLE16(b *bytes.Buffer, v uint16) {
	b.WriteByte(byte(v))
	b.WriteByte(byte(v >> 8))
}

// InspectGIF validates a GIF87a/GIF89a byte stream and reports its dimensions,
// frame count, duration and Netscape loop extension presence.
func InspectGIF(data []byte) (GIFInfo, error) {
	if len(data) < 14 {
		return GIFInfo{}, fmt.Errorf("%w: GIF too short", ErrCorrupt)
	}
	ver := string(data[:6])
	if ver != "GIF87a" && ver != "GIF89a" {
		return GIFInfo{}, fmt.Errorf("%w: invalid GIF header %q", ErrCorrupt, ver)
	}
	info := GIFInfo{
		Version: ver,
		Width:   int(binary.LittleEndian.Uint16(data[6:8])),
		Height:  int(binary.LittleEndian.Uint16(data[8:10])),
	}
	packed := data[10]
	pos := 13
	if packed&0x80 != 0 {
		gctSize := 3 * (1 << ((packed & 0x07) + 1))
		if pos+gctSize > len(data) {
			return info, fmt.Errorf("%w: truncated GIF global color table", ErrCorrupt)
		}
		pos += gctSize
	}

	pendingDelayCs := 0
	totalCs := 0
	sawTrailer := false

	for pos < len(data) {
		b := data[pos]
		pos++
		switch b {
		case 0x3B: // Trailer
			sawTrailer = true
			pos = len(data)
		case 0x21: // Extension
			if pos >= len(data) {
				return info, fmt.Errorf("%w: truncated GIF extension", ErrCorrupt)
			}
			label := data[pos]
			pos++
			if label == 0xF9 && pos+6 <= len(data) && data[pos] == 4 {
				pendingDelayCs = int(binary.LittleEndian.Uint16(data[pos+2 : pos+4]))
			}
			if label == 0xFF && pos+12 <= len(data) && data[pos] == 11 {
				if string(data[pos+1:pos+12]) == "NETSCAPE2.0" {
					info.HasNetscape = true
				}
			}
			for pos < len(data) {
				subLen := int(data[pos])
				pos++
				if subLen == 0 {
					break
				}
				if pos+subLen > len(data) {
					return info, fmt.Errorf("%w: truncated GIF extension sub-block", ErrCorrupt)
				}
				pos += subLen
			}
		case 0x2C: // Image Descriptor
			if pos+9 > len(data) {
				return info, fmt.Errorf("%w: truncated GIF image descriptor", ErrCorrupt)
			}
			imgPacked := data[pos+8]
			pos += 9
			if imgPacked&0x80 != 0 {
				lctSize := 3 * (1 << ((imgPacked & 0x07) + 1))
				if pos+lctSize > len(data) {
					return info, fmt.Errorf("%w: truncated GIF local color table", ErrCorrupt)
				}
				pos += lctSize
			}
			if pos >= len(data) {
				return info, fmt.Errorf("%w: truncated GIF LZW min code size", ErrCorrupt)
			}
			pos++ // LZW minimum code size
			for pos < len(data) {
				subLen := int(data[pos])
				pos++
				if subLen == 0 {
					break
				}
				if pos+subLen > len(data) {
					return info, fmt.Errorf("%w: truncated GIF image sub-block", ErrCorrupt)
				}
				pos += subLen
			}
			info.FrameCount++
			if pendingDelayCs <= 0 {
				pendingDelayCs = 10
			}
			totalCs += pendingDelayCs
			pendingDelayCs = 0
		default:
			return info, fmt.Errorf("%w: unexpected GIF block byte 0x%02x", ErrCorrupt, b)
		}
	}

	if !sawTrailer {
		return info, fmt.Errorf("%w: missing GIF 0x3B trailer", ErrCorrupt)
	}
	info.DurationSec = float64(totalCs) / 100.0
	return info, nil
}
