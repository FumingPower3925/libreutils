// Package uuidulid generates, parses, validates, inspects and converts
// RFC 9562 UUIDs (v1–v8, Nil, Max) and Crockford Base32 ULIDs.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package uuidulid

import (
	"crypto/md5" //nolint:gosec // RFC 9562 section 5.3 specifies MD5 for UUID v3.
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 9562 section 5.5 specifies SHA-1 for UUID v5.
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// CrockfordAlphabet is the canonical 32-character Base32 alphabet used by ULID.
// It excludes I, L, O and U to avoid visual confusion and accidental words.
const CrockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// Generation limits shared with the web interface.
const (
	MinQuantity     = 1
	MaxQuantity     = 100
	DefaultQuantity = 1

	// MaxTimestampMs is the largest 48-bit unsigned Unix millisecond timestamp
	// representable in UUID v7 and ULID (10889-08-02T05:31:50.655Z).
	MaxTimestampMs int64 = (1 << 48) - 1
)

// Identifier kinds offered by the generator.
const (
	KindUUIDv7 = "uuidv7"
	KindUUIDv4 = "uuidv4"
	KindULID   = "ulid"
	KindUUIDv5 = "uuidv5"
)

// UUID text styles offered by the formatter.
const (
	StylePlain   = "plain"
	StyleCompact = "compact"
	StyleURN     = "urn"
	StyleBraces  = "braces"
)

// Bulk export formats shared with the web interface.
const (
	ExportNewline = "newline"
	ExportJSON    = "json"
	ExportCSV     = "csv"
)

// Input kinds reported by Parse and Inspect.
const (
	InputKindUUID = "uuid"
	InputKindULID = "ulid"
)

// Byte roles for the 128-bit layout breakdown.
const (
	RoleTimestamp = "timestamp"
	RoleMeta      = "meta"
	RoleRandom    = "random"
	RoleFixed     = "fixed"
)

// gregorianOffset100ns is the number of 100-nanosecond intervals between the
// Gregorian epoch (1582-10-15T00:00:00Z) and the Unix epoch (1970-01-01T00:00:00Z).
const gregorianOffset100ns int64 = 122192928000000000

// Bytes is a 128-bit identifier in big-endian network byte order, shared by
// both UUID and ULID.
type Bytes [16]byte

// Well-known RFC 9562 sentinel UUIDs and standard namespaces.
var (
	// Nil is the all-zero UUID (00000000-0000-0000-0000-000000000000).
	Nil = Bytes{}
	// Max is the all-one UUID (ffffffff-ffff-ffff-ffff-ffffffffffff).
	Max = Bytes{
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	}

	// NamespaceDNS is RFC 9562 Appendix C NameSpace_DNS (6ba7b810-9dad-11d1-80b4-00c04fd430c8).
	NamespaceDNS = Bytes{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	// NamespaceURL is RFC 9562 Appendix C NameSpace_URL (6ba7b811-9dad-11d1-80b4-00c04fd430c8).
	NamespaceURL = Bytes{0x6b, 0xa7, 0xb8, 0x11, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	// NamespaceOID is RFC 9562 Appendix C NameSpace_OID (6ba7b812-9dad-11d1-80b4-00c04fd430c8).
	NamespaceOID = Bytes{0x6b, 0xa7, 0xb8, 0x12, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	// NamespaceX500 is RFC 9562 Appendix C NameSpace_X500 (6ba7b814-9dad-11d1-80b4-00c04fd430c8).
	NamespaceX500 = Bytes{0x6b, 0xa7, 0xb8, 0x14, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
)

// Namespace describes one named RFC 9562 namespace preset.
type Namespace struct {
	ID    string
	Label string
	UUID  string
	Bytes Bytes
}

// Namespaces returns the standard RFC 9562 namespaces in display order.
func Namespaces() []Namespace {
	return []Namespace{
		{ID: "dns", Label: "DNS", UUID: NamespaceDNS.String(), Bytes: NamespaceDNS},
		{ID: "url", Label: "URL", UUID: NamespaceURL.String(), Bytes: NamespaceURL},
		{ID: "oid", Label: "OID", UUID: NamespaceOID.String(), Bytes: NamespaceOID},
		{ID: "x500", Label: "X.500", UUID: NamespaceX500.String(), Bytes: NamespaceX500},
	}
}

// Option describes one selectable option shared between the Go page and script.
type Option struct {
	ID    string
	Label string
}

// Kinds returns the generator formats in display order.
func Kinds() []Option {
	return []Option{
		{ID: KindUUIDv7, Label: "UUID v7 (Time-ordered)"},
		{ID: KindUUIDv4, Label: "UUID v4 (Random)"},
		{ID: KindULID, Label: "ULID (Sortable Base32)"},
		{ID: KindUUIDv5, Label: "UUID v5 (Name-based SHA-1)"},
	}
}

// Styles returns the UUID text styles in display order.
func Styles() []Option {
	return []Option{
		{ID: StylePlain, Label: "Standard (8-4-4-4-12)"},
		{ID: StyleCompact, Label: "No hyphens (32 hex)"},
		{ID: StyleURN, Label: "URN (urn:uuid:…)"},
		{ID: StyleBraces, Label: "Braces ({…})"},
	}
}

// ExportFormats returns the bulk export formats in display order.
func ExportFormats() []Option {
	return []Option{
		{ID: ExportNewline, Label: "Newline"},
		{ID: ExportJSON, Label: "JSON array"},
		{ID: ExportCSV, Label: "CSV"},
	}
}

// FormatOptions configures UUID string formatting.
type FormatOptions struct {
	Style     string
	Uppercase bool
}

// ByteField describes one byte of a 128-bit identifier for inspection.
type ByteField struct {
	Index int    `json:"index"`
	Hex   string `json:"hex"`
	Role  string `json:"role"`
	Label string `json:"label"`
}

// Info holds the full inspection and lossless conversion of a UUID or ULID.
type Info struct {
	Bytes        Bytes         `json:"-"`
	InputKind    string        `json:"inputKind"`
	InputFormat  string        `json:"inputFormat"`
	Type         string        `json:"type"`
	Summary      string        `json:"summary"`
	Version      int           `json:"version"`
	Variant      string        `json:"variant"`
	HasTimestamp bool          `json:"hasTimestamp"`
	TimestampMs  int64         `json:"timestampMs"`
	TimestampUTC string        `json:"timestampUtc"`
	HasClockSeq  bool          `json:"hasClockSeq"`
	ClockSeq     uint16        `json:"clockSeq"`
	Node         string        `json:"node"`
	Standard     string        `json:"standard"`
	Compact      string        `json:"compact"`
	URN          string        `json:"urn"`
	Braces       string        `json:"braces"`
	ULID         string        `json:"ulid"`
	Layout       [16]ByteField `json:"layout"`
}

// Errors returned on invalid inputs.
var (
	ErrEmpty       = errors.New("enter a UUID or ULID to inspect")
	ErrTimestamp   = errors.New("timestamp must be between 0 and 281474976710655 ms")
	ErrInvalidUUID = errors.New("invalid UUID")
	ErrInvalidULID = errors.New("invalid ULID")
	ErrOverflow    = errors.New("monotonic counter overflowed the 48-bit timestamp range")
)

var crockfordDecode = func() [256]int8 {
	var table [256]int8
	for i := range table {
		table[i] = -1
	}
	for i := range len(CrockfordAlphabet) {
		c := CrockfordAlphabet[i]
		table[c] = int8(i)
		if c >= 'A' && c <= 'Z' {
			table[c+('a'-'A')] = int8(i)
		}
	}
	return table
}()

// String returns the canonical lowercase hyphenated UUID representation.
func (b Bytes) String() string {
	var buf [36]byte
	encodeUUIDHex(buf[:], b, false)
	return string(buf[:])
}

// ULID returns the canonical 26-character uppercase Crockford Base32 ULID
// representation of the 128-bit value.
func (b Bytes) ULID() string {
	return FormatULID(b)
}

func encodeUUIDHex(dst []byte, b Bytes, upper bool) {
	digits := "0123456789abcdef"
	if upper {
		digits = "0123456789ABCDEF"
	}
	out := 0
	for i, v := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			dst[out] = '-'
			out++
		}
		dst[out] = digits[v>>4]
		dst[out+1] = digits[v&0x0f]
		out += 2
	}
}

func encodeCompactHex(b Bytes, upper bool) string {
	digits := "0123456789abcdef"
	if upper {
		digits = "0123456789ABCDEF"
	}
	var dst [32]byte
	for i, v := range b {
		dst[2*i] = digits[v>>4]
		dst[2*i+1] = digits[v&0x0f]
	}
	return string(dst[:])
}

// FormatUUID formats b according to opts. An empty Style defaults to StylePlain.
func FormatUUID(b Bytes, opts FormatOptions) (string, error) {
	style := opts.Style
	if style == "" {
		style = StylePlain
	}
	switch style {
	case StylePlain:
		var buf [36]byte
		encodeUUIDHex(buf[:], b, opts.Uppercase)
		return string(buf[:]), nil
	case StyleCompact:
		return encodeCompactHex(b, opts.Uppercase), nil
	case StyleURN:
		var buf [36]byte
		encodeUUIDHex(buf[:], b, opts.Uppercase)
		return "urn:uuid:" + string(buf[:]), nil
	case StyleBraces:
		var buf [38]byte
		buf[0] = '{'
		encodeUUIDHex(buf[1:37], b, opts.Uppercase)
		buf[37] = '}'
		return string(buf[:]), nil
	default:
		return "", fmt.Errorf("unknown UUID format style %q", style)
	}
}

// FormatULID encodes a 128-bit value as a 26-character canonical Crockford
// Base32 ULID string. Every 128-bit value maps losslessly to a unique ULID.
func FormatULID(b Bytes) string {
	var out [26]byte
	// Timestamp (bytes 0..5 = 48 bits) -> 10 Base32 characters (top 2 bits are 0).
	out[0] = CrockfordAlphabet[(b[0]&0xE0)>>5]
	out[1] = CrockfordAlphabet[b[0]&0x1F]
	out[2] = CrockfordAlphabet[(b[1]&0xF8)>>3]
	out[3] = CrockfordAlphabet[((b[1]&0x07)<<2)|((b[2]&0xC0)>>6)]
	out[4] = CrockfordAlphabet[(b[2]&0x3E)>>1]
	out[5] = CrockfordAlphabet[((b[2]&0x01)<<4)|((b[3]&0xF0)>>4)]
	out[6] = CrockfordAlphabet[((b[3]&0x0F)<<1)|((b[4]&0x80)>>7)]
	out[7] = CrockfordAlphabet[(b[4]&0x7C)>>2]
	out[8] = CrockfordAlphabet[((b[4]&0x03)<<3)|((b[5]&0xE0)>>5)]
	out[9] = CrockfordAlphabet[b[5]&0x1F]

	// Randomness (bytes 6..15 = 80 bits) -> two 40-bit blocks of 8 Base32 characters.
	encodeBlock40(out[10:18], b[6:11])
	encodeBlock40(out[18:26], b[11:16])
	return string(out[:])
}

func encodeBlock40(dst, src []byte) {
	dst[0] = CrockfordAlphabet[(src[0]&0xF8)>>3]
	dst[1] = CrockfordAlphabet[((src[0]&0x07)<<2)|((src[1]&0xC0)>>6)]
	dst[2] = CrockfordAlphabet[(src[1]&0x3E)>>1]
	dst[3] = CrockfordAlphabet[((src[1]&0x01)<<4)|((src[2]&0xF0)>>4)]
	dst[4] = CrockfordAlphabet[((src[2]&0x0F)<<1)|((src[3]&0x80)>>7)]
	dst[5] = CrockfordAlphabet[(src[3]&0x7C)>>2]
	dst[6] = CrockfordAlphabet[((src[3]&0x03)<<3)|((src[4]&0xE0)>>5)]
	dst[7] = CrockfordAlphabet[src[4]&0x1F]
}

// ParseULID parses a 26-character Crockford Base32 ULID string (case-insensitive)
// and rejects non-alphabet characters (including I, L, O, U) and 128-bit overflow.
func ParseULID(input string) (Bytes, error) {
	s := strings.TrimSpace(input)
	if len(s) != 26 {
		return Bytes{}, fmt.Errorf("%w: expected 26 characters, got %d", ErrInvalidULID, len(s))
	}
	var v [26]byte
	for i := range 26 {
		d := crockfordDecode[s[i]]
		if d < 0 {
			return Bytes{}, fmt.Errorf("%w: invalid Crockford Base32 character %q at position %d", ErrInvalidULID, s[i], i+1)
		}
		v[i] = byte(d)
	}
	if v[0] > 7 {
		return Bytes{}, fmt.Errorf("%w: leading character %q overflows 128 bits (maximum is 7ZZZZZZZZZZZZZZZZZZZZZZZZZ)", ErrInvalidULID, s[0])
	}

	var b Bytes
	b[0] = (v[0] << 5) | v[1]
	b[1] = (v[2] << 3) | (v[3] >> 2)
	b[2] = (v[3] << 6) | (v[4] << 1) | (v[5] >> 4)
	b[3] = (v[5] << 4) | (v[6] >> 1)
	b[4] = (v[6] << 7) | (v[7] << 2) | (v[8] >> 3)
	b[5] = (v[8] << 5) | v[9]

	decodeBlock40(b[6:11], v[10:18])
	decodeBlock40(b[11:16], v[18:26])
	return b, nil
}

func decodeBlock40(dst, v []byte) {
	dst[0] = (v[0] << 3) | (v[1] >> 2)
	dst[1] = (v[1] << 6) | (v[2] << 1) | (v[3] >> 4)
	dst[2] = (v[3] << 4) | (v[4] >> 1)
	dst[3] = (v[4] << 7) | (v[5] << 2) | (v[6] >> 3)
	dst[4] = (v[6] << 5) | v[7]
}

// ParseUUID parses a UUID in standard hyphenated, compact 32-hex, urn:uuid:,
// or braced {…} form. It returns the 16 bytes and the detected format name.
func ParseUUID(input string) (Bytes, string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return Bytes{}, "", ErrEmpty
	}

	format := "Standard UUID"
	raw := s
	switch {
	case len(s) >= 9 && strings.EqualFold(s[:9], "urn:uuid:"):
		format = "URN"
		raw = s[9:]
		if len(raw) != 36 {
			return Bytes{}, "", fmt.Errorf("%w: URN must contain a 36-character hyphenated UUID", ErrInvalidUUID)
		}
	case strings.HasPrefix(s, "{") || strings.HasSuffix(s, "}"):
		if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
			return Bytes{}, "", fmt.Errorf("%w: unmatched braces", ErrInvalidUUID)
		}
		format = "Braced GUID"
		raw = s[1 : len(s)-1]
		if len(raw) != 36 {
			return Bytes{}, "", fmt.Errorf("%w: braced UUID must contain a 36-character hyphenated UUID", ErrInvalidUUID)
		}
	case len(s) == 32:
		format = "Compact hex"
		var b Bytes
		if _, err := hex.Decode(b[:], []byte(raw)); err != nil {
			return Bytes{}, "", fmt.Errorf("%w: compact UUID must contain 32 hexadecimal characters", ErrInvalidUUID)
		}
		return b, format, nil
	case len(s) != 36:
		return Bytes{}, "", fmt.Errorf("%w: expected 36-character hyphenated UUID, 32-character hex, URN or braced GUID", ErrInvalidUUID)
	}

	if raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return Bytes{}, "", fmt.Errorf("%w: hyphens must be at positions 9, 14, 19 and 24 (8-4-4-4-12)", ErrInvalidUUID)
	}
	var stripped [32]byte
	copy(stripped[0:8], raw[0:8])
	copy(stripped[8:12], raw[9:13])
	copy(stripped[12:16], raw[14:18])
	copy(stripped[16:20], raw[19:23])
	copy(stripped[20:32], raw[24:36])

	var b Bytes
	if _, err := hex.Decode(b[:], stripped[:]); err != nil {
		return Bytes{}, "", fmt.Errorf("%w: contains non-hexadecimal characters", ErrInvalidUUID)
	}
	return b, format, nil
}

