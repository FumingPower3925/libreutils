package metadatascrubber

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"image/gif"
	"strings"
	"testing"
)

func mustHaveEntry(t *testing.T, entries []MetadataEntry, category, tagSubstr, valSubstr string) {
	t.Helper()
	for _, e := range entries {
		if (category == "" || e.Category == category) &&
			(tagSubstr == "" || strings.Contains(e.Tag, tagSubstr)) &&
			(valSubstr == "" || strings.Contains(e.Value, valSubstr)) {
			return
		}
	}
	t.Errorf("missing entry matching (cat=%q, tag~%q, val~%q) in %+v", category, tagSubstr, valSubstr, entries)
}

// buildRichEXIF builds a complete TIFF/EXIF structure with IFD0 (Make, Model,
// Software, Artist, Copyright, Orientation), ExifIFD (DateTimeOriginal,
// LensModel, BodySerialNumber, UserComment), and GPSIFD (37.774929 N,
// 122.419416 W, altitude 15.5 m).
func buildRichEXIF(order binary.ByteOrder, orientation int) []byte {
	var body bytes.Buffer
	var out bytes.Buffer
	if order == littleEndian {
		out.WriteString("II")
	} else {
		out.WriteString("MM")
	}
	put16 := func(buf *bytes.Buffer, v uint16) { _ = binary.Write(buf, order, v) }
	put32 := func(buf *bytes.Buffer, v uint32) { _ = binary.Write(buf, order, v) }
	put16(&out, 42)
	put32(&out, 8)

	type tagSpec struct {
		tag   uint16
		typ   uint16
		count uint32
		val   []byte
	}
	makeASCII := func(tag uint16, s string) tagSpec {
		b := append([]byte(s), 0)
		return tagSpec{tag: tag, typ: 2, count: uint32(len(b)), val: b}
	}
	writeIFD := func(specs []tagSpec, baseOff int) ([]byte, []byte) {
		ifdLen := 2 + 12*len(specs) + 4
		extBase := baseOff + ifdLen
		var ifd bytes.Buffer
		var ext bytes.Buffer
		put16(&ifd, uint16(len(specs)))
		for _, sp := range specs {
			put16(&ifd, sp.tag)
			put16(&ifd, sp.typ)
			put32(&ifd, sp.count)
			if len(sp.val) <= 4 {
				var inline [4]byte
				copy(inline[:], sp.val)
				ifd.Write(inline[:])
			} else {
				off := extBase + ext.Len()
				put32(&ifd, uint32(off))
				ext.Write(sp.val)
				if ext.Len()%2 == 1 {
					ext.WriteByte(0)
				}
			}
		}
		put32(&ifd, 0)
		return ifd.Bytes(), ext.Bytes()
	}

	// Build IFD0 entries (offsets for ExifIFD and GPSIFD patched after).
	ifd0Specs := []tagSpec{
		makeASCII(0x010F, "Leica Camera AG"),
		makeASCII(0x0110, "M11 Monochrom"),
		makeASCII(0x0131, "Darktable 4.8"),
		makeASCII(0x0132, "2026:05:14 09:30:00"),
		makeASCII(0x013B, "Alice Photographer"),
		makeASCII(0x8298, "Copyright 2026 Alice"),
	}
	if orientation != 0 {
		var o [4]byte
		order.PutUint16(o[:2], uint16(orientation))
		ifd0Specs = append(ifd0Specs, tagSpec{tag: exifOrientationTag, typ: exifTypeShort, count: 1, val: o[:2]})
	}
	ifd0Specs = append(ifd0Specs,
		tagSpec{tag: 0x8769, typ: 4, count: 1, val: make([]byte, 4)}, // ExifIFD placeholder
		tagSpec{tag: 0x8825, typ: 4, count: 1, val: make([]byte, 4)}, // GPSIFD placeholder
	)

	ifd0Bytes, ifd0Ext := writeIFD(ifd0Specs, 8)
	exifIFDOff := 8 + len(ifd0Bytes) + len(ifd0Ext)

	userComment := append([]byte("ASCII\x00\x00\x00"), []byte("Secret rooftop shot")...)
	exifSpecs := []tagSpec{
		makeASCII(0x9003, "2026:05:14 09:29:55"),
		{tag: 0x9286, typ: 7, count: uint32(len(userComment)), val: userComment},
		makeASCII(0xA431, "SN-99887766"),
		makeASCII(0xA434, "Summilux-M 50mm f/1.4"),
	}
	exifBytes, exifExt := writeIFD(exifSpecs, exifIFDOff)
	gpsIFDOff := exifIFDOff + len(exifBytes) + len(exifExt)

	encodeRationals := func(pairs [][2]uint32) []byte {
		var b bytes.Buffer
		for _, p := range pairs {
			put32(&b, p[0])
			put32(&b, p[1])
		}
		return b.Bytes()
	}
	// 37° 46' 29.7444" N = 37.774929° N; 122° 25' 9.8976" W = 122.419416° W
	latRat := encodeRationals([][2]uint32{{37, 1}, {46, 1}, {297444, 10000}})
	lonRat := encodeRationals([][2]uint32{{122, 1}, {25, 1}, {98976, 10000}})
	altRat := encodeRationals([][2]uint32{{155, 10}})
	gpsSpecs := []tagSpec{
		makeASCII(0x0001, "N"),
		{tag: 0x0002, typ: 5, count: 3, val: latRat},
		makeASCII(0x0003, "W"),
		{tag: 0x0004, typ: 5, count: 3, val: lonRat},
		{tag: 0x0005, typ: 1, count: 1, val: []byte{0}},
		{tag: 0x0006, typ: 5, count: 1, val: altRat},
	}
	gpsBytes, gpsExt := writeIFD(gpsSpecs, gpsIFDOff)

	// Patch ExifIFD and GPSIFD offsets inside ifd0Bytes.
	n0 := len(ifd0Specs)
	order.PutUint32(ifd0Bytes[2+12*(n0-2)+8:], uint32(exifIFDOff))
	order.PutUint32(ifd0Bytes[2+12*(n0-1)+8:], uint32(gpsIFDOff))

	body.Write(ifd0Bytes)
	body.Write(ifd0Ext)
	body.Write(exifBytes)
	body.Write(exifExt)
	body.Write(gpsBytes)
	body.Write(gpsExt)
	out.Write(body.Bytes())
	return out.Bytes()
}

