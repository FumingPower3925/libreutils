package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strconv"
	"strings"
	"testing"
)

func makeTestImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8((x * 17) % 256), G: uint8((y * 31) % 256), B: 140, A: 255})
		}
	}
	return img
}

func makeJPEGSegment(marker byte, payload []byte) []byte {
	var b bytes.Buffer
	b.WriteByte(0xFF)
	b.WriteByte(marker)
	var sz [2]byte
	binary.BigEndian.PutUint16(sz[:], uint16(len(payload)+2))
	b.Write(sz[:])
	b.Write(payload)
	return b.Bytes()
}

func TestScrubJPEG(t *testing.T) {
	var base bytes.Buffer
	if err := jpeg.Encode(&base, makeTestImage(32, 24), &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	raw := base.Bytes()

	// Inject APP1 EXIF, APP1 XMP, APP13 IPTC, and COM right after SOI (0xFF 0xD8).
	var dirty bytes.Buffer
	dirty.Write(raw[:2])
	dirty.Write(makeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), []byte("SECRET_GPS_LAT_37.7749")...)))
	dirty.Write(makeJPEGSegment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), []byte("<x:xmpmeta>SECRET_AUTHOR</x:xmpmeta>")...)))
	dirty.Write(makeJPEGSegment(0xED, []byte("Photoshop 3.0\x00SECRET_IPTC")))
	dirty.Write(makeJPEGSegment(0xFE, []byte("SECRET_COMMENT")))
	dirty.Write(raw[2:])
	dirty.Write([]byte("TRAILING_THUMBNAIL_LEAK"))

	if got := DetectFormat(dirty.Bytes()); got != FormatJPEG {
		t.Fatalf("DetectFormat = %q, want %q", got, FormatJPEG)
	}

	cleaned, report, err := Scrub(dirty.Bytes())
	if err != nil {
		t.Fatalf("Scrub JPEG failed: %v", err)
	}
	if report.Format != FormatJPEG {
		t.Fatalf("report.Format = %q, want jpeg", report.Format)
	}
	if report.BytesRemoved <= 0 || len(report.FieldsRemoved) < 5 {
		t.Fatalf("expected stripped fields and bytes removed, got %+v", report)
	}
	for _, secret := range []string{"SECRET_GPS", "SECRET_AUTHOR", "SECRET_IPTC", "SECRET_COMMENT", "TRAILING_THUMBNAIL"} {
		if bytes.Contains(cleaned, []byte(secret)) {
			t.Errorf("scrubbed JPEG still contains %q", secret)
		}
	}

	// Decoded image must still be valid and keep exact dimensions.
	decoded, err := jpeg.Decode(bytes.NewReader(cleaned))
	if err != nil {
		t.Fatalf("scrubbed JPEG failed to decode: %v", err)
	}
	if decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 24 {
		t.Fatalf("decoded JPEG dimensions = %dx%d, want 32x24", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
}

func makePNGChunk(chunkType string, payload []byte) []byte {
	var b bytes.Buffer
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
	b.Write(lenBuf[:])
	b.WriteString(chunkType)
	b.Write(payload)
	crc := crc32.NewIEEE()
	crc.Write([]byte(chunkType))
	crc.Write(payload)
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc.Sum32())
	b.Write(crcBuf[:])
	return b.Bytes()
}

