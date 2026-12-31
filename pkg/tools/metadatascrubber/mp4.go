package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	// mp4MaxDepth bounds how deeply boxes may nest.
	mp4MaxDepth = 32
	// mp4MaxBoxes bounds the number of boxes examined in one file.
	mp4MaxBoxes = 2_000_000
)

type isoClass int

const (
	isoNone  isoClass = iota // not an ISO base media file
	isoVideo                 // MP4, MOV, M4A, 3GP and relatives
	isoHEIC                  // HEIC, HEIF image containers
	isoAVIF                  // AVIF image containers
	isoRaw                   // CR3 and similar proprietary raw containers
	isoOther                 // an ISO base media file of a kind not handled
)

// mp4Brands are the ftyp brands of movie and audio files, which keep their
// samples in mdat and their metadata in boxes that can be blanked.
var mp4Brands = map[string]bool{
	"isom": true, "iso2": true, "iso3": true, "iso4": true, "iso5": true, "iso6": true,
	"mp41": true, "mp42": true, "avc1": true,
	"M4A ": true, "M4V ": true, "M4B ": true, "M4P ": true, "qt  ": true,
	"dash": true, "msdh": true, "f4v ": true, "mmp4": true,
}

var heicBrands = map[string]bool{
	"heic": true, "heix": true, "hevc": true, "hevx": true, "heim": true, "heis": true, "hevm": true, "hevs": true,
	"mif1": true, "msf1": true,
}

var avifBrands = map[string]bool{
	"avif": true, "avis": true,
}

// classifyISOBMFF reads the major and compatible brands of a leading ftyp box.
func classifyISOBMFF(data []byte) isoClass {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return isoNone
	}
	size := uint64(binary.BigEndian.Uint32(data[:4]))
	if size < 16 || size > uint64(len(data)) {
		return isoNone
	}
	class := isoOther
	hasMif := false
	for pos := 8; pos+4 <= int(size); pos += 4 {
		if pos == 12 {
			continue // minor_version, not a brand
		}
		brand := string(data[pos : pos+4])
		switch {
		case brand == "crx ":
			return isoRaw
		case avifBrands[brand]:
			return isoAVIF
		case brand == "mif1" || brand == "msf1":
			hasMif = true
		case heicBrands[brand]:
			return isoHEIC
		case mp4Brands[brand], strings.HasPrefix(brand, "3gp"), strings.HasPrefix(brand, "3g2"):
			class = isoVideo
		}
	}
	if hasMif {
		return isoHEIC
	}
	return class
}

// uuid boxes known to hold nothing but descriptive metadata.
var mp4MetadataUUIDs = map[string]string{
	"be7acfcb97a942e89c71999491e3afac": "XMP",
	"55534d5421d24fcebb88695cfac9c740": "Sony user metadata",
	"4a706754696666457869662d3e4a5032": "EXIF", // the ASCII text "JpgTiffExif->JP2"
	"33c7a4d2b81d4723a0baf1a3e097ad38": "IPTC",
}

// uuid boxes known to be needed for playback: protection, streaming and
// projection data. The value, when set, is reported in Report.Kept.
var mp4PlaybackUUIDs = map[string]string{
	"ffcc8263f8554a938814587a02521fdd": "Spherical video description",
	"a2394f525a9b4f14a2446c427c648df4": "",
	"d08a4f1810f34a82b6c832d8aba183d3": "",
	"8974dbce7be74c5184f97148f9882554": "",
	"6d1d9b0542d544e680e2141daff757b2": "",
	"d4807ef2ca3946958e5426cb9e46a79f": "",
	"50524f4621d24fcebb88695cfac9c740": "",
}

// mp4TimedMetadata maps the sample formats and handler types of tracks that
// record metadata over time. Such a track is interleaved with the video in
// mdat and cannot be removed without rebuilding the file.
var mp4TimedMetadata = map[string]string{
	"gpmd": "GoPro telemetry, including GPS",
	"camm": "camera motion and GPS data",
	"mebx": "timed metadata, often including location",
	"rtmd": "camera recording metadata",
	"djmd": "drone flight telemetry, including GPS",
	"dbgi": "drone debug telemetry",
	"meta": "timed metadata",
}

type mp4Box struct {
	kind   string
	start  int
	header int // 8, or 16 with a 64-bit size
	end    int
}

