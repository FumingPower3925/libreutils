//go:build js && wasm

// Package wasmrt is the small runtime every LibreUtils WebAssembly module is
// built on. A module's main function names its actions and hands them to
// Serve; this package does the rest: it publishes the actions to JavaScript,
// converts arguments and results, turns panics into ordinary errors, and
// tells the worker when the module is ready.
//
// It is the only place, together with the modules' main packages, that
// touches syscall/js. The engines under pkg/tools never do.
package wasmrt

import (
	"errors"
	"fmt"
	"runtime/debug"
	"syscall/js"
)

// MemoryLimit is the soft limit handed to the garbage collector. Browsers cap
// a WebAssembly memory at a few gigabytes and many phones far below that;
// with a limit the collector works harder as the heap approaches it, instead
// of letting garbage push the module over the edge.
const MemoryLimit = 1 << 30

// ABI identifies a module to the worker that loaded it. The worker refuses a
// module whose name or version is not the one it asked for, which can only
// happen when scripts and modules of different builds are mixed.
type ABI struct {
	Module  string
	Version int
}

// Version is the current version of the calling convention between the
// worker script and the modules.
const Version = 1

// Handler runs one action. Its result must be made of the types ToJS
// understands.
type Handler func(Args) (any, error)

// Handlers maps action names to their handlers.
type Handlers map[string]Handler

// Object is a JavaScript object in the making.
type Object = map[string]any

// Serve publishes the handlers as self.libreutilsWasm.call(action, args),
// reports readiness through self.__onWasmReady(module, version), and then
// blocks forever: the module lives as long as its worker.
func Serve(abi ABI, handlers Handlers) {
	debug.SetMemoryLimit(MemoryLimit)

	api := js.Global().Get("Object").New()
	api.Set("module", abi.Module)
	api.Set("abi", abi.Version)
	api.Set("call", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return dispatch(handlers, args)
	}))
	js.Global().Set("libreutilsWasm", api)

	if ready := js.Global().Get("__onWasmReady"); ready.Type() == js.TypeFunction {
		ready.Invoke(abi.Module, abi.Version)
	}
	select {}
}

// dispatch runs one call and always returns an object: {ok: true, result} or
// {ok: false, error}. A panic in a handler becomes an error like any other,
// so that one bad input does not take the module down.
func dispatch(handlers Handlers, args []js.Value) (outcome js.Value) {
	defer func() {
		if r := recover(); r != nil {
			outcome = failure(fmt.Sprintf("internal error: %v", r))
		}
	}()

	if len(args) != 2 || args[0].Type() != js.TypeString || !isArray(args[1]) {
		return failure("a call needs an action name and a list of arguments")
	}
	handler, ok := handlers[args[0].String()]
	if !ok {
		return failure(fmt.Sprintf("unknown action %q", args[0].String()))
	}

	list := make([]js.Value, args[1].Length())
	for i := range list {
		list[i] = args[1].Index(i)
	}
	result, err := handler(Args{values: list})
	if err != nil {
		return failure(err.Error())
	}
	value, err := ToJS(result)
	if err != nil {
		return failure("internal error: " + err.Error())
	}
	out := js.Global().Get("Object").New()
	out.Set("ok", true)
	out.Set("result", value)
	return out
}

func failure(message string) js.Value {
	out := js.Global().Get("Object").New()
	out.Set("ok", false)
	out.Set("error", message)
	return out
}

func isArray(v js.Value) bool {
	return v.Type() == js.TypeObject && js.Global().Get("Array").Call("isArray", v).Bool()
}

// ErrTooLarge is returned by Args.Bytes for an input over the given limit.
var ErrTooLarge = errors.New("input too large")

// Invoke runs one action the way the worker does and returns its result. The
// arguments are converted as results are. It exists so that the modules can
// test their handlers through the same path a real call takes.
func Invoke(handlers Handlers, action string, args ...any) (js.Value, error) {
	list := js.Global().Get("Array").New(len(args))
	for i, arg := range args {
		value, err := ToJS(arg)
		if err != nil {
			return js.Undefined(), err
		}
		list.SetIndex(i, value)
	}
	outcome := dispatch(handlers, []js.Value{js.ValueOf(action), list})
	if !outcome.Get("ok").Bool() {
		return js.Undefined(), errors.New(outcome.Get("error").String())
	}
	return outcome.Get("result"), nil
}

