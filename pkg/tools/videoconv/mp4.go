package videoconv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

// MP4Sample describes one media sample inside an ISO-BMFF track.
type MP4Sample struct {
	Offset      int64
	Size        int
	TimestampUs int64
	DurationUs  int64
	IsKeyframe  bool
	Data        []byte
}

// MP4Track describes a parsed or muxable ISO-BMFF track.
type MP4Track struct {
	ID          uint32
	Kind        string // "video" or "audio"
	Codec       string // e.g. "avc1", "Opus", "mp4a"
	CodecString string // WebCodecs codec string, e.g. "avc1.42001f", "opus", "mp4a.40.2"
	Timescale   uint32
	DurationSec float64
	Width       int
	Height      int
	SampleRate  int
	Channels    int
	Config      []byte // avcC, dOps, AudioSpecificConfig, etc.
	Samples     []MP4Sample
}

// MP4File is a parsed ISO-BMFF MP4 or QuickTime MOV container.
type MP4File struct {
	Brand       string
	Timescale   uint32
	DurationSec float64
	Tracks      []MP4Track
}

// ParseMP4 parses an ISO-BMFF MP4 or MOV container and extracts track metadata
// and sample tables without copying media payloads.
func ParseMP4(data []byte) (*MP4File, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("%w: MP4 shorter than 8 bytes", ErrCorrupt)
	}
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("%w: MP4 exceeds size limit", ErrInvalidArg)
	}

	out := &MP4File{}
	var sawMoov bool
	budget := MaxTotalSamples

	pos := 0
	for pos < len(data) {
		boxType, bodyStart, boxEnd, err := readBoxHeader(data, pos, len(data))
		if err != nil {
			return nil, err
		}
		switch boxType {
		case "ftyp":
			if boxEnd-bodyStart >= 4 {
				out.Brand = string(data[bodyStart : bodyStart+4])
			}
		case "moov":
			sawMoov = true
			if err := parseMoov(data, bodyStart, boxEnd, out, 1, &budget); err != nil {
				return nil, err
			}
		}
		pos = boxEnd
	}
	if !sawMoov {
		return nil, fmt.Errorf("%w: missing moov box", ErrCorrupt)
	}
	return out, nil
}

func readBoxHeader(data []byte, pos, end int) (boxType string, bodyStart, boxEnd int, err error) {
	if pos+8 > end {
		return "", 0, 0, fmt.Errorf("%w: truncated box header at %d", ErrCorrupt, pos)
	}
	size32 := binary.BigEndian.Uint32(data[pos : pos+4])
	boxType = string(data[pos+4 : pos+8])
	bodyStart = pos + 8
	var size uint64
	switch size32 {
	case 0:
		size = uint64(end - pos)
	case 1:
		if pos+16 > end {
			return "", 0, 0, fmt.Errorf("%w: truncated 64-bit box header at %d", ErrCorrupt, pos)
		}
		size = binary.BigEndian.Uint64(data[pos+8 : pos+16])
		bodyStart = pos + 16
		if size < 16 {
			return "", 0, 0, fmt.Errorf("%w: invalid 64-bit box size %d", ErrCorrupt, size)
		}
	default:
		if size32 < 8 {
			return "", 0, 0, fmt.Errorf("%w: invalid box size %d", ErrCorrupt, size32)
		}
		size = uint64(size32)
	}
	if size > uint64(end-pos) {
		return "", 0, 0, fmt.Errorf("%w: box %q extends beyond container", ErrCorrupt, boxType)
	}
	boxEnd = pos + int(size)
	return boxType, bodyStart, boxEnd, nil
}

func parseMoov(data []byte, start, end int, out *MP4File, depth int, budget *int) error {
	if depth > MaxContainerDepth {
		return fmt.Errorf("%w: box nesting too deep", ErrCorrupt)
	}
	pos := start
	for pos < end {
		boxType, bodyStart, boxEnd, err := readBoxHeader(data, pos, end)
		if err != nil {
			return err
		}
		switch boxType {
		case "mvhd":
			parseMvhd(data[bodyStart:boxEnd], out)
		case "trak":
			if len(out.Tracks) >= MaxTracks {
				return fmt.Errorf("%w: too many tracks", ErrCorrupt)
			}
			tr, err := parseTrak(data, bodyStart, boxEnd, depth+1, budget)
			if err != nil {
				return err
			}
			if tr.Kind == "video" || tr.Kind == "audio" {
				out.Tracks = append(out.Tracks, tr)
			}
		}
		pos = boxEnd
	}
	return nil
}

func parseMvhd(body []byte, out *MP4File) {
	if len(body) < 20 {
		return
	}
	ver := body[0]
	if ver == 0 && len(body) >= 20 {
		ts := binary.BigEndian.Uint32(body[12:16])
		dur := binary.BigEndian.Uint32(body[16:20])
		out.Timescale = ts
		if ts > 0 {
			out.DurationSec = float64(dur) / float64(ts)
		}
	} else if ver == 1 && len(body) >= 32 {
		ts := binary.BigEndian.Uint32(body[20:24])
		dur := binary.BigEndian.Uint64(body[24:32])
		out.Timescale = ts
		if ts > 0 {
			out.DurationSec = float64(dur) / float64(ts)
		}
	}
}

type sttsEntry struct {
	count uint32
	delta uint32
}

type stscEntry struct {
	firstChunk      uint32
	samplesPerChunk uint32
	descIndex       uint32
}

type stblState struct {
	codec       string
	codecString string
	width       int
	height      int
	sampleRate  int
	channels    int
	config      []byte
	stts        []sttsEntry
	stsc        []stscEntry
	sampleSize  uint32
	sampleCount uint32
	stsz        []uint32
	offsets     []uint64
	stss        map[uint32]bool
	hasStss     bool
}

