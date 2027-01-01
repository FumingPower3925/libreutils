// Package bindec provides schemaless Protobuf wire-format decoding, full
// MessagePack specification decoding and JSON-to-MessagePack encoding using
// only the Go standard library.
package bindec

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxBinaryBytes bounds the binary payload size accepted in a single call.
const MaxBinaryBytes = 2 << 20 // 2 MiB

const maxDepth = 64

// DecodeError reports a binary or encoding parse error with exact offset.
type DecodeError struct {
	Detail string `json:"message"`
	Offset int    `json:"offset"`
}

func (e *DecodeError) Error() string {
	if e.Offset >= 0 {
		return fmt.Sprintf("%s at byte offset %d", e.Detail, e.Offset)
	}
	return e.Detail
}

// ProtoField represents one decoded Protobuf wire-format field.
type ProtoField struct {
	FieldNumber uint64       `json:"fieldNumber"`
	Name        string       `json:"name,omitempty"`
	WireType    int          `json:"wireType"`
	WireName    string       `json:"wireName"`
	Offset      int          `json:"offset"`
	Length      int          `json:"length"`
	Uint64      string       `json:"uint64,omitempty"`
	Int64       string       `json:"int64,omitempty"`
	Sint64      string       `json:"sint64,omitempty"`
	Float32     *string      `json:"float32,omitempty"`
	Float64     *string      `json:"float64,omitempty"`
	UTF8        *string      `json:"utf8,omitempty"`
	Hex         string       `json:"hex,omitempty"`
	Nested      []ProtoField `json:"nested,omitempty"`
}

// ProtoResult holds the decoded Protobuf field tree and its JSON representation.
type ProtoResult struct {
	ByteLength int          `json:"byteLength"`
	Fields     []ProtoField `json:"fields"`
	JSON       string       `json:"json"`
}

// MsgPackDecodeResult holds the decoded MessagePack JSON text and byte length.
type MsgPackDecodeResult struct {
	ByteLength int    `json:"byteLength"`
	JSON       string `json:"json"`
}

// MsgPackEncodeResult holds the encoded MessagePack payload in Hex and Base64.
type MsgPackEncodeResult struct {
	Bytes      []byte `json:"-"`
	ByteLength int    `json:"byteLength"`
	Hex        string `json:"hex"`
	Base64     string `json:"base64"`
}

// SampleProtobufHex returns a rich sample Protobuf wire payload in hex:
// field 1 (varint): 150, field 2 (string): "libreutils", field 3 (nested): {1: "v0.6.0", 2: zig-zag -42}, field 4 (fixed64 double): 3.14, field 5 (repeated varint): 1, 2.
func SampleProtobufHex() string {
	return "08 96 01 12 0a 6c 69 62 72 65 75 74 69 6c 73 1a 0a 0a 06 76 30 2e 36 2e 30 10 53 21 1f 85 eb 51 b8 1e 09 40 28 01 28 02"
}

// SampleProtobufFieldMap returns an example field-number-to-name mapping.
func SampleProtobufFieldMap() string {
	return "1=id\n2=service\n3=meta\n3.1=version\n3.2=delta\n4=score\n5=tags"
}

// SampleMsgPackHex returns a sample MessagePack payload encoding a map with
// string, integer, float, boolean, nil and array values.
func SampleMsgPackHex() string {
	// {"service":"libreutils","version":6,"ok":true,"tags":["go","wasm"],"note":null}
	res, err := EncodeJSONToMsgPack(SampleMsgPackJSON())
	if err != nil {
		return ""
	}
	return res.Hex
}

// SampleMsgPackJSON returns a sample JSON document for JSON-to-MessagePack encoding.
func SampleMsgPackJSON() string {
	return `{
  "service": "libreutils",
  "version": 6,
  "ok": true,
  "ratio": 0.75,
  "tags": ["go", "wasm"],
  "note": null
}`
}

// DecodeInputBytes decodes text in "hex" or "base64" encoding into raw bytes.
func DecodeInputBytes(raw, encoding string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, &DecodeError{Detail: "input payload is empty", Offset: 0}
	}
	if encoding == "base64" {
		return decodeBase64Flexible(trimmed)
	}
	return decodeHexFlexible(trimmed)
}

func decodeHexFlexible(s string) ([]byte, error) {
	// Allow spaces, newlines, tabs, colons, dashes, commas and 0x/0X prefixes.
	var clean []byte
	i := 0
	for i < len(s) {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ':' || c == '-' || c == ',' {
			i++
			continue
		}
		if c == '0' && i+1 < len(s) && (s[i+1] == 'x' || s[i+1] == 'X') {
			i += 2
			continue
		}
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			clean = append(clean, c)
			i++
			continue
		}
		return nil, &DecodeError{Detail: fmt.Sprintf("invalid hex character %q", c), Offset: i}
	}
	if len(clean) == 0 {
		return nil, &DecodeError{Detail: "input payload is empty", Offset: 0}
	}
	if len(clean)%2 != 0 {
		return nil, &DecodeError{Detail: "hex input has an odd number of digits", Offset: len(clean) - 1}
	}
	if len(clean)/2 > MaxBinaryBytes {
		return nil, &DecodeError{Detail: fmt.Sprintf("payload exceeds %d bytes", MaxBinaryBytes), Offset: 0}
	}
	out := make([]byte, len(clean)/2)
	if _, err := hex.Decode(out, clean); err != nil {
		return nil, &DecodeError{Detail: "invalid hex payload", Offset: 0}
	}
	return out, nil
}

