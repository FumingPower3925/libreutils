package pdfconverter

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdfconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func makeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 3), uint8(y * 5), 140, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makePNGAlpha(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(255)
			if x < w/2 {
				a = 128
			}
			img.SetNRGBA(x, y, color.NRGBA{200, 67, 38, a})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildBloatedFixture(jpg []byte) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, 9)
	writeObj := func(num int, body string) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R /Metadata 7 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im1 5 0 R >> >> /Contents 4 0 R >>")
	content := "q 400 0 0 300 50 200 cm /Im1 Do Q\n"
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	offsets[5] = buf.Len()
	fmt.Fprintf(&buf, "5 0 obj\n<< /Type /XObject /Subtype /Image /Width 64 /Height 48 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", len(jpg))
	buf.Write(jpg)
	buf.WriteString("\nendstream\nendobj\n")
	writeObj(6, "<< /Author (Test Author) /Title (Secret) >>")
	xmp := "<x:xmpmeta>metadata</x:xmpmeta>"
	writeObj(7, fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream", len(xmp), xmp))
	orphan := strings.Repeat("ORPHAN-", 30)
	writeObj(8, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(orphan), orphan))

	xrefOff := buf.Len()
	buf.WriteString("xref\n0 9\n0000000000 65535 f \n")
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 9 /Root 1 0 R /Info 6 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)
	return buf.Bytes()
}

