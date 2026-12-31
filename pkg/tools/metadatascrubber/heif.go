package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

type heifMetaKind uint8

const (
	heifMetaNone heifMetaKind = iota
	heifMetaExif
	heifMetaXMP
)

type heifItemLoc struct {
	itemID             uint32
	constructionMethod uint8
	dataRefIndex       uint16
	extents            []span
}

// scrubHEIF safely scrubs HEIC/HEIF and AVIF files IN-PLACE by locating Exif
// and XMP items via meta -> iinf + iloc and overwriting ONLY those payload byte
// ranges with exact-length neutral padding (zeros for Exif, ASCII spaces for
// XMP). The meta box is never resized or removed, so every iloc/mdat image
// offset and irot/colr property stays 100% intact.
func scrubHEIF(data []byte, rep *Report) ([]byte, error) {
	edit := newInPlaceEdit(data)
	var metaBox *mp4Box
	var protected []span

	for pos := 0; pos < len(data); {
		b, err := readMP4Box(data, pos, len(data))
		if err != nil {
			return nil, fmt.Errorf("%w: invalid HEIF/AVIF box structure: %w", ErrMalformedFile, err)
		}
		pos = b.end
		switch b.kind {
		case "meta":
			cp := b
			metaBox = &cp
		case "free", "skip":
			body := span{b.start + b.header, b.end}
			if n := edit.fill(body.start, body.end, 0); n > 0 {
				rep.removed("%s (leftover data in padding)", b.kind)
				rep.addEntry("Container", b.kind+" padding", formatByteSummary("Non-zero padding cleared", n))
			}
		case "uuid":
			if b.end-b.start-b.header >= 16 {
				id := hex.EncodeToString(data[b.start+b.header : b.start+b.header+16])
				if label, ok := mp4MetadataUUIDs[id]; ok {
					payload := data[b.start+b.header+16 : b.end]
					switch label {
					case "XMP":
						extractXMP(payload, rep)
					case "EXIF":
						extractEXIF(payload, rep, false)
					case "IPTC":
						extractIPTC(payload, rep)
					}
					edit.write(b.start+4, []byte("free"))
					edit.fill(b.start+b.header, b.end, 0)
					rep.removed("uuid (%s)", label)
				}
			}
		}
	}

	if metaBox == nil {
		return nil, fmt.Errorf("%w: HEIF/AVIF file has no meta box", ErrMalformedFile)
	}
	metaBody := span{metaBox.start + metaBox.header, metaBox.end}
	if metaBody.len() < 4 {
		return nil, fmt.Errorf("%w: truncated meta box", ErrMalformedFile)
	}
	// meta is a FullBox (4-byte version/flags).
	var iinfBox, ilocBox, idatBox, iprpBox *mp4Box
	for pos := metaBody.start + 4; pos < metaBody.end; {
		b, err := readMP4Box(data, pos, metaBody.end)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid box inside meta: %w", ErrMalformedFile, err)
		}
		pos = b.end
		cp := b
		switch b.kind {
		case "iinf":
			iinfBox = &cp
		case "iloc":
			ilocBox = &cp
		case "idat":
			idatBox = &cp
		case "iprp":
			iprpBox = &cp
		}
	}

	if iprpBox != nil {
		inspectHEIFProperties(data, *iprpBox, rep)
	}

	metaItems := map[uint32]heifMetaKind{}
	if iinfBox != nil {
		var err error
		metaItems, err = parseHEIFIinf(data, *iinfBox)
		if err != nil {
			return nil, err
		}
	}

	if len(metaItems) > 0 {
		if ilocBox == nil {
			return nil, fmt.Errorf("%w: HEIF/AVIF declares metadata items without an iloc box", ErrMalformedFile)
		}
		var idatBody span
		hasIdat := idatBox != nil
		if hasIdat {
			idatBody = span{idatBox.start + idatBox.header, idatBox.end}
		}
		locs, err := parseHEIFIloc(data, *ilocBox, idatBody, hasIdat, metaItems)
		if err != nil {
			return nil, err
		}

		// Protect all non-metadata item extents first.
		var metaSpans []span
		for _, loc := range locs {
			if metaItems[loc.itemID] == heifMetaNone {
				protected = append(protected, loc.extents...)
			}
		}

		// Process metadata items.
		for _, loc := range locs {
			kind := metaItems[loc.itemID]
			if kind == heifMetaNone {
				continue
			}
			for _, ext := range loc.extents {
				if overlapsAny(ext, protected) || overlapsAny(ext, metaSpans) {
					return nil, fmt.Errorf("%w: HEIF/AVIF metadata extent overlaps another item", ErrMalformedFile)
				}
				metaSpans = append(metaSpans, ext)
			}
			// Reassemble payload across extents for exact value inspection.
			var combined bytes.Buffer
			for _, ext := range loc.extents {
				combined.Write(data[ext.start:ext.end])
			}
			payload := combined.Bytes()

			switch kind {
			case heifMetaExif:
				changed := 0
				for _, ext := range loc.extents {
					changed += edit.fill(ext.start, ext.end, 0)
				}
				if changed > 0 {
					rep.removed("EXIF item")
					extractHEIFExif(payload, rep)
				}
			case heifMetaXMP:
				changed := 0
				for _, ext := range loc.extents {
					changed += edit.fill(ext.start, ext.end, ' ')
				}
				if changed > 0 {
					rep.removed("XMP item")
					extractXMP(payload, rep)
				}
			}
		}
	}

	changed, err := edit.verify(data, protected)
	if err != nil {
		return nil, err
	}
	rep.MetadataBytesCleared = changed
	return edit.out, nil
}

