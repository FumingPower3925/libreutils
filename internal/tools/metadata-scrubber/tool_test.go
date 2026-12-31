package metadatascrubber

import (
	"bytes"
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
	for _, want := range []string{`id="ms-drop"`, `multiple`, `id="ms-results"`, "HEIC, AVIF", "256 MiB"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}

// jsReport is a report in the shape the WebAssembly module hands to the page.
type jsReport struct {
	Format        string   `json:"format"`
	OriginalSize  int      `json:"originalSize"`
	ScrubbedSize  int      `json:"scrubbedSize"`
	FieldsRemoved []string `json:"fieldsRemoved"`
	Kept          []string `json:"kept"`
	Warnings      []string `json:"warnings"`
	Complete      bool     `json:"complete"`
	Incomplete    bool     `json:"incomplete"`
}

func fromEngine(r engine.Report) jsReport {
	return jsReport{
		Format: string(r.Format), OriginalSize: r.OriginalSize, ScrubbedSize: r.ScrubbedSize,
		FieldsRemoved: append([]string{}, r.FieldsRemoved...), Kept: append([]string{}, r.Kept...),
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
		{Format: "pdf", FieldsRemoved: []string{}, Kept: []string{}, Warnings: []string{"left behind"}, Complete: true},
		{Format: "pdf", FieldsRemoved: []string{"/Title"}, Kept: []string{}, Warnings: []string{}, Complete: true, Incomplete: true},
		{Format: "mp4", FieldsRemoved: []string{"moov/udta"}, Kept: []string{}, Warnings: []string{}, Complete: false},
		{Format: "jpeg", FieldsRemoved: []string{}, Kept: []string{"EXIF Orientation"}, Warnings: []string{}, Complete: true},
		{Format: "jpeg", FieldsRemoved: []string{"APP1 (EXIF)"}, Kept: []string{}, Warnings: []string{}, Complete: true},
	}
	wantSynthetic := []string{"partial", "partial", "partial", "clean", "cleaned"}
	reports = append(reports, synthetic...)

	var response struct {
		MaxFileBytes int               `json:"maxFileBytes"`
		FormatLabels map[string]string `json:"formatLabels"`
		Described    []struct {
			State    string `json:"state"`
			Kind     string `json:"kind"`
			Headline string `json:"headline"`
		} `json:"described"`
		Tallied [][]string `json:"tallied"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"reports": reports,
		"tallies": [][]string{{}, {"a"}, {"XMP packet", "/Title", "XMP packet", "XMP packet", "/Author", "/Title"}},
	}, &response)

	if response.MaxFileBytes != maxFileMiB<<20 {
		t.Errorf("the script accepts files up to %d bytes, the page says %d MiB", response.MaxFileBytes, maxFileMiB)
	}
	for _, format := range []engine.Format{engine.FormatJPEG, engine.FormatPNG, engine.FormatWebP, engine.FormatMP4, engine.FormatMP3, engine.FormatWAV, engine.FormatPDF} {
		if response.FormatLabels[string(format)] == "" {
			t.Errorf("format %q has no label in the script", format)
		}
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
		case !troubled && len(report.FieldsRemoved) == 0 && (got.State != "clean" || got.Kind != "ok"):
			t.Errorf("%s: nothing was found, but the page shows %q in %q", name, got.State, got.Kind)
		case !troubled && len(report.FieldsRemoved) > 0 && (got.State != "cleaned" || got.Kind != "ok"):
			t.Errorf("%s: everything was removed, but the page shows %q in %q", name, got.State, got.Kind)
		}
		if troubled && strings.Contains(strings.ToLower(got.Headline), "nothing to remove") {
			t.Errorf("%s: headline %q hides that something stayed behind", name, got.Headline)
		}
		if got.Headline == "" {
			t.Errorf("%s: no headline", name)
		}
	}
	// The golden files alone must exercise all three states.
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
}
