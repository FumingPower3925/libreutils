package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/png"
	"testing"
)

func pngChunkBytes(kind string, payload []byte) []byte {
	var buf bytes.Buffer
	writePNGChunk(&buf, kind, payload)
	return buf.Bytes()
}

// realPNG returns a PNG written by the standard encoder: IHDR, IDAT, IEND.
func realPNG(t testing.TB) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage(24, 16)); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	return buf.Bytes()
}

// withChunks inserts chunks right after the IHDR chunk of a real PNG.
func withChunks(base []byte, chunks ...[]byte) []byte {
	const afterIHDR = 8 + 12 + 13
	out := bytes.Clone(base[:afterIHDR])
	for _, c := range chunks {
		out = append(out, c...)
	}
	return append(out, base[afterIHDR:]...)
}

func TestScrubPNGAllowlist(t *testing.T) {
	base := realPNG(t)
	gamma := pngChunkBytes("gAMA", []byte{0, 0, 0xB1, 0x8F})
	phys := pngChunkBytes("pHYs", []byte{0, 0, 0x0B, 0x13, 0, 0, 0x0B, 0x13, 1})
	icc := pngChunkBytes("iCCP", []byte("profile\x00\x00fake-compressed-profile"))
	srgb := pngChunkBytes("sRGB", []byte{0})
	cicp := pngChunkBytes("cICP", []byte{1, 13, 0, 1})

	in := withChunks(base,
		gamma, phys, icc, srgb, cicp,
		pngChunkBytes("tEXt", []byte("Author\x00Secret Author")),
		pngChunkBytes("zTXt", []byte("Comment\x00\x00secret-compressed")),
		pngChunkBytes("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"+sampleXMP)),
		pngChunkBytes("eXIf", buildEXIF(littleEndian, 0)),
		pngChunkBytes("tIME", []byte{0x07, 0xEA, 12, 31, 23, 59, 58}),
		pngChunkBytes("prVW", []byte("secret private chunk")),
		pngChunkBytes("tEXt", []byte("\xff\x00no keyword")),
	)
	in = append(in, "secret trailing"...)

	out, rep := mustScrub(t, in)
	mustNotLeak(t, out, "secret", "Secret", "xpacket", "GPS", "Author")
	mustContain(t, rep.FieldsRemoved,
		"tEXt (Author)", "zTXt (Comment)", "iTXt (XML:com.adobe.xmp)", "eXIf (EXIF)", "tIME (last modified)", "prVW", "tEXt",
		"Trailing data after end of image (15 bytes)")
	if !bytes.Equal(out, withChunks(base, gamma, phys, icc, srgb, cicp)) {
		t.Fatal("the colour chunks and the image must survive, in order, and nothing else")
	}
	mustContain(t, rep.Kept, keptICCLabel)

	want, err := png.Decode(bytes.NewReader(base))
	if err != nil {
		t.Fatal(err)
	}
	got, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("scrubbed PNG does not decode: %v", err)
	}
	if !samePixels(want, got) {
		t.Fatal("the scrubbed PNG does not decode to the same pixels")
	}

	clean, rep := mustScrub(t, base)
	if !bytes.Equal(clean, base) || len(rep.FieldsRemoved) != 0 || len(rep.Kept) != 0 {
		t.Fatalf("clean PNG was changed: %+v", rep)
	}
}

