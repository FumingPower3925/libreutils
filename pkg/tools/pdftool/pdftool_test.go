package pdftool

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"testing"
)

func TestBuildParseMergeSplitRotate(t *testing.T) {
	pdfA := BuildSamplePDF([]SamplePage{
		{Text: "DocA Page 1", Rotation: 0},
		{Text: "DocA Page 2", Rotation: 90},
	})
	pdfB := BuildSamplePDF([]SamplePage{
		{Text: "DocB Page 1", Width: 595, Height: 842},
		{Text: "DocB Page 2", Width: 595, Height: 842},
		{Text: "DocB Page 3", Width: 595, Height: 842},
	})

	docA, err := Parse(pdfA)
	if err != nil {
		t.Fatalf("Parse pdfA: %v", err)
	}
	if len(docA.Pages) != 2 || docA.Pages[1].Rotation != 90 {
		t.Fatalf("unexpected docA pages: %+v", docA.Pages)
	}

	merged, err := Merge([][]byte{pdfA, pdfB})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	mergedDoc, err := Parse(merged)
	if err != nil {
		t.Fatalf("Parse merged: %v", err)
	}
	if len(mergedDoc.Pages) != 5 {
		t.Fatalf("merged page count = %d, want 5", len(mergedDoc.Pages))
	}
	if mergedDoc.Pages[1].Rotation != 90 || mergedDoc.Pages[2].Width != 595 {
		t.Errorf("merged attributes lost: p2=%+v p3=%+v", mergedDoc.Pages[1], mergedDoc.Pages[2])
	}
	// Verify every page's text content survived renumbering.
	for i, want := range []string{"DocA Page 1", "DocA Page 2", "DocB Page 1", "DocB Page 2", "DocB Page 3"} {
		pgObj, err := mergedDoc.GetObject(mergedDoc.Pages[i].ObjNum)
		if err != nil {
			t.Fatal(err)
		}
		cRef, ok := pgObj.dictGet("Contents")
		if !ok {
			t.Fatalf("page %d missing /Contents", i+1)
		}
		cObj, err := mergedDoc.Resolve(cRef)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(cObj.Bytes, []byte(want)) {
			t.Errorf("page %d content %q missing %q", i+1, string(cObj.Bytes), want)
		}
	}

	// Extract & rotate: pages "2, 4-5" with extra rotations.
	extracted, err := ExtractAndRotate(merged, "2, 4-5", map[int]int{2: 90, 4: 180, 5: 270})
	if err != nil {
		t.Fatalf("ExtractAndRotate: %v", err)
	}
	extDoc, err := Parse(extracted)
	if err != nil {
		t.Fatalf("Parse extracted: %v", err)
	}
	if len(extDoc.Pages) != 3 {
		t.Fatalf("extracted pages = %d, want 3", len(extDoc.Pages))
	}
	// Original page 2 had rotation 90 + extra 90 = 180; page 4 had 0+180=180; page 5 had 0+270=270.
	wantRots := []int{180, 180, 270}
	for i, wr := range wantRots {
		if extDoc.Pages[i].Rotation != wr {
			t.Errorf("extracted page %d rotation = %d, want %d", i+1, extDoc.Pages[i].Rotation, wr)
		}
	}

	// Split into per-page PDFs.
	parts, labels, err := SplitParts(pdfB, "1-3", map[int]int{2: 90}, true)
	if err != nil {
		t.Fatalf("SplitParts: %v", err)
	}
	if len(parts) != 3 || labels[0] != "page-1" || labels[2] != "page-3" {
		t.Fatalf("unexpected split parts: %d labels=%v", len(parts), labels)
	}
	p2Doc, err := Parse(parts[1])
	if err != nil {
		t.Fatalf("Parse split part 2: %v", err)
	}
	if len(p2Doc.Pages) != 1 || p2Doc.Pages[0].Rotation != 90 {
		t.Errorf("split part 2 unexpected: %+v", p2Doc.Pages)
	}
}