func decodeBase64Flexible(s string) ([]byte, error) {
	var clean strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			continue
		}
		switch c {
		case '-':
			clean.WriteByte('+')
		case '_':
			clean.WriteByte('/')
		default:
			clean.WriteByte(c)
		}
	}
	str := clean.String()
	if str == "" {
		return nil, &DecodeError{Detail: "input payload is empty", Offset: 0}
	}
	// Strip existing padding to validate cleanly, then re-pad.
	unpadded := strings.TrimRight(str, "=")
	padCount := len(str) - len(unpadded)
	if padCount > 2 || len(unpadded)%4 == 1 {
		return nil, &DecodeError{Detail: "invalid Base64 length", Offset: len(unpadded)}
	}
	for i := 0; i < len(unpadded); i++ {
		c := unpadded[i]
		ok := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/'
		if !ok {
			return nil, &DecodeError{Detail: fmt.Sprintf("invalid Base64 character %q", c), Offset: i}
		}
	}
	if padCount > 0 && len(str)%4 != 0 {
		return nil, &DecodeError{Detail: "invalid Base64 padding", Offset: len(str) - 1}
	}
	out, err := base64.RawStdEncoding.DecodeString(unpadded)
	if err != nil {
		return nil, &DecodeError{Detail: "invalid Base64 payload", Offset: 0}
	}
	if len(out) > MaxBinaryBytes {
		return nil, &DecodeError{Detail: fmt.Sprintf("payload exceeds %d bytes", MaxBinaryBytes), Offset: 0}
	}
	return out, nil
}

// ParseFieldMap parses optional Protobuf field-number-to-name mappings from
// either a JSON object (`{"1":"id","3.1":"version"}`) or line/comma pairs
// (`1=id`, `3.1=version`).
func ParseFieldMap(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	out := map[string]string{}
	if trimmed == "" {
		return out, nil
	}
	if strings.HasPrefix(trimmed, "{") {
		if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
			return nil, &DecodeError{Detail: "invalid JSON in field-name map", Offset: -1}
		}
		return out, nil
	}
	for line := range strings.SplitSeq(trimmed, "\n") {
		for part := range strings.SplitSeq(line, ",") {
			p := strings.TrimSpace(part)
			if p == "" || strings.HasPrefix(p, "#") {
				continue
			}
			k, v, ok := strings.Cut(p, "=")
			if !ok {
				k, v, ok = strings.Cut(p, ":")
			}
			if !ok {
				return nil, &DecodeError{Detail: fmt.Sprintf("invalid field mapping %q (use number=name)", p), Offset: -1}
			}
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			if k == "" || v == "" {
				return nil, &DecodeError{Detail: fmt.Sprintf("empty key or name in field mapping %q", p), Offset: -1}
			}
			out[k] = v
		}
	}
	return out, nil
}

// -----------------------------------------------------------------------------
// Protobuf Wire-Format Decoder
// -----------------------------------------------------------------------------

func readVarint(data []byte, pos int) (uint64, int, error) {
	var val uint64
	var shift uint
	start := pos
	for i := range 10 {
		if pos >= len(data) {
			return 0, pos, &DecodeError{Detail: "truncated varint", Offset: pos}
		}
		b := data[pos]
		pos++
		if i == 9 && b > 1 {
			return 0, start, &DecodeError{Detail: "varint overflows 64 bits", Offset: start}
		}
		val |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return val, pos, nil
		}
		shift += 7
	}
	return 0, start, &DecodeError{Detail: "varint exceeds 10 bytes", Offset: start}
}

func isPlainPrintableUTF8(b []byte) bool {
	if len(b) == 0 || !utf8.Valid(b) {
		return false
	}
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			return false
		}
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
		if r == 0x7f {
			return false
		}
		i += size
	}
	return true
}

func formatFloat(v float64, bitSize int) string {
	if math.IsNaN(v) {
		return "NaN"
	}
	if math.IsInf(v, 1) {
		return "Infinity"
	}
	if math.IsInf(v, -1) {
		return "-Infinity"
	}
	return strconv.FormatFloat(v, 'g', -1, bitSize)
}