func parseTrak(data []byte, start, end, depth int, budget *int) (MP4Track, error) {
	if depth > MaxContainerDepth {
		return MP4Track{}, fmt.Errorf("%w: trak nesting too deep", ErrCorrupt)
	}
	var tr MP4Track
	var tkhdW, tkhdH int
	var stbl stblState

	pos := start
	for pos < end {
		boxType, bodyStart, boxEnd, err := readBoxHeader(data, pos, end)
		if err != nil {
			return MP4Track{}, err
		}
		switch boxType {
		case "tkhd":
			id, w, h := parseTkhd(data[bodyStart:boxEnd])
			tr.ID = id
			tkhdW, tkhdH = w, h
		case "mdia":
			if err := parseMdia(data, bodyStart, boxEnd, &tr, &stbl, depth+1); err != nil {
				return MP4Track{}, err
			}
		}
		pos = boxEnd
	}

	if tr.Kind == "" {
		return tr, nil
	}

	tr.Codec = stbl.codec
	tr.CodecString = stbl.codecString
	tr.Config = stbl.config
	switch tr.Kind {
	case "video":
		if stbl.width > 0 && stbl.height > 0 {
			tr.Width, tr.Height = stbl.width, stbl.height
		} else {
			tr.Width, tr.Height = tkhdW, tkhdH
		}
	case "audio":
		tr.SampleRate = stbl.sampleRate
		tr.Channels = stbl.channels
		if tr.SampleRate == 0 && tr.Timescale > 0 {
			tr.SampleRate = int(tr.Timescale)
		}
	}

	samples, totalDurUs, err := buildMP4Samples(data, tr.Kind, tr.Timescale, &stbl, budget)
	if err != nil {
		return MP4Track{}, err
	}
	tr.Samples = samples
	if tr.DurationSec == 0 && totalDurUs > 0 {
		tr.DurationSec = float64(totalDurUs) / 1_000_000.0
	}
	return tr, nil
}

func parseTkhd(body []byte) (id uint32, width, height int) {
	if len(body) < 84 {
		return 0, 0, 0
	}
	ver := body[0]
	if ver == 0 && len(body) >= 84 {
		id = binary.BigEndian.Uint32(body[12:16])
		width = int(binary.BigEndian.Uint32(body[76:80]) >> 16)
		height = int(binary.BigEndian.Uint32(body[80:84]) >> 16)
	} else if ver == 1 && len(body) >= 96 {
		id = binary.BigEndian.Uint32(body[20:24])
		width = int(binary.BigEndian.Uint32(body[88:92]) >> 16)
		height = int(binary.BigEndian.Uint32(body[92:96]) >> 16)
	}
	return id, width, height
}

func parseMdia(data []byte, start, end int, tr *MP4Track, stbl *stblState, depth int) error {
	if depth > MaxContainerDepth {
		return fmt.Errorf("%w: mdia nesting too deep", ErrCorrupt)
	}
	pos := start
	for pos < end {
		boxType, bodyStart, boxEnd, err := readBoxHeader(data, pos, end)
		if err != nil {
			return err
		}
		switch boxType {
		case "mdhd":
			body := data[bodyStart:boxEnd]
			if len(body) >= 20 {
				if body[0] == 0 {
					tr.Timescale = binary.BigEndian.Uint32(body[12:16])
					dur := binary.BigEndian.Uint32(body[16:20])
					if tr.Timescale > 0 {
						tr.DurationSec = float64(dur) / float64(tr.Timescale)
					}
				} else if body[0] == 1 && len(body) >= 32 {
					tr.Timescale = binary.BigEndian.Uint32(body[20:24])
					dur := binary.BigEndian.Uint64(body[24:32])
					if tr.Timescale > 0 {
						tr.DurationSec = float64(dur) / float64(tr.Timescale)
					}
				}
			}
		case "hdlr":
			body := data[bodyStart:boxEnd]
			if len(body) >= 12 {
				switch string(body[8:12]) {
				case "vide":
					tr.Kind = "video"
				case "soun":
					tr.Kind = "audio"
				}
			}
		case "minf":
			if err := parseMinf(data, bodyStart, boxEnd, tr.Kind, stbl, depth+1); err != nil {
				return err
			}
		}
		pos = boxEnd
	}
	return nil
}

func parseMinf(data []byte, start, end int, kind string, stbl *stblState, depth int) error {
	if depth > MaxContainerDepth {
		return fmt.Errorf("%w: minf nesting too deep", ErrCorrupt)
	}
	pos := start
	for pos < end {
		boxType, bodyStart, boxEnd, err := readBoxHeader(data, pos, end)
		if err != nil {
			return err
		}
		if boxType == "stbl" {
			if err := parseStbl(data, bodyStart, boxEnd, kind, stbl, depth+1); err != nil {
				return err
			}
		}
		pos = boxEnd
	}
	return nil
}

func parseStbl(data []byte, start, end int, kind string, stbl *stblState, depth int) error {
	if depth > MaxContainerDepth {
		return fmt.Errorf("%w: stbl nesting too deep", ErrCorrupt)
	}
	pos := start
	for pos < end {
		boxType, bodyStart, boxEnd, err := readBoxHeader(data, pos, end)
		if err != nil {
			return err
		}
		body := data[bodyStart:boxEnd]
		switch boxType {
		case "stsd":
			parseStsd(body, kind, stbl)
		case "stts":
			if err := parseStts(body, stbl); err != nil {
				return err
			}
		case "stsc":
			if err := parseStsc(body, stbl); err != nil {
				return err
			}
		case "stsz":
			if err := parseStsz(body, stbl); err != nil {
				return err
			}
		case "stco":
			if err := parseStco(body, stbl); err != nil {
				return err
			}
		case "co64":
			if err := parseCo64(body, stbl); err != nil {
				return err
			}
		case "stss":
			if err := parseStss(body, stbl); err != nil {
				return err
			}
		}
		pos = boxEnd
	}
	return nil
}

