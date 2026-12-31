// Package archive inspects, extracts and creates archives entirely in memory.
//
// It reads ZIP, TAR, gzip and bzip2 (alone or wrapping a TAR) and writes ZIP,
// TAR, TAR+gzip and gzip. Every read path is bounded by Limits so that a
// hostile archive cannot exhaust memory or CPU, and every entry name is
// validated against directory traversal before it is returned.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package archive

import (
	"archive/tar"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"
)

// Format identifies a supported archive or compression format.
type Format string

const (
	FormatUnknown Format = "unknown"
	FormatZIP     Format = "zip"
	FormatTAR     Format = "tar"
	FormatTarGz   Format = "tar.gz"
	FormatTarBz2  Format = "tar.bz2"
	FormatGzip    Format = "gz"
	FormatBzip2   Format = "bz2"
)

// Default limits applied when a Limits field is zero or negative.
const (
	// DefaultMaxFiles caps the number of entries read from an archive.
	DefaultMaxFiles = 10_000
	// DefaultMaxFileSize caps the size of a single extracted file.
	DefaultMaxFileSize int64 = 128 << 20 // 128 MiB
	// DefaultMaxTotalSize caps the combined size of all extracted files.
	DefaultMaxTotalSize int64 = 256 << 20 // 256 MiB
	// DefaultMaxInflatedBytes caps how much a gzip or bzip2 stream may
	// decompress to, counting bytes that are skipped rather than kept.
	DefaultMaxInflatedBytes int64 = 512 << 20 // 512 MiB
)

var (
	// ErrUnsupportedFormat is returned for input that is not a supported archive.
	ErrUnsupportedFormat = errors.New("unsupported archive format")
	// ErrZipSlip is returned for an entry whose path escapes the archive root.
	ErrZipSlip = errors.New("unsafe archive path (zip-slip blocked)")
	// ErrSizeLimitExceeded is returned when a size limit in Limits is exceeded.
	ErrSizeLimitExceeded = errors.New("archive size limit exceeded")
	// ErrFileLimitExceeded is returned when an archive holds more entries than Limits.MaxFiles.
	ErrFileLimitExceeded = errors.New("archive file count limit exceeded")
	// ErrEncrypted is returned when extraction meets a password-protected entry.
	ErrEncrypted = errors.New("encrypted archive entries are not supported")
)

// Limits bounds the work done by List and Extract. A zero or negative field
// selects the matching default, so the zero Limits is safe to use.
type Limits struct {
	// MaxFiles is the largest number of entries that will be read. Every
	// entry counts, including ones that are skipped. List stops and reports
	// Truncated when it is reached; Extract fails with ErrFileLimitExceeded.
	MaxFiles int
	// MaxFileSize is the largest size of a single extracted file.
	MaxFileSize int64
	// MaxTotalSize is the largest combined size of all extracted files.
	MaxTotalSize int64
	// MaxInflatedBytes is the most a gzip or bzip2 stream may decompress to
	// in total, which also bounds the cost of entries that are only skipped.
	MaxInflatedBytes int64
}

// DefaultLimits returns the limits used when a Limits value is left zero.
func DefaultLimits() Limits {
	return Limits{}.normalized()
}

func (l Limits) normalized() Limits {
	if l.MaxFiles <= 0 {
		l.MaxFiles = DefaultMaxFiles
	}
	if l.MaxFileSize <= 0 {
		l.MaxFileSize = DefaultMaxFileSize
	}
	if l.MaxTotalSize <= 0 {
		l.MaxTotalSize = DefaultMaxTotalSize
	}
	if l.MaxInflatedBytes <= 0 {
		l.MaxInflatedBytes = DefaultMaxInflatedBytes
	}
	return l
}

// Source is an archive held in memory.
type Source struct {
	// Name is the archive's own file name. It helps detect the format and
	// names the output of gzip and bzip2 streams, which carry no file name.
	Name string
	// Data is the complete archive.
	Data []byte
	// Format overrides detection when set to anything but the zero value or
	// FormatUnknown.
	Format Format
}

func (s Source) format() Format {
	if s.Format != "" && s.Format != FormatUnknown {
		return s.Format
	}
	return DetectFormat(s.Name, s.Data)
}

