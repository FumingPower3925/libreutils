// Package videoconv provides pure-Go, zero-dependency video container
// inspection, ISO-BMFF MP4/MOV demuxing and 2-pass muxing, EBML WebM/MKV
// demuxing and WebM muxing, WAV and Ogg/Opus audio encoding, compression
// target calculation, and GIF89a animated GIF encoding.
//
// It uses only the Go standard library and never imports syscall/js so it can
// run natively, under GOOS=js GOARCH=wasm, and stay in parity with the browser
// twin in internal/tools/video-converter/tool.js.
package videoconv

import (
	"bytes"
	"errors"
	"fmt"
	"math"
)

// Safety and feature bounds shared with the browser UI.
const (
	MaxFileBytes       = 512 * 1024 * 1024 // 512 MiB
	MaxContainerDepth  = 32
	MaxSamplesPerTrack = 1_000_000
	MaxTracks          = 32
	MaxTotalSamples    = 1_000_000 // all tracks of one MP4 together
	MaxGIFDurationSec  = 30.0
	MaxGIFDimension    = 480
	MaxGIFFPS          = 15
	MaxGIFFrames       = 450             // MaxGIFDurationSec x MaxGIFFPS
	TinyTargetBytes    = 8 * 1024 * 1024 // 8 MiB hard target for Tiny preset
	TinyPayloadBytes   = 7_200_000       // ~10% headroom for container overhead
)

// Sentinel errors returned by parsers and validators.
var (
	ErrCorrupt     = errors.New("videoconv: corrupt or truncated media container")
	ErrUnsupported = errors.New("videoconv: unsupported container or codec")
	ErrGIFTooLong  = errors.New("videoconv: video exceeds the 30-second animated GIF limit")
	ErrInvalidArg  = errors.New("videoconv: invalid argument")
)

// Container identifies a detected media container format.
type Container string

const (
	ContainerUnknown Container = "unknown"
	ContainerMP4     Container = "mp4"
	ContainerMOV     Container = "mov"
	ContainerWebM    Container = "webm"
	ContainerMKV     Container = "mkv"
	ContainerGIF     Container = "gif"
	ContainerAVI     Container = "avi"
)

// SniffResult reports the container type and whether browser-local conversion
// supports it.
type SniffResult struct {
	Container Container `json:"container"`
	Label     string    `json:"label"`
	Supported bool      `json:"supported"`
	Reason    string    `json:"reason,omitempty"`
}

// VideoInfo summarizes inspected media metadata.
type VideoInfo struct {
	Container         Container `json:"container"`
	Label             string    `json:"label"`
	Supported         bool      `json:"supported"`
	UnsupportedReason string    `json:"unsupportedReason,omitempty"`
	Width             int       `json:"width"`
	Height            int       `json:"height"`
	DurationSec       float64   `json:"durationSec"`
	FPS               float64   `json:"fps"`
	HasVideo          bool      `json:"hasVideo"`
	HasAudio          bool      `json:"hasAudio"`
	VideoCodec        string    `json:"videoCodec,omitempty"`
	AudioCodec        string    `json:"audioCodec,omitempty"`
	AudioSampleRate   int       `json:"audioSampleRate,omitempty"`
	AudioChannels     int       `json:"audioChannels,omitempty"`
	VideoSampleCount  int       `json:"videoSampleCount,omitempty"`
	AudioSampleCount  int       `json:"audioSampleCount,omitempty"`
	ByteSize          int       `json:"byteSize"`
}

