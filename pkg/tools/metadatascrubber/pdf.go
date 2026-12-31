package metadatascrubber

import "bytes"

// pdfMaxObjects bounds how many objects of one PDF are indexed.
const pdfMaxObjects = 200_000

var (
	pdfEndStream   = []byte("endstream")
	pdfXPacketOpen = []byte("<?xpacket begin=")
	pdfXPacketEnd  = []byte("<?xpacket end=")
)

type pdfObjRef struct {
	num, gen int64
}

type pdfObjKind uint8

const (
	pdfObjOther pdfObjKind = iota
	pdfObjDict
	pdfObjStream
	pdfObjString
	pdfObjInt
)

type pdfFilter uint8

const (
	pdfFilterNone  pdfFilter = iota // the stream data is stored as is
	pdfFilterDCT                    // exactly one filter, DCTDecode: a JPEG file
	pdfFilterOther                  // compressed or otherwise encoded
)

// pdfObject is one "N G obj … endobj" found in the file.
type pdfObject struct {
	ref      pdfObjRef
	kind     pdfObjKind
	value    span // the dictionary, string or integer itself
	stream   span // stream data, for pdfObjStream
	typeName string
	subtype  string
	intValue int64
	filter   pdfFilter
	// filterEntries are the /Filter and /DecodeParms entries of a stream,
	// key included. They are blanked together with a metadata stream so
	// that the blank data is not read as compressed.
	filterEntries [2]span
	// length is the /Length value of a stream.
	length pdfValue
	// exact is set when the end of the stream was confirmed by its /Length.
	exact bool
}

// pdfUse is a "/Metadata N G R" entry found in some dictionary.
type pdfUse struct {
	entry span
	ref   pdfObjRef
}

// pdfTrailer holds what a trailer dictionary, or the dictionary of a
// cross-reference stream, says about document metadata.
type pdfTrailer struct {
	info      pdfValue // /Info: a reference, or exceptionally a dictionary
	encrypted bool
}

type pdfDoc struct {
	data       []byte
	objects    []pdfObject
	byRef      map[pdfObjRef][]int32
	uses       []pdfUse
	trailers   []pdfTrailer
	eofMarkers int
	linearized bool
	objStreams bool
	truncated  bool // more than pdfMaxObjects objects
	// lengths, when set, supplies the values of indirect /Length entries.
	lengths map[pdfObjRef][]int64
}

// scanPDF reads the file from start to end and indexes every object it
// passes. Stream data is skipped using /Length, so binary content is never
// mistaken for syntax. It does not rely on the cross-reference table, which
// lets it see objects that older revisions of the file left behind.
func scanPDF(data []byte, lengths map[pdfObjRef][]int64) *pdfDoc {
	doc := &pdfDoc{data: data, byRef: make(map[pdfObjRef][]int32), lengths: lengths}
	for pos := 0; pos < len(data); {
		c := data[pos]
		switch {
		case isPDFSpace(c):
			pos++
		case c == '%':
			if bytes.HasPrefix(data[pos:], []byte("%%EOF")) {
				doc.eofMarkers++
			}
			pos = pdfLineEnd(data, pos)
		case c >= '0' && c <= '9':
			if next, ok := doc.object(pos); ok {
				pos = next
			} else {
				pos = skipPDFRegular(data, pos)
			}
		case hasPDFKeyword(data, pos, "trailer"):
			pos = doc.trailer(pos + len("trailer"))
		case isPDFDelimiter(c):
			pos++
		default:
			pos = skipPDFRegular(data, pos)
		}
	}
	return doc
}

// dictFacts gathers what the scan needs from the entries of a dictionary.
type dictFacts struct {
	obj     pdfObject
	trailer pdfTrailer
	hasInfo bool
	linear  bool
	uses    []pdfUse
}

func (f *dictFacts) visit(data []byte) func(pdfEntry) {
	return func(e pdfEntry) {
		if e.key == "Metadata" && e.value.kind == pdfValRef {
			f.uses = append(f.uses, pdfUse{entry: span{e.keyStart, e.value.end}, ref: pdfObjRef{e.value.num, e.value.gen}})
		}
		if !e.top {
			return
		}
		entry := span{e.keyStart, e.value.end}
		switch e.key {
		case "Type":
			if e.value.kind == pdfValName {
				f.obj.typeName = pdfNameString(data[e.value.start:e.value.end])
			}
		case "Subtype":
			if e.value.kind == pdfValName {
				f.obj.subtype = pdfNameString(data[e.value.start:e.value.end])
			}
		case "Length":
			f.obj.length = e.value
		case "Filter":
			f.obj.filter = classifyPDFFilter(data, e.value)
			f.obj.filterEntries[0] = entry
		case "DecodeParms":
			f.obj.filterEntries[1] = entry
		case "Info":
			f.trailer.info, f.hasInfo = e.value, true
		case "Encrypt":
			f.trailer.encrypted = true
		case "Linearized":
			f.linear = true
		}
	}
}

