//go:build js && wasm

package main

import (
	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/metadatascrubber"
)

// maxInput bounds the file handed to one call. The scrubber holds the input
// and the result in memory at the same time.
const maxInput = 256 << 20

func entriesToObjects(items []metadatascrubber.MetadataEntry) []wasmrt.Object {
	out := make([]wasmrt.Object, len(items))
	for i, item := range items {
		out[i] = wasmrt.Object{
			"category": item.Category,
			"tag":      item.Tag,
			"value":    item.Value,
		}
	}
	return out
}

// scrub(file) returns the cleaned file and the report of what was done. The
// report says, in complete and warnings, whether anything had to stay behind.
func scrub(a wasmrt.Args) (any, error) {
	data, err := a.Bytes(0, maxInput)
	if err != nil {
		return nil, err
	}
	cleaned, report, err := metadatascrubber.Scrub(data)
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"data": cleaned,
		"report": wasmrt.Object{
			"format":               string(report.Format),
			"originalSize":         report.OriginalSize,
			"scrubbedSize":         report.ScrubbedSize,
			"bytesRemoved":         report.BytesRemoved,
			"metadataBytesCleared": report.MetadataBytesCleared,
			"fieldsRemoved":        report.FieldsRemoved,
			"entries":              entriesToObjects(report.Entries),
			"kept":                 report.Kept,
			"keptEntries":          entriesToObjects(report.KeptEntries),
			"warnings":             report.Warnings,
			"complete":             report.Complete,
			"incomplete":           report.Incomplete(),
		},
	}, nil
}
