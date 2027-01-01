package pdftool

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// PageSelection chooses one page from one input document and applies an
// optional clockwise rotation delta (in multiples of 90 degrees).
type PageSelection struct {
	DocIndex    int // 0-based index into docs
	PageIndex   int // 0-based index into docs[DocIndex].Pages
	ExtraRotate int // additional clockwise rotation (0, 90, 180, 270)
}

// ParsePageRanges parses a user page range specification such as "all",
// "1-3, 5", or "4-2" against a document with totalPages pages.
// It returns the flat list of 1-based page numbers and the per-segment groups.
func ParsePageRanges(spec string, totalPages int) (pages []int, segments [][]int, err error) {
	if totalPages <= 0 {
		return nil, nil, errors.New("document has no pages")
	}
	trimmed := strings.TrimSpace(spec)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		all := make([]int, totalPages)
		for i := range totalPages {
			all[i] = i + 1
		}
		return all, [][]int{all}, nil
	}

	for rawPart := range strings.SplitSeq(trimmed, ",") {
		part := strings.TrimSpace(rawPart)
		if part == "" {
			return nil, nil, fmt.Errorf("empty page range item in %q", spec)
		}
		if leftRaw, rightRaw, hasDash := strings.Cut(part, "-"); hasDash {
			leftStr := strings.TrimSpace(leftRaw)
			rightStr := strings.TrimSpace(rightRaw)
			a, errA := strconv.Atoi(leftStr)
			b, errB := strconv.Atoi(rightStr)
			if errA != nil || errB != nil || leftStr == "" || rightStr == "" {
				return nil, nil, fmt.Errorf("invalid page range %q", part)
			}
			if a < 1 || a > totalPages {
				return nil, nil, fmt.Errorf("page %d is out of range (document has %d %s)", a, totalPages, pageWord(totalPages))
			}
			if b < 1 || b > totalPages {
				return nil, nil, fmt.Errorf("page %d is out of range (document has %d %s)", b, totalPages, pageWord(totalPages))
			}
			var seg []int
			if a <= b {
				for p := a; p <= b; p++ {
					seg = append(seg, p)
				}
			} else {
				for p := a; p >= b; p-- {
					seg = append(seg, p)
				}
			}
			pages = append(pages, seg...)
			segments = append(segments, seg)
		} else {
			p, errP := strconv.Atoi(part)
			if errP != nil {
				return nil, nil, fmt.Errorf("invalid page number %q", part)
			}
			if p < 1 || p > totalPages {
				return nil, nil, fmt.Errorf("page %d is out of range (document has %d %s)", p, totalPages, pageWord(totalPages))
			}
			pages = append(pages, p)
			segments = append(segments, []int{p})
		}
	}
	if len(pages) > MaxPages {
		return nil, nil, fmt.Errorf("selection exceeds %d-page limit", MaxPages)
	}
	return pages, segments, nil
}

func pageWord(n int) string {
	if n == 1 {
		return "page"
	}
	return "pages"
}

// Merge combines two or more PDF byte slices into one valid PDF document.
func Merge(inputs [][]byte) ([]byte, error) {
	if len(inputs) < 2 {
		return nil, errors.New("select at least two PDF files to merge")
	}
	docs := make([]*Document, len(inputs))
	var sels []PageSelection
	for i, raw := range inputs {
		doc, err := Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("file %d: %w", i+1, err)
		}
		docs[i] = doc
		for p := range len(doc.Pages) {
			sels = append(sels, PageSelection{DocIndex: i, PageIndex: p})
		}
	}
	return Assemble(docs, sels)
}

// ExtractAndRotate parses a PDF, selects pages according to rangeSpec, applies
// per-page clockwise rotations (keyed by 1-based page number), and emits a
// valid PDF.
func ExtractAndRotate(input []byte, rangeSpec string, rotations map[int]int) ([]byte, error) {
	doc, err := Parse(input)
	if err != nil {
		return nil, err
	}
	pageNums, _, err := ParsePageRanges(rangeSpec, len(doc.Pages))
	if err != nil {
		return nil, err
	}
	sels := make([]PageSelection, len(pageNums))
	for i, pn := range pageNums {
		extra := 0
		if rotations != nil {
			extra = rotations[pn]
		}
		sels[i] = PageSelection{
			DocIndex:    0,
			PageIndex:   pn - 1,
			ExtraRotate: extra,
		}
	}
	return Assemble([]*Document{doc}, sels)
}

