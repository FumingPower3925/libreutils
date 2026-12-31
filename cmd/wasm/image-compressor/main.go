//go:build js && wasm

// Command image-compressor is the Go WebAssembly module behind the Image
// Compressor. It wires action names to handlers; the work is done by
// pkg/tools/imagecompress.
package main

import "github.com/FumingPower3925/libreutils/internal/wasmrt"

var handlers = wasmrt.Handlers{
	"compress":   compress,
	"decode":     decode,
	"encodeRGBA": encodeRGBA,
}

func main() {
	wasmrt.Serve(wasmrt.ABI{Module: "image-compressor", Version: wasmrt.Version}, handlers)
}
