package metadatascrubber

import (
	"bytes"
	"fmt"
)

func isGIF(data []byte) bool {
	return len(data) >= 13 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")))
}

// skipGIFSubBlocks advances past a sequence of GIF data sub-blocks ending with
// a 0-length terminator and returns the end offset and concatenated payload.
func readGIFSubBlocks(data []byte, pos int) (payload []byte, end int, err error) {
	const maxSubBlockBytes = 32 << 20
	for {
		if pos >= len(data) {
			return nil, 0, fmt.Errorf("%w: truncated GIF sub-block", ErrMalformedFile)
		}
		n := int(data[pos])
		pos++
		if n == 0 {
			return payload, pos, nil
		}
		if n > len(data)-pos {
			return nil, 0, fmt.Errorf("%w: truncated GIF sub-block data", ErrMalformedFile)
		}
		if len(payload)+n <= maxSubBlockBytes {
			payload = append(payload, data[pos:pos+n]...)
		}
		pos += n
	}
}

// skipGIFSubBlocksFast advances past GIF sub-blocks without copying their data.
func skipGIFSubBlocksFast(data []byte, pos int) (int, error) {
	for {
		if pos >= len(data) {
			return 0, fmt.Errorf("%w: truncated GIF sub-block", ErrMalformedFile)
		}
		n := int(data[pos])
		pos++
		if n == 0 {
			return pos, nil
		}
		if n > len(data)-pos {
			return 0, fmt.Errorf("%w: truncated GIF sub-block data", ErrMalformedFile)
		}
		pos += n
	}
}

// skipGIFXMP reads the body of a GIF XMP Application Extension ("XMP DataXMP").
// Per the XMP Specification Part 3, XMP in GIF is stored directly after the
// 11-byte app identifier followed by a 258-byte "magic trailer" (0x01, 0xFF,
// 0xFE, ..., 0x01, 0x00, 0x00). Standard sub-block encoding is also tolerated.
func skipGIFXMP(data []byte, pos int) (xmlBytes []byte, end int, err error) {
	// Look for the XMP magic trailer's distinctive start (0x01 0xFF 0xFE 0xFD)
	// followed by the 258-byte sequence ending in 0x00 0x00.
	magicPrefix := []byte{0x01, 0xFF, 0xFE, 0xFD}
	if i := bytes.Index(data[pos:], magicPrefix); i >= 0 && pos+i+258 <= len(data) {
		trailer := data[pos+i : pos+i+258]
		valid := trailer[0] == 0x01 && trailer[256] == 0x00 && trailer[257] == 0x00
		if valid {
			for k := 1; k <= 255; k++ {
				if trailer[k] != byte(256-k) {
					valid = false
					break
				}
			}
		}
		if valid {
			return data[pos : pos+i], pos + i + 258, nil
		}
	}
	return readGIFSubBlocks(data, pos)
}

