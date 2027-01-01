package audioconv

import (
	"bytes"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMP3(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 4))
	for _, rate := range MP3SampleRates {
		for _, channels := range []int{1, 2} {
			for _, kbps := range []int{32, 64, 128, 320} {
				for _, n := range []int{1, 1151, 1152, 5000} {
					in := noisy(rng, n, channels, rate)
					b, err := EncodeMP3(in, rate, kbps)
					if err != nil {
						t.Fatal(err)
					}
					info, err := ReadMP3(b)
					if err != nil {
						t.Fatalf("%d Hz %d channels %d kbps %d samples: %v", rate, channels, kbps, n, err)
					}
					// Below 64 kbps a frame is too small to hold the Info tag, and the file has audio frames only.
					wantInfo := kbps >= 64
					extra := 0
					if wantInfo {
						extra = 1
						if !info.HasInfo || info.Samples != n || info.Delay != mp3EncoderDelay || info.InfoFrames != MP3Frames(n) || info.InfoBytes != len(b) {
							t.Errorf("%d Hz %d channels %d kbps %d samples: Info tag %v, %d samples, delay %d, %d frames, %d bytes", rate, channels, kbps, n, info.HasInfo, info.Samples, info.Delay, info.InfoFrames, info.InfoBytes)
						}
					} else if info.HasInfo {
						t.Errorf("%d kbps has an Info tag", kbps)
					}
					if len(info.Frames) != MP3Frames(n)+extra {
						t.Errorf("%d Hz %d channels %d kbps %d samples: %d frames, want %d", rate, channels, kbps, n, len(info.Frames), MP3Frames(n)+extra)
					}
					for i, f := range info.Frames {
						if b[f.Offset] != 0xff || b[f.Offset+1] != 0xfb && b[f.Offset+1] != 0xfa || f.Kbps != kbps || f.Rate != rate || f.Channel != channels {
							t.Fatalf("frame %d = %+v, starts with % x", i, f, b[f.Offset:f.Offset+2])
						}
					}
					// The frames add up to exactly the bit rate.
					if n >= 5000 {
						seconds := float64(len(info.Frames)*mp3FrameSize) / float64(rate)
						if got := float64(len(b)) * 8 / seconds / 1000; math.Abs(got-float64(kbps)) > 0.2 {
							t.Errorf("%d kbps file has %.2f kbps", kbps, got)
						}
					}
				}
			}
		}
	}
	for _, c := range []struct {
		rate, kbps int
		want       error
	}{{22050, 128, ErrMP3Rate}, {44100, 100, ErrMP3Bitrate}, {44100, 0, ErrMP3Bitrate}} {
		if _, err := EncodeMP3(tone(100, 1, 44100, 440, 1), c.rate, c.kbps); !errors.Is(err, c.want) {
			t.Errorf("%+v: err = %v", c, err)
		}
	}
	if _, err := EncodeMP3(tone(100, 3, 44100, 440, 1), 44100, 128); !errors.Is(err, ErrBadChannels) {
		t.Errorf("three channels: %v", err)
	}
	if _, err := EncodeMP3([][]float32{{}}, 44100, 128); !errors.Is(err, ErrNoAudio) {
		t.Errorf("no audio: %v", err)
	}
}

