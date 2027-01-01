// Package pdfconv implements pure-Go standard-library engines for:
//  1. Images -> PDF: building standards-compliant multi-page PDFs from JPEG
//     (direct DCTDecode embed) and PNG (FlateDecode RGB + optional SMask alpha)
//     images with configurable page size, orientation, and margins.
//  2. PDF -> Images: inspecting PDF pages, parsing PDF content-stream drawing
//     operations, locating embedded image XObjects, and surfacing honest notes
//     for unsupported exotic filters/encodings.
//  3. PDF Compressor: stripping document metadata (/Info, XMP /Metadata,
//     /PieceInfo, /Thumb), dropping unreferenced objects, Flate-compressing raw
//     content streams, recompressing embedded raster images at preset quality/
//     DPI limits, and rebuilding a clean cross-reference table.
package pdfconv

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
)

const (
	// MaxImages bounds how many images can be assembled into one PDF.
	MaxImages = 200
	// MaxImageDimension bounds the width or height of one embedded image.
	MaxImageDimension = 16384
	// MaxImagePixels bounds width*height of one embedded image.
	MaxImagePixels = 64_000_000
	// MaxPDFPagePt is the PDF specification's maximum user-space page dimension (200 in).
	MaxPDFPagePt = 14400.0
	// MaxContentOps bounds parsed operations per page stream to guard against DoS.
	MaxContentOps = 500_000
	// MaxCompressObjects bounds objects processed during compression.
	MaxCompressObjects = pdftool.MaxObjects
	maxNestDepth       = 64
)

// PageLayoutOptions controls how each image is placed onto a PDF page.
type PageLayoutOptions struct {
	PageSize    string `json:"pageSize"`    // "fit", "a4", "letter"
	Orientation string `json:"orientation"` // "auto", "portrait", "landscape"
	Margin      string `json:"margin"`      // "none", "small", "normal"
}

// PageRect describes the computed page box and image draw rectangle in PDF points.
type PageRect struct {
	PageWidth  float64 `json:"pageWidth"`
	PageHeight float64 `json:"pageHeight"`
	DrawX      float64 `json:"drawX"`
	DrawY      float64 `json:"drawY"`
	DrawWidth  float64 `json:"drawWidth"`
	DrawHeight float64 `json:"drawHeight"`
}

// ImageInput is one image to place on a page of a generated PDF.
type ImageInput struct {
	// Format is "jpeg" or "png". If empty, detected from Data magic bytes.
	Format string `json:"format"`
	// Data holds the raw JPEG or PNG bytes.
	Data []byte `json:"data"`
}

// JPEGInfo holds header metadata extracted from a JPEG SOF marker.
type JPEGInfo struct {
	Width      int `json:"width"`
	Height     int `json:"height"`
	Components int `json:"components"` // 1=Gray, 3=RGB, 4=CMYK
}

// CompressPreset configures PDF compression aggressiveness.
type CompressPreset string

const (
	PresetLight    CompressPreset = "light"
	PresetBalanced CompressPreset = "balanced"
	PresetMaximum  CompressPreset = "maximum"
)

// PresetParams returns the JPEG quality (1-100) and maximum pixel dimension
// along the longest image edge for preset.
type PresetParams struct {
	Quality   int `json:"quality"`
	MaxDPI    int `json:"maxDpi"`
	MaxEdgePx int `json:"maxEdgePx"`
}

// PresetConfig returns the parameters for a named compression preset.
func PresetConfig(preset CompressPreset) (PresetParams, error) {
	switch CompressPreset(strings.ToLower(strings.TrimSpace(string(preset)))) {
	case PresetLight:
		return PresetParams{Quality: 85, MaxDPI: 200, MaxEdgePx: 2200}, nil
	case PresetBalanced, "":
		return PresetParams{Quality: 70, MaxDPI: 150, MaxEdgePx: 1650}, nil
	case PresetMaximum:
		return PresetParams{Quality: 50, MaxDPI: 100, MaxEdgePx: 1100}, nil
	default:
		return PresetParams{}, fmt.Errorf("unsupported compression preset %q", preset)
	}
}

// CompressOptions controls how Compress optimizes a PDF.
type CompressOptions struct {
	Preset           CompressPreset `json:"preset"`
	StripMetadata    bool           `json:"stripMetadata"`
	CompressStreams  bool           `json:"compressStreams"`
	RecompressImages bool           `json:"recompressImages"`
}

// CompressResult summarizes the outcome of Compress.
type CompressResult struct {
	Bytes              []byte  `json:"-"`
	OriginalSize       int     `json:"originalSize"`
	CompressedSize     int     `json:"compressedSize"`
	SavedBytes         int     `json:"savedBytes"`
	SavedPercent       float64 `json:"savedPercent"`
	PageCount          int     `json:"pageCount"`
	OriginalObjects    int     `json:"originalObjects"`
	OutputObjects      int     `json:"outputObjects"`
	RemovedObjects     int     `json:"removedObjects"`
	StrippedMetadata   bool    `json:"strippedMetadata"`
	CompressedStreams  int     `json:"compressedStreams"`
	RecompressedImages int     `json:"recompressedImages"`
}

// ContentOp is one parsed operator and its operands from a PDF content stream.
type ContentOp struct {
	Op   string   `json:"op"`
	Args []string `json:"args"`
}