func parseStsd(body []byte, kind string, stbl *stblState) {
	if len(body) < 16 {
		return
	}
	entryCount := binary.BigEndian.Uint32(body[4:8])
	if entryCount == 0 {
		return
	}
	entryType, _, entryEnd, err := readBoxHeader(body, 8, len(body))
	if err != nil {
		return
	}
	entry := body[8:entryEnd]
	stbl.codec = entryType

	switch kind {
	case "video":
		if len(entry) >= 36 {
			stbl.width = int(binary.BigEndian.Uint16(entry[32:34]))
			stbl.height = int(binary.BigEndian.Uint16(entry[34:36]))
		}
		// Child boxes inside VisualSampleEntry start at byte 86.
		if len(entry) > 86 {
			childPos := 86
			for childPos+8 <= len(entry) {
				ct, cb, ce, cerr := readBoxHeader(entry, childPos, len(entry))
				if cerr != nil {
					break
				}
				switch ct {
				case "avcC":
					stbl.config = bytes.Clone(entry[cb:ce])
					if len(stbl.config) >= 4 {
						stbl.codecString = fmt.Sprintf("%s.%02x%02x%02x", entryType, stbl.config[1], stbl.config[2], stbl.config[3])
					}
				case "vpcC", "av1C", "hvcC":
					stbl.config = bytes.Clone(entry[cb:ce])
				}
				childPos = ce
			}
		}
		if stbl.codecString == "" {
			switch entryType {
			case "avc1", "avc3":
				stbl.codecString = "avc1.42001f"
			case "vp09":
				stbl.codecString = "vp09.00.10.08"
			case "av01":
				stbl.codecString = "av01.0.04M.08"
			default:
				stbl.codecString = entryType
			}
		}

	case "audio":
		childOffset := 36
		if len(entry) >= 36 {
			qtVer := binary.BigEndian.Uint16(entry[16:18])
			stbl.channels = int(binary.BigEndian.Uint16(entry[24:26]))
			stbl.sampleRate = int(binary.BigEndian.Uint16(entry[32:34]))
			if qtVer == 1 && len(entry) >= 52 {
				childOffset = 52
			} else if qtVer == 2 && len(entry) >= 72 {
				childOffset = 72
			}
		}
		if len(entry) > childOffset {
			childPos := childOffset
			for childPos+8 <= len(entry) {
				ct, cb, ce, cerr := readBoxHeader(entry, childPos, len(entry))
				if cerr != nil {
					break
				}
				switch ct {
				case "dOps":
					stbl.config = bytes.Clone(entry[cb:ce])
					if len(stbl.config) >= 8 {
						stbl.channels = int(stbl.config[1])
						if sr := int(binary.BigEndian.Uint32(stbl.config[4:8])); sr > 0 {
							stbl.sampleRate = sr
						}
					}
				case "esds":
					if asc := extractESDSConfig(entry[cb:ce]); len(asc) > 0 {
						stbl.config = asc
					}
				}
				childPos = ce
			}
		}
		switch entryType {
		case "Opus":
			stbl.codecString = "opus"
			if stbl.sampleRate == 0 {
				stbl.sampleRate = 48000
			}
		case "mp4a":
			stbl.codecString = "mp4a.40.2"
		default:
			stbl.codecString = entryType
		}
	}
}

// extractESDSConfig extracts the AudioSpecificConfig payload (tag 0x05) from
// an esds FullBox body.
func extractESDSConfig(body []byte) []byte {
	if len(body) < 8 {
		return nil
	}
	p := 4 // skip FullBox version+flags
	return walkESDS(body, p, len(body), 0)
}

func walkESDS(b []byte, p, end, depth int) []byte {
	if depth > 8 {
		return nil
	}
	for p+2 <= end {
		tag := b[p]
		p++
		size := 0
		for range 4 {
			if p >= end {
				return nil
			}
			v := b[p]
			p++
			size = (size << 7) | int(v&0x7F)
			if v&0x80 == 0 {
				break
			}
		}
		if p+size > end {
			return nil
		}
		payload := b[p : p+size]
		switch tag {
		case 0x03: // ES_Descriptor
			if len(payload) < 3 {
				return nil
			}
			flags := payload[2]
			off := 3
			if flags&0x80 != 0 {
				off += 2
			}
			if flags&0x40 != 0 && off < len(payload) {
				off += 1 + int(payload[off])
			}
			if flags&0x20 != 0 {
				off += 2
			}
			if off < len(payload) {
				if found := walkESDS(payload, off, len(payload), depth+1); found != nil {
					return found
				}
			}
		case 0x04: // DecoderConfigDescriptor
			if len(payload) > 13 {
				if found := walkESDS(payload, 13, len(payload), depth+1); found != nil {
					return found
				}
			}
		case 0x05: // DecoderSpecificInfo (AudioSpecificConfig)
			return bytes.Clone(payload)
		}
		p += size
	}
	return nil
}

