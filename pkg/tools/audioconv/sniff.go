package audioconv

import (
	"encoding/binary"
	"math"
)

// Info is what the first bytes of an audio file say about it. Every field
// that cannot be read is zero.
type Info struct {
	// Format is the container: wav, mp3, ogg, flac, m4a, webm or mkv; empty
	// when the bytes are none of them.
	Format string `json:"format"`
	// Codec is what is inside: pcm, float, mp3, opus, vorbis, flac, aac...
	Codec      string  `json:"codec"`
	SampleRate int     `json:"sampleRate"`
	Channels   int     `json:"channels"`
	Bits       int     `json:"bits"`
	Duration   float64 `json:"duration"`
}

// reader reads numbers from bytes, answering 0 and remembering it when the
// bytes end. Detect never fails on short or damaged input; it gives less.
type reader struct {
	b   []byte
	bad bool
	// strict makes an element that claims more room than there is a fault;
	// without it the element is cut short, as players do.
	strict bool
}

func (r *reader) at(i int) int {
	if i < 0 || i >= len(r.b) {
		r.bad = true
		return 0
	}
	return int(r.b[i])
}

func (r *reader) u16be(i int) int { return r.at(i)<<8 | r.at(i+1) }
func (r *reader) u32be(i int) float64 {
	return float64(r.at(i))*16777216 + float64(r.at(i+1)<<16|r.at(i+2)<<8|r.at(i+3))
}
func (r *reader) u16le(i int) int { return r.at(i) | r.at(i+1)<<8 }
func (r *reader) u32le(i int) float64 {
	return float64(r.at(i+3))*16777216 + float64(r.at(i+2)<<16|r.at(i+1)<<8|r.at(i))
}

func (r *reader) str(i, n int) string {
	if i < 0 || i+n > len(r.b) {
		r.bad = true
		return ""
	}
	return string(r.b[i : i+n])
}

// Detect recognises an audio file by its magic bytes and reads what it can
// of the format, duration, sample rate and channels from its headers.
func Detect(b []byte) Info {
	r := &reader{b: b}
	switch {
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		return detectWAV(r)
	case len(b) >= 4 && string(b[:4]) == "fLaC":
		return detectFLAC(r)
	case len(b) >= 4 && string(b[:4]) == "OggS":
		return detectOgg(r)
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		return detectMP4(r)
	case len(b) >= 4 && b[0] == 0x1a && b[1] == 0x45 && b[2] == 0xdf && b[3] == 0xa3:
		return detectEBML(r)
	}
	return detectMP3(r)
}

func detectWAV(r *reader) Info {
	info := Info{Format: "wav"}
	tag, align := 0, 0
	dataLen := -1.0
	for pos := 12; pos+8 <= len(r.b); {
		id, size := r.str(pos, 4), r.u32le(pos+4)
		body := pos + 8
		switch id {
		case "fmt ":
			if size >= 16 {
				tag = r.u16le(body)
				info.Channels = r.u16le(body + 2)
				info.SampleRate = int(r.u32le(body + 4))
				align = r.u16le(body + 12)
				info.Bits = r.u16le(body + 14)
				if tag == 0xfffe && size >= 26 {
					tag = r.u16le(body + 24)
				}
			}
		case "data":
			dataLen = math.Min(size, float64(len(r.b)-body))
		}
		if dataLen >= 0 {
			break
		}
		pos = body + int(math.Min(size, float64(len(r.b)))) + int(size)%2
	}
	switch tag {
	case 1:
		info.Codec = "pcm"
	case 3:
		info.Codec = "float"
	}
	if dataLen >= 0 && align > 0 && info.SampleRate > 0 {
		info.Duration = math.Floor(dataLen/float64(align)) / float64(info.SampleRate)
	}
	if r.bad {
		return Info{Format: "wav"}
	}
	return info
}

