package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// oggCRCTable is the precomputed lookup table for Ogg's non-reflected CRC-32
// (polynomial 0x04C11DB7, MSB-first, init 0, final XOR 0).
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

func oggCRC32(page []byte) uint32 {
	var crc uint32
	for i, b := range page {
		// Bytes 22..25 hold the CRC field itself and are treated as zero.
		if i >= 22 && i < 26 {
			b = 0
		}
		crc = (crc << 8) ^ oggCRCTable[byte(crc>>24)^b]
	}
	return crc
}

type oggPage struct {
	headerType byte
	granulePos uint64
	serial     uint32
	seqNo      uint32
	crc        uint32
	segments   []byte
	body       []byte
	raw        []byte
}

func parseOggPages(data []byte) ([]oggPage, error) {
	if len(data) < 27 || string(data[:4]) != "OggS" {
		return nil, fmt.Errorf("%w: missing OggS capture pattern", ErrMalformedFile)
	}
	var pages []oggPage
	for pos := 0; pos < len(data); {
		if len(data)-pos < 27 || string(data[pos:pos+4]) != "OggS" {
			return nil, fmt.Errorf("%w: invalid Ogg page header at offset %d", ErrMalformedFile, pos)
		}
		if data[pos+4] != 0 {
			return nil, fmt.Errorf("%w: unsupported Ogg stream version %d", ErrUnsupportedFormat, data[pos+4])
		}
		numSegs := int(data[pos+26])
		if pos+27+numSegs > len(data) {
			return nil, fmt.Errorf("%w: truncated Ogg segment table", ErrMalformedFile)
		}
		segs := data[pos+27 : pos+27+numSegs]
		bodyLen := 0
		for _, s := range segs {
			bodyLen += int(s)
		}
		pageEnd := pos + 27 + numSegs + bodyLen
		if pageEnd > len(data) {
			return nil, fmt.Errorf("%w: truncated Ogg page body", ErrMalformedFile)
		}
		pages = append(pages, oggPage{
			headerType: data[pos+5],
			granulePos: binary.LittleEndian.Uint64(data[pos+6 : pos+14]),
			serial:     binary.LittleEndian.Uint32(data[pos+14 : pos+18]),
			seqNo:      binary.LittleEndian.Uint32(data[pos+18 : pos+22]),
			crc:        binary.LittleEndian.Uint32(data[pos+22 : pos+26]),
			segments:   segs,
			body:       data[pos+27+numSegs : pageEnd],
			raw:        data[pos:pageEnd],
		})
		pos = pageEnd
	}
	return pages, nil
}

func buildOggPage(headerType byte, granulePos uint64, serial, seqNo uint32, segments, body []byte) []byte {
	out := make([]byte, 27+len(segments)+len(body))
	copy(out[0:4], "OggS")
	out[4] = 0
	out[5] = headerType
	binary.LittleEndian.PutUint64(out[6:14], granulePos)
	binary.LittleEndian.PutUint32(out[14:18], serial)
	binary.LittleEndian.PutUint32(out[18:22], seqNo)
	out[26] = byte(len(segments))
	copy(out[27:27+len(segments)], segments)
	copy(out[27+len(segments):], body)
	binary.LittleEndian.PutUint32(out[22:26], oggCRC32(out))
	return out
}

var (
	minimalOpusTags   = []byte("OpusTags\x00\x00\x00\x00\x00\x00\x00\x00")
	minimalVorbisComm = []byte("\x03vorbis\x00\x00\x00\x00\x00\x00\x00\x00\x01")
)

