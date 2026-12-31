//go:build js && wasm

// Command archive-manager is the Go WebAssembly module behind the Archive
// Manager. It only wires action names to handlers; the work is done by
// pkg/tools/archive.
package main

import "github.com/FumingPower3925/libreutils/internal/wasmrt"

var handlers = wasmrt.Handlers{
	"list":    list,
	"extract": extract,
	"create":  create,
}

func main() {
	wasmrt.Serve(wasmrt.ABI{Module: "archive-manager", Version: wasmrt.Version}, handlers)
}