func detectFLAC(r *reader) Info {
	info := Info{Format: "flac", Codec: "flac"}
	if len(r.b) >= 26 && r.b[4]&0x7f == 0 {
		info.SampleRate = r.at(18)<<12 | r.at(19)<<4 | r.at(20)>>4
		info.Channels = (r.at(20)>>1)&7 + 1
		info.Bits = (r.at(20)&1)<<4 | r.at(21)>>4 + 1
		total := float64(r.at(21)&15)*4294967296 + r.u32be(22)
		if info.SampleRate > 0 && total > 0 {
			info.Duration = total / float64(info.SampleRate)
		}
	}
	return info
}

// oggGranule returns the granule position of the last page, or -1.
func oggGranule(r *reader) float64 {
	for i := len(r.b) - 27; i >= 0 && i >= len(r.b)-65536; i-- {
		if r.b[i] == 'O' && r.b[i+1] == 'g' && r.b[i+2] == 'g' && r.b[i+3] == 'S' && r.b[i+4] == 0 {
			lo, hi := r.u32le(i+6), r.u32le(i+10)
			if lo == 4294967295 && hi == 4294967295 {
				return -1
			}
			return hi*4294967296 + lo
		}
	}
	return -1
}

func detectOgg(r *reader) Info {
	info := Info{Format: "ogg"}
	segments := r.at(26)
	start := 27 + segments
	if r.bad || start >= len(r.b) {
		return Info{Format: "ogg"}
	}
	packet := r.b[start:]
	granule := oggGranule(r)
	switch {
	case len(packet) >= 19 && string(packet[:8]) == "OpusHead":
		info.Codec = "opus"
		info.Channels = int(packet[9])
		info.SampleRate = 48000
		preSkip := float64(int(packet[10]) | int(packet[11])<<8)
		if granule >= preSkip {
			info.Duration = (granule - preSkip) / 48000
		}
	case len(packet) >= 16 && packet[0] == 1 && string(packet[1:7]) == "vorbis":
		info.Codec = "vorbis"
		info.Channels = int(packet[11])
		info.SampleRate = int(float64(packet[15])*16777216 + float64(int(packet[14])<<16|int(packet[13])<<8|int(packet[12])))
		if granule > 0 && info.SampleRate > 0 {
			info.Duration = granule / float64(info.SampleRate)
		}
	case len(packet) >= 5 && packet[0] == 0x7f && string(packet[1:5]) == "FLAC":
		info.Codec = "flac"
	case len(packet) >= 8 && string(packet[:8]) == "Speex   ":
		info.Codec = "speex"
	}
	return info
}

var (
	mp3Versions = [4]int{2, -1, 1, 0} // header bits to MPEG version: 2.5 as 2, reserved, 2 as 1, 1 as 0 (index into rates)
	mp3RateTab  = [3][3]int{{44100, 48000, 32000}, {22050, 24000, 16000}, {11025, 12000, 8000}}
	mp3KbpsV1   = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	mp3KbpsV2   = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
)

// mp3FrameHeader is a parsed Layer III frame header.
type mp3FrameHeader struct {
	version  int // 0 = MPEG-1, 1 = MPEG-2, 2 = MPEG-2.5
	rate     int
	kbps     int
	channels int
	padding  int
	size     int
	samples  int
}

// parseMP3Header reads the header at a position, or returns false.
func parseMP3Header(b []byte, i int) (mp3FrameHeader, bool) {
	var h mp3FrameHeader
	if i < 0 || i+4 > len(b) || b[i] != 0xff || b[i+1]&0xe0 != 0xe0 {
		return h, false
	}
	versionBits := int(b[i+1]>>3) & 3
	layerBits := int(b[i+1]>>1) & 3
	bitrateIdx, rateIdx := int(b[i+2]>>4), int(b[i+2]>>2)&3
	if versionBits == 1 || layerBits != 1 || bitrateIdx == 0 || bitrateIdx == 15 || rateIdx == 3 {
		return h, false
	}
	h.version = mp3Versions[versionBits]
	h.rate = mp3RateTab[h.version][rateIdx]
	if h.version == 0 {
		h.kbps = mp3KbpsV1[bitrateIdx]
		h.samples = 1152
	} else {
		h.kbps = mp3KbpsV2[bitrateIdx]
		h.samples = 576
	}
	h.channels = 2
	if b[i+3]>>6 == 3 {
		h.channels = 1
	}
	h.padding = int(b[i+2]>>1) & 1
	h.size = h.samples/8*h.kbps*1000/h.rate + h.padding
	return h, true
}

