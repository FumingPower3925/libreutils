// Package imagecompress re-encodes JPEG and PNG images, optionally shrinking
// them, entirely in memory.
//
// It is the reference implementation of the Image Compressor tool. Input size
// is checked from the image header before any pixel is decoded, so a small
// file that declares enormous dimensions is rejected without allocating.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package imagecompress

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
)

// Format identifies an output image encoding.
type Format string

const (
	// FormatAuto keeps the input's own format.
	FormatAuto Format = "auto"
	FormatJPEG Format = "jpeg"
	FormatPNG  Format = "png"
)

const (
	// DefaultQuality is the JPEG quality used when Options.Quality is zero.
	DefaultQuality = 82
	// DefaultMaxPixels is the largest width × height decoded by default.
	DefaultMaxPixels = 64_000_000
	// maxPixelsCeiling bounds Options.MaxPixels so that pixel arithmetic
	// cannot overflow whatever the caller asks for.
	maxPixelsCeiling = 1 << 30
)

var (
	// ErrEmptyInput is returned when there is no data to decode.
	ErrEmptyInput = errors.New("empty image input")
	// ErrUnsupportedFormat is returned for input that is neither JPEG nor
	// PNG, or for an unknown output format.
	ErrUnsupportedFormat = errors.New("unsupported image format (JPEG and PNG are supported)")
	// ErrImageTooLarge is returned when the image declares more pixels than
	// Options.MaxPixels allows.
	ErrImageTooLarge = errors.New("image has too many pixels")
)

// Options controls re-encoding and optional proportional downscaling.
type Options struct {
	// Format is the output encoding. Empty and FormatAuto keep the input format.
	Format Format
	// Quality is the JPEG quality, 1..100. Zero selects DefaultQuality. It
	// has no effect on PNG, which is always lossless.
	Quality int
	// MaxWidth and MaxHeight shrink the image proportionally to fit. Zero
	// leaves that dimension unconstrained. Images are never enlarged.
	MaxWidth  int
	MaxHeight int
	// MaxPixels caps the decoded width × height. Zero selects
	// DefaultMaxPixels.
	MaxPixels int
}

// Result holds the re-encoded image and what changed.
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

// Compress decodes a JPEG or PNG image, optionally downscales it, and
// re-encodes it.
//
// Downscaling averages every source pixel that falls under an output pixel,
// weighted by coverage and by opacity, so thin lines survive and transparent
// pixels do not bleed their hidden colour into visible ones. JPEG has no
// transparency, so translucent pixels are composited onto white first.
func Compress(data []byte, opts Options) (*Result, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}

	// Read only the header first: dimensions come from a few bytes, while a
	// full decode allocates width × height pixels.
	cfg, name, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			return nil, ErrUnsupportedFormat
		}
		return nil, fmt.Errorf("read image header: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, errors.New("invalid image dimensions")
	}
	maxPixels := opts.MaxPixels
	if maxPixels <= 0 {
		maxPixels = DefaultMaxPixels
	}
	maxPixels = min(maxPixels, maxPixelsCeiling)
	// Divide instead of multiplying so the check itself cannot overflow.
	if cfg.Width > maxPixels/cfg.Height {
		return nil, fmt.Errorf("%w: %d×%d exceeds the limit of %d pixels", ErrImageTooLarge, cfg.Width, cfg.Height, maxPixels)
	}

	outFmt := opts.Format
	if outFmt == "" || outFmt == FormatAuto {
		outFmt = FormatJPEG
		if name == "png" {
			outFmt = FormatPNG
		}
	}
	if outFmt != FormatJPEG && outFmt != FormatPNG {
		return nil, fmt.Errorf("%w: cannot write %q", ErrUnsupportedFormat, outFmt)
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	origW, origH := img.Bounds().Dx(), img.Bounds().Dy()
	if origW != cfg.Width || origH != cfg.Height {
		return nil, errors.New("image dimensions do not match its header")
	}

	targetW, targetH := FitDimensions(origW, origH, opts.MaxWidth, opts.MaxHeight)
	if targetW != origW || targetH != origH {
		img = downscale(toNRGBA(img), targetW, targetH)
	}

	var out bytes.Buffer
	switch outFmt {
	case FormatJPEG:
		quality := opts.Quality
		if quality <= 0 {
			quality = DefaultQuality
		}
		if err := jpeg.Encode(&out, flattenOnWhite(img), &jpeg.Options{Quality: min(quality, 100)}); err != nil {
			return nil, fmt.Errorf("encode jpeg: %w", err)
		}
	case FormatPNG:
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&out, img); err != nil {
			return nil, fmt.Errorf("encode png: %w", err)
		}
	}

	return &Result{
		Data:         out.Bytes(),
		Format:       outFmt,
		OrigWidth:    origW,
		OrigHeight:   origH,
		Width:        targetW,
		Height:       targetH,
		OriginalSize: len(data),
		OutputSize:   out.Len(),
	}, nil
}

