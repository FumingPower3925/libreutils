// Package archive inspects, extracts and creates archives from memory or
// streaming io.ReaderAt sources.
//
// It reads ZIP, 7z, RAR (v4 and v5), TAR, gzip, bzip2, xz, zstd, lz4 and
// brotli (including compressed tarballs) and writes ZIP, TAR, TAR.GZ,
// TAR.ZST, TAR.XZ, TAR.BZ2, GZ, ZST, XZ and BZ2. Every read path is bounded
// by Limits so that a hostile archive cannot exhaust memory or CPU, and every
// entry name is validated against directory traversal before it is returned.
//
// The package is pure Go with no syscall/js.
package archive

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	"github.com/pierrec/lz4/v4"
	"github.com/ulikunitz/xz"
)

// Format identifies a supported archive or compression format.
type Format string

const (
	FormatUnknown Format = "unknown"
	FormatZIP     Format = "zip"
	Format7z      Format = "7z"
	FormatRAR     Format = "rar"
	FormatTAR     Format = "tar"
	FormatTarGz   Format = "tar.gz"
	FormatTarBz2  Format = "tar.bz2"
	FormatTarXz   Format = "tar.xz"
	FormatTarZst  Format = "tar.zst"
	FormatTarLz4  Format = "tar.lz4"
	FormatGzip    Format = "gz"
	FormatBzip2   Format = "bz2"
	FormatXz      Format = "xz"
	FormatZstd    Format = "zst"
	FormatLz4     Format = "lz4"
	FormatBrotli  Format = "br"
)

// Default limits applied when a Limits field is zero or negative.
const (
	// DefaultMaxFiles caps the number of entries read from an archive.
	DefaultMaxFiles = 10_000
	// DefaultMaxFileSize caps the size of a single extracted file.
	DefaultMaxFileSize int64 = 128 << 20 // 128 MiB
	// DefaultMaxTotalSize caps the combined size of all extracted files.
	DefaultMaxTotalSize int64 = 256 << 20 // 256 MiB
	// DefaultMaxInflatedBytes caps how much a compressed stream may
	// decompress to, counting bytes that are skipped rather than kept.
	DefaultMaxInflatedBytes int64 = 512 << 20 // 512 MiB

	// streamBufSize is the chunk size used when reading sequential formats
	// from an io.ReaderAt source.
	streamBufSize = 256 << 10 // 256 KiB

	// detectHeaderBytes is the prefix read from an io.ReaderAt during format
	// detection.
	detectHeaderBytes = 64 << 10 // 64 KiB

	// maxCodecWindow caps decoder window/dictionary memory for streaming
	// formats (zstd, rar) so malformed headers cannot exhaust WebAssembly RAM.
	maxCodecWindow = 128 << 20 // 128 MiB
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
	// ErrEncrypted is returned when reading or extraction meets a password-protected archive or entry without a password.
	ErrEncrypted = errors.New("encrypted archive requires a password")
	// ErrPasswordRequired is returned when reading or extraction meets a password-protected archive or entry without a password.
	ErrPasswordRequired = errors.New("password required to open encrypted archive")
	// ErrWrongPassword is returned when the supplied password fails to decrypt an archive or entry.
	ErrWrongPassword = errors.New("wrong password")
	// ErrEntryNotFound is returned by ExtractOne when the requested path is not in the archive.
	ErrEntryNotFound = errors.New("archive entry not found")
)

type passwordRequiredError struct {
	detail string
}

func (e passwordRequiredError) Error() string {
	if e.detail == "" {
		return ErrPasswordRequired.Error()
	}
	return ErrPasswordRequired.Error() + ": " + e.detail
}

func (e passwordRequiredError) Unwrap() []error {
	return []error{ErrPasswordRequired, ErrEncrypted}
}

func errPasswordRequired(detail string) error {
	return passwordRequiredError{detail: detail}
}

// CompressionLevel controls the speed-versus-size trade-off when creating archives.
type CompressionLevel string

const (
	// LevelStore disables compression (ZIP and TAR only).
	LevelStore CompressionLevel = "store"
	// LevelFast prioritizes speed over output size.
	LevelFast CompressionLevel = "fast"
	// LevelDefault selects a balanced speed-versus-size level.
	LevelDefault CompressionLevel = "default"
	// LevelBetter selects higher compression where supported (e.g. Zstandard).
	LevelBetter CompressionLevel = "better"
	// LevelBest prioritizes smallest output size.
	LevelBest CompressionLevel = "best"
)

// CreateOptions configures how CreateWithOptions and CreateToWithOptions pack
// an archive. The zero value uses LevelDefault and no password.
type CreateOptions struct {
	// Level selects the compression level. Empty defaults to LevelDefault.
	Level CompressionLevel
	// Password encrypts ZIP entries using WinZip AES-256 when non-empty.
	// Formats other than ZIP reject a non-empty password.
	Password string
}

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
	// MaxInflatedBytes is the most a compressed stream may decompress to in
	// total, which also bounds the cost of entries that are only skipped.
	MaxInflatedBytes int64
}