func TestExactEXIFAndIPTCInspection(t *testing.T) {
	// Build a Photoshop APP13 IPTC block with By-line and City.
	var iim bytes.Buffer
	writeIIM := func(ds byte, s string) {
		iim.Write([]byte{0x1C, 0x02, ds, byte(len(s) >> 8), byte(len(s))})
		iim.WriteString(s)
	}
	writeIIM(80, "Jane Reporter")
	writeIIM(90, "San Francisco")
	writeIIM(101, "United States")
	var app13 bytes.Buffer
	app13.WriteString("Photoshop 3.0\x008BIM\x04\x04\x00\x00")
	_ = binary.Write(&app13, bigEndian, uint32(iim.Len()))
	app13.Write(iim.Bytes())

	in := wrapJPEG(
		jpegSegmentBytes(jpegAPP1, append([]byte(exifHeader), buildRichEXIF(littleEndian, 6)...)),
		jpegSegmentBytes(jpegAPP13, app13.Bytes()),
		jpegSegmentBytes(jpegCOM, []byte("Shot on secret assignment")),
	)
	out, rep := mustScrub(t, in)
	mustNotLeak(t, out, "Leica", "Alice", "Jane Reporter", "San Francisco", "SN-99887766", "rooftop")

	mustHaveEntry(t, rep.Entries, "GPS", "GPS Coordinates", "37.774929° N, 122.419416° W")
	mustHaveEntry(t, rep.Entries, "GPS", "GPS Altitude", "15.5 m above sea level")
	mustHaveEntry(t, rep.Entries, "Camera", "Make", "Leica Camera AG")
	mustHaveEntry(t, rep.Entries, "Camera", "Model", "M11 Monochrom")
	mustHaveEntry(t, rep.Entries, "Camera", "LensModel", "Summilux-M 50mm f/1.4")
	mustHaveEntry(t, rep.Entries, "Camera", "BodySerialNumber", "SN-99887766")
	mustHaveEntry(t, rep.Entries, "Dates", "DateTimeOriginal", "2026:05:14 09:29:55")
	mustHaveEntry(t, rep.Entries, "Author", "Artist", "Alice Photographer")
	mustHaveEntry(t, rep.Entries, "Comment", "UserComment", "Secret rooftop shot")
	mustHaveEntry(t, rep.Entries, "Author", "IPTC By-line", "Jane Reporter")
	mustHaveEntry(t, rep.Entries, "GPS", "IPTC City", "San Francisco")
	mustHaveEntry(t, rep.Entries, "Comment", "JPEG Comment", "Shot on secret assignment")
	mustHaveEntry(t, rep.KeptEntries, "Camera", "Orientation", "6 (Rotate 90° CW)")
}

// --- GIF tests ----------------------------------------------------------------

func buildSampleGIF(withMeta bool) []byte {
	var b bytes.Buffer
	b.WriteString("GIF89a")
	// 1x1 logical screen with 2-color GCT.
	b.Write([]byte{1, 0, 1, 0, 0x80, 0, 0})
	b.Write([]byte{0xFF, 0x00, 0x00, 0x00, 0x00, 0xFF}) // 2 RGB colors
	// NETSCAPE2.0 animation loop extension (must be preserved!).
	b.Write([]byte{0x21, 0xFF, 11})
	b.WriteString("NETSCAPE2.0")
	b.Write([]byte{3, 1, 0, 0, 0})
	if withMeta {
		// Comment extension.
		comment := "Created by SecretAuthor on 2026-05-01"
		b.Write([]byte{0x21, 0xFE, byte(len(comment))})
		b.WriteString(comment)
		b.WriteByte(0)
		// XMP Application Extension with standard 258-byte magic trailer.
		b.Write([]byte{0x21, 0xFF, 11})
		b.WriteString("XMP DataXMP")
		b.WriteString(sampleXMP)
		b.WriteByte(0x01)
		for k := 1; k <= 255; k++ {
			b.WriteByte(byte(256 - k))
		}
		b.Write([]byte{0x00, 0x00})
	}
	// Graphic Control Extension.
	b.Write([]byte{0x21, 0xF9, 4, 0, 10, 0, 0, 0})
	// 1x1 Image Descriptor + LZW data.
	b.Write([]byte{0x2C, 0, 0, 0, 0, 1, 0, 1, 0, 0})
	b.Write([]byte{2, 2, 0x4C, 0x01, 0})
	b.WriteByte(0x3B) // Trailer
	return b.Bytes()
}

func TestScrubGIF(t *testing.T) {
	in := buildSampleGIF(true)
	if DetectFormat(in) != FormatGIF {
		t.Fatalf("DetectFormat(GIF) = %q", DetectFormat(in))
	}
	out, rep := mustScrub(t, in)
	if !rep.Complete {
		t.Fatalf("warnings: %v", rep.Warnings)
	}
	mustNotLeak(t, out, "SecretAuthor", "Secret Author", "XMP DataXMP")
	if !bytes.Contains(out, []byte("NETSCAPE2.0")) {
		t.Fatal("NETSCAPE2.0 animation loop was stripped")
	}
	mustHaveEntry(t, rep.Entries, "Comment", "GIF Comment", "Created by SecretAuthor")
	mustHaveEntry(t, rep.Entries, "Author", "dc:creator", "Secret Author")
	mustHaveEntry(t, rep.KeptEntries, "Container", "NETSCAPE2.0", "Looping animation")

	// Output must decode cleanly with Go's standard image/gif decoder.
	decoded, err := gif.DecodeAll(bytes.NewReader(out))
	if err != nil || len(decoded.Image) != 1 {
		t.Fatalf("gif.DecodeAll failed on scrubbed GIF: %v", err)
	}
}