func TestScrubPNG(t *testing.T) {
	var base bytes.Buffer
	if err := png.Encode(&base, makeTestImage(16, 16)); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	raw := base.Bytes()
	// Insert metadata chunks right before the 12-byte IEND chunk.
	iendPos := len(raw) - 12
	var dirty bytes.Buffer
	dirty.Write(raw[:iendPos])
	dirty.Write(makePNGChunk("tEXt", []byte("Author\x00Alice Secret")))
	dirty.Write(makePNGChunk("zTXt", []byte("Comment\x00\x00compressed-secret")))
	dirty.Write(makePNGChunk("iTXt", []byte("Description\x00\x00\x00\x00\x00UTF8-SECRET")))
	dirty.Write(makePNGChunk("eXIf", []byte("MM\x00\x2aSECRET_EXIF")))
	dirty.Write(makePNGChunk("tIME", []byte{0x07, 0xEA, 0x0C, 0x1E, 0x10, 0x20, 0x30}))
	dirty.Write(raw[iendPos:])

	cleaned, report, err := Scrub(dirty.Bytes())
	if err != nil {
		t.Fatalf("Scrub PNG failed: %v", err)
	}
	if report.Format != FormatPNG || len(report.FieldsRemoved) != 5 {
		t.Fatalf("unexpected PNG report: %+v", report)
	}
	for _, secret := range []string{"Alice Secret", "compressed-secret", "UTF8-SECRET", "SECRET_EXIF"} {
		if bytes.Contains(cleaned, []byte(secret)) {
			t.Errorf("scrubbed PNG still contains %q", secret)
		}
	}

	decoded, err := png.Decode(bytes.NewReader(cleaned))
	if err != nil {
		t.Fatalf("scrubbed PNG failed to decode: %v", err)
	}
	if decoded.Bounds().Dx() != 16 || decoded.Bounds().Dy() != 16 {
		t.Fatalf("decoded PNG size = %dx%d, want 16x16", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
}

func makeRIFFChunk(fourCC string, payload []byte) []byte {
	var b bytes.Buffer
	b.WriteString(fourCC)
	var sz [4]byte
	binary.LittleEndian.PutUint32(sz[:], uint32(len(payload)))
	b.Write(sz[:])
	b.Write(payload)
	if len(payload)&1 == 1 {
		b.WriteByte(0)
	}
	return b.Bytes()
}

func wrapRIFF(formType string, chunks ...[]byte) []byte {
	var body bytes.Buffer
	body.WriteString(formType)
	for _, c := range chunks {
		body.Write(c)
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	var sz [4]byte
	binary.LittleEndian.PutUint32(sz[:], uint32(body.Len()))
	out.Write(sz[:])
	out.Write(body.Bytes())
	return out.Bytes()
}

func TestScrubWebP(t *testing.T) {
	vp8xPayload := make([]byte, 10)
	vp8xPayload[0] = 0x10 | 0x08 | 0x04 // Alpha + EXIF + XMP flags
	vp8Payload := []byte("VP8_IMAGE_FRAME_DATA")
	dirty := wrapRIFF("WEBP",
		makeRIFFChunk("VP8X", vp8xPayload),
		makeRIFFChunk("VP8 ", vp8Payload),
		makeRIFFChunk("EXIF", []byte("SECRET_WEBP_EXIF")),
		makeRIFFChunk("XMP ", []byte("SECRET_WEBP_XMP_ODD")), // odd length to test pad byte
	)

	cleaned, report, err := Scrub(dirty)
	if err != nil {
		t.Fatalf("Scrub WebP failed: %v", err)
	}
	if report.Format != FormatWebP || len(report.FieldsRemoved) != 2 {
		t.Fatalf("unexpected WebP report: %+v", report)
	}
	if bytes.Contains(cleaned, []byte("SECRET_WEBP")) {
		t.Fatal("scrubbed WebP still contains metadata")
	}
	if !bytes.Contains(cleaned, vp8Payload) {
		t.Fatal("scrubbed WebP lost VP8 image payload")
	}
	// Verify RIFF size matches actual byte length - 8.
	gotRiffSize := int(binary.LittleEndian.Uint32(cleaned[4:8]))
	if gotRiffSize != len(cleaned)-8 {
		t.Fatalf("RIFF size = %d, want %d", gotRiffSize, len(cleaned)-8)
	}
	// Verify VP8X EXIF/XMP bits cleared while Alpha bit (0x10) preserved.
	if cleaned[20] != 0x10 {
		t.Fatalf("VP8X flags = 0x%02x, want 0x10", cleaned[20])
	}
}

func makeMP4Box(boxType string, payload []byte) []byte {
	var b bytes.Buffer
	var sz [4]byte
	binary.BigEndian.PutUint32(sz[:], uint32(8+len(payload)))
	b.Write(sz[:])
	b.WriteString(boxType)
	b.Write(payload)
	return b.Bytes()
}

func makeSTCO(offsets ...uint32) []byte {
	var p bytes.Buffer
	p.Write([]byte{0, 0, 0, 0}) // version/flags
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], uint32(len(offsets)))
	p.Write(cnt[:])
	for _, off := range offsets {
		var o [4]byte
		binary.BigEndian.PutUint32(o[:], off)
		p.Write(o[:])
	}
	return makeMP4Box("stco", p.Bytes())
}

func makeCO64(offsets ...uint64) []byte {
	var p bytes.Buffer
	p.Write([]byte{0, 0, 0, 0})
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], uint32(len(offsets)))
	p.Write(cnt[:])
	for _, off := range offsets {
		var o [8]byte
		binary.BigEndian.PutUint64(o[:], off)
		p.Write(o[:])
	}
	return makeMP4Box("co64", p.Bytes())
}

