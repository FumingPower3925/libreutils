package metadatascrubber

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func testImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 13), G: uint8(y * 17), B: uint8(x*y + 40), A: 255})
		}
	}
	return img
}

// realJPEG returns a JPEG written by the standard encoder: SOI, tables, one
// frame, one scan, EOI and no metadata at all.
func realJPEG(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, testImage(24, 16), &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode JPEG: %v", err)
	}
	return buf.Bytes()
}

func jpegSegmentBytes(marker byte, payload []byte) []byte {
	out := []byte{0xFF, marker, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	return append(out, payload...)
}

// wrapJPEG returns a minimal JPEG holding the given segments between SOI and
// EOI. It does not decode, which is fine for structural tests.
func wrapJPEG(segments ...[]byte) []byte {
	out := []byte{0xFF, jpegSOI}
	for _, seg := range segments {
		out = append(out, seg...)
	}
	return append(out, 0xFF, jpegEOI)
}

// withSegments inserts segments right after the SOI of a real JPEG.
func withSegments(base []byte, segments ...[]byte) []byte {
	out := bytes.Clone(base[:2])
	for _, seg := range segments {
		out = append(out, seg...)
	}
	return append(out, base[2:]...)
}

func exifSegment(tiff []byte) []byte {
	return jpegSegmentBytes(jpegAPP1, append([]byte(exifHeader), tiff...))
}

func decodeJPEGPixels(t testing.TB, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode JPEG: %v", err)
	}
	return img
}

func samePixels(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			if color.NRGBAModel.Convert(a.At(x, y)) != color.NRGBAModel.Convert(b.At(x, y)) {
				return false
			}
		}
	}
	return true
}

func TestScrubJPEGAllowlist(t *testing.T) {
	base := realJPEG(t)
	jfifWithThumbnail := append([]byte("JFIF\x00\x01\x02\x01\x00\x48\x00\x48\x02\x01"), "THUMB!"...)
	icc := append([]byte(iccHeader), "\x01\x01fake-profile-bytes"...)
	adobe := []byte("Adobe\x00\x64\x00\x00\x00\x00\x01")

	in := withSegments(base,
		jpegSegmentBytes(jpegAPP0, jfifWithThumbnail),
		jpegSegmentBytes(jpegAPP0, []byte("JFXX\x00\x13secret-thumbnail")),
		exifSegment(buildEXIF(bigEndian, 6)),
		jpegSegmentBytes(jpegAPP1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), sampleXMP...)),
		jpegSegmentBytes(jpegAPP1, []byte("http://ns.adobe.com/xmp/extension/\x00secret-extended")),
		jpegSegmentBytes(jpegAPP2, icc),
		jpegSegmentBytes(jpegAPP2, []byte("MPF\x00secret-mpf")),
		jpegSegmentBytes(jpegAPP2, []byte("FPXR\x00secret-flashpix")),
		jpegSegmentBytes(0xE3, []byte("secret-app3")),
		jpegSegmentBytes(jpegAPP12, []byte("Ducky secret")),
		jpegSegmentBytes(jpegAPP13, []byte("Photoshop 3.0\x008BIM secret-iptc")),
		jpegSegmentBytes(jpegAPP14, adobe),
		jpegSegmentBytes(0xEF, []byte("secret-app15")),
		jpegSegmentBytes(jpegCOM, []byte("secret comment")),
	)
	in = append(in, "secret trailing bytes after the image"...)

	out, rep := mustScrub(t, in)
	mustNotLeak(t, out, "secret", "Secret", "THUMB", "GPS", "xpacket", "Ducky", "Photoshop", "MPF", "FPXR", "JFXX")
	mustContain(t, rep.FieldsRemoved,
		"JFIF thumbnail", "APP0 (JFXX thumbnail)", "APP1 (EXIF)", "APP1 (XMP)", "APP1 (Extended XMP)",
		"APP2 (Multi-Picture Format)", "APP2 (FlashPix)", "APP3", "APP12 (Picture Info)", "APP13 (IPTC / Photoshop)",
		"APP15", "COM (Comment)", "Trailing data after end of image (37 bytes)")
	mustContain(t, rep.Kept, keptOrientationLabel, keptICCLabel)
	if len(rep.Kept) != 2 || !rep.Complete {
		t.Errorf("kept = %q, complete = %v", rep.Kept, rep.Complete)
	}

	// What must survive, in order: a thumbnail-free JFIF header, the
	// orientation, the ICC profile and the Adobe transform, then the image.
	want := withSegments(base,
		jpegSegmentBytes(jpegAPP0, []byte("JFIF\x00\x01\x02\x01\x00\x48\x00\x48\x00\x00")),
		exifSegment(minimalTIFF(6)),
		jpegSegmentBytes(jpegAPP2, icc),
		jpegSegmentBytes(jpegAPP14, adobe),
	)
	if !bytes.Equal(out, want) {
		t.Fatalf("unexpected output:\n got %x\nwant %x", out[:min(len(out), 160)], want[:min(len(want), 160)])
	}
	if !samePixels(decodeJPEGPixels(t, base), decodeJPEGPixels(t, out)) {
		t.Fatal("the scrubbed JPEG does not decode to the same pixels")
	}
}

