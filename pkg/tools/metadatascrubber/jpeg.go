package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// JPEG markers this package knows by name.
const (
	jpegSOI   = 0xD8
	jpegEOI   = 0xD9
	jpegSOS   = 0xDA
	jpegAPP0  = 0xE0
	jpegAPP1  = 0xE1
	jpegAPP2  = 0xE2
	jpegAPP12 = 0xEC
	jpegAPP13 = 0xED
	jpegAPP14 = 0xEE
	jpegCOM   = 0xFE
)

const (
	jfifHeader  = "JFIF\x00"
	jfifLength  = 14 // identifier, version, units, densities and a 0×0 thumbnail
	iccHeader   = "ICC_PROFILE\x00"
	adobeHeader = "Adobe"
	adobeLength = 12
)

type jpegKind int

const (
	jpegUnsupported jpegKind = iota
	jpegEssential            // tables and frame headers: needed to decode
	jpegScan                 // SOS, followed by entropy-coded data
	jpegApp                  // APPn and COM: kept only from an allowlist
	jpegEnd                  // EOI
)

// classifyJPEGMarker sorts markers into what the decoder needs, what may be
// metadata, and what this package does not understand. Unknown markers are
// refused rather than stripped: dropping a segment a decoder depends on would
// silently corrupt the picture.
func classifyJPEGMarker(m byte) jpegKind {
	switch {
	case m == jpegEOI:
		return jpegEnd
	case m == jpegSOS:
		return jpegScan
	case m == 0xC8: // JPG, reserved for extensions
		return jpegUnsupported
	case m >= 0xC0 && m <= 0xCF: // SOFn, DHT (C4) and DAC (CC)
		return jpegEssential
	case m == 0xDB, m == 0xDC, m == 0xDD: // DQT, DNL, DRI
		return jpegEssential
	case m >= jpegAPP0 && m <= 0xEF, m == jpegCOM:
		return jpegApp
	}
	return jpegUnsupported
}

type jpegSegment struct {
	marker  byte
	start   int  // offset of the 0xFF directly before the marker byte
	payload span // segment data after its two length bytes
	end     int  // end of the segment, including scan data after an SOS
}

// parseJPEG splits a JPEG into its marker segments, from the one after SOI up
// to and including EOI. tail is the offset just past EOI.
func parseJPEG(data []byte) (segs []jpegSegment, tail int, err error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != jpegSOI {
		return nil, 0, fmt.Errorf("%w: missing JPEG start marker", ErrMalformedFile)
	}
	pos := 2
	for {
		if pos >= len(data) || data[pos] != 0xFF {
			return nil, 0, fmt.Errorf("%w: expected a JPEG marker at offset %d", ErrMalformedFile, pos)
		}
		// Any number of 0xFF fill bytes may precede a marker.
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			return nil, 0, fmt.Errorf("%w: JPEG ends without an end marker", ErrMalformedFile)
		}
		seg := jpegSegment{marker: data[pos], start: pos - 1}
		pos++

		kind := classifyJPEGMarker(seg.marker)
		switch kind {
		case jpegUnsupported:
			return nil, 0, fmt.Errorf("%w: JPEG uses marker 0xFF%02X, which is not understood", ErrUnsupportedFormat, seg.marker)
		case jpegEnd:
			seg.payload, seg.end = span{pos, pos}, pos
			return append(segs, seg), pos, nil
		}

		if len(data)-pos < 2 {
			return nil, 0, fmt.Errorf("%w: truncated JPEG segment", ErrMalformedFile)
		}
		length := int(binary.BigEndian.Uint16(data[pos:]))
		if length < 2 || length > len(data)-pos {
			return nil, 0, fmt.Errorf("%w: invalid JPEG segment length %d", ErrMalformedFile, length)
		}
		seg.payload = span{pos + 2, pos + length}
		pos += length

		if kind == jpegScan {
			pos = skipJPEGScan(data, pos)
		}
		seg.end = pos
		segs = append(segs, seg)
	}
}