func decodeProtoFields(data []byte, baseOffset, depth int, fieldMap map[string]string, pathPrefix string, inGroup uint64) ([]ProtoField, int, error) {
	if depth > maxDepth {
		return nil, 0, &DecodeError{Detail: "maximum nesting depth exceeded", Offset: baseOffset}
	}
	var fields []ProtoField
	pos := 0
	for pos < len(data) {
		fieldStart := pos
		tag, nextPos, err := readVarint(data, pos)
		if err != nil {
			if de, ok := errors.AsType[*DecodeError](err); ok {
				de.Offset += baseOffset
			}
			return nil, pos, err
		}
		pos = nextPos
		wireType := int(tag & 0x07)
		fieldNum := tag >> 3

		if wireType == 4 {
			if inGroup != 0 && fieldNum == inGroup {
				return fields, pos, nil
			}
			return nil, fieldStart, &DecodeError{Detail: fmt.Sprintf("unexpected end-group tag for field %d", fieldNum), Offset: baseOffset + fieldStart}
		}

		if fieldNum == 0 || fieldNum > 536870911 {
			return nil, fieldStart, &DecodeError{Detail: fmt.Sprintf("invalid Protobuf field number %d", fieldNum), Offset: baseOffset + fieldStart}
		}

		numStr := strconv.FormatUint(fieldNum, 10)
		fullPath := numStr
		if pathPrefix != "" {
			fullPath = pathPrefix + "." + numStr
		}
		mappedName := ""
		if fieldMap != nil {
			if n, ok := fieldMap[fullPath]; ok {
				mappedName = n
			} else if pathPrefix == "" {
				if n, ok := fieldMap[numStr]; ok {
					mappedName = n
				}
			}
		}

		switch wireType {
		case 0: // Varint
			val, endPos, err := readVarint(data, pos)
			if err != nil {
				if de, ok := errors.AsType[*DecodeError](err); ok {
					de.Offset += baseOffset
				}
				return nil, pos, err
			}
			sint := int64(val>>1) ^ -int64(val&1)
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				Name:        mappedName,
				WireType:    0,
				WireName:    "varint",
				Offset:      baseOffset + fieldStart,
				Length:      endPos - fieldStart,
				Uint64:      strconv.FormatUint(val, 10),
				Int64:       strconv.FormatInt(int64(val), 10),
				Sint64:      strconv.FormatInt(sint, 10),
			})
			pos = endPos

		case 1: // 64-bit
			if pos+8 > len(data) {
				return nil, pos, &DecodeError{Detail: "truncated 64-bit fixed field", Offset: baseOffset + pos}
			}
			raw := data[pos : pos+8]
			u64 := binary.LittleEndian.Uint64(raw)
			f64 := formatFloat(math.Float64frombits(u64), 64)
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				Name:        mappedName,
				WireType:    1,
				WireName:    "fixed64",
				Offset:      baseOffset + fieldStart,
				Length:      (pos + 8) - fieldStart,
				Uint64:      strconv.FormatUint(u64, 10),
				Int64:       strconv.FormatInt(int64(u64), 10),
				Float64:     &f64,
				Hex:         hex.EncodeToString(raw),
			})
			pos += 8

		case 2: // Length-delimited
			length, valStart, err := readVarint(data, pos)
			if err != nil {
				if de, ok := errors.AsType[*DecodeError](err); ok {
					de.Offset += baseOffset
				}
				return nil, pos, err
			}
			if length > uint64(len(data)-valStart) {
				return nil, pos, &DecodeError{
					Detail: fmt.Sprintf("length-delimited field %d declares %d bytes, only %d remaining", fieldNum, length, len(data)-valStart),
					Offset: baseOffset + pos,
				}
			}
			endPos := valStart + int(length)
			sub := data[valStart:endPos]
			f := ProtoField{
				FieldNumber: fieldNum,
				Name:        mappedName,
				WireType:    2,
				WireName:    "length-delimited",
				Offset:      baseOffset + fieldStart,
				Length:      endPos - fieldStart,
				Hex:         hex.EncodeToString(sub),
			}
			switch {
			case len(sub) == 0:
				empty := ""
				f.UTF8 = &empty
			case isPlainPrintableUTF8(sub):
				s := string(sub)
				f.UTF8 = &s
			default:
				if nested, consumed, nErr := decodeProtoFields(sub, baseOffset+valStart, depth+1, fieldMap, fullPath, 0); nErr == nil && consumed == len(sub) && len(nested) > 0 {
					f.Nested = nested
				}
			}
			fields = append(fields, f)
			pos = endPos

		case 3: // Start group (proto2)
			nested, consumed, err := decodeProtoFields(data[pos:], baseOffset+pos, depth+1, fieldMap, fullPath, fieldNum)
			if err != nil {
				return nil, pos, err
			}
			endPos := pos + consumed
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				Name:        mappedName,
				WireType:    3,
				WireName:    "group",
				Offset:      baseOffset + fieldStart,
				Length:      endPos - fieldStart,
				Nested:      nested,
			})
			pos = endPos

		case 5: // 32-bit
			if pos+4 > len(data) {
				return nil, pos, &DecodeError{Detail: "truncated 32-bit fixed field", Offset: baseOffset + pos}
			}
			raw := data[pos : pos+4]
			u32 := binary.LittleEndian.Uint32(raw)
			f32 := formatFloat(float64(math.Float32frombits(u32)), 32)
			fields = append(fields, ProtoField{
				FieldNumber: fieldNum,
				Name:        mappedName,
				WireType:    5,
				WireName:    "fixed32",
				Offset:      baseOffset + fieldStart,
				Length:      (pos + 4) - fieldStart,
				Uint64:      strconv.FormatUint(uint64(u32), 10),
				Int64:       strconv.FormatInt(int64(int32(u32)), 10),
				Float32:     &f32,
				Hex:         hex.EncodeToString(raw),
			})
			pos += 4

		default:
			return nil, fieldStart, &DecodeError{Detail: fmt.Sprintf("invalid Protobuf wire type %d", wireType), Offset: baseOffset + fieldStart}
		}
	}

	if inGroup != 0 {
		return nil, pos, &DecodeError{Detail: fmt.Sprintf("unclosed Protobuf group for field %d", inGroup), Offset: baseOffset + pos}
	}
	return fields, pos, nil
}

