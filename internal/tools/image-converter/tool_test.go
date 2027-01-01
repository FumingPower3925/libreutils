package imageconverter

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/imgconv"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func makePNG(t *testing.T, side int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestScriptMatchesEngine(t *testing.T) {
	p16 := makePNG(t, 16, color.RGBA{200, 67, 38, 255})
	p32 := makePNG(t, 32, color.RGBA{20, 120, 200, 255})
	p256 := makePNG(t, 256, color.RGBA{30, 150, 70, 255})

	avifSample := make([]byte, 24)
	binary.BigEndian.PutUint32(avifSample[0:4], 24)
	copy(avifSample[4:8], "ftyp")
	copy(avifSample[8:12], "mif1")
	copy(avifSample[16:20], "avif")

	rgba := []byte{
		255, 0, 0, 255, 0, 255, 0, 128, 0, 0, 255, 0,
		10, 20, 30, 255, 40, 50, 60, 200, 70, 80, 90, 255,
	}
	matteHex := "#f0e8d0"
	matte, err := imgconv.ParseHexColor(matteHex)
	if err != nil {
		t.Fatal(err)
	}
	wantBMP24, err := imgconv.EncodeBMP(3, 2, rgba, 24, matte)
	if err != nil {
		t.Fatal(err)
	}
	wantBMP32, err := imgconv.EncodeBMP(3, 2, rgba, 32, matte)
	if err != nil {
		t.Fatal(err)
	}
	wantDec24, err := imgconv.DecodeBMP(wantBMP24)
	if err != nil {
		t.Fatal(err)
	}
	wantDec32, err := imgconv.DecodeBMP(wantBMP32)
	if err != nil {
		t.Fatal(err)
	}
	wantICO, err := imgconv.BuildICO([]imgconv.ICOFrame{
		{Width: 16, Height: 16, PNG: p16},
		{Width: 32, Height: 32, PNG: p32},
		{Width: 256, Height: 256, PNG: p256},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantZip, err := imgconv.BuildZip([]imgconv.ZipEntry{
		{Name: "icon.ico", Data: wantICO},
		{Name: "sample.bmp", Data: wantBMP24},
		{Name: "thumb.png", Data: p32},
	}, imgconv.ZipStore)
	if err != nil {
		t.Fatal(err)
	}

	sniffInputs := [][]byte{
		p16,
		{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10},
		[]byte("RIFF\x24\x00\x00\x00WEBPVP8 "),
		avifSample,
		[]byte("GIF89a\x01\x00\x01\x00"),
		wantBMP24,
		wantICO,
		[]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"></svg>`),
		[]byte("plain text not an image"),
	}
	sniffsB64 := make([]string, len(sniffInputs))
	for i, s := range sniffInputs {
		sniffsB64[i] = base64.StdEncoding.EncodeToString(s)
	}

	colorInputs := []string{"#ffffff", "#C84326", "#123", "not-a-color"}

	type resizeCase struct {
		SrcW int                   `json:"srcW"`
		SrcH int                   `json:"srcH"`
		Opts imgconv.ResizeOptions `json:"opts"`
	}
	resizeCases := []resizeCase{
		{800, 600, imgconv.ResizeOptions{Mode: "none"}},
		{1000, 500, imgconv.ResizeOptions{Mode: "fit", Width: 400, Height: 400}},
		{200, 100, imgconv.ResizeOptions{Mode: "fit", Width: 800, Height: 800}},
		{200, 100, imgconv.ResizeOptions{Mode: "contain", Width: 800, Height: 800}},
		{1200, 800, imgconv.ResizeOptions{Mode: "exact", Width: 300, LockAspect: true}},
		{1200, 800, imgconv.ResizeOptions{Mode: "exact", Width: 500, Height: 500, LockAspect: false}},
		{0, 100, imgconv.ResizeOptions{Mode: "none"}},
		{100, 100, imgconv.ResizeOptions{Mode: "exact", Width: imgconv.MaxDimension + 1}},
	}

	type nameCase struct {
		Name   string         `json:"name"`
		Target imgconv.Format `json:"target"`
	}
	nameCases := []nameCase{
		{"photo.PNG", imgconv.FormatJPEG},
		{"nested/logo.svg", imgconv.FormatICO},
		{"noext", imgconv.FormatWebP},
	}

	type b64Frame struct {
		Width  int    `json:"width"`
		Height int    `json:"height"`
		PNG    string `json:"png"`
	}
	type b64Entry struct {
		Name string `json:"name"`
		Data string `json:"data"`
	}

	req := map[string]any{
		"sniffs":    sniffsB64,
		"colors":    colorInputs,
		"resizes":   resizeCases,
		"filenames": nameCases,
		"bmpW":      3,
		"bmpH":      2,
		"rgbaB64":   base64.StdEncoding.EncodeToString(rgba),
		"matteHex":  matteHex,
		"icoFrames": []b64Frame{
			{16, 16, base64.StdEncoding.EncodeToString(p16)},
			{32, 32, base64.StdEncoding.EncodeToString(p32)},
			{256, 256, base64.StdEncoding.EncodeToString(p256)},
		},
		"zipEntries": []b64Entry{
			{"icon.ico", base64.StdEncoding.EncodeToString(wantICO)},
			{"sample.bmp", base64.StdEncoding.EncodeToString(wantBMP24)},
			{"thumb.png", base64.StdEncoding.EncodeToString(p32)},
		},
	}

	var got struct {
		Sniffs []string `json:"sniffs"`
		Colors []struct {
			Value imgconv.RGBA `json:"value"`
			Error string       `json:"error"`
		} `json:"colors"`
		Resizes []struct {
			Value struct {
				Width  int `json:"width"`
				Height int `json:"height"`
			} `json:"value"`
			Error string `json:"error"`
		} `json:"resizes"`
		Filenames []string `json:"filenames"`
		BMP24B64  string   `json:"bmp24B64"`
		BMP32B64  string   `json:"bmp32B64"`
		Dec24B64  string   `json:"dec24B64"`
		Dec32B64  string   `json:"dec32B64"`
		ICOB64    string   `json:"icoB64"`
		ZipB64    string   `json:"zipB64"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	for i, raw := range sniffInputs {
		want := string(imgconv.SniffFormat(raw))
		if got.Sniffs[i] != want {
			t.Errorf("sniff[%d] = %q, want %q", i, got.Sniffs[i], want)
		}
	}
	for i, c := range colorInputs {
		want, err := imgconv.ParseHexColor(c)
		if err != nil {
			if got.Colors[i].Error != err.Error() {
				t.Errorf("color[%d] err = %q, want %q", i, got.Colors[i].Error, err.Error())
			}
		} else if got.Colors[i].Value != want {
			t.Errorf("color[%d] = %+v, want %+v", i, got.Colors[i].Value, want)
		}
	}
	for i, rc := range resizeCases {
		w, h, err := imgconv.CalculateResize(rc.SrcW, rc.SrcH, rc.Opts)
		if err != nil {
			if got.Resizes[i].Error != err.Error() {
				t.Errorf("resize[%d] err = %q, want %q", i, got.Resizes[i].Error, err.Error())
			}
		} else if got.Resizes[i].Value.Width != w || got.Resizes[i].Value.Height != h {
			t.Errorf("resize[%d] = %dx%d, want %dx%d", i, got.Resizes[i].Value.Width, got.Resizes[i].Value.Height, w, h)
		}
	}
	for i, nc := range nameCases {
		want := imgconv.OutputFilename(nc.Name, nc.Target)
		if got.Filenames[i] != want {
			t.Errorf("filename[%d] = %q, want %q", i, got.Filenames[i], want)
		}
	}

	checkBytes := func(label, b64 string, want []byte) {
		t.Helper()
		b, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			t.Fatalf("%s decode: %v", label, err)
		}
		if !bytes.Equal(b, want) {
			t.Errorf("%s bytes mismatch (js=%d go=%d)", label, len(b), len(want))
		}
	}
	checkBytes("bmp24", got.BMP24B64, wantBMP24)
	checkBytes("bmp32", got.BMP32B64, wantBMP32)
	checkBytes("dec24", got.Dec24B64, wantDec24.RGBA)
	checkBytes("dec32", got.Dec32B64, wantDec32.RGBA)
	checkBytes("ico", got.ICOB64, wantICO)
	checkBytes("zip", got.ZipB64, wantZip)
}
