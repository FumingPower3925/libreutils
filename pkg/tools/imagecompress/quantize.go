package imagecompress

import (
	"image"
	"image/color"
	"slices"
)

// PNGColorsForQuality maps the 1..100 quality slider to the target PNG palette
// color count. Quality 100 returns 0, selecting lossless PNG encoding. Zero
// selects DefaultQuality.
func PNGColorsForQuality(quality int) int {
	if quality <= 0 {
		quality = DefaultQuality
	}
	if quality >= 100 {
		return 0
	}
	return paletteColorsForQuality(quality)
}

// GIFColorsForQuality maps the 1..100 quality slider to the target GIF palette
// color count (16..256). Zero selects DefaultQuality.
func GIFColorsForQuality(quality int) int {
	if quality <= 0 {
		quality = DefaultQuality
	}
	return paletteColorsForQuality(min(quality, 100))
}

func paletteColorsForQuality(quality int) int {
	switch {
	case quality >= 90:
		return 256
	case quality >= 75:
		return 128 + (quality-75)*128/15
	case quality >= 50:
		return 64 + (quality-50)*64/25
	case quality >= 25:
		return 32 + (quality-25)*32/25
	case quality >= 1:
		return 16 + (quality-1)*16/24
	default:
		return 16
	}
}

type quantizeOptions struct {
	dither             bool
	reserveTransparent bool
}

type colorBin struct {
	sumR, sumG, sumB, sumA uint64
	count                  uint64
	r, g, b, a             uint8
}

type colorBox struct {
	start, end int
	count      uint64
	channel    int
	spread     int64
	score      int64
}

// quantizeNRGBA reduces src to at most maxColors RGBA palette entries,
// preserving full 8-bit semi-transparency for PNG tRNS chunks.
func quantizeNRGBA(src *image.NRGBA, maxColors int, opts quantizeOptions) *image.Paletted {
	maxColors = max(2, min(maxColors, 256))

	// Fast path: if the image already fits within maxColors distinct RGBA
	// values, build an exact palette with zero quantization error.
	if !opts.reserveTransparent {
		if pal, ok := exactPalette(src, maxColors); ok {
			return mapPixels(src, pal, false)
		}
	}

	bins := buildHistogram([]*image.NRGBA{src}, opts.reserveTransparent)
	targetOpaque := maxColors
	if opts.reserveTransparent {
		targetOpaque = max(1, maxColors-1)
	}
	pal := buildPaletteFromBins(bins, targetOpaque, opts.reserveTransparent)
	return mapPixels(src, pal, opts.dither)
}

func exactPalette(src *image.NRGBA, maxColors int) ([]color.NRGBA, bool) {
	seen := make(map[uint32]struct{}, min(maxColors+1, 256))
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := range h {
		row := src.Pix[y*src.Stride : y*src.Stride+4*w]
		for i := 0; i < len(row); i += 4 {
			r, g, bl, a := row[i], row[i+1], row[i+2], row[i+3]
			if a == 0 {
				r, g, bl = 0, 0, 0
			}
			key := uint32(r)<<24 | uint32(g)<<16 | uint32(bl)<<8 | uint32(a)
			if _, ok := seen[key]; !ok {
				if len(seen) >= maxColors {
					return nil, false
				}
				seen[key] = struct{}{}
			}
		}
	}
	pal := make([]color.NRGBA, 0, len(seen))
	for key := range seen {
		pal = append(pal, color.NRGBA{
			R: uint8(key >> 24),
			G: uint8(key >> 16),
			B: uint8(key >> 8),
			A: uint8(key),
		})
	}
	sortPalette(pal, false)
	return pal, true
}

