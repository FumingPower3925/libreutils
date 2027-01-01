package videoconv

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// EncodeWAV writes a standard 44-byte RIFF/WAVE header followed by interleaved
// 16-bit signed little-endian PCM samples.
func EncodeWAV(samples []int16, sampleRate, channels int) ([]byte, error) {
	if sampleRate <= 0 || channels <= 0 || channels > 8 {
		return nil, fmt.Errorf("%w: invalid WAV format (rate=%d ch=%d)", ErrInvalidArg, sampleRate, channels)
	}
	dataBytes := len(samples) * 2
	out := make([]byte, 44+dataBytes)
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(36+dataBytes))
	copy(out[8:12], "WAVE")
	copy(out[12:16], "fmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16) // PCM fmt chunk size
	binary.LittleEndian.PutUint16(out[20:22], 1)  // PCM format
	binary.LittleEndian.PutUint16(out[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(out[24:28], uint32(sampleRate))
	blockAlign := channels * 2
	binary.LittleEndian.PutUint32(out[28:32], uint32(sampleRate*blockAlign))
	binary.LittleEndian.PutUint16(out[32:34], uint16(blockAlign))
	binary.LittleEndian.PutUint16(out[34:36], 16)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], uint32(dataBytes))
	for i, s := range samples {
		binary.LittleEndian.PutUint16(out[44+i*2:46+i*2], uint16(s))
	}
	return out, nil
}

// BuildOpusHead returns a standard 19-byte RFC 7845 OpusHead identification packet.
func BuildOpusHead(channels, inputSampleRate int) []byte {
	if channels <= 0 {
		channels = 2
	}
	if inputSampleRate <= 0 {
		inputSampleRate = 48000
	}
	out := make([]byte, 19)
	copy(out[0:8], "OpusHead")
	out[8] = 1 // version
	out[9] = byte(channels)
	binary.LittleEndian.PutUint16(out[10:12], 312) // standard 6.5ms pre-skip at 48kHz
	binary.LittleEndian.PutUint32(out[12:16], uint32(inputSampleRate))
	binary.LittleEndian.PutUint16(out[16:18], 0) // output gain
	out[18] = 0                                  // channel mapping family 0
	return out
}

// OpusPacket is one encoded Opus audio frame with its duration in 48kHz PCM samples.
type OpusPacket struct {
	Data       []byte
	Samples48k int64 // typically 960 (20ms at 48kHz)
}

