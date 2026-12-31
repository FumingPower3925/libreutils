package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// mustScrub scrubs data and applies the checks that hold for every format.
func mustScrub(t testing.TB, data []byte) ([]byte, Report) {
	t.Helper()
	in := bytes.Clone(data)
	out, rep, err := Scrub(data)
	if err != nil {
		t.Fatalf("Scrub: %v", err)
	}
	if !bytes.Equal(in, data) {
		t.Fatal("Scrub modified its input")
	}
	checkReport(t, data, out, rep)

	// Scrubbing a scrubbed file changes nothing and finds nothing.
	again, rep2, err := Scrub(out)
	if err != nil {
		t.Fatalf("Scrub of scrubbed output: %v", err)
	}
	if !bytes.Equal(again, out) {
		t.Fatalf("Scrub is not idempotent: second pass changed %d -> %d bytes", len(out), len(again))
	}
	if len(rep2.FieldsRemoved) != 0 || len(rep2.Entries) != 0 || rep2.MetadataBytesCleared != 0 {
		t.Fatalf("second pass still removed %v / %+v (%d bytes)", rep2.FieldsRemoved, rep2.Entries, rep2.MetadataBytesCleared)
	}
	// What was kept is still there, and nothing new can go wrong. A warning
	// about something the first pass did, such as cutting a link to an object
	// it did not recognise, has no reason to come back.
	if !slices.Equal(rep2.Kept, rep.Kept) {
		t.Fatalf("second pass keeps %q, the first kept %q", rep2.Kept, rep.Kept)
	}
	for _, warning := range rep2.Warnings {
		if !slices.Contains(rep.Warnings, warning) {
			t.Fatalf("second pass has a new warning %q; the first had %q", warning, rep.Warnings)
		}
	}
	return out, rep
}

// checkReport asserts the invariants of a successful Scrub.
func checkReport(t testing.TB, in, out []byte, rep Report) {
	t.Helper()
	if rep.OriginalSize != len(in) || rep.ScrubbedSize != len(out) || rep.BytesRemoved != len(in)-len(out) {
		t.Fatalf("report sizes %d -> %d (-%d) do not match %d -> %d", rep.OriginalSize, rep.ScrubbedSize, rep.BytesRemoved, len(in), len(out))
	}
	if rep.BytesRemoved < 0 || rep.MetadataBytesCleared < 0 || rep.MetadataBytesCleared > len(in) {
		t.Fatalf("implausible report: %+v", rep)
	}
	if rep.FieldsRemoved == nil || rep.Entries == nil || rep.Kept == nil || rep.KeptEntries == nil || rep.Warnings == nil {
		t.Fatalf("report lists must never be nil: %+v", rep)
	}
	if rep.Complete != (len(rep.Warnings) == 0) || rep.Incomplete() == rep.Complete {
		t.Fatalf("Complete=%v with warnings %v", rep.Complete, rep.Warnings)
	}
	if got := DetectFormat(out); got != rep.Format {
		t.Fatalf("output is detected as %q, but the report says %q", got, rep.Format)
	}
	switch rep.Format {
	case FormatMP4, FormatPDF, FormatTIFF, FormatHEIC, FormatAVIF, FormatMKV, FormatWebM:
		if len(out) != len(in) {
			t.Fatalf("%s must be cleaned in place, but the size changed from %d to %d", rep.Format, len(in), len(out))
		}
	}
	if len(rep.FieldsRemoved) == 0 && !bytes.Equal(in, out) {
		t.Fatalf("the output differs from the input although nothing is reported as removed")
	}
}

func mustContain(t testing.TB, haystack []string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if !slices.ContainsFunc(haystack, func(s string) bool { return strings.Contains(s, needle) }) {
			t.Errorf("%q not found in %q", needle, haystack)
		}
	}
}

func mustNotLeak(t testing.TB, out []byte, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if bytes.Contains(out, []byte(secret)) {
			t.Errorf("output still contains %q", secret)
		}
	}
}

