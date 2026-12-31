package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"strings"
	"time"

	"github.com/bodgit/sevenzip"
	"github.com/klauspost/compress/zstd"
	"github.com/nwaples/rardecode/v2"
	"github.com/pierrec/lz4/v4"
	"github.com/ulikunitz/xz"
)

// List returns the entries of an archive without keeping any file contents.
//
// Entries that are not regular files or directories are reported in
// ListResult.Skipped. When the archive holds more than Limits.MaxFiles
// entries the listing is cut short and Truncated is set.
func List(src Source, limits Limits) (*ListResult, error) {
	limits = limits.normalized()
	format := src.format()
	res := &ListResult{Format: format, Entries: []Entry{}}

	var err error
	switch format {
	case FormatZIP:
		ra, size := src.readerAt()
		err = listZIP(ra, size, limits, res)
	case Format7z:
		ra, size := src.readerAt()
		err = list7z(ra, size, limits, res)
	case FormatRAR:
		err = listRAR(src.streamReader(), limits, res)
	case FormatTAR:
		err = listTAR(src.streamReader(), nil, limits, res)
	case FormatTarGz, FormatTarBz2, FormatTarXz, FormatTarZst, FormatTarLz4:
		var lim *inflateLimiter
		var cleanup func()
		lim, _, cleanup, err = openStream(src, format, limits)
		if err == nil {
			defer cleanup()
			err = listTAR(lim, lim, limits, res)
		}
	case FormatGzip, FormatBzip2, FormatXz, FormatZstd, FormatLz4, FormatBrotli:
		err = listSingleStream(src, format, limits, res)
	default:
		return nil, ErrUnsupportedFormat
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

// Extract decompresses an archive into memory.
//
// Symbolic links, hard links, devices and other special entries are never
// materialised: they are reported in ExtractResult.Skipped, as are repeated
// paths. An entry whose path escapes the archive root fails the whole
// extraction with ErrZipSlip, an encrypted entry fails it with ErrEncrypted,
// and exceeding any of the Limits fails it with ErrSizeLimitExceeded or
// ErrFileLimitExceeded.
func Extract(src Source, limits Limits) (*ExtractResult, error) {
	limits = limits.normalized()
	format := src.format()
	res := &ExtractResult{Format: format, Files: []ExtractedFile{}}

	var err error
	switch format {
	case FormatZIP:
		ra, size := src.readerAt()
		err = extractZIP(ra, size, limits, res)
	case Format7z:
		ra, size := src.readerAt()
		err = extract7z(ra, size, limits, res)
	case FormatRAR:
		err = extractRAR(src.streamReader(), limits, res)
	case FormatTAR:
		err = extractTAR(src.streamReader(), nil, limits, res)
	case FormatTarGz, FormatTarBz2, FormatTarXz, FormatTarZst, FormatTarLz4:
		var lim *inflateLimiter
		var cleanup func()
		lim, _, cleanup, err = openStream(src, format, limits)
		if err == nil {
			defer cleanup()
			err = extractTAR(lim, lim, limits, res)
		}
	case FormatGzip, FormatBzip2, FormatXz, FormatZstd, FormatLz4, FormatBrotli:
		err = extractSingleStream(src, format, limits, res)
	default:
		return nil, ErrUnsupportedFormat
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

// openStream wraps the compressed payload of src in a limiter capped at
// Limits.MaxInflatedBytes. The returned name is the file name stored in a
// gzip header, if any, and cleanup releases decoder resources.
func openStream(src Source, format Format, limits Limits) (lim *inflateLimiter, name string, cleanup func(), err error) {
	noop := func() {}
	r := src.streamReader()

	switch format {
	case FormatGzip, FormatTarGz:
		gr, err := gzip.NewReader(r)
		if err != nil {
			return nil, "", noop, fmt.Errorf("invalid gzip stream: %w", err)
		}
		return newInflateLimiter(gr, limits.MaxInflatedBytes), gr.Name, func() { _ = gr.Close() }, nil

	case FormatBzip2, FormatTarBz2:
		var sig [4]byte
		ra, size := src.readerAt()
		if size < 4 {
			return nil, "", noop, errors.New("invalid bzip2 stream: bad signature")
		}
		if _, err := ra.ReadAt(sig[:], 0); err != nil && !errors.Is(err, io.EOF) {
			return nil, "", noop, fmt.Errorf("invalid bzip2 stream: %w", err)
		}
		if !isBzip2(sig[:]) {
			return nil, "", noop, errors.New("invalid bzip2 stream: bad signature")
		}
		return newInflateLimiter(bzip2.NewReader(r), limits.MaxInflatedBytes), "", noop, nil

	case FormatXz, FormatTarXz:
		xr, err := xz.NewReader(r)
		if err != nil {
			return nil, "", noop, fmt.Errorf("invalid xz stream: %w", err)
		}
		return newInflateLimiter(xr, limits.MaxInflatedBytes), "", noop, nil

	case FormatZstd, FormatTarZst:
		zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(maxCodecWindow))
		if err != nil {
			return nil, "", noop, fmt.Errorf("invalid zstd stream: %w", err)
		}
		return newInflateLimiter(zr, limits.MaxInflatedBytes), "", zr.Close, nil

	case FormatLz4, FormatTarLz4:
		var sig [4]byte
		ra, size := src.readerAt()
		if size < 4 {
			return nil, "", noop, errors.New("invalid lz4 stream: bad signature")
		}
		if _, err := ra.ReadAt(sig[:], 0); err != nil && !errors.Is(err, io.EOF) {
			return nil, "", noop, fmt.Errorf("invalid lz4 stream: %w", err)
		}
		if !isLZ4(sig[:]) {
			return nil, "", noop, errors.New("invalid lz4 stream: bad signature")
		}
		return newInflateLimiter(lz4.NewReader(r), limits.MaxInflatedBytes), "", noop, nil

	case FormatBrotli:
		return newInflateLimiter(openBrotli(r), limits.MaxInflatedBytes), "", noop, nil

	default:
		return nil, "", noop, ErrUnsupportedFormat
	}
}

// errInflateLimit reports a compressed stream that decompresses to more than
// Limits.MaxInflatedBytes.
var errInflateLimit = fmt.Errorf("%w: compressed stream expands beyond the allowed size", ErrSizeLimitExceeded)

func formatTime(t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// modeEntryKind classifies an entry from its fs.FileMode and name.
func modeEntryKind(mode fs.FileMode, name string) (isDir bool, skipReason string) {
	switch {
	case mode&fs.ModeSymlink != 0:
		return false, reasonSymlink
	case mode&fs.ModeNamedPipe != 0:
		return false, reasonFIFO
	case mode&fs.ModeDevice != 0:
		return false, reasonDevice
	case mode&(fs.ModeSocket|fs.ModeIrregular) != 0:
		return false, reasonSpecial
	}
	return mode.IsDir() || strings.HasSuffix(name, "/"), ""
}

// zipEntryKind classifies a ZIP entry. An empty reason means the entry is a
// regular file or directory.
func zipEntryKind(f *zip.File) (isDir bool, skipReason string) {
	return modeEntryKind(f.Mode(), f.Name)
}

func zipEncrypted(f *zip.File) bool {
	return f.Flags&0x1 != 0
}

func openZIP(r io.ReaderAt, size int64) (*zip.Reader, error) {
	zr, err := zip.NewReader(r, size)
	// ErrInsecurePath still yields a usable reader; every name is validated
	// by SanitizePath below, so the stricter check adds nothing.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	if zr == nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	return zr, nil
}

func listZIP(r io.ReaderAt, size int64, limits Limits, res *ListResult) error {
	zr, err := openZIP(r, size)
	if err != nil {
		return err
	}
	for i, f := range zr.File {
		if i >= limits.MaxFiles {
			res.Truncated = true
			break
		}
		if f.UncompressedSize64 > math.MaxInt64 || f.CompressedSize64 > math.MaxInt64 {
			return fmt.Errorf("invalid zip archive: entry %q declares an impossible size", DisplayName(f.Name))
		}
		isDir, skipReason := zipEntryKind(f)
		rawName := strings.TrimSuffix(f.Name, "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: DisplayName(f.Name), Reason: reasonUnsafe})
			continue
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		encrypted := zipEncrypted(f)
		res.Encrypted = res.Encrypted || encrypted
		res.Entries = append(res.Entries, Entry{
			Name:           name,
			Size:           int64(f.UncompressedSize64),
			CompressedSize: int64(f.CompressedSize64),
			IsDir:          isDir,
			ModTime:        formatTime(f.Modified),
			Encrypted:      encrypted,
		})
	}
	return nil
}

func wrap7zError(err error) error {
	if re, ok := errors.AsType[*sevenzip.ReadError](err); ok && re.Encrypted {
		return fmt.Errorf("%w: this 7z archive is password-protected", ErrEncrypted)
	}
	return fmt.Errorf("invalid 7z archive: %w", err)
}

func open7z(r io.ReaderAt, size int64) (*sevenzip.Reader, error) {
	zr, err := sevenzip.NewReader(r, size)
	if err != nil {
		return nil, wrap7zError(err)
	}
	return zr, nil
}

func sevenZipEntryKind(f *sevenzip.File) (isDir bool, skipReason string) {
	isDir, skipReason = modeEntryKind(f.Mode(), f.Name)
	if skipReason == "" && !isDir && f.FileInfo().IsDir() {
		isDir = true
	}
	return isDir, skipReason
}

func list7z(r io.ReaderAt, size int64, limits Limits, res *ListResult) error {
	zr, err := open7z(r, size)
	if err != nil {
		return err
	}
	for i, f := range zr.File {
		if i >= limits.MaxFiles {
			res.Truncated = true
			break
		}
		if f.UncompressedSize > math.MaxInt64 {
			return fmt.Errorf("invalid 7z archive: entry %q declares an impossible size", DisplayName(f.Name))
		}
		isDir, skipReason := sevenZipEntryKind(f)
		rawName := strings.TrimSuffix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: DisplayName(f.Name), Reason: reasonUnsafe})
			continue
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		res.Entries = append(res.Entries, Entry{
			Name:    name,
			Size:    int64(f.UncompressedSize),
			IsDir:   isDir,
			ModTime: formatTime(f.Modified),
		})
	}
	return nil
}

func wrapRARError(err error) error {
	if errors.Is(err, rardecode.ErrArchiveEncrypted) ||
		errors.Is(err, rardecode.ErrArchivedFileEncrypted) ||
		errors.Is(err, rardecode.ErrBadPassword) {
		return fmt.Errorf("%w: this RAR archive is password-protected", ErrEncrypted)
	}
	return fmt.Errorf("invalid rar archive: %w", err)
}

func rarEntryKind(hdr *rardecode.FileHeader) (isDir bool, skipReason string) {
	switch hdr.LinkType {
	case rardecode.LinkTypeUnixSymlink, rardecode.LinkTypeWindowsSymlink, rardecode.LinkTypeWindowsJunction:
		return false, reasonSymlink
	case rardecode.LinkTypeHardLink, rardecode.LinkTypeFileCopy:
		return false, reasonHardLink
	}
	isDir, skipReason = modeEntryKind(hdr.Mode(), hdr.Name)
	if skipReason != "" {
		return false, skipReason
	}
	return hdr.IsDir || isDir, ""
}

func openRAR(r io.Reader) (*rardecode.Reader, error) {
	rr, err := rardecode.NewReader(r, rardecode.MaxDictionarySize(maxCodecWindow))
	if err != nil {
		return nil, wrapRARError(err)
	}
	return rr, nil
}

func listRAR(r io.Reader, limits Limits, res *ListResult) error {
	rr, err := openRAR(r)
	if err != nil {
		return err
	}
	for count := 0; ; count++ {
		hdr, err := rr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return wrapRARError(err)
		}
		if count >= limits.MaxFiles {
			res.Truncated = true
			return nil
		}
		isDir, skipReason := rarEntryKind(hdr)
		rawName := strings.TrimSuffix(strings.ReplaceAll(hdr.Name, "\\", "/"), "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: DisplayName(hdr.Name), Reason: reasonUnsafe})
			continue
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		encrypted := hdr.Encrypted || hdr.HeaderEncrypted
		res.Encrypted = res.Encrypted || encrypted
		res.Entries = append(res.Entries, Entry{
			Name:           name,
			Size:           max(hdr.UnPackedSize, 0),
			CompressedSize: max(hdr.PackedSize, 0),
			IsDir:          isDir,
			ModTime:        formatTime(hdr.ModificationTime),
			Encrypted:      encrypted,
		})
	}
}

// isRootName reports whether a directory entry names the archive root itself,
// as in the "./" entry many tools write first.
func isRootName(name string) bool {
	name = strings.ReplaceAll(name, "\\", "/")
	return strings.Trim(name, "./") == "" && !strings.Contains(name, "..")
}

// tarEntryKind classifies a TAR header. ignore is set for bookkeeping records
// that are neither content nor worth reporting.
func tarEntryKind(hdr *tar.Header) (isDir, ignore bool, skipReason string) {
	switch hdr.Typeflag {
	case tar.TypeReg, tar.TypeCont, tar.TypeGNUSparse:
		return strings.HasSuffix(hdr.Name, "/"), false, ""
	case tar.TypeDir:
		return true, false, ""
	case tar.TypeSymlink:
		return false, false, reasonSymlink
	case tar.TypeLink:
		return false, false, reasonHardLink
	case tar.TypeChar, tar.TypeBlock:
		return false, false, reasonDevice
	case tar.TypeFifo:
		return false, false, reasonFIFO
	case tar.TypeXGlobalHeader:
		return false, true, ""
	default:
		return false, false, reasonSpecial
	}
}

// nextTarHeader advances tr, translating the errors that matter to callers.
func nextTarHeader(tr *tar.Reader, lim *inflateLimiter) (*tar.Header, error) {
	hdr, err := tr.Next()
	if err == nil || (errors.Is(err, tar.ErrInsecurePath) && hdr != nil) {
		// Insecure names are caught by SanitizePath, which every entry passes.
		return hdr, nil
	}
	if lim != nil && lim.exceeded() {
		return nil, errInflateLimit
	}
	if errors.Is(err, io.EOF) {
		return nil, io.EOF
	}
	return nil, fmt.Errorf("invalid tar archive: %w", err)
}

func listTAR(r io.Reader, lim *inflateLimiter, limits Limits, res *ListResult) error {
	tr := tar.NewReader(r)
	for count := 0; ; count++ {
		hdr, err := nextTarHeader(tr, lim)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if count >= limits.MaxFiles {
			res.Truncated = true
			return nil
		}
		isDir, ignore, skipReason := tarEntryKind(hdr)
		rawName := strings.TrimSuffix(hdr.Name, "/")
		if ignore || (isDir && isRootName(rawName)) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: DisplayName(hdr.Name), Reason: reasonUnsafe})
			continue
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		res.Entries = append(res.Entries, Entry{
			Name:           name,
			Size:           max(hdr.Size, 0),
			CompressedSize: max(hdr.Size, 0),
			IsDir:          isDir,
			ModTime:        formatTime(hdr.ModTime),
		})
	}
}

func listSingleStream(src Source, format Format, limits Limits, res *ListResult) error {
	lim, embedded, cleanup, err := openStream(src, format, limits)
	if err != nil {
		return err
	}
	defer cleanup()
	n, err := io.Copy(io.Discard, lim)
	if lim.exceeded() {
		return errInflateLimit
	}
	if err != nil {
		return fmt.Errorf("invalid %s stream: %w", format, err)
	}
	res.Entries = append(res.Entries, Entry{
		Name:           singleStreamName(embedded, src.Name, streamSuffixes(format)...),
		Size:           n,
		CompressedSize: src.totalSize(),
	})
	return nil
}

func streamSuffixes(format Format) []string {
	switch format {
	case FormatBzip2:
		return []string{".bz2", ".bz"}
	case FormatXz:
		return []string{".xz"}
	case FormatZstd:
		return []string{".zst", ".zstd"}
	case FormatLz4:
		return []string{".lz4"}
	case FormatBrotli:
		return []string{".br"}
	default:
		return []string{".gz"}
	}
}

// readBounded reads all of r, failing if it holds more than maxFile bytes or
// more than remainingTotal bytes. sizeHint is the declared size and is used
// only to size the buffer; it is never trusted beyond the limits.
func readBounded(r io.Reader, sizeHint, maxFile, remainingTotal int64) ([]byte, error) {
	capBytes := min(maxFile, remainingTotal)
	if capBytes < 0 {
		return nil, ErrSizeLimitExceeded
	}
	var buf bytes.Buffer
	if hint := min(max(sizeHint, 0), capBytes); hint > 0 && hint <= 64<<20 {
		buf.Grow(int(hint))
	}
	// One byte past the cap is enough to tell "exactly at the cap" from "over".
	probe := capBytes
	if probe < math.MaxInt64 {
		probe++
	}
	n, err := io.Copy(&buf, io.LimitReader(r, probe))
	if err != nil {
		return nil, err
	}
	if n > capBytes {
		return nil, ErrSizeLimitExceeded
	}
	return buf.Bytes(), nil
}

// extraction tracks the running totals and the paths already produced.
type extraction struct {
	limits Limits
	res    *ExtractResult
	total  int64
	seen   map[string]bool
}

func newExtraction(limits Limits, res *ExtractResult) *extraction {
	return &extraction{limits: limits, res: res, seen: make(map[string]bool)}
}

// claim records name as produced. It returns false, and notes the duplicate,
// when the same path was already produced.
func (x *extraction) claim(name string, isDir bool) bool {
	if x.seen[name] {
		if !isDir {
			x.res.Skipped = append(x.res.Skipped, SkippedEntry{Name: name, Reason: reasonDuplicate})
		}
		return false
	}
	x.seen[name] = true
	return true
}

func (x *extraction) addDir(name string) {
	if x.claim(name, true) {
		x.res.Files = append(x.res.Files, ExtractedFile{Name: name, IsDir: true})
	}
}

func (x *extraction) addFile(name string, r io.Reader, sizeHint int64) error {
	if x.seen[name] {
		x.claim(name, false)
		return nil
	}
	if sizeHint > x.limits.MaxFileSize || sizeHint > x.limits.MaxTotalSize-x.total {
		return ErrSizeLimitExceeded
	}
	content, err := readBounded(r, sizeHint, x.limits.MaxFileSize, x.limits.MaxTotalSize-x.total)
	if err != nil {
		return err
	}
	x.claim(name, false)
	x.total += int64(len(content))
	x.res.Files = append(x.res.Files, ExtractedFile{Name: name, Data: content})
	return nil
}

func extractZIP(r io.ReaderAt, size int64, limits Limits, res *ExtractResult) error {
	zr, err := openZIP(r, size)
	if err != nil {
		return err
	}
	if len(zr.File) > limits.MaxFiles {
		return ErrFileLimitExceeded
	}

	x := newExtraction(limits, res)
	for _, f := range zr.File {
		isDir, skipReason := zipEntryKind(f)
		rawName := strings.TrimSuffix(f.Name, "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return err
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			x.addDir(name)
			continue
		}
		if zipEncrypted(f) {
			return fmt.Errorf("%w: %q is password-protected", ErrEncrypted, name)
		}
		if f.UncompressedSize64 > math.MaxInt64 {
			return ErrSizeLimitExceeded
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("open zip entry %q: %w", name, err)
		}
		err = x.addFile(name, rc, int64(f.UncompressedSize64))
		_ = rc.Close()
		if err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return err
			}
			return fmt.Errorf("read zip entry %q: %w", name, err)
		}
	}
	return nil
}

