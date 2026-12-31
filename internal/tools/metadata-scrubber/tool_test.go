package metadatascrubber

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	engine "github.com/FumingPower3925/libreutils/pkg/tools/metadatascrubber"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPage(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`id="ms-drop"`, `multiple`, `id="ms-results"`, `id="ms-summary-panel"`,
		`id="ms-inspector"`, `id="ms-download-all"`, `id="ms-single"`, `<dialog`, `id="ms-dialog"`, `id="ms-inspector-close"`, "HEIC, AVIF", "DOCX, XLSX, PPTX", "MKV, WebM", "FLAC, OGG",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	if strings.Contains(html, "up to 256 MiB") {
		t.Error("the page still claims a 256 MiB cap")
	}
}

// jsReport is a report in the shape the WebAssembly module hands to the page.
type jsReport struct {
	Format        string                 `json:"format"`
	OriginalSize  int                    `json:"originalSize"`
	ScrubbedSize  int                    `json:"scrubbedSize"`
	FieldsRemoved []string               `json:"fieldsRemoved"`
	Entries       []engine.MetadataEntry `json:"entries"`
	Kept          []string               `json:"kept"`
	KeptEntries   []engine.MetadataEntry `json:"keptEntries"`
	Warnings      []string               `json:"warnings"`
	Complete      bool                   `json:"complete"`
	Incomplete    bool                   `json:"incomplete"`
}

func fromEngine(r engine.Report) jsReport {
	return jsReport{
		Format: string(r.Format), OriginalSize: r.OriginalSize, ScrubbedSize: r.ScrubbedSize,
		FieldsRemoved: append([]string{}, r.FieldsRemoved...), Entries: append([]engine.MetadataEntry{}, r.Entries...),
		Kept: append([]string{}, r.Kept...), KeptEntries: append([]engine.MetadataEntry{}, r.KeptEntries...),
		Warnings: append([]string{}, r.Warnings...), Complete: r.Complete, Incomplete: r.Incomplete(),
	}
}