// EmbeddedImageInfo describes an image XObject referenced by a PDF page.
type EmbeddedImageInfo struct {
	Name       string `json:"name"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Filter     string `json:"filter"`
	ColorSpace string `json:"colorSpace"`
	HasSMask   bool   `json:"hasSMask"`
	Supported  bool   `json:"supported"`
	Note       string `json:"note,omitempty"`
}

// PageInspection summarizes one PDF page for PDF -> Images rendering.
type PageInspection struct {
	Number   int                 `json:"number"`
	Width    float64             `json:"width"`
	Height   float64             `json:"height"`
	Rotation int                 `json:"rotation"`
	TextOps  int                 `json:"textOps"`
	PathOps  int                 `json:"pathOps"`
	ImageOps int                 `json:"imageOps"`
	Images   []EmbeddedImageInfo `json:"images"`
	Warnings []string            `json:"warnings,omitempty"`
}

// PDFInspection summarizes the inspected pages of a PDF document.
type PDFInspection struct {
	Version    string           `json:"version"`
	TotalPages int              `json:"totalPages"`
	ByteSize   int              `json:"byteSize"`
	Pages      []PageInspection `json:"pages"`
	Warnings   []string         `json:"warnings,omitempty"`
}

// --- Part 1: Images -> PDF ---------------------------------------------------

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func formatNum(v float64) string {
	r := round2(v)
	if r == math.Trunc(r) {
		return strconv.FormatInt(int64(r), 10)
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// ComputeImageLayout calculates the PDF page size and centered image draw box
// (in PDF points, 72 pt/in) for an image of pixel size imgW x imgH.
func ComputeImageLayout(imgW, imgH int, opts PageLayoutOptions) (PageRect, error) {
	if imgW < 1 || imgH < 1 || imgW > MaxImageDimension || imgH > MaxImageDimension {
		return PageRect{}, fmt.Errorf("image dimensions %dx%d must be between 1 and %d px", imgW, imgH, MaxImageDimension)
	}
	if int64(imgW)*int64(imgH) > MaxImagePixels {
		return PageRect{}, fmt.Errorf("image exceeds the %d megapixel limit", MaxImagePixels/1_000_000)
	}

	var marginPt float64
	switch strings.ToLower(strings.TrimSpace(opts.Margin)) {
	case "", "none":
		marginPt = 0
	case "small":
		marginPt = 18
	case "normal":
		marginPt = 36
	default:
		return PageRect{}, fmt.Errorf("unsupported margin %q", opts.Margin)
	}

	orient := strings.ToLower(strings.TrimSpace(opts.Orientation))
	if orient == "" {
		orient = "auto"
	}
	if orient != "auto" && orient != "portrait" && orient != "landscape" {
		return PageRect{}, fmt.Errorf("unsupported orientation %q", opts.Orientation)
	}

	sizeKey := strings.ToLower(strings.TrimSpace(opts.PageSize))
	if sizeKey == "" {
		sizeKey = "fit"
	}

	var pageW, pageH float64
	switch sizeKey {
	case "fit":
		w := float64(imgW)
		h := float64(imgH)
		maxInner := MaxPDFPagePt - 2*marginPt
		if w > maxInner || h > maxInner {
			scale := math.Min(maxInner/w, maxInner/h)
			w *= scale
			h *= scale
		}
		pageW = round2(w + 2*marginPt)
		pageH = round2(h + 2*marginPt)
		return PageRect{
			PageWidth:  pageW,
			PageHeight: pageH,
			DrawX:      round2(marginPt),
			DrawY:      round2(marginPt),
			DrawWidth:  round2(w),
			DrawHeight: round2(h),
		}, nil
	case "a4":
		pageW, pageH = 595, 842
	case "letter":
		pageW, pageH = 612, 792
	default:
		return PageRect{}, fmt.Errorf("unsupported page size %q", opts.PageSize)
	}

	if orient == "landscape" || (orient == "auto" && imgW > imgH) {
		pageW, pageH = pageH, pageW
	}

	availW := pageW - 2*marginPt
	availH := pageH - 2*marginPt
	scale := math.Min(availW/float64(imgW), availH/float64(imgH))
	drawW := round2(float64(imgW) * scale)
	drawH := round2(float64(imgH) * scale)
	drawX := round2(marginPt + (availW-drawW)/2)
	drawY := round2(marginPt + (availH-drawH)/2)

	return PageRect{
		PageWidth:  pageW,
		PageHeight: pageH,
		DrawX:      drawX,
		DrawY:      drawY,
		DrawWidth:  drawW,
		DrawHeight: drawH,
	}, nil
}

// ParseJPEGInfo parses width, height, and color component count from a JPEG
// byte stream without decoding pixels.
func ParseJPEGInfo(data []byte) (JPEGInfo, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return JPEGInfo{}, errors.New("not a valid JPEG image")
	}
	pos := 2
	for pos+1 < len(data) {
		if data[pos] != 0xFF {
			return JPEGInfo{}, errors.New("corrupt JPEG marker stream")
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			break
		}
		marker := data[pos]
		pos++
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if pos+2 > len(data) {
			return JPEGInfo{}, errors.New("truncated JPEG segment")
		}
		segLen := int(data[pos])<<8 | int(data[pos+1])
		if segLen < 2 || pos+segLen > len(data) {
			return JPEGInfo{}, errors.New("invalid JPEG segment length")
		}
		// SOF0..SOF3, SOF5..SOF7, SOF9..SOF11, SOF13..SOF15
		isSOF := (marker >= 0xC0 && marker <= 0xC3) ||
			(marker >= 0xC5 && marker <= 0xC7) ||
			(marker >= 0xC9 && marker <= 0xCB) ||
			(marker >= 0xCD && marker <= 0xCF)
		if isSOF {
			if segLen < 8 {
				return JPEGInfo{}, errors.New("truncated JPEG SOF frame")
			}
			h := int(data[pos+3])<<8 | int(data[pos+4])
			w := int(data[pos+5])<<8 | int(data[pos+6])
			comps := int(data[pos+7])
			if w < 1 || h < 1 || (comps != 1 && comps != 3 && comps != 4) {
				return JPEGInfo{}, fmt.Errorf("unsupported JPEG geometry %dx%d (%d components)", w, h, comps)
			}
			return JPEGInfo{Width: w, Height: h, Components: comps}, nil
		}
		pos += segLen
	}
	return JPEGInfo{}, errors.New("JPEG missing start-of-frame marker")
}

// BuildImagesPDF builds a valid, standards-compliant PDF 1.7 document with one
// page per input image. JPEGs are embedded directly via /DCTDecode; PNGs are
// embedded via /FlateDecode RGB plus an optional /SMask grayscale alpha channel.
func BuildImagesPDF(images []ImageInput, opts PageLayoutOptions) ([]byte, error) {
	if len(images) == 0 {
		return nil, errors.New("add at least one image to build a PDF")
	}
	if len(images) > MaxImages {
		return nil, fmt.Errorf("cannot combine more than %d images into one PDF", MaxImages)
	}

	nextNum := 3 // 1=Catalog, 2=Pages
	objects := make([]serializedObj, 2)
	pageRefs := make([]pdftool.Value, 0, len(images))

	addObj := func(val pdftool.Value) int {
		num := nextNum
		nextNum++
		objects = append(objects, serializedObj{num: num, val: val})
		return num
	}

	for idx, item := range images {
		if len(item.Data) == 0 {
			return nil, fmt.Errorf("image %d is empty", idx+1)
		}
		fmtName := strings.ToLower(strings.TrimSpace(item.Format))
		if fmtName == "" {
			if len(item.Data) >= 3 && item.Data[0] == 0xFF && item.Data[1] == 0xD8 && item.Data[2] == 0xFF {
				fmtName = "jpeg"
			} else if len(item.Data) >= 8 && bytes.Equal(item.Data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
				fmtName = "png"
			}
		}

		var imgW, imgH int
		var imgObjNum int

		switch fmtName {
		case "jpeg", "jpg":
			info, err := ParseJPEGInfo(item.Data)
			if err != nil {
				return nil, fmt.Errorf("image %d: %w", idx+1, err)
			}
			imgW, imgH = info.Width, info.Height
			cs := "DeviceRGB"
			switch info.Components {
			case 1:
				cs = "DeviceGray"
			case 4:
				cs = "DeviceCMYK"
			}
			dict := []pdftool.DictEntry{
				{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "XObject"}},
				{Key: "Subtype", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Image"}},
				{Key: "Width", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(imgW)}},
				{Key: "Height", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(imgH)}},
				{Key: "ColorSpace", Val: pdftool.Value{Kind: pdftool.KindName, Name: cs}},
				{Key: "BitsPerComponent", Val: pdftool.Value{Kind: pdftool.KindInt, Int: 8}},
				{Key: "Filter", Val: pdftool.Value{Kind: pdftool.KindName, Name: "DCTDecode"}},
				{Key: "Length", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(item.Data))}},
			}
			imgObjNum = addObj(pdftool.Value{Kind: pdftool.KindStream, Dict: dict, Bytes: item.Data})

		case "png":
			cfg, err := png.DecodeConfig(bytes.NewReader(item.Data))
			if err != nil {
				return nil, fmt.Errorf("image %d: invalid PNG: %w", idx+1, err)
			}
			if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension || int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
				return nil, fmt.Errorf("image %d: PNG dimensions %dx%d out of bounds", idx+1, cfg.Width, cfg.Height)
			}
			decoded, err := png.Decode(bytes.NewReader(item.Data))
			if err != nil {
				return nil, fmt.Errorf("image %d: decoding PNG: %w", idx+1, err)
			}
			b := decoded.Bounds()
			imgW, imgH = b.Dx(), b.Dy()
			rgb := make([]byte, imgW*imgH*3)
			alpha := make([]byte, imgW*imgH)
			hasAlpha := false
			for y := range imgH {
				for x := range imgW {
					nrgba, _ := color.NRGBAModel.Convert(decoded.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
					off := (y*imgW + x) * 3
					rgb[off] = nrgba.R
					rgb[off+1] = nrgba.G
					rgb[off+2] = nrgba.B
					alpha[y*imgW+x] = nrgba.A
					if nrgba.A != 255 {
						hasAlpha = true
					}
				}
			}
			zRGB, err := compressZlib(rgb)
			if err != nil {
				return nil, err
			}
			smaskObjNum := 0
			if hasAlpha {
				zAlpha, err := compressZlib(alpha)
				if err != nil {
					return nil, err
				}
				smaskDict := []pdftool.DictEntry{
					{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "XObject"}},
					{Key: "Subtype", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Image"}},
					{Key: "Width", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(imgW)}},
					{Key: "Height", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(imgH)}},
					{Key: "ColorSpace", Val: pdftool.Value{Kind: pdftool.KindName, Name: "DeviceGray"}},
					{Key: "BitsPerComponent", Val: pdftool.Value{Kind: pdftool.KindInt, Int: 8}},
					{Key: "Filter", Val: pdftool.Value{Kind: pdftool.KindName, Name: "FlateDecode"}},
					{Key: "Length", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(zAlpha))}},
				}
				smaskObjNum = addObj(pdftool.Value{Kind: pdftool.KindStream, Dict: smaskDict, Bytes: zAlpha})
			}
			imgDict := []pdftool.DictEntry{
				{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "XObject"}},
				{Key: "Subtype", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Image"}},
				{Key: "Width", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(imgW)}},
				{Key: "Height", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(imgH)}},
				{Key: "ColorSpace", Val: pdftool.Value{Kind: pdftool.KindName, Name: "DeviceRGB"}},
				{Key: "BitsPerComponent", Val: pdftool.Value{Kind: pdftool.KindInt, Int: 8}},
				{Key: "Filter", Val: pdftool.Value{Kind: pdftool.KindName, Name: "FlateDecode"}},
			}
			if smaskObjNum > 0 {
				imgDict = append(imgDict, pdftool.DictEntry{
					Key: "SMask",
					Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: smaskObjNum, Gen: 0},
				})
			}
			imgDict = append(imgDict, pdftool.DictEntry{
				Key: "Length",
				Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(zRGB))},
			})
			imgObjNum = addObj(pdftool.Value{Kind: pdftool.KindStream, Dict: imgDict, Bytes: zRGB})

		default:
			return nil, fmt.Errorf("image %d: unsupported format %q (use JPEG or PNG)", idx+1, item.Format)
		}

		rect, err := ComputeImageLayout(imgW, imgH, opts)
		if err != nil {
			return nil, fmt.Errorf("image %d: %w", idx+1, err)
		}

		contentStr := fmt.Sprintf("q %s 0 0 %s %s %s cm /Im1 Do Q\n",
			formatNum(rect.DrawWidth), formatNum(rect.DrawHeight),
			formatNum(rect.DrawX), formatNum(rect.DrawY))
		contentBytes := []byte(contentStr)
		contentObjNum := addObj(pdftool.Value{
			Kind: pdftool.KindStream,
			Dict: []pdftool.DictEntry{
				{Key: "Length", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(contentBytes))}},
			},
			Bytes: contentBytes,
		})

		pageObjNum := addObj(pdftool.Value{
			Kind: pdftool.KindDict,
			Dict: []pdftool.DictEntry{
				{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Page"}},
				{Key: "Parent", Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: 2, Gen: 0}},
				{Key: "MediaBox", Val: pdftool.Value{Kind: pdftool.KindArray, Array: []pdftool.Value{
					{Kind: pdftool.KindInt, Int: 0},
					{Kind: pdftool.KindInt, Int: 0},
					numVal(rect.PageWidth),
					numVal(rect.PageHeight),
				}}},
				{Key: "Resources", Val: pdftool.Value{Kind: pdftool.KindDict, Dict: []pdftool.DictEntry{
					{Key: "XObject", Val: pdftool.Value{Kind: pdftool.KindDict, Dict: []pdftool.DictEntry{
						{Key: "Im1", Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: imgObjNum, Gen: 0}},
					}}},
				}}},
				{Key: "Contents", Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: contentObjNum, Gen: 0}},
			},
		})
		pageRefs = append(pageRefs, pdftool.Value{Kind: pdftool.KindRef, ObjNum: pageObjNum, Gen: 0})
	}

	objects[0] = serializedObj{
		num: 1,
		val: pdftool.Value{Kind: pdftool.KindDict, Dict: []pdftool.DictEntry{
			{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Catalog"}},
			{Key: "Pages", Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: 2, Gen: 0}},
		}},
	}
	objects[1] = serializedObj{
		num: 2,
		val: pdftool.Value{Kind: pdftool.KindDict, Dict: []pdftool.DictEntry{
			{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Pages"}},
			{Key: "Kids", Val: pdftool.Value{Kind: pdftool.KindArray, Array: pageRefs}},
			{Key: "Count", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(pageRefs))}},
		}},
	}

	return serializePDFObjects(objects), nil
}

func numVal(v float64) pdftool.Value {
	r := round2(v)
	if r == math.Trunc(r) {
		return pdftool.Value{Kind: pdftool.KindInt, Int: int64(r)}
	}
	return pdftool.Value{Kind: pdftool.KindReal, Real: formatNum(r)}
}

type serializedObj struct {
	num int
	val pdftool.Value
}

func serializePDFObjects(objects []serializedObj) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, len(objects)+1)
	for _, obj := range objects {
		offsets[obj.num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", obj.num)
		pdftool.WriteValue(&buf, obj.val)
		buf.WriteString("\nendobj\n")
	}
	xrefOff := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objects)+1)
	buf.WriteString("0000000000 65535 f \n")
	for num := 1; num <= len(objects); num++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[num])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOff)
	return buf.Bytes()
}

func compressZlib(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// --- Part 2: PDF -> Images Inspection & Content-Stream Parser ----------------

// ParseContentOps tokenizes a decompressed PDF page content stream into
// operator calls with their operand tokens.
func ParseContentOps(stream []byte) []ContentOp {
	var ops []ContentOp
	var args []string
	pos := 0
	n := len(stream)

	isWS := func(c byte) bool {
		return c == 0 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
	}
	isDelim := func(c byte) bool {
		return c == '(' || c == ')' || c == '<' || c == '>' || c == '[' || c == ']' || c == '{' || c == '}' || c == '/' || c == '%'
	}
	skipWS := func() {
		for pos < n {
			c := stream[pos]
			if isWS(c) {
				pos++
				continue
			}
			if c == '%' {
				for pos < n && stream[pos] != '\n' && stream[pos] != '\r' {
					pos++
				}
				continue
			}
			break
		}
	}

	readLiteral := func() string {
		start := pos
		pos++ // '('
		depth := 1
		for pos < n && depth > 0 {
			c := stream[pos]
			pos++
			if c == '\\' && pos < n {
				pos++
				continue
			}
			switch c {
			case '(':
				depth++
			case ')':
				depth--
			}
		}
		return string(stream[start:pos])
	}

	readBracket := func(openCh, closeCh byte) string {
		start := pos
		pos++
		depth := 1
		for pos < n && depth > 0 {
			c := stream[pos]
			if c == '(' {
				_ = readLiteral()
				continue
			}
			pos++
			switch c {
			case openCh:
				depth++
			case closeCh:
				depth--
			}
		}
		return string(stream[start:pos])
	}

	for len(ops) < MaxContentOps {
		skipWS()
		if pos >= n {
			break
		}
		c := stream[pos]
		switch {
		case c == '(':
			args = append(args, readLiteral())
		case c == '[':
			args = append(args, readBracket('[', ']'))
		case c == '<' && pos+1 < n && stream[pos+1] == '<':
			start := pos
			pos += 2
			depth := 1
			for pos+1 < n && depth > 0 {
				switch {
				case stream[pos] == '<' && stream[pos+1] == '<':
					depth++
					pos += 2
				case stream[pos] == '>' && stream[pos+1] == '>':
					depth--
					pos += 2
				default:
					pos++
				}
			}
			args = append(args, string(stream[start:pos]))
		case c == '<':
			start := pos
			pos++
			for pos < n && stream[pos] != '>' {
				pos++
			}
			if pos < n {
				pos++
			}
			args = append(args, string(stream[start:pos]))
		case c == '/':
			start := pos
			pos++
			for pos < n && !isWS(stream[pos]) && !isDelim(stream[pos]) {
				pos++
			}
			args = append(args, string(stream[start:pos]))
		case c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9'):
			start := pos
			pos++
			for pos < n && !isWS(stream[pos]) && !isDelim(stream[pos]) {
				pos++
			}
			args = append(args, string(stream[start:pos]))
		default:
			start := pos
			for pos < n && !isWS(stream[pos]) && !isDelim(stream[pos]) {
				pos++
			}
			if pos == start {
				pos++
				continue
			}
			tok := string(stream[start:pos])
			if tok == "true" || tok == "false" || tok == "null" {
				args = append(args, tok)
				continue
			}
			ops = append(ops, ContentOp{Op: tok, Args: args})
			args = nil
		}
	}
	return ops
}

// InspectPDFPages parses data, validates rangeSpec, and inspects each selected
// page's geometry, content operators, and embedded image XObjects.
func InspectPDFPages(data []byte, rangeSpec string) (*PDFInspection, error) {
	doc, err := pdftool.Parse(data)
	if err != nil {
		return nil, err
	}
	pageNums, _, err := pdftool.ParsePageRanges(rangeSpec, len(doc.Pages))
	if err != nil {
		return nil, err
	}

	out := &PDFInspection{
		Version:    doc.Version,
		TotalPages: len(doc.Pages),
		ByteSize:   len(data),
		Pages:      make([]PageInspection, 0, len(pageNums)),
	}
	warnSet := map[string]bool{}
	addDocWarn := func(msg string) {
		if !warnSet[msg] {
			warnSet[msg] = true
			out.Warnings = append(out.Warnings, msg)
		}
	}

	for _, pn := range pageNums {
		pInfo := doc.Pages[pn-1]
		w, h := pInfo.Width, pInfo.Height
		if w <= 0 {
			w = 612
		}
		if h <= 0 {
			h = 792
		}
		insp := PageInspection{
			Number:   pn,
			Width:    w,
			Height:   h,
			Rotation: pInfo.Rotation,
		}

		pageObj, err := doc.GetObject(pInfo.ObjNum)
		if err != nil || pageObj.Kind != pdftool.KindDict {
			insp.Warnings = append(insp.Warnings, "Could not load page dictionary.")
			out.Pages = append(out.Pages, insp)
			continue
		}

		// Inspect /Resources -> /XObject images and /Font types.
		var resVal pdftool.Value
		if rv, ok := pageObj.DictGet("Resources"); ok {
			resVal, _ = doc.Resolve(rv)
		} else if rv, ok := pInfo.Inherited("Resources"); ok {
			resVal, _ = doc.Resolve(rv)
		}
		if resVal.Kind == pdftool.KindDict {
			if xoRef, ok := resVal.DictGet("XObject"); ok {
				if xoDict, err := doc.Resolve(xoRef); err == nil && xoDict.Kind == pdftool.KindDict {
					for _, entry := range xoDict.Dict {
						obj, err := doc.Resolve(entry.Val)
						if err != nil || obj.Kind != pdftool.KindStream {
							continue
						}
						sub, _ := obj.DictGet("Subtype")
						if sub.Kind != pdftool.KindName || sub.Name != "Image" {
							continue
						}
						imgInfo := inspectImageXObject(doc, entry.Key, obj)
						insp.Images = append(insp.Images, imgInfo)
						if !imgInfo.Supported && imgInfo.Note != "" {
							insp.Warnings = append(insp.Warnings, imgInfo.Note)
							addDocWarn(imgInfo.Note)
						}
					}
				}
			}
			if fontRef, ok := resVal.DictGet("Font"); ok {
				if fontDict, err := doc.Resolve(fontRef); err == nil && fontDict.Kind == pdftool.KindDict {
					for _, entry := range fontDict.Dict {
						fObj, err := doc.Resolve(entry.Val)
						if err != nil || fObj.Kind != pdftool.KindDict {
							continue
						}
						sub, _ := fObj.DictGet("Subtype")
						if sub.Kind == pdftool.KindName && sub.Name == "Type0" {
							msg := "Page uses composite CID/Type0 embedded font; rendered with fallback system font."
							insp.Warnings = append(insp.Warnings, msg)
							addDocWarn(msg)
							break
						}
					}
				}
			}
		}

		// Inspect /Contents streams.
		if cRef, ok := pageObj.DictGet("Contents"); ok {
			rawStream, warn := collectContentStreamBytes(doc, cRef)
			if warn != "" {
				insp.Warnings = append(insp.Warnings, warn)
				addDocWarn(warn)
			}
			ops := ParseContentOps(rawStream)
			for _, op := range ops {
				switch op.Op {
				case "Tj", "TJ", "'", `"`:
					insp.TextOps++
				case "re", "m", "l", "c", "v", "y", "f", "F", "f*", "S", "s", "B", "B*":
					insp.PathOps++
				case "Do":
					insp.ImageOps++
				}
			}
		}
		out.Pages = append(out.Pages, insp)
	}
	return out, nil
}

