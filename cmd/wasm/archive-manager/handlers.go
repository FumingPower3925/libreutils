//go:build js && wasm

package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"syscall/js"

	"github.com/FumingPower3925/libreutils/internal/wasmrt"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
)

const (
	// readCacheSize buffers small random-access reads (ZIP central directory,
	// 7z headers) so listing large archives makes only a handful of JS calls.
	readCacheSize = 64 << 10 // 64 KiB
	// readChunkSize is the maximum single transfer across the JS bridge.
	readChunkSize = 256 << 10 // 256 KiB
	// writeChunkSize is the output chunk size streamed back to JS during create.
	writeChunkSize = 1 << 20 // 1 MiB
	// maxDirectBytes guards direct Uint8Array inputs when not streaming.
	maxDirectBytes = 1 << 30 // 1 GiB
)

// jsReaderAt implements io.ReaderAt on top of wasm-worker.js's synchronous
// FileReaderSync + File.slice() bridge (__luReadAt).
type jsReaderAt struct {
	fileID   int
	size     int64
	readFn   js.Value
	jsBuf    js.Value
	cache    []byte
	cacheOff int64
	cacheLen int
}

func newJSReaderAt(fileID int, size int64) *jsReaderAt {
	return &jsReaderAt{
		fileID: fileID,
		size:   max(size, 0),
		readFn: js.Global().Get("__luReadAt"),
		jsBuf:  js.Global().Get("Uint8Array").New(readChunkSize),
		cache:  make([]byte, readCacheSize),
	}
}

func (r *jsReaderAt) readRaw(dst []byte, off int64) (int, error) {
	if r.readFn.Type() != js.TypeFunction {
		return 0, errors.New("worker file streaming bridge is unavailable")
	}
	want := min(len(dst), readChunkSize)
	sub := r.jsBuf.Call("subarray", 0, want)
	got := r.readFn.Invoke(r.fileID, float64(off), sub).Int()
	if got <= 0 {
		return 0, io.EOF
	}
	got = min(got, want)
	js.CopyBytesToGo(dst[:got], sub.Call("subarray", 0, got))
	return got, nil
}

func (r *jsReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("negative offset")
	}
	if off >= r.size {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}

	total := 0
	for total < len(p) && off < r.size {
		// Serve from cache when available.
		if r.cacheLen > 0 && off >= r.cacheOff && off < r.cacheOff+int64(r.cacheLen) {
			start := int(off - r.cacheOff)
			n := copy(p[total:], r.cache[start:r.cacheLen])
			total += n
			off += int64(n)
			continue
		}

		rem := len(p) - total
		if rem >= readCacheSize {
			n, err := r.readRaw(p[total:], off)
			total += n
			off += int64(n)
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return total, err
			}
			continue
		}

		// Refill cache for small reads.
		n, err := r.readRaw(r.cache, off)
		if n > 0 {
			r.cacheOff = off
			r.cacheLen = n
			copied := copy(p[total:], r.cache[:n])
			total += copied
			off += int64(copied)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return total, err
		}
	}

	if total < len(p) {
		return total, io.EOF
	}
	return total, nil
}

// jsChunkWriter buffers archive output and flushes 1 MiB chunks back to the
// worker via __luWriteChunk so large archives never accumulate in WASM memory.
type jsChunkWriter struct {
	writeFn js.Value
	jsBuf   js.Value
	buf     []byte
	total   int64
}

func newJSChunkWriter() (*jsChunkWriter, error) {
	fn := js.Global().Get("__luWriteChunk")
	if fn.Type() != js.TypeFunction {
		return nil, errors.New("worker output streaming bridge is unavailable")
	}
	return &jsChunkWriter{
		writeFn: fn,
		jsBuf:   js.Global().Get("Uint8Array").New(writeChunkSize),
		buf:     make([]byte, 0, writeChunkSize),
	}, nil
}

func (w *jsChunkWriter) Write(p []byte) (int, error) {
	written := len(p)
	for len(p) > 0 {
		space := cap(w.buf) - len(w.buf)
		n := min(len(p), space)
		w.buf = append(w.buf, p[:n]...)
		p = p[n:]
		if len(w.buf) == cap(w.buf) {
			w.Flush()
		}
	}
	return written, nil
}

