package videoconv

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/gif"
	"math"
	"testing"
)

func TestSniffContainers(t *testing.T) {
	mp4Hdr := []byte{0, 0, 0, 20, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0, 'i', 's', 'o', 'm'}
	movHdr := []byte{0, 0, 0, 20, 'f', 't', 'y', 'p', 'q', 't', ' ', ' ', 0, 0, 0, 0, 'q', 't', ' ', ' '}
	aviHdr := []byte{'R', 'I', 'F', 'F', 100, 0, 0, 0, 'A', 'V', 'I', ' '}
	gifHdr := []byte("GIF89a\x02\x00\x02\x00\x00\x00\x00\x3b")

	// Minimal EBML headers for WebM and MKV.
	var webmBuf, mkvBuf bytes.Buffer
	var wb, mb bytes.Buffer
	writeEBMLElem(&wb, ebmlIDDocType, []byte("webm"))
	writeEBMLElem(&webmBuf, ebmlIDHeader, wb.Bytes())
	writeEBMLElem(&mb, ebmlIDDocType, []byte("matroska"))
	writeEBMLElem(&mkvBuf, ebmlIDHeader, mb.Bytes())

	cases := []struct {
		name      string
		data      []byte
		container Container
		supported bool
	}{
		{"mp4", mp4Hdr, ContainerMP4, true},
		{"mov", movHdr, ContainerMOV, true},
		{"webm", webmBuf.Bytes(), ContainerWebM, true},
		{"mkv", mkvBuf.Bytes(), ContainerMKV, true},
		{"gif", gifHdr, ContainerGIF, true},
		{"avi", aviHdr, ContainerAVI, false},
		{"garbage", []byte("hello world not a video"), ContainerUnknown, false},
		{"short", []byte{1, 2}, ContainerUnknown, false},
	}

	for _, tc := range cases {
		got := Sniff(tc.data)
		if got.Container != tc.container || got.Supported != tc.supported {
			t.Errorf("%s: Sniff() = %+v, want container=%q supported=%v", tc.name, got, tc.container, tc.supported)
		}
		if !tc.supported && got.Reason == "" {
			t.Errorf("%s: unsupported container missing reason", tc.name)
		}
	}
}

