package archivemanager

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPageOffersEveryFormatThatCanBeWritten(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, format := range archive.CreatableFormats() {
		if formatLabels[format] == "" {
			t.Errorf("format %q has no label", format)
		}
		if !strings.Contains(html, `<option value="`+string(format)+`"`) {
			t.Errorf("the page does not offer %q", format)
		}
	}
	if len(formatLabels) != len(archive.CreatableFormats()) {
		t.Errorf("%d labels for %d formats", len(formatLabels), len(archive.CreatableFormats()))
	}
	if strings.Count(html, "<option") != len(archive.CreatableFormats()) {
		t.Error("the page offers a format the engine cannot write")
	}
}

type jsEntry struct {
	Name           string `json:"name"`
	Size           int64  `json:"size"`
	CompressedSize int64  `json:"compressedSize"`
	IsDir          bool   `json:"isDir"`
	Encrypted      bool   `json:"encrypted"`
}

type jsListing struct {
	Format    string                 `json:"format"`
	Entries   []jsEntry              `json:"entries"`
	Skipped   []archive.SkippedEntry `json:"skipped"`
	Truncated bool                   `json:"truncated"`
	Encrypted bool                   `json:"encrypted"`
}

func TestScriptMatchesEngine(t *testing.T) {
	names := [][3]string{
		{"", "zip", "a.txt"}, {"  backup  ", "zip", "a.txt"}, {"backup.zip", "zip", "a.txt"}, {"BACKUP.ZIP", "zip", "a.txt"},
		{"photos 2024", "tar.gz", "a.txt"}, {"photos.tar.gz", "tar.gz", "a.txt"}, {"photos.tar", "tar.gz", "a.txt"},
		{"", "gz", "notes.txt"}, {"mine", "gz", "notes.txt"}, {"../../etc/passwd", "zip", "a"}, {`a\b:c*d?"e<f>g|h`, "tar", "a"},
		{"...", "zip", "a"}, {"tab\there", "zip", "a"}, {"", "gz", ""},
	}
	wantNames := []string{
		"archive.zip", "backup.zip", "backup.zip", "BACKUP.zip",
		"photos 2024.tar.gz", "photos.tar.gz", "photos.tar.tar.gz",
		"notes.txt.gz", "mine.gz", "_.._etc_passwd.zip", "a_b_c_d__e_f_g_h.tar",
		"archive.zip", "tab_here.zip", "archive.gz",
	}
	baseNames := []string{"a.txt", "dir/a.txt", "a/b/c/", "/", "", "deep/er/file.tar.gz"}
	wantBaseNames := []string{"a.txt", "a.txt", "c", "file", "file", "file.tar.gz"}

	many := make([]archive.SkippedEntry, 7)
	for i := range many {
		many[i] = archive.SkippedEntry{Name: "link" + string(rune('a'+i)), Reason: "symbolic link"}
	}
	listings := []jsListing{
		{Format: "zip", Entries: []jsEntry{{Name: "a.txt", Size: 10}, {Name: "dir/", IsDir: true}, {Name: "dir/b.bin", Size: 5}}, Skipped: []archive.SkippedEntry{}},
		{Format: "tar.bz2", Entries: []jsEntry{{Name: "only", Size: 1}}, Skipped: []archive.SkippedEntry{{Name: "dev/null", Reason: "device"}}},
		{Format: "zip", Entries: []jsEntry{{Name: "secret", Size: 3, Encrypted: true}}, Skipped: []archive.SkippedEntry{}, Encrypted: true, Truncated: true},
		{Format: "tar", Entries: []jsEntry{}, Skipped: many},
	}
	wantSummaries := []string{
		"ZIP archive · 2 files and 1 folder · 15 B unpacked",
		"TAR.BZ2 archive · 1 file · 1 B unpacked",
		"ZIP archive · 1 file · 3 B unpacked",
		"TAR archive · 0 files · 0 B unpacked",
	}
	wantNotices := []int{0, 1, 2, 1}

	var response struct {
		MaxArchiveBytes int `json:"maxArchiveBytes"`
		MaxCreateBytes  int `json:"maxCreateBytes"`
		MaxCreateFiles  int `json:"maxCreateFiles"`
		MaxRows         int `json:"maxRows"`
		Formats         map[string]struct {
			Extension string `json:"extension"`
			MIME      string `json:"mime"`
		} `json:"formats"`
		Names     []string   `json:"names"`
		BaseNames []string   `json:"baseNames"`
		Summaries []string   `json:"summaries"`
		Notices   [][]string `json:"notices"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{"names": names, "baseNames": baseNames, "listings": listings}, &response)

	if response.MaxArchiveBytes != maxMiB<<20 || response.MaxCreateBytes != maxMiB<<20 {
		t.Errorf("the script works with %d and %d bytes, the page says %d MiB", response.MaxArchiveBytes, response.MaxCreateBytes, maxMiB)
	}
	if int64(response.MaxArchiveBytes) > archive.DefaultMaxTotalSize || response.MaxRows > archive.DefaultMaxFiles || response.MaxRows < 100 {
		t.Errorf("limits out of step with the engine: %d bytes, %d rows", response.MaxArchiveBytes, response.MaxRows)
	}
	if response.MaxCreateFiles < 1 || response.MaxCreateFiles > archive.DefaultMaxFiles {
		t.Errorf("the script packs up to %d files, which the engine could not list again", response.MaxCreateFiles)
	}

	// The script names exactly the formats the engine can write.
	var formats []string
	for format, info := range response.Formats {
		formats = append(formats, format)
		if info.Extension != format || info.MIME == "" {
			t.Errorf("format %q is saved as .%s with type %q", format, info.Extension, info.MIME)
		}
	}
	var creatable []string
	for _, format := range archive.CreatableFormats() {
		creatable = append(creatable, string(format))
	}
	slices.Sort(formats)
	slices.Sort(creatable)
	if !slices.Equal(formats, creatable) {
		t.Errorf("the script writes %v, the engine %v", formats, creatable)
	}

	for i, want := range wantNames {
		if response.Names[i] != want {
			t.Errorf("archiveFileName%q = %q, want %q", names[i], response.Names[i], want)
		}
		// Whatever was typed, the name must be safe to hand to the engine.
		if _, err := archive.SanitizePath(response.Names[i]); err != nil || strings.ContainsAny(response.Names[i], `/\`) {
			t.Errorf("archiveFileName%q = %q is not a plain file name", names[i], response.Names[i])
		}
	}
	for i, want := range wantBaseNames {
		if response.BaseNames[i] != want {
			t.Errorf("baseName(%q) = %q, want %q", baseNames[i], response.BaseNames[i], want)
		}
	}
	for i, want := range wantSummaries {
		if response.Summaries[i] != want {
			t.Errorf("summary %d = %q, want %q", i, response.Summaries[i], want)
		}
		if len(response.Notices[i]) != wantNotices[i] {
			t.Errorf("listing %d has notices %q, want %d of them", i, response.Notices[i], wantNotices[i])
		}
	}
	if got := strings.Join(response.Notices[2], " "); !strings.Contains(got, "password-protected") || !strings.Contains(got, "Only the first 1") {
		t.Errorf("notices of an encrypted, truncated archive: %q", got)
	}
	if got := response.Notices[3][0]; !strings.Contains(got, "7 entries were left out") || !strings.HasSuffix(got, "; ….") || strings.Contains(got, "linkf") {
		t.Errorf("notice for many skipped entries: %q", got)
	}
}
