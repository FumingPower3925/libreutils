//go:build js && wasm

package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/metadatascrubber"
)

const golden = "../../../pkg/tools/metadatascrubber/testdata/golden/"

func TestScrub(t *testing.T) {
	for _, tc := range []struct {
		file     string
		format   string
		complete bool
	}{
		{"photo-camera.jpg", "jpeg", true},
		{"photo-clean.jpg", "jpeg", true},
		{"screenshot-text.png", "png", true},
		{"clip-phone.mp4", "mp4", true},
		{"scan-edited-twice.pdf", "pdf", false},
	} {
		input, err := os.ReadFile(golden + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		wantData, wantReport, err := metadatascrubber.Scrub(input)
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		result, err := wasmrt.Invoke(handlers, "scrub", input)
		if err != nil {
			t.Errorf("%s: %v", tc.file, err)
			continue
		}
		if !bytes.Equal(wasmrt.GoBytes(result.Get("data")), wantData) {
			t.Errorf("%s: the module returned other bytes than the package", tc.file)
		}

		report := result.Get("report")
		if report.Get("format").String() != tc.format || report.Get("complete").Bool() != tc.complete ||
			report.Get("incomplete").Bool() == tc.complete {
			t.Errorf("%s: format %q, complete %v, incomplete %v", tc.file,
				report.Get("format").String(), report.Get("complete").Bool(), report.Get("incomplete").Bool())
		}
		if report.Get("originalSize").Int() != len(input) || report.Get("scrubbedSize").Int() != len(wantData) ||
			report.Get("bytesRemoved").Int() != wantReport.BytesRemoved ||
			report.Get("metadataBytesCleared").Int() != wantReport.MetadataBytesCleared {
			t.Errorf("%s: the sizes in the report are off", tc.file)
		}
		// The lists are always arrays, also when they are empty.
		for field, want := range map[string][]string{
			"fieldsRemoved": wantReport.FieldsRemoved, "kept": wantReport.Kept, "warnings": wantReport.Warnings,
		} {
			list := report.Get(field)
			if list.Length() != len(want) {
				t.Errorf("%s: %s has %d items, want %d", tc.file, field, list.Length(), len(want))
				continue
			}
			for i, item := range want {
				if list.Index(i).String() != item {
					t.Errorf("%s: %s[%d] = %q, want %q", tc.file, field, i, list.Index(i).String(), item)
				}
			}
		}
		if (report.Get("warnings").Length() == 0) != tc.complete {
			t.Errorf("%s: warnings and complete disagree", tc.file)
		}
		entries := report.Get("entries")
		if entries.Length() != len(wantReport.Entries) {
			t.Errorf("%s: entries has %d items, want %d", tc.file, entries.Length(), len(wantReport.Entries))
		}
		keptEntries := report.Get("keptEntries")
		if keptEntries.Length() != len(wantReport.KeptEntries) {
			t.Errorf("%s: keptEntries has %d items, want %d", tc.file, keptEntries.Length(), len(wantReport.KeptEntries))
		}
	}
}

func TestScrubErrors(t *testing.T) {
	if _, err := wasmrt.Invoke(handlers, "scrub", []byte("plain text is not a media file")); err == nil ||
		!strings.Contains(err.Error(), metadatascrubber.ErrUnsupportedFormat.Error()) {
		t.Errorf("an unsupported file gave %v", err)
	}
	if _, err := wasmrt.Invoke(handlers, "scrub", []byte("\xff\xd8\xff\xe1\x00")); err == nil {
		t.Error("a truncated JPEG was accepted")
	}
	if _, err := wasmrt.Invoke(handlers, "scrub", "text"); err == nil {
		t.Error("a string was accepted as a file")
	}
	if _, err := wasmrt.Invoke(handlers, "scrub"); err == nil {
		t.Error("a call without a file was accepted")
	}
}
