package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
	yzip "github.com/yeka/zip"
)

// ExtractOne extracts a single regular file matching targetName from src
// without decompressing unrelated entries where the format permits random
// access (ZIP and 7z).
func ExtractOne(src Source, targetName string, limits Limits) (*ExtractedFile, error) {
	limits = limits.normalized()
	cleanTarget, err := safeName(targetName)
	if err != nil {
		return nil, err
	}
	res, err := readOne(src, cleanTarget, limits.MaxFileSize, false, limits)
	if err != nil {
		return nil, err
	}
	return &ExtractedFile{Name: res.Name, Data: res.Data}, nil
}

// ExtractOneBounded reads up to maxBytes of a single regular file matching
// targetName for safe in-memory previewing. Truncated is true when the file
// holds more bytes than maxBytes.
func ExtractOneBounded(src Source, targetName string, maxBytes int64, limits Limits) (*PreviewResult, error) {
	limits = limits.normalized()
	cleanTarget, err := safeName(targetName)
	if err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		maxBytes = 512 << 10
	}
	if maxBytes > limits.MaxFileSize {
		maxBytes = limits.MaxFileSize
	}
	return readOne(src, cleanTarget, maxBytes, true, limits)
}

func readAtMost(r io.Reader, limit int64, allowTruncate bool, sizeHint int64) (data []byte, truncated bool, err error) {
	if limit < 0 {
		return nil, false, ErrSizeLimitExceeded
	}
	var buf bytes.Buffer
	if hint := min(max(sizeHint, 0), limit); hint > 0 && hint <= 16<<20 {
		buf.Grow(int(hint))
	}
	probe := limit
	if probe < math.MaxInt64 {
		probe++
	}
	n, err := io.Copy(&buf, io.LimitReader(r, probe))
	if err != nil {
		return nil, false, err
	}
	if n > limit {
		if !allowTruncate {
			return nil, false, ErrSizeLimitExceeded
		}
		return buf.Bytes()[:limit], true, nil
	}
	return buf.Bytes(), false, nil
}

func readOne(src Source, target string, maxBytes int64, allowTruncate bool, limits Limits) (*PreviewResult, error) {
	format := src.format()
	switch format {
	case FormatZIP:
		ra, size := src.readerAt()
		return readOneZIP(ra, size, src.Password, target, maxBytes, allowTruncate, limits)
	case Format7z:
		ra, size := src.readerAt()
		return readOne7z(ra, size, src.Password, target, maxBytes, allowTruncate, limits)
	case FormatRAR:
		return readOneRAR(src.streamReader(), src.Password, target, maxBytes, allowTruncate, limits)
	case FormatTAR:
		return readOneTAR(src.streamReader(), nil, target, maxBytes, allowTruncate, limits)
	case FormatTarGz, FormatTarBz2, FormatTarXz, FormatTarZst, FormatTarLz4:
		lim, _, cleanup, err := openStream(src, format, limits)
		if err != nil {
			return nil, err
		}
		defer cleanup()
		return readOneTAR(lim, lim, target, maxBytes, allowTruncate, limits)
	case FormatGzip, FormatBzip2, FormatXz, FormatZstd, FormatLz4, FormatBrotli:
		return readOneSingleStream(src, format, target, maxBytes, allowTruncate, limits)
	default:
		return nil, ErrUnsupportedFormat
	}
}