// Entry describes one file or directory inside an archive.
type Entry struct {
	// Name is the entry path, cleaned for display.
	Name string `json:"name"`
	// Size is the uncompressed size in bytes as declared by the archive.
	Size int64 `json:"size"`
	// CompressedSize is the stored size in bytes.
	CompressedSize int64 `json:"compressedSize"`
	IsDir          bool  `json:"isDir"`
	// ModTime is the modification time in RFC 3339 UTC, or empty.
	ModTime string `json:"modTime,omitempty"`
	// Encrypted reports a password-protected entry, which cannot be extracted.
	Encrypted bool `json:"encrypted,omitempty"`
}

// SkippedEntry records an entry that was deliberately not returned, such as a
// symbolic link, together with the reason.
type SkippedEntry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ListResult is the outcome of List.
type ListResult struct {
	Format  Format         `json:"format"`
	Entries []Entry        `json:"entries"`
	Skipped []SkippedEntry `json:"skipped,omitempty"`
	// Truncated reports that the archive holds more entries than
	// Limits.MaxFiles and that the listing was cut short.
	Truncated bool `json:"truncated"`
	// Encrypted reports that at least one entry is password-protected.
	Encrypted bool `json:"encrypted"`
}

// InputFile is a file supplied to Create.
type InputFile struct {
	Name string
	Data []byte
}

// ExtractedFile is a file or directory returned by Extract.
type ExtractedFile struct {
	// Name is the validated entry path, relative and slash-separated.
	Name  string
	Data  []byte
	IsDir bool
}

// ExtractResult is the outcome of Extract.
type ExtractResult struct {
	Format  Format
	Files   []ExtractedFile
	Skipped []SkippedEntry
}

// Reasons recorded in SkippedEntry.Reason.
const (
	reasonSymlink   = "symbolic link"
	reasonHardLink  = "hard link"
	reasonDevice    = "device node"
	reasonFIFO      = "named pipe"
	reasonSpecial   = "unsupported entry type"
	reasonDuplicate = "duplicate path"
	reasonUnsafe    = "unsafe path"
)

// DetectFormat inspects magic bytes and then the file name to determine the
// archive format.
func DetectFormat(filename string, data []byte) Format {
	lower := strings.ToLower(strings.TrimSpace(filename))

	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' &&
		((data[2] == 0x03 && data[3] == 0x04) || (data[2] == 0x05 && data[3] == 0x06) || (data[2] == 0x07 && data[3] == 0x08)) {
		return FormatZIP
	}

	if len(data) >= 2 && data[0] == 0x1F && data[1] == 0x8B {
		if hasAnySuffix(lower, ".tar.gz", ".tgz") {
			return FormatTarGz
		}
		if gr, err := gzip.NewReader(bytes.NewReader(data)); err == nil && streamLooksLikeTar(gr) {
			return FormatTarGz
		}
		return FormatGzip
	}

	if isBzip2(data) {
		if hasAnySuffix(lower, ".tar.bz2", ".tbz2", ".tbz", ".tb2") {
			return FormatTarBz2
		}
		if streamLooksLikeTar(bzip2.NewReader(bytes.NewReader(data))) {
			return FormatTarBz2
		}
		return FormatBzip2
	}

	if looksLikeTar(data) {
		return FormatTAR
	}

	switch {
	case strings.HasSuffix(lower, ".zip"):
		return FormatZIP
	case hasAnySuffix(lower, ".tar.gz", ".tgz"):
		return FormatTarGz
	case hasAnySuffix(lower, ".tar.bz2", ".tbz2", ".tbz", ".tb2"):
		return FormatTarBz2
	case strings.HasSuffix(lower, ".tar"):
		return FormatTAR
	case strings.HasSuffix(lower, ".gz"):
		return FormatGzip
	case hasAnySuffix(lower, ".bz2", ".bz"):
		return FormatBzip2
	default:
		return FormatUnknown
	}
}

func hasAnySuffix(s string, suffixes ...string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}
	return false
}

// isBzip2 matches the "BZh" signature followed by a block size digit.
func isBzip2(data []byte) bool {
	return len(data) >= 4 && data[0] == 'B' && data[1] == 'Z' && data[2] == 'h' && data[3] >= '1' && data[3] <= '9'
}

const ustarMagic = "ustar"

func looksLikeTar(data []byte) bool {
	if len(data) < 512 {
		return false
	}
	// POSIX ustar magic at offset 257.
	if string(data[257:262]) == ustarMagic {
		return true
	}
	// Fallback for pre-POSIX archives: the header checksum must validate.
	hdr, err := tar.NewReader(bytes.NewReader(data[:min(len(data), 4096)])).Next()
	return (err == nil || errors.Is(err, tar.ErrInsecurePath)) && hdr != nil && hdr.Name != ""
}