func TestScrubPNGKeepsAnimation(t *testing.T) {
	base := realPNG(t)
	actl := pngChunkBytes("acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0})
	fctl := pngChunkBytes("fcTL", make([]byte, 26))
	fdat := pngChunkBytes("fdAT", []byte("\x00\x00\x00\x01frame-two-data"))

	// Animation chunks belong before IEND; put them there with a comment.
	end := len(base) - 12
	in := append(bytes.Clone(base[:end]), pngChunkBytes("tEXt", []byte("Software\x00secret"))...)
	in = append(in, fctl...)
	in = append(in, fdat...)
	in = append(in, base[end:]...)
	in = withChunks(in, actl)

	out, _ := mustScrub(t, in)
	for _, kind := range []string{"acTL", "fcTL", "fdAT", "IDAT"} {
		if !bytes.Contains(out, []byte(kind)) {
			t.Errorf("animated PNG lost its %s chunk", kind)
		}
	}
	mustNotLeak(t, out, "secret", "Software")
}

func TestScrubPNGOrientation(t *testing.T) {
	base := realPNG(t)
	out, rep := mustScrub(t, withChunks(base, pngChunkBytes("eXIf", buildEXIF(bigEndian, 6)), pngChunkBytes("eXIf", buildEXIF(littleEndian, 3))))
	want := withChunks(base, pngChunkBytes("eXIf", minimalTIFF(6)))
	if !bytes.Equal(out, want) {
		t.Fatalf("orientation not reduced to a minimal eXIf chunk: %+v", rep)
	}
	mustNotLeak(t, out, "SecretCam", "GPS")
	mustContain(t, rep.Kept, keptOrientationLabel)
	mustContain(t, rep.FieldsRemoved, "eXIf (EXIF) ×2")

	again, rep := mustScrub(t, want)
	if !bytes.Equal(again, want) || len(rep.FieldsRemoved) != 0 {
		t.Fatalf("minimal eXIf chunk was not left alone: %+v", rep)
	}
}

func TestScrubPNGRejectsWhatItCannotVerify(t *testing.T) {
	base := realPNG(t)
	noIHDR := append(bytes.Clone(pngSignature), pngChunkBytes("IDAT", []byte("x"))...)
	noIHDR = append(noIHDR, pngChunkBytes("IEND", nil)...)
	oversized := bytes.Clone(base)
	binary.BigEndian.PutUint32(oversized[8+12+13:], 0xFFFFFFF0) // the IDAT length

	for name, data := range map[string][]byte{
		"missing IEND":           base[:len(base)-12],
		"cut inside a chunk":     base[:len(base)-20],
		"signature only":         base[:8],
		"no IHDR first":          noIHDR,
		"chunk length past end":  oversized,
		"IHDR of the wrong size": append(append(bytes.Clone(pngSignature), pngChunkBytes("IHDR", []byte("short"))...), pngChunkBytes("IEND", nil)...),
	} {
		if out, _, err := Scrub(data); !errors.Is(err, ErrMalformedFile) || out != nil {
			t.Errorf("%s: err = %v, want ErrMalformedFile", name, err)
		}
	}

	// A critical chunk that is not on the list may be essential to decoding.
	for _, kind := range []string{"JDAT", "IDAX", "CgBI"} {
		if out, _, err := Scrub(withChunks(base, pngChunkBytes(kind, []byte("data")))); !errors.Is(err, ErrUnsupportedFormat) || out != nil {
			t.Errorf("critical chunk %s: err = %v, want ErrUnsupportedFormat", kind, err)
		}
	}
}

func TestPNGChunkWriterAndSelfCheck(t *testing.T) {
	chunk := pngChunkBytes("tEXt", []byte("k\x00v"))
	if binary.BigEndian.Uint32(chunk) != 3 || string(chunk[4:8]) != "tEXt" ||
		binary.BigEndian.Uint32(chunk[len(chunk)-4:]) != crc32.ChecksumIEEE(chunk[4:len(chunk)-4]) {
		t.Fatalf("malformed chunk %x", chunk)
	}

	base := realPNG(t)
	if !samePNGImage(base, base) || !samePNGImage(withChunks(base, chunk), base) {
		t.Fatal("metadata must not affect the image comparison")
	}
	damaged := bytes.Clone(base)
	damaged[len(damaged)-20] ^= 0x01 // inside IDAT
	if samePNGImage(base, damaged) || samePNGImage(base, base[:len(base)-12]) {
		t.Fatal("a changed or truncated image went unnoticed")
	}
}
