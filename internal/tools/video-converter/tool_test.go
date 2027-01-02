package videoconverter

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"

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

// --- Hostile containers ---------------------------------------------------------

func be32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func mp4Box(typ string, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	return append(append(be32(uint32(8+len(body))), typ...), body...)
}

// mp4Full is a box that starts with its version and flags.
func mp4Full(typ string, parts ...[]byte) []byte {
	return mp4Box(typ, append([][]byte{be32(0)}, parts...)...)
}

// mp4Track is a video track with the given children of its sample table.
func mp4Track(stbl ...[]byte) []byte {
	mdhd := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhd[12:], 1000)
	hdlr := append(make([]byte, 8), "vide"...)
	return mp4Box("trak",
		mp4Box("tkhd", make([]byte, 84)),
		mp4Box("mdia", mp4Box("mdhd", mdhd), mp4Box("hdlr", hdlr), mp4Box("minf", mp4Box("stbl", stbl...))))
}

func mp4File(mdatBytes int, tracks ...[]byte) []byte {
	return bytes.Join([][]byte{
		mp4Box("ftyp", []byte("isom"), be32(0)),
		mp4Box("moov", tracks...),
		mp4Box("mdat", make([]byte, mdatBytes)),
	}, nil)
}

func stszBox(size, count uint32) []byte { return mp4Full("stsz", be32(size), be32(count)) }

func sttsBox(count uint32) []byte { return mp4Full("stts", be32(1), be32(count), be32(1)) }

func stscBox(entries ...[3]uint32) []byte {
	parts := [][]byte{be32(uint32(len(entries)))}
	for _, e := range entries {
		parts = append(parts, be32(e[0]), be32(e[1]), be32(e[2]))
	}
	return mp4Full("stsc", parts...)
}

func stcoBox(offsets ...uint32) []byte {
	parts := [][]byte{be32(uint32(len(offsets)))}
	for _, o := range offsets {
		parts = append(parts, be32(o))
	}
	return mp4Full("stco", parts...)
}

func co64Box(offsets ...uint64) []byte {
	parts := [][]byte{be32(uint32(len(offsets)))}
	for _, o := range offsets {
		parts = append(parts, binary.BigEndian.AppendUint64(nil, o))
	}
	return mp4Full("co64", parts...)
}

// ebmlElem writes one element with a known size, or with an unknown one.
func ebmlElem(id uint32, unknownSize bool, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	var out []byte
	for shift := 24; shift >= 0; shift -= 8 {
		if b := byte(id >> shift); b != 0 || len(out) > 0 {
			out = append(out, b)
		}
	}
	if unknownSize {
		return append(append(out, 0x01, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff), body...)
	}
	out = append(out, 0x01)
	out = append(out, ebmlUint(uint64(len(body)))[1:]...)
	return append(out, body...)
}

func ebmlUint(v uint64) []byte { return binary.BigEndian.AppendUint64(nil, v) }

// webmWithClusters is a Segment of unknown size that holds clusters of unknown
// size, each with three blocks, and then a Cues element.
func webmWithClusters(n int) []byte {
	header := ebmlElem(0x1A45DFA3, false, ebmlElem(0x4282, false, []byte("webm")))
	info := ebmlElem(0x1549A966, false, ebmlElem(0x2AD7B1, false, ebmlUint(1_000_000)))
	track := ebmlElem(0xAE, false,
		ebmlElem(0xD7, false, ebmlUint(1)),
		ebmlElem(0x83, false, ebmlUint(1)),
		ebmlElem(0x86, false, []byte("V_VP9")),
		ebmlElem(0xE0, false, ebmlElem(0xB0, false, ebmlUint(64)), ebmlElem(0xBA, false, ebmlUint(48))))
	tracks := ebmlElem(0x1654AE6B, false, track)
	parts := [][]byte{info, tracks}
	for c := range n {
		cluster := [][]byte{ebmlElem(0xE7, false, ebmlUint(uint64(c*300)))}
		for b := range 3 {
			block := append([]byte{0x81, 0, byte(b * 100), 0x80}, byte(c), byte(b))
			cluster = append(cluster, ebmlElem(0xA3, false, block))
		}
		parts = append(parts, ebmlElem(0x1F43B675, true, cluster...))
	}
	parts = append(parts, ebmlElem(0x1C53BB6B, false))
	return append(header, ebmlElem(0x18538067, true, parts...)...)
}