func parseStts(body []byte, stbl *stblState) error {
	if len(body) < 8 {
		return fmt.Errorf("%w: truncated stts", ErrCorrupt)
	}
	n := binary.BigEndian.Uint32(body[4:8])
	if int(n) > MaxSamplesPerTrack || 8+int(n)*8 > len(body) {
		return fmt.Errorf("%w: invalid stts entry count", ErrCorrupt)
	}
	stbl.stts = make([]sttsEntry, n)
	for i := range int(n) {
		off := 8 + i*8
		stbl.stts[i] = sttsEntry{
			count: binary.BigEndian.Uint32(body[off : off+4]),
			delta: binary.BigEndian.Uint32(body[off+4 : off+8]),
		}
	}
	return nil
}

func parseStsc(body []byte, stbl *stblState) error {
	if len(body) < 8 {
		return fmt.Errorf("%w: truncated stsc", ErrCorrupt)
	}
	n := binary.BigEndian.Uint32(body[4:8])
	if int(n) > MaxSamplesPerTrack || 8+int(n)*12 > len(body) {
		return fmt.Errorf("%w: invalid stsc entry count", ErrCorrupt)
	}
	stbl.stsc = make([]stscEntry, n)
	for i := range int(n) {
		off := 8 + i*12
		stbl.stsc[i] = stscEntry{
			firstChunk:      binary.BigEndian.Uint32(body[off : off+4]),
			samplesPerChunk: binary.BigEndian.Uint32(body[off+4 : off+8]),
			descIndex:       binary.BigEndian.Uint32(body[off+8 : off+12]),
		}
	}
	return nil
}

func parseStsz(body []byte, stbl *stblState) error {
	if len(body) < 12 {
		return fmt.Errorf("%w: truncated stsz", ErrCorrupt)
	}
	stbl.sampleSize = binary.BigEndian.Uint32(body[4:8])
	stbl.sampleCount = binary.BigEndian.Uint32(body[8:12])
	if int(stbl.sampleCount) > MaxSamplesPerTrack {
		return fmt.Errorf("%w: too many samples (%d)", ErrCorrupt, stbl.sampleCount)
	}
	if stbl.sampleSize == 0 {
		if 12+int(stbl.sampleCount)*4 > len(body) {
			return fmt.Errorf("%w: truncated stsz table", ErrCorrupt)
		}
		stbl.stsz = make([]uint32, stbl.sampleCount)
		for i := range int(stbl.sampleCount) {
			off := 12 + i*4
			stbl.stsz[i] = binary.BigEndian.Uint32(body[off : off+4])
		}
	}
	return nil
}

func parseStco(body []byte, stbl *stblState) error {
	if len(body) < 8 {
		return fmt.Errorf("%w: truncated stco", ErrCorrupt)
	}
	n := binary.BigEndian.Uint32(body[4:8])
	if int(n) > MaxSamplesPerTrack || 8+int(n)*4 > len(body) {
		return fmt.Errorf("%w: invalid stco entry count", ErrCorrupt)
	}
	stbl.offsets = make([]uint64, n)
	for i := range int(n) {
		off := 8 + i*4
		stbl.offsets[i] = uint64(binary.BigEndian.Uint32(body[off : off+4]))
	}
	return nil
}

func parseCo64(body []byte, stbl *stblState) error {
	if len(body) < 8 {
		return fmt.Errorf("%w: truncated co64", ErrCorrupt)
	}
	n := binary.BigEndian.Uint32(body[4:8])
	if int(n) > MaxSamplesPerTrack || 8+int(n)*8 > len(body) {
		return fmt.Errorf("%w: invalid co64 entry count", ErrCorrupt)
	}
	stbl.offsets = make([]uint64, n)
	for i := range int(n) {
		off := 8 + i*8
		stbl.offsets[i] = binary.BigEndian.Uint64(body[off : off+8])
	}
	return nil
}

func parseStss(body []byte, stbl *stblState) error {
	if len(body) < 8 {
		return fmt.Errorf("%w: truncated stss", ErrCorrupt)
	}
	n := binary.BigEndian.Uint32(body[4:8])
	if int(n) > MaxSamplesPerTrack || 8+int(n)*4 > len(body) {
		return fmt.Errorf("%w: invalid stss entry count", ErrCorrupt)
	}
	stbl.hasStss = true
	stbl.stss = make(map[uint32]bool, n)
	for i := range int(n) {
		off := 8 + i*4
		stbl.stss[binary.BigEndian.Uint32(body[off:off+4])] = true
	}
	return nil
}

