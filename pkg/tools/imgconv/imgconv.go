// Package imgconv implements pure-Go standard-library helpers for batch image
// format conversion: magic-byte format sniffing, 24/32-bit BMP encoding and
// decoding, multi-size ICO assembly, resize dimension math, matte color
// parsing, output filename generation, and deterministic ZIP archive creation.
package imgconv

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"path"
	"strings"
)

const (
	// MaxDimension bounds image width and height in pixels.
	MaxDimension = 16384
	// MaxPixels bounds total pixel count (width * height) per image.
	MaxPixels = 64_000_000
	// MaxInputBytes bounds the raw input size of one image file.
	MaxInputBytes = 64 << 20
	// MaxBatchFiles bounds how many files can be packed into one batch archive.
	MaxBatchFiles = 200

	icoHeaderSize = 6
	icoEntrySize  = 16
	icoMaxSide    = 256
	bmpFileHdrLen = 14
	bmpInfoHdrLen = 40
)

// Format identifies a supported image format.
type Format string

const (
	FormatUnknown Format = "unknown"
	FormatPNG     Format = "png"
	FormatJPEG    Format = "jpeg"
	FormatWebP    Format = "webp"
	FormatAVIF    Format = "avif"
	FormatGIF     Format = "gif"
	FormatBMP     Format = "bmp"
	FormatICO     Format = "ico"
	FormatSVG     Format = "svg"
)

// RGBA holds an 8-bit sRGB color with alpha.
type RGBA struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
	A uint8 `json:"a"`
}

// ResizeOptions configures how target dimensions are computed from source size.
type ResizeOptions struct {
	Mode       string `json:"mode"` // "none", "fit", "contain", "exact"
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	LockAspect bool   `json:"lockAspect"`
}

// DecodedBMP holds decoded RGBA pixel data from a 24-bit or 32-bit BMP.
type DecodedBMP struct {
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	BitsPerPixel int    `json:"bitsPerPixel"`
	RGBA         []byte `json:"rgba"`
}

// ICOFrame is one PNG-encoded frame embedded in a multi-size ICO binary.
type ICOFrame struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	PNG    []byte `json:"png"`
}

// ZipEntry is one named file in a batch ZIP archive.
type ZipEntry struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// ZipMethod selects Store (0) or Deflate (8) compression in a ZIP archive.
type ZipMethod uint16

const (
	ZipStore   ZipMethod = 0
	ZipDeflate ZipMethod = 8
)

var (
	pngSig  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	jpegSig = []byte{0xFF, 0xD8, 0xFF}
	gif87a  = []byte("GIF87a")
	gif89a  = []byte("GIF89a")
	riffSig = []byte("RIFF")
	webpSig = []byte("WEBP")
	ftypSig = []byte("ftyp")
	icoSig  = []byte{0x00, 0x00, 0x01, 0x00}
)

// SniffFormat identifies the image format of raw file bytes from its magic
// signature. It returns FormatUnknown if the bytes do not match any supported
// image format.
func SniffFormat(data []byte) Format {
	if len(data) == 0 {
		return FormatUnknown
	}
	if len(data) >= 8 && bytes.Equal(data[:8], pngSig) {
		return FormatPNG
	}
	if len(data) >= 3 && bytes.Equal(data[:3], jpegSig) {
		return FormatJPEG
	}
	if len(data) >= 12 && bytes.Equal(data[:4], riffSig) && bytes.Equal(data[8:12], webpSig) {
		return FormatWebP
	}
	if len(data) >= 6 && (bytes.Equal(data[:6], gif87a) || bytes.Equal(data[:6], gif89a)) {
		return FormatGIF
	}
	if len(data) >= 12 && bytes.Equal(data[4:8], ftypSig) {
		if isAVIFBrand(data) {
			return FormatAVIF
		}
	}
	if len(data) >= 26 && data[0] == 'B' && data[1] == 'M' {
		dibSize := binary.LittleEndian.Uint32(data[14:18])
		switch dibSize {
		case 12, 40, 52, 56, 108, 124:
			return FormatBMP
		}
	}
	if len(data) >= 22 && bytes.Equal(data[:4], icoSig) {
		count := binary.LittleEndian.Uint16(data[4:6])
		if count > 0 {
			return FormatICO
		}
	}
	if looksLikeSVG(data) {
		return FormatSVG
	}
	return FormatUnknown
}

