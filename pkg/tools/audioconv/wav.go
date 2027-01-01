package audioconv

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrWAVTooLarge is returned when the samples do not fit in a WAV file.
var ErrWAVTooLarge = errors.New("the audio is too long for a WAV file (4 GiB)")

var pcmGUID = [16]byte{1, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}

// EncodeWAV writes the audio as a RIFF/WAVE file of 16 or 24 bit integer
// PCM. Sixteen bit files carry a plain PCM format chunk; 24 bit files carry
// the extensible one that readers expect for wide samples.
func EncodeWAV(ch [][]float32, rate, bits int) ([]byte, error) {
	n, err := frames(ch)
	if err != nil {
		return nil, err
	}
	if len(ch) > MaxChannels {
		return nil, ErrBadChannels
	}
	if rate < MinSampleRate || rate > MaxSampleRate {
		return nil, ErrBadRate
	}
	if bits != 16 && bits != 24 {
		return nil, errors.New("the bit depth must be 16 or 24")
	}
	width := bits / 8
	align := width * len(ch)
	dataLen := int64(n) * int64(align)
	fmtLen := 16
	if bits == 24 {
		fmtLen = 40
	}
	total := 4 + 8 + int64(fmtLen) + 8 + dataLen + dataLen%2
	if total > 0xffffff00 {
		return nil, ErrWAVTooLarge
	}
	out := make([]byte, 0, total+8)
	le := binary.LittleEndian
	out = append(out, "RIFF"...)
	out = le.AppendUint32(out, uint32(total))
	out = append(out, "WAVEfmt "...)
	out = le.AppendUint32(out, uint32(fmtLen))
	if bits == 24 {
		out = le.AppendUint16(out, 0xfffe)
	} else {
		out = le.AppendUint16(out, 1)
	}
	out = le.AppendUint16(out, uint16(len(ch)))
	out = le.AppendUint32(out, uint32(rate))
	out = le.AppendUint32(out, uint32(rate*align))
	out = le.AppendUint16(out, uint16(align))
	out = le.AppendUint16(out, uint16(bits))
	if bits == 24 {
		mask := uint32(4) // front centre
		if len(ch) == 2 {
			mask = 3 // front left and right
		}
		out = le.AppendUint16(out, 22)
		out = le.AppendUint16(out, uint16(bits))
		out = le.AppendUint32(out, mask)
		out = append(out, pcmGUID[:]...)
	}
	out = append(out, "data"...)
	out = le.AppendUint32(out, uint32(dataLen))
	for i := range n {
		for _, c := range ch {
			q := Quantize(c[i], bits)
			for b := range width {
				out = append(out, byte(q>>(8*b)))
			}
		}
	}
	if dataLen%2 == 1 {
		out = append(out, 0)
	}
	return out, nil
}

// PCM is decoded audio with the rate it was made for.
type PCM struct {
	Rate     int
	Channels [][]float32
	// Ints holds the samples as the integers a file stored, per channel, for
	// tests that need to compare without a rounding error in between.
	Ints [][]int32
	Bits int
}

// DecodeWAV reads integer PCM WAV files of 8 to 32 bits. It exists to hold
// the encoder to its own output and to read test files.
func DecodeWAV(b []byte) (*PCM, error) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, errors.New("not a WAVE file")
	}
	le := binary.LittleEndian
	var channels, bits, rate, tag int
	var data []byte
	found := false
	for pos := 12; pos+8 <= len(b); {
		id, size := string(b[pos:pos+4]), int(le.Uint32(b[pos+4:]))
		body := b[pos+8:]
		if size > len(body) {
			size = len(body)
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, errors.New("short fmt chunk")
			}
			tag = int(le.Uint16(body))
			channels = int(le.Uint16(body[2:]))
			rate = int(le.Uint32(body[4:]))
			bits = int(le.Uint16(body[14:]))
			if tag == 0xfffe && size >= 26 {
				tag = int(le.Uint16(body[24:]))
			}
		case "data":
			data, found = body[:size], true
		}
		if found {
			break
		}
		pos += 8 + size + size%2
	}
	if !found || channels == 0 || tag != 1 || bits%8 != 0 || bits < 8 || bits > 32 {
		return nil, fmt.Errorf("unsupported WAVE file (format %d, %d bits)", tag, bits)
	}
	width := bits / 8
	n := len(data) / (width * channels)
	p := &PCM{Rate: rate, Bits: bits, Channels: make([][]float32, channels), Ints: make([][]int32, channels)}
	for c := range channels {
		p.Channels[c], p.Ints[c] = make([]float32, n), make([]int32, n)
	}
	scale := float64(int64(1) << (bits - 1))
	for i := range n {
		for c := range channels {
			o := (i*channels + c) * width
			var v int32
			switch width {
			case 1:
				v = int32(data[o]) - 128
			default:
				var u uint32
				for k := range width {
					u |= uint32(data[o+k]) << (8 * k)
				}
				v = int32(u<<(32-bits)) >> (32 - bits)
			}
			p.Ints[c][i] = v
			p.Channels[c][i] = float32(float64(v) / scale)
		}
	}
	return p, nil
}
