package mcptools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"

	"golang.org/x/image/draw"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/pkg/tools/audioconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/favicon"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
	"github.com/FumingPower3925/libreutils/pkg/tools/imgconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdfconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/videoconv"
)

func partialMediaAdapters() []Adapter {
	return []Adapter{
		{
			Slug:        "audio-converter",
			Support:     SupportPartial,
			NativeNotes: "Native Go supports WAV/FLAC decode and WAV/FLAC/MP3 encode plus resample/trim/normalize/inspect. MP3/Ogg/M4A/WebM decoding and Opus/AAC encoding are browser-only and return unsupported_in_native.",
			Gaps: []string{
				"MP3, Ogg Opus, WebM, and M4A decoding require browser decodeAudioData",
				"Opus and AAC encoding require browser WebCodecs AudioEncoder",
			},
			Example: map[string]any{"operation": "inspect", "input_path": "clip.wav"},
			Ops: map[string]OpHandler{
				"inspect": handleAudioInspect,
				"convert": handleAudioConvert,
			},
		},
		{
			Slug:        "image-compressor",
			Support:     SupportPartial,
			NativeNotes: "Native Go decodes JPEG, PNG, WebP, GIF, BMP, TIFF, ICO and encodes JPEG, PNG, GIF, ICO, BMP. WebP/AVIF encoding and SVG rasterization are browser-only and return unsupported_in_native.",
			Gaps: []string{
				"WebP output encoding is browser-only",
				"AVIF input/output and SVG rasterization are browser-only",
			},
			Example: map[string]any{"input_path": "photo.png", "format": "jpeg", "quality": 80, "output_path": "photo.jpg"},
			Ops: map[string]OpHandler{
				"compress": handleImageCompress,
			},
		},
		{
			Slug:        "image-converter",
			Support:     SupportPartial,
			NativeNotes: "Native Go decodes JPEG, PNG, WebP, GIF, BMP, TIFF, ICO and encodes PNG, JPEG, GIF, BMP, and multi-size ICO. WebP/AVIF encoding and SVG rasterization are browser-only and return unsupported_in_native.",
			Gaps: []string{
				"WebP output encoding is browser-only",
				"AVIF input/output and SVG rasterization are browser-only",
			},
			Example: map[string]any{"input_path": "logo.png", "target_format": "ico", "output_path": "logo.ico"},
			Ops: map[string]OpHandler{
				"convert": handleImageConvert,
			},
		},
		{
			Slug:        "pdf-converter",
			Support:     SupportPartial,
			NativeNotes: "Native Go supports images_to_pdf (JPEG/PNG), compress, and inspect. PDF-to-image rasterization is browser-only and returns unsupported_in_native.",
			Gaps: []string{
				"PDF page rasterization to PNG/JPEG/WebP requires browser Canvas",
			},
			Example: map[string]any{"operation": "inspect", "input_path": "doc.pdf"},
			Ops: map[string]OpHandler{
				"images_to_pdf": handlePDFImagesToPDF,
				"compress":      handlePDFCompress,
				"inspect":       handlePDFConvInspect,
				"pdf_to_images": handlePDFToImages,
			},
		},
		{
			Slug:        "favicon-generator",
			Support:     SupportPartial,
			NativeNotes: "Native Go supports build_ico, build_bundle, manifest, html_tags, and monogram validation. Monogram Canvas rendering is browser-only and returns unsupported_in_native.",
			Gaps: []string{
				"Monogram icon rasterization requires browser Canvas2D",
			},
			Example: map[string]any{"operation": "html_tags", "path_prefix": "/", "theme_color": "#ffffff"},
			Ops: map[string]OpHandler{
				"build_ico":    handleFaviconBuildICO,
				"build_bundle": handleFaviconBuildBundle,
				"manifest":     handleFaviconManifest,
				"html_tags":    handleFaviconHTMLTags,
				"monogram":     handleFaviconMonogram,
			},
		},
		{
			Slug:        "video-converter",
			Support:     SupportInspectOnly,
			NativeNotes: "Inspect-only natively (MP4, MOV, WebM, MKV, GIF). Video transcoding requires browser WebCodecs or external ffmpeg and returns unsupported_in_native.",
			Gaps: []string{
				"Video transcoding (H.264/VP9/AV1, GIF export, audio extraction) requires WebCodecs or ffmpeg",
			},
			Example: map[string]any{"operation": "inspect", "input_path": "clip.mp4"},
			Ops: map[string]OpHandler{
				"inspect":   handleVideoInspect,
				"transcode": handleVideoTranscode,
			},
		},
	}
}

