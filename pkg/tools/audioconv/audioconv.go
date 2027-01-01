// Package audioconv is the reference engine of the Audio Converter tool. It
// recognises audio containers by their first bytes, resamples, mixes,
// trims and normalises PCM, and writes WAV, FLAC and MP3 files and the Ogg,
// WebM and MP4 containers that carry Opus and AAC packets.
//
// It is plain Go with no dependencies, and every decision is written down
// once here so that the browser script (internal/tools/audio-converter/
// tool.js) can make the same ones: the tests run both on the same inputs and
// require the same bytes. To make that possible without a maths library in
// common, everything that is computed is built from additions,
// multiplications, divisions and square roots only, which IEEE 754 defines
// exactly; sines and cosines come from the series in detmath.go, never from
// math.Sin. A product that feeds an addition is wrapped in float64() so that
// a compiler may not fuse the two into one rounding.
//
// Audio is planar: one []float32 per channel, samples in the range -1 to 1.
package audioconv

import "errors"

// Limits of what the tool accepts, shared with the page.
const (
	// MaxChannels is how many channels a converter output may have.
	MaxChannels = 2
	// MinSampleRate and MaxSampleRate bound the sample rates the engines take.
	MinSampleRate = 8000
	MaxSampleRate = 192000
)

// Errors with texts the page shows as they are.
var (
	ErrNoAudio      = errors.New("the audio has no samples")
	ErrBadRate      = errors.New("the sample rate is not supported")
	ErrBadChannels  = errors.New("the audio must have one or two channels")
	ErrUnevenLength = errors.New("the channels have different lengths")
)

// frames returns the length of the channels, or an error when they differ or
// there is nothing.
func frames(ch [][]float32) (int, error) {
	if len(ch) == 0 {
		return 0, ErrBadChannels
	}
	n := len(ch[0])
	for _, c := range ch {
		if len(c) != n {
			return 0, ErrUnevenLength
		}
	}
	if n == 0 {
		return 0, ErrNoAudio
	}
	return n, nil
}
