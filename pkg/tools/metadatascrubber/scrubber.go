// Package metadatascrubber removes identifying metadata from files without
// re-encoding their content.
//
// Formats fall into two groups. JPEG, PNG, WebP, WAV and MP3 are rewritten
// from an allowlist: only the parts known to be needed to show or play the
// file are copied, and everything else is dropped. MP4 and PDF are cleaned in
// place: metadata is overwritten with padding of the same size, so that no
// offset stored anywhere in the file moves.
//
// Scrub never claims more than it did. Report.Complete is false, with the
// reason in Report.Warnings, whenever something that may identify the author
// had to be left behind. Before returning, the result is checked against the
// input: the picture, sound or page content must be byte-for-byte what it was.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

// Format identifies a supported container or media format.
type Format string

const (
	FormatUnknown Format = "unknown"
	FormatJPEG    Format = "jpeg"
	FormatPNG     Format = "png"
	FormatWebP    Format = "webp"
	FormatGIF     Format = "gif"
	FormatSVG     Format = "svg"
	FormatTIFF    Format = "tiff"
	FormatHEIC    Format = "heic"
	FormatAVIF    Format = "avif"
	FormatMP4     Format = "mp4"
	FormatMKV     Format = "mkv"
	FormatWebM    Format = "webm"
	FormatMP3     Format = "mp3"
	FormatWAV     Format = "wav"
	FormatFLAC    Format = "flac"
	FormatOGG     Format = "ogg"
	FormatPDF     Format = "pdf"
	FormatDOCX    Format = "docx"
	FormatXLSX    Format = "xlsx"
	FormatPPTX    Format = "pptx"
	FormatODT     Format = "odt"
	FormatODS     Format = "ods"
	FormatODP     Format = "odp"
)

// Report describes the result of scrubbing metadata from a file.
type Report struct {
	Format       Format `json:"format"`
	OriginalSize int    `json:"originalSize"`
	ScrubbedSize int    `json:"scrubbedSize"`
	// BytesRemoved is how much smaller the file became. It is zero for the
	// formats cleaned in place.
	BytesRemoved int `json:"bytesRemoved"`
	// MetadataBytesCleared counts the bytes that were dropped or overwritten.
	MetadataBytesCleared int `json:"metadataBytesCleared"`
	// FieldsRemoved names what was removed. It is empty when the file held
	// nothing this package removes.
	FieldsRemoved []string `json:"fieldsRemoved"`
	// Entries lists the exact decoded metadata values that were removed.
	Entries []MetadataEntry `json:"entries"`
	// Kept names metadata that was preserved on purpose because the file
	// would display wrongly without it, such as the EXIF orientation.
	Kept []string `json:"kept"`
	// KeptEntries lists structured details for metadata preserved on purpose.
	KeptEntries []MetadataEntry `json:"keptEntries"`
	// Warnings explains, in plain words, what could not be removed.
	Warnings []string `json:"warnings"`
	// Complete is true when everything recognised as metadata was removed.
	// It is false exactly when Warnings is not empty.
	Complete bool `json:"complete"`
}

// Incomplete reports whether metadata may remain in the file.
func (r Report) Incomplete() bool {
	return !r.Complete
}

var (
	// ErrUnsupportedFormat is returned when the input is not a supported format.
	ErrUnsupportedFormat = errors.New("unsupported or unrecognized file format")
	// ErrMalformedFile is returned when a recognized container is truncated or structurally invalid.
	ErrMalformedFile = errors.New("malformed file structure")
	// errVerification means the output failed its own integrity check. It
	// points at a bug in this package, and the output is withheld.
	errVerification = errors.New("metadata scrubber self-check failed; the file was left unchanged")
)

// errRawContainer is returned for camera raw ISO-BMFF containers (such as CR3)
// whose proprietary item structure is not scrubbed.
var errRawContainer = fmt.Errorf("%w: camera raw containers (such as CR3) are not supported yet", ErrUnsupportedFormat)

var pngSignature = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