func (w *jsChunkWriter) Flush() {
	if len(w.buf) == 0 {
		return
	}
	n := len(w.buf)
	sub := w.jsBuf.Call("subarray", 0, n)
	js.CopyBytesToJS(sub, w.buf)
	w.writeFn.Invoke(sub)
	w.total += int64(n)
	w.buf = w.buf[:0]
}

func isFileDescriptor(v js.Value) bool {
	return v.Type() == js.TypeObject && !v.IsNull() && v.Get("__luFileId").Type() == js.TypeNumber
}

func parseFileDescriptor(v js.Value) (fileID int, name string, size int64, err error) {
	if !isFileDescriptor(v) {
		return 0, "", 0, errors.New("expected a file handle")
	}
	id := v.Get("__luFileId").Int()
	if id <= 0 {
		return 0, "", 0, errors.New("invalid file handle")
	}
	sz := max(int64(v.Get("size").Float()), 0)
	nm := ""
	if nv := v.Get("name"); nv.Type() == js.TypeString {
		nm = nv.String()
	}
	return id, nm, sz, nil
}

func sourceFromArgs(a wasmrt.Args) (src archive.Source, fileID int, streaming bool, err error) {
	name, err := a.String(0)
	if err != nil {
		return archive.Source{}, 0, false, err
	}
	v, err := a.Value(1)
	if err != nil {
		return archive.Source{}, 0, false, err
	}
	if isFileDescriptor(v) {
		id, descName, size, err := parseFileDescriptor(v)
		if err != nil {
			return archive.Source{}, 0, false, err
		}
		if name == "" {
			name = descName
		}
		return archive.Source{
			Name:   name,
			Reader: newJSReaderAt(id, size),
			Size:   size,
		}, id, true, nil
	}
	data, err := a.Bytes(1, maxDirectBytes)
	if err != nil {
		return archive.Source{}, 0, false, err
	}
	return archive.Source{Name: name, Data: data}, 0, false, nil
}

func sourceSize(src archive.Source) int64 {
	if src.Reader != nil {
		return src.Size
	}
	return int64(len(src.Data))
}

func skippedEntries(skipped []archive.SkippedEntry) []wasmrt.Object {
	out := make([]wasmrt.Object, len(skipped))
	for i, entry := range skipped {
		out[i] = wasmrt.Object{"name": entry.Name, "reason": entry.Reason}
	}
	return out
}

// list(name, fileOrBytes) returns the entries of an archive without unpacking it.
func list(a wasmrt.Args) (any, error) {
	src, _, _, err := sourceFromArgs(a)
	if err != nil {
		return nil, err
	}
	listing, err := archive.List(src, archive.StreamingLimits(sourceSize(src)))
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

// extractOne(name, fileOrBytes, entryName) unpacks a single file from the archive.
func extractOne(a wasmrt.Args) (any, error) {
	src, _, _, err := sourceFromArgs(a)
	if err != nil {
		return nil, err
	}
	entryName, err := a.String(2)
	if err != nil {
		return nil, err
	}
	file, err := archive.ExtractOne(src, entryName, archive.StreamingLimits(sourceSize(src)))
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"name": archive.DisplayName(file.Name),
		"data": file.Data,
	}, nil
}

// previewOne(name, fileOrBytes, entryName, maxBytes) reads up to maxBytes of a
// single entry for safe in-archive previewing.
func previewOne(a wasmrt.Args) (any, error) {
	src, _, _, err := sourceFromArgs(a)
	if err != nil {
		return nil, err
	}
	entryName, err := a.String(2)
	if err != nil {
		return nil, err
	}
	maxBytes, err := a.Int(3)
	if err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		return nil, errors.New("preview byte limit must be positive")
	}
	res, err := archive.ExtractOneBounded(src, entryName, int64(maxBytes), archive.StreamingLimits(sourceSize(src)))
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"name":      archive.DisplayName(res.Name),
		"data":      res.Data,
		"size":      res.Size,
		"truncated": res.Truncated,
	}, nil
}

type extractSession struct {
	extractor *archive.Extractor
	fileID    int
	pinned    bool
}

var (
	extractSessions   = map[int]*extractSession{}
	nextExtractHandle = 1
)

