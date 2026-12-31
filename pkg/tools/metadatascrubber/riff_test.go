package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func riffChunkBytes(id string, payload []byte) []byte {
	out := make([]byte, 8, 8+len(payload)+1)
	copy(out, id)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(payload)))
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func riffFile(form string, chunks ...[]byte) []byte {
	body := []byte(form)
	for _, c := range chunks {
		body = append(body, c...)
	}
	out := make([]byte, 8, 8+len(body))
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(len(body)))
	return append(out, body...)
}

func vp8x(flags byte) []byte {
	return riffChunkBytes("VP8X", []byte{flags, 0, 0, 0, 23, 0, 0, 15, 0, 0})
}

func TestScrubWebPAllowlist(t *testing.T) {
	bitstream := riffChunkBytes("VP8 ", []byte("fake-lossy-bitstream!")) // odd length: padded
	alpha := riffChunkBytes("ALPH", []byte("alpha-plane"))
	icc := riffChunkBytes("ICCP", []byte("fake-profile"))
	anim := riffChunkBytes("ANIM", []byte{0, 0, 0, 0, 0, 0})
	frame := riffChunkBytes("ANMF", []byte("frame-header-and-data"))

	in := riffFile("WEBP",
		vp8x(0x20|0x10|webpFlagEXIF|webpFlagXMP|0x02),
		icc, anim, alpha, bitstream, frame,
		riffChunkBytes("EXIF", buildEXIF(littleEndian, 0)),
		riffChunkBytes("XMP ", []byte(sampleXMP)),
		riffChunkBytes("SECR", []byte("secret unknown chunk")),
	)
	in = append(in, "secret trailing data"...)

	out, rep := mustScrub(t, in)
	want := riffFile("WEBP", vp8x(0x20|0x10|0x02), icc, anim, alpha, bitstream, frame)
	if !bytes.Equal(out, want) {
		t.Fatalf("unexpected output:\n got %q\nwant %q", out, want)
	}
	mustNotLeak(t, out, "secret", "Secret", "GPS", "xpacket")
	mustContain(t, rep.FieldsRemoved, "EXIF", "XMP", `Unknown chunk "SECR"`, "Trailing data after end of image (20 bytes)")
	mustContain(t, rep.Kept, keptICCLabel)

	// A simple file is a single bitstream chunk and stays as it is.
	for _, id := range []string{"VP8 ", "VP8L"} {
		simple := riffFile("WEBP", riffChunkBytes(id, []byte("bitstream")))
		got, rep := mustScrub(t, simple)
		if !bytes.Equal(got, simple) || len(rep.FieldsRemoved) != 0 {
			t.Errorf("simple %q file was changed: %+v", id, rep)
		}
	}
}

func TestScrubWebPOrientation(t *testing.T) {
	bitstream := riffChunkBytes("VP8L", []byte("lossless-bitstream"))
	for _, prefix := range []string{"", exifHeader} {
		in := riffFile("WEBP", vp8x(webpFlagEXIF|webpFlagXMP), bitstream,
			riffChunkBytes("EXIF", append([]byte(prefix), buildEXIF(bigEndian, 8)...)),
			riffChunkBytes("XMP ", []byte(sampleXMP)))
		out, rep := mustScrub(t, in)
		want := riffFile("WEBP", vp8x(webpFlagEXIF), bitstream, riffChunkBytes("EXIF", minimalTIFF(8)))
		if !bytes.Equal(out, want) {
			t.Fatalf("prefix %q: orientation not reduced to a minimal EXIF chunk:\n got %q\nwant %q", prefix, out, want)
		}
		mustContain(t, rep.Kept, keptOrientationLabel)
		mustNotLeak(t, out, "SecretCam", "GPS", "xpacket")
	}

	// EXIF is not part of the simple layout; there it is just removed.
	stray := riffFile("WEBP", bitstream, riffChunkBytes("EXIF", buildEXIF(bigEndian, 8)))
	out, rep := mustScrub(t, stray)
	if !bytes.Equal(out, riffFile("WEBP", bitstream)) || len(rep.Kept) != 0 {
		t.Fatalf("stray EXIF in a simple file: %+v", rep)
	}

	// A stale flag with no chunk behind it is corrected.
	out, rep = mustScrub(t, riffFile("WEBP", vp8x(webpFlagEXIF|webpFlagXMP), bitstream))
	if !bytes.Equal(out, riffFile("WEBP", vp8x(0), bitstream)) || len(rep.FieldsRemoved) != 1 {
		t.Fatalf("stale flags: %+v", rep)
	}
}