// buildEXIF returns a TIFF structure as cameras write it: a make, the
// orientation (0 leaves the tag out) and a GPS position.
func buildEXIF(order binary.ByteOrder, orientation int) []byte {
	const camera = "SecretCam 9000\x00"
	entries := 2
	if orientation != 0 {
		entries = 3
	}
	ifdSize := 2 + 12*entries + 4
	makeOffset := 8 + ifdSize
	gpsOffset := makeOffset + len(camera) + len(camera)%2

	var b bytes.Buffer
	if order == binary.LittleEndian {
		b.WriteString("II")
	} else {
		b.WriteString("MM")
	}
	put16 := func(v uint16) { _ = binary.Write(&b, order, v) }
	put32 := func(v uint32) { _ = binary.Write(&b, order, v) }
	put16(42)
	put32(8)

	put16(uint16(entries))
	put16(0x010F) // Make
	put16(2)
	put32(uint32(len(camera)))
	put32(uint32(makeOffset))
	if orientation != 0 {
		put16(exifOrientationTag)
		put16(exifTypeShort)
		put32(1)
		put16(uint16(orientation))
		put16(0)
	}
	put16(0x8825) // GPS IFD pointer
	put16(4)
	put32(1)
	put32(uint32(gpsOffset))
	put32(0)

	b.WriteString(camera)
	if b.Len()%2 == 1 {
		b.WriteByte(0)
	}
	put16(1)
	put16(0x0001) // GPSLatitudeRef
	put16(2)
	put32(2)
	b.WriteString("N\x00\x00\x00")
	put32(0)
	b.WriteString("GPS-51.5074N-0.1278W")
	return b.Bytes()
}

const sampleXMP = `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF><rdf:Description dc:creator="Secret Author"/></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`

func TestDetectFormat(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want Format
	}{
		{"empty", nil, FormatUnknown},
		{"short", []byte{0xFF, 0xD8}, FormatUnknown},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, FormatJPEG},
		{"png", append(bytes.Clone(pngSignature), 0, 0, 0, 13), FormatPNG},
		{"webp", []byte("RIFF\x04\x00\x00\x00WEBP"), FormatWebP},
		{"wav", []byte("RIFF\x04\x00\x00\x00WAVE"), FormatWAV},
		{"avi is not handled", []byte("RIFF\x04\x00\x00\x00AVI "), FormatUnknown},
		{"pdf", []byte("%PDF-1.7\n"), FormatPDF},
		{"plain text", []byte("just some text, nothing else"), FormatUnknown},
		{"utf-16 little-endian text", append([]byte{0xFF, 0xFE}, bytes.Repeat([]byte{'h', 0, 'i', 0}, 400)...), FormatUnknown},
		{"utf-16 big-endian text", append([]byte{0xFE, 0xFF}, bytes.Repeat([]byte{0, 'h', 0, 'i'}, 400)...), FormatUnknown},
		{"0xFF filler", bytes.Repeat([]byte{0xFF}, 4096), FormatUnknown},
		{"aac adts", append([]byte{0xFF, 0xF1, 0x50, 0x80, 0x02, 0x1F, 0xFC}, make([]byte, 400)...), FormatUnknown},
	} {
		if got := DetectFormat(tc.data); got != tc.want {
			t.Errorf("DetectFormat(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestScrubUnsupportedFormat(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("not a recognised file format at all"), {0xFF, 0xFE, 'h', 0, 'i', 0}} {
		out, rep, err := Scrub(data)
		if !errors.Is(err, ErrUnsupportedFormat) || out != nil {
			t.Fatalf("Scrub(%q) = (%v, %v), want ErrUnsupportedFormat and no data", data, out, err)
		}
		if rep.Format != FormatUnknown || rep.Complete || rep.FieldsRemoved == nil || rep.Warnings == nil || rep.Kept == nil {
			t.Fatalf("report for a failure = %+v", rep)
		}
	}
}

// The report crosses the WASM boundary as JSON: the lists must always be
// arrays, and both spellings of completeness must be derivable.
func TestReportJSON(t *testing.T) {
	_, rep := mustScrub(t, wrapJPEG(jpegSegmentBytes(jpegCOM, []byte("hello"))))
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"format", "originalSize", "scrubbedSize", "bytesRemoved", "metadataBytesCleared", "fieldsRemoved", "entries", "kept", "keptEntries", "warnings", "complete"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("report JSON lacks %q: %s", key, raw)
		}
	}
	for _, key := range []string{"fieldsRemoved", "entries", "kept", "keptEntries", "warnings"} {
		if _, ok := decoded[key].([]any); !ok {
			t.Errorf("%q is %T, want an array: %s", key, decoded[key], raw)
		}
	}
	if decoded["complete"] != true || rep.Incomplete() {
		t.Errorf("a fully cleaned file must report complete: %s", raw)
	}
}