func isSVGBytes(data []byte) bool {
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	s := strings.ToLower(strings.TrimSpace(string(head)))
	return strings.HasPrefix(s, "<svg") || (strings.HasPrefix(s, "<?xml") && strings.Contains(s, "<svg"))
}

func isAVIFBytes(data []byte) bool {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return false
	}
	brand := string(data[8:12])
	return brand == "avif" || brand == "avis"
}

// --- audio-converter ---

func handleAudioInspect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	info := audioconv.Detect(data)
	if info.Format == "" {
		return mcp.CallResult{}, mcp.ErrInvalidInput("unrecognized audio format")
	}
	res := map[string]any{
		"info":  info,
		"bytes": len(data),
	}
	switch info.Format {
	case "mp3":
		if m, err := audioconv.ReadMP3(data); err == nil {
			res["mp3"] = m
		}
	case "ogg":
		if o, err := audioconv.ReadOgg(data); err == nil {
			res["ogg"] = o
		}
	case "m4a":
		if m, err := audioconv.ReadM4A(data); err == nil {
			res["m4a"] = m
		}
	case "webm", "mkv":
		if w, err := audioconv.ReadWebM(data); err == nil {
			res["webm"] = w
		}
	}
	return mcp.SuccessResult(res)
}

func handleAudioConvert(ctx context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath    string   `json:"input_path"`
		InputBase64  string   `json:"input_base64"`
		TargetFormat string   `json:"target_format"`
		SampleRate   int      `json:"sample_rate"`
		Channels     int      `json:"channels"`
		Bits         int      `json:"bits"`
		MP3Kbps      int      `json:"mp3_kbps"`
		ResampleMode string   `json:"resample_mode"`
		TrimStart    float64  `json:"trim_start"`
		TrimEnd      *float64 `json:"trim_end"`
		Normalize    bool     `json:"normalize"`
		OutputPath   string   `json:"output_path"`
		Overwrite    bool     `json:"overwrite"`
		CreateDirs   bool     `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	target := strings.ToLower(strings.TrimSpace(in.TargetFormat))
	switch target {
	case "wav", "flac", "mp3":
	case "opus", "ogg", "aac", "m4a", "webm", "mkv":
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative(fmt.Sprintf("%s audio encoding requires browser WebCodecs AudioEncoder and is not available natively; native outputs are wav, flac, and mp3", target)).WithPath("target_format")
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unsupported target_format %q (native: wav, flac, mp3)", target)).WithPath("target_format")
	}

	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	info := audioconv.Detect(data)
	var pcm *audioconv.PCM
	switch info.Format {
	case "wav":
		pcm, err = audioconv.DecodeWAV(data)
	case "flac":
		_, pcm, err = audioconv.DecodeFLAC(data)
	case "mp3", "ogg", "m4a", "webm", "mkv":
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative(fmt.Sprintf("decoding %s input requires browser decodeAudioData and is not available natively; native inputs are wav and flac", info.Format))
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput("unrecognized or unsupported audio input (native inputs: wav, flac)")
	}
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	ch := pcm.Channels
	rate := pcm.Rate

	if in.TrimStart > 0 || in.TrimEnd != nil {
		end := 0.0
		hasEnd := false
		if in.TrimEnd != nil {
			end = *in.TrimEnd
			hasEnd = true
		}
		ch, err = audioconv.Trim(ch, rate, in.TrimStart, end, hasEnd)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	}
	if ctx.Err() != nil {
		return mcp.CallResult{}, mcp.ErrInternal("cancelled")
	}
	if in.Channels > 0 && in.Channels != len(ch) {
		ch, err = audioconv.SetChannels(ch, in.Channels)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("channels")
		}
	}
	if in.SampleRate > 0 && in.SampleRate != rate {
		ch, err = audioconv.Resample(ch, rate, in.SampleRate, stringOrDefault(in.ResampleMode, audioconv.ResampleSinc))
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("sample_rate")
		}
		rate = in.SampleRate
	}
	if ctx.Err() != nil {
		return mcp.CallResult{}, mcp.ErrInternal("cancelled")
	}
	var normGain float64
	if in.Normalize {
		ch, normGain, _, err = audioconv.Normalize(ch)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	}

	var encoded []byte
	switch target {
	case "wav":
		bits := in.Bits
		if bits <= 0 {
			bits = 16
		}
		encoded, err = audioconv.EncodeWAV(ch, rate, bits)
	case "flac":
		bits := in.Bits
		if bits <= 0 {
			bits = 16
		}
		encoded, err = audioconv.EncodeFLAC(ch, rate, bits)
	case "mp3":
		if !slices.Contains(audioconv.MP3SampleRates, rate) {
			ch, err = audioconv.Resample(ch, rate, 44100, audioconv.ResampleSinc)
			if err != nil {
				return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
			}
			rate = 44100
		}
		kbps := in.MP3Kbps
		if kbps <= 0 {
			kbps = 192
		}
		encoded, err = audioconv.EncodeMP3(ch, rate, kbps)
	}
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	outInfo, err := sb.WriteOutputBytes(in.OutputPath, encoded, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	samples := 0
	if len(ch) > 0 {
		samples = len(ch[0])
	}
	return mcp.SuccessResult(map[string]any{
		"source_format": info.Format,
		"target_format": target,
		"sample_rate":   rate,
		"channels":      len(ch),
		"samples":       samples,
		"norm_gain":     normGain,
		"output":        outInfo,
	})
}

// --- image-compressor ---

func handleImageCompress(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
		Format      string `json:"format"`
		Quality     int    `json:"quality"`
		MaxWidth    int    `json:"max_width"`
		MaxHeight   int    `json:"max_height"`
		OutputPath  string `json:"output_path"`
		Overwrite   bool   `json:"overwrite"`
		CreateDirs  bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	fmtLower := strings.ToLower(strings.TrimSpace(in.Format))
	if fmtLower == "webp" || fmtLower == "avif" {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative(fmt.Sprintf("%s image encoding requires browser Canvas and is not available natively; native outputs are jpeg, png, gif, ico, and bmp", fmtLower)).WithPath("format")
	}

	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	if isAVIFBytes(data) {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative("AVIF decoding requires browser codecs and is not available natively")
	}
	if isSVGBytes(data) {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative("SVG rasterization requires browser Canvas and is not available natively; use svg_optimizer for SVG markup optimization")
	}

	targetFmt := imagecompress.Format(fmtLower)
	if fmtLower == "jpg" {
		targetFmt = imagecompress.FormatJPEG
	}
	res, err := imagecompress.Compress(data, imagecompress.Options{
		Format:    targetFmt,
		Quality:   in.Quality,
		MaxWidth:  in.MaxWidth,
		MaxHeight: in.MaxHeight,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, res.Data, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"format":        string(res.Format),
		"orig_width":    res.OrigWidth,
		"orig_height":   res.OrigHeight,
		"width":         res.Width,
		"height":        res.Height,
		"original_size": res.OriginalSize,
		"output_size":   res.OutputSize,
		"frames":        res.Frames,
		"colors":        res.Colors,
		"output":        outInfo,
	})
}

// --- image-converter ---

func handleImageConvert(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath    string `json:"input_path"`
		InputBase64  string `json:"input_base64"`
		TargetFormat string `json:"target_format"`
		Quality      int    `json:"quality"`
		ResizeMode   string `json:"resize_mode"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		LockAspect   *bool  `json:"lock_aspect"`
		Matte        string `json:"matte"`
		ICOSizes     []int  `json:"ico_sizes"`
		OutputPath   string `json:"output_path"`
		Overwrite    bool   `json:"overwrite"`
		CreateDirs   bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	target := strings.ToLower(strings.TrimSpace(in.TargetFormat))
	if target == "jpg" {
		target = "jpeg"
	}
	if target == "webp" || target == "avif" {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative(fmt.Sprintf("%s output encoding requires browser Canvas and is not available natively; native outputs are png, jpeg, gif, bmp, and ico", target)).WithPath("target_format")
	}
	switch target {
	case "png", "jpeg", "gif", "bmp", "ico":
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unsupported target_format %q (native: png, jpeg, gif, bmp, ico)", target)).WithPath("target_format")
	}

	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	if isAVIFBytes(data) {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative("AVIF decoding requires browser codecs and is not available natively")
	}
	if isSVGBytes(data) {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative("SVG rasterization requires browser Canvas and is not available natively")
	}

	dec, err := imagecompress.Decode(data, imagecompress.Options{})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	src := &image.NRGBA{Pix: dec.RGBA, Stride: dec.Width * 4, Rect: image.Rect(0, 0, dec.Width, dec.Height)}

	resizeMode := stringOrDefault(strings.ToLower(in.ResizeMode), "none")
	dstW, dstH := dec.Width, dec.Height
	if resizeMode != "none" && (in.Width > 0 || in.Height > 0) {
		dstW, dstH, err = imgconv.CalculateResize(dec.Width, dec.Height, imgconv.ResizeOptions{
			Mode:       resizeMode,
			Width:      in.Width,
			Height:     in.Height,
			LockAspect: boolOrDefaultTrue(in.LockAspect),
		})
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
		if dstW > imgconv.MaxDimension || dstH > imgconv.MaxDimension {
			return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("resized dimensions %dx%d exceed %d limit", dstW, dstH, imgconv.MaxDimension))
		}
		src = resizeNRGBA(src, dstW, dstH)
	}

	matte := imgconv.RGBA{R: 255, G: 255, B: 255, A: 255}
	if in.Matte != "" {
		matte, err = imgconv.ParseHexColor(in.Matte)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("matte")
		}
	}

	quality := in.Quality
	if quality <= 0 {
		quality = 90
	}

	var encoded []byte
	switch target {
	case "png":
		var buf bytes.Buffer
		if err := png.Encode(&buf, src); err != nil {
			return mcp.CallResult{}, mcp.ErrInternal(err.Error())
		}
		encoded = buf.Bytes()
	case "jpeg":
		flat := flattenNRGBA(src, matte)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: quality}); err != nil {
			return mcp.CallResult{}, mcp.ErrInternal(err.Error())
		}
		encoded = buf.Bytes()
	case "gif":
		var buf bytes.Buffer
		if err := gif.Encode(&buf, src, nil); err != nil {
			return mcp.CallResult{}, mcp.ErrInternal(err.Error())
		}
		encoded = buf.Bytes()
	case "bmp":
		encoded, err = imgconv.EncodeBMP(dstW, dstH, src.Pix, 24, matte)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	case "ico":
		sizes := in.ICOSizes
		if len(sizes) == 0 {
			sizes = favicon.ICOSizes
		}
		frames := make([]imgconv.ICOFrame, 0, len(sizes))
		for _, sz := range sizes {
			if sz <= 0 || sz > 256 {
				return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("ICO size %d must be between 1 and 256", sz)).WithPath("ico_sizes")
			}
			scaled := resizeNRGBA(src, sz, sz)
			var buf bytes.Buffer
			if err := png.Encode(&buf, scaled); err != nil {
				return mcp.CallResult{}, mcp.ErrInternal(err.Error())
			}
			frames = append(frames, imgconv.ICOFrame{Width: sz, Height: sz, PNG: buf.Bytes()})
		}
		encoded, err = imgconv.BuildICO(frames)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
	}

	outInfo, err := sb.WriteOutputBytes(in.OutputPath, encoded, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"source_format": string(dec.Format),
		"target_format": target,
		"width":         dstW,
		"height":        dstH,
		"output":        outInfo,
	})
}