func TestScrubMP4MoovBeforeMdatSTCOAndCO64(t *testing.T) {
	ftyp := makeMP4Box("ftyp", []byte("isom\x00\x00\x02\x00isommp41"))
	freeBox := makeMP4Box("free", []byte("SECRET_FREE_PADDING"))
	udta := makeMP4Box("udta", []byte("SECRET_CAMERA_MODEL_AND_GPS"))
	meta := makeMP4Box("meta", []byte("SECRET_TITLE_AUTHOR"))
	sample1 := []byte("FRAME_ONE_PAYLOAD")
	sample2 := []byte("FRAME_TWO_PAYLOAD")
	mdatPayload := append(append([]byte{}, sample1...), sample2...)
	mdat := makeMP4Box("mdat", mdatPayload)

	// Build a placeholder moov first to compute exact original mdat offset.
	placeholderStbl := makeMP4Box("stbl", append(makeSTCO(0, 0), makeCO64(0, 0)...))
	placeholderMoov := makeMP4Box("moov", append(append(makeMP4Box("trak", makeMP4Box("mdia", makeMP4Box("minf", placeholderStbl))), udta...), meta...))

	origMdatStart := len(ftyp) + len(freeBox) + len(placeholderMoov)
	origSample1Off := uint32(origMdatStart + 8)
	origSample2Off := uint32(origMdatStart + 8 + len(sample1))

	realStbl := makeMP4Box("stbl", append(makeSTCO(origSample1Off, origSample2Off), makeCO64(uint64(origSample1Off), uint64(origSample2Off))...))
	realMoov := makeMP4Box("moov", append(append(makeMP4Box("trak", makeMP4Box("mdia", makeMP4Box("minf", realStbl))), udta...), meta...))

	var dirty bytes.Buffer
	dirty.Write(ftyp)
	dirty.Write(freeBox)
	dirty.Write(realMoov)
	dirty.Write(mdat)

	cleaned, report, err := Scrub(dirty.Bytes())
	if err != nil {
		t.Fatalf("Scrub MP4 failed: %v", err)
	}
	if report.Format != FormatMP4 || len(report.FieldsRemoved) != 3 {
		t.Fatalf("unexpected MP4 report: %+v", report)
	}
	if bytes.Contains(cleaned, []byte("SECRET_")) {
		t.Fatal("scrubbed MP4 still contains metadata")
	}

	// Verify stco and co64 offsets in scrubbed output point directly to sample1 and sample2!
	stcoIdx := bytes.Index(cleaned, []byte("stco"))
	if stcoIdx < 0 {
		t.Fatal("stco missing from scrubbed MP4")
	}
	newOff1 := binary.BigEndian.Uint32(cleaned[stcoIdx+12 : stcoIdx+16])
	newOff2 := binary.BigEndian.Uint32(cleaned[stcoIdx+16 : stcoIdx+20])
	if !bytes.Equal(cleaned[newOff1:int(newOff1)+len(sample1)], sample1) {
		t.Fatalf("patched stco[0]=%d points to %q, want %q", newOff1, cleaned[newOff1:int(newOff1)+len(sample1)], sample1)
	}
	if !bytes.Equal(cleaned[newOff2:int(newOff2)+len(sample2)], sample2) {
		t.Fatalf("patched stco[1]=%d points to %q, want %q", newOff2, cleaned[newOff2:int(newOff2)+len(sample2)], sample2)
	}

	co64Idx := bytes.Index(cleaned, []byte("co64"))
	if co64Idx < 0 {
		t.Fatal("co64 missing from scrubbed MP4")
	}
	newOff64 := binary.BigEndian.Uint64(cleaned[co64Idx+12 : co64Idx+20])
	if newOff64 != uint64(newOff1) {
		t.Fatalf("patched co64[0]=%d, want %d", newOff64, newOff1)
	}
}