// --- SVG tests ----------------------------------------------------------------

func TestScrubSVG(t *testing.T) {
	in := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!-- Exported by SecretDesigner from /Users/alice/private/logo.svg -->
<svg xmlns="http://www.w3.org/2000/svg"
     xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape"
     xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"
     viewBox="0 0 100 100"
     inkscape:version="1.3.2 (secret-build)"
     sodipodi:docname="/home/alice/secret-project.svg">
  <title>Confidential Architecture Diagram</title>
  <desc>Internal company diagram v4</desc>
  <metadata><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:dc="http://purl.org/dc/elements/1.1/"><rdf:Description dc:creator="Alice Designer"/></rdf:RDF></metadata>
  <sodipodi:namedview id="namedview1" pagecolor="#ffffff"/>
  <rect x="10" y="10" width="80" height="80" fill="#c83c18" inkscape:export-filename="/tmp/secret.png"/>
</svg>`)

	if DetectFormat(in) != FormatSVG {
		t.Fatalf("DetectFormat(SVG) = %q", DetectFormat(in))
	}
	out, rep := mustScrub(t, in)
	if !rep.Complete {
		t.Fatalf("warnings: %v", rep.Warnings)
	}
	mustNotLeak(t, out, "SecretDesigner", "/Users/alice", "secret-project.svg", "Alice Designer", "Confidential Architecture", "namedview1", "/tmp/secret.png", "1.3.2")
	if !bytes.Contains(out, []byte(`viewBox="0 0 100 100"`)) || !bytes.Contains(out, []byte(`fill="#c83c18"`)) {
		t.Fatalf("SVG rendering elements were damaged:\n%s", out)
	}
	mustHaveEntry(t, rep.Entries, "Comment", "XML Comment", "SecretDesigner")
	mustHaveEntry(t, rep.Entries, "Document", "SVG <title>", "Confidential Architecture Diagram")
	mustHaveEntry(t, rep.Entries, "Comment", "SVG <desc>", "Internal company diagram v4")
	mustHaveEntry(t, rep.Entries, "Author", "dc:creator", "Alice Designer")
	mustHaveEntry(t, rep.Entries, "Document", "sodipodi:docname", "/home/alice/secret-project.svg")
	mustHaveEntry(t, rep.Entries, "Software", "inkscape:export-filename", "/tmp/secret.png")
}

// --- TIFF tests ---------------------------------------------------------------

func buildSampleTIFF(order binary.ByteOrder) []byte {
	// Minimal 2x2 grayscale uncompressed TIFF with image strip + ICC + Orientation + EXIF/GPS/Software/Artist.
	pixels := []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
	icc := []byte("FAKE-ICC-PROFILE-KEEP-ME")
	software := []byte("SecretEditor 9.0\x00")
	artist := []byte("Bob Photographer\x00")
	xmp := []byte(sampleXMP)

	const numEntries = 10
	ifdEnd := 8 + 2 + 12*numEntries + 4
	pixOff := ifdEnd
	iccOff := pixOff + len(pixels)
	softOff := iccOff + len(icc)
	artOff := softOff + len(software)
	if artOff%2 == 1 {
		artOff++
	}
	xmpOff := artOff + len(artist)
	if xmpOff%2 == 1 {
		xmpOff++
	}

	var b bytes.Buffer
	if order == littleEndian {
		b.WriteString("II")
	} else {
		b.WriteString("MM")
	}
	put16 := func(v uint16) { _ = binary.Write(&b, order, v) }
	put32 := func(v uint32) { _ = binary.Write(&b, order, v) }
	putEntry := func(tag, typ uint16, cnt uint32, val uint32) {
		put16(tag)
		put16(typ)
		put32(cnt)
		if typ == 3 && cnt == 1 {
			put16(uint16(val))
			put16(0)
		} else {
			put32(val)
		}
	}

	put16(42)
	put32(8)
	put16(numEntries)
	putEntry(0x0100, 3, 1, 2) // ImageWidth
	putEntry(0x0101, 3, 1, 2) // ImageLength
	putEntry(0x0103, 3, 1, 1) // uncompressed TIFF
	putEntry(0x0111, 4, 1, uint32(pixOff))
	putEntry(0x0112, 3, 1, 6) // Orientation = 6 (preserved!)
	putEntry(0x0117, 4, 1, uint32(len(pixels)))
	putEntry(0x0131, 2, uint32(len(software)), uint32(softOff))
	putEntry(0x013B, 2, uint32(len(artist)), uint32(artOff))
	putEntry(0x02BC, 1, uint32(len(xmp)), uint32(xmpOff))
	putEntry(0x8773, 7, uint32(len(icc)), uint32(iccOff))
	put32(0)

	b.Write(pixels)
	b.Write(icc)
	b.Write(software)
	for b.Len() < artOff {
		b.WriteByte(0)
	}
	b.Write(artist)
	for b.Len() < xmpOff {
		b.WriteByte(0)
	}
	b.Write(xmp)
	return b.Bytes()
}

func TestScrubTIFF(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order binary.ByteOrder
	}{
		{"little-endian", littleEndian},
		{"big-endian", bigEndian},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := buildSampleTIFF(tc.order)
			if DetectFormat(in) != FormatTIFF {
				t.Fatalf("DetectFormat = %q", DetectFormat(in))
			}
			out, rep := mustScrub(t, in)
			if len(out) != len(in) {
				t.Fatalf("TIFF scrubbed size %d != %d", len(out), len(in))
			}
			mustNotLeak(t, out, "SecretEditor", "Bob Photographer", "Secret Author")
			if !bytes.Contains(out, []byte("FAKE-ICC-PROFILE-KEEP-ME")) {
				t.Fatal("ICC profile was damaged")
			}
			if exifOrientation(out) != 6 {
				t.Fatalf("Orientation = %d, want 6", exifOrientation(out))
			}
			mustHaveEntry(t, rep.Entries, "Software", "Software", "SecretEditor 9.0")
			mustHaveEntry(t, rep.Entries, "Author", "Artist", "Bob Photographer")
			mustHaveEntry(t, rep.Entries, "Author", "dc:creator", "Secret Author")
			mustHaveEntry(t, rep.KeptEntries, "Camera", "Orientation", "6 (Rotate 90° CW)")
			mustHaveEntry(t, rep.KeptEntries, "Color", "ICC Profile", "Embedded colour profile")
		})
	}
}

// --- HEIC / AVIF tests --------------------------------------------------------

func fullBox(kind string, version byte, flags uint32, body []byte) []byte {
	var b bytes.Buffer
	b.WriteByte(version)
	b.Write([]byte{byte(flags >> 16), byte(flags >> 8), byte(flags)})
	b.Write(body)
	return isoBox(kind, b.Bytes())
}

// buildSampleHEIF builds a valid HEIC or AVIF container with an image item
// (item 1, in mdat), an Exif item (item 2, in mdat via construction_method=0),
// and an XMP item (item 3, in idat via construction_method=1 or in mdat).
func buildSampleHEIF(brand string, xmpInIdat bool) []byte {
	ftyp := mp4FileType(brand, "mif1", brand)

	imgPayload := []byte("CODED-HEVC-OR-AV1-IMAGE-BYTES-MUST-STAY-100%-INTACT")
	exifBody := append([]byte{0, 0, 0, 6}, append([]byte(exifHeader), buildRichEXIF(bigEndian, 1)...)...)
	xmpBody := []byte(sampleXMP)

	infeImg := fullBox("infe", 2, 0, []byte{0, 1, 0, 0, 'h', 'v', 'c', '1', 0})
	infeExif := fullBox("infe", 2, 0, []byte{0, 2, 0, 0, 'E', 'x', 'i', 'f', 0})
	infeXmp := fullBox("infe", 2, 0, append([]byte{0, 3, 0, 0, 'm', 'i', 'm', 'e', 0}, []byte("application/rdf+xml\x00")...))
	var iinfBody bytes.Buffer
	_ = binary.Write(&iinfBody, bigEndian, uint16(3))
	iinfBody.Write(infeImg)
	iinfBody.Write(infeExif)
	iinfBody.Write(infeXmp)
	iinf := fullBox("iinf", 0, 0, iinfBody.Bytes())

	irot := isoBox("irot", []byte{1}) // 90 deg CCW
	iprp := isoBox("iprp", isoBox("ipco", irot))

	var idat []byte
	if xmpInIdat {
		idat = isoBox("idat", xmpBody)
	}

	// Build iloc v1 with 4-byte offsets and 4-byte lengths (placeholder offsets first).
	buildIloc := func(imgOff, exifOff, xmpOff uint32) []byte {
		var b bytes.Buffer
		b.Write([]byte{0x44, 0x00}) // offSize=4, lenSize=4, baseOffSize=0, idxSize=0
		_ = binary.Write(&b, bigEndian, uint16(3))
		writeItem := func(id uint16, method uint8, off, length uint32) {
			_ = binary.Write(&b, bigEndian, id)
			b.Write([]byte{0, method})
			_ = binary.Write(&b, bigEndian, uint16(0)) // data_ref_index
			_ = binary.Write(&b, bigEndian, uint16(1)) // extent_count
			_ = binary.Write(&b, bigEndian, off)
			_ = binary.Write(&b, bigEndian, length)
		}
		writeItem(1, 0, imgOff, uint32(len(imgPayload)))
		writeItem(2, 0, exifOff, uint32(len(exifBody)))
		if xmpInIdat {
			writeItem(3, 1, 0, uint32(len(xmpBody)))
		} else {
			writeItem(3, 0, xmpOff, uint32(len(xmpBody)))
		}
		return fullBox("iloc", 1, 0, b.Bytes())
	}

	// Compute exact offsets using a dry-run meta box.
	dummyMeta := fullBox("meta", 0, 0, bytes.Join([][]byte{iinf, buildIloc(0, 0, 0), iprp, idat}, nil))
	mdatBodyStart := uint32(len(ftyp) + len(dummyMeta) + 8)
	imgOff := mdatBodyStart
	exifOff := imgOff + uint32(len(imgPayload))
	xmpOff := exifOff + uint32(len(exifBody))

	meta := fullBox("meta", 0, 0, bytes.Join([][]byte{iinf, buildIloc(imgOff, exifOff, xmpOff), iprp, idat}, nil))
	var mdatBody bytes.Buffer
	mdatBody.Write(imgPayload)
	mdatBody.Write(exifBody)
	if !xmpInIdat {
		mdatBody.Write(xmpBody)
	}
	mdat := isoBox("mdat", mdatBody.Bytes())
	return bytes.Join([][]byte{ftyp, meta, mdat}, nil)
}

func TestScrubHEICAndAVIF(t *testing.T) {
	for _, tc := range []struct {
		name      string
		brand     string
		want      Format
		xmpInIdat bool
	}{
		{"heic-mdat", "heic", FormatHEIC, false},
		{"heic-idat-xmp", "heic", FormatHEIC, true},
		{"avif-mdat", "avif", FormatAVIF, false},
		{"avif-idat-xmp", "avif", FormatAVIF, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := buildSampleHEIF(tc.brand, tc.xmpInIdat)
			if DetectFormat(in) != tc.want {
				t.Fatalf("DetectFormat = %q, want %q", DetectFormat(in), tc.want)
			}
			out, rep := mustScrub(t, in)
			if len(out) != len(in) {
				t.Fatalf("HEIF must be scrubbed in place: %d != %d", len(out), len(in))
			}
			if !rep.Complete {
				t.Fatalf("warnings: %v", rep.Warnings)
			}
			mustNotLeak(t, out, "Leica", "Alice", "Secret Author", "SN-99887766")
			if !bytes.Contains(out, []byte("CODED-HEVC-OR-AV1-IMAGE-BYTES-MUST-STAY-100%-INTACT")) {
				t.Fatal("coded image bytes were altered")
			}
			mustHaveEntry(t, rep.Entries, "GPS", "GPS Coordinates", "37.774929° N, 122.419416° W")
			mustHaveEntry(t, rep.Entries, "Camera", "Make", "Leica Camera AG")
			mustHaveEntry(t, rep.Entries, "Author", "dc:creator", "Secret Author")
			mustHaveEntry(t, rep.KeptEntries, "Camera", "Rotation (irot)", "90° CCW preserved")
		})
	}
}

func TestHEIFRefusesUnsupportedConstructionMethod(t *testing.T) {
	ftyp := mp4FileType("heic", "mif1", "heic")
	infeExif := fullBox("infe", 2, 0, []byte{0, 2, 0, 0, 'E', 'x', 'i', 'f', 0})
	var iinfBody bytes.Buffer
	_ = binary.Write(&iinfBody, bigEndian, uint16(1))
	iinfBody.Write(infeExif)
	iinf := fullBox("iinf", 0, 0, iinfBody.Bytes())

	var ilocBody bytes.Buffer
	ilocBody.Write([]byte{0x44, 0x00})
	_ = binary.Write(&ilocBody, bigEndian, uint16(1))
	_ = binary.Write(&ilocBody, bigEndian, uint16(2)) // itemID
	ilocBody.Write([]byte{0, 2})                      // construction_method = 2 (unsupported!)
	_ = binary.Write(&ilocBody, bigEndian, uint16(0)) // data_ref
	_ = binary.Write(&ilocBody, bigEndian, uint16(1)) // ext_count
	_ = binary.Write(&ilocBody, bigEndian, uint32(0))
	_ = binary.Write(&ilocBody, bigEndian, uint32(10))
	iloc := fullBox("iloc", 1, 0, ilocBody.Bytes())

	in := bytes.Join([][]byte{ftyp, fullBox("meta", 0, 0, bytes.Join([][]byte{iinf, iloc}, nil))}, nil)
	if out, _, err := Scrub(in); !errors.Is(err, ErrUnsupportedFormat) || out != nil {
		t.Fatalf("construction_method=2: err = %v, want ErrUnsupportedFormat", err)
	}
}

// --- OOXML & ODF tests --------------------------------------------------------

func buildZIPFixture(t *testing.T, archiveComment string, entries []struct {
	name    string
	method  uint16
	comment string
	body    string
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if archiveComment != "" {
		if err := zw.SetComment(archiveComment); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: e.method, Comment: e.comment}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Helper for OOXML fixtures.
func makeOOXMLSample(t *testing.T, docEntry string) []byte {
	t.Helper()
	return buildZIPFixture(t, "Archive secret comment", []struct {
		name    string
		method  uint16
		comment string
		body    string
	}{
		{"[Content_Types].xml", zip.Deflate, "", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`},
		{"_rels/.rels", zip.Deflate, "", `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="docProps/core.xml"/><Relationship Id="rId2" Target="docProps/thumbnail.jpeg"/></Relationships>`},
		{"docProps/core.xml", zip.Deflate, "", `<?xml version="1.0"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/"><dc:title>Q4 Secret Merger</dc:title><dc:creator>Alice Executive</dc:creator><cp:lastModifiedBy>Bob Lawyer</cp:lastModifiedBy><dcterms:created>2026-04-01T10:00:00Z</dcterms:created></cp:coreProperties>`},
		{"docProps/app.xml", zip.Deflate, "", `<?xml version="1.0"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Microsoft Office Word</Application><Company>Acme Secret Corp</Company><Manager>Carol VP</Manager></Properties>`},
		{"docProps/custom.xml", zip.Deflate, "", `<?xml version="1.0"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/custom-properties"><property name="Classification"><vt:lpwstr>Eyes Only</vt:lpwstr></property></Properties>`},
		{"docProps/thumbnail.jpeg", zip.Store, "", "FAKE-THUMBNAIL-BYTES"},
		{docEntry, zip.Deflate, "Entry secret comment", `<doc>Hello real document body</doc>`},
	})
}