func collectContentStreamBytes(doc *pdftool.Document, ref pdftool.Value) ([]byte, string) {
	resolved, err := doc.Resolve(ref)
	if err != nil {
		return nil, "Could not resolve page content stream."
	}
	var out bytes.Buffer
	var firstWarn string
	appendOne := func(v pdftool.Value) {
		obj, err := doc.Resolve(v)
		if err != nil || obj.Kind != pdftool.KindStream {
			return
		}
		decoded, err := pdftool.DecodeStream(obj)
		if err != nil {
			if firstWarn == "" {
				firstWarn = "Page content stream uses an unsupported filter: " + err.Error()
			}
			return
		}
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		if out.Len()+len(decoded) <= pdftool.MaxInflateBytes {
			out.Write(decoded)
		}
	}
	if resolved.Kind == pdftool.KindArray {
		for _, elem := range resolved.Array {
			appendOne(elem)
		}
	} else {
		appendOne(resolved)
	}
	return out.Bytes(), firstWarn
}

func inspectImageXObject(doc *pdftool.Document, name string, obj pdftool.Value) EmbeddedImageInfo {
	w, h := 0, 0
	if wv, ok := obj.DictGet("Width"); ok && wv.Kind == pdftool.KindInt {
		w = int(wv.Int)
	}
	if hv, ok := obj.DictGet("Height"); ok && hv.Kind == pdftool.KindInt {
		h = int(hv.Int)
	}
	filterName := firstFilterName(doc, obj)
	csName := colorSpaceName(doc, obj)
	_, hasSMask := obj.DictGet("SMask")

	supported := true
	note := ""
	switch filterName {
	case "", "DCTDecode", "FlateDecode":
		// Supported in both Go and Canvas2D renderer.
	case "JBIG2Decode", "JPXDecode", "CCITTFaxDecode", "LZWDecode":
		supported = false
		note = fmt.Sprintf("Image /%s uses unsupported filter /%s.", name, filterName)
	default:
		supported = false
		note = fmt.Sprintf("Image /%s uses unsupported filter /%s.", name, filterName)
	}
	return EmbeddedImageInfo{
		Name:       name,
		Width:      w,
		Height:     h,
		Filter:     filterName,
		ColorSpace: csName,
		HasSMask:   hasSMask,
		Supported:  supported,
		Note:       note,
	}
}