// extractHEIFExif parses an ISO/IEC 23008-12 Exif item: 4-byte BE offset to
// the TIFF header (often 0 or 6 for "Exif\x00\x00"), followed by the TIFF data.
func extractHEIFExif(payload []byte, rep *Report) {
	if len(payload) < 12 {
		return
	}
	tiffOff := uint64(binary.BigEndian.Uint32(payload[:4]))
	if 4+tiffOff >= uint64(len(payload)) {
		return
	}
	tiff := payload[4+tiffOff:]
	before := len(rep.Entries)
	extractEXIF(tiff, rep, false)
	if len(rep.Entries) == before {
		rep.addEntry("Camera", "EXIF", formatByteSummary("EXIF payload", len(payload)))
	}
}

func inspectHEIFProperties(data []byte, iprp mp4Box, rep *Report) {
	for pos := iprp.start + iprp.header; pos < iprp.end; {
		b, err := readMP4Box(data, pos, iprp.end)
		if err != nil {
			return
		}
		pos = b.end
		if b.kind != "ipco" {
			continue
		}
		for p := b.start + b.header; p < b.end; {
			prop, err := readMP4Box(data, p, b.end)
			if err != nil {
				return
			}
			p = prop.end
			body := data[prop.start+prop.header : prop.end]
			switch prop.kind {
			case "irot":
				if len(body) >= 1 {
					angle := int(body[0]&0x03) * 90
					if angle != 0 {
						rep.kept(keptOrientationLabel)
						rep.addKeptEntry("Camera", "Rotation (irot)", fmt.Sprintf("%d° CCW preserved", angle))
					}
				}
			case "colr":
				if len(body) >= 4 && (string(body[:4]) == "rICC" || string(body[:4]) == "prof") {
					rep.kept(keptICCLabel)
					rep.addKeptEntry("Color", "ICC Profile", formatByteSummary("Embedded colour profile", len(body)-4))
				}
			}
		}
	}
}

