package audioconv

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// AACStream is a run of raw AAC frames (no ADTS headers), as the browser's
// AudioEncoder makes them, ready to be put in an MP4 file.
type AACStream struct {
	SampleRate int
	Channels   int
	// Config is the AudioSpecificConfig the encoder reports.
	Config []byte
	Frames [][]byte
	// Samples is the length of the real audio; Priming is how many samples
	// the encoder put in front of it, which the edit list cuts off again.
	Samples int
	Priming int
}

// AACFrameSamples is the number of samples in an AAC frame.
const AACFrameSamples = 1024

// ErrAAC is returned for an AAC stream that cannot be written.
var ErrAAC = errors.New("the AAC stream is incomplete")

func box(kind string, body ...[]byte) []byte {
	size := 8
	for _, p := range body {
		size += len(p)
	}
	out := binary.BigEndian.AppendUint32(nil, uint32(size)) //nolint:gosec // sizes are checked by the caller
	out = append(out, kind...)
	for _, p := range body {
		out = append(out, p...)
	}
	return out
}

func u32(v ...uint32) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

func u16(v ...uint16) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint16(b, x)
	}
	return b
}

// mp4Descriptor writes an MPEG-4 descriptor with its expandable length.
func mp4Descriptor(tag byte, body ...[]byte) []byte {
	size := 0
	for _, p := range body {
		size += len(p)
	}
	out := []byte{tag}
	var groups []byte
	for {
		groups = append([]byte{byte(size & 0x7f)}, groups...)
		size >>= 7
		if size == 0 {
			break
		}
	}
	for i := range len(groups) - 1 {
		groups[i] |= 0x80
	}
	out = append(out, groups...)
	for _, p := range body {
		out = append(out, p...)
	}
	return out
}

var identityMatrix = u32(0x00010000, 0, 0, 0, 0x00010000, 0, 0, 0, 0x40000000)

// MuxM4A writes the frames as an M4A file: an ftyp box, the moov box with the
// sample tables and an edit list that cuts the priming samples off, and the mdat
// box. The moov box comes first so that playback can start before the
// download ends.
func MuxM4A(s AACStream) ([]byte, error) {
	if s.SampleRate < MinSampleRate || s.SampleRate > MaxSampleRate || s.Channels < 1 || s.Channels > 2 || len(s.Frames) == 0 ||
		len(s.Config) < 2 || s.Samples <= 0 || s.Priming < 0 {
		return nil, ErrAAC
	}
	total := 0
	for _, f := range s.Frames {
		if len(f) == 0 {
			return nil, ErrAAC
		}
		total += len(f)
	}
	mediaDuration := uint32(len(s.Frames) * AACFrameSamples) //nolint:gosec // bounded by the file size
	ftyp := box("ftyp", []byte("M4A "), u32(0), []byte("M4A mp42isom"))

	build := func(offset uint32) []byte {
		rate := uint32(s.SampleRate)                                                                                                                         //nolint:gosec // validated above
		mvhd := box("mvhd", u32(0, 0, 0, rate, uint32(s.Samples)), u32(0x00010000), u16(0x0100), make([]byte, 10), identityMatrix, make([]byte, 24), u32(2)) //nolint:gosec // see above
		tkhd := box("tkhd", u32(3, 0, 0, 1, 0, uint32(s.Samples)), make([]byte, 8), u16(0, 0, 0x0100, 0), identityMatrix, u32(0, 0))                         //nolint:gosec // see above
		elst := box("elst", u32(0, 1, uint32(s.Samples), uint32(s.Priming), 0x00010000))                                                                     //nolint:gosec // see above
		edts := box("edts", elst)
		mdhd := box("mdhd", u32(0, 0, 0, rate, mediaDuration), u16(0x55c4, 0))
		hdlr := box("hdlr", u32(0, 0), []byte("soun"), make([]byte, 12), []byte("SoundHandler\x00"))
		smhd := box("smhd", u32(0, 0))
		dinf := box("dinf", box("dref", u32(0, 1), box("url ", u32(1))))
		esds := box("esds", u32(0), mp4Descriptor(3, u16(1), []byte{0},
			mp4Descriptor(4, []byte{0x40, 0x15}, []byte{0, 0, 0}, u32(0, 0), mp4Descriptor(5, s.Config)),
			mp4Descriptor(6, []byte{2})))
		mp4a := box("mp4a", make([]byte, 6), u16(1), u16(0, 0), u32(0), u16(uint16(s.Channels), 16, 0, 0), u32(min(rate, 65535)<<16), esds)
		stsd := box("stsd", u32(0, 1), mp4a)
		stts := box("stts", u32(0, 1, uint32(len(s.Frames)), AACFrameSamples)) //nolint:gosec // bounded by the file size
		stsc := box("stsc", u32(0, 1, 1, uint32(len(s.Frames)), 1))            //nolint:gosec // see above
		sizes := u32(0, 0, uint32(len(s.Frames)))                              //nolint:gosec // see above
		for _, f := range s.Frames {
			sizes = binary.BigEndian.AppendUint32(sizes, uint32(len(f))) //nolint:gosec // see above
		}
		stsz := box("stsz", sizes)
		stco := box("stco", u32(0, 1, offset))
		stbl := box("stbl", stsd, stts, stsc, stsz, stco)
		minf := box("minf", smhd, dinf, stbl)
		mdia := box("mdia", mdhd, hdlr, minf)
		trak := box("trak", tkhd, edts, mdia)
		return box("moov", mvhd, trak)
	}
	moov := build(0)
	offset := len(ftyp) + len(moov) + 8
	if uint64(offset)+uint64(total) > 0xffffffff {
		return nil, errors.New("the audio is too long for an M4A file (4 GiB)")
	}
	moov = build(uint32(offset))
	out := append(append([]byte(nil), ftyp...), moov...)
	out = binary.BigEndian.AppendUint32(out, uint32(8+total)) //nolint:gosec // checked above
	out = append(out, "mdat"...)
	for _, f := range s.Frames {
		out = append(out, f...)
	}
	return out, nil
}

