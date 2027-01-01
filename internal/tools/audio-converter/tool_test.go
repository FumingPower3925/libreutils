package audioconverter

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/audioconv"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// pack puts planar float32 audio in one buffer, channel after channel.
func pack(ch [][]float32) string {
	var b []byte
	for _, c := range ch {
		for _, v := range c {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
	}
	return b64(b)
}

func unpack(t *testing.T, s string, channels int) [][]float32 {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	n := len(raw) / 4 / channels
	out := make([][]float32, channels)
	for c := range out {
		out[c] = make([]float32, n)
		for i := range n {
			out[c][i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*(c*n+i):]))
		}
	}
	return out
}

// signal makes audio that has what encoders trip on: tones, noise, silence,
// clipping and sudden steps.
func signal(rng *rand.Rand, n, channels, rate int) [][]float32 {
	ch := make([][]float32, channels)
	kind := rng.IntN(6)
	for c := range ch {
		ch[c] = make([]float32, n)
		freq := 100 + rng.Float64()*3000
		for i := range n {
			tt := float64(i) / float64(rate)
			var v float64
			switch kind {
			case 0:
				v = 0.6 * math.Sin(2*math.Pi*freq*tt)
			case 1:
				v = (rng.Float64()*2 - 1) * 0.9
			case 2:
				v = 0
			case 3:
				v = 1.6 * math.Sin(2*math.Pi*freq*tt) // clips
			case 4:
				v = 0.3*math.Sin(2*math.Pi*freq*tt) + 0.2*math.Sin(2*math.Pi*freq*2.7*tt) + 0.05*(rng.Float64()*2-1)
				if i%4000 < 20 {
					v += 0.7 * (rng.Float64()*2 - 1)
				}
			default:
				if (i/700)%2 == 0 {
					v = 0.4
				} else {
					v = -0.25
				}
			}
			ch[c][i] = float32(v)
		}
	}
	return ch
}

// opusPackets makes packets with valid TOC bytes of every kind.
func opusPackets(rng *rand.Rand, count int, fixed bool) [][]byte {
	var packets [][]byte
	for range count {
		config := 31
		code := 0
		if !fixed {
			config = rng.IntN(32)
			code = rng.IntN(4)
		}
		toc := byte(config<<3 | rng.IntN(2)<<2 | code)
		size := 1 + rng.IntN(60)
		if !fixed && rng.IntN(8) == 0 {
			size = []int{253, 254, 255, 256, 509, 510, 511, 700}[rng.IntN(8)]
		}
		p := []byte{toc}
		if code == 3 {
			p = append(p, byte(rng.IntN(4)<<6|(1+rng.IntN(2))))
		}
		for range size {
			p = append(p, byte(rng.IntN(256)))
		}
		packets = append(packets, p)
	}
	return packets
}

type jsStream struct {
	Channels  int      `json:"channels"`
	InputRate int      `json:"inputRate"`
	PreSkip   int      `json:"preSkip"`
	Serial    uint32   `json:"serial"`
	Packets   []string `json:"packets"`
	Samples   int      `json:"samples"`
}

func (s jsStream) engine(t *testing.T) audioconv.OpusStream {
	out := audioconv.OpusStream{Channels: s.Channels, InputRate: s.InputRate, PreSkip: s.PreSkip, Serial: s.Serial, Samples: s.Samples}
	for _, p := range s.Packets {
		raw, err := base64.StdEncoding.DecodeString(p)
		if err != nil {
			t.Fatal(err)
		}
		out.Packets = append(out.Packets, raw)
	}
	return out
}

func makeStream(rng *rand.Rand, channels, packets int, fixed bool) jsStream {
	s := jsStream{Channels: channels, InputRate: []int{44100, 48000, 16000}[rng.IntN(3)], PreSkip: []int{0, 312, 356, 3840}[rng.IntN(4)], Serial: rng.Uint32()}
	total := 0
	for _, p := range opusPackets(rng, packets, fixed) {
		s.Packets = append(s.Packets, b64(p))
		total += audioconv.OpusPacketSamples(p)
	}
	if total-s.PreSkip < 1 {
		s.PreSkip = 0
	}
	s.Samples = max(1, total-s.PreSkip-rng.IntN(min(total-s.PreSkip, 1500)))
	return s
}

type jsAAC struct {
	SampleRate int      `json:"sampleRate"`
	Channels   int      `json:"channels"`
	Config     string   `json:"config"`
	Frames     []string `json:"frames"`
	Samples    int      `json:"samples"`
	Priming    int      `json:"priming"`
}

func (s jsAAC) engine(t *testing.T) audioconv.AACStream {
	raw, err := base64.StdEncoding.DecodeString(s.Config)
	if err != nil {
		t.Fatal(err)
	}
	out := audioconv.AACStream{SampleRate: s.SampleRate, Channels: s.Channels, Config: raw, Samples: s.Samples, Priming: s.Priming}
	for _, f := range s.Frames {
		raw, err := base64.StdEncoding.DecodeString(f)
		if err != nil {
			t.Fatal(err)
		}
		out.Frames = append(out.Frames, raw)
	}
	return out
}

type jsPCM struct {
	PCM      string `json:"pcm"`
	Channels int    `json:"channels"`
	Rate     int    `json:"rate"`
	Bits     int    `json:"bits,omitempty"`
	Kbps     int    `json:"kbps,omitempty"`
}

