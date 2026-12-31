package metadatascrubber

import (
	"bytes"
	"fmt"
	"slices"
)

var pdfInfoKeys = []string{
	"/Title",
	"/Author",
	"/Subject",
	"/Keywords",
	"/Creator",
	"/Producer",
	"/CreationDate",
	"/ModDate",
	"/Trapped",
}

// scrubPDF redacts /Info metadata dictionary entries and XMP /Metadata streams
// in-place with length-preserving ASCII spaces so that every cross-reference
// table (xref) byte offset, startxref pointer, and stream /Length stays valid.
func scrubPDF(data []byte) ([]byte, Report, error) {
	if len(data) < 5 || !bytes.Equal(data[:5], []byte("%PDF-")) {
		return nil, Report{Format: FormatPDF}, ErrMalformedFile
	}

	out := make([]byte, len(data))
	copy(out, data)

	var removed []string
	cleared := 0

	// 1. Scrub /Info metadata keys inside PDF dictionaries.
	for _, key := range pdfInfoKeys {
		keyBytes := []byte(key)
		searchFrom := 0
		for searchFrom < len(out) {
			idx := bytes.Index(out[searchFrom:], keyBytes)
			if idx < 0 {
				break
			}
			pos := searchFrom + idx
			afterKey := pos + len(keyBytes)

			// Ensure token boundary after key name (whitespace or delimiter).
			if afterKey >= len(out) || !isPDFDelimiterOrWS(out[afterKey]) {
				searchFrom = afterKey
				continue
			}

			valStart := skipPDFWhitespace(out, afterKey)
			if valStart >= len(out) {
				break
			}

			valEnd, ok := scanPDFValue(out, valStart)
			if !ok {
				searchFrom = afterKey
				continue
			}

			// Overwrite the key and its value with ASCII spaces (preserves xref offsets).
			n := valEnd - pos
			for i := pos; i < valEnd; i++ {
				out[i] = ' '
			}
			cleared += n
			if !slices.Contains(removed, key) {
				removed = append(removed, key)
			}
			searchFrom = valEnd
		}
	}

	// 2. Scrub XMP /Metadata streams and raw <?xpacket ... ?> blocks.
	streamCleared, streamCount := scrubPDFMetadataStreams(out)
	if streamCount > 0 {
		cleared += streamCleared
		if streamCount == 1 {
			removed = append(removed, "XMP /Metadata stream")
		} else {
			removed = append(removed, fmt.Sprintf("XMP /Metadata streams (%d)", streamCount))
		}
	}

	xpacketCleared, xpacketCount := scrubXPackets(out)
	if xpacketCount > 0 {
		cleared += xpacketCleared
		removed = append(removed, "XMP xpacket")
	}

	// 3. Remove indirect /Metadata N G R references in dictionaries (catalog).
	refCleared, refCount := scrubPDFIndirectRef(out, []byte("/Metadata"))
	if refCount > 0 {
		cleared += refCleared
		if !slices.Contains(removed, "/Metadata reference") {
			removed = append(removed, "/Metadata reference")
		}
	}

	return out, Report{
		Format:               FormatPDF,
		OriginalSize:         len(data),
		ScrubbedSize:         len(out),
		BytesRemoved:         len(data) - len(out),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
	}, nil
}

func isPDFWhitespace(b byte) bool {
	return b == 0x00 || b == '\t' || b == '\n' || b == '\f' || b == '\r' || b == ' '
}

func isPDFDelimiterOrWS(b byte) bool {
	if isPDFWhitespace(b) {
		return true
	}
	switch b {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	default:
		return false
	}
}

func skipPDFWhitespace(data []byte, pos int) int {
	for pos < len(data) && isPDFWhitespace(data[pos]) {
		pos++
	}
	return pos
}

// scanPDFValue parses a PDF literal string (...), hex string <...>, or name /... value.
func scanPDFValue(data []byte, pos int) (int, bool) {
	if pos >= len(data) {
		return pos, false
	}
	switch data[pos] {
	case '(':
		depth := 1
		i := pos + 1
		for i < len(data) && depth > 0 {
			if data[i] == '\\' {
				i += 2
				continue
			}
			if data[i] == '(' {
				depth++
			} else if data[i] == ')' {
				depth--
			}
			i++
		}
		if depth != 0 {
			return pos, false
		}
		return i, true
	case '<':
		// Reject dictionary opener "<<"
		if pos+1 < len(data) && data[pos+1] == '<' {
			return pos, false
		}
		i := pos + 1
		for i < len(data) && data[i] != '>' {
			i++
		}
		if i >= len(data) {
			return pos, false
		}
		return i + 1, true
	case '/':
		i := pos + 1
		for i < len(data) && !isPDFDelimiterOrWS(data[i]) {
			i++
		}
		if i == pos+1 {
			return pos, false
		}
		return i, true
	default:
		return pos, false
	}
}

