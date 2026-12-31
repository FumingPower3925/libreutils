package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

// mp3ResyncWindow is how far past an ID3v2 tag the first audio frame is
// searched for. Some taggers leave padding or junk there.
const mp3ResyncWindow = 4096

// MPEG audio bitrates in kbit/s, indexed by the 4-bit bitrate field.
var (
	mp3BitratesV1L1 = [16]int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0}
	mp3BitratesV1L2 = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0}
	mp3BitratesV1L3 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	mp3BitratesV2L1 = [16]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0}
	mp3BitratesV2L2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
)

// mp3Frame describes a parsed MPEG audio frame header.
type mp3Frame struct {
	version    byte // 3 = MPEG-1, 2 = MPEG-2, 0 = MPEG-2.5
	layer      byte // 3 = Layer I, 2 = Layer II, 1 = Layer III
	sampleRate int
	length     int // whole frame, header included
}

// parseMP3Frame validates the four-byte frame header at b. Beyond the sync
// bits it requires a real version, layer, bitrate and sample rate, which is
// what tells audio apart from arbitrary bytes that merely start with 0xFF:
// the UTF-16 byte order mark FF FE, for one, has the sync bits set.
func parseMP3Frame(b []byte) (mp3Frame, bool) {
	if len(b) < 4 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		return mp3Frame{}, false
	}
	f := mp3Frame{version: b[1] >> 3 & 3, layer: b[1] >> 1 & 3}
	bitrateIndex, rateIndex, padding := b[2]>>4, b[2]>>2&3, int(b[2]>>1&1)
	if f.version == 1 || f.layer == 0 || bitrateIndex == 0 || bitrateIndex == 15 || rateIndex == 3 || b[3]&3 == 2 {
		return mp3Frame{}, false
	}

	f.sampleRate = [3]int{44100, 48000, 32000}[rateIndex]
	var kbps int
	switch {
	case f.version == 3 && f.layer == 3:
		kbps = mp3BitratesV1L1[bitrateIndex]
	case f.version == 3 && f.layer == 2:
		kbps = mp3BitratesV1L2[bitrateIndex]
	case f.version == 3:
		kbps = mp3BitratesV1L3[bitrateIndex]
	case f.layer == 3:
		kbps = mp3BitratesV2L1[bitrateIndex]
	default:
		kbps = mp3BitratesV2L2[bitrateIndex]
	}
	if f.version != 3 {
		f.sampleRate >>= 1 // MPEG-2 halves the rates
	}
	if f.version == 0 {
		f.sampleRate >>= 1 // MPEG-2.5 halves them again
	}

	switch {
	case f.layer == 3: // Layer I counts in 4-byte slots
		f.length = (12*kbps*1000/f.sampleRate + padding) * 4
	case f.layer == 1 && f.version != 3: // Layer III of MPEG-2 has half-size frames
		f.length = 72*kbps*1000/f.sampleRate + padding
	default:
		f.length = 144*kbps*1000/f.sampleRate + padding
	}
	return f, f.length >= 4
}

// isMP3Stream reports whether audio starts with a frame that is followed,
// exactly where its length says, by a second frame of the same kind, or that
// ends exactly at the end of the audio.
func isMP3Stream(audio []byte) bool {
	first, ok := parseMP3Frame(audio)
	if !ok || first.length > len(audio) {
		return false
	}
	if first.length == len(audio) {
		return true
	}
	second, ok := parseMP3Frame(audio[first.length:])
	return ok && second.version == first.version && second.layer == first.layer && second.sampleRate == first.sampleRate
}

// id3v2Size returns the total size of the ID3v2 tag at the start of b,
// header and optional footer included, or 0 if there is none.
func id3v2Size(b []byte) int {
	if len(b) < 10 || string(b[:3]) != "ID3" || b[3] == 0xFF || b[4] == 0xFF {
		return 0
	}
	if (b[6]|b[7]|b[8]|b[9])&0x80 != 0 {
		return 0 // sizes are "synchsafe": seven bits per byte
	}
	size := 10 + int(b[6])<<21 + int(b[7])<<14 + int(b[8])<<7 + int(b[9])
	if b[5]&0x10 != 0 {
		size += 10 // ID3v2.4 footer
	}
	if size > len(b) {
		return 0
	}
	return size
}

type mp3TagSpan struct {
	name string
	span span
}

// mp3Layout locates the audio between the tags that surround it.
type mp3Layout struct {
	audio  span
	fields []string // what lies outside the audio, in file order
	tags   []mp3TagSpan
}