func TestScrubOOXMLFormats(t *testing.T) {
	for _, tc := range []struct {
		docEntry string
		want     Format
	}{
		{"word/document.xml", FormatDOCX},
		{"xl/workbook.xml", FormatXLSX},
		{"ppt/presentation.xml", FormatPPTX},
	} {
		t.Run(string(tc.want), func(t *testing.T) {
			in := makeOOXMLSample(t, tc.docEntry)
			if DetectFormat(in) != tc.want {
				t.Fatalf("DetectFormat = %q, want %q", DetectFormat(in), tc.want)
			}
			out, rep := mustScrub(t, in)
			if !rep.Complete {
				t.Fatalf("warnings: %v", rep.Warnings)
			}
			mustNotLeak(t, out, "Alice Executive", "Bob Lawyer", "Acme Secret Corp", "Carol VP", "Eyes Only", "Q4 Secret Merger", "FAKE-THUMBNAIL-BYTES", "Archive secret comment", "Entry secret comment")
			mustHaveEntry(t, rep.Entries, "Author", "dc:creator", "Alice Executive")
			mustHaveEntry(t, rep.Entries, "Author", "cp:lastModifiedBy", "Bob Lawyer")
			mustHaveEntry(t, rep.Entries, "Document", "dc:title", "Q4 Secret Merger")
			mustHaveEntry(t, rep.Entries, "Software", "Application", "Microsoft Office Word")
			mustHaveEntry(t, rep.Entries, "Author", "Company", "Acme Secret Corp")
			mustHaveEntry(t, rep.Entries, "Document", "Custom: Classification", "Eyes Only")

			zr, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
			if err != nil {
				t.Fatalf("scrubbed output is not valid ZIP: %v", err)
			}
			var foundDoc bool
			for _, f := range zr.File {
				if f.Name == "docProps/thumbnail.jpeg" {
					t.Error("thumbnail was not removed")
				}
				if f.Name == tc.docEntry {
					foundDoc = true
					raw, err := readZIPEntryLimited(f, 1024)
					if err != nil || string(raw) != "<doc>Hello real document body</doc>" {
						t.Fatalf("document body damaged: %q (%v)", raw, err)
					}
				}
			}
			if !foundDoc {
				t.Fatalf("missing %s in scrubbed output", tc.docEntry)
			}
		})
	}
}

