// Package imagecompress decodes, resizes, quantizes and re-encodes images
// entirely in memory.
//
// Supported inputs are JPEG, PNG, WebP, GIF (animated and static), BMP, TIFF
// and ICO. Supported outputs are JPEG, PNG (lossy RGBA palette-quantized or
// lossless), GIF (animated and static optimized), ICO (square PNG-in-ICO
// favicon) and BMP.
//
// Input dimensions are checked from the header before any pixels are decoded,
// so a small file declaring enormous dimensions is rejected without allocating.
//
// The package is pure Go with no syscall/js and depends only on the Go
// standard library and golang.org/x/image.
package imagecompress

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

// Format identifies an image encoding.
type Format string

const (
	// FormatAuto keeps the input's own format when writable, falling back to
	// PNG for decode-only formats such as TIFF and WebP.
	FormatAuto Format = "auto"
	FormatJPEG Format = "jpeg"
	FormatPNG  Format = "png"
	FormatGIF  Format = "gif"
	FormatBMP  Format = "bmp"
	FormatICO  Format = "ico"
	FormatTIFF Format = "tiff"
	FormatWebP Format = "webp"
)

const (
	// DefaultQuality is the quality used when Options.Quality is zero.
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
	// ErrUnsupportedFormat is returned for an unrecognised input or an
	// unsupported output format.
	ErrUnsupportedFormat = errors.New("unsupported image format")
	// ErrImageTooLarge is returned when the image declares more pixels than
	// Options.MaxPixels allows.
	ErrImageTooLarge = errors.New("image has too many pixels")
)

// Options controls re-encoding, palette quantization and optional proportional
// downscaling.
type Options struct {
	// Format is the output encoding. Empty and FormatAuto keep the input
	// format where supported.
	Format Format
	// Quality is 1..100. Zero selects DefaultQuality.
	//   - JPEG: encoder quality (1..100).
	//   - PNG: 1..99 quantizes to 16..256 RGBA palette colors (preserving full
	//     8-bit transparency); 100 writes lossless BestCompression PNG.
	//   - GIF: 1..100 controls palette color count (16..256 colors).
	//   - ICO: 1..99 quantizes the embedded PNG; 100 writes lossless PNG.
	//   - BMP: uncompressed, quality is ignored.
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
	Frames       int
	Colors       int
}

// DecodedImage holds raw 8-bit non-premultiplied RGBA pixels from Decode.
type DecodedImage struct {
	RGBA       []byte
	Format     Format
	OrigWidth  int
	OrigHeight int
	Width      int
	Height     int
	Frames     int
}

// MIME returns the standard media type for format, or an empty string if
// unknown.
func MIME(format Format) string {
	switch format {
	case FormatJPEG:
		return "image/jpeg"
	case FormatPNG:
		return "image/png"
	case FormatGIF:
		return "image/gif"
	case FormatBMP:
		return "image/bmp"
	case FormatICO:
		return "image/x-icon"
	case FormatTIFF:
		return "image/tiff"
	case FormatWebP:
		return "image/webp"
	default:
		return ""
	}
}

// DetectFormat identifies the image format of data from its header bytes.
func DetectFormat(data []byte) Format {
	if len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return FormatPNG
	}
	if len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return FormatJPEG
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return FormatGIF
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return FormatWebP
	}
	if len(data) >= 26 && data[0] == 'B' && data[1] == 'M' {
		return FormatBMP
	}
	if len(data) >= 4 && ((data[0] == 'I' && data[1] == 'I' && data[2] == 42 && data[3] == 0) ||
		(data[0] == 'M' && data[1] == 'M' && data[2] == 0 && data[3] == 42)) {
		return FormatTIFF
	}
	if isICO(data) {
		return FormatICO
	}
	return ""
}

func effectiveMaxPixels(limit int) int {
	if limit <= 0 {
		limit = DefaultMaxPixels
	}
	return min(limit, maxPixelsCeiling)
}

func checkDimensions(w, h, maxPixels int) error {
	if w <= 0 || h <= 0 {
		return errors.New("invalid image dimensions")
	}
	// Divide instead of multiplying so the check itself cannot overflow.
	if w > maxPixels/h {
		return fmt.Errorf("%w: %d×%d exceeds the limit of %d pixels", ErrImageTooLarge, w, h, maxPixels)
	}
	return nil
}

