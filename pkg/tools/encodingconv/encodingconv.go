// Package encodingconv detects, inspects, and converts text character encodings
// (ASCII, UTF-8, UTF-8 with BOM, UTF-16 LE/BE, UTF-32 LE/BE, Windows-1252,
// ISO-8859-1, ISO-8859-15) and line endings (LF, CRLF, CR, Mixed) using only
// the Go standard library.
//
// It serves as the reference engine for the browser script of the Encoding
// Detector & Converter tool.
package encodingconv

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Encoding identifies a supported character encoding.
type Encoding string

const (
	EncodingAuto      Encoding = ""
	EncodingASCII     Encoding = "ascii"
	EncodingUTF8      Encoding = "utf-8"
	EncodingUTF8BOM   Encoding = "utf-8-bom"
	EncodingUTF16LE   Encoding = "utf-16le"
	EncodingUTF16BE   Encoding = "utf-16be"
	EncodingUTF32LE   Encoding = "utf-32le"
	EncodingUTF32BE   Encoding = "utf-32be"
	EncodingWin1252   Encoding = "windows-1252"
	EncodingISO88591  Encoding = "iso-8859-1"
	EncodingISO885915 Encoding = "iso-8859-15"
)

// LineEndingTarget selects how line endings are rewritten during conversion.
type LineEndingTarget string

const (
	LineEndingPreserve LineEndingTarget = "preserve"
	LineEndingLF       LineEndingTarget = "lf"
	LineEndingCRLF     LineEndingTarget = "crlf"
)

// BOM names a detected Byte Order Mark.
type BOM string

const (
	BOMNone    BOM = "None"
	BOMUTF8    BOM = "UTF-8 BOM"
	BOMUTF16LE BOM = "UTF-16 LE"
	BOMUTF16BE BOM = "UTF-16 BE"
	BOMUTF32LE BOM = "UTF-32 LE"
	BOMUTF32BE BOM = "UTF-32 BE"
)

// Diagnostic describes one suspicious or invalid byte offset.
type Diagnostic struct {
	Offset int    `json:"offset"`
	Byte   string `json:"byte"`
	Kind   string `json:"kind"` // "invalid-utf8", "replacement", "truncated", "surrogate"
	Detail string `json:"detail"`
}

// Detection holds heuristic encoding, BOM, UTF-8 validity, and line ending data.
type Detection struct {
	Encoding           Encoding `json:"encoding"`
	Label              string   `json:"label"`
	Confidence         string   `json:"confidence"`
	Reason             string   `json:"reason"`
	BOM                BOM      `json:"bom"`
	BOMLength          int      `json:"bomLength"`
	ValidUTF8          bool     `json:"validUTF8"`
	InvalidUTF8Count   int      `json:"invalidUTF8Count"`
	InvalidUTF8Offsets []int    `json:"invalidUTF8Offsets"`
	LineEnding         string   `json:"lineEnding"`
	CRLFCount          int      `json:"crlfCount"`
	LFCount            int      `json:"lfCount"`
	CRCount            int      `json:"crCount"`
}

// Report is the full inspection result for raw input bytes.
type Report struct {
	ByteLength       int          `json:"byteLength"`
	CodePoints       int          `json:"codePoints"`
	Detection        Detection    `json:"detection"`
	ActiveEncoding   Encoding     `json:"activeEncoding"`
	ActiveLabel      string       `json:"activeLabel"`
	DecodedText      string       `json:"decodedText"`
	ReplacementCount int          `json:"replacementCount"`
	Diagnostics      []Diagnostic `json:"diagnostics"`
}

// ConvertResult holds re-encoded bytes and any lossy replacement info.
type ConvertResult struct {
	Bytes          []byte   `json:"bytes"`
	SourceEncoding Encoding `json:"sourceEncoding"`
	TargetEncoding Encoding `json:"targetEncoding"`
	LineEnding     string   `json:"lineEnding"`
	LossyCount     int      `json:"lossyCount"`
	LossyChars     []string `json:"lossyChars"`
	DecodedText    string   `json:"decodedText"`
}

