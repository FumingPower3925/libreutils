//go:build js && wasm

// Command archive-manager is the Go WebAssembly module behind the Archive
// Manager. It wires action names to handlers and bridges browser File handles
// via FileReaderSync to pkg/tools/archive.
package main

import "github.com/FumingPower3925/libreutils/internal/wasmrt"

var handlers = wasmrt.Handlers{
	"list":         list,
	"extractOne":   extractOne,
	"previewOne":   previewOne,
	"extractOpen":  extractOpen,
	"extractNext":  extractNext,
	"extractClose": extractClose,
	"create":       create,
}

func main() {
	wasmrt.Serve(wasmrt.ABI{Module: "archive-manager", Version: wasmrt.Version}, handlers)
}