// buildHistogram collects a 5-bit-per-channel RGBA histogram across one or
// more frames. When skipTransparent is true, fully transparent pixels are left
// out because index 0 is reserved for transparency.
func buildHistogram(frames []*image.NRGBA, skipTransparent bool) []colorBin {
	var totalPixels int64
	for _, f := range frames {
		b := f.Bounds()
		totalPixels += int64(b.Dx()) * int64(b.Dy())
	}
	// Subsample very large multi-frame animations so palette construction
	// stays fast in WebAssembly while visiting every frame.
	step := 1
	if totalPixels > 2_000_000 {
		step = int(totalPixels / 2_000_000)
	}

	index := make(map[uint32]int, 4096)
	bins := make([]colorBin, 0, 4096)

	for _, f := range frames {
		b := f.Bounds()
		w, h := b.Dx(), b.Dy()
		for y := range h {
			row := f.Pix[y*f.Stride : y*f.Stride+4*w]
			for x := 0; x < w; x += step {
				i := x * 4
				r, g, bl, a := row[i], row[i+1], row[i+2], row[i+3]
				if a == 0 {
					if skipTransparent {
						continue
					}
					r, g, bl = 0, 0, 0
				}
				key := uint32(r>>3)<<15 | uint32(g>>3)<<10 | uint32(bl>>3)<<5 | uint32(a>>3)
				pos, ok := index[key]
				if !ok {
					pos = len(bins)
					index[key] = pos
					bins = append(bins, colorBin{})
				}
				bin := &bins[pos]
				bin.sumR += uint64(r)
				bin.sumG += uint64(g)
				bin.sumB += uint64(bl)
				bin.sumA += uint64(a)
				bin.count++
			}
		}
	}

	for i := range bins {
		c := bins[i].count
		bins[i].r = uint8((bins[i].sumR + c/2) / c)
		bins[i].g = uint8((bins[i].sumG + c/2) / c)
		bins[i].b = uint8((bins[i].sumB + c/2) / c)
		bins[i].a = uint8((bins[i].sumA + c/2) / c)
	}
	return bins
}

func buildPaletteFromBins(bins []colorBin, maxColors int, reserveTransparent bool) []color.NRGBA {
	if len(bins) == 0 {
		if reserveTransparent {
			return []color.NRGBA{{A: 0}, {R: 0, G: 0, B: 0, A: 255}}
		}
		return []color.NRGBA{{A: 0}}
	}

	var centroids []color.NRGBA
	if len(bins) <= maxColors {
		centroids = make([]color.NRGBA, len(bins))
		for i, bin := range bins {
			centroids[i] = color.NRGBA{R: bin.r, G: bin.g, B: bin.b, A: bin.a}
		}
	} else {
		boxes := make([]colorBox, 1, maxColors)
		boxes[0] = makeBox(bins, 0, len(bins))

		for len(boxes) < maxColors {
			bestIdx := -1
			var bestScore int64
			for i := range boxes {
				if boxes[i].end-boxes[i].start < 2 || boxes[i].spread == 0 {
					continue
				}
				if bestIdx == -1 || boxes[i].score > bestScore {
					bestIdx = i
					bestScore = boxes[i].score
				}
			}
			if bestIdx == -1 {
				break
			}
			left, right := splitBox(bins, boxes[bestIdx])
			boxes[bestIdx] = left
			boxes = append(boxes, right)
		}

		centroids = make([]color.NRGBA, len(boxes))
		for i, box := range boxes {
			centroids[i] = boxMean(bins[box.start:box.end])
		}
		refineKMeans(bins, centroids, 3)
	}

	if reserveTransparent {
		// Force all generated colors opaque when index 0 is reserved for GIF
		// binary transparency.
		for i := range centroids {
			centroids[i].A = 255
		}
		centroids = deduplicatePalette(centroids)
		out := make([]color.NRGBA, 0, len(centroids)+1)
		out = append(out, color.NRGBA{A: 0})
		out = append(out, centroids...)
		sortPalette(out, true)
		return out
	}

	centroids = deduplicatePalette(centroids)
	sortPalette(centroids, false)
	return centroids
}

