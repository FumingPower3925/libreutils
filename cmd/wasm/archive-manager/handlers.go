//go:build js && wasm

package main

import (
	"errors"
	"fmt"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
)

const (
	// maxArchive bounds the archive handed to list and extract.
	maxArchive = 256 << 20
	// maxCreateBytes and maxCreateFiles bound what create packs.
	maxCreateBytes = 256 << 20
	maxCreateFiles = 2000
)

func source(a wasmrt.Args) (archive.Source, error) {
	name, err := a.String(0)
	if err != nil {
		return archive.Source{}, err
	}
	data, err := a.Bytes(1, maxArchive)
	if err != nil {
		return archive.Source{}, err
	}
	return archive.Source{Name: name, Data: data}, nil
}

func skippedEntries(skipped []archive.SkippedEntry) []wasmrt.Object {
	out := make([]wasmrt.Object, len(skipped))
	for i, entry := range skipped {
		out[i] = wasmrt.Object{"name": entry.Name, "reason": entry.Reason}
	}
	return out
}

// list(name, archive) returns the entries of an archive without unpacking it.
func list(a wasmrt.Args) (any, error) {
	src, err := source(a)
	if err != nil {
		return nil, err
	}
	listing, err := archive.List(src, archive.Limits{})
	if err != nil {
		return nil, err
	}
	entries := make([]wasmrt.Object, len(listing.Entries))
	for i, entry := range listing.Entries {
		entries[i] = wasmrt.Object{
			"name": entry.Name, "size": entry.Size, "compressedSize": entry.CompressedSize,
			"isDir": entry.IsDir, "modTime": entry.ModTime, "encrypted": entry.Encrypted,
		}
	}
	return wasmrt.Object{
		"format":    string(listing.Format),
		"entries":   entries,
		"skipped":   skippedEntries(listing.Skipped),
		"truncated": listing.Truncated,
		"encrypted": listing.Encrypted,
	}, nil
}

// extract(name, archive) unpacks an archive. Names are returned in the form
// that is safe to show and to save under.
func extract(a wasmrt.Args) (any, error) {
	src, err := source(a)
	if err != nil {
		return nil, err
	}
	unpacked, err := archive.Extract(src, archive.Limits{})
	if err != nil {
		return nil, err
	}
	files := make([]wasmrt.Object, len(unpacked.Files))
	for i, file := range unpacked.Files {
		files[i] = wasmrt.Object{"name": archive.DisplayName(file.Name), "data": file.Data, "isDir": file.IsDir}
	}
	return wasmrt.Object{
		"format":  string(unpacked.Format),
		"files":   files,
		"skipped": skippedEntries(unpacked.Skipped),
	}, nil
}

// create(format, name, data, name, data, ...) packs files into a new archive.
func create(a wasmrt.Args) (any, error) {
	format, err := a.String(0)
	if err != nil {
		return nil, err
	}
	count := (a.Len() - 1) / 2
	switch {
	case a.Len()%2 != 1:
		return nil, errors.New("every file needs a name and its data")
	case count == 0:
		return nil, errors.New("add at least one file")
	case count > maxCreateFiles:
		return nil, fmt.Errorf("an archive can hold at most %d files here", maxCreateFiles)
	}

	files := make([]archive.InputFile, 0, count)
	remaining := maxCreateBytes
	for i := range count {
		name, err := a.String(1 + 2*i)
		if err != nil {
			return nil, err
		}
		// The budget is checked before the bytes are copied in.
		data, err := a.Bytes(2+2*i, remaining)
		if errors.Is(err, wasmrt.ErrTooLarge) {
			return nil, fmt.Errorf("the files are larger than %d MiB together", maxCreateBytes>>20)
		}
		if err != nil {
			return nil, err
		}
		remaining -= len(data)
		files = append(files, archive.InputFile{Name: name, Data: data})
	}
	packed, err := archive.Create(files, archive.Format(format))
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{"format": format, "data": packed}, nil
}
