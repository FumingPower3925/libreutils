package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// riffChunk is one chunk of a RIFF container (WebP or WAV).
type riffChunk struct {
	id      string
	payload span
	// unpadded marks an odd-sized final chunk whose padding byte is missing.
	// Players accept such files, so the quirk is carried over rather than
	// treated as corruption.
	unpadded bool
}

// parseRIFF splits a RIFF file into its chunks. Chunk sizes are checked
// against the size the RIFF header declares, not against the file, so nothing
// past the declared end is ever read as a chunk. tail is that declared end.
func parseRIFF(data []byte) (chunks []riffChunk, tail int, err error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" {
		return nil, 0, fmt.Errorf("%w: missing RIFF header", ErrMalformedFile)
	}
	declared := uint64(binary.LittleEndian.Uint32(data[4:8]))
	if declared < 4 || declared > uint64(len(data)-8) {
		return nil, 0, fmt.Errorf("%w: RIFF header declares %d bytes but the file holds %d", ErrMalformedFile, declared, len(data)-8)
	}
	end := 8 + int(declared)

	for pos := 12; pos < end; {
		if end-pos < 8 {
			return nil, 0, fmt.Errorf("%w: truncated RIFF chunk header", ErrMalformedFile)
		}
		id := string(data[pos : pos+4])
		size := uint64(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		if size > uint64(end-pos-8) {
			return nil, 0, fmt.Errorf("%w: RIFF chunk %q runs past the end of the file", ErrMalformedFile, id)
		}
		chunk := riffChunk{id: id, payload: span{pos + 8, pos + 8 + int(size)}}
		pos = chunk.payload.end
		if size&1 == 1 {
			if pos < end {
				pos++
			} else {
				chunk.unpadded = true
			}
		}
		chunks = append(chunks, chunk)
	}
	return chunks, end, nil
}

// riffWriter assembles the body of a RIFF file.
type riffWriter struct {
	body     bytes.Buffer
	unpadded bool // the chunk written last lacks its padding byte
}

func newRIFFWriter(form string, sizeHint int) *riffWriter {
	w := &riffWriter{}
	w.body.Grow(sizeHint)
	w.body.WriteString(form)
	return w
}

func (w *riffWriter) chunk(id string, payload []byte, unpadded bool) {
	if w.unpadded {
		w.body.WriteByte(0) // a chunk follows after all, so the pad is needed
	}
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(payload)))
	w.body.WriteString(id)
	w.body.Write(size[:])
	w.body.Write(payload)
	w.unpadded = unpadded && len(payload)&1 == 1
	if len(payload)&1 == 1 && !w.unpadded {
		w.body.WriteByte(0)
	}
}

func (w *riffWriter) bytes() ([]byte, error) {
	if uint64(w.body.Len()) > math.MaxUint32 {
		return nil, fmt.Errorf("%w: RIFF data exceeds 4 GiB", ErrMalformedFile)
	}
	out := make([]byte, 8, 8+w.body.Len())
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(w.body.Len()))
	return append(out, w.body.Bytes()...), nil
}

// riffPayloadSpans walks a RIFF file on its own, independently of parseRIFF,
// and returns the data of every chunk whose id is listed.
func riffPayloadSpans(data []byte, ids ...string) ([]span, bool) {
	if len(data) < 12 {
		return nil, false
	}
	end := 8 + int(binary.LittleEndian.Uint32(data[4:8]))
	if end > len(data) {
		return nil, false
	}
	var spans []span
	for pos := 12; pos+8 <= end; {
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		if size > end-pos-8 {
			return nil, false
		}
		for _, id := range ids {
			if string(data[pos:pos+4]) == id {
				spans = append(spans, span{pos + 8, pos + 8 + size})
			}
		}
		pos += 8 + size + size&1
	}
	return spans, true
}

func sameRIFFPayload(in, out []byte, ids ...string) bool {
	a, okA := riffPayloadSpans(in, ids...)
	b, okB := riffPayloadSpans(out, ids...)
	return okA && okB && sameBytes(in, a, out, b)
}

// --- WebP ---------------------------------------------------------------------

// VP8X feature flags.
const (
	webpFlagXMP  = 0x04
	webpFlagEXIF = 0x08
)

// webpImageChunks are the chunks that hold the picture and its animation.
var webpImageChunks = []string{"VP8 ", "VP8L", "ALPH", "ANIM", "ANMF"}

