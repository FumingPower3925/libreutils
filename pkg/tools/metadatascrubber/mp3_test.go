package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
)

// mp3Frames returns n MPEG-1 Layer III frames at 128 kbit/s and 44.1 kHz.
// Each is 417 bytes: the header and a body that decoders play as silence.
func mp3Frames(n int) []byte {
	var out []byte
	for i := range n {
		frame := make([]byte, 417)
		copy(frame, []byte{0xFF, 0xFB, 0x90, 0x00})
		frame[100] = byte(i + 1) // make the frames distinguishable
		out = append(out, frame...)
	}
	return out
}

func synchsafe(n int) []byte {
	return []byte{byte(n >> 21 & 0x7F), byte(n >> 14 & 0x7F), byte(n >> 7 & 0x7F), byte(n & 0x7F)}
}

func id3v2(version byte, footer bool, body string) []byte {
	flags := byte(0)
	if footer {
		flags = 0x10
	}
	out := append([]byte{'I', 'D', '3', version, 0, flags}, synchsafe(len(body))...)
	out = append(out, body...)
	if footer {
		out = append(out, '3', 'D', 'I', version, 0, flags)
		out = append(out, synchsafe(len(body))...)
	}
	return out
}

func id3v1(title string) []byte {
	tag := make([]byte, 128)
	copy(tag, "TAG"+title)
	return tag
}

func apeTag(withHeader bool, items string) []byte {
	block := func(flags uint32) []byte {
		b := make([]byte, 32)
		copy(b, "APETAGEX")
		binary.LittleEndian.PutUint32(b[8:], 2000)
		binary.LittleEndian.PutUint32(b[12:], uint32(len(items)+32))
		binary.LittleEndian.PutUint32(b[16:], 1)
		binary.LittleEndian.PutUint32(b[20:], flags)
		return b
	}
	var out []byte
	flags := uint32(0)
	if withHeader {
		flags = 1 << 31
		out = append(out, block(flags|1<<29)...)
	}
	out = append(out, items...)
	return append(out, block(flags)...)
}

func lyrics3v2(lyrics string) []byte {
	body := "LYRICSBEGIN" + lyrics
	return []byte(fmt.Sprintf("%s%06dLYRICS200", body, len(body)))
}

func TestScrubMP3Tags(t *testing.T) {
	audio := mp3Frames(4)
	enhanced := make([]byte, 227)
	copy(enhanced, "TAG+secret extended title")

	in := id3v2(3, false, "TIT2 secret title")
	in = append(in, id3v2(4, false, "TPE1 secret artist")...)
	in = append(in, audio...)
	in = append(in, id3v2(4, true, "TALB secret appended album")...)
	in = append(in, lyrics3v2("IND00002 secret lyrics")...)
	in = append(in, apeTag(true, "secret ape item")...)
	in = append(in, "LYRICSBEGINsecret old lyricsLYRICSEND"...)
	in = append(in, enhanced...)
	in = append(in, id3v1("secret v1 title")...)

	out, rep := mustScrub(t, in)
	if !bytes.Equal(out, audio) {
		t.Fatalf("output is %d bytes, want exactly the %d bytes of audio", len(out), len(audio))
	}
	want := []string{"ID3v2.3 tag", "ID3v2.4 tag", "ID3v2.4 tag (appended)", "Lyrics3v2 tag", "APE tag", "Lyrics3 tag", "ID3v1 enhanced tag", "ID3v1 tag"}
	if fmt.Sprint(rep.FieldsRemoved) != fmt.Sprint(want) {
		t.Fatalf("fields = %q, want %q", rep.FieldsRemoved, want)
	}
	if rep.MetadataBytesCleared != len(in)-len(audio) {
		t.Errorf("cleared %d bytes, want %d", rep.MetadataBytesCleared, len(in)-len(audio))
	}

	// An APE tag without a header, and tags in an unusual order.
	in = append(append(bytes.Clone(audio), id3v1("first")...), apeTag(false, "secret")...)
	if out, _ := mustScrub(t, in); !bytes.Equal(out, audio) {
		t.Fatal("trailing tags in reverse order were not all removed")
	}

	// Clean audio passes through unchanged.
	clean, rep := mustScrub(t, audio)
	if !bytes.Equal(clean, audio) || len(rep.FieldsRemoved) != 0 {
		t.Fatalf("clean MP3 was changed: %+v", rep)
	}

	// Junk between the tag and the first frame is unknown data: removed.
	in = append(id3v2(3, false, "tag"), append(make([]byte, 100), audio...)...)
	out, rep = mustScrub(t, in)
	if !bytes.Equal(out, audio) {
		t.Fatal("padding before the first frame was kept")
	}
	mustContain(t, rep.FieldsRemoved, "Data before the first audio frame (100 bytes)")
}