// What the encoder decided to code is exactly what a decoder finds in the
// bits: the Huffman coding, the big value and count1 regions and the side
// information round trip for every kind of signal, rate and bit rate.
func TestMP3Huffman(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 5))
	for _, rate := range MP3SampleRates {
		for _, channels := range []int{1, 2} {
			for _, kbps := range []int{32, 128, 320} {
				for kind := range 4 {
					n := mp3FrameSize * 3
					in := noisy(rng, n, channels, rate)
					for c := range in {
						for i := range in[c] {
							switch kind {
							case 1:
								in[c][i] = float32(rng.Float64()*2-1) * 0.9 // loud noise
							case 2:
								in[c][i] = float32(0.001 * math.Sin(float64(i)*0.3)) // nearly silent
							case 3:
								if i%700 < 5 {
									in[c][i] = 0.9 // clicks
								} else {
									in[c][i] = 0
								}
							}
						}
					}
					enc, err := NewMP3Encoder(rate, channels, kbps)
					if err != nil {
						t.Fatal(err)
					}
					var planned [][576]int32
					enc.hook = func(gr, ch int, g *mp3Granule) {
						var v [576]int32
						for i := range v {
							v[i] = g.ix[i]
							if g.neg[i] {
								v[i] = -v[i]
							}
						}
						planned = append(planned, v)
					}
					var file []byte
					block := make([][]float32, channels)
					for f := range 3 {
						for c := range block {
							block[c] = in[c][f*mp3FrameSize : (f+1)*mp3FrameSize]
						}
						file = append(file, enc.EncodeFrame(block)...)
					}
					info, err := ReadMP3(file)
					if err != nil {
						t.Fatalf("%d Hz %d ch %d kbps kind %d: %v", rate, channels, kbps, kind, err)
					}
					if info.HasInfo || len(info.Spectra) != len(planned) || len(planned) != 3*2*channels {
						t.Fatalf("%d granules read, %d planned", len(info.Spectra), len(planned))
					}
					for i := range planned {
						if info.Spectra[i] != planned[i] {
							t.Fatalf("%d Hz %d ch %d kbps kind %d: granule %d was read back differently", rate, channels, kbps, kind, i)
						}
					}
				}
			}
		}
	}
}

func TestMP3Checks(t *testing.T) {
	rng := rand.New(rand.NewPCG(6, 6))
	b, err := EncodeMP3(noisy(rng, 3000, 2, 44100), 44100, 128)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{0, 1, 2, 3, 8, 40} { // the header, the tag
		bad := slices.Clone(b)
		bad[at] ^= 0x10
		if _, err := ReadMP3(bad); err == nil {
			t.Errorf("a flipped bit at byte %d of the first frame went unnoticed", at)
		}
	}
	for _, cut := range []int{0, 3, 100, len(b) / 2, len(b) - 1} {
		if _, err := ReadMP3(b[:cut]); err == nil {
			t.Errorf("a file cut at %d was accepted", cut)
		}
	}
	if _, err := ReadMP3([]byte("not an mp3 file at all")); err == nil {
		t.Error("text was accepted")
	}
}

func TestMP3Tables(t *testing.T) {
	window := MP3WindowHalf()
	if len(window) != 257 || window[0] != 0 || window[256] != 75038 {
		t.Errorf("window: %d entries, first %d, last %d", len(window), window[0], window[len(window)-1])
	}
	for tab := range 34 {
		xlen, linbits, codes, lens, ok := MP3Table(tab)
		if !ok {
			if tab != 0 && tab != 4 && tab != 14 {
				t.Errorf("table %d is missing", tab)
			}
			continue
		}
		// A Huffman code that is complete and prefix free has Kraft sum 1.
		kraft := 0.0
		for i, l := range lens {
			if l > 0 {
				kraft += math.Ldexp(1, -int(l))
				if codes[i]>>l != 0 {
					t.Errorf("table %d: code %d is longer than its length %d", tab, i, l)
				}
			}
		}
		if math.Abs(kraft-1) > 1e-9 {
			t.Errorf("table %d has a Kraft sum of %v, so it is not a complete prefix code", tab, kraft)
		}
		if xlen < 1 || linbits < 0 || linbits > 13 {
			t.Errorf("table %d: xlen %d linbits %d", tab, xlen, linbits)
		}
	}
}

