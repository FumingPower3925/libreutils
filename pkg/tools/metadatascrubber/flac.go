package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

type flacBlock struct {
	blockType byte
	isLast    bool
	start     int
	payload   span
	end       int
}

// parseFLACBlocks walks the metadata blocks starting after "fLaC" and returns
// the blocks plus the offset where audio frames begin.
func parseFLACBlocks(data []byte) (blocks []flacBlock, audioStart int, err error) {
	if len(data) < 42 || string(data[:4]) != "fLaC" {
		return nil, 0, fmt.Errorf("%w: missing FLAC signature", ErrMalformedFile)
	}
	pos := 4
	for {
		if pos+4 > len(data) {
			return nil, 0, fmt.Errorf("%w: truncated FLAC metadata block header", ErrMalformedFile)
		}
		hdr := data[pos]
		isLast := hdr&0x80 != 0
		blockType := hdr & 0x7F
		if blockType == 127 {
			return nil, 0, fmt.Errorf("%w: invalid FLAC metadata block type 127", ErrMalformedFile)
		}
		length := int(data[pos+1])<<16 | int(data[pos+2])<<8 | int(data[pos+3])
		if length > len(data)-pos-4 {
			return nil, 0, fmt.Errorf("%w: truncated FLAC metadata block (type %d)", ErrMalformedFile, blockType)
		}
		b := flacBlock{
			blockType: blockType,
			isLast:    isLast,
			start:     pos,
			payload:   span{pos + 4, pos + 4 + length},
			end:       pos + 4 + length,
		}
		if len(blocks) == 0 && (b.blockType != 0 || length != 34) {
			return nil, 0, fmt.Errorf("%w: FLAC does not start with a 34-byte STREAMINFO block", ErrMalformedFile)
		}
		blocks = append(blocks, b)
		pos = b.end
		if isLast {
			return blocks, pos, nil
		}
		if len(blocks) > 4096 {
			return nil, 0, fmt.Errorf("%w: too many FLAC metadata blocks", ErrMalformedFile)
		}
	}
}

func scrubFLAC(data []byte, rep *Report) ([]byte, error) {
	blocks, audioStart, err := parseFLACBlocks(data)
	if err != nil {
		return nil, err
	}

	var kept []flacBlock
	var zeroedPadding []bool
	for _, b := range blocks {
		payload := data[b.payload.start:b.payload.end]
		switch b.blockType {
		case 0: // STREAMINFO
			kept = append(kept, b)
			zeroedPadding = append(zeroedPadding, false)
		case 1: // PADDING
			hasNonZero := len(bytes.TrimLeft(payload, "\x00")) > 0
			if hasNonZero {
				rep.removed("FLAC PADDING (leftover data)")
				rep.addEntry("Container", "FLAC Padding", formatByteSummary("Non-zero padding cleared", len(payload)))
			}
			kept = append(kept, b)
			zeroedPadding = append(zeroedPadding, hasNonZero)
		case 3: // SEEKTABLE
			kept = append(kept, b)
			zeroedPadding = append(zeroedPadding, false)
			rep.kept("FLAC SEEKTABLE")
			rep.addKeptEntry("Audio", "SEEKTABLE", formatByteSummary("Seek table preserved", len(payload)))
		case 5: // CUESHEET
			kept = append(kept, b)
			zeroedPadding = append(zeroedPadding, false)
			rep.kept("FLAC CUESHEET")
			rep.addKeptEntry("Audio", "CUESHEET", formatByteSummary("Cue sheet preserved", len(payload)))
		case 4: // VORBIS_COMMENT
			rep.removed("VORBIS_COMMENT")
			extractVorbisComment(payload, rep)
		case 6: // PICTURE
			rep.removed("PICTURE (cover art)")
			extractFLACPicture(payload, rep)
		case 2: // APPLICATION
			id := ""
			if len(payload) >= 4 && isPrintableASCII(payload[:4]) {
				id = string(payload[:4])
			}
			label := "FLAC APPLICATION block"
			if id != "" {
				label = fmt.Sprintf("FLAC APPLICATION (%s)", id)
			}
			rep.removed("%s", label)
			rep.addEntry("Container", label, formatByteSummary("Application metadata", len(payload)))
		default:
			rep.removed("FLAC block type %d", b.blockType)
			rep.addEntry("Container", fmt.Sprintf("FLAC block %d", b.blockType), formatByteSummary("Removed block", len(payload)))
		}
	}

	var out bytes.Buffer
	out.Grow(len(data))
	out.WriteString("fLaC")
	for i, b := range kept {
		hdr := b.blockType & 0x7F
		if i == len(kept)-1 {
			hdr |= 0x80
		}
		pLen := b.payload.len()
		out.Write([]byte{hdr, byte(pLen >> 16), byte(pLen >> 8), byte(pLen)})
		if zeroedPadding[i] {
			out.Write(make([]byte, pLen))
		} else {
			out.Write(data[b.payload.start:b.payload.end])
		}
	}
	outAudioStart := out.Len()
	out.Write(data[audioStart:])

	res := out.Bytes()
	// Verify STREAMINFO and audio frames came through byte-for-byte.
	outBlocks, verifyAudioStart, err := parseFLACBlocks(res)
	if err != nil || len(outBlocks) == 0 || verifyAudioStart != outAudioStart {
		return nil, errVerification
	}
	if !bytes.Equal(data[blocks[0].payload.start:blocks[0].payload.end], res[outBlocks[0].payload.start:outBlocks[0].payload.end]) {
		return nil, errVerification
	}
	if !bytes.Equal(data[audioStart:], res[verifyAudioStart:]) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = max(len(data)-len(res), 0)
	return res, nil
}