func parseHEIFIinf(data []byte, iinf mp4Box) (map[uint32]heifMetaKind, error) {
	body := data[iinf.start+iinf.header : iinf.end]
	if len(body) < 6 {
		return nil, fmt.Errorf("%w: truncated iinf box", ErrMalformedFile)
	}
	ver := body[0]
	var count uint32
	pos := 4
	if ver == 0 {
		count = uint32(binary.BigEndian.Uint16(body[pos : pos+2]))
		pos += 2
	} else {
		if len(body) < 8 {
			return nil, fmt.Errorf("%w: truncated iinf box", ErrMalformedFile)
		}
		count = binary.BigEndian.Uint32(body[pos : pos+4])
		pos += 4
	}

	items := map[uint32]heifMetaKind{}
	absStart := iinf.start + iinf.header
	for i := uint32(0); i < count && absStart+pos < iinf.end; i++ {
		infe, err := readMP4Box(data, absStart+pos, iinf.end)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid infe box: %w", ErrMalformedFile, err)
		}
		pos = infe.end - absStart
		if infe.kind != "infe" {
			continue
		}
		ib := data[infe.start+infe.header : infe.end]
		if len(ib) < 8 {
			continue
		}
		iVer := ib[0]
		switch iVer {
		case 0, 1:
			itemID := uint32(binary.BigEndian.Uint16(ib[4:6]))
			// item_name\0, content_type\0
			rest := ib[8:]
			if z := bytes.IndexByte(rest, 0); z >= 0 {
				rest = rest[z+1:]
				if z2 := bytes.IndexByte(rest, 0); z2 >= 0 {
					ct := strings.ToLower(string(rest[:z2]))
					switch ct {
					case "application/rdf+xml":
						items[itemID] = heifMetaXMP
					case "image/exif":
						items[itemID] = heifMetaExif
					}
				}
			}
		case 2, 3:
			var itemID uint32
			off := 4
			if iVer == 2 {
				if len(ib) < 12 {
					continue
				}
				itemID = uint32(binary.BigEndian.Uint16(ib[off : off+2]))
				off += 2
			} else {
				if len(ib) < 14 {
					continue
				}
				itemID = binary.BigEndian.Uint32(ib[off : off+4])
				off += 4
			}
			off += 2 // item_protection_index
			itemType := string(ib[off : off+4])
			off += 4
			switch itemType {
			case "Exif":
				items[itemID] = heifMetaExif
			case "mime":
				rest := ib[off:]
				// item_name\0, content_type\0
				if z := bytes.IndexByte(rest, 0); z >= 0 {
					rest = rest[z+1:]
					ctBytes := rest
					if z2 := bytes.IndexByte(rest, 0); z2 >= 0 {
						ctBytes = rest[:z2]
					}
					if strings.EqualFold(string(ctBytes), "application/rdf+xml") {
						items[itemID] = heifMetaXMP
					}
				}
			}
		}
	}
	return items, nil
}

func readBEUint(b []byte, size int) uint64 {
	var v uint64
	for i := range size {
		v = v<<8 | uint64(b[i])
	}
	return v
}

func validIlocSize(s int) bool {
	return s == 0 || s == 4 || s == 8
}

