// Package pdftool implements a pure-Go standard-library PDF parser, page-range
// parser, and document assembler supporting PDF merging, page extraction,
// splitting, and rotation (90/180/270 degrees CW). It supports standard xref
// tables, incremental updates, and PDF 1.5+ xref streams and object streams.
package pdftool

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"maps"
	"strconv"
	"strings"
)

const (
	// MaxPDFBytes bounds the size of a single input PDF.
	MaxPDFBytes = 100 << 20
	// MaxObjects bounds the total xref entries accepted from one PDF.
	MaxObjects = 200_000
	// MaxPages bounds the total page count accepted from one PDF.
	MaxPages = 5000
	// MaxInflateBytes bounds any single decompressed xref or object stream.
	MaxInflateBytes = 32 << 20
	maxNestDepth    = 64
	maxPrevChain    = 64
)

var (
	ErrNotPDF    = errors.New("not a PDF file: missing %PDF- header")
	ErrEncrypted = errors.New("this PDF is encrypted or password-protected and cannot be processed")
	ErrCorrupt   = errors.New("PDF file is corrupted or truncated")
)

// Kind identifies the type of a parsed PDF value.
type Kind int

const (
	KindNull Kind = iota
	KindBool
	KindInt
	KindReal
	KindName
	KindString
	KindArray
	KindDict
	KindRef
	KindStream
)

// DictEntry preserves key order for deterministic serialization.
type DictEntry struct {
	Key string // name without leading '/'
	Val Value
}

// Value is a parsed PDF object.
type Value struct {
	Kind   Kind
	Bool   bool
	Int    int64
	Real   string // raw numeric token to preserve exact precision
	Name   string // without leading '/'
	Bytes  []byte // literal/hex string or stream bytes
	IsHex  bool
	Array  []Value
	Dict   []DictEntry
	ObjNum int
	Gen    int
}

func (v Value) dictGet(key string) (Value, bool) {
	for _, e := range v.Dict {
		if e.Key == key {
			return e.Val, true
		}
	}
	return Value{}, false
}

type xrefEntry struct {
	kind     int // 0=free, 1=offset, 2=compressed in ObjStm
	offset   int // byte offset (kind 1) or ObjStm objNum (kind 2)
	genOrIdx int // gen (kind 1) or index in ObjStm (kind 2)
	inUse    bool
}

// PageInfo describes a single page in a parsed PDF document.
type PageInfo struct {
	Number    int     `json:"number"` // 1-based
	ObjNum    int     `json:"objNum"`
	Rotation  int     `json:"rotation"` // normalized 0, 90, 180, 270
	Width     float64 `json:"width"`    // MediaBox width in points (0 if unknown)
	Height    float64 `json:"height"`   // MediaBox height in points (0 if unknown)
	inherited map[string]Value
}

// Document represents a parsed PDF file.
type Document struct {
	data         []byte
	headerOffset int
	xref         map[int]xrefEntry
	trailer      Value
	objCache     map[int]Value
	objStmCache  map[int]map[int]Value
	inProgress   map[int]bool // objects being parsed right now, to refuse cycles
	Pages        []PageInfo
	Version      string
}

// Info is a lightweight summary of a parsed PDF.
type Info struct {
	Version   string     `json:"version"`
	PageCount int        `json:"pageCount"`
	ByteSize  int        `json:"byteSize"`
	Pages     []PageInfo `json:"pages"`
}

// Info returns metadata about the parsed document.
func (d *Document) Info() Info {
	return Info{
		Version:   d.Version,
		PageCount: len(d.Pages),
		ByteSize:  len(d.data),
		Pages:     d.Pages,
	}
}

// Parse parses a PDF document from raw bytes.
func Parse(data []byte) (*Document, error) {
	if len(data) == 0 {
		return nil, ErrNotPDF
	}
	if len(data) > MaxPDFBytes {
		return nil, fmt.Errorf("PDF exceeds the %d MB size limit", MaxPDFBytes>>20)
	}

	searchLimit := min(len(data), 1024)
	hdrIdx := bytes.Index(data[:searchLimit], []byte("%PDF-"))
	if hdrIdx < 0 {
		return nil, ErrNotPDF
	}

	// Read PDF version string (e.g. "1.7").
	verEnd := hdrIdx + 5
	for verEnd < len(data) && verEnd < hdrIdx+12 && data[verEnd] != '\r' && data[verEnd] != '\n' && data[verEnd] != ' ' {
		verEnd++
	}
	version := string(data[hdrIdx+5 : verEnd])

	doc := &Document{
		data:         data,
		headerOffset: hdrIdx,
		xref:         make(map[int]xrefEntry),
		objCache:     make(map[int]Value),
		inProgress:   make(map[int]bool),
		objStmCache:  make(map[int]map[int]Value),
		Version:      version,
	}

	startXRef, err := findStartXRef(data)
	if err != nil {
		return nil, err
	}

	if err := doc.loadXRefChain(startXRef); err != nil {
		return nil, err
	}

	// Check for encryption dictionary in trailer.
	if enc, ok := doc.trailer.dictGet("Encrypt"); ok && enc.Kind != KindNull {
		return nil, ErrEncrypted
	}

	if err := doc.collectPages(); err != nil {
		return nil, err
	}
	if len(doc.Pages) == 0 {
		return nil, fmt.Errorf("%w: document contains no pages", ErrCorrupt)
	}
	return doc, nil
}