func makeBox(bins []colorBin, start, end int) colorBox {
	minR, maxR := uint8(255), uint8(0)
	minG, maxG := uint8(255), uint8(0)
	minB, maxB := uint8(255), uint8(0)
	minA, maxA := uint8(255), uint8(0)
	var count, sumA uint64
	for i := start; i < end; i++ {
		b := bins[i]
		minR, maxR = min(minR, b.r), max(maxR, b.r)
		minG, maxG = min(minG, b.g), max(maxG, b.g)
		minB, maxB = min(minB, b.b), max(maxB, b.b)
		minA, maxA = min(minA, b.a), max(maxA, b.a)
		count += b.count
		sumA += uint64(b.a) * b.count
	}
	avgA := int64(255)
	if count > 0 {
		avgA = max(1, int64(sumA/count))
	}
	// Weight RGB spread by perceptual sensitivity and average opacity, and
	// give alpha strong weight so semi-transparent pixels stay distinct.
	sR := int64(maxR-minR) * 2 * avgA / 255
	sG := int64(maxG-minG) * 4 * avgA / 255
	sB := int64(maxB-minB) * 1 * avgA / 255
	sA := int64(maxA-minA) * 4

	channel := 0
	spread := sR
	if sG > spread {
		channel, spread = 1, sG
	}
	if sB > spread {
		channel, spread = 2, sB
	}
	if sA > spread {
		channel, spread = 3, sA
	}
	return colorBox{
		start:   start,
		end:     end,
		count:   count,
		channel: channel,
		spread:  spread,
		score:   spread * spread * int64(min(count, 1<<30)),
	}
}

func splitBox(bins []colorBin, box colorBox) (colorBox, colorBox) {
	sub := bins[box.start:box.end]
	switch box.channel {
	case 0:
		slices.SortFunc(sub, func(a, b colorBin) int { return int(a.r) - int(b.r) })
	case 1:
		slices.SortFunc(sub, func(a, b colorBin) int { return int(a.g) - int(b.g) })
	case 2:
		slices.SortFunc(sub, func(a, b colorBin) int { return int(a.b) - int(b.b) })
	default:
		slices.SortFunc(sub, func(a, b colorBin) int { return int(a.a) - int(b.a) })
	}

	half := box.count / 2
	var acc uint64
	mid := 1
	for i := range len(sub) - 1 {
		acc += sub[i].count
		mid = i + 1
		if acc >= half {
			break
		}
	}
	return makeBox(bins, box.start, box.start+mid), makeBox(bins, box.start+mid, box.end)
}

func boxMean(sub []colorBin) color.NRGBA {
	var sumR, sumG, sumB, sumA, count uint64
	for _, b := range sub {
		sumR += b.sumR
		sumG += b.sumG
		sumB += b.sumB
		sumA += b.sumA
		count += b.count
	}
	if count == 0 {
		return color.NRGBA{}
	}
	a := uint8((sumA + count/2) / count)
	if a == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: uint8((sumR + count/2) / count),
		G: uint8((sumG + count/2) / count),
		B: uint8((sumB + count/2) / count),
		A: a,
	}
}

func refineKMeans(bins []colorBin, centroids []color.NRGBA, iterations int) {
	k := len(centroids)
	if k <= 1 || len(bins) == 0 {
		return
	}
	sumR := make([]uint64, k)
	sumG := make([]uint64, k)
	sumB := make([]uint64, k)
	sumA := make([]uint64, k)
	counts := make([]uint64, k)

	for range iterations {
		clear(sumR)
		clear(sumG)
		clear(sumB)
		clear(sumA)
		clear(counts)

		for _, b := range bins {
			idx := nearestIndex(centroids, b.r, b.g, b.b, b.a, 0)
			sumR[idx] += b.sumR
			sumG[idx] += b.sumG
			sumB[idx] += b.sumB
			sumA[idx] += b.sumA
			counts[idx] += b.count
		}
		for i := range k {
			c := counts[i]
			if c == 0 {
				continue
			}
			a := uint8((sumA[i] + c/2) / c)
			if a == 0 {
				centroids[i] = color.NRGBA{}
				continue
			}
			centroids[i] = color.NRGBA{
				R: uint8((sumR[i] + c/2) / c),
				G: uint8((sumG[i] + c/2) / c),
				B: uint8((sumB[i] + c/2) / c),
				A: a,
			}
		}
	}
}