// skipJPEGScan returns the offset of the marker that ends the entropy-coded
// data starting at pos. Inside that data 0xFF00 is an escaped 0xFF and
// 0xFFD0..0xFFD7 are restart markers; neither ends the scan.
func skipJPEGScan(data []byte, pos int) int {
	for pos < len(data) {
		i := bytes.IndexByte(data[pos:], 0xFF)
		if i < 0 || pos+i+1 >= len(data) {
			return len(data)
		}
		pos += i
		switch next := data[pos+1]; {
		case next == 0x00, next >= 0xD0 && next <= 0xD7:
			pos += 2
		case next == 0xFF:
			pos++
		default:
			return pos
		}
	}
	return len(data)
}

func scrubJPEG(data []byte, rep *Report) ([]byte, error) {
	segs, tail, err := parseJPEG(data)
	if err != nil {
		return nil, err
	}

	// The orientation is the one piece of EXIF a viewer needs: without it a
	// portrait photo comes out lying on its side. Carry over just that.
	orientation, exifSegments := 0, 0
	for _, seg := range segs {
		if p := data[seg.payload.start:seg.payload.end]; seg.marker == jpegAPP1 && bytes.HasPrefix(p, []byte(exifHeader)) {
			exifSegments++
			if orientation == 0 {
				orientation = exifOrientation(p[len(exifHeader):])
			}
		}
	}
	var minimalEXIF []byte
	if orientation != 0 {
		minimalEXIF = append([]byte(exifHeader), minimalTIFF(orientation)...)
	}

	var out bytes.Buffer
	out.Grow(tail)
	out.Write([]byte{0xFF, jpegSOI})

	writeSegment := func(marker byte, payload []byte) {
		out.Write([]byte{0xFF, marker, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)})
		out.Write(payload)
	}
	pendingEXIF := minimalEXIF != nil

	for i, seg := range segs {
		payload := data[seg.payload.start:seg.payload.end]
		isJFIF := seg.marker == jpegAPP0 && len(payload) >= jfifLength && bytes.HasPrefix(payload, []byte(jfifHeader))

		// The orientation goes directly behind a leading JFIF header, which
		// must stay first, and otherwise in front of everything.
		if pendingEXIF && (i > 0 || !isJFIF) {
			writeSegment(jpegAPP1, minimalEXIF)
			rep.kept(keptOrientationLabel)
			rep.addKeptEntry("Camera", "Orientation", orientationDesc(orientation))
			pendingEXIF = false
		}

		switch kind := classifyJPEGMarker(seg.marker); {
		case kind == jpegEnd:
			out.Write([]byte{0xFF, jpegEOI})
		case kind == jpegEssential || kind == jpegScan:
			out.Write(data[seg.start:seg.end])
		case isJFIF:
			// Keep the header, drop the embedded thumbnail: an uncompressed
			// preview that can outlive edits made to the main image.
			header := bytes.Clone(payload[:jfifLength])
			header[12], header[13] = 0, 0
			if !bytes.Equal(header, payload) {
				rep.removed("JFIF thumbnail")
				rep.addEntry("Camera", "JFIF Thumbnail", formatByteSummary("Embedded JFIF thumbnail", len(payload)-jfifLength))
			}
			writeSegment(jpegAPP0, header)
		case seg.marker == jpegAPP1 && bytes.HasPrefix(payload, []byte(exifHeader)):
			// Dropped here; the orientation, if any, was written above.
			if exifSegments != 1 || !bytes.Equal(payload, minimalEXIF) {
				rep.removed("%s", describeJPEGSegment(seg.marker, payload))
				extractEXIF(payload[len(exifHeader):], rep, true)
			}
		case seg.marker == jpegAPP2 && bytes.HasPrefix(payload, []byte(iccHeader)):
			writeSegment(jpegAPP2, payload)
			rep.kept(keptICCLabel)
			rep.addKeptEntry("Color", "ICC Profile", formatByteSummary("Embedded colour profile", len(payload)))
		case seg.marker == jpegAPP14 && len(payload) >= adobeLength && bytes.HasPrefix(payload, []byte(adobeHeader)):
			// The colour transform flag decoders need for CMYK and RGB JPEGs.
			if len(payload) > adobeLength {
				rep.removed("APP14 (Adobe) extra data")
				rep.addEntry("Container", "APP14 (Adobe)", formatByteSummary("Extra trailing data", len(payload)-adobeLength))
			}
			writeSegment(jpegAPP14, payload[:adobeLength])
		default:
			rep.removed("%s", describeJPEGSegment(seg.marker, payload))
			extractJPEGSegmentMeta(seg.marker, payload, rep)
		}
	}

	if tail < len(data) {
		rep.removed("Trailing data after end of image (%d bytes)", len(data)-tail)
		rep.addEntry("Container", "Trailing Data", formatByteSummary("Data after EOI", len(data)-tail))
	}

	res := out.Bytes()
	if !sameJPEGImage(data, res) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = len(data) - len(res)
	return res, nil
}