func detectMP3(r *reader) Info {
	b := r.b
	offset, limit := 0, 0
	if len(b) >= 10 && string(b[:3]) == "ID3" {
		size := int(b[6]&0x7f)<<21 | int(b[7]&0x7f)<<14 | int(b[8]&0x7f)<<7 | int(b[9]&0x7f)
		if b[5]&0x10 != 0 {
			size += 10
		}
		offset = 10 + size
		limit = offset + 4096
	}
	first := -1
	for i := offset; i <= limit && i+4 <= len(b); i++ {
		h, ok := parseMP3Header(b, i)
		if !ok {
			continue
		}
		// One frame is a coincidence in noise; two in a row are an MP3 file. A
		// single frame does, if it is whole and the file ends with it.
		if i+h.size > len(b) {
			continue
		}
		if i+h.size+4 <= len(b) {
			next, ok := parseMP3Header(b, i+h.size)
			if !ok || next.rate != h.rate || next.version != h.version {
				continue
			}
		}
		first = i
		break
	}
	if first < 0 {
		return Info{}
	}
	h, _ := parseMP3Header(b, first)
	info := Info{Format: "mp3", Codec: "mp3", SampleRate: h.rate, Channels: h.channels}
	var side int
	switch {
	case h.version == 0 && h.channels == 2:
		side = 32
	case h.version == 0:
		side = 17
	case h.channels == 2:
		side = 17
	default:
		side = 9
	}
	tag := first + 4 + side
	if tag+12 <= len(b) && (string(b[tag:tag+4]) == "Xing" || string(b[tag:tag+4]) == "Info") && b[tag+7]&1 != 0 {
		frames := float64(b[tag+8])*16777216 + float64(int(b[tag+9])<<16|int(b[tag+10])<<8|int(b[tag+11]))
		info.Duration = frames * float64(h.samples) / float64(h.rate)
		return info
	}
	end := len(b)
	if end-128 >= first && string(b[end-128:end-125]) == "TAG" {
		end -= 128
	}
	info.Duration = float64(end-first) * 8 / float64(h.kbps*1000)
	return info
}

// --- MP4 ---------------------------------------------------------------------

type mp4Box struct {
	kind       string
	start, end int // the payload
}

// mp4Children lists the boxes between two positions.
func mp4Children(r *reader, from, to int) []mp4Box {
	var boxes []mp4Box
	for pos := from; pos+8 <= to; {
		size := r.u32be(pos)
		kind := r.str(pos+4, 4)
		head := 8
		end := float64(pos) + size
		switch size {
		case 1:
			end = float64(pos) + r.u32be(pos+8)*4294967296 + r.u32be(pos+12)
			head = 16
		case 0:
			end = float64(to)
		}
		if end < float64(pos+head) {
			break
		}
		if end > float64(to) {
			end = float64(to)
		}
		boxes = append(boxes, mp4Box{kind, pos + head, int(end)})
		pos = int(end)
	}
	return boxes
}

func mp4Find(boxes []mp4Box, kind string) (mp4Box, bool) {
	for _, box := range boxes {
		if box.kind == kind {
			return box, true
		}
	}
	return mp4Box{}, false
}