// classifyPDFFilter reads a /Filter value, which is a name or an array of
// names.
func classifyPDFFilter(data []byte, v pdfValue) pdfFilter {
	lx := pdfLexer{data: data[:v.end], pos: v.start}
	names := 0
	onlyDCT := true
	for tok := lx.next(); tok.kind != pdfEOF; tok = lx.next() {
		if tok.kind != pdfName {
			continue
		}
		names++
		if name := pdfNameString(data[tok.start:tok.end]); name != "DCTDecode" && name != "DCT" {
			onlyDCT = false
		}
	}
	switch {
	case names == 0:
		return pdfFilterNone
	case names == 1 && onlyDCT:
		return pdfFilterDCT
	}
	return pdfFilterOther
}

// object tries to read "N G obj value [stream] endobj" at pos. ok is false
// when pos does not start an object.
func (d *pdfDoc) object(pos int) (next int, ok bool) {
	data := d.data
	lx := pdfLexer{data: data, pos: pos}
	num, gen := lx.next(), lx.next()
	if num.kind != pdfInt || gen.kind != pdfInt || num.num < 0 || gen.num < 0 || !hasPDFKeyword(data, skipPDFSpace(data, lx.pos), "obj") {
		return 0, false
	}
	lx.next() // obj

	facts := dictFacts{}
	facts.obj.ref = pdfObjRef{num.num, gen.num}
	parser := pdfParser{lx: lx, visit: facts.visit(data)}
	value, parsed := parser.value(0)
	if !parsed {
		// The value is not understood. Index the object as opaque and resume
		// right behind its header.
		d.add(facts.obj, nil)
		return lx.pos, true
	}

	obj := &facts.obj
	obj.value = span{value.start, value.end}
	switch value.kind {
	case pdfValDict:
		obj.kind = pdfObjDict
	case pdfValString:
		obj.kind = pdfObjString
	case pdfValInt:
		obj.kind, obj.intValue = pdfObjInt, value.num
	}
	next = parser.lx.pos

	after := skipPDFSpace(data, next)
	if obj.kind == pdfObjDict && hasPDFKeyword(data, after, "stream") {
		obj.kind = pdfObjStream
		start := after + len("stream")
		// The keyword is followed by CRLF or LF; a lone CR is tolerated.
		if start < len(data) && data[start] == '\r' {
			start++
		}
		if start < len(data) && data[start] == '\n' {
			start++
		}
		end, exact := d.streamEnd(start, obj.length)
		obj.stream, obj.exact = span{start, end}, exact
		next = end
		if at := skipPDFSpace(data, end); hasPDFKeyword(data, at, "endstream") {
			next = at + len(pdfEndStream)
		}
		after = skipPDFSpace(data, next)
	}
	if hasPDFKeyword(data, after, "endobj") {
		next = after + len("endobj")
	}

	if obj.kind == pdfObjDict || obj.kind == pdfObjStream {
		d.linearized = d.linearized || (facts.linear && len(d.objects) == 0)
		d.objStreams = d.objStreams || obj.typeName == "ObjStm"
		// A cross-reference stream carries the trailer entries itself.
		if obj.typeName == "XRef" && (facts.hasInfo || facts.trailer.encrypted) {
			d.trailers = append(d.trailers, facts.trailer)
		}
	}
	d.add(*obj, facts.uses)
	return next, true
}

func skipPDFSpace(data []byte, pos int) int {
	for pos < len(data) && isPDFSpace(data[pos]) {
		pos++
	}
	return pos
}

func (d *pdfDoc) add(obj pdfObject, uses []pdfUse) {
	if len(d.objects) >= pdfMaxObjects {
		d.truncated = true
		return
	}
	d.byRef[obj.ref] = append(d.byRef[obj.ref], int32(len(d.objects)))
	d.objects = append(d.objects, obj)
	d.uses = append(d.uses, uses...)
}