func TestScrubODF(t *testing.T) {
	for _, tc := range []struct {
		mime string
		want Format
	}{
		{"application/vnd.oasis.opendocument.text", FormatODT},
		{"application/vnd.oasis.opendocument.spreadsheet", FormatODS},
		{"application/vnd.oasis.opendocument.presentation", FormatODP},
	} {
		t.Run(string(tc.want), func(t *testing.T) {
			in := buildZIPFixture(t, "", []struct {
				name    string
				method  uint16
				comment string
				body    string
			}{
				{"mimetype", zip.Store, "", tc.mime},
				{"meta.xml", zip.Deflate, "", `<?xml version="1.0"?><office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0"><office:meta><dc:title>Secret Memo</dc:title><dc:creator>Dana Author</dc:creator><meta:initial-creator>Eve Starter</meta:initial-creator><meta:generator>LibreOffice/24.8</meta:generator><meta:user-defined meta:name="Project">Apollo</meta:user-defined></office:meta></office:document-meta>`},
				{"Thumbnails/thumbnail.png", zip.Store, "", "FAKE-ODF-THUMB"},
				{"META-INF/manifest.xml", zip.Deflate, "", `<?xml version="1.0"?><manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + tc.mime + `"/><manifest:file-entry manifest:full-path="Thumbnails/thumbnail.png" manifest:media-type="image/png"/></manifest:manifest>`},
				{"content.xml", zip.Deflate, "", `<office:document-content>Visible ODF text</office:document-content>`},
			})

			if DetectFormat(in) != tc.want {
				t.Fatalf("DetectFormat = %q, want %q", DetectFormat(in), tc.want)
			}
			out, rep := mustScrub(t, in)
			mustNotLeak(t, out, "Dana Author", "Eve Starter", "LibreOffice/24.8", "Secret Memo", "Apollo", "FAKE-ODF-THUMB")
			mustHaveEntry(t, rep.Entries, "Author", "dc:creator", "Dana Author")
			mustHaveEntry(t, rep.Entries, "Author", "meta:initial-creator", "Eve Starter")
			mustHaveEntry(t, rep.Entries, "Software", "meta:generator", "LibreOffice/24.8")
			mustHaveEntry(t, rep.Entries, "Document", "Custom: Project", "Apollo")

			zr, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
			if err != nil || len(zr.File) == 0 {
				t.Fatalf("invalid ODF ZIP: %v", err)
			}
			if zr.File[0].Name != "mimetype" || zr.File[0].Method != zip.Store {
				t.Fatalf("ODF spec violated: first entry is %q (method %d), want uncompressed mimetype", zr.File[0].Name, zr.File[0].Method)
			}
		})
	}
}

// --- FLAC tests ---------------------------------------------------------------

func buildSampleFLAC() ([]byte, []byte) {
	var b bytes.Buffer
	b.WriteString("fLaC")
	writeBlock := func(blockType byte, isLast bool, payload []byte) {
		hdr := blockType & 0x7F
		if isLast {
			hdr |= 0x80
		}
		b.Write([]byte{hdr, byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload))})
		b.Write(payload)
	}
	streamInfo := bytes.Repeat([]byte{0x42}, 34)
	seekTable := bytes.Repeat([]byte{0x11}, 18)

	var vc bytes.Buffer
	writeStr := func(s string) {
		_ = binary.Write(&vc, littleEndian, uint32(len(s)))
		vc.WriteString(s)
	}
	writeStr("reference libFLAC 1.4.3")
	tags := []string{"TITLE=Midnight Tape", "ARTIST=Secret Musician", "ALBUM=Private Sessions", "DATE=2026", "ENCODER=SecretDAW"}
	_ = binary.Write(&vc, littleEndian, uint32(len(tags)))
	for _, tag := range tags {
		writeStr(tag)
	}

	var pic bytes.Buffer
	_ = binary.Write(&pic, bigEndian, uint32(3))
	_ = binary.Write(&pic, bigEndian, uint32(len("image/jpeg")))
	pic.WriteString("image/jpeg")
	_ = binary.Write(&pic, bigEndian, uint32(0)) // desc
	pic.Write(make([]byte, 16))                  // dims
	img := bytes.Repeat([]byte{0xAB}, 64)
	_ = binary.Write(&pic, bigEndian, uint32(len(img)))
	pic.Write(img)

	writeBlock(0, false, streamInfo)
	writeBlock(3, false, seekTable)
	writeBlock(4, false, vc.Bytes())
	writeBlock(6, true, pic.Bytes())

	audio := []byte{0xFF, 0xF8, 0x69, 0x18, 0x00, 0xAA, 0xBB, 0xCC, 0xDD}
	b.Write(audio)
	return b.Bytes(), audio
}