// oggCRCTable holds the RFC 3533 direct MSB-first CRC-32 lookup table (poly 0x04C11DB7).
var oggCRCTable = func() [256]uint32 {
	var t [256]uint32
	for i := range 256 {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04C11DB7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return t
}()

// OggCRC32 computes the RFC 3533 Ogg page CRC-32.
func OggCRC32(data []byte) uint32 {
	var crc uint32
	for _, b := range data {
		crc = (crc << 8) ^ oggCRCTable[byte(crc>>24)^b]
	}
	return crc
}

// MuxOggOpus wraps Opus packets in RFC 7845 / RFC 3533 Ogg pages with valid CRCs.
func MuxOggOpus(packets []OpusPacket, channels, inputSampleRate int) ([]byte, error) {
	if len(packets) == 0 {
		return nil, fmt.Errorf("%w: at least one Opus packet is required", ErrInvalidArg)
	}
	const serial = uint32(0x4C554F50) // "LUOP" deterministic serial
	var out bytes.Buffer
	var seq uint32

	// Page 0: OpusHead (BOS).
	head := BuildOpusHead(channels, inputSampleRate)
	out.Write(makeOggPage(0x02, 0, serial, seq, [][]byte{head}))
	seq++

	// Page 1: OpusTags.
	vendor := "LibreUtils"
	tags := make([]byte, 8+4+len(vendor)+4)
	copy(tags[0:8], "OpusTags")
	binary.LittleEndian.PutUint32(tags[8:12], uint32(len(vendor)))
	copy(tags[12:12+len(vendor)], vendor)
	binary.LittleEndian.PutUint32(tags[12+len(vendor):], 0) // 0 comments
	out.Write(makeOggPage(0x00, 0, serial, seq, [][]byte{tags}))
	seq++

	// Audio data pages (batch up to 25 packets per page, or flush on last packet).
	var granule int64 = 312 // pre-skip
	var batch [][]byte
	for i, pkt := range packets {
		s48 := pkt.Samples48k
		if s48 <= 0 {
			s48 = 960
		}
		granule += s48
		batch = append(batch, pkt.Data)
		isLast := i == len(packets)-1
		if isLast || len(batch) >= 25 {
			var flag byte
			if isLast {
				flag = 0x04 // EOS
			}
			out.Write(makeOggPage(flag, granule, serial, seq, batch))
			seq++
			batch = batch[:0]
		}
	}
	return out.Bytes(), nil
}

func makeOggPage(headerType byte, granule int64, serial, seq uint32, packets [][]byte) []byte {
	var segTable []byte
	totalBody := 0
	for _, pkt := range packets {
		rem := len(pkt)
		totalBody += rem
		for rem >= 255 {
			segTable = append(segTable, 255)
			rem -= 255
		}
		segTable = append(segTable, byte(rem))
	}
	page := make([]byte, 27+len(segTable)+totalBody)
	copy(page[0:4], "OggS")
	page[4] = 0 // stream_structure_version
	page[5] = headerType
	binary.LittleEndian.PutUint64(page[6:14], uint64(granule))
	binary.LittleEndian.PutUint32(page[14:18], serial)
	binary.LittleEndian.PutUint32(page[18:22], seq)
	// bytes 22:26 = CRC (0 during computation)
	page[26] = byte(len(segTable))
	copy(page[27:27+len(segTable)], segTable)
	off := 27 + len(segTable)
	for _, pkt := range packets {
		copy(page[off:], pkt)
		off += len(pkt)
	}
	crc := OggCRC32(page)
	binary.LittleEndian.PutUint32(page[22:26], crc)
	return page
}

// OggOpusInfo summarizes a verified Ogg/Opus stream.
type OggOpusInfo struct {
	Pages       int
	Channels    int
	PreSkip     int
	SampleRate  int
	GranulePos  int64
	DurationSec float64
}

// VerifyOggOpus parses an Ogg/Opus stream, verifying every page's OggS header,
// CRC-32 checksum, and OpusHead identification packet.
func VerifyOggOpus(data []byte) (OggOpusInfo, error) {
	var info OggOpusInfo
	pos := 0
	for pos < len(data) {
		if pos+27 > len(data) || !bytes.Equal(data[pos:pos+4], []byte("OggS")) {
			return info, fmt.Errorf("%w: invalid OggS capture pattern at %d", ErrCorrupt, pos)
		}
		numSegs := int(data[pos+26])
		if pos+27+numSegs > len(data) {
			return info, fmt.Errorf("%w: truncated Ogg segment table", ErrCorrupt)
		}
		bodyLen := 0
		for i := range numSegs {
			bodyLen += int(data[pos+27+i])
		}
		pageEnd := pos + 27 + numSegs + bodyLen
		if pageEnd > len(data) {
			return info, fmt.Errorf("%w: truncated Ogg page body", ErrCorrupt)
		}
		storedCRC := binary.LittleEndian.Uint32(data[pos+22 : pos+26])
		pageCopy := bytes.Clone(data[pos:pageEnd])
		pageCopy[22], pageCopy[23], pageCopy[24], pageCopy[25] = 0, 0, 0, 0
		if gotCRC := OggCRC32(pageCopy); gotCRC != storedCRC {
			return info, fmt.Errorf("%w: Ogg page %d CRC mismatch (got 0x%08x, want 0x%08x)", ErrCorrupt, info.Pages, gotCRC, storedCRC)
		}

		body := data[pos+27+numSegs : pageEnd]
		granule := int64(binary.LittleEndian.Uint64(data[pos+6 : pos+14]))
		if info.Pages == 0 {
			if len(body) < 19 || !bytes.Equal(body[:8], []byte("OpusHead")) {
				return info, fmt.Errorf("%w: first Ogg packet is not OpusHead", ErrCorrupt)
			}
			info.Channels = int(body[9])
			info.PreSkip = int(binary.LittleEndian.Uint16(body[10:12]))
			info.SampleRate = int(binary.LittleEndian.Uint32(body[12:16]))
		}
		if granule > info.GranulePos {
			info.GranulePos = granule
		}
		info.Pages++
		pos = pageEnd
	}
	if info.Pages < 3 {
		return info, fmt.Errorf("%w: Ogg/Opus stream has fewer than 3 pages", ErrCorrupt)
	}
	if info.GranulePos > int64(info.PreSkip) {
		info.DurationSec = float64(info.GranulePos-int64(info.PreSkip)) / 48000.0
	}
	return info, nil
}
