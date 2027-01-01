package videoconverter

import (
	"bytes"
	"encoding/base64"
	"math"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/videoconv"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	avcC := []byte{0x01, 0x42, 0x00, 0x1F, 0xFF, 0xE1, 0x00, 0x04, 0x67, 0x42, 0x00, 0x1F, 0x01, 0x00, 0x02, 0x68, 0xCE}
	vSamples := []videoconv.MP4Sample{
		{TimestampUs: 0, DurationUs: 41_667, IsKeyframe: true, Data: []byte{0, 0, 0, 4, 0x65, 1, 2, 3}},
		{TimestampUs: 41_667, DurationUs: 41_667, IsKeyframe: false, Data: []byte{0, 0, 0, 3, 0x41, 4, 5}},
		{TimestampUs: 83_334, DurationUs: 41_667, IsKeyframe: true, Data: []byte{0, 0, 0, 4, 0x65, 6, 7, 8}},
	}
	aSamples := []videoconv.MP4Sample{
		{TimestampUs: 0, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0x10, 0x20, 0x30}},
		{TimestampUs: 20_000, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0x40, 0x50, 0x60}},
	}
	wantMP4, err := videoconv.MuxMP4(videoconv.MP4MuxConfig{
		Width:         854,
		Height:        480,
		VideoConfig:   avcC,
		VideoSamples:  vSamples,
		HasAudio:      true,
		AudioCodec:    "opus",
		AudioRate:     48000,
		AudioChannels: 2,
		AudioConfig:   videoconv.BuildOpusHead(2, 48000),
		AudioSamples:  aSamples,
	})
	if err != nil {
		t.Fatal(err)
	}

	webmVSamples := []videoconv.EBMLSample{
		{TimestampUs: 0, DurationUs: 40_000, IsKeyframe: true, Data: []byte{0x82, 0x49, 0x83, 0x42, 1, 2}},
		{TimestampUs: 40_000, DurationUs: 40_000, IsKeyframe: false, Data: []byte{0x86, 3, 4, 5}},
		{TimestampUs: 1_040_000, DurationUs: 40_000, IsKeyframe: true, Data: []byte{0x82, 0x49, 0x83, 0x42, 6, 7}},
	}
	webmASamples := []videoconv.EBMLSample{
		{TimestampUs: 0, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0xAA, 0xBB}},
		{TimestampUs: 20_000, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0xCC, 0xDD}},
	}
	wantWebM, err := videoconv.MuxWebM(videoconv.WebMMuxConfig{
		Width:         640,
		Height:        360,
		VideoCodecID:  "V_VP9",
		VideoSamples:  webmVSamples,
		HasAudio:      true,
		AudioRate:     48000,
		AudioChannels: 2,
		AudioSamples:  webmASamples,
	})
	if err != nil {
		t.Fatal(err)
	}

	pcm := make([]int16, 128)
	for i := range pcm {
		pcm[i] = int16(math.Sin(float64(i)*0.2) * 12000)
	}
	wantWAV, err := videoconv.EncodeWAV(pcm, 48000, 2)
	if err != nil {
		t.Fatal(err)
	}

	opusPkts := []videoconv.OpusPacket{
		{Data: []byte{0xF8, 0xFF, 0xFE, 1}, Samples48k: 960},
		{Data: []byte{0xF8, 0xFF, 0xFE, 2}, Samples48k: 960},
	}
	wantOgg, err := videoconv.MuxOggOpus(opusPkts, 2, 48000)
	if err != nil {
		t.Fatal(err)
	}

	const gw, gh = 24, 16
	gifFrames := make([]videoconv.GIFFrame, 2)
	gifFramesB64 := make([]map[string]any, 2)
	for f := range 2 {
		rgba := make([]byte, gw*gh*4)
		for y := range gh {
			for x := range gw {
				off := (y*gw + x) * 4
				rgba[off] = byte((x*10 + f*50) % 256)
				rgba[off+1] = byte((y*14 + f*40) % 256)
				rgba[off+2] = byte(((x + y) * 7) % 256)
				rgba[off+3] = 255
			}
		}
		gifFrames[f] = videoconv.GIFFrame{RGBA: rgba, DelayCs: 8}
		gifFramesB64[f] = map[string]any{
			"rgba":    base64.StdEncoding.EncodeToString(rgba),
			"delayCs": 8,
		}
	}
	wantGIF, err := videoconv.EncodeGIF(gw, gh, gifFrames)
	if err != nil {
		t.Fatal(err)
	}

	targetCases := []videoconv.TargetInput{
		{SrcWidth: 960, SrcHeight: 540, SrcFPS: 24, DurationSec: 2, Mode: videoconv.ModeMP4, Preset: videoconv.PresetCompact, Resolution: videoconv.Res480p, StripAudio: true, HasAudio: true},
		{SrcWidth: 1920, SrcHeight: 1080, SrcFPS: 60, DurationSec: 90, Mode: videoconv.ModeWebM, Preset: videoconv.PresetTiny, Resolution: videoconv.Res720p, FPSCap: 24, HasAudio: true},
		{SrcWidth: 641, SrcHeight: 361, SrcFPS: 30, DurationSec: 45, Mode: videoconv.ModeGIF, Resolution: videoconv.ResOriginal},
		{SrcWidth: 1280, SrcHeight: 720, SrcFPS: 30, DurationSec: 10, Mode: videoconv.ModeWAV, Preset: videoconv.PresetHigh, HasAudio: true},
	}

	in := map[string]any{
		"avcC":         base64.StdEncoding.EncodeToString(avcC),
		"mp4":          base64.StdEncoding.EncodeToString(wantMP4),
		"webm":         base64.StdEncoding.EncodeToString(wantWebM),
		"pcm":          pcm,
		"gifWidth":     gw,
		"gifHeight":    gh,
		"gifFrames":    gifFramesB64,
		"targetCases":  targetCases,
		"aviHeaderB64": base64.StdEncoding.EncodeToString([]byte{'R', 'I', 'F', 'F', 100, 0, 0, 0, 'A', 'V', 'I', ' '}),
	}

	var got struct {
		MP4B64       string                 `json:"mp4B64"`
		WebMB64      string                 `json:"webmB64"`
		WAVB64       string                 `json:"wavB64"`
		OggB64       string                 `json:"oggB64"`
		GIFB64       string                 `json:"gifB64"`
		MP4Info      videoconv.VideoInfo    `json:"mp4Info"`
		WebMInfo     videoconv.VideoInfo    `json:"webmInfo"`
		GIFInfo      videoconv.VideoInfo    `json:"gifInfo"`
		AVISniff     videoconv.SniffResult  `json:"aviSniff"`
		Targets      []videoconv.TargetSpec `json:"targets"`
		CorruptError string                 `json:"corruptError"`
	}
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	checkBytes := func(label, b64 string, want []byte) {
		t.Helper()
		b, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			t.Fatalf("%s decode: %v", label, err)
		}
		if !bytes.Equal(b, want) {
			t.Errorf("%s bytes differ between Go (%d B) and JS (%d B)", label, len(want), len(b))
		}
	}

	checkBytes("MP4", got.MP4B64, wantMP4)
	checkBytes("WebM", got.WebMB64, wantWebM)
	checkBytes("WAV", got.WAVB64, wantWAV)
	checkBytes("Ogg/Opus", got.OggB64, wantOgg)
	checkBytes("GIF89a", got.GIFB64, wantGIF)

	wantMP4Info, err := videoconv.Inspect(wantMP4)
	if err != nil {
		t.Fatal(err)
	}
	if got.MP4Info.Container != wantMP4Info.Container || got.MP4Info.Width != wantMP4Info.Width || got.MP4Info.Height != wantMP4Info.Height || got.MP4Info.VideoSampleCount != wantMP4Info.VideoSampleCount || got.MP4Info.AudioSampleCount != wantMP4Info.AudioSampleCount {
		t.Errorf("MP4 Inspect mismatch: JS=%+v Go=%+v", got.MP4Info, wantMP4Info)
	}

	wantWebMInfo, err := videoconv.Inspect(wantWebM)
	if err != nil {
		t.Fatal(err)
	}
	if got.WebMInfo.Container != wantWebMInfo.Container || got.WebMInfo.Width != wantWebMInfo.Width || got.WebMInfo.Height != wantWebMInfo.Height || got.WebMInfo.VideoCodec != wantWebMInfo.VideoCodec {
		t.Errorf("WebM Inspect mismatch: JS=%+v Go=%+v", got.WebMInfo, wantWebMInfo)
	}

	wantGIFInfo, err := videoconv.Inspect(wantGIF)
	if err != nil {
		t.Fatal(err)
	}
	if got.GIFInfo.Width != wantGIFInfo.Width || got.GIFInfo.Height != wantGIFInfo.Height || got.GIFInfo.VideoSampleCount != wantGIFInfo.VideoSampleCount {
		t.Errorf("GIF Inspect mismatch: JS=%+v Go=%+v", got.GIFInfo, wantGIFInfo)
	}

	if got.AVISniff.Container != videoconv.ContainerAVI || got.AVISniff.Supported || got.AVISniff.Reason == "" {
		t.Errorf("AVI sniff mismatch: %+v", got.AVISniff)
	}

	if len(got.Targets) != len(targetCases) {
		t.Fatalf("targets len=%d want %d", len(got.Targets), len(targetCases))
	}
	for i, tc := range targetCases {
		want, err := videoconv.ComputeTarget(tc)
		if err != nil {
			t.Fatal(err)
		}
		if got.Targets[i] != want {
			t.Errorf("target[%d] mismatch:\n  JS: %+v\n  Go: %+v", i, got.Targets[i], want)
		}
	}

	if got.CorruptError == "" {
		t.Error("expected JS inspectVideo to reject corrupt data")
	}
}