func buildMP4Samples(data []byte, kind string, timescale uint32, stbl *stblState, budget *int) ([]MP4Sample, int64, error) {
	count := int(stbl.sampleCount)
	if count == 0 {
		return nil, 0, nil
	}
	// A sample table without chunk tables describes nothing that can be read,
	// and must not make the parser allocate one object per claimed sample.
	if len(stbl.offsets) == 0 || len(stbl.stsc) == 0 {
		return nil, 0, fmt.Errorf("%w: sample table without chunk tables", ErrCorrupt)
	}
	if count > *budget {
		return nil, 0, fmt.Errorf("%w: too many samples in all tracks together", ErrCorrupt)
	}
	// The samples cannot hold more bytes than the file does.
	var declared uint64
	if stbl.sampleSize > 0 {
		declared = uint64(count) * uint64(stbl.sampleSize)
	} else {
		if len(stbl.stsz) < count {
			return nil, 0, fmt.Errorf("%w: truncated stsz table", ErrCorrupt)
		}
		for _, z := range stbl.stsz[:count] {
			declared += uint64(z)
		}
	}
	if declared > uint64(len(data)) {
		return nil, 0, fmt.Errorf("%w: samples declare more bytes than the file holds", ErrCorrupt)
	}
	chunkCount := len(stbl.offsets)
	var prevFirst uint64
	for _, e := range stbl.stsc {
		first := uint64(e.firstChunk)
		if first == 0 || first <= prevFirst || first > uint64(chunkCount) {
			return nil, 0, fmt.Errorf("%w: invalid stsc chunk numbers", ErrCorrupt)
		}
		prevFirst = first
	}
	*budget -= count
	if timescale == 0 {
		timescale = 1000
	}
	samples := make([]MP4Sample, count)

	// Expand stts durations.
	sIdx := 0
	var ticks int64
	for _, e := range stbl.stts {
		for range int(e.count) {
			if sIdx >= count {
				break
			}
			samples[sIdx].TimestampUs = ticks * 1_000_000 / int64(timescale)
			samples[sIdx].DurationUs = int64(e.delta) * 1_000_000 / int64(timescale)
			ticks += int64(e.delta)
			sIdx++
		}
	}
	totalDurUs := ticks * 1_000_000 / int64(timescale)

	// Sizes and keyframes.
	for i := range count {
		if stbl.sampleSize > 0 {
			samples[i].Size = int(stbl.sampleSize)
		} else {
			samples[i].Size = int(stbl.stsz[i])
		}
		if kind == "audio" || !stbl.hasStss {
			samples[i].IsKeyframe = true
		} else {
			samples[i].IsKeyframe = stbl.stss[uint32(i+1)]
		}
	}

	// Expand stsc + stco/co64 offsets with one forward cursor over stsc,
	// which is validated above to be strictly increasing.
	sIdx = 0
	next := 0
	spc := uint32(1)
	for ci := range chunkCount {
		chunkNum := uint64(ci + 1)
		for next < len(stbl.stsc) && uint64(stbl.stsc[next].firstChunk) <= chunkNum {
			spc = stbl.stsc[next].samplesPerChunk
			next++
		}
		chunkOff := stbl.offsets[ci]
		for range int(spc) {
			if sIdx >= count {
				break
			}
			sz := uint64(samples[sIdx].Size)
			if chunkOff > uint64(len(data)) || sz > uint64(len(data))-chunkOff {
				return nil, 0, fmt.Errorf("%w: sample %d out of bounds", ErrCorrupt, sIdx)
			}
			samples[sIdx].Offset = int64(chunkOff)
			chunkOff += sz
			sIdx++
		}
	}
	if sIdx != count {
		return nil, 0, fmt.Errorf("%w: chunk tables cover %d of %d samples", ErrCorrupt, sIdx, count)
	}

	return samples, totalDurUs, nil
}

// MP4MuxConfig configures the 2-pass ISO-BMFF MP4 muxer.
type MP4MuxConfig struct {
	Width         int
	Height        int
	VideoCodec    string // defaults to "avc1"
	VideoConfig   []byte // avcC box body
	VideoSamples  []MP4Sample
	HasAudio      bool
	AudioCodec    string // "opus" or "aac"
	AudioRate     int
	AudioChannels int
	AudioConfig   []byte // dOps (11 bytes) or OpusHead (19 bytes) or AudioSpecificConfig
	AudioSamples  []MP4Sample
}

// MuxMP4 writes a fast-start 2-pass ISO-BMFF MP4 (`ftyp` + `moov` + `mdat`).
func MuxMP4(cfg MP4MuxConfig) ([]byte, error) {
	if len(cfg.VideoSamples) == 0 {
		return nil, fmt.Errorf("%w: at least one video sample is required", ErrInvalidArg)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, fmt.Errorf("%w: video dimensions must be positive", ErrInvalidArg)
	}

	const movieTimescale = uint32(1000)
	const videoTimescale = uint32(90000)

	audioTimescale := uint32(cfg.AudioRate)
	if audioTimescale == 0 {
		audioTimescale = 48000
	}
	includeAudio := cfg.HasAudio && len(cfg.AudioSamples) > 0

	// Interleave video and audio sample payloads by timestamp inside mdat.
	type chunkItem struct {
		isVideo bool
		index   int
		tsUs    int64
		data    []byte
	}
	items := make([]chunkItem, 0, len(cfg.VideoSamples)+len(cfg.AudioSamples))
	for i, s := range cfg.VideoSamples {
		items = append(items, chunkItem{isVideo: true, index: i, tsUs: s.TimestampUs, data: s.Data})
	}
	if includeAudio {
		for i, s := range cfg.AudioSamples {
			items = append(items, chunkItem{isVideo: false, index: i, tsUs: s.TimestampUs, data: s.Data})
		}
	}
	slices.SortStableFunc(items, func(a, b chunkItem) int {
		if a.tsUs < b.tsUs {
			return -1
		}
		if a.tsUs > b.tsUs {
			return 1
		}
		if a.isVideo && !b.isVideo {
			return -1
		}
		if !a.isVideo && b.isVideo {
			return 1
		}
		return 0
	})

	videoRelOff := make([]uint32, len(cfg.VideoSamples))
	audioRelOff := make([]uint32, len(cfg.AudioSamples))
	var mdatPayloadSize uint32
	for _, it := range items {
		if it.isVideo {
			videoRelOff[it.index] = mdatPayloadSize
		} else {
			audioRelOff[it.index] = mdatPayloadSize
		}
		mdatPayloadSize += uint32(len(it.data))
	}

	// Build ftyp box.
	var ftypBody bytes.Buffer
	ftypBody.WriteString("isom")
	writeU32(&ftypBody, 512)
	ftypBody.WriteString("isomiso2avc1mp41")
	ftypBox := makeBox("ftyp", ftypBody.Bytes())

	// Calculate track durations.
	videoDurTicks, videoDurMs := calcTrackDuration(cfg.VideoSamples, videoTimescale, movieTimescale)
	var audioDurTicks, audioDurMs uint32
	if includeAudio {
		audioDurTicks, audioDurMs = calcTrackDuration(cfg.AudioSamples, audioTimescale, movieTimescale)
	}
	movieDurMs := max(videoDurMs, audioDurMs)

	buildMoov := func(mdatDataOffset uint32) []byte {
		var moovBody bytes.Buffer
		nextTrackID := uint32(2)
		if includeAudio {
			nextTrackID = 3
		}
		moovBody.Write(makeMvhd(movieTimescale, movieDurMs, nextTrackID))

		vOffs := make([]uint32, len(videoRelOff))
		for i, rel := range videoRelOff {
			vOffs[i] = mdatDataOffset + rel
		}
		moovBody.Write(makeVideoTrak(cfg, 1, movieDurMs, videoTimescale, videoDurTicks, vOffs))

		if includeAudio {
			aOffs := make([]uint32, len(audioRelOff))
			for i, rel := range audioRelOff {
				aOffs[i] = mdatDataOffset + rel
			}
			moovBody.Write(makeAudioTrak(cfg, 2, movieDurMs, audioTimescale, audioDurTicks, aOffs))
		}
		return makeBox("moov", moovBody.Bytes())
	}

	// Pass 1: measure moov length.
	moovPass1 := buildMoov(0)
	mdatDataOffset := uint32(len(ftypBox) + len(moovPass1) + 8)

	// Pass 2: patch exact stco chunk offsets.
	moovPass2 := buildMoov(mdatDataOffset)

	totalSize := len(ftypBox) + len(moovPass2) + 8 + int(mdatPayloadSize)
	out := bytes.NewBuffer(make([]byte, 0, totalSize))
	out.Write(ftypBox)
	out.Write(moovPass2)
	writeU32(out, 8+mdatPayloadSize)
	out.WriteString("mdat")
	for _, it := range items {
		out.Write(it.data)
	}
	return out.Bytes(), nil
}

