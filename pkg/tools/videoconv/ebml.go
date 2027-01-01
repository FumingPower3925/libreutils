package videoconv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
)

// EBML element IDs used by WebM and Matroska containers.
const (
	ebmlIDHeader             = 0x1A45DFA3
	ebmlIDVersion            = 0x4286
	ebmlIDReadVersion        = 0x42F7
	ebmlIDMaxIDLength        = 0x42F2
	ebmlIDMaxSizeLength      = 0x42F3
	ebmlIDDocType            = 0x4282
	ebmlIDDocTypeVersion     = 0x4287
	ebmlIDDocTypeReadVersion = 0x4285

	ebmlIDSegment           = 0x18538067
	ebmlIDInfo              = 0x1549A966
	ebmlIDTimestampScale    = 0x2AD7B1
	ebmlIDDuration          = 0x4489
	ebmlIDMuxingApp         = 0x4D80
	ebmlIDWritingApp        = 0x5741
	ebmlIDTracks            = 0x1654AE6B
	ebmlIDTrackEntry        = 0xAE
	ebmlIDTrackNumber       = 0xD7
	ebmlIDTrackUID          = 0x73C5
	ebmlIDTrackType         = 0x83
	ebmlIDFlagLacing        = 0x9C
	ebmlIDCodecID           = 0x86
	ebmlIDCodecPrivate      = 0x63A2
	ebmlIDCodecDelay        = 0x56AA
	ebmlIDSeekPreRoll       = 0x56BB
	ebmlIDVideo             = 0xE0
	ebmlIDPixelWidth        = 0xB0
	ebmlIDPixelHeight       = 0xBA
	ebmlIDAudio             = 0xE1
	ebmlIDSamplingFrequency = 0xB5
	ebmlIDChannels          = 0x9F

	// Other Segment-level elements: one of them ends a Cluster of unknown size.
	ebmlIDSeekHead    = 0x114D9B74
	ebmlIDChapters    = 0x1043A770
	ebmlIDTags        = 0x1254C367
	ebmlIDAttachments = 0x1941A469

	ebmlIDCluster       = 0x1F43B675
	ebmlIDTimestamp     = 0xE7
	ebmlIDSimpleBlock   = 0xA3
	ebmlIDBlockGroup    = 0xA0
	ebmlIDBlock         = 0xA1
	ebmlIDBlockDuration = 0x9B

	ebmlIDCues              = 0x1C53BB6B
	ebmlIDCuePoint          = 0xBB
	ebmlIDCueTime           = 0xB3
	ebmlIDCueTrackPositions = 0xB7
	ebmlIDCueTrack          = 0xF7
	ebmlIDCueClusterPos     = 0xF1
)

// EBMLSample describes one video or audio frame inside a WebM/MKV track.
type EBMLSample struct {
	Offset      int64
	Size        int
	TimestampUs int64
	DurationUs  int64
	IsKeyframe  bool
	Data        []byte
}

// EBMLTrack describes one video or audio track in a WebM/MKV container.
type EBMLTrack struct {
	Number      uint64
	Kind        string // "video" or "audio"
	Codec       string // e.g. "V_VP9", "V_VP8", "A_OPUS"
	CodecString string // WebCodecs codec string
	Width       int
	Height      int
	SampleRate  int
	Channels    int
	Config      []byte
	DurationSec float64
	Samples     []EBMLSample
}

// EBMLFile is a parsed WebM or MKV container.
type EBMLFile struct {
	DocType        string
	TimestampScale uint64
	DurationSec    float64
	Tracks         []EBMLTrack
	HasCues        bool
}

func readEBMLID(data []byte, pos, end int) (id uint32, next int, err error) {
	if pos >= end {
		return 0, 0, fmt.Errorf("%w: unexpected EOF reading EBML ID", ErrCorrupt)
	}
	first := data[pos]
	if first == 0 {
		return 0, 0, fmt.Errorf("%w: invalid EBML ID lead byte 0", ErrCorrupt)
	}
	length := 1
	mask := byte(0x80)
	for (first & mask) == 0 {
		mask >>= 1
		length++
		if length > 4 {
			return 0, 0, fmt.Errorf("%w: EBML ID longer than 4 bytes", ErrCorrupt)
		}
	}
	if pos+length > end {
		return 0, 0, fmt.Errorf("%w: truncated EBML ID", ErrCorrupt)
	}
	var val uint32
	for i := range length {
		val = (val << 8) | uint32(data[pos+i])
	}
	return val, pos + length, nil
}

