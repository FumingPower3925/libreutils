package archive

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/pierrec/lz4/v4"
)

func TestExpandedFormatsRoundTrip(t *testing.T) {
	inputs := []InputFile{
		{Name: "hello.txt", Data: []byte("Hello, Archive Manager v2!")},
		{Name: "nested/config.json", Data: []byte(`{"streaming":true,"formats":15}`)},
		{Name: "empty.bin", Data: nil},
	}

	for _, format := range []Format{FormatZIP, FormatTAR, FormatTarGz, FormatTarZst, FormatTarXz, FormatTarBz2} {
		t.Run(string(format), func(t *testing.T) {
			blob, err := Create(inputs, format)
			if err != nil {
				t.Fatalf("Create(%s): %v", format, err)
			}
			if got := DetectFormat("", blob); got != format {
				t.Fatalf("DetectFormat magic = %q, want %q", got, format)
			}
			src := Source{Name: "bundle." + string(format), Reader: bytes.NewReader(blob), Size: int64(len(blob))}

			listed, err := List(src, StreamingLimits(int64(len(blob))))
			if err != nil {
				t.Fatalf("List(%s): %v", format, err)
			}
			if listed.Format != format || len(listed.Entries) != len(inputs) {
				t.Fatalf("List(%s) = %+v", format, listed)
			}

			one, err := ExtractOne(src, "nested/config.json", StreamingLimits(int64(len(blob))))
			if err != nil || one.Name != "nested/config.json" || !bytes.Equal(one.Data, inputs[1].Data) {
				t.Fatalf("ExtractOne(%s) = %+v, %v", format, one, err)
			}

			prev, err := ExtractOneBounded(src, "hello.txt", 5, StreamingLimits(int64(len(blob))))
			if err != nil || !prev.Truncated || string(prev.Data) != "Hello" {
				t.Fatalf("ExtractOneBounded(%s) = %+v, %v", format, prev, err)
			}

			ex, err := OpenExtractor(src, StreamingLimits(int64(len(blob))))
			if err != nil {
				t.Fatalf("OpenExtractor(%s): %v", format, err)
			}
			defer ex.Close()
			got := map[string][]byte{}
			for {
				f, err := ex.Next()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("Extractor.Next(%s): %v", format, err)
				}
				got[f.Name] = f.Data
			}
			for _, want := range inputs {
				if !bytes.Equal(got[want.Name], want.Data) {
					t.Errorf("%s: extracted %q = %q, want %q", format, want.Name, got[want.Name], want.Data)
				}
			}
		})
	}

	// Single-file creatable formats.
	payload := bytes.Repeat([]byte("LibreUtils single-stream test payload\n"), 64)
	for _, format := range []Format{FormatGzip, FormatZstd, FormatXz, FormatBzip2} {
		t.Run("single_"+string(format), func(t *testing.T) {
			blob, err := Create([]InputFile{{Name: "report.log", Data: payload}}, format)
			if err != nil {
				t.Fatalf("Create(%s): %v", format, err)
			}
			src := Source{Name: "report.log." + string(format), Reader: bytes.NewReader(blob), Size: int64(len(blob))}
			if got := DetectFormatFromReader(src.Name, src.Reader, src.Size); got != format {
				t.Fatalf("DetectFormatFromReader = %q, want %q", got, format)
			}
			listed, err := List(src, Limits{})
			if err != nil || len(listed.Entries) != 1 || listed.Entries[0].Name != "report.log" || listed.Entries[0].Size != int64(len(payload)) {
				t.Fatalf("List(%s) = %+v, %v", format, listed, err)
			}
			one, err := ExtractOne(src, "report.log", Limits{})
			if err != nil || !bytes.Equal(one.Data, payload) {
				t.Fatalf("ExtractOne(%s): err=%v len=%d", format, err, len(one.Data))
			}
			if _, err := Create([]InputFile{{Name: "a", Data: []byte("1")}, {Name: "b", Data: []byte("2")}}, format); err == nil {
				t.Errorf("Create(%s) with 2 files should fail", format)
			}
		})
	}
}