func resolveOutputFormat(inFmt, requested Format) (Format, error) {
	outFmt := requested
	if outFmt == "" || outFmt == FormatAuto {
		switch inFmt {
		case FormatJPEG, FormatPNG, FormatGIF, FormatBMP, FormatICO:
			outFmt = inFmt
		default:
			outFmt = FormatPNG
		}
	}
	switch outFmt {
	case FormatJPEG, FormatPNG, FormatGIF, FormatBMP, FormatICO:
		return outFmt, nil
	default:
		return "", fmt.Errorf("%w: cannot write %q", ErrUnsupportedFormat, outFmt)
	}
}

func decodeHeader(data []byte, format Format) (image.Config, error) {
	switch format {
	case FormatPNG:
		return png.DecodeConfig(bytes.NewReader(data))
	case FormatJPEG:
		return jpeg.DecodeConfig(bytes.NewReader(data))
	case FormatGIF:
		return gif.DecodeConfig(bytes.NewReader(data))
	case FormatBMP:
		return bmp.DecodeConfig(bytes.NewReader(data))
	case FormatTIFF:
		return tiff.DecodeConfig(bytes.NewReader(data))
	case FormatWebP:
		return webp.DecodeConfig(bytes.NewReader(data))
	case FormatICO:
		return decodeICOConfig(data)
	default:
		return image.Config{}, ErrUnsupportedFormat
	}
}

func decodeSingleImage(data []byte, format Format, maxPixels int) (image.Image, error) {
	switch format {
	case FormatPNG:
		return png.Decode(bytes.NewReader(data))
	case FormatJPEG:
		return jpeg.Decode(bytes.NewReader(data))
	case FormatGIF:
		return gif.Decode(bytes.NewReader(data))
	case FormatBMP:
		return bmp.Decode(bytes.NewReader(data))
	case FormatTIFF:
		return tiff.Decode(bytes.NewReader(data))
	case FormatWebP:
		return webp.Decode(bytes.NewReader(data))
	case FormatICO:
		return decodeICO(data, maxPixels)
	default:
		return nil, ErrUnsupportedFormat
	}
}

// Compress decodes an image, optionally downscales and quantizes it, and
// re-encodes it.
//
// Animated GIFs kept in GIF format preserve all frames, delays, loop count and
// disposal semantics while applying resizing, palette reduction and sub-frame
// delta cropping. Converting a GIF to another format encodes its first frame.
func Compress(data []byte, opts Options) (*Result, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}

	inFmt := DetectFormat(data)
	if inFmt == "" {
		return nil, ErrUnsupportedFormat
	}

	cfg, err := decodeHeader(data, inFmt)
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			return nil, ErrUnsupportedFormat
		}
		return nil, fmt.Errorf("read image header: %w", err)
	}
	maxPixels := effectiveMaxPixels(opts.MaxPixels)
	if err := checkDimensions(cfg.Width, cfg.Height, maxPixels); err != nil {
		return nil, err
	}

	outFmt, err := resolveOutputFormat(inFmt, opts.Format)
	if err != nil {
		return nil, err
	}

	if inFmt == FormatGIF && outFmt == FormatGIF {
		return compressGIF(data, opts, maxPixels)
	}

	img, err := decodeSingleImage(data, inFmt, maxPixels)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	origW, origH := img.Bounds().Dx(), img.Bounds().Dy()
	if origW <= 0 || origH <= 0 {
		return nil, errors.New("invalid image dimensions")
	}
	if inFmt != FormatICO && (origW != cfg.Width || origH != cfg.Height) {
		return nil, errors.New("image dimensions do not match its header")
	}

	return encodeImage(img, origW, origH, len(data), outFmt, opts)
}

// EncodeNRGBA resizes (if requested) and encodes a raw NRGBA image. It is used
// by WebAssembly callers that decode browser-native formats such as AVIF or
// SVG on a canvas and hand the resulting pixels to Go encoders.
func EncodeNRGBA(img *image.NRGBA, opts Options) (*Result, error) {
	if img == nil {
		return nil, ErrEmptyInput
	}
	origW, origH := img.Bounds().Dx(), img.Bounds().Dy()
	maxPixels := effectiveMaxPixels(opts.MaxPixels)
	if err := checkDimensions(origW, origH, maxPixels); err != nil {
		return nil, err
	}
	outFmt, err := resolveOutputFormat(FormatPNG, opts.Format)
	if err != nil {
		return nil, err
	}
	return encodeImage(img, origW, origH, len(img.Pix), outFmt, opts)
}