func resizeNRGBA(src *image.NRGBA, w, h int) *image.NRGBA {
	if src.Bounds().Dx() == w && src.Bounds().Dy() == h {
		return src
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func flattenNRGBA(src *image.NRGBA, matte imgconv.RGBA) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			i := y*src.Stride + x*4
			a := uint32(src.Pix[i+3])
			inv := 255 - a
			j := y*dst.Stride + x*4
			dst.Pix[j] = uint8((uint32(src.Pix[i])*a + uint32(matte.R)*inv + 127) / 255)
			dst.Pix[j+1] = uint8((uint32(src.Pix[i+1])*a + uint32(matte.G)*inv + 127) / 255)
			dst.Pix[j+2] = uint8((uint32(src.Pix[i+2])*a + uint32(matte.B)*inv + 127) / 255)
			dst.Pix[j+3] = 255
		}
	}
	return dst
}

// --- pdf-converter ---

func handlePDFImagesToPDF(ctx context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPaths  []string `json:"input_paths"`
		PageSize    string   `json:"page_size"`
		Orientation string   `json:"orientation"`
		Margin      string   `json:"margin"`
		OutputPath  string   `json:"output_path"`
		Overwrite   bool     `json:"overwrite"`
		CreateDirs  bool     `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.InputPaths) == 0 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("input_paths must contain at least one JPEG or PNG file").WithPath("input_paths")
	}
	if len(in.InputPaths) > pdfconv.MaxImages {
		return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("too many images (%d > %d)", len(in.InputPaths), pdfconv.MaxImages))
	}

	imgs := make([]pdfconv.ImageInput, 0, len(in.InputPaths))
	var total int64
	for _, p := range in.InputPaths {
		if ctx.Err() != nil {
			return mcp.CallResult{}, mcp.ErrInternal("cancelled")
		}
		data, err := sb.ReadFile(p, 0)
		if err != nil {
			return mcp.CallResult{}, err
		}
		total += int64(len(data))
		if total > sb.MaxInputBytes {
			return mcp.CallResult{}, mcp.ErrTooLarge("combined image input exceeds max input limit")
		}
		if isAVIFBytes(data) || isSVGBytes(data) {
			return mcp.CallResult{}, mcp.ErrUnsupportedInNative(fmt.Sprintf("image %q requires browser decoding; images_to_pdf accepts JPEG and PNG natively", p))
		}
		imgs = append(imgs, pdfconv.ImageInput{Data: data})
	}

	pdfBytes, err := pdfconv.BuildImagesPDF(imgs, pdfconv.PageLayoutOptions{
		PageSize:    stringOrDefault(in.PageSize, "fit"),
		Orientation: stringOrDefault(in.Orientation, "auto"),
		Margin:      stringOrDefault(in.Margin, "none"),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, pdfBytes, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"pages":  len(imgs),
		"output": outInfo,
	})
}

func handlePDFCompress(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath        string `json:"input_path"`
		InputBase64      string `json:"input_base64"`
		Preset           string `json:"preset"`
		StripMetadata    *bool  `json:"strip_metadata"`
		CompressStreams  *bool  `json:"compress_streams"`
		RecompressImages *bool  `json:"recompress_images"`
		OutputPath       string `json:"output_path"`
		Overwrite        bool   `json:"overwrite"`
		CreateDirs       bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	res, err := pdfconv.Compress(data, pdfconv.CompressOptions{
		Preset:           pdfconv.CompressPreset(stringOrDefault(in.Preset, "medium")),
		StripMetadata:    boolOrDefaultTrue(in.StripMetadata),
		CompressStreams:  boolOrDefaultTrue(in.CompressStreams),
		RecompressImages: boolOrDefaultTrue(in.RecompressImages),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, res.Bytes, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"summary": res,
		"output":  outInfo,
	})
}

func handlePDFConvInspect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
		Ranges      string `json:"ranges"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	insp, err := pdfconv.InspectPDFPages(data, in.Ranges)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(insp)
}