func findStartXRef(data []byte) (int, error) {
	// Search the last 8 KiB first; fall back to full scan for PDFs with trailing padding.
	tailStart := max(0, len(data)-8192)
	idx := bytes.LastIndex(data[tailStart:], []byte("startxref"))
	if idx >= 0 {
		idx += tailStart
	} else {
		idx = bytes.LastIndex(data, []byte("startxref"))
	}
	if idx < 0 {
		return 0, fmt.Errorf("%w: missing startxref marker", ErrCorrupt)
	}
	p := &pdfParser{data: data, pos: idx + len("startxref")}
	p.skipWS()
	off, ok := p.readInt()
	if !ok || off < 0 {
		return 0, fmt.Errorf("%w: invalid startxref offset", ErrCorrupt)
	}
	return int(off), nil
}

func (d *Document) loadXRefChain(offset int) error {
	visited := map[int]bool{}
	cur := offset
	steps := 0

	for cur >= 0 {
		if visited[cur] {
			return fmt.Errorf("%w: cyclic xref /Prev reference", ErrCorrupt)
		}
		if steps++; steps > maxPrevChain {
			return fmt.Errorf("%w: too many incremental xref sections", ErrCorrupt)
		}
		visited[cur] = true

		absOff := d.headerOffset + cur
		if absOff < 0 || absOff >= len(d.data) {
			return fmt.Errorf("%w: xref offset %d out of bounds", ErrCorrupt, cur)
		}

		p := &pdfParser{data: d.data, pos: absOff}
		p.skipWS()

		var trailer Value
		var err error
		if p.matchKeyword("xref") {
			trailer, err = d.parseXRefTable(p)
			if err != nil {
				return err
			}
			// Hybrid-reference PDF: also load /XRefStm if present.
			if stmOff, ok := trailer.dictGet("XRefStm"); ok && stmOff.Kind == KindInt {
				stmAbs := d.headerOffset + int(stmOff.Int)
				if stmAbs >= 0 && stmAbs < len(d.data) {
					sp := &pdfParser{data: d.data, pos: stmAbs}
					_, _ = d.parseXRefStream(sp)
				}
			}
		} else {
			trailer, err = d.parseXRefStream(p)
			if err != nil {
				return err
			}
		}

		if d.trailer.Kind == KindNull {
			d.trailer = trailer
		} else {
			// Preserve latest trailer keys while back-filling missing ones (e.g. /Root or /Encrypt).
			for _, e := range trailer.Dict {
				if _, exists := d.trailer.dictGet(e.Key); !exists {
					d.trailer.Dict = append(d.trailer.Dict, e)
				}
			}
		}

		if prev, ok := trailer.dictGet("Prev"); ok && prev.Kind == KindInt {
			cur = int(prev.Int)
		} else {
			break
		}
	}
	return nil
}

func (d *Document) parseXRefTable(p *pdfParser) (Value, error) {
	for {
		p.skipWS()
		if p.matchKeyword("trailer") {
			break
		}
		startObj, ok := p.readInt()
		if !ok || startObj < 0 {
			return Value{}, fmt.Errorf("%w: invalid xref subsection start", ErrCorrupt)
		}
		p.skipWS()
		count, ok := p.readInt()
		if !ok || count < 0 || int(count) > MaxObjects {
			return Value{}, fmt.Errorf("%w: invalid xref subsection count", ErrCorrupt)
		}
		if len(d.xref)+int(count) > MaxObjects {
			return Value{}, fmt.Errorf("%w: xref exceeds maximum object limit", ErrCorrupt)
		}
		for i := range int(count) {
			p.skipWS()
			off, ok1 := p.readInt()
			p.skipWS()
			gen, ok2 := p.readInt()
			p.skipWS()
			if !ok1 || !ok2 || p.pos >= len(p.data) {
				return Value{}, fmt.Errorf("%w: truncated xref entry", ErrCorrupt)
			}
			flag := p.data[p.pos]
			p.pos++
			if flag != 'n' && flag != 'f' {
				return Value{}, fmt.Errorf("%w: invalid xref entry flag %q", ErrCorrupt, flag)
			}
			objNum := int(startObj) + i
			if _, exists := d.xref[objNum]; !exists {
				if flag == 'n' {
					d.xref[objNum] = xrefEntry{kind: 1, offset: int(off), genOrIdx: int(gen), inUse: true}
				} else {
					d.xref[objNum] = xrefEntry{kind: 0, inUse: false}
				}
			}
		}
	}
	p.skipWS()
	trailer, err := p.parseValue(0)
	if err != nil || trailer.Kind != KindDict {
		return Value{}, fmt.Errorf("%w: invalid trailer dictionary", ErrCorrupt)
	}
	return trailer, nil
}

