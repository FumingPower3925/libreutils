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
)

// CreatableFormats lists the formats Create can write. bzip2 is read-only
// because the standard library has no bzip2 compressor.
func CreatableFormats() []Format {
	return []Format{FormatZIP, FormatTarGz, FormatTAR, FormatGzip}
}

// Create builds a new archive in the requested format. File names are
// validated against traversal; repeated names are made unique by adding a
// numeric suffix, so no input is silently dropped.
func Create(files []InputFile, format Format) ([]byte, error) {
	if len(files) == 0 {
		return nil, errors.New("at least one file is required")
	}

	sanitized := make([]InputFile, 0, len(files))
	taken := make(map[string]bool, len(files))
	for _, f := range files {
		clean, err := safeName(f.Name)
		if err != nil {
			return nil, err
		}
		clean = uniqueName(clean, taken)
		taken[clean] = true
		sanitized = append(sanitized, InputFile{Name: clean, Data: f.Data})
	}

	now := time.Now().UTC().Truncate(time.Second)
	var buf bytes.Buffer
	var err error
	switch format {
	case FormatZIP:
		err = writeZIP(&buf, sanitized, now)
	case FormatTAR:
		err = writeTAR(&buf, sanitized, now)
	case FormatTarGz:
		// Stream the tar straight into the compressor instead of building
		// the whole uncompressed archive in memory first.
		gw := gzip.NewWriter(&buf)
		if err = writeTAR(gw, sanitized, now); err == nil {
			err = gw.Close()
		}
	case FormatGzip:
		if len(sanitized) != 1 {
			return nil, errors.New("gzip holds exactly one file (use tar.gz for several)")
		}
		err = writeGzip(&buf, sanitized[0], now)
	default:
		return nil, fmt.Errorf("%w: cannot create %q archives", ErrUnsupportedFormat, format)
	}
	if err != nil {
		return nil, fmt.Errorf("create %s archive: %w", format, err)
	}
	return buf.Bytes(), nil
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

func writeZIP(w io.Writer, files []InputFile, now time.Time) error {
	zw := zip.NewWriter(w)
	for _, f := range files {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		if _, err := fw.Write(f.Data); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeTAR(w io.Writer, files []InputFile, now time.Time) error {
	tw := tar.NewWriter(w)
	for _, f := range files {
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     f.Name,
			Mode:     0o644,
			Size:     int64(len(f.Data)),
			ModTime:  now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(f.Data); err != nil {
			return err
		}
	}
	return tw.Close()
}

func writeGzip(w io.Writer, f InputFile, now time.Time) error {
	gw := gzip.NewWriter(w)
	// The gzip header can only store Latin-1 names; leave it out otherwise
	// rather than fail the whole archive.
	if name := baseName(f.Name); isLatin1(name) {
		gw.Name = name
	}
	gw.ModTime = now
	if _, err := gw.Write(f.Data); err != nil {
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
