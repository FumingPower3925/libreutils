package audioconv

import (
	"errors"
	"fmt"
)

// MP3Frame is one frame of an MP3 file.
type MP3Frame struct {
	Offset, Size        int
	Kbps, Rate, Channel int
	Padding             int
}

// MP3Info is what ReadMP3 found in an MP3 file written by EncodeMP3.
type MP3Info struct {
	Frames []MP3Frame
	// HasInfo says the first frame is an Info header and not audio.
	HasInfo bool
	// InfoFrames, InfoBytes, Delay and Padding are what the Info header says.
	InfoFrames, InfoBytes, Delay, Padding int
	// Samples is the length of the audio the file claims to hold: the frames
	// less the delay and the padding.
	Samples int
	// Spectra holds the quantised values of every granule of every audio frame,
	// granule after granule, channel after channel, with their signs.
	Spectra [][576]int32
}

var huffLookup = func() (l [34]map[uint32]uint16) {
	for t := range huffTables {
		h := &huffTables[t]
		if h.codes == nil {
			continue
		}
		l[t] = map[uint32]uint16{}
		for i, c := range h.codes {
			if h.lens[i] > 0 {
				l[t][uint32(h.lens[i])<<16|uint32(c)] = uint16(i) //nolint:gosec // i is below 256
			}
		}
	}
	return l
}()

type mp3Bits struct {
	b   []byte
	pos int
	end int
}

func (r *mp3Bits) bit() (int, error) {
	if r.pos >= r.end || r.pos>>3 >= len(r.b) {
		return 0, errors.New("main data ends early")
	}
	v := int(r.b[r.pos>>3]>>(7-uint(r.pos&7))) & 1
	r.pos++
	return v, nil
}

func (r *mp3Bits) bits(n int) (int, error) {
	v := 0
	for range n {
		b, err := r.bit()
		if err != nil {
			return 0, err
		}
		v = v<<1 | b
	}
	return v, nil
}

func (r *mp3Bits) huff(t int) (int, error) {
	code := uint32(0)
	for n := 1; n <= 19; n++ {
		b, err := r.bit()
		if err != nil {
			return 0, err
		}
		code = code<<1 | uint32(b) //nolint:gosec // b is 0 or 1
		if v, ok := huffLookup[t][uint32(n)<<16|code]; ok {
			return int(v), nil
		}
	}
	return 0, errors.New("no Huffman code matches")
}

// ReadMP3 walks an MP3 file frame by frame, checking every header and the
// arithmetic of the side information, and Huffman-decodes every granule with
// the standard's tables.
func ReadMP3(b []byte) (*MP3Info, error) {
	info := &MP3Info{}
	pos := 0
	if len(b) == 0 {
		return nil, errors.New("the file is empty")
	}
	var rateIdx int
	for pos < len(b) {
		h, ok := parseMP3Header(b, pos)
		if !ok || h.version != 0 {
			return nil, fmt.Errorf("offset %d: no MPEG-1 Layer III frame header", pos)
		}
		if b[pos+1]&1 != 1 {
			return nil, fmt.Errorf("offset %d: the frame has a CRC", pos)
		}
		if pos+h.size > len(b) {
			return nil, fmt.Errorf("offset %d: the frame is cut off", pos)
		}
		for i, r := range MP3SampleRates {
			if r == h.rate {
				rateIdx = i
			}
		}
		info.Frames = append(info.Frames, MP3Frame{pos, h.size, h.kbps, h.rate, h.channels, h.padding})
		frame := b[pos : pos+h.size]
		side := 32
		if h.channels == 1 {
			side = 17
		}
		if len(info.Frames) == 1 && len(frame) >= 4+side+4 && string(frame[4+side:4+side+4]) == "Info" {
			info.HasInfo = true
			if len(frame) < 4+side+4+4+4+4+100+4+36 {
				return nil, errors.New("the Info frame is too short for its tags")
			}
			o := 4 + side + 8
			info.InfoFrames = int(frame[o])<<24 | int(frame[o+1])<<16 | int(frame[o+2])<<8 | int(frame[o+3])
			info.InfoBytes = int(frame[o+4])<<24 | int(frame[o+5])<<16 | int(frame[o+6])<<8 | int(frame[o+7])
			tag := 4 + side + 4 + 4 + 4 + 4 + 100 + 4
			if string(frame[tag:tag+4]) != "LAME" {
				return nil, errors.New("no LAME tag")
			}
			if crc16ARC(frame[:tag+34]) != uint16(frame[tag+34])<<8|uint16(frame[tag+35]) {
				return nil, errors.New("the tag CRC does not match")
			}
			v := int(frame[tag+21])<<16 | int(frame[tag+22])<<8 | int(frame[tag+23])
			info.Delay, info.Padding = v>>12, v&0xfff
			if music := crc16ARC(b[pos+h.size:]); music != uint16(frame[tag+32])<<8|uint16(frame[tag+33]) {
				return nil, errors.New("the music CRC does not match")
			}
		} else {
			if err := readMP3Granules(frame, h, rateIdx, info); err != nil {
				return nil, fmt.Errorf("frame at %d: %w", pos, err)
			}
		}
		pos += h.size
	}
	audio := len(info.Frames)
	if info.HasInfo {
		audio--
		if info.InfoFrames != audio || info.InfoBytes != len(b) {
			return nil, fmt.Errorf("the Info header counts %d frames and %d bytes, the file has %d and %d", info.InfoFrames, info.InfoBytes, audio, len(b))
		}
		info.Samples = audio*mp3FrameSize - info.Delay - info.Padding
	}
	return info, nil
}