// DecodeProtobuf decodes a schemaless Protobuf wire payload into a structured
// field list and formatted JSON view.
func DecodeProtobuf(data []byte, fieldMap map[string]string) (ProtoResult, error) {
	if len(data) == 0 {
		return ProtoResult{}, &DecodeError{Detail: "input payload is empty", Offset: 0}
	}
	if len(data) > MaxBinaryBytes {
		return ProtoResult{}, &DecodeError{Detail: fmt.Sprintf("payload exceeds %d bytes", MaxBinaryBytes), Offset: 0}
	}
	fields, _, err := decodeProtoFields(data, 0, 0, fieldMap, "", 0)
	if err != nil {
		return ProtoResult{}, err
	}
	jsonText := renderProtoJSON(fields, 0)
	return ProtoResult{
		ByteLength: len(data),
		Fields:     fields,
		JSON:       jsonText,
	}, nil
}

type orderedEntry struct {
	key    string
	values []string // already-serialized JSON value fragments
}

func protoFieldJSONValue(f ProtoField, indent int) string {
	switch f.WireType {
	case 0:
		// If fits in JS safe integer range, emit number; otherwise string to preserve precision
		if u, err := strconv.ParseUint(f.Uint64, 10, 64); err == nil && u <= 9007199254740991 {
			return f.Uint64
		}
		return strconv.Quote(f.Uint64)
	case 1:
		if f.Float64 != nil && *f.Float64 != "NaN" && *f.Float64 != "Infinity" && *f.Float64 != "-Infinity" {
			return *f.Float64
		}
		return strconv.Quote(f.Uint64)
	case 5:
		if f.Float32 != nil && *f.Float32 != "NaN" && *f.Float32 != "Infinity" && *f.Float32 != "-Infinity" {
			return *f.Float32
		}
		return f.Uint64
	case 2:
		if len(f.Nested) > 0 {
			return renderProtoJSON(f.Nested, indent)
		}
		if f.UTF8 != nil {
			b, _ := json.Marshal(*f.UTF8)
			return string(b)
		}
		return strconv.Quote("0x" + f.Hex)
	case 3:
		return renderProtoJSON(f.Nested, indent)
	default:
		return "null"
	}
}