func scrubWebP(data []byte, rep *Report) ([]byte, error) {
	chunks, tail, err := parseRIFF(data)
	if err != nil {
		return nil, err
	}

	// EXIF is only defined for the extended (VP8X) layout.
	extended := len(chunks) > 0 && chunks[0].id == "VP8X"
	orientation, exifChunks := 0, 0
	for _, c := range chunks {
		if c.id == "EXIF" {
			exifChunks++
			if orientation == 0 && extended {
				// Some writers prefix the TIFF data with the JPEG "Exif" header.
				tiff := bytes.TrimPrefix(data[c.payload.start:c.payload.end], []byte(exifHeader))
				orientation = exifOrientation(tiff)
			}
		}
	}
	var minimalEXIF []byte
	if orientation != 0 {
		minimalEXIF = minimalTIFF(orientation)
	}

	w := newRIFFWriter("WEBP", tail)
	for _, c := range chunks {
		payload := data[c.payload.start:c.payload.end]
		switch c.id {
		case "VP8X":
			if len(payload) < 10 {
				return nil, fmt.Errorf("%w: invalid WebP VP8X chunk", ErrMalformedFile)
			}
			header := bytes.Clone(payload)
			header[0] &^= webpFlagXMP | webpFlagEXIF
			if minimalEXIF != nil {
				header[0] |= webpFlagEXIF
			}
			w.chunk(c.id, header, c.unpadded)
		case "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF":
			w.chunk(c.id, payload, c.unpadded)
		case "ICCP":
			w.chunk(c.id, payload, c.unpadded)
			rep.kept(keptICCLabel)
			rep.addKeptEntry("Color", "ICC Profile", formatByteSummary("Embedded colour profile", len(payload)))
		case "EXIF":
			tiff := bytes.TrimPrefix(payload, []byte(exifHeader))
			if minimalEXIF == nil {
				rep.removed("EXIF")
				extractEXIF(tiff, rep, false)
				continue
			}
			if exifChunks != 1 || !bytes.Equal(payload, minimalEXIF) {
				rep.removed("EXIF")
				extractEXIF(tiff, rep, true)
			}
			w.chunk(c.id, minimalEXIF, false)
			rep.kept(keptOrientationLabel)
			rep.addKeptEntry("Camera", "Orientation", orientationDesc(orientation))
			minimalEXIF = nil
		case "XMP ":
			rep.removed("XMP")
			extractXMP(payload, rep)
		default:
			rep.removed("Unknown chunk %q", c.id)
			rep.addEntry("Container", "Chunk "+strings.TrimSpace(c.id), formatByteSummary("Removed chunk", len(payload)))
		}
	}
	if tail < len(data) {
		rep.removed("Trailing data after end of image (%d bytes)", len(data)-tail)
		rep.addEntry("Container", "Trailing Data", formatByteSummary("Data after RIFF", len(data)-tail))
	}

	res, err := w.bytes()
	if err != nil {
		return nil, err
	}
	if !sameRIFFPayload(data, res, webpImageChunks...) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = max(len(data)-len(res), 0)
	return res, nil
}

// --- WAV ----------------------------------------------------------------------

// wavKeep is the allowlist of WAV chunks: the audio, its format and the
// sampler and cue data that players use.
var wavKeep = map[string]bool{
	"fmt ": true, "fact": true, "data": true, "cue ": true, "smpl": true, "inst": true, "ds64": true,
}

func scrubWAV(data []byte, rep *Report) ([]byte, error) {
	chunks, tail, err := parseRIFF(data)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	w := newRIFFWriter("WAVE", tail)
	for _, c := range chunks {
		payload := data[c.payload.start:c.payload.end]
		seen[c.id] = true
		if wavKeep[c.id] {
			w.chunk(c.id, payload, c.unpadded)
			continue
		}
		rep.removed("%s", describeWAVChunk(c.id, payload))
		before := len(rep.Entries)
		extractWAVChunkMeta(c.id, payload, rep)
		if len(rep.Entries) == before {
			rep.addEntry("Audio", describeWAVChunk(c.id, payload), formatByteSummary("Removed chunk", len(payload)))
		}
	}
	if !seen["fmt "] || !seen["data"] {
		return nil, fmt.Errorf("%w: WAV file has no audio format or no audio data", ErrMalformedFile)
	}
	if tail < len(data) {
		rep.removed("Trailing data after end of audio (%d bytes)", len(data)-tail)
		rep.addEntry("Container", "Trailing Data", formatByteSummary("Data after RIFF", len(data)-tail))
	}

	res, err := w.bytes()
	if err != nil {
		return nil, err
	}
	if !sameRIFFPayload(data, res, "fmt ", "data") {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = max(len(data)-len(res), 0)
	return res, nil
}

func describeWAVChunk(id string, payload []byte) string {
	switch {
	case id == "LIST" && len(payload) >= 4 && isPrintableASCII(payload[:4]):
		return "LIST/" + strings.TrimSpace(string(payload[:4]))
	case strings.EqualFold(id, "id3 "):
		return "ID3 tag"
	case id == "bext":
		return "bext (Broadcast Wave)"
	case id == "_PMX":
		return "_PMX (XMP)"
	case isPrintableASCII([]byte(id)):
		return strings.TrimSpace(id)
	}
	return fmt.Sprintf("chunk %x", id)
}
