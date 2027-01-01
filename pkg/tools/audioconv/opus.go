package audioconv

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// OpusStream is a run of Opus packets, as the browser's AudioEncoder makes
// them, ready to be put in a container.
type OpusStream struct {
	Channels int
	// InputRate is the sample rate of the source, which the header records for
	// information only: Opus always plays at 48 kHz.
	InputRate int
	// PreSkip is the number of samples at 48 kHz a decoder drops from the start.
	PreSkip int
	// Serial identifies the logical stream of an Ogg file.
	Serial  uint32
	Packets [][]byte
	// Samples is the length of the real audio at 48 kHz; the last packet may
	// hold more, and a decoder is told to drop the rest.
	Samples int
}

// Errors of the Opus muxers.
var (
	ErrOpusPacket = errors.New("a packet is not a valid Opus packet")
	ErrOpusShort  = errors.New("the Opus packets hold less audio than the stream says")
)

// opusFrameSamples is the length of a frame at 48 kHz for each TOC config.
var opusFrameSamples = [32]int{
	480, 960, 1920, 2880, 480, 960, 1920, 2880, 480, 960, 1920, 2880, 480, 960, 480, 960,
	120, 240, 480, 960, 120, 240, 480, 960, 120, 240, 480, 960, 120, 240, 480, 960,
}

// OpusPacketSamples returns how many samples at 48 kHz a packet holds, or 0
// if it is not a valid packet.
func OpusPacketSamples(p []byte) int {
	if len(p) == 0 {
		return 0
	}
	size := opusFrameSamples[p[0]>>3]
	switch p[0] & 3 {
	case 0:
		return size
	case 1, 2:
		return 2 * size
	}
	if len(p) < 2 {
		return 0
	}
	count := int(p[1] & 0x3f)
	if count == 0 || count*size > 5760 {
		return 0
	}
	return count * size
}

func (s *OpusStream) validate() (total int, err error) {
	if s.Channels < 1 || s.Channels > 2 {
		return 0, ErrBadChannels
	}
	if len(s.Packets) == 0 {
		return 0, ErrNoAudio
	}
	for _, p := range s.Packets {
		n := OpusPacketSamples(p)
		if n == 0 {
			return 0, ErrOpusPacket
		}
		total += n
	}
	if s.Samples <= 0 || s.PreSkip+s.Samples > total {
		return 0, ErrOpusShort
	}
	return total, nil
}

// head is the identification header, "OpusHead".
func (s *OpusStream) head() []byte {
	b := []byte("OpusHead")
	b = append(b, 1, byte(s.Channels))
	b = binary.LittleEndian.AppendUint16(b, uint16(s.PreSkip))
	b = binary.LittleEndian.AppendUint32(b, uint32(s.InputRate))
	b = binary.LittleEndian.AppendUint16(b, 0) // output gain
	return append(b, 0)                        // channel mapping family 0
}

const opusVendor = "LibreUtils"

// tags is the comment header, "OpusTags", with a vendor and no comments.
func tags() []byte {
	b := []byte("OpusTags")
	b = binary.LittleEndian.AppendUint32(b, uint32(len(opusVendor)))
	b = append(b, opusVendor...)
	return binary.LittleEndian.AppendUint32(b, 0)
}

