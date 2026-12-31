package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	dsbzip2 "github.com/dsnet/compress/bzip2"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// CreatableFormats lists the formats Create and CreateTo can write.
func CreatableFormats() []Format {
	return []Format{
		FormatZIP,
		FormatTarGz,
		FormatTarZst,
		FormatTarXz,
		FormatTarBz2,
		FormatTAR,
		FormatGzip,
		FormatZstd,
		FormatXz,
		FormatBzip2,
	}
}

// IsSingleFileFormat reports whether format wraps exactly one file.
func IsSingleFileFormat(format Format) bool {
	switch format {
	case FormatGzip, FormatZstd, FormatXz, FormatBzip2:
		return true
	default:
		return false
	}
}

// Create builds a new archive in memory in the requested format. File names
// are validated against traversal; repeated names are made unique by adding a
// numeric suffix, so no input is silently dropped.
func Create(files []InputFile, format Format) ([]byte, error) {
	streams := make([]InputStream, len(files))
	for i, f := range files {
		streams[i] = InputStream{
			Name:   f.Name,
			Size:   int64(len(f.Data)),
			Reader: bytes.NewReader(f.Data),
		}
	}
	var buf bytes.Buffer
	if err := CreateTo(&buf, streams, format); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CreateTo streams files into w in the requested archive format using a
// bounded copy buffer so large files never need to be held completely in RAM.
func CreateTo(w io.Writer, files []InputStream, format Format) error {
	if len(files) == 0 {
		return errors.New("at least one file is required")
	}

	sanitized := make([]InputStream, 0, len(files))
	taken := make(map[string]bool, len(files))
	for _, f := range files {
		clean, err := safeName(f.Name)
		if err != nil {
			return err
		}
		clean = uniqueName(clean, taken)
		taken[clean] = true
		r := f.Reader
		if r == nil {
			r = bytes.NewReader(nil)
		}
		sanitized = append(sanitized, InputStream{Name: clean, Size: max(f.Size, 0), Reader: r})
	}

	now := time.Now().UTC().Truncate(time.Second)
	buf := make([]byte, streamBufSize)
	var err error

	switch format {
	case FormatZIP:
		err = writeZIPStreams(w, sanitized, now, buf)
	case FormatTAR:
		err = writeTARStreams(w, sanitized, now, buf)
	case FormatTarGz:
		gw := gzip.NewWriter(w)
		if err = writeTARStreams(gw, sanitized, now, buf); err == nil {
			err = gw.Close()
		}
	case FormatTarZst:
		var zw *zstd.Encoder
		zw, err = zstd.NewWriter(w, zstd.WithEncoderConcurrency(1))
		if err == nil {
			if err = writeTARStreams(zw, sanitized, now, buf); err == nil {
				err = zw.Close()
			} else {
				_ = zw.Close()
			}
		}
	case FormatTarXz:
		var xw *xz.Writer
		xw, err = xz.NewWriter(w)
		if err == nil {
			if err = writeTARStreams(xw, sanitized, now, buf); err == nil {
				err = xw.Close()
			}
		}
	case FormatTarBz2:
		var bw *dsbzip2.Writer
		bw, err = dsbzip2.NewWriter(w, &dsbzip2.WriterConfig{Level: dsbzip2.DefaultCompression})
		if err == nil {
			if err = writeTARStreams(bw, sanitized, now, buf); err == nil {
				err = bw.Close()
			}
		}
	case FormatGzip:
		if len(sanitized) != 1 {
			return errors.New("gzip holds exactly one file (use tar.gz for several)")
		}
		err = writeGzipStream(w, sanitized[0], now, buf)
	case FormatZstd:
		if len(sanitized) != 1 {
			return errors.New("zstd holds exactly one file (use tar.zst for several)")
		}
		var zw *zstd.Encoder
		zw, err = zstd.NewWriter(w, zstd.WithEncoderConcurrency(1))
		if err == nil {
			if _, err = io.CopyBuffer(zw, sanitized[0].Reader, buf); err == nil {
				err = zw.Close()
			} else {
				_ = zw.Close()
			}
		}
	case FormatXz:
		if len(sanitized) != 1 {
			return errors.New("xz holds exactly one file (use tar.xz for several)")
		}
		var xw *xz.Writer
		xw, err = xz.NewWriter(w)
		if err == nil {
			if _, err = io.CopyBuffer(xw, sanitized[0].Reader, buf); err == nil {
				err = xw.Close()
			}
		}
	case FormatBzip2:
		if len(sanitized) != 1 {
			return errors.New("bzip2 holds exactly one file (use tar.bz2 for several)")
		}
		var bw *dsbzip2.Writer
		bw, err = dsbzip2.NewWriter(w, &dsbzip2.WriterConfig{Level: dsbzip2.DefaultCompression})
		if err == nil {
			if _, err = io.CopyBuffer(bw, sanitized[0].Reader, buf); err == nil {
				err = bw.Close()
			}
		}
	default:
		return fmt.Errorf("%w: cannot create %q archives", ErrUnsupportedFormat, format)
	}
	if err != nil {
		return fmt.Errorf("create %s archive: %w", format, err)
	}
	return nil
}

// uniqueName returns name, or name with " (n)" inserted before its extension
// when name is already taken.
func uniqueName(name string, taken map[string]bool) string {
	if !taken[name] {
		return name
	}
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, n, ext)
		if !taken[candidate] {
			return candidate
		}
	}
}

func writeZIPStreams(w io.Writer, files []InputStream, now time.Time, buf []byte) error {
	zw := zip.NewWriter(w)
	for _, f := range files {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		if _, err := io.CopyBuffer(fw, f.Reader, buf); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeTARStreams(w io.Writer, files []InputStream, now time.Time, buf []byte) error {
	tw := tar.NewWriter(w)
	for _, f := range files {
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     f.Name,
			Mode:     0o644,
			Size:     f.Size,
			ModTime:  now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := io.CopyBuffer(tw, io.LimitReader(f.Reader, f.Size), buf); err != nil {
			return err
		}
	}
	return tw.Close()
}

func writeGzipStream(w io.Writer, f InputStream, now time.Time, buf []byte) error {
	gw := gzip.NewWriter(w)
	// The gzip header can only store Latin-1 names; leave it out otherwise
	// rather than fail the whole archive.
	if name := baseName(f.Name); isLatin1(name) {
		gw.Name = name
	}
	gw.ModTime = now
	if _, err := io.CopyBuffer(gw, f.Reader, buf); err != nil {
		return err
	}
	return gw.Close()
}

func isLatin1(s string) bool {
	for _, r := range s {
		if r == 0 || r > 0xFF {
			return false
		}
	}
	return true
}