// DetectFormat inspects magic bytes to identify the file format.
func DetectFormat(data []byte) Format {
	switch {
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return FormatJPEG
	case bytes.HasPrefix(data, pngSignature):
		return FormatPNG
	case isRIFF(data, "WEBP"):
		return FormatWebP
	case isRIFF(data, "WAVE"):
		return FormatWAV
	case isGIF(data):
		return FormatGIF
	case isTIFF(data):
		return FormatTIFF
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return FormatPDF
	case bytes.HasPrefix(data, []byte("fLaC")):
		return FormatFLAC
	case bytes.HasPrefix(data, []byte("OggS")):
		return FormatOGG
	case len(data) >= 4 && data[0] == 0x1A && data[1] == 0x45 && data[2] == 0xDF && data[3] == 0xA3:
		return detectEBMLFormat(data)
	case len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 0x03 && data[3] == 0x04:
		return detectZIPDocumentFormat(data)
	}
	switch classifyISOBMFF(data) {
	case isoVideo:
		return FormatMP4
	case isoHEIC:
		return FormatHEIC
	case isoAVIF:
		return FormatAVIF
	}
	if isSVG(data) {
		return FormatSVG
	}
	if isMP3(data) {
		return FormatMP3
	}
	return FormatUnknown
}

// Scrub detects the file format and removes its metadata. The input is never
// modified. On error the returned data is nil.
func Scrub(data []byte) ([]byte, Report, error) {
	format := DetectFormat(data)
	rep := &Report{Format: format}

	var (
		out []byte
		err error
	)
	switch format {
	case FormatJPEG:
		out, err = scrubJPEG(data, rep)
	case FormatPNG:
		out, err = scrubPNG(data, rep)
	case FormatWebP:
		out, err = scrubWebP(data, rep)
	case FormatGIF:
		out, err = scrubGIF(data, rep)
	case FormatSVG:
		out, err = scrubSVG(data, rep)
	case FormatTIFF:
		out, err = scrubTIFF(data, rep)
	case FormatHEIC, FormatAVIF:
		out, err = scrubHEIF(data, rep)
	case FormatMP4:
		out, err = scrubMP4(data, rep)
	case FormatMKV, FormatWebM:
		out, err = scrubMKV(data, rep)
	case FormatMP3:
		out, err = scrubMP3(data, rep)
	case FormatWAV:
		out, err = scrubWAV(data, rep)
	case FormatFLAC:
		out, err = scrubFLAC(data, rep)
	case FormatOGG:
		out, err = scrubOGG(data, rep)
	case FormatPDF:
		out, err = scrubPDF(data, rep)
	case FormatDOCX, FormatXLSX, FormatPPTX:
		out, err = scrubOOXML(data, rep)
	case FormatODT, FormatODS, FormatODP:
		out, err = scrubODF(data, rep)
	default:
		err = ErrUnsupportedFormat
		if classifyISOBMFF(data) == isoRaw {
			err = errRawContainer
		}
	}
	if err != nil {
		return nil, Report{
			Format:        format,
			OriginalSize:  len(data),
			ScrubbedSize:  len(data),
			FieldsRemoved: []string{},
			Entries:       []MetadataEntry{},
			Kept:          []string{},
			KeptEntries:   []MetadataEntry{},
			Warnings:      []string{},
		}, err
	}

	// Rewriting can normalise details that are not metadata, such as padding
	// bytes. Say so, so that a changed file never reports "nothing removed".
	if len(rep.FieldsRemoved) == 0 && !bytes.Equal(out, data) {
		rep.removed("Non-standard padding")
	}
	rep.OriginalSize = len(data)
	rep.ScrubbedSize = len(out)
	rep.BytesRemoved = len(data) - len(out)
	rep.FieldsRemoved = countRepeats(rep.FieldsRemoved)
	rep.Entries = uniqueEntries(rep.Entries)
	rep.Kept = unique(rep.Kept)
	rep.KeptEntries = uniqueEntries(rep.KeptEntries)
	rep.Warnings = unique(rep.Warnings)
	rep.Complete = len(rep.Warnings) == 0
	return out, *rep, nil
}