func scrubOGG(data []byte, rep *Report) ([]byte, error) {
	pages, err := parseOggPages(data)
	if err != nil {
		return nil, err
	}

	// Identify codec of each logical bitstream by its BOS page.
	type codecKind uint8
	const (
		codecUnknown codecKind = iota
		codecOpus
		codecVorbis
	)
	codecs := map[uint32]codecKind{}
	for _, p := range pages {
		if p.headerType&0x02 != 0 { // BOS
			switch {
			case bytes.HasPrefix(p.body, []byte("OpusHead")):
				codecs[p.serial] = codecOpus
			case bytes.HasPrefix(p.body, []byte("\x01vorbis")):
				codecs[p.serial] = codecVorbis
			}
		}
	}
	if len(codecs) == 0 {
		return nil, fmt.Errorf("%w: Ogg stream is neither Opus nor Vorbis", ErrUnsupportedFormat)
	}

	// For each logical bitstream, locate the comment header packet (packet #1,
	// 0-indexed) and collect all pages that span it (plus any packet sharing
	// its final page, e.g. Vorbis setup header).
	type streamRewrite struct {
		startPageIdx int // first page of comment packet
		endPageIdx   int // last page touched by comment packet (inclusive)
		newPages     [][]byte
		seqDelta     int32 // len(newPages) - (endPageIdx - startPageIdx + 1)
	}
	rewrites := map[uint32]*streamRewrite{}
	anyChanged := false

	for serial, codec := range codecs {
		// Gather page indices belonging to this serial in order.
		var sPages []int
		for idx, p := range pages {
			if p.serial == serial {
				sPages = append(sPages, idx)
			}
		}
		if len(sPages) < 2 {
			continue
		}

		// Walk packets starting from page 1 (after BOS page 0).
		// Collect all packets contained in the header pages up through the
		// page that finishes the comment packet.
		var pktBuf bytes.Buffer
		var headerPackets [][]byte
		var commentEndLocalIdx = -1
		commentStartLocalIdx := 1

		for li := 1; li < len(sPages); li++ {
			p := pages[sPages[li]]
			off := 0
			for _, seg := range p.segments {
				pktBuf.Write(p.body[off : off+int(seg)])
				off += int(seg)
				if seg < 255 {
					headerPackets = append(headerPackets, bytes.Clone(pktBuf.Bytes()))
					pktBuf.Reset()
				}
			}
			if len(headerPackets) >= 1 && commentEndLocalIdx < 0 {
				// First non-BOS packet finished on this page!
				// If a subsequent packet started on this page and continues
				// onto the next page (e.g., large Vorbis setup header), keep
				// consuming pages until pktBuf is empty.
				if pktBuf.Len() == 0 {
					commentEndLocalIdx = li
					break
				}
			} else if commentEndLocalIdx < 0 && len(headerPackets) >= 1 && pktBuf.Len() == 0 {
				commentEndLocalIdx = li
				break
			}
		}
		if len(headerPackets) == 0 || commentEndLocalIdx < 0 {
			continue
		}

		commentPkt := headerPackets[0]
		var replacement []byte
		switch codec {
		case codecOpus:
			if !bytes.HasPrefix(commentPkt, []byte("OpusTags")) {
				continue
			}
			if bytes.Equal(commentPkt, minimalOpusTags) {
				continue // already clean
			}
			rep.removed("OpusTags")
			extractVorbisComment(commentPkt[8:], rep)
			replacement = minimalOpusTags
		case codecVorbis:
			if !bytes.HasPrefix(commentPkt, []byte("\x03vorbis")) {
				continue
			}
			if bytes.Equal(commentPkt, minimalVorbisComm) {
				continue // already clean
			}
			rep.removed("Vorbis comment header")
			extractVorbisComment(commentPkt[7:], rep)
			replacement = minimalVorbisComm
		}

		headerPackets[0] = replacement
		anyChanged = true

		// Re-packetize headerPackets into one or more Ogg pages starting at
		// sequence number pages[sPages[commentStartLocalIdx]].seqNo.
		baseSeq := pages[sPages[commentStartLocalIdx]].seqNo
		endGranule := pages[sPages[commentEndLocalIdx]].granulePos
		newPages := packOggPackets(headerPackets, serial, baseSeq, endGranule)

		oldCount := commentEndLocalIdx - commentStartLocalIdx + 1
		rewrites[serial] = &streamRewrite{
			startPageIdx: sPages[commentStartLocalIdx],
			endPageIdx:   sPages[commentEndLocalIdx],
			newPages:     newPages,
			seqDelta:     int32(len(newPages) - oldCount),
		}
	}

	if !anyChanged {
		return bytes.Clone(data), nil
	}

	var out bytes.Buffer
	out.Grow(len(data))
	for idx, p := range pages {
		rw := rewrites[p.serial]
		if rw != nil {
			if idx == rw.startPageIdx {
				for _, np := range rw.newPages {
					out.Write(np)
				}
				continue
			}
			if idx > rw.startPageIdx && idx <= rw.endPageIdx {
				continue
			}
			if idx > rw.endPageIdx && rw.seqDelta != 0 {
				newSeq := uint32(int64(p.seqNo) + int64(rw.seqDelta))
				out.Write(buildOggPage(p.headerType, p.granulePos, p.serial, newSeq, p.segments, p.body))
				continue
			}
		}
		out.Write(p.raw)
	}

	res := out.Bytes()
	if !verifyOggPreserved(pages, res) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = max(len(data)-len(res), 0)
	return res, nil
}

