package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

func isISOBMFF(data []byte) bool {
	if len(data) < 12 {
		return false
	}
	size := binary.BigEndian.Uint32(data[0:4])
	boxType := string(data[4:8])
	if boxType == "ftyp" && size >= 12 && int(size) <= len(data) {
		return true
	}
	return false
}

type boxMapping struct {
	origStart uint64
	origEnd   uint64
	newStart  uint64
}

func scrubMP4(data []byte) ([]byte, Report, error) {
	if !isISOBMFF(data) {
		return nil, Report{Format: FormatMP4}, ErrMalformedFile
	}

	var removed []string
	var cleared int
	var mappings []boxMapping
	var out bytes.Buffer
	out.Grow(len(data))

	pos := uint64(0)
	total := uint64(len(data))

	for pos < total {
		hdrSize, boxSize, boxType, err := readBoxHeader(data, pos, total)
		if err != nil {
			return nil, Report{Format: FormatMP4}, err
		}
		boxEnd := pos + boxSize

		if shouldStripMP4Box(boxType) {
			cleared += int(boxSize)
			removed = append(removed, boxType)
			pos = boxEnd
			continue
		}

		newStart := uint64(out.Len())
		if isMP4ContainerBox(boxType) {
			rebuilt, subRemoved, subCleared, err := rebuildMP4Container(data[pos:boxEnd], boxType, boxType)
			if err != nil {
				return nil, Report{Format: FormatMP4}, err
			}
			removed = append(removed, subRemoved...)
			cleared += subCleared
			out.Write(rebuilt)
		} else {
			out.Write(data[pos:boxEnd])
			mappings = append(mappings, boxMapping{
				origStart: pos,
				origEnd:   boxEnd,
				newStart:  newStart,
			})
		}

		_ = hdrSize
		pos = boxEnd
	}

	res := out.Bytes()
	if err := patchMP4Offsets(res, 0, uint64(len(res)), mappings); err != nil {
		return nil, Report{Format: FormatMP4}, err
	}

	return res, Report{
		Format:               FormatMP4,
		OriginalSize:         len(data),
		ScrubbedSize:         len(res),
		BytesRemoved:         len(data) - len(res),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
	}, nil
}

func readBoxHeader(data []byte, pos, end uint64) (hdrSize uint64, boxSize uint64, boxType string, err error) {
	if pos+8 > end {
		return 0, 0, "", fmt.Errorf("%w: truncated ISO-BMFF box header at %d", ErrMalformedFile, pos)
	}
	rawSize := uint64(binary.BigEndian.Uint32(data[pos : pos+4]))
	boxType = string(data[pos+4 : pos+8])
	hdrSize = 8
	switch rawSize {
	case 0:
		boxSize = end - pos
	case 1:
		if pos+16 > end {
			return 0, 0, "", fmt.Errorf("%w: truncated 64-bit ISO-BMFF box size", ErrMalformedFile)
		}
		boxSize = binary.BigEndian.Uint64(data[pos+8 : pos+16])
		hdrSize = 16
	default:
		boxSize = rawSize
	}
	if boxSize < hdrSize || pos+boxSize > end {
		return 0, 0, "", fmt.Errorf("%w: invalid ISO-BMFF box %q size %d", ErrMalformedFile, boxType, boxSize)
	}
	return hdrSize, boxSize, boxType, nil
}

func shouldStripMP4Box(boxType string) bool {
	switch boxType {
	case "udta", "meta", "free", "skip":
		return true
	default:
		return false
	}
}

func isMP4ContainerBox(boxType string) bool {
	switch boxType {
	case "moov", "trak", "mdia", "minf", "stbl", "edts", "dinf":
		return true
	default:
		return false
	}
}

func rebuildMP4Container(boxBytes []byte, boxType, path string) ([]byte, []string, int, error) {
	hdrSize, boxSize, _, err := readBoxHeader(boxBytes, 0, uint64(len(boxBytes)))
	if err != nil {
		return nil, nil, 0, err
	}

	var children bytes.Buffer
	var removed []string
	var cleared int

	pos := hdrSize
	for pos < boxSize {
		_, childSize, childType, err := readBoxHeader(boxBytes, pos, boxSize)
		if err != nil {
			return nil, nil, 0, err
		}
		childPath := path + "/" + childType
		childSlice := boxBytes[pos : pos+childSize]

		if shouldStripMP4Box(childType) {
			cleared += int(childSize)
			removed = append(removed, childPath)
		} else if isMP4ContainerBox(childType) {
			rebuilt, subRem, subClr, err := rebuildMP4Container(childSlice, childType, childPath)
			if err != nil {
				return nil, nil, 0, err
			}
			removed = append(removed, subRem...)
			cleared += subClr
			children.Write(rebuilt)
		} else {
			children.Write(childSlice)
		}
		pos += childSize
	}

	newSize := hdrSize + uint64(children.Len())
	var out bytes.Buffer
	out.Grow(int(newSize))
	if hdrSize == 16 || newSize > math.MaxUint32 {
		var hdr [16]byte
		binary.BigEndian.PutUint32(hdr[0:4], 1)
		copy(hdr[4:8], boxType)
		binary.BigEndian.PutUint64(hdr[8:16], newSize)
		out.Write(hdr[:])
	} else {
		var hdr [8]byte
		binary.BigEndian.PutUint32(hdr[0:4], uint32(newSize))
		copy(hdr[4:8], boxType)
		out.Write(hdr[:])
	}
	out.Write(children.Bytes())
	return out.Bytes(), removed, cleared, nil
}