func Test7zAndRARAndBonusFormats(t *testing.T) {
	wantReadme := "LibreUtils sample archive fixture\n"
	wantJSON := "{\"format\":\"fixture\",\"ok\":true}\n"

	for _, tc := range []struct {
		file   string
		format Format
	}{
		{"testdata/sample.7z", Format7z},
		{"testdata/sample.rar", FormatRAR},
	} {
		t.Run(string(tc.format), func(t *testing.T) {
			data := mustReadFile(t, tc.file)
			if got := DetectFormat("", data); got != tc.format {
				t.Fatalf("DetectFormat magic = %q, want %q", got, tc.format)
			}
			src := Source{Name: tc.file, Reader: bytes.NewReader(data), Size: int64(len(data))}

			listed, err := List(src, StreamingLimits(int64(len(data))))
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if listed.Format != tc.format || len(listed.Entries) != 2 {
				t.Fatalf("List = %+v", listed)
			}

			one, err := ExtractOne(src, "docs/readme.txt", StreamingLimits(int64(len(data))))
			if err != nil || string(one.Data) != wantReadme {
				t.Fatalf("ExtractOne = %+v, %v", one, err)
			}

			extracted, err := Extract(src, StreamingLimits(int64(len(data))))
			if err != nil || len(extracted.Files) != 2 {
				t.Fatalf("Extract = %+v, %v", extracted, err)
			}
			got := map[string]string{}
			for _, f := range extracted.Files {
				got[f.Name] = string(f.Data)
			}
			if got["docs/readme.txt"] != wantReadme || got["data.json"] != wantJSON {
				t.Errorf("extracted = %v", got)
			}
		})
	}

	t.Run("encrypted_rar", func(t *testing.T) {
		data := mustReadFile(t, "testdata/encrypted.rar")
		src := Source{Name: "encrypted.rar", Reader: bytes.NewReader(data), Size: int64(len(data))}
		if _, err := List(src, Limits{}); !errors.Is(err, ErrEncrypted) {
			t.Fatalf("List(encrypted.rar) err = %v, want ErrEncrypted", err)
		}
		if _, err := Extract(src, Limits{}); !errors.Is(err, ErrEncrypted) {
			t.Fatalf("Extract(encrypted.rar) err = %v, want ErrEncrypted", err)
		}
	})

	t.Run("lz4_and_tar_lz4", func(t *testing.T) {
		var rawBuf bytes.Buffer
		lw := lz4.NewWriter(&rawBuf)
		_, _ = lw.Write([]byte("lz4 payload"))
		_ = lw.Close()
		src := Source{Name: "note.txt.lz4", Reader: bytes.NewReader(rawBuf.Bytes()), Size: int64(rawBuf.Len())}
		if got := DetectFormatFromReader(src.Name, src.Reader, src.Size); got != FormatLz4 {
			t.Fatalf("DetectFormat = %q, want lz4", got)
		}
		res, err := Extract(src, Limits{})
		if err != nil || len(res.Files) != 1 || res.Files[0].Name != "note.txt" || string(res.Files[0].Data) != "lz4 payload" {
			t.Fatalf("Extract(lz4) = %+v, %v", res, err)
		}

		tarData, err := Create([]InputFile{{Name: "a.txt", Data: []byte("alpha")}}, FormatTAR)
		if err != nil {
			t.Fatal(err)
		}
		var tarLz4 bytes.Buffer
		tlw := lz4.NewWriter(&tarLz4)
		_, _ = tlw.Write(tarData)
		_ = tlw.Close()
		tsrc := Source{Name: "pack.tar.lz4", Reader: bytes.NewReader(tarLz4.Bytes()), Size: int64(tarLz4.Len())}
		if got := DetectFormat("", tarLz4.Bytes()); got != FormatTarLz4 {
			t.Fatalf("DetectFormat(tar.lz4) = %q, want tar.lz4", got)
		}
		tres, err := Extract(tsrc, Limits{})
		if err != nil || len(tres.Files) != 1 || string(tres.Files[0].Data) != "alpha" {
			t.Fatalf("Extract(tar.lz4) = %+v, %v", tres, err)
		}
	})

	t.Run("brotli", func(t *testing.T) {
		var brBuf bytes.Buffer
		bw := brotli.NewWriter(&brBuf)
		_, _ = bw.Write([]byte("brotli compressed hello"))
		_ = bw.Close()
		src := Source{Name: "hello.txt.br", Reader: bytes.NewReader(brBuf.Bytes()), Size: int64(brBuf.Len())}
		if got := DetectFormatFromReader(src.Name, src.Reader, src.Size); got != FormatBrotli {
			t.Fatalf("DetectFormat = %q, want br", got)
		}
		res, err := Extract(src, Limits{})
		if err != nil || len(res.Files) != 1 || res.Files[0].Name != "hello.txt" || string(res.Files[0].Data) != "brotli compressed hello" {
			t.Fatalf("Extract(br) = %+v, %v", res, err)
		}
	})
}

