package metadatascrubber

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// pdfBuilder assembles a classic PDF and writes a correct cross-reference
// table for it, so that tests can check that no offset moved.
type pdfBuilder struct {
	buf     bytes.Buffer
	offsets map[int]int
	highest int
}

func newPDF() *pdfBuilder {
	b := &pdfBuilder{offsets: map[int]int{}}
	b.buf.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	return b
}

func (b *pdfBuilder) obj(num int, body string) *pdfBuilder {
	b.offsets[num] = b.buf.Len()
	b.highest = max(b.highest, num)
	fmt.Fprintf(&b.buf, "%d 0 obj\n%s\nendobj\n", num, body)
	return b
}

func (b *pdfBuilder) stream(num int, dict string, data []byte) *pdfBuilder {
	return b.obj(num, fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(data), data))
}

// page adds a catalog (1), a page tree (2), a page (3) and its content (4).
func (b *pdfBuilder) page(catalogExtra string) *pdfBuilder {
	b.obj(1, "<< /Type /Catalog /Pages 2 0 R "+catalogExtra+" >>")
	b.obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents 4 0 R >>")
	return b.stream(4, "", []byte(pdfPageContent))
}

const pdfPageContent = "BT /F1 12 Tf 20 100 Td (Visible page text) Tj ET"

