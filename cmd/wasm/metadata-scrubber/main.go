//go:build js && wasm

// Command metadata-scrubber is the Go WebAssembly module behind the Metadata
// Scrubber. It only wires action names to handlers; the work is done by
// pkg/tools/metadatascrubber.
package main

import "github.com/FumingPower3925/libreutils/internal/wasmrt"

var handlers = wasmrt.Handlers{
	"scrub": scrub,
}

func main() {
	wasmrt.Serve(wasmrt.ABI{Module: "metadata-scrubber", Version: wasmrt.Version}, handlers)
}