// Label returns a human-readable display name for enc.
func Label(enc Encoding) string {
	switch enc {
	case EncodingASCII:
		return "ASCII"
	case EncodingUTF8:
		return "UTF-8"
	case EncodingUTF8BOM:
		return "UTF-8 with BOM"
	case EncodingUTF16LE:
		return "UTF-16 LE"
	case EncodingUTF16BE:
		return "UTF-16 BE"
	case EncodingUTF32LE:
		return "UTF-32 LE"
	case EncodingUTF32BE:
		return "UTF-32 BE"
	case EncodingWin1252:
		return "Windows-1252"
	case EncodingISO88591:
		return "ISO-8859-1 (Latin-1)"
	case EncodingISO885915:
		return "ISO-8859-15 (Latin-9)"
	default:
		return string(enc)
	}
}

// WHATWG Windows-1252 table for 0x80..0x9F (exact parity with JS TextDecoder('windows-1252')).
var win1252High = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
}

// ISO-8859-15 overrides relative to ISO-8859-1.
var iso885915Overrides = map[byte]rune{
	0xA4: 0x20AC,
	0xA6: 0x0160,
	0xA8: 0x0161,
	0xB4: 0x017D,
	0xB8: 0x017E,
	0xBC: 0x0152,
	0xBD: 0x0153,
	0xBE: 0x0178,
}

var win1252EncodeMap map[rune]byte
var iso885915EncodeMap map[rune]byte

func init() {
	win1252EncodeMap = make(map[rune]byte, 256)
	for b := range 256 {
		win1252EncodeMap[decodeWin1252Byte(byte(b))] = byte(b)
	}
	iso885915EncodeMap = make(map[rune]byte, 256)
	for b := range 256 {
		iso885915EncodeMap[decodeISO885915Byte(byte(b))] = byte(b)
	}
}

func decodeWin1252Byte(b byte) rune {
	if b >= 0x80 && b <= 0x9F {
		return win1252High[b-0x80]
	}
	return rune(b)
}

func decodeISO885915Byte(b byte) rune {
	if r, ok := iso885915Overrides[b]; ok {
		return r
	}
	return rune(b)
}

func isWin1252Undefined(b byte) bool {
	return b == 0x81 || b == 0x8D || b == 0x8F || b == 0x90 || b == 0x9D
}

// DetectBOM checks for UTF-8, UTF-16 LE/BE, and UTF-32 LE/BE byte order marks.
func DetectBOM(data []byte) (BOM, int) {
	if len(data) >= 4 {
		if data[0] == 0xFF && data[1] == 0xFE && data[2] == 0x00 && data[3] == 0x00 {
			return BOMUTF32LE, 4
		}
		if data[0] == 0x00 && data[1] == 0x00 && data[2] == 0xFE && data[3] == 0xFF {
			return BOMUTF32BE, 4
		}
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return BOMUTF8, 3
	}
	if len(data) >= 2 {
		if data[0] == 0xFF && data[1] == 0xFE {
			return BOMUTF16LE, 2
		}
		if data[0] == 0xFE && data[1] == 0xFF {
			return BOMUTF16BE, 2
		}
	}
	return BOMNone, 0
}

// ValidateUTF8 checks strict RFC 3629 UTF-8 validity and returns all starting
// byte offsets of ill-formed subsequences (capped at 64 recorded offsets, plus total count).
func ValidateUTF8(data []byte) (valid bool, totalInvalid int, offsets []int) {
	offsets = []int{}
	i := 0
	for i < len(data) {
		b0 := data[i]
		if b0 < 0x80 {
			i++
			continue
		}
		r, size := decodeUTF8Step(data[i:])
		if r == utf8.RuneError && size == 1 {
			totalInvalid++
			if len(offsets) < 64 {
				offsets = append(offsets, i)
			}
		}
		i += size
	}
	return totalInvalid == 0, totalInvalid, offsets
}