func extract7z(r io.ReaderAt, size int64, limits Limits, res *ExtractResult) error {
	zr, err := open7z(r, size)
	if err != nil {
		return err
	}
	if len(zr.File) > limits.MaxFiles {
		return ErrFileLimitExceeded
	}

	x := newExtraction(limits, res)
	for _, f := range zr.File {
		isDir, skipReason := sevenZipEntryKind(f)
		rawName := strings.TrimSuffix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return err
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			x.addDir(name)
			continue
		}
		if f.UncompressedSize > math.MaxInt64 {
			return ErrSizeLimitExceeded
		}

		rc, err := f.Open()
		if err != nil {
			return wrap7zError(err)
		}
		err = x.addFile(name, rc, int64(f.UncompressedSize))
		_ = rc.Close()
		if err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return err
			}
			return wrap7zError(err)
		}
	}
	return nil
}

func extractRAR(r io.Reader, limits Limits, res *ExtractResult) error {
	rr, err := openRAR(r)
	if err != nil {
		return err
	}
	x := newExtraction(limits, res)
	for count := 0; ; count++ {
		hdr, err := rr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return wrapRARError(err)
		}
		if count >= limits.MaxFiles {
			return ErrFileLimitExceeded
		}
		isDir, skipReason := rarEntryKind(hdr)
		rawName := strings.TrimSuffix(strings.ReplaceAll(hdr.Name, "\\", "/"), "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return err
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			x.addDir(name)
			continue
		}
		if hdr.Encrypted || hdr.HeaderEncrypted {
			return fmt.Errorf("%w: %q is password-protected", ErrEncrypted, name)
		}
		if err := x.addFile(name, rr, max(hdr.UnPackedSize, 0)); err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return err
			}
			return wrapRARError(err)
		}
	}
}