func isAVIFBrand(data []byte) bool {
	boxSize := int(binary.BigEndian.Uint32(data[0:4]))
	if boxSize < 12 || boxSize > len(data) {
		boxSize = min(len(data), 64)
	}
	limit := min(boxSize, 64)
	major := string(data[8:12])
	if major == "avif" || major == "avis" {
		return true
	}
	// Compatible brands start at offset 16 (after 4-byte minor_version).
	for off := 16; off+4 <= limit; off += 4 {
		brand := string(data[off : off+4])
		if brand == "avif" || brand == "avis" {
			return true
		}
	}
	return false
}

func looksLikeSVG(data []byte) bool {
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	// Strip optional UTF-8 BOM.
	if len(head) >= 3 && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF {
		head = head[3:]
	}
	// Reject binary payloads containing NUL bytes in the inspected header.
	if bytes.IndexByte(head, 0) >= 0 {
		return false
	}
	trimmed := strings.TrimSpace(string(head))
	if trimmed == "" || trimmed[0] != '<' {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "<svg") && (len(lower) == 4 || isTagDelim(lower[4])) {
		return true
	}
	if strings.HasPrefix(lower, "<?xml") || strings.HasPrefix(lower, "<!--") || strings.HasPrefix(lower, "<!doctype") {
		idx := strings.Index(lower, "<svg")
		if idx >= 0 && (idx+4 == len(lower) || isTagDelim(lower[idx+4])) {
			return true
		}
	}
	return false
}

func isTagDelim(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '>' || c == '/'
}

// FormatMIME returns the standard MIME type for f, or empty string if unknown.
func FormatMIME(f Format) string {
	switch f {
	case FormatPNG:
		return "image/png"
	case FormatJPEG:
		return "image/jpeg"
	case FormatWebP:
		return "image/webp"
	case FormatAVIF:
		return "image/avif"
	case FormatGIF:
		return "image/gif"
	case FormatBMP:
		return "image/bmp"
	case FormatICO:
		return "image/x-icon"
	case FormatSVG:
		return "image/svg+xml"
	default:
		return ""
	}
}

// FormatExt returns the file extension (without leading dot) for f.
func FormatExt(f Format) string {
	switch f {
	case FormatPNG:
		return "png"
	case FormatJPEG:
		return "jpg"
	case FormatWebP:
		return "webp"
	case FormatAVIF:
		return "avif"
	case FormatGIF:
		return "gif"
	case FormatBMP:
		return "bmp"
	case FormatICO:
		return "ico"
	case FormatSVG:
		return "svg"
	default:
		return "bin"
	}
}

// FormatLabel returns a human-readable uppercase label for f.
func FormatLabel(f Format) string {
	switch f {
	case FormatPNG:
		return "PNG"
	case FormatJPEG:
		return "JPEG"
	case FormatWebP:
		return "WebP"
	case FormatAVIF:
		return "AVIF"
	case FormatGIF:
		return "GIF"
	case FormatBMP:
		return "BMP"
	case FormatICO:
		return "ICO"
	case FormatSVG:
		return "SVG"
	default:
		return "Unknown"
	}
}