func firstFilterName(doc *pdftool.Document, obj pdftool.Value) string {
	fv, ok := obj.DictGet("Filter")
	if !ok {
		return ""
	}
	if res, err := doc.Resolve(fv); err == nil {
		fv = res
	}
	switch fv.Kind {
	case pdftool.KindName:
		return fv.Name
	case pdftool.KindArray:
		if len(fv.Array) > 0 && fv.Array[0].Kind == pdftool.KindName {
			return fv.Array[0].Name
		}
	}
	return ""
}

func colorSpaceName(doc *pdftool.Document, obj pdftool.Value) string {
	cv, ok := obj.DictGet("ColorSpace")
	if !ok {
		return ""
	}
	if res, err := doc.Resolve(cv); err == nil {
		cv = res
	}
	switch cv.Kind {
	case pdftool.KindName:
		return cv.Name
	case pdftool.KindArray:
		if len(cv.Array) > 0 && cv.Array[0].Kind == pdftool.KindName {
			return cv.Array[0].Name
		}
	}
	return ""
}

// --- Part 3: PDF Compressor --------------------------------------------------

// Compress optimizes a PDF by stripping metadata (/Info, XMP /Metadata,
// /PieceInfo, /Thumb), dropping unreferenced objects, optionally Flate-compressing
// uncompressed content streams, optionally recompressing embedded raster images
// according to opts.Preset, and rebuilding a clean cross-reference table.
func Compress(data []byte, opts CompressOptions) (*CompressResult, error) {
	params, err := PresetConfig(opts.Preset)
	if err != nil {
		return nil, err
	}
	doc, err := pdftool.Parse(data)
	if err != nil {
		return nil, err
	}

	origObjs := doc.ObjectCount()
	strippedMetadata := false
	if opts.StripMetadata {
		if _, hasInfo := doc.Trailer().DictGet("Info"); hasInfo {
			strippedMetadata = true
		}
		if rootRef, ok := doc.Trailer().DictGet("Root"); ok {
			if cat, err := doc.Resolve(rootRef); err == nil && cat.Kind == pdftool.KindDict {
				if _, hasMeta := cat.DictGet("Metadata"); hasMeta {
					strippedMetadata = true
				}
			}
		}
	}

	nextNum := 3 // 1=Catalog, 2=Pages
	objects := make([]serializedObj, 2)
	refMap := make(map[int]int)
	pageRefs := make([]pdftool.Value, 0, len(doc.Pages))
	compressedStreams := 0
	recompressedImages := 0

	var copyValue func(v pdftool.Value, depth int) (pdftool.Value, error)
	copyObject := func(oldNum, depth int) (int, error) {
		if mapped, ok := refMap[oldNum]; ok {
			return mapped, nil
		}
		if nextNum > MaxCompressObjects {
			return 0, fmt.Errorf("%w: object limit exceeded during compression", pdftool.ErrCorrupt)
		}
		raw, err := doc.GetObject(oldNum)
		if err != nil {
			return 0, err
		}
		if raw.Kind == pdftool.KindDict {
			if t, ok := raw.DictGet("Type"); ok && t.Kind == pdftool.KindName && (t.Name == "Catalog" || t.Name == "Pages") {
				return 0, nil
			}
		}
		newNum := nextNum
		nextNum++
		refMap[oldNum] = newNum
		slot := len(objects)
		objects = append(objects, serializedObj{num: newNum})

		cloned, err := copyValue(raw, depth+1)
		if err != nil {
			return 0, err
		}
		if cloned.Kind == pdftool.KindStream {
			cloned = optimizeStream(doc, cloned, opts, params, &compressedStreams, &recompressedImages)
		}
		objects[slot].val = cloned
		return newNum, nil
	}

	copyValue = func(v pdftool.Value, depth int) (pdftool.Value, error) {
		if depth > maxNestDepth {
			return pdftool.Value{Kind: pdftool.KindNull}, nil
		}
		switch v.Kind {
		case pdftool.KindRef:
			mapped, err := copyObject(v.ObjNum, depth)
			if err != nil {
				return pdftool.Value{}, err
			}
			if mapped == 0 {
				return pdftool.Value{Kind: pdftool.KindNull}, nil
			}
			return pdftool.Value{Kind: pdftool.KindRef, ObjNum: mapped, Gen: 0}, nil
		case pdftool.KindArray:
			arr := make([]pdftool.Value, len(v.Array))
			for i, elem := range v.Array {
				c, err := copyValue(elem, depth+1)
				if err != nil {
					return pdftool.Value{}, err
				}
				arr[i] = c
			}
			return pdftool.Value{Kind: pdftool.KindArray, Array: arr}, nil
		case pdftool.KindDict:
			entries := make([]pdftool.DictEntry, 0, len(v.Dict))
			for _, e := range v.Dict {
				if opts.StripMetadata && (e.Key == "Metadata" || e.Key == "PieceInfo" || e.Key == "Thumb") {
					strippedMetadata = true
					continue
				}
				c, err := copyValue(e.Val, depth+1)
				if err != nil {
					return pdftool.Value{}, err
				}
				entries = append(entries, pdftool.DictEntry{Key: e.Key, Val: c})
			}
			return pdftool.Value{Kind: pdftool.KindDict, Dict: entries}, nil
		case pdftool.KindStream:
			entries := make([]pdftool.DictEntry, 0, len(v.Dict)+1)
			hasLen := false
			for _, e := range v.Dict {
				if opts.StripMetadata && (e.Key == "Metadata" || e.Key == "PieceInfo") {
					strippedMetadata = true
					continue
				}
				if e.Key == "Length" {
					entries = append(entries, pdftool.DictEntry{Key: "Length", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(v.Bytes))}})
					hasLen = true
					continue
				}
				c, err := copyValue(e.Val, depth+1)
				if err != nil {
					return pdftool.Value{}, err
				}
				entries = append(entries, pdftool.DictEntry{Key: e.Key, Val: c})
			}
			if !hasLen {
				entries = append(entries, pdftool.DictEntry{Key: "Length", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(v.Bytes))}})
			}
			return pdftool.Value{Kind: pdftool.KindStream, Dict: entries, Bytes: v.Bytes}, nil
		default:
			return v, nil
		}
	}

	for _, pInfo := range doc.Pages {
		origPage, err := doc.GetObject(pInfo.ObjNum)
		if err != nil || origPage.Kind != pdftool.KindDict {
			return nil, fmt.Errorf("%w: could not load page %d", pdftool.ErrCorrupt, pInfo.Number)
		}
		pageObjNum := nextNum
		nextNum++
		slot := len(objects)
		objects = append(objects, serializedObj{num: pageObjNum})

		seenKeys := map[string]bool{}
		newDict := make([]pdftool.DictEntry, 0, len(origPage.Dict)+4)
		for _, e := range origPage.Dict {
			switch e.Key {
			case "Parent":
				newDict = append(newDict, pdftool.DictEntry{Key: "Parent", Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: 2, Gen: 0}})
				seenKeys["Parent"] = true
			case "StructParents", "B":
				// Drop document-global structure back-references.
			case "Metadata", "PieceInfo", "Thumb":
				if opts.StripMetadata {
					strippedMetadata = true
					continue
				}
				cloned, err := copyValue(e.Val, 1)
				if err != nil {
					return nil, err
				}
				newDict = append(newDict, pdftool.DictEntry{Key: e.Key, Val: cloned})
				seenKeys[e.Key] = true
			default:
				cloned, err := copyValue(e.Val, 1)
				if err != nil {
					return nil, err
				}
				newDict = append(newDict, pdftool.DictEntry{Key: e.Key, Val: cloned})
				seenKeys[e.Key] = true
			}
		}
		if !seenKeys["Parent"] {
			newDict = append(newDict, pdftool.DictEntry{Key: "Parent", Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: 2, Gen: 0}})
		}
		for _, inhKey := range []string{"MediaBox", "CropBox", "Resources", "Rotate"} {
			if !seenKeys[inhKey] {
				if val, ok := pInfo.Inherited(inhKey); ok {
					cloned, err := copyValue(val, 1)
					if err != nil {
						return nil, err
					}
					newDict = append(newDict, pdftool.DictEntry{Key: inhKey, Val: cloned})
				}
			}
		}
		objects[slot].val = pdftool.Value{Kind: pdftool.KindDict, Dict: newDict}
		pageRefs = append(pageRefs, pdftool.Value{Kind: pdftool.KindRef, ObjNum: pageObjNum, Gen: 0})
	}

	objects[0] = serializedObj{
		num: 1,
		val: pdftool.Value{Kind: pdftool.KindDict, Dict: []pdftool.DictEntry{
			{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Catalog"}},
			{Key: "Pages", Val: pdftool.Value{Kind: pdftool.KindRef, ObjNum: 2, Gen: 0}},
		}},
	}
	objects[1] = serializedObj{
		num: 2,
		val: pdftool.Value{Kind: pdftool.KindDict, Dict: []pdftool.DictEntry{
			{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Pages"}},
			{Key: "Kids", Val: pdftool.Value{Kind: pdftool.KindArray, Array: pageRefs}},
			{Key: "Count", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(pageRefs))}},
		}},
	}

	outBytes := serializePDFObjects(objects)
	saved := len(data) - len(outBytes)
	pct := 0.0
	if len(data) > 0 {
		pct = round2(float64(saved) / float64(len(data)) * 100)
	}
	removed := max(0, origObjs-len(objects))
	return &CompressResult{
		Bytes:              outBytes,
		OriginalSize:       len(data),
		CompressedSize:     len(outBytes),
		SavedBytes:         saved,
		SavedPercent:       pct,
		PageCount:          len(doc.Pages),
		OriginalObjects:    origObjs,
		OutputObjects:      len(objects),
		RemovedObjects:     removed,
		StrippedMetadata:   strippedMetadata,
		CompressedStreams:  compressedStreams,
		RecompressedImages: recompressedImages,
	}, nil
}