// decodeUTF8Step decodes one UTF-8 scalar value strictly per WHATWG/RFC 3629,
// returning (utf8.RuneError, 1) on any invalid byte so Go and JS agree on offsets.
func decodeUTF8Step(p []byte) (rune, int) {
	b0 := p[0]
	if b0 < 0x80 {
		return rune(b0), 1
	}
	if b0 >= 0xC2 && b0 <= 0xDF {
		if len(p) >= 2 && isCont(p[1]) {
			return rune(b0&0x1F)<<6 | rune(p[1]&0x3F), 2
		}
		return utf8.RuneError, 1
	}
	if b0 >= 0xE0 && b0 <= 0xEF {
		if len(p) >= 3 && isCont(p[1]) && isCont(p[2]) {
			if (b0 == 0xE0 && p[1] < 0xA0) || (b0 == 0xED && p[1] >= 0xA0) {
				return utf8.RuneError, 1
			}
			return rune(b0&0x0F)<<12 | rune(p[1]&0x3F)<<6 | rune(p[2]&0x3F), 3
		}
		return utf8.RuneError, 1
	}
	if b0 >= 0xF0 && b0 <= 0xF4 {
		if len(p) >= 4 && isCont(p[1]) && isCont(p[2]) && isCont(p[3]) {
			if (b0 == 0xF0 && p[1] < 0x90) || (b0 == 0xF4 && p[1] > 0x8F) {
				return utf8.RuneError, 1
			}
			return rune(b0&0x07)<<18 | rune(p[1]&0x3F)<<12 | rune(p[2]&0x3F)<<6 | rune(p[3]&0x3F), 4
		}
		return utf8.RuneError, 1
	}
	return utf8.RuneError, 1
}

func isCont(b byte) bool {
	return b >= 0x80 && b <= 0xBF
}

// DetectLineEndings inspects decoded text and counts CRLF, lone LF, and lone CR.
func DetectLineEndings(text string) (style string, crlf, lf, cr int) {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				crlf++
				i++
			} else {
				cr++
			}
		case '\n':
			lf++
		}
	}
	kinds := 0
	if crlf > 0 {
		kinds++
	}
	if lf > 0 {
		kinds++
	}
	if cr > 0 {
		kinds++
	}
	switch {
	case kinds == 0:
		return "None", 0, 0, 0
	case kinds > 1:
		return "Mixed", crlf, lf, cr
	case crlf > 0:
		return "CRLF", crlf, lf, cr
	case lf > 0:
		return "LF", crlf, lf, cr
	default:
		return "CR", crlf, lf, cr
	}
}

// Detect heuristically identifies the encoding of data.
func Detect(data []byte) Detection {
	bom, bomLen := DetectBOM(data)
	validUTF8, invalidUTF8Count, invalidUTF8Offsets := ValidateUTF8(data)

	det := Detection{
		BOM:                bom,
		BOMLength:          bomLen,
		ValidUTF8:          validUTF8,
		InvalidUTF8Count:   invalidUTF8Count,
		InvalidUTF8Offsets: invalidUTF8Offsets,
	}

	switch bom {
	case BOMUTF8:
		det.Encoding = EncodingUTF8BOM
		det.Label = Label(EncodingUTF8BOM)
		if validUTF8 {
			det.Confidence = "High"
			det.Reason = "UTF-8 BOM (EF BB BF) detected and all bytes are valid UTF-8."
		} else {
			det.Confidence = "Medium"
			det.Reason = fmt.Sprintf("UTF-8 BOM detected, but %d invalid UTF-8 byte(s) follow.", invalidUTF8Count)
		}
	case BOMUTF16LE:
		det.Encoding = EncodingUTF16LE
		det.Label = Label(EncodingUTF16LE)
		det.Confidence = "High"
		det.Reason = "UTF-16 LE BOM (FF FE) detected."
	case BOMUTF16BE:
		det.Encoding = EncodingUTF16BE
		det.Label = Label(EncodingUTF16BE)
		det.Confidence = "High"
		det.Reason = "UTF-16 BE BOM (FE FF) detected."
	case BOMUTF32LE:
		det.Encoding = EncodingUTF32LE
		det.Label = Label(EncodingUTF32LE)
		det.Confidence = "High"
		det.Reason = "UTF-32 LE BOM (FF FE 00 00) detected."
	case BOMUTF32BE:
		det.Encoding = EncodingUTF32BE
		det.Label = Label(EncodingUTF32BE)
		det.Confidence = "High"
		det.Reason = "UTF-32 BE BOM (00 00 FE FF) detected."
	default:
		detectNoBOM(data, &det)
	}

	decoded, _, _ := decodeBytes(data, det.Encoding)
	det.LineEnding, det.CRLFCount, det.LFCount, det.CRCount = DetectLineEndings(decoded)
	return det
}

