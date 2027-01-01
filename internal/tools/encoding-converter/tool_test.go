package encodingconverter

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/encodingconv"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	allBytes := make([]byte, 256)
	for i := range 256 {
		allBytes[i] = byte(i)
	}

	samples := [][]byte{
		{},
		[]byte("Hello, world!\n"),
		[]byte("Caf\xc3\xa9 \xe2\x82\xac \xf0\x9f\x9a\x80\r\n"),
		{0xEF, 0xBB, 0xBF, 'H', 'i', '\r', '\n', 'b', 'y', 'e', '\n'},
		{0xFF, 0xFE, 'A', 0x00, 0xAC, 0x20, 0x3D, 0xD8, 0x80, 0xDE},
		{0xFE, 0xFF, 0x00, 'A', 0x20, 0xAC, 0xD8, 0x3D, 0xDE, 0x80},
		{0xFF, 0xFE, 0x00, 0x00, 'A', 0x00, 0x00, 0x00, 0x80, 0xF6, 0x01, 0x00},
		{0x00, 0x00, 0xFE, 0xFF, 0x00, 0x00, 0x00, 'A'},
		{'H', 0x00, 'i', 0x00, '!', 0x00},
		{0x00, 'H', 0x00, 'i', 0x00, '!'},
		{0x93, 'C', 'a', 'f', 0xE9, 0x94, ' ', 0x80, '5'},
		{'P', 'r', 'i', 'c', 'e', ':', ' ', 0xA4, '9', '9'},
		{'C', 'a', 'f', 0xE9, ' ', 'c', 'a', 't', 'a', 'l', 0xE0},
		{'o', 'k', 0xFF, '!', 0xC3, 0x28, 0xEF, 0xBF, 0xBD},
		{0xFF, 0xFE, 0x00, 0xD8, 0x41, 0x00, 0x42}, // unpaired surrogate + trailing odd byte
		allBytes,
	}

	type inspectReq struct {
		Data     string                `json:"data"`
		Override encodingconv.Encoding `json:"override"`
	}
	type convertReq struct {
		Data           string                        `json:"data"`
		SourceOverride encodingconv.Encoding         `json:"sourceOverride"`
		Target         encodingconv.Encoding         `json:"target"`
		LineEnding     encodingconv.LineEndingTarget `json:"lineEnding"`
	}

	var inspects []inspectReq
	for _, s := range samples {
		b64 := base64.StdEncoding.EncodeToString(s)
		inspects = append(inspects, inspectReq{Data: b64, Override: encodingconv.EncodingAuto})
		if len(s) > 0 {
			for _, ov := range []encodingconv.Encoding{
				encodingconv.EncodingUTF8,
				encodingconv.EncodingWin1252,
				encodingconv.EncodingISO88591,
				encodingconv.EncodingISO885915,
			} {
				inspects = append(inspects, inspectReq{Data: b64, Override: ov})
			}
		}
	}

	var converts []convertReq
	targets := []encodingconv.Encoding{
		encodingconv.EncodingUTF8,
		encodingconv.EncodingUTF8BOM,
		encodingconv.EncodingUTF16LE,
		encodingconv.EncodingUTF16BE,
		encodingconv.EncodingWin1252,
		encodingconv.EncodingISO88591,
		encodingconv.EncodingISO885915,
	}
	eols := []encodingconv.LineEndingTarget{
		encodingconv.LineEndingPreserve,
		encodingconv.LineEndingLF,
		encodingconv.LineEndingCRLF,
	}
	for _, s := range samples[1:13] {
		b64 := base64.StdEncoding.EncodeToString(s)
		for _, target := range targets {
			for _, eol := range eols {
				converts = append(converts, convertReq{
					Data:       b64,
					Target:     target,
					LineEnding: eol,
				})
			}
		}
	}

	hexes := []string{"", "48 65 6C 6C 6F", "0xEF,0xBB,0xBF", "ABC", "ZZ", "48 6G"}
	b64s := []string{"", "SGVsbG8=", "77u/SGk=", "abc", "!!!!"}

	req := struct {
		Inspects []inspectReq `json:"inspects"`
		Converts []convertReq `json:"converts"`
		Hexes    []string     `json:"hexes"`
		B64s     []string     `json:"b64s"`
	}{Inspects: inspects, Converts: converts, Hexes: hexes, B64s: b64s}

	var got struct {
		Inspects []struct {
			Report *encodingconv.Report `json:"report"`
			Error  string               `json:"error"`
		} `json:"inspects"`
		Converts []struct {
			Result *encodingconv.ConvertResult `json:"result"`
			Error  string                      `json:"error"`
		} `json:"converts"`
		Hexes []struct {
			Bytes string `json:"bytes"`
			Error string `json:"error"`
		} `json:"hexes"`
		B64s []struct {
			Bytes string `json:"bytes"`
			Error string `json:"error"`
		} `json:"b64s"`
		TDWin1252 string `json:"tdWin1252"`
		TDISO15   string `json:"tdISO15"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	// Verify Go lookup tables match Node's WHATWG TextDecoder byte-for-byte for all 256 bytes!
	goWin1252, err := encodingconv.Inspect(allBytes, encodingconv.EncodingWin1252)
	if err != nil {
		t.Fatal(err)
	}
	if goWin1252.DecodedText != got.TDWin1252 {
		t.Errorf("Windows-1252 table differs from WHATWG TextDecoder")
	}
	goISO15, err := encodingconv.Inspect(allBytes, encodingconv.EncodingISO885915)
	if err != nil {
		t.Fatal(err)
	}
	if goISO15.DecodedText != got.TDISO15 {
		t.Errorf("ISO-8859-15 table differs from WHATWG TextDecoder")
	}

	for i, tc := range inspects {
		raw, _ := base64.StdEncoding.DecodeString(tc.Data)
		want, err := encodingconv.Inspect(raw, tc.Override)
		js := got.Inspects[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("inspect %d: Go erred (%v) but JS succeeded", i, err)
			}
			continue
		}
		if js.Error != "" || js.Report == nil {
			t.Errorf("inspect %d: JS erred (%s) but Go succeeded", i, js.Error)
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(js.Report)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Fatalf("inspect %d (override=%q) differs:\nGo: %s\nJS: %s", i, tc.Override, wantJSON, gotJSON)
		}
	}

	for i, tc := range converts {
		raw, _ := base64.StdEncoding.DecodeString(tc.Data)
		want, err := encodingconv.Convert(raw, tc.SourceOverride, tc.Target, tc.LineEnding)
		js := got.Converts[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("convert %d: Go erred (%v) but JS succeeded", i, err)
			}
			continue
		}
		if js.Error != "" || js.Result == nil {
			t.Errorf("convert %d: JS erred (%s) but Go succeeded", i, js.Error)
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(js.Result)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Fatalf("convert %d (%s->%s %s) differs:\nGo: %s\nJS: %s", i, tc.SourceOverride, tc.Target, tc.LineEnding, wantJSON, gotJSON)
		}
	}

	for i, s := range hexes {
		want, err := encodingconv.ParseHex(s)
		js := got.Hexes[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("parseHex(%q): Go erred (%v), JS succeeded", s, err)
			}
			continue
		}
		gotBytes, _ := base64.StdEncoding.DecodeString(js.Bytes)
		if js.Error != "" || !bytes.Equal(gotBytes, want) {
			t.Errorf("parseHex(%q): JS=%x (%q), Go=%x", s, gotBytes, js.Error, want)
		}
	}

	for i, s := range b64s {
		want, err := encodingconv.ParseBase64(s)
		js := got.B64s[i]
		if err != nil {
			if js.Error == "" {
				t.Errorf("parseBase64(%q): Go erred (%v), JS succeeded", s, err)
			}
			continue
		}
		gotBytes, _ := base64.StdEncoding.DecodeString(js.Bytes)
		if js.Error != "" || !bytes.Equal(gotBytes, want) {
			t.Errorf("parseBase64(%q): JS=%x (%q), Go=%x", s, gotBytes, js.Error, want)
		}
	}
}
