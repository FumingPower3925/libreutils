package pdftools

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func buildPDF15Fixture() []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n%\xE2\xE3\xCF\xD3\n")
	off3 := buf.Len()
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Rotate 180 >>\nendobj\n")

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

	off5 := buf.Len()
	rows := [][4]byte{
		{0, 0, 0, 255},
		{2, 0, 4, 0},
		{2, 0, 4, 1},
		{1, byte(off3 >> 8), byte(off3), 0},
		{1, byte(off4 >> 8), byte(off4), 0},
		{1, byte(off5 >> 8), byte(off5), 0},
	}
	var predBuf bytes.Buffer
	var prev [4]byte
	for _, r := range rows {
		predBuf.WriteByte(2)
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
	return buf.Bytes()
}

func TestScriptMatchesEngine(t *testing.T) {
	pdfA := pdftool.BuildSamplePDF([]pdftool.SamplePage{
		{Text: "Doc A Page 1", Rotation: 0},
		{Text: "Doc A Page 2", Rotation: 90},
	})
	pdfB := pdftool.BuildSamplePDF([]pdftool.SamplePage{
		{Text: "Doc B Page 1", Width: 595, Height: 842},
		{Text: "Doc B Page 2", Width: 595, Height: 842},
		{Text: "Doc B Page 3", Width: 595, Height: 842},
	})
	pdf15 := buildPDF15Fixture()

	in := map[string]any{
		"pdfA":  base64.StdEncoding.EncodeToString(pdfA),
		"pdfB":  base64.StdEncoding.EncodeToString(pdfB),
		"pdf15": base64.StdEncoding.EncodeToString(pdf15),
	}

	var got struct {
		MergedB64    string `json:"mergedB64"`
		ExtractedB64 string `json:"extractedB64"`
		PDF15Rot     int    `json:"pdf15Rot"`
		PDF15Pages   int    `json:"pdf15Pages"`
		BadRangeErr  string `json:"badRangeErr"`
		NotPDFErr    string `json:"notPDFErr"`
		EncryptedErr string `json:"encryptedErr"`
	}
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	// Byte-for-byte parity on merged PDF between Go and JS!
	wantMerged, err := pdftool.Merge([][]byte{pdfA, pdfB})
	if err != nil {
		t.Fatal(err)
	}
	gotMerged, err := base64.StdEncoding.DecodeString(got.MergedB64)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotMerged, wantMerged) {
		t.Errorf("JS merged PDF differs from Go engine (%d bytes vs %d bytes)", len(gotMerged), len(wantMerged))
	}

	// Byte-for-byte parity on extracted + rotated PDF!
	wantExt, err := pdftool.ExtractAndRotate(wantMerged, "2, 4-5", map[int]int{2: 90, 4: 180, 5: 270})
	if err != nil {
		t.Fatal(err)
	}
	gotExt, err := base64.StdEncoding.DecodeString(got.ExtractedB64)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotExt, wantExt) {
		t.Errorf("JS extracted+rotated PDF differs from Go engine (%d bytes vs %d bytes)", len(gotExt), len(wantExt))
	}

	// Verify PDF 1.5 XRef stream + ObjStm + PNG predictor decoded identically in JS!
	if got.PDF15Pages != 1 || got.PDF15Rot != 180 {
		t.Errorf("JS PDF 1.5 parse got pages=%d rot=%d, want pages=1 rot=180", got.PDF15Pages, got.PDF15Rot)
	}
	if got.BadRangeErr == "" || got.NotPDFErr == "" || got.EncryptedErr == "" {
		t.Errorf("expected error diagnostics, got badRange=%q notPDF=%q enc=%q", got.BadRangeErr, got.NotPDFErr, got.EncryptedErr)
	}
}