func detectNoBOM(data []byte, det *Detection) {
	// Check heuristic UTF-32 without BOM.
	if len(data) >= 4 && len(data)%4 == 0 {
		quads := len(data) / 4
		leHits, beHits := 0, 0
		for i := 0; i < len(data); i += 4 {
			if data[i] >= 0x09 && data[i] <= 0x7E && data[i+1] == 0 && data[i+2] == 0 && data[i+3] == 0 {
				leHits++
			}
			if data[i] == 0 && data[i+1] == 0 && data[i+2] == 0 && data[i+3] >= 0x09 && data[i+3] <= 0x7E {
				beHits++
			}
		}
		if leHits*4 >= quads*3 && beHits == 0 {
			det.Encoding = EncodingUTF32LE
			det.Label = Label(EncodingUTF32LE)
			det.Confidence = "Medium"
			det.Reason = "No BOM; 4-byte null-padded little-endian pattern matches UTF-32 LE."
			return
		}
		if beHits*4 >= quads*3 && leHits == 0 {
			det.Encoding = EncodingUTF32BE
			det.Label = Label(EncodingUTF32BE)
			det.Confidence = "Medium"
			det.Reason = "No BOM; 4-byte null-padded big-endian pattern matches UTF-32 BE."
			return
		}
	}

	// Check heuristic UTF-16 without BOM.
	if len(data) >= 2 && len(data)%2 == 0 {
		pairs := len(data) / 2
		leHits, beHits := 0, 0
		for i := 0; i < len(data); i += 2 {
			if data[i] >= 0x09 && data[i] <= 0x7E && data[i+1] == 0 {
				leHits++
			}
			if data[i] == 0 && data[i+1] >= 0x09 && data[i+1] <= 0x7E {
				beHits++
			}
		}
		if leHits*10 >= pairs*3 && beHits*20 <= pairs {
			det.Encoding = EncodingUTF16LE
			det.Label = Label(EncodingUTF16LE)
			det.Confidence = "Medium"
			det.Reason = "No BOM; alternating null high bytes match UTF-16 LE."
			return
		}
		if beHits*10 >= pairs*3 && leHits*20 <= pairs {
			det.Encoding = EncodingUTF16BE
			det.Label = Label(EncodingUTF16BE)
			det.Confidence = "Medium"
			det.Reason = "No BOM; alternating null high bytes match UTF-16 BE."
			return
		}
	}

	// Check pure 7-bit ASCII.
	allASCII := true
	for _, b := range data {
		if b >= 0x80 {
			allASCII = false
			break
		}
	}
	if allASCII {
		det.Encoding = EncodingASCII
		det.Label = Label(EncodingASCII)
		det.Confidence = "High"
		det.Reason = "All bytes are 7-bit ASCII (fully compatible with UTF-8)."
		return
	}

	// Strict UTF-8 with multibyte characters.
	if det.ValidUTF8 {
		det.Encoding = EncodingUTF8
		det.Label = Label(EncodingUTF8)
		det.Confidence = "High"
		det.Reason = "Valid multibyte UTF-8 sequences with no BOM."
		return
	}

	// Legacy single-byte heuristic: Windows-1252 vs ISO-8859-15 vs ISO-8859-1.
	c1Printable := 0
	c1Undefined := 0
	hasEuroA4 := false
	for _, b := range data {
		if b >= 0x80 && b <= 0x9F {
			if isWin1252Undefined(b) {
				c1Undefined++
			} else {
				c1Printable++
			}
		}
		if b == 0xA4 {
			hasEuroA4 = true
		}
	}

	if c1Printable > 0 && c1Undefined == 0 {
		det.Encoding = EncodingWin1252
		det.Label = Label(EncodingWin1252)
		if c1Printable >= 2 {
			det.Confidence = "High"
		} else {
			det.Confidence = "Medium"
		}
		det.Reason = fmt.Sprintf("Invalid UTF-8 with %d Windows-1252 printable byte(s) in 0x80-0x9F.", c1Printable)
		return
	}

	if c1Printable == 0 && c1Undefined == 0 && hasEuroA4 {
		det.Encoding = EncodingISO885915
		det.Label = Label(EncodingISO885915)
		det.Confidence = "Medium"
		det.Reason = "Invalid UTF-8 with 0xA4 (Euro sign in ISO-8859-15) and no 0x80-0x9F bytes."
		return
	}

	det.Encoding = EncodingISO88591
	det.Label = Label(EncodingISO88591)
	if c1Undefined > 0 {
		det.Confidence = "Low"
		det.Reason = "Invalid UTF-8 with bytes in C1 control range; decoded as ISO-8859-1 (Latin-1)."
	} else {
		det.Confidence = "Medium"
		det.Reason = "Invalid UTF-8 with high bytes in 0xA0-0xFF; decoded as ISO-8859-1 (Latin-1)."
	}
}