func calcTrackDuration(samples []MP4Sample, trackTimescale, movieTimescale uint32) (trackTicks, movieTicks uint32) {
	var totalUs int64
	for i, s := range samples {
		dur := s.DurationUs
		if dur <= 0 {
			if i+1 < len(samples) && samples[i+1].TimestampUs > s.TimestampUs {
				dur = samples[i+1].TimestampUs - s.TimestampUs
			} else {
				dur = 33_333
			}
		}
		totalUs += dur
	}
	trackTicks = uint32((totalUs*int64(trackTimescale) + 500_000) / 1_000_000)
	movieTicks = uint32((totalUs*int64(movieTimescale) + 500_000) / 1_000_000)
	return trackTicks, movieTicks
}

func makeBox(boxType string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(out[0:4], uint32(len(out)))
	copy(out[4:8], boxType)
	copy(out[8:], payload)
	return out
}

func makeFullBox(boxType string, flags uint32, payload []byte) []byte {
	out := make([]byte, 12+len(payload))
	binary.BigEndian.PutUint32(out[0:4], uint32(len(out)))
	copy(out[4:8], boxType)
	out[8] = 0
	out[9] = byte(flags >> 16)
	out[10] = byte(flags >> 8)
	out[11] = byte(flags)
	copy(out[12:], payload)
	return out
}

func writeU16(b *bytes.Buffer, v uint16) {
	var tmp [2]byte
	binary.BigEndian.PutUint16(tmp[:], v)
	b.Write(tmp[:])
}

func writeU32(b *bytes.Buffer, v uint32) {
	var tmp [4]byte
	binary.BigEndian.PutUint32(tmp[:], v)
	b.Write(tmp[:])
}

func writeIdentityMatrix(b *bytes.Buffer) {
	matrix := [9]uint32{0x00010000, 0, 0, 0, 0x00010000, 0, 0, 0, 0x40000000}
	for _, v := range matrix {
		writeU32(b, v)
	}
}

func makeMvhd(timescale, duration, nextTrackID uint32) []byte {
	var b bytes.Buffer
	writeU32(&b, 0) // creation_time
	writeU32(&b, 0) // modification_time
	writeU32(&b, timescale)
	writeU32(&b, duration)
	writeU32(&b, 0x00010000) // rate 1.0
	writeU16(&b, 0x0100)     // volume 1.0
	b.Write(make([]byte, 10))
	writeIdentityMatrix(&b)
	b.Write(make([]byte, 24))
	writeU32(&b, nextTrackID)
	return makeFullBox("mvhd", 0, b.Bytes())
}

func makeTkhd(trackID, duration uint32, width, height int, isAudio bool) []byte {
	var b bytes.Buffer
	writeU32(&b, 0) // creation_time
	writeU32(&b, 0) // modification_time
	writeU32(&b, trackID)
	writeU32(&b, 0) // reserved
	writeU32(&b, duration)
	b.Write(make([]byte, 8)) // reserved
	writeU16(&b, 0)          // layer
	writeU16(&b, 0)          // alternate_group
	if isAudio {
		writeU16(&b, 0x0100)
	} else {
		writeU16(&b, 0)
	}
	writeU16(&b, 0) // reserved
	writeIdentityMatrix(&b)
	writeU32(&b, uint32(width)<<16)
	writeU32(&b, uint32(height)<<16)
	return makeFullBox("tkhd", 0x000003, b.Bytes())
}

func makeMdhd(timescale, duration uint32) []byte {
	var b bytes.Buffer
	writeU32(&b, 0)
	writeU32(&b, 0)
	writeU32(&b, timescale)
	writeU32(&b, duration)
	writeU16(&b, 0x55C4) // undetermined language
	writeU16(&b, 0)
	return makeFullBox("mdhd", 0, b.Bytes())
}

