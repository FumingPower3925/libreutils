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
	want := archive.CreatableFormats()
	if len(creatableFormats) != len(want) {
		t.Fatalf("%d page formats for %d engine formats", len(creatableFormats), len(want))
	}
	for i, format := range want {
		if creatableFormats[i].id != string(format) {
			t.Errorf("format[%d] = %q, want %q", i, creatableFormats[i].id, format)
		}
		if creatableFormats[i].label == "" {
			t.Errorf("format %q has no label", format)
		}
		if !strings.Contains(html, `<option value="`+string(format)+`"`) {
			t.Errorf("the page does not offer %q", format)
		}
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
		{"", "tar.zst", "a.txt"}, {"logs", "tar.xz", "a.txt"}, {"logs", "tar.bz2", "a.txt"},
		{"", "gz", "notes.txt"}, {"", "zst", "notes.txt"}, {"", "xz", "notes.txt"}, {"", "bz2", "notes.txt"},
		{"mine", "gz", "notes.txt"}, {"../../etc/passwd", "zip", "a"}, {`a\b:c*d?"e<f>g|h`, "tar", "a"},
		{"...", "zip", "a"}, {"tab\there", "zip", "a"}, {"", "gz", ""},
	}
	wantNames := []string{
		"archive.zip", "backup.zip", "backup.zip", "BACKUP.zip",
		"photos 2024.tar.gz", "photos.tar.gz", "photos.tar.tar.gz",
		"archive.tar.zst", "logs.tar.xz", "logs.tar.bz2",
		"notes.txt.gz", "notes.txt.zst", "notes.txt.xz", "notes.txt.bz2",
		"mine.gz", "_.._etc_passwd.zip", "a_b_c_d__e_f_g_h.tar",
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
		{Format: "7z", Entries: []jsEntry{{Name: "secret", Size: 3, Encrypted: true}}, Skipped: []archive.SkippedEntry{}, Encrypted: true, Truncated: true},
		{Format: "rar", Entries: []jsEntry{}, Skipped: many},
	}
	wantSummaries := []string{
		"ZIP archive · 2 files and 1 folder · 15 B unpacked",
		"TAR.BZ2 archive · 1 file · 1 B unpacked",
		"7Z archive · 1 file · 3 B unpacked",
		"RAR archive · 0 files · 0 B unpacked",
	}
	wantNotices := []int{0, 1, 2, 1}

	sampleEntries := []jsEntry{
		{Name: "docs/b.txt", Size: 100},
		{Name: "assets/a.png", Size: 5000},
		{Name: "docs", Size: 0, IsDir: true},
		{Name: "z.json", Size: 50},
	}
	previewNames := []string{"a.json", "pic.svg", "song.mp3", "clip.webm", "doc.pdf", "blob.bin"}

	var response struct {
		InitialRows int `json:"initialRows"`
		RowStep     int `json:"rowStep"`
		Formats     map[string]struct {
			Extension string `json:"extension"`
			MIME      string `json:"mime"`
			Single    bool   `json:"single"`
		} `json:"formats"`
		CompressionLevels []string   `json:"compressionLevels"`
		Names             []string   `json:"names"`
		BaseNames         []string   `json:"baseNames"`
		Summaries         []string   `json:"summaries"`
		Notices           [][]string `json:"notices"`
		SortedBySize      []string   `json:"sortedBySize"`
		SortedByName      []string   `json:"sortedByName"`
		SortedByPath      []string   `json:"sortedByPath"`
		Filtered          []string   `json:"filtered"`
		Previews          []string   `json:"previews"`
		PasswordErrors    struct {
			Required string `json:"required"`
			Wrong    string `json:"wrong"`
			Other    string `json:"other"`
			Stripped string `json:"stripped"`
		} `json:"passwordErrors"`
		UTF8Checks struct {
			ASCII  bool `json:"ascii"`
			Binary bool `json:"binary"`
		} `json:"utf8Checks"`
		HexDump string `json:"hexDump"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"names":         names,
		"baseNames":     baseNames,
		"listings":      listings,
		"sampleEntries": sampleEntries,
		"previewNames":  previewNames,
	}, &response)

	if response.InitialRows != 5 || response.RowStep != 50 {
		t.Errorf("pagination defaults = (%d, %d), want (5, 50)", response.InitialRows, response.RowStep)
	}

	// The script names exactly the formats the engine can write.
	var formats []string
	for format, info := range response.Formats {
		formats = append(formats, format)
		if info.Extension != format || info.MIME == "" {
			t.Errorf("format %q is saved as .%s with type %q", format, info.Extension, info.MIME)
		}
		if info.Single != archive.IsSingleFileFormat(archive.Format(format)) {
			t.Errorf("format %q single=%v, engine=%v", format, info.Single, archive.IsSingleFileFormat(archive.Format(format)))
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
	if !slices.Equal(response.SortedBySize, []string{"assets/a.png", "docs/b.txt", "z.json", "docs"}) {
		t.Errorf("sortedBySize = %v", response.SortedBySize)
	}
	if !slices.Equal(response.SortedByName, []string{"assets/a.png", "docs/b.txt", "docs", "z.json"}) {
		t.Errorf("sortedByName = %v", response.SortedByName)
	}
	if !slices.Equal(response.SortedByPath, []string{"assets/a.png", "docs", "docs/b.txt", "z.json"}) {
		t.Errorf("sortedByPath = %v", response.SortedByPath)
	}
	if !slices.Equal(response.Filtered, []string{"docs/b.txt", "docs"}) {
		t.Errorf("filtered = %v", response.Filtered)
	}
	if !slices.Equal(response.Previews, []string{"text", "image", "audio", "video", "pdf", "auto"}) {
		t.Errorf("previews = %v", response.Previews)
	}
	if !slices.Equal(response.CompressionLevels, []string{"store", "fast", "default", "best"}) {
		t.Errorf("compressionLevels = %v", response.CompressionLevels)
	}
	if response.PasswordErrors.Required != "required" || response.PasswordErrors.Wrong != "wrong" ||
		response.PasswordErrors.Other != "" || response.PasswordErrors.Stripped != "Wrong password — try again." {
		t.Errorf("passwordErrors = %+v", response.PasswordErrors)
	}
	if !response.UTF8Checks.ASCII || response.UTF8Checks.Binary {
		t.Errorf("utf8Checks = %+v", response.UTF8Checks)
	}
	if !strings.Contains(response.HexDump, "48 65 6c 6c 6f 21") || !strings.Contains(response.HexDump, "|Hello!|") {
		t.Errorf("hexDump = %q", response.HexDump)
	}
}