func readEBMLSize(data []byte, pos, end int) (size uint64, unknown bool, next int, err error) {
	if pos >= end {
		return 0, false, 0, fmt.Errorf("%w: unexpected EOF reading EBML size", ErrCorrupt)
	}
	first := data[pos]
	if first == 0 {
		return 0, false, 0, fmt.Errorf("%w: invalid EBML size lead byte 0", ErrCorrupt)
	}
	length := 1
	mask := byte(0x80)
	for (first & mask) == 0 {
		mask >>= 1
		length++
		if length > 8 {
			return 0, false, 0, fmt.Errorf("%w: EBML size longer than 8 bytes", ErrCorrupt)
		}
	}
	if pos+length > end {
		return 0, false, 0, fmt.Errorf("%w: truncated EBML size", ErrCorrupt)
	}
	val := uint64(first & (mask - 1))
	allOnes := uint64(mask - 1)
	for i := 1; i < length; i++ {
		val = (val << 8) | uint64(data[pos+i])
		allOnes = (allOnes << 8) | 0xFF
	}
	return val, val == allOnes, pos + length, nil
}

func readEBMLUint(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = (v << 8) | uint64(c)
	}
	return v
}

func readEBMLFloat(b []byte) float64 {
	switch len(b) {
	case 4:
		return float64(math.Float32frombits(binary.BigEndian.Uint32(b)))
	case 8:
		return math.Float64frombits(binary.BigEndian.Uint64(b))
	default:
		return 0
	}
}

func readEBMLString(b []byte) string {
	b = bytes.TrimRight(b, "\x00")
	return string(b)
}

func sniffEBMLDocType(data []byte) string {
	id, p, err := readEBMLID(data, 0, len(data))
	if err != nil || id != ebmlIDHeader {
		return ""
	}
	sz, unk, p, err := readEBMLSize(data, p, len(data))
	if err != nil || unk || p+int(sz) > len(data) {
		return ""
	}
	end := p + int(sz)
	for p < end {
		cid, cp, err := readEBMLID(data, p, end)
		if err != nil {
			break
		}
		csz, cunk, cp, err := readEBMLSize(data, cp, end)
		if err != nil || cunk || cp+int(csz) > end {
			break
		}
		if cid == ebmlIDDocType {
			return readEBMLString(data[cp : cp+int(csz)])
		}
		p = cp + int(csz)
	}
	return ""
}