func TestScrubMP4MdatBeforeMoov(t *testing.T) {
	ftyp := makeMP4Box("ftyp", []byte("isom\x00\x00\x02\x00isommp41"))
	freeBox := makeMP4Box("free", []byte("TOP_LEVEL_FREE"))
	sample := []byte("AUDIO_MEDIA_SAMPLE")
	mdat := makeMP4Box("mdat", sample)
	origSampleOff := uint32(len(ftyp) + len(freeBox) + 8)
	stbl := makeMP4Box("stbl", makeSTCO(origSampleOff))
	moov := makeMP4Box("moov", append(makeMP4Box("trak", makeMP4Box("mdia", makeMP4Box("minf", stbl))), makeMP4Box("udta", []byte("SECRET_UDTA"))...))

	var dirty bytes.Buffer
	dirty.Write(ftyp)
	dirty.Write(freeBox)
	dirty.Write(mdat)
	dirty.Write(moov)

	cleaned, report, err := Scrub(dirty.Bytes())
	if err != nil {
		t.Fatalf("Scrub MP4 mdat-before-moov failed: %v", err)
	}
	if len(report.FieldsRemoved) != 2 || bytes.Contains(cleaned, []byte("SECRET_UDTA")) {
		t.Fatalf("unexpected report: %+v", report)
	}
	stcoIdx := bytes.Index(cleaned, []byte("stco"))
	newOff := binary.BigEndian.Uint32(cleaned[stcoIdx+12 : stcoIdx+16])
	if !bytes.Equal(cleaned[newOff:int(newOff)+len(sample)], sample) {
		t.Fatalf("patched stco=%d points to %q, want %q", newOff, cleaned[newOff:int(newOff)+len(sample)], sample)
	}
}

func TestScrubMP3(t *testing.T) {
	// Build ID3v2.3 header (10 bytes + 20 bytes payload).
	id3Payload := []byte("TIT2SECRET_SONG_NAME")
	id3v2 := []byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, byte(len(id3Payload))}
	id3v2 = append(id3v2, id3Payload...)

	// Minimal MPEG-1 Layer III frame payload.
	mpegFrames := append([]byte{0xFF, 0xFB, 0x90, 0x64}, bytes.Repeat([]byte{0x55}, 64)...)

	// Build APEv2 tag (32-byte header + 16-byte item + 32-byte footer).
	apeItem := []byte("SECRET_APE_TAG!!")
	apeSize := uint32(len(apeItem) + 32)
	makeAPEHdr := func(flags uint32) []byte {
		b := make([]byte, 32)
		copy(b[0:8], "APETAGEX")
		binary.LittleEndian.PutUint32(b[8:12], 2000)
		binary.LittleEndian.PutUint32(b[12:16], apeSize)
		binary.LittleEndian.PutUint32(b[16:20], 1)
		binary.LittleEndian.PutUint32(b[20:24], flags)
		return b
	}
	apeTag := append(makeAPEHdr(1<<31|1<<29), apeItem...)
	apeTag = append(apeTag, makeAPEHdr(1<<31)...)

	// Build 128-byte ID3v1 trailer.
	id3v1 := make([]byte, 128)
	copy(id3v1[0:3], "TAG")
	copy(id3v1[3:], "SECRET_ID3V1_TITLE")

	var dirty bytes.Buffer
	dirty.Write(id3v2)
	dirty.Write(mpegFrames)
	dirty.Write(apeTag)
	dirty.Write(id3v1)

	cleaned, report, err := Scrub(dirty.Bytes())
	if err != nil {
		t.Fatalf("Scrub MP3 failed: %v", err)
	}
	if report.Format != FormatMP3 || len(report.FieldsRemoved) != 3 {
		t.Fatalf("unexpected MP3 report: %+v", report)
	}
	if !bytes.Equal(cleaned, mpegFrames) {
		t.Fatalf("scrubbed MP3 does not match original MPEG frames (got %d bytes, want %d)", len(cleaned), len(mpegFrames))
	}
}