func TestParsePDF15XRefStreamAndObjStm(t *testing.T) {
	// Build a synthetic PDF 1.5 with an /ObjStm holding the Catalog (1) & Pages (2)
	// and a FlateDecode + PNG-Up-predicted /XRef stream (object 5).
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n%\xE2\xE3\xCF\xD3\n")

	// Object 3: Page 1 (uncompressed)
	off3 := buf.Len()
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Rotate 270 >>\nendobj\n")

	// Object 4: /ObjStm containing objects 1 (Catalog) and 2 (Pages)
	obj1Body := "<< /Type /Catalog /Pages 2 0 R >>"
	obj2Body := "<< /Type /Pages /Kids [3 0 R] /Count 1 >>"
	hdrStr := fmt.Sprintf("1 0 2 %d ", len(obj1Body)+1)
	stmRaw := []byte(hdrStr + obj1Body + " " + obj2Body)
	var objStmZ bytes.Buffer
	zw := zlib.NewWriter(&objStmZ)
	_, _ = zw.Write(stmRaw)
	_ = zw.Close()

	off4 := buf.Len()
	fmt.Fprintf(&buf, "4 0 obj\n<< /Type /ObjStm /N 2 /First %d /Filter /FlateDecode /Length %d >>\nstream\n",
		len(hdrStr), objStmZ.Len())
	buf.Write(objStmZ.Bytes())
	buf.WriteString("\nendstream\nendobj\n")

	// Object 5: /XRef stream with /W [1 2 1], /Predictor 12 (PNG Up), /Columns 4
	off5 := buf.Len()
	rows := [][4]byte{
		{0, 0, 0, 255},                      // obj 0 free
		{2, 0, 4, 0},                        // obj 1 in ObjStm 4 idx 0
		{2, 0, 4, 1},                        // obj 2 in ObjStm 4 idx 1
		{1, byte(off3 >> 8), byte(off3), 0}, // obj 3 uncompressed
		{1, byte(off4 >> 8), byte(off4), 0}, // obj 4 uncompressed
		{1, byte(off5 >> 8), byte(off5), 0}, // obj 5 uncompressed
	}
	var predBuf bytes.Buffer
	var prev [4]byte
	for _, r := range rows {
		predBuf.WriteByte(2) // PNG Up filter
		for i := range 4 {
			predBuf.WriteByte(r[i] - prev[i])
		}
		prev = r
	}
	var xrefZ bytes.Buffer
	zw2 := zlib.NewWriter(&xrefZ)
	_, _ = zw2.Write(predBuf.Bytes())
	_ = zw2.Close()

	fmt.Fprintf(&buf, "5 0 obj\n<< /Type /XRef /Size 6 /Root 1 0 R /W [1 2 1] /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 4 >> /Length %d >>\nstream\n", xrefZ.Len())
	buf.Write(xrefZ.Bytes())
	buf.WriteString("\nendstream\nendobj\n")
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", off5)

	doc, err := Parse(buf.Bytes())
	if err != nil {
		t.Fatalf("Parse PDF 1.5 xref/ObjStm failed: %v", err)
	}
	if len(doc.Pages) != 1 || doc.Pages[0].Rotation != 270 {
		t.Fatalf("unexpected pages: %+v", doc.Pages)
	}

	// Rotate +90 -> 0 degrees and re-parse clean output.
	out, err := ExtractAndRotate(buf.Bytes(), "all", map[int]int{1: 90})
	if err != nil {
		t.Fatalf("ExtractAndRotate on PDF 1.5: %v", err)
	}
	outDoc, err := Parse(out)
	if err != nil {
		t.Fatalf("Parse output: %v", err)
	}
	if len(outDoc.Pages) != 1 || outDoc.Pages[0].Rotation != 0 {
		t.Errorf("rotated PDF 1.5 page = %+v, want rotation 0", outDoc.Pages)
	}
}

func TestErrorDiagnostics(t *testing.T) {
	if _, err := Parse([]byte("not a pdf at all")); !errors.Is(err, ErrNotPDF) {
		t.Errorf("non-PDF err = %v, want ErrNotPDF", err)
	}
	if _, err := Parse([]byte("%PDF-1.7\ntruncated without xref")); !errors.Is(err, ErrCorrupt) {
		t.Errorf("truncated PDF err = %v, want ErrCorrupt", err)
	}

	// Encrypted PDF trailer should be rejected clearly.
	encPDF := bytes.Replace(
		BuildSamplePDF([]SamplePage{{Text: "Secret"}}),
		[]byte("/Root 1 0 R >>"),
		[]byte("/Root 1 0 R /Encrypt << /V 2 /R 3 >> >>"),
		1,
	)
	if _, err := Parse(encPDF); !errors.Is(err, ErrEncrypted) {
		t.Errorf("encrypted PDF err = %v, want ErrEncrypted", err)
	}

	// Invalid page ranges.
	for _, bad := range []string{"99", "0", "1-99", "abc", "1,,2", "-2"} {
		if _, _, err := ParsePageRanges(bad, 3); err == nil {
			t.Errorf("expected error for page range %q on 3-page PDF", bad)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(BuildSamplePDF([]SamplePage{{Text: "Fuzz 1"}, {Text: "Fuzz 2"}}))
	f.Add([]byte("%PDF-1.4\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 256*1024 {
			return
		}
		_, _ = Parse(data)
	})
}