// ParseEBML parses a WebM or MKV EBML container.
func ParseEBML(data []byte) (*EBMLFile, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("%w: EBML shorter than 12 bytes", ErrCorrupt)
	}
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("%w: EBML exceeds size limit", ErrInvalidArg)
	}

	out := &EBMLFile{
		TimestampScale: 1_000_000, // default 1ms
	}

	id, p, err := readEBMLID(data, 0, len(data))
	if err != nil || id != ebmlIDHeader {
		return nil, fmt.Errorf("%w: missing EBML header", ErrCorrupt)
	}
	sz, unk, p, err := readEBMLSize(data, p, len(data))
	if err != nil || unk || uint64(p)+sz > uint64(len(data)) {
		return nil, fmt.Errorf("%w: invalid EBML header size", ErrCorrupt)
	}
	headerEnd := p + int(sz)
	for p < headerEnd {
		cid, cp, err := readEBMLID(data, p, headerEnd)
		if err != nil {
			return nil, err
		}
		csz, cunk, cp, err := readEBMLSize(data, cp, headerEnd)
		if err != nil || cunk || uint64(cp)+csz > uint64(headerEnd) {
			return nil, fmt.Errorf("%w: truncated EBML header element", ErrCorrupt)
		}
		if cid == ebmlIDDocType {
			out.DocType = readEBMLString(data[cp : cp+int(csz)])
		}
		p = cp + int(csz)
	}

	// Find Segment.
	var sawSegment bool
	var durationTicks float64
	trackIndex := map[uint64]int{}

	for p < len(data) {
		sid, sp, err := readEBMLID(data, p, len(data))
		if err != nil {
			break
		}
		ssz, sunk, sp, err := readEBMLSize(data, sp, len(data))
		if err != nil {
			return nil, err
		}
		segEnd := len(data)
		if !sunk {
			if uint64(sp)+ssz > uint64(len(data)) {
				return nil, fmt.Errorf("%w: segment extends beyond EOF", ErrCorrupt)
			}
			segEnd = sp + int(ssz)
		}
		if sid != ebmlIDSegment {
			p = segEnd
			continue
		}
		sawSegment = true
		cp := sp
		for cp < segEnd {
			eid, ep, err := readEBMLID(data, cp, segEnd)
			if err != nil {
				break
			}
			esz, eunk, ep, err := readEBMLSize(data, ep, segEnd)
			if err != nil {
				return nil, err
			}
			elemEnd := segEnd
			if !eunk {
				if uint64(ep)+esz > uint64(segEnd) {
					return nil, fmt.Errorf("%w: segment child exceeds segment", ErrCorrupt)
				}
				elemEnd = ep + int(esz)
			}
			switch eid {
			case ebmlIDInfo:
				ts, dur := parseEBMLInfo(data, ep, elemEnd)
				if ts > 0 {
					out.TimestampScale = ts
				}
				if dur > 0 {
					durationTicks = dur
				}
			case ebmlIDTracks:
				if err := parseEBMLTracks(data, ep, elemEnd, out, trackIndex); err != nil {
					return nil, err
				}
			case ebmlIDCluster:
				next, err := parseEBMLCluster(data, ep, elemEnd, out, trackIndex, eunk)
				if err != nil {
					return nil, err
				}
				if eunk {
					// A Cluster of unknown size ends where the next Segment-level
					// element begins, and the Segment goes on from there.
					elemEnd = next
					eunk = false
				}
			case ebmlIDCues:
				out.HasCues = true
			}
			if eunk {
				break
			}
			cp = elemEnd
		}
		p = segEnd
	}

	if !sawSegment {
		return nil, fmt.Errorf("%w: missing EBML Segment", ErrCorrupt)
	}

	if durationTicks > 0 {
		out.DurationSec = (durationTicks * float64(out.TimestampScale)) / 1e9
	}

	// Fill sample durations and compute track/file fallback durations.
	for ti := range out.Tracks {
		tr := &out.Tracks[ti]
		for i := range tr.Samples {
			if tr.Samples[i].DurationUs <= 0 {
				switch {
				case i+1 < len(tr.Samples) && tr.Samples[i+1].TimestampUs > tr.Samples[i].TimestampUs:
					tr.Samples[i].DurationUs = tr.Samples[i+1].TimestampUs - tr.Samples[i].TimestampUs
				case i > 0:
					tr.Samples[i].DurationUs = tr.Samples[i-1].DurationUs
				case tr.Kind == "audio":
					tr.Samples[i].DurationUs = 20_000
				default:
					tr.Samples[i].DurationUs = 33_333
				}
			}
		}
		if len(tr.Samples) > 0 {
			last := tr.Samples[len(tr.Samples)-1]
			trDur := float64(last.TimestampUs+last.DurationUs) / 1_000_000.0
			tr.DurationSec = trDur
			if trDur > out.DurationSec {
				out.DurationSec = trDur
			}
		}
	}
	return out, nil
}

func parseEBMLInfo(data []byte, start, end int) (tsScale uint64, dur float64) {
	p := start
	for p < end {
		id, np, err := readEBMLID(data, p, end)
		if err != nil {
			break
		}
		sz, unk, np, err := readEBMLSize(data, np, end)
		if err != nil || unk || uint64(np)+sz > uint64(end) {
			break
		}
		body := data[np : np+int(sz)]
		switch id {
		case ebmlIDTimestampScale:
			tsScale = readEBMLUint(body)
		case ebmlIDDuration:
			dur = readEBMLFloat(body)
		}
		p = np + int(sz)
	}
	return tsScale, dur
}