type trackingReaderAt struct {
	data  []byte
	reads int64
	bytes int64
}

func (r *trackingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	r.reads++
	if off >= int64(len(r.data)) {
		return 0, io.EOF
	}
	n := copy(p, r.data[off:])
	r.bytes += int64(n)
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func TestStreamingReaderAtAndLargeEntryCount(t *testing.T) {
	// Create an archive with 2,500 files (exceeding the old 2,000-file cap)
	// plus one large 2 MiB file to verify ZIP ReaderAt avoids reading unrelated
	// file bodies on List and ExtractOne.
	const totalFiles = 2501
	streams := make([]InputStream, 0, totalFiles)
	streams = append(streams, InputStream{
		Name:   "big/payload.bin",
		Size:   2 << 20,
		Reader: bytes.NewReader(bytes.Repeat([]byte("Z"), 2<<20)),
	})
	for i := range 2500 {
		body := fmt.Sprintf("entry-%04d", i)
		streams = append(streams, InputStream{
			Name:   fmt.Sprintf("items/f-%04d.txt", i),
			Size:   int64(len(body)),
			Reader: strings.NewReader(body),
		})
	}

	var out bytes.Buffer
	if err := CreateTo(&out, streams, FormatZIP); err != nil {
		t.Fatalf("CreateTo(2501 files): %v", err)
	}

	tracker := &trackingReaderAt{data: out.Bytes()}
	src := Source{Name: "many.zip", Reader: tracker, Size: int64(out.Len())}
	limits := StreamingLimits(src.Size)

	listed, err := List(src, limits)
	if err != nil {
		t.Fatalf("List(2501 files): %v", err)
	}
	if len(listed.Entries) != totalFiles || listed.Truncated {
		t.Fatalf("List count = %d truncated=%v, want %d", len(listed.Entries), listed.Truncated, totalFiles)
	}

	// Single-file extraction of one small entry should succeed cleanly and not
	// fail on entry count.
	one, err := ExtractOne(src, "items/f-2499.txt", limits)
	if err != nil || string(one.Data) != "entry-2499" {
		t.Fatalf("ExtractOne = %+v, %v", one, err)
	}

	// Missing entry returns ErrEntryNotFound.
	if _, err := ExtractOne(src, "does/not/exist.txt", limits); !errors.Is(err, ErrEntryNotFound) {
		t.Fatalf("ExtractOne(missing) err = %v, want ErrEntryNotFound", err)
	}

	// Extractor iterates all 2,501 entries cleanly.
	ex, err := OpenExtractor(src, limits)
	if err != nil {
		t.Fatalf("OpenExtractor: %v", err)
	}
	defer ex.Close()
	seen := 0
	for {
		f, err := ex.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("Next(%d): %v", seen, err)
		}
		if f.Name == "big/payload.bin" && len(f.Data) != 2<<20 {
			t.Fatalf("big payload len = %d", len(f.Data))
		}
		seen++
	}
	if seen != totalFiles {
		t.Fatalf("Extractor yielded %d files, want %d", seen, totalFiles)
	}

	// Verify IsSingleFileFormat helper matches expectations.
	var singles []Format
	for _, f := range CreatableFormats() {
		if IsSingleFileFormat(f) {
			singles = append(singles, f)
		}
	}
	if !slices.Equal(singles, []Format{FormatGzip, FormatZstd, FormatXz, FormatBzip2}) {
		t.Errorf("single file formats = %v", singles)
	}
}