func renderProtoJSON(fields []ProtoField, indent int) string {
	if len(fields) == 0 {
		return "{}"
	}
	var entries []orderedEntry
	idxByKey := map[string]int{}
	for _, f := range fields {
		key := strconv.FormatUint(f.FieldNumber, 10)
		if f.Name != "" {
			key = f.Name
		}
		val := protoFieldJSONValue(f, indent+1)
		if idx, ok := idxByKey[key]; ok {
			entries[idx].values = append(entries[idx].values, val)
		} else {
			idxByKey[key] = len(entries)
			entries = append(entries, orderedEntry{key: key, values: []string{val}})
		}
	}
	pad := strings.Repeat("  ", indent)
	innerPad := strings.Repeat("  ", indent+1)
	var b strings.Builder
	b.WriteString("{\n")
	for i, e := range entries {
		keyJSON, _ := json.Marshal(e.key)
		b.WriteString(innerPad)
		b.Write(keyJSON)
		b.WriteString(": ")
		if len(e.values) == 1 {
			b.WriteString(e.values[0])
		} else {
			b.WriteString("[\n")
			itemPad := strings.Repeat("  ", indent+2)
			for j, v := range e.values {
				b.WriteString(itemPad)
				b.WriteString(indentMultiline(v, itemPad))
				if j+1 < len(e.values) {
					b.WriteByte(',')
				}
				b.WriteByte('\n')
			}
			b.WriteString(innerPad)
			b.WriteByte(']')
		}
		if i+1 < len(entries) {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(pad)
	b.WriteByte('}')
	return b.String()
}

func indentMultiline(s, pad string) string {
	if !strings.Contains(s, "\n") {
		return s
	}
	return strings.ReplaceAll(s, "\n", "\n"+pad)
}

// -----------------------------------------------------------------------------
// MessagePack Decoder & Encoder
// -----------------------------------------------------------------------------

type mpDecoder struct {
	data []byte
	pos  int
}

// DecodeMsgPack decodes a complete MessagePack payload into pretty JSON.
func DecodeMsgPack(data []byte) (MsgPackDecodeResult, error) {
	if len(data) == 0 {
		return MsgPackDecodeResult{}, &DecodeError{Detail: "input payload is empty", Offset: 0}
	}
	if len(data) > MaxBinaryBytes {
		return MsgPackDecodeResult{}, &DecodeError{Detail: fmt.Sprintf("payload exceeds %d bytes", MaxBinaryBytes), Offset: 0}
	}
	dec := &mpDecoder{data: data}
	valJSON, err := dec.decodeValue(0, 0)
	if err != nil {
		return MsgPackDecodeResult{}, err
	}
	if dec.pos < len(data) {
		return MsgPackDecodeResult{}, &DecodeError{
			Detail: fmt.Sprintf("trailing data (%d unconsumed bytes)", len(data)-dec.pos),
			Offset: dec.pos,
		}
	}
	return MsgPackDecodeResult{
		ByteLength: len(data),
		JSON:       valJSON,
	}, nil
}

func (d *mpDecoder) readBytes(n int, label string) ([]byte, error) {
	if n < 0 || n > len(d.data)-d.pos {
		return nil, &DecodeError{Detail: fmt.Sprintf("truncated %s", label), Offset: d.pos}
	}
	out := d.data[d.pos : d.pos+n]
	d.pos += n
	return out, nil
}

func (d *mpDecoder) decodeValue(depth, indent int) (string, error) {
	if depth > maxDepth {
		return "", &DecodeError{Detail: "maximum MessagePack nesting depth exceeded", Offset: d.pos}
	}
	if d.pos >= len(d.data) {
		return "", &DecodeError{Detail: "unexpected end of MessagePack input", Offset: d.pos}
	}
	start := d.pos
	b := d.data[d.pos]
	d.pos++

	// Positive fixint 0x00..0x7f
	if b <= 0x7f {
		return strconv.Itoa(int(b)), nil
	}
	// Fixmap 0x80..0x8f
	if b >= 0x80 && b <= 0x8f {
		return d.decodeMap(int(b&0x0f), depth+1, indent)
	}
	// Fixarray 0x90..0x9f
	if b >= 0x90 && b <= 0x9f {
		return d.decodeArray(int(b&0x0f), depth+1, indent)
	}
	// Fixstr 0xa0..0xbf
	if b >= 0xa0 && b <= 0xbf {
		return d.decodeStr(int(b & 0x1f))
	}
	// Negative fixint 0xe0..0xff
	if b >= 0xe0 {
		return strconv.Itoa(int(int8(b))), nil
	}

	switch b {
	case 0xc0:
		return "null", nil
	case 0xc1:
		return "", &DecodeError{Detail: "invalid MessagePack byte 0xc1 (never used)", Offset: start}
	case 0xc2:
		return "false", nil
	case 0xc3:
		return "true", nil
	case 0xc4: // bin 8
		rawLen, err := d.readBytes(1, "bin8 length")
		if err != nil {
			return "", err
		}
		return d.decodeBin(int(rawLen[0]))
	case 0xc5: // bin 16
		rawLen, err := d.readBytes(2, "bin16 length")
		if err != nil {
			return "", err
		}
		return d.decodeBin(int(binary.BigEndian.Uint16(rawLen)))
	case 0xc6: // bin 32
		rawLen, err := d.readBytes(4, "bin32 length")
		if err != nil {
			return "", err
		}
		return d.decodeBin(int(binary.BigEndian.Uint32(rawLen)))
	case 0xc7: // ext 8
		rawLen, err := d.readBytes(1, "ext8 length")
		if err != nil {
			return "", err
		}
		return d.decodeExt(int(rawLen[0]))
	case 0xc8: // ext 16
		rawLen, err := d.readBytes(2, "ext16 length")
		if err != nil {
			return "", err
		}
		return d.decodeExt(int(binary.BigEndian.Uint16(rawLen)))
	case 0xc9: // ext 32
		rawLen, err := d.readBytes(4, "ext32 length")
		if err != nil {
			return "", err
		}
		return d.decodeExt(int(binary.BigEndian.Uint32(rawLen)))
	case 0xca: // float 32
		raw, err := d.readBytes(4, "float32")
		if err != nil {
			return "", err
		}
		v := math.Float32frombits(binary.BigEndian.Uint32(raw))
		return formatJSONFloat(float64(v), 32), nil
	case 0xcb: // float 64
		raw, err := d.readBytes(8, "float64")
		if err != nil {
			return "", err
		}
		v := math.Float64frombits(binary.BigEndian.Uint64(raw))
		return formatJSONFloat(v, 64), nil
	case 0xcc: // uint 8
		raw, err := d.readBytes(1, "uint8")
		if err != nil {
			return "", err
		}
		return strconv.FormatUint(uint64(raw[0]), 10), nil
	case 0xcd: // uint 16
		raw, err := d.readBytes(2, "uint16")
		if err != nil {
			return "", err
		}
		return strconv.FormatUint(uint64(binary.BigEndian.Uint16(raw)), 10), nil
	case 0xce: // uint 32
		raw, err := d.readBytes(4, "uint32")
		if err != nil {
			return "", err
		}
		return strconv.FormatUint(uint64(binary.BigEndian.Uint32(raw)), 10), nil
	case 0xcf: // uint 64
		raw, err := d.readBytes(8, "uint64")
		if err != nil {
			return "", err
		}
		u := binary.BigEndian.Uint64(raw)
		if u > 9007199254740991 {
			return strconv.Quote(strconv.FormatUint(u, 10)), nil
		}
		return strconv.FormatUint(u, 10), nil
	case 0xd0: // int 8
		raw, err := d.readBytes(1, "int8")
		if err != nil {
			return "", err
		}
		return strconv.FormatInt(int64(int8(raw[0])), 10), nil
	case 0xd1: // int 16
		raw, err := d.readBytes(2, "int16")
		if err != nil {
			return "", err
		}
		return strconv.FormatInt(int64(int16(binary.BigEndian.Uint16(raw))), 10), nil
	case 0xd2: // int 32
		raw, err := d.readBytes(4, "int32")
		if err != nil {
			return "", err
		}
		return strconv.FormatInt(int64(int32(binary.BigEndian.Uint32(raw))), 10), nil
	case 0xd3: // int 64
		raw, err := d.readBytes(8, "int64")
		if err != nil {
			return "", err
		}
		v := int64(binary.BigEndian.Uint64(raw))
		if v > 9007199254740991 || v < -9007199254740991 {
			return strconv.Quote(strconv.FormatInt(v, 10)), nil
		}
		return strconv.FormatInt(v, 10), nil
	case 0xd4:
		return d.decodeExt(1)
	case 0xd5:
		return d.decodeExt(2)
	case 0xd6:
		return d.decodeExt(4)
	case 0xd7:
		return d.decodeExt(8)
	case 0xd8:
		return d.decodeExt(16)
	case 0xd9: // str 8
		rawLen, err := d.readBytes(1, "str8 length")
		if err != nil {
			return "", err
		}
		return d.decodeStr(int(rawLen[0]))
	case 0xda: // str 16
		rawLen, err := d.readBytes(2, "str16 length")
		if err != nil {
			return "", err
		}
		return d.decodeStr(int(binary.BigEndian.Uint16(rawLen)))
	case 0xdb: // str 32
		rawLen, err := d.readBytes(4, "str32 length")
		if err != nil {
			return "", err
		}
		return d.decodeStr(int(binary.BigEndian.Uint32(rawLen)))
	case 0xdc: // array 16
		rawLen, err := d.readBytes(2, "array16 length")
		if err != nil {
			return "", err
		}
		return d.decodeArray(int(binary.BigEndian.Uint16(rawLen)), depth+1, indent)
	case 0xdd: // array 32
		rawLen, err := d.readBytes(4, "array32 length")
		if err != nil {
			return "", err
		}
		return d.decodeArray(int(binary.BigEndian.Uint32(rawLen)), depth+1, indent)
	case 0xde: // map 16
		rawLen, err := d.readBytes(2, "map16 length")
		if err != nil {
			return "", err
		}
		return d.decodeMap(int(binary.BigEndian.Uint16(rawLen)), depth+1, indent)
	case 0xdf: // map 32
		rawLen, err := d.readBytes(4, "map32 length")
		if err != nil {
			return "", err
		}
		return d.decodeMap(int(binary.BigEndian.Uint32(rawLen)), depth+1, indent)
	default:
		return "", &DecodeError{Detail: fmt.Sprintf("unsupported MessagePack format byte 0x%02x", b), Offset: start}
	}
}

func formatJSONFloat(v float64, bitSize int) string {
	if math.IsNaN(v) {
		return `"NaN"`
	}
	if math.IsInf(v, 1) {
		return `"Infinity"`
	}
	if math.IsInf(v, -1) {
		return `"-Infinity"`
	}
	return strconv.FormatFloat(v, 'g', -1, bitSize)
}

func (d *mpDecoder) decodeStr(length int) (string, error) {
	raw, err := d.readBytes(length, "string")
	if err != nil {
		return "", err
	}
	if !utf8.Valid(raw) {
		return "", &DecodeError{Detail: "invalid UTF-8 in MessagePack string", Offset: d.pos - length}
	}
	b, _ := json.Marshal(string(raw))
	return string(b), nil
}

func (d *mpDecoder) decodeBin(length int) (string, error) {
	raw, err := d.readBytes(length, "binary")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`{"$bin": %q, "hex": %q}`, base64.StdEncoding.EncodeToString(raw), hex.EncodeToString(raw)), nil
}

func (d *mpDecoder) decodeExt(length int) (string, error) {
	typeByte, err := d.readBytes(1, "ext type")
	if err != nil {
		return "", err
	}
	extType := int8(typeByte[0])
	raw, err := d.readBytes(length, "ext payload")
	if err != nil {
		return "", err
	}
	if extType == -1 {
		if ts, ok := decodeMsgPackTimestamp(raw); ok {
			return fmt.Sprintf(`{"$ext": -1, "timestamp": %q, "hex": %q}`, ts, hex.EncodeToString(raw)), nil
		}
	}
	return fmt.Sprintf(`{"$ext": %d, "hex": %q}`, extType, hex.EncodeToString(raw)), nil
}

func decodeMsgPackTimestamp(raw []byte) (string, bool) {
	switch len(raw) {
	case 4:
		sec := int64(binary.BigEndian.Uint32(raw))
		return time.Unix(sec, 0).UTC().Format(time.RFC3339Nano), true
	case 8:
		v := binary.BigEndian.Uint64(raw)
		nsec := int64(v >> 34)
		sec := int64(v & ((1 << 34) - 1))
		if nsec > 999999999 {
			return "", false
		}
		return time.Unix(sec, nsec).UTC().Format(time.RFC3339Nano), true
	case 12:
		nsec := int64(binary.BigEndian.Uint32(raw[0:4]))
		sec := int64(binary.BigEndian.Uint64(raw[4:12]))
		if nsec > 999999999 {
			return "", false
		}
		return time.Unix(sec, nsec).UTC().Format(time.RFC3339Nano), true
	default:
		return "", false
	}
}

func (d *mpDecoder) decodeArray(count, depth, indent int) (string, error) {
	if count < 0 || count > len(d.data)-d.pos {
		return "", &DecodeError{Detail: fmt.Sprintf("truncated array (declares %d items)", count), Offset: d.pos}
	}
	if count == 0 {
		return "[]", nil
	}
	pad := strings.Repeat("  ", indent)
	itemPad := strings.Repeat("  ", indent+1)
	var b strings.Builder
	b.WriteString("[\n")
	for i := range count {
		val, err := d.decodeValue(depth, indent+1)
		if err != nil {
			return "", err
		}
		b.WriteString(itemPad)
		b.WriteString(val)
		if i+1 < count {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(pad)
	b.WriteByte(']')
	return b.String(), nil
}

func (d *mpDecoder) decodeMap(count, depth, indent int) (string, error) {
	if count < 0 || count > (len(d.data)-d.pos)/2 {
		return "", &DecodeError{Detail: fmt.Sprintf("truncated map (declares %d entries)", count), Offset: d.pos}
	}
	if count == 0 {
		return "{}", nil
	}
	pad := strings.Repeat("  ", indent)
	itemPad := strings.Repeat("  ", indent+1)
	var b strings.Builder
	b.WriteString("{\n")
	for i := range count {
		keyJSON, err := d.decodeValue(depth, indent+1)
		if err != nil {
			return "", err
		}
		// Ensure valid JSON object key string
		if !strings.HasPrefix(keyJSON, `"`) {
			kb, _ := json.Marshal(keyJSON)
			keyJSON = string(kb)
		}
		valJSON, err := d.decodeValue(depth, indent+1)
		if err != nil {
			return "", err
		}
		b.WriteString(itemPad)
		b.WriteString(keyJSON)
		b.WriteString(": ")
		b.WriteString(valJSON)
		if i+1 < count {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(pad)
	b.WriteByte('}')
	return b.String(), nil
}

// EncodeJSONToMsgPack parses JSON text (preserving object key order) and
// encodes it into canonical MessagePack bytes, Hex and Base64.
func EncodeJSONToMsgPack(jsonText string) (MsgPackEncodeResult, error) {
	trimmed := strings.TrimSpace(jsonText)
	if trimmed == "" {
		return MsgPackEncodeResult{}, &DecodeError{Detail: "JSON input is empty", Offset: 0}
	}
	if len(trimmed) > MaxBinaryBytes {
		return MsgPackEncodeResult{}, &DecodeError{Detail: fmt.Sprintf("JSON input exceeds %d bytes", MaxBinaryBytes), Offset: 0}
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	val, err := parseOrderedJSON(dec, 0)
	if err != nil {
		return MsgPackEncodeResult{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return MsgPackEncodeResult{}, &DecodeError{Detail: "trailing characters after JSON value", Offset: int(dec.InputOffset())}
	}
	var buf bytes.Buffer
	if err := encodeMPValue(&buf, val); err != nil {
		return MsgPackEncodeResult{}, err
	}
	raw := buf.Bytes()
	return MsgPackEncodeResult{
		Bytes:      raw,
		ByteLength: len(raw),
		Hex:        formatSpacedHex(raw),
		Base64:     base64.StdEncoding.EncodeToString(raw),
	}, nil
}

type orderedObj struct {
	keys []string
	vals []any
}

func parseOrderedJSON(dec *json.Decoder, depth int) (any, error) {
	if depth > maxDepth {
		return nil, &DecodeError{Detail: "JSON nesting depth exceeded", Offset: int(dec.InputOffset())}
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, &DecodeError{Detail: fmt.Sprintf("invalid JSON: %v", err), Offset: int(dec.InputOffset())}
	}
	delim, isDelim := tok.(json.Delim)
	if !isDelim {
		return tok, nil
	}
	switch delim {
	case '{':
		obj := orderedObj{}
		for dec.More() {
			ktok, err := dec.Token()
			if err != nil {
				return nil, &DecodeError{Detail: fmt.Sprintf("invalid JSON object key: %v", err), Offset: int(dec.InputOffset())}
			}
			key, ok := ktok.(string)
			if !ok {
				return nil, &DecodeError{Detail: "JSON object key must be a string", Offset: int(dec.InputOffset())}
			}
			val, err := parseOrderedJSON(dec, depth+1)
			if err != nil {
				return nil, err
			}
			obj.keys = append(obj.keys, key)
			obj.vals = append(obj.vals, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, &DecodeError{Detail: "unclosed JSON object", Offset: int(dec.InputOffset())}
		}
		return obj, nil
	case '[':
		var arr []any
		for dec.More() {
			val, err := parseOrderedJSON(dec, depth+1)
			if err != nil {
				return nil, err
			}
			arr = append(arr, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, &DecodeError{Detail: "unclosed JSON array", Offset: int(dec.InputOffset())}
		}
		return arr, nil
	default:
		return nil, &DecodeError{Detail: fmt.Sprintf("unexpected JSON delimiter %q", delim), Offset: int(dec.InputOffset())}
	}
}

func encodeMPValue(buf *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		buf.WriteByte(0xc0)
	case bool:
		if x {
			buf.WriteByte(0xc3)
		} else {
			buf.WriteByte(0xc2)
		}
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if strings.HasPrefix(s, "-") {
				if iv, err := strconv.ParseInt(s, 10, 64); err == nil {
					encodeMPInt(buf, iv)
					return nil
				}
			} else if uv, err := strconv.ParseUint(s, 10, 64); err == nil {
				encodeMPUint(buf, uv)
				return nil
			}
		}
		fv, err := x.Float64()
		if err != nil {
			return &DecodeError{Detail: fmt.Sprintf("invalid number %q", s), Offset: -1}
		}
		buf.WriteByte(0xcb)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], math.Float64bits(fv))
		buf.Write(b[:])
	case string:
		encodeMPStr(buf, x)
	case []any:
		n := len(x)
		switch {
		case n <= 15:
			buf.WriteByte(byte(0x90 | n))
		case n <= 0xffff:
			buf.WriteByte(0xdc)
			var b [2]byte
			binary.BigEndian.PutUint16(b[:], uint16(n))
			buf.Write(b[:])
		default:
			buf.WriteByte(0xdd)
			var b [4]byte
			binary.BigEndian.PutUint32(b[:], uint32(n))
			buf.Write(b[:])
		}
		for _, item := range x {
			if err := encodeMPValue(buf, item); err != nil {
				return err
			}
		}
	case orderedObj:
		n := len(x.keys)
		switch {
		case n <= 15:
			buf.WriteByte(byte(0x80 | n))
		case n <= 0xffff:
			buf.WriteByte(0xde)
			var b [2]byte
			binary.BigEndian.PutUint16(b[:], uint16(n))
			buf.Write(b[:])
		default:
			buf.WriteByte(0xdf)
			var b [4]byte
			binary.BigEndian.PutUint32(b[:], uint32(n))
			buf.Write(b[:])
		}
		for i, k := range x.keys {
			encodeMPStr(buf, k)
			if err := encodeMPValue(buf, x.vals[i]); err != nil {
				return err
			}
		}
	default:
		return &DecodeError{Detail: fmt.Sprintf("unsupported JSON value %T", v), Offset: -1}
	}
	return nil
}

func encodeMPUint(buf *bytes.Buffer, u uint64) {
	switch {
	case u <= 0x7f:
		buf.WriteByte(byte(u))
	case u <= 0xff:
		buf.WriteByte(0xcc)
		buf.WriteByte(byte(u))
	case u <= 0xffff:
		buf.WriteByte(0xcd)
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(u))
		buf.Write(b[:])
	case u <= 0xffffffff:
		buf.WriteByte(0xce)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(u))
		buf.Write(b[:])
	default:
		buf.WriteByte(0xcf)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], u)
		buf.Write(b[:])
	}
}

func encodeMPInt(buf *bytes.Buffer, v int64) {
	if v >= 0 {
		encodeMPUint(buf, uint64(v))
		return
	}
	switch {
	case v >= -32:
		buf.WriteByte(byte(int8(v)))
	case v >= -128:
		buf.WriteByte(0xd0)
		buf.WriteByte(byte(int8(v)))
	case v >= -32768:
		buf.WriteByte(0xd1)
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(int16(v)))
		buf.Write(b[:])
	case v >= -2147483648:
		buf.WriteByte(0xd2)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(int32(v)))
		buf.Write(b[:])
	default:
		buf.WriteByte(0xd3)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(v))
		buf.Write(b[:])
	}
}

func encodeMPStr(buf *bytes.Buffer, s string) {
	n := len(s)
	switch {
	case n <= 31:
		buf.WriteByte(byte(0xa0 | n))
	case n <= 0xff:
		buf.WriteByte(0xd9)
		buf.WriteByte(byte(n))
	case n <= 0xffff:
		buf.WriteByte(0xda)
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(n))
		buf.Write(b[:])
	default:
		buf.WriteByte(0xdb)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(n))
		buf.Write(b[:])
	}
	buf.WriteString(s)
}

func formatSpacedHex(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	h := hex.EncodeToString(raw)
	var b strings.Builder
	b.Grow(len(h) + len(raw) - 1)
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(h[i : i+2])
	}
	return b.String()
}
