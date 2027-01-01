//go:build js && wasm

// Command crypto-hash is the Go WebAssembly module behind the Checksum
// Generator and the Encryption / Decryption tool. It only wires action names
// to handlers; the work is done by pkg/tools/checksum and pkg/tools/envelope.
package main

import "github.com/FumingPower3925/libreutils/internal/wasmrt"

var handlers = wasmrt.Handlers{
	"hashInit":       hashInit,
	"hashText":       hashText,
	"hashUpdate":     hashUpdate,
	"hashFinal":      hashFinal,
	"hashAbort":      hashAbort,
	"encrypt":        encrypt,
	"decrypt":        decrypt,
	"decryptLegacy":  decryptLegacy,
	"hashPassword":   hashPassword,
	"verifyPassword": verifyPassword,
}

func main() {
	wasmrt.Serve(wasmrt.ABI{Module: "crypto-hash", Version: wasmrt.Version}, handlers)
}