func deduplicatePalette(pal []color.NRGBA) []color.NRGBA {
	seen := make(map[uint32]struct{}, len(pal))
	out := pal[:0]
	for _, c := range pal {
		if c.A == 0 {
			c = color.NRGBA{}
		}
		key := uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, c)
	}
	return out
}

// sortPalette orders transparent and translucent entries before opaque ones
// (minimizing the PNG tRNS chunk length) and sorts opaque colors by luminance.
func sortPalette(pal []color.NRGBA, keepZero bool) {
	sub := pal
	if keepZero && len(pal) > 1 {
		sub = pal[1:]
	}
	slices.SortFunc(sub, func(a, b color.NRGBA) int {
		if a.A != b.A {
			return int(a.A) - int(b.A)
		}
		la := 299*int(a.R) + 587*int(a.G) + 114*int(a.B)
		lb := 299*int(b.R) + 587*int(b.G) + 114*int(b.B)
		if la != lb {
			return la - lb
		}
		if a.R != b.R {
			return int(a.R) - int(b.R)
		}
		if a.G != b.G {
			return int(a.G) - int(b.G)
		}
		return int(a.B) - int(b.B)
	})
}

// rgbaDistSq computes a perceptual 4D RGBA squared distance by comparing the
// two colors composited over black and over white. Two fully transparent
// pixels have distance 0 regardless of their hidden RGB channels.
func rgbaDistSq(r1, g1, b1, a1, r2, g2, b2, a2 uint8) int64 {
	if a1 == 255 && a2 == 255 {
		dr := int64(r1) - int64(r2)
		dg := int64(g1) - int64(g2)
		db := int64(b1) - int64(b2)
		// Scaled to match the general formula when a1=a2=255 (factor 2*255^2).
		return (dr*dr*2 + dg*dg*4 + db*db) * 130050
	}
	da := int64(a2) - int64(a1)
	dAlpha := 255 * da

	drB := int64(r1)*int64(a1) - int64(r2)*int64(a2)
	dgB := int64(g1)*int64(a1) - int64(g2)*int64(a2)
	dbB := int64(b1)*int64(a1) - int64(b2)*int64(a2)

	drW := drB + dAlpha
	dgW := dgB + dAlpha
	dbW := dbB + dAlpha

	return 2*(drB*drB+drW*drW) + 4*(dgB*dgB+dgW*dgW) + (dbB*dbB + dbW*dbW)
}

func nearestIndex(pal []color.NRGBA, r, g, b, a uint8, startIdx int) int {
	best := startIdx
	bestDist := int64(1<<62 - 1)
	for i := startIdx; i < len(pal); i++ {
		c := pal[i]
		d := rgbaDistSq(r, g, b, a, c.R, c.G, c.B, c.A)
		if d < bestDist {
			bestDist = d
			best = i
			if d == 0 {
				break
			}
		}
	}
	return best
}

type cacheEntry struct {
	key   uint32
	index uint8
	valid bool
}

type paletteLookup struct {
	pal      []color.NRGBA
	startIdx int
	cache    [4096]cacheEntry
}

func newPaletteLookup(pal []color.NRGBA, startIdx int) *paletteLookup {
	return &paletteLookup{pal: pal, startIdx: startIdx}
}

func (l *paletteLookup) lookup(r, g, b, a uint8) uint8 {
	if a == 0 {
		r, g, b = 0, 0, 0
	}
	key := uint32(r)<<24 | uint32(g)<<16 | uint32(b)<<8 | uint32(a)
	slot := ((key * 2654435761) >> 20) & 4095
	entry := &l.cache[slot]
	if entry.valid && entry.key == key {
		return entry.index
	}
	idx := uint8(nearestIndex(l.pal, r, g, b, a, l.startIdx))
	entry.key = key
	entry.index = idx
	entry.valid = true
	return idx
}

