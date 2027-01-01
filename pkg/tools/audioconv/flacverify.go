package audioconv

import (
	"bytes"
	"crypto/md5" //nolint:gosec // see flac.go
	"errors"
	"fmt"
)

// FLACInfo is what the STREAMINFO block of a FLAC file says.
type FLACInfo struct {
	MinBlock, MaxBlock int
	MinFrame, MaxFrame int
	Rate, Channels     int
	Bits               int
	Total              int64
	MD5                [16]byte
	// Frames is how many frames the file has.
	Frames int
}

type bitReader struct {
	b   []byte
	pos int // in bits
	err error
}

func (r *bitReader) get(n int) uint64 {
	var v uint64
	for range n {
		if r.pos>>3 >= len(r.b) {
			r.err = errors.New("unexpected end of data")
			return 0
		}
		v = v<<1 | uint64(r.b[r.pos>>3]>>(7-uint(r.pos&7))&1)
		r.pos++
	}
	return v
}

func (r *bitReader) signed(n int) int64 {
	v := r.get(n)
	if n > 0 && v>>(uint(n)-1)&1 == 1 {
		return int64(v) - int64(1)<<uint(n)
	}
	return int64(v)
}

// DecodeFLAC decodes the FLAC files this package writes (constant, verbatim
// and fixed-predictor subframes), checking every frame header and frame with
// their CRCs and the audio with the MD5 of the STREAMINFO block. It is the
// verifier the tests and the end-to-end checks use.
func DecodeFLAC(b []byte) (*FLACInfo, *PCM, error) {
	if len(b) < 8 || string(b[:4]) != "fLaC" {
		return nil, nil, errors.New("not a FLAC file")
	}
	pos := 4
	var info FLACInfo
	haveInfo := false
	for {
		if pos+4 > len(b) {
			return nil, nil, errors.New("truncated metadata")
		}
		last, kind := b[pos]&0x80 != 0, b[pos]&0x7f
		size := int(b[pos+1])<<16 | int(b[pos+2])<<8 | int(b[pos+3])
		body := b[pos+4:]
		if size > len(body) {
			return nil, nil, errors.New("truncated metadata block")
		}
		if kind == 0 {
			if size != 34 {
				return nil, nil, errors.New("STREAMINFO has the wrong size")
			}
			r := &bitReader{b: body[:34]}
			info.MinBlock, info.MaxBlock = int(r.get(16)), int(r.get(16))
			info.MinFrame, info.MaxFrame = int(r.get(24)), int(r.get(24))
			info.Rate, info.Channels = int(r.get(20)), int(r.get(3))+1
			info.Bits, info.Total = int(r.get(5))+1, int64(r.get(36))
			copy(info.MD5[:], body[18:34])
			haveInfo = true
		}
		pos += 4 + size
		if last {
			break
		}
	}
	if !haveInfo {
		return nil, nil, errors.New("no STREAMINFO block")
	}
	pcm := &PCM{Rate: info.Rate, Bits: info.Bits, Ints: make([][]int32, info.Channels), Channels: make([][]float32, info.Channels)}
	if info.MinBlock != info.MaxBlock || info.MaxBlock < 16 {
		return nil, nil, errors.New("STREAMINFO does not describe a fixed block size")
	}
	expect := 0
	minFrame, maxFrame := 0, 0
	for pos < len(b) {
		used, samples, err := decodeFLACFrame(b[pos:], &info, expect)
		if err != nil {
			return nil, nil, fmt.Errorf("frame %d: %w", expect, err)
		}
		block := len(samples[0])
		if block > info.MaxBlock || (pos+used < len(b) && block != info.MaxBlock) {
			return nil, nil, fmt.Errorf("frame %d holds %d samples, STREAMINFO says blocks of %d", expect, block, info.MaxBlock)
		}
		if minFrame == 0 || used < minFrame {
			minFrame = used
		}
		maxFrame = max(maxFrame, used)
		for c := range samples {
			pcm.Ints[c] = append(pcm.Ints[c], samples[c]...)
		}
		pos += used
		expect++
	}
	if expect == 0 {
		return nil, nil, errors.New("the file has no frames")
	}
	if minFrame != info.MinFrame || maxFrame != info.MaxFrame {
		return nil, nil, fmt.Errorf("the frames have %d to %d bytes, STREAMINFO says %d to %d", minFrame, maxFrame, info.MinFrame, info.MaxFrame)
	}
	info.Frames = expect
	if int64(len(pcm.Ints[0])) != info.Total {
		return nil, nil, fmt.Errorf("the frames hold %d samples, STREAMINFO says %d", len(pcm.Ints[0]), info.Total)
	}
	scale := float64(int64(1) << (info.Bits - 1))
	sum := md5.New() //nolint:gosec // see flac.go
	width := (info.Bits + 7) / 8
	for i := range pcm.Ints[0] {
		for c := range pcm.Ints {
			v := uint32(pcm.Ints[c][i])
			for k := range width {
				sum.Write([]byte{byte(v >> (8 * k))})
			}
		}
	}
	if !bytes.Equal(sum.Sum(nil), info.MD5[:]) {
		return nil, nil, errors.New("the MD5 of the audio does not match STREAMINFO")
	}
	for c := range pcm.Ints {
		pcm.Channels[c] = make([]float32, len(pcm.Ints[c]))
		for i, v := range pcm.Ints[c] {
			pcm.Channels[c][i] = float32(float64(v) / scale)
		}
	}
	return &info, pcm, nil
}