func optimizeStream(doc *pdftool.Document, stm pdftool.Value, opts CompressOptions, params PresetParams, compressedStreams, recompressedImages *int) pdftool.Value {
	sub, hasSub := stm.DictGet("Subtype")
	isImage := hasSub && sub.Kind == pdftool.KindName && sub.Name == "Image"

	if isImage && opts.RecompressImages {
		if replaced, ok := tryRecompressImageStream(doc, stm, params); ok {
			*recompressedImages++
			return replaced
		}
		return stm
	}

	// Compress uncompressed non-image streams (e.g., page content streams) with FlateDecode.
	if !isImage && opts.CompressStreams {
		if _, hasFilter := stm.DictGet("Filter"); !hasFilter && len(stm.Bytes) >= 64 {
			if zBytes, err := compressZlib(stm.Bytes); err == nil && len(zBytes)+24 < len(stm.Bytes) {
				dict := make([]pdftool.DictEntry, 0, len(stm.Dict)+1)
				for _, e := range stm.Dict {
					if e.Key == "Length" {
						dict = append(dict, pdftool.DictEntry{Key: "Length", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(zBytes))}})
						continue
					}
					dict = append(dict, e)
				}
				dict = append(dict, pdftool.DictEntry{Key: "Filter", Val: pdftool.Value{Kind: pdftool.KindName, Name: "FlateDecode"}})
				*compressedStreams++
				return pdftool.Value{Kind: pdftool.KindStream, Dict: dict, Bytes: zBytes}
			}
		}
	}
	return stm
}