func parseHEIFIloc(data []byte, iloc mp4Box, idatBody span, hasIdat bool, metaItems map[uint32]heifMetaKind) ([]heifItemLoc, error) {
	body := data[iloc.start+iloc.header : iloc.end]
	if len(body) < 8 {
		return nil, fmt.Errorf("%w: truncated iloc box", ErrMalformedFile)
	}
	ver := body[0]
	if ver > 2 {
		return nil, fmt.Errorf("%w: unsupported HEIF/AVIF iloc version %d", ErrUnsupportedFormat, ver)
	}
	offSize := int(body[4] >> 4)
	lenSize := int(body[4] & 0x0F)
	baseOffSize := int(body[5] >> 4)
	idxSize := 0
	if ver == 1 || ver == 2 {
		idxSize = int(body[5] & 0x0F)
	}
	if !validIlocSize(offSize) || !validIlocSize(lenSize) || !validIlocSize(baseOffSize) || !validIlocSize(idxSize) {
		return nil, fmt.Errorf("%w: invalid iloc field sizes", ErrMalformedFile)
	}

	pos := 6
	var itemCount uint32
	if ver < 2 {
		if pos+2 > len(body) {
			return nil, fmt.Errorf("%w: truncated iloc item count", ErrMalformedFile)
		}
		itemCount = uint32(binary.BigEndian.Uint16(body[pos : pos+2]))
		pos += 2
	} else {
		if pos+4 > len(body) {
			return nil, fmt.Errorf("%w: truncated iloc item count", ErrMalformedFile)
		}
		itemCount = binary.BigEndian.Uint32(body[pos : pos+4])
		pos += 4
	}
	if itemCount > 65536 {
		return nil, fmt.Errorf("%w: too many iloc items (%d)", ErrMalformedFile, itemCount)
	}

	locs := make([]heifItemLoc, 0, itemCount)
	for range itemCount {
		var loc heifItemLoc
		if ver < 2 {
			if pos+2 > len(body) {
				return nil, fmt.Errorf("%w: truncated iloc entry", ErrMalformedFile)
			}
			loc.itemID = uint32(binary.BigEndian.Uint16(body[pos : pos+2]))
			pos += 2
		} else {
			if pos+4 > len(body) {
				return nil, fmt.Errorf("%w: truncated iloc entry", ErrMalformedFile)
			}
			loc.itemID = binary.BigEndian.Uint32(body[pos : pos+4])
			pos += 4
		}
		if ver == 1 || ver == 2 {
			if pos+2 > len(body) {
				return nil, fmt.Errorf("%w: truncated iloc construction method", ErrMalformedFile)
			}
			loc.constructionMethod = body[pos+1] & 0x0F
			pos += 2
		}
		if pos+2+baseOffSize+2 > len(body) {
			return nil, fmt.Errorf("%w: truncated iloc entry fields", ErrMalformedFile)
		}
		loc.dataRefIndex = binary.BigEndian.Uint16(body[pos : pos+2])
		pos += 2
		baseOff := readBEUint(body[pos:], baseOffSize)
		pos += baseOffSize
		extCount := int(binary.BigEndian.Uint16(body[pos : pos+2]))
		pos += 2
		if extCount > 4096 {
			return nil, fmt.Errorf("%w: too many iloc extents (%d)", ErrMalformedFile, extCount)
		}

		isMeta := metaItems[loc.itemID] != heifMetaNone
		if isMeta && loc.dataRefIndex != 0 {
			return nil, fmt.Errorf("%w: HEIF/AVIF metadata uses external data reference", ErrUnsupportedFormat)
		}
		if isMeta && loc.constructionMethod > 1 {
			return nil, fmt.Errorf("%w: HEIF/AVIF metadata uses unsupported iloc construction method %d", ErrUnsupportedFormat, loc.constructionMethod)
		}

		extSize := idxSize + offSize + lenSize
		if uint64(extCount)*uint64(extSize) > uint64(len(body)-pos) {
			return nil, fmt.Errorf("%w: truncated iloc extents", ErrMalformedFile)
		}
		for range extCount {
			pos += idxSize
			extOff := readBEUint(body[pos:], offSize)
			pos += offSize
			extLen := readBEUint(body[pos:], lenSize)
			pos += lenSize
			if extLen == 0 {
				continue
			}
			switch loc.constructionMethod {
			case 0:
				if baseOff > uint64(len(data)) || extOff > uint64(len(data))-baseOff {
					return nil, fmt.Errorf("%w: iloc extent offset out of bounds", ErrMalformedFile)
				}
				start := baseOff + extOff
				if extLen > uint64(len(data))-start {
					return nil, fmt.Errorf("%w: iloc extent length out of bounds", ErrMalformedFile)
				}
				loc.extents = append(loc.extents, span{int(start), int(start + extLen)})
			case 1:
				if !hasIdat {
					return nil, fmt.Errorf("%w: iloc references idat box that does not exist", ErrMalformedFile)
				}
				idatLen := uint64(idatBody.len())
				if baseOff > idatLen || extOff > idatLen-baseOff || extLen > idatLen-(baseOff+extOff) {
					return nil, fmt.Errorf("%w: iloc idat extent out of bounds", ErrMalformedFile)
				}
				start := uint64(idatBody.start) + baseOff + extOff
				loc.extents = append(loc.extents, span{int(start), int(start + extLen)})
			}
		}
		locs = append(locs, loc)
	}
	return locs, nil
}
