package imagecompress

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
)

// Format identifies output image encoding.
type Format string

const (
	FormatAuto Format = "auto"
	FormatJPEG Format = "jpeg"
	FormatPNG  Format = "png"
)

// Options controls re-encoding and optional proportional resizing.
type Options struct {
	Format    Format
	Quality   int // 1..100 for JPEG (default 82)
	MaxWidth  int // 0 keeps original width
	MaxHeight int // 0 keeps original height
}

// Result contains the compressed image bytes and dimensions.
type Result struct {
	Data         []byte
	Format       Format
	OrigWidth    int
	OrigHeight   int
	Width        int
	Height       int
	OriginalSize int
	OutputSize   int
}

// Compress decodes a JPEG or PNG image, optionally resizes it proportionally,
// and re-encodes it with the requested quality/format.
func Compress(data []byte, opts Options) (*Result, error) {
	if len(data) == 0 {
		return nil, errors.New("empty image input")
	}

	img, detectedFmt, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}

	origBounds := img.Bounds()
	origW, origH := origBounds.Dx(), origBounds.Dy()
	if origW <= 0 || origH <= 0 {
		return nil, errors.New("invalid image dimensions")
	}

	targetW, targetH := fitDimensions(origW, origH, opts.MaxWidth, opts.MaxHeight)
	if targetW != origW || targetH != origH {
		img = resizeBilinear(img, targetW, targetH)
	}

	outFmt := opts.Format
	if outFmt == "" || outFmt == FormatAuto {
		switch strings.ToLower(detectedFmt) {
		case "png":
			outFmt = FormatPNG
		default:
			outFmt = FormatJPEG
		}
	}

	var out bytes.Buffer
	switch outFmt {
	case FormatJPEG:
		q := opts.Quality
		if q <= 0 {
			q = 82
		}
		if q > 100 {
			q = 100
		}
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, fmt.Errorf("encode jpeg: %w", err)
		}
	case FormatPNG:
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&out, img); err != nil {
			return nil, fmt.Errorf("encode png: %w", err)
		}
	default:
		return nil, fmt.Errorf("unsupported output format %q", outFmt)
	}

	resBytes := out.Bytes()
	return &Result{
		Data:         resBytes,
		Format:       outFmt,
		OrigWidth:    origW,
		OrigHeight:   origH,
		Width:        targetW,
		Height:       targetH,
		OriginalSize: len(data),
		OutputSize:   len(resBytes),
	}, nil
}

func fitDimensions(w, h, maxW, maxH int) (int, int) {
	if maxW <= 0 && maxH <= 0 {
		return w, h
	}
	scale := 1.0
	if maxW > 0 && w > maxW {
		scale = min(scale, float64(maxW)/float64(w))
	}
	if maxH > 0 && h > maxH {
		scale = min(scale, float64(maxH)/float64(h))
	}
	if scale >= 1.0 {
		return w, h
	}
	nw := max(1, int(float64(w)*scale+0.5))
	nh := max(1, int(float64(h)*scale+0.5))
	return nw, nh
}

func resizeBilinear(src image.Image, dstW, dstH int) *image.NRGBA {
	sb := src.Bounds()
	srcW, srcH := sb.Dx(), sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	xRatio := float64(srcW) / float64(dstW)
	yRatio := float64(srcH) / float64(dstH)

	for y := 0; y < dstH; y++ {
		sy := (float64(y)+0.5)*yRatio - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := min(y0+1, srcH-1)
		fy := sy - float64(y0)

		for x := 0; x < dstW; x++ {
			sx := (float64(x)+0.5)*xRatio - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := min(x0+1, srcW-1)
			fx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y1)).(color.NRGBA)

			dst.SetNRGBA(x, y, color.NRGBA{
				R: bilerp(c00.R, c10.R, c01.R, c11.R, fx, fy),
				G: bilerp(c00.G, c10.G, c01.G, c11.G, fx, fy),
				B: bilerp(c00.B, c10.B, c01.B, c11.B, fx, fy),
				A: bilerp(c00.A, c10.A, c01.A, c11.A, fx, fy),
			})
		}
	}
	return dst
}

func bilerp(c00, c10, c01, c11 uint8, fx, fy float64) uint8 {
	top := float64(c00)*(1-fx) + float64(c10)*fx
	bot := float64(c01)*(1-fx) + float64(c11)*fx
	v := top*(1-fy) + bot*fy + 0.5
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