func readOneZIP(r io.ReaderAt, size int64, password, target string, maxBytes int64, allowTruncate bool, limits Limits) (*PreviewResult, error) {
	zr, err := openZIP(r, size)
	if err != nil {
		return nil, err
	}
	for i, f := range zr.File {
		if i >= limits.MaxFiles {
			break
		}
		isDir, skipReason := zipEntryKind(f)
		rawName := strings.TrimSuffix(f.Name, "/")
		if isDir || skipReason != "" {
			continue
		}
		name, err := safeName(rawName)
		if err != nil || name != target {
			continue
		}
		if f.UncompressedSize64 > math.MaxInt64 {
			return nil, ErrSizeLimitExceeded
		}
		declared := int64(f.UncompressedSize64)
		if !allowTruncate && declared > maxBytes {
			return nil, ErrSizeLimitExceeded
		}
		encrypted := zipEncrypted(f)
		var rc io.ReadCloser
		if encrypted {
			if password == "" {
				return nil, errPasswordRequired(fmt.Sprintf("%q is password-protected", name))
			}
			yzr, err := openYekaZIP(r, size)
			if err != nil {
				return nil, err
			}
			if i >= len(yzr.File) {
				return nil, fmt.Errorf("invalid zip archive: missing encrypted entry %q", name)
			}
			rc, err = openEncryptedZIPEntry(r, yzr.File[i], name, password, limits)
			if err != nil {
				return nil, err
			}
		} else {
			rc, err = f.Open()
			if err != nil {
				return nil, fmt.Errorf("open zip entry %q: %w", name, err)
			}
		}
		data, truncated, err := readAtMost(rc, maxBytes, allowTruncate, declared)
		_ = rc.Close()
		if err != nil {
			if encrypted {
				return nil, wrapEncryptedZIPReadError(err, name)
			}
			if errors.Is(err, ErrSizeLimitExceeded) {
				return nil, err
			}
			return nil, fmt.Errorf("read zip entry %q: %w", name, err)
		}
		return &PreviewResult{Name: name, Data: data, Size: max(declared, int64(len(data))), Truncated: truncated}, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrEntryNotFound, target)
}

func readOne7z(r io.ReaderAt, size int64, password, target string, maxBytes int64, allowTruncate bool, limits Limits) (*PreviewResult, error) {
	zr, err := open7z(r, size, password)
	if err != nil {
		return nil, err
	}
	for i, f := range zr.File {
		if i >= limits.MaxFiles {
			break
		}
		isDir, skipReason := sevenZipEntryKind(f)
		rawName := strings.TrimSuffix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if isDir || skipReason != "" {
			continue
		}
		name, err := safeName(rawName)
		if err != nil || name != target {
			continue
		}
		if f.UncompressedSize > math.MaxInt64 {
			return nil, ErrSizeLimitExceeded
		}
		declared := int64(f.UncompressedSize)
		if !allowTruncate && declared > maxBytes {
			return nil, ErrSizeLimitExceeded
		}
		rc, err := f.Open()
		if err != nil {
			return nil, wrap7zError(err, password)
		}
		data, truncated, err := readAtMost(rc, maxBytes, allowTruncate, declared)
		_ = rc.Close()
		if err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return nil, err
			}
			return nil, wrap7zError(err, password)
		}
		if !truncated {
			if err := verify7zCRC(r, size, f, data, password); err != nil {
				return nil, err
			}
		}
		return &PreviewResult{Name: name, Data: data, Size: max(declared, int64(len(data))), Truncated: truncated}, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrEntryNotFound, target)
}

func readOneRAR(r io.Reader, password, target string, maxBytes int64, allowTruncate bool, limits Limits) (*PreviewResult, error) {
	rr, err := openRAR(r, password)
	if err != nil {
		return nil, err
	}
	for count := 0; count < limits.MaxFiles; count++ {
		hdr, err := rr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, wrapRARError(err, password)
		}
		isDir, skipReason := rarEntryKind(hdr)
		rawName := strings.TrimSuffix(strings.ReplaceAll(hdr.Name, "\\", "/"), "/")
		if isDir || skipReason != "" {
			continue
		}
		name, err := safeName(rawName)
		if err != nil || name != target {
			continue
		}
		encrypted := hdr.Encrypted || hdr.HeaderEncrypted
		if encrypted && password == "" {
			return nil, errPasswordRequired(fmt.Sprintf("%q is password-protected", name))
		}
		declared := max(hdr.UnPackedSize, 0)
		if !allowTruncate && declared > maxBytes {
			return nil, ErrSizeLimitExceeded
		}
		data, truncated, err := readAtMost(rr, maxBytes, allowTruncate, declared)
		if err != nil {
			return nil, wrapRARReadError(err, password, encrypted)
		}
		return &PreviewResult{Name: name, Data: data, Size: max(declared, int64(len(data))), Truncated: truncated}, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrEntryNotFound, target)
}