func TestScrubWAV(t *testing.T) {
	fmtChunk := makeRIFFChunk("fmt ", make([]byte, 16))
	dataPayload := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	dataChunk := makeRIFFChunk("data", dataPayload)
	infoChunk := makeRIFFChunk("LIST", []byte("INFOIART\x0a\x00\x00\x00SECRET_ART"))
	bextChunk := makeRIFFChunk("bext", []byte("SECRET_BROADCAST_DESC"))
	ixmlChunk := makeRIFFChunk("iXML", []byte("<BWFXML>SECRET_IXML</BWFXML>"))
	id3Chunk := makeRIFFChunk("id3 ", []byte("ID3_SECRET_TAG"))
	pmxChunk := makeRIFFChunk("_PMX", []byte("<x:xmpmeta>SECRET_PMX</x:xmpmeta>"))
	cartChunk := makeRIFFChunk("cart", []byte("SECRET_CART_RADIO"))

	dirty := wrapRIFF("WAVE", fmtChunk, infoChunk, bextChunk, ixmlChunk, id3Chunk, pmxChunk, cartChunk, dataChunk)
	cleaned, report, err := Scrub(dirty)
	if err != nil {
		t.Fatalf("Scrub WAV failed: %v", err)
	}
	if report.Format != FormatWAV || len(report.FieldsRemoved) != 6 {
		t.Fatalf("unexpected WAV report: %+v", report)
	}
	if bytes.Contains(cleaned, []byte("SECRET_")) {
		t.Fatal("scrubbed WAV still contains metadata")
	}
	if !bytes.Contains(cleaned, dataPayload) {
		t.Fatal("scrubbed WAV lost audio data chunk")
	}
	gotRiffSize := int(binary.LittleEndian.Uint32(cleaned[4:8]))
	if gotRiffSize != len(cleaned)-8 {
		t.Fatalf("WAV RIFF size = %d, want %d", gotRiffSize, len(cleaned)-8)
	}
}

func buildValidTestPDF() []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n")

	xmp := `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta><dc:creator>SECRET_XMP_AUTHOR</dc:creator></x:xmpmeta><?xpacket end="w"?>`

	objs := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R /Metadata 4 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n",
		"3 0 obj\n<< /Title (Secret Report (2026)) /Author (Jane Secret) /Subject <534543524554> /Creator (SecretApp) /Producer (SecretPDF) /CreationDate (D:20260101000000Z) >>\nendobj\n",
		fmt.Sprintf("4 0 obj\n<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(xmp), xmp),
	}

	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = buf.Len()
		buf.WriteString(o)
	}

	xrefStart := buf.Len()
	buf.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1))
	for _, off := range offsets {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	buf.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xrefStart))
	return buf.Bytes()
}