type jsResult struct {
	Ms      float64 `json:"ms"`
	Error   string  `json:"error"`
	Samples []int   `json:"samples"`
	HeapMB  float64 `json:"heapMB"`
}

func TestHostileContainers(t *testing.T) {
	type want struct {
		err     bool
		samples []int
	}
	type tc struct {
		kind string
		data []byte
		want want
		max  time.Duration
	}

	stsz32 := make([][]byte, 32)
	for i := range stsz32 {
		stsz32[i] = mp4Track(stszBox(1, 1_000_000))
	}
	var floodEntries [][3]uint32
	var validEntries [][3]uint32
	var offsets []uint32
	for i := range 100_000 {
		floodEntries = append(floodEntries, [3]uint32{0xFFFFFFFF, 1, 1})
		validEntries = append(validEntries, [3]uint32{uint32(i + 1), 1, 1})
		offsets = append(offsets, uint32(i))
	}
	bigTrack := mp4Track(sttsBox(600_000), stscBox([3]uint32{1, 600_000, 1}), stszBox(1, 600_000), stcoBox(0))

	cases := map[string]tc{
		// 32 tracks that each claim a million samples and have no chunk tables.
		"stsz-amplification": {"mp4", mp4File(0, stsz32...), want{err: true}, 50 * time.Millisecond},
		// An stsc table made to be scanned once for every chunk.
		"stsc-flood": {"mp4", mp4File(100_000, mp4Track(sttsBox(100_000), stscBox(floodEntries...), stszBox(1, 100_000), stcoBox(offsets...))), want{err: true}, 200 * time.Millisecond},
		// The same size of table, in order, is fine.
		"stsc-valid": {"mp4", mp4File(100_000, mp4Track(sttsBox(100_000), stscBox(validEntries...), stszBox(1, 100_000), stcoBox(offsets...))), want{samples: []int{100_000}}, 200 * time.Millisecond},
		// An offset near 2^64 must not wrap around when the size is added to it.
		"co64-wrap": {"mp4", mp4File(0, mp4Track(sttsBox(1), stscBox([3]uint32{1, 1, 1}), stszBox(32, 1), co64Box(0xFFFFFFFFFFFFFFF0))), want{err: true}, time.Second},
		// Two tracks that are fine alone but claim too many samples together.
		"too-many-in-all-tracks": {"mp4", mp4File(700_000, bigTrack, bigTrack), want{err: true}, time.Second},
		"stsc-not-increasing":    {"mp4", mp4File(10, mp4Track(sttsBox(2), stscBox([3]uint32{2, 1, 1}, [3]uint32{1, 1, 1}), stszBox(1, 2), stcoBox(0, 1))), want{err: true}, time.Second},
		"stsc-chunk-zero":        {"mp4", mp4File(10, mp4Track(sttsBox(2), stscBox([3]uint32{0, 1, 1}), stszBox(1, 2), stcoBox(0, 1))), want{err: true}, time.Second},
		"chunks-miss-samples":    {"mp4", mp4File(10, mp4Track(sttsBox(5), stscBox([3]uint32{1, 1, 1}), stszBox(1, 5), stcoBox(0, 1))), want{err: true}, time.Second},
		"small-and-right":        {"mp4", mp4File(2000, mp4Track(sttsBox(1000), stscBox([3]uint32{1, 10, 1}), stszBox(1, 1000), stcoBox(offsetsEvery(100, 10)...))), want{samples: []int{1000}}, time.Second},
		// RFC 8794: a Cluster of unknown size ends where the next cluster begins.
		"webm-unknown-size-clusters": {"webm", webmWithClusters(3), want{samples: []int{9}}, time.Second},
	}

	in := map[string]any{}
	jsCases := map[string]any{}
	for name, c := range cases {
		jsCases[name] = map[string]string{"kind": c.kind, "b64": base64.StdEncoding.EncodeToString(c.data)}
	}
	in["cases"] = jsCases
	var jsAll map[string]json.RawMessage
	jstest.Run(t, "testdata/hostile.mjs", in, &jsAll)
	js := map[string]jsResult{}
	for name, raw := range jsAll {
		if name == "gif450" || name == "gif451" {
			continue
		}
		var r jsResult
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		js[name] = r
	}

	// An animated GIF holds at most 450 frames.
	for _, n := range []int{450, 451} {
		frames := make([]videoconv.GIFFrame, n)
		for i := range frames {
			frames[i] = videoconv.GIFFrame{RGBA: make([]byte, 4), DelayCs: 2}
		}
		_, err := videoconv.EncodeGIF(1, 1, frames)
		var r struct {
			Bytes int    `json:"bytes"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(jsAll[fmt.Sprintf("gif%d", n)], &r); err != nil {
			t.Fatal(err)
		}
		if (err != nil) != (n > 450) || (r.Error != "") != (n > 450) {
			t.Errorf("%d GIF frames: Go says %v, the script says %q", n, err, r.Error)
		}
	}

	for name, c := range cases {
		// The engine.
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		alloc := ms.TotalAlloc
		start := time.Now()
		var goSamples []int
		var goErr error
		if c.kind == "mp4" {
			var f *videoconv.MP4File
			if f, goErr = videoconv.ParseMP4(c.data); goErr == nil {
				for _, tr := range f.Tracks {
					goSamples = append(goSamples, len(tr.Samples))
				}
			}
		} else {
			var f *videoconv.EBMLFile
			if f, goErr = videoconv.ParseEBML(c.data); goErr == nil {
				for _, tr := range f.Tracks {
					goSamples = append(goSamples, len(tr.Samples))
				}
			}
		}
		took := time.Since(start)
		runtime.ReadMemStats(&ms)
		if (goErr != nil) != c.want.err {
			t.Errorf("%s: Go error = %v, want an error: %v", name, goErr, c.want.err)
		}
		if !slices.Equal(goSamples, c.want.samples) {
			t.Errorf("%s: Go read %v samples, want %v", name, goSamples, c.want.samples)
		}
		if limit := c.max * raceSlowdown; took > limit {
			t.Errorf("%s: Go took %v, want under %v", name, took, limit)
		}
		if c.want.err && ms.TotalAlloc-alloc > 64<<20 {
			t.Errorf("%s: Go allocated %d MiB to refuse the file", name, (ms.TotalAlloc-alloc)>>20)
		}

		// The script.
		r, ok := js[name]
		if !ok {
			t.Errorf("%s: the script did not answer", name)
			continue
		}
		if (r.Error != "") != c.want.err {
			t.Errorf("%s: script error = %q, want an error: %v", name, r.Error, c.want.err)
		}
		if len(r.Samples)+len(c.want.samples) > 0 && !slices.Equal(r.Samples, c.want.samples) {
			t.Errorf("%s: script read %v samples, want %v", name, r.Samples, c.want.samples)
		}
		if limit := c.max * raceSlowdown; r.Ms > float64(limit.Milliseconds()) {
			t.Errorf("%s: script took %.0f ms, want under %d", name, r.Ms, limit.Milliseconds())
		}
		if c.want.err && r.HeapMB > 64 {
			t.Errorf("%s: script used %.0f MiB to refuse the file", name, r.HeapMB)
		}
	}
}

// offsetsEvery gives n chunk offsets, step bytes apart.
func offsetsEvery(n, step int) []uint32 {
	out := make([]uint32, n)
	for i := range out {
		out[i] = uint32(i * step)
	}
	return out
}
