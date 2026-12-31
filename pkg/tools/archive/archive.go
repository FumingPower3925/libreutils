package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"
)

// Format identifies a supported archive or compression format.
type Format string

const (
	FormatUnknown Format = "unknown"
	FormatZIP     Format = "zip"
	FormatTAR     Format = "tar"
	FormatTarGz   Format = "tar.gz"
	FormatGzip    Format = "gz"
)

const (
	// DefaultMaxTotalSize caps total decompressed bytes to guard against archive bombs.
	DefaultMaxTotalSize int64 = 256 << 20 // 256 MiB
	// DefaultMaxFileSize caps a single extracted file size.
	DefaultMaxFileSize int64 = 128 << 20 // 128 MiB
	// DefaultMaxFiles caps the number of extracted entries.
	DefaultMaxFiles int = 10000
)

var (
	ErrUnsupportedFormat = errors.New("unsupported archive format")
	ErrZipSlip           = errors.New("unsafe archive path (zip-slip blocked)")
	ErrSizeLimitExceeded = errors.New("archive extraction size limit exceeded")
	ErrFileLimitExceeded = errors.New("archive file count limit exceeded")
)

// Entry describes one entry inside an archive.
type Entry struct {
	Name           string `json:"name"`
	Size           int64  `json:"size"`
	CompressedSize int64  `json:"compressedSize"`
	IsDir          bool   `json:"isDir"`
	ModTime        string `json:"modTime,omitempty"`
}

// InputFile is a file supplied to Create.
type InputFile struct {
	Name string
	Data []byte
}

// ExtractedFile is a file returned by Extract.
type ExtractedFile struct {
	Name  string
	Data  []byte
	IsDir bool
}

// ExtractOptions bounds extraction against zip-slip and decompression bombs.
type ExtractOptions struct {
	MaxTotalSize int64
	MaxFileSize  int64
	MaxFiles     int
}

func (o ExtractOptions) normalized() ExtractOptions {
	if o.MaxTotalSize <= 0 {
		o.MaxTotalSize = DefaultMaxTotalSize
	}
	if o.MaxFileSize <= 0 {
		o.MaxFileSize = DefaultMaxFileSize
	}
	if o.MaxFiles <= 0 {
		o.MaxFiles = DefaultMaxFiles
	}
	return o
}

// DetectFormat inspects filename and magic bytes to determine the archive format.
func DetectFormat(filename string, data []byte) Format {
	lower := strings.ToLower(strings.TrimSpace(filename))

	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' &&
		((data[2] == 0x03 && data[3] == 0x04) || (data[2] == 0x05 && data[3] == 0x06) || (data[2] == 0x07 && data[3] == 0x08)) {
		return FormatZIP
	}

	if len(data) >= 2 && data[0] == 0x1F && data[1] == 0x8B {
		if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
			return FormatTarGz
		}
		if gzipLooksLikeTar(data) {
			return FormatTarGz
		}
		return FormatGzip
	}

	if looksLikeTar(data) {
		return FormatTAR
	}

	switch {
	case strings.HasSuffix(lower, ".zip"):
		return FormatZIP
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return FormatTarGz
	case strings.HasSuffix(lower, ".tar"):
		return FormatTAR
	case strings.HasSuffix(lower, ".gz"):
		return FormatGzip
	default:
		return FormatUnknown
	}
}

func looksLikeTar(data []byte) bool {
	if len(data) < 512 {
		return false
	}
	// POSIX ustar magic at offset 257.
	if bytes.Equal(data[257:262], []byte("ustar")) {
		return true
	}
	// Fallback: try parsing the first tar header.
	tr := tar.NewReader(bytes.NewReader(data))
	hdr, err := tr.Next()
	return err == nil && hdr != nil && hdr.Name != ""
}

func gzipLooksLikeTar(data []byte) bool {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return false
	}
	defer gr.Close()

	var hdr [512]byte
	n, err := io.ReadFull(gr, hdr[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false
	}
	return n >= 263 && bytes.Equal(hdr[257:262], []byte("ustar"))
}

