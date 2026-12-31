package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"time"
)

// EBML element IDs for Matroska / WebM.
const (
	ebmlIDHeader     uint32 = 0x1A45DFA3
	ebmlIDDocType    uint32 = 0x4282
	ebmlIDVoid       uint32 = 0xEC
	ebmlIDSegment    uint32 = 0x18538067
	ebmlIDSeekHead   uint32 = 0x114D9B74
	ebmlIDInfo       uint32 = 0x1549A966
	ebmlIDTracks     uint32 = 0x1654AE6B
	ebmlIDCues       uint32 = 0x1C53BB6B
	ebmlIDCluster    uint32 = 0x1F43B675
	ebmlIDTags       uint32 = 0x1254C367
	ebmlIDTag        uint32 = 0x7373
	ebmlIDSimpleTag  uint32 = 0x67C8
	ebmlIDTagName    uint32 = 0x45A3
	ebmlIDTagString  uint32 = 0x4487
	ebmlIDTitle      uint32 = 0x7BA9
	ebmlIDMuxingApp  uint32 = 0x4D80
	ebmlIDWritingApp uint32 = 0x5741
	ebmlIDDateUTC    uint32 = 0x4461
)

type ebmlElement struct {
	id      uint32
	start   int
	dataPos int
	end     int
	unknown bool
}

// readEBMLID reads a 1-to-4-byte EBML element ID (keeping the marker bit).
func readEBMLID(data []byte, pos, end int) (id uint32, width int, ok bool) {
	if pos >= end {
		return 0, 0, false
	}
	first := data[pos]
	if first == 0 {
		return 0, 0, false
	}
	switch {
	case first&0x80 != 0:
		width = 1
	case first&0x40 != 0:
		width = 2
	case first&0x20 != 0:
		width = 3
	case first&0x10 != 0:
		width = 4
	default:
		return 0, 0, false
	}
	if pos+width > end {
		return 0, 0, false
	}
	for i := range width {
		id = id<<8 | uint32(data[pos+i])
	}
	return id, width, true
}

// readEBMLSize reads a 1-to-8-byte EBML VINT data size.
func readEBMLSize(data []byte, pos, end int) (size uint64, width int, unknown, ok bool) {
	if pos >= end {
		return 0, 0, false, false
	}
	first := data[pos]
	if first == 0 {
		return 0, 0, false, false
	}
	mask := byte(0x80)
	for width = 1; width <= 8; width++ {
		if first&mask != 0 {
			break
		}
		mask >>= 1
	}
	if width > 8 || pos+width > end {
		return 0, 0, false, false
	}
	size = uint64(first &^ mask)
	allOnes := uint64(mask) - 1
	for i := 1; i < width; i++ {
		size = size<<8 | uint64(data[pos+i])
		allOnes = allOnes<<8 | 0xFF
	}
	return size, width, size == allOnes, true
}

func readEBMLElement(data []byte, pos, limit int) (ebmlElement, error) {
	id, idW, ok := readEBMLID(data, pos, limit)
	if !ok {
		return ebmlElement{}, fmt.Errorf("%w: invalid EBML element ID at offset %d", ErrMalformedFile, pos)
	}
	size, szW, unknown, ok := readEBMLSize(data, pos+idW, limit)
	if !ok {
		return ebmlElement{}, fmt.Errorf("%w: invalid EBML element size at offset %d", ErrMalformedFile, pos)
	}
	dataPos := pos + idW + szW
	if unknown {
		return ebmlElement{id: id, start: pos, dataPos: dataPos, end: limit, unknown: true}, nil
	}
	if size > uint64(limit-dataPos) {
		return ebmlElement{}, fmt.Errorf("%w: EBML element 0x%X runs past container end", ErrMalformedFile, id)
	}
	return ebmlElement{id: id, start: pos, dataPos: dataPos, end: dataPos + int(size)}, nil
}

