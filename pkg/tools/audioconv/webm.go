package audioconv

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
)

// ebmlVint encodes a data size in as few bytes as it fits.
func ebmlVint(n int) []byte {
	length := 1
	for n >= 1<<(7*uint(length))-1 {
		length++
	}
	b := make([]byte, length)
	for i := length - 1; i >= 0; i-- {
		b[i] = byte(n)
		n >>= 8
	}
	b[0] |= 0x80 >> uint(length-1)
	return b
}

// ebmlElem builds one element from its ID and body.
func ebmlElem(id uint32, body ...[]byte) []byte {
	var idBytes []byte
	for shift := 24; shift >= 0; shift -= 8 {
		if v := byte(id >> uint(shift)); v != 0 || len(idBytes) > 0 {
			idBytes = append(idBytes, v)
		}
	}
	size := 0
	for _, p := range body {
		size += len(p)
	}
	out := slices.Concat(idBytes, ebmlVint(size))
	for _, p := range body {
		out = append(out, p...)
	}
	return out
}

// ebmlUintBytes writes n in exactly width bytes.
func ebmlUintBytes(n uint64, width int) []byte {
	b := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		b[i] = byte(n)
		n >>= 8
	}
	return b
}

// ebmlMinUint writes n in as few bytes as it fits.
func ebmlMinUint(n uint64) []byte {
	width := 1
	for v := n >> 8; v != 0; v >>= 8 {
		width++
	}
	return ebmlUintBytes(n, width)
}

func ebmlFloat64(v float64) []byte {
	return binary.BigEndian.AppendUint64(nil, math.Float64bits(v))
}

// webmClusterMillis is the longest a cluster runs: block timestamps are
// relative and 16 bit, and players seek by cluster.
const webmClusterMillis = 5000

// MuxWebM writes the packets as a WebM file: one Opus track, clusters of
// about five seconds, a table of cues so players can seek, and, on the last
// block, how much of it a decoder drops.
func MuxWebM(s OpusStream) ([]byte, error) {
	total, err := s.validate()
	if err != nil {
		return nil, err
	}
	header := ebmlElem(0x1a45dfa3,
		ebmlElem(0x4286, []byte{1}), ebmlElem(0x42f7, []byte{1}), ebmlElem(0x42f2, []byte{4}), ebmlElem(0x42f3, []byte{8}),
		ebmlElem(0x4282, []byte("webm")), ebmlElem(0x4287, []byte{4}), ebmlElem(0x4285, []byte{2}))
	info := ebmlElem(0x1549a966,
		ebmlElem(0x2ad7b1, ebmlMinUint(1000000)),
		ebmlElem(0x4d80, []byte(opusVendor)), ebmlElem(0x5741, []byte(opusVendor)),
		ebmlElem(0x4489, ebmlFloat64(float64(s.Samples)/48)))
	delay := int64(s.PreSkip) * 1000000000 / 48000
	tracks := ebmlElem(0x1654ae6b, ebmlElem(0xae,
		ebmlElem(0xd7, []byte{1}), ebmlElem(0x73c5, []byte{1}), ebmlElem(0x83, []byte{2}), ebmlElem(0x9c, []byte{0}),
		ebmlElem(0x86, []byte("A_OPUS")),
		ebmlElem(0x56aa, ebmlMinUint(uint64(delay))), ebmlElem(0x56bb, ebmlMinUint(80000000)),
		ebmlElem(0x63a2, s.head()),
		ebmlElem(0xe1, ebmlElem(0xb5, ebmlFloat64(48000)), ebmlElem(0x9f, []byte{byte(s.Channels)}))))

	// Clusters, with the millisecond each starts at.
	type cluster struct {
		millis int
		body   []byte
	}
	var clusters []cluster
	var current []byte
	start, pos := 0, 0
	for i, p := range s.Packets {
		millis := pos / 48
		if current == nil || millis-start >= webmClusterMillis {
			if current != nil {
				clusters = append(clusters, cluster{start, current})
			}
			start = millis
			current = ebmlElem(0xe7, ebmlMinUint(uint64(millis)))
		}
		block := []byte{0x81}
		block = binary.BigEndian.AppendUint16(block, uint16(millis-start))
		if last := i == len(s.Packets)-1; last && total-s.PreSkip-s.Samples > 0 {
			block = append(block, 0)
			block = append(block, p...)
			padding := int64(total-s.PreSkip-s.Samples) * 1000000000 / 48000
			current = append(current, ebmlElem(0xa0, ebmlElem(0xa1, block), ebmlElem(0x75a2, ebmlMinUint(uint64(padding))))...)
		} else {
			block = append(block, 0x80)
			block = append(block, p...)
			current = append(current, ebmlElem(0xa3, block)...)
		}
		pos += OpusPacketSamples(p)
	}
	clusters = append(clusters, cluster{start, current})

	// The cues come before the clusters, so each one's position is known once
	// their own size is: they are written with fixed width numbers.
	cues := func(offset int) []byte {
		var points [][]byte
		for _, c := range clusters {
			points = append(points, ebmlElem(0xbb,
				ebmlElem(0xb3, ebmlUintBytes(uint64(c.millis), 4)),
				ebmlElem(0xb7, ebmlElem(0xf7, []byte{1}), ebmlElem(0xf1, ebmlUintBytes(uint64(offset), 4)))))
			offset += len(ebmlElem(0x1f43b675, c.body))
		}
		return ebmlElem(0x1c53bb6b, points...)
	}
	base := len(info) + len(tracks)
	size := len(cues(0))
	cueBytes := cues(base + size)
	out := append([]byte(nil), header...)
	segment := [][]byte{info, tracks, cueBytes}
	for _, c := range clusters {
		segment = append(segment, ebmlElem(0x1f43b675, c.body))
	}
	out = append(out, ebmlElem(0x18538067, segment...)...)
	return out, nil
}

