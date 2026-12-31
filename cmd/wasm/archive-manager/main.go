//go:build js && wasm

package main

import (
	"fmt"
	"syscall/js"

	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
)

func main() {
	api := js.Global().Get("Object").New()
	api.Set("list", js.FuncOf(handleList))
	api.Set("extract", js.FuncOf(handleExtract))
	api.Set("create", js.FuncOf(handleCreate))
	js.Global().Set("libreutilsWasm", api)

	if cb := js.Global().Get("__onWasmReady"); cb.Type() == js.TypeFunction {
		cb.Invoke("archive-manager")
	}

	select {}
}

func bytesFromJS(v js.Value) []byte {
	n := v.Get("byteLength").Int()
	buf := make([]byte, n)
	js.CopyBytesToGo(buf, v)
	return buf
}

func bytesToJS(b []byte) js.Value {
	arr := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(arr, b)
	return arr
}

func errorResult(msg string) js.Value {
	obj := js.Global().Get("Object").New()
	obj.Set("ok", false)
	obj.Set("error", msg)
	return obj
}

func handleList(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 2 {
		return errorResult("expected filename and archive bytes")
	}
	filename := args[0].String()
	data := bytesFromJS(args[1])
	format := archive.DetectFormat(filename, data)
	entries, err := archive.List(data, format)
	if err != nil {
		return errorResult(err.Error())
	}

	jsEntries := js.Global().Get("Array").New(len(entries))
	for i, e := range entries {
		item := js.Global().Get("Object").New()
		item.Set("name", e.Name)
		item.Set("size", e.Size)
		item.Set("compressedSize", e.CompressedSize)
		item.Set("isDir", e.IsDir)
		item.Set("modTime", e.ModTime)
		jsEntries.SetIndex(i, item)
	}

	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("format", string(format))
	out.Set("entries", jsEntries)
	return out
}

func handleExtract(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 2 {
		return errorResult("expected filename and archive bytes")
	}
	filename := args[0].String()
	data := bytesFromJS(args[1])
	format := archive.DetectFormat(filename, data)
	files, err := archive.Extract(data, format, archive.ExtractOptions{})
	if err != nil {
		return errorResult(err.Error())
	}

	jsFiles := js.Global().Get("Array").New(len(files))
	for i, f := range files {
		item := js.Global().Get("Object").New()
		item.Set("name", f.Name)
		item.Set("isDir", f.IsDir)
		item.Set("data", bytesToJS(f.Data))
		jsFiles.SetIndex(i, item)
	}

	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("format", string(format))
	out.Set("files", jsFiles)
	return out
}

func handleCreate(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 2 {
		return errorResult("expected format and file list")
	}
	format := archive.Format(args[0].String())
	jsFiles := args[1]
	count := jsFiles.Length()
	inputs := make([]archive.InputFile, 0, count)
	for i := 0; i < count; i++ {
		item := jsFiles.Index(i)
		inputs = append(inputs, archive.InputFile{
			Name: item.Get("name").String(),
			Data: bytesFromJS(item.Get("data")),
		})
	}

	blob, err := archive.Create(inputs, format)
	if err != nil {
		return errorResult(err.Error())
	}

	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("format", string(format))
	out.Set("data", bytesToJS(blob))
	return out
}
