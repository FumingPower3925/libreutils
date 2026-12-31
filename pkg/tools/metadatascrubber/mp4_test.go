package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func isoBox(kind string, payload ...[]byte) []byte {
	body := bytes.Join(payload, nil)
	out := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(out, uint32(8+len(body)))
	copy(out[4:], kind)
	return append(out, body...)
}

// isoLargeBox writes a box with a 64-bit size field.
func isoLargeBox(kind string, payload ...[]byte) []byte {
	body := bytes.Join(payload, nil)
	out := make([]byte, 16, 16+len(body))
	binary.BigEndian.PutUint32(out, 1)
	copy(out[4:], kind)
	binary.BigEndian.PutUint64(out[8:], uint64(16+len(body)))
	return append(out, body...)
}

func mp4FileType(major string, compatible ...string) []byte {
	return isoBox("ftyp", []byte(major), []byte{0, 0, 2, 0}, []byte(strings.Join(compatible, "")))
}

// mp4Header builds an mvhd, tkhd or mdhd payload with recognisable times.
func mp4Header(version byte) []byte {
	if version == 1 {
		out := []byte{1, 0, 0, 0}
		out = append(out, 0, 0, 0, 0, 0xE1, 0x11, 0x22, 0x33) // creation_time
		out = append(out, 0, 0, 0, 0, 0xE1, 0x44, 0x55, 0x66) // modification_time
		return append(out, 0, 0, 0x03, 0xE8, 0, 0, 0, 0, 0, 0, 0x13, 0x88)
	}
	out := []byte{0, 0, 0, 0}
	out = append(out, 0xE1, 0x11, 0x22, 0x33) // creation_time
	out = append(out, 0xE1, 0x44, 0x55, 0x66) // modification_time
	return append(out, 0, 0, 0x03, 0xE8, 0, 0, 0x13, 0x88)
}

func mp4Handler(kind string) []byte {
	return isoBox("hdlr", []byte{0, 0, 0, 0, 0, 0, 0, 0}, []byte(kind), make([]byte, 12), []byte("Handler\x00"))
}

func mp4SampleTable(format string, chunkOffset uint32) []byte {
	entry := isoBox(format, make([]byte, 8))
	stsd := isoBox("stsd", []byte{0, 0, 0, 0, 0, 0, 0, 1}, entry)
	stco := isoBox("stco", []byte{0, 0, 0, 0, 0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, chunkOffset))
	return isoBox("stbl", stsd, stco)
}

func mp4Track(handler, format string, chunkOffset uint32, extra ...[]byte) []byte {
	media := isoBox("mdia", isoBox("mdhd", mp4Header(0)), mp4Handler(handler), isoBox("minf", mp4SampleTable(format, chunkOffset)))
	return isoBox("trak", append([][]byte{isoBox("tkhd", mp4Header(1)), media}, extra...)...)
}

const mp4XMPUUID = "be7acfcb97a942e89c71999491e3afac"

func mp4UUID(id, payload string) []byte {
	raw, err := hex.DecodeString(id)
	if err != nil || len(raw) != 16 {
		panic("bad uuid in test")
	}
	return isoBox("uuid", raw, []byte(payload))
}

// freed returns what a stripped box must look like: the same size, type
// "free", and nothing but zeros inside.
func freed(box []byte) []byte {
	out := make([]byte, len(box))
	header := 8
	if binary.BigEndian.Uint32(box) == 1 {
		header = 16
	}
	copy(out, box[:header])
	copy(out[4:], "free")
	return out
}