func extractJPEGSegmentMeta(marker byte, payload []byte, rep *Report) {
	const xmpPrefix = "http://ns.adobe.com/xap/1.0/\x00"
	switch {
	case marker == jpegAPP1 && bytes.HasPrefix(payload, []byte(xmpPrefix)):
		extractXMP(payload[len(xmpPrefix):], rep)
	case marker == jpegAPP13:
		extractIPTC(payload, rep)
	case marker == jpegCOM:
		rep.addEntry("Comment", "JPEG Comment", decodeEXIFASCII(payload))
	default:
		label := describeJPEGSegment(marker, payload)
		rep.addEntry("Container", label, formatByteSummary("Removed segment", len(payload)))
	}
}

func describeJPEGSegment(marker byte, payload []byte) string {
	has := func(prefix string) bool { return bytes.HasPrefix(payload, []byte(prefix)) }
	switch marker {
	case jpegAPP0:
		if has("JFXX\x00") {
			return "APP0 (JFXX thumbnail)"
		}
	case jpegAPP1:
		switch {
		case has(exifHeader):
			return "APP1 (EXIF)"
		case has("http://ns.adobe.com/xap/1.0/\x00"):
			return "APP1 (XMP)"
		case has("http://ns.adobe.com/xmp/extension/\x00"):
			return "APP1 (Extended XMP)"
		}
	case jpegAPP2:
		switch {
		case has("MPF\x00"):
			return "APP2 (Multi-Picture Format)"
		case has("FPXR\x00"):
			return "APP2 (FlashPix)"
		}
	case jpegAPP12:
		return "APP12 (Picture Info)"
	case jpegAPP13:
		return "APP13 (IPTC / Photoshop)"
	case jpegCOM:
		return "COM (Comment)"
	}
	return fmt.Sprintf("APP%d", marker-jpegAPP0)
}

// jpegImageSpans walks a JPEG on its own, independently of parseJPEG, and
// returns the byte ranges that make up the picture: frame headers, tables and
// scan data.
func jpegImageSpans(data []byte) ([]span, bool) {
	var spans []span
	pos := 2
	for pos+1 < len(data) {
		if data[pos] != 0xFF {
			return nil, false
		}
		if data[pos+1] == 0xFF {
			pos++
			continue
		}
		m := data[pos+1]
		if m == jpegEOI {
			return spans, true
		}
		if pos+4 > len(data) {
			return nil, false
		}
		end := pos + 2 + int(data[pos+2])<<8 + int(data[pos+3])
		if end > len(data) || end < pos+4 {
			return nil, false
		}
		isTable := (m >= 0xC0 && m <= 0xCF) || m == 0xDB || m == 0xDC || m == 0xDD
		if m == jpegSOS {
			for end+1 < len(data) && (data[end] != 0xFF || data[end+1] == 0x00 || data[end+1] == 0xFF || (data[end+1] >= 0xD0 && data[end+1] <= 0xD7)) {
				end++
			}
			isTable = true
		}
		if isTable {
			spans = append(spans, span{pos, end})
		}
		pos = end
	}
	return nil, false
}

func sameJPEGImage(in, out []byte) bool {
	a, okA := jpegImageSpans(in)
	b, okB := jpegImageSpans(out)
	return okA && okB && sameBytes(in, a, out, b)
}