// extractVorbisComment decodes a standard Vorbis comment payload (used by
// FLAC VORBIS_COMMENT, Ogg Vorbis, and Ogg Opus OpusTags).
func extractVorbisComment(payload []byte, rep *Report) {
	if len(payload) < 8 {
		return
	}
	vendorLen := uint64(binary.LittleEndian.Uint32(payload[0:4]))
	if vendorLen > uint64(len(payload)-4) {
		return
	}
	pos := 4 + int(vendorLen)
	if vendor := strings.TrimSpace(string(payload[4:pos])); vendor != "" {
		rep.addEntry("Software", "Vendor", vendor)
	}
	if pos+4 > len(payload) {
		return
	}
	count := binary.LittleEndian.Uint32(payload[pos : pos+4])
	pos += 4
	limit := min(int(count), maxReportEntries)
	for range limit {
		if pos+4 > len(payload) {
			break
		}
		cLen := uint64(binary.LittleEndian.Uint32(payload[pos : pos+4]))
		pos += 4
		if cLen > uint64(len(payload)-pos) {
			break
		}
		comment := string(payload[pos : pos+int(cLen)])
		pos += int(cLen)
		if key, val, ok := strings.Cut(comment, "="); ok {
			key = strings.TrimSpace(key)
			if key != "" && val != "" {
				rep.addEntry(vorbisTagCategory(key), key, val)
			}
		} else if comment != "" {
			rep.addEntry("Audio", "Comment", comment)
		}
	}
}

func vorbisTagCategory(key string) string {
	switch strings.ToUpper(key) {
	case "ARTIST", "ALBUMARTIST", "COMPOSER", "PERFORMER", "AUTHOR", "COPYRIGHT", "ORGANIZATION", "PUBLISHER", "CONTACT":
		return "Author"
	case "DATE", "YEAR", "ORIGINALDATE":
		return "Dates"
	case "ENCODER", "ENCODED-BY", "ENCODED_BY", "SOFTWARE", "WRITING_APPLICATION":
		return "Software"
	case "COMMENT", "DESCRIPTION":
		return "Comment"
	case "LOCATION":
		return "GPS"
	default:
		return "Audio"
	}
}

func extractFLACPicture(payload []byte, rep *Report) {
	mime := "image"
	imgLen := len(payload)
	if len(payload) >= 8 {
		mimeLen := uint64(binary.BigEndian.Uint32(payload[4:8]))
		if 8+mimeLen <= uint64(len(payload)) {
			if m := strings.TrimSpace(string(payload[8 : 8+mimeLen])); m != "" {
				mime = m
			}
			pos := 8 + int(mimeLen)
			if pos+4 <= len(payload) {
				descLen := uint64(binary.BigEndian.Uint32(payload[pos : pos+4]))
				pos += 4 + int(descLen)
				if pos+20 <= len(payload) {
					imgLen = int(binary.BigEndian.Uint32(payload[pos+16 : pos+20]))
				}
			}
		}
	}
	rep.addEntry("Audio", "Cover Art (PICTURE)", fmt.Sprintf("Cover art (%s, %s)", mime, formatCompactBytes(imgLen)))
}