func TestScrubMP4InPlace(t *testing.T) {
	media := []byte("MEDIA-SAMPLES-THAT-MUST-NOT-MOVE-OR-CHANGE")
	ftyp := mp4FileType("isom", "isom", "iso2", "avc1", "mp41")
	udta := isoBox("udta", isoBox("\xa9xyz", []byte("\x00\x12\x15\xc7+51.5074-000.1278/")), isoBox("meta", []byte("secret itunes tags")))
	trackUdta := isoBox("udta", []byte("secret track name"))
	moovMeta := isoBox("meta", []byte("secret quicktime keys: location"))
	padding := isoBox("free", []byte("secret remains of a deleted box"))
	xmp := mp4UUID(mp4XMPUUID, sampleXMP)

	build := func(udta, trackUdta, moovMeta, padding, xmp []byte, strip bool) []byte {
		mvhd, tkhdTrack := isoBox("mvhd", mp4Header(0)), mp4Track("vide", "avc1", 0, trackUdta)
		if strip {
			mvhd = isoBox("mvhd", append([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, mp4Header(0)[12:]...))
			tkhd := isoBox("tkhd", append(append([]byte{1, 0, 0, 0}, make([]byte, 16)...), mp4Header(1)[20:]...))
			mdhd := isoBox("mdhd", append([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, mp4Header(0)[12:]...))
			tkhdTrack = isoBox("trak", tkhd, isoBox("mdia", mdhd, mp4Handler("vide"), isoBox("minf", mp4SampleTable("avc1", 0))), trackUdta)
		}
		moov := isoBox("moov", mvhd, tkhdTrack, udta, moovMeta)
		return bytes.Join([][]byte{ftyp, moov, padding, xmp, isoBox("mdat", media)}, nil)
	}

	in := build(udta, trackUdta, moovMeta, padding, xmp, false)
	want := build(freed(udta), freed(trackUdta), freed(moovMeta), freed(padding), freed(xmp), true)

	out, rep := mustScrub(t, in)
	if !bytes.Equal(out, want) {
		t.Fatalf("unexpected output:\n got %q\nwant %q", out, want)
	}
	if len(out) != len(in) || rep.BytesRemoved != 0 {
		t.Fatalf("the file changed size: %d -> %d", len(in), len(out))
	}
	// Nothing moved, so the media is where the sample table says it is.
	if i := bytes.Index(in, media); i < 0 || !bytes.Equal(out[i:i+len(media)], media) {
		t.Fatal("the media data moved or changed")
	}
	mustNotLeak(t, out, "secret", "Secret", "51.5074", "xpacket", "\xe1\x11\x22\x33", "\xe1\x44\x55\x66")
	mustContain(t, rep.FieldsRemoved,
		"moov/mvhd (creation and modification time)", "moov/trak/tkhd (creation and modification time)",
		"moov/trak/mdia/mdhd (creation and modification time)", "moov/trak/udta", "moov/udta", "moov/meta",
		"free (leftover data in padding)", "uuid (XMP)")
	if !rep.Complete || len(rep.Kept) != 0 || rep.MetadataBytesCleared == 0 {
		t.Errorf("report = %+v", rep)
	}
}

func TestScrubMP4BoxSizes(t *testing.T) {
	ftyp := mp4FileType("mp42", "mp42", "isom")
	moov := isoBox("moov", isoBox("mvhd", mp4Header(1)))

	// 64-bit sizes: the header keeps its 16 bytes when a box is freed.
	bigUdta := isoLargeBox("udta", []byte("secret in a 64-bit box"))
	in := bytes.Join([][]byte{ftyp, isoLargeBox("moov", isoBox("mvhd", mp4Header(0)), bigUdta), isoLargeBox("mdat", []byte("media"))}, nil)
	out, rep := mustScrub(t, in)
	if i := bytes.Index(in, bigUdta); !bytes.Equal(out[i:i+len(bigUdta)], freed(bigUdta)) {
		t.Fatalf("64-bit box was not freed in place: %q", out[i:i+len(bigUdta)])
	}
	mustContain(t, rep.FieldsRemoved, "moov/udta")

	// A size of 0 means "to the end of the file".
	last := isoBox("mdat", []byte("media to the end"))
	binary.BigEndian.PutUint32(last, 0)
	in = bytes.Join([][]byte{ftyp, moov, last}, nil)
	out, _ = mustScrub(t, in)
	if !bytes.HasSuffix(out, []byte("media to the end")) {
		t.Fatal("box running to the end of the file was not handled")
	}
	lastMeta := isoBox("udta", []byte("secret to the end"))
	binary.BigEndian.PutUint32(lastMeta, 0)
	out, _ = mustScrub(t, bytes.Join([][]byte{ftyp, moov, lastMeta}, nil))
	mustNotLeak(t, out, "secret")

	// Zero bytes after the last box are padding; anything else is reported.
	_, rep = mustScrub(t, append(bytes.Join([][]byte{ftyp, moov}, nil), 0, 0, 0))
	if !rep.Complete {
		t.Errorf("zero padding after the last box must not warn: %q", rep.Warnings)
	}
	in = append(bytes.Join([][]byte{ftyp, moov}, nil), "junk"...)
	out, rep = mustScrub(t, in)
	if rep.Complete || !bytes.HasSuffix(out, []byte("junk")) {
		t.Errorf("unreadable trailing bytes must be kept and reported: %q", rep.Warnings)
	}
	mustContain(t, rep.Warnings, "4 bytes after the last readable box")

	// A size that would wrap around when added to the offset.
	wrap := isoLargeBox("udta", []byte("x"))
	binary.BigEndian.PutUint64(wrap[8:], 0xFFFFFFFFFFFFFFF0)
	for name, child := range map[string][]byte{
		"64-bit size that wraps": wrap,
		"size below the header":  {0, 0, 0, 4, 'u', 'd', 't', 'a'},
		"size past the parent":   {0, 0, 1, 0, 'u', 'd', 't', 'a'},
		"truncated header":       {0, 0, 0},
		"truncated mvhd":         isoBox("mvhd", []byte{0, 0, 0, 0, 1, 2}),
	} {
		in := bytes.Join([][]byte{ftyp, isoBox("moov", child)}, nil)
		if out, _, err := Scrub(in); !errors.Is(err, ErrMalformedFile) || out != nil {
			t.Errorf("%s: err = %v, want ErrMalformedFile", name, err)
		}
	}

	// An unknown header version is left alone rather than guessed at.
	odd := isoBox("mvhd", append([]byte{9, 0, 0, 0}, "unknown layout, not touched"...))
	in = bytes.Join([][]byte{ftyp, isoBox("moov", odd)}, nil)
	if out, _ := mustScrub(t, in); !bytes.Equal(out, in) {
		t.Error("an mvhd of unknown version was modified")
	}
}

func TestScrubMP4NestingLimit(t *testing.T) {
	nest := func(depth int) []byte {
		box := isoBox("udta", []byte("secret"))
		for range depth {
			box = isoBox("trak", box)
		}
		return bytes.Join([][]byte{mp4FileType("isom"), isoBox("moov", box)}, nil)
	}
	if out, _ := mustScrub(t, nest(mp4MaxDepth-2)); bytes.Contains(out, []byte("secret")) {
		t.Error("metadata at an allowed depth was not removed")
	}
	if out, _, err := Scrub(nest(mp4MaxDepth + 5)); !errors.Is(err, ErrMalformedFile) || out != nil {
		t.Errorf("deep nesting err = %v, want ErrMalformedFile", err)
	}
}

func TestScrubMP4UUIDBoxes(t *testing.T) {
	ftyp, moov := mp4FileType("isom"), isoBox("moov", isoBox("mvhd", make([]byte, 100)))
	spherical := mp4UUID("ffcc8263f8554a938814587a02521fdd", "<rdf:SphericalVideo>true</rdf:SphericalVideo>")
	protection := mp4UUID("d08a4f1810f34a82b6c832d8aba183d3", "protection system header")
	unknown := mp4UUID("00112233445566778899aabbccddeeff", "who knows what this is")
	exif := mp4UUID(hex.EncodeToString([]byte("JpgTiffExif->JP2")), "secret exif")
	iptc := mp4UUID("33c7a4d2b81d4723a0baf1a3e097ad38", "secret iptc")
	sony := mp4UUID("55534d5421d24fcebb88695cfac9c740", "secret sony metadata")
	short := isoBox("uuid", []byte("tiny"))

	in := bytes.Join([][]byte{ftyp, moov, spherical, protection, unknown, exif, iptc, sony, short}, nil)
	out, rep := mustScrub(t, in)
	want := bytes.Join([][]byte{ftyp, moov, spherical, protection, unknown, freed(exif), freed(iptc), freed(sony), short}, nil)
	if !bytes.Equal(out, want) {
		t.Fatalf("unexpected output:\n got %q\nwant %q", out, want)
	}
	mustContain(t, rep.FieldsRemoved, "uuid (EXIF)", "uuid (IPTC)", "uuid (Sony user metadata)")
	mustContain(t, rep.Kept, "Spherical video description", "uuid box 00112233445566778899aabbccddeeff")
	mustContain(t, rep.Warnings, "unrecognised uuid box (00112233445566778899aabbccddeeff)")
	if rep.Complete || len(rep.Warnings) != 1 || len(rep.Kept) != 2 {
		t.Errorf("only the unknown box should warn: kept %q, warnings %q", rep.Kept, rep.Warnings)
	}
}

// GPS and sensor tracks are interleaved with the video. They cannot be cut
// out in place, so the user has to be told that they are still there.
func TestScrubMP4TimedMetadataWarning(t *testing.T) {
	ftyp := mp4FileType("mp42", "mp42", "isom")
	mvhd := isoBox("mvhd", make([]byte, 100))
	video := mp4Track("vide", "avc1", 0)

	for format, phrase := range map[string]string{
		"gpmd": "GoPro telemetry", "camm": "camera motion", "mebx": "timed metadata", "rtmd": "recording metadata",
		"djmd": "drone flight telemetry", "dbgi": "drone debug telemetry",
	} {
		in := bytes.Join([][]byte{ftyp, isoBox("moov", mvhd, video, mp4Track("data", format, 0)), isoBox("mdat", []byte("m"))}, nil)
		_, rep := mustScrub(t, in)
		if rep.Complete || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], phrase) || !strings.Contains(rep.Warnings[0], "Track 2") {
			t.Errorf("%s: warnings = %q", format, rep.Warnings)
		}
	}

	// The handler type alone gives a metadata track away.
	in := bytes.Join([][]byte{ftyp, isoBox("moov", mvhd, video, mp4Track("meta", "xyz1", 0))}, nil)
	if _, rep := mustScrub(t, in); rep.Complete || !strings.Contains(strings.Join(rep.Warnings, " "), "Track 2 records timed metadata") {
		t.Errorf("metadata handler: warnings = %q", rep.Warnings)
	}

	// Ordinary video and audio tracks do not warn.
	in = bytes.Join([][]byte{ftyp, isoBox("moov", mvhd, video, mp4Track("soun", "mp4a", 0))}, nil)
	if _, rep := mustScrub(t, in); !rep.Complete {
		t.Errorf("plain tracks warned: %q", rep.Warnings)
	}

	in = bytes.Join([][]byte{ftyp, isoBox("moov", isoBox("cmov", []byte("compressed")))}, nil)
	if _, rep := mustScrub(t, in); rep.Complete || !strings.Contains(rep.Warnings[0], "compressed") {
		t.Errorf("compressed movie header: warnings = %q", rep.Warnings)
	}
}