// streamEnd finds where the stream data starting at start ends. A /Length
// that is followed by the endstream keyword is trusted. Otherwise the first
// endstream keyword is taken as the end, which is what PDF readers do when
// they repair a file.
func (d *pdfDoc) streamEnd(start int, length pdfValue) (end int, exact bool) {
	data := d.data
	var candidates []int64
	switch length.kind {
	case pdfValInt:
		candidates = []int64{length.num}
	case pdfValRef:
		candidates = d.lengths[pdfObjRef{length.num, length.gen}]
	}
	for _, n := range candidates {
		if n < 0 || n > int64(len(data)-start) {
			continue
		}
		end := start + int(n)
		if hasPDFKeyword(data, skipPDFSpace(data, end), "endstream") {
			return end, true
		}
	}

	i := bytes.Index(data[start:], pdfEndStream)
	if i < 0 {
		return len(data), false
	}
	end = start + i
	// The end-of-line before the keyword is not part of the data.
	if end > start && data[end-1] == '\n' {
		end--
	}
	if end > start && data[end-1] == '\r' {
		end--
	}
	return end, false
}

// trailer reads the dictionary that follows a trailer keyword.
func (d *pdfDoc) trailer(pos int) int {
	facts := dictFacts{}
	parser := pdfParser{lx: pdfLexer{data: d.data, pos: pos}, visit: facts.visit(d.data)}
	value, ok := parser.value(0)
	if !ok || value.kind != pdfValDict {
		return pos
	}
	d.trailers = append(d.trailers, facts.trailer)
	if len(d.objects) < pdfMaxObjects {
		d.uses = append(d.uses, facts.uses...)
	}
	return value.end
}

// indirectLengths returns the integer objects of the file, if a stream whose
// /Length is a reference turns out to have been cut at the wrong place. That
// happens when the stream data itself contains the word "endstream", for
// instance in an embedded PDF. The caller then scans again with the lengths.
func (d *pdfDoc) indirectLengths() map[pdfObjRef][]int64 {
	mismatch := false
	for i := range d.objects {
		obj := &d.objects[i]
		if obj.kind != pdfObjStream || obj.exact || obj.length.kind != pdfValRef {
			continue
		}
		for _, idx := range d.byRef[pdfObjRef{obj.length.num, obj.length.gen}] {
			if target := d.objects[idx]; target.kind == pdfObjInt && target.intValue != int64(obj.stream.len()) {
				mismatch = true
			}
		}
	}
	if !mismatch {
		return nil
	}
	lengths := make(map[pdfObjRef][]int64)
	for _, obj := range d.objects {
		if obj.kind == pdfObjInt {
			lengths[obj.ref] = append(lengths[obj.ref], obj.intValue)
		}
	}
	return lengths
}

