package audioconv

import (
	"errors"
	"math"
)

// Resample modes.
const (
	// ResampleSinc is a Hann-windowed sinc filter that removes what would
	// alias when the rate goes down.
	ResampleSinc = "sinc"
	// ResampleLinear joins neighbouring samples with straight lines: fast,
	// with audible aliasing when the rate goes down.
	ResampleLinear = "linear"
)

// sincHalfWidth is how many zero crossings of the sinc filter lie on each side
// of its centre, at the output rate.
const sincHalfWidth = 16

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// resampledLength is how many samples a signal of n samples has after its
// rate goes from one value to another, rounded to the nearest whole sample.
func resampledLength(n, from, to int) int {
	return int((2*int64(n)*int64(to) + int64(from)) / (2 * int64(from)))
}

// Resample converts audio from one sample rate to another. Equal rates give
// the input back, unchanged.
func Resample(ch [][]float32, from, to int, mode string) ([][]float32, error) {
	n, err := frames(ch)
	if err != nil {
		return nil, err
	}
	if from < MinSampleRate || from > MaxSampleRate || to < MinSampleRate || to > MaxSampleRate {
		return nil, ErrBadRate
	}
	if from == to {
		return ch, nil
	}
	out := make([][]float32, len(ch))
	outLen := resampledLength(n, from, to)
	g := gcd(from, to)
	up, down := to/g, from/g // output sample m sits at input position m*down/up
	if mode == ResampleLinear {
		for c, x := range ch {
			y := make([]float32, outLen)
			for m := range y {
				pos := int64(m) * int64(down)
				i := int(pos / int64(up))
				frac := float64(pos%int64(up)) / float64(up)
				a := float64(x[i])
				b := a
				if i+1 < n {
					b = float64(x[i+1])
				}
				y[m] = float32(a + float64((b-a)*frac))
			}
			out[c] = y
		}
		return out, nil
	}

	// The cut-off is the lower of the two Nyquist frequencies.
	cutoff := 1.0
	if to < from {
		cutoff = float64(to) / float64(from)
	}
	half := int(math.Ceil(sincHalfWidth / cutoff))
	taps := 2 * half
	// Each output sample has the same filter as every up-th one before it, so
	// a filter is built once per phase, when first needed.
	filters := map[int][]float64{}
	filterFor := func(phase int) []float64 {
		if f, ok := filters[phase]; ok {
			return f
		}
		f := make([]float64, taps)
		frac := float64(phase) / float64(up) // position of the output sample after input sample i
		sum := 0.0
		for j := range taps {
			d := float64(j-half+1) - frac // distance of tap input sample from the output sample
			w := 0.0
			u := d * cutoff / sincHalfWidth
			if u > -1 && u < 1 {
				w = 0.5 + float64(0.5*detCos(math.Pi*u))
			}
			s := 1.0
			if d != 0 {
				s = detSin(math.Pi*d*cutoff) / (math.Pi * d * cutoff)
			}
			f[j] = float64(float64(cutoff*s) * w)
			sum += f[j]
		}
		for j := range f {
			f[j] /= sum
		}
		filters[phase] = f
		return f
	}
	for c, x := range ch {
		y := make([]float32, outLen)
		for m := range y {
			pos := int64(m) * int64(down)
			i := int(pos / int64(up))
			f := filterFor(int(pos % int64(up)))
			acc := 0.0
			for j := range taps {
				k := i + j - half + 1
				if k >= 0 && k < n {
					acc += float64(float64(x[k]) * f[j])
				}
			}
			y[m] = float32(acc)
		}
		out[c] = y
	}
	return out, nil
}