func validateEncoding(enc Encoding) error {
	switch enc {
	case EncodingASCII, EncodingUTF8, EncodingUTF8BOM,
		EncodingUTF16LE, EncodingUTF16BE,
		EncodingUTF32LE, EncodingUTF32BE,
		EncodingWin1252, EncodingISO88591, EncodingISO885915:
		return nil
	default:
		return fmt.Errorf("unsupported encoding: %q", enc)
	}
}

// Inspect analyzes raw bytes and decodes them with either the auto-detected
// encoding (when override == EncodingAuto) or an explicit encoding override.
func Inspect(data []byte, override Encoding) (Report, error) {
	if len(data) == 0 {
		return Report{}, errors.New("input is empty; drop a file or enter hex/base64 bytes")
	}
	if override != EncodingAuto {
		if err := validateEncoding(override); err != nil {
			return Report{}, err
		}
	}

	det := Detect(data)
	active := det.Encoding
	if override != EncodingAuto {
		active = override
	}

	decoded, replCount, diags := decodeBytes(data, active)
	if override != EncodingAuto {
		det.LineEnding, det.CRLFCount, det.LFCount, det.CRCount = DetectLineEndings(decoded)
	}

	return Report{
		ByteLength:       len(data),
		CodePoints:       utf8.RuneCountInString(decoded),
		Detection:        det,
		ActiveEncoding:   active,
		ActiveLabel:      Label(active),
		DecodedText:      decoded,
		ReplacementCount: replCount,
		Diagnostics:      diags,
	}, nil
}