func tryRecompressImageStream(doc *pdftool.Document, stm pdftool.Value, params PresetParams) (pdftool.Value, bool) {
	// Skip image masks or alpha-masked images to avoid visual artifacts.
	if _, hasSMask := stm.DictGet("SMask"); hasSMask {
		return stm, false
	}
	if _, hasMask := stm.DictGet("Mask"); hasMask {
		return stm, false
	}
	if im, ok := stm.DictGet("ImageMask"); ok && im.Kind == pdftool.KindBool && im.Bool {
		return stm, false
	}

	filter := firstFilterName(doc, stm)
	var img image.Image
	switch filter {
	case "DCTDecode":
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(stm.Bytes))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
			return stm, false
		}
		decoded, err := jpeg.Decode(bytes.NewReader(stm.Bytes))
		if err != nil {
			return stm, false
		}
		img = decoded
	case "FlateDecode", "":
		wv, okW := stm.DictGet("Width")
		hv, okH := stm.DictGet("Height")
		if !okW || !okH || wv.Kind != pdftool.KindInt || hv.Kind != pdftool.KindInt {
			return stm, false
		}
		w, h := int(wv.Int), int(hv.Int)
		if w < 1 || h < 1 || w > MaxImageDimension || h > MaxImageDimension || int64(w)*int64(h) > MaxImagePixels {
			return stm, false
		}
		bpc := 8
		if bv, ok := stm.DictGet("BitsPerComponent"); ok && bv.Kind == pdftool.KindInt {
			bpc = int(bv.Int)
		}
		if bpc != 8 {
			return stm, false
		}
		cs := colorSpaceName(doc, stm)
		if cs != "DeviceRGB" && cs != "DeviceGray" {
			return stm, false
		}
		raw, err := pdftool.DecodeStream(stm)
		if err != nil {
			return stm, false
		}
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		if cs == "DeviceRGB" {
			if len(raw) < w*h*3 {
				return stm, false
			}
			for y := range h {
				for x := range w {
					off := (y*w + x) * 3
					rgba.SetRGBA(x, y, color.RGBA{raw[off], raw[off+1], raw[off+2], 255})
				}
			}
		} else {
			if len(raw) < w*h {
				return stm, false
			}
			for y := range h {
				for x := range w {
					g := raw[y*w+x]
					rgba.SetRGBA(x, y, color.RGBA{g, g, g, 255})
				}
			}
		}
		img = rgba
	default:
		return stm, false
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	targetW, targetH := w, h
	if params.MaxEdgePx > 0 && (w > params.MaxEdgePx || h > params.MaxEdgePx) {
		scale := math.Min(float64(params.MaxEdgePx)/float64(w), float64(params.MaxEdgePx)/float64(h))
		targetW = max(1, int(math.Round(float64(w)*scale)))
		targetH = max(1, int(math.Round(float64(h)*scale)))
		img = downscaleBilinear(img, targetW, targetH)
	}

	var jbuf bytes.Buffer
	if err := jpeg.Encode(&jbuf, img, &jpeg.Options{Quality: params.Quality}); err != nil {
		return stm, false
	}
	if jbuf.Len() >= len(stm.Bytes) {
		return stm, false
	}

	newBytes := jbuf.Bytes()
	newDict := []pdftool.DictEntry{
		{Key: "Type", Val: pdftool.Value{Kind: pdftool.KindName, Name: "XObject"}},
		{Key: "Subtype", Val: pdftool.Value{Kind: pdftool.KindName, Name: "Image"}},
		{Key: "Width", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(targetW)}},
		{Key: "Height", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(targetH)}},
		{Key: "ColorSpace", Val: pdftool.Value{Kind: pdftool.KindName, Name: "DeviceRGB"}},
		{Key: "BitsPerComponent", Val: pdftool.Value{Kind: pdftool.KindInt, Int: 8}},
		{Key: "Filter", Val: pdftool.Value{Kind: pdftool.KindName, Name: "DCTDecode"}},
		{Key: "Length", Val: pdftool.Value{Kind: pdftool.KindInt, Int: int64(len(newBytes))}},
	}
	return pdftool.Value{Kind: pdftool.KindStream, Dict: newDict, Bytes: newBytes}, true
}