// Parse auto-detects and parses either a UUID (any supported textual form) or
// a 26-character Crockford Base32 ULID.
func Parse(input string) (b Bytes, kind, format string, err error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return Bytes{}, "", "", ErrEmpty
	}
	if len(s) == 26 {
		b, err := ParseULID(s)
		if err != nil {
			return Bytes{}, "", "", err
		}
		return b, InputKindULID, "ULID", nil
	}
	b, format, err = ParseUUID(s)
	if err != nil {
		return Bytes{}, "", "", fmt.Errorf("not a valid UUID or 26-character ULID: %w", err)
	}
	return b, InputKindUUID, format, nil
}

// UUIDToULID converts any valid UUID string into its lossless 26-character
// 128-bit ULID representation.
func UUIDToULID(input string) (string, error) {
	b, _, err := ParseUUID(input)
	if err != nil {
		return "", err
	}
	return FormatULID(b), nil
}

// ULIDToUUID converts any valid 26-character ULID into its lossless canonical
// lowercase hyphenated UUID representation.
func ULIDToUUID(input string) (string, error) {
	b, err := ParseULID(input)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

// GenerateV4 creates a random RFC 9562 UUID v4 using r (or crypto/rand.Reader
// when r is nil).
func GenerateV4(r io.Reader) (Bytes, error) {
	if r == nil {
		r = rand.Reader
	}
	var b Bytes
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return Bytes{}, fmt.Errorf("reading random bytes: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return b, nil
}

// GenerateV5 creates a deterministic RFC 9562 UUID v5 from namespace and name
// using SHA-1.
func GenerateV5(namespace Bytes, name string) Bytes {
	h := sha1.New() //nolint:gosec // RFC 9562 section 5.5 mandates SHA-1 for UUID v5.
	_, _ = h.Write(namespace[:])
	_, _ = io.WriteString(h, name)
	sum := h.Sum(nil)
	var b Bytes
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return b
}

// GenerateV3 creates a deterministic RFC 9562 UUID v3 from namespace and name
// using MD5.
func GenerateV3(namespace Bytes, name string) Bytes {
	h := md5.New() //nolint:gosec // RFC 9562 section 5.3 mandates MD5 for UUID v3.
	_, _ = h.Write(namespace[:])
	_, _ = io.WriteString(h, name)
	sum := h.Sum(nil)
	var b Bytes
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x30
	b[8] = (b[8] & 0x3f) | 0x80
	return b
}

// Generator produces UUID v4, monotonic RFC 9562 UUID v7 and monotonic ULIDs.
// It is safe for concurrent use.
type Generator struct {
	mu   sync.Mutex
	rand io.Reader
	now  func() time.Time

	v7Init   bool
	v7LastMs int64
	v7Last   Bytes

	ulidInit   bool
	ulidLastMs int64
	ulidLast   Bytes
}

// NewGenerator returns a Generator backed by crypto/rand and time.Now.
func NewGenerator() *Generator {
	return &Generator{
		rand: rand.Reader,
		now:  time.Now,
	}
}

// V4 generates a random RFC 9562 UUID v4.
func (g *Generator) V4() (Bytes, error) {
	g.mu.Lock()
	r := g.rand
	g.mu.Unlock()
	return GenerateV4(r)
}

// V7 generates a monotonic RFC 9562 UUID v7 for the current time.
func (g *Generator) V7() (Bytes, error) {
	now := g.now
	if now == nil {
		now = time.Now
	}
	return g.V7At(now().UnixMilli())
}

// V7At generates a monotonic RFC 9562 UUID v7 at unixMs milliseconds since the
// Unix epoch. Calls within the same millisecond (or if the clock moves back)
// strictly increment the 74-bit random field so outputs remain lexicographically
// increasing.
func (g *Generator) V7At(unixMs int64) (Bytes, error) {
	if unixMs < 0 || unixMs > MaxTimestampMs {
		return Bytes{}, ErrTimestamp
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	r := g.rand
	if r == nil {
		r = rand.Reader
	}

	if !g.v7Init || unixMs > g.v7LastMs {
		var b Bytes
		if _, err := io.ReadFull(r, b[6:]); err != nil {
			return Bytes{}, fmt.Errorf("reading random bytes: %w", err)
		}
		putUint48(b[0:6], uint64(unixMs))
		b[6] = (b[6] & 0x0f) | 0x70
		b[8] = (b[8] & 0x3f) | 0x80
		g.v7Init = true
		g.v7LastMs = unixMs
		g.v7Last = b
		return b, nil
	}

	b := g.v7Last
	if !incUUIDv7Random(&b) {
		if g.v7LastMs >= MaxTimestampMs {
			return Bytes{}, ErrOverflow
		}
		g.v7LastMs++
		putUint48(b[0:6], uint64(g.v7LastMs))
		b[6] = 0x70
		b[7] = 0x00
		b[8] = 0x80
		for i := 9; i < 16; i++ {
			b[i] = 0
		}
	}
	g.v7Last = b
	return b, nil
}

// incUUIDv7Random adds 1 to the 74-bit (rand_a || rand_b) portion of a UUID v7
// in place while keeping the version nibble (0x7) and variant bits (10) intact.
// It reports false if the 74-bit value wrapped around.
func incUUIDv7Random(b *Bytes) bool {
	for i := 15; i >= 9; i-- {
		b[i]++
		if b[i] != 0 {
			return true
		}
	}
	low6 := (b[8] & 0x3f) + 1
	if low6 < 0x40 {
		b[8] = 0x80 | low6
		return true
	}
	b[8] = 0x80
	b[7]++
	if b[7] != 0 {
		return true
	}
	low4 := (b[6] & 0x0f) + 1
	if low4 < 0x10 {
		b[6] = 0x70 | low4
		return true
	}
	b[6] = 0x70
	return false
}

// ULID generates a monotonic ULID for the current time.
func (g *Generator) ULID() (Bytes, error) {
	now := g.now
	if now == nil {
		now = time.Now
	}
	return g.ULIDAt(now().UnixMilli())
}

// ULIDAt generates a monotonic ULID at unixMs milliseconds since the Unix
// epoch. Calls within the same millisecond (or if the clock moves back)
// strictly increment the 80-bit random field.
func (g *Generator) ULIDAt(unixMs int64) (Bytes, error) {
	if unixMs < 0 || unixMs > MaxTimestampMs {
		return Bytes{}, ErrTimestamp
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	r := g.rand
	if r == nil {
		r = rand.Reader
	}

	if !g.ulidInit || unixMs > g.ulidLastMs {
		var b Bytes
		if _, err := io.ReadFull(r, b[6:]); err != nil {
			return Bytes{}, fmt.Errorf("reading random bytes: %w", err)
		}
		putUint48(b[0:6], uint64(unixMs))
		g.ulidInit = true
		g.ulidLastMs = unixMs
		g.ulidLast = b
		return b, nil
	}

	b := g.ulidLast
	carried := true
	for i := 15; i >= 6; i-- {
		b[i]++
		if b[i] != 0 {
			carried = false
			break
		}
	}
	if carried {
		if g.ulidLastMs >= MaxTimestampMs {
			return Bytes{}, ErrOverflow
		}
		g.ulidLastMs++
		putUint48(b[0:6], uint64(g.ulidLastMs))
	}
	g.ulidLast = b
	return b, nil
}

func putUint48(dst []byte, v uint64) {
	dst[0] = byte(v >> 40)
	dst[1] = byte(v >> 32)
	dst[2] = byte(v >> 24)
	dst[3] = byte(v >> 16)
	dst[4] = byte(v >> 8)
	dst[5] = byte(v)
}

func getUint48(src []byte) uint64 {
	return uint64(src[0])<<40 |
		uint64(src[1])<<32 |
		uint64(src[2])<<24 |
		uint64(src[3])<<16 |
		uint64(src[4])<<8 |
		uint64(src[5])
}

// Inspect parses input (UUID or ULID) and returns its full metadata, timestamp
// extraction, lossless canonical conversions and 16-byte layout breakdown.
func Inspect(input string) (Info, error) {
	b, inputKind, inputFormat, err := Parse(input)
	if err != nil {
		return Info{}, err
	}

	standard := b.String()
	info := Info{
		Bytes:       b,
		InputKind:   inputKind,
		InputFormat: inputFormat,
		Version:     -1,
		Standard:    standard,
		Compact:     encodeCompactHex(b, false),
		URN:         "urn:uuid:" + standard,
		Braces:      "{" + standard + "}",
		ULID:        FormatULID(b),
	}

	switch {
	case inputKind == InputKindULID:
		info.Type = "ULID"
		info.Summary = "Crockford Base32 · 48-bit Unix ms timestamp + 80-bit random"
		info.Variant = "ULID (Crockford Base32)"
		info.HasTimestamp = true
		info.TimestampMs = int64(getUint48(b[0:6]))
		info.TimestampUTC = formatUTC(info.TimestampMs)
		info.Layout = buildLayout(b, InputKindULID, -1)
	case b == Nil:
		info.Type = "Nil UUID"
		info.Summary = "All-zero sentinel UUID (RFC 9562)"
		info.Version = 0
		info.Variant = "Nil (all zeros)"
		info.Layout = buildLayout(b, InputKindUUID, 0)
	case b == Max:
		info.Type = "Max UUID"
		info.Summary = "All-one sentinel UUID (RFC 9562)"
		info.Version = 15
		info.Variant = "Max (all ones)"
		info.Layout = buildLayout(b, InputKindUUID, 15)
	default:
		info.Variant = classifyVariant(b[8])
		ver := int(b[6] >> 4)
		info.Version = ver
		if info.Variant == "RFC 9562 / RFC 4122" && ver >= 1 && ver <= 8 {
			info.Type = fmt.Sprintf("UUID v%d", ver)
			info.Summary = versionSummary(ver)
			switch ver {
			case 1:
				info.HasTimestamp = true
				info.TimestampMs = extractV1TimestampMs(b)
				info.TimestampUTC = formatUTC(info.TimestampMs)
				info.HasClockSeq = true
				info.ClockSeq = uint16(b[8]&0x3f)<<8 | uint16(b[9])
				info.Node = formatNode(b[10:16])
			case 6:
				info.HasTimestamp = true
				info.TimestampMs = extractV6TimestampMs(b)
				info.TimestampUTC = formatUTC(info.TimestampMs)
				info.HasClockSeq = true
				info.ClockSeq = uint16(b[8]&0x3f)<<8 | uint16(b[9])
				info.Node = formatNode(b[10:16])
			case 7:
				info.HasTimestamp = true
				info.TimestampMs = int64(getUint48(b[0:6]))
				info.TimestampUTC = formatUTC(info.TimestampMs)
			}
			info.Layout = buildLayout(b, InputKindUUID, ver)
		} else {
			info.Type = "UUID (non-standard)"
			info.Summary = "Non-RFC 9562 variant or reserved version nibble"
			info.Layout = buildLayout(b, InputKindUUID, -1)
		}
	}

	return info, nil
}

func classifyVariant(octet8 byte) string {
	switch {
	case octet8&0x80 == 0x00:
		return "NCS (backward compatibility)"
	case octet8&0xC0 == 0x80:
		return "RFC 9562 / RFC 4122"
	case octet8&0xE0 == 0xC0:
		return "Microsoft (COM / DCOM)"
	default:
		return "Reserved (future)"
	}
}

func versionSummary(ver int) string {
	switch ver {
	case 1:
		return "Gregorian time-based (100-ns ticks since 1582)"
	case 2:
		return "DCE Security"
	case 3:
		return "MD5 name-based (deterministic)"
	case 4:
		return "Random (122 bits of entropy)"
	case 5:
		return "SHA-1 name-based (deterministic)"
	case 6:
		return "Reordered Gregorian time-based (RFC 9562)"
	case 7:
		return "Unix epoch time-ordered (RFC 9562)"
	case 8:
		return "Custom / vendor-specific (RFC 9562)"
	default:
		return "Non-standard UUID"
	}
}

func extractV1TimestampMs(b Bytes) int64 {
	timeLow := uint64(binary.BigEndian.Uint32(b[0:4]))
	timeMid := uint64(binary.BigEndian.Uint16(b[4:6]))
	timeHigh := uint64(b[6]&0x0f)<<8 | uint64(b[7])
	ts100ns := (timeHigh << 48) | (timeMid << 32) | timeLow
	return gregorian100nsToUnixMs(ts100ns)
}

func extractV6TimestampMs(b Bytes) int64 {
	timeHigh := uint64(binary.BigEndian.Uint32(b[0:4]))
	timeMid := uint64(binary.BigEndian.Uint16(b[4:6]))
	timeLow := uint64(b[6]&0x0f)<<8 | uint64(b[7])
	ts100ns := (timeHigh << 28) | (timeMid << 12) | timeLow
	return gregorian100nsToUnixMs(ts100ns)
}

func gregorian100nsToUnixMs(ts100ns uint64) int64 {
	diff := int64(ts100ns) - gregorianOffset100ns
	// Floor division by 10_000 (100-ns intervals per millisecond) so pre-1970
	// timestamps match JS Math.floor / BigInt floor division identically.
	q := diff / 10000
	r := diff % 10000
	if r < 0 {
		q--
	}
	return q
}

func formatUTC(unixMs int64) string {
	t := time.UnixMilli(unixMs).UTC()
	year := t.Year()
	if year >= 10000 {
		return fmt.Sprintf("+%06d-%02d-%02dT%02d:%02d:%02d.%03dZ",
			year, t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/1_000_000)
	}
	return fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d.%03dZ",
		year, t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond()/1_000_000)
}

func formatNode(node []byte) string {
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x",
		node[0], node[1], node[2], node[3], node[4], node[5])
}

func buildLayout(b Bytes, inputKind string, ver int) [16]ByteField {
	var out [16]ByteField
	for i := range 16 {
		role, label := byteRole(inputKind, ver, i)
		out[i] = ByteField{
			Index: i,
			Hex:   fmt.Sprintf("%02X", b[i]),
			Role:  role,
			Label: label,
		}
	}
	return out
}

func byteRole(inputKind string, ver, idx int) (string, string) {
	if inputKind == InputKindULID {
		if idx < 6 {
			return RoleTimestamp, "Timestamp (48-bit Unix ms)"
		}
		return RoleRandom, "Randomness (80-bit CSPRNG)"
	}
	if ver == 0 || ver == 15 {
		return RoleFixed, "Sentinel bits"
	}
	switch ver {
	case 7:
		switch {
		case idx < 6:
			return RoleTimestamp, "Timestamp (48-bit Unix ms)"
		case idx == 6:
			return RoleMeta, "Version (7) + rand_a"
		case idx == 7:
			return RoleRandom, "rand_a"
		case idx == 8:
			return RoleMeta, "Variant (10) + rand_b"
		default:
			return RoleRandom, "rand_b"
		}
	case 1, 6:
		switch {
		case idx < 6:
			return RoleTimestamp, "Gregorian timestamp"
		case idx == 6:
			return RoleMeta, fmt.Sprintf("Version (%d) + timestamp", ver)
		case idx == 7:
			return RoleTimestamp, "Gregorian timestamp"
		case idx == 8:
			return RoleMeta, "Variant (10) + clock_seq"
		case idx == 9:
			return RoleMeta, "clock_seq"
		default:
			return RoleRandom, "Node ID (48-bit)"
		}
	case 3, 5:
		switch idx {
		case 6:
			return RoleMeta, fmt.Sprintf("Version (%d) + hash", ver)
		case 8:
			return RoleMeta, "Variant (10) + hash"
		default:
			return RoleRandom, "Hash bits"
		}
	case 4:
		switch idx {
		case 6:
			return RoleMeta, "Version (4) + random"
		case 8:
			return RoleMeta, "Variant (10) + random"
		default:
			return RoleRandom, "Random bits"
		}
	default:
		switch idx {
		case 6:
			return RoleMeta, "Version nibble"
		case 8:
			return RoleMeta, "Variant bits"
		default:
			return RoleRandom, "Payload bits"
		}
	}
}

// FormatBatch serializes generated identifiers for Copy All or file export.
func FormatBatch(items []string, format string) (string, error) {
	if format == "" {
		format = ExportNewline
	}
	switch format {
	case ExportNewline:
		return strings.Join(items, "\n"), nil
	case ExportJSON:
		if len(items) == 0 {
			return "[]", nil
		}
		data, err := json.MarshalIndent(items, "", "  ")
		if err != nil {
			return "", err
		}
		return string(data), nil
	case ExportCSV:
		var b strings.Builder
		b.WriteString("id")
		for _, item := range items {
			b.WriteByte('\n')
			if strings.ContainsAny(item, ",\"\r\n") {
				b.WriteByte('"')
				b.WriteString(strings.ReplaceAll(item, "\"", "\"\""))
				b.WriteByte('"')
			} else {
				b.WriteString(item)
			}
		}
		return b.String(), nil
	default:
		return "", fmt.Errorf("unknown export format %q", format)
	}
}