func scrubGIF(data []byte, rep *Report) ([]byte, error) {
	if !isGIF(data) {
		return nil, fmt.Errorf("%w: missing GIF header", ErrMalformedFile)
	}
	pos := 13
	packed := data[10]
	if packed&0x80 != 0 {
		gctSize := 3 * (1 << ((packed & 0x07) + 1))
		if pos+gctSize > len(data) {
			return nil, fmt.Errorf("%w: truncated GIF global color table", ErrMalformedFile)
		}
		pos += gctSize
	}

	var out bytes.Buffer
	out.Grow(len(data))
	out.Write(data[:pos])

	var foundTrailer bool
	for pos < len(data) {
		introducer := data[pos]
		switch introducer {
		case 0x3B: // Trailer
			out.WriteByte(0x3B)
			pos++
			foundTrailer = true
		case 0x2C: // Image Descriptor
			start := pos
			if pos+10 > len(data) {
				return nil, fmt.Errorf("%w: truncated GIF image descriptor", ErrMalformedFile)
			}
			imgPacked := data[pos+9]
			pos += 10
			if imgPacked&0x80 != 0 {
				lctSize := 3 * (1 << ((imgPacked & 0x07) + 1))
				if pos+lctSize > len(data) {
					return nil, fmt.Errorf("%w: truncated GIF local color table", ErrMalformedFile)
				}
				pos += lctSize
			}
			if pos >= len(data) {
				return nil, fmt.Errorf("%w: truncated GIF LZW minimum code size", ErrMalformedFile)
			}
			pos++ // LZW minimum code size
			end, err := skipGIFSubBlocksFast(data, pos)
			if err != nil {
				return nil, err
			}
			out.Write(data[start:end])
			pos = end
		case 0x21: // Extension
			start := pos
			if pos+2 > len(data) {
				return nil, fmt.Errorf("%w: truncated GIF extension", ErrMalformedFile)
			}
			label := data[pos+1]
			pos += 2
			switch label {
			case 0xF9, 0x01: // Graphic Control Extension, Plain Text Extension
				end, err := skipGIFSubBlocksFast(data, pos)
				if err != nil {
					return nil, err
				}
				out.Write(data[start:end])
				pos = end
			case 0xFE: // Comment Extension
				comment, end, err := readGIFSubBlocks(data, pos)
				if err != nil {
					return nil, err
				}
				rep.removed("GIF Comment")
				if s := decodeEXIFASCII(comment); s != "" {
					rep.addEntry("Comment", "GIF Comment", s)
				} else {
					rep.addEntry("Comment", "GIF Comment", formatByteSummary("Comment extension", len(comment)))
				}
				pos = end
			case 0xFF: // Application Extension
				if pos >= len(data) {
					return nil, fmt.Errorf("%w: truncated GIF application extension", ErrMalformedFile)
				}
				blockSize := int(data[pos])
				if blockSize != 11 || pos+1+11 > len(data) {
					end, err := skipGIFSubBlocksFast(data, pos)
					if err != nil {
						return nil, err
					}
					rep.removed("GIF Application Extension")
					rep.addEntry("Container", "GIF Application Extension", formatByteSummary("Removed extension", end-start))
					pos = end
					continue
				}
				appID := string(data[pos+1 : pos+12])
				switch appID {
				case "NETSCAPE2.0", "ANIMEXTS1.0":
					end, err := skipGIFSubBlocksFast(data, pos)
					if err != nil {
						return nil, err
					}
					out.Write(data[start:end])
					rep.kept("GIF animation loop (" + appID + ")")
					rep.addKeptEntry("Container", appID, "Looping animation extension preserved")
					pos = end
				case "ICCRGBG1012":
					end, err := skipGIFSubBlocksFast(data, pos)
					if err != nil {
						return nil, err
					}
					out.Write(data[start:end])
					rep.kept(keptICCLabel)
					rep.addKeptEntry("Color", "ICC Profile", formatByteSummary("Embedded colour profile", end-start))
					pos = end
				case "XMP DataXMP":
					xmpData, end, err := skipGIFXMP(data, pos+12)
					if err != nil {
						return nil, err
					}
					rep.removed("GIF XMP Extension")
					extractXMP(xmpData, rep)
					pos = end
				default:
					end, err := skipGIFSubBlocksFast(data, pos)
					if err != nil {
						return nil, err
					}
					label := "GIF Application Extension"
					if isPrintableASCII([]byte(appID)) {
						label = fmt.Sprintf("GIF Application Extension (%s)", appID)
					}
					rep.removed("%s", label)
					rep.addEntry("Container", label, formatByteSummary("Removed extension", end-start))
					pos = end
				}
			default:
				end, err := skipGIFSubBlocksFast(data, pos)
				if err != nil {
					return nil, err
				}
				rep.removed("GIF Extension 0x%02X", label)
				rep.addEntry("Container", fmt.Sprintf("GIF Extension 0x%02X", label), formatByteSummary("Removed extension", end-start))
				pos = end
			}
		default:
			return nil, fmt.Errorf("%w: unexpected GIF block introducer 0x%02X at offset %d", ErrMalformedFile, introducer, pos)
		}
		if foundTrailer {
			break
		}
	}
	if !foundTrailer {
		return nil, fmt.Errorf("%w: GIF ends without a trailer byte", ErrMalformedFile)
	}
	if pos < len(data) {
		rep.removed("Trailing data after end of image (%d bytes)", len(data)-pos)
		rep.addEntry("Container", "Trailing Data", formatByteSummary("Data after GIF trailer", len(data)-pos))
	}

	res := out.Bytes()
	if !sameGIFImage(data, res) {
		return nil, errVerification
	}
	rep.MetadataBytesCleared = len(data) - len(res)
	return res, nil
}

// gifImageSpans independently collects the header, screen descriptor, color
// tables, graphic control extensions and image data spans of a GIF.
func gifImageSpans(data []byte) ([]span, bool) {
	if !isGIF(data) {
		return nil, false
	}
	pos := 13
	if data[10]&0x80 != 0 {
		pos += 3 * (1 << ((data[10] & 0x07) + 1))
	}
	if pos > len(data) {
		return nil, false
	}
	spans := []span{{0, pos}}
	for pos < len(data) {
		switch data[pos] {
		case 0x3B:
			return spans, true
		case 0x2C:
			start := pos
			if pos+10 > len(data) {
				return nil, false
			}
			lct := data[pos+9]
			pos += 10
			if lct&0x80 != 0 {
				pos += 3 * (1 << ((lct & 0x07) + 1))
			}
			if pos >= len(data) {
				return nil, false
			}
			pos++
			end, err := skipGIFSubBlocksFast(data, pos)
			if err != nil {
				return nil, false
			}
			spans = append(spans, span{start, end})
			pos = end
		case 0x21:
			start := pos
			if pos+2 > len(data) {
				return nil, false
			}
			label := data[pos+1]
			pos += 2
			if label == 0xFF && pos+12 <= len(data) && data[pos] == 11 && string(data[pos+1:pos+12]) == "XMP DataXMP" {
				_, end, err := skipGIFXMP(data, pos+12)
				if err != nil {
					return nil, false
				}
				pos = end
				continue
			}
			end, err := skipGIFSubBlocksFast(data, pos)
			if err != nil {
				return nil, false
			}
			if label == 0xF9 || label == 0x01 {
				spans = append(spans, span{start, end})
			}
			pos = end
		default:
			return nil, false
		}
	}
	return nil, false
}

func sameGIFImage(in, out []byte) bool {
	a, okA := gifImageSpans(in)
	b, okB := gifImageSpans(out)
	return okA && okB && sameBytes(in, a, out, b)
}