func makeHdlr(handlerType, name string) []byte {
	var b bytes.Buffer
	writeU32(&b, 0)
	b.WriteString(handlerType)
	b.Write(make([]byte, 12))
	b.WriteString(name)
	b.WriteByte(0)
	return makeFullBox("hdlr", 0, b.Bytes())
}

func makeDinf() []byte {
	urlBox := makeFullBox("url ", 0x000001, nil)
	var drefBody bytes.Buffer
	writeU32(&drefBody, 1)
	drefBody.Write(urlBox)
	return makeBox("dinf", makeFullBox("dref", 0, drefBody.Bytes()))
}

func makeSampleTables(samples []MP4Sample, timescale uint32, offsets []uint32, includeStss bool) []byte {
	var out bytes.Buffer

	// stts (run-length encoded deltas)
	type run struct{ count, delta uint32 }
	var runs []run
	for i, s := range samples {
		durUs := s.DurationUs
		if durUs <= 0 {
			if i+1 < len(samples) && samples[i+1].TimestampUs > s.TimestampUs {
				durUs = samples[i+1].TimestampUs - s.TimestampUs
			} else {
				durUs = 33_333
			}
		}
		delta := uint32((durUs*int64(timescale) + 500_000) / 1_000_000)
		if delta == 0 {
			delta = 1
		}
		if len(runs) > 0 && runs[len(runs)-1].delta == delta {
			runs[len(runs)-1].count++
		} else {
			runs = append(runs, run{count: 1, delta: delta})
		}
	}
	var sttsBody bytes.Buffer
	writeU32(&sttsBody, uint32(len(runs)))
	for _, r := range runs {
		writeU32(&sttsBody, r.count)
		writeU32(&sttsBody, r.delta)
	}
	out.Write(makeFullBox("stts", 0, sttsBody.Bytes()))

	// stss (keyframes for video)
	if includeStss {
		var keys []uint32
		for i, s := range samples {
			if s.IsKeyframe {
				keys = append(keys, uint32(i+1))
			}
		}
		if len(keys) == 0 {
			keys = []uint32{1}
		}
		var stssBody bytes.Buffer
		writeU32(&stssBody, uint32(len(keys)))
		for _, k := range keys {
			writeU32(&stssBody, k)
		}
		out.Write(makeFullBox("stss", 0, stssBody.Bytes()))
	}

	// stsc: 1 sample per chunk
	var stscBody bytes.Buffer
	writeU32(&stscBody, 1)
	writeU32(&stscBody, 1) // first_chunk
	writeU32(&stscBody, 1) // samples_per_chunk
	writeU32(&stscBody, 1) // sample_description_index
	out.Write(makeFullBox("stsc", 0, stscBody.Bytes()))

	// stsz
	var stszBody bytes.Buffer
	writeU32(&stszBody, 0) // variable sample size
	writeU32(&stszBody, uint32(len(samples)))
	for _, s := range samples {
		writeU32(&stszBody, uint32(len(s.Data)))
	}
	out.Write(makeFullBox("stsz", 0, stszBody.Bytes()))

	// stco
	var stcoBody bytes.Buffer
	writeU32(&stcoBody, uint32(len(offsets)))
	for _, off := range offsets {
		writeU32(&stcoBody, off)
	}
	out.Write(makeFullBox("stco", 0, stcoBody.Bytes()))

	return out.Bytes()
}

func makeVideoTrak(cfg MP4MuxConfig, trackID, movieDurMs, timescale, trackDur uint32, offsets []uint32) []byte {
	codec := cfg.VideoCodec
	if codec == "" {
		codec = "avc1"
	}
	var entryBody bytes.Buffer
	entryBody.Write(make([]byte, 6)) // reserved
	writeU16(&entryBody, 1)          // data_reference_index
	entryBody.Write(make([]byte, 16))
	writeU16(&entryBody, uint16(cfg.Width))
	writeU16(&entryBody, uint16(cfg.Height))
	writeU32(&entryBody, 0x00480000) // horizresolution 72 dpi
	writeU32(&entryBody, 0x00480000) // vertresolution 72 dpi
	writeU32(&entryBody, 0)          // reserved
	writeU16(&entryBody, 1)          // frame_count
	entryBody.Write(make([]byte, 32))
	writeU16(&entryBody, 0x0018) // depth 24
	writeU16(&entryBody, 0xFFFF) // pre_defined -1

	if len(cfg.VideoConfig) > 0 {
		entryBody.Write(makeBox("avcC", cfg.VideoConfig))
	}

	var stsdBody bytes.Buffer
	writeU32(&stsdBody, 1)
	stsdBody.Write(makeBox(codec, entryBody.Bytes()))

	var stblBody bytes.Buffer
	stblBody.Write(makeFullBox("stsd", 0, stsdBody.Bytes()))
	stblBody.Write(makeSampleTables(cfg.VideoSamples, timescale, offsets, true))

	var minfBody bytes.Buffer
	minfBody.Write(makeFullBox("vmhd", 1, make([]byte, 8)))
	minfBody.Write(makeDinf())
	minfBody.Write(makeBox("stbl", stblBody.Bytes()))

	var mdiaBody bytes.Buffer
	mdiaBody.Write(makeMdhd(timescale, trackDur))
	mdiaBody.Write(makeHdlr("vide", "VideoHandler"))
	mdiaBody.Write(makeBox("minf", minfBody.Bytes()))

	var trakBody bytes.Buffer
	trakBody.Write(makeTkhd(trackID, movieDurMs, cfg.Width, cfg.Height, false))
	trakBody.Write(makeBox("mdia", mdiaBody.Bytes()))
	return makeBox("trak", trakBody.Bytes())
}

