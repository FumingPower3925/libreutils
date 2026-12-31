package metadatascrubber

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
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

type pdfObjRef struct {
	num int
	gen int
}

type pdfObjSpan struct {
	num   int
	gen   int
	start int // byte offset right after "obj"
	end   int // byte offset of "endobj"
}

// scrubPDF resolves trailer /Info indirect object references and /Root -> /Metadata
// XMP stream references, redacting them in-place with length-preserving ASCII spaces
// so that every xref byte offset, startxref pointer, and stream /Length stays valid,
// while preserving unrelated objects such as outline bookmarks (/Outlines /Title).
func scrubPDF(data []byte) ([]byte, Report, error) {
	if len(data) < 5 || !bytes.Equal(data[:5], []byte("%PDF-")) {
		return nil, Report{Format: FormatPDF}, ErrMalformedFile
	}

	out := make([]byte, len(data))
	copy(out, data)

	var removed []string
	var notes []string
	cleared := 0

	objs := indexPDFObjects(out)

	// 1. Resolve trailer /Info references and scrub keys ONLY inside resolved /Info object(s).
	infoRefs := findAllPDFIndirectRefs(out, []byte("/Info"))
	scrubbedInfoObj := false
	for _, ref := range infoRefs {
		for _, span := range objs {
			if span.num == ref.num && span.gen == ref.gen {
				n, fields := scrubPDFInfoRegion(out[span.start:span.end])
				cleared += n
				for _, f := range fields {
					if !slices.Contains(removed, f) {
						removed = append(removed, f)
					}
				}
				scrubbedInfoObj = true
			}
		}
	}

	// Also support inline /Info << ... >> dictionaries in trailers.
	inlineCleared, inlineFields := scrubInlineInfoDicts(out)
	cleared += inlineCleared
	for _, f := range inlineFields {
		if !slices.Contains(removed, f) {
			removed = append(removed, f)
		}
	}

	// 2. Resolve /Root -> Catalog -> /Metadata N G R stream references.
	rootRefs := findAllPDFIndirectRefs(out, []byte("/Root"))
	var metadataRefs []pdfObjRef
	for _, rref := range rootRefs {
		for _, span := range objs {
			if span.num == rref.num && span.gen == rref.gen {
				catSlice := out[span.start:span.end]
				mRefs := findAllPDFIndirectRefs(catSlice, []byte("/Metadata"))
				metadataRefs = append(metadataRefs, mRefs...)
				refCleared, refCount := scrubPDFIndirectRef(catSlice, []byte("/Metadata"))
				if refCount > 0 {
					cleared += refCleared
					if !slices.Contains(removed, "/Metadata reference") {
						removed = append(removed, "/Metadata reference")
					}
				}
			}
		}
	}

	// Scrub streams of resolved /Metadata objects AND any explicit /Type /Metadata objects.
	streamCount := 0
	for _, span := range objs {
		objSlice := out[span.start:span.end]
		isReferenced := false
		for _, mref := range metadataRefs {
			if mref.num == span.num && mref.gen == span.gen {
				isReferenced = true
				break
			}
		}
		isTypedMetadata := bytes.Contains(objSlice, []byte("/Type")) && bytes.Contains(objSlice, []byte("/Metadata"))
		if isReferenced || isTypedMetadata {
			n := scrubObjectStream(objSlice)
			if n > 0 {
				cleared += n
				streamCount++
			}
		}
	}
	if streamCount > 0 {
		if streamCount == 1 {
			removed = append(removed, "XMP /Metadata stream")
		} else {
			removed = append(removed, fmt.Sprintf("XMP /Metadata streams (%d)", streamCount))
		}
	}

	// 3. Fallback: scrub any remaining uncompressed <?xpacket ... ?> blocks.
	xpacketCleared, xpacketCount := scrubXPackets(out)
	if xpacketCount > 0 {
		cleared += xpacketCleared
		removed = append(removed, "XMP xpacket")
	}

	// 4. Note compressed PDF 1.5+ object stream limitations if /ObjStm is present.
	if bytes.Contains(out, []byte("/ObjStm")) {
		if len(infoRefs) > 0 && !scrubbedInfoObj {
			notes = append(notes, "PDF stores /Info inside a compressed object stream (/ObjStm); lossless in-place scrubbing cannot redact compressed object streams.")
		} else {
			notes = append(notes, "PDF contains compressed object streams (/ObjStm); only uncompressed /Info and XMP /Metadata objects are scrubbed losslessly.")
		}
	}

	return out, Report{
		Format:               FormatPDF,
		OriginalSize:         len(data),
		ScrubbedSize:         len(out),
		BytesRemoved:         len(data) - len(out),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
		Notes:                notes,
	}, nil
}