func TestScrubPDFPreservesXrefOffsets(t *testing.T) {
	dirty := buildValidTestPDF()

	cleaned, report, err := Scrub(dirty)
	if err != nil {
		t.Fatalf("Scrub PDF failed: %v", err)
	}
	if report.Format != FormatPDF {
		t.Fatalf("report.Format = %q, want pdf", report.Format)
	}
	if report.MetadataBytesCleared <= 0 || len(report.FieldsRemoved) < 6 {
		t.Fatalf("expected PDF fields cleared, got %+v", report)
	}
	for _, secret := range []string{"Secret Report", "Jane Secret", "534543524554", "SecretApp", "SecretPDF", "SECRET_XMP_AUTHOR"} {
		if bytes.Contains(cleaned, []byte(secret)) {
			t.Errorf("scrubbed PDF still contains %q", secret)
		}
	}

	// Verify startxref and every xref object offset remains 100% exact!
	text := string(cleaned)
	sxIdx := strings.LastIndex(text, "startxref\n")
	if sxIdx < 0 {
		t.Fatal("startxref missing")
	}
	rest := strings.TrimSpace(text[sxIdx+len("startxref\n"):])
	xrefOffStr := strings.Fields(rest)[0]
	xrefOff, err := strconv.Atoi(xrefOffStr)
	if err != nil {
		t.Fatalf("parse startxref %q: %v", xrefOffStr, err)
	}
	if !bytes.HasPrefix(cleaned[xrefOff:], []byte("xref\n")) {
		t.Fatalf("startxref offset %d does not point to xref", xrefOff)
	}
	lines := strings.Split(string(cleaned[xrefOff:]), "\n")
	for objNum := 1; objNum <= 4; objNum++ {
		entry := lines[2+objNum] // 0=xref, 1=0 5, 2=obj0, 3=obj1...
		off, err := strconv.Atoi(strings.Fields(entry)[0])
		if err != nil {
			t.Fatalf("parse xref entry %q: %v", entry, err)
		}
		wantHdr := fmt.Sprintf("%d 0 obj", objNum)
		if !bytes.HasPrefix(cleaned[off:], []byte(wantHdr)) {
			t.Fatalf("xref object %d offset %d points to %q, want prefix %q", objNum, off, string(cleaned[off:min(len(cleaned), off+12)]), wantHdr)
		}
	}
}

func TestScrubUnsupportedFormat(t *testing.T) {
	_, _, err := Scrub([]byte("plain text file with no magic"))
	if err != ErrUnsupportedFormat {
		t.Fatalf("got err %v, want ErrUnsupportedFormat", err)
	}
}

func TestScrubMP4LargesizeWraparound(t *testing.T) {
	ftyp := makeMP4Box("ftyp", []byte("isom\x00\x00\x02\x00isommp41"))

	for _, largeSize := range []uint64{0xFFFFFFFFFFFFFFF0, 0xFFFFFFFFFFFFFFFF, 0x8000000000000000} {
		var badBox [16]byte
		binary.BigEndian.PutUint32(badBox[0:4], 1) // largesize sentinel
		copy(badBox[4:8], "mdat")
		binary.BigEndian.PutUint64(badBox[8:16], largeSize)

		crafted := append(append([]byte{}, ftyp...), badBox[:]...)
		_, _, err := Scrub(crafted)
		if !errors.Is(err, ErrMalformedFile) {
			t.Fatalf("largesize 0x%x: got err %v, want ErrMalformedFile", largeSize, err)
		}
	}
}