func makeAudioTrak(cfg MP4MuxConfig, trackID, movieDurMs, timescale, trackDur uint32, offsets []uint32) []byte {
	ch := cfg.AudioChannels
	if ch <= 0 {
		ch = 2
	}
	sr := cfg.AudioRate
	if sr <= 0 {
		sr = 48000
	}

	var entryBody bytes.Buffer
	entryBody.Write(make([]byte, 6))
	writeU16(&entryBody, 1)          // data_reference_index
	entryBody.Write(make([]byte, 8)) // reserved
	writeU16(&entryBody, uint16(ch))
	writeU16(&entryBody, 16) // sampleSize
	writeU16(&entryBody, 0)  // pre_defined
	writeU16(&entryBody, 0)  // reserved
	writeU32(&entryBody, uint32(sr)<<16)

	entryType := "Opus"
	if cfg.AudioCodec == "aac" || cfg.AudioCodec == "mp4a" {
		entryType = "mp4a"
		asc := cfg.AudioConfig
		if len(asc) == 0 {
			asc = defaultAACConfig(sr, ch)
		}
		entryBody.Write(makeESDSBox(asc))
	} else {
		dops := buildDOpsPayload(cfg.AudioConfig, ch, sr)
		entryBody.Write(makeBox("dOps", dops))
	}

	var stsdBody bytes.Buffer
	writeU32(&stsdBody, 1)
	stsdBody.Write(makeBox(entryType, entryBody.Bytes()))

	var stblBody bytes.Buffer
	stblBody.Write(makeFullBox("stsd", 0, stsdBody.Bytes()))
	stblBody.Write(makeSampleTables(cfg.AudioSamples, timescale, offsets, false))

	var minfBody bytes.Buffer
	minfBody.Write(makeFullBox("smhd", 0, make([]byte, 4)))
	minfBody.Write(makeDinf())
	minfBody.Write(makeBox("stbl", stblBody.Bytes()))

	var mdiaBody bytes.Buffer
	mdiaBody.Write(makeMdhd(timescale, trackDur))
	mdiaBody.Write(makeHdlr("soun", "SoundHandler"))
	mdiaBody.Write(makeBox("minf", minfBody.Bytes()))

	var trakBody bytes.Buffer
	trakBody.Write(makeTkhd(trackID, movieDurMs, 0, 0, true))
	trakBody.Write(makeBox("mdia", mdiaBody.Bytes()))
	return makeBox("trak", trakBody.Bytes())
}

// buildDOpsPayload constructs an 11-byte ISO-BMFF OpusSpecificBox (dOps) body,
// accepting either an existing 11-byte dOps, a 19-byte OpusHead, or empty input.
func buildDOpsPayload(raw []byte, channels, sampleRate int) []byte {
	if len(raw) >= 19 && bytes.Equal(raw[:8], []byte("OpusHead")) {
		out := make([]byte, 11)
		out[0] = 0 // dOps version
		out[1] = raw[9]
		preSkip := binary.LittleEndian.Uint16(raw[10:12])
		inRate := binary.LittleEndian.Uint32(raw[12:16])
		gain := binary.LittleEndian.Uint16(raw[16:18])
		binary.BigEndian.PutUint16(out[2:4], preSkip)
		binary.BigEndian.PutUint32(out[4:8], inRate)
		binary.BigEndian.PutUint16(out[8:10], gain)
		out[10] = raw[18]
		return out
	}
	if len(raw) >= 11 && raw[0] == 0 {
		return bytes.Clone(raw)
	}
	out := make([]byte, 11)
	out[0] = 0
	out[1] = byte(channels)
	binary.BigEndian.PutUint16(out[2:4], 312)
	binary.BigEndian.PutUint32(out[4:8], uint32(sampleRate))
	binary.BigEndian.PutUint16(out[8:10], 0)
	out[10] = 0
	return out
}

func defaultAACConfig(sampleRate, channels int) []byte {
	freqIdx := 3 // 48000 Hz
	rates := []int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}
	for i, r := range rates {
		if r == sampleRate {
			freqIdx = i
			break
		}
	}
	// AAC-LC (audioObjectType = 2): 5 bits objectType, 4 bits freqIdx, 4 bits channelConfig, 3 bits 0.
	val := uint16(2<<11) | uint16(freqIdx<<7) | uint16((channels&0x0F)<<3)
	return []byte{byte(val >> 8), byte(val)}
}

func makeESDSBox(asc []byte) []byte {
	// Build nested ES_Descriptor -> DecoderConfigDescriptor -> DecoderSpecificInfo.
	dsi := append([]byte{0x05, byte(len(asc))}, asc...)
	dcdPayload := make([]byte, 13, 13+len(dsi))
	dcdPayload[0] = 0x40 // MPEG-4 Audio
	dcdPayload[1] = 0x15 // audio stream
	binary.BigEndian.PutUint32(dcdPayload[5:9], 128000)
	binary.BigEndian.PutUint32(dcdPayload[9:13], 128000)
	dcdPayload = append(dcdPayload, dsi...)
	dcd := append([]byte{0x04, byte(len(dcdPayload))}, dcdPayload...)
	sl := []byte{0x06, 0x01, 0x02}
	esPayload := make([]byte, 3, 3+len(dcd)+len(sl))
	esPayload[1] = 0x01 // ES_ID = 1
	esPayload = append(esPayload, dcd...)
	esPayload = append(esPayload, sl...)
	es := append([]byte{0x03, byte(len(esPayload))}, esPayload...)
	return makeFullBox("esds", 0, es)
}