func readMP3Granules(frame []byte, h mp3FrameHeader, rateIdx int, info *MP3Info) error {
	side := 32
	if h.channels == 1 {
		side = 17
	}
	sr := &mp3Bits{b: frame, pos: 32, end: (4 + side) * 8}
	mainDataBegin, _ := sr.bits(9)
	if mainDataBegin != 0 {
		return errors.New("main_data_begin is not 0")
	}
	if h.channels == 1 {
		sr.bits(5) //nolint:errcheck // the bits exist: end is checked below
	} else {
		sr.bits(3) //nolint:errcheck // see above
	}
	scfsi, _ := sr.bits(4 * h.channels)
	if scfsi != 0 {
		return errors.New("scfsi is set")
	}
	main := &mp3Bits{b: frame, pos: (4 + side) * 8, end: len(frame) * 8}
	sfb := &sfbLong[rateIdx]
	for range 2 {
		for range h.channels {
			var f [8]int
			for i, n := range []int{12, 9, 8, 4, 1, 5, 5, 5} {
				f[i], _ = sr.bits(n)
			}
			part, big, window := f[0], f[1], f[4]
			if window != 0 {
				return errors.New("window switching is not used by this encoder")
			}
			if big > 288 {
				return errors.New("big_values is more than the 576 lines of a granule")
			}
			r0, _ := sr.bits(4)
			r1, _ := sr.bits(3)
			preflag, _ := sr.bits(1)
			scale, _ := sr.bits(1)
			c1t, _ := sr.bits(1)
			if preflag != 0 || scale != 0 || c1t > 1 {
				return errors.New("unexpected side information")
			}
			end := main.pos + part
			if end > len(frame)*8 {
				return errors.New("a granule is longer than the frame")
			}
			g := main
			g.end = end
			var spectrum [576]int32
			b1 := min(sfb[r0+1], big*2)
			b2 := min(sfb[min(r0+r1+2, 22)], big*2)
			bounds := [4]int{0, b1, b2, big * 2}
			tables := [3]int{f[5], f[6], f[7]}
			for region := range 3 {
				t := tables[region]
				for i := bounds[region]; i < bounds[region+1]; i += 2 {
					if t == 0 {
						continue
					}
					hh := &huffTables[t]
					if hh.codes == nil {
						return fmt.Errorf("table %d is not defined", t)
					}
					idx, err := g.huff(t)
					if err != nil {
						return err
					}
					x, y := idx/hh.xlen, idx%hh.xlen
					if hh.linbits > 0 {
						x, y = idx/16, idx%16
					}
					vals := [2]int{x, y}
					for k := range 2 {
						if hh.linbits > 0 && vals[k] == 15 {
							extra, err := g.bits(hh.linbits)
							if err != nil {
								return err
							}
							vals[k] += extra
						}
						if vals[k] != 0 {
							sign, err := g.bit()
							if err != nil {
								return err
							}
							if sign == 1 {
								vals[k] = -vals[k]
							}
						}
						spectrum[i+k] = int32(vals[k]) //nolint:gosec // at most 8206
					}
				}
			}
			for i := big * 2; i+4 <= 576 && g.pos < g.end; i += 4 {
				var idx int
				if c1t == 1 {
					v, err := g.bits(4)
					if err != nil {
						return err
					}
					idx = 15 - v
				} else {
					v, err := g.huff(32)
					if err != nil {
						return err
					}
					idx = v
				}
				for k := range 4 {
					if idx>>uint(k)&1 != 0 {
						sign, err := g.bit()
						if err != nil {
							return err
						}
						spectrum[i+k] = int32(1 - 2*sign) //nolint:gosec // -1 or 1
					}
				}
			}
			if g.pos != end {
				return fmt.Errorf("a granule has %d bits, its header says %d", g.pos-(end-part), part)
			}
			main.pos, main.end = end, len(frame)*8
			info.Spectra = append(info.Spectra, spectrum)
		}
	}
	return nil
}