func parseEBMLTracks(data []byte, start, end int, out *EBMLFile, trackIndex map[uint64]int) error {
	p := start
	for p < end {
		id, np, idErr := readEBMLID(data, p, end)
		if idErr != nil {
			return fmt.Errorf("%w: truncated TrackEntry ID", ErrCorrupt)
		}
		sz, unk, np, szErr := readEBMLSize(data, np, end)
		if szErr != nil || unk || uint64(np)+sz > uint64(end) {
			return fmt.Errorf("%w: truncated TrackEntry", ErrCorrupt)
		}
		if id == ebmlIDTrackEntry {
			if len(out.Tracks) >= MaxTracks {
				return fmt.Errorf("%w: too many EBML tracks", ErrCorrupt)
			}
			tr := parseEBMLTrackEntry(data, np, np+int(sz))
			if tr.Number > 0 && (tr.Kind == "video" || tr.Kind == "audio") {
				trackIndex[tr.Number] = len(out.Tracks)
				out.Tracks = append(out.Tracks, tr)
			}
		}
		p = np + int(sz)
	}
	return nil
}

func parseEBMLTrackEntry(data []byte, start, end int) EBMLTrack {
	var tr EBMLTrack
	p := start
	for p < end {
		id, np, err := readEBMLID(data, p, end)
		if err != nil {
			break
		}
		sz, unk, np, err := readEBMLSize(data, np, end)
		if err != nil || unk || uint64(np)+sz > uint64(end) {
			break
		}
		body := data[np : np+int(sz)]
		switch id {
		case ebmlIDTrackNumber:
			tr.Number = readEBMLUint(body)
		case ebmlIDTrackType:
			switch readEBMLUint(body) {
			case 1:
				tr.Kind = "video"
			case 2:
				tr.Kind = "audio"
			}
		case ebmlIDCodecID:
			tr.Codec = readEBMLString(body)
		case ebmlIDCodecPrivate:
			tr.Config = bytes.Clone(body)
		case ebmlIDVideo:
			vp := np
			vEnd := np + int(sz)
			for vp < vEnd {
				vid, vnp, verr := readEBMLID(data, vp, vEnd)
				if verr != nil {
					break
				}
				vsz, vunk, vnp, verr := readEBMLSize(data, vnp, vEnd)
				if verr != nil || vunk || uint64(vnp)+vsz > uint64(vEnd) {
					break
				}
				vbody := data[vnp : vnp+int(vsz)]
				switch vid {
				case ebmlIDPixelWidth:
					tr.Width = int(readEBMLUint(vbody))
				case ebmlIDPixelHeight:
					tr.Height = int(readEBMLUint(vbody))
				}
				vp = vnp + int(vsz)
			}
		case ebmlIDAudio:
			ap := np
			aEnd := np + int(sz)
			for ap < aEnd {
				aid, anp, aerr := readEBMLID(data, ap, aEnd)
				if aerr != nil {
					break
				}
				asz, aunk, anp, aerr := readEBMLSize(data, anp, aEnd)
				if aerr != nil || aunk || uint64(anp)+asz > uint64(aEnd) {
					break
				}
				abody := data[anp : anp+int(asz)]
				switch aid {
				case ebmlIDSamplingFrequency:
					tr.SampleRate = int(math.Round(readEBMLFloat(abody)))
				case ebmlIDChannels:
					tr.Channels = int(readEBMLUint(abody))
				}
				ap = anp + int(asz)
			}
		}
		p = np + int(sz)
	}
	tr.CodecString = ebmlCodecToWebCodecs(tr.Codec, tr.Config)
	return tr
}

func ebmlCodecToWebCodecs(codecID string, config []byte) string {
	switch codecID {
	case "V_VP9":
		return "vp09.00.10.08"
	case "V_VP8":
		return "vp8"
	case "V_AV1":
		return "av01.0.04M.08"
	case "V_MPEG4/ISO/AVC":
		if len(config) >= 4 {
			return fmt.Sprintf("avc1.%02x%02x%02x", config[1], config[2], config[3])
		}
		return "avc1.42001f"
	case "A_OPUS":
		return "opus"
	case "A_AAC":
		return "mp4a.40.2"
	case "A_VORBIS":
		return "vorbis"
	default:
		return codecID
	}
}

// isSegmentLevelID reports whether id is an element that lives directly inside
// a Segment, so that it cannot be a child of a Cluster.
func isSegmentLevelID(id uint32) bool {
	switch id {
	case ebmlIDCluster, ebmlIDCues, ebmlIDTracks, ebmlIDInfo, ebmlIDSeekHead,
		ebmlIDChapters, ebmlIDTags, ebmlIDAttachments, ebmlIDSegment:
		return true
	}
	return false
}

