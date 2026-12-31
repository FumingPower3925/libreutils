package metadatascrubber

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// Format identifies a supported container or media format.
type Format string

const (
	FormatUnknown Format = "unknown"
	FormatJPEG    Format = "jpeg"
	FormatPNG     Format = "png"
	FormatWebP    Format = "webp"
	FormatMP4     Format = "mp4"
	FormatMP3     Format = "mp3"
	FormatWAV     Format = "wav"
	FormatPDF     Format = "pdf"
)

// Report describes the result of scrubbing metadata from a file.
type Report struct {
	Format               Format   `json:"format"`
	OriginalSize         int      `json:"originalSize"`
	ScrubbedSize         int      `json:"scrubbedSize"`
	BytesRemoved         int      `json:"bytesRemoved"`
	MetadataBytesCleared int      `json:"metadataBytesCleared"`
	FieldsRemoved        []string `json:"fieldsRemoved"`
	Notes                []string `json:"notes,omitempty"`
}

var (
	// ErrUnsupportedFormat is returned when the input does not match any supported format.
	ErrUnsupportedFormat = errors.New("unsupported or unrecognized file format")
	// ErrMalformedFile is returned when a recognized container is truncated or structurally invalid.
	ErrMalformedFile = errors.New("malformed file structure")
)

// DetectFormat inspects magic bytes to identify the file format.
func DetectFormat(data []byte) Format {
	if len(data) < 4 {
		return FormatUnknown
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return FormatJPEG
	}
	if len(data) >= 8 && bytes.Equal(data[:8], pngSignature) {
		return FormatPNG
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return FormatWebP
	}
	if len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WAVE")) {
		return FormatWAV
	}
	if len(data) >= 5 && bytes.Equal(data[:5], []byte("%PDF-")) {
		return FormatPDF
	}
	if isISOBMFF(data) {
		return FormatMP4
	}
	if isMP3(data) {
		return FormatMP3
	}
	return FormatUnknown
}

// Scrub detects the file format and strips metadata losslessly.
func Scrub(data []byte) ([]byte, Report, error) {
	format := DetectFormat(data)
	switch format {
	case FormatJPEG:
		return scrubJPEG(data)
	case FormatPNG:
		return scrubPNG(data)
	case FormatWebP:
		return scrubWebP(data)
	case FormatMP4:
		return scrubMP4(data)
	case FormatMP3:
		return scrubMP3(data)
	case FormatWAV:
		return scrubWAV(data)
	case FormatPDF:
		return scrubPDF(data)
	default:
		return nil, Report{Format: FormatUnknown, OriginalSize: len(data), ScrubbedSize: len(data)}, ErrUnsupportedFormat
	}
}

var pngSignature = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

func scrubJPEG(data []byte) ([]byte, Report, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, Report{Format: FormatJPEG}, ErrMalformedFile
	}

	var out bytes.Buffer
	out.Grow(len(data))
	out.Write(data[:2]) // SOI

	var removed []string
	var cleared int
	pos := 2

	for pos < len(data) {
		if data[pos] != 0xFF {
			return nil, Report{Format: FormatJPEG}, fmt.Errorf("%w: expected JPEG marker at offset %d", ErrMalformedFile, pos)
		}
		// Skip fill 0xFF bytes per JPEG spec.
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			break
		}
		marker := data[pos]
		pos++

		// EOI
		if marker == 0xD9 {
			out.WriteByte(0xFF)
			out.WriteByte(0xD9)
			if pos < len(data) {
				trailing := len(data) - pos
				cleared += trailing
				removed = append(removed, fmt.Sprintf("Trailing data after EOI (%d bytes)", trailing))
			}
			break
		}

		// Standalone markers without length (TEM, RST0-RST7, SOI).
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD8) {
			out.WriteByte(0xFF)
			out.WriteByte(marker)
			continue
		}

		if len(data)-pos < 2 {
			return nil, Report{Format: FormatJPEG}, fmt.Errorf("%w: truncated JPEG segment length", ErrMalformedFile)
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || segLen > len(data)-pos {
			return nil, Report{Format: FormatJPEG}, fmt.Errorf("%w: invalid JPEG segment length %d", ErrMalformedFile, segLen)
		}
		payload := data[pos+2 : pos+segLen]

		// SOS (Start of Scan): copy header and entropy-coded scan data until next non-RST marker.
		if marker == 0xDA {
			out.WriteByte(0xFF)
			out.WriteByte(marker)
			out.Write(data[pos : pos+segLen])
			pos += segLen

			scanStart := pos
			for pos < len(data) {
				if data[pos] == 0xFF {
					if len(data)-pos < 2 {
						pos++
						break
					}
					next := data[pos+1]
					// 0x00 is byte-stuffing; 0xD0..0xD7 are restart markers; 0xFF is fill byte.
					if next == 0x00 || (next >= 0xD0 && next <= 0xD7) {
						pos += 2
						continue
					}
					if next == 0xFF {
						pos++
						continue
					}
					break
				}
				pos++
			}
			out.Write(data[scanStart:pos])
			continue
		}

		if shouldStripJPEGMarker(marker) {
			cleared += 2 + segLen
			removed = append(removed, describeJPEGMarker(marker, payload))
		} else {
			out.WriteByte(0xFF)
			out.WriteByte(marker)
			out.Write(data[pos : pos+segLen])
		}
		pos += segLen
	}

	res := out.Bytes()
	return res, Report{
		Format:               FormatJPEG,
		OriginalSize:         len(data),
		ScrubbedSize:         len(res),
		BytesRemoved:         len(data) - len(res),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
	}, nil
}