// GoBytes copies a Uint8Array out of a result.
func GoBytes(v js.Value) []byte {
	buf := make([]byte, v.Get("byteLength").Int())
	js.CopyBytesToGo(buf, v)
	return buf
}

// Args are the arguments of one call.
type Args struct {
	values []js.Value
}

// Len returns the number of arguments.
func (a Args) Len() int {
	return len(a.values)
}

func (a Args) at(i int) (js.Value, error) {
	if i < 0 || i >= len(a.values) {
		return js.Undefined(), fmt.Errorf("argument %d is missing", i+1)
	}
	return a.values[i], nil
}

// Value returns argument i as a raw JavaScript value.
func (a Args) Value(i int) (js.Value, error) {
	return a.at(i)
}

// Bytes copies argument i, which must be a Uint8Array of at most limit bytes,
// into Go memory. The limit is checked before anything is allocated.
func (a Args) Bytes(i, limit int) ([]byte, error) {
	v, err := a.at(i)
	if err != nil {
		return nil, err
	}
	if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, fmt.Errorf("argument %d must be a Uint8Array", i+1)
	}
	n := v.Get("byteLength").Int()
	if n > limit {
		return nil, fmt.Errorf("%w: the input is %d bytes; the limit is %d bytes", ErrTooLarge, n, limit)
	}
	buf := make([]byte, n)
	js.CopyBytesToGo(buf, v)
	return buf, nil
}

// String returns argument i, which must be a string.
func (a Args) String(i int) (string, error) {
	v, err := a.at(i)
	if err != nil {
		return "", err
	}
	if v.Type() != js.TypeString {
		return "", fmt.Errorf("argument %d must be a string", i+1)
	}
	return v.String(), nil
}

// Int returns argument i, which must be a whole number.
func (a Args) Int(i int) (int, error) {
	v, err := a.at(i)
	if err != nil {
		return 0, err
	}
	if v.Type() != js.TypeNumber {
		return 0, fmt.Errorf("argument %d must be a number", i+1)
	}
	f := v.Float()
	if f != float64(int32(f)) {
		return 0, fmt.Errorf("argument %d must be a whole number", i+1)
	}
	return int(f), nil
}

// Strings returns the arguments from index i on, all of which must be strings.
func (a Args) Strings(from int) ([]string, error) {
	out := make([]string, 0, max(len(a.values)-from, 0))
	for i := from; i < len(a.values); i++ {
		s, err := a.String(i)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

var errUnsupported = errors.New("a result holds a value that cannot be handed to JavaScript")

// ToJS converts a handler's result. It understands nil, booleans, strings,
// integers, float64, []byte (as a Uint8Array), []string, []any, Object and
// []Object.
//
// There is deliberately no way to hand over a struct through its JSON
// encoding: encoding/json would add well over a mebibyte to every module.
func ToJS(v any) (js.Value, error) {
	switch v := v.(type) {
	case nil:
		return js.Null(), nil
	case js.Value:
		return v, nil
	case bool, string, int, int64, float64:
		return js.ValueOf(v), nil
	case []byte:
		array := js.Global().Get("Uint8Array").New(len(v))
		js.CopyBytesToJS(array, v)
		return array, nil
	case []string:
		array := js.Global().Get("Array").New(len(v))
		for i, s := range v {
			array.SetIndex(i, s)
		}
		return array, nil
	case []any:
		return listToJS(v)
	case []Object:
		items := make([]any, len(v))
		for i, item := range v {
			items[i] = item
		}
		return listToJS(items)
	case Object:
		object := js.Global().Get("Object").New()
		for key, item := range v {
			value, err := ToJS(item)
			if err != nil {
				return js.Undefined(), err
			}
			object.Set(key, value)
		}
		return object, nil
	}
	return js.Undefined(), fmt.Errorf("%w: %T", errUnsupported, v)
}

func listToJS(items []any) (js.Value, error) {
	array := js.Global().Get("Array").New(len(items))
	for i, item := range items {
		value, err := ToJS(item)
		if err != nil {
			return js.Undefined(), err
		}
		array.SetIndex(i, value)
	}
	return array, nil
}
