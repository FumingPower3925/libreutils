package metadatascrubber

import (
	"encoding/binary"
	"fmt"
)

func isTIFF(data []byte) bool {
	if len(data) < 8 {
		return false
	}
	return (data[0] == 'I' && data[1] == 'I' && data[2] == 0x2A && data[3] == 0x00) ||
		(data[0] == 'M' && data[1] == 'M' && data[2] == 0x00 && data[3] == 0x2A)
}

// tiffPrivateTags lists IFD tags carrying identifying metadata that can be
// safely removed without affecting image decoding, dimensions, colour or
// orientation.
var tiffPrivateTags = map[uint16]string{
	0x010E: "ImageDescription",
	0x010F: "Make",
	0x0110: "Model",
	0x0131: "Software",
	0x0132: "DateTime",
	0x013B: "Artist",
	0x013C: "HostComputer",
	0x02BC: "XMP",
	0x8298: "Copyright",
	0x83BB: "IPTC",
	0x8649: "Photoshop IRB",
	0x8769: "ExifIFD",
	0x8825: "GPSIFD",
}

func scrubTIFF(data []byte, rep *Report) ([]byte, error) {
	if !isTIFF(data) {
		return nil, fmt.Errorf("%w: missing TIFF header", ErrMalformedFile)
	}
	var order binary.ByteOrder = binary.LittleEndian
	if data[0] == 'M' {
		order = binary.BigEndian
	}

	firstIFD := uint64(order.Uint32(data[4:8]))
	if firstIFD < 8 || firstIFD+2 > uint64(len(data)) {
		return nil, fmt.Errorf("%w: invalid TIFF IFD0 offset", ErrMalformedFile)
	}

	// Extract exact metadata values before scrubbing.
	extractEXIF(data, rep, true)

	edit := newInPlaceEdit(data)
	var protected []span
	var ifdSpans []span
	var toZero []span
	visited := map[uint64]bool{}

	for ifdOff := firstIFD; ifdOff != 0; {
		if ifdOff < 8 || ifdOff+2 > uint64(len(data)) || visited[ifdOff] {
			return nil, fmt.Errorf("%w: invalid TIFF IFD offset %d", ErrMalformedFile, ifdOff)
		}
		visited[ifdOff] = true
		count := int(order.Uint16(data[ifdOff : ifdOff+2]))
		if count > maxIFDEntries {
			return nil, fmt.Errorf("%w: TIFF IFD has too many entries (%d)", ErrMalformedFile, count)
		}
		tableEnd := ifdOff + 2 + uint64(12*count) + 4
		if tableEnd > uint64(len(data)) {
			return nil, fmt.Errorf("%w: truncated TIFF IFD", ErrMalformedFile)
		}

		// First collect image data spans (strips/tiles/ICC) in this IFD so
		// nothing we zero can ever overlap image pixels or colour profiles.
		var stripOffs, stripCounts, tileOffs, tileCounts []uint64
		var keptEntries [][]byte
		removedHere := false
		var subIFDs []uint64

		base := int(ifdOff) + 2
		for i := range count {
			pos := base + 12*i
			entry := data[pos : pos+12]
			tag := order.Uint16(entry[0:2])
			typ := order.Uint16(entry[2:4])
			cnt := order.Uint32(entry[4:8])

			switch tag {
			case 0x0111: // StripOffsets
				stripOffs = readTIFFUintArray(data, order, entry)
			case 0x0117: // StripByteCounts
				stripCounts = readTIFFUintArray(data, order, entry)
			case 0x0144: // TileOffsets
				tileOffs = readTIFFUintArray(data, order, entry)
			case 0x0145: // TileByteCounts
				tileCounts = readTIFFUintArray(data, order, entry)
			case 0x8773: // ICCProfile
				if s, ok := tiffExternalSpan(data, order, typ, cnt, entry[8:12]); ok {
					protected = append(protected, s)
				}
				rep.kept(keptICCLabel)
				rep.addKeptEntry("Color", "ICC Profile", formatByteSummary("Embedded colour profile", int(cnt)))
			case exifOrientationTag:
				if typ == exifTypeShort && cnt == 1 {
					if v := int(order.Uint16(entry[8:10])); v >= 2 && v <= 8 {
						rep.kept(keptOrientationLabel)
						rep.addKeptEntry("Camera", "Orientation", orientationDesc(v))
					}
				}
			}

			if label, drop := tiffPrivateTags[tag]; drop {
				removedHere = true
				rep.removed("TIFF %s", label)
				if tag == 0x8769 || tag == 0x8825 {
					if v, ok := exifUint32(order, typ, cnt, entry[8:12]); ok && v >= 8 {
						subIFDs = append(subIFDs, uint64(v))
					}
				} else if s, ok := tiffExternalSpan(data, order, typ, cnt, entry[8:12]); ok {
					toZero = append(toZero, s)
				}
				continue
			}
			keptEntries = append(keptEntries, entry)
		}

		// Record protected image data spans.
		for i := 0; i < min(len(stripOffs), len(stripCounts)); i++ {
			if stripOffs[i] <= uint64(len(data)) && stripCounts[i] <= uint64(len(data))-stripOffs[i] {
				protected = append(protected, span{int(stripOffs[i]), int(stripOffs[i] + stripCounts[i])})
			}
		}
		for i := 0; i < min(len(tileOffs), len(tileCounts)); i++ {
			if tileOffs[i] <= uint64(len(data)) && tileCounts[i] <= uint64(len(data))-tileOffs[i] {
				protected = append(protected, span{int(tileOffs[i]), int(tileOffs[i] + tileCounts[i])})
			}
		}

		// Collect ExifIFD / GPSIFD spans to zero.
		subVisited := map[uint64]bool{}
		for _, subOff := range subIFDs {
			collectTIFFSubIFDSpans(data, order, subOff, subVisited, &toZero)
		}

		nextPos := base + 12*count
		nextIFD := uint64(order.Uint32(data[nextPos : nextPos+4]))

		if removedHere {
			var buf [2]byte
			order.PutUint16(buf[:], uint16(len(keptEntries)))
			edit.write(int(ifdOff), buf[:])
			writePos := base
			for _, e := range keptEntries {
				edit.write(writePos, e)
				writePos += 12
			}
			var nextBuf [4]byte
			order.PutUint32(nextBuf[:], uint32(nextIFD))
			edit.write(writePos, nextBuf[:])
			writePos += 4
			edit.fill(writePos, int(tableEnd), 0)
		}
		// Keep the remaining IFD table out of external value zeroing.
		ifdSpans = append(ifdSpans, span{int(ifdOff), int(ifdOff) + 2 + 12*len(keptEntries) + 4})
		ifdOff = nextIFD
	}

	// Protect the 8-byte TIFF file header.
	protected = append(protected, span{0, 8})

	// Zero external metadata spans only where they do not overlap any protected or IFD span.
	for _, s := range toZero {
		if !overlapsAny(s, protected) && !overlapsAny(s, ifdSpans) {
			edit.fill(s.start, s.end, 0)
		}
	}

	changed, err := edit.verify(data, protected)
	if err != nil {
		return nil, err
	}
	rep.MetadataBytesCleared = changed
	return edit.out, nil
}