func (b *pdfBuilder) finish(trailer string) []byte {
	xref := b.buf.Len()
	fmt.Fprintf(&b.buf, "xref\n0 %d\n0000000000 65535 f \n", b.highest+1)
	for num := 1; num <= b.highest; num++ {
		if offset, ok := b.offsets[num]; ok {
			fmt.Fprintf(&b.buf, "%010d 00000 n \n", offset)
		} else {
			b.buf.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&b.buf, "trailer\n<< /Size %d /Root 1 0 R %s >>\nstartxref\n%d\n%%%%EOF\n", b.highest+1, trailer, xref)
	return b.buf.Bytes()
}

var pdfXrefEntry = regexp.MustCompile(`(?m)^(\d{10}) (\d{5}) n ?\r?$`)

// checkPDFXref follows the last cross-reference table of a classic PDF and
// fails unless every in-use entry still points at the start of an object.
func checkPDFXref(t testing.TB, pdf []byte) {
	t.Helper()
	i := bytes.LastIndex(pdf, []byte("startxref"))
	if i < 0 {
		t.Fatal("no startxref")
	}
	fields := strings.Fields(string(pdf[i+len("startxref"):]))
	offset, err := strconv.Atoi(fields[0])
	if err != nil || offset >= len(pdf) || !bytes.HasPrefix(pdf[offset:], []byte("xref")) {
		t.Fatalf("startxref %q does not point at a cross-reference table", fields[0])
	}
	entries := pdfXrefEntry.FindAllSubmatch(pdf[offset:], -1)
	if len(entries) == 0 {
		t.Fatal("the cross-reference table has no entries")
	}
	header := regexp.MustCompile(`^\d+ \d+ obj\b`)
	for _, entry := range entries {
		at, _ := strconv.Atoi(string(entry[1]))
		if at >= len(pdf) || !header.Match(pdf[at:]) {
			t.Errorf("cross-reference entry %s does not point at an object", entry[1])
		}
	}
}

// pdfObjectText returns the text of object num, from its header to endobj.
func pdfObjectText(t testing.TB, pdf []byte, num int) string {
	t.Helper()
	header := fmt.Appendf(nil, "\n%d 0 obj\n", num)
	start := bytes.Index(pdf, header)
	if start < 0 {
		t.Fatalf("object %d not found", num)
	}
	end := bytes.Index(pdf[start:], []byte("endobj"))
	return string(pdf[start+len(header) : start+end])
}

// blank reports whether s is nothing but spaces.
func blank(s string) bool {
	return strings.Trim(s, " ") == ""
}

func scrubPDFForTest(t testing.TB, in []byte) ([]byte, Report) {
	t.Helper()
	out, rep := mustScrub(t, in)
	if rep.Format != FormatPDF {
		t.Fatalf("format = %q", rep.Format)
	}
	checkPDFXref(t, in)
	checkPDFXref(t, out)
	// The page content is never touched.
	if !bytes.Contains(out, []byte(pdfPageContent)) && bytes.Contains(in, []byte(pdfPageContent)) {
		t.Fatal("the page content changed")
	}
	return out, rep
}

func TestScrubPDFInfoDictionary(t *testing.T) {
	in := newPDF().page("/Outlines 5 0 R").
		obj(5, "<< /Type /Outlines /First 6 0 R /Last 6 0 R /Count 1 >>").
		obj(6, "<< /Title (Chapter One) /Parent 5 0 R /Dest [3 0 R /Fit] >>").
		obj(7, `<< /Title (Secret \) tricky \( title) /Author <FEFF005300650063007200650074> /Subject 8 0 R
/Producer (SecretWriter 1.0) /CreationDate (D:20240102030405+01'00') /ModDate (D:20240102030405Z)
/Company#20Name (Secret Corp) /Custom << /Deep (secret nested value) /List [(secret item) 9 0 R] >> /Trapped /False >>`).
		obj(8, "(Secret indirect subject)").
		obj(9, "(not followed: only direct values of the dictionary are)").
		finish("/Info 7 0 R")

	out, rep := scrubPDFForTest(t, in)
	mustNotLeak(t, out, "Secret", "secret", "FEFF0053", "D:2024", "Company")
	if !bytes.Contains(out, []byte("/Title (Chapter One)")) {
		t.Error("an outline title was removed: only the information dictionary may be blanked")
	}
	if info := pdfObjectText(t, out, 7); !strings.HasPrefix(info, "<<") || !strings.HasSuffix(info, ">>\n") || !blank(info[2:len(info)-3]) {
		t.Errorf("information dictionary = %q, want an empty dictionary padded with spaces", info)
	}
	if subject := pdfObjectText(t, out, 8); !strings.HasPrefix(subject, "()") || !blank(strings.TrimSuffix(subject[2:], "\n")) {
		t.Errorf("indirect string = %q, want an empty string padded with spaces", subject)
	}
	if !strings.Contains(pdfObjectText(t, out, 9), "not followed") {
		t.Error("a string referenced from inside a nested value was changed")
	}
	want := []string{"/Title", "/Author", "/Subject", "/Producer", "/CreationDate", "/ModDate", "/Company Name", "/Custom", "/Trapped"}
	if strings.Join(rep.FieldsRemoved, ",") != strings.Join(want, ",") {
		t.Errorf("FieldsRemoved = %q, want %q", rep.FieldsRemoved, want)
	}
	if !rep.Complete || rep.BytesRemoved != 0 || rep.MetadataBytesCleared == 0 {
		t.Errorf("report = %+v", rep)
	}
}

func TestScrubPDFInfoIsLocatedByTheTrailerOnly(t *testing.T) {
	// A dictionary that merely looks like document information is not one.
	lookalike := "<< /Title (Form field title) /Author (Annotation author) /Producer (kept) >>"
	in := newPDF().page("").obj(5, lookalike).finish("")
	out, rep := scrubPDFForTest(t, in)
	if !bytes.Equal(out, in) || len(rep.FieldsRemoved) != 0 || !rep.Complete {
		t.Errorf("a dictionary no trailer points at was modified: %+v", rep)
	}

	// The trailer may hold the dictionary directly.
	in = newPDF().page("").finish("/Info << /Title (Secret direct title) /Author (Secret) >>")
	out, rep = scrubPDFForTest(t, in)
	mustNotLeak(t, out, "Secret")
	mustContain(t, rep.FieldsRemoved, "/Title", "/Author")
	if !bytes.Contains(out, []byte("/Info <<")) || !bytes.Contains(out, []byte("/Root 1 0 R")) {
		t.Error("the trailer itself was damaged")
	}

	// A reference that leads to something other than a plain dictionary is
	// not followed: here a hostile trailer points at the catalog and a stream.
	in = newPDF().page("/Lang (en)").finish("/Info 1 0 R")
	if out, rep = scrubPDFForTest(t, in); !bytes.Equal(out, in) || !rep.Complete {
		t.Error("the catalog was blanked as if it were the information dictionary")
	}
	in = newPDF().page("").finish("/Info 4 0 R")
	if out, _ = scrubPDFForTest(t, in); !bytes.Equal(out, in) {
		t.Error("a stream was blanked as if it were the information dictionary")
	}
	// A reference to an object that does not exist changes nothing.
	in = newPDF().page("").finish("/Info 99 0 R")
	if out, rep = scrubPDFForTest(t, in); !bytes.Equal(out, in) || !rep.Complete {
		t.Errorf("dangling /Info reference: %+v", rep)
	}

	// The same key in a comment or in page content is not a trailer.
	in = newPDF().page("").
		obj(5, "<< /Title (Kept title) >>").
		stream(6, "", []byte("trailer\n<< /Info 5 0 R >>\n")).
		obj(7, "% trailer << /Info 5 0 R >>\n<< /Note (a comment above) >>").
		finish("")
	if out, _ = scrubPDFForTest(t, in); !bytes.Equal(out, in) {
		t.Error("a trailer keyword inside a stream or a comment was believed")
	}
}

// With a cross-reference stream there is no trailer keyword: the stream's own
// dictionary names the information dictionary.
func TestScrubPDFCrossReferenceStream(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("%PDF-1.5\n")
	b.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	b.WriteString("2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n")
	b.WriteString("3 0 obj\n<< /Title (Secret title) /Producer (Secret producer) >>\nendobj\n")
	xref := b.Len()
	table := []byte("\x01\x00\x09\x00\x01\x00\x33\x00\x01\x00\x5f\x00") // not checked by the scrubber
	fmt.Fprintf(&b, "4 0 obj\n<< /Type /XRef /Size 5 /W [1 2 1] /Index [1 4] /Root 1 0 R /Info 3 0 R /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(table), table)
	fmt.Fprintf(&b, "startxref\n%d\n%%%%EOF\n", xref)

	out, rep := mustScrub(t, b.Bytes())
	mustNotLeak(t, out, "Secret")
	mustContain(t, rep.FieldsRemoved, "/Title", "/Producer")
	if !bytes.Contains(out, table) || !rep.Complete {
		t.Errorf("the cross-reference stream was changed, or the result is not complete: %+v", rep)
	}
}

func TestScrubPDFMetadataStreams(t *testing.T) {
	xmp := []byte(sampleXMP)
	compressed := []byte("x\x9c\x00secret-looking deflate bytes\xff\x01\x02")
	in := newPDF().page("/Metadata 5 0 R /MarkInfo << /Marked true >>").
		stream(5, "/Type /Metadata /Subtype /XML", xmp).
		obj(6, "<< /Type /XObject /Subtype /Form /BBox [0 0 1 1] /Metadata 7 0 R /Resources << /Metadata 8 0 R >> >>").
		stream(7, "/Type /Metadata /Subtype /XML /Filter /FlateDecode /DecodeParms << /Predictor 1 >>", compressed).
		stream(8, "/Filter [/ASCIIHexDecode /FlateDecode] /Type /Metadata", []byte("3C3F787061636B6574>")).
		stream(9, "/Type /Metadata /Subtype /XML", []byte("orphan secret from an earlier save")).
		finish("")

	out, rep := scrubPDFForTest(t, in)
	mustNotLeak(t, out, "xpacket", "Secret", "secret", "/Metadata 5 0 R", "/Metadata 7 0 R", "/Metadata 8 0 R", "FlateDecode", "ASCIIHexDecode", "Predictor", "3C3F7870")
	if strings.Join(rep.FieldsRemoved, ",") != "XMP metadata stream ×4,/Metadata reference ×3" {
		t.Errorf("FieldsRemoved = %q", rep.FieldsRemoved)
	}
	if !rep.Complete {
		t.Errorf("warnings = %q", rep.Warnings)
	}
	// The dictionaries keep their shape and the streams their length.
	if catalog := pdfObjectText(t, out, 1); !strings.Contains(catalog, "/Type /Catalog /Pages 2 0 R") || !strings.Contains(catalog, "/MarkInfo << /Marked true >>") {
		t.Errorf("catalog = %q", catalog)
	}
	for num, length := range map[int]int{5: len(xmp), 7: len(compressed), 8: 19, 9: 34} {
		text := pdfObjectText(t, out, num)
		if !strings.Contains(text, "/Type /Metadata") || !strings.Contains(text, fmt.Sprintf("/Length %d >>\nstream\n%s\nendstream", length, strings.Repeat(" ", length))) {
			t.Errorf("metadata stream %d = %q", num, text)
		}
	}
}

func TestScrubPDFMetadataClassification(t *testing.T) {
	// Not metadata streams, although each mentions /Type and /Metadata.
	decoys := newPDF().page("").
		stream(5, "", []byte("<< /Type /Metadata /Subtype /XML >> text inside page content")).
		stream(6, "/Type /XObject /Subtype /Image /Width 1 /Height 1 /Private << /Type /Metadata >>", []byte("pixel data")).
		obj(7, "<< /Type /Annot /Subtype /Text /Contents (see /Type /Metadata) /T (/Metadata 5 0 R) >>").
		obj(8, "<< /Type /Metadata /Subtype /XML /Note (a dictionary, not a stream) >>").
		obj(9, "[ /Type /Metadata ]").
		stream(10, "/Subtype /XML", []byte("an XML stream nothing refers to as metadata")).
		stream(11, "/Type /MetadataExtra /Subtype /XML", []byte("another type whose name merely starts the same")).
		finish("")
	out, rep := scrubPDFForTest(t, decoys)
	if !bytes.Equal(out, decoys) || len(rep.FieldsRemoved) != 0 || !rep.Complete {
		t.Fatalf("objects that are not metadata streams were modified: %+v", rep)
	}

	// The name may be written with escapes.
	in := newPDF().page("/Metadata 5 0 R").stream(5, "/Type /Meta#64ata /Subtype /XML", []byte("secret")).finish("")
	out, rep = scrubPDFForTest(t, in)
	mustNotLeak(t, out, "secret")
	mustContain(t, rep.FieldsRemoved, "XMP metadata stream", "/Metadata reference")

	// A stream without /Type counts when a /Metadata entry points at it and
	// it says it is XML.
	in = newPDF().page("/Metadata 5 0 R").stream(5, "/Subtype /XML", []byte("secret untyped xmp")).finish("")
	out, rep = scrubPDFForTest(t, in)
	mustNotLeak(t, out, "secret")
	if !rep.Complete {
		t.Errorf("warnings = %q", rep.Warnings)
	}

	// A /Metadata entry that points at anything else is removed, the target
	// is left alone, and the user is told.
	in = newPDF().page("/Metadata 5 0 R").
		stream(5, "/Type /EmbeddedFile", []byte("payload of an attachment")).
		obj(6, "<< /Type /Page /Metadata 7 0 R /Parent 2 0 R >>").
		obj(7, "<< /Producer (a dictionary) >>").
		finish("")
	out, rep = scrubPDFForTest(t, in)
	if !bytes.Contains(out, []byte("payload of an attachment")) || !bytes.Contains(out, []byte("/Producer (a dictionary)")) {
		t.Error("the target of a mistaken /Metadata entry was modified")
	}
	mustNotLeak(t, out, "/Metadata 5 0 R", "/Metadata 7 0 R")
	if strings.Join(rep.FieldsRemoved, ",") != "/Metadata reference ×2" || len(rep.Warnings) != 2 || rep.Complete {
		t.Errorf("report = %+v", rep)
	}
	mustContain(t, rep.Warnings, "pointed at object 5, which is not a metadata stream", "pointed at object 7")

	// An entry that points nowhere is removed without a warning.
	in = newPDF().page("/Metadata 77 0 R").finish("")
	out, rep = scrubPDFForTest(t, in)
	mustNotLeak(t, out, "/Metadata 77 0 R")
	if !rep.Complete {
		t.Errorf("warnings = %q", rep.Warnings)
	}

	// /Metadata with a direct value is not a reference and is left alone.
	in = newPDF().page("/Metadata (text) /Other << /Metadata /Name >>").finish("")
	if out, _ = scrubPDFForTest(t, in); !bytes.Equal(out, in) {
		t.Error("a /Metadata entry that is not a reference was modified")
	}
}

func TestScrubPDFPacketsInPlainStreams(t *testing.T) {
	packet := sampleXMP
	half := "<?xpacket begin=\"\" id=\"W5M0\"?> an opening that never closes in this stream"
	other := "the closing half <?xpacket end=\"w\"?> of another packet"
	in := newPDF().page("").
		stream(5, "/Type /XObject /Subtype /Image /Width 1 /Height 1", []byte("pixels before "+packet+" pixels after "+packet+" end")).
		stream(6, "/Filter /FlateDecode", []byte("looks like "+packet+" but is compressed data")).
		stream(7, "", []byte(half)).
		stream(8, "", []byte(other)).
		finish("")

	out, rep := scrubPDFForTest(t, in)
	image := pdfObjectText(t, out, 5)
	if !strings.Contains(image, "pixels before "+strings.Repeat(" ", len(packet))+" pixels after "+strings.Repeat(" ", len(packet))+" end") {
		t.Errorf("packets in an uncompressed stream were not blanked: %q", image)
	}
	if !strings.Contains(pdfObjectText(t, out, 6), packet) {
		t.Error("compressed stream data was modified")
	}
	// A packet is only one when it opens and closes inside the same stream.
	if !strings.Contains(pdfObjectText(t, out, 7), half) || !strings.Contains(pdfObjectText(t, out, 8), other) {
		t.Error("an opening and a closing in different streams were joined into one packet")
	}
	if strings.Join(rep.FieldsRemoved, ",") != "XMP packet ×2" || !rep.Complete {
		t.Errorf("report = %+v", rep)
	}
}

// The word "endstream" inside stream data must not end the stream, and what
// follows it there must not be read as objects.
func TestScrubPDFStreamBoundaries(t *testing.T) {
	inner := "inner data\nendstream\nendobj\n9 0 obj\n<< /Type /Metadata /Subtype /XML /Length 6 >>\nstream\nsecret\nendstream\nendobj\ntrailer\n<< /Info 3 0 R >>\n"

	direct := newPDF().page("").
		stream(5, "/Type /EmbeddedFile", []byte(inner)).
		obj(6, "<< /Title (Secret real title) >>").
		finish("/Info 6 0 R")
	out, rep := scrubPDFForTest(t, direct)
	if !bytes.Contains(out, []byte(inner)) {
		t.Fatal("data inside a stream with a direct /Length was read as PDF syntax")
	}
	mustNotLeak(t, out, "Secret real title")
	if strings.Join(rep.FieldsRemoved, ",") != "/Title" || !rep.Complete {
		t.Errorf("report = %+v", rep)
	}

	// The length may live in an object that comes after the stream.
	b := newPDF().page("")
	b.obj(5, fmt.Sprintf("<< /Type /EmbeddedFile /Length 7 0 R >>\nstream\n%s\nendstream", inner))
	b.obj(6, "<< /Title (Secret real title) >>")
	b.obj(7, strconv.Itoa(len(inner)))
	indirect := b.finish("/Info 6 0 R")
	out, rep = scrubPDFForTest(t, indirect)
	if !bytes.Contains(out, []byte(inner)) {
		t.Fatal("data inside a stream with an indirect /Length was read as PDF syntax")
	}
	mustNotLeak(t, out, "Secret real title")
	if strings.Join(rep.FieldsRemoved, ",") != "/Title" || !rep.Complete {
		t.Errorf("report = %+v", rep)
	}

	// A wrong /Length falls back to the first endstream keyword.
	wrong := newPDF().page("/Metadata 5 0 R").
		obj(5, "<< /Type /Metadata /Length 9999 >>\nstream\nsecret with a wrong length\r\nendstream").
		obj(6, "<< /Type /Metadata /Length 3 >>\nstream\nsecret with a short length\nendstream").
		obj(7, "<< /Type /Metadata >>\nstream\r\nsecret without any length\nendstream").
		finish("")
	out, rep = scrubPDFForTest(t, wrong)
	mustNotLeak(t, out, "secret")
	if n := bytes.Count(out, []byte("endstream")); n != bytes.Count(wrong, []byte("endstream")) {
		t.Errorf("%d endstream keywords left", n)
	}
	mustContain(t, rep.FieldsRemoved, "XMP metadata stream ×3")

	// A stream that never ends reaches to the end of the file.
	open := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Metadata >>\nstream\nsecret without an end")
	out, _ = mustScrub(t, open)
	mustNotLeak(t, out, "secret")
}

func TestScrubPDFWarnings(t *testing.T) {
	// Object streams hide objects from the scrubber.
	in := newPDF().page("").
		stream(5, "/Type /ObjStm /N 1 /First 4 /Filter /FlateDecode", []byte("compressed objects")).
		obj(6, "<< /Title (Secret) >>").
		finish("/Info 6 0 R")
	out, rep := scrubPDFForTest(t, in)
	mustNotLeak(t, out, "Secret")
	if rep.Complete || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "compressed object streams, which cannot be inspected") {
		t.Errorf("object stream: %+v", rep)
	}
	if !rep.Incomplete() {
		t.Error("Incomplete() must follow the warnings")
	}

	// The information dictionary itself may sit inside one.
	in = newPDF().page("").stream(5, "/Type /ObjStm /N 1 /First 4", []byte("7 0 << /Title (in here) >>")).finish("/Info 7 0 R")
	_, rep = scrubPDFForTest(t, in)
	if rep.Complete || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "document information (title, author and similar) is stored in a compressed object stream") {
		t.Errorf("information dictionary in an object stream: %+v", rep)
	}

	// Encryption: the information dictionary is still blanked, stream data
	// is ciphertext and is not searched.
	jpeg := withSegments(realJPEG(t), exifSegment(buildEXIF(bigEndian, 6)))
	in = newPDF().page("").
		obj(5, "<< /Title <a1b2c3d4> >>").
		obj(6, "<< /Filter /Standard /V 2 /R 3 /O (owner) /U (user) /P -44 >>").
		stream(7, "", []byte("ciphertext that happens to hold "+sampleXMP)).
		stream(8, "/Type /XObject /Subtype /Image /Filter /DCTDecode", jpeg).
		finish("/Info 5 0 R /Encrypt 6 0 R /ID [<00> <00>]")
	out, rep = scrubPDFForTest(t, in)
	mustNotLeak(t, out, "a1b2c3d4")
	if !bytes.Contains(out, []byte(sampleXMP)) || !bytes.Contains(out, jpeg) {
		t.Error("encrypted stream data was modified")
	}
	if rep.Complete || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "encrypted") {
		t.Errorf("encrypted: %+v", rep)
	}

	// Incremental saves leave the earlier revision in the file. Both
	// information dictionaries are blanked, and the user is told.
	first := newPDF().page("").obj(5, "<< /Title (Secret first title) >>").finish("/Info 5 0 R")
	var b bytes.Buffer
	b.Write(first)
	second := b.Len()
	b.WriteString("5 0 obj\n<< /Title (Secret second title) >>\nendobj\n")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n5 1\n%010d 00000 n \ntrailer\n<< /Size 6 /Root 1 0 R /Info 5 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", second, bytes.LastIndex(first, []byte("xref\n0 ")), xref)
	out, rep = scrubPDFForTest(t, b.Bytes())
	mustNotLeak(t, out, "Secret")
	if rep.Complete || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "saved 2 times incrementally") {
		t.Errorf("incremental save: %+v", rep)
	}
	if strings.Join(rep.FieldsRemoved, ",") != "/Title ×2" {
		t.Errorf("FieldsRemoved = %q", rep.FieldsRemoved)
	}

	// A linearized file has two end markers by design.
	linearized := func(markers int) []byte {
		var b bytes.Buffer
		b.WriteString("%PDF-1.4\n1 0 obj\n<< /Linearized 1 /L 500 /N 1 >>\nendobj\n")
		for range markers {
			b.WriteString("2 0 obj\n<< /Type /Catalog >>\nendobj\nstartxref\n0\n%%EOF\n")
		}
		return b.Bytes()
	}
	if _, rep = mustScrub(t, linearized(2)); !rep.Complete {
		t.Errorf("a linearized file warned: %q", rep.Warnings)
	}
	if _, rep = mustScrub(t, linearized(3)); rep.Complete || !strings.Contains(rep.Warnings[0], "saved 3 times") {
		t.Errorf("a linearized file with an update did not warn: %+v", rep)
	}
	// Only the first object can declare the file linearized.
	late := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n2 0 obj\n<< /Linearized 1 >>\nendobj\n%%EOF\n")
	if _, rep = mustScrub(t, late); rep.Complete {
		t.Error("a /Linearized entry in a later object hid an incremental save")
	}
}