func indexPDFObjects(data []byte) []pdfObjSpan {
	var spans []pdfObjSpan
	endObjToken := []byte("endobj")
	pos := 0
	for pos < len(data) {
		// Scan for "<num> <gen> obj" at start of file or after whitespace/delimiter.
		numStart := pos
		for numStart < len(data) && (data[numStart] < '0' || data[numStart] > '9') {
			numStart++
		}
		if numStart >= len(data) {
			break
		}
		if numStart > 0 && !isPDFDelimiterOrWS(data[numStart-1]) {
			pos = numStart + 1
			continue
		}
		p := numStart
		for p < len(data) && data[p] >= '0' && data[p] <= '9' {
			p++
		}
		if p >= len(data) || !isPDFWhitespace(data[p]) {
			pos = p
			continue
		}
		num, err1 := strconv.Atoi(string(data[numStart:p]))
		p = skipPDFWhitespace(data, p)
		genStart := p
		for p < len(data) && data[p] >= '0' && data[p] <= '9' {
			p++
		}
		if p == genStart || p >= len(data) || !isPDFWhitespace(data[p]) {
			pos = p
			continue
		}
		gen, err2 := strconv.Atoi(string(data[genStart:p]))
		p = skipPDFWhitespace(data, p)
		if err1 != nil || err2 != nil || p+3 > len(data) || !bytes.Equal(data[p:p+3], []byte("obj")) ||
			(p+3 < len(data) && !isPDFDelimiterOrWS(data[p+3])) {
			pos = numStart + 1
			continue
		}
		bodyStart := p + 3
		endRel := bytes.Index(data[bodyStart:], endObjToken)
		if endRel < 0 {
			break
		}
		bodyEnd := bodyStart + endRel
		spans = append(spans, pdfObjSpan{num: num, gen: gen, start: bodyStart, end: bodyEnd})
		pos = bodyEnd + len(endObjToken)
	}
	return spans
}

func scrubPDFInfoRegion(region []byte) (int, []string) {
	cleared := 0
	var removed []string
	for _, key := range pdfInfoKeys {
		keyBytes := []byte(key)
		searchFrom := 0
		for searchFrom < len(region) {
			idx := bytes.Index(region[searchFrom:], keyBytes)
			if idx < 0 {
				break
			}
			pos := searchFrom + idx
			afterKey := pos + len(keyBytes)
			if afterKey >= len(region) || !isPDFDelimiterOrWS(region[afterKey]) {
				searchFrom = afterKey
				continue
			}
			valStart := skipPDFWhitespace(region, afterKey)
			if valStart >= len(region) {
				break
			}
			valEnd, ok := scanPDFValue(region, valStart)
			if !ok {
				searchFrom = afterKey
				continue
			}
			for i := pos; i < valEnd; i++ {
				region[i] = ' '
			}
			cleared += valEnd - pos
			if !slices.Contains(removed, key) {
				removed = append(removed, key)
			}
			searchFrom = valEnd
		}
	}
	return cleared, removed
}

