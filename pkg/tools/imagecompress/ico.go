package imagecompress

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

const (
	icoHeaderSize = 6
	icoEntrySize  = 16
	icoMaxSide    = 256
	icoMaxEntries = 256
)

type icoEntry struct {
	width    int
	height   int
	bitCount int
	offset   uint32
	size     uint32
}

func isICO(data []byte) bool {
	if len(data) < icoHeaderSize+icoEntrySize {
		return false
	}
	reserved := binary.LittleEndian.Uint16(data[0:2])
	typ := binary.LittleEndian.Uint16(data[2:4])
	count := binary.LittleEndian.Uint16(data[4:6])
	if reserved != 0 || typ != 1 || count == 0 || count > icoMaxEntries {
		return false
	}
	return len(data) >= icoHeaderSize+int(count)*icoEntrySize
}

func parseBestICOEntry(data []byte) (icoEntry, error) {
	if !isICO(data) {
		return icoEntry{}, ErrUnsupportedFormat
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	var best icoEntry
	found := false

	for i := range count {
		off := icoHeaderSize + i*icoEntrySize
		w := int(data[off])
		if w == 0 {
			w = icoMaxSide
		}
		h := int(data[off+1])
		if h == 0 {
			h = icoMaxSide
		}
		bitCount := int(binary.LittleEndian.Uint16(data[off+6 : off+8]))
		size := binary.LittleEndian.Uint32(data[off+8 : off+12])
		imgOff := binary.LittleEndian.Uint32(data[off+12 : off+16])
		if size == 0 || uint64(imgOff)+uint64(size) > uint64(len(data)) {
			continue
		}
		entry := icoEntry{
			width:    w,
			height:   h,
			bitCount: bitCount,
			offset:   imgOff,
			size:     size,
		}
		if !found || icoBetter(entry, best, data) {
			best = entry
			found = true
		}
	}
	if !found {
		return icoEntry{}, errors.New("ico contains no valid image entries")
	}
	return best, nil
}

func icoBetter(a, b icoEntry, data []byte) bool {
	areaA, areaB := a.width*a.height, b.width*b.height
	if areaA != areaB {
		return areaA > areaB
	}
	if a.bitCount != b.bitCount {
		return a.bitCount > b.bitCount
	}
	aPNG := isPNGSlice(data[a.offset : a.offset+a.size])
	bPNG := isPNGSlice(data[b.offset : b.offset+b.size])
	return aPNG && !bPNG
}

func isPNGSlice(data []byte) bool {
	return len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
}

func decodeICOConfig(data []byte) (image.Config, error) {
	entry, err := parseBestICOEntry(data)
	if err != nil {
		return image.Config{}, err
	}
	payload := data[entry.offset : entry.offset+entry.size]
	if isPNGSlice(payload) {
		return png.DecodeConfig(bytes.NewReader(payload))
	}
	if len(payload) < 40 {
		return image.Config{}, errors.New("truncated ico bitmap header")
	}
	w := int(int32(binary.LittleEndian.Uint32(payload[4:8])))
	rawH := int(int32(binary.LittleEndian.Uint32(payload[8:12])))
	if rawH < 0 {
		rawH = -rawH
	}
	h := rawH / 2
	if w <= 0 || h <= 0 {
		w, h = entry.width, entry.height
	}
	return image.Config{
		ColorModel: color.NRGBAModel,
		Width:      w,
		Height:     h,
	}, nil
}

func decodeICO(data []byte, maxPixels int) (image.Image, error) {
	entry, err := parseBestICOEntry(data)
	if err != nil {
		return nil, err
	}
	payload := data[entry.offset : entry.offset+entry.size]
	if isPNGSlice(payload) {
		cfg, err := png.DecodeConfig(bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("read ico png header: %w", err)
		}
		if err := checkDimensions(cfg.Width, cfg.Height, maxPixels); err != nil {
			return nil, err
		}
		return png.Decode(bytes.NewReader(payload))
	}
	return decodeICODIB(payload, maxPixels)
}

func decodeICODIB(payload []byte, maxPixels int) (image.Image, error) {
	if len(payload) < 40 {
		return nil, errors.New("truncated ico bitmap header")
	}
	hdrSize := binary.LittleEndian.Uint32(payload[0:4])
	if hdrSize < 40 || uint64(hdrSize) > uint64(len(payload)) {
		return nil, errors.New("invalid ico bitmap header size")
	}
	w := int(int32(binary.LittleEndian.Uint32(payload[4:8])))
	rawH := int(int32(binary.LittleEndian.Uint32(payload[8:12])))
	topDown := rawH < 0
	if topDown {
		rawH = -rawH
	}
	h := rawH / 2
	if err := checkDimensions(w, h, maxPixels); err != nil {
		return nil, err
	}
	bpp := int(binary.LittleEndian.Uint16(payload[14:16]))
	compression := binary.LittleEndian.Uint32(payload[16:20])
	if compression != 0 {
		return nil, fmt.Errorf("unsupported ico bitmap compression %d", compression)
	}
	clrUsed := binary.LittleEndian.Uint32(payload[32:36])

	paletteCount := 0
	switch bpp {
	case 1, 4, 8:
		if clrUsed > 0 {
			paletteCount = int(clrUsed)
		} else {
			paletteCount = 1 << bpp
		}
		if paletteCount > 256 {
			return nil, errors.New("invalid ico palette size")
		}
	case 24, 32:
	default:
		return nil, fmt.Errorf("unsupported ico bit depth %d", bpp)
	}

	palEnd := uint64(hdrSize) + uint64(paletteCount)*4
	if palEnd > uint64(len(payload)) {
		return nil, errors.New("truncated ico palette")
	}
	palette := make([]color.NRGBA, paletteCount)
	for i := range paletteCount {
		p := int(hdrSize) + i*4
		palette[i] = color.NRGBA{
			R: payload[p+2],
			G: payload[p+1],
			B: payload[p],
			A: 255,
		}
	}

	xorStride := ((w*bpp + 31) / 32) * 4
	xorEnd := palEnd + uint64(xorStride)*uint64(h)
	if xorEnd > uint64(len(payload)) {
		return nil, errors.New("truncated ico pixel data")
	}
	xorData := payload[palEnd:xorEnd]

	andStride := ((w + 31) / 32) * 4
	var andData []byte
	if xorEnd+uint64(andStride)*uint64(h) <= uint64(len(payload)) {
		andData = payload[xorEnd : xorEnd+uint64(andStride)*uint64(h)]
	}

	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	hasAlpha := false

	for row := range h {
		y := h - 1 - row
		if topDown {
			y = row
		}
		srcRow := xorData[row*xorStride : (row+1)*xorStride]
		for x := range w {
			var c color.NRGBA
			switch bpp {
			case 32:
				p := x * 4
				c = color.NRGBA{R: srcRow[p+2], G: srcRow[p+1], B: srcRow[p], A: srcRow[p+3]}
				if c.A != 0 {
					hasAlpha = true
				}
			case 24:
				p := x * 3
				c = color.NRGBA{R: srcRow[p+2], G: srcRow[p+1], B: srcRow[p], A: 255}
			case 8:
				idx := int(srcRow[x])
				if idx < len(palette) {
					c = palette[idx]
				}
			case 4:
				b := srcRow[x/2]
				var idx int
				if x%2 == 0 {
					idx = int(b >> 4)
				} else {
					idx = int(b & 0x0f)
				}
				if idx < len(palette) {
					c = palette[idx]
				}
			case 1:
				idx := int((srcRow[x/8] >> (7 - uint(x%8))) & 1)
				if idx < len(palette) {
					c = palette[idx]
				}
			}
			dst.SetNRGBA(x, y, c)
		}
	}

	// Apply the 1-bit AND mask for non-32-bit DIBs, or 32-bit DIBs whose alpha
	// channel is completely zeroed.
	if len(andData) > 0 && (bpp < 32 || !hasAlpha) {
		for row := range h {
			y := h - 1 - row
			if topDown {
				y = row
			}
			maskRow := andData[row*andStride : (row+1)*andStride]
			for x := range w {
				transparent := (maskRow[x/8]>>(7-uint(x%8)))&1 != 0
				off := y*dst.Stride + x*4
				if transparent {
					dst.Pix[off+3] = 0
				} else if bpp == 32 && !hasAlpha {
					dst.Pix[off+3] = 255
				}
			}
		}
	}

	return dst, nil
}

// encodeICO writes a standard single-image PNG-in-ICO favicon scaled cleanly
// onto a square transparent canvas (at most 256×256 px).
func encodeICO(img image.Image, opts Options) ([]byte, int, int, int, error) {
	b := img.Bounds()
	origW, origH := b.Dx(), b.Dy()
	side := max(origW, origH)
	switch {
	case opts.MaxWidth > 0 && opts.MaxHeight > 0:
		side = min(opts.MaxWidth, opts.MaxHeight)
	case opts.MaxWidth > 0:
		side = opts.MaxWidth
	case opts.MaxHeight > 0:
		side = opts.MaxHeight
	}
	side = max(1, min(side, icoMaxSide))

	fitW, fitH := FitDimensions(origW, origH, side, side)
	nrgba := toNRGBA(img)
	if fitW != origW || fitH != origH {
		nrgba = downscale(nrgba, fitW, fitH)
	}

	// Center on a square canvas without upscaling small inputs unless
	// explicit square dimensions were requested via MaxWidth/MaxHeight.
	canvasSide := max(fitW, fitH)
	if opts.MaxWidth > 0 || opts.MaxHeight > 0 {
		canvasSide = max(canvasSide, min(side, max(origW, origH)))
	}
	square := nrgba
	if fitW != canvasSide || fitH != canvasSide {
		square = image.NewNRGBA(image.Rect(0, 0, canvasSide, canvasSide))
		offX := (canvasSide - fitW) / 2
		offY := (canvasSide - fitH) / 2
		draw.Draw(square, image.Rect(offX, offY, offX+fitW, offY+fitH), nrgba, image.Point{}, draw.Src)
	}

	var pngBuf bytes.Buffer
	colors, err := writePNG(&pngBuf, square, opts.Quality)
	if err != nil {
		return nil, 0, 0, 0, fmt.Errorf("encode ico png payload: %w", err)
	}

	dimByte := uint8(canvasSide)
	if canvasSide == icoMaxSide {
		dimByte = 0
	}

	var out bytes.Buffer
	out.Grow(icoHeaderSize + icoEntrySize + pngBuf.Len())
	var hdr [icoHeaderSize + icoEntrySize]byte
	// ICONDIR
	binary.LittleEndian.PutUint16(hdr[0:2], 0)
	binary.LittleEndian.PutUint16(hdr[2:4], 1)
	binary.LittleEndian.PutUint16(hdr[4:6], 1)
	// ICONDIRENTRY
	hdr[6] = dimByte
	hdr[7] = dimByte
	hdr[8] = 0 // colorCount (0 for >= 256 / PNG)
	hdr[9] = 0
	binary.LittleEndian.PutUint16(hdr[10:12], 1)
	binary.LittleEndian.PutUint16(hdr[12:14], 32)
	binary.LittleEndian.PutUint32(hdr[14:18], uint32(pngBuf.Len()))
	binary.LittleEndian.PutUint32(hdr[18:22], icoHeaderSize+icoEntrySize)

	out.Write(hdr[:])
	out.Write(pngBuf.Bytes())
	return out.Bytes(), canvasSide, canvasSide, colors, nil
}