func readMP4Box(data []byte, pos, end int) (mp4Box, error) {
	if end-pos < 8 {
		return mp4Box{}, fmt.Errorf("%w: truncated box header at offset %d", ErrMalformedFile, pos)
	}
	b := mp4Box{kind: string(data[pos+4 : pos+8]), start: pos, header: 8}
	size := uint64(binary.BigEndian.Uint32(data[pos:]))
	switch size {
	case 0: // the box runs to the end of its container
		size = uint64(end - pos)
	case 1: // a 64-bit size follows the type
		if end-pos < 16 {
			return mp4Box{}, fmt.Errorf("%w: truncated 64-bit box size at offset %d", ErrMalformedFile, pos)
		}
		size = binary.BigEndian.Uint64(data[pos+8:])
		b.header = 16
	}
	// Compare against the remaining length so that a huge size cannot wrap.
	if size < uint64(b.header) || size > uint64(end-pos) {
		return mp4Box{}, fmt.Errorf("%w: box %q at offset %d has invalid size %d", ErrMalformedFile, printable(b.kind), pos, size)
	}
	b.end = pos + int(size)
	return b, nil
}

func printable(kind string) string {
	if isPrintableASCII([]byte(kind)) {
		return kind
	}
	return hex.EncodeToString([]byte(kind))
}

type mp4Scrubber struct {
	data   []byte
	edit   *inPlaceEdit
	rep    *Report
	media  []span // mdat payloads, which must come through untouched
	boxes  int
	tracks int
}

// scrubMP4 cleans an MP4 in place. Metadata boxes become free boxes of the
// same size with a zeroed body and timestamps are zeroed where they stand, so
// every box keeps its position and no sample offset has to be rewritten.
func scrubMP4(data []byte, rep *Report) ([]byte, error) {
	s := &mp4Scrubber{data: data, edit: newInPlaceEdit(data), rep: rep}

	// A top-level meta box is metadata in a movie, but in a file without a
	// moov box it may be the only description of the content.
	hasMoov := false
	end := 0
	for pos := 0; pos < len(data); {
		b, err := readMP4Box(data, pos, len(data))
		if err != nil {
			break
		}
		hasMoov = hasMoov || b.kind == "moov"
		pos, end = b.end, b.end
	}

	root := mp4Box{start: 0, end: end}
	if err := s.walk(root, "", 0, hasMoov); err != nil {
		return nil, err
	}
	if tail := data[end:]; len(bytes.TrimLeft(tail, "\x00")) > 0 {
		rep.warn("%d bytes after the last readable box could not be interpreted and were left as they are.", len(tail))
	}

	changed, err := s.edit.verify(data, s.media)
	if err != nil {
		return nil, err
	}
	rep.MetadataBytesCleared = changed
	return s.edit.out, nil
}

func (s *mp4Scrubber) walk(parent mp4Box, path string, depth int, hasMoov bool) error {
	if depth > mp4MaxDepth {
		return fmt.Errorf("%w: boxes are nested more than %d levels deep", ErrMalformedFile, mp4MaxDepth)
	}
	for pos := parent.start + parent.header; pos < parent.end; {
		b, err := readMP4Box(s.data, pos, parent.end)
		if err != nil {
			return err
		}
		if s.boxes++; s.boxes > mp4MaxBoxes {
			return fmt.Errorf("%w: more than %d boxes", ErrMalformedFile, mp4MaxBoxes)
		}
		pos = b.end
		name := strings.TrimPrefix(path+"/"+printable(b.kind), "/")
		body := span{b.start + b.header, b.end}

		switch b.kind {
		case "mdat":
			if depth == 0 {
				s.media = append(s.media, body)
			}
		case "udta":
			before := len(s.rep.Entries)
			extractMP4MetaContainer(s.data, body, 0, s.rep)
			if len(s.rep.Entries) == before && body.len() > 0 {
				s.rep.addEntry("Container", name, formatByteSummary("User data box", body.len()))
			}
			s.strip(b, name)
		case "meta":
			if depth == 0 && !hasMoov {
				s.rep.kept("meta box")
				s.rep.warn("This file has no movie header, so its meta box may describe the content itself. It was kept and may hold metadata.")
				continue
			}
			before := len(s.rep.Entries)
			if body.len() >= 12 {
				if _, err := readMP4Box(s.data, body.start+4, body.end); err == nil {
					extractMP4MetaContainer(s.data, span{body.start + 4, body.end}, 0, s.rep)
				} else {
					extractMP4MetaContainer(s.data, body, 0, s.rep)
				}
			}
			if len(s.rep.Entries) == before && body.len() > 0 {
				s.rep.addEntry("Container", name, formatByteSummary("Metadata box", body.len()))
			}
			s.strip(b, name)
		case "free", "skip":
			// Padding often holds the remains of metadata that an editor
			// "deleted" by renaming its box.
			if n := s.edit.fill(body.start, body.end, 0); n > 0 {
				s.rep.removed("%s (leftover data in padding)", name)
				s.rep.addEntry("Container", name+" padding", formatByteSummary("Non-zero padding cleared", n))
			}
		case "uuid":
			s.uuid(b, name)
		case "mvhd", "tkhd", "mdhd":
			if err := s.zeroTimes(b, name); err != nil {
				return err
			}
		case "hdlr":
			// handler_type follows version/flags and pre_defined.
			if strings.HasSuffix(path, "mdia") && body.len() >= 12 {
				s.timedMetadata(string(s.data[body.start+8 : body.start+12]))
			}
		case "stsd":
			s.sampleEntries(body)
		case "cmov":
			s.rep.warn("The movie header is compressed, so the metadata inside it could not be inspected or removed.")
		case "trak":
			s.tracks++
			fallthrough
		case "moov", "mdia", "minf", "stbl", "edts", "dinf", "mvex", "moof", "traf":
			if err := s.walk(b, name, depth+1, hasMoov); err != nil {
				return err
			}
		}
	}
	return nil
}