func handlePDFToImages(_ context.Context, _ *mcp.Sandbox, _ json.RawMessage) (mcp.CallResult, error) {
	return mcp.CallResult{}, mcp.ErrUnsupportedInNative("PDF-to-image rasterization requires browser Canvas rendering and is not available in the native Go server")
}

// --- favicon-generator ---

func handleFaviconBuildICO(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
		Sizes       []int  `json:"sizes"`
		OutputPath  string `json:"output_path"`
		Overwrite   bool   `json:"overwrite"`
		CreateDirs  bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	if isAVIFBytes(data) || isSVGBytes(data) {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative("AVIF and SVG icon sources require browser decoding/rasterization and are not available natively")
	}
	dec, err := imagecompress.Decode(data, imagecompress.Options{})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	src := &image.NRGBA{Pix: dec.RGBA, Stride: dec.Width * 4, Rect: image.Rect(0, 0, dec.Width, dec.Height)}
	sizes := in.Sizes
	if len(sizes) == 0 {
		sizes = favicon.ICOSizes
	}
	frames := make([]favicon.ICOFrame, 0, len(sizes))
	for _, sz := range sizes {
		if sz <= 0 || sz > 256 {
			return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("size %d must be between 1 and 256", sz)).WithPath("sizes")
		}
		scaled := resizeNRGBA(src, sz, sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, scaled); err != nil {
			return mcp.CallResult{}, mcp.ErrInternal(err.Error())
		}
		frames = append(frames, favicon.ICOFrame{Width: sz, Height: sz, PNG: buf.Bytes()})
	}
	ico, err := favicon.BuildICO(frames)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, ico, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"sizes":  sizes,
		"output": outInfo,
	})
}