// buildXRefStreamPDF writes a PDF 1.5 file. objs holds the body of every
// uncompressed object by number, and compressed maps an object number to the
// object stream and index that the cross-reference stream claims it lives in.
func buildXRefStreamPDF(objs map[int]string, compressed map[int][2]int) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.5\n")
	highest := 0
	for n := range objs {
		highest = max(highest, n)
	}
	for n := range compressed {
		highest = max(highest, n)
	}
	xrefNum := highest + 1
	offsets := map[int]int{}
	for n := 1; n <= highest; n++ {
		body, ok := objs[n]
		if !ok {
			continue
		}
		offsets[n] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	xrefOff := buf.Len()
	var rows bytes.Buffer
	for n := 0; n <= xrefNum; n++ {
		switch {
		case n == xrefNum:
			rows.Write([]byte{1, byte(xrefOff >> 16), byte(xrefOff >> 8), byte(xrefOff), 0})
		case offsets[n] > 0:
			o := offsets[n]
			rows.Write([]byte{1, byte(o >> 16), byte(o >> 8), byte(o), 0})
		case compressed[n][0] > 0:
			c := compressed[n]
			rows.Write([]byte{2, 0, 0, byte(c[0]), byte(c[1])})
		default:
			rows.Write([]byte{0, 0, 0, 0, 0})
		}
	}
	fmt.Fprintf(&buf, "%d 0 obj\n<< /Type /XRef /Size %d /Root 1 0 R /W [1 3 1] /Length %d >>\nstream\n", xrefNum, xrefNum+1, rows.Len())
	buf.Write(rows.Bytes())
	buf.WriteString("\nendstream\nendobj\n")
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", xrefOff)
	return buf.Bytes()
}

func emptyZlib() string {
	var b bytes.Buffer
	zw := zlib.NewWriter(&b)
	_ = zw.Close()
	return b.String()
}

// hostilePDFs are small files built to make a careless parser recurse without
// end or allocate gigabytes.
func hostilePDFs() map[string][]byte {
	empty := emptyZlib()
	return map[string][]byte{
		// The catalog is a stream whose /Length is the catalog itself.
		"cyclicLength": buildXRefStreamPDF(map[int]string{
			1: "<< /Type /Catalog /Pages 2 0 R /Length 1 0 R >>\nstream\nabc\nendstream",
		}, nil),
		// The object stream that should hold the catalog is stored inside itself.
		"selfObjStm": buildXRefStreamPDF(nil, map[int][2]int{1: {3, 0}, 3: {3, 1}}),
		// Two object streams that live in each other.
		"loopObjStm": buildXRefStreamPDF(nil, map[int][2]int{1: {3, 0}, 3: {4, 0}, 4: {3, 1}}),
		// An empty object stream with a predictor that asks for 2 GB rows.
		"emptyPredictor": buildXRefStreamPDF(map[int]string{
			3: fmt.Sprintf("<< /Type /ObjStm /N 1 /First 0 /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 2000000000 >> /Length %d >>\nstream\n%s\nendstream", len(empty), empty),
		}, map[int][2]int{1: {3, 0}}),
		// A predictor with parameters that cannot be real.
		"badPredictor": buildXRefStreamPDF(map[int]string{
			3: fmt.Sprintf("<< /Type /ObjStm /N 1 /First 0 /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 4 /Colors 99 >> /Length %d >>\nstream\n%s\nendstream", len(empty), empty),
		}, map[int][2]int{1: {3, 0}}),
		// An object stream that claims two billion objects.
		"hugeObjStm": buildXRefStreamPDF(map[int]string{
			3: "<< /Type /ObjStm /N 2000000000 /First 0 /Length 4 >>\nstream\n1 0 \nendstream",
		}, map[int][2]int{1: {3, 0}}),
	}
}

func TestHostilePDFsFailCleanly(t *testing.T) {
	files := hostilePDFs()
	for name, data := range files {
		if len(data) > 1024 {
			t.Errorf("%s is %d bytes, want a tiny file", name, len(data))
		}
		_, err := pdftool.Parse(data)
		if err == nil {
			t.Errorf("Go: %s parsed without an error", name)
		} else if !errors.Is(err, pdftool.ErrCorrupt) {
			t.Errorf("Go: %s error = %v, want ErrCorrupt", name, err)
		}
	}

	in := map[string]string{}
	for name, data := range files {
		in[name] = base64.StdEncoding.EncodeToString(data)
	}
	var got map[string]string
	jstest.Run(t, "testdata/hostile.mjs", in, &got)
	for name := range files {
		msg, ok := got[name]
		switch {
		case !ok:
			t.Errorf("JS: %s missing from the result", name)
		case msg == "":
			t.Errorf("JS: %s parsed without an error", name)
		case strings.Contains(msg, "call stack") || strings.Contains(msg, "allocation"):
			t.Errorf("JS: %s raised %q, want a clean corruption error", name, msg)
		}
	}
}