func detectMP4(r *reader) Info {
	info := Info{Format: "m4a"}
	top := mp4Children(r, 0, len(r.b))
	moov, ok := mp4Find(top, "moov")
	if !ok {
		return info
	}
	moovKids := mp4Children(r, moov.start, moov.end)
	movieScale, movieDuration := 0.0, 0.0
	if mvhd, ok := mp4Find(moovKids, "mvhd"); ok {
		if r.at(mvhd.start) == 1 {
			movieScale = r.u32be(mvhd.start + 20)
			movieDuration = r.u32be(mvhd.start+24)*4294967296 + r.u32be(mvhd.start+28)
		} else {
			movieScale, movieDuration = r.u32be(mvhd.start+12), r.u32be(mvhd.start+16)
		}
	}
	for _, trak := range moovKids {
		if trak.kind != "trak" {
			continue
		}
		mdia, ok := mp4Find(mp4Children(r, trak.start, trak.end), "mdia")
		if !ok {
			continue
		}
		mdiaKids := mp4Children(r, mdia.start, mdia.end)
		hdlr, ok := mp4Find(mdiaKids, "hdlr")
		if !ok || r.str(hdlr.start+8, 4) != "soun" {
			continue
		}
		scale, duration := 0.0, 0.0
		if mdhd, ok := mp4Find(mdiaKids, "mdhd"); ok {
			if r.at(mdhd.start) == 1 {
				scale = r.u32be(mdhd.start + 20)
				duration = r.u32be(mdhd.start+24)*4294967296 + r.u32be(mdhd.start+28)
			} else {
				scale, duration = r.u32be(mdhd.start+12), r.u32be(mdhd.start+16)
			}
		}
		if scale > 0 {
			info.Duration = duration / scale
		} else if movieScale > 0 {
			info.Duration = movieDuration / movieScale
		}
		minf, _ := mp4Find(mdiaKids, "minf")
		stbl, _ := mp4Find(mp4Children(r, minf.start, minf.end), "stbl")
		stsd, ok := mp4Find(mp4Children(r, stbl.start, stbl.end), "stsd")
		if ok && stsd.start+16+28 <= stsd.end {
			entry := stsd.start + 8
			switch kind := r.str(entry+4, 4); kind {
			case "mp4a":
				info.Codec = "aac"
			case "alac":
				info.Codec = "alac"
			case "Opus":
				info.Codec = "opus"
			case "fLaC":
				info.Codec = "flac"
			default:
				info.Codec = ""
			}
			info.Channels = r.u16be(entry + 24)
			info.Bits = r.u16be(entry + 26)
			info.SampleRate = int(r.u32be(entry+32) / 65536)
		}
		break
	}
	if r.bad {
		return Info{Format: "m4a"}
	}
	return info
}

// --- EBML (WebM and Matroska) -------------------------------------------------

// ebmlID reads an element ID at a position: its value and length.
func ebmlID(r *reader, i int) (id, n int) {
	first := r.at(i)
	for n = 1; n <= 4 && first&(0x100>>uint(n)) == 0; n++ {
	}
	if n > 4 {
		r.bad = true
		return 0, 1
	}
	for k := range n {
		id = id<<8 | r.at(i+k)
	}
	return id, n
}

// ebmlSize reads a data size: its value (-1 when unknown) and length.
func ebmlSize(r *reader, i int) (size float64, n int) {
	first := r.at(i)
	for n = 1; n <= 8 && first&(0x100>>uint(n)) == 0; n++ {
	}
	if n > 8 {
		r.bad = true
		return 0, 1
	}
	mask := 0xff >> uint(n)
	size = float64(first & mask)
	all := first&mask == mask
	for k := 1; k < n; k++ {
		v := r.at(i + k)
		size = size*256 + float64(v)
		all = all && v == 0xff
	}
	if all {
		return -1, n
	}
	return size, n
}

type ebmlElement struct {
	id         int
	start, end int
}