func TestReportListsAreBounded(t *testing.T) {
	var rep Report
	for i := range 10 * maxReportEntries {
		rep.removed("field %d", i)
		rep.kept("kept")
		rep.warn("warning %d", i%3)
	}
	if len(rep.FieldsRemoved) != maxReportEntries || len(rep.Kept) != maxReportEntries || len(rep.Warnings) != maxReportEntries {
		t.Fatalf("lists grew to %d, %d, %d", len(rep.FieldsRemoved), len(rep.Kept), len(rep.Warnings))
	}
	if got := countRepeats([]string{"a", "b", "a", "a"}); !slices.Equal(got, []string{"a ×3", "b"}) {
		t.Errorf("countRepeats = %q", got)
	}
	if got := unique(nil); got == nil || len(got) != 0 {
		t.Errorf("unique(nil) = %#v, want an empty non-nil slice", got)
	}
}

func TestSameBytes(t *testing.T) {
	a := []byte("0123456789")
	b := []byte("xx01234xx56789")
	if !sameBytes(a, []span{{0, 5}, {5, 10}}, b, []span{{2, 7}, {9, 14}}) {
		t.Error("equal content split differently must compare equal")
	}
	if !sameBytes(a, []span{{0, 10}}, b, []span{{2, 4}, {4, 4}, {4, 7}, {9, 14}}) {
		t.Error("empty spans must be skipped")
	}
	if sameBytes(a, []span{{0, 10}}, b, []span{{2, 7}}) || sameBytes(a, []span{{0, 4}}, b, []span{{2, 7}}) {
		t.Error("different lengths must not compare equal")
	}
	if sameBytes(a, []span{{0, 5}}, b, []span{{3, 8}}) {
		t.Error("different bytes must not compare equal")
	}
	if !sameBytes(a, nil, b, nil) || sameBytes(a, []span{{0, 1}}, b, nil) {
		t.Error("empty selections")
	}
}