// Sniff detects the media container from leading bytes.
func Sniff(data []byte) SniffResult {
	if len(data) < 4 {
		return SniffResult{
			Container: ContainerUnknown,
			Label:     "Unknown",
			Supported: false,
			Reason:    "File is too short to be a valid video container.",
		}
	}

	// GIF87a / GIF89a
	if len(data) >= 6 && (bytes.Equal(data[:6], []byte("GIF87a")) || bytes.Equal(data[:6], []byte("GIF89a"))) {
		return SniffResult{
			Container: ContainerGIF,
			Label:     "GIF",
			Supported: true,
		}
	}

	// RIFF .... AVI
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("AVI ")) {
		return SniffResult{
			Container: ContainerAVI,
			Label:     "AVI",
			Supported: false,
			Reason:    "AVI containers are not supported by browser WebCodecs. Convert the file to MP4 or WebM first.",
		}
	}

	// EBML (WebM / Matroska MKV): 1A 45 DF A3
	if data[0] == 0x1A && data[1] == 0x45 && data[2] == 0xDF && data[3] == 0xA3 {
		docType := sniffEBMLDocType(data)
		switch docType {
		case "webm":
			return SniffResult{Container: ContainerWebM, Label: "WebM", Supported: true}
		case "matroska":
			return SniffResult{Container: ContainerMKV, Label: "MKV", Supported: true}
		default:
			return SniffResult{
				Container: ContainerMKV,
				Label:     "MKV",
				Supported: true,
			}
		}
	}

	// ISO-BMFF (MP4 / QuickTime MOV)
	if len(data) >= 12 && bytes.Equal(data[4:8], []byte("ftyp")) {
		brand := string(data[8:12])
		if brand == "qt  " {
			return SniffResult{Container: ContainerMOV, Label: "MOV", Supported: true}
		}
		return SniffResult{Container: ContainerMP4, Label: "MP4", Supported: true}
	}
	// Legacy QuickTime MOV starting directly with wide/mdat/moov/free/skip/pnot.
	if len(data) >= 8 {
		boxType := string(data[4:8])
		if boxType == "moov" || boxType == "mdat" || boxType == "wide" || boxType == "free" || boxType == "skip" || boxType == "pnot" {
			return SniffResult{Container: ContainerMOV, Label: "MOV", Supported: true}
		}
	}

	return SniffResult{
		Container: ContainerUnknown,
		Label:     "Unknown",
		Supported: false,
		Reason:    "Unrecognized video format. Supported containers are MP4, WebM, MOV, MKV and GIF.",
	}
}

// Inspect parses container headers and returns structured video metadata.
func Inspect(data []byte) (VideoInfo, error) {
	if len(data) > MaxFileBytes {
		return VideoInfo{}, fmt.Errorf("%w: file exceeds %d bytes", ErrInvalidArg, MaxFileBytes)
	}
	sniffed := Sniff(data)
	info := VideoInfo{
		Container:         sniffed.Container,
		Label:             sniffed.Label,
		Supported:         sniffed.Supported,
		UnsupportedReason: sniffed.Reason,
		ByteSize:          len(data),
	}
	if sniffed.Container == ContainerUnknown {
		return info, fmt.Errorf("%w: %s", ErrUnsupported, sniffed.Reason)
	}
	if !sniffed.Supported {
		return info, fmt.Errorf("%w: %s", ErrUnsupported, sniffed.Reason)
	}

	switch sniffed.Container {
	case ContainerMP4, ContainerMOV:
		parsed, err := ParseMP4(data)
		if err != nil {
			return info, err
		}
		info.DurationSec = parsed.DurationSec
		for _, tr := range parsed.Tracks {
			switch tr.Kind {
			case "video":
				if !info.HasVideo {
					info.HasVideo = true
					info.Width = tr.Width
					info.Height = tr.Height
					info.VideoCodec = tr.Codec
					info.VideoSampleCount = len(tr.Samples)
					if tr.DurationSec > info.DurationSec {
						info.DurationSec = tr.DurationSec
					}
					if tr.DurationSec > 0 && len(tr.Samples) > 0 {
						info.FPS = roundFPS(float64(len(tr.Samples)) / tr.DurationSec)
					}
					if isHEVCCodec(tr.Codec) {
						info.Supported = false
						info.UnsupportedReason = "HEVC / H.265 video is not supported by browser WebCodecs decoders."
					}
				}
			case "audio":
				if !info.HasAudio {
					info.HasAudio = true
					info.AudioCodec = tr.Codec
					info.AudioSampleRate = tr.SampleRate
					info.AudioChannels = tr.Channels
					info.AudioSampleCount = len(tr.Samples)
					if tr.DurationSec > info.DurationSec {
						info.DurationSec = tr.DurationSec
					}
				}
			}
		}
		if !info.HasVideo && !info.HasAudio {
			return info, fmt.Errorf("%w: no video or audio tracks found", ErrCorrupt)
		}
		return info, nil

	case ContainerWebM, ContainerMKV:
		parsed, err := ParseEBML(data)
		if err != nil {
			return info, err
		}
		info.DurationSec = parsed.DurationSec
		for _, tr := range parsed.Tracks {
			switch tr.Kind {
			case "video":
				if !info.HasVideo {
					info.HasVideo = true
					info.Width = tr.Width
					info.Height = tr.Height
					info.VideoCodec = tr.Codec
					info.VideoSampleCount = len(tr.Samples)
					if tr.DurationSec > info.DurationSec {
						info.DurationSec = tr.DurationSec
					}
					if info.DurationSec > 0 && len(tr.Samples) > 0 {
						info.FPS = roundFPS(float64(len(tr.Samples)) / info.DurationSec)
					}
					if isHEVCCodec(tr.Codec) {
						info.Supported = false
						info.UnsupportedReason = "HEVC / H.265 video is not supported by browser WebCodecs decoders."
					}
				}
			case "audio":
				if !info.HasAudio {
					info.HasAudio = true
					info.AudioCodec = tr.Codec
					info.AudioSampleRate = tr.SampleRate
					info.AudioChannels = tr.Channels
					info.AudioSampleCount = len(tr.Samples)
					if tr.DurationSec > info.DurationSec {
						info.DurationSec = tr.DurationSec
					}
				}
			}
		}
		if !info.HasVideo && !info.HasAudio {
			return info, fmt.Errorf("%w: no video or audio tracks found", ErrCorrupt)
		}
		return info, nil

	case ContainerGIF:
		gifInfo, err := InspectGIF(data)
		if err != nil {
			return info, err
		}
		info.HasVideo = true
		info.Width = gifInfo.Width
		info.Height = gifInfo.Height
		info.DurationSec = gifInfo.DurationSec
		info.VideoCodec = "gif"
		info.VideoSampleCount = gifInfo.FrameCount
		if gifInfo.DurationSec > 0 && gifInfo.FrameCount > 0 {
			info.FPS = roundFPS(float64(gifInfo.FrameCount) / gifInfo.DurationSec)
		}
		return info, nil
	}

	return info, fmt.Errorf("%w: unsupported container %q", ErrUnsupported, sniffed.Container)
}