// Decode decodes an image into flat 8-bit non-premultiplied RGBA bytes,
// optionally downscaled to fit opts.MaxWidth × opts.MaxHeight. For animated
// GIFs it returns the first frame and reports the total frame count.
func Decode(data []byte, opts Options) (*DecodedImage, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}
	inFmt := DetectFormat(data)
	if inFmt == "" {
		return nil, ErrUnsupportedFormat
	}
	cfg, err := decodeHeader(data, inFmt)
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			return nil, ErrUnsupportedFormat
		}
		return nil, fmt.Errorf("read image header: %w", err)
	}
	maxPixels := effectiveMaxPixels(opts.MaxPixels)
	if err := checkDimensions(cfg.Width, cfg.Height, maxPixels); err != nil {
		return nil, err
	}

	frames := 1
	var img image.Image
	if inFmt == FormatGIF {
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("decode gif: %w", err)
		}
		if len(g.Image) == 0 {
			return nil, errors.New("gif contains no frames")
		}
		frames = len(g.Image)
		img = compositeFirstFrame(g)
	} else {
		img, err = decodeSingleImage(data, inFmt, maxPixels)
		if err != nil {
			return nil, fmt.Errorf("decode image: %w", err)
		}
	}

	nrgba := toNRGBA(img)
	origW, origH := nrgba.Bounds().Dx(), nrgba.Bounds().Dy()
	targetW, targetH := FitDimensions(origW, origH, opts.MaxWidth, opts.MaxHeight)
	if targetW != origW || targetH != origH {
		nrgba = downscale(nrgba, targetW, targetH)
	}

	return &DecodedImage{
		RGBA:       nrgba.Pix,
		Format:     inFmt,
		OrigWidth:  origW,
		OrigHeight: origH,
		Width:      targetW,
		Height:     targetH,
		Frames:     frames,
	}, nil
}

func encodeImage(img image.Image, origW, origH, origSize int, outFmt Format, opts Options) (*Result, error) {
	if outFmt == FormatICO {
		icoBytes, w, h, colors, err := encodeICO(img, opts)
		if err != nil {
			return nil, err
		}
		return &Result{
			Data:         icoBytes,
			Format:       FormatICO,
			OrigWidth:    origW,
			OrigHeight:   origH,
			Width:        w,
			Height:       h,
			OriginalSize: origSize,
			OutputSize:   len(icoBytes),
			Frames:       1,
			Colors:       colors,
		}, nil
	}

	targetW, targetH := FitDimensions(origW, origH, opts.MaxWidth, opts.MaxHeight)
	if targetW != origW || targetH != origH {
		img = downscale(toNRGBA(img), targetW, targetH)
	}

	var out bytes.Buffer
	colors := 0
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
		var err error
		colors, err = writePNG(&out, img, opts.Quality)
		if err != nil {
			return nil, err
		}
	case FormatGIF:
		var err error
		colors, err = encodeStaticGIF(&out, toNRGBA(img), opts.Quality)
		if err != nil {
			return nil, err
		}
	case FormatBMP:
		if err := bmp.Encode(&out, flattenOnWhite(img)); err != nil {
			return nil, fmt.Errorf("encode bmp: %w", err)
		}
	default:
		return nil, fmt.Errorf("%w: cannot write %q", ErrUnsupportedFormat, outFmt)
	}

	return &Result{
		Data:         out.Bytes(),
		Format:       outFmt,
		OrigWidth:    origW,
		OrigHeight:   origH,
		Width:        targetW,
		Height:       targetH,
		OriginalSize: origSize,
		OutputSize:   out.Len(),
		Frames:       1,
		Colors:       colors,
	}, nil
}

func writePNG(out *bytes.Buffer, img image.Image, quality int) (int, error) {
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	targetColors := PNGColorsForQuality(quality)
	if targetColors == 0 {
		if err := enc.Encode(out, img); err != nil {
			return 0, fmt.Errorf("encode png: %w", err)
		}
		return 0, nil
	}

	// If the source is already paletted with at most targetColors entries,
	// keep it as-is without introducing quantization error.
	if pal, ok := img.(*image.Paletted); ok && len(pal.Palette) <= targetColors {
		if err := enc.Encode(out, pal); err != nil {
			return 0, fmt.Errorf("encode png: %w", err)
		}
		return len(pal.Palette), nil
	}

	quantized := quantizeNRGBA(toNRGBA(img), targetColors, quantizeOptions{
		dither: true,
	})
	if err := enc.Encode(out, quantized); err != nil {
		return 0, fmt.Errorf("encode png: %w", err)
	}
	return len(quantized.Palette), nil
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

// flattenOnWhite returns an opaque image for formats without alpha such as
// JPEG and BMP, compositing any transparency onto a white background.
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