func TestMP4MuxAndParseRoundTrip(t *testing.T) {
	avcC := []byte{0x01, 0x42, 0x00, 0x1F, 0xFF, 0xE1, 0x00, 0x04, 0x67, 0x42, 0x00, 0x1F, 0x01, 0x00, 0x02, 0x68, 0xCE}
	vSamples := []MP4Sample{
		{TimestampUs: 0, DurationUs: 41_667, IsKeyframe: true, Data: []byte{0, 0, 0, 4, 0x65, 1, 2, 3}},
		{TimestampUs: 41_667, DurationUs: 41_667, IsKeyframe: false, Data: []byte{0, 0, 0, 3, 0x41, 4, 5}},
		{TimestampUs: 83_334, DurationUs: 41_667, IsKeyframe: false, Data: []byte{0, 0, 0, 3, 0x41, 6, 7}},
		{TimestampUs: 125_001, DurationUs: 41_667, IsKeyframe: true, Data: []byte{0, 0, 0, 5, 0x65, 8, 9, 10, 11}},
	}
	aSamples := []MP4Sample{
		{TimestampUs: 0, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0x01, 0x02, 0x03}},
		{TimestampUs: 20_000, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0x04, 0x05, 0x06}},
		{TimestampUs: 40_000, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0x07, 0x08, 0x09}},
	}

	mp4Bytes, err := MuxMP4(MP4MuxConfig{
		Width:         854,
		Height:        480,
		VideoConfig:   avcC,
		VideoSamples:  vSamples,
		HasAudio:      true,
		AudioCodec:    "opus",
		AudioRate:     48000,
		AudioChannels: 2,
		AudioConfig:   BuildOpusHead(2, 48000),
		AudioSamples:  aSamples,
	})
	if err != nil {
		t.Fatalf("MuxMP4 failed: %v", err)
	}

	// Fast-start: ftyp -> moov -> mdat.
	if string(mp4Bytes[4:8]) != "ftyp" {
		t.Fatalf("first box is %q, want ftyp", string(mp4Bytes[4:8]))
	}
	ftypSize := int(binary.BigEndian.Uint32(mp4Bytes[0:4]))
	if string(mp4Bytes[ftypSize+4:ftypSize+8]) != "moov" {
		t.Fatalf("second box is %q, want moov", string(mp4Bytes[ftypSize+4:ftypSize+8]))
	}

	parsed, err := ParseMP4(mp4Bytes)
	if err != nil {
		t.Fatalf("ParseMP4 failed: %v", err)
	}
	if len(parsed.Tracks) != 2 {
		t.Fatalf("tracks = %d, want 2", len(parsed.Tracks))
	}
	vt := parsed.Tracks[0]
	if vt.Kind != "video" || vt.Width != 854 || vt.Height != 480 || vt.Codec != "avc1" || vt.CodecString != "avc1.42001f" {
		t.Fatalf("unexpected video track: %+v", vt)
	}
	if !bytes.Equal(vt.Config, avcC) {
		t.Fatalf("avcC mismatch")
	}
	if len(vt.Samples) != len(vSamples) {
		t.Fatalf("video sample count = %d, want %d", len(vt.Samples), len(vSamples))
	}
	for i, want := range vSamples {
		got := vt.Samples[i]
		payload := mp4Bytes[got.Offset : got.Offset+int64(got.Size)]
		if !bytes.Equal(payload, want.Data) {
			t.Errorf("video sample %d payload mismatch: got %x want %x", i, payload, want.Data)
		}
		if got.IsKeyframe != want.IsKeyframe {
			t.Errorf("video sample %d keyframe=%v want %v", i, got.IsKeyframe, want.IsKeyframe)
		}
	}

	at := parsed.Tracks[1]
	if at.Kind != "audio" || at.Codec != "Opus" || at.CodecString != "opus" || at.SampleRate != 48000 || at.Channels != 2 {
		t.Fatalf("unexpected audio track: %+v", at)
	}
	if len(at.Samples) != len(aSamples) {
		t.Fatalf("audio sample count = %d, want %d", len(at.Samples), len(aSamples))
	}
	for i, want := range aSamples {
		got := at.Samples[i]
		payload := mp4Bytes[got.Offset : got.Offset+int64(got.Size)]
		if !bytes.Equal(payload, want.Data) {
			t.Errorf("audio sample %d payload mismatch", i)
		}
	}

	// Verify Inspect summarizes the muxed file accurately.
	info, err := Inspect(mp4Bytes)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if info.Container != ContainerMP4 || !info.Supported || !info.HasVideo || !info.HasAudio || info.Width != 854 || info.Height != 480 {
		t.Fatalf("Inspect returned unexpected info: %+v", info)
	}

	// Also verify AAC mux + parse round-trip and video-only (stripped audio).
	aacMP4, err := MuxMP4(MP4MuxConfig{
		Width:         640,
		Height:        360,
		VideoConfig:   avcC,
		VideoSamples:  vSamples[:2],
		HasAudio:      true,
		AudioCodec:    "aac",
		AudioRate:     44100,
		AudioChannels: 2,
		AudioSamples:  aSamples[:1],
	})
	if err != nil {
		t.Fatalf("MuxMP4 AAC failed: %v", err)
	}
	aacParsed, err := ParseMP4(aacMP4)
	if err != nil || len(aacParsed.Tracks) != 2 || aacParsed.Tracks[1].Codec != "mp4a" || len(aacParsed.Tracks[1].Config) != 2 {
		t.Fatalf("AAC round-trip failed: err=%v tracks=%+v", err, aacParsed)
	}

	mutedMP4, err := MuxMP4(MP4MuxConfig{
		Width:        640,
		Height:       360,
		VideoConfig:  avcC,
		VideoSamples: vSamples[:2],
		HasAudio:     false,
	})
	if err != nil {
		t.Fatalf("MuxMP4 muted failed: %v", err)
	}
	mutedInfo, err := Inspect(mutedMP4)
	if err != nil || mutedInfo.HasAudio || !mutedInfo.HasVideo {
		t.Fatalf("muted MP4 inspect failed: err=%v info=%+v", err, mutedInfo)
	}
}