func TestScrubRIFFBounds(t *testing.T) {
	bitstream := riffChunkBytes("VP8 ", []byte("bitstream!"))
	valid := riffFile("WEBP", bitstream)

	declaredTooLong := bytes.Clone(valid)
	binary.LittleEndian.PutUint32(declaredTooLong[4:], uint32(len(valid))) // 8 bytes more than there are
	chunkTooLong := bytes.Clone(valid)
	binary.LittleEndian.PutUint32(chunkTooLong[16:], 0xFFFFFFF0)
	// A chunk that would fit the file but not the size the header declares:
	// reading it would take in bytes that are not part of the image.
	pastDeclaredEnd := append(bytes.Clone(valid), make([]byte, 64)...)
	binary.LittleEndian.PutUint32(pastDeclaredEnd[16:], 40)

	for name, data := range map[string][]byte{
		"declared size past the end":   declaredTooLong,
		"chunk size past the end":      chunkTooLong,
		"chunk past the declared end":  pastDeclaredEnd,
		"declared size below the form": []byte("RIFF\x02\x00\x00\x00WEBP"),
		"truncated chunk header":       riffFile("WEBP", bitstream, []byte("VP8")),
		"short VP8X":                   riffFile("WEBP", riffChunkBytes("VP8X", []byte{0, 0, 0, 0})),
	} {
		if out, _, err := Scrub(data); !errors.Is(err, ErrMalformedFile) || out != nil {
			t.Errorf("%s: err = %v, want ErrMalformedFile", name, err)
		}
	}

	// An odd-sized last chunk without its padding byte is a common quirk.
	// It is accepted, and a clean file with it comes back unchanged.
	unpadded := riffFile("WEBP", riffChunkBytes("VP8 ", []byte("odd")))
	unpadded = unpadded[:len(unpadded)-1]
	binary.LittleEndian.PutUint32(unpadded[4:], uint32(len(unpadded)-8))
	out, rep := mustScrub(t, unpadded)
	if !bytes.Equal(out, unpadded) || len(rep.FieldsRemoved) != 0 {
		t.Fatalf("unpadded final chunk: %q %+v", out, rep)
	}

	// Padding bytes are written as zero, whatever they were.
	dirty := riffFile("WEBP", riffChunkBytes("VP8 ", []byte("odd")), riffChunkBytes("ALPH", []byte("a")))
	dirty[12+8+3] = 'S'
	out, rep = mustScrub(t, dirty)
	if out[12+8+3] != 0 || len(rep.FieldsRemoved) != 1 {
		t.Fatalf("dirty padding byte survived: %q %+v", out, rep)
	}
}

func wavFormat() []byte {
	return riffChunkBytes("fmt ", []byte{1, 0, 1, 0, 0x44, 0xAC, 0, 0, 0x88, 0x58, 1, 0, 2, 0, 16, 0})
}

func TestScrubWAVAllowlist(t *testing.T) {
	samples := make([]byte, 801) // odd on purpose
	for i := range samples {
		samples[i] = byte(i * 7)
	}
	format, audio := wavFormat(), riffChunkBytes("data", samples)
	fact := riffChunkBytes("fact", []byte{0x90, 0x01, 0, 0})
	cue := riffChunkBytes("cue ", make([]byte, 28))
	smpl := riffChunkBytes("smpl", make([]byte, 36))
	inst := riffChunkBytes("inst", make([]byte, 7))

	in := riffFile("WAVE",
		riffChunkBytes("JUNK", []byte("secret junk padding")),
		riffChunkBytes("bext", []byte("secret broadcast description")),
		format, fact,
		riffChunkBytes("LIST", []byte("INFOIART\x0e\x00\x00\x00Secret Artist\x00")),
		riffChunkBytes("LIST", []byte("adtllabl\x0c\x00\x00\x00\x01\x00\x00\x00secret\x00\x00")),
		audio, cue, smpl, inst,
		riffChunkBytes("id3 ", []byte("ID3\x03\x00\x00\x00\x00\x00\x0asecret tag")),
		riffChunkBytes("iXML", []byte("<BWFXML><NOTE>secret</NOTE></BWFXML>")),
		riffChunkBytes("_PMX", []byte(sampleXMP)),
		riffChunkBytes("cart", []byte("secret cart")),
		riffChunkBytes("DISP", []byte("secret display title")),
		riffChunkBytes("PEAK", []byte("secret peak timestamp")),
	)
	in = append(in, "secret trailing"...)

	out, rep := mustScrub(t, in)
	if want := riffFile("WAVE", format, fact, audio, cue, smpl, inst); !bytes.Equal(out, want) {
		t.Fatalf("unexpected output: %d bytes, want %d", len(out), len(want))
	}
	mustNotLeak(t, out, "secret", "Secret", "xpacket")
	mustContain(t, rep.FieldsRemoved, "JUNK", "bext (Broadcast Wave)", "LIST/INFO", "LIST/adtl", "ID3 tag", "iXML", "_PMX (XMP)", "cart", "DISP", "PEAK",
		"Trailing data after end of audio (15 bytes)")

	clean := riffFile("WAVE", format, audio)
	got, rep := mustScrub(t, clean)
	if !bytes.Equal(got, clean) || len(rep.FieldsRemoved) != 0 {
		t.Fatalf("clean WAV was changed: %+v", rep)
	}

	for name, data := range map[string][]byte{
		"no data chunk":   riffFile("WAVE", format),
		"no format chunk": riffFile("WAVE", audio),
		"empty":           riffFile("WAVE"),
	} {
		if out, _, err := Scrub(data); !errors.Is(err, ErrMalformedFile) || out != nil {
			t.Errorf("%s: err = %v, want ErrMalformedFile", name, err)
		}
	}
}

func TestRIFFSelfCheck(t *testing.T) {
	file := riffFile("WAVE", wavFormat(), riffChunkBytes("data", []byte("samples!")))
	if !sameRIFFPayload(file, file, "fmt ", "data") {
		t.Fatal("identical files must compare equal")
	}
	damaged := bytes.Clone(file)
	damaged[len(damaged)-1] ^= 1
	if sameRIFFPayload(file, damaged, "fmt ", "data") {
		t.Fatal("a changed sample went unnoticed")
	}
	if sameRIFFPayload(file, riffFile("WAVE", wavFormat()), "fmt ", "data") {
		t.Fatal("a missing data chunk went unnoticed")
	}
}
