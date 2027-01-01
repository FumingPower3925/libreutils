package docconv

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Image kinds.
const (
	mimePNG  = "image/png"
	mimeJPEG = "image/jpeg"
)

var errImage = errors.New("the picture is not a PNG or JPEG image")

// probeImage recognises a PNG or JPEG file and reads its size.
func probeImage(data []byte) (mime string, w, h int, err error) {
	switch {
	case len(data) >= 33 && bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) && string(data[12:16]) == "IHDR" && binary.BigEndian.Uint32(data[8:]) == 13:
		w, h = int(binary.BigEndian.Uint32(data[16:])), int(binary.BigEndian.Uint32(data[20:]))
		mime = mimePNG
	case len(data) >= 4 && data[0] == 0xFF && data[1] == 0xD8:
		mime = mimeJPEG
		pos := 2
		for steps := 0; pos+4 <= len(data) && steps < 1000; steps++ {
			if data[pos] != 0xFF {
				return "", 0, 0, errImage
			}
			marker := data[pos+1]
			if marker == 0xFF {
				pos++
				continue
			}
			if marker == 0xD8 || marker == 0x01 || marker >= 0xD0 && marker <= 0xD7 {
				pos += 2
				continue
			}
			n := int(binary.BigEndian.Uint16(data[pos+2:]))
			if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
				if pos+9 > len(data) || n < 8 {
					return "", 0, 0, errImage
				}
				h, w = int(binary.BigEndian.Uint16(data[pos+5:])), int(binary.BigEndian.Uint16(data[pos+7:]))
				break
			}
			if marker == 0xDA {
				return "", 0, 0, errImage
			}
			pos += 2 + n
		}
	default:
		return "", 0, 0, errImage
	}
	if w < 1 || h < 1 || w > 16384 || h > 16384 || w*h > MaxImagePixels {
		return "", 0, 0, fmt.Errorf("the picture is %d by %d pixels, which is out of range", w, h)
	}
	return mime, w, h, nil
}

// newImage checks a picture and describes it.
func newImage(data []byte, alt string) (*Image, error) {
	if len(data) > MaxImageBytes {
		return nil, fmt.Errorf("a picture is %s; the limit is %s", mibOf(len(data)), mibOf(MaxImageBytes))
	}
	mime, w, h, err := probeImage(data)
	if err != nil {
		return nil, err
	}
	return &Image{Data: data, Mime: mime, Width: w, Height: h, Alt: alt}, nil
}

func mibOf(n int) string { return fmt.Sprintf("%d MiB", n>>20) }

// jpegComponents returns the number of colour components of a JPEG.
func jpegComponents(data []byte) int {
	pos := 2
	for steps := 0; pos+4 <= len(data) && steps < 1000; steps++ {
		if data[pos] != 0xFF {
			return 0
		}
		marker := data[pos+1]
		if marker == 0xFF {
			pos++
			continue
		}
		if marker == 0xD8 || marker == 0x01 || marker >= 0xD0 && marker <= 0xD7 {
			pos += 2
			continue
		}
		n := int(binary.BigEndian.Uint16(data[pos+2:]))
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			if pos+10 > len(data) {
				return 0
			}
			return int(data[pos+9])
		}
		pos += 2 + n
	}
	return 0
}

// rawPixels holds 8-bit pixels: one byte for each pixel of gray, or three of RGB.
type rawPixels struct {
	w, h   int
	colors int
	data   []byte
}