// SanitizePath validates an archive entry path against directory traversal (zip-slip).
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
	for _, seg := range strings.Split(normalized, "/") {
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

// List returns metadata about entries in an archive without returning file contents.
func List(data []byte, format Format) ([]Entry, error) {
	if format == FormatUnknown {
		format = DetectFormat("", data)
	}
	switch format {
	case FormatZIP:
		return listZIP(data)
	case FormatTAR:
		return listTAR(bytes.NewReader(data))
	case FormatTarGz:
		gr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("invalid gzip header: %w", err)
		}
		defer gr.Close()
		return listTAR(gr)
	case FormatGzip:
		return listGzip(data)
	default:
		return nil, ErrUnsupportedFormat
	}
}

func listZIP(data []byte) ([]Entry, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	entries := make([]Entry, 0, len(zr.File))
	for _, f := range zr.File {
		mod := ""
		if !f.Modified.IsZero() {
			mod = f.Modified.UTC().Format(time.RFC3339)
		}
		entries = append(entries, Entry{
			Name:           f.Name,
			Size:           int64(f.UncompressedSize64),
			CompressedSize: int64(f.CompressedSize64),
			IsDir:          f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/"),
			ModTime:        mod,
		})
	}
	return entries, nil
}

func listTAR(r io.Reader) ([]Entry, error) {
	tr := tar.NewReader(r)
	var entries []Entry
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid tar archive: %w", err)
		}
		if len(entries) >= DefaultMaxFiles {
			return nil, ErrFileLimitExceeded
		}
		mod := ""
		if !hdr.ModTime.IsZero() {
			mod = hdr.ModTime.UTC().Format(time.RFC3339)
		}
		entries = append(entries, Entry{
			Name:           hdr.Name,
			Size:           hdr.Size,
			CompressedSize: hdr.Size,
			IsDir:          hdr.Typeflag == tar.TypeDir,
			ModTime:        mod,
		})
	}
	return entries, nil
}

func listGzip(data []byte) ([]Entry, error) {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid gzip stream: %w", err)
	}
	defer gr.Close()

	limited := io.LimitReader(gr, DefaultMaxTotalSize+1)
	n, err := io.Copy(io.Discard, limited)
	if err != nil {
		return nil, fmt.Errorf("gzip decompression error: %w", err)
	}
	if n > DefaultMaxTotalSize {
		return nil, ErrSizeLimitExceeded
	}

	name := gr.Name
	if name == "" {
		name = "decompressed"
	}
	mod := ""
	if !gr.ModTime.IsZero() {
		mod = gr.ModTime.UTC().Format(time.RFC3339)
	}
	return []Entry{{
		Name:           name,
		Size:           n,
		CompressedSize: int64(len(data)),
		IsDir:          false,
		ModTime:        mod,
	}}, nil
}

// Extract decompresses an archive into memory while enforcing zip-slip and size limits.
func Extract(data []byte, format Format, opts ExtractOptions) ([]ExtractedFile, error) {
	opts = opts.normalized()
	if format == FormatUnknown {
		format = DetectFormat("", data)
	}
	switch format {
	case FormatZIP:
		return extractZIP(data, opts)
	case FormatTAR:
		return extractTAR(bytes.NewReader(data), opts)
	case FormatTarGz:
		gr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("invalid gzip header: %w", err)
		}
		defer gr.Close()
		return extractTAR(gr, opts)
	case FormatGzip:
		return extractGzip(data, opts)
	default:
		return nil, ErrUnsupportedFormat
	}
}

func readBounded(r io.Reader, maxFile, remainingTotal int64) ([]byte, error) {
	capBytes := min(maxFile, remainingTotal)
	if capBytes < 0 {
		return nil, ErrSizeLimitExceeded
	}
	limited := io.LimitReader(r, capBytes+1)
	buf, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(buf)) > capBytes {
		return nil, ErrSizeLimitExceeded
	}
	return buf, nil
}

func extractZIP(data []byte, opts ExtractOptions) ([]ExtractedFile, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("invalid zip archive: %w", err)
	}
	if len(zr.File) > opts.MaxFiles {
		return nil, ErrFileLimitExceeded
	}

	var total int64
	out := make([]ExtractedFile, 0, len(zr.File))

	for _, f := range zr.File {
		isDir := f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/")
		rawName := strings.TrimSuffix(f.Name, "/")
		if isDir && rawName == "" {
			continue
		}
		safeName, err := SanitizePath(rawName)
		if err != nil {
			return nil, err
		}
		// Reject symlinks and special non-regular files in zip archives.
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: symlink %q not allowed", ErrZipSlip, f.Name)
		}
		if f.Mode()&(os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0 {
			return nil, fmt.Errorf("%w: special file %q not allowed", ErrZipSlip, f.Name)
		}
		if isDir {
			out = append(out, ExtractedFile{Name: safeName, IsDir: true})
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("open zip entry %q: %w", safeName, err)
		}
		content, readErr := readBounded(rc, opts.MaxFileSize, opts.MaxTotalSize-total)
		rc.Close()
		if readErr != nil {
			return nil, readErr
		}
		total += int64(len(content))
		out = append(out, ExtractedFile{Name: safeName, Data: content})
	}
	return out, nil
}