func scrubInlineInfoDicts(out []byte) (int, []string) {
	cleared := 0
	var removed []string
	key := []byte("/Info")
	searchFrom := 0
	for searchFrom < len(out) {
		idx := bytes.Index(out[searchFrom:], key)
		if idx < 0 {
			break
		}
		pos := searchFrom + idx + len(key)
		if pos >= len(out) || !isPDFDelimiterOrWS(out[pos]) {
			searchFrom = pos
			continue
		}
		p := skipPDFWhitespace(out, pos)
		if p+2 <= len(out) && out[p] == '<' && out[p+1] == '<' {
			dictEnd := findMatchingPDFDictEnd(out, p)
			if dictEnd > p {
				n, fields := scrubPDFInfoRegion(out[p:dictEnd])
				cleared += n
				for _, f := range fields {
					if !slices.Contains(removed, f) {
						removed = append(removed, f)
					}
				}
				searchFrom = dictEnd
				continue
			}
		}
		searchFrom = pos
	}
	return cleared, removed
}

func findMatchingPDFDictEnd(data []byte, start int) int {
	depth := 0
	for i := start; i+1 < len(data); i++ {
		if data[i] == '(' {
			end, ok := scanPDFValue(data, i)
			if ok {
				i = end - 1
				continue
			}
		}
		if data[i] == '<' && data[i+1] == '<' {
			depth++
			i++
		} else if data[i] == '>' && data[i+1] == '>' {
			depth--
			i++
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func findAllPDFIndirectRefs(data []byte, key []byte) []pdfObjRef {
	var refs []pdfObjRef
	searchFrom := 0
	for searchFrom < len(data) {
		idx := bytes.Index(data[searchFrom:], key)
		if idx < 0 {
			break
		}
		pos := searchFrom + idx
		p := pos + len(key)
		if p >= len(data) || !isPDFWhitespace(data[p]) {
			searchFrom = p
			continue
		}
		p = skipPDFWhitespace(data, p)
		numStart := p
		for p < len(data) && data[p] >= '0' && data[p] <= '9' {
			p++
		}
		if p == numStart || p >= len(data) || !isPDFWhitespace(data[p]) {
			searchFrom = pos + len(key)
			continue
		}
		num, err1 := strconv.Atoi(string(data[numStart:p]))
		p = skipPDFWhitespace(data, p)
		genStart := p
		for p < len(data) && data[p] >= '0' && data[p] <= '9' {
			p++
		}
		if p == genStart || p >= len(data) || !isPDFWhitespace(data[p]) {
			searchFrom = pos + len(key)
			continue
		}
		gen, err2 := strconv.Atoi(string(data[genStart:p]))
		p = skipPDFWhitespace(data, p)
		if err1 == nil && err2 == nil && p < len(data) && data[p] == 'R' && (p+1 == len(data) || isPDFDelimiterOrWS(data[p+1])) {
			ref := pdfObjRef{num: num, gen: gen}
			if !slices.Contains(refs, ref) {
				refs = append(refs, ref)
			}
			searchFrom = p + 1
			continue
		}
		searchFrom = pos + len(key)
	}
	return refs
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

func scrubObjectStream(objSlice []byte) int {
	streamIdx := bytes.Index(objSlice, []byte("stream"))
	endStreamIdx := bytes.Index(objSlice, []byte("endstream"))
	if streamIdx < 0 || endStreamIdx <= streamIdx+6 {
		return 0
	}
	dataStart := streamIdx + 6
	if dataStart < len(objSlice) && objSlice[dataStart] == '\r' {
		dataStart++
	}
	if dataStart < len(objSlice) && objSlice[dataStart] == '\n' {
		dataStart++
	}
	dataEnd := endStreamIdx
	if dataEnd > dataStart && objSlice[dataEnd-1] == '\n' {
		dataEnd--
		if dataEnd > dataStart && objSlice[dataEnd-1] == '\r' {
			dataEnd--
		}
	}
	if dataEnd <= dataStart {
		return 0
	}
	for i := dataStart; i < dataEnd; i++ {
		objSlice[i] = ' '
	}
	return dataEnd - dataStart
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