// SetChannels mixes audio to one channel (the mean of all of them) or to two.
// With more than two channels the second, fourth and so on go to the right
// and the others to the left, each side as a mean.
func SetChannels(ch [][]float32, want int) ([][]float32, error) {
	n, err := frames(ch)
	if err != nil {
		return nil, err
	}
	if want != 1 && want != 2 {
		return nil, ErrBadChannels
	}
	if len(ch) == want {
		return ch, nil
	}
	switch {
	case want == 1:
		y := make([]float32, n)
		for i := range y {
			sum := 0.0
			for _, c := range ch {
				sum += float64(c[i])
			}
			y[i] = float32(sum / float64(len(ch)))
		}
		return [][]float32{y}, nil
	case len(ch) == 1:
		return [][]float32{ch[0], append([]float32(nil), ch[0]...)}, nil
	}
	left, right := make([]float32, n), make([]float32, n)
	for i := range left {
		var l, r float64
		var nl, nr float64
		for k, c := range ch {
			if k%2 == 0 {
				l += float64(c[i])
				nl++
			} else {
				r += float64(c[i])
				nr++
			}
		}
		left[i], right[i] = float32(l/nl), float32(r/nr)
	}
	return [][]float32{left, right}, nil
}

// Trim errors.
var (
	ErrTrimStart    = errors.New("the trim start cannot be negative")
	ErrTrimOrder    = errors.New("the trim start must be before the trim end")
	ErrTrimBeyond   = errors.New("the trim range is outside the audio")
	ErrTrimNothing  = errors.New("the trim leaves no audio")
	errTrimNotANumb = errors.New("the trim start and end must be numbers")
)

// Trim keeps the part of the audio from start to end, in seconds. Without
// hasEnd it runs to the end. A range that is empty, backwards or outside the
// audio is refused rather than corrected.
func Trim(ch [][]float32, rate int, start, end float64, hasEnd bool) ([][]float32, error) {
	n, err := frames(ch)
	if err != nil {
		return nil, err
	}
	if rate < MinSampleRate || rate > MaxSampleRate {
		return nil, ErrBadRate
	}
	if math.IsNaN(start) || math.IsNaN(end) || math.IsInf(start, 0) || math.IsInf(end, 0) {
		return nil, errTrimNotANumb
	}
	if start < 0 {
		return nil, ErrTrimStart
	}
	if hasEnd && end <= start {
		return nil, ErrTrimOrder
	}
	s0 := math.Floor(start*float64(rate) + 0.5)
	s1 := float64(n)
	if hasEnd {
		s1 = math.Floor(end*float64(rate) + 0.5)
		if s1 > float64(n) {
			return nil, ErrTrimBeyond
		}
	}
	if s0 >= float64(n) {
		return nil, ErrTrimBeyond
	}
	if s1 <= s0 {
		return nil, ErrTrimNothing
	}
	a, b := int(s0), int(s1)
	out := make([][]float32, len(ch))
	for c := range ch {
		out[c] = ch[c][a:b]
	}
	return out, nil
}

// peakTarget is -1 dBFS as an amplitude: 10 to the power of -1/20.
const peakTarget = 0.8912509381337456

// silentPeak is the loudest sample below which audio counts as silent: about
// -140 dBFS, far under what any converter could restore.
const silentPeak = 1e-7

// Normalize scales the audio so that its loudest sample sits at -1 dBFS. It
// returns the gain applied; for silent audio it returns a gain of 1 and
// silent true, and leaves the audio alone.
func Normalize(ch [][]float32) (out [][]float32, gain float64, silent bool, err error) {
	if _, err = frames(ch); err != nil {
		return nil, 0, false, err
	}
	peak := 0.0
	for _, c := range ch {
		for _, v := range c {
			a := math.Abs(float64(v))
			if a > peak {
				peak = a
			}
		}
	}
	if peak < silentPeak {
		return ch, 1, true, nil
	}
	gain = peakTarget / peak
	out = make([][]float32, len(ch))
	for i, c := range ch {
		y := make([]float32, len(c))
		for j, v := range c {
			y[j] = float32(float64(v) * gain)
		}
		out[i] = y
	}
	return out, gain, false, nil
}

// Quantize turns a sample in -1..1 into an integer of the given width,
// rounding halves up and clipping what does not fit. A sample that is not a
// finite number (NaN or an infinity) becomes silence.
func Quantize(v float32, bits int) int32 {
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0
	}
	scale := float64(int64(1) << (bits - 1))
	q := math.Floor(float64(v)*scale + 0.5)
	if q > scale-1 {
		q = scale - 1
	}
	if q < -scale {
		q = -scale
	}
	return int32(q)
}