// A file with no metadata passes through byte for byte.
func TestScrubJPEGCleanFileIsUntouched(t *testing.T) {
	base := realJPEG(t)
	out, rep := mustScrub(t, base)
	if !bytes.Equal(out, base) || len(rep.FieldsRemoved) != 0 || len(rep.Kept) != 0 || !rep.Complete || rep.MetadataBytesCleared != 0 {
		t.Fatalf("clean JPEG was changed: %+v", rep)
	}
}

func TestScrubJPEGOrientation(t *testing.T) {
	base := realJPEG(t)
	for orientation := 0; orientation <= 9; orientation++ {
		for _, order := range []struct {
			name string
			exif []byte
		}{{"MM", buildEXIF(bigEndian, orientation)}, {"II", buildEXIF(littleEndian, orientation)}} {
			out, rep := mustScrub(t, withSegments(base, exifSegment(order.exif)))
			mustNotLeak(t, out, "SecretCam", "GPS")
			mustContain(t, rep.FieldsRemoved, "APP1 (EXIF)")

			want := base
			if orientation >= 2 && orientation <= 8 {
				want = withSegments(base, exifSegment(minimalTIFF(orientation)))
				mustContain(t, rep.Kept, keptOrientationLabel)
			} else if len(rep.Kept) != 0 {
				t.Errorf("%s orientation %d: kept %q, want nothing", order.name, orientation, rep.Kept)
			}
			if !bytes.Equal(out, want) {
				t.Errorf("%s orientation %d: unexpected output (%d bytes, want %d)", order.name, orientation, len(out), len(want))
			}
			if len(out) > len(base)+36 {
				t.Errorf("orientation costs %d bytes, want at most 36", len(out)-len(base))
			}
		}
	}

	// An already minimal orientation segment is kept without being reported.
	minimal := withSegments(base, exifSegment(minimalTIFF(8)))
	out, rep := mustScrub(t, minimal)
	if !bytes.Equal(out, minimal) || len(rep.FieldsRemoved) != 0 || len(rep.Kept) != 1 {
		t.Fatalf("minimal orientation segment was not left alone: %+v", rep)
	}

	// Several EXIF segments collapse into one orientation segment.
	out, rep = mustScrub(t, withSegments(base, exifSegment(buildEXIF(bigEndian, 0)), exifSegment(buildEXIF(littleEndian, 3)), exifSegment(minimalTIFF(5))))
	if !bytes.Equal(out, withSegments(base, exifSegment(minimalTIFF(3)))) {
		t.Fatalf("multiple EXIF segments: unexpected output, report %+v", rep)
	}
	mustContain(t, rep.FieldsRemoved, "APP1 (EXIF) ×3")
}