// extractOpen(name, fileOrBytes) opens a single-pass streaming extractor.
func extractOpen(a wasmrt.Args) (any, error) {
	src, fileID, streaming, err := sourceFromArgs(a)
	if err != nil {
		return nil, err
	}
	ex, err := archive.OpenExtractor(src, archive.StreamingLimits(sourceSize(src)))
	if err != nil {
		return nil, err
	}
	if streaming {
		if pin := js.Global().Get("__luPinFile"); pin.Type() == js.TypeFunction {
			pin.Invoke(fileID)
		}
	}
	handle := nextExtractHandle
	nextExtractHandle++
	extractSessions[handle] = &extractSession{
		extractor: ex,
		fileID:    fileID,
		pinned:    streaming,
	}
	return wasmrt.Object{
		"handle": handle,
		"format": string(ex.Format()),
	}, nil
}

// extractNext(handle) returns the next entry from an open streaming extractor.
func extractNext(a wasmrt.Args) (any, error) {
	handle, err := a.Int(0)
	if err != nil {
		return nil, err
	}
	sess, ok := extractSessions[handle]
	if !ok {
		return nil, errors.New("extraction session is not open")
	}
	file, err := sess.extractor.Next()
	if errors.Is(err, io.EOF) {
		return wasmrt.Object{
			"done":    true,
			"skipped": skippedEntries(sess.extractor.Skipped()),
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{
		"done":  false,
		"name":  archive.DisplayName(file.Name),
		"isDir": file.IsDir,
		"data":  file.Data,
	}, nil
}

// extractClose(handle) closes an open streaming extractor and releases its file.
func extractClose(a wasmrt.Args) (any, error) {
	handle, err := a.Int(0)
	if err != nil {
		return nil, err
	}
	sess, ok := extractSessions[handle]
	if !ok {
		return wasmrt.Object{"closed": false}, nil
	}
	delete(extractSessions, handle)
	sess.extractor.Close()
	if sess.pinned {
		if release := js.Global().Get("__luReleaseFile"); release.Type() == js.TypeFunction {
			release.Invoke(sess.fileID)
		}
	}
	return wasmrt.Object{"closed": true}, nil
}

// create packs files into a new archive.
//
// Streaming mode: create(format, [fileDescriptor, ...]) streams each File via
// __luReadAt and writes output chunks via __luWriteChunk, returning
// {format, totalBytes}.
//
// Direct mode (used by tests): create(format, name, bytes, ...) packs in
// memory and returns {format, data}.
func create(a wasmrt.Args) (any, error) {
	format, err := a.String(0)
	if err != nil {
		return nil, err
	}
	if a.Len() == 2 {
		v, err := a.Value(1)
		if err != nil {
			return nil, err
		}
		if v.Type() == js.TypeObject && js.Global().Get("Array").Call("isArray", v).Bool() {
			return createStreaming(archive.Format(format), v)
		}
	}

	count := (a.Len() - 1) / 2
	switch {
	case a.Len()%2 != 1:
		return nil, errors.New("every file needs a name and its data")
	case count == 0:
		return nil, errors.New("add at least one file")
	}

	files := make([]archive.InputFile, 0, count)
	for i := range count {
		name, err := a.String(1 + 2*i)
		if err != nil {
			return nil, err
		}
		data, err := a.Bytes(2+2*i, math.MaxInt)
		if err != nil {
			return nil, err
		}
		files = append(files, archive.InputFile{Name: name, Data: data})
	}
	packed, err := archive.Create(files, archive.Format(format))
	if err != nil {
		return nil, err
	}
	return wasmrt.Object{"format": format, "data": packed}, nil
}

func createStreaming(format archive.Format, list js.Value) (any, error) {
	count := list.Length()
	if count == 0 {
		return nil, errors.New("add at least one file")
	}
	streams := make([]archive.InputStream, 0, count)
	for i := range count {
		id, name, size, err := parseFileDescriptor(list.Index(i))
		if err != nil {
			return nil, fmt.Errorf("file %d: %w", i+1, err)
		}
		ra := newJSReaderAt(id, size)
		streams = append(streams, archive.InputStream{
			Name:   name,
			Size:   size,
			Reader: io.NewSectionReader(ra, 0, size),
		})
	}
	cw, err := newJSChunkWriter()
	if err != nil {
		return nil, err
	}
	if err := archive.CreateTo(cw, streams, format); err != nil {
		return nil, err
	}
	cw.Flush()
	return wasmrt.Object{"format": string(format), "totalBytes": cw.total}, nil
}