// SplitParts splits a PDF into separate PDFs, one per range segment (or one per
// page when splitEachPage is true), applying per-page clockwise rotations.
func SplitParts(input []byte, rangeSpec string, rotations map[int]int, splitEachPage bool) ([][]byte, []string, error) {
	doc, err := Parse(input)
	if err != nil {
		return nil, nil, err
	}
	pageNums, segments, err := ParsePageRanges(rangeSpec, len(doc.Pages))
	if err != nil {
		return nil, nil, err
	}
	groups := segments
	if splitEachPage {
		groups = make([][]int, len(pageNums))
		for i, pn := range pageNums {
			groups[i] = []int{pn}
		}
	}
	out := make([][]byte, len(groups))
	labels := make([]string, len(groups))
	for i, grp := range groups {
		sels := make([]PageSelection, len(grp))
		for j, pn := range grp {
			extra := 0
			if rotations != nil {
				extra = rotations[pn]
			}
			sels[j] = PageSelection{DocIndex: 0, PageIndex: pn - 1, ExtraRotate: extra}
		}
		pdfBytes, err := Assemble([]*Document{doc}, sels)
		if err != nil {
			return nil, nil, err
		}
		out[i] = pdfBytes
		if len(grp) == 1 {
			labels[i] = fmt.Sprintf("page-%d", grp[0])
		} else {
			labels[i] = fmt.Sprintf("pages-%d-%d", grp[0], grp[len(grp)-1])
		}
	}
	return out, labels, nil
}