func isHEVCCodec(codec string) bool {
	return codec == "hvc1" || codec == "hev1" || codec == "V_MPEGH/ISO/HEVC" || codec == "hevc"
}

func roundFPS(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	return math.Round(v*100) / 100
}

// Preset selects a compression quality / size profile.
type Preset string

const (
	PresetHigh     Preset = "high"
	PresetBalanced Preset = "balanced"
	PresetCompact  Preset = "compact"
	PresetTiny     Preset = "tiny"
)

// ResolutionCap selects a maximum output resolution.
type ResolutionCap string

const (
	ResOriginal ResolutionCap = "original"
	Res1080p    ResolutionCap = "1080p"
	Res720p     ResolutionCap = "720p"
	Res480p     ResolutionCap = "480p"
	Res360p     ResolutionCap = "360p"
)

// OutputMode selects the target conversion format.
type OutputMode string

const (
	ModeMP4  OutputMode = "mp4"
	ModeWebM OutputMode = "webm"
	ModeGIF  OutputMode = "gif"
	ModeWAV  OutputMode = "wav"
	ModeOGG  OutputMode = "ogg"
)

// TargetInput holds parameters for computing output dimensions, FPS and bitrates.
type TargetInput struct {
	SrcWidth    int           `json:"srcWidth"`
	SrcHeight   int           `json:"srcHeight"`
	SrcFPS      float64       `json:"srcFps"`
	DurationSec float64       `json:"durationSec"`
	Mode        OutputMode    `json:"mode"`
	Preset      Preset        `json:"preset"`
	Resolution  ResolutionCap `json:"resolution"`
	FPSCap      int           `json:"fpsCap"` // 0 means original
	StripAudio  bool          `json:"stripAudio"`
	HasAudio    bool          `json:"hasAudio"`
}

// TargetSpec is the resolved conversion plan.
type TargetSpec struct {
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	FPS          float64 `json:"fps"`
	VideoBitrate int     `json:"videoBitrate"`
	AudioBitrate int     `json:"audioBitrate"`
	KeepAudio    bool    `json:"keepAudio"`
	GIFExceeded  bool    `json:"gifExceeded"`
	Warning      string  `json:"warning,omitempty"`
}