func TestScrubMP4Fragments(t *testing.T) {
	ftyp := mp4FileType("iso5", "iso5", "dash")
	moov := isoBox("moov", isoBox("mvhd", make([]byte, 100)), isoBox("mvex", isoBox("trex", make([]byte, 24))))
	fragmentMeta := isoBox("udta", []byte("secret fragment note"))
	traf := isoBox("traf", isoBox("tfhd", make([]byte, 8)), isoBox("trun", make([]byte, 16)), isoBox("meta", []byte("secret traf meta")))
	moof := isoBox("moof", isoBox("mfhd", make([]byte, 8)), traf, fragmentMeta)
	in := bytes.Join([][]byte{ftyp, moov, moof, isoBox("mdat", []byte("fragment one")), moof, isoBox("mdat", []byte("fragment two"))}, nil)

	out, rep := mustScrub(t, in)
	mustNotLeak(t, out, "secret")
	mustContain(t, rep.FieldsRemoved, "moof/traf/meta ×2", "moof/udta ×2")
	if !bytes.Contains(out, []byte("fragment one")) || !bytes.Contains(out, []byte("fragment two")) {
		t.Fatal("fragment media was changed")
	}
}

// HEIC and AVIF route to their dedicated in-place scrubbers (refusing
// malformed meta boxes cleanly), while CR3 camera raw stays unsupported.
func TestISOImageContainersRouting(t *testing.T) {
	picture := isoBox("meta", []byte("item locations and the coded image"))
	for _, tc := range []struct {
		brands []string
		want   Format
	}{
		{[]string{"heic", "mif1", "heic"}, FormatHEIC},
		{[]string{"heix", "mif1"}, FormatHEIC},
		{[]string{"mif1", "mif1", "heic"}, FormatHEIC},
		{[]string{"msf1", "hevc"}, FormatHEIC},
		{[]string{"avif", "avif", "mif1", "miaf"}, FormatAVIF},
		{[]string{"avis", "avis", "msf1"}, FormatAVIF},
		{[]string{"hevx"}, FormatHEIC},
		{[]string{"heim"}, FormatHEIC},
		{[]string{"heis"}, FormatHEIC},
		{[]string{"hevm"}, FormatHEIC},
		{[]string{"hevs"}, FormatHEIC},
		{[]string{"isom", "isom", "heic"}, FormatHEIC},
	} {
		in := bytes.Join([][]byte{mp4FileType(tc.brands[0], tc.brands[1:]...), picture}, nil)
		if got := DetectFormat(in); got != tc.want {
			t.Errorf("brands %v detected as %q, want %q", tc.brands, got, tc.want)
		}
		if out, _, err := Scrub(in); !errors.Is(err, ErrMalformedFile) || out != nil {
			t.Fatalf("brands %v with invalid meta: err = %v, want ErrMalformedFile", tc.brands, err)
		}
	}

	cr3 := bytes.Join([][]byte{mp4FileType("crx ", "crx ", "isom"), picture}, nil)
	if got := DetectFormat(cr3); got != FormatUnknown {
		t.Errorf("CR3 detected as %q, want unknown", got)
	}
	if out, _, err := Scrub(cr3); !errors.Is(err, ErrUnsupportedFormat) || out != nil || !strings.Contains(err.Error(), "camera raw") {
		t.Fatalf("CR3: err = %v, want ErrUnsupportedFormat mentioning camera raw", err)
	}
}