func extractTAR(r io.Reader, lim *inflateLimiter, limits Limits, res *ExtractResult) error {
	tr := tar.NewReader(r)
	x := newExtraction(limits, res)

	for count := 0; ; count++ {
		hdr, err := nextTarHeader(tr, lim)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		// Every header counts, including the ones skipped below, so an
		// archive of a million symlinks cannot keep the reader busy.
		if count >= limits.MaxFiles {
			return ErrFileLimitExceeded
		}

		isDir, ignore, skipReason := tarEntryKind(hdr)
		rawName := strings.TrimSuffix(hdr.Name, "/")
		if ignore || (isDir && isRootName(rawName)) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return err
		}
		if skipReason != "" {
			res.Skipped = append(res.Skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			x.addDir(name)
			continue
		}

		if err := x.addFile(name, tr, hdr.Size); err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return err
			}
			if lim != nil && lim.exceeded() {
				return errInflateLimit
			}
			return fmt.Errorf("read tar entry %q: %w", name, err)
		}
	}
}

func extractSingleStream(src Source, format Format, limits Limits, res *ExtractResult) error {
	lim, embedded, cleanup, err := openStream(src, format, limits)
	if err != nil {
		return err
	}
	defer cleanup()
	x := newExtraction(limits, res)
	name := singleStreamName(embedded, src.Name, streamSuffixes(format)...)
	err = x.addFile(name, lim, 0)
	// The limiter ends the stream quietly at its cap, so a clean read is not
	// proof that the whole payload was seen.
	if lim.exceeded() {
		return errInflateLimit
	}
	if err != nil {
		if errors.Is(err, ErrSizeLimitExceeded) {
			return err
		}
		return fmt.Errorf("invalid %s stream: %w", format, err)
	}
	return nil
}