// decodePNG reads a PNG that is not interlaced into 8-bit pixels, with
// transparency composited over white. It is the twin of decodePNG in the script.
func decodePNG(data []byte) (*rawPixels, error) {
	_, w, h, err := probeImage(data)
	if err != nil {
		return nil, err
	}
	depth, ctype, interlace := int(data[24]), int(data[25]), int(data[28])
	if interlace != 0 {
		return nil, errors.New("interlaced PNG pictures are not supported")
	}
	channels := map[int]int{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[ctype]
	valid := map[int][]int{0: {1, 2, 4, 8, 16}, 2: {8, 16}, 3: {1, 2, 4, 8}, 4: {8, 16}, 6: {8, 16}}
	okDepth := false
	for _, d := range valid[ctype] {
		okDepth = okDepth || d == depth
	}
	if channels == 0 || !okDepth {
		return nil, errors.New("the PNG picture has an unsupported colour type")
	}
	var idat, plte, trns []byte
	pos := 8
	for pos+12 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos:]))
		if n < 0 || pos+12+n > len(data) {
			return nil, errors.New("the PNG picture is damaged")
		}
		body := data[pos+8 : pos+8+n]
		switch string(data[pos+4 : pos+8]) {
		case "IDAT":
			if len(idat)+len(body) > MaxImageBytes {
				return nil, errors.New("the PNG picture is too large")
			}
			idat = append(idat, body...)
		case "PLTE":
			plte = body
		case "tRNS":
			trns = body
		}
		pos += 12 + n
	}
	bitsPerPixel := depth * channels
	stride := (w*bitsPerPixel + 7) / 8
	want := (stride + 1) * h
	if want > 96<<20 {
		return nil, errors.New("the PNG picture is too large to place in a PDF")
	}
	zr, err := zlib.NewReader(bytes.NewReader(idat))
	if err != nil {
		return nil, errors.New("the PNG picture is damaged")
	}
	raw, err := io.ReadAll(io.LimitReader(zr, int64(want)+1))
	if err != nil || len(raw) != want {
		return nil, errors.New("the PNG picture is damaged")
	}
	// Undo the filters.
	bpp := max(1, bitsPerPixel/8)
	rows := make([]byte, stride*h)
	for y := range h {
		filter := raw[y*(stride+1)]
		line := raw[y*(stride+1)+1 : (y+1)*(stride+1)]
		cur := rows[y*stride : (y+1)*stride]
		var prev []byte
		if y > 0 {
			prev = rows[(y-1)*stride : y*stride]
		}
		for i := range stride {
			var a, b, c int
			if i >= bpp {
				a = int(cur[i-bpp])
			}
			if prev != nil {
				b = int(prev[i])
				if i >= bpp {
					c = int(prev[i-bpp])
				}
			}
			var add int
			switch filter {
			case 0:
			case 1:
				add = a
			case 2:
				add = b
			case 3:
				add = (a + b) / 2
			case 4:
				p := a + b - c
				pa, pb, pc := abs(p-a), abs(p-b), abs(p-c)
				switch {
				case pa <= pb && pa <= pc:
					add = a
				case pb <= pc:
					add = b
				default:
					add = c
				}
			default:
				return nil, errors.New("the PNG picture is damaged")
			}
			cur[i] = line[i] + byte(add)
		}
	}
	sample := func(y, x, ch int) int {
		row := rows[y*stride:]
		idx := x*channels + ch
		switch depth {
		case 16:
			return int(row[idx*2])<<8 | int(row[idx*2+1])
		case 8:
			return int(row[idx])
		}
		bit := idx * depth
		return int(row[bit/8]>>(8-depth-bit%8)) & (1<<depth - 1)
	}
	out := &rawPixels{w: w, h: h, colors: 3, data: make([]byte, w*h*3)}
	if ctype == 0 || ctype == 4 {
		out.colors = 1
		out.data = make([]byte, w*h)
	}
	maxv := 1<<depth - 1
	scale := func(v int) int { return v * 255 / maxv }
	over := func(c, alpha int) byte { return byte((c*alpha + 255*(255-alpha) + 127) / 255) }
	for y := range h {
		for x := range w {
			o := (y*w + x) * out.colors
			switch ctype {
			case 0:
				out.data[o] = byte(scale(sample(y, x, 0)))
			case 2:
				for c := range 3 {
					out.data[o+c] = byte(scale(sample(y, x, c)))
				}
			case 3:
				i := sample(y, x, 0)
				if (i+1)*3 > len(plte) {
					return nil, errors.New("the PNG picture is damaged")
				}
				alpha := 255
				if i < len(trns) {
					alpha = int(trns[i])
				}
				for c := range 3 {
					out.data[o+c] = over(int(plte[i*3+c]), alpha)
				}
			case 4:
				out.data[o] = over(scale(sample(y, x, 0)), scale(sample(y, x, 1)))
			case 6:
				alpha := scale(sample(y, x, 3))
				for c := range 3 {
					out.data[o+c] = over(scale(sample(y, x, c)), alpha)
				}
			}
		}
	}
	return out, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