func TestOpusContainers(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 7))
	for _, channels := range []int{1, 2} {
		for _, count := range []int{1, 2, 3, 40, 300} {
			packets := make([][]byte, count)
			total := 0
			for i := range packets {
				size := 1 + rng.IntN(300)
				p := make([]byte, size)
				fill(rng, p)
				p[0] = 31<<3 | byte(channels-1)<<2 // 20 ms, CELT full band, one frame
				if i%7 == 3 {
					p = append(p[:1], make([]byte, 600)...) // lacing over 255
					p[0] = 31 << 3
				}
				packets[i] = p
				total += OpusPacketSamples(p)
			}
			for _, preSkip := range []int{0, 312, 3840} {
				s := OpusStream{Channels: channels, InputRate: 44100, PreSkip: preSkip, Serial: 0xdeadbeef, Packets: packets, Samples: total - preSkip - rng.IntN(500)}
				if s.Samples <= 0 {
					continue
				}
				ogg, err := MuxOgg(s)
				if err != nil {
					t.Fatal(err)
				}
				o, err := ReadOgg(ogg)
				if err != nil {
					t.Fatalf("%d channels %d packets: %v", channels, count, err)
				}
				if o.Channels != channels || o.PreSkip != preSkip || o.InputRate != 44100 || o.Serial != 0xdeadbeef || !slices.EqualFunc(o.Packets, packets, bytes.Equal) {
					t.Errorf("Ogg read back as %d channels, pre-skip %d, %d packets", o.Channels, o.PreSkip, len(o.Packets))
				}
				if last := o.Granules[len(o.Granules)-1]; last != uint64(preSkip+s.Samples) {
					t.Errorf("last granule %d, want %d", last, preSkip+s.Samples)
				}
				web, err := MuxWebM(s)
				if err != nil {
					t.Fatal(err)
				}
				w, err := ReadWebM(web)
				if err != nil {
					t.Fatalf("%d channels %d packets: %v", channels, count, err)
				}
				if w.Channels != channels || w.PreSkip != preSkip || !slices.EqualFunc(w.Packets, packets, bytes.Equal) || w.Cues < 1 {
					t.Errorf("WebM read back as %d channels, pre-skip %d, %d packets, %d cues", w.Channels, w.PreSkip, len(w.Packets), w.Cues)
				}
				if want := int64(total-preSkip-s.Samples) * 1_000_000_000 / 48000; w.DiscardPadding < want-1000 || w.DiscardPadding > want+1000 {
					t.Errorf("discard padding %d ns, want about %d", w.DiscardPadding, want)
				}
				if count == 300 && w.Clusters < 2 {
					t.Errorf("a minute of audio in %d clusters", w.Clusters)
				}
				if math.Abs(w.DurationMillis-float64(s.Samples)/48) > 0.01 {
					t.Errorf("duration %v ms, want %v", w.DurationMillis, float64(s.Samples)/48)
				}
			}
		}
	}

	good := OpusStream{Channels: 2, InputRate: 48000, PreSkip: 312, Serial: 1, Packets: [][]byte{{0xf8, 1, 2}, {0xf8, 3, 4}}, Samples: 1000}
	for name, s := range map[string]func(OpusStream) OpusStream{
		"no channels":    func(s OpusStream) OpusStream { s.Channels = 0; return s },
		"three channels": func(s OpusStream) OpusStream { s.Channels = 3; return s },
		"no packets":     func(s OpusStream) OpusStream { s.Packets = nil; return s },
		"an empty packet": func(s OpusStream) OpusStream {
			s.Packets = [][]byte{{}}
			return s
		},
		"too many samples": func(s OpusStream) OpusStream { s.Samples = 5000; return s },
		"no samples":       func(s OpusStream) OpusStream { s.Samples = 0; return s },
	} {
		bad := s(good)
		if _, err := MuxOgg(bad); err == nil {
			t.Errorf("MuxOgg accepted %s", name)
		}
		if _, err := MuxWebM(bad); err == nil {
			t.Errorf("MuxWebM accepted %s", name)
		}
	}
	for _, c := range []struct {
		packet []byte
		want   int
	}{
		{nil, 0}, {[]byte{0x00}, 480}, {[]byte{0x08}, 960}, {[]byte{0x18}, 2880}, {[]byte{0xf8}, 960}, {[]byte{0xf9}, 1920}, {[]byte{0xfa}, 1920},
		{[]byte{0xfb}, 0}, {[]byte{0xfb, 0}, 0}, {[]byte{0xfb, 3}, 2880}, {[]byte{0xfb, 0x3f}, 0}, {[]byte{0x1b, 2}, 5760}, {[]byte{0x78, 0}, 960},
	} {
		if got := OpusPacketSamples(c.packet); got != c.want {
			t.Errorf("OpusPacketSamples(% x) = %d, want %d", c.packet, got, c.want)
		}
	}

	// Every check the readers make.
	ogg, _ := MuxOgg(good)
	web, _ := MuxWebM(good)
	for _, at := range []int{0, 5, 22, 26, 27, 30, 60, len(ogg) - 1} {
		bad := slices.Clone(ogg)
		bad[at] ^= 0x01
		if _, err := ReadOgg(bad); err == nil {
			t.Errorf("a flipped bit at byte %d of the Ogg file went unnoticed", at)
		}
	}
	for _, cut := range []int{0, 10, 40, 100, len(ogg) - 1} {
		if _, err := ReadOgg(ogg[:cut]); err == nil {
			t.Errorf("an Ogg file cut at %d was accepted", cut)
		}
	}
	for _, cut := range []int{0, 10, 40, 100, len(web) - 1} {
		if _, err := ReadWebM(web[:cut]); err == nil {
			t.Errorf("a WebM file cut at %d was accepted", cut)
		}
	}
}