// The in-place check is the last line of defence for MP4 and PDF: it must
// catch any byte that changed outside a declared range, and any declared
// range that reaches into protected data.
func TestInPlaceVerification(t *testing.T) {
	orig := []byte("AAAAAAAAAABBBBBBBBBBCCCCCCCCCC")

	edit := newInPlaceEdit(orig)
	edit.fill(10, 20, ' ')
	edit.write(2, []byte("AZ"))
	if changed, err := edit.verify(orig, []span{{20, 30}}); err != nil || changed != 11 {
		t.Fatalf("valid edit: changed=%d err=%v, want 11 changed bytes", changed, err)
	}

	stray := newInPlaceEdit(orig)
	stray.fill(10, 20, ' ')
	stray.out[25] = 'x' // changed behind the editor's back
	if _, err := stray.verify(orig, nil); !errors.Is(err, errVerification) {
		t.Fatalf("stray change err = %v, want errVerification", err)
	}

	for _, protected := range [][]span{{{15, 16}}, {{0, 11}}, {{19, 30}}, {{0, 30}}} {
		reach := newInPlaceEdit(orig)
		reach.fill(10, 20, ' ')
		if _, err := reach.verify(orig, protected); !errors.Is(err, errVerification) {
			t.Fatalf("edit reaching into %v err = %v, want errVerification", protected, err)
		}
	}
	for _, protected := range [][]span{{{0, 10}}, {{20, 30}}, {{0, 10}, {20, 30}}} {
		ok := newInPlaceEdit(orig)
		ok.fill(10, 20, ' ')
		if _, err := ok.verify(orig, protected); err != nil {
			t.Fatalf("edit next to %v err = %v", protected, err)
		}
	}

	resized := newInPlaceEdit(orig)
	resized.out = resized.out[:20]
	if _, err := resized.verify(orig, nil); !errors.Is(err, errVerification) {
		t.Fatalf("resized output err = %v, want errVerification", err)
	}
}

func TestEXIFOrientation(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		for orientation := 0; orientation <= 9; orientation++ {
			want := orientation
			if orientation < 2 || orientation > 8 {
				want = 0 // 1 is the default and anything else is invalid
			}
			if got := exifOrientation(buildEXIF(order, orientation)); got != want {
				t.Errorf("%v orientation %d read as %d, want %d", order, orientation, got, want)
			}
		}
	}
	for v := 2; v <= 8; v++ {
		minimal := minimalTIFF(v)
		if len(minimal) != 26 || exifOrientation(minimal) != v {
			t.Errorf("minimalTIFF(%d) is %d bytes and reads back as %d", v, len(minimal), exifOrientation(minimal))
		}
	}
	for _, bad := range [][]byte{nil, []byte("II"), []byte("XX*\x00\x08\x00\x00\x00"), []byte("II*\x00\xFF\xFF\xFF\xFF"), []byte("MM\x00\x2A\x00\x00\x00\x08\xFF\xFF")} {
		if got := exifOrientation(bad); got != 0 {
			t.Errorf("exifOrientation(%q) = %d, want 0", bad, got)
		}
	}
}

// goldenInputs lists the files in testdata/golden that are inputs: every
// file that is neither a recorded output nor a recorded report.
func goldenInputs(t testing.TB) []string {
	t.Helper()
	all, err := filepath.Glob("testdata/golden/*")
	if err != nil {
		t.Fatal(err)
	}
	var inputs []string
	for _, path := range all {
		if ext := filepath.Ext(path); ext != ".json" && ext != ".md" && !strings.Contains(filepath.Base(path), ".scrubbed.") {
			inputs = append(inputs, path)
		}
	}
	return inputs
}