func readOneTAR(r io.Reader, lim *inflateLimiter, target string, maxBytes int64, allowTruncate bool, limits Limits) (*PreviewResult, error) {
	tr := tar.NewReader(r)
	for count := 0; count < limits.MaxFiles; count++ {
		hdr, err := nextTarHeader(tr, lim)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		isDir, ignore, skipReason := tarEntryKind(hdr)
		rawName := strings.TrimSuffix(hdr.Name, "/")
		if ignore || isDir || skipReason != "" {
			continue
		}
		name, err := safeName(rawName)
		if err != nil || name != target {
			continue
		}
		declared := max(hdr.Size, 0)
		if !allowTruncate && declared > maxBytes {
			return nil, ErrSizeLimitExceeded
		}
		data, truncated, err := readAtMost(tr, maxBytes, allowTruncate, declared)
		if err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return nil, err
			}
			if lim != nil && lim.exceeded() {
				return nil, errInflateLimit
			}
			return nil, fmt.Errorf("read tar entry %q: %w", name, err)
		}
		if !allowTruncate && lim != nil && lim.exceeded() {
			return nil, errInflateLimit
		}
		return &PreviewResult{Name: name, Data: data, Size: max(declared, int64(len(data))), Truncated: truncated}, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrEntryNotFound, target)
}