func TestMP4BrandRouting(t *testing.T) {
	moov := isoBox("moov", isoBox("mvhd", make([]byte, 100)))
	for _, brands := range [][]string{
		{"isom"}, {"iso2"}, {"iso3"}, {"iso4"}, {"iso5"}, {"iso6"}, {"mp41"}, {"mp42"}, {"avc1"}, {"M4A "}, {"M4V "}, {"M4B "}, {"M4P "},
		{"qt  "}, {"3gp4"}, {"3gp6"}, {"3g2a"}, {"dash"}, {"msdh"}, {"f4v "}, {"mmp4"},
		{"XAVC", "mp42"}, // an unknown major brand with a known compatible one
	} {
		in := append(mp4FileType(brands[0], brands[1:]...), moov...)
		if DetectFormat(in) != FormatMP4 {
			t.Errorf("brands %v not detected as MP4", brands)
		}
	}
	for _, brands := range [][]string{{"jp2 "}, {"XXXX", "YYYY"}, {"mjp2"}} {
		in := append(mp4FileType(brands[0], brands[1:]...), moov...)
		if out, _, err := Scrub(in); DetectFormat(in) != FormatUnknown || !errors.Is(err, ErrUnsupportedFormat) || out != nil ||
			strings.Contains(err.Error(), "HEIC") {
			t.Errorf("brands %v: detected %q, err %v", brands, DetectFormat(in), err)
		}
	}
	// The minor version field is not a brand.
	minor := isoBox("ftyp", []byte("XXXX"), []byte("heic"), []byte("YYYY"))
	if classifyISOBMFF(minor) != isoOther {
		t.Error("the minor version was read as a brand")
	}
	for _, bad := range [][]byte{nil, []byte("\x00\x00\x00\x10ftyp"), []byte("\x00\x00\x00\x08ftypisom\x00\x00\x00\x00"), []byte("\x00\x00\xff\xffftypisom\x00\x00\x00\x00"), isoBox("moov", make([]byte, 16))} {
		if classifyISOBMFF(bad) != isoNone {
			t.Errorf("%q classified as an ISO file", bad)
		}
	}
}

// A file without a movie header may keep its content in the meta box, so it
// is kept, and said to be kept.
func TestScrubMP4KeepsMetaWithoutMoov(t *testing.T) {
	meta := isoBox("meta", []byte("the only description of this file"))
	in := bytes.Join([][]byte{mp4FileType("mp42"), meta, isoBox("mdat", []byte("data"))}, nil)
	out, rep := mustScrub(t, in)
	if !bytes.Equal(out, in) {
		t.Fatal("a top-level meta box was removed from a file without a movie header")
	}
	if rep.Complete || len(rep.Kept) != 1 || rep.Kept[0] != "meta box" {
		t.Errorf("report = %+v", rep)
	}

	withMoov := bytes.Join([][]byte{mp4FileType("mp42"), isoBox("moov", isoBox("mvhd", make([]byte, 100))), meta}, nil)
	out, rep = mustScrub(t, withMoov)
	if bytes.Contains(out, []byte("the only description")) || !rep.Complete {
		t.Errorf("with a movie header the top-level meta box is metadata: %+v", rep)
	}
}
