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
		err = listZIP(src.Data, limits, res)
	case FormatTAR:
		err = listTAR(bytes.NewReader(src.Data), nil, limits, res)
	case FormatTarGz, FormatTarBz2:
		var lim *inflateLimiter
		lim, _, err = openStream(src.Data, format, limits)
		if err == nil {
			err = listTAR(lim, lim, limits, res)
		}
	case FormatGzip, FormatBzip2:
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
		err = extractZIP(src.Data, limits, res)
	case FormatTAR:
		err = extractTAR(bytes.NewReader(src.Data), nil, limits, res)
	case FormatTarGz, FormatTarBz2:
		var lim *inflateLimiter
		lim, _, err = openStream(src.Data, format, limits)
		if err == nil {
			err = extractTAR(lim, lim, limits, res)
		}
	case FormatGzip, FormatBzip2:
		err = extractSingleStream(src, format, limits, res)
	default:
		return nil, ErrUnsupportedFormat
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

// openStream wraps the gzip or bzip2 payload of data in a limiter capped at
// Limits.MaxInflatedBytes. The returned name is the file name stored in a
// gzip header, if any.
func openStream(data []byte, format Format, limits Limits) (lim *inflateLimiter, name string, err error) {
	switch format {
	case FormatGzip, FormatTarGz:
		gr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, "", fmt.Errorf("invalid gzip stream: %w", err)
		}
		return newInflateLimiter(gr, limits.MaxInflatedBytes), gr.Name, nil
	case FormatBzip2, FormatTarBz2:
		if !isBzip2(data) {
			return nil, "", errors.New("invalid bzip2 stream: bad signature")
		}
		return newInflateLimiter(bzip2.NewReader(bytes.NewReader(data)), limits.MaxInflatedBytes), "", nil
	default:
		return nil, "", ErrUnsupportedFormat
	}
}

// errInflateLimit reports a gzip or bzip2 stream that decompresses to more
// than Limits.MaxInflatedBytes.
var errInflateLimit = fmt.Errorf("%w: compressed stream expands beyond the allowed size", ErrSizeLimitExceeded)

func formatTime(t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// zipEntryKind classifies a ZIP entry. An empty reason means the entry is a
// regular file or directory.
func zipEntryKind(f *zip.File) (isDir bool, skipReason string) {
	mode := f.Mode()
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
	return mode.IsDir() || strings.HasSuffix(f.Name, "/"), ""
}

func zipEncrypted(f *zip.File) bool {
	return f.Flags&0x1 != 0
}

func openZIP(data []byte) (*zip.Reader, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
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

func listZIP(data []byte, limits Limits, res *ListResult) error {
	zr, err := openZIP(data)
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
	lim, embedded, err := openStream(src.Data, format, limits)
	if err != nil {
		return err
	}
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
		CompressedSize: int64(len(src.Data)),
	})
	return nil
}

func streamSuffixes(format Format) []string {
	if format == FormatBzip2 {
		return []string{".bz2", ".bz"}
	}
	return []string{".gz"}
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
	if hint := min(max(sizeHint, 0), capBytes); hint > 0 && hint <= math.MaxInt32 {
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

func extractZIP(data []byte, limits Limits, res *ExtractResult) error {
	zr, err := openZIP(data)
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
		rc.Close()
		if err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return err
			}
			return fmt.Errorf("read zip entry %q: %w", name, err)
		}
	}
	return nil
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
	lim, embedded, err := openStream(src.Data, format, limits)
	if err != nil {
		return err
	}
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