func remapOffset(orig uint64, mappings []boxMapping) (uint64, bool) {
	for _, m := range mappings {
		if orig >= m.origStart && orig < m.origEnd {
			return m.newStart + (orig - m.origStart), true
		}
	}
	return orig, false
}

func patchMP4Offsets(data []byte, start, end uint64, mappings []boxMapping) error {
	pos := start
	for pos < end {
		hdrSize, boxSize, boxType, err := readBoxHeader(data, pos, end)
		if err != nil {
			return err
		}
		payloadStart := pos + hdrSize
		boxEnd := pos + boxSize

		switch {
		case isMP4ContainerBox(boxType):
			if err := patchMP4Offsets(data, payloadStart, boxEnd, mappings); err != nil {
				return err
			}
		case boxType == "stco":
			// FullBox: 4 bytes version/flags + 4 bytes entry_count + entry_count * 4 bytes.
			if payloadStart+8 > boxEnd {
				return fmt.Errorf("%w: truncated stco box", ErrMalformedFile)
			}
			count := uint64(binary.BigEndian.Uint32(data[payloadStart+4 : payloadStart+8]))
			tableStart := payloadStart + 8
			if tableStart+count*4 > boxEnd {
				return fmt.Errorf("%w: truncated stco table", ErrMalformedFile)
			}
			for i := uint64(0); i < count; i++ {
				offPos := tableStart + i*4
				origOff := uint64(binary.BigEndian.Uint32(data[offPos : offPos+4]))
				if newOff, ok := remapOffset(origOff, mappings); ok {
					if newOff > math.MaxUint32 {
						return fmt.Errorf("%w: stco offset overflow", ErrMalformedFile)
					}
					binary.BigEndian.PutUint32(data[offPos:offPos+4], uint32(newOff))
				}
			}
		case boxType == "co64":
			// FullBox: 4 bytes version/flags + 4 bytes entry_count + entry_count * 8 bytes.
			if payloadStart+8 > boxEnd {
				return fmt.Errorf("%w: truncated co64 box", ErrMalformedFile)
			}
			count := uint64(binary.BigEndian.Uint32(data[payloadStart+4 : payloadStart+8]))
			tableStart := payloadStart + 8
			if tableStart+count*8 > boxEnd {
				return fmt.Errorf("%w: truncated co64 table", ErrMalformedFile)
			}
			for i := uint64(0); i < count; i++ {
				offPos := tableStart + i*8
				origOff := binary.BigEndian.Uint64(data[offPos : offPos+8])
				if newOff, ok := remapOffset(origOff, mappings); ok {
					binary.BigEndian.PutUint64(data[offPos:offPos+8], newOff)
				}
			}
		}

		pos = boxEnd
	}
	return nil
}

func isMP3(data []byte) bool {
	if len(data) >= 10 && bytes.Equal(data[:3], []byte("ID3")) {
		return true
	}
	// MPEG audio frame sync: 11 set bits (0xFF followed by 0xE0 mask) and valid layer (!= 00).
	if len(data) >= 4 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 && (data[1]&0x06) != 0x00 {
		return true
	}
	return false
}