func buildHostileXRefPDF(objs map[int]string, compressed map[int][2]int) []byte {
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

func TestScriptMatchesEngine(t *testing.T) {
	jpg := makeJPEG(t, 64, 48)
	pngImg := makePNGAlpha(t, 32, 24)
	bloated := buildBloatedFixture(jpg)
	sample := pdftool.BuildSamplePDF([]pdftool.SamplePage{
		{Text: "First Page"},
		{Text: "Second Page"},
	})
	layoutOpts := pdfconv.PageLayoutOptions{PageSize: "a4", Orientation: "auto", Margin: "small"}

	var emptyZ bytes.Buffer
	zw := zlib.NewWriter(&emptyZ)
	_ = zw.Close()

	hostiles := map[string][]byte{
		"cyclicLength": buildHostileXRefPDF(map[int]string{
			1: "<< /Type /Catalog /Pages 2 0 R /Length 1 0 R >>\nstream\nabc\nendstream",
		}, nil),
		"selfObjStm": buildHostileXRefPDF(nil, map[int][2]int{1: {3, 0}, 3: {3, 1}}),
		"badPredictor": buildHostileXRefPDF(map[int]string{
			3: fmt.Sprintf("<< /Type /ObjStm /N 1 /First 0 /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 4 /Colors 99 >> /Length %d >>\nstream\n%s\nendstream", emptyZ.Len(), emptyZ.String()),
		}, map[int][2]int{1: {3, 0}}),
		"encrypted": bytes.Replace(sample, []byte("/Root 1 0 R >>"), []byte("/Root 1 0 R /Encrypt << /V 2 /R 3 >> >>"), 1),
	}
	hostilesB64 := map[string]string{}
	for k, v := range hostiles {
		hostilesB64[k] = base64.StdEncoding.EncodeToString(v)
	}

	type layoutCase struct {
		W    int                       `json:"w"`
		H    int                       `json:"h"`
		Opts pdfconv.PageLayoutOptions `json:"opts"`
	}
	layoutCases := []layoutCase{
		{400, 200, pdfconv.PageLayoutOptions{PageSize: "fit", Orientation: "auto", Margin: "normal"}},
		{1000, 500, pdfconv.PageLayoutOptions{PageSize: "a4", Orientation: "auto", Margin: "none"}},
		{500, 1000, pdfconv.PageLayoutOptions{PageSize: "letter", Orientation: "landscape", Margin: "small"}},
		{0, 100, pdfconv.PageLayoutOptions{PageSize: "fit"}},
	}

	req := map[string]any{
		"jpegB64":       base64.StdEncoding.EncodeToString(jpg),
		"pngB64":        base64.StdEncoding.EncodeToString(pngImg),
		"bloatedPDFB64": base64.StdEncoding.EncodeToString(bloated),
		"samplePDFB64":  base64.StdEncoding.EncodeToString(sample),
		"layoutOpts":    layoutOpts,
		"layouts":       layoutCases,
		"hostilePDFs":   hostilesB64,
	}

	var got struct {
		Layouts []struct {
			Value pdfconv.PageRect `json:"value"`
			Error string           `json:"error"`
		} `json:"layouts"`
		JPEGInfo        pdfconv.JPEGInfo      `json:"jpegInfo"`
		JPEGPDFB64      string                `json:"jpegPDFB64"`
		PNGPDFB64       string                `json:"pngPDFB64"`
		Inspected       pdfconv.PDFInspection `json:"inspected"`
		InspectedSample pdfconv.PDFInspection `json:"inspectedSample"`
		CompressedB64   string                `json:"compressedB64"`
		CompressedMeta  struct {
			StrippedMetadata bool `json:"strippedMetadata"`
			RemovedObjects   int  `json:"removedObjects"`
			PageCount        int  `json:"pageCount"`
		} `json:"compressedMeta"`
		HostileErrors map[string]string `json:"hostileErrors"`
		BadRangeErr   string            `json:"badRangeErr"`
		NotPDFErr     string            `json:"notPDFErr"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	// 1. Layout math parity.
	for i, lc := range layoutCases {
		want, err := pdfconv.ComputeImageLayout(lc.W, lc.H, lc.Opts)
		if err != nil {
			if got.Layouts[i].Error != err.Error() {
				t.Errorf("layout[%d] err = %q, want %q", i, got.Layouts[i].Error, err.Error())
			}
		} else if got.Layouts[i].Value != want {
			t.Errorf("layout[%d] = %+v, want %+v", i, got.Layouts[i].Value, want)
		}
	}

	// 2. JPEG SOF parsing & byte-for-byte JPEG Images -> PDF parity.
	wantInfo, err := pdfconv.ParseJPEGInfo(jpg)
	if err != nil || got.JPEGInfo != wantInfo {
		t.Fatalf("JPEGInfo mismatch: js=%+v go=%+v err=%v", got.JPEGInfo, wantInfo, err)
	}
	wantJPEGPDF, err := pdfconv.BuildImagesPDF([]pdfconv.ImageInput{{Format: "jpeg", Data: jpg}}, layoutOpts)
	if err != nil {
		t.Fatal(err)
	}
	gotJPEGPDF, err := base64.StdEncoding.DecodeString(got.JPEGPDFB64)
	if err != nil || !bytes.Equal(gotJPEGPDF, wantJPEGPDF) {
		t.Fatalf("JPEG Images->PDF bytes mismatch (js=%d go=%d err=%v)", len(gotJPEGPDF), len(wantJPEGPDF), err)
	}

	// 3. PNG-with-alpha Images -> PDF parses cleanly in Go pdftool with FlateDecode + SMask.
	gotPNGPDF, err := base64.StdEncoding.DecodeString(got.PNGPDFB64)
	if err != nil {
		t.Fatal(err)
	}
	pngInsp, err := pdfconv.InspectPDFPages(gotPNGPDF, "all")
	if err != nil {
		t.Fatalf("InspectPDFPages on JS PNG PDF failed: %v", err)
	}
	if pngInsp.TotalPages != 1 || len(pngInsp.Pages[0].Images) != 1 || !pngInsp.Pages[0].Images[0].HasSMask {
		t.Errorf("unexpected JS PNG PDF inspection: %+v", pngInsp)
	}

	// 4. InspectPDFPages parity on image PDF and text PDF.
	wantInsp, err := pdfconv.InspectPDFPages(wantJPEGPDF, "all")
	if err != nil {
		t.Fatal(err)
	}
	if got.Inspected.TotalPages != wantInsp.TotalPages || len(got.Inspected.Pages[0].Images) != len(wantInsp.Pages[0].Images) ||
		got.Inspected.Pages[0].ImageOps != wantInsp.Pages[0].ImageOps {
		t.Errorf("InspectPDFPages(jpegPDF) mismatch: js=%+v go=%+v", got.Inspected, wantInsp)
	}
	if got.InspectedSample.Pages[0].TextOps != 1 || got.InspectedSample.Pages[1].TextOps != 1 {
		t.Errorf("InspectPDFPages(sample) text ops = %d,%d want 1,1",
			got.InspectedSample.Pages[0].TextOps, got.InspectedSample.Pages[1].TextOps)
	}

	// 5. Structural PDF compression byte-for-byte parity.
	wantCmp, err := pdfconv.Compress(bloated, pdfconv.CompressOptions{
		Preset:           pdfconv.PresetBalanced,
		StripMetadata:    true,
		CompressStreams:  false,
		RecompressImages: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	gotCmp, err := base64.StdEncoding.DecodeString(got.CompressedB64)
	if err != nil || !bytes.Equal(gotCmp, wantCmp.Bytes) {
		t.Fatalf("structural CompressPDF bytes mismatch (js=%d go=%d err=%v)", len(gotCmp), len(wantCmp.Bytes), err)
	}
	if !got.CompressedMeta.StrippedMetadata || got.CompressedMeta.RemovedObjects != wantCmp.RemovedObjects {
		t.Errorf("compress metadata mismatch: js=%+v go removed=%d", got.CompressedMeta, wantCmp.RemovedObjects)
	}

	// 6. Hostile & invalid PDFs fail cleanly without stack overflow or OOM.
	for name := range hostiles {
		msg := got.HostileErrors[name]
		if msg == "" {
			t.Errorf("JS hostile %s parsed without error", name)
		}
		if strings.Contains(msg, "call stack") || strings.Contains(msg, "allocation") {
			t.Errorf("JS hostile %s raised %q, want clean error", name, msg)
		}
	}
	if got.BadRangeErr == "" || got.NotPDFErr == "" {
		t.Errorf("expected errors for bad range (%q) and non-PDF (%q)", got.BadRangeErr, got.NotPDFErr)
	}
}