// DefaultLimits returns the limits used when a Limits value is left zero.
func DefaultLimits() Limits {
	return Limits{}.normalized()
}

// StreamingLimits returns generous limits suited to browser File.slice()
// streaming of large archives while still capping decompression bombs.
func StreamingLimits(archiveSize int64) Limits {
	// Allow up to 200x expansion of the compressed archive (with a 1 GiB
	// floor and 16 GiB ceiling) so legitimate multi-GB archives work while
	// tiny decompression bombs still fail cleanly.
	const (
		minInflate int64 = 1 << 30
		maxInflate int64 = 16 << 30
	)
	inflated := minInflate
	if archiveSize > 0 {
		if archiveSize > maxInflate/200 {
			inflated = maxInflate
		} else if expanded := archiveSize * 200; expanded > inflated {
			inflated = expanded
		}
	}
	return Limits{
		MaxFiles:         500_000,
		MaxFileSize:      4 << 30,
		MaxTotalSize:     16 << 30,
		MaxInflatedBytes: inflated,
	}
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

// Source is an archive held either in memory (Data) or behind a random-access
// reader (Reader + Size). When Reader is non-nil it takes precedence over Data.
type Source struct {
	// Name is the archive's own file name. It helps detect the format and
	// names the output of single-file compressed streams, which carry no name.
	Name string
	// Data holds the complete archive when reading from memory.
	Data []byte
	// Reader provides random-access reads when streaming from disk or File.slice().
	Reader io.ReaderAt
	// Size is the total byte length of Reader.
	Size int64
	// Format overrides detection when set to anything but the zero value or
	// FormatUnknown.
	Format Format
	// Password decrypts password-protected ZIP, 7z and RAR archives when set.
	Password string
}

func (s Source) readerAt() (io.ReaderAt, int64) {
	if s.Reader != nil {
		return s.Reader, max(s.Size, 0)
	}
	return bytes.NewReader(s.Data), int64(len(s.Data))
}

func (s Source) streamReader() io.Reader {
	if s.Reader != nil {
		return bufio.NewReaderSize(io.NewSectionReader(s.Reader, 0, max(s.Size, 0)), streamBufSize)
	}
	return bytes.NewReader(s.Data)
}

func (s Source) totalSize() int64 {
	if s.Reader != nil {
		return max(s.Size, 0)
	}
	return int64(len(s.Data))
}

func (s Source) format() Format {
	if s.Format != "" && s.Format != FormatUnknown {
		return s.Format
	}
	if s.Reader != nil {
		return DetectFormatFromReader(s.Name, s.Reader, s.Size)
	}
	return DetectFormat(s.Name, s.Data)
}

// Entry describes one file or directory inside an archive.
type Entry struct {
	// Name is the entry path, cleaned for display.
	Name string `json:"name"`
	// Size is the uncompressed size in bytes as declared by the archive.
	Size int64 `json:"size"`
	// CompressedSize is the stored size in bytes (0 when unknown, e.g. solid streams).
	CompressedSize int64 `json:"compressedSize"`
	IsDir          bool  `json:"isDir"`
	// ModTime is the modification time in RFC 3339 UTC, or empty.
	ModTime string `json:"modTime,omitempty"`
	// Encrypted reports a password-protected entry.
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
	// Unlocked reports that a password was supplied and verified for this archive.
	Unlocked bool `json:"unlocked,omitempty"`
}

// InputFile is a file supplied in memory to Create.
type InputFile struct {
	Name string
	Data []byte
}

// InputStream is a file supplied as a streaming reader to CreateTo.
type InputStream struct {
	Name   string
	Size   int64
	Reader io.Reader
}

// ExtractedFile is a file or directory returned by Extract or ExtractOne.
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

// PreviewResult is the outcome of ExtractOneBounded.
type PreviewResult struct {
	Name      string
	Data      []byte
	Size      int64
	Truncated bool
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

// DetectFormatFromReader reads only a small header prefix from r to determine
// the archive format without loading the whole archive into memory.
func DetectFormatFromReader(filename string, r io.ReaderAt, size int64) Format {
	if r == nil || size <= 0 {
		return DetectFormat(filename, nil)
	}
	n := min(size, detectHeaderBytes)
	head := make([]byte, n)
	readN, _ := r.ReadAt(head, 0)
	return DetectFormat(filename, head[:readN])
}

// DetectFormat inspects magic bytes and then the file name to determine the
// archive format.
func DetectFormat(filename string, data []byte) Format {
	lower := strings.ToLower(strings.TrimSpace(filename))

	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' &&
		((data[2] == 0x03 && data[3] == 0x04) || (data[2] == 0x05 && data[3] == 0x06) || (data[2] == 0x07 && data[3] == 0x08)) {
		return FormatZIP
	}

	if is7z(data) {
		return Format7z
	}

	if isRAR(data) {
		return FormatRAR
	}

	if len(data) >= 2 && data[0] == 0x1F && data[1] == 0x8B {
		if hasAnySuffix(lower, ".tar.gz", ".tgz") {
			return FormatTarGz
		}
		if gr, err := gzip.NewReader(bytes.NewReader(data)); err == nil {
			isTar := streamLooksLikeTar(gr)
			_ = gr.Close()
			if isTar {
				return FormatTarGz
			}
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

	if isXZ(data) {
		if hasAnySuffix(lower, ".tar.xz", ".txz") {
			return FormatTarXz
		}
		if xr, err := xz.NewReader(bytes.NewReader(data)); err == nil && streamLooksLikeTar(xr) {
			return FormatTarXz
		}
		return FormatXz
	}

	if isZstd(data) {
		if hasAnySuffix(lower, ".tar.zst", ".tzst", ".tar.zstd") {
			return FormatTarZst
		}
		if zr, err := zstd.NewReader(bytes.NewReader(data), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(maxCodecWindow)); err == nil {
			isTar := streamLooksLikeTar(zr)
			zr.Close()
			if isTar {
				return FormatTarZst
			}
		}
		return FormatZstd
	}

	if isLZ4(data) {
		if hasAnySuffix(lower, ".tar.lz4", ".tlz4") {
			return FormatTarLz4
		}
		if streamLooksLikeTar(lz4.NewReader(bytes.NewReader(data))) {
			return FormatTarLz4
		}
		return FormatLz4
	}

	if looksLikeTar(data) {
		return FormatTAR
	}

	switch {
	case strings.HasSuffix(lower, ".zip"):
		return FormatZIP
	case strings.HasSuffix(lower, ".7z"):
		return Format7z
	case strings.HasSuffix(lower, ".rar"):
		return FormatRAR
	case hasAnySuffix(lower, ".tar.gz", ".tgz"):
		return FormatTarGz
	case hasAnySuffix(lower, ".tar.bz2", ".tbz2", ".tbz", ".tb2"):
		return FormatTarBz2
	case hasAnySuffix(lower, ".tar.xz", ".txz"):
		return FormatTarXz
	case hasAnySuffix(lower, ".tar.zst", ".tzst", ".tar.zstd"):
		return FormatTarZst
	case hasAnySuffix(lower, ".tar.lz4", ".tlz4"):
		return FormatTarLz4
	case strings.HasSuffix(lower, ".tar"):
		return FormatTAR
	case strings.HasSuffix(lower, ".gz"):
		return FormatGzip
	case hasAnySuffix(lower, ".bz2", ".bz"):
		return FormatBzip2
	case strings.HasSuffix(lower, ".xz"):
		return FormatXz
	case hasAnySuffix(lower, ".zst", ".zstd"):
		return FormatZstd
	case strings.HasSuffix(lower, ".lz4"):
		return FormatLz4
	case strings.HasSuffix(lower, ".br"):
		return FormatBrotli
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

// isXZ matches the 6-byte XZ magic header (\xfd7zXZ\x00).
func isXZ(data []byte) bool {
	return len(data) >= 6 &&
		data[0] == 0xFD && data[1] == '7' && data[2] == 'z' && data[3] == 'X' && data[4] == 'Z' && data[5] == 0x00
}

// isZstd matches the 4-byte Zstandard frame magic number (0xFD2FB528 little-endian).
func isZstd(data []byte) bool {
	return len(data) >= 4 && data[0] == 0x28 && data[1] == 0xB5 && data[2] == 0x2F && data[3] == 0xFD
}

// isLZ4 matches the 4-byte LZ4 frame magic number (0x184D2204 little-endian).
func isLZ4(data []byte) bool {
	return len(data) >= 4 && data[0] == 0x04 && data[1] == 0x22 && data[2] == 0x4D && data[3] == 0x18
}

// is7z matches the 6-byte 7-Zip signature (7z\xBC\xAF\x27\x1C).
func is7z(data []byte) bool {
	return len(data) >= 6 &&
		data[0] == '7' && data[1] == 'z' && data[2] == 0xBC && data[3] == 0xAF && data[4] == 0x27 && data[5] == 0x1C
}

// isRAR matches RAR 1.5-4.x (Rar!\x1A\x07\x00) and RAR 5.0+ (Rar!\x1A\x07\x01\x00).
func isRAR(data []byte) bool {
	if len(data) < 7 {
		return false
	}
	if data[0] != 'R' || data[1] != 'a' || data[2] != 'r' || data[3] != '!' || data[4] != 0x1A || data[5] != 0x07 {
		return false
	}
	if data[6] == 0x00 {
		return true
	}
	return len(data) >= 8 && data[6] == 0x01 && data[7] == 0x00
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

// openBrotli returns a brotli decompressor over r.
func openBrotli(r io.Reader) io.Reader {
	return brotli.NewReader(r)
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

// singleStreamName names the payload of a single-file compressed stream: the
// name embedded in the stream if any, else the archive name without its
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