// The page must never present a file as clean, or in green, when the engine
// reported that something stayed behind.
func TestScriptNeverCallsAnIncompleteResultClean(t *testing.T) {
	const golden = "../../../pkg/tools/metadatascrubber/testdata/golden/"
	inputs, err := filepath.Glob(golden + "*")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var reports []jsReport
	formats := map[string]bool{}
	for _, input := range inputs {
		if strings.Contains(filepath.Base(input), ".scrubbed.") || strings.HasSuffix(input, ".json") || strings.HasSuffix(input, ".md") {
			continue
		}
		data, err := os.ReadFile(input)
		if err != nil {
			t.Fatal(err)
		}
		_, report, err := engine.Scrub(data)
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		names = append(names, filepath.Base(input))
		reports = append(reports, fromEngine(report))
		formats[string(report.Format)] = true
	}
	if len(reports) < 10 {
		t.Fatalf("only %d golden files were found", len(reports))
	}
	goldenCount := len(reports)

	// Reports that contradict themselves must still be read cautiously.
	synthetic := []jsReport{
		{Format: "pdf", FieldsRemoved: []string{}, Entries: []engine.MetadataEntry{}, Kept: []string{}, Warnings: []string{"left behind"}, Complete: true},
		{Format: "pdf", FieldsRemoved: []string{"/Title"}, Entries: []engine.MetadataEntry{{Category: "Document", Tag: "/Title", Value: "Secret"}}, Kept: []string{}, Warnings: []string{}, Complete: true, Incomplete: true},
		{Format: "mp4", FieldsRemoved: []string{"moov/udta"}, Entries: []engine.MetadataEntry{}, Kept: []string{}, Warnings: []string{}, Complete: false},
		{Format: "jpeg", FieldsRemoved: []string{}, Entries: []engine.MetadataEntry{}, Kept: []string{"EXIF Orientation"}, Warnings: []string{}, Complete: true},
		{Format: "jpeg", FieldsRemoved: []string{"APP1 (EXIF)"}, Entries: []engine.MetadataEntry{{Category: "Camera", Tag: "Make", Value: "Leica"}}, Kept: []string{}, Warnings: []string{}, Complete: true},
	}
	wantSynthetic := []string{"partial", "partial", "partial", "clean", "cleaned"}
	reports = append(reports, synthetic...)

	var response struct {
		FormatLabels map[string]string `json:"formatLabels"`
		Described    []struct {
			State    string `json:"state"`
			Kind     string `json:"kind"`
			Headline string `json:"headline"`
		} `json:"described"`
		Tallied   [][]string `json:"tallied"`
		ZipBase64 string     `json:"zipBase64"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"reports": reports,
		"tallies": [][]string{{}, {"a"}, {"XMP packet", "/Title", "XMP packet", "XMP packet", "/Author", "/Title"}},
		"zipFiles": []map[string]string{
			{"name": "scrubbed-photo.jpg", "text": "clean-jpeg-bytes"},
			{"name": "scrubbed-photo.jpg", "text": "duplicate-name-bytes"},
			{"name": "scrubbed-notes-ü.pdf", "text": "%PDF-1.7 clean"},
		},
	}, &response)

	allFormats := []engine.Format{
		engine.FormatJPEG, engine.FormatPNG, engine.FormatWebP, engine.FormatGIF, engine.FormatSVG,
		engine.FormatTIFF, engine.FormatHEIC, engine.FormatAVIF, engine.FormatMP4, engine.FormatMKV,
		engine.FormatWebM, engine.FormatMP3, engine.FormatWAV, engine.FormatFLAC, engine.FormatOGG,
		engine.FormatPDF, engine.FormatDOCX, engine.FormatXLSX, engine.FormatPPTX,
		engine.FormatODT, engine.FormatODS, engine.FormatODP,
	}
	for _, format := range allFormats {
		if response.FormatLabels[string(format)] == "" {
			t.Errorf("format %q has no label in the script", format)
		}
	}
	for _, format := range []engine.Format{engine.FormatJPEG, engine.FormatPNG, engine.FormatWebP, engine.FormatMP4, engine.FormatMP3, engine.FormatWAV, engine.FormatPDF} {
		if !formats[string(format)] {
			t.Errorf("no golden file of format %q took part in this test", format)
		}
	}

	states := map[string]int{}
	for i, got := range response.Described {
		report := reports[i]
		name := "synthetic report"
		if i < goldenCount {
			name = names[i]
		} else if got.State != wantSynthetic[i-goldenCount] {
			t.Errorf("synthetic report %d is shown as %q, want %q", i-goldenCount, got.State, wantSynthetic[i-goldenCount])
		}
		states[got.State]++

		troubled := report.Incomplete || !report.Complete || len(report.Warnings) > 0
		switch {
		case troubled && (got.State != "partial" || got.Kind != "warn"):
			t.Errorf("%s: something stayed behind, but the page shows %q in %q", name, got.State, got.Kind)
		case !troubled && len(report.FieldsRemoved) == 0 && len(report.Entries) == 0 && (got.State != "clean" || got.Kind != "ok"):
			t.Errorf("%s: nothing was found, but the page shows %q in %q", name, got.State, got.Kind)
		case !troubled && (len(report.FieldsRemoved) > 0 || len(report.Entries) > 0) && (got.State != "cleaned" || got.Kind != "ok"):
			t.Errorf("%s: everything was removed, but the page shows %q in %q", name, got.State, got.Kind)
		}
		if troubled && strings.Contains(strings.ToLower(got.Headline), "nothing to remove") {
			t.Errorf("%s: headline %q hides that something stayed behind", name, got.Headline)
		}
		if got.Headline == "" {
			t.Errorf("%s: no headline", name)
		}
	}
	for _, state := range []string{"clean", "cleaned", "partial"} {
		if states[state] == 0 {
			t.Errorf("no report was shown as %q", state)
		}
	}

	wantTallies := [][]string{{}, {"a"}, {"XMP packet (×3)", "/Title (×2)", "/Author"}}
	for i, want := range wantTallies {
		if !slices.Equal(response.Tallied[i], want) {
			t.Errorf("tally %d = %q, want %q", i, response.Tallied[i], want)
		}
	}

	// Verify packZipStore produces a valid standard ZIP readable by Go's archive/zip.
	zipRaw, err := base64.StdEncoding.DecodeString(response.ZipBase64)
	if err != nil {
		t.Fatalf("decoding ZIP base64: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipRaw), int64(len(zipRaw)))
	if err != nil {
		t.Fatalf("packZipStore produced invalid ZIP: %v", err)
	}
	wantZip := map[string]string{
		"scrubbed-photo.jpg":     "clean-jpeg-bytes",
		"scrubbed-photo (2).jpg": "duplicate-name-bytes",
		"scrubbed-notes-ü.pdf":   "%PDF-1.7 clean",
	}
	if len(zr.File) != len(wantZip) {
		t.Fatalf("ZIP has %d entries, want %d", len(zr.File), len(wantZip))
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("opening %q: %v", f.Name, err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil || string(got) != wantZip[f.Name] {
			t.Errorf("ZIP entry %q = %q (%v), want %q", f.Name, got, err, wantZip[f.Name])
		}
	}
}