// Entropy-coded data may contain escaped 0xFF bytes, restart markers and
// fill bytes. None of them ends the scan, and a progressive file has many
// scans with tables in between.
func TestScrubJPEGPreservesScanData(t *testing.T) {
	sof := jpegSegmentBytes(0xC2, []byte{8, 0, 16, 0, 16, 1, 1, 0x11, 0})
	dht := jpegSegmentBytes(0xC4, []byte{0, 1, 2, 3})
	dri := jpegSegmentBytes(0xDD, []byte{0, 4})
	sos := jpegSegmentBytes(jpegSOS, []byte{1, 1, 0, 0, 63, 0})
	scan1 := []byte{0x12, 0xFF, 0x00, 0x34, 0xFF, 0xD0, 0x56, 0xFF, 0xD7, 0xFF, 0xFF, 0x00, 0x78}
	scan2 := []byte{0xFF, 0x00, 0xFF, 0x00, 0x9A}
	dnl := jpegSegmentBytes(0xDC, []byte{0, 16})

	var body []byte
	for _, part := range [][]byte{sof, dht, dri, sos, scan1, dnl, dht, sos, scan2} {
		body = append(body, part...)
	}
	in := wrapJPEG(jpegSegmentBytes(jpegCOM, []byte("secret")), body)
	out, rep := mustScrub(t, in)
	if !bytes.Equal(out, wrapJPEG(body)) {
		t.Fatalf("scan data was not preserved:\n got %x\nwant %x", out, wrapJPEG(body))
	}
	mustContain(t, rep.FieldsRemoved, "COM (Comment)")

	// Fill bytes in front of a marker are legal and dropped.
	padded := append([]byte{0xFF, jpegSOI, 0xFF, 0xFF, 0xFF}, wrapJPEG(body)[3:]...)
	out, rep = mustScrub(t, padded)
	if !bytes.Equal(out, wrapJPEG(body)) || len(rep.FieldsRemoved) != 1 {
		t.Fatalf("fill bytes: output %x, report %+v", out, rep)
	}
}

func TestScrubJPEGRejectsWhatItCannotVerify(t *testing.T) {
	base := realJPEG(t)
	sos := jpegSegmentBytes(jpegSOS, []byte{1, 1, 0, 0, 63, 0})

	malformed := map[string][]byte{
		"no end marker":             base[:len(base)-2],
		"cut inside the scan":       base[:len(base)-20],
		"cut inside a segment":      base[:12],
		"segment length too short":  wrapJPEG([]byte{0xFF, jpegCOM, 0x00, 0x01}),
		"segment length past end":   {0xFF, jpegSOI, 0xFF, jpegCOM, 0xFF, 0xFF, 0x00},
		"garbage between segments":  wrapJPEG(jpegSegmentBytes(jpegCOM, []byte("x")), []byte("junk")),
		"scan without an end":       append([]byte{0xFF, jpegSOI}, append(sos, 1, 2, 3)...),
		"only fill bytes after SOI": {0xFF, jpegSOI, 0xFF, 0xFF, 0xFF, 0xFF},
	}
	for name, data := range malformed {
		if out, _, err := Scrub(data); !errors.Is(err, ErrMalformedFile) || out != nil {
			t.Errorf("%s: err = %v, want ErrMalformedFile", name, err)
		}
	}

	// Markers of JPEG variants this package does not model are refused, not
	// silently dropped: a decoder may need them.
	for _, marker := range []byte{0x01, 0x4F, 0xC8, 0xD0, 0xD8, 0xDE, 0xDF, 0xF0, 0xF7, 0xFD} {
		data := wrapJPEG([]byte{0xFF, marker, 0x00, 0x02})
		if out, _, err := Scrub(data); !errors.Is(err, ErrUnsupportedFormat) || out != nil {
			t.Errorf("marker 0xFF%02X: err = %v, want ErrUnsupportedFormat", marker, err)
		}
	}
}

func TestJPEGSelfCheckCatchesLostImageData(t *testing.T) {
	base := realJPEG(t)
	if !sameJPEGImage(base, base) || !sameJPEGImage(withSegments(base, jpegSegmentBytes(jpegCOM, []byte("x"))), base) {
		t.Fatal("metadata must not affect the image comparison")
	}
	damaged := bytes.Clone(base)
	damaged[len(damaged)-10] ^= 0x01 // one bit inside the scan
	if sameJPEGImage(base, damaged) {
		t.Fatal("a changed scan byte went unnoticed")
	}
	// Drop the quantisation table, the first segment the encoder writes.
	segs, _, err := parseJPEG(base)
	if err != nil {
		t.Fatal(err)
	}
	withoutTable := append(bytes.Clone(base[:2]), base[segs[0].end:]...)
	if sameJPEGImage(base, withoutTable) {
		t.Fatal("a missing table went unnoticed")
	}
	if sameJPEGImage(base, base[:len(base)-2]) {
		t.Fatal("a truncated file went unnoticed")
	}
}