// Assemble constructs a fresh, valid PDF 1.7 document from the chosen pages
// across one or more parsed documents, with clean object renumbering, merged
// /Pages tree, materialized inherited attributes, and a clean classic xref.
func Assemble(docs []*Document, selections []PageSelection) ([]byte, error) {
	if len(selections) == 0 {
		return nil, errors.New("no pages selected")
	}

	type objKey struct{ docIdx, oldNum int }
	type outObj struct {
		num int
		val Value
	}

	// Object 1 = Catalog, Object 2 = root /Pages.
	nextNum := 3
	objects := make([]outObj, 2) // placeholders for 1 and 2
	refMap := make(map[objKey]int)
	pageRefs := make([]Value, 0, len(selections))

	var copyValue func(docIdx int, v Value, depth int) (Value, error)
	copyObject := func(docIdx, oldNum, depth int) (int, error) {
		key := objKey{docIdx, oldNum}
		if mapped, ok := refMap[key]; ok {
			return mapped, nil
		}
		raw, err := docs[docIdx].GetObject(oldNum)
		if err != nil {
			return 0, err
		}
		// Avoid pulling entire source document via back-references to Catalog/Pages.
		if raw.Kind == KindDict {
			if t, ok := raw.dictGet("Type"); ok && t.Kind == KindName && (t.Name == "Catalog" || t.Name == "Pages") {
				return 0, nil
			}
		}
		newNum := nextNum
		nextNum++
		refMap[key] = newNum
		slot := len(objects)
		objects = append(objects, outObj{num: newNum})

		cloned, err := copyValue(docIdx, raw, depth+1)
		if err != nil {
			return 0, err
		}
		objects[slot].val = cloned
		return newNum, nil
	}

	copyValue = func(docIdx int, v Value, depth int) (Value, error) {
		if depth > maxNestDepth {
			return Value{Kind: KindNull}, nil
		}
		switch v.Kind {
		case KindRef:
			mapped, err := copyObject(docIdx, v.ObjNum, depth)
			if err != nil {
				return Value{}, err
			}
			if mapped == 0 {
				return Value{Kind: KindNull}, nil
			}
			return Value{Kind: KindRef, ObjNum: mapped, Gen: 0}, nil
		case KindArray:
			arr := make([]Value, len(v.Array))
			for i, elem := range v.Array {
				c, err := copyValue(docIdx, elem, depth+1)
				if err != nil {
					return Value{}, err
				}
				arr[i] = c
			}
			return Value{Kind: KindArray, Array: arr}, nil
		case KindDict:
			entries := make([]DictEntry, 0, len(v.Dict))
			for _, e := range v.Dict {
				c, err := copyValue(docIdx, e.Val, depth+1)
				if err != nil {
					return Value{}, err
				}
				entries = append(entries, DictEntry{Key: e.Key, Val: c})
			}
			return Value{Kind: KindDict, Dict: entries}, nil
		case KindStream:
			entries := make([]DictEntry, 0, len(v.Dict)+1)
			hasLen := false
			for _, e := range v.Dict {
				if e.Key == "Length" {
					entries = append(entries, DictEntry{Key: "Length", Val: Value{Kind: KindInt, Int: int64(len(v.Bytes))}})
					hasLen = true
					continue
				}
				c, err := copyValue(docIdx, e.Val, depth+1)
				if err != nil {
					return Value{}, err
				}
				entries = append(entries, DictEntry{Key: e.Key, Val: c})
			}
			if !hasLen {
				entries = append(entries, DictEntry{Key: "Length", Val: Value{Kind: KindInt, Int: int64(len(v.Bytes))}})
			}
			return Value{Kind: KindStream, Dict: entries, Bytes: v.Bytes}, nil
		default:
			return v, nil
		}
	}

	for _, sel := range selections {
		if sel.DocIndex < 0 || sel.DocIndex >= len(docs) {
			return nil, fmt.Errorf("invalid document index %d", sel.DocIndex)
		}
		doc := docs[sel.DocIndex]
		if sel.PageIndex < 0 || sel.PageIndex >= len(doc.Pages) {
			return nil, fmt.Errorf("invalid page index %d", sel.PageIndex)
		}
		pInfo := doc.Pages[sel.PageIndex]
		origPage, err := doc.GetObject(pInfo.ObjNum)
		if err != nil || origPage.Kind != KindDict {
			return nil, fmt.Errorf("%w: could not load page %d", ErrCorrupt, pInfo.Number)
		}

		pageObjNum := nextNum
		nextNum++
		slot := len(objects)
		objects = append(objects, outObj{num: pageObjNum})

		seenKeys := map[string]bool{}
		newDict := make([]DictEntry, 0, len(origPage.Dict)+4)
		for _, e := range origPage.Dict {
			switch e.Key {
			case "Parent":
				newDict = append(newDict, DictEntry{Key: "Parent", Val: Value{Kind: KindRef, ObjNum: 2, Gen: 0}})
				seenKeys["Parent"] = true
			case "Rotate":
				// Handled below after combining existing + extra rotation.
			case "StructParents", "B":
				// Skip document-global structure tree / bead back-references.
			default:
				cloned, err := copyValue(sel.DocIndex, e.Val, 1)
				if err != nil {
					return nil, err
				}
				newDict = append(newDict, DictEntry{Key: e.Key, Val: cloned})
				seenKeys[e.Key] = true
			}
		}

		if !seenKeys["Parent"] {
			newDict = append(newDict, DictEntry{Key: "Parent", Val: Value{Kind: KindRef, ObjNum: 2, Gen: 0}})
		}
		// Materialize inherited MediaBox, CropBox, Resources if not directly on the page.
		for _, inhKey := range []string{"MediaBox", "CropBox", "Resources"} {
			if !seenKeys[inhKey] {
				if val, ok := pInfo.inherited[inhKey]; ok {
					cloned, err := copyValue(sel.DocIndex, val, 1)
					if err != nil {
						return nil, err
					}
					newDict = append(newDict, DictEntry{Key: inhKey, Val: cloned})
				}
			}
		}
		finalRot := normalizeRotation(pInfo.Rotation + sel.ExtraRotate)
		if finalRot != 0 || sel.ExtraRotate != 0 {
			newDict = append(newDict, DictEntry{Key: "Rotate", Val: Value{Kind: KindInt, Int: int64(finalRot)}})
		}

		objects[slot].val = Value{Kind: KindDict, Dict: newDict}
		pageRefs = append(pageRefs, Value{Kind: KindRef, ObjNum: pageObjNum, Gen: 0})
	}

	objects[0] = outObj{
		num: 1,
		val: Value{Kind: KindDict, Dict: []DictEntry{
			{Key: "Type", Val: Value{Kind: KindName, Name: "Catalog"}},
			{Key: "Pages", Val: Value{Kind: KindRef, ObjNum: 2, Gen: 0}},
		}},
	}
	objects[1] = outObj{
		num: 2,
		val: Value{Kind: KindDict, Dict: []DictEntry{
			{Key: "Type", Val: Value{Kind: KindName, Name: "Pages"}},
			{Key: "Kids", Val: Value{Kind: KindArray, Array: pageRefs}},
			{Key: "Count", Val: Value{Kind: KindInt, Int: int64(len(pageRefs))}},
		}},
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")

	offsets := make([]int, len(objects)+1) // 1-indexed
	for _, obj := range objects {
		offsets[obj.num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", obj.num)
		writeValue(&buf, obj.val)
		buf.WriteString("\nendobj\n")
	}

	xrefOff := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objects)+1)
	buf.WriteString("0000000000 65535 f \n")
	for num := 1; num <= len(objects); num++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[num])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOff)
	return buf.Bytes(), nil
}