func TestScrubFLAC(t *testing.T) {
	in, audio := buildSampleFLAC()
	if DetectFormat(in) != FormatFLAC {
		t.Fatalf("DetectFormat = %q", DetectFormat(in))
	}
	out, rep := mustScrub(t, in)
	if !rep.Complete {
		t.Fatalf("warnings: %v", rep.Warnings)
	}
	mustNotLeak(t, out, "Secret Musician", "Midnight Tape", "libFLAC", "SecretDAW", "image/jpeg")
	if !bytes.HasSuffix(out, audio) {
		t.Fatal("FLAC audio frames were modified")
	}
	blocks, _, err := parseFLACBlocks(out)
	if err != nil || len(blocks) != 2 || blocks[0].blockType != 0 || blocks[1].blockType != 3 || !blocks[1].isLast {
		t.Fatalf("unexpected scrubbed FLAC blocks: %+v (%v)", blocks, err)
	}
	mustHaveEntry(t, rep.Entries, "Software", "Vendor", "reference libFLAC 1.4.3")
	mustHaveEntry(t, rep.Entries, "Author", "ARTIST", "Secret Musician")
	mustHaveEntry(t, rep.Entries, "Audio", "TITLE", "Midnight Tape")
	mustHaveEntry(t, rep.Entries, "Audio", "Cover Art (PICTURE)", "image/jpeg")
	mustHaveEntry(t, rep.KeptEntries, "Audio", "SEEKTABLE", "Seek table preserved")
}

