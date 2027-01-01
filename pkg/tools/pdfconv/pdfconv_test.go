package pdfconv

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
)

func makeTestJPEG(t *testing.T, w, h, quality int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / max(1, w)),
				G: uint8((y * 255) / max(1, h)),
				B: uint8(((x + y) * 127) / max(1, w+h)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestPNGWithAlpha(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(255)
			if x < w/2 {
				a = 128
			}
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 67, B: 38, A: a})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestComputeImageLayout(t *testing.T) {
	// Fit to image with normal margin.
	r, err := ComputeImageLayout(400, 200, PageLayoutOptions{PageSize: "fit", Orientation: "auto", Margin: "normal"})
	if err != nil {
		t.Fatal(err)
	}
	if r.PageWidth != 472 || r.PageHeight != 272 || r.DrawX != 36 || r.DrawY != 36 || r.DrawWidth != 400 || r.DrawHeight != 200 {
		t.Errorf("fit layout unexpected: %+v", r)
	}

	// A4 auto-landscape for wide image.
	r2, err := ComputeImageLayout(1000, 500, PageLayoutOptions{PageSize: "a4", Orientation: "auto", Margin: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if r2.PageWidth != 842 || r2.PageHeight != 595 || r2.DrawWidth != 842 || r2.DrawHeight != 421 {
		t.Errorf("a4 auto landscape unexpected: %+v", r2)
	}

	// Letter forced portrait with small margin.
	r3, err := ComputeImageLayout(1000, 500, PageLayoutOptions{PageSize: "letter", Orientation: "portrait", Margin: "small"})
	if err != nil {
		t.Fatal(err)
	}
	if r3.PageWidth != 612 || r3.PageHeight != 792 || r3.DrawX != 18 {
		t.Errorf("letter portrait unexpected: %+v", r3)
	}

	// Invalid dimensions rejected.
	if _, err := ComputeImageLayout(0, 100, PageLayoutOptions{}); err == nil {
		t.Error("expected error for zero width")
	}
	if _, err := ComputeImageLayout(MaxImageDimension+1, 10, PageLayoutOptions{}); err == nil {
		t.Error("expected error for oversized width")
	}
}

func TestBuildImagesPDFAndInspect(t *testing.T) {
	jpg := makeTestJPEG(t, 320, 240, 92)
	pngAlpha := makeTestPNGWithAlpha(t, 120, 160)

	pdfBytes, err := BuildImagesPDF([]ImageInput{
		{Format: "jpeg", Data: jpg},
		{Format: "png", Data: pngAlpha},
	}, PageLayoutOptions{
		PageSize:    "a4",
		Orientation: "auto",
		Margin:      "small",
	})
	if err != nil {
		t.Fatalf("BuildImagesPDF: %v", err)
	}

	// Must parse cleanly with pdftool.Parse.
	doc, err := pdftool.Parse(pdfBytes)
	if err != nil {
		t.Fatalf("pdftool.Parse generated PDF: %v", err)
	}
	if len(doc.Pages) != 2 {
		t.Fatalf("page count = %d, want 2", len(doc.Pages))
	}
	// Page 1 is landscape (320x240 -> 842x595), Page 2 is portrait (120x160 -> 595x842).
	if doc.Pages[0].Width != 842 || doc.Pages[0].Height != 595 {
		t.Errorf("page 1 MediaBox = %.0fx%.0f, want 842x595", doc.Pages[0].Width, doc.Pages[0].Height)
	}
	if doc.Pages[1].Width != 595 || doc.Pages[1].Height != 842 {
		t.Errorf("page 2 MediaBox = %.0fx%.0f, want 595x842", doc.Pages[1].Width, doc.Pages[1].Height)
	}

	// Inspect pages via InspectPDFPages.
	insp, err := InspectPDFPages(pdfBytes, "all")
	if err != nil {
		t.Fatalf("InspectPDFPages: %v", err)
	}
	if insp.TotalPages != 2 || len(insp.Pages) != 2 {
		t.Fatalf("unexpected inspection: %+v", insp)
	}
	if len(insp.Pages[0].Images) != 1 || insp.Pages[0].Images[0].Filter != "DCTDecode" || !insp.Pages[0].Images[0].Supported {
		t.Errorf("page 1 image info unexpected: %+v", insp.Pages[0].Images)
	}
	if len(insp.Pages[1].Images) != 1 || insp.Pages[1].Images[0].Filter != "FlateDecode" || !insp.Pages[1].Images[0].HasSMask {
		t.Errorf("page 2 image info unexpected: %+v", insp.Pages[1].Images)
	}
	if insp.Pages[0].ImageOps != 1 || insp.Pages[1].ImageOps != 1 {
		t.Errorf("expected 1 Do image op per page, got %d and %d", insp.Pages[0].ImageOps, insp.Pages[1].ImageOps)
	}
}

func TestInspectTextAndUnsupportedStreams(t *testing.T) {
	sample := pdftool.BuildSamplePDF([]pdftool.SamplePage{
		{Text: "Hello PDF World"},
		{Text: "Second Page"},
	})
	insp, err := InspectPDFPages(sample, "1-2")
	if err != nil {
		t.Fatal(err)
	}
	if insp.Pages[0].TextOps != 1 || insp.Pages[1].TextOps != 1 {
		t.Errorf("expected 1 text op per page, got %d and %d", insp.Pages[0].TextOps, insp.Pages[1].TextOps)
	}
	// Out-of-range page rejected.
	if _, err := InspectPDFPages(sample, "99"); err == nil {
		t.Error("expected error for out-of-range page")
	}
}

func buildBloatedPDFWithMetadataAndOrphans(t *testing.T, imgJPEG []byte) []byte {
	t.Helper()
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
	content := strings.Repeat("q 500 0 0 400 50 200 cm /Im1 Do Q\n", 1) + "% " + strings.Repeat("uncompressed-padding-", 40) + "\n"
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	offsets[5] = buf.Len()
	fmt.Fprintf(&buf, "5 0 obj\n<< /Type /XObject /Subtype /Image /Width 800 /Height 600 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", len(imgJPEG))
	buf.Write(imgJPEG)
	buf.WriteString("\nendstream\nendobj\n")
	writeObj(6, "<< /Author (Secret Author) /Title (Confidential Draft) /Creator (LibreUtils Test) >>")
	xmp := `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF>` + strings.Repeat("metadata-payload-", 40) + `</rdf:RDF></x:xmpmeta>`
	writeObj(7, fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream", len(xmp), xmp))
	// Object 8 is completely unreferenced orphan bloat.
	orphan := strings.Repeat("ORPHAN-GARBAGE-", 120)
	writeObj(8, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(orphan), orphan))

	xrefOff := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 9\n0000000000 65535 f \n")
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 9 /Root 1 0 R /Info 6 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)
	return buf.Bytes()
}

func TestCompressPDF(t *testing.T) {
	hiQualJPEG := makeTestJPEG(t, 800, 600, 98)
	bloated := buildBloatedPDFWithMetadataAndOrphans(t, hiQualJPEG)

	res, err := Compress(bloated, CompressOptions{
		Preset:           PresetMaximum,
		StripMetadata:    true,
		CompressStreams:  true,
		RecompressImages: true,
	})
	if err != nil {
		t.Fatalf("Compress: %v", err)
	}
	if !res.StrippedMetadata {
		t.Error("expected StrippedMetadata = true")
	}
	if res.RemovedObjects < 2 {
		t.Errorf("expected at least 2 removed objects (/Info, /Metadata, orphan), got %d", res.RemovedObjects)
	}
	if res.RecompressedImages != 1 {
		t.Errorf("expected 1 recompressed image, got %d", res.RecompressedImages)
	}
	if res.CompressedStreams < 1 {
		t.Errorf("expected >= 1 compressed content stream, got %d", res.CompressedStreams)
	}
	if res.CompressedSize >= res.OriginalSize || res.SavedBytes <= 0 {
		t.Errorf("expected PDF to shrink: before=%d after=%d", res.OriginalSize, res.CompressedSize)
	}
	if bytes.Contains(res.Bytes, []byte("Secret Author")) || bytes.Contains(res.Bytes, []byte("xmpmeta")) || bytes.Contains(res.Bytes, []byte("ORPHAN-GARBAGE")) {
		t.Error("compressed PDF still contains stripped metadata or orphan payload")
	}
	// Compressed output must parse cleanly.
	doc, err := pdftool.Parse(res.Bytes)
	if err != nil || len(doc.Pages) != 1 {
		t.Fatalf("compressed PDF failed to parse: err=%v doc=%+v", err, doc)
	}
}

func TestCompressRejectsInvalidAndEncrypted(t *testing.T) {
	if _, err := Compress([]byte("not a pdf"), CompressOptions{Preset: PresetBalanced}); !errors.Is(err, pdftool.ErrNotPDF) {
		t.Errorf("non-PDF err = %v, want ErrNotPDF", err)
	}
	enc := bytes.Replace(
		pdftool.BuildSamplePDF([]pdftool.SamplePage{{Text: "Locked"}}),
		[]byte("/Root 1 0 R >>"),
		[]byte("/Root 1 0 R /Encrypt << /V 2 /R 3 >> >>"),
		1,
	)
	if _, err := Compress(enc, CompressOptions{Preset: PresetBalanced}); !errors.Is(err, pdftool.ErrEncrypted) {
		t.Errorf("encrypted PDF err = %v, want ErrEncrypted", err)
	}
}