// OutputFilename replaces the extension of origName with the extension for
// targetFormat and strips any directory components.
func OutputFilename(origName string, targetFormat Format) string {
	base := path.Base(strings.ReplaceAll(strings.TrimSpace(origName), `\`, "/"))
	if base == "" || base == "." || base == "/" {
		base = "image"
	}
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		stem = "image"
	}
	return stem + "." + FormatExt(targetFormat)
}

// ParseHexColor parses a 6-digit #rrggbb hex color string into an opaque RGBA.
func ParseHexColor(s string) (RGBA, error) {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) != 7 || trimmed[0] != '#' {
		return RGBA{}, errors.New("matte color must be a 6-digit hex color like #ffffff")
	}
	var vals [6]uint8
	for i := range 6 {
		c := trimmed[i+1]
		switch {
		case c >= '0' && c <= '9':
			vals[i] = c - '0'
		case c >= 'a' && c <= 'f':
			vals[i] = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			vals[i] = c - 'A' + 10
		default:
			return RGBA{}, errors.New("matte color must be a 6-digit hex color like #ffffff")
		}
	}
	return RGBA{
		R: (vals[0] << 4) | vals[1],
		G: (vals[2] << 4) | vals[3],
		B: (vals[4] << 4) | vals[5],
		A: 255,
	}, nil
}

// FormatHexColor returns a lowercase #rrggbb string for c.
func FormatHexColor(c RGBA) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// CalculateResize computes the target (width, height) given source dimensions
// and resize options, validating all bounds against MaxDimension and MaxPixels.
func CalculateResize(srcW, srcH int, opts ResizeOptions) (int, int, error) {
	if srcW < 1 || srcH < 1 || srcW > MaxDimension || srcH > MaxDimension {
		return 0, 0, fmt.Errorf("source dimensions %dx%d must be between 1 and %d px", srcW, srcH, MaxDimension)
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" || mode == "none" {
		if int64(srcW)*int64(srcH) > MaxPixels {
			return 0, 0, fmt.Errorf("image exceeds the %d megapixel limit", MaxPixels/1_000_000)
		}
		return srcW, srcH, nil
	}
	if opts.Width < 0 || opts.Height < 0 {
		return 0, 0, errors.New("resize dimensions must be positive")
	}
	if opts.Width > MaxDimension || opts.Height > MaxDimension {
		return 0, 0, fmt.Errorf("resize dimensions cannot exceed %d px", MaxDimension)
	}

	var outW, outH int
	switch mode {
	case "fit", "contain":
		if opts.Width == 0 && opts.Height == 0 {
			outW, outH = srcW, srcH
		} else {
			var scale float64
			switch {
			case opts.Width > 0 && opts.Height > 0:
				scale = math.Min(float64(opts.Width)/float64(srcW), float64(opts.Height)/float64(srcH))
			case opts.Width > 0:
				scale = float64(opts.Width) / float64(srcW)
			default:
				scale = float64(opts.Height) / float64(srcH)
			}
			if mode == "fit" && scale > 1 {
				scale = 1
			}
			outW = max(1, int(math.Round(float64(srcW)*scale)))
			outH = max(1, int(math.Round(float64(srcH)*scale)))
		}
	case "exact":
		if opts.Width == 0 && opts.Height == 0 {
			return 0, 0, errors.New("enter a target width or height")
		}
		if opts.LockAspect {
			if opts.Width > 0 {
				outW = opts.Width
				outH = max(1, int(math.Round(float64(srcH)*float64(opts.Width)/float64(srcW))))
			} else {
				outH = opts.Height
				outW = max(1, int(math.Round(float64(srcW)*float64(opts.Height)/float64(srcH))))
			}
		} else {
			outW = opts.Width
			outH = opts.Height
			if outW == 0 {
				outW = srcW
			}
			if outH == 0 {
				outH = srcH
			}
		}
	default:
		return 0, 0, fmt.Errorf("unsupported resize mode %q", opts.Mode)
	}

	if outW < 1 || outH < 1 || outW > MaxDimension || outH > MaxDimension {
		return 0, 0, fmt.Errorf("target dimensions %dx%d must be between 1 and %d px", outW, outH, MaxDimension)
	}
	if int64(outW)*int64(outH) > MaxPixels {
		return 0, 0, fmt.Errorf("target dimensions %dx%d exceed the %d megapixel limit", outW, outH, MaxPixels/1_000_000)
	}
	return outW, outH, nil
}

// EncodeBMP encodes raw top-down RGBA pixel data into a standard Windows
// uncompressed 24-bit or 32-bit bottom-up BMP. For 24-bit output, translucent
// pixels are alpha-composited onto matte.
func EncodeBMP(width, height int, rgba []byte, bitsPerPixel int, matte RGBA) ([]byte, error) {
	if width < 1 || height < 1 || width > MaxDimension || height > MaxDimension {
		return nil, fmt.Errorf("BMP dimensions %dx%d must be between 1 and %d px", width, height, MaxDimension)
	}
	if int64(width)*int64(height) > MaxPixels {
		return nil, fmt.Errorf("BMP exceeds the %d megapixel limit", MaxPixels/1_000_000)
	}
	if bitsPerPixel != 24 && bitsPerPixel != 32 {
		return nil, fmt.Errorf("unsupported BMP bit depth %d (use 24 or 32)", bitsPerPixel)
	}
	wantLen := width * height * 4
	if len(rgba) != wantLen {
		return nil, fmt.Errorf("RGBA buffer length %d does not match %dx%d (%d bytes)", len(rgba), width, height, wantLen)
	}

	bytesPerPixel := bitsPerPixel / 8
	rowBytes := width * bytesPerPixel
	rowStride := (rowBytes + 3) &^ 3
	imgSize := rowStride * height
	fileSize := bmpFileHdrLen + bmpInfoHdrLen + imgSize

	out := make([]byte, fileSize)
	// BITMAPFILEHEADER (14 bytes)
	out[0] = 'B'
	out[1] = 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(fileSize))
	binary.LittleEndian.PutUint32(out[10:14], bmpFileHdrLen+bmpInfoHdrLen)

	// BITMAPINFOHEADER (40 bytes)
	binary.LittleEndian.PutUint32(out[14:18], bmpInfoHdrLen)
	binary.LittleEndian.PutUint32(out[18:22], uint32(width))
	binary.LittleEndian.PutUint32(out[22:26], uint32(height)) // positive => bottom-up
	binary.LittleEndian.PutUint16(out[26:28], 1)              // planes
	binary.LittleEndian.PutUint16(out[28:30], uint16(bitsPerPixel))
	binary.LittleEndian.PutUint32(out[30:34], 0) // BI_RGB
	binary.LittleEndian.PutUint32(out[34:38], uint32(imgSize))
	binary.LittleEndian.PutUint32(out[38:42], 2835) // 72 DPI
	binary.LittleEndian.PutUint32(out[42:46], 2835) // 72 DPI

	dstBase := bmpFileHdrLen + bmpInfoHdrLen
	for y := range height {
		srcY := height - 1 - y
		srcRow := srcY * width * 4
		dstRow := dstBase + y*rowStride
		if bitsPerPixel == 32 {
			for x := range width {
				s := srcRow + x*4
				d := dstRow + x*4
				out[d] = rgba[s+2]   // B
				out[d+1] = rgba[s+1] // G
				out[d+2] = rgba[s]   // R
				out[d+3] = rgba[s+3] // A
			}
		} else {
			for x := range width {
				s := srcRow + x*4
				d := dstRow + x*3
				a := uint16(rgba[s+3])
				switch a {
				case 255:
					out[d] = rgba[s+2]
					out[d+1] = rgba[s+1]
					out[d+2] = rgba[s]
				case 0:
					out[d] = matte.B
					out[d+1] = matte.G
					out[d+2] = matte.R
				default:
					inv := 255 - a
					out[d] = uint8((uint16(rgba[s+2])*a + uint16(matte.B)*inv + 127) / 255)
					out[d+1] = uint8((uint16(rgba[s+1])*a + uint16(matte.G)*inv + 127) / 255)
					out[d+2] = uint8((uint16(rgba[s])*a + uint16(matte.R)*inv + 127) / 255)
				}
			}
		}
	}
	return out, nil
}

// DecodeBMP decodes an uncompressed 24-bit or 32-bit Windows BMP (bottom-up or
// top-down) into top-down RGBA pixel bytes.
func DecodeBMP(data []byte) (DecodedBMP, error) {
	if len(data) < bmpFileHdrLen+bmpInfoHdrLen || data[0] != 'B' || data[1] != 'M' {
		return DecodedBMP{}, errors.New("not a valid BMP file")
	}
	pixelOffset := int(binary.LittleEndian.Uint32(data[10:14]))
	dibSize := binary.LittleEndian.Uint32(data[14:18])
	if dibSize < bmpInfoHdrLen {
		return DecodedBMP{}, fmt.Errorf("unsupported BMP header size %d", dibSize)
	}
	rawW := int32(binary.LittleEndian.Uint32(data[18:22]))
	rawH := int32(binary.LittleEndian.Uint32(data[22:26]))
	planes := binary.LittleEndian.Uint16(data[26:28])
	bpp := int(binary.LittleEndian.Uint16(data[28:30]))
	compression := binary.LittleEndian.Uint32(data[30:34])

	if planes != 1 {
		return DecodedBMP{}, fmt.Errorf("invalid BMP plane count %d", planes)
	}
	if bpp != 24 && bpp != 32 {
		return DecodedBMP{}, fmt.Errorf("unsupported BMP bit depth %d (only 24-bit and 32-bit are supported)", bpp)
	}
	if compression != 0 && (compression != 3 || bpp != 32) {
		return DecodedBMP{}, fmt.Errorf("unsupported BMP compression method %d", compression)
	}

	topDown := false
	height := int(rawH)
	if rawH < 0 {
		topDown = true
		height = int(-rawH)
	}
	width := int(rawW)
	if width < 1 || height < 1 || width > MaxDimension || height > MaxDimension {
		return DecodedBMP{}, fmt.Errorf("BMP dimensions %dx%d must be between 1 and %d px", width, height, MaxDimension)
	}
	if int64(width)*int64(height) > MaxPixels {
		return DecodedBMP{}, fmt.Errorf("BMP exceeds the %d megapixel limit", MaxPixels/1_000_000)
	}

	bytesPerPixel := bpp / 8
	rowStride := (width*bytesPerPixel + 3) &^ 3
	if pixelOffset < bmpFileHdrLen+int(dibSize) || pixelOffset > len(data) {
		return DecodedBMP{}, errors.New("BMP pixel offset is out of bounds")
	}
	need := int64(pixelOffset) + int64(rowStride)*int64(height)
	if need > int64(len(data)) {
		return DecodedBMP{}, errors.New("BMP pixel data is truncated")
	}

	rgba := make([]byte, width*height*4)
	for y := range height {
		srcY := y
		if !topDown {
			srcY = height - 1 - y
		}
		srcRow := pixelOffset + srcY*rowStride
		dstRow := y * width * 4
		if bpp == 32 {
			for x := range width {
				s := srcRow + x*4
				d := dstRow + x*4
				rgba[d] = data[s+2]   // R
				rgba[d+1] = data[s+1] // G
				rgba[d+2] = data[s]   // B
				rgba[d+3] = data[s+3] // A
			}
		} else {
			for x := range width {
				s := srcRow + x*3
				d := dstRow + x*4
				rgba[d] = data[s+2]   // R
				rgba[d+1] = data[s+1] // G
				rgba[d+2] = data[s]   // B
				rgba[d+3] = 255       // A
			}
		}
	}
	return DecodedBMP{
		Width:        width,
		Height:       height,
		BitsPerPixel: bpp,
		RGBA:         rgba,
	}, nil
}

// BuildICO creates a standards-compliant multi-size ICO file containing
// PNG-encoded icon frames (each 1..256 px wide and high).
func BuildICO(frames []ICOFrame) ([]byte, error) {
	if len(frames) == 0 {
		return nil, errors.New("at least one ICO frame is required")
	}
	if len(frames) > 16 {
		return nil, errors.New("too many ICO frames (maximum 16)")
	}

	dirSize := icoHeaderSize + len(frames)*icoEntrySize
	totalSize := dirSize
	for i, f := range frames {
		if f.Width < 1 || f.Width > icoMaxSide || f.Height < 1 || f.Height > icoMaxSide {
			return nil, fmt.Errorf("ICO frame %d has invalid dimensions %dx%d", i, f.Width, f.Height)
		}
		if len(f.PNG) < 24 || !bytes.Equal(f.PNG[:8], pngSig) {
			return nil, fmt.Errorf("ICO frame %d is not a valid PNG", i)
		}
		totalSize += len(f.PNG)
	}

	out := make([]byte, 0, totalSize)
	var hdr [icoHeaderSize]byte
	binary.LittleEndian.PutUint16(hdr[0:2], 0)
	binary.LittleEndian.PutUint16(hdr[2:4], 1)
	binary.LittleEndian.PutUint16(hdr[4:6], uint16(len(frames)))
	out = append(out, hdr[:]...)

	offset := uint32(dirSize)
	for _, f := range frames {
		var entry [icoEntrySize]byte
		if f.Width < icoMaxSide {
			entry[0] = uint8(f.Width)
		}
		if f.Height < icoMaxSide {
			entry[1] = uint8(f.Height)
		}
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(len(f.PNG)))
		binary.LittleEndian.PutUint32(entry[12:16], offset)
		out = append(out, entry[:]...)
		offset += uint32(len(f.PNG))
	}
	for _, f := range frames {
		out = append(out, f.PNG...)
	}
	return out, nil
}

// BuildZip creates a deterministic standard ZIP archive containing entries
// using Store (method 0) or Deflate (method 8). Store mode produces
// byte-identical archives across Go and browser JavaScript.
func BuildZip(entries []ZipEntry, method ZipMethod) ([]byte, error) {
	if len(entries) == 0 {
		return nil, errors.New("at least one ZIP entry is required")
	}
	if len(entries) > MaxBatchFiles {
		return nil, fmt.Errorf("too many ZIP entries (maximum %d)", MaxBatchFiles)
	}
	if method != ZipStore && method != ZipDeflate {
		return nil, fmt.Errorf("unsupported ZIP method %d", method)
	}

	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.Name == "" || strings.Contains(e.Name, "..") || strings.HasPrefix(e.Name, "/") || strings.Contains(e.Name, `\`) {
			return nil, fmt.Errorf("invalid ZIP entry name %q", e.Name)
		}
		if seen[e.Name] {
			return nil, fmt.Errorf("duplicate ZIP entry %q", e.Name)
		}
		seen[e.Name] = true
	}

	// Fixed DOS timestamp (1980-01-01 00:00:00) for reproducible archives.
	const dosTime uint16 = 0
	const dosDate uint16 = (0 << 9) | (1 << 5) | 1

	var buf bytes.Buffer
	type cdRecord struct {
		name           []byte
		method         uint16
		crc            uint32
		compressedSize uint32
		rawSize        uint32
		offset         uint32
	}
	records := make([]cdRecord, 0, len(entries))

	for _, e := range entries {
		nameBytes := []byte(e.Name)
		crc := crc32.ChecksumIEEE(e.Data)
		rawSize := uint32(len(e.Data))
		payload := e.Data
		usedMethod := uint16(ZipStore)

		if method == ZipDeflate && len(e.Data) > 0 {
			var zbuf bytes.Buffer
			fw, err := flate.NewWriter(&zbuf, flate.DefaultCompression)
			if err != nil {
				return nil, err
			}
			if _, err := fw.Write(e.Data); err != nil {
				_ = fw.Close()
				return nil, err
			}
			if err := fw.Close(); err != nil {
				return nil, err
			}
			if zbuf.Len() < len(e.Data) {
				payload = zbuf.Bytes()
				usedMethod = uint16(ZipDeflate)
			}
		}

		compSize := uint32(len(payload))
		offset := uint32(buf.Len())

		var lfh [30]byte
		binary.LittleEndian.PutUint32(lfh[0:4], 0x04034b50)
		binary.LittleEndian.PutUint16(lfh[4:6], 20)
		binary.LittleEndian.PutUint16(lfh[6:8], 0x0800) // UTF-8 filename flag
		binary.LittleEndian.PutUint16(lfh[8:10], usedMethod)
		binary.LittleEndian.PutUint16(lfh[10:12], dosTime)
		binary.LittleEndian.PutUint16(lfh[12:14], dosDate)
		binary.LittleEndian.PutUint32(lfh[14:18], crc)
		binary.LittleEndian.PutUint32(lfh[18:22], compSize)
		binary.LittleEndian.PutUint32(lfh[22:26], rawSize)
		binary.LittleEndian.PutUint16(lfh[26:28], uint16(len(nameBytes)))
		binary.LittleEndian.PutUint16(lfh[28:30], 0)

		buf.Write(lfh[:])
		buf.Write(nameBytes)
		buf.Write(payload)

		records = append(records, cdRecord{
			name:           nameBytes,
			method:         usedMethod,
			crc:            crc,
			compressedSize: compSize,
			rawSize:        rawSize,
			offset:         offset,
		})
	}

	cdOffset := uint32(buf.Len())
	for _, r := range records {
		var cdh [46]byte
		binary.LittleEndian.PutUint32(cdh[0:4], 0x02014b50)
		binary.LittleEndian.PutUint16(cdh[4:6], 20)
		binary.LittleEndian.PutUint16(cdh[6:8], 20)
		binary.LittleEndian.PutUint16(cdh[8:10], 0x0800)
		binary.LittleEndian.PutUint16(cdh[10:12], r.method)
		binary.LittleEndian.PutUint16(cdh[12:14], dosTime)
		binary.LittleEndian.PutUint16(cdh[14:16], dosDate)
		binary.LittleEndian.PutUint32(cdh[16:20], r.crc)
		binary.LittleEndian.PutUint32(cdh[20:24], r.compressedSize)
		binary.LittleEndian.PutUint32(cdh[24:28], r.rawSize)
		binary.LittleEndian.PutUint16(cdh[28:30], uint16(len(r.name)))
		binary.LittleEndian.PutUint32(cdh[42:46], r.offset)
		buf.Write(cdh[:])
		buf.Write(r.name)
	}
	cdSize := uint32(buf.Len()) - cdOffset

	var eocd [22]byte
	binary.LittleEndian.PutUint32(eocd[0:4], 0x06054b50)
	binary.LittleEndian.PutUint16(eocd[8:10], uint16(len(records)))
	binary.LittleEndian.PutUint16(eocd[10:12], uint16(len(records)))
	binary.LittleEndian.PutUint32(eocd[12:16], cdSize)
	binary.LittleEndian.PutUint32(eocd[16:20], cdOffset)
	buf.Write(eocd[:])

	return buf.Bytes(), nil
}