func TestScrubPDFEmbeddedJPEG(t *testing.T) {
	clean := realJPEG(t)
	exif := exifSegment(buildEXIF(littleEndian, 6))
	xmp := jpegSegmentBytes(jpegAPP1, []byte("http://ns.adobe.com/xap/1.0/\x00"+sampleXMP))
	comment := jpegSegmentBytes(jpegCOM, []byte("Secret comment"))
	icc := jpegSegmentBytes(jpegAPP2, append([]byte(iccHeader), "\x01\x01profile bytes"...))
	adobe := jpegSegmentBytes(jpegAPP14, []byte("Adobe\x00\x64\x00\x00\x00\x00\x01"))
	photo := withSegments(clean, exif, xmp, icc, adobe, comment)

	in := newPDF().page("").
		stream(5, "/Type /XObject /Subtype /Image /Width 24 /Height 16 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode", photo).
		stream(6, "/Type /XObject /Subtype /Image /Filter [ /DCTDecode ]", photo).
		stream(7, "/Type /XObject /Subtype /Image /Filter [/FlateDecode /DCTDecode]", photo).
		finish("")
	out, rep := scrubPDFForTest(t, in)

	if strings.Join(rep.FieldsRemoved, ",") != "Embedded image APP1 (EXIF) ×2,Embedded image APP1 (XMP) ×2,Embedded image COM (Comment) ×2" || !rep.Complete {
		t.Errorf("report = %+v", rep)
	}
	// The doubly encoded image is not a JPEG on disk and is left alone.
	if bytes.Count(out, photo) != 1 || bytes.Count(out, []byte("SecretCam")) != 1 {
		t.Error("a stream with a second filter was modified, or a plain one was not")
	}

	// What is left decodes to the same picture, with the colour data intact.
	start := bytes.Index(out, []byte("stream\n\xff\xd8")) + len("stream\n")
	cleaned := out[start : start+len(photo)]
	if len(cleaned) != len(photo) || !samePixels(decodeJPEGPixels(t, cleaned), decodeJPEGPixels(t, photo)) {
		t.Fatal("the embedded image no longer decodes to the same pixels")
	}
	if !bytes.Contains(cleaned, icc) || !bytes.Contains(cleaned, adobe) {
		t.Error("the ICC profile or the Adobe colour segment of an embedded image was removed")
	}
	if !bytes.Contains(cleaned, make([]byte, len(exif)-4)) {
		t.Error("the EXIF payload was not zeroed")
	}

	// A DCT stream that is not a JPEG this package can walk is left alone,
	// with a warning when EXIF data is visible in it.
	broken := append([]byte("not a jpeg but "), exif...)
	in = newPDF().page("").stream(5, "/Filter /DCTDecode", broken).finish("")
	out, rep = scrubPDFForTest(t, in)
	if !bytes.Equal(out, in) || rep.Complete || !strings.Contains(rep.Warnings[0], "embedded image carries EXIF data") {
		t.Errorf("unreadable embedded image: %+v", rep)
	}
}