func decodeFLACFrame(b []byte, info *FLACInfo, index int) (used int, out [][]int32, err error) {
	r := &bitReader{b: b}
	if r.get(14) != 0x3ffe {
		return 0, nil, errors.New("no frame sync code")
	}
	r.get(2) // reserved bit and blocking strategy
	sizeCode, rateCode := int(r.get(4)), int(r.get(4))
	assignment, sizeBits := int(r.get(4)), int(r.get(3))
	r.get(1)
	// The frame number, as a UTF-8 style number.
	first := int(r.get(8))
	count := 0
	for mask := 0x80; first&mask != 0 && count < 7; mask >>= 1 {
		count++
	}
	number := first
	if count > 0 {
		number = first & (0x7f >> uint(count))
		for range count - 1 {
			number = number<<6 | int(r.get(8))&0x3f
		}
	}
	if number != index {
		return 0, nil, fmt.Errorf("frame number %d, want %d", number, index)
	}
	size := 0
	switch {
	case sizeCode >= 8:
		size = 256 << uint(sizeCode-8)
	case sizeCode == 6:
		size = int(r.get(8)) + 1
	case sizeCode == 7:
		size = int(r.get(16)) + 1
	default:
		return 0, nil, errors.New("unsupported block size code")
	}
	if rateCode == 0 {
		// The sample rate is STREAMINFO's.
	} else if rateCode >= 12 {
		return 0, nil, errors.New("unsupported sample rate code")
	} else if want, ok := map[int]int{1: 88200, 2: 176400, 3: 192000, 4: 8000, 5: 16000, 6: 22050, 7: 24000, 8: 32000, 9: 44100, 10: 48000, 11: 96000}[rateCode]; !ok || want != info.Rate {
		return 0, nil, errors.New("the frame has another sample rate than STREAMINFO")
	}
	headerEnd := (r.pos + 7) / 8
	if r.err != nil || headerEnd >= len(b) {
		return 0, nil, errors.New("truncated frame header")
	}
	if crc8(b[:headerEnd]) != b[headerEnd] {
		return 0, nil, errors.New("frame header CRC-8 mismatch")
	}
	r.pos = (headerEnd + 1) * 8
	bps := info.Bits
	if want := map[int]int{4: 16, 6: 24}[sizeBits]; want != bps {
		return 0, nil, errors.New("unsupported sample size code")
	}
	channels := info.Channels
	if assignment >= 8 {
		if info.Channels != 2 || assignment > 10 {
			return 0, nil, errors.New("the channel assignment does not match STREAMINFO")
		}
		channels = 2
	} else if assignment+1 != info.Channels {
		return 0, nil, errors.New("the channel assignment does not match STREAMINFO")
	}
	sub := make([][]int32, channels)
	for c := range channels {
		width := bps
		if (assignment == 8 && c == 1) || (assignment == 9 && c == 0) || (assignment == 10 && c == 1) {
			width++
		}
		sub[c], err = decodeFLACSubframe(r, size, width)
		if err != nil {
			return 0, nil, fmt.Errorf("channel %d: %w", c, err)
		}
	}
	r.pos = (r.pos + 7) &^ 7
	end := r.pos / 8
	if r.err != nil || end+2 > len(b) {
		return 0, nil, errors.New("truncated frame")
	}
	if crc16(b[:end]) != uint16(b[end])<<8|uint16(b[end+1]) {
		return 0, nil, errors.New("frame CRC-16 mismatch")
	}
	switch assignment {
	case 8: // left/side
		for i := range size {
			sub[1][i] = sub[0][i] - sub[1][i]
		}
	case 9: // side/right
		for i := range size {
			sub[0][i] += sub[1][i]
		}
	case 10: // mid/side
		for i := range size {
			mid, side := int64(sub[0][i])<<1|int64(sub[1][i])&1, int64(sub[1][i])
			sub[0][i], sub[1][i] = int32((mid+side)>>1), int32((mid-side)>>1)
		}
	}
	return end + 2, sub, nil
}