func (d *Document) parseXRefStream(p *pdfParser) (Value, error) {
	p.skipWS()
	_, ok1 := p.readInt()
	p.skipWS()
	_, ok2 := p.readInt()
	p.skipWS()
	if !ok1 || !ok2 || !p.matchKeyword("obj") {
		return Value{}, fmt.Errorf("%w: expected xref stream object", ErrCorrupt)
	}
	val, err := p.parseValue(0)
	if err != nil || val.Kind != KindStream {
		return Value{}, fmt.Errorf("%w: invalid xref stream", ErrCorrupt)
	}
	typ, _ := val.dictGet("Type")
	if typ.Kind != KindName || typ.Name != "XRef" {
		return Value{}, fmt.Errorf("%w: object at startxref is not /XRef", ErrCorrupt)
	}

	wVal, ok := val.dictGet("W")
	if !ok || wVal.Kind != KindArray || len(wVal.Array) != 3 {
		return Value{}, fmt.Errorf("%w: invalid /W array in xref stream", ErrCorrupt)
	}
	var w [3]int
	for i := range 3 {
		if wVal.Array[i].Kind != KindInt || wVal.Array[i].Int < 0 || wVal.Array[i].Int > 8 {
			return Value{}, fmt.Errorf("%w: invalid /W width in xref stream", ErrCorrupt)
		}
		w[i] = int(wVal.Array[i].Int)
	}
	rowLen := w[0] + w[1] + w[2]
	if rowLen == 0 {
		return Value{}, fmt.Errorf("%w: zero-width xref stream entry", ErrCorrupt)
	}

	sizeVal, ok := val.dictGet("Size")
	if !ok || sizeVal.Kind != KindInt || sizeVal.Int <= 0 {
		return Value{}, fmt.Errorf("%w: missing /Size in xref stream", ErrCorrupt)
	}

	var indexPairs []int
	if idxVal, ok := val.dictGet("Index"); ok && idxVal.Kind == KindArray && len(idxVal.Array)%2 == 0 {
		for _, elem := range idxVal.Array {
			if elem.Kind != KindInt {
				return Value{}, fmt.Errorf("%w: invalid /Index in xref stream", ErrCorrupt)
			}
			indexPairs = append(indexPairs, int(elem.Int))
		}
	} else {
		indexPairs = []int{0, int(sizeVal.Int)}
	}

	decoded, err := decodeStreamBytes(val)
	if err != nil {
		return Value{}, fmt.Errorf("%w: decoding xref stream: %w", ErrCorrupt, err)
	}

	readBE := func(b []byte) int {
		v := 0
		for _, c := range b {
			v = (v << 8) | int(c)
		}
		return v
	}

	pos := 0
	for pIdx := 0; pIdx < len(indexPairs); pIdx += 2 {
		startObj := indexPairs[pIdx]
		count := indexPairs[pIdx+1]
		if count < 0 || len(d.xref)+count > MaxObjects {
			return Value{}, fmt.Errorf("%w: xref stream exceeds object limit", ErrCorrupt)
		}
		for i := range count {
			if pos+rowLen > len(decoded) {
				return Value{}, fmt.Errorf("%w: truncated xref stream data", ErrCorrupt)
			}
			f1 := 1
			if w[0] > 0 {
				f1 = readBE(decoded[pos : pos+w[0]])
			}
			f2 := readBE(decoded[pos+w[0] : pos+w[0]+w[1]])
			f3 := readBE(decoded[pos+w[0]+w[1] : pos+rowLen])
			pos += rowLen

			objNum := startObj + i
			if _, exists := d.xref[objNum]; !exists {
				switch f1 {
				case 0:
					d.xref[objNum] = xrefEntry{kind: 0, inUse: false}
				case 1:
					d.xref[objNum] = xrefEntry{kind: 1, offset: f2, genOrIdx: f3, inUse: true}
				case 2:
					d.xref[objNum] = xrefEntry{kind: 2, offset: f2, genOrIdx: f3, inUse: true}
				}
			}
		}
	}

	return Value{Kind: KindDict, Dict: val.Dict}, nil
}