func decodeBytes(data []byte, enc Encoding) (text string, replCount int, diags []Diagnostic) {
	diags = []Diagnostic{}
	addDiag := func(offset int, b byte, kind, detail string) {
		if len(diags) < 64 {
			diags = append(diags, Diagnostic{
				Offset: offset,
				Byte:   fmt.Sprintf("0x%02X", b),
				Kind:   kind,
				Detail: detail,
			})
		}
	}

	var b strings.Builder
	switch enc {
	case EncodingASCII:
		b.Grow(len(data))
		for i, c := range data {
			if c >= 0x80 {
				b.WriteRune(utf8.RuneError)
				replCount++
				addDiag(i, c, "replacement", "Byte >= 0x80 is not valid 7-bit ASCII")
			} else {
				b.WriteByte(c)
			}
		}
	case EncodingUTF8, EncodingUTF8BOM:
		start := 0
		if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
			start = 3
		}
		b.Grow(len(data) - start)
		for i := start; i < len(data); {
			r, size := decodeUTF8Step(data[i:])
			if r == utf8.RuneError && size == 1 {
				b.WriteRune(utf8.RuneError)
				replCount++
				addDiag(i, data[i], "invalid-utf8", "Invalid UTF-8 byte sequence")
			} else {
				if r == utf8.RuneError {
					replCount++
					addDiag(i, data[i], "replacement", "Literal U+FFFD replacement character")
				}
				b.WriteRune(r)
			}
			i += size
		}
	case EncodingUTF16LE, EncodingUTF16BE:
		le := enc == EncodingUTF16LE
		start := 0
		if le && len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
			start = 2
		} else if !le && len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
			start = 2
		}
		for i := start; i < len(data); {
			if i+1 >= len(data) {
				b.WriteRune(utf8.RuneError)
				replCount++
				addDiag(i, data[i], "truncated", "Trailing odd byte in UTF-16 stream")
				break
			}
			var u uint16
			if le {
				u = uint16(data[i]) | uint16(data[i+1])<<8
			} else {
				u = uint16(data[i])<<8 | uint16(data[i+1])
			}
			if u >= 0xD800 && u <= 0xDBFF {
				if i+3 < len(data) {
					var u2 uint16
					if le {
						u2 = uint16(data[i+2]) | uint16(data[i+3])<<8
					} else {
						u2 = uint16(data[i+2])<<8 | uint16(data[i+3])
					}
					if u2 >= 0xDC00 && u2 <= 0xDFFF {
						r := utf16.DecodeRune(rune(u), rune(u2))
						b.WriteRune(r)
						i += 4
						continue
					}
				}
				b.WriteRune(utf8.RuneError)
				replCount++
				addDiag(i, data[i], "surrogate", "Unpaired UTF-16 high surrogate")
				i += 2
				continue
			}
			if u >= 0xDC00 && u <= 0xDFFF {
				b.WriteRune(utf8.RuneError)
				replCount++
				addDiag(i, data[i], "surrogate", "Unpaired UTF-16 low surrogate")
				i += 2
				continue
			}
			if u == 0xFFFD {
				replCount++
				addDiag(i, data[i], "replacement", "Literal U+FFFD replacement character")
			}
			b.WriteRune(rune(u))
			i += 2
		}
	case EncodingUTF32LE, EncodingUTF32BE:
		le := enc == EncodingUTF32LE
		start := 0
		if le && len(data) >= 4 && data[0] == 0xFF && data[1] == 0xFE && data[2] == 0x00 && data[3] == 0x00 {
			start = 4
		} else if !le && len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && data[2] == 0xFE && data[3] == 0xFF {
			start = 4
		}
		for i := start; i < len(data); {
			if i+3 >= len(data) {
				b.WriteRune(utf8.RuneError)
				replCount++
				addDiag(i, data[i], "truncated", "Truncated trailing bytes in UTF-32 stream")
				break
			}
			var v uint32
			if le {
				v = uint32(data[i]) | uint32(data[i+1])<<8 | uint32(data[i+2])<<16 | uint32(data[i+3])<<24
			} else {
				v = uint32(data[i])<<24 | uint32(data[i+1])<<16 | uint32(data[i+2])<<8 | uint32(data[i+3])
			}
			if v > 0x10FFFF || (v >= 0xD800 && v <= 0xDFFF) {
				b.WriteRune(utf8.RuneError)
				replCount++
				addDiag(i, data[i], "replacement", "Out-of-range or surrogate UTF-32 scalar value")
			} else {
				if v == 0xFFFD {
					replCount++
					addDiag(i, data[i], "replacement", "Literal U+FFFD replacement character")
				}
				b.WriteRune(rune(v))
			}
			i += 4
		}
	case EncodingWin1252:
		b.Grow(len(data))
		for _, c := range data {
			b.WriteRune(decodeWin1252Byte(c))
		}
	case EncodingISO88591:
		b.Grow(len(data))
		for _, c := range data {
			b.WriteRune(rune(c))
		}
	case EncodingISO885915:
		b.Grow(len(data))
		for _, c := range data {
			b.WriteRune(decodeISO885915Byte(c))
		}
	}
	return b.String(), replCount, diags
}

// Convert decodes data (auto-detected or overridden), optionally rewrites line
// endings, and re-encodes to target while counting unrepresentable characters.
func Convert(data []byte, sourceOverride, target Encoding, lineEnding LineEndingTarget) (ConvertResult, error) {
	if len(data) == 0 {
		return ConvertResult{}, errors.New("input is empty; drop a file or enter hex/base64 bytes")
	}
	if sourceOverride != EncodingAuto {
		if err := validateEncoding(sourceOverride); err != nil {
			return ConvertResult{}, err
		}
	}
	switch target {
	case EncodingUTF8, EncodingUTF8BOM, EncodingUTF16LE, EncodingUTF16BE,
		EncodingWin1252, EncodingISO88591, EncodingISO885915:
	default:
		return ConvertResult{}, fmt.Errorf("unsupported target encoding: %q", target)
	}
	if lineEnding == "" {
		lineEnding = LineEndingPreserve
	}
	switch lineEnding {
	case LineEndingPreserve, LineEndingLF, LineEndingCRLF:
	default:
		return ConvertResult{}, fmt.Errorf("unsupported line ending target: %q", lineEnding)
	}

	source := sourceOverride
	if source == EncodingAuto {
		source = Detect(data).Encoding
	}
	text, _, _ := decodeBytes(data, source)
	text = applyLineEnding(text, lineEnding)
	outStyle, _, _, _ := DetectLineEndings(text)

	encoded, lossyCount, lossyChars := encodeText(text, target)
	return ConvertResult{
		Bytes:          encoded,
		SourceEncoding: source,
		TargetEncoding: target,
		LineEnding:     outStyle,
		LossyCount:     lossyCount,
		LossyChars:     lossyChars,
		DecodedText:    text,
	}, nil
}

