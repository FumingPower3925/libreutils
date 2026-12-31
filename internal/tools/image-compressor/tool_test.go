package imagecompressor

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
	if Tool.Engine != registry.EngineCanvasWASM {
		t.Errorf("engine = %q, want %q", Tool.Engine, registry.EngineCanvasWASM)
	}
	if len(Tool.Modules) != 1 || Tool.Modules[0].Name != "image-compressor" ||
		!slices.Equal(Tool.Modules[0].Actions, []string{"compress", "decode", "encodeRGBA"}) {
		t.Errorf("modules = %+v", Tool.Modules)
	}
}

func TestPage(t *testing.T) {
	if maxPixels != imagecompress.DefaultMaxPixels {
		t.Errorf("page maxPixels = %d, engine = %d", maxPixels, imagecompress.DefaultMaxPixels)
	}
	if defaultQuality != imagecompress.DefaultQuality {
		t.Errorf("page defaultQuality = %d, engine = %d", defaultQuality, imagecompress.DefaultQuality)
	}
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`id="ic-quality"`, `value="82"`, `multiple`, `image/*`,
		"64 MiB and 64 megapixels",
		`<option value="auto"`, `<option value="webp"`, `<option value="jpeg"`,
		`<option value="png"`, `<option value="gif"`, `<option value="ico"`, `<option value="bmp"`,
		`id="ic-ico-size"`, `id="ic-batch"`, `id="ic-download-zip"`,
		`id="ic-before"`, `id="ic-preview"`,
		`id="ic-modal"`, `id="ic-modal-before"`, `id="ic-modal-preview"`, `id="ic-modal-download"`, `id="ic-modal-close"`,
		"Formats", "AVIF", "TIFF", "SVG",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
}

// The script's limits, dimension math, palette color curves and store-mode ZIP
// builder must match the Go engine and standard ZIP readers exactly.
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
	qualities := make([]int, 101)
	for i := range qualities {
		qualities[i] = i
	}
	names := [][2]string{
		{"photo.jpg", "image/jpeg"}, {"photo.JPEG", "image/webp"}, {"scan.final.png", "image/png"},
		{"anim.gif", "image/gif"}, {"icon.svg", "image/x-icon"}, {"raw.tiff", "image/bmp"},
		{"noextension", "image/jpeg"}, {".hidden", "image/png"}, {"photo.heic", "image/unknown"},
	}
	wantNames := []string{
		"photo-compressed.jpg", "photo-compressed.webp", "scan.final-compressed.png",
		"anim-compressed.gif", "icon-compressed.ico", "raw-compressed.bmp",
		"noextension-compressed.jpg", ".hidden-compressed.png", "photo-compressed.png",
	}
	changes := [][2]int{{1000, 250}, {1000, 1000}, {1000, 1500}, {1000, 999}, {1000, 1001}, {0, 10}, {200_000, 1}, {3, 2}}
	wantChanges := []string{"75% smaller", "the same size", "50% larger", "less than 1% smaller", "less than 1% larger", "the same size", "100% smaller", "33% smaller"}

	zipInputs := []struct {
		Name       string `json:"name"`
		DataBase64 string `json:"dataBase64"`
	}{
		{Name: "alpha-compressed.png", DataBase64: base64.StdEncoding.EncodeToString([]byte("hello png bytes"))},
		{Name: "alpha-compressed.png", DataBase64: base64.StdEncoding.EncodeToString([]byte("duplicate name bytes"))},
		{Name: "café-compressed.gif", DataBase64: base64.StdEncoding.EncodeToString([]byte{0x47, 0x49, 0x46, 0x38, 0x39, 0x61})},
	}

	var response struct {
		MaxFileBytes   int `json:"maxFileBytes"`
		MaxPixels      int `json:"maxPixels"`
		DefaultQuality int `json:"defaultQuality"`
		Formats        map[string]struct {
			MIME      string `json:"mime"`
			Extension string `json:"extension"`
			Lossy     bool   `json:"lossy"`
		} `json:"formats"`
		Fitted    [][2]int `json:"fitted"`
		PNGColors []int    `json:"pngColors"`
		GIFColors []int    `json:"gifColors"`
		Names     []string `json:"names"`
		Changes   []string `json:"changes"`
		ZipBase64 string   `json:"zipBase64"`
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"fit":        fit,
		"qualities":  qualities,
		"names":      names,
		"changes":    changes,
		"zipEntries": zipInputs,
	}, &response)

	if response.MaxPixels != imagecompress.DefaultMaxPixels || response.DefaultQuality != imagecompress.DefaultQuality {
		t.Errorf("the script works with %d pixels and quality %d, the engine with %d and %d",
			response.MaxPixels, response.DefaultQuality, imagecompress.DefaultMaxPixels, imagecompress.DefaultQuality)
	}
	if response.MaxFileBytes != maxFileMiB<<20 {
		t.Errorf("the script accepts files up to %d bytes, the page says %d MiB", response.MaxFileBytes, maxFileMiB)
	}
	if response.Formats["bmp"].Lossy || !response.Formats["png"].Lossy || !response.Formats["gif"].Lossy || !response.Formats["ico"].Lossy {
		t.Errorf("formats = %+v", response.Formats)
	}
	for i, tc := range fit {
		w, h := imagecompress.FitDimensions(tc[0], tc[1], tc[2], tc[3])
		if response.Fitted[i] != [2]int{w, h} {
			t.Errorf("fitDimensions%v = %v in the script, %dx%d in the engine", tc, response.Fitted[i], w, h)
		}
	}
	for i, q := range qualities {
		if want := imagecompress.PNGColorsForQuality(q); response.PNGColors[i] != want {
			t.Errorf("pngColorsForQuality(%d) = %d, engine = %d", q, response.PNGColors[i], want)
		}
		if want := imagecompress.GIFColorsForQuality(q); response.GIFColors[i] != want {
			t.Errorf("gifColorsForQuality(%d) = %d, engine = %d", q, response.GIFColors[i], want)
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

	// Verify the zero-dependency JS store-mode ZIP parses cleanly with Go's archive/zip.
	zipRaw, err := base64.StdEncoding.DecodeString(response.ZipBase64)
	if err != nil {
		t.Fatalf("decode zip base64: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipRaw), int64(len(zipRaw)))
	if err != nil {
		t.Fatalf("archive/zip rejected JS store-mode ZIP: %v", err)
	}
	wantZip := map[string][]byte{
		"alpha-compressed.png":     []byte("hello png bytes"),
		"alpha-compressed (2).png": []byte("duplicate name bytes"),
		"café-compressed.gif":      {0x47, 0x49, 0x46, 0x38, 0x39, 0x61},
	}
	if len(zr.File) != len(wantZip) {
		t.Fatalf("zip has %d entries, want %d", len(zr.File), len(wantZip))
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %q: %v", f.Name, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("read %q: %v", f.Name, err)
		}
		if !bytes.Equal(got, wantZip[f.Name]) {
			t.Errorf("zip entry %q = %q, want %q", f.Name, got, wantZip[f.Name])
		}
	}
}
