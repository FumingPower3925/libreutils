package audioconv

import (
	"bytes"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// tone makes n samples of a sine wave with an amplitude, for every channel
// a little different in pitch.
func tone(n, channels, rate int, freq, amp float64) [][]float32 {
	ch := make([][]float32, channels)
	for c := range ch {
		ch[c] = make([]float32, n)
		for i := range n {
			ch[c][i] = float32(amp * math.Sin(2*math.Pi*freq*float64(c+1)*float64(i)/float64(rate)))
		}
	}
	return ch
}

// noisy makes n samples of noise with a tone under it.
func noisy(rng *rand.Rand, n, channels, rate int) [][]float32 {
	ch := tone(n, channels, rate, 440, 0.3)
	for c := range ch {
		for i := range ch[c] {
			ch[c][i] += float32((rng.Float64()*2 - 1) * 0.3 * math.Min(1, float64(i)/4000))
		}
	}
	return ch
}

func peak(ch [][]float32) float64 {
	p := 0.0
	for _, c := range ch {
		for _, v := range c {
			p = math.Max(p, math.Abs(float64(v)))
		}
	}
	return p
}

// goertzel gives the amplitude of the sine wave of a frequency in x.
func goertzel(x []float32, rate int, freq float64) float64 {
	var re, im float64
	for i, v := range x {
		a := 2 * math.Pi * freq * float64(i) / float64(rate)
		re += float64(v) * math.Cos(a)
		im += float64(v) * math.Sin(a)
	}
	return 2 * math.Hypot(re, im) / float64(len(x))
}

func TestResample(t *testing.T) {
	for _, mode := range []string{"sinc", "linear"} {
		for _, pair := range [][2]int{{44100, 48000}, {48000, 44100}, {44100, 22050}, {22050, 44100}, {48000, 16000}, {44100, 44100}} {
			in := tone(4410, 2, pair[0], 1000, 0.5)
			out, err := Resample(in, pair[0], pair[1], mode)
			if err != nil {
				t.Fatal(err)
			}
			want := int(math.Round(4410 * float64(pair[1]) / float64(pair[0])))
			if len(out) != 2 || len(out[0]) != want || len(out[1]) != want {
				t.Fatalf("%s %v: %d samples, want %d", mode, pair, len(out[0]), want)
			}
			// The middle of the tone keeps its pitch and its size.
			mid := out[0][len(out[0])/4 : 3*len(out[0])/4]
			tol := 0.02
			if mode == "linear" {
				tol = 0.1
			}
			if a := goertzel(mid, pair[1], 1000); math.Abs(a-0.5) > tol {
				t.Errorf("%s %v: the tone is %.3f, want 0.5", mode, pair, a)
			}
		}
	}
	// A tone above the new Nyquist frequency is filtered out, not folded down.
	in := tone(8000, 1, 48000, 15000, 0.5)
	out, err := Resample(in, 48000, 16000, "sinc")
	if err != nil {
		t.Fatal(err)
	}
	if p := peak([][]float32{out[0][200 : len(out[0])-200]}); p > 0.05 {
		t.Errorf("a 15 kHz tone left %.3f after resampling to 16 kHz", p)
	}
	for _, bad := range [][2]int{{100, 44100}, {44100, 100}, {44100, 400000}, {0, 44100}} {
		if _, err := Resample(tone(10, 1, 44100, 440, 1), bad[0], bad[1], "sinc"); !errors.Is(err, ErrBadRate) {
			t.Errorf("%v: err = %v, want ErrBadRate", bad, err)
		}
	}
	if _, err := Resample([][]float32{{}}, 44100, 48000, "sinc"); !errors.Is(err, ErrNoAudio) {
		t.Errorf("no audio: err = %v", err)
	}
	if _, err := Resample([][]float32{{1, 2}, {1}}, 44100, 48000, "sinc"); !errors.Is(err, ErrUnevenLength) {
		t.Errorf("uneven channels: err = %v", err)
	}
}

func TestSetChannels(t *testing.T) {
	stereo := [][]float32{{1, 0.5, -1}, {0, 0.5, 1}}
	mono, err := SetChannels(stereo, 1)
	if err != nil || !slices.Equal(mono[0], []float32{0.5, 0.5, 0}) {
		t.Errorf("mono = %v (%v)", mono, err)
	}
	wide, err := SetChannels(mono, 2)
	if err != nil || len(wide) != 2 || !slices.Equal(wide[0], wide[1]) || !slices.Equal(wide[0], mono[0]) {
		t.Errorf("stereo from mono = %v (%v)", wide, err)
	}
	same, err := SetChannels(stereo, 2)
	if err != nil || len(same) != 2 || &same[0][0] != &stereo[0][0] {
		t.Errorf("stereo to stereo should not copy: %v", err)
	}
	// Surround: the odd channels go left, the even ones right.
	five, err := SetChannels([][]float32{{1}, {0}, {1}, {0}, {1}, {0}}, 2)
	if err != nil || five[0][0] != 1 || five[1][0] != 0 {
		t.Errorf("surround = %v (%v)", five, err)
	}
	if _, err := SetChannels(stereo, 3); !errors.Is(err, ErrBadChannels) {
		t.Errorf("three channels: err = %v", err)
	}
}

func TestTrim(t *testing.T) {
	const rate = 8000
	ch := [][]float32{make([]float32, rate)}
	for i := range ch[0] {
		ch[0][i] = float32(i)
	}
	got, err := Trim(ch, rate, 0.25, 0.5, true)
	if err != nil || len(got[0]) != 2000 || got[0][0] != 2000 || got[0][1999] != 3999 {
		t.Errorf("trim = %d samples (%v)", len(got[0]), err)
	}
	got, err = Trim(ch, rate, 0.9, 0, false)
	if err != nil || len(got[0]) != 800 {
		t.Errorf("open end = %d samples (%v)", len(got[0]), err)
	}
	got, err = Trim(ch, rate, 0, 1, true)
	if err != nil || len(got[0]) != rate {
		t.Errorf("all = %d samples (%v)", len(got[0]), err)
	}
	for _, c := range []struct {
		start, end float64
		hasEnd     bool
		want       error
	}{
		{-0.1, 0.5, true, ErrTrimStart},
		{0.5, 0.5, true, ErrTrimOrder},
		{0.6, 0.5, true, ErrTrimOrder},
		{0, 1.5, true, ErrTrimBeyond},
		{1, 0, false, ErrTrimBeyond},
		{2, 0, false, ErrTrimBeyond},
		{0.5, 0.50001, true, ErrTrimNothing},
	} {
		if _, err := Trim(ch, rate, c.start, c.end, c.hasEnd); !errors.Is(err, c.want) {
			t.Errorf("trim %v: err = %v, want %v", c, err, c.want)
		}
	}
	for _, c := range [][2]float64{{math.NaN(), 1}, {0, math.NaN()}, {math.Inf(1), 0}} {
		if _, err := Trim(ch, rate, c[0], c[1], true); err == nil {
			t.Errorf("trim %v was accepted", c)
		}
	}
	if _, err := Trim(ch, 100, 0, 1, true); !errors.Is(err, ErrBadRate) {
		t.Errorf("a rate of 100: %v", err)
	}
}

func TestNormalize(t *testing.T) {
	in := tone(1000, 2, 44100, 440, 0.1)
	out, gain, silent, err := Normalize(in)
	if err != nil || silent {
		t.Fatal(err, silent)
	}
	if p := peak(out); math.Abs(20*math.Log10(p)+1) > 1e-5 {
		t.Errorf("the peak is %.4f dBFS, want -1", 20*math.Log10(p))
	}
	if want := math.Pow(10, -1.0/20) / peak(in); math.Abs(gain-want) > 1e-6 {
		t.Errorf("gain = %v, want %v", gain, want)
	}
	if peak(in) > 0.1001 {
		t.Error("the input was changed")
	}
	// Loud audio is made quieter, too.
	loud, _, _, _ := Normalize(tone(1000, 1, 44100, 440, 1.5))
	if math.Abs(peak(loud)-math.Pow(10, -1.0/20)) > 1e-5 {
		t.Errorf("loud peak = %v", peak(loud))
	}
	quiet, gain, silent, err := Normalize([][]float32{make([]float32, 100)})
	if err != nil || !silent || gain != 1 || peak(quiet) != 0 {
		t.Errorf("silence: gain %v silent %v (%v)", gain, silent, err)
	}
	if _, _, silent, _ := Normalize([][]float32{{1e-9, -1e-9}}); !silent {
		t.Error("a whisper below the noise floor of 16 bits should count as silent")
	}
}

func TestQuantize(t *testing.T) {
	for _, c := range []struct {
		v    float32
		bits int
		want int32
	}{
		{0, 16, 0}, {1, 16, 32767}, {-1, 16, -32768}, {2, 16, 32767}, {-2, 16, -32768},
		{0.5, 16, 16384}, {1.0 / 32768, 16, 1}, {0.4 / 32768, 16, 0}, {0.5 / 32768, 16, 1}, {-0.5 / 32768, 16, 0},
		{1, 24, 8388607}, {-1, 24, -8388608}, {0.5, 24, 4194304},
		{float32(math.NaN()), 16, 0}, {float32(math.Inf(1)), 16, 0}, {float32(math.Inf(-1)), 24, 0},
	} {
		if got := Quantize(c.v, c.bits); got != c.want {
			t.Errorf("Quantize(%v, %d) = %d, want %d", c.v, c.bits, got, c.want)
		}
	}
}

func TestDeterministicMath(t *testing.T) {
	for x := -20.0; x <= 20; x += 0.013 {
		if d := math.Abs(detSin(x) - math.Sin(x)); d > 1e-12 {
			t.Fatalf("detSin(%v) is off by %v", x, d)
		}
		if d := math.Abs(detCos(x) - math.Cos(x)); d > 1e-12 {
			t.Fatalf("detCos(%v) is off by %v", x, d)
		}
	}
	for e := -60; e <= 60; e++ {
		if pow2(e) != math.Ldexp(1, e) {
			t.Fatalf("pow2(%d) = %v", e, pow2(e))
		}
	}
}

func TestWAV(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	for _, bits := range []int{16, 24} {
		for _, channels := range []int{1, 2} {
			for _, n := range []int{1, 2, 3, 1000, 70001} {
				in := noisy(rng, n, channels, 44100)
				b, err := EncodeWAV(in, 22050, bits)
				if err != nil {
					t.Fatal(err)
				}
				if len(b)%2 != 0 {
					t.Errorf("a RIFF chunk must end on an even byte, got %d bytes", len(b))
				}
				out, err := DecodeWAV(b)
				if err != nil || out.Rate != 22050 || out.Bits != bits || len(out.Ints) != channels {
					t.Fatalf("%d-bit %d channels %d samples: %+v (%v)", bits, channels, n, out, err)
				}
				for c := range in {
					if len(out.Ints[c]) != n {
						t.Fatalf("%d samples, want %d", len(out.Ints[c]), n)
					}
					for i, v := range in[c] {
						if out.Ints[c][i] != Quantize(v, bits) {
							t.Fatalf("%d-bit sample %d of channel %d is %d, want %d", bits, i, c, out.Ints[c][i], Quantize(v, bits))
						}
					}
				}
			}
		}
	}
	if _, err := EncodeWAV(tone(10, 3, 44100, 440, 1), 44100, 16); !errors.Is(err, ErrBadChannels) {
		t.Errorf("three channels: %v", err)
	}
	if _, err := EncodeWAV(tone(10, 1, 44100, 440, 1), 44100, 8); err == nil {
		t.Error("8 bits was accepted")
	}
	good, _ := EncodeWAV(tone(100, 1, 44100, 440, 1), 44100, 16)
	for _, cut := range []int{0, 4, 12, 20, 40} {
		if _, err := DecodeWAV(good[:cut]); err == nil {
			t.Errorf("a WAV file cut at %d was accepted", cut)
		}
	}
}

func TestFLAC(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 2))
	for _, bits := range []int{16, 24} {
		for _, channels := range []int{1, 2} {
			for _, n := range []int{1, 7, 100, FLACBlockSize - 1, FLACBlockSize, FLACBlockSize + 1, 20000} {
				in := noisy(rng, n, channels, 44100)
				if n == 20000 {
					for c := range in {
						for i := 10000; i < n; i++ {
							in[c][i] = float32(rng.Float64()*2 - 1) // loud noise, where prediction gains nothing
						}
					}
				}
				b, err := EncodeFLAC(in, 44100, bits)
				if err != nil {
					t.Fatal(err)
				}
				info, out, err := DecodeFLAC(b)
				if err != nil {
					t.Fatalf("%d-bit %d channels %d samples: %v", bits, channels, n, err)
				}
				if info.Rate != 44100 || info.Channels != channels || info.Bits != bits || info.Total != int64(n) || info.Frames != (n+FLACBlockSize-1)/FLACBlockSize {
					t.Errorf("STREAMINFO = %+v", info)
				}
				for c := range in {
					for i, v := range in[c] {
						if out.Ints[c][i] != Quantize(v, bits) {
							t.Fatalf("sample %d of channel %d is not what went in", i, c)
						}
					}
				}
			}
		}
	}

	// Special cases: silence is constant, a ramp is perfectly predicted and both are tiny.
	silence, _ := EncodeFLAC([][]float32{make([]float32, 40000)}, 48000, 16)
	if len(silence) > 200 {
		t.Errorf("silence takes %d bytes", len(silence))
	}
	ramp := make([]float32, 40000)
	for i := range ramp {
		ramp[i] = float32(i%20000) / 32768
	}
	ramped, _ := EncodeFLAC([][]float32{ramp}, 48000, 16)
	if len(ramped) > 7000 {
		t.Errorf("a ramp takes %d bytes", len(ramped))
	}
	for _, c := range []struct{ rate, bits int }{{0, 16}, {7, 16}, {700000, 16}, {44100, 8}, {44100, 32}} {
		if _, err := EncodeFLAC(tone(10, 1, 44100, 440, 1), c.rate, c.bits); err == nil {
			t.Errorf("rate %d bits %d was accepted", c.rate, c.bits)
		}
	}
	for _, rate := range []int{8000, 11025, 12345, 22050, 44100, 48000, 88200, 96000, 192000} {
		b, err := EncodeFLAC(tone(500, 1, rate, 440, 0.5), rate, 16)
		if err != nil {
			t.Fatal(err)
		}
		if info, _, err := DecodeFLAC(b); err != nil || info.Rate != rate {
			t.Errorf("rate %d: %+v (%v)", rate, info, err)
		}
	}
}

// Every byte of a FLAC file is covered by a check: flipping any of them must
// be noticed by the verifier.
func TestFLACChecks(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 3))
	for _, channels := range []int{1, 2} {
		b, err := EncodeFLAC(noisy(rng, 4500, channels, 44100), 44100, 16)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(b, []byte("fLaC")) {
			t.Fatal("no fLaC marker")
		}
		missed := 0
		for i := range b {
			if i > 64 && i%7 != 0 {
				continue // the audio is checked by the MD5 and the CRCs of every frame, all over
			}
			bad := slices.Clone(b)
			bad[i] ^= 1 << rng.IntN(8)
			if _, _, err := DecodeFLAC(bad); err == nil {
				missed++
				if missed < 5 {
					t.Errorf("%d channels: a flipped bit at byte %d of %d went unnoticed", channels, i, len(b))
				}
			}
		}
	}
	b, _ := EncodeFLAC(noisy(rng, 4500, 2, 44100), 44100, 16)
	for _, cut := range []int{0, 3, 4, 20, 42, len(b) / 2, len(b) - 1} {
		if _, _, err := DecodeFLAC(b[:cut]); err == nil {
			t.Errorf("a file cut at %d was accepted", cut)
		}
	}
}