// --- OGG (Opus & Vorbis) tests ------------------------------------------------

func buildVorbisCommentPayload(vendor string, tags []string) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, littleEndian, uint32(len(vendor)))
	b.WriteString(vendor)
	_ = binary.Write(&b, littleEndian, uint32(len(tags)))
	for _, t := range tags {
		_ = binary.Write(&b, littleEndian, uint32(len(t)))
		b.WriteString(t)
	}
	return b.Bytes()
}

func TestScrubOGGOpusAndVorbis(t *testing.T) {
	t.Run("opus-multipage-comments", func(t *testing.T) {
		const serial = 0x12345678
		bos := buildOggPage(0x02, 0, serial, 0, []byte{19}, append([]byte("OpusHead"), make([]byte, 11)...))
		// Huge OpusTags packet spanning > 1 page (> 255*255 bytes? Let's do ~700 bytes across 1 page or 2 pages).
		longComment := "COMMENT=" + strings.Repeat("secret-note-", 60)
		opusTags := append([]byte("OpusTags"), buildVorbisCommentPayload("libopus 1.5", []string{"ARTIST=Opus Artist", "TITLE=Secret Voice", longComment})...)
		commentPages := packOggPackets([][]byte{opusTags}, serial, 1, 0)
		audioPayload := []byte("OPUS-AUDIO-FRAME-DATA-12345")
		audioPage := buildOggPage(0x04, 960, serial, uint32(1+len(commentPages)), []byte{byte(len(audioPayload))}, audioPayload)

		var in bytes.Buffer
		in.Write(bos)
		for _, p := range commentPages {
			in.Write(p)
		}
		in.Write(audioPage)

		if DetectFormat(in.Bytes()) != FormatOGG {
			t.Fatalf("DetectFormat = %q", DetectFormat(in.Bytes()))
		}
		out, rep := mustScrub(t, in.Bytes())
		mustNotLeak(t, out, "Opus Artist", "Secret Voice", "libopus", "secret-note-")
		if !bytes.Contains(out, audioPayload) {
			t.Fatal("Opus audio payload was lost")
		}
		mustHaveEntry(t, rep.Entries, "Software", "Vendor", "libopus 1.5")
		mustHaveEntry(t, rep.Entries, "Author", "ARTIST", "Opus Artist")
		mustHaveEntry(t, rep.Entries, "Audio", "TITLE", "Secret Voice")
	})

	t.Run("vorbis-shared-header-page", func(t *testing.T) {
		const serial = 0x87654321
		bos := buildOggPage(0x02, 0, serial, 0, []byte{30}, append([]byte("\x01vorbis"), make([]byte, 23)...))
		comm := append(append([]byte("\x03vorbis"), buildVorbisCommentPayload("Xiph.Org libVorbis", []string{"ARTIST=Vorbis Singer", "DATE=2026"})...), 0x01)
		setup := append([]byte("\x05vorbis"), []byte("SETUP-CODEBOOK-DATA")...)
		// Both comment and setup packets packed together on page 1 (standard Vorbis layout!).
		hdrPages := packOggPackets([][]byte{comm, setup}, serial, 1, 0)
		audioPayload := []byte("VORBIS-AUDIO-SAMPLES-999")
		audioPage := buildOggPage(0x04, 1024, serial, uint32(1+len(hdrPages)), []byte{byte(len(audioPayload))}, audioPayload)

		var in bytes.Buffer
		in.Write(bos)
		for _, p := range hdrPages {
			in.Write(p)
		}
		in.Write(audioPage)

		out, rep := mustScrub(t, in.Bytes())
		mustNotLeak(t, out, "Vorbis Singer", "Xiph.Org")
		if !bytes.Contains(out, []byte("SETUP-CODEBOOK-DATA")) || !bytes.Contains(out, audioPayload) {
			t.Fatal("Vorbis setup header or audio lost")
		}
		mustHaveEntry(t, rep.Entries, "Author", "ARTIST", "Vorbis Singer")
		mustHaveEntry(t, rep.Entries, "Dates", "DATE", "2026")
	})
}

// --- MKV / WebM tests ---------------------------------------------------------

func ebmlElem(id uint32, body []byte) []byte {
	var out bytes.Buffer
	switch {
	case id <= 0xFF:
		out.WriteByte(byte(id))
	case id <= 0xFFFF:
		out.Write([]byte{byte(id >> 8), byte(id)})
	case id <= 0xFFFFFF:
		out.Write([]byte{byte(id >> 16), byte(id >> 8), byte(id)})
	default:
		out.Write([]byte{byte(id >> 24), byte(id >> 16), byte(id >> 8), byte(id)})
	}
	n := uint64(len(body))
	switch {
	case n < 127:
		out.WriteByte(byte(0x80 | n))
	case n < 16383:
		out.Write([]byte{byte(0x40 | (n >> 8)), byte(n)})
	default:
		out.Write([]byte{byte(0x20 | (n >> 16)), byte(n >> 8), byte(n)})
	}
	out.Write(body)
	return out.Bytes()
}