// encodeEBMLVoid builds an EBML Void (0xEC) element of exact total byte length n (n >= 2).
func encodeEBMLVoid(n int) ([]byte, error) {
	if n < 2 {
		return nil, fmt.Errorf("%w: cannot encode EBML Void of %d bytes", ErrMalformedFile, n)
	}
	for w := 1; w <= 8; w++ {
		payloadLen := n - 1 - w
		if payloadLen < 0 {
			continue
		}
		maxPayload := (uint64(1) << (7 * w)) - 2 // all-1s is reserved for unknown size
		if uint64(payloadLen) <= maxPayload {
			out := make([]byte, n)
			out[0] = byte(ebmlIDVoid)
			v := (uint64(1) << (7 * w)) | uint64(payloadLen)
			for i := w - 1; i >= 0; i-- {
				out[1+i] = byte(v)
				v >>= 8
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("%w: EBML Void size %d out of range", ErrMalformedFile, n)
}

func detectEBMLFormat(data []byte) Format {
	hdr, err := readEBMLElement(data, 0, len(data))
	if err != nil || hdr.id != ebmlIDHeader || hdr.unknown {
		return FormatUnknown
	}
	for pos := hdr.dataPos; pos < hdr.end; {
		child, err := readEBMLElement(data, pos, hdr.end)
		if err != nil || child.unknown {
			return FormatUnknown
		}
		if child.id == ebmlIDDocType {
			dt := string(bytes.TrimRight(data[child.dataPos:child.end], "\x00"))
			switch dt {
			case "webm":
				return FormatWebM
			case "matroska":
				return FormatMKV
			default:
				return FormatUnknown
			}
		}
		pos = child.end
	}
	return FormatUnknown
}

// mkvEpoch is 2001-01-01T00:00:00Z, the Matroska DateUTC epoch.
var mkvEpoch = time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)

func formatMKVDateUTC(b []byte) string {
	if len(b) != 8 {
		return ""
	}
	ns := int64(binary.BigEndian.Uint64(b))
	t := mkvEpoch.Add(time.Duration(ns))
	return t.UTC().Format("2006-01-02 15:04:05 UTC")
}

// scrubMKV cleans Matroska (MKV) and WebM files IN-PLACE by replacing private
// Segment/Info fields (Title, MuxingApp, WritingApp, DateUTC) and Segment/Tags
// with exact-size EBML Void (0xEC) elements. SeekHead, Cues, Tracks and Cluster
// byte offsets remain 100% untouched.
func scrubMKV(data []byte, rep *Report) ([]byte, error) {
	edit := newInPlaceEdit(data)
	var protected []span

	hdr, err := readEBMLElement(data, 0, len(data))
	if err != nil || hdr.id != ebmlIDHeader || hdr.unknown {
		return nil, fmt.Errorf("%w: missing EBML header", ErrMalformedFile)
	}
	protected = append(protected, span{hdr.start, hdr.end})

	foundSegment := false
	for pos := hdr.end; pos < len(data); {
		el, err := readEBMLElement(data, pos, len(data))
		if err != nil {
			return nil, err
		}
		pos = el.end
		if el.id != ebmlIDSegment {
			continue
		}
		foundSegment = true
		if err := scrubMKVSegment(data, el, edit, rep, &protected); err != nil {
			return nil, err
		}
	}
	if !foundSegment {
		return nil, fmt.Errorf("%w: MKV/WebM file has no Segment element", ErrMalformedFile)
	}

	changed, err := edit.verify(data, protected)
	if err != nil {
		return nil, err
	}
	rep.MetadataBytesCleared = changed
	return edit.out, nil
}

func scrubMKVSegment(data []byte, seg ebmlElement, edit *inPlaceEdit, rep *Report, protected *[]span) error {
	const maxTopElements = 2_000_000
	count := 0
	for pos := seg.dataPos; pos < seg.end; {
		if count++; count > maxTopElements {
			return fmt.Errorf("%w: too many MKV elements", ErrMalformedFile)
		}
		el, err := readEBMLElement(data, pos, seg.end)
		if err != nil {
			return err
		}
		if el.unknown && el.id != ebmlIDCluster {
			return fmt.Errorf("%w: unsupported unknown-size MKV element 0x%X", ErrMalformedFile, el.id)
		}
		pos = el.end

		switch el.id {
		case ebmlIDCluster, ebmlIDTracks, ebmlIDCues, ebmlIDSeekHead:
			*protected = append(*protected, span{el.start, el.end})
		case ebmlIDInfo:
			if err := scrubMKVInfo(data, el, edit, rep); err != nil {
				return err
			}
		case ebmlIDTags:
			extractMKVTags(data, el, rep)
			voidBytes, err := encodeEBMLVoid(el.end - el.start)
			if err != nil {
				return err
			}
			edit.write(el.start, voidBytes)
			rep.removed("Segment/Tags")
		case ebmlIDVoid:
			if n := edit.fill(el.dataPos, el.end, 0); n > 0 {
				rep.removed("EBML Void (leftover padding)")
				rep.addEntry("Container", "Void padding", formatByteSummary("Non-zero padding cleared", n))
			}
		}
	}
	return nil
}

func scrubMKVInfo(data []byte, info ebmlElement, edit *inPlaceEdit, rep *Report) error {
	for pos := info.dataPos; pos < info.end; {
		el, err := readEBMLElement(data, pos, info.end)
		if err != nil {
			return err
		}
		pos = el.end
		payload := data[el.dataPos:el.end]

		var category, tag, value string
		switch el.id {
		case ebmlIDTitle:
			category, tag, value = "Document", "Title", string(payload)
		case ebmlIDMuxingApp:
			category, tag, value = "Software", "MuxingApp", string(payload)
		case ebmlIDWritingApp:
			category, tag, value = "Software", "WritingApp", string(payload)
		case ebmlIDDateUTC:
			category, tag, value = "Dates", "DateUTC", formatMKVDateUTC(payload)
		case ebmlIDVoid:
			if n := edit.fill(el.dataPos, el.end, 0); n > 0 {
				rep.removed("Info/Void (leftover padding)")
				rep.addEntry("Container", "Info Void padding", formatByteSummary("Non-zero padding cleared", n))
			}
			continue
		default:
			continue
		}

		voidBytes, err := encodeEBMLVoid(el.end - el.start)
		if err != nil {
			return err
		}
		edit.write(el.start, voidBytes)
		rep.removed("Info/%s", tag)
		if value != "" {
			rep.addEntry(category, tag, value)
		}
	}
	return nil
}

func extractMKVTags(data []byte, tags ebmlElement, rep *Report) {
	before := len(rep.Entries)
	for pos := tags.dataPos; pos < tags.end; {
		tagEl, err := readEBMLElement(data, pos, tags.end)
		if err != nil {
			break
		}
		pos = tagEl.end
		if tagEl.id != ebmlIDTag {
			continue
		}
		extractMKVSimpleTags(data, tagEl, 0, rep)
	}
	if len(rep.Entries) == before {
		rep.addEntry("Container", "Segment/Tags", formatByteSummary("Matroska tags", tags.end-tags.start))
	}
}

func extractMKVSimpleTags(data []byte, parent ebmlElement, depth int, rep *Report) {
	if depth > 8 {
		return
	}
	for pos := parent.dataPos; pos < parent.end; {
		el, err := readEBMLElement(data, pos, parent.end)
		if err != nil {
			break
		}
		pos = el.end
		if el.id != ebmlIDSimpleTag {
			continue
		}
		var name, val string
		for sp := el.dataPos; sp < el.end; {
			sub, err := readEBMLElement(data, sp, el.end)
			if err != nil {
				break
			}
			sp = sub.end
			switch sub.id {
			case ebmlIDTagName:
				name = string(data[sub.dataPos:sub.end])
			case ebmlIDTagString:
				val = string(data[sub.dataPos:sub.end])
			case ebmlIDSimpleTag:
				extractMKVSimpleTags(data, sub, depth+1, rep)
			}
		}
		if name != "" && val != "" {
			rep.addEntry(vorbisTagCategory(name), name, val)
		}
	}
}