func TestWebMMuxAndParseRoundTrip(t *testing.T) {
	vSamples := []EBMLSample{
		{TimestampUs: 0, DurationUs: 40_000, IsKeyframe: true, Data: []byte{0x82, 0x49, 0x83, 0x42, 1, 2}},
		{TimestampUs: 40_000, DurationUs: 40_000, IsKeyframe: false, Data: []byte{0x86, 3, 4, 5}},
		{TimestampUs: 1_040_000, DurationUs: 40_000, IsKeyframe: true, Data: []byte{0x82, 0x49, 0x83, 0x42, 6, 7}},
	}
	aSamples := []EBMLSample{
		{TimestampUs: 0, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0xAA, 0xBB}},
		{TimestampUs: 20_000, DurationUs: 20_000, IsKeyframe: true, Data: []byte{0xFC, 0xCC, 0xDD}},
	}

	webmBytes, err := MuxWebM(WebMMuxConfig{
		Width:         640,
		Height:        360,
		VideoCodecID:  "V_VP9",
		VideoSamples:  vSamples,
		HasAudio:      true,
		AudioRate:     48000,
		AudioChannels: 2,
		AudioSamples:  aSamples,
	})
	if err != nil {
		t.Fatalf("MuxWebM failed: %v", err)
	}
	if !bytes.Equal(webmBytes[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		t.Fatalf("bad EBML magic: %x", webmBytes[:4])
	}

	parsed, err := ParseEBML(webmBytes)
	if err != nil {
		t.Fatalf("ParseEBML failed: %v", err)
	}
	if parsed.DocType != "webm" || !parsed.HasCues || len(parsed.Tracks) != 2 {
		t.Fatalf("unexpected EBML parse: docType=%q cues=%v tracks=%d", parsed.DocType, parsed.HasCues, len(parsed.Tracks))
	}
	vt := parsed.Tracks[0]
	if vt.Kind != "video" || vt.Codec != "V_VP9" || vt.Width != 640 || vt.Height != 360 || len(vt.Samples) != 3 {
		t.Fatalf("unexpected WebM video track: %+v", vt)
	}
	for i, want := range vSamples {
		got := vt.Samples[i]
		payload := webmBytes[got.Offset : got.Offset+int64(got.Size)]
		if !bytes.Equal(payload, want.Data) {
			t.Errorf("video sample %d payload mismatch", i)
		}
		if got.IsKeyframe != want.IsKeyframe {
			t.Errorf("video sample %d key=%v want %v", i, got.IsKeyframe, want.IsKeyframe)
		}
	}
	at := parsed.Tracks[1]
	if at.Kind != "audio" || at.Codec != "A_OPUS" || at.SampleRate != 48000 || at.Channels != 2 || len(at.Samples) != 2 {
		t.Fatalf("unexpected WebM audio track: %+v", at)
	}
	if !bytes.HasPrefix(at.Config, []byte("OpusHead")) {
		t.Fatalf("expected OpusHead CodecPrivate, got %x", at.Config)
	}
}

func TestWAVAndOggOpus(t *testing.T) {
	pcm := make([]int16, 480*2)
	for i := range 480 {
		v := int16(math.Sin(2*math.Pi*440*float64(i)/48000) * 16000)
		pcm[i*2] = v
		pcm[i*2+1] = v
	}
	wav, err := EncodeWAV(pcm, 48000, 2)
	if err != nil {
		t.Fatalf("EncodeWAV failed: %v", err)
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || len(wav) != 44+len(pcm)*2 {
		t.Fatalf("invalid WAV header/len: len=%d", len(wav))
	}

	pkts := make([]OpusPacket, 50)
	for i := range pkts {
		pkts[i] = OpusPacket{Data: []byte{0xF8, 0xFF, 0xFE, byte(i)}, Samples48k: 960}
	}
	ogg, err := MuxOggOpus(pkts, 2, 48000)
	if err != nil {
		t.Fatalf("MuxOggOpus failed: %v", err)
	}
	info, err := VerifyOggOpus(ogg)
	if err != nil {
		t.Fatalf("VerifyOggOpus failed: %v", err)
	}
	if info.Channels != 2 || info.SampleRate != 48000 || math.Abs(info.DurationSec-1.0) > 0.01 {
		t.Fatalf("unexpected Ogg/Opus info: %+v", info)
	}
	// Flip a bit and verify CRC check fails.
	corrupt := bytes.Clone(ogg)
	corrupt[len(corrupt)-1] ^= 0x01
	if _, err := VerifyOggOpus(corrupt); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupted Ogg should fail CRC, got %v", err)
	}
}