func TestM4A(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 8))
	for _, rate := range []int{8000, 22050, 44100, 48000, 96000} {
		for _, channels := range []int{1, 2} {
			for _, count := range []int{1, 2, 50, 700} {
				s := AACStream{SampleRate: rate, Channels: channels, Config: []byte{0x12, 0x10}, Samples: count*1024 - rng.IntN(1000), Priming: []int{0, 1024, 2112}[rng.IntN(3)]}
				if s.Samples <= 0 {
					s.Samples = 1
				}
				for range count {
					f := make([]byte, 1+rng.IntN(500))
					fill(rng, f)
					s.Frames = append(s.Frames, f)
				}
				b, err := MuxM4A(s)
				if err != nil {
					t.Fatal(err)
				}
				m, err := ReadM4A(b)
				if err != nil {
					t.Fatalf("%d Hz %d ch %d frames: %v", rate, channels, count, err)
				}
				if m.SampleRate != rate || m.Channels != channels || m.Samples != s.Samples || m.Priming != s.Priming || !slices.Equal(m.Config, s.Config) || !slices.EqualFunc(m.Frames, s.Frames, bytes.Equal) {
					t.Errorf("M4A read back as %d Hz %d ch %d samples priming %d %d frames", m.SampleRate, m.Channels, m.Samples, m.Priming, len(m.Frames))
				}
				if !m.MoovFirst {
					t.Error("the index must come before the audio, so that a player can start at once")
				}
			}
		}
	}
	good := AACStream{SampleRate: 44100, Channels: 2, Config: []byte{0x12, 0x10}, Frames: [][]byte{{1, 2, 3}, {4, 5}}, Samples: 2000, Priming: 1024}
	for name, s := range map[string]func(AACStream) AACStream{
		"no rate":     func(s AACStream) AACStream { s.SampleRate = 0; return s },
		"no channels": func(s AACStream) AACStream { s.Channels = 0; return s },
		"no config":   func(s AACStream) AACStream { s.Config = nil; return s },
		"no frames":   func(s AACStream) AACStream { s.Frames = nil; return s },
		"empty frame": func(s AACStream) AACStream { s.Frames = [][]byte{{}}; return s },
		"no samples":  func(s AACStream) AACStream { s.Samples = 0; return s },
		"priming":     func(s AACStream) AACStream { s.Priming = -1; return s },
	} {
		if _, err := MuxM4A(s(good)); !errors.Is(err, ErrAAC) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	b, _ := MuxM4A(good)
	for _, cut := range []int{0, 7, 20, 100, len(b) - 1} {
		if _, err := ReadM4A(b[:cut]); err == nil {
			t.Errorf("an M4A file cut at %d was accepted", cut)
		}
	}
}