func readOneSingleStream(src Source, format Format, target string, maxBytes int64, allowTruncate bool, limits Limits) (*PreviewResult, error) {
	lim, embedded, cleanup, err := openStream(src, format, limits)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	name := singleStreamName(embedded, src.Name, streamSuffixes(format)...)
	if name != target {
		return nil, fmt.Errorf("%w: %q", ErrEntryNotFound, target)
	}
	data, truncated, err := readAtMost(lim, maxBytes, allowTruncate, 0)
	if !allowTruncate && lim.exceeded() {
		return nil, errInflateLimit
	}
	if err != nil {
		if errors.Is(err, ErrSizeLimitExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("invalid %s stream: %w", format, err)
	}
	return &PreviewResult{Name: name, Data: data, Size: int64(len(data)), Truncated: truncated}, nil
}

// Extractor streams entries one at a time from an archive in a single pass,
// keeping peak memory proportional to one entry instead of the whole archive.
type Extractor struct {
	format   Format
	password string
	limits   Limits
	seen     map[string]bool
	skipped  []SkippedEntry
	count    int
	total    int64
	done     bool
	cleanup  func()

	zipRA     io.ReaderAt
	zipSize   int64
	zipR      *zip.Reader
	yekaR     *yzip.Reader
	zipIdx    int
	sevenRA   io.ReaderAt
	sevenSize int64
	sevenR    *sevenzip.Reader
	sevenIdx  int
	rarR      *rardecode.Reader
	tarR      *tar.Reader
	tarLim    *inflateLimiter
	singleR   *inflateLimiter
	singleNm  string
}

// OpenExtractor prepares a single-pass streaming extractor over src.
// Callers must invoke Close when finished.
func OpenExtractor(src Source, limits Limits) (*Extractor, error) {
	limits = limits.normalized()
	format := src.format()
	ex := &Extractor{
		format:   format,
		password: src.Password,
		limits:   limits,
		seen:     make(map[string]bool),
		cleanup:  func() {},
	}
	switch format {
	case FormatZIP:
		ra, size := src.readerAt()
		zr, err := openZIP(ra, size)
		if err != nil {
			return nil, err
		}
		if len(zr.File) > limits.MaxFiles {
			return nil, ErrFileLimitExceeded
		}
		ex.zipRA = ra
		ex.zipSize = size
		ex.zipR = zr
	case Format7z:
		ra, size := src.readerAt()
		zr, err := open7z(ra, size, src.Password)
		if err != nil {
			return nil, err
		}
		if len(zr.File) > limits.MaxFiles {
			return nil, ErrFileLimitExceeded
		}
		ex.sevenRA = ra
		ex.sevenSize = size
		ex.sevenR = zr
	case FormatRAR:
		rr, err := openRAR(src.streamReader(), src.Password)
		if err != nil {
			return nil, err
		}
		ex.rarR = rr
	case FormatTAR:
		ex.tarR = tar.NewReader(src.streamReader())
	case FormatTarGz, FormatTarBz2, FormatTarXz, FormatTarZst, FormatTarLz4:
		lim, _, cleanup, err := openStream(src, format, limits)
		if err != nil {
			return nil, err
		}
		ex.tarR = tar.NewReader(lim)
		ex.tarLim = lim
		ex.cleanup = cleanup
	case FormatGzip, FormatBzip2, FormatXz, FormatZstd, FormatLz4, FormatBrotli:
		lim, embedded, cleanup, err := openStream(src, format, limits)
		if err != nil {
			return nil, err
		}
		ex.singleR = lim
		ex.singleNm = singleStreamName(embedded, src.Name, streamSuffixes(format)...)
		ex.cleanup = cleanup
	default:
		return nil, ErrUnsupportedFormat
	}
	return ex, nil
}

// Format returns the detected archive format.
func (e *Extractor) Format() Format { return e.format }

// Skipped returns all skipped entries encountered so far.
func (e *Extractor) Skipped() []SkippedEntry { return e.skipped }

// Close releases any underlying decompressor resources.
func (e *Extractor) Close() {
	if e.cleanup != nil {
		e.cleanup()
		e.cleanup = nil
	}
}

func (e *Extractor) claim(name string, isDir bool) bool {
	if e.seen[name] {
		if !isDir {
			e.skipped = append(e.skipped, SkippedEntry{Name: name, Reason: reasonDuplicate})
		}
		return false
	}
	e.seen[name] = true
	return true
}

func (e *Extractor) readFile(name string, r io.Reader, sizeHint int64) (*ExtractedFile, error) {
	if sizeHint > e.limits.MaxFileSize || sizeHint > e.limits.MaxTotalSize-e.total {
		return nil, ErrSizeLimitExceeded
	}
	content, err := readBounded(r, sizeHint, e.limits.MaxFileSize, e.limits.MaxTotalSize-e.total)
	if err != nil {
		return nil, err
	}
	e.claim(name, false)
	e.total += int64(len(content))
	return &ExtractedFile{Name: name, Data: content}, nil
}

// Next returns the next extracted file or directory, or (nil, io.EOF) when all
// entries have been read.
func (e *Extractor) Next() (*ExtractedFile, error) {
	if e.done {
		return nil, io.EOF
	}
	switch {
	case e.zipR != nil:
		return e.nextZIP()
	case e.sevenR != nil:
		return e.next7z()
	case e.rarR != nil:
		return e.nextRAR()
	case e.tarR != nil:
		return e.nextTAR()
	case e.singleR != nil:
		return e.nextSingle()
	default:
		e.done = true
		return nil, io.EOF
	}
}

func (e *Extractor) nextZIP() (*ExtractedFile, error) {
	for e.zipIdx < len(e.zipR.File) {
		idx := e.zipIdx
		f := e.zipR.File[idx]
		e.zipIdx++
		isDir, skipReason := zipEntryKind(f)
		rawName := strings.TrimSuffix(f.Name, "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return nil, err
		}
		if skipReason != "" {
			e.skipped = append(e.skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			if e.claim(name, true) {
				return &ExtractedFile{Name: name, IsDir: true}, nil
			}
			continue
		}
		if e.seen[name] {
			e.claim(name, false)
			continue
		}
		if f.UncompressedSize64 > math.MaxInt64 {
			return nil, ErrSizeLimitExceeded
		}
		encrypted := zipEncrypted(f)
		var rc io.ReadCloser
		if encrypted {
			if e.password == "" {
				return nil, errPasswordRequired(fmt.Sprintf("%q is password-protected", name))
			}
			if e.yekaR == nil {
				e.yekaR, err = openYekaZIP(e.zipRA, e.zipSize)
				if err != nil {
					return nil, err
				}
			}
			if idx >= len(e.yekaR.File) {
				return nil, fmt.Errorf("invalid zip archive: missing encrypted entry %q", name)
			}
			rc, err = openEncryptedZIPEntry(e.zipRA, e.yekaR.File[idx], name, e.password, e.limits)
			if err != nil {
				return nil, err
			}
		} else {
			rc, err = f.Open()
			if err != nil {
				return nil, fmt.Errorf("open zip entry %q: %w", name, err)
			}
		}
		out, err := e.readFile(name, rc, int64(f.UncompressedSize64))
		_ = rc.Close()
		if err != nil {
			if encrypted {
				return nil, wrapEncryptedZIPReadError(err, name)
			}
			if errors.Is(err, ErrSizeLimitExceeded) {
				return nil, err
			}
			return nil, fmt.Errorf("read zip entry %q: %w", name, err)
		}
		return out, nil
	}
	e.done = true
	return nil, io.EOF
}

func (e *Extractor) next7z() (*ExtractedFile, error) {
	for e.sevenIdx < len(e.sevenR.File) {
		f := e.sevenR.File[e.sevenIdx]
		e.sevenIdx++
		isDir, skipReason := sevenZipEntryKind(f)
		rawName := strings.TrimSuffix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return nil, err
		}
		if skipReason != "" {
			e.skipped = append(e.skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			if e.claim(name, true) {
				return &ExtractedFile{Name: name, IsDir: true}, nil
			}
			continue
		}
		if e.seen[name] {
			e.claim(name, false)
			continue
		}
		if f.UncompressedSize > math.MaxInt64 {
			return nil, ErrSizeLimitExceeded
		}
		rc, err := f.Open()
		if err != nil {
			return nil, wrap7zError(err, e.password)
		}
		out, err := e.readFile(name, rc, int64(f.UncompressedSize))
		_ = rc.Close()
		if err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return nil, err
			}
			return nil, wrap7zError(err, e.password)
		}
		if err := verify7zCRC(e.sevenRA, e.sevenSize, f, out.Data, e.password); err != nil {
			return nil, err
		}
		return out, nil
	}
	e.done = true
	return nil, io.EOF
}