func tiffExternalSpan(data []byte, order binary.ByteOrder, typ uint16, cnt uint32, valField []byte) (span, bool) {
	unit := exifTypeSize(typ)
	if unit == 0 {
		return span{}, false
	}
	total := uint64(cnt) * uint64(unit)
	if total <= 4 || total > uint64(len(data)) {
		return span{}, false
	}
	off := uint64(order.Uint32(valField[:4]))
	if off < 8 || off > uint64(len(data)) || total > uint64(len(data))-off {
		return span{}, false
	}
	return span{int(off), int(off + total)}, true
}

func readTIFFUintArray(data []byte, order binary.ByteOrder, entry []byte) []uint64 {
	typ := order.Uint16(entry[2:4])
	cnt := order.Uint32(entry[4:8])
	if cnt == 0 || cnt > 65536 {
		return nil
	}
	var unit int
	switch typ {
	case 3:
		unit = 2
	case 4:
		unit = 4
	default:
		return nil
	}
	total := uint64(cnt) * uint64(unit)
	var raw []byte
	if total <= 4 {
		raw = entry[8 : 8+int(total)]
	} else {
		off := uint64(order.Uint32(entry[8:12]))
		if off > uint64(len(data)) || total > uint64(len(data))-off {
			return nil
		}
		raw = data[off : off+total]
	}
	out := make([]uint64, cnt)
	for i := range cnt {
		if unit == 2 {
			out[i] = uint64(order.Uint16(raw[2*i : 2*i+2]))
		} else {
			out[i] = uint64(order.Uint32(raw[4*i : 4*i+4]))
		}
	}
	return out
}

func collectTIFFSubIFDSpans(data []byte, order binary.ByteOrder, off uint64, visited map[uint64]bool, out *[]span) {
	if off < 8 || off+2 > uint64(len(data)) || visited[off] {
		return
	}
	visited[off] = true
	count := int(order.Uint16(data[off : off+2]))
	if count > maxIFDEntries {
		return
	}
	tableEnd := off + 2 + uint64(12*count) + 4
	if tableEnd > uint64(len(data)) {
		return
	}
	*out = append(*out, span{int(off), int(tableEnd)})
	base := int(off) + 2
	for i := range count {
		pos := base + 12*i
		typ := order.Uint16(data[pos+2 : pos+4])
		cnt := order.Uint32(data[pos+4 : pos+8])
		if s, ok := tiffExternalSpan(data, order, typ, cnt, data[pos+8:pos+12]); ok {
			*out = append(*out, s)
		}
	}
}

func overlapsAny(s span, protected []span) bool {
	for _, p := range protected {
		if s.start < p.end && p.start < s.end {
			return true
		}
	}
	return false
}