// Resolve resolves an indirect reference or returns the value as-is.
func (d *Document) Resolve(v Value) (Value, error) {
	seen := map[int]bool{}
	cur := v
	for cur.Kind == KindRef {
		if seen[cur.ObjNum] {
			return Value{}, fmt.Errorf("%w: cyclic indirect reference %d", ErrCorrupt, cur.ObjNum)
		}
		seen[cur.ObjNum] = true
		obj, err := d.GetObject(cur.ObjNum)
		if err != nil {
			return Value{}, err
		}
		cur = obj
	}
	return cur, nil
}

// GetObject retrieves indirect object objNum from the document.
func (d *Document) GetObject(objNum int) (Value, error) {
	if cached, ok := d.objCache[objNum]; ok {
		return cached, nil
	}
	entry, ok := d.xref[objNum]
	if !ok || !entry.inUse {
		return Value{Kind: KindNull}, nil
	}
	if d.inProgress[objNum] {
		return Value{}, fmt.Errorf("%w: cyclic reference to object %d", ErrCorrupt, objNum)
	}
	if d.inProgress == nil {
		d.inProgress = make(map[int]bool)
	}
	d.inProgress[objNum] = true
	defer delete(d.inProgress, objNum)
	if entry.kind == 2 {
		return d.getObjectFromStream(entry.offset, objNum)
	}
	absOff := d.headerOffset + entry.offset
	if absOff < 0 || absOff >= len(d.data) {
		return Value{}, fmt.Errorf("%w: object %d offset out of bounds", ErrCorrupt, objNum)
	}
	p := &pdfParser{data: d.data, pos: absOff, doc: d}
	p.skipWS()
	num, ok1 := p.readInt()
	p.skipWS()
	_, ok2 := p.readInt()
	p.skipWS()
	if !ok1 || !ok2 || int(num) != objNum || !p.matchKeyword("obj") {
		return Value{}, fmt.Errorf("%w: invalid indirect object header for %d", ErrCorrupt, objNum)
	}
	val, err := p.parseValue(0)
	if err != nil {
		return Value{}, fmt.Errorf("%w: object %d: %w", ErrCorrupt, objNum, err)
	}
	d.objCache[objNum] = val
	return val, nil
}

func (d *Document) getObjectFromStream(stmObjNum, targetObjNum int) (Value, error) {
	if table, ok := d.objStmCache[stmObjNum]; ok {
		if val, found := table[targetObjNum]; found {
			return val, nil
		}
		return Value{Kind: KindNull}, nil
	}
	if e, ok := d.xref[stmObjNum]; ok && e.kind == 2 {
		return Value{}, fmt.Errorf("%w: /ObjStm %d is stored inside an object stream", ErrCorrupt, stmObjNum)
	}
	stmObj, err := d.GetObject(stmObjNum)
	if err != nil || stmObj.Kind != KindStream {
		return Value{}, fmt.Errorf("%w: invalid /ObjStm %d", ErrCorrupt, stmObjNum)
	}
	nVal, ok1 := stmObj.dictGet("N")
	firstVal, ok2 := stmObj.dictGet("First")
	if !ok1 || !ok2 || nVal.Kind != KindInt || firstVal.Kind != KindInt || nVal.Int < 0 || firstVal.Int < 0 {
		return Value{}, fmt.Errorf("%w: malformed /ObjStm %d header", ErrCorrupt, stmObjNum)
	}
	decoded, err := decodeStreamBytes(stmObj)
	if err != nil {
		return Value{}, fmt.Errorf("%w: decoding /ObjStm %d: %w", ErrCorrupt, stmObjNum, err)
	}
	first := int(firstVal.Int)
	if first > len(decoded) {
		return Value{}, fmt.Errorf("%w: /ObjStm %d /First out of bounds", ErrCorrupt, stmObjNum)
	}

	if nVal.Int > MaxObjects || nVal.Int > int64(len(decoded))/2 {
		return Value{}, fmt.Errorf("%w: /ObjStm %d /N out of range", ErrCorrupt, stmObjNum)
	}
	hdr := &pdfParser{data: decoded[:first], pos: 0}
	type pair struct{ objNum, off int }
	pairs := make([]pair, 0, nVal.Int)
	for range int(nVal.Int) {
		hdr.skipWS()
		on, okA := hdr.readInt()
		hdr.skipWS()
		of, okB := hdr.readInt()
		if !okA || !okB || of < 0 {
			return Value{}, fmt.Errorf("%w: truncated /ObjStm %d index", ErrCorrupt, stmObjNum)
		}
		pairs = append(pairs, pair{objNum: int(on), off: int(of)})
	}

	table := make(map[int]Value, len(pairs))
	for _, pr := range pairs {
		start := first + pr.off
		if start < first || start >= len(decoded) {
			return Value{}, fmt.Errorf("%w: /ObjStm %d entry offset out of bounds", ErrCorrupt, stmObjNum)
		}
		op := &pdfParser{data: decoded, pos: start, doc: d}
		val, err := op.parseValue(0)
		if err != nil {
			return Value{}, fmt.Errorf("%w: parsing object %d in /ObjStm %d: %w", ErrCorrupt, pr.objNum, stmObjNum, err)
		}
		table[pr.objNum] = val
		d.objCache[pr.objNum] = val
	}
	d.objStmCache[stmObjNum] = table

	if val, found := table[targetObjNum]; found {
		return val, nil
	}
	return Value{Kind: KindNull}, nil
}