// scrubPDF cleans a PDF in place. Metadata is overwritten with spaces of the
// same length, so every offset in the cross-reference table stays valid.
//
// It blanks the document information dictionaries named by the trailers (and
// the strings they refer to), every XMP metadata stream and every /Metadata
// entry that points at one, XMP packets left in uncompressed streams, and the
// EXIF, XMP and comment segments of JPEG images embedded as they are.
func scrubPDF(data []byte, rep *Report) ([]byte, error) {
	doc := scanPDF(data, nil)
	if lengths := doc.indirectLengths(); lengths != nil {
		doc = scanPDF(data, lengths)
	}
	edit := newInPlaceEdit(data)
	encrypted := false
	cleaned := make(map[int32]bool) // streams that were modified on purpose

	// 1. Document information dictionaries.
	infoUnreachable := false
	for _, tr := range doc.trailers {
		encrypted = encrypted || tr.encrypted
		switch tr.info.kind {
		case pdfValDict:
			doc.blankInfo(edit, rep, span{tr.info.start, tr.info.end})
		case pdfValRef:
			found := false
			for _, idx := range doc.byRef[pdfObjRef{tr.info.num, tr.info.gen}] {
				found = true
				// Only a plain dictionary can be an information dictionary.
				// A reference to anything else is not followed.
				if obj := doc.objects[idx]; obj.kind == pdfObjDict && (obj.typeName == "" || obj.typeName == "Info") {
					doc.blankInfo(edit, rep, obj.value)
				}
			}
			infoUnreachable = infoUnreachable || !found
		}
	}

	// 2. XMP metadata streams, and the entries that point at them.
	isMetadata := func(obj pdfObject, referenced bool) bool {
		if obj.kind != pdfObjStream {
			return false
		}
		return obj.typeName == "Metadata" || (referenced && obj.typeName == "" && obj.subtype == "XML")
	}
	blankStream := func(idx int32) {
		obj := doc.objects[idx]
		if cleaned[idx] {
			return
		}
		cleaned[idx] = true
		raw := data[obj.stream.start:obj.stream.end]
		n := edit.fill(obj.stream.start, obj.stream.end, ' ')
		for _, entry := range obj.filterEntries {
			n += edit.fill(entry.start, entry.end, ' ')
		}
		if n > 0 {
			rep.removed("XMP metadata stream")
			if obj.filter == pdfFilterNone {
				extractXMP(raw, rep)
			} else if dec, ok := safeZlibDecompress(raw, maxDecompressedMetaBytes); ok {
				extractXMP(dec, rep)
			} else {
				rep.addEntry("XMP", "XMP metadata stream", formatByteSummary("Compressed XMP stream", len(raw)))
			}
		}
	}
	for idx := range doc.objects {
		if isMetadata(doc.objects[idx], false) {
			blankStream(int32(idx))
		}
	}
	for _, use := range doc.uses {
		targets := doc.byRef[use.ref]
		recognised := len(targets) == 0
		for _, idx := range targets {
			if isMetadata(doc.objects[idx], true) {
				blankStream(idx)
				recognised = true
			}
		}
		if edit.fill(use.entry.start, use.entry.end, ' ') > 0 {
			rep.removed("/Metadata reference")
		}
		if !recognised {
			rep.warn("A /Metadata entry pointed at object %d, which is not a metadata stream. The entry was removed and the object left as it is.", use.ref.num)
		}
	}

	// 3. Metadata inside streams that are stored as they are. Encrypted
	// files are skipped: their stream data is ciphertext.
	if !encrypted {
		for idx := range doc.objects {
			obj := doc.objects[idx]
			if obj.kind != pdfObjStream || cleaned[int32(idx)] || obj.filter == pdfFilterOther {
				continue
			}
			// A JPEG is cleaned segment by segment, which covers its XMP.
			// Anything else is searched for XMP packets.
			touched, isJPEG := false, false
			if obj.filter == pdfFilterDCT {
				touched, isJPEG = blankEmbeddedJPEG(edit, rep, obj.stream)
			}
			if !isJPEG {
				touched = blankXPackets(edit, rep, obj.stream)
			}
			if touched {
				cleaned[int32(idx)] = true
			}
		}
	}

	// 4. What could not be done.
	switch {
	case infoUnreachable && doc.objStreams:
		rep.warn("The document information (title, author and similar) is stored in a compressed object stream and could not be removed.")
	case doc.objStreams:
		rep.warn("This PDF keeps some objects in compressed object streams, which cannot be inspected. Metadata stored there was not removed.")
	}
	if encrypted {
		rep.warn("This PDF is encrypted. Only metadata stored outside the encrypted content could be removed.")
	}
	expectedEOF := 1
	if doc.linearized {
		expectedEOF = 2 // a linearized file ends its first-page section with its own marker
	}
	if doc.eofMarkers > expectedEOF {
		rep.warn("This PDF was saved %d times incrementally. Earlier versions of its content are still inside the file.", doc.eofMarkers)
	}
	if doc.truncated {
		rep.warn("This PDF has more than %d objects. Only the first %d were inspected.", pdfMaxObjects, pdfMaxObjects)
	}

	// Every stream that was not cleaned on purpose must come through intact.
	protected := make([]span, 0, len(doc.objects))
	for idx, obj := range doc.objects {
		if obj.kind == pdfObjStream && !cleaned[int32(idx)] && obj.stream.len() > 0 {
			protected = append(protected, obj.stream)
		}
	}
	changed, err := edit.verify(data, protected)
	if err != nil {
		return nil, err
	}
	rep.MetadataBytesCleared = changed
	return edit.out, nil
}