// TestGolden scrubs real files, most of them written by a browser or by
// Ghostscript, and compares the output and the report with the ones recorded
// next to each input: name.ext is scrubbed to name.scrubbed.ext and reported
// in name.json. Run "go test -run TestGolden -update" after an intended
// change, and look at the difference before committing it.
func TestGolden(t *testing.T) {
	inputs := goldenInputs(t)
	if len(inputs) < 8 {
		t.Fatalf("found %d golden inputs, expected at least 8", len(inputs))
	}
	seen := map[Format]bool{}
	for _, input := range inputs {
		ext := filepath.Ext(input)
		base := strings.TrimSuffix(input, ext)
		t.Run(filepath.Base(input), func(t *testing.T) {
			data, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			out, rep := mustScrub(t, data)
			seen[rep.Format] = true
			report, err := json.MarshalIndent(rep, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			report = append(report, '\n')

			outPath, reportPath := base+".scrubbed"+ext, base+".json"
			if *update {
				if err := os.WriteFile(outPath, out, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(reportPath, report, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			wantOut, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatal(err)
			}
			wantReport, err := os.ReadFile(reportPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out, wantOut) {
				t.Errorf("output differs from %s (%d vs %d bytes)", outPath, len(out), len(wantOut))
			}
			if !bytes.Equal(report, wantReport) {
				t.Errorf("report differs from %s:\n%s", reportPath, report)
			}
		})
	}
	for _, format := range []Format{FormatJPEG, FormatPNG, FormatWebP, FormatMP4, FormatMP3, FormatWAV, FormatPDF} {
		if !seen[format] {
			t.Errorf("no golden file covers %s", format)
		}
	}
}

func FuzzScrub(f *testing.F) {
	for _, input := range goldenInputs(f) {
		if data, err := os.ReadFile(input); err == nil {
			f.Add(data)
		}
	}
	f.Add([]byte{0xFF, 0xD8, 0xFF, 0xD9})
	f.Add(append(bytes.Clone(pngSignature), "\x00\x00\x00\x00IEND\xae\x42\x60\x82"...))
	f.Add([]byte("RIFF\x04\x00\x00\x00WEBP"))
	f.Add([]byte("RIFF\x04\x00\x00\x00WAVE"))
	f.Add([]byte("ID3\x04\x00\x00\x00\x00\x00\x00\xFF\xFB\x90\x00"))
	f.Add([]byte("\x00\x00\x00\x10ftypisom\x00\x00\x00\x00\x00\x00\x00\x08moov"))
	f.Add([]byte("%PDF-1.4\n1 0 obj\n<< /Title (x) >>\nendobj\ntrailer\n<< /Info 1 0 R >>\n%%EOF\n"))
	f.Add(buildSampleGIF(true))
	f.Add([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><!-- hi --><title>t</title><rect width="1" height="1"/></svg>`))
	f.Add(buildSampleTIFF(littleEndian))
	f.Add(buildSampleTIFF(bigEndian))
	f.Add(buildSampleHEIF("heic", false))
	f.Add(buildSampleHEIF("avif", true))
	flacSample, _ := buildSampleFLAC()
	f.Add(flacSample)
	mkvSample, _, _ := buildSampleMKV("matroska")
	f.Add(mkvSample)
	webmSample, _, _ := buildSampleMKV("webm")
	f.Add(webmSample)

	f.Fuzz(func(t *testing.T, data []byte) {
		in := bytes.Clone(data)
		out, rep, err := Scrub(data)
		if !bytes.Equal(in, data) {
			t.Fatal("Scrub modified its input")
		}
		if err != nil {
			if out != nil {
				t.Fatal("Scrub returned data together with an error")
			}
			// The self-check must never be what stops a scrub: it firing
			// means the scrubber itself produced a wrong result.
			if errors.Is(err, errVerification) {
				t.Fatalf("self-check failed on fuzz input: %v", err)
			}
			return
		}
		checkReport(t, data, out, rep)

		again, rep2, err := Scrub(out)
		if err != nil {
			t.Fatalf("scrubbed output is rejected: %v", err)
		}
		if !bytes.Equal(again, out) {
			t.Fatalf("not idempotent: %d -> %d bytes on the second pass", len(out), len(again))
		}
		if len(rep2.FieldsRemoved) != 0 || rep2.MetadataBytesCleared != 0 {
			t.Fatalf("second pass still removed %q (%d bytes)", rep2.FieldsRemoved, rep2.MetadataBytesCleared)
		}
		if !slices.Equal(rep2.Kept, rep.Kept) {
			t.Fatalf("second pass keeps %q, the first kept %q", rep2.Kept, rep.Kept)
		}
		for _, warning := range rep2.Warnings {
			if !slices.Contains(rep.Warnings, warning) {
				t.Fatalf("second pass has a new warning %q", warning)
			}
		}
	})
}

// Short names for the two byte orders used all over these tests.
var (
	bigEndian    = binary.BigEndian
	littleEndian = binary.LittleEndian
)