func TestEncodeGIFAndStdlibDecode(t *testing.T) {
	const w, h = 64, 48
	frames := make([]GIFFrame, 4)
	for f := range frames {
		rgba := make([]byte, w*h*4)
		for y := range h {
			for x := range w {
				off := (y*w + x) * 4
				rgba[off] = byte((x*4 + f*40) % 256)
				rgba[off+1] = byte((y*5 + f*30) % 256)
				rgba[off+2] = byte(((x + y) * 3) % 256)
				rgba[off+3] = 255
			}
		}
		frames[f] = GIFFrame{RGBA: rgba, DelayCs: 10}
	}
	data, err := EncodeGIF(w, h, frames)
	if err != nil {
		t.Fatalf("EncodeGIF failed: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("GIF89a")) || data[len(data)-1] != 0x3B {
		t.Fatalf("invalid GIF magic or trailer")
	}

	// Verify with Go's standard image/gif decoder!
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("stdlib gif.DecodeAll failed: %v", err)
	}
	if len(decoded.Image) != 4 || decoded.Config.Width != w || decoded.Config.Height != h {
		t.Fatalf("stdlib decoded GIF mismatch: frames=%d size=%dx%d", len(decoded.Image), decoded.Config.Width, decoded.Config.Height)
	}

	// Verify our own GIF inspector matches.
	info, err := InspectGIF(data)
	if err != nil {
		t.Fatalf("InspectGIF failed: %v", err)
	}
	if info.FrameCount != 4 || !info.HasNetscape || info.Width != w || info.Height != h {
		t.Fatalf("InspectGIF mismatch: %+v", info)
	}

	// Cap checks: >480px and >30s must fail cleanly.
	if _, err := EncodeGIF(640, 360, frames[:1]); err == nil {
		t.Error("expected error for >480px GIF")
	}
	longFrames := make([]GIFFrame, 31)
	for i := range longFrames {
		longFrames[i] = GIFFrame{RGBA: frames[0].RGBA, DelayCs: 100}
	}
	if _, err := EncodeGIF(w, h, longFrames); !errors.Is(err, ErrGIFTooLong) {
		t.Errorf("expected ErrGIFTooLong, got %v", err)
	}
}

func TestComputeTargetAndCaps(t *testing.T) {
	// 960x540 -> 480p compact stripped audio
	spec, err := ComputeTarget(TargetInput{
		SrcWidth: 960, SrcHeight: 540, SrcFPS: 24, DurationSec: 2,
		Mode: ModeMP4, Preset: PresetCompact, Resolution: Res480p, StripAudio: true, HasAudio: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Width != 854 || spec.Height != 480 || spec.Width%2 != 0 || spec.Height%2 != 0 {
		t.Errorf("480p target dims = %dx%d, want 854x480 even", spec.Width, spec.Height)
	}
	if spec.KeepAudio || spec.AudioBitrate != 0 {
		t.Errorf("expected audio stripped: %+v", spec)
	}

	// Odd source dimensions round to even for H.264.
	oddSpec, err := ComputeTarget(TargetInput{
		SrcWidth: 641, SrcHeight: 361, SrcFPS: 60, DurationSec: 10,
		Mode: ModeMP4, Preset: PresetBalanced, Resolution: ResOriginal, FPSCap: 24, HasAudio: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if oddSpec.Width%2 != 0 || oddSpec.Height%2 != 0 || oddSpec.FPS != 24 {
		t.Errorf("odd target = %+v, want even dims and 24 fps", oddSpec)
	}

	// Tiny < 8 MB caps bitrate for long videos.
	tinySpec, err := ComputeTarget(TargetInput{
		SrcWidth: 1920, SrcHeight: 1080, SrcFPS: 30, DurationSec: 120,
		Mode: ModeMP4, Preset: PresetTiny, Resolution: ResOriginal, HasAudio: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	estBytes := int64(tinySpec.VideoBitrate+tinySpec.AudioBitrate) * 120 / 8
	if estBytes >= TinyTargetBytes {
		t.Errorf("tiny preset estimated %d bytes >= 8 MiB (%d)", estBytes, TinyTargetBytes)
	}

	// GIF > 30s guard.
	gifSpec, err := ComputeTarget(TargetInput{
		SrcWidth: 1280, SrcHeight: 720, SrcFPS: 30, DurationSec: 45,
		Mode: ModeGIF, Resolution: ResOriginal,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !gifSpec.GIFExceeded || gifSpec.Warning == "" || gifSpec.Width > MaxGIFDimension || gifSpec.FPS > MaxGIFFPS {
		t.Errorf("unexpected GIF target: %+v", gifSpec)
	}
}

func TestHostileContainersFailCleanly(t *testing.T) {
	hostile := [][]byte{
		{},
		{0, 0, 0, 0, 'f', 't', 'y', 'p'},
		{0, 0, 0, 4, 'f', 't', 'y', 'p'},
		{0xFF, 0xFF, 0xFF, 0xFF, 'm', 'o', 'o', 'v'},
		{0x1A, 0x45, 0xDF, 0xA3, 0x00, 0x00, 0x00, 0x00},
		{0x1A, 0x45, 0xDF, 0xA3, 0x81, 0x00, 0x18, 0x53, 0x80, 0x67, 0xFF},
		[]byte("GIF89a\x10\x00\x10\x00\xF7\x00\x00"),
	}
	for i, data := range hostile {
		if _, err := Inspect(data); err == nil {
			t.Errorf("hostile case %d parsed without error", i)
		}
	}
}