func TestScrubMP4UUIDTimestampsAndFragmentedTFRA(t *testing.T) {
	ftyp := makeMP4Box("ftyp", []byte("isom\x00\x00\x02\x00isommp41"))
	topUUID := makeMP4Box("uuid", []byte("SECRET_ADOBE_XMP_UUID"))

	// mvhd v0: version(1)+flags(3) + creation(4) + mod(4) + timescale(4) + duration(4)
	mvhdPayload := make([]byte, 20)
	binary.BigEndian.PutUint32(mvhdPayload[4:8], 0xDEADBEEF)
	binary.BigEndian.PutUint32(mvhdPayload[8:12], 0xCAFEBABE)
	binary.BigEndian.PutUint32(mvhdPayload[12:16], 1000)  // timescale
	binary.BigEndian.PutUint32(mvhdPayload[16:20], 45000) // duration
	mvhd := makeMP4Box("mvhd", mvhdPayload)

	// tkhd v1: version=1(1)+flags(3) + creation(8) + mod(8) + trackID(4) + reserved(4) + duration(8)
	tkhdPayload := make([]byte, 36)
	tkhdPayload[0] = 1
	binary.BigEndian.PutUint64(tkhdPayload[4:12], 0x1122334455667788)
	binary.BigEndian.PutUint64(tkhdPayload[12:20], 0x8877665544332211)
	binary.BigEndian.PutUint32(tkhdPayload[20:24], 1)     // trackID
	binary.BigEndian.PutUint64(tkhdPayload[28:36], 45000) // duration
	tkhd := makeMP4Box("tkhd", tkhdPayload)

	// mdhd v0
	mdhdPayload := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhdPayload[4:8], 0x12345678)
	binary.BigEndian.PutUint32(mdhdPayload[8:12], 0x9ABCDEF0)
	binary.BigEndian.PutUint32(mdhdPayload[12:16], 48000) // timescale
	binary.BigEndian.PutUint32(mdhdPayload[16:20], 96000) // duration
	mdhd := makeMP4Box("mdhd", mdhdPayload)

	moovUUID := makeMP4Box("uuid", []byte("SECRET_MOOV_UUID"))
	trak := makeMP4Box("trak", append(tkhd, makeMP4Box("mdia", mdhd)...))
	moov := makeMP4Box("moov", append(append(mvhd, trak...), moovUUID...))

	moof := makeMP4Box("moof", []byte("FRAGMENT_HEADER_DATA"))
	origMoofOff := uint64(len(ftyp) + len(topUUID) + len(moov))

	// tfra v1 (64-bit time & moof_offset), 1 entry, 1-byte traf/trun/sample numbers.
	var tfraPayload bytes.Buffer
	tfraPayload.Write([]byte{1, 0, 0, 0}) // version=1, flags=0
	tfraPayload.Write([]byte{0, 0, 0, 1}) // track_ID=1
	tfraPayload.Write([]byte{0, 0, 0, 0}) // length_size_* = 0 => 1 byte each
	tfraPayload.Write([]byte{0, 0, 0, 1}) // number_of_entry=1
	var u64 [8]byte
	binary.BigEndian.PutUint64(u64[:], 1000) // time
	tfraPayload.Write(u64[:])
	binary.BigEndian.PutUint64(u64[:], origMoofOff) // moof_offset
	tfraPayload.Write(u64[:])
	tfraPayload.Write([]byte{1, 1, 1}) // traf, trun, sample numbers
	mfra := makeMP4Box("mfra", makeMP4Box("tfra", tfraPayload.Bytes()))

	var dirty bytes.Buffer
	dirty.Write(ftyp)
	dirty.Write(topUUID)
	dirty.Write(moov)
	dirty.Write(moof)
	dirty.Write(mfra)

	cleaned, report, err := Scrub(dirty.Bytes())
	if err != nil {
		t.Fatalf("Scrub fragmented MP4 failed: %v", err)
	}
	if bytes.Contains(cleaned, []byte("SECRET_")) {
		t.Fatal("scrubbed MP4 still contains uuid metadata")
	}
	if len(report.FieldsRemoved) < 5 {
		t.Fatalf("expected uuid + timestamp fields removed, got %+v", report.FieldsRemoved)
	}

	// Verify mvhd timestamps zeroed while timescale/duration preserved.
	mvhdIdx := bytes.Index(cleaned, []byte("mvhd"))
	if mvhdIdx < 0 {
		t.Fatal("mvhd missing")
	}
	p := cleaned[mvhdIdx+4 : mvhdIdx+24]
	if binary.BigEndian.Uint32(p[4:8]) != 0 || binary.BigEndian.Uint32(p[8:12]) != 0 {
		t.Fatal("mvhd timestamps were not zeroed")
	}
	if binary.BigEndian.Uint32(p[12:16]) != 1000 || binary.BigEndian.Uint32(p[16:20]) != 45000 {
		t.Fatal("mvhd timescale/duration corrupted")
	}

	// Verify tfra moof_offset was remapped to the new moof box offset!
	tfraIdx := bytes.Index(cleaned, []byte("tfra"))
	if tfraIdx < 0 {
		t.Fatal("tfra missing")
	}
	// tfra box: type(4) + FullBox(4) + trackID(4) + sizeFields(4) + count(4) + time(8) -> moof_offset at +28..+36
	newMoofOff := binary.BigEndian.Uint64(cleaned[tfraIdx+28 : tfraIdx+36])
	if !bytes.Equal(cleaned[newMoofOff+4:newMoofOff+8], []byte("moof")) {
		t.Fatalf("remapped tfra moof_offset %d does not point to moof box", newMoofOff)
	}
}