var oggTable = func() (t [256]uint32) {
	for i := range t {
		c := uint32(i) << 24
		for range 8 {
			if c&0x80000000 != 0 {
				c = c<<1 ^ 0x04c11db7
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}
	return t
}()

func oggCRC(b []byte) uint32 {
	var crc uint32
	for _, v := range b {
		crc = crc<<8 ^ oggTable[byte(crc>>24)^v]
	}
	return crc
}

// oggPage builds one page. packets are whole packets; a packet never
// continues onto another page here.
func oggPage(kind byte, granule uint64, serial, seq uint32, packets [][]byte) []byte {
	var lacing []byte
	var data []byte
	for _, p := range packets {
		n := len(p)
		for ; n >= 255; n -= 255 {
			lacing = append(lacing, 255)
		}
		lacing = append(lacing, byte(n))
		data = append(data, p...)
	}
	b := []byte("OggS")
	b = append(b, 0, kind)
	b = binary.LittleEndian.AppendUint64(b, granule)
	b = binary.LittleEndian.AppendUint32(b, serial)
	b = binary.LittleEndian.AppendUint32(b, seq)
	b = append(b, 0, 0, 0, 0, byte(len(lacing)))
	b = append(b, lacing...)
	b = append(b, data...)
	binary.LittleEndian.PutUint32(b[22:], oggCRC(b))
	return b
}

// MuxOgg writes the packets as an Ogg Opus file (RFC 7845): a page for
// OpusHead, one for OpusTags, then pages of packets whose granule positions
// count samples at 48 kHz, the last one cut at the true end of the audio.
func MuxOgg(s OpusStream) ([]byte, error) {
	if _, err := s.validate(); err != nil {
		return nil, err
	}
	out := oggPage(0x02, 0, s.Serial, 0, [][]byte{s.head()})
	out = append(out, oggPage(0, 0, s.Serial, 1, [][]byte{tags()})...)
	seq := uint32(2)
	pos := 0
	for i := 0; i < len(s.Packets); {
		var page [][]byte
		segments, size := 0, 0
		for i < len(s.Packets) {
			p := s.Packets[i]
			need := len(p)/255 + 1
			if len(page) > 0 && (segments+need > 255 || size >= 4096) {
				break
			}
			page = append(page, p)
			segments += need
			size += len(p)
			pos += OpusPacketSamples(p)
			i++
		}
		kind, granule := byte(0), uint64(s.PreSkip+pos) //nolint:gosec // positions are small and positive
		if i == len(s.Packets) {
			kind, granule = 0x04, uint64(s.PreSkip+s.Samples)
		}
		out = append(out, oggPage(kind, granule, s.Serial, seq, page)...)
		seq++
	}
	return out, nil
}

// OggInfo is what ReadOgg found in an Ogg Opus file.
type OggInfo struct {
	Channels, PreSkip, InputRate int
	Serial                       uint32
	Vendor                       string
	Pages                        int
	// Packets are the audio packets, without the two header packets.
	Packets [][]byte
	// Granules holds the granule position of every page.
	Granules []uint64
}

// ReadOgg parses an Ogg Opus file as strictly as a player would: every page
// must carry its own CRC-32 and the next sequence number, the first page must
// be flagged as the beginning and the last as the end of the stream, and the
// first two packets must be OpusHead and OpusTags.
func ReadOgg(b []byte) (*OggInfo, error) {
	info := &OggInfo{}
	var packets [][]byte
	var partial []byte
	seq := uint32(0)
	for pos := 0; pos < len(b); {
		if len(b)-pos < 27 || string(b[pos:pos+4]) != "OggS" || b[pos+4] != 0 {
			return nil, fmt.Errorf("page %d: no capture pattern", info.Pages)
		}
		kind := b[pos+5]
		granule := binary.LittleEndian.Uint64(b[pos+6:])
		serial := binary.LittleEndian.Uint32(b[pos+14:])
		sequence := binary.LittleEndian.Uint32(b[pos+18:])
		stored := binary.LittleEndian.Uint32(b[pos+22:])
		segments := int(b[pos+26])
		if len(b)-pos < 27+segments {
			return nil, errors.New("truncated page header")
		}
		lacing := b[pos+27 : pos+27+segments]
		size := 0
		for _, v := range lacing {
			size += int(v)
		}
		end := pos + 27 + segments + size
		if end > len(b) {
			return nil, errors.New("truncated page")
		}
		page := append([]byte(nil), b[pos:end]...)
		copy(page[22:], []byte{0, 0, 0, 0})
		if oggCRC(page) != stored {
			return nil, fmt.Errorf("page %d: CRC-32 mismatch", info.Pages)
		}
		if info.Pages == 0 {
			if kind&0x02 == 0 {
				return nil, errors.New("the first page is not flagged as the beginning of the stream")
			}
			info.Serial = serial
		} else if kind&0x02 != 0 {
			return nil, fmt.Errorf("page %d: beginning flag in the middle", info.Pages)
		}
		if serial != info.Serial || sequence != seq {
			return nil, fmt.Errorf("page %d: serial or sequence number out of order", info.Pages)
		}
		if kind&0x01 != 0 != (len(partial) > 0) {
			return nil, fmt.Errorf("page %d: continuation flag does not match", info.Pages)
		}
		data := b[pos+27+segments : end]
		for _, v := range lacing {
			partial = append(partial, data[:v]...)
			data = data[v:]
			if v < 255 {
				packets = append(packets, partial)
				partial = nil
			}
		}
		info.Granules = append(info.Granules, granule)
		info.Pages++
		seq++
		pos = end
		if pos == len(b) && kind&0x04 == 0 {
			return nil, errors.New("the last page is not flagged as the end of the stream")
		}
	}
	if len(packets) < 2 || len(partial) > 0 {
		return nil, errors.New("the stream has no audio")
	}
	head := packets[0]
	if len(head) < 19 || !bytes.HasPrefix(head, []byte("OpusHead")) || head[8] != 1 {
		return nil, errors.New("the first packet is not OpusHead")
	}
	info.Channels = int(head[9])
	info.PreSkip = int(binary.LittleEndian.Uint16(head[10:]))
	info.InputRate = int(binary.LittleEndian.Uint32(head[12:]))
	tag := packets[1]
	if len(tag) < 16 || !bytes.HasPrefix(tag, []byte("OpusTags")) {
		return nil, errors.New("the second packet is not OpusTags")
	}
	vendorLen := int(binary.LittleEndian.Uint32(tag[8:]))
	if 12+vendorLen > len(tag) {
		return nil, errors.New("OpusTags is truncated")
	}
	info.Vendor = string(tag[12 : 12+vendorLen])
	info.Packets = packets[2:]
	return info, nil
}