func TestDetect(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 9))
	in := noisy(rng, 22050, 2, 44100)
	mono := in[:1]
	wav, _ := EncodeWAV(in, 44100, 16)
	wav24, _ := EncodeWAV(mono, 48000, 24)
	flac, _ := EncodeFLAC(in, 44100, 16)
	mp3, _ := EncodeMP3(in, 44100, 128)
	mp3mono, _ := EncodeMP3(mono, 32000, 64)
	stream := OpusStream{Channels: 2, InputRate: 44100, PreSkip: 312, Serial: 1, Packets: slices.Repeat([][]byte{{0xf8, 1, 2}}, 50), Samples: 48000 - 312}
	ogg, err := MuxOgg(stream)
	mustNot(t, err)
	web, err := MuxWebM(stream)
	mustNot(t, err)
	m4a, err := MuxM4A(AACStream{SampleRate: 44100, Channels: 2, Config: []byte{0x12, 0x10}, Frames: slices.Repeat([][]byte{{1, 2, 3}}, 44), Samples: 44100, Priming: 1024})
	mustNot(t, err)
	id3 := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x0a"), make([]byte, 10)...)

	for _, c := range []struct {
		name string
		data []byte
		want Info
	}{
		{"wav", wav, Info{"wav", "pcm", 44100, 2, 16, 0.5}},
		{"wav24", wav24, Info{"wav", "pcm", 48000, 1, 24, 22050.0 / 48000}},
		{"flac", flac, Info{"flac", "flac", 44100, 2, 16, 0.5}},
		{"mp3", mp3, Info{"mp3", "mp3", 44100, 2, 0, 0.5}},
		{"mp3 with ID3", append(slices.Clone(id3), mp3...), Info{"mp3", "mp3", 44100, 2, 0, 0.5}},
		{"mono mp3", mp3mono, Info{"mp3", "mp3", 32000, 1, 0, 22050.0 / 32000}},
		{"ogg", ogg, Info{"ogg", "opus", 48000, 2, 0, 1 - 312.0/48000}},
		{"webm", web, Info{"webm", "opus", 48000, 2, 0, 1 - 312.0/48000}},
		{"m4a", m4a, Info{"m4a", "aac", 44100, 2, 16, 44 * 1024.0 / 44100}},
	} {
		got := c.want
		have := Detect(c.data)
		if have.Format != got.Format || have.Codec != got.Codec || have.SampleRate != got.SampleRate || have.Channels != got.Channels || have.Bits != got.Bits {
			t.Errorf("%s: Detect = %+v, want %+v", c.name, have, got)
		}
		if math.Abs(have.Duration-got.Duration) > 0.08 { // an MP3 file is counted in whole frames, with its delay
			t.Errorf("%s: duration %v, want %v", c.name, have.Duration, got.Duration)
		}
	}
	if got := Detect(bytes.Replace(web, []byte("webm"), []byte("mkv4"), 1)); got.Format != "mkv" {
		t.Errorf("a Matroska file is %+v", got)
	}
	for name, data := range map[string][]byte{
		"empty": nil, "one byte": {0xff}, "text": []byte("hello, this is just some plain text, long enough"), "zeros": make([]byte, 500),
		"a PNG": append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...), "a lone sync word": {0xff, 0xfb, 0x90, 0x00}, "half a frame": append([]byte{0xff, 0xfb, 0x90, 0x00}, make([]byte, 200)...),
	} {
		if got := Detect(data); got.Format != "" {
			t.Errorf("%s was taken for %+v", name, got)
		}
	}
}