// strip turns b into a free box of the same size with a zeroed body.
func (s *mp4Scrubber) strip(b mp4Box, name string) {
	s.edit.write(b.start+4, []byte("free"))
	s.edit.fill(b.start+b.header, b.end, 0)
	s.rep.removed("%s", name)
}

func (s *mp4Scrubber) uuid(b mp4Box, name string) {
	if b.end-b.start-b.header < 16 {
		return
	}
	id := hex.EncodeToString(s.data[b.start+b.header : b.start+b.header+16])
	if label, ok := mp4MetadataUUIDs[id]; ok {
		payload := s.data[b.start+b.header+16 : b.end]
		switch label {
		case "XMP":
			extractXMP(payload, s.rep)
		case "EXIF":
			extractEXIF(payload, s.rep, false)
		case "IPTC":
			extractIPTC(payload, s.rep)
		default:
			s.rep.addEntry("Container", label, formatByteSummary("Removed UUID metadata", len(payload)))
		}
		s.strip(b, fmt.Sprintf("%s (%s)", name, label))
		return
	}
	if label, ok := mp4PlaybackUUIDs[id]; ok {
		if label != "" {
			s.rep.kept(label)
			s.rep.addKeptEntry("Container", label, "Preserved for playback")
		}
		return
	}
	s.rep.kept("uuid box " + id)
	s.rep.warn("An unrecognised uuid box (%s) was kept because it may be needed to play the file. It may hold metadata.", id)
}

// zeroTimes clears creation_time and modification_time of a movie, track or
// media header, leaving its timescale and duration alone.
func (s *mp4Scrubber) zeroTimes(b mp4Box, name string) error {
	body := span{b.start + b.header, b.end}
	if body.len() < 4 {
		return fmt.Errorf("%w: truncated %s box", ErrMalformedFile, b.kind)
	}
	var width int
	var createSecs, modSecs uint64
	switch s.data[body.start] { // version
	case 0:
		width = 8 // two 32-bit times
		if body.len() >= 12 {
			createSecs = uint64(binary.BigEndian.Uint32(s.data[body.start+4 : body.start+8]))
			modSecs = uint64(binary.BigEndian.Uint32(s.data[body.start+8 : body.start+12]))
		}
	case 1:
		width = 16 // two 64-bit times
		if body.len() >= 20 {
			createSecs = binary.BigEndian.Uint64(s.data[body.start+4 : body.start+12])
			modSecs = binary.BigEndian.Uint64(s.data[body.start+12 : body.start+20])
		}
	default:
		return nil // an unknown layout is left alone rather than guessed at
	}
	if body.len() < 4+width {
		return fmt.Errorf("%w: truncated %s box", ErrMalformedFile, b.kind)
	}
	if s.edit.fill(body.start+4, body.start+4+width, 0) > 0 {
		s.rep.removed("%s (creation and modification time)", name)
		if ts := formatMP4Timestamp(createSecs); ts != "" {
			s.rep.addEntry("Dates", b.kind+" Creation Time", ts)
		} else if createSecs != 0 {
			s.rep.addEntry("Dates", b.kind+" Creation Time", fmt.Sprintf("timestamp %d", createSecs))
		}
		if ts := formatMP4Timestamp(modSecs); ts != "" {
			s.rep.addEntry("Dates", b.kind+" Modification Time", ts)
		} else if modSecs != 0 {
			s.rep.addEntry("Dates", b.kind+" Modification Time", fmt.Sprintf("timestamp %d", modSecs))
		}
	}
	return nil
}

// sampleEntries reads the sample formats of an stsd box.
func (s *mp4Scrubber) sampleEntries(body span) {
	if body.len() < 8 {
		return
	}
	count := binary.BigEndian.Uint32(s.data[body.start+4:])
	pos := body.start + 8
	for i := uint32(0); i < count && pos < body.end; i++ {
		entry, err := readMP4Box(s.data, pos, body.end)
		if err != nil {
			return
		}
		s.timedMetadata(entry.kind)
		pos = entry.end
	}
}

func (s *mp4Scrubber) timedMetadata(kind string) {
	if what, ok := mp4TimedMetadata[kind]; ok {
		s.rep.warn("Track %d records %s. It is stored with the video data and cannot be removed without rebuilding the file.", s.tracks, what)
	}
}