func shouldStripJPEGMarker(marker byte) bool {
	switch marker {
	case 0xE1, // APP1 (EXIF, XMP)
		0xEC, // APP12 (Picture Info / Ducky)
		0xED, // APP13 (IPTC / Photoshop IRB)
		0xFE: // COM (Comment)
		return true
	default:
		return false
	}
}

func describeJPEGMarker(marker byte, payload []byte) string {
	switch marker {
	case 0xE1:
		if bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
			return "APP1 (EXIF)"
		}
		if bytes.HasPrefix(payload, []byte("http://ns.adobe.com/xap/1.0/\x00")) ||
			bytes.HasPrefix(payload, []byte("http://ns.adobe.com/xmp/extension/\x00")) {
			return "APP1 (XMP)"
		}
		return "APP1"
	case 0xEC:
		return "APP12 (Picture Info)"
	case 0xED:
		return "APP13 (IPTC)"
	case 0xFE:
		return "COM (Comment)"
	default:
		return fmt.Sprintf("0xFF%02X", marker)
	}
}

func scrubPNG(data []byte) ([]byte, Report, error) {
	if len(data) < 8 || !bytes.Equal(data[:8], pngSignature) {
		return nil, Report{Format: FormatPNG}, ErrMalformedFile
	}

	var out bytes.Buffer
	out.Grow(len(data))
	out.Write(pngSignature)

	var removed []string
	var cleared int
	pos := uint64(8)
	total := uint64(len(data))
	seenIEND := false

	for pos < total {
		if total-pos < 12 {
			return nil, Report{Format: FormatPNG}, fmt.Errorf("%w: truncated PNG chunk header", ErrMalformedFile)
		}
		length := uint64(binary.BigEndian.Uint32(data[pos : pos+4]))
		chunkType := string(data[pos+4 : pos+8])
		// Overflow-safe check: 12 header+crc bytes already guaranteed available above.
		if length > total-pos-12 {
			return nil, Report{Format: FormatPNG}, fmt.Errorf("%w: truncated PNG chunk %q", ErrMalformedFile, chunkType)
		}
		totalChunkSize := 12 + length

		chunkData := data[pos+8 : pos+8+length]
		switch chunkType {
		case "tEXt", "zTXt", "iTXt", "eXIf", "tIME":
			cleared += int(totalChunkSize)
			removed = append(removed, describePNGChunk(chunkType, chunkData))
		default:
			out.Write(data[pos : pos+totalChunkSize])
		}

		pos += totalChunkSize
		if chunkType == "IEND" {
			seenIEND = true
			if pos < total {
				trailing := int(total - pos)
				cleared += trailing
				removed = append(removed, fmt.Sprintf("Trailing data after IEND (%d bytes)", trailing))
			}
			break
		}
	}

	if !seenIEND {
		return nil, Report{Format: FormatPNG}, fmt.Errorf("%w: missing PNG IEND chunk", ErrMalformedFile)
	}

	res := out.Bytes()
	return res, Report{
		Format:               FormatPNG,
		OriginalSize:         len(data),
		ScrubbedSize:         len(res),
		BytesRemoved:         len(data) - len(res),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
	}, nil
}

func describePNGChunk(chunkType string, payload []byte) string {
	if chunkType == "tEXt" || chunkType == "zTXt" || chunkType == "iTXt" {
		if idx := bytes.IndexByte(payload, 0); idx > 0 && idx <= 80 {
			kw := string(payload[:idx])
			return fmt.Sprintf("%s (%s)", chunkType, kw)
		}
	}
	return chunkType
}

func scrubWebP(data []byte) ([]byte, Report, error) {
	if len(data) < 12 || !bytes.Equal(data[:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WEBP")) {
		return nil, Report{Format: FormatWebP}, ErrMalformedFile
	}

	total := uint64(len(data))
	riffSize := uint64(binary.LittleEndian.Uint32(data[4:8]))
	end := total
	if riffSize <= total-8 {
		end = 8 + riffSize
	}
	if end < 12 {
		return nil, Report{Format: FormatWebP}, ErrMalformedFile
	}

	var body bytes.Buffer
	body.Grow(len(data))
	body.WriteString("WEBP")

	var removed []string
	var cleared int
	pos := uint64(12)

	for pos < end {
		if end-pos < 8 {
			return nil, Report{Format: FormatWebP}, fmt.Errorf("%w: truncated WebP chunk header", ErrMalformedFile)
		}
		fourCC := string(data[pos : pos+4])
		chunkSize := uint64(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		if chunkSize > total-pos-8 {
			return nil, Report{Format: FormatWebP}, fmt.Errorf("%w: truncated WebP chunk %q", ErrMalformedFile, fourCC)
		}
		pad := chunkSize & 1
		nextPos := pos + 8 + chunkSize
		if pad == 1 && total-nextPos >= 1 {
			nextPos++
		}

		switch fourCC {
		case "EXIF", "XMP ":
			cleared += int(nextPos - pos)
			if fourCC == "XMP " {
				removed = append(removed, "XMP")
			} else {
				removed = append(removed, fourCC)
			}
		case "VP8X":
			if chunkSize < 10 {
				return nil, Report{Format: FormatWebP}, fmt.Errorf("%w: invalid VP8X chunk", ErrMalformedFile)
			}
			chunkCopy := make([]byte, nextPos-pos)
			copy(chunkCopy, data[pos:nextPos])
			// Clear EXIF (bit 3 = 0x08) and XMP (bit 2 = 0x04) flags in VP8X header byte 0.
			chunkCopy[8] &^= 0x08 | 0x04
			body.Write(chunkCopy)
		default:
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
		Format:               FormatWebP,
		OriginalSize:         len(data),
		ScrubbedSize:         len(res),
		BytesRemoved:         len(data) - len(res),
		MetadataBytesCleared: cleared,
		FieldsRemoved:        removed,
	}, nil
}