func scrubMP3(data []byte) ([]byte, Report, error) {
	if !isMP3(data) {
		return nil, Report{Format: FormatMP3}, ErrMalformedFile
	}

	start := 0
	end := len(data)
	var removed []string
	var cleared int

	// Strip one or more leading ID3v2 tags.
	for start+10 <= end && bytes.Equal(data[start:start+3], []byte("ID3")) {
		verMajor := data[start+3]
		flags := data[start+5]
		if (data[start+6]|data[start+7]|data[start+8]|data[start+9])&0x80 != 0 {
			return nil, Report{Format: FormatMP3}, fmt.Errorf("%w: invalid ID3v2 synchsafe size", ErrMalformedFile)
		}
		tagSize := int(data[start+6])<<21 | int(data[start+7])<<14 | int(data[start+8])<<7 | int(data[start+9])
		total := 10 + tagSize
		if flags&0x10 != 0 {
			total += 10 // ID3v2.4 footer
		}
		if start+total > end {
			return nil, Report{Format: FormatMP3}, fmt.Errorf("%w: truncated ID3v2 tag", ErrMalformedFile)
		}
		cleared += total
		removed = append(removed, fmt.Sprintf("ID3v2.%d", verMajor))
		start += total
	}

	// Strip trailing ID3v1 and APEv2/APEv1 tags (in any order).
	for {
		strippedAny := false

		if end-start >= 128 && bytes.Equal(data[end-128:end-125], []byte("TAG")) {
			end -= 128
			cleared += 128
			removed = append(removed, "ID3v1")
			strippedAny = true
			// Check for Enhanced ID3v1 ("TAG+", 227 bytes immediately before ID3v1).
			if end-start >= 227 && bytes.Equal(data[end-227:end-223], []byte("TAG+")) {
				end -= 227
				cleared += 227
				removed = append(removed, "ID3v1 Enhanced")
			}
		}

		if end-start >= 32 && bytes.Equal(data[end-32:end-24], []byte("APETAGEX")) {
			footer := data[end-32 : end]
			apeSize := int(binary.LittleEndian.Uint32(footer[12:16])) // items + footer
			apeFlags := binary.LittleEndian.Uint32(footer[20:24])
			total := apeSize
			if apeFlags&(1<<31) != 0 {
				total += 32 // APE header present
			}
			if total >= 32 && total <= end-start {
				end -= total
				cleared += total
				removed = append(removed, "APEv2")
				strippedAny = true
			}
		}

		if !strippedAny {
			break
		}
	}

	res := make([]byte, end-start)
	copy(res, data[start:end])

	return res, Report{
		Format:               FormatMP3,
		OriginalSize:         len(data),
		ScrubbedSize:         len(res),
		BytesRemoved:         len(data) - len(res),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
	}, nil
}

func scrubWAV(data []byte) ([]byte, Report, error) {
	if len(data) < 12 || !bytes.Equal(data[:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WAVE")) {
		return nil, Report{Format: FormatWAV}, ErrMalformedFile
	}

	riffSize := int(binary.LittleEndian.Uint32(data[4:8]))
	end := min(8+riffSize, len(data))
	if end < 12 {
		return nil, Report{Format: FormatWAV}, ErrMalformedFile
	}

	var body bytes.Buffer
	body.Grow(len(data))
	body.WriteString("WAVE")

	var removed []string
	var cleared int
	pos := 12

	for pos < end {
		if pos+8 > end {
			return nil, Report{Format: FormatWAV}, fmt.Errorf("%w: truncated WAV chunk header", ErrMalformedFile)
		}
		chunkID := string(data[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		padded := chunkSize + (chunkSize & 1)
		if chunkSize < 0 || pos+8+chunkSize > len(data) {
			return nil, Report{Format: FormatWAV}, fmt.Errorf("%w: truncated WAV chunk %q", ErrMalformedFile, chunkID)
		}
		nextPos := pos + 8 + padded
		if nextPos > len(data) {
			nextPos = pos + 8 + chunkSize
		}

		payload := data[pos+8 : pos+8+chunkSize]
		strip := false
		label := strings.TrimSpace(chunkID)

		switch {
		case chunkID == "LIST" && len(payload) >= 4 && strings.EqualFold(string(payload[:4]), "INFO"):
			strip = true
			label = "LIST/INFO"
		case strings.EqualFold(chunkID, "id3 "):
			strip = true
			label = "id3"
		case chunkID == "bext":
			strip = true
			label = "bext"
		case chunkID == "iXML":
			strip = true
			label = "iXML"
		case chunkID == "DISP":
			strip = true
			label = "DISP"
		}

		if strip {
			cleared += nextPos - pos
			removed = append(removed, label)
		} else {
			body.Write(data[pos:nextPos])
		}
		pos = nextPos
	}

	var out bytes.Buffer
	out.Grow(8 + body.Len())
	out.WriteString("RIFF")
	var sz [4]byte
	binary.LittleEndian.PutUint32(sz[:], uint32(body.Len()))
	out.Write(sz[:])
	out.Write(body.Bytes())

	res := out.Bytes()
	return res, Report{
		Format:               FormatWAV,
		OriginalSize:         len(data),
		ScrubbedSize:         len(res),
		BytesRemoved:         len(data) - len(res),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
	}, nil
}