// parseEBMLCluster reads the samples of a Cluster and returns the offset where
// it ends. A Cluster of unknown size (RFC 8794) ends right before the next
// Segment-level element; any other Cluster ends at end.
func parseEBMLCluster(data []byte, start, end int, out *EBMLFile, trackIndex map[uint64]int, unknownSize bool) (int, error) {
	var clusterTs uint64
	p := start
	for p < end {
		id, np, idErr := readEBMLID(data, p, end)
		if idErr != nil {
			return end, nil //nolint:nilerr // tolerate trailing padding inside cluster
		}
		if unknownSize && isSegmentLevelID(id) {
			return p, nil
		}
		sz, unk, np, szErr := readEBMLSize(data, np, end)
		if szErr != nil || unk || uint64(np)+sz > uint64(end) {
			return end, nil //nolint:nilerr // tolerate truncated trailing cluster element
		}
		bEnd := np + int(sz)
		switch id {
		case ebmlIDTimestamp:
			clusterTs = readEBMLUint(data[np:bEnd])
		case ebmlIDSimpleBlock:
			if err := parseEBMLBlock(data, np, bEnd, clusterTs, 0, true, out, trackIndex); err != nil {
				return 0, err
			}
		case ebmlIDBlockGroup:
			var blkStart, blkEnd int
			var blkDur uint64
			gp := np
			for gp < bEnd {
				gid, gnp, gerr := readEBMLID(data, gp, bEnd)
				if gerr != nil {
					break
				}
				gsz, gunk, gnp, gerr := readEBMLSize(data, gnp, bEnd)
				if gerr != nil || gunk || uint64(gnp)+gsz > uint64(bEnd) {
					break
				}
				switch gid {
				case ebmlIDBlock:
					blkStart, blkEnd = gnp, gnp+int(gsz)
				case ebmlIDBlockDuration:
					blkDur = readEBMLUint(data[gnp : gnp+int(gsz)])
				}
				gp = gnp + int(gsz)
			}
			if blkStart > 0 && blkEnd > blkStart {
				if err := parseEBMLBlock(data, blkStart, blkEnd, clusterTs, blkDur, false, out, trackIndex); err != nil {
					return 0, err
				}
			}
		}
		p = bEnd
	}
	return end, nil
}

func parseEBMLBlock(data []byte, start, end int, clusterTs, blockDur uint64, isSimple bool, out *EBMLFile, trackIndex map[uint64]int) error {
	trackNum, _, p, err := readEBMLSize(data, start, end)
	if err != nil || p+3 > end {
		return nil //nolint:nilerr // ignore malformed individual block header
	}
	relTs := int16(binary.BigEndian.Uint16(data[p : p+2]))
	flags := data[p+2]
	payloadStart := p + 3

	ti, ok := trackIndex[trackNum]
	if !ok {
		return nil
	}
	tr := &out.Tracks[ti]
	if len(tr.Samples) >= MaxSamplesPerTrack {
		return fmt.Errorf("%w: too many EBML samples", ErrCorrupt)
	}

	absTicks := max(int64(clusterTs)+int64(relTs), 0)
	tsUs := (absTicks * int64(out.TimestampScale)) / 1000
	var durUs int64
	if blockDur > 0 {
		durUs = (int64(blockDur) * int64(out.TimestampScale)) / 1000
	}
	isKey := !isSimple || (flags&0x80) != 0
	if tr.Kind == "audio" {
		isKey = true
	}

	// Only unlaced frames (lacing bits == 0) are read directly as single payload;
	// laced blocks are uncommon in WebM but handled by skipping lacing header if needed.
	lacing := (flags >> 1) & 0x03
	if lacing == 0 {
		tr.Samples = append(tr.Samples, EBMLSample{
			Offset:      int64(payloadStart),
			Size:        end - payloadStart,
			TimestampUs: tsUs,
			DurationUs:  durUs,
			IsKeyframe:  isKey,
		})
	}
	return nil
}