// maxReportEntries bounds each list of a Report, so that a file built from
// millions of tiny metadata boxes cannot turn the report itself into a
// memory problem.
const maxReportEntries = 512

func (r *Report) removed(format string, args ...any) {
	if len(r.FieldsRemoved) < maxReportEntries {
		r.FieldsRemoved = append(r.FieldsRemoved, fmt.Sprintf(format, args...))
	}
}

func (r *Report) addEntry(category, tag, value string) {
	v := cleanMetaValue(value)
	if v == "" || len(r.Entries) >= maxReportEntries {
		return
	}
	r.Entries = append(r.Entries, MetadataEntry{Category: category, Tag: tag, Value: v})
}

func (r *Report) kept(name string) {
	if len(r.Kept) < maxReportEntries {
		r.Kept = append(r.Kept, name)
	}
}

func (r *Report) addKeptEntry(category, tag, value string) {
	v := cleanMetaValue(value)
	if v == "" || len(r.KeptEntries) >= maxReportEntries {
		return
	}
	r.KeptEntries = append(r.KeptEntries, MetadataEntry{Category: category, Tag: tag, Value: v})
}

func (r *Report) warn(format string, args ...any) {
	if len(r.Warnings) < maxReportEntries {
		r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
	}
}

func uniqueEntries(items []MetadataEntry) []MetadataEntry {
	out := make([]MetadataEntry, 0, len(items))
	seen := make(map[MetadataEntry]bool, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

// unique drops repeated entries, keeping first-seen order. It never returns
// nil, so the JSON form is always an array.
func unique(items []string) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

// countRepeats collapses repeated entries into "name ×N".
func countRepeats(items []string) []string {
	counts := make(map[string]int, len(items))
	for _, item := range items {
		counts[item]++
	}
	names := unique(items)
	for i, name := range names {
		if n := counts[name]; n > 1 {
			names[i] = fmt.Sprintf("%s ×%d", name, n)
		}
	}
	return names
}

// span is a half-open byte range [start, end).
type span struct {
	start, end int
}

func (s span) len() int {
	return s.end - s.start
}

// sameBytes reports whether the bytes selected by aSpans in a equal, as one
// concatenated stream, the bytes selected by bSpans in b. It is how the
// rewriting formats prove that the picture or sound itself was carried over
// untouched: the spans come from an independent walk of each file.
func sameBytes(a []byte, aSpans []span, b []byte, bSpans []span) bool {
	i, j := 0, 0
	var ai, bj int // offsets consumed inside aSpans[i] and bSpans[j]
	for {
		for i < len(aSpans) && ai == aSpans[i].len() {
			i, ai = i+1, 0
		}
		for j < len(bSpans) && bj == bSpans[j].len() {
			j, bj = j+1, 0
		}
		if i == len(aSpans) || j == len(bSpans) {
			return i == len(aSpans) && j == len(bSpans)
		}
		n := min(aSpans[i].len()-ai, bSpans[j].len()-bj)
		if !bytes.Equal(a[aSpans[i].start+ai:aSpans[i].start+ai+n], b[bSpans[j].start+bj:bSpans[j].start+bj+n]) {
			return false
		}
		ai, bj = ai+n, bj+n
	}
}

// inPlaceEdit records the byte ranges an in-place cleaner is allowed to have
// changed, so that the result can be checked against the original.
type inPlaceEdit struct {
	out     []byte
	touched []span // ascending and non-overlapping
}

func newInPlaceEdit(data []byte) *inPlaceEdit {
	return &inPlaceEdit{out: bytes.Clone(data)}
}

// allow marks [start, end) as a range that may be modified.
func (e *inPlaceEdit) allow(start, end int) {
	if start >= end {
		return
	}
	e.touched = append(e.touched, span{start, end})
}

// fill overwrites [start, end) with b and returns how many bytes changed.
func (e *inPlaceEdit) fill(start, end int, b byte) int {
	e.allow(start, end)
	changed := 0
	for i := start; i < end; i++ {
		if e.out[i] != b {
			e.out[i] = b
			changed++
		}
	}
	return changed
}

// write copies src to offset start and returns how many bytes changed.
func (e *inPlaceEdit) write(start int, src []byte) int {
	e.allow(start, start+len(src))
	changed := 0
	for i, b := range src {
		if e.out[start+i] != b {
			e.out[start+i] = b
			changed++
		}
	}
	return changed
}

// verify checks the finished output against the original: the length is the
// same, every byte that differs lies in a range that was declared with allow,
// and no declared range reaches into a protected span such as the media data
// of an MP4 or the page content of a PDF. It returns the number of bytes
// that changed.
func (e *inPlaceEdit) verify(orig []byte, protected []span) (changed int, err error) {
	if len(e.out) != len(orig) {
		return 0, errVerification
	}
	slices.SortFunc(e.touched, func(a, b span) int { return a.start - b.start })
	slices.SortFunc(protected, func(a, b span) int { return a.start - b.start })

	p := 0
	for _, t := range e.touched {
		if t.start < 0 || t.end > len(orig) {
			return 0, errVerification
		}
		for p < len(protected) && protected[p].end <= t.start {
			p++
		}
		if p < len(protected) && protected[p].start < t.end {
			return 0, errVerification
		}
	}

	pos := 0
	for _, t := range e.touched {
		if t.start > pos && !bytes.Equal(orig[pos:t.start], e.out[pos:t.start]) {
			return 0, errVerification
		}
		for i := max(t.start, pos); i < t.end; i++ {
			if orig[i] != e.out[i] {
				changed++
			}
		}
		pos = max(pos, t.end)
	}
	if !bytes.Equal(orig[pos:], e.out[pos:]) {
		return 0, errVerification
	}
	return changed, nil
}

// --- EXIF orientation ---------------------------------------------------------

const (
	exifHeader           = "Exif\x00\x00"
	exifOrientationTag   = 0x0112
	exifTypeShort        = 3
	maxIFDEntries        = 512
	keptOrientationLabel = "EXIF Orientation"
	keptICCLabel         = "ICC colour profile"
)

// exifOrientation returns the Orientation value (tag 0x0112) stored in the
// first IFD of a TIFF structure, or 0 when there is none. Only 2..8 are
// returned: 1 means "as stored", which is also what a missing tag means.
func exifOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 0
	}
	ifd := uint64(order.Uint32(tiff[4:8]))
	if ifd > uint64(len(tiff))-2 {
		return 0
	}
	count := int(order.Uint16(tiff[ifd : ifd+2]))
	entries := tiff[ifd+2:]
	for i := 0; i < min(count, maxIFDEntries) && len(entries) >= 12*(i+1); i++ {
		entry := entries[12*i : 12*i+12]
		if order.Uint16(entry[0:2]) != exifOrientationTag {
			continue
		}
		if order.Uint16(entry[2:4]) != exifTypeShort || order.Uint32(entry[4:8]) != 1 {
			return 0
		}
		if v := int(order.Uint16(entry[8:10])); v >= 2 && v <= 8 {
			return v
		}
		return 0
	}
	return 0
}

// minimalTIFF returns the smallest TIFF structure that says nothing but the
// orientation: one IFD with one entry. It is 26 bytes long.
func minimalTIFF(orientation int) []byte {
	return []byte{
		'M', 'M', 0x00, 0x2A, // big-endian TIFF
		0x00, 0x00, 0x00, 0x08, // first IFD follows the header
		0x00, 0x01, // one entry
		0x01, 0x12, 0x00, 0x03, 0x00, 0x00, 0x00, 0x01, // Orientation, SHORT, count 1
		0x00, byte(orientation), 0x00, 0x00, // value, left-aligned
		0x00, 0x00, 0x00, 0x00, // no further IFD
	}
}

func isRIFF(data []byte, form string) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == form
}