// ebmlChildren lists the elements between two positions. An element of
// unknown size runs to the end.
func ebmlChildren(r *reader, from, to int) []ebmlElement {
	var list []ebmlElement
	for pos := from; pos < to && !r.bad; {
		id, idLen := ebmlID(r, pos)
		size, sizeLen := ebmlSize(r, pos+idLen)
		start := pos + idLen + sizeLen
		if start > to {
			r.bad = true
			break
		}
		end := to
		if size >= 0 && float64(start)+size < float64(to) {
			end = start + int(size)
		} else if size >= 0 && float64(start)+size > float64(to) && r.strict {
			r.bad = true
			break
		}
		list = append(list, ebmlElement{id, start, end})
		pos = end
	}
	return list
}

func ebmlUint(r *reader, e ebmlElement) float64 {
	v := 0.0
	for i := e.start; i < e.end && i < e.start+8; i++ {
		v = v*256 + float64(r.at(i))
	}
	return v
}

// small keeps a number a header gave from being absurd: anything that could
// not be a count or a rate is taken for 0.
func small(v float64) int {
	if v >= 0 && v < 1e9 {
		return int(v)
	}
	return 0
}

func ebmlFloat(r *reader, e ebmlElement) float64 {
	switch e.end - e.start {
	case 4:
		return float64(math.Float32frombits(binary.BigEndian.Uint32(r.b[e.start:])))
	case 8:
		return math.Float64frombits(binary.BigEndian.Uint64(r.b[e.start:]))
	}
	return 0
}

func detectEBML(r *reader) Info {
	info := Info{Format: "webm"}
	top := ebmlChildren(r, 0, len(r.b))
	for _, e := range top {
		if e.id == 0x1a45dfa3 {
			for _, k := range ebmlChildren(r, e.start, e.end) {
				if k.id == 0x4282 && r.str(k.start, k.end-k.start) != "webm" {
					info.Format = "mkv"
				}
			}
		}
	}
	for _, seg := range top {
		if seg.id != 0x18538067 {
			continue
		}
		scale, duration := 1000000.0, 0.0
		for _, e := range ebmlChildren(r, seg.start, seg.end) {
			if e.id == 0x1f43b675 {
				break // the first cluster: the headers are behind us
			}
			switch e.id {
			case 0x1549a966:
				for _, k := range ebmlChildren(r, e.start, e.end) {
					switch k.id {
					case 0x2ad7b1:
						scale = ebmlUint(r, k)
					case 0x4489:
						duration = ebmlFloat(r, k)
					}
				}
			case 0x1654ae6b:
				for _, entry := range ebmlChildren(r, e.start, e.end) {
					if entry.id != 0xae {
						continue
					}
					kind, codec, channels, bits := 0.0, "", 0.0, 0.0
					rate := 0.0
					for _, k := range ebmlChildren(r, entry.start, entry.end) {
						switch k.id {
						case 0x83:
							kind = ebmlUint(r, k)
						case 0x86:
							codec = r.str(k.start, k.end-k.start)
						case 0xe1:
							for _, a := range ebmlChildren(r, k.start, k.end) {
								switch a.id {
								case 0xb5:
									rate = ebmlFloat(r, a)
								case 0x9f:
									channels = ebmlUint(r, a)
								case 0x6264:
									bits = ebmlUint(r, a)
								}
							}
						}
					}
					if kind != 2 {
						continue
					}
					info.SampleRate, info.Channels, info.Bits = small(math.Floor(rate+0.5)), small(float64(channels)), small(float64(bits))
					switch codec {
					case "A_OPUS":
						info.Codec = "opus"
					case "A_VORBIS":
						info.Codec = "vorbis"
					case "A_AAC":
						info.Codec = "aac"
					case "A_FLAC":
						info.Codec = "flac"
					case "A_MPEG/L3":
						info.Codec = "mp3"
					}
					break
				}
			}
		}
		if d := duration * scale / 1e9; duration > 0 && d < 1e12 {
			info.Duration = d
		}
	}
	if r.bad {
		return Info{Format: info.Format}
	}
	return info
}