func toColorPalette(pal []color.NRGBA) color.Palette {
	out := make(color.Palette, len(pal))
	for i, c := range pal {
		out[i] = c
	}
	return out
}

func clampByte(v int32) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func clampErr(v int32) int32 {
	const limit = 40
	if v < -limit {
		return -limit
	}
	if v > limit {
		return limit
	}
	return v
}

func mapPixels(src *image.NRGBA, pal []color.NRGBA, dither bool) *image.Paletted {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewPaletted(image.Rect(0, 0, w, h), toColorPalette(pal))
	lookup := newPaletteLookup(pal, 0)

	if !dither {
		for y := range h {
			in := src.Pix[y*src.Stride : y*src.Stride+4*w]
			out := dst.Pix[y*dst.Stride : y*dst.Stride+w]
			for x := range w {
				i := x * 4
				out[x] = lookup.lookup(in[i], in[i+1], in[i+2], in[i+3])
			}
		}
		return dst
	}

	// Detect whether any palette color has semi-transparency so we never
	// diffuse alpha error on fully opaque images.
	hasSemiAlpha := false
	for _, c := range pal {
		if c.A > 0 && c.A < 255 {
			hasSemiAlpha = true
			break
		}
	}

	// Gentle, clamped Floyd-Steinberg error diffusion (50% error weight) for
	// smooth gradients without noisy speckle that hurts PNG deflate ratios.
	strideErr := (w + 2) * 4
	curErr := make([]int32, strideErr)
	nextErr := make([]int32, strideErr)

	for y := range h {
		clear(nextErr)
		in := src.Pix[y*src.Stride : y*src.Stride+4*w]
		out := dst.Pix[y*dst.Stride : y*dst.Stride+w]

		for x := range w {
			i := x * 4
			origA := in[i+3]
			if origA == 0 {
				out[x] = lookup.lookup(0, 0, 0, 0)
				continue
			}

			eIdx := (x + 1) * 4
			r := clampByte(int32(in[i]) + curErr[eIdx]/32)
			g := clampByte(int32(in[i+1]) + curErr[eIdx+1]/32)
			bl := clampByte(int32(in[i+2]) + curErr[eIdx+2]/32)
			a := origA
			if hasSemiAlpha {
				a = clampByte(int32(origA) + curErr[eIdx+3]/32)
				if a == 0 {
					a = 1
				}
			}

			idx := lookup.lookup(r, g, bl, a)
			out[x] = idx
			chosen := pal[idx]

			errR := clampErr(int32(r) - int32(chosen.R))
			errG := clampErr(int32(g) - int32(chosen.G))
			errB := clampErr(int32(bl) - int32(chosen.B))
			var errA int32
			if hasSemiAlpha {
				errA = clampErr(int32(a) - int32(chosen.A))
			}
			// Dead-zone: skip diffusing tiny errors so flat and smooth regions
			// form long identical-index runs that Deflate compresses tightly.
			if errR >= -5 && errR <= 5 && errG >= -5 && errG <= 5 && errB >= -5 && errB <= 5 && errA >= -5 && errA <= 5 {
				continue
			}

			// Classic 7/16, 3/16, 5/16, 1/16 weights divided by 32 (= 50% strength).
			right := eIdx + 4
			curErr[right] += errR * 7
			curErr[right+1] += errG * 7
			curErr[right+2] += errB * 7
			curErr[right+3] += errA * 7

			blIdx := eIdx - 4
			nextErr[blIdx] += errR * 3
			nextErr[blIdx+1] += errG * 3
			nextErr[blIdx+2] += errB * 3
			nextErr[blIdx+3] += errA * 3

			nextErr[eIdx] += errR * 5
			nextErr[eIdx+1] += errG * 5
			nextErr[eIdx+2] += errB * 5
			nextErr[eIdx+3] += errA * 5

			nextErr[right] += errR
			nextErr[right+1] += errG
			nextErr[right+2] += errB
			nextErr[right+3] += errA
		}
		curErr, nextErr = nextErr, curErr
	}

	return dst
}