func scrubPDFMetadataStreams(out []byte) (int, int) {
	cleared := 0
	count := 0
	searchFrom := 0
	objToken := []byte(" obj")
	endObjToken := []byte("endobj")

	for searchFrom < len(out) {
		idx := bytes.Index(out[searchFrom:], objToken)
		if idx < 0 {
			break
		}
		objStart := searchFrom + idx + len(objToken)
		endRel := bytes.Index(out[objStart:], endObjToken)
		if endRel < 0 {
			break
		}
		objEnd := objStart + endRel
		objSlice := out[objStart:objEnd]

		if bytes.Contains(objSlice, []byte("/Type")) && bytes.Contains(objSlice, []byte("/Metadata")) {
			streamIdx := bytes.Index(objSlice, []byte("stream"))
			endStreamIdx := bytes.Index(objSlice, []byte("endstream"))
			if streamIdx >= 0 && endStreamIdx > streamIdx+6 {
				dataStart := objStart + streamIdx + 6
				if dataStart < len(out) && out[dataStart] == '\r' {
					dataStart++
				}
				if dataStart < len(out) && out[dataStart] == '\n' {
					dataStart++
				}
				dataEnd := objStart + endStreamIdx
				// Preserve trailing newline right before endstream if present.
				if dataEnd > dataStart && out[dataEnd-1] == '\n' {
					dataEnd--
					if dataEnd > dataStart && out[dataEnd-1] == '\r' {
						dataEnd--
					}
				}
				if dataEnd > dataStart {
					for i := dataStart; i < dataEnd; i++ {
						out[i] = ' '
					}
					cleared += dataEnd - dataStart
					count++
				}
			}
		}

		searchFrom = objEnd + len(endObjToken)
	}
	return cleared, count
}

func scrubXPackets(out []byte) (int, int) {
	cleared := 0
	count := 0
	startMarker := []byte("<?xpacket begin=")
	endMarker := []byte("<?xpacket end=")
	searchFrom := 0

	for searchFrom < len(out) {
		idx := bytes.Index(out[searchFrom:], startMarker)
		if idx < 0 {
			break
		}
		start := searchFrom + idx
		endIdx := bytes.Index(out[start:], endMarker)
		if endIdx < 0 {
			break
		}
		closeIdx := bytes.Index(out[start+endIdx:], []byte("?>"))
		if closeIdx < 0 {
			break
		}
		end := start + endIdx + closeIdx + 2
		for i := start; i < end; i++ {
			out[i] = ' '
		}
		cleared += end - start
		count++
		searchFrom = end
	}
	return cleared, count
}

func scrubPDFIndirectRef(out []byte, key []byte) (int, int) {
	cleared := 0
	count := 0
	searchFrom := 0

	for searchFrom < len(out) {
		idx := bytes.Index(out[searchFrom:], key)
		if idx < 0 {
			break
		}
		pos := searchFrom + idx
		p := pos + len(key)
		if p >= len(out) || !isPDFWhitespace(out[p]) {
			searchFrom = p
			continue
		}
		p = skipPDFWhitespace(out, p)
		numStart := p
		for p < len(out) && out[p] >= '0' && out[p] <= '9' {
			p++
		}
		if p == numStart || p >= len(out) || !isPDFWhitespace(out[p]) {
			searchFrom = pos + len(key)
			continue
		}
		p = skipPDFWhitespace(out, p)
		genStart := p
		for p < len(out) && out[p] >= '0' && out[p] <= '9' {
			p++
		}
		if p == genStart || p >= len(out) || !isPDFWhitespace(out[p]) {
			searchFrom = pos + len(key)
			continue
		}
		p = skipPDFWhitespace(out, p)
		if p < len(out) && out[p] == 'R' && (p+1 == len(out) || isPDFDelimiterOrWS(out[p+1])) {
			end := p + 1
			for i := pos; i < end; i++ {
				out[i] = ' '
			}
			cleared += end - pos
			count++
			searchFrom = end
			continue
		}
		searchFrom = pos + len(key)
	}
	return cleared, count
}