func downscaleBilinear(src image.Image, dstW, dstH int) *image.RGBA {
	sb := src.Bounds()
	srcW, srcH := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := range dstH {
		sy := (float64(y)+0.5)*float64(srcH)/float64(dstH) - 0.5
		y0 := max(0, min(srcH-1, int(math.Floor(sy))))
		y1 := max(0, min(srcH-1, y0+1))
		fy := sy - float64(y0)
		if fy < 0 {
			fy = 0
		}
		for x := range dstW {
			sx := (float64(x)+0.5)*float64(srcW)/float64(dstW) - 0.5
			x0 := max(0, min(srcW-1, int(math.Floor(sx))))
			x1 := max(0, min(srcW-1, x0+1))
			fx := sx - float64(x0)
			if fx < 0 {
				fx = 0
			}
			c00, _ := color.RGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y0)).(color.RGBA)
			c10, _ := color.RGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y0)).(color.RGBA)
			c01, _ := color.RGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y1)).(color.RGBA)
			c11, _ := color.RGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y1)).(color.RGBA)

			lerp := func(a, b, c, d uint8) uint8 {
				top := float64(a)*(1-fx) + float64(b)*fx
				bot := float64(c)*(1-fx) + float64(d)*fx
				return uint8(math.Round(top*(1-fy) + bot*fy))
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: lerp(c00.R, c10.R, c01.R, c11.R),
				G: lerp(c00.G, c10.G, c01.G, c11.G),
				B: lerp(c00.B, c10.B, c01.B, c11.B),
				A: 255,
			})
		}
	}
	return dst
}