func handleFaviconBuildBundle(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath       string `json:"input_path"`
		InputBase64     string `json:"input_base64"`
		Name            string `json:"name"`
		ShortName       string `json:"short_name"`
		ThemeColor      string `json:"theme_color"`
		BackgroundColor string `json:"background_color"`
		PathPrefix      string `json:"path_prefix"`
		OutputPath      string `json:"output_path"`
		Overwrite       bool   `json:"overwrite"`
		CreateDirs      bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	if isAVIFBytes(data) || isSVGBytes(data) {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative("AVIF and SVG icon sources require browser decoding/rasterization and are not available natively")
	}
	dec, err := imagecompress.Decode(data, imagecompress.Options{})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	src := &image.NRGBA{Pix: dec.RGBA, Stride: dec.Width * 4, Rect: image.Rect(0, 0, dec.Width, dec.Height)}

	var entries []favicon.ZipEntry
	var icoFrames []favicon.ICOFrame
	for _, sz := range favicon.StandardSizes {
		scaled := resizeNRGBA(src, sz, sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, scaled); err != nil {
			return mcp.CallResult{}, mcp.ErrInternal(err.Error())
		}
		pngBytes := buf.Bytes()
		if slices.Contains(favicon.ICOSizes, sz) {
			icoFrames = append(icoFrames, favicon.ICOFrame{Width: sz, Height: sz, PNG: pngBytes})
		}
		filename := fmt.Sprintf("favicon-%dx%d.png", sz, sz)
		switch sz {
		case 180:
			filename = "apple-touch-icon.png"
		case 192:
			filename = "android-chrome-192x192.png"
		case 512:
			filename = "android-chrome-512x512.png"
		}
		entries = append(entries, favicon.ZipEntry{Name: filename, Data: pngBytes})
	}
	ico, err := favicon.BuildICO(icoFrames)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	entries = append(entries, favicon.ZipEntry{Name: "favicon.ico", Data: ico})

	manifest, err := favicon.BuildManifest(favicon.ManifestOptions{
		Name:            stringOrDefault(in.Name, "App"),
		ShortName:       in.ShortName,
		ThemeColor:      stringOrDefault(in.ThemeColor, "#ffffff"),
		BackgroundColor: stringOrDefault(in.BackgroundColor, "#ffffff"),
		PathPrefix:      in.PathPrefix,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	entries = append(entries, favicon.ZipEntry{Name: "site.webmanifest", Data: []byte(manifest)})

	zipBytes, err := favicon.BuildZip(entries)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInternal(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, zipBytes, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"entries":   len(entries),
		"html_tags": favicon.HTMLTags(in.PathPrefix, in.ThemeColor),
		"output":    outInfo,
	})
}

func handleFaviconManifest(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Name            string `json:"name"`
		ShortName       string `json:"short_name"`
		ThemeColor      string `json:"theme_color"`
		BackgroundColor string `json:"background_color"`
		PathPrefix      string `json:"path_prefix"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	manifest, err := favicon.BuildManifest(favicon.ManifestOptions{
		Name:            in.Name,
		ShortName:       in.ShortName,
		ThemeColor:      stringOrDefault(in.ThemeColor, "#ffffff"),
		BackgroundColor: stringOrDefault(in.BackgroundColor, "#ffffff"),
		PathPrefix:      in.PathPrefix,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{"manifest": manifest})
}

func handleFaviconHTMLTags(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		PathPrefix string `json:"path_prefix"`
		ThemeColor string `json:"theme_color"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"path_prefix": favicon.NormalizePathPrefix(in.PathPrefix),
		"html":        favicon.HTMLTags(in.PathPrefix, in.ThemeColor),
	})
}