func TestScrubPDFPreservesOutlineBookmarkTitle(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n")

	xmp := `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta><dc:creator>SECRET_XMP_CREATOR</dc:creator></x:xmpmeta><?xpacket end="w"?>`
	objs := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R /Outlines 5 0 R /Metadata 4 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n",
		"3 0 obj\n<< /Title (Secret Internal Draft) /Author (Jane Secret) /Producer (InternalPDF) >>\nendobj\n",
		fmt.Sprintf("4 0 obj\n<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(xmp), xmp),
		"5 0 obj\n<< /Type /Outlines /First 6 0 R /Last 6 0 R /Count 1 >>\nendobj\n",
		"6 0 obj\n<< /Title (Chapter 1: Public Outline) /Parent 5 0 R /Subject (Public Bookmark Note) >>\nendobj\n",
	}

	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = buf.Len()
		buf.WriteString(o)
	}
	xrefStart := buf.Len()
	buf.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1))
	for _, off := range offsets {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", off))
	}
	buf.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R /Info 3 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xrefStart))

	cleaned, report, err := Scrub(buf.Bytes())
	if err != nil {
		t.Fatalf("Scrub PDF failed: %v", err)
	}
	for _, secret := range []string{"Secret Internal Draft", "Jane Secret", "InternalPDF", "SECRET_XMP_CREATOR"} {
		if bytes.Contains(cleaned, []byte(secret)) {
			t.Errorf("scrubbed PDF still contains /Info or XMP secret %q", secret)
		}
	}
	if !bytes.Contains(cleaned, []byte("/Title (Chapter 1: Public Outline)")) {
		t.Fatal("outline bookmark /Title outside /Info was mistakenly scrubbed")
	}
	if !bytes.Contains(cleaned, []byte("/Subject (Public Bookmark Note)")) {
		t.Fatal("annotation/bookmark /Subject outside /Info was mistakenly scrubbed")
	}
	if len(report.FieldsRemoved) < 4 {
		t.Fatalf("unexpected report: %+v", report)
	}

	// Verify /ObjStm note is emitted when compressed object streams are present.
	objStmPDF := []byte("%PDF-1.5\n1 0 obj\n<< /Type /ObjStm /N 1 /First 5 /Length 4 >>\nstream\n1234\nendstream\nendobj\ntrailer << /Info 9 0 R >>\n%%EOF\n")
	_, noteRep, err := Scrub(objStmPDF)
	if err != nil {
		t.Fatalf("Scrub ObjStm PDF: %v", err)
	}
	if len(noteRep.Notes) == 0 {
		t.Fatal("expected compressed /ObjStm limitation note in report")
	}
}

func FuzzScrub(f *testing.F) {
	// Seed valid inputs across all supported formats plus malformed edge cases.
	var jpgBuf bytes.Buffer
	_ = jpeg.Encode(&jpgBuf, makeTestImage(8, 8), &jpeg.Options{Quality: 70})
	f.Add(jpgBuf.Bytes())

	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, makeTestImage(8, 8))
	f.Add(pngBuf.Bytes())

	f.Add(wrapRIFF("WEBP", makeRIFFChunk("VP8X", make([]byte, 10)), makeRIFFChunk("EXIF", []byte("x"))))
	f.Add(wrapRIFF("WAVE", makeRIFFChunk("fmt ", make([]byte, 16)), makeRIFFChunk("data", []byte{1, 2, 3, 4})))
	f.Add(buildValidTestPDF())
	f.Add([]byte("ID3\x03\x00\x00\x00\x00\x00\x04test\xFF\xFB\x90\x64"))

	// Seed crafted MP4 largesize wraparound.
	ftyp := makeMP4Box("ftyp", []byte("isom\x00\x00\x02\x00isommp41"))
	bad := []byte{0, 0, 0, 1, 'm', 'd', 'a', 't', 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xF0}
	f.Add(append(ftyp, bad...))

	f.Fuzz(func(t *testing.T, data []byte) {
		// Must never panic on any arbitrary byte sequence.
		_, _, _ = Scrub(data)
	})
}
