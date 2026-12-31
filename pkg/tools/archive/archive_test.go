package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestRoundTripFormats(t *testing.T) {
	inputs := []InputFile{
		{Name: "hello.txt", Data: []byte("Hello, LibreUtils!")},
		{Name: "nested/data.json", Data: []byte(`{"privacy":true,"zeroNpm":true}`)},
	}

	for _, format := range []Format{FormatZIP, FormatTAR, FormatTarGz} {
		t.Run(string(format), func(t *testing.T) {
			blob, err := Create(inputs, format)
			if err != nil {
				t.Fatalf("Create(%s): %v", format, err)
			}
			if detected := DetectFormat("test."+string(format), blob); detected != format {
				t.Fatalf("DetectFormat = %q, want %q", detected, format)
			}

			entries, err := List(blob, format)
			if err != nil {
				t.Fatalf("List(%s): %v", format, err)
			}
			if len(entries) != 2 {
				t.Fatalf("List count = %d, want 2", len(entries))
			}

			extracted, err := Extract(blob, format, ExtractOptions{})
			if err != nil {
				t.Fatalf("Extract(%s): %v", format, err)
			}
			if len(extracted) != 2 {
				t.Fatalf("Extract count = %d, want 2", len(extracted))
			}
			for i, want := range inputs {
				if extracted[i].Name != want.Name {
					t.Errorf("entry[%d].Name = %q, want %q", i, extracted[i].Name, want.Name)
				}
				if !bytes.Equal(extracted[i].Data, want.Data) {
					t.Errorf("entry[%d].Data = %q, want %q", i, extracted[i].Data, want.Data)
				}
			}
		})
	}

	t.Run("gz", func(t *testing.T) {
		single := []InputFile{{Name: "notes.txt", Data: bytes.Repeat([]byte("compress me "), 200)}}
		blob, err := Create(single, FormatGzip)
		if err != nil {
			t.Fatalf("Create(gz): %v", err)
		}
		if detected := DetectFormat("notes.txt.gz", blob); detected != FormatGzip {
			t.Fatalf("DetectFormat = %q, want gz", detected)
		}
		entries, err := List(blob, FormatGzip)
		if err != nil || len(entries) != 1 || entries[0].Size != int64(len(single[0].Data)) {
			t.Fatalf("List(gz) = %+v, err=%v", entries, err)
		}
		extracted, err := Extract(blob, FormatGzip, ExtractOptions{})
		if err != nil || len(extracted) != 1 || !bytes.Equal(extracted[0].Data, single[0].Data) {
			t.Fatalf("Extract(gz) mismatch: err=%v", err)
		}
	})
}

func TestZipSlipBlocked(t *testing.T) {
	badPaths := []string{
		"../evil.txt",
		"foo/../../evil.txt",
		"/etc/passwd",
		`C:\Windows\win.ini`,
		"a\x00b.txt",
	}

	for _, p := range badPaths {
		if _, err := SanitizePath(p); !errors.Is(err, ErrZipSlip) {
			t.Errorf("SanitizePath(%q) err = %v, want ErrZipSlip", p, err)
		}

		var zbuf bytes.Buffer
		zw := zip.NewWriter(&zbuf)
		w, err := zw.Create(p)
		if err != nil {
			t.Fatalf("zip create %q: %v", p, err)
		}
		_, _ = w.Write([]byte("pwn"))
		_ = zw.Close()

		_, err = Extract(zbuf.Bytes(), FormatZIP, ExtractOptions{})
		if !errors.Is(err, ErrZipSlip) {
			t.Errorf("ZIP Extract(%q) err = %v, want ErrZipSlip", p, err)
		}

		// Standard USTAR tar headers are NUL-terminated C strings, so skip raw NUL in tar header test.
		if bytes.Contains([]byte(p), []byte{0}) {
			continue
		}
		var tbuf bytes.Buffer
		tw := tar.NewWriter(&tbuf)
		_ = tw.WriteHeader(&tar.Header{Name: p, Mode: 0o644, Size: 3})
		_, _ = tw.Write([]byte("pwn"))
		_ = tw.Close()

		_, err = Extract(tbuf.Bytes(), FormatTAR, ExtractOptions{})
		if !errors.Is(err, ErrZipSlip) {
			t.Errorf("TAR Extract(%q) err = %v, want ErrZipSlip", p, err)
		}
	}

	// Symlink inside tar must also be blocked.
	var symBuf bytes.Buffer
	tw := tar.NewWriter(&symBuf)
	_ = tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd", Mode: 0o777})
	_ = tw.Close()
	if _, err := Extract(symBuf.Bytes(), FormatTAR, ExtractOptions{}); !errors.Is(err, ErrZipSlip) {
		t.Fatalf("TAR symlink err = %v, want ErrZipSlip", err)
	}
}

func TestZipSymlinkBlocked(t *testing.T) {
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	hdr := &zip.FileHeader{
		Name:   "evil-link",
		Method: zip.Store,
	}
	hdr.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatalf("zip create symlink header: %v", err)
	}
	_, _ = w.Write([]byte("/etc/passwd"))
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}

	if _, err := Extract(zbuf.Bytes(), FormatZIP, ExtractOptions{}); !errors.Is(err, ErrZipSlip) {
		t.Fatalf("ZIP symlink err = %v, want ErrZipSlip", err)
	}
}

func TestSizeCapProtection(t *testing.T) {
	big := bytes.Repeat([]byte("A"), 4096)
	blob, err := Create([]InputFile{{Name: "big.bin", Data: big}}, FormatZIP)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := Extract(blob, FormatZIP, ExtractOptions{MaxTotalSize: 1024}); !errors.Is(err, ErrSizeLimitExceeded) {
		t.Fatalf("expected ErrSizeLimitExceeded for MaxTotalSize, got %v", err)
	}
	if _, err := Extract(blob, FormatZIP, ExtractOptions{MaxFileSize: 512}); !errors.Is(err, ErrSizeLimitExceeded) {
		t.Fatalf("expected ErrSizeLimitExceeded for MaxFileSize, got %v", err)
	}

	multi, err := Create([]InputFile{
		{Name: "a.txt", Data: []byte("1")},
		{Name: "b.txt", Data: []byte("2")},
		{Name: "c.txt", Data: []byte("3")},
	}, FormatZIP)
	if err != nil {
		t.Fatalf("Create multi: %v", err)
	}
	if _, err := Extract(multi, FormatZIP, ExtractOptions{MaxFiles: 2}); !errors.Is(err, ErrFileLimitExceeded) {
		t.Fatalf("expected ErrFileLimitExceeded, got %v", err)
	}
}