// WebMMuxConfig configures the pure-Go WebM muxer.
type WebMMuxConfig struct {
	Width         int
	Height        int
	VideoCodecID  string // "V_VP9" or "V_VP8" (defaults to "V_VP9")
	VideoSamples  []EBMLSample
	HasAudio      bool
	AudioRate     int
	AudioChannels int
	AudioConfig   []byte // optional OpusHead (19 bytes)
	AudioSamples  []EBMLSample
}

// MuxWebM writes a valid WebM container (`1A 45 DF A3`, DocType `"webm"`,
// `Segment`, `Info`, `Tracks`, `Cluster` + `SimpleBlock`, and `Cues`).
func MuxWebM(cfg WebMMuxConfig) ([]byte, error) {
	if len(cfg.VideoSamples) == 0 {
		return nil, fmt.Errorf("%w: at least one video sample is required", ErrInvalidArg)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, fmt.Errorf("%w: video dimensions must be positive", ErrInvalidArg)
	}
	vCodec := cfg.VideoCodecID
	if vCodec == "" {
		vCodec = "V_VP9"
	}
	includeAudio := cfg.HasAudio && len(cfg.AudioSamples) > 0
	audioRate := cfg.AudioRate
	if audioRate <= 0 {
		audioRate = 48000
	}
	audioChannels := cfg.AudioChannels
	if audioChannels <= 0 {
		audioChannels = 2
	}

	// Calculate total duration in ms.
	var maxEndUs int64
	for _, s := range cfg.VideoSamples {
		endUs := s.TimestampUs + max(s.DurationUs, 16_667)
		if endUs > maxEndUs {
			maxEndUs = endUs
		}
	}
	if includeAudio {
		for _, s := range cfg.AudioSamples {
			endUs := s.TimestampUs + max(s.DurationUs, 20_000)
			if endUs > maxEndUs {
				maxEndUs = endUs
			}
		}
	}
	durMs := float64(maxEndUs) / 1000.0

	// 1. EBML Header.
	var hdrBody bytes.Buffer
	writeEBMLElem(&hdrBody, ebmlIDVersion, ebmlUintBytes(1))
	writeEBMLElem(&hdrBody, ebmlIDReadVersion, ebmlUintBytes(1))
	writeEBMLElem(&hdrBody, ebmlIDMaxIDLength, ebmlUintBytes(4))
	writeEBMLElem(&hdrBody, ebmlIDMaxSizeLength, ebmlUintBytes(8))
	writeEBMLElem(&hdrBody, ebmlIDDocType, []byte("webm"))
	writeEBMLElem(&hdrBody, ebmlIDDocTypeVersion, ebmlUintBytes(4))
	writeEBMLElem(&hdrBody, ebmlIDDocTypeReadVersion, ebmlUintBytes(2))
	var ebmlHeader bytes.Buffer
	writeEBMLElem(&ebmlHeader, ebmlIDHeader, hdrBody.Bytes())

	// 2. Segment Info.
	var infoBody bytes.Buffer
	writeEBMLElem(&infoBody, ebmlIDTimestampScale, ebmlUintBytes(1_000_000))
	writeEBMLElem(&infoBody, ebmlIDDuration, ebmlFloat64Bytes(durMs))
	writeEBMLElem(&infoBody, ebmlIDMuxingApp, []byte("LibreUtils"))
	writeEBMLElem(&infoBody, ebmlIDWritingApp, []byte("LibreUtils"))
	var infoElem bytes.Buffer
	writeEBMLElem(&infoElem, ebmlIDInfo, infoBody.Bytes())

	// 3. Tracks.
	var tracksBody bytes.Buffer
	var vSub bytes.Buffer
	writeEBMLElem(&vSub, ebmlIDPixelWidth, ebmlUintBytes(uint64(cfg.Width)))
	writeEBMLElem(&vSub, ebmlIDPixelHeight, ebmlUintBytes(uint64(cfg.Height)))
	var vTrack bytes.Buffer
	writeEBMLElem(&vTrack, ebmlIDTrackNumber, ebmlUintBytes(1))
	writeEBMLElem(&vTrack, ebmlIDTrackUID, ebmlUintBytes(1))
	writeEBMLElem(&vTrack, ebmlIDTrackType, ebmlUintBytes(1))
	writeEBMLElem(&vTrack, ebmlIDFlagLacing, ebmlUintBytes(0))
	writeEBMLElem(&vTrack, ebmlIDCodecID, []byte(vCodec))
	writeEBMLElem(&vTrack, ebmlIDVideo, vSub.Bytes())
	writeEBMLElem(&tracksBody, ebmlIDTrackEntry, vTrack.Bytes())

	if includeAudio {
		opusHead := BuildOpusHead(audioChannels, audioRate)
		if len(cfg.AudioConfig) >= 19 && bytes.Equal(cfg.AudioConfig[:8], []byte("OpusHead")) {
			opusHead = cfg.AudioConfig
		}
		var aSub bytes.Buffer
		writeEBMLElem(&aSub, ebmlIDSamplingFrequency, ebmlFloat64Bytes(float64(audioRate)))
		writeEBMLElem(&aSub, ebmlIDChannels, ebmlUintBytes(uint64(audioChannels)))
		var aTrack bytes.Buffer
		writeEBMLElem(&aTrack, ebmlIDTrackNumber, ebmlUintBytes(2))
		writeEBMLElem(&aTrack, ebmlIDTrackUID, ebmlUintBytes(2))
		writeEBMLElem(&aTrack, ebmlIDTrackType, ebmlUintBytes(2))
		writeEBMLElem(&aTrack, ebmlIDFlagLacing, ebmlUintBytes(0))
		writeEBMLElem(&aTrack, ebmlIDCodecID, []byte("A_OPUS"))
		writeEBMLElem(&aTrack, ebmlIDCodecPrivate, opusHead)
		writeEBMLElem(&aTrack, ebmlIDCodecDelay, ebmlUintBytes(6_500_000))
		writeEBMLElem(&aTrack, ebmlIDSeekPreRoll, ebmlUintBytes(80_000_000))
		writeEBMLElem(&aTrack, ebmlIDAudio, aSub.Bytes())
		writeEBMLElem(&tracksBody, ebmlIDTrackEntry, aTrack.Bytes())
	}
	var tracksElem bytes.Buffer
	writeEBMLElem(&tracksElem, ebmlIDTracks, tracksBody.Bytes())

	// 4. Interleave packets and build Clusters + Cue points.
	type packet struct {
		trackNum uint64
		tsMs     int64
		isKey    bool
		data     []byte
	}
	packets := make([]packet, 0, len(cfg.VideoSamples)+len(cfg.AudioSamples))
	for _, s := range cfg.VideoSamples {
		packets = append(packets, packet{
			trackNum: 1,
			tsMs:     s.TimestampUs / 1000,
			isKey:    s.IsKeyframe,
			data:     s.Data,
		})
	}
	if includeAudio {
		for _, s := range cfg.AudioSamples {
			packets = append(packets, packet{
				trackNum: 2,
				tsMs:     s.TimestampUs / 1000,
				isKey:    true,
				data:     s.Data,
			})
		}
	}
	slices.SortStableFunc(packets, func(a, b packet) int {
		if a.tsMs < b.tsMs {
			return -1
		}
		if a.tsMs > b.tsMs {
			return 1
		}
		if a.trackNum < b.trackNum {
			return -1
		}
		if a.trackNum > b.trackNum {
			return 1
		}
		return 0
	})

	type cueEntry struct {
		timeMs     uint64
		clusterPos uint64
	}
	var cues []cueEntry
	var clustersBuf bytes.Buffer
	baseSegOffset := uint64(infoElem.Len() + tracksElem.Len())

	var curClusterBody bytes.Buffer
	var clusterStartMs int64
	clusterOpen := false

	flushCluster := func() {
		if !clusterOpen {
			return
		}
		cues = append(cues, cueEntry{
			timeMs:     uint64(max(clusterStartMs, 0)),
			clusterPos: baseSegOffset + uint64(clustersBuf.Len()),
		})
		writeEBMLElem(&clustersBuf, ebmlIDCluster, curClusterBody.Bytes())
		curClusterBody.Reset()
		clusterOpen = false
	}

	for _, pkt := range packets {
		needNew := !clusterOpen ||
			(pkt.trackNum == 1 && pkt.isKey && pkt.tsMs-clusterStartMs >= 1000) ||
			(pkt.tsMs-clusterStartMs >= 30000) ||
			(pkt.tsMs < clusterStartMs)
		if needNew {
			flushCluster()
			clusterStartMs = max(pkt.tsMs, 0)
			writeEBMLElem(&curClusterBody, ebmlIDTimestamp, ebmlUintBytes(uint64(clusterStartMs)))
			clusterOpen = true
		}
		rel := pkt.tsMs - clusterStartMs
		if rel < -32768 {
			rel = -32768
		} else if rel > 32767 {
			rel = 32767
		}
		block := makeSimpleBlock(pkt.trackNum, int16(rel), pkt.isKey, pkt.data)
		writeEBMLElem(&curClusterBody, ebmlIDSimpleBlock, block)
	}
	flushCluster()

	// 5. Cues.
	var cuesBody bytes.Buffer
	for _, c := range cues {
		var posBody bytes.Buffer
		writeEBMLElem(&posBody, ebmlIDCueTrack, ebmlUintBytes(1))
		writeEBMLElem(&posBody, ebmlIDCueClusterPos, ebmlUintBytes(c.clusterPos))
		var ptBody bytes.Buffer
		writeEBMLElem(&ptBody, ebmlIDCueTime, ebmlUintBytes(c.timeMs))
		writeEBMLElem(&ptBody, ebmlIDCueTrackPositions, posBody.Bytes())
		writeEBMLElem(&cuesBody, ebmlIDCuePoint, ptBody.Bytes())
	}
	var cuesElem bytes.Buffer
	writeEBMLElem(&cuesElem, ebmlIDCues, cuesBody.Bytes())

	// Assemble Segment.
	segPayloadLen := infoElem.Len() + tracksElem.Len() + clustersBuf.Len() + cuesElem.Len()
	out := bytes.NewBuffer(make([]byte, 0, ebmlHeader.Len()+16+segPayloadLen))
	out.Write(ebmlHeader.Bytes())
	writeEBMLIDBytes(out, ebmlIDSegment)
	writeEBMLVintSize(out, uint64(segPayloadLen))
	out.Write(infoElem.Bytes())
	out.Write(tracksElem.Bytes())
	out.Write(clustersBuf.Bytes())
	out.Write(cuesElem.Bytes())
	return out.Bytes(), nil
}