func (d *Document) collectPages() error {
	rootRef, ok := d.trailer.dictGet("Root")
	if !ok {
		return fmt.Errorf("%w: trailer missing /Root", ErrCorrupt)
	}
	catalog, err := d.Resolve(rootRef)
	if err != nil || catalog.Kind != KindDict {
		return fmt.Errorf("%w: invalid /Root catalog", ErrCorrupt)
	}
	pagesRef, ok := catalog.dictGet("Pages")
	if !ok {
		return fmt.Errorf("%w: catalog missing /Pages", ErrCorrupt)
	}

	visited := map[int]bool{}
	var walk func(ref Value, inherited map[string]Value, depth int) error
	walk = func(ref Value, inherited map[string]Value, depth int) error {
		if depth > maxNestDepth {
			return fmt.Errorf("%w: page tree exceeds maximum depth", ErrCorrupt)
		}
		objNum := 0
		if ref.Kind == KindRef {
			objNum = ref.ObjNum
			if visited[objNum] {
				return fmt.Errorf("%w: cyclic page tree node %d", ErrCorrupt, objNum)
			}
			visited[objNum] = true
		}
		node, err := d.Resolve(ref)
		if err != nil || node.Kind != KindDict {
			return fmt.Errorf("%w: invalid page tree node", ErrCorrupt)
		}

		// Merge inheritable attributes (PDF spec Table 30).
		nextInh := make(map[string]Value, len(inherited)+4)
		maps.Copy(nextInh, inherited)
		for _, key := range []string{"Resources", "MediaBox", "CropBox", "Rotate"} {
			if val, exists := node.dictGet(key); exists {
				nextInh[key] = val
			}
		}

		typ, _ := node.dictGet("Type")
		if typ.Kind == KindName && typ.Name == "Page" {
			if len(d.Pages) >= MaxPages {
				return fmt.Errorf("%w: document exceeds %d-page limit", ErrCorrupt, MaxPages)
			}
			rot := 0
			if rv, ok := nextInh["Rotate"]; ok {
				if resolved, err := d.Resolve(rv); err == nil && resolved.Kind == KindInt {
					rot = normalizeRotation(int(resolved.Int))
				}
			}
			var w, h float64
			if mb, ok := nextInh["MediaBox"]; ok {
				if resolved, err := d.Resolve(mb); err == nil && resolved.Kind == KindArray && len(resolved.Array) == 4 {
					x0, ok0 := valFloat(resolved.Array[0])
					y0, ok1 := valFloat(resolved.Array[1])
					x1, ok2 := valFloat(resolved.Array[2])
					y1, ok3 := valFloat(resolved.Array[3])
					if ok0 && ok1 && ok2 && ok3 {
						w = x1 - x0
						h = y1 - y0
						if w < 0 {
							w = -w
						}
						if h < 0 {
							h = -h
						}
					}
				}
			}
			d.Pages = append(d.Pages, PageInfo{
				Number:    len(d.Pages) + 1,
				ObjNum:    objNum,
				Rotation:  rot,
				Width:     w,
				Height:    h,
				inherited: nextInh,
			})
			return nil
		}

		kidsVal, ok := node.dictGet("Kids")
		if !ok {
			return fmt.Errorf("%w: /Pages node missing /Kids", ErrCorrupt)
		}
		kids, err := d.Resolve(kidsVal)
		if err != nil || kids.Kind != KindArray {
			return fmt.Errorf("%w: invalid /Kids array", ErrCorrupt)
		}
		for _, kid := range kids.Array {
			if err := walk(kid, nextInh, depth+1); err != nil {
				return err
			}
		}
		return nil
	}

	return walk(pagesRef, map[string]Value{}, 0)
}

func normalizeRotation(deg int) int {
	r := ((deg % 360) + 360) % 360
	return (r / 90) * 90
}