// ComputeTarget calculates even H.264-safe dimensions, capped FPS, bitrates
// and GIF duration guards for the requested output settings.
func ComputeTarget(in TargetInput) (TargetSpec, error) {
	mode := in.Mode
	if mode == "" {
		mode = ModeMP4
	}
	preset := in.Preset
	if preset == "" {
		preset = PresetBalanced
	}
	res := in.Resolution
	if res == "" {
		res = ResOriginal
	}

	if mode == ModeWAV || mode == ModeOGG {
		abr := 128_000
		if preset == PresetCompact || preset == PresetTiny {
			abr = 96_000
		}
		return TargetSpec{
			AudioBitrate: abr,
			KeepAudio:    true,
		}, nil
	}

	srcW, srcH := in.SrcWidth, in.SrcHeight
	if srcW <= 0 || srcH <= 0 {
		return TargetSpec{}, fmt.Errorf("%w: source dimensions must be positive", ErrInvalidArg)
	}

	srcFPS := in.SrcFPS
	if srcFPS <= 0 || math.IsNaN(srcFPS) || math.IsInf(srcFPS, 0) {
		srcFPS = 30
	}

	// Determine bounding box for the chosen resolution cap.
	maxShort, maxLong := 0, 0
	switch res {
	case Res1080p:
		maxShort, maxLong = 1080, 1920
	case Res720p:
		maxShort, maxLong = 720, 1280
	case Res480p:
		maxShort, maxLong = 480, 854
	case Res360p:
		maxShort, maxLong = 360, 640
	case ResOriginal:
		maxShort, maxLong = 0, 0
	default:
		return TargetSpec{}, fmt.Errorf("%w: unknown resolution cap %q", ErrInvalidArg, res)
	}

	scale := 1.0
	if maxShort > 0 {
		shortSide := min(srcW, srcH)
		longSide := max(srcW, srcH)
		if shortSide > maxShort {
			s := float64(maxShort) / float64(shortSide)
			if s < scale {
				scale = s
			}
		}
		if longSide > maxLong {
			s := float64(maxLong) / float64(longSide)
			if s < scale {
				scale = s
			}
		}
	}

	// GIF hard dimension cap: max 480 px on either side.
	if mode == ModeGIF {
		longSide := max(srcW, srcH)
		if longSide > MaxGIFDimension {
			s := float64(MaxGIFDimension) / float64(longSide)
			if s < scale {
				scale = s
			}
		}
	}

	outW := evenDim(int(math.Round(float64(srcW) * scale)))
	outH := evenDim(int(math.Round(float64(srcH) * scale)))

	outFPS := srcFPS
	if in.FPSCap > 0 && float64(in.FPSCap) < outFPS {
		outFPS = float64(in.FPSCap)
	}
	if mode == ModeGIF && outFPS > MaxGIFFPS {
		outFPS = MaxGIFFPS
	}
	outFPS = roundFPS(outFPS)

	if mode == ModeGIF {
		spec := TargetSpec{
			Width:     outW,
			Height:    outH,
			FPS:       outFPS,
			KeepAudio: false,
		}
		if in.DurationSec > MaxGIFDurationSec {
			spec.GIFExceeded = true
			spec.Warning = fmt.Sprintf(
				"Animated GIF export is capped at 30 seconds (this video is %.1f seconds). Choose MP4 or WebM for longer videos.",
				in.DurationSec,
			)
		}
		return spec, nil
	}

	keepAudio := in.HasAudio && !in.StripAudio

	// Bits-per-pixel-per-frame targets by preset.
	var bppf float64
	var audioBps int
	switch preset {
	case PresetHigh:
		bppf = 0.14
		audioBps = 128_000
	case PresetBalanced:
		bppf = 0.08
		audioBps = 96_000
	case PresetCompact:
		bppf = 0.04
		audioBps = 64_000
	case PresetTiny:
		bppf = 0.04
		audioBps = 64_000
	default:
		return TargetSpec{}, fmt.Errorf("%w: unknown preset %q", ErrInvalidArg, preset)
	}
	if !keepAudio {
		audioBps = 0
	}

	// WebM VP9 is slightly more efficient at equivalent visual quality.
	codecFactor := 1.0
	if mode == ModeWebM {
		codecFactor = 0.85
	}

	rawVideoBps := int(math.Round(float64(outW*outH) * outFPS * bppf * codecFactor))
	videoBps := clampInt(rawVideoBps, 150_000, 12_000_000)

	if preset == PresetTiny {
		dur := in.DurationSec
		if dur < 1.0 {
			dur = 1.0
		}
		totalBudgetBps := int(math.Floor((float64(TinyPayloadBytes) * 8.0) / dur))
		tinyVideoBps := max(totalBudgetBps-audioBps, 120_000)
		if tinyVideoBps < videoBps {
			videoBps = tinyVideoBps
		}
	}

	return TargetSpec{
		Width:        outW,
		Height:       outH,
		FPS:          outFPS,
		VideoBitrate: videoBps,
		AudioBitrate: audioBps,
		KeepAudio:    keepAudio,
	}, nil
}

func evenDim(v int) int {
	if v < 2 {
		return 2
	}
	if v%2 != 0 {
		v++
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
