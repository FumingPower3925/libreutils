//go:build js && wasm

package main

import (
	"fmt"
	"syscall/js"

	"github.com/FumingPower3925/libreutils/pkg/tools/checksum"
	"github.com/FumingPower3925/libreutils/pkg/tools/crypto"
)

func main() {
	api := js.Global().Get("Object").New()
	api.Set("hashAll", js.FuncOf(handleHashAll))
	api.Set("verify", js.FuncOf(handleVerify))
	api.Set("encrypt", js.FuncOf(handleEncrypt))
	api.Set("decrypt", js.FuncOf(handleDecrypt))
	js.Global().Set("libreutilsWasm", api)

	if cb := js.Global().Get("__onWasmReady"); cb.Type() == js.TypeFunction {
		cb.Invoke("crypto-hash")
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

func handleHashAll(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 1 {
		return errorResult("missing input bytes")
	}
	all := checksum.HashAll(bytesFromJS(args[0]))
	digests := js.Global().Get("Object").New()
	for k, v := range all {
		digests.Set(k, v)
	}
	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("digests", digests)
	return out
}

func handleVerify(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 3 {
		return errorResult("expected algorithm, bytes, and expected digest")
	}
	ok, actual, err := checksum.Verify(args[0].String(), bytesFromJS(args[1]), args[2].String())
	if err != nil {
		return errorResult(err.Error())
	}
	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("matched", ok)
	out.Set("actual", actual)
	return out
}

func handleEncrypt(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 2 {
		return errorResult("expected plaintext bytes and password")
	}
	outBytes, err := crypto.Encrypt(bytesFromJS(args[0]), args[1].String())
	if err != nil {
		return errorResult(err.Error())
	}
	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("data", bytesToJS(outBytes))
	return out
}

func handleDecrypt(_ js.Value, args []js.Value) (res any) {
	defer func() {
		if r := recover(); r != nil {
			res = errorResult(fmt.Sprintf("internal error: %v", r))
		}
	}()
	if len(args) < 2 {
		return errorResult("expected envelope bytes and password")
	}
	outBytes, err := crypto.Decrypt(bytesFromJS(args[0]), args[1].String())
	if err != nil {
		return errorResult(err.Error())
	}
	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("data", bytesToJS(outBytes))
	return out
}