func TestMP3Detection(t *testing.T) {
	audio := mp3Frames(3)
	for name, tc := range map[string]struct {
		data []byte
		want bool
	}{
		"frames":                        {audio, true},
		"one whole frame":               {audio[:417], true},
		"tag then frames":               {append(id3v2(3, false, "x"), audio...), true},
		"frames then ID3v1":             {append(bytes.Clone(audio), id3v1("t")...), true},
		"one frame and a cut second":    {audio[:417+3], false},
		"header only":                   {audio[:4], false},
		"no second frame where due":     {append(bytes.Clone(audio[:417]), bytes.Repeat([]byte{0x55}, 417)...), false},
		"tag with nothing behind it":    {id3v2(3, false, "just a tag"), false},
		"tag then text":                 {append(id3v2(3, false, "x"), "this is not audio at all"...), false},
		"tag larger than the file":      {[]byte("ID3\x03\x00\x00\x00\x7F\x7F\x7F"), false},
		"tag with a non-synchsafe size": {append([]byte("ID3\x03\x00\x00\x00\x00\x00\x80"), audio...), false},
		"utf-16 LE byte order mark":     {append([]byte{0xFF, 0xFE}, bytes.Repeat([]byte{'a', 0}, 1000)...), false},
		"utf-16 BOM then frame-like":    {append([]byte{0xFF, 0xFE, 0x90, 0x00}, make([]byte, 2000)...), false},
		"reserved version":              {append([]byte{0xFF, 0xEB, 0x90, 0x00}, make([]byte, 2000)...), false},
		"reserved layer":                {append([]byte{0xFF, 0xF9, 0x90, 0x00}, make([]byte, 2000)...), false},
		"free bitrate":                  {append([]byte{0xFF, 0xFB, 0x00, 0x00}, make([]byte, 2000)...), false},
		"bad bitrate":                   {append([]byte{0xFF, 0xFB, 0xF0, 0x00}, make([]byte, 2000)...), false},
		"reserved sample rate":          {append([]byte{0xFF, 0xFB, 0x9C, 0x00}, make([]byte, 2000)...), false},
		"second frame of another kind":  {append(bytes.Clone(audio[:417]), 0xFF, 0xF3, 0x90, 0x00), false},
	} {
		if got := isMP3(tc.data); got != tc.want {
			t.Errorf("%s: isMP3 = %v, want %v", name, got, tc.want)
		}
		if got := DetectFormat(tc.data) == FormatMP3; got != tc.want {
			t.Errorf("%s: detected as MP3 = %v, want %v", name, got, tc.want)
		}
	}

	if out, _, err := Scrub(id3v2(3, false, "just a tag")); !errors.Is(err, ErrUnsupportedFormat) || out != nil {
		t.Errorf("a lone tag must not be treated as audio: %v", err)
	}
}

func TestMP3FrameLengths(t *testing.T) {
	for _, tc := range []struct {
		header [4]byte
		length int
		rate   int
	}{
		{[4]byte{0xFF, 0xFB, 0x90, 0x00}, 417, 44100}, // MPEG-1 Layer III, 128 kbit/s
		{[4]byte{0xFF, 0xFB, 0x92, 0x00}, 418, 44100}, // with padding
		{[4]byte{0xFF, 0xFB, 0xE4, 0x00}, 960, 48000}, // 320 kbit/s at 48 kHz
		{[4]byte{0xFF, 0xFD, 0x90, 0x00}, 522, 44100}, // MPEG-1 Layer II, 160 kbit/s
		{[4]byte{0xFF, 0xFF, 0x90, 0x00}, 312, 44100}, // MPEG-1 Layer I, 288 kbit/s
		{[4]byte{0xFF, 0xF3, 0x80, 0x00}, 208, 22050}, // MPEG-2 Layer III, 64 kbit/s
		{[4]byte{0xFF, 0xE3, 0x40, 0x00}, 208, 11025}, // MPEG-2.5 Layer III, 32 kbit/s
		{[4]byte{0xFF, 0xF5, 0x80, 0x00}, 417, 22050}, // MPEG-2 Layer II, 64 kbit/s
	} {
		frame, ok := parseMP3Frame(tc.header[:])
		if !ok || frame.length != tc.length || frame.sampleRate != tc.rate {
			t.Errorf("header % x: length %d at %d Hz (ok=%v), want %d at %d Hz", tc.header, frame.length, frame.sampleRate, ok, tc.length, tc.rate)
		}
	}
}