func writeValue(buf *bytes.Buffer, v Value) {
	switch v.Kind {
	case KindNull:
		buf.WriteString("null")
	case KindBool:
		if v.Bool {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case KindInt:
		buf.WriteString(strconv.FormatInt(v.Int, 10))
	case KindReal:
		buf.WriteString(v.Real)
	case KindName:
		buf.WriteByte('/')
		writePDFName(buf, v.Name)
	case KindString:
		if v.IsHex {
			buf.WriteByte('<')
			const hex = "0123456789ABCDEF"
			for _, b := range v.Bytes {
				buf.WriteByte(hex[b>>4])
				buf.WriteByte(hex[b&0x0F])
			}
			buf.WriteByte('>')
		} else {
			buf.WriteByte('(')
			for _, b := range v.Bytes {
				switch b {
				case '\\', '(', ')':
					buf.WriteByte('\\')
					buf.WriteByte(b)
				case '\r':
					buf.WriteString(`\r`)
				case '\n':
					buf.WriteString(`\n`)
				default:
					buf.WriteByte(b)
				}
			}
			buf.WriteByte(')')
		}
	case KindArray:
		buf.WriteByte('[')
		for i, elem := range v.Array {
			if i > 0 {
				buf.WriteByte(' ')
			}
			writeValue(buf, elem)
		}
		buf.WriteByte(']')
	case KindDict:
		buf.WriteString("<<")
		for _, e := range v.Dict {
			buf.WriteByte(' ')
			buf.WriteByte('/')
			writePDFName(buf, e.Key)
			buf.WriteByte(' ')
			writeValue(buf, e.Val)
		}
		buf.WriteString(" >>")
	case KindRef:
		fmt.Fprintf(buf, "%d %d R", v.ObjNum, v.Gen)
	case KindStream:
		writeValue(buf, Value{Kind: KindDict, Dict: v.Dict})
		buf.WriteString("\nstream\n")
		buf.Write(v.Bytes)
		buf.WriteString("\nendstream")
	}
}

func writePDFName(buf *bytes.Buffer, name string) {
	const hex = "0123456789ABCDEF"
	for i := range len(name) {
		c := name[i]
		if c < 0x21 || c > 0x7E || c == '#' || isPDFDelim(c) {
			buf.WriteByte('#')
			buf.WriteByte(hex[c>>4])
			buf.WriteByte(hex[c&0x0F])
		} else {
			buf.WriteByte(c)
		}
	}
}

// --- Test / Sample Multi-Page PDF Fixture Builder ----------------------------

// SamplePage defines one page for BuildSamplePDF.
type SamplePage struct {
	Text     string `json:"text"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Rotation int    `json:"rotation"`
}

// BuildSamplePDF creates a clean, standards-compliant multi-page PDF containing
// visible Helvetica text on each page (useful for unit tests, parity tests,
// and browser E2E fixtures).
func BuildSamplePDF(pages []SamplePage) []byte {
	if len(pages) == 0 {
		pages = []SamplePage{{Text: "Page 1"}}
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")

	// 1 = Catalog, 2 = Pages, 3 = Helvetica Font
	// For page i (0-based): pageObj = 4 + 2*i, contentObj = 5 + 2*i.
	totalObjs := 3 + 2*len(pages)
	offsets := make([]int, totalObjs+1)

	writeObj := func(num int, body string) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")

	var kids strings.Builder
	for i := range len(pages) {
		if i > 0 {
			kids.WriteByte(' ')
		}
		fmt.Fprintf(&kids, "%d 0 R", 4+2*i)
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), len(pages)))
	writeObj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

	for i, pg := range pages {
		w, h := pg.Width, pg.Height
		if w <= 0 {
			w = 612
		}
		if h <= 0 {
			h = 792
		}
		pageNum := 4 + 2*i
		contNum := 5 + 2*i

		rotPart := ""
		if rot := normalizeRotation(pg.Rotation); rot != 0 {
			rotPart = fmt.Sprintf(" /Rotate %d", rot)
		}
		writeObj(pageNum, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d]%s /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>",
			w, h, rotPart, contNum,
		))

		escText := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(pg.Text)
		stream := fmt.Sprintf("BT /F1 18 Tf 72 720 Td (%s) Tj ET\n", escText)
		writeObj(contNum, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream))
	}

	xrefOff := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", totalObjs+1)
	buf.WriteString("0000000000 65535 f \n")
	for num := 1; num <= totalObjs; num++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[num])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, xrefOff)
	return buf.Bytes()
}