func extractTAR(r io.Reader, opts ExtractOptions) ([]ExtractedFile, error) {
	tr := tar.NewReader(r)
	var total int64
	var out []ExtractedFile

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid tar archive: %w", err)
		}
		if len(out) >= opts.MaxFiles {
			return nil, ErrFileLimitExceeded
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return nil, fmt.Errorf("%w: link entry %q not allowed", ErrZipSlip, hdr.Name)
		}

		isDir := hdr.Typeflag == tar.TypeDir || strings.HasSuffix(hdr.Name, "/")
		rawName := strings.TrimSuffix(hdr.Name, "/")
		if rawName == "" || rawName == "." {
			continue
		}
		safeName, err := SanitizePath(rawName)
		if err != nil {
			return nil, err
		}
		if isDir {
			out = append(out, ExtractedFile{Name: safeName, IsDir: true})
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA && hdr.Typeflag != 0 {
			continue
		}

		content, err := readBounded(tr, opts.MaxFileSize, opts.MaxTotalSize-total)
		if err != nil {
			return nil, err
		}
		total += int64(len(content))
		out = append(out, ExtractedFile{Name: safeName, Data: content})
	}
	return out, nil
}

func extractGzip(data []byte, opts ExtractOptions) ([]ExtractedFile, error) {
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid gzip stream: %w", err)
	}
	defer gr.Close()

	content, err := readBounded(gr, opts.MaxFileSize, opts.MaxTotalSize)
	if err != nil {
		return nil, err
	}

	name := gr.Name
	if name == "" {
		name = "decompressed"
	} else {
		safeName, err := SanitizePath(path.Base(strings.ReplaceAll(name, "\\", "/")))
		if err != nil {
			name = "decompressed"
		} else {
			name = safeName
		}
	}
	return []ExtractedFile{{Name: name, Data: content}}, nil
}

// Create builds a new archive in the requested format.
func Create(files []InputFile, format Format) ([]byte, error) {
	if len(files) == 0 {
		return nil, errors.New("at least one file is required")
	}

	sanitized := make([]InputFile, 0, len(files))
	for _, f := range files {
		clean, err := SanitizePath(f.Name)
		if err != nil {
			return nil, err
		}
		sanitized = append(sanitized, InputFile{Name: clean, Data: f.Data})
	}

	switch format {
	case FormatZIP:
		return createZIP(sanitized)
	case FormatTAR:
		return createTAR(sanitized)
	case FormatTarGz:
		tarBytes, err := createTAR(sanitized)
		if err != nil {
			return nil, err
		}
		return createGzipSingle("archive.tar", tarBytes)
	case FormatGzip:
		if len(sanitized) != 1 {
			return nil, errors.New("gzip format supports exactly one input file (use tar.gz for multiple files)")
		}
		return createGzipSingle(sanitized[0].Name, sanitized[0].Data)
	default:
		return nil, ErrUnsupportedFormat
	}
}

func createZIP(files []InputFile) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	now := time.Now().UTC()

	for _, f := range files {
		hdr := &zip.FileHeader{
			Name:     f.Name,
			Method:   zip.Deflate,
			Modified: now,
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			zw.Close()
			return nil, err
		}
		if _, err := w.Write(f.Data); err != nil {
			zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func createTAR(files []InputFile) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	now := time.Now().UTC()

	for _, f := range files {
		hdr := &tar.Header{
			Name:    f.Name,
			Mode:    0o644,
			Size:    int64(len(f.Data)),
			ModTime: now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			tw.Close()
			return nil, err
		}
		if _, err := tw.Write(f.Data); err != nil {
			tw.Close()
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func createGzipSingle(name string, data []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	gw.Name = path.Base(name)
	gw.ModTime = time.Now().UTC()
	if _, err := gw.Write(data); err != nil {
		gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
