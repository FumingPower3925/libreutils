package imagecompressor

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(Tool.Modules) != 0 {
		t.Error("the image compressor claims to run in the browser's canvas, so it must not load a WebAssembly module")
	}
}

func TestPage(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{`id="ic-quality"`, `value="82"`, `accept="image/*"`, "64 MiB and 64 megapixels", `<option value="png"`, `<option value="webp"`} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}

// The script resizes with the browser's canvas, but it must arrive at the
// same output size as the Go engine, and work within the same limits.
func TestScriptMatchesEngine(t *testing.T) {
	fit := [][4]int{
		{100, 100, 0, 0}, {100, 100, 100, 100}, {100, 100, 200, 50}, {4000, 3000, 1920, 0}, {4000, 3000, 0, 1080},
		{4000, 3000, 1920, 1080}, {3000, 4000, 1920, 1080}, {1, 1, 1, 1}, {1, 10_000, 1, 1}, {10_000, 1, 5, 5},
		{7, 3, 2, 2}, {3, 7, 2, 2}, {999, 1001, 500, 500}, {16384, 16384, 1, 16384}, {8000, 8000, 7999, 7999},
		{1921, 1081, 1920, 1080}, {33, 33, 32, 0}, {5, 3, 4, 0}, {65535, 2, 3, 0}, {2, 65535, 0, 3},
	}
	random := rand.New(rand.NewPCG(1, 2))
	for range 5000 {
		fit = append(fit, [4]int{1 + random.IntN(20_000), 1 + random.IntN(20_000), random.IntN(5000), random.IntN(5000)})
	}
	names := [][2]string{
		{"photo.jpg", "image/jpeg"}, {"photo.JPEG", "image/webp"}, {"scan.final.png", "image/png"}, {"noextension", "image/jpeg"},
		{".hidden", "image/png"}, {"photo.heic", "image/unknown"}, {"a.b.c.webp", "image/jpeg"},
	}
	wantNames := []string{
		"photo-compressed.jpg", "photo-compressed.webp", "scan.final-compressed.png", "noextension-compressed.jpg",
		".hidden-compressed.png", "photo-compressed.png", "a.b.c-compressed.jpg",
	}
	changes := [][2]int{{1000, 250}, {1000, 1000}, {1000, 1500}, {1000, 999}, {1000, 1001}, {0, 10}, {200_000, 1}, {3, 2}}
	wantChanges := []string{"75% smaller", "the same size", "50% larger", "less than 1% smaller", "less than 1% larger", "the same size", "100% smaller", "33% smaller"}

	var response struct {
		MaxFileBytes   int `json:"maxFileBytes"`
		MaxPixels      int `json:"maxPixels"`
		DefaultQuality int `json:"defaultQuality"`
		Formats        map[string]struct {
			MIME      string `json:"mime"`
			Extension string `json:"extension"`
			Lossy     bool   `json:"lossy"`
		} `json:"formats"`
		Fitted  [][2]int `json:"fitted"`
		Names   []string `json:"names"`
		Changes []string `json:"changes"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{"fit": fit, "names": names, "changes": changes}, &response)

	if response.MaxPixels != imagecompress.DefaultMaxPixels || response.DefaultQuality != imagecompress.DefaultQuality {
		t.Errorf("the script works with %d pixels and quality %d, the engine with %d and %d",
			response.MaxPixels, response.DefaultQuality, imagecompress.DefaultMaxPixels, imagecompress.DefaultQuality)
	}
	if response.MaxFileBytes != maxFileMiB<<20 {
		t.Errorf("the script accepts files up to %d bytes, the page says %d MiB", response.MaxFileBytes, maxFileMiB)
	}
	if png := response.Formats["png"]; png.Lossy || png.MIME != "image/png" || !response.Formats["jpeg"].Lossy || !response.Formats["webp"].Lossy {
		t.Errorf("formats = %+v", response.Formats)
	}
	for i, tc := range fit {
		w, h := imagecompress.FitDimensions(tc[0], tc[1], tc[2], tc[3])
		if response.Fitted[i] != [2]int{w, h} {
			t.Errorf("fitDimensions%v = %v in the script, %dx%d in the engine", tc, response.Fitted[i], w, h)
		}
	}
	for i, want := range wantNames {
		if response.Names[i] != want {
			t.Errorf("outputName%q = %q, want %q", names[i], response.Names[i], want)
		}
	}
	for i, want := range wantChanges {
		if response.Changes[i] != want {
			t.Errorf("changeText%v = %q, want %q", changes[i], response.Changes[i], want)
		}
	}
}