func TestScrubPDFMalformed(t *testing.T) {
	// None of these may fail, loop or be modified: there is nothing in them
	// that is recognisably metadata.
	for _, text := range []string{
		"%PDF-1.4\n",
		"%PDF-1.4\n1 0 obj\n",
		"%PDF-1.4\n1 0 obj\n<< /Type /Catalog",
		"%PDF-1.4\n1 0 obj\n<< /Key (unterminated string >>\nendobj\n",
		"%PDF-1.4\n1 0 obj\n<< /Key <48656c6c6f zz> >>\nendobj\n",
		"%PDF-1.4\n1 0 obj\n" + strings.Repeat("[", 500) + strings.Repeat("]", 500) + "\nendobj\n",
		"%PDF-1.4\n1 0 obj\n" + strings.Repeat("<< /A ", 500) + "\nendobj\n",
		"%PDF-1.4\ntrailer\ntrailer << /Info >>\ntrailer [ /Info 1 0 R ]\n",
		"%PDF-1.4\n99999999999999999999 0 obj\n<< >>\nendobj\n-1 0 obj\n<< >>\nendobj\n1 -1 obj\n<< >>\nendobj\n",
		"%PDF-1.4\n1 0 obj\n<< /Length -5 >>\nstream\ndata\nendstream\nendobj\n",
		"%PDF-1.4\n1 0 obj\n<< /Length 999999999999 >>\nstream\ndata\nendstream\nendobj\n",
		"%PDF-1.4\n1 0 obj\n<< /Length 2 0 R >>\nstream\ndata\nendstream\nendobj\n2 0 obj\n-7\nendobj\n",
		"%PDF-1.4\n) > } { ( <\n",
	} {
		in := []byte(text)
		out, rep := mustScrub(t, in)
		if !bytes.Equal(out, in) || len(rep.FieldsRemoved) != 0 {
			t.Errorf("%q was modified: %+v", text, rep)
		}
	}

	// Blanking never fails verification, even when the trailer points the
	// information dictionary at odd places.
	for _, text := range []string{
		"%PDF-1.4\n1 0 obj\n<< /A (b) >>\nendobj\ntrailer\n<< /Info 1 0 R /Info 1 0 R >>\ntrailer\n<< /Info 1 0 R >>\n",
		"%PDF-1.4\n1 0 obj\n<< /A 1 0 R /B 2 0 R >>\nendobj\n2 0 obj\n(s)\nendobj\n2 0 obj\n()\nendobj\ntrailer\n<< /Info 1 0 R >>\n",
		"%PDF-1.4\n1 0 obj\n<< /Type /Metadata /Metadata 1 0 R >>\nstream\nabc\nendstream\nendobj\ntrailer\n<< /Info 1 0 R /Metadata 1 0 R >>\n",
	} {
		if _, _, err := Scrub([]byte(text)); errors.Is(err, errVerification) || err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestScrubPDFObjectLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a PDF with more than 200,000 objects")
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	for i := range pdfMaxObjects + 10 {
		fmt.Fprintf(&b, "%d 0 obj\nnull\nendobj\n", i+1)
	}
	b.WriteString("trailer\n<< /Root 1 0 R >>\n%%EOF\n")
	out, rep, err := Scrub(b.Bytes())
	if err != nil || !bytes.Equal(out, b.Bytes()) {
		t.Fatalf("err = %v", err)
	}
	if rep.Complete || !strings.Contains(strings.Join(rep.Warnings, " "), "more than 200000 objects") {
		t.Errorf("warnings = %q", rep.Warnings)
	}
}

func TestPDFLexer(t *testing.T) {
	kinds := func(src string) []pdfTokenKind {
		lx := pdfLexer{data: []byte(src)}
		var out []pdfTokenKind
		for tok := lx.next(); tok.kind != pdfEOF; tok = lx.next() {
			out = append(out, tok.kind)
		}
		return out
	}
	for src, want := range map[string][]pdfTokenKind{
		"12 0 obj":                       {pdfInt, pdfInt, pdfKeyword},
		"-7 +3 4.5 .5 -.25 1e3":          {pdfInt, pdfInt, pdfReal, pdfReal, pdfReal, pdfKeyword},
		"/Name/Other /A#20B":             {pdfName, pdfName, pdfName},
		"(a (nested) \\) string)<4a4B >": {pdfString, pdfString},
		"<< /K [1 2] >>":                 {pdfDictOpen, pdfName, pdfArrayOpen, pdfInt, pdfInt, pdfArrayClose, pdfDictClose},
		"% comment (with [ stuff\n1":     {pdfInt},
		"(unterminated":                  {pdfInvalid},
		"<4a zz>":                        {pdfInvalid, pdfKeyword, pdfInvalid},
		") } {":                          {pdfInvalid, pdfInvalid, pdfInvalid},
		"123456789012345678901234567890": {pdfReal},
		"true false null R":              {pdfKeyword, pdfKeyword, pdfKeyword, pdfKeyword},
	} {
		if got := kinds(src); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("tokens of %q = %v, want %v", src, got, want)
		}
	}
	if got := pdfNameString([]byte("/A#20B#zz#4")); got != "A B#zz#4" {
		t.Errorf("pdfNameString = %q", got)
	}
	if !hasPDFKeyword([]byte("endobj"), 0, "endobj") || hasPDFKeyword([]byte("endobjx"), 0, "endobj") || !hasPDFKeyword([]byte("obj<<"), 0, "obj") || hasPDFKeyword([]byte("ob"), 0, "obj") {
		t.Error("hasPDFKeyword")
	}
}