// Detect and the readers are given what people drop on a page: whatever it
// is, they must answer and not panic.
func TestDamagedInput(t *testing.T) {
	rng := rand.New(rand.NewPCG(10, 10))
	in := noisy(rng, 6000, 2, 44100)
	wav, _ := EncodeWAV(in, 44100, 16)
	flac, _ := EncodeFLAC(in, 44100, 16)
	mp3, _ := EncodeMP3(in, 44100, 128)
	stream := OpusStream{Channels: 2, InputRate: 44100, PreSkip: 312, Serial: 1, Packets: slices.Repeat([][]byte{{0xf8, 1, 2}}, 20), Samples: 18800}
	ogg, err := MuxOgg(stream)
	mustNot(t, err)
	web, err := MuxWebM(stream)
	mustNot(t, err)
	m4a, err := MuxM4A(AACStream{SampleRate: 44100, Channels: 2, Config: []byte{0x12, 0x10}, Frames: slices.Repeat([][]byte{{1, 2, 3}}, 8), Samples: 6000, Priming: 1024})
	mustNot(t, err)
	for name, file := range map[string][]byte{"wav": wav, "flac": flac, "mp3": mp3, "ogg": ogg, "webm": web, "m4a": m4a} {
		for range 400 {
			bad := slices.Clone(file)
			switch rng.IntN(3) {
			case 0:
				bad = bad[:rng.IntN(len(bad)+1)]
			case 1:
				for range 1 + rng.IntN(8) {
					bad[rng.IntN(min(len(bad), 200))] = byte(rng.IntN(256))
				}
			default:
				bad[rng.IntN(len(bad))] ^= byte(1 << rng.IntN(8))
			}
			info := Detect(bad)
			if info.Duration < 0 || math.IsNaN(info.Duration) || math.IsInf(info.Duration, 0) || info.SampleRate < 0 || info.Channels < 0 || info.Channels > 65535 {
				t.Fatalf("%s: damaged file gave %+v", name, info)
			}
			DecodeWAV(bad)
			DecodeFLAC(bad)
			ReadMP3(bad)
			ReadOgg(bad)
			ReadWebM(bad)
			ReadM4A(bad)
		}
	}
}

func FuzzDetect(f *testing.F) {
	in := tone(3000, 2, 44100, 440, 0.5)
	wav, _ := EncodeWAV(in, 44100, 16)
	flac, _ := EncodeFLAC(in, 44100, 16)
	mp3, _ := EncodeMP3(in, 44100, 128)
	stream := OpusStream{Channels: 2, InputRate: 44100, PreSkip: 312, Serial: 1, Packets: slices.Repeat([][]byte{{0xf8, 1, 2}}, 5), Samples: 4000}
	ogg, err := MuxOgg(stream)
	mustNot(f, err)
	web, err := MuxWebM(stream)
	mustNot(f, err)
	m4a, err := MuxM4A(AACStream{SampleRate: 44100, Channels: 2, Config: []byte{0x12, 0x10}, Frames: [][]byte{{1, 2, 3}, {4}}, Samples: 2000, Priming: 1024})
	mustNot(f, err)
	for _, seed := range [][]byte{wav, flac, mp3, ogg, web, m4a, nil, []byte("RIFF"), []byte("OggS")} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		info := Detect(b)
		if info.Duration < 0 || math.IsNaN(info.Duration) || info.SampleRate < 0 || info.Channels < 0 {
			t.Fatalf("%+v", info)
		}
		DecodeWAV(b)
		DecodeFLAC(b)
		ReadMP3(b)
		ReadOgg(b)
		ReadWebM(b)
		ReadM4A(b)
	})
}

func fill(rng *rand.Rand, b []byte) {
	for i := range b {
		b[i] = byte(rng.IntN(256))
	}
}

func mustNot(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