func applyLineEnding(text string, target LineEndingTarget) string {
	if target == LineEndingPreserve {
		return text
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if target == LineEndingCRLF {
		return strings.ReplaceAll(normalized, "\n", "\r\n")
	}
	return normalized
}

func encodeText(text string, target Encoding) (out []byte, lossyCount int, lossyChars []string) {
	lossyChars = []string{}
	recordLossy := func(r rune) {
		lossyCount++
		if len(lossyChars) < 12 {
			lossyChars = append(lossyChars, fmt.Sprintf("U+%04X", r))
		}
	}

	switch target {
	case EncodingUTF8:
		return []byte(text), 0, lossyChars
	case EncodingUTF8BOM:
		out = make([]byte, 3+len(text))
		out[0], out[1], out[2] = 0xEF, 0xBB, 0xBF
		copy(out[3:], text)
		return out, 0, lossyChars
	case EncodingUTF16LE, EncodingUTF16BE:
		le := target == EncodingUTF16LE
		out = make([]byte, 0, 2+len(text)*2)
		if le {
			out = append(out, 0xFF, 0xFE)
		} else {
			out = append(out, 0xFE, 0xFF)
		}
		writeUnit := func(u uint16) {
			if le {
				out = append(out, byte(u), byte(u>>8))
			} else {
				out = append(out, byte(u>>8), byte(u))
			}
		}
		for _, r := range text {
			if r <= 0xFFFF {
				writeUnit(uint16(r))
			} else {
				r1, r2 := utf16.EncodeRune(r)
				writeUnit(uint16(r1))
				writeUnit(uint16(r2))
			}
		}
		return out, 0, lossyChars
	case EncodingWin1252:
		out = make([]byte, 0, len(text))
		for _, r := range text {
			if b, ok := win1252EncodeMap[r]; ok {
				out = append(out, b)
			} else {
				out = append(out, '?')
				recordLossy(r)
			}
		}
		return out, lossyCount, lossyChars
	case EncodingISO88591:
		out = make([]byte, 0, len(text))
		for _, r := range text {
			if r <= 0xFF {
				out = append(out, byte(r))
			} else {
				out = append(out, '?')
				recordLossy(r)
			}
		}
		return out, lossyCount, lossyChars
	case EncodingISO885915:
		out = make([]byte, 0, len(text))
		for _, r := range text {
			if b, ok := iso885915EncodeMap[r]; ok {
				out = append(out, b)
			} else {
				out = append(out, '?')
				recordLossy(r)
			}
		}
		return out, lossyCount, lossyChars
	}
	return []byte(text), 0, lossyChars
}

// ParseHex parses whitespace-delimited or contiguous hexadecimal byte strings.
func ParseHex(input string) ([]byte, error) {
	cleaned := strings.Builder{}
	for i := 0; i < len(input); i++ {
		c := input[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ',' || c == ':' {
			continue
		}
		// Allow 0x prefixes.
		if c == '0' && i+1 < len(input) && (input[i+1] == 'x' || input[i+1] == 'X') {
			i++
			continue
		}
		cleaned.WriteByte(c)
	}
	s := cleaned.String()
	if s == "" {
		return nil, errors.New("hex input is empty")
	}
	if len(s)%2 != 0 {
		return nil, fmt.Errorf("hex input has an odd number of digits (%d)", len(s))
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(s); i += 2 {
		hi, ok1 := hexVal(s[i])
		lo, ok2 := hexVal(s[i+1])
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("invalid hex byte %q at position %d", s[i:i+2], i)
		}
		out[i/2] = hi<<4 | lo
	}
	return out, nil
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// ParseBase64 parses a standard Base64 string (ignoring whitespace).
func ParseBase64(input string) ([]byte, error) {
	var b strings.Builder
	for i := 0; i < len(input); i++ {
		c := input[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			continue
		}
		b.WriteByte(c)
	}
	s := b.String()
	if s == "" {
		return nil, errors.New("base64 input is empty")
	}
	if len(s)%4 != 0 {
		return nil, fmt.Errorf("base64 input length (%d) must be a multiple of 4", len(s))
	}
	out, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid base64 input: %w", err)
	}
	if len(out) == 0 {
		return nil, errors.New("base64 decoded to empty bytes")
	}
	return out, nil
}