// WebMInfo is what ReadWebM found in a WebM Opus file.
type WebMInfo struct {
	Channels, PreSkip int
	Packets           [][]byte
	// DiscardPadding is nanoseconds a decoder drops from the end, 0 if none.
	DiscardPadding int64
	Cues           int
	Clusters       int
	DurationMillis float64
}

// ReadWebM parses the files MuxWebM writes, checking the structure a player
// depends on: the DocType, the Opus track with its OpusHead, the cues, and
// that the cue positions lead to clusters.
func ReadWebM(b []byte) (*WebMInfo, error) {
	r := &reader{b: b, strict: true}
	info := &WebMInfo{}
	top := ebmlChildren(r, 0, len(b))
	if r.bad || len(top) != 2 || top[0].id != 0x1a45dfa3 || top[1].id != 0x18538067 {
		return nil, errors.New("not an EBML header followed by one segment")
	}
	docType := ""
	for _, e := range ebmlChildren(r, top[0].start, top[0].end) {
		if e.id == 0x4282 {
			docType = string(b[e.start:e.end])
		}
	}
	if docType != "webm" {
		return nil, fmt.Errorf("DocType is %q", docType)
	}
	seg := top[1]
	if seg.end != len(b) {
		return nil, errors.New("the segment does not end with the file")
	}
	codec := ""
	var cuePositions []int
	for _, e := range ebmlChildren(r, seg.start, seg.end) {
		switch e.id {
		case 0x1549a966:
			for _, k := range ebmlChildren(r, e.start, e.end) {
				if k.id == 0x4489 {
					info.DurationMillis = ebmlFloat(r, k)
				}
			}
		case 0x1654ae6b:
			for _, entry := range ebmlChildren(r, e.start, e.end) {
				for _, k := range ebmlChildren(r, entry.start, entry.end) {
					switch k.id {
					case 0x86:
						codec = string(b[k.start:k.end])
					case 0x63a2:
						head := b[k.start:k.end]
						if len(head) < 19 || string(head[:8]) != "OpusHead" {
							return nil, errors.New("CodecPrivate is not OpusHead")
						}
						info.Channels, info.PreSkip = int(head[9]), int(binary.LittleEndian.Uint16(head[10:]))
					}
				}
			}
		case 0x1c53bb6b:
			for _, point := range ebmlChildren(r, e.start, e.end) {
				info.Cues++
				for _, k := range ebmlChildren(r, point.start, point.end) {
					if k.id != 0xb7 {
						continue
					}
					for _, pos := range ebmlChildren(r, k.start, k.end) {
						if pos.id == 0xf1 {
							cuePositions = append(cuePositions, int(ebmlUint(r, pos)))
						}
					}
				}
			}
		case 0x1f43b675:
			if len(cuePositions) <= info.Clusters {
				return nil, errors.New("a cluster has no cue")
			}
			at := seg.start + cuePositions[info.Clusters]
			if at+5 > len(b) || string(b[at:at+4]) != "\x1f\x43\xb6\x75" {
				return nil, errors.New("a cue does not lead to a cluster")
			}
			if _, n := ebmlSize(r, at+4); at+4+n != e.start {
				return nil, errors.New("a cue does not lead to the start of a cluster")
			}
			info.Clusters++
			for _, k := range ebmlChildren(r, e.start, e.end) {
				switch k.id {
				case 0xa3, 0xa0:
					body := b[k.start:k.end]
					if k.id == 0xa0 {
						for _, g := range ebmlChildren(r, k.start, k.end) {
							switch g.id {
							case 0xa1:
								body = b[g.start:g.end]
							case 0x75a2:
								info.DiscardPadding = int64(ebmlUint(r, g))
							}
						}
					}
					if len(body) < 4 || body[0] != 0x81 {
						return nil, errors.New("bad block header")
					}
					info.Packets = append(info.Packets, body[4:])
				}
			}
		}
	}
	if r.bad || codec != "A_OPUS" || info.Channels == 0 || info.Clusters != len(cuePositions) || info.Cues != len(cuePositions) {
		return nil, errors.New("the track or the cues are incomplete")
	}
	return info, nil
}
