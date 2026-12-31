package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

// pngKeep is the allowlist of PNG chunks: the image itself, the animation
// chunks of APNG, and the chunks that decide how colours are shown.
// Everything else is dropped, including chunk types defined after this list
// was written.
var pngKeep = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true,
	"tRNS": true, "cHRM": true, "gAMA": true, "iCCP": true, "sBIT": true, "sRGB": true,
	"cICP": true, "mDCv": true, "cLLi": true,
	"bKGD": true, "hIST": true, "pHYs": true, "sPLT": true,
	"acTL": true, "fcTL": true, "fdAT": true,
}

type pngChunk struct {
	kind    string
	start   int  // offset of the length field
	payload span // chunk data
	end     int  // end of the chunk, after its CRC
}

// parsePNG splits a PNG into chunks up to and including IEND. tail is the
// offset just past IEND.
func parsePNG(data []byte) (chunks []pngChunk, tail int, err error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, 0, fmt.Errorf("%w: missing PNG signature", ErrMalformedFile)
	}
	pos := len(pngSignature)
	for {
		if len(data)-pos < 12 {
			return nil, 0, fmt.Errorf("%w: PNG ends without an IEND chunk", ErrMalformedFile)
		}
		length := uint64(binary.BigEndian.Uint32(data[pos:]))
		kind := string(data[pos+4 : pos+8])
		if length > uint64(len(data)-pos-12) {
			return nil, 0, fmt.Errorf("%w: truncated PNG chunk %q", ErrMalformedFile, kind)
		}
		chunk := pngChunk{kind: kind, start: pos, payload: span{pos + 8, pos + 8 + int(length)}, end: pos + 12 + int(length)}
		if len(chunks) == 0 && (kind != "IHDR" || length != 13) {
			return nil, 0, fmt.Errorf("%w: PNG does not start with an IHDR chunk", ErrMalformedFile)
		}
		chunks = append(chunks, chunk)
		pos = chunk.end
		if kind == "IEND" {
			return chunks, pos, nil
		}
	}
}

func scrubPNG(data []byte, rep *Report) ([]byte, error) {
	chunks, tail, err := parsePNG(data)
	if err != nil {
		return nil, err
	}

	orientation, exifChunks := 0, 0
	for _, c := range chunks {
		if c.kind == "eXIf" {
			exifChunks++
			if orientation == 0 {
				orientation = exifOrientation(data[c.payload.start:c.payload.end])
			}
		}
	}
	var minimalEXIF []byte
	if orientation != 0 {
		minimalEXIF = minimalTIFF(orientation)
	}

	var out bytes.Buffer
	out.Grow(tail)
	out.Write(pngSignature)

	for _, c := range chunks {
		payload := data[c.payload.start:c.payload.end]
		switch {
		case pngKeep[c.kind]:
			out.Write(data[c.start:c.end])
			if c.kind == "iCCP" {
				rep.kept(keptICCLabel)
				rep.addKeptEntry("Color", "ICC Profile", formatByteSummary("Embedded colour profile", len(payload)))
			}
		case c.kind == "eXIf" && minimalEXIF != nil:
			// The first eXIf chunk is replaced where it stands by one that
			// holds nothing but the orientation.
			if exifChunks != 1 || !bytes.Equal(payload, minimalEXIF) {
				rep.removed("eXIf (EXIF)")
				extractEXIF(payload, rep, true)
			}
			writePNGChunk(&out, "eXIf", minimalEXIF)
			rep.kept(keptOrientationLabel)
			rep.addKeptEntry("Camera", "Orientation", orientationDesc(orientation))
			minimalEXIF = nil
		case c.kind[0]&0x20 == 0:
			// A capital first letter marks a chunk that decoders must
			// understand to show the image. Not knowing it, we cannot tell
			// whether the image survives without it.
			return nil, fmt.Errorf("%w: PNG uses critical chunk %q, which is not understood", ErrUnsupportedFormat, c.kind)
		default:
			rep.removed("%s", describePNGChunk(c.kind, payload))
			before := len(rep.Entries)
			extractPNGChunkMeta(c.kind, payload, rep)
			if len(rep.Entries) == before {
				rep.addEntry("Container", describePNGChunk(c.kind, payload), formatByteSummary("Removed chunk", len(payload)))
			}
		}
	}

	if tail < len(data) {
		rep.removed("Trailing data after end of image (%d bytes)", len(data)-tail)
		rep.addEntry("Container", "Trailing Data", formatByteSummary("Data after IEND", len(data)-tail))
	}

	res := out.Bytes()
	if !samePNGImage(data, res) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = len(data) - len(res)
	return res, nil
}

func writePNGChunk(out *bytes.Buffer, kind string, payload []byte) {
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(payload)))
	out.Write(length[:])
	start := out.Len()
	out.WriteString(kind)
	out.Write(payload)
	var sum [4]byte
	binary.BigEndian.PutUint32(sum[:], crc32.ChecksumIEEE(out.Bytes()[start:]))
	out.Write(sum[:])
}

func describePNGChunk(kind string, payload []byte) string {
	switch kind {
	case "tEXt", "zTXt", "iTXt":
		// Text chunks begin with a keyword such as "Author" or "Software".
		if end := bytes.IndexByte(payload, 0); end > 0 && end <= 79 && isPrintableASCII(payload[:end]) {
			return fmt.Sprintf("%s (%s)", kind, payload[:end])
		}
		return kind
	case "eXIf":
		return "eXIf (EXIF)"
	case "tIME":
		return "tIME (last modified)"
	}
	if isPrintableASCII([]byte(kind)) {
		return kind
	}
	return fmt.Sprintf("chunk %x", kind)
}

func isPrintableASCII(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7E {
			return false
		}
	}
	return true
}

// pngImageSpans walks a PNG on its own, independently of parsePNG, and
// returns the data of the chunks that make up the picture.
func pngImageSpans(data []byte) ([]span, bool) {
	var spans []span
	for pos := 8; pos+12 <= len(data); {
		size := int(binary.BigEndian.Uint32(data[pos:]))
		end := pos + 12 + size
		if size < 0 || end > len(data) || end < pos {
			return nil, false
		}
		switch string(data[pos+4 : pos+8]) {
		case "IHDR", "PLTE", "tRNS", "IDAT", "acTL", "fcTL", "fdAT":
			spans = append(spans, span{pos, end})
		case "IEND":
			return spans, true
		}
		pos = end
	}
	return nil, false
}

func samePNGImage(in, out []byte) bool {
	a, okA := pngImageSpans(in)
	b, okB := pngImageSpans(out)
	return okA && okB && sameBytes(in, a, out, b)
}