// FitDimensions scales w×h down proportionally to fit within maxW×maxH. A
// non-positive bound is ignored, and the image is never enlarged. It is
// exported so that front ends which resize by other means, such as a browser
// canvas, arrive at exactly the same output size.
func FitDimensions(w, h, maxW, maxH int) (int, int) {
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
	nw := min(max(1, int(float64(w)*scale+0.5)), w)
	nh := min(max(1, int(float64(h)*scale+0.5)), h)
	if maxW > 0 {
		nw = min(nw, maxW)
	}
	if maxH > 0 {
		nh = min(nh, maxH)
	}
	return nw, nh
}

// toNRGBA converts any decoded image to 8-bit non-premultiplied RGBA with its
// origin at (0, 0). It is done once, up front, so that the per-pixel work
// afterwards runs on a flat byte slice instead of through the image.Image
// interface.
func toNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()

	switch s := src.(type) {
	case *image.NRGBA:
		if b.Min == (image.Point{}) && s.Stride == 4*w {
			return s
		}
	case *image.NRGBA64:
		// Keep the high byte of each 16-bit sample. Going through the
		// premultiplied color.Color interface instead would round colours
		// under low alpha.
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			in := s.Pix[y*s.Stride : y*s.Stride+8*w]
			out := dst.Pix[y*dst.Stride : y*dst.Stride+4*w]
			for i := range out {
				out[i] = in[2*i]
			}
		}
		return dst
	case *image.Paletted:
		palette := make([]color.NRGBA, len(s.Palette))
		for i, c := range s.Palette {
			if n, ok := c.(color.NRGBA); ok {
				palette[i] = n
			} else if n, ok := color.NRGBAModel.Convert(c).(color.NRGBA); ok {
				palette[i] = n
			}
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			in := s.Pix[y*s.Stride : y*s.Stride+w]
			out := dst.Pix[y*dst.Stride : y*dst.Stride+4*w]
			for x, index := range in {
				if int(index) < len(palette) {
					c := palette[index]
					out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = c.R, c.G, c.B, c.A
				}
			}
		}
		return dst
	}

	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

// span is the run of source pixels under one output pixel along one axis.
// Weights are the overlap lengths in units of 1/dstSize source pixels, so the
// weights of a span always sum to srcSize and no fractions are needed.
type span struct {
	first   int
	weights []uint64
}

func spans(srcSize, dstSize int) []span {
	out := make([]span, dstSize)
	s, d := int64(srcSize), int64(dstSize)
	for i := range out {
		lo, hi := int64(i)*s, (int64(i)+1)*s
		first, last := lo/d, (hi-1)/d
		weights := make([]uint64, 0, last-first+1)
		for p := first; p <= last; p++ {
			weights = append(weights, uint64(min((p+1)*d, hi)-max(p*d, lo)))
		}
		out[i] = span{first: int(first), weights: weights}
	}
	return out
}

// downscale shrinks src to w×h by area averaging. Colour is weighted by
// alpha, so fully transparent pixels contribute nothing to the result.
func downscale(src *image.NRGBA, w, h int) *image.NRGBA {
	sb := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	cols, rows := spans(sb.Dx(), w), spans(sb.Dy(), h)
	total := uint64(sb.Dx()) * uint64(sb.Dy())

	for y, row := range rows {
		for x, col := range cols {
			var r, g, b, a uint64
			for j, wy := range row.weights {
				base := (row.first+j)*src.Stride + col.first*4
				for i, wx := range col.weights {
					p := src.Pix[base+4*i : base+4*i+4 : base+4*i+4]
					weight := wx * wy * uint64(p[3])
					r += weight * uint64(p[0])
					g += weight * uint64(p[1])
					b += weight * uint64(p[2])
					a += weight
				}
			}
			if a == 0 {
				continue // every pixel underneath is fully transparent
			}
			out := dst.Pix[y*dst.Stride+4*x : y*dst.Stride+4*x+4 : y*dst.Stride+4*x+4]
			out[0] = uint8((r + a/2) / a)
			out[1] = uint8((g + a/2) / a)
			out[2] = uint8((b + a/2) / a)
			out[3] = uint8((a + total/2) / total)
		}
	}
	return dst
}

// flattenOnWhite returns an opaque image for JPEG encoding, compositing any
// transparency onto a white background. Decoded JPEG and greyscale images are
// already opaque and are returned unchanged; everything else becomes an
// *image.RGBA, which the JPEG encoder handles without per-pixel interface
// calls.
func flattenOnWhite(img image.Image) image.Image {
	switch s := img.(type) {
	case *image.YCbCr, *image.Gray:
		return img
	case *image.RGBA:
		if s.Opaque() {
			return img
		}
	}
	src := toNRGBA(img)
	b := src.Bounds()
	dst := image.NewRGBA(b)
	for y := range b.Dy() {
		in := src.Pix[y*src.Stride : y*src.Stride+4*b.Dx()]
		out := dst.Pix[y*dst.Stride : y*dst.Stride+4*b.Dx()]
		for i := 0; i < len(in); i += 4 {
			a := uint32(in[i+3])
			if a == 0xFF {
				copy(out[i:i+4], in[i:i+4])
				continue
			}
			for c := range 3 {
				out[i+c] = uint8((uint32(in[i+c])*a + 0xFF*(0xFF-a) + 127) / 0xFF)
			}
			out[i+3] = 0xFF
		}
	}
	return dst
}