func handleFaviconMonogram(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text         string `json:"text"`
		Shape        string `json:"shape"`
		Background   string `json:"background"`
		Foreground   string `json:"foreground"`
		ValidateOnly bool   `json:"validate_only"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	err := favicon.ValidateMonogram(favicon.MonogramOptions{
		Text:       in.Text,
		Shape:      stringOrDefault(in.Shape, "rounded"),
		Background: stringOrDefault(in.Background, "#2563eb"),
		Foreground: stringOrDefault(in.Foreground, "#ffffff"),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	if !in.ValidateOnly {
		return mcp.CallResult{}, mcp.ErrUnsupportedInNative("monogram icon rendering requires browser Canvas2D and is not available in the native Go server; pass validate_only: true to validate parameters")
	}
	return mcp.SuccessResult(map[string]any{"valid": true})
}

// --- video-converter (inspect-only) ---

func handleVideoInspect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, videoconv.MaxFileBytes)
	if err != nil {
		return mcp.CallResult{}, err
	}
	sniff := videoconv.Sniff(data)
	if sniff.Container == videoconv.ContainerGIF {
		gifInfo, err := videoconv.InspectGIF(data)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
		return mcp.SuccessResult(map[string]any{
			"sniff": sniff,
			"gif":   gifInfo,
		})
	}
	info, err := videoconv.Inspect(data)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"sniff": sniff,
		"info":  info,
	})
}

func handleVideoTranscode(_ context.Context, _ *mcp.Sandbox, _ json.RawMessage) (mcp.CallResult, error) {
	return mcp.CallResult{}, mcp.ErrUnsupportedInNative("video transcoding requires browser WebCodecs/OffscreenCanvas and is not available in the native Go server; use ffmpeg for CLI video transcoding")
}