func valFloat(v Value) (float64, bool) {
	switch v.Kind {
	case KindInt:
		return float64(v.Int), true
	case KindReal:
		f, err := strconv.ParseFloat(v.Real, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

// --- Stream decompression & PNG predictor ------------------------------------

func decodeStreamBytes(stm Value) ([]byte, error) {
	data := stm.Bytes
	filterVal, hasFilter := stm.dictGet("Filter")
	if !hasFilter {
		return data, nil
	}
	var filters []string
	switch filterVal.Kind {
	case KindName:
		filters = []string{filterVal.Name}
	case KindArray:
		for _, f := range filterVal.Array {
			if f.Kind == KindName {
				filters = append(filters, f.Name)
			}
		}
	default:
		return nil, errors.New("unsupported /Filter type")
	}

	for _, f := range filters {
		switch f {
		case "FlateDecode":
			r, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, err
			}
			limited := io.LimitReader(r, MaxInflateBytes+1)
			out, err := io.ReadAll(limited)
			_ = r.Close()
			if err != nil {
				return nil, err
			}
			if len(out) > MaxInflateBytes {
				return nil, errors.New("decompressed stream exceeds size limit")
			}
			data = out
		default:
			return nil, fmt.Errorf("unsupported stream filter /%s", f)
		}
	}

	if parms, ok := stm.dictGet("DecodeParms"); ok && parms.Kind == KindDict {
		predVal, hasPred := parms.dictGet("Predictor")
		if hasPred && predVal.Kind == KindInt && predVal.Int >= 10 {
			cols := 1
			if cVal, ok := parms.dictGet("Columns"); ok && cVal.Kind == KindInt && cVal.Int > 0 {
				cols = int(cVal.Int)
			}
			colors := 1
			if cVal, ok := parms.dictGet("Colors"); ok && cVal.Kind == KindInt && cVal.Int > 0 {
				colors = int(cVal.Int)
			}
			bpc := 8
			if bVal, ok := parms.dictGet("BitsPerComponent"); ok && bVal.Kind == KindInt && bVal.Int > 0 {
				bpc = int(bVal.Int)
			}
			var err error
			data, err = undoPNGPredictor(data, cols, colors, bpc)
			if err != nil {
				return nil, err
			}
		}
	}
	return data, nil
}

func undoPNGPredictor(data []byte, cols, colors, bpc int) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	if colors < 1 || colors > 16 || (bpc != 1 && bpc != 2 && bpc != 4 && bpc != 8 && bpc != 16) ||
		cols < 1 || cols > MaxInflateBytes {
		return nil, errors.New("invalid PNG predictor parameters")
	}
	bpp := max(1, (colors*bpc+7)/8)
	// cols <= 2^25, colors <= 16 and bpc <= 16, so this cannot overflow.
	rowBytes := (cols*colors*bpc + 7) / 8
	stride := rowBytes + 1
	if stride <= 1 || stride > len(data) || len(data)%stride != 0 {
		return nil, errors.New("invalid PNG predictor row length")
	}
	rows := len(data) / stride
	out := make([]byte, rows*rowBytes)
	prev := make([]byte, rowBytes)

	for r := range rows {
		filterType := data[r*stride]
		src := data[r*stride+1 : (r+1)*stride]
		dst := out[r*rowBytes : (r+1)*rowBytes]
		switch filterType {
		case 0: // None
			copy(dst, src)
		case 1: // Sub
			for i := range rowBytes {
				var left byte
				if i >= bpp {
					left = dst[i-bpp]
				}
				dst[i] = src[i] + left
			}
		case 2: // Up
			for i := range rowBytes {
				dst[i] = src[i] + prev[i]
			}
		case 3: // Average
			for i := range rowBytes {
				var left int
				if i >= bpp {
					left = int(dst[i-bpp])
				}
				dst[i] = byte(int(src[i]) + (left+int(prev[i]))/2)
			}
		case 4: // Paeth
			for i := range rowBytes {
				var a, c int
				if i >= bpp {
					a = int(dst[i-bpp])
					c = int(prev[i-bpp])
				}
				b := int(prev[i])
				dst[i] = byte(int(src[i]) + paeth(a, b, c))
			}
		default:
			return nil, fmt.Errorf("unknown PNG predictor filter %d", filterType)
		}
		copy(prev, dst)
	}
	return out, nil
}

func paeth(a, b, c int) int {
	p := a + b - c
	pa := p - a
	if pa < 0 {
		pa = -pa
	}
	pb := p - b
	if pb < 0 {
		pb = -pb
	}
	pc := p - c
	if pc < 0 {
		pc = -pc
	}
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

// --- Low-level PDF Lexer / Parser -------------------------------------------

type pdfParser struct {
	data []byte
	pos  int
	doc  *Document
}

func isPDFWS(c byte) bool {
	return c == 0 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isPDFDelim(c byte) bool {
	return c == '(' || c == ')' || c == '<' || c == '>' || c == '[' || c == ']' || c == '{' || c == '}' || c == '/' || c == '%'
}

func (p *pdfParser) skipWS() {
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if isPDFWS(c) {
			p.pos++
			continue
		}
		if c == '%' {
			for p.pos < len(p.data) && p.data[p.pos] != '\n' && p.data[p.pos] != '\r' {
				p.pos++
			}
			continue
		}
		break
	}
}

func (p *pdfParser) matchKeyword(kw string) bool {
	if p.pos+len(kw) > len(p.data) {
		return false
	}
	for i := range len(kw) {
		if p.data[p.pos+i] != kw[i] {
			return false
		}
	}
	end := p.pos + len(kw)
	if end < len(p.data) && !isPDFWS(p.data[end]) && !isPDFDelim(p.data[end]) {
		return false
	}
	p.pos = end
	return true
}

func (p *pdfParser) readInt() (int64, bool) {
	start := p.pos
	if p.pos < len(p.data) && (p.data[p.pos] == '+' || p.data[p.pos] == '-') {
		p.pos++
	}
	digits := p.pos
	for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
		p.pos++
	}
	if p.pos == digits {
		p.pos = start
		return 0, false
	}
	v, err := strconv.ParseInt(string(p.data[start:p.pos]), 10, 64)
	if err != nil {
		p.pos = start
		return 0, false
	}
	return v, true
}

func (p *pdfParser) parseValue(depth int) (Value, error) {
	if depth > maxNestDepth {
		return Value{}, errors.New("maximum nesting depth exceeded")
	}
	p.skipWS()
	if p.pos >= len(p.data) {
		return Value{}, errors.New("unexpected EOF")
	}
	c := p.data[p.pos]
	switch {
	case c == '<' && p.pos+1 < len(p.data) && p.data[p.pos+1] == '<':
		return p.parseDictOrStream(depth)
	case c == '<':
		return p.parseHexString()
	case c == '(':
		return p.parseLiteralString()
	case c == '[':
		return p.parseArray(depth)
	case c == '/':
		return p.parseName(), nil
	case p.matchKeyword("true"):
		return Value{Kind: KindBool, Bool: true}, nil
	case p.matchKeyword("false"):
		return Value{Kind: KindBool, Bool: false}, nil
	case p.matchKeyword("null"):
		return Value{Kind: KindNull}, nil
	case c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9'):
		return p.parseNumberOrRef()
	default:
		return Value{}, fmt.Errorf("unexpected token byte 0x%02x at %d", c, p.pos)
	}
}

func (p *pdfParser) parseName() Value {
	p.pos++ // skip '/'
	var b strings.Builder
	for p.pos < len(p.data) && !isPDFWS(p.data[p.pos]) && !isPDFDelim(p.data[p.pos]) {
		if p.data[p.pos] == '#' && p.pos+2 < len(p.data) {
			if h1, ok1 := hexNib(p.data[p.pos+1]); ok1 {
				if h2, ok2 := hexNib(p.data[p.pos+2]); ok2 {
					b.WriteByte((h1 << 4) | h2)
					p.pos += 3
					continue
				}
			}
		}
		b.WriteByte(p.data[p.pos])
		p.pos++
	}
	return Value{Kind: KindName, Name: b.String()}
}

func hexNib(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func (p *pdfParser) parseLiteralString() (Value, error) {
	p.pos++ // skip '('
	var out []byte
	depth := 1
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		p.pos++
		if c == '\\' {
			if p.pos >= len(p.data) {
				return Value{}, errors.New("unterminated escape in string")
			}
			esc := p.data[p.pos]
			p.pos++
			switch esc {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '(', ')', '\\':
				out = append(out, esc)
			case '\r':
				if p.pos < len(p.data) && p.data[p.pos] == '\n' {
					p.pos++
				}
			case '\n':
				// line continuation
			default:
				if esc >= '0' && esc <= '7' {
					val := int(esc - '0')
					for range 2 {
						if p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '7' {
							val = val*8 + int(p.data[p.pos]-'0')
							p.pos++
						} else {
							break
						}
					}
					out = append(out, byte(val&0xFF))
				} else {
					out = append(out, esc)
				}
			}
			continue
		}
		switch c {
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return Value{Kind: KindString, Bytes: out}, nil
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return Value{}, errors.New("unterminated literal string")
}

func (p *pdfParser) parseHexString() (Value, error) {
	p.pos++ // skip '<'
	var nibs []byte
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		p.pos++
		if c == '>' {
			out := make([]byte, (len(nibs)+1)/2)
			for i := 0; i < len(nibs); i += 2 {
				hi := nibs[i]
				var lo byte
				if i+1 < len(nibs) {
					lo = nibs[i+1]
				}
				out[i/2] = (hi << 4) | lo
			}
			return Value{Kind: KindString, Bytes: out, IsHex: true}, nil
		}
		if isPDFWS(c) {
			continue
		}
		n, ok := hexNib(c)
		if !ok {
			return Value{}, errors.New("invalid character in hex string")
		}
		nibs = append(nibs, n)
	}
	return Value{}, errors.New("unterminated hex string")
}

func (p *pdfParser) parseArray(depth int) (Value, error) {
	p.pos++ // skip '['
	var items []Value
	for {
		p.skipWS()
		if p.pos >= len(p.data) {
			return Value{}, errors.New("unterminated array")
		}
		if p.data[p.pos] == ']' {
			p.pos++
			return Value{Kind: KindArray, Array: items}, nil
		}
		v, err := p.parseValue(depth + 1)
		if err != nil {
			return Value{}, err
		}
		items = append(items, v)
	}
}

func (p *pdfParser) parseDictOrStream(depth int) (Value, error) {
	p.pos += 2 // skip '<<'
	var entries []DictEntry
	for {
		p.skipWS()
		if p.pos >= len(p.data) {
			return Value{}, errors.New("unterminated dictionary")
		}
		if p.data[p.pos] == '>' && p.pos+1 < len(p.data) && p.data[p.pos+1] == '>' {
			p.pos += 2
			break
		}
		if p.data[p.pos] != '/' {
			return Value{}, fmt.Errorf("expected name key in dictionary at %d", p.pos)
		}
		key := p.parseName()
		val, err := p.parseValue(depth + 1)
		if err != nil {
			return Value{}, err
		}
		entries = append(entries, DictEntry{Key: key.Name, Val: val})
	}
	dict := Value{Kind: KindDict, Dict: entries}

	// Check if immediately followed by a stream.
	saved := p.pos
	p.skipWS()
	if p.matchKeyword("stream") {
		switch {
		case p.pos < len(p.data) && p.data[p.pos] == '\r':
			p.pos++
			if p.pos < len(p.data) && p.data[p.pos] == '\n' {
				p.pos++
			}
		case p.pos < len(p.data) && p.data[p.pos] == '\n':
			p.pos++
		default:
			return Value{}, errors.New("stream keyword not followed by newline")
		}

		length := -1
		if lv, ok := dict.dictGet("Length"); ok {
			if lv.Kind == KindInt {
				length = int(lv.Int)
			} else if lv.Kind == KindRef && p.doc != nil {
				if p.doc.inProgress[lv.ObjNum] {
					return Value{}, fmt.Errorf("%w: stream /Length refers to its own object %d", ErrCorrupt, lv.ObjNum)
				}
				if resolved, err := p.doc.Resolve(lv); err == nil && resolved.Kind == KindInt {
					length = int(resolved.Int)
				}
			}
		}

		var stmBytes []byte
		if length >= 0 && length <= len(p.data)-p.pos {
			start := p.pos
			stmBytes = append([]byte(nil), p.data[start:start+length]...)
			p.pos += length
			p.skipWS()
			if !p.matchKeyword("endstream") {
				// Fallback: locate endstream after stream start.
				if endIdx := bytes.Index(p.data[start:], []byte("endstream")); endIdx >= 0 {
					end := start + endIdx
					for end > start && (p.data[end-1] == '\n' || p.data[end-1] == '\r') {
						end--
					}
					stmBytes = append([]byte(nil), p.data[start:end]...)
					p.pos = start + endIdx + len("endstream")
				}
			}
		} else {
			endIdx := bytes.Index(p.data[p.pos:], []byte("endstream"))
			if endIdx < 0 {
				return Value{}, errors.New("unterminated stream")
			}
			end := p.pos + endIdx
			for end > p.pos && (p.data[end-1] == '\n' || p.data[end-1] == '\r') {
				end--
			}
			stmBytes = append([]byte(nil), p.data[p.pos:end]...)
			p.pos += endIdx + len("endstream")
		}
		return Value{Kind: KindStream, Dict: entries, Bytes: stmBytes}, nil
	}
	p.pos = saved
	return dict, nil
}

func (p *pdfParser) parseNumberOrRef() (Value, error) {
	start := p.pos
	isReal := false
	if p.data[p.pos] == '+' || p.data[p.pos] == '-' {
		p.pos++
	}
	for p.pos < len(p.data) && ((p.data[p.pos] >= '0' && p.data[p.pos] <= '9') || p.data[p.pos] == '.') {
		if p.data[p.pos] == '.' {
			isReal = true
		}
		p.pos++
	}
	tok := string(p.data[start:p.pos])
	if isReal {
		if _, err := strconv.ParseFloat(tok, 64); err != nil {
			return Value{}, fmt.Errorf("invalid real number %q", tok)
		}
		return Value{Kind: KindReal, Real: tok}, nil
	}
	n, err := strconv.ParseInt(tok, 10, 64)
	if err != nil {
		return Value{}, fmt.Errorf("invalid integer %q", tok)
	}

	// Lookahead for "N G R" indirect reference.
	if n > 0 {
		saved := p.pos
		p.skipWS()
		gen, okGen := p.readInt()
		if okGen && gen >= 0 {
			p.skipWS()
			if p.matchKeyword("R") {
				return Value{Kind: KindRef, ObjNum: int(n), Gen: int(gen)}, nil
			}
		}
		p.pos = saved
	}
	return Value{Kind: KindInt, Int: n}, nil
}