// locateMP3 finds the audio of an MP3 file: after any leading ID3v2 tags and
// before any trailing ID3v1, APE, Lyrics3 or appended ID3v2 tags. ok is false
// when the bytes in between are not MPEG audio.
func locateMP3(data []byte) (layout mp3Layout, ok bool) {
	start, end := 0, len(data)
	for {
		size := id3v2Size(data[start:end])
		if size == 0 {
			break
		}
		name := fmt.Sprintf("ID3v2.%d tag", data[start+3])
		layout.fields = append(layout.fields, name)
		layout.tags = append(layout.tags, mp3TagSpan{name: name, span: span{start, start + size}})
		start += size
	}
	tagged := start > 0

	var trailing []mp3TagSpan
	for {
		n, name := trailingMP3Tag(data[start:end])
		if n == 0 {
			break
		}
		trailing = append(trailing, mp3TagSpan{name: name, span: span{end - n, end}})
		end -= n
	}

	// The audio normally begins right after the tag. If it does not, look a
	// little further, but only when a tag has already shown this to be an
	// audio file.
	window := 0
	if tagged {
		window = min(mp3ResyncWindow, end-start)
	}
	for skip := 0; skip <= window; skip++ {
		if isMP3Stream(data[start+skip : end]) {
			if skip > 0 {
				layout.fields = append(layout.fields, fmt.Sprintf("Data before the first audio frame (%d bytes)", skip))
			}
			layout.audio = span{start + skip, end}
			for _, t := range slices.Backward(trailing) {
				layout.fields = append(layout.fields, t.name)
				layout.tags = append(layout.tags, t)
			}
			return layout, true
		}
	}
	return mp3Layout{}, false
}

// trailingMP3Tag recognises one tag at the very end of b and returns its size
// and name, or 0.
func trailingMP3Tag(b []byte) (int, string) {
	n := len(b)

	// ID3v1: the last 128 bytes, starting with "TAG".
	if n >= 128 && string(b[n-128:n-125]) == "TAG" {
		return 128, "ID3v1 tag"
	}
	// Enhanced ID3v1: 227 bytes starting with "TAG+", in front of ID3v1.
	if n >= 227 && string(b[n-227:n-223]) == "TAG+" {
		return 227, "ID3v1 enhanced tag"
	}

	// APEv1/APEv2: a 32-byte footer whose size field covers items and footer.
	if n >= 32 && string(b[n-32:n-24]) == "APETAGEX" {
		footer := b[n-32:]
		size := uint64(binary.LittleEndian.Uint32(footer[12:16]))
		if binary.LittleEndian.Uint32(footer[20:24])&(1<<31) != 0 {
			size += 32 // a header mirrors the footer
		}
		if size >= 32 && size <= uint64(n) {
			return int(size), "APE tag"
		}
	}

	// Lyrics3v2: "LYRICSBEGIN" … six-digit size … "LYRICS200".
	if n >= 15 && string(b[n-9:]) == "LYRICS200" {
		size := 0
		for _, c := range b[n-15 : n-9] {
			if c < '0' || c > '9' {
				size = -1
				break
			}
			size = size*10 + int(c-'0')
		}
		if total := size + 15; size >= 11 && total <= n && string(b[n-total:n-total+11]) == "LYRICSBEGIN" {
			return total, "Lyrics3v2 tag"
		}
	}

	// Lyrics3v1: "LYRICSBEGIN" … "LYRICSEND", at most 5100 bytes of lyrics.
	if n >= 20 && string(b[n-9:]) == "LYRICSEND" {
		from := max(n-9-5100-11, 0)
		if i := bytes.LastIndex(b[from:n-9], []byte("LYRICSBEGIN")); i >= 0 {
			return n - (from + i), "Lyrics3 tag"
		}
	}

	// An ID3v2.4 tag appended to the file ends with a "3DI" footer that
	// repeats its header.
	if n >= 20 && string(b[n-10:n-7]) == "3DI" && (b[n-4]|b[n-3]|b[n-2]|b[n-1])&0x80 == 0 {
		size := 20 + int(b[n-4])<<21 + int(b[n-3])<<14 + int(b[n-2])<<7 + int(b[n-1])
		if size <= n && string(b[n-size:n-size+3]) == "ID3" {
			return size, fmt.Sprintf("ID3v2.%d tag (appended)", b[n-7])
		}
	}
	return 0, ""
}

func isMP3(data []byte) bool {
	_, ok := locateMP3(data)
	return ok
}

func scrubMP3(data []byte, rep *Report) ([]byte, error) {
	layout, ok := locateMP3(data)
	if !ok {
		return nil, fmt.Errorf("%w: no MPEG audio frames found", ErrMalformedFile)
	}
	for _, field := range layout.fields {
		rep.removed("%s", field)
	}
	for _, tag := range layout.tags {
		raw := data[tag.span.start:tag.span.end]
		before := len(rep.Entries)
		switch {
		case bytes.HasPrefix(raw, []byte("ID3")):
			extractID3v2(raw, rep)
		case len(raw) == 128 && string(raw[:3]) == "TAG":
			extractID3v1(raw, rep)
		}
		if len(rep.Entries) == before {
			rep.addEntry("Audio", tag.name, formatByteSummary("Removed tag", len(raw)))
		}
	}
	// The audio is one untouched run of the input, so there is nothing to
	// re-verify: what is returned is the original bytes.
	res := bytes.Clone(data[layout.audio.start:layout.audio.end])
	rep.MetadataBytesCleared = len(data) - len(res)
	return res, nil
}