// streamLooksLikeTar reads one tar header block from a decompressor. It never
// reads more than 512 bytes of output, so it is safe on hostile input.
func streamLooksLikeTar(r io.Reader) bool {
	var hdr [512]byte
	n, err := io.ReadFull(r, hdr[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	return n >= 262 && string(hdr[257:262]) == ustarMagic
}

// SanitizePath validates an archive entry path against directory traversal
// (zip-slip) and returns it in cleaned, relative, slash-separated form.
func SanitizePath(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("%w: empty path", ErrZipSlip)
	}
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("%w: null byte in %q", ErrZipSlip, raw)
	}
	normalized := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return "", fmt.Errorf("%w: absolute path %q", ErrZipSlip, raw)
	}
	// Reject Windows drive prefixes like "C:/..." or "C:...".
	if len(normalized) >= 2 && normalized[1] == ':' &&
		((normalized[0] >= 'a' && normalized[0] <= 'z') || (normalized[0] >= 'A' && normalized[0] <= 'Z')) {
		return "", fmt.Errorf("%w: drive path %q", ErrZipSlip, raw)
	}
	// Reject any explicit ".." segment before cleaning.
	for seg := range strings.SplitSeq(normalized, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: parent traversal in %q", ErrZipSlip, raw)
		}
	}

	cleaned := path.Clean(normalized)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("%w: invalid path %q", ErrZipSlip, raw)
	}
	return cleaned, nil
}

// DisplayName makes an entry name safe to show and to use as a download name.
// Invalid UTF-8, control characters (including CR and LF) and the Unicode
// bidirectional controls that can disguise a file extension, such as U+202E,
// are each replaced by an underscore.
func DisplayName(name string) string {
	return strings.Map(func(r rune) rune {
		if isUnsafeDisplayRune(r) {
			return '_'
		}
		return r
	}, strings.ToValidUTF8(name, "_"))
}

func isUnsafeDisplayRune(r rune) bool {
	switch {
	case r < 0x20, r == 0x7F, r >= 0x80 && r <= 0x9F: // C0, DEL, C1
		return true
	case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069: // embeddings, overrides, isolates
		return true
	case r == 0x200E, r == 0x200F, r == 0x061C: // directional marks
		return true
	case r == 0x2028, r == 0x2029, r == 0xFEFF, r == 0xFFFD: // separators, BOM, replacement
		return true
	}
	return false
}

// safeName validates raw against traversal and returns its display form.
func safeName(raw string) (string, error) {
	cleaned, err := SanitizePath(raw)
	if err != nil {
		return "", err
	}
	return DisplayName(cleaned), nil
}

// singleStreamName names the payload of a gzip or bzip2 stream: the name
// embedded in the stream if any, else the archive name without its
// compression suffix, else a generic fallback.
func singleStreamName(embedded, archiveName string, suffixes ...string) string {
	const fallback = "decompressed"
	for _, candidate := range []string{embedded, trimSuffixFold(baseName(archiveName), suffixes...)} {
		if candidate == "" {
			continue
		}
		if name, err := safeName(baseName(candidate)); err == nil && name != "" {
			return name
		}
	}
	return fallback
}

func baseName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	return name
}

// trimSuffixFold removes the first matching suffix, ignoring ASCII case. It
// returns "" when no suffix matches or nothing would be left.
func trimSuffixFold(name string, suffixes ...string) string {
	lower := strings.ToLower(name)
	for _, suffix := range suffixes {
		if strings.HasSuffix(lower, suffix) && len(name) > len(suffix) {
			return name[:len(name)-len(suffix)]
		}
	}
	return ""
}

// inflateLimiter caps how many bytes may be read from a decompressor. It lets
// one byte more than the cap through so that exceeded can tell "ended exactly
// at the cap" from "would have produced more".
type inflateLimiter struct {
	lr io.LimitedReader
}

func newInflateLimiter(r io.Reader, maxBytes int64) *inflateLimiter {
	n := maxBytes
	if n < math.MaxInt64 {
		n++
	}
	return &inflateLimiter{lr: io.LimitedReader{R: r, N: n}}
}

func (l *inflateLimiter) Read(p []byte) (int, error) {
	return l.lr.Read(p)
}

func (l *inflateLimiter) exceeded() bool {
	return l.lr.N <= 0
}
