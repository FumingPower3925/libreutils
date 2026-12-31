//go:build js && wasm

package main

import (
	"fmt"
	"syscall/js"

	"github.com/FumingPower3925/libreutils/pkg/tools/metadatascrubber"
)

func main() {
	api := js.Global().Get("Object").New()
	api.Set("scrub", js.FuncOf(handleScrub))
	api.Set("detectFormat", js.FuncOf(handleDetectFormat))
	js.Global().Set("libreutilsWasm", api)

	if cb := js.Global().Get("__onWasmReady"); cb.Type() == js.TypeFunction {
		cb.Invoke("metadata-scrubber")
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

func handleDetectFormat(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = string(metadatascrubber.FormatUnknown)
		}
	}()
	if len(args) < 1 {
		return string(metadatascrubber.FormatUnknown)
	}
	return string(metadatascrubber.DetectFormat(bytesFromJS(args[0])))
}

func handleScrub(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 1 {
		return errorResult("missing file bytes")
	}
	input := bytesFromJS(args[0])
	cleaned, report, err := metadatascrubber.Scrub(input)
	if err != nil {
		return errorResult(err.Error())
	}

	fields := js.Global().Get("Array").New(len(report.FieldsRemoved))
	for i, f := range report.FieldsRemoved {
		fields.SetIndex(i, f)
	}
	notes := js.Global().Get("Array").New(len(report.Notes))
	for i, n := range report.Notes {
		notes.SetIndex(i, n)
	}

	repObj := js.Global().Get("Object").New()
	repObj.Set("format", string(report.Format))
	repObj.Set("originalSize", report.OriginalSize)
	repObj.Set("scrubbedSize", report.ScrubbedSize)
	repObj.Set("bytesRemoved", report.BytesRemoved)
	repObj.Set("metadataBytesCleared", report.MetadataBytesCleared)
	repObj.Set("fieldsRemoved", fields)
	repObj.Set("notes", notes)

	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("data", bytesToJS(cleaned))
	out.Set("report", repObj)
	return out
}