// blankInfo empties an information dictionary: everything between its
// brackets becomes spaces. Values that are references to string objects are
// followed, and those strings are emptied too.
func (d *pdfDoc) blankInfo(edit *inPlaceEdit, rep *Report, dict span) {
	var keys []string
	var entries []MetadataEntry
	changed := 0
	parser := pdfParser{lx: pdfLexer{data: d.data[:dict.end], pos: dict.start}}
	parser.visit = func(e pdfEntry) {
		if !e.top {
			return
		}
		keys = append(keys, "/"+e.key)
		var decoded string
		switch e.value.kind {
		case pdfValString:
			decoded = decodePDFStringToken(d.data[e.value.start:e.value.end])
		case pdfValRef:
			for _, idx := range d.byRef[pdfObjRef{e.value.num, e.value.gen}] {
				if obj := d.objects[idx]; obj.kind == pdfObjString && obj.value.len() >= 2 {
					if decoded == "" {
						decoded = decodePDFStringToken(d.data[obj.value.start:obj.value.end])
					}
					// "(secret)" becomes "()" followed by spaces.
					closing := d.data[obj.value.end-1]
					changed += edit.write(obj.value.start+1, []byte{closing})
					changed += edit.fill(obj.value.start+2, obj.value.end, ' ')
				}
			}
		}
		if decoded != "" {
			if e.key == "CreationDate" || e.key == "ModDate" {
				decoded = formatPDFDate(decoded)
			}
			entries = append(entries, MetadataEntry{
				Category: pdfInfoCategory(e.key),
				Tag:      "/" + e.key,
				Value:    decoded,
			})
		}
	}
	if v, ok := parser.value(0); !ok || v.kind != pdfValDict || v.end != dict.end {
		return
	}
	changed += edit.fill(dict.start+2, dict.end-2, ' ')
	if changed == 0 {
		return
	}
	for _, key := range keys {
		rep.removed("%s", key)
	}
	for _, entry := range entries {
		rep.addEntry(entry.Category, entry.Tag, entry.Value)
	}
}

// blankXPackets overwrites every complete XMP packet inside the stream.
func blankXPackets(edit *inPlaceEdit, rep *Report, stream span) bool {
	data := edit.out
	touched := false
	for pos := stream.start; pos < stream.end; {
		i := bytes.Index(data[pos:stream.end], pdfXPacketOpen)
		if i < 0 {
			break
		}
		start := pos + i
		j := bytes.Index(data[start:stream.end], pdfXPacketEnd)
		if j < 0 {
			break
		}
		k := bytes.Index(data[start+j:stream.end], []byte("?>"))
		if k < 0 {
			break
		}
		end := start + j + k + 2
		extractXMP(data[start:end], rep)
		edit.fill(start, end, ' ')
		rep.removed("XMP packet")
		touched = true
		pos = end
	}
	return touched
}

// blankEmbeddedJPEG zeroes the metadata segments of a JPEG stored as a PDF
// image. Segment sizes do not change, so the stream keeps its length. PDF
// readers place images by the page content, never by EXIF, so nothing about
// the page changes.
//
// touched is set when the stream has segments that are, or already were,
// blanked. parsed is false when the stream is not a JPEG this package can
// walk; such a stream is left alone, with a warning if it visibly holds EXIF
// data.
func blankEmbeddedJPEG(edit *inPlaceEdit, rep *Report, stream span) (touched, parsed bool) {
	jpeg := bytes.Clone(edit.out[stream.start:stream.end])
	segs, _, err := parseJPEG(jpeg)
	if err != nil {
		if bytes.Contains(jpeg[:min(len(jpeg), 1<<16)], []byte(exifHeader)) {
			rep.warn("An embedded image carries EXIF data, such as camera details or a location, that could not be removed.")
		}
		return false, false
	}
	for _, seg := range segs {
		payload := jpeg[seg.payload.start:seg.payload.end]
		if classifyJPEGMarker(seg.marker) != jpegApp || isNeededJPEGSegment(seg.marker, payload) {
			continue
		}
		label := describeJPEGSegment(seg.marker, payload)
		if edit.fill(stream.start+seg.payload.start, stream.start+seg.payload.end, 0) > 0 {
			rep.removed("Embedded image %s", label)
			if seg.marker == jpegAPP1 && bytes.HasPrefix(payload, []byte(exifHeader)) {
				extractEXIF(payload[len(exifHeader):], rep, false)
			} else {
				extractJPEGSegmentMeta(seg.marker, payload, rep)
			}
		}
		// The range counts as cleaned even when it already held zeros, so
		// that the stream is checked segment by segment and not as a whole.
		touched = true
	}
	return touched, true
}

// isNeededJPEGSegment reports whether an APPn segment affects how a JPEG is
// decoded: the JFIF header, an ICC profile or the Adobe colour transform.
func isNeededJPEGSegment(marker byte, payload []byte) bool {
	switch marker {
	case jpegAPP0:
		return bytes.HasPrefix(payload, []byte(jfifHeader))
	case jpegAPP2:
		return bytes.HasPrefix(payload, []byte(iccHeader))
	case jpegAPP14:
		return bytes.HasPrefix(payload, []byte(adobeHeader))
	}
	return false
}