// result is what the script answers: a value or an error.
type result[T any] struct {
	Value T      `json:"value"`
	Error string `json:"error"`
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// sample files in every format, built by the engine's own writers.
func sampleFiles(t *testing.T, rng *rand.Rand) map[string][]byte {
	files := map[string][]byte{}
	tone := signal(rng, 9000, 2, 44100)
	tone[0][0] = 0.25
	must := func(b []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	files["wav16"] = must(audioconv.EncodeWAV(tone, 44100, 16))
	files["wav24"] = must(audioconv.EncodeWAV(tone[:1], 22050, 24))
	files["flac16"] = must(audioconv.EncodeFLAC(tone, 44100, 16))
	files["flac24"] = must(audioconv.EncodeFLAC(tone[:1], 48000, 24))
	mp3 := must(audioconv.EncodeMP3(tone, 44100, 128))
	files["mp3"] = mp3
	files["mp3mono48"] = must(audioconv.EncodeMP3(tone[:1], 48000, 64))
	id3 := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x0a"), make([]byte, 10)...)
	files["mp3id3"] = append(append(id3, mp3...), append([]byte("TAG"), make([]byte, 125)...)...)
	files["mp3noinfo"] = mp3[1:][:0:0]
	files["mp3noinfo"] = mp3[len(mp3)/2:]
	for _, kind := range []string{"ogg", "webm", "m4a"} {
		s := makeStream(rng, 2, 60, true)
		switch kind {
		case "ogg":
			files[kind] = must(audioconv.MuxOgg(s.engine(t)))
		case "webm":
			files[kind] = must(audioconv.MuxWebM(s.engine(t)))
		default:
			a := jsAAC{SampleRate: 44100, Channels: 2, Config: b64([]byte{0x12, 0x10}), Samples: 40000, Priming: 1024}
			for range 40 {
				a.Frames = append(a.Frames, b64(bytes.Repeat([]byte{byte(rng.IntN(256))}, 20+rng.IntN(300))))
			}
			files[kind] = must(audioconv.MuxM4A(a.engine(t)))
		}
	}
	// A Vorbis identification header, a Matroska file, a 64 bit box and a few more oddities.
	vorbis := append([]byte("OggS\x00\x02"), make([]byte, 20)...)
	vorbis = append(vorbis, 1, 30)
	vorbis = append(vorbis, 1)
	vorbis = append(vorbis, "vorbis"...)
	vorbis = append(vorbis, 0, 0, 0, 0, 2, 0x44, 0xac, 0, 0, 0, 0, 0, 0, 0, 0)
	vorbis = append(vorbis, make([]byte, 30)...)
	vorbis = append(vorbis, "OggS\x00\x04\x40\x41\x01\x00\x00\x00\x00\x00"...)
	vorbis = append(vorbis, make([]byte, 20)...)
	files["vorbis"] = vorbis
	mkv := bytes.Replace(files["webm"], []byte("webm"), []byte("mkv4"), 1)
	files["mkv"] = mkv
	files["junk"] = []byte("this is not audio at all, but it is longer than twelve bytes")
	files["riff"] = []byte("RIFF\x10\x00\x00\x00WAVEfmt \x10\x00\x00\x00")
	return files
}

// mutations derives damaged versions of a file: cut off, flipped, overwritten.
func mutations(rng *rand.Rand, name string, b []byte, count int) map[string][]byte {
	out := map[string][]byte{name: b}
	for i := range count {
		m := slices.Clone(b)
		switch rng.IntN(4) {
		case 0:
			m = m[:rng.IntN(len(m)+1)]
		case 1:
			for range 1 + rng.IntN(4) {
				if len(m) > 0 {
					m[rng.IntN(len(m))] = byte(rng.IntN(256))
				}
			}
		case 2:
			// Damage the start, where the headers are.
			for range 1 + rng.IntN(3) {
				if len(m) > 0 {
					m[rng.IntN(min(len(m), 300))] ^= byte(1 << rng.IntN(8))
				}
			}
		default:
			if len(m) > 0 {
				at := rng.IntN(min(len(m), 400))
				m = append(m[:at], m[min(len(m), at+1+rng.IntN(8)):]...)
			}
		}
		out[fmt.Sprintf("%s-%d", name, i)] = m
	}
	return out
}

// The browser script and the Go engine must agree on every input: the same
// files recognised, the same audio after resampling, mixing, trimming and
// normalising, and the same bytes from every encoder and muxer. This runs the
// script under Node.js on fixed cases and on generated ones.
func TestScriptMatchesEngine(t *testing.T) {
	rng := rand.New(rand.NewPCG(156, 2027))

	var req struct {
		Detects       []string `json:"detects"`
		Resamples     []any    `json:"resamples"`
		Mixes         []any    `json:"mixes"`
		Trims         []any    `json:"trims"`
		Normalizes    []any    `json:"normalizes"`
		Quantizes     []any    `json:"quantizes"`
		Wavs          []jsPCM  `json:"wavs"`
		Flacs         []jsPCM  `json:"flacs"`
		Mp3s          []jsPCM  `json:"mp3s"`
		PacketSamples []string `json:"packetSamples"`
		Oggs          []any    `json:"oggs"`
		Webms         []any    `json:"webms"`
		M4as          []any    `json:"m4as"`
	}

	// Recognising files.
	var detectNames []string
	var detectInputs [][]byte
	names := []string{}
	files := sampleFiles(t, rng)
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		count := 60
		if strings.HasPrefix(name, "mp3") || strings.HasPrefix(name, "flac") || strings.HasPrefix(name, "wav") {
			count = 25
		}
		muts := mutations(rng, name, files[name], count)
		keys := make([]string, 0, len(muts))
		for k := range muts {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			detectNames = append(detectNames, k)
			detectInputs = append(detectInputs, muts[k])
			req.Detects = append(req.Detects, b64(muts[k]))
		}
	}
	for range 300 {
		junk := make([]byte, rng.IntN(200))
		for i := range junk {
			junk[i] = byte(rng.IntN(256))
		}
		if len(junk) > 4 && rng.IntN(2) == 0 {
			copy(junk, [][]byte{{0xff, 0xfb, 0x90, 0x00}, {'O', 'g', 'g', 'S'}, {0x1a, 0x45, 0xdf, 0xa3}, {'f', 'L', 'a', 'C'}}[rng.IntN(4)])
		}
		detectNames = append(detectNames, "junk")
		detectInputs = append(detectInputs, junk)
		req.Detects = append(req.Detects, b64(junk))
	}
	req.Detects = append(req.Detects, "")
	detectInputs = append(detectInputs, nil)

	// Resampling, mixing, trimming, normalising.
	type rs struct {
		jsPCM
		From int    `json:"from"`
		To   int    `json:"to"`
		Mode string `json:"mode"`
	}
	var resamples []rs
	rates := []int{8000, 11025, 16000, 22050, 32000, 44100, 48000, 96000, 12345, 192000}
	for range 70 {
		n := []int{1, 2, 3, 40, 999, 4410, 9000}[rng.IntN(7)]
		channels := 1 + rng.IntN(2)
		from, to := rates[rng.IntN(len(rates))], rates[rng.IntN(len(rates))]
		mode := []string{"sinc", "linear"}[rng.IntN(2)]
		if n > 4000 && (from == 12345 || to == 12345 || to > 90000 && mode == "sinc") {
			n = 999
		}
		pcm := signal(rng, n, channels, from)
		resamples = append(resamples, rs{jsPCM{PCM: pack(pcm), Channels: channels, Rate: from}, from, to, mode})
		req.Resamples = append(req.Resamples, map[string]any{"pcm": pack(pcm), "channels": channels, "from": from, "to": to, "mode": mode})
	}
	resamples = append(resamples, rs{jsPCM{PCM: pack(signal(rng, 100, 1, 44100)), Channels: 1}, 44100, 100, "sinc"}, rs{jsPCM{PCM: pack(signal(rng, 100, 1, 44100)), Channels: 1}, 44100, 400000, "linear"})
	req.Resamples = append(req.Resamples,
		map[string]any{"pcm": resamples[len(resamples)-2].PCM, "channels": 1, "from": 44100, "to": 100, "mode": "sinc"},
		map[string]any{"pcm": resamples[len(resamples)-1].PCM, "channels": 1, "from": 44100, "to": 400000, "mode": "linear"})

	type mix struct {
		PCM      string
		Channels int
		Want     int
	}
	var mixes []mix
	for range 40 {
		channels := []int{1, 2, 3, 4, 6}[rng.IntN(5)]
		want := []int{1, 2, 3}[rng.IntN(3)]
		pcm := pack(signal(rng, 1+rng.IntN(500), channels, 44100))
		mixes = append(mixes, mix{pcm, channels, want})
		req.Mixes = append(req.Mixes, map[string]any{"pcm": pcm, "channels": channels, "want": want})
	}

	type tr struct {
		PCM        string
		Channels   int
		Rate       int
		Start, End float64
		HasEnd     bool
	}
	var trims []tr
	for range 120 {
		rate := []int{8000, 44100, 48000}[rng.IntN(3)]
		n := 1 + rng.IntN(3000)
		channels := 1 + rng.IntN(2)
		dur := float64(n) / float64(rate)
		c := tr{PCM: pack(signal(rng, n, channels, rate)), Channels: channels, Rate: rate, HasEnd: rng.IntN(3) > 0}
		pick := func() float64 {
			switch rng.IntN(7) {
			case 0:
				return -rng.Float64()
			case 1:
				return dur * (1 + rng.Float64())
			case 2:
				return 0
			case 3:
				return dur
			default:
				return math.Round(rng.Float64()*dur*1000) / 1000
			}
		}
		c.Start, c.End = pick(), pick()
		trims = append(trims, c)
		req.Trims = append(req.Trims, map[string]any{"pcm": c.PCM, "channels": c.Channels, "rate": c.Rate, "start": c.Start, "end": c.End, "hasEnd": c.HasEnd})
	}
	for _, c := range []tr{
		{PCM: pack(signal(rng, 3000, 1, 48000)), Channels: 1, Rate: 48000, Start: 0.01, End: 0.01 + 1.0/96000, HasEnd: true},
		{PCM: pack(signal(rng, 3000, 2, 48000)), Channels: 2, Rate: 48000, Start: 0.02, End: 0.02 + 1e-7, HasEnd: true},
	} {
		trims = append(trims, c)
		req.Trims = append(req.Trims, map[string]any{"pcm": c.PCM, "channels": c.Channels, "rate": c.Rate, "start": c.Start, "end": c.End, "hasEnd": c.HasEnd})
	}

	type nm struct {
		PCM      string
		Channels int
	}
	var norms []nm
	for i := range 30 {
		channels := 1 + rng.IntN(2)
		pcm := signal(rng, 1+rng.IntN(2000), channels, 44100)
		switch i % 5 {
		case 1:
			for c := range pcm {
				for j := range pcm[c] {
					pcm[c][j] *= 1e-8
				}
			}
		case 2:
			for c := range pcm {
				for j := range pcm[c] {
					pcm[c][j] *= 0.01
				}
			}
		}
		norms = append(norms, nm{pack(pcm), channels})
		req.Normalizes = append(req.Normalizes, map[string]any{"pcm": pack(pcm), "channels": channels})
	}

	type qz struct {
		V    float64 `json:"v"`
		Bits int     `json:"bits"`
	}
	var quantizes []qz
	for _, bits := range []int{16, 24} {
		for k := -40000; k <= 40000; k += 7 {
			for _, v := range []float64{float64(k) / 32768, float64(float32((float64(k) + 0.5) / 32768)), float64(float32(float64(k) / 8388608.0))} {
				quantizes = append(quantizes, qz{v, bits})
			}
		}
	}
	for range 2000 {
		quantizes = append(quantizes, qz{float64(float32(rng.Float64()*2.4 - 1.2)), []int{16, 24}[rng.IntN(2)]})
	}
	for _, q := range quantizes {
		req.Quantizes = append(req.Quantizes, q)
	}

	// Encoders.
	wavLens := []int{1, 2, 5, 300, 4096, 7000}
	for _, n := range wavLens {
		for _, bits := range []int{16, 24} {
			channels := 1 + rng.IntN(2)
			req.Wavs = append(req.Wavs, jsPCM{PCM: pack(signal(rng, n, channels, 44100)), Channels: channels, Rate: 44100, Bits: bits})
		}
	}
	req.Wavs = append(req.Wavs, jsPCM{PCM: pack(signal(rng, 10, 3, 44100)), Channels: 3, Rate: 44100, Bits: 16}, jsPCM{PCM: pack(signal(rng, 10, 1, 44100)), Channels: 1, Rate: 100, Bits: 16},
		jsPCM{PCM: pack(signal(rng, 10, 1, 44100)), Channels: 1, Rate: 44100, Bits: 8})
	flacLens := []int{1, 3, 15, 16, 17, 255, 257, 1000, 4095, 4096, 4097, 9000, 13000}
	for _, n := range flacLens {
		for _, bits := range []int{16, 24} {
			channels := 1 + rng.IntN(2)
			rate := []int{44100, 48000, 22050, 16000, 12345, 96000}[rng.IntN(6)]
			req.Flacs = append(req.Flacs, jsPCM{PCM: pack(signal(rng, n, channels, rate)), Channels: channels, Rate: rate, Bits: bits})
		}
	}
	// Loud noise needs wide Rice parameters; a tone in one channel and noise in the other decorrelates badly.
	loud := signal(rng, 9000, 2, 44100)
	for c := range loud {
		for i := range loud[c] {
			loud[c][i] = float32(rng.Float64()*2 - 1)
		}
	}
	req.Flacs = append(req.Flacs, jsPCM{PCM: pack(loud), Channels: 2, Rate: 44100, Bits: 24}, jsPCM{PCM: pack(loud), Channels: 2, Rate: 44100, Bits: 16},
		jsPCM{PCM: pack(signal(rng, 10, 3, 44100)), Channels: 3, Rate: 44100, Bits: 16}, jsPCM{PCM: pack(signal(rng, 10, 1, 44100)), Channels: 1, Rate: 44100, Bits: 12})

	for _, rate := range audioconv.MP3SampleRates {
		for _, channels := range []int{1, 2} {
			for _, kbps := range []int{32, 64, 128, 320} {
				n := []int{1, 700, 1152, 3000, 4800}[rng.IntN(5)]
				req.Mp3s = append(req.Mp3s, jsPCM{PCM: pack(signal(rng, n, channels, rate)), Channels: channels, Rate: rate, Kbps: kbps})
			}
		}
	}
	req.Mp3s = append(req.Mp3s,
		jsPCM{PCM: pack(signal(rng, 2000, 1, 22050)), Channels: 1, Rate: 22050, Kbps: 128},
		jsPCM{PCM: pack(signal(rng, 2000, 1, 44100)), Channels: 1, Rate: 44100, Kbps: 100},
		jsPCM{PCM: pack(signal(rng, 2000, 3, 44100)), Channels: 3, Rate: 44100, Kbps: 128})

	// Opus in Ogg and WebM, and AAC in M4A.
	for _, p := range opusPackets(rng, 60, false) {
		req.PacketSamples = append(req.PacketSamples, b64(p))
	}
	req.PacketSamples = append(req.PacketSamples, "", b64([]byte{0xfb}), b64([]byte{0xfb, 0}), b64([]byte{0xfb, 0x40}), b64([]byte{0xfb, 0x3f}))
	var streams []jsStream
	for _, packets := range []int{1, 2, 7, 150, 400} {
		for _, fixed := range []bool{true, false} {
			if packets > 200 && !fixed {
				continue
			}
			streams = append(streams, makeStream(rng, 1+rng.IntN(2), packets, fixed))
		}
	}
	bad := makeStream(rng, 2, 5, true)
	badChannels, badNone, badShort := bad, bad, bad
	badChannels.Channels = 3
	badNone.Packets = []string{}
	badShort.Samples = 1 << 20
	badPacket := bad
	badPacket.Packets = append([]string{b64([]byte{0xfb})}, bad.Packets...)
	streams = append(streams, badChannels, badNone, badShort, badPacket)
	for _, s := range streams {
		req.Oggs = append(req.Oggs, s)
		req.Webms = append(req.Webms, s)
	}
	var aacs []jsAAC
	for _, frames := range []int{1, 2, 30, 500} {
		a := jsAAC{SampleRate: []int{44100, 48000, 22050}[rng.IntN(3)], Channels: 1 + rng.IntN(2), Config: b64([]byte{0x12, 0x10}), Samples: frames*1024 - 500, Priming: []int{0, 1024, 2112}[rng.IntN(3)]}
		for range frames {
			a.Frames = append(a.Frames, b64(bytes.Repeat([]byte{byte(rng.IntN(256))}, 1+rng.IntN(400))))
		}
		aacs = append(aacs, a)
	}
	aacBad := aacs[1]
	aacBad.Frames = []string{}
	aacBad2 := aacs[1]
	aacBad2.Channels = 6
	aacBad3 := aacs[1]
	aacBad3.Config = ""
	aacs = append(aacs, aacBad, aacBad2, aacBad3)
	for _, a := range aacs {
		req.M4as = append(req.M4as, a)
	}

	var got struct {
		Detects    []audioconv.Info
		Resamples  []result[string]
		Mixes      []result[string]
		Trims      []result[string]
		Normalizes []result[struct {
			PCM    string
			Gain   float64
			Silent bool
		}]
		Quantizes     []int32
		Wavs          []result[string]
		Flacs         []result[string]
		Mp3s          []result[string]
		PacketSamples []int
		Oggs          []result[string]
		Webms         []result[string]
		M4as          []result[string]
		Huffman       []*struct {
			Xlen, Linbits int
			Codes         []uint16
			Lens          []uint8
		}
		Window []int32
		Tables struct {
			Mp3Bitrates, Mp3SampleRates []int
			FlacBlockSize               int
		}
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	mismatches := 0
	report := func(what, name, format string, args ...any) {
		if mismatches++; mismatches <= 20 {
			t.Errorf("%s %s: %s", what, name, fmt.Sprintf(format, args...))
		}
	}
	sameBytes := func(what, name string, want []byte, wantErr error, gotResult result[string]) {
		if wantErr != nil {
			if gotResult.Error != wantErr.Error() {
				report(what, name, "script error %q, engine error %q", gotResult.Error, wantErr)
			}
			return
		}
		if gotResult.Error != "" {
			report(what, name, "script error %q, engine gives %d bytes", gotResult.Error, len(want))
			return
		}
		raw, err := base64.StdEncoding.DecodeString(gotResult.Value)
		if err != nil || !bytes.Equal(raw, want) {
			first := -1
			for i := range min(len(raw), len(want)) {
				if raw[i] != want[i] {
					first = i
					break
				}
			}
			report(what, name, "script %d bytes, engine %d bytes, first difference at %d", len(raw), len(want), first)
		}
	}

	// Recognising files: every format has to come out as itself at least once.
	formats := map[string]int{}
	for i, input := range detectInputs {
		want := audioconv.Detect(input)
		if !reflect.DeepEqual(got.Detects[i], want) {
			report("detect", detectNames[i], "script %+v, engine %+v", got.Detects[i], want)
		}
		formats[want.Format]++
	}
	for _, f := range []string{"wav", "flac", "mp3", "ogg", "webm", "mkv", "m4a", ""} {
		if formats[f] == 0 {
			t.Errorf("no generated file was recognised as %q", f)
		}
	}
	for _, name := range []string{"wav16", "wav24", "flac16", "flac24", "mp3", "mp3mono48", "mp3id3", "ogg", "webm", "m4a", "vorbis", "mkv"} {
		if info := audioconv.Detect(files[name]); info.Format == "" || info.SampleRate == 0 || info.Channels == 0 {
			t.Errorf("%s is not fully recognised: %+v", name, info)
		}
	}

	for i, c := range resamples {
		in := unpack(t, c.PCM, c.Channels)
		want, err := audioconv.Resample(in, c.From, c.To, c.Mode)
		var raw []byte
		if err == nil {
			raw = mustUnbase64(t, pack(want))
		}
		sameBytes("resample", fmt.Sprintf("%d (%d→%d %s, %d samples)", i, c.From, c.To, c.Mode, len(in[0])), raw, err, got.Resamples[i])
	}
	for i, c := range mixes {
		want, err := audioconv.SetChannels(unpack(t, c.PCM, c.Channels), c.Want)
		var raw []byte
		if err == nil {
			raw = mustUnbase64(t, pack(want))
		}
		sameBytes("mix", fmt.Sprintf("%d (%d→%d)", i, c.Channels, c.Want), raw, err, got.Mixes[i])
	}
	errorsSeen := map[string]int{}
	for i, c := range trims {
		want, err := audioconv.Trim(unpack(t, c.PCM, c.Channels), c.Rate, c.Start, c.End, c.HasEnd)
		var raw []byte
		if err == nil {
			raw = mustUnbase64(t, pack(want))
		}
		errorsSeen[errText(err)]++
		sameBytes("trim", fmt.Sprintf("%d (%g to %g, %v)", i, c.Start, c.End, c.HasEnd), raw, err, got.Trims[i])
	}
	for _, e := range []error{audioconv.ErrTrimStart, audioconv.ErrTrimOrder, audioconv.ErrTrimBeyond, audioconv.ErrTrimNothing, nil} {
		if errorsSeen[errText(e)] == 0 {
			t.Errorf("no generated trim gave the error %q", errText(e))
		}
	}
	silent := 0
	for i, c := range norms {
		want, gain, isSilent, err := audioconv.Normalize(unpack(t, c.PCM, c.Channels))
		if err != nil {
			t.Fatal(err)
		}
		res := got.Normalizes[i]
		if res.Error != "" || res.Value.Gain != gain || res.Value.Silent != isSilent || res.Value.PCM != pack(want) {
			report("normalize", fmt.Sprint(i), "script %+v, engine gain %v silent %v", res.Value.Gain, gain, isSilent)
		}
		if isSilent {
			silent++
		}
	}
	if silent == 0 {
		t.Error("no generated audio was silent")
	}
	for i, q := range quantizes {
		if want := audioconv.Quantize(float32(q.V), q.Bits); got.Quantizes[i] != want {
			report("quantize", fmt.Sprintf("%v in %d bits", q.V, q.Bits), "script %d, engine %d", got.Quantizes[i], want)
		}
	}

	for i, c := range req.Wavs {
		want, err := audioconv.EncodeWAV(unpack(t, c.PCM, c.Channels), c.Rate, c.Bits)
		sameBytes("wav", fmt.Sprintf("%d (%d bits, %d channels)", i, c.Bits, c.Channels), want, err, got.Wavs[i])
	}
	for i, c := range req.Flacs {
		want, err := audioconv.EncodeFLAC(unpack(t, c.PCM, c.Channels), c.Rate, c.Bits)
		sameBytes("flac", fmt.Sprintf("%d (%d bits, %d channels, %d Hz)", i, c.Bits, c.Channels, c.Rate), want, err, got.Flacs[i])
	}
	for i, c := range req.Mp3s {
		in := unpack(t, c.PCM, c.Channels)
		want, err := audioconv.EncodeMP3(in, c.Rate, c.Kbps)
		sameBytes("mp3", fmt.Sprintf("%d (%d channels, %d Hz, %d kbps, %d samples)", i, c.Channels, c.Rate, c.Kbps, len(in[0])), want, err, got.Mp3s[i])
	}
	for i, p := range req.PacketSamples {
		if want := audioconv.OpusPacketSamples(mustUnbase64(t, p)); got.PacketSamples[i] != want {
			report("packet", fmt.Sprint(i), "script %d, engine %d", got.PacketSamples[i], want)
		}
	}
	for i, s := range streams {
		want, err := audioconv.MuxOgg(s.engine(t))
		sameBytes("ogg", fmt.Sprintf("%d (%d packets)", i, len(s.Packets)), want, err, got.Oggs[i])
		want, err = audioconv.MuxWebM(s.engine(t))
		sameBytes("webm", fmt.Sprintf("%d (%d packets)", i, len(s.Packets)), want, err, got.Webms[i])
	}
	for i, a := range aacs {
		want, err := audioconv.MuxM4A(a.engine(t))
		sameBytes("m4a", fmt.Sprint(i), want, err, got.M4as[i])
	}

	// The tables the encoders code with are the same numbers.
	for tab := range 34 {
		xlen, linbits, codes, lens, ok := audioconv.MP3Table(tab)
		js := got.Huffman[tab]
		switch {
		case !ok && js != nil:
			t.Errorf("table %d exists in the script only", tab)
		case ok && js == nil:
			t.Errorf("table %d exists in the engine only", tab)
		case ok && (js.Xlen != xlen || js.Linbits != linbits || !slices.Equal(js.Codes, codes) || !slices.Equal(js.Lens, lens)):
			t.Errorf("table %d differs between the script and the engine", tab)
		}
	}
	if !slices.Equal(got.Window, audioconv.MP3WindowHalf()) {
		t.Error("the analysis window differs between the script and the engine")
	}
	if !slices.Equal(got.Tables.Mp3Bitrates, audioconv.MP3Bitrates) || !slices.Equal(got.Tables.Mp3SampleRates, audioconv.MP3SampleRates) || got.Tables.FlacBlockSize != audioconv.FLACBlockSize {
		t.Errorf("the tables of the script are %+v", got.Tables)
	}
	if mismatches > 20 {
		t.Errorf("... and %d more differences", mismatches-20)
	}
}

func mustUnbase64(t *testing.T, s string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPageAndStyles(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`id="ac-drop"`, `id="ac-file"`, `multiple`, `id="ac-sample"`, "Load sample tone (WAV)", `id="ac-wave"`, `id="ac-audio-in"`, `id="ac-audio-out"`,
		`data-format="mp3"`, `data-format="ogg"`, `data-format="wav"`, `data-format="flac"`, `data-format="webm"`, `data-format="m4a"`,
		"MP3", "OGG (Opus)", "WebM (Opus)", "M4A (AAC)",
		`<option value="64"`, `<option value="320"`, `<option value="0"`, `<option value="48000"`, `<option value="44100"`, `<option value="22050"`, `<option value="16000"`,
		`id="ac-channels"`, `id="ac-trim-start"`, `id="ac-trim-end"`, `id="ac-normalize"`, `id="ac-convert"`, `id="ac-download"`, `id="ac-download-zip"`,
		"128 MiB and 10 minutes",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, id := range regexp.MustCompile(`\$\('#([a-z0-9-]+)'\)`).FindAllStringSubmatch(string(script), -1) {
		if !strings.Contains(html, `id="`+id[1]+`"`) {
			t.Errorf("the script looks for #%s, which the page lacks", id[1])
		}
	}
}

type converted struct {
	Bytes    string   `json:"bytes"`
	Rate     int      `json:"rate"`
	Channels int      `json:"channels"`
	Seconds  float64  `json:"seconds"`
	Details  string   `json:"details"`
	Notes    []string `json:"notes"`
}

// The steps the browser does with the encoders it has (trimming, mixing,
// resampling, normalising, then Opus and AAC from WebCodecs in Ogg, WebM and
// MP4) run here against a stand-in encoder, and the files that come out are
// read back by the engine's strict readers.
func TestConversions(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 156))
	tone := signal(rng, 44100, 2, 44100)
	for c := range tone {
		for i := range tone[c] {
			tone[c][i] = float32(0.3 * math.Sin(2*math.Pi*440*float64(i)/44100))
		}
	}
	silent := [][]float32{make([]float32, 1000)}
	type cvt struct {
		PCM      string         `json:"pcm"`
		Channels int            `json:"channels"`
		Rate     int            `json:"rate"`
		Options  map[string]any `json:"options"`
	}
	opts := func(target string, more map[string]any) map[string]any {
		o := map[string]any{"target": target, "kbps": 128, "depth": 16, "rate": 0, "channels": 0, "start": 0, "end": nil, "normalize": false}
		maps.Copy(o, more)
		return o
	}
	cases := []cvt{
		{pack(tone), 2, 44100, opts("ogg", nil)},                                                                          // 0
		{pack(tone), 2, 44100, opts("webm", map[string]any{"channels": 1})},                                               // 1
		{pack(tone), 2, 44100, opts("m4a", map[string]any{"rate": 22050})},                                                // 2
		{pack(tone), 2, 44100, opts("mp3", map[string]any{"rate": 16000, "start": 0.25, "end": 0.75, "normalize": true})}, // 3
		{pack(tone), 2, 44100, opts("wav", map[string]any{"depth": 24, "channels": 1, "rate": 8000})},                     // 4
		{pack(tone), 2, 44100, opts("flac", map[string]any{"start": 2})},                                                  // 5
		{pack(silent), 1, 44100, opts("wav", map[string]any{"normalize": true})},                                          // 6
		{pack(tone), 2, 44100, opts("wav", map[string]any{"start": 0.5, "end": 0.25})},                                    // 7
		{pack(tone), 2, 44100, opts("wav", map[string]any{"start": nil})},                                                 // 8 (NaN is not JSON; null reads as 0)
		{pack(tone), 2, 44100, opts("ogg", map[string]any{"rate": 16000})},                                                // 9
		{pack(tone), 2, 44100, opts("nope", nil)},                                                                         // 10
		{pack(tone), 2, 44100, opts("mp3", map[string]any{"rate": 48000, "kbps": 320, "channels": 2})},                    // 11
	}
	names := []string{"song.mp3", "archive.tar.gz", "noextension", ".hidden", "a.b.c.wav"}
	rates := [][3]any{{"mp3", 0, 44100}, {"mp3", 0, 22050}, {"mp3", 16000, 44100}, {"mp3", 48000, 8000}, {"mp3", 0, 96000}, {"ogg", 22050, 44100}, {"webm", 0, 16000},
		{"wav", 0, 192000}, {"wav", 0, 5000}, {"flac", 16000, 44100}, {"m4a", 0, 192000}, {"m4a", 0, 5000}, {"m4a", 48000, 44100}}
	sizes := [][2]int{{1000, 1000}, {1000, 500}, {1000, 1500}, {1000, 999}, {0, 5}, {1000, 1}, {3, 2}}
	seconds := []float64{0, 0.004, 1, 59.999, 60, 61, 3599, 3600, 3725, -1, math.NaN()}
	jsSeconds := make([]any, len(seconds))
	for i, s := range seconds {
		if math.IsNaN(s) {
			jsSeconds[i] = nil
		} else {
			jsSeconds[i] = s
		}
	}
	zipped := []map[string]string{{"name": "a.wav", "data": b64([]byte("first"))}, {"name": "a.wav", "data": b64([]byte("second, longer"))}, {"name": "dir/b.flac", "data": b64(nil)}, {"name": "ü.ogg", "data": b64(noiseBytes(300))}}
	wave := signal(rng, 1000, 1, 44100)
	req := map[string]any{
		"converts": cases, "names": names, "rates": rates, "sizes": sizes, "seconds": jsSeconds, "zip": zipped,
		"peaks": map[string]any{"pcm": pack(wave), "columns": 37},
	}
	var got struct {
		Support  struct{ Opus, AAC bool }
		Converts []result[converted]
		Helpers  struct {
			Stems, Outputs, Changes, Clocks, KHz []string
			Rates                                []int
			Sample, Zip                          string
			Peaks                                struct{ Low, High []float32 }
		}
	}
	jstest.Run(t, "testdata/ui.mjs", req, &got)
	if !got.Support.Opus || !got.Support.AAC {
		t.Errorf("support = %+v", got.Support)
	}

	file := func(i int) []byte {
		t.Helper()
		if got.Converts[i].Error != "" {
			t.Fatalf("conversion %d failed: %s", i, got.Converts[i].Error)
		}
		return mustUnbase64(t, got.Converts[i].Value.Bytes)
	}
	fail := func(i int, want string) {
		t.Helper()
		if !strings.Contains(got.Converts[i].Error, want) {
			t.Errorf("conversion %d: error %q, want one with %q", i, got.Converts[i].Error, want)
		}
	}

	ogg, err := audioconv.ReadOgg(file(0))
	if err != nil || ogg.Channels != 2 || ogg.PreSkip != 312 || len(ogg.Packets) != 51 || ogg.Granules[len(ogg.Granules)-1] != uint64(ogg.PreSkip)+48000 {
		t.Errorf("Ogg from 44.1 kHz stereo: %d channels, pre-skip %d (%v); want 2 channels, pre-skip 312, 51 packets and a last granule of pre-skip + 48000", ogg.Channels, ogg.PreSkip, err)
	}
	if !strings.Contains(got.Converts[0].Value.Details, "Ogg Opus · 128 kbps · 48 kHz · stereo") || !slices.Contains(got.Converts[0].Value.Notes, "resampled to 48 kHz") {
		t.Errorf("Ogg details %q, notes %q", got.Converts[0].Value.Details, got.Converts[0].Value.Notes)
	}
	web, err := audioconv.ReadWebM(file(1))
	if err != nil || web.Channels != 1 || web.PreSkip != 312 {
		t.Errorf("WebM mixed to mono: %+v (%v)", web, err)
	}
	m4a, err := audioconv.ReadM4A(file(2))
	if err != nil || m4a.SampleRate != 22050 || m4a.Channels != 2 || m4a.Samples != 22050 || m4a.Priming != 1024 || !slices.Equal(m4a.Config, []byte{0x12, 0x10}) {
		t.Errorf("M4A at 22.05 kHz: %+v (%v)", m4a, err)
	}
	if want := (22050 + 2*1024 + 1024) / 1024; len(m4a.Frames) < want-1 || len(m4a.Frames) > want+1 {
		t.Errorf("M4A has %d frames, want about %d", len(m4a.Frames), want)
	}
	mp3, err := audioconv.ReadMP3(file(3))
	if err != nil || mp3.Frames[0].Rate != 32000 || mp3.Frames[1].Channel != 2 || mp3.Samples != 16000 {
		t.Errorf("MP3 trimmed to half a second and moved to 32 kHz: %+v (%v)", mp3, err)
	}
	if notes := got.Converts[3].Value.Notes; len(notes) != 3 || !strings.HasPrefix(notes[0], "trimmed to 0.50 s") || !strings.HasPrefix(notes[1], "resampled to 32 kHz") || !strings.HasPrefix(notes[2], "normalised by ") {
		t.Errorf("notes %q", notes)
	}
	w, err := audioconv.DecodeWAV(file(4))
	if err != nil || w.Rate != 8000 || len(w.Ints) != 1 || len(w.Ints[0]) != 8000 || w.Bits != 24 {
		t.Errorf("24-bit mono WAV at 8 kHz: rate %d, %d channels (%v)", w.Rate, len(w.Ints), err)
	}
	fail(5, "outside the audio")
	fail(6, "silent")
	fail(7, "before the trim end")
	fail(10, "Choose a format")
	fail(8, "must be numbers")
	if o, err := audioconv.ReadOgg(file(9)); err != nil || o.InputRate != 48000 {
		t.Errorf("Opus asked for 16 kHz: %+v (%v)", o, err)
	}
	if m, err := audioconv.ReadMP3(file(11)); err != nil || m.Frames[0].Rate != 48000 || m.Frames[1].Kbps != 320 {
		t.Errorf("MP3 at 48 kHz, 320 kbps: %+v (%v)", m, err)
	}

	// The small helpers.
	if !slices.Equal(got.Helpers.Stems, []string{"song", "archive.tar", "noextension", ".hidden", "a.b.c"}) {
		t.Errorf("stems = %q", got.Helpers.Stems)
	}
	if !slices.Equal(got.Helpers.Outputs, []string{"song.flac", "archive.tar.flac", "noextension.flac", ".hidden.flac", "a.b.c.flac"}) {
		t.Errorf("outputs = %q", got.Helpers.Outputs)
	}
	if want := []int{44100, 32000, 32000, 48000, 48000, 48000, 48000, 192000, 8000, 16000, 96000, 8000, 48000}; !slices.Equal(got.Helpers.Rates, want) {
		t.Errorf("rates = %v, want %v", got.Helpers.Rates, want)
	}
	if want := []string{"the same size", "50% smaller", "50% larger", "less than 1% smaller", "the same size", "100% smaller", "33% smaller"}; !slices.Equal(got.Helpers.Changes, want) {
		t.Errorf("changes = %q, want %q", got.Helpers.Changes, want)
	}
	if want := []string{"0.00 s", "0.00 s", "1.00 s", "60.00 s", "1:00", "1:01", "59:59", "1:00:00", "1:02:05", "–", "–"}; !slices.Equal(got.Helpers.Clocks, want) {
		t.Errorf("clocks = %q, want %q", got.Helpers.Clocks, want)
	}
	if want := []string{"8 kHz", "11.025 kHz", "44.1 kHz", "48 kHz", "22.05 kHz"}; !slices.Equal(got.Helpers.KHz, want) {
		t.Errorf("rates as text = %q, want %q", got.Helpers.KHz, want)
	}
	sample, err := audioconv.DecodeWAV(mustUnbase64(t, got.Helpers.Sample))
	if err != nil || sample.Rate != 44100 || len(sample.Ints) != 1 || len(sample.Ints[0]) != 44100 || sample.Ints[0][0] != 0 || slices.Max(sample.Ints[0]) != 16384 {
		t.Errorf("the sample tone is %+v (%v)", sample, err)
	}
	archive, err := zip.NewReader(bytes.NewReader(mustUnbase64(t, got.Helpers.Zip)), int64(len(mustUnbase64(t, got.Helpers.Zip))))
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for i, f := range archive.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc) // reading checks the CRC-32
		if err != nil {
			t.Errorf("%s: %v", f.Name, err)
		}
		rc.Close()
		if want := mustUnbase64(t, zipped[i]["data"]); !bytes.Equal(data, want) {
			t.Errorf("%s holds %d bytes, want %d", f.Name, len(data), len(want))
		}
		listed = append(listed, f.Name)
	}
	if want := []string{"a.wav", "a (2).wav", "dir_b.flac", "ü.ogg"}; !slices.Equal(listed, want) {
		t.Errorf("entries = %q, want %q", listed, want)
	}
	if len(got.Helpers.Peaks.Low) != 37 || len(got.Helpers.Peaks.High) != 37 {
		t.Fatalf("peaks = %d and %d columns", len(got.Helpers.Peaks.Low), len(got.Helpers.Peaks.High))
	}
	for x := range 37 {
		from, to := x*1000/37, max(x*1000/37+1, (x+1)*1000/37)
		lo, hi := float32(0), float32(0)
		for _, v := range wave[0][from:to] {
			lo, hi = min(lo, v), max(hi, v)
		}
		if got.Helpers.Peaks.Low[x] != lo || got.Helpers.Peaks.High[x] != hi {
			t.Errorf("column %d: %v to %v, want %v to %v", x, got.Helpers.Peaks.Low[x], got.Helpers.Peaks.High[x], lo, hi)
		}
	}
}