// packOggPackets encodes packets into minimal valid Ogg pages (granulePos 0 on
// header pages, endGranule on the last page).
func packOggPackets(packets [][]byte, serial, startSeq uint32, endGranule uint64) [][]byte {
	var pages [][]byte
	var segs []byte
	var body bytes.Buffer
	seq := startSeq
	continuation := false

	flush := func(granule uint64) {
		var hdrType byte
		if continuation {
			hdrType |= 0x01
		}
		pages = append(pages, buildOggPage(hdrType, granule, serial, seq, segs, body.Bytes()))
		seq++
		segs = segs[:0]
		body.Reset()
	}

	for pi, pkt := range packets {
		pos := 0
		for {
			rem := len(pkt) - pos
			chunk := min(rem, 255)
			if len(segs) == 255 {
				flush(0xFFFFFFFFFFFFFFFF)
				continuation = true
			}
			segs = append(segs, byte(chunk))
			body.Write(pkt[pos : pos+chunk])
			pos += chunk
			if chunk < 255 {
				// Packet terminated.
				continuation = false
				break
			}
			// If exact multiple of 255, need a 0-length terminating lace.
			if pos == len(pkt) {
				if len(segs) == 255 {
					flush(0xFFFFFFFFFFFFFFFF)
					continuation = true
				}
				segs = append(segs, 0)
				continuation = false
				break
			}
		}
		if pi == len(packets)-1 && len(segs) > 0 {
			flush(endGranule)
		}
	}
	return pages
}

func verifyOggPreserved(inPages []oggPage, outBytes []byte) bool {
	outPages, err := parseOggPages(outBytes)
	if err != nil || len(outPages) == 0 {
		return false
	}
	for _, p := range outPages {
		if oggCRC32(p.raw) != p.crc {
			return false
		}
	}
	// Verify every non-header packet (from packet #2 onward per serial) matches byte-for-byte.
	inAudio := extractOggAudioPackets(inPages)
	outAudio := extractOggAudioPackets(outPages)
	if len(inAudio) != len(outAudio) {
		return false
	}
	for serial, inPkts := range inAudio {
		outPkts := outAudio[serial]
		if len(inPkts) != len(outPkts) {
			return false
		}
		for i := range inPkts {
			if !bytes.Equal(inPkts[i], outPkts[i]) {
				return false
			}
		}
	}
	return true
}

func extractOggAudioPackets(pages []oggPage) map[uint32][][]byte {
	bySerial := map[uint32][][]byte{}
	bufs := map[uint32]*bytes.Buffer{}
	pktCounts := map[uint32]int{}
	for _, p := range pages {
		buf := bufs[p.serial]
		if buf == nil {
			buf = &bytes.Buffer{}
			bufs[p.serial] = buf
		}
		off := 0
		for _, seg := range p.segments {
			buf.Write(p.body[off : off+int(seg)])
			off += int(seg)
			if seg < 255 {
				idx := pktCounts[p.serial]
				pktCounts[p.serial] = idx + 1
				// Skip packet 1 (comment header); verify BOS (0) and all subsequent packets (2+).
				if idx != 1 {
					bySerial[p.serial] = append(bySerial[p.serial], bytes.Clone(buf.Bytes()))
				}
				buf.Reset()
			}
		}
	}
	return bySerial
}