func (e *Extractor) nextRAR() (*ExtractedFile, error) {
	for {
		hdr, err := e.rarR.Next()
		if errors.Is(err, io.EOF) {
			e.done = true
			return nil, io.EOF
		}
		if err != nil {
			return nil, wrapRARError(err, e.password)
		}
		if e.count >= e.limits.MaxFiles {
			return nil, ErrFileLimitExceeded
		}
		e.count++
		isDir, skipReason := rarEntryKind(hdr)
		rawName := strings.TrimSuffix(strings.ReplaceAll(hdr.Name, "\\", "/"), "/")
		if isDir && isRootName(rawName) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return nil, err
		}
		if skipReason != "" {
			e.skipped = append(e.skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			if e.claim(name, true) {
				return &ExtractedFile{Name: name, IsDir: true}, nil
			}
			continue
		}
		if e.seen[name] {
			e.claim(name, false)
			continue
		}
		encrypted := hdr.Encrypted || hdr.HeaderEncrypted
		if encrypted && e.password == "" {
			return nil, errPasswordRequired(fmt.Sprintf("%q is password-protected", name))
		}
		out, err := e.readFile(name, e.rarR, max(hdr.UnPackedSize, 0))
		if err != nil {
			return nil, wrapRARReadError(err, e.password, encrypted)
		}
		return out, nil
	}
}

func (e *Extractor) nextTAR() (*ExtractedFile, error) {
	for {
		hdr, err := nextTarHeader(e.tarR, e.tarLim)
		if errors.Is(err, io.EOF) {
			e.done = true
			return nil, io.EOF
		}
		if err != nil {
			return nil, err
		}
		if e.count >= e.limits.MaxFiles {
			return nil, ErrFileLimitExceeded
		}
		e.count++
		isDir, ignore, skipReason := tarEntryKind(hdr)
		rawName := strings.TrimSuffix(hdr.Name, "/")
		if ignore || (isDir && isRootName(rawName)) {
			continue
		}
		name, err := safeName(rawName)
		if err != nil {
			return nil, err
		}
		if skipReason != "" {
			e.skipped = append(e.skipped, SkippedEntry{Name: name, Reason: skipReason})
			continue
		}
		if isDir {
			if e.claim(name, true) {
				return &ExtractedFile{Name: name, IsDir: true}, nil
			}
			continue
		}
		if e.seen[name] {
			e.claim(name, false)
			continue
		}
		out, err := e.readFile(name, e.tarR, hdr.Size)
		if err != nil {
			if errors.Is(err, ErrSizeLimitExceeded) {
				return nil, err
			}
			if e.tarLim != nil && e.tarLim.exceeded() {
				return nil, errInflateLimit
			}
			return nil, fmt.Errorf("read tar entry %q: %w", name, err)
		}
		return out, nil
	}
}

func (e *Extractor) nextSingle() (*ExtractedFile, error) {
	e.done = true
	out, err := e.readFile(e.singleNm, e.singleR, 0)
	if e.singleR.exceeded() {
		return nil, errInflateLimit
	}
	if err != nil {
		if errors.Is(err, ErrSizeLimitExceeded) {
			return nil, err
		}
		return nil, fmt.Errorf("invalid %s stream: %w", e.format, err)
	}
	return out, nil
}