func noiseBytes(n int) []byte {
	b := make([]byte, n)
	rand.NewChaCha8([32]byte{'a', 'c'}).Read(b)
	return b
}

// Samples that are not numbers become silence, and an encoder that throws does
// not leave the audio it was given open.
func TestEncoderEdges(t *testing.T) {
	var got struct {
		Quantizes  []int32 `json:"quantizes"`
		WAVSamples []int   `json:"wavSamples"`
		Encode     struct {
			Error   string `json:"error"`
			Created int    `json:"created"`
			Closed  int    `json:"closed"`
		} `json:"encode"`
	}
	jstest.Run(t, "testdata/hostile.mjs", nil, &got)

	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	want := []int32{audioconv.Quantize(nan, 16), audioconv.Quantize(inf, 16), audioconv.Quantize(-inf, 24), audioconv.Quantize(0.5, 16)}
	if !slices.Equal(got.Quantizes, want) || !slices.Equal(want, []int32{0, 0, 0, 16384}) {
		t.Errorf("script quantizes to %v, Go to %v, want [0 0 0 16384]", got.Quantizes, want)
	}
	if !slices.Equal(got.WAVSamples, []int{0, 0, 0, 16384}) {
		t.Errorf("the script writes %v for NaN, Inf, -Inf and 0.5", got.WAVSamples)
	}
	wav, err := audioconv.EncodeWAV([][]float32{{nan, inf, -inf, 0.5}}, 8000, 16)
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range []int16{0, 0, 0, 16384} {
		if s := int16(binary.LittleEndian.Uint16(wav[44+2*i:])); s != w {
			t.Errorf("Go writes %d at %d, want %d", s, i, w)
		}
	}
	if !strings.Contains(got.Encode.Error, "the encoder is broken") {
		t.Errorf("the encoder's failure was reported as %q", got.Encode.Error)
	}
	if got.Encode.Created != 1 || got.Encode.Closed != got.Encode.Created {
		t.Errorf("%d AudioData made, %d closed", got.Encode.Created, got.Encode.Closed)
	}
}