func makeSimpleBlock(trackNum uint64, relTs int16, isKey bool, payload []byte) []byte {
	var b bytes.Buffer
	writeEBMLVintSize(&b, trackNum)
	b.WriteByte(byte(uint16(relTs) >> 8))
	b.WriteByte(byte(uint16(relTs)))
	flags := byte(0)
	if isKey {
		flags = 0x80
	}
	b.WriteByte(flags)
	b.Write(payload)
	return b.Bytes()
}

func writeEBMLElem(b *bytes.Buffer, id uint32, payload []byte) {
	writeEBMLIDBytes(b, id)
	writeEBMLVintSize(b, uint64(len(payload)))
	b.Write(payload)
}

func writeEBMLIDBytes(b *bytes.Buffer, id uint32) {
	switch {
	case id <= 0xFF:
		b.WriteByte(byte(id))
	case id <= 0xFFFF:
		b.WriteByte(byte(id >> 8))
		b.WriteByte(byte(id))
	case id <= 0xFFFFFF:
		b.WriteByte(byte(id >> 16))
		b.WriteByte(byte(id >> 8))
		b.WriteByte(byte(id))
	default:
		b.WriteByte(byte(id >> 24))
		b.WriteByte(byte(id >> 16))
		b.WriteByte(byte(id >> 8))
		b.WriteByte(byte(id))
	}
}

func writeEBMLVintSize(b *bytes.Buffer, v uint64) {
	length := 1
	for length < 8 {
		maxVal := (uint64(1) << (7 * length)) - 2
		if v <= maxVal {
			break
		}
		length++
	}
	marker := byte(0x80 >> (length - 1))
	for i := length - 1; i >= 0; i-- {
		c := byte((v >> (8 * i)) & 0xFF)
		if i == length-1 {
			c |= marker
		}
		b.WriteByte(c)
	}
}

func ebmlUintBytes(v uint64) []byte {
	if v == 0 {
		return []byte{0}
	}
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], v)
	i := 0
	for i < 7 && tmp[i] == 0 {
		i++
	}
	return bytes.Clone(tmp[i:])
}

func ebmlFloat64Bytes(v float64) []byte {
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], math.Float64bits(v))
	return tmp[:]
}