// M4AInfo is what ReadM4A found in an M4A file.
type M4AInfo struct {
	SampleRate, Channels int
	Frames               [][]byte
	Config               []byte
	Samples, Priming     int
	MoovFirst            bool
}

// ReadM4A parses the files MuxM4A writes, following the sample tables the
// way a player does: stts and stsz give the frames, stco says where they are.
func ReadM4A(b []byte) (*M4AInfo, error) {
	r := &reader{b: b}
	top := mp4Children(r, 0, len(b))
	if len(top) != 3 || top[0].kind != "ftyp" || top[1].kind != "moov" || top[2].kind != "mdat" || top[2].end != len(b) {
		return nil, errors.New("the boxes are not ftyp, moov and mdat")
	}
	path := func(from mp4Box, kinds ...string) (mp4Box, error) {
		for _, kind := range kinds {
			next, ok := mp4Find(mp4Children(r, from.start, from.end), kind)
			if !ok {
				return from, fmt.Errorf("no %s box", kind)
			}
			from = next
		}
		return from, nil
	}
	info := &M4AInfo{MoovFirst: true}
	stbl, err := path(top[1], "trak", "mdia", "minf", "stbl")
	if err != nil {
		return nil, err
	}
	table := func(kind string) (mp4Box, error) { return path(stbl, kind) }
	stsd, err := table("stsd")
	if err != nil {
		return nil, err
	}
	entry := stsd.start + 8
	if r.str(entry+4, 4) != "mp4a" {
		return nil, errors.New("the sample entry is not mp4a")
	}
	info.Channels, info.SampleRate = r.u16be(entry+24), int(r.u32be(entry+32)/65536)
	// The sample entry holds 16 bits of the rate; the media header has all of it.
	if mdhd, err := path(top[1], "trak", "mdia", "mdhd"); err == nil {
		if scale := int(r.u32be(mdhd.start + 12)); scale > 0 {
			info.SampleRate = scale
		}
	}
	if esds, err := path(mp4Box{"", entry + 36, stsd.end}, "esds"); err == nil {
		// version and flags, ES_Descriptor (3), DecoderConfig (4), DecoderSpecificInfo (5)
		pos := esds.start + 4
		length := 0
		for _, tag := range []int{3, 4, 5} {
			if r.at(pos) != tag {
				return nil, fmt.Errorf("esds has no descriptor %d", tag)
			}
			pos++
			length = 0
			for r.at(pos)&0x80 != 0 {
				length = length<<7 | r.at(pos)&0x7f
				pos++
			}
			length = length<<7 | r.at(pos)
			pos++
			switch tag {
			case 3:
				pos += 3 // ES_ID and flags
			case 4:
				pos += 13
			}
		}
		if pos+length > esds.end {
			return nil, errors.New("truncated esds")
		}
		info.Config = b[pos : pos+length]
	}
	stsz, err := table("stsz")
	if err != nil {
		return nil, err
	}
	stco, err := table("stco")
	if err != nil {
		return nil, err
	}
	stts, err := table("stts")
	if err != nil {
		return nil, err
	}
	count := int(r.u32be(stsz.start + 8))
	if int(r.u32be(stts.start+4)) != 1 || int(r.u32be(stts.start+8)) != count || r.u32be(stts.start+12) != AACFrameSamples {
		return nil, errors.New("stts does not give every frame 1024 samples")
	}
	if int(r.u32be(stco.start+4)) != 1 {
		return nil, errors.New("more than one chunk")
	}
	pos := int(r.u32be(stco.start + 8))
	for i := range count {
		size := int(r.u32be(stsz.start + 12 + 4*i))
		if size == 0 || pos+size > top[2].end || pos < top[2].start {
			return nil, fmt.Errorf("frame %d lies outside of mdat", i)
		}
		info.Frames = append(info.Frames, b[pos:pos+size])
		pos += size
	}
	if pos != top[2].end {
		return nil, errors.New("mdat holds more than the frames")
	}
	elst, err := path(top[1], "trak", "edts", "elst")
	if err != nil {
		return nil, err
	}
	info.Samples, info.Priming = int(r.u32be(elst.start+8)), int(r.u32be(elst.start+12))
	if r.bad {
		return nil, errors.New("truncated boxes")
	}
	return info, nil
}