func buildSampleMKV(docType string) ([]byte, int, int) {
	hdr := ebmlElem(ebmlIDHeader, ebmlElem(ebmlIDDocType, []byte(docType)))
	seekHead := ebmlElem(ebmlIDSeekHead, []byte("SEEKHEAD-TABLE-KEEP"))

	var dateBuf [8]byte
	// 25 years after 2001-01-01 in nanoseconds.
	binary.BigEndian.PutUint64(dateBuf[:], uint64(25*365*24*3600)*1_000_000_000)

	infoBody := bytes.Join([][]byte{
		ebmlElem(0x2AD7B1, []byte{0x0F, 0x42, 0x40}), // TimestampScale (kept)
		ebmlElem(ebmlIDTitle, []byte("Confidential Meeting Recording")),
		ebmlElem(ebmlIDMuxingApp, []byte("Lavf60.16.100")),
		ebmlElem(ebmlIDWritingApp, []byte("OBS Studio 30.1")),
		ebmlElem(ebmlIDDateUTC, dateBuf[:]),
	}, nil)
	info := ebmlElem(ebmlIDInfo, infoBody)
	tracks := ebmlElem(ebmlIDTracks, []byte("VIDEO-AND-AUDIO-TRACK-DEFS"))
	cluster := ebmlElem(ebmlIDCluster, []byte("CLUSTER-VIDEO-FRAMES-MUST-NOT-MOVE"))
	cues := ebmlElem(ebmlIDCues, []byte("CUES-INDEX-OFFSETS"))
	tags := ebmlElem(ebmlIDTags, ebmlElem(ebmlIDTag, bytes.Join([][]byte{
		ebmlElem(ebmlIDSimpleTag, bytes.Join([][]byte{
			ebmlElem(ebmlIDTagName, []byte("ARTIST")),
			ebmlElem(ebmlIDTagString, []byte("Secret Filmmaker")),
		}, nil)),
		ebmlElem(ebmlIDSimpleTag, bytes.Join([][]byte{
			ebmlElem(ebmlIDTagName, []byte("COMMENT")),
			ebmlElem(ebmlIDTagString, []byte("Internal board meeting")),
		}, nil)),
	}, nil)))

	segBody := bytes.Join([][]byte{seekHead, info, tracks, cluster, cues, tags}, nil)
	seg := ebmlElem(ebmlIDSegment, segBody)
	full := bytes.Join([][]byte{hdr, seg}, nil)
	clusterOff := bytes.Index(full, cluster)
	cuesOff := bytes.Index(full, cues)
	return full, clusterOff, cuesOff
}

func TestScrubMKVAndWebM(t *testing.T) {
	for _, tc := range []struct {
		docType string
		want    Format
	}{
		{"matroska", FormatMKV},
		{"webm", FormatWebM},
	} {
		t.Run(tc.docType, func(t *testing.T) {
			in, clusterOff, cuesOff := buildSampleMKV(tc.docType)
			if DetectFormat(in) != tc.want {
				t.Fatalf("DetectFormat = %q, want %q", DetectFormat(in), tc.want)
			}
			out, rep := mustScrub(t, in)
			if len(out) != len(in) {
				t.Fatalf("MKV/WebM must be scrubbed in place: %d != %d", len(out), len(in))
			}
			if !rep.Complete {
				t.Fatalf("warnings: %v", rep.Warnings)
			}
			mustNotLeak(t, out, "Confidential Meeting", "Lavf60", "OBS Studio", "Secret Filmmaker", "Internal board meeting")
			// Verify Cluster and Cues did NOT shift by a single byte!
			if gotCluster := bytes.Index(out, []byte("CLUSTER-VIDEO-FRAMES-MUST-NOT-MOVE")); gotCluster < 0 || gotCluster-4 != clusterOff && !bytes.Equal(out[clusterOff:clusterOff+4], in[clusterOff:clusterOff+4]) {
				t.Fatal("Cluster byte offset changed")
			}
			if !bytes.Equal(out[cuesOff:cuesOff+len("CUES-INDEX-OFFSETS")+4], in[cuesOff:cuesOff+len("CUES-INDEX-OFFSETS")+4]) {
				t.Fatal("Cues byte offset changed")
			}
			mustHaveEntry(t, rep.Entries, "Document", "Title", "Confidential Meeting Recording")
			mustHaveEntry(t, rep.Entries, "Software", "MuxingApp", "Lavf60.16.100")
			mustHaveEntry(t, rep.Entries, "Software", "WritingApp", "OBS Studio 30.1")
			mustHaveEntry(t, rep.Entries, "Dates", "DateUTC", "2025-12-26")
			mustHaveEntry(t, rep.Entries, "Author", "ARTIST", "Secret Filmmaker")
			mustHaveEntry(t, rep.Entries, "Comment", "COMMENT", "Internal board meeting")
		})
	}
}

func TestPDFUTF16AndExactValues(t *testing.T) {
	// <FEFF005300650063007200650074> = "Secret" in UTF-16BE with BOM.
	pdf := []byte("%PDF-1.7\n1 0 obj\n<< /Title <FEFF005300650063007200650074> /Author (Alice Smith) /Creator (Acrobat Pro) /CreationDate (D:20260512143000+02'00') >>\nendobj\ntrailer\n<< /Info 1 0 R >>\n%%EOF\n")
	out, rep := mustScrub(t, pdf)
	mustNotLeak(t, out, "Alice Smith", "Acrobat Pro", "FEFF0053")
	mustHaveEntry(t, rep.Entries, "Document", "/Title", "Secret")
	mustHaveEntry(t, rep.Entries, "Author", "/Author", "Alice Smith")
	mustHaveEntry(t, rep.Entries, "Software", "/Creator", "Acrobat Pro")
	mustHaveEntry(t, rep.Entries, "Dates", "/CreationDate", "2026-05-12 14:30:00 +02:00")
}