func decodeFLACSubframe(r *bitReader, size, bps int) ([]int32, error) {
	if r.get(1) != 0 {
		return nil, errors.New("bad subframe padding bit")
	}
	kind := int(r.get(6))
	if r.get(1) != 0 {
		return nil, errors.New("wasted bits are not supported")
	}
	x := make([]int32, size)
	switch {
	case kind == 0:
		v := int32(r.signed(bps))
		for i := range x {
			x[i] = v
		}
	case kind == 1:
		for i := range x {
			x[i] = int32(r.signed(bps))
		}
	case kind >= 8 && kind <= 12:
		order := kind - 8
		for i := range order {
			x[i] = int32(r.signed(bps))
		}
		method := int(r.get(2))
		if method > 1 {
			return nil, errors.New("unsupported residual coding method")
		}
		partOrder := int(r.get(4))
		parts := 1 << partOrder
		if size%parts != 0 || size>>partOrder < order {
			return nil, errors.New("bad partition order")
		}
		paramBits := 4 + method
		pos := order
		for p := range parts {
			k := int(r.get(paramBits))
			if k == 1<<paramBits-1 {
				return nil, errors.New("escaped Rice partitions are not supported")
			}
			count := size >> partOrder
			if p == 0 {
				count -= order
			}
			for range count {
				q := 0
				for r.err == nil && r.get(1) == 0 {
					q++
				}
				u := uint64(q)<<uint(k) | r.get(k)
				e := int64(u >> 1)
				if u&1 == 1 {
					e = -e - 1
				}
				v := e
				switch order {
				case 1:
					v += int64(x[pos-1])
				case 2:
					v += 2*int64(x[pos-1]) - int64(x[pos-2])
				case 3:
					v += 3*int64(x[pos-1]) - 3*int64(x[pos-2]) + int64(x[pos-3])
				case 4:
					v += 4*int64(x[pos-1]) - 6*int64(x[pos-2]) + 4*int64(x[pos-3]) - int64(x[pos-4])
				}
				x[pos] = int32(v)
				pos++
			}
		}
	default:
		return nil, fmt.Errorf("unsupported subframe type %d", kind)
	}
	return x, r.err
}
