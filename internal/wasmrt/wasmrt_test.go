//go:build js && wasm

package wasmrt

import (
	"errors"
	"strings"
	"syscall/js"
	"testing"
)

func jsArray(items ...any) js.Value {
	array := js.Global().Get("Array").New(len(items))
	for i, item := range items {
		array.SetIndex(i, item)
	}
	return array
}

func jsBytes(data string) js.Value {
	array := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(array, []byte(data))
	return array
}

func call(handlers Handlers, action any, args js.Value) js.Value {
	return dispatch(handlers, []js.Value{js.ValueOf(action), args})
}

func TestDispatch(t *testing.T) {
	handlers := Handlers{
		"echo": func(a Args) (any, error) {
			data, err := a.Bytes(0, 16)
			if err != nil {
				return nil, err
			}
			name, err := a.String(1)
			if err != nil {
				return nil, err
			}
			return Object{"data": data, "name": name, "size": len(data)}, nil
		},
		"fail":    func(Args) (any, error) { return nil, errors.New("no such thing") },
		"panic":   func(Args) (any, error) { panic("boom") },
		"nilmap":  func(Args) (any, error) { var m map[string]int; m["x"] = 1; return nil, nil },
		"badtype": func(Args) (any, error) { return struct{}{}, nil },
		"nothing": func(Args) (any, error) { return nil, nil },
	}

	ok := call(handlers, "echo", jsArray(jsBytes("hello"), "greeting"))
	if !ok.Get("ok").Bool() {
		t.Fatalf("echo failed: %s", ok.Get("error").String())
	}
	result := ok.Get("result")
	data := result.Get("data")
	if !data.InstanceOf(js.Global().Get("Uint8Array")) || data.Length() != 5 || data.Index(1).Int() != 'e' {
		t.Error("the bytes did not come back as a Uint8Array with the same content")
	}
	if result.Get("name").String() != "greeting" || result.Get("size").Int() != 5 {
		t.Errorf("result = %s", js.Global().Get("JSON").Call("stringify", result).String())
	}
	if nothing := call(handlers, "nothing", jsArray()); !nothing.Get("ok").Bool() || !nothing.Get("result").IsNull() {
		t.Error("a nil result must arrive as null")
	}

	for name, tc := range map[string]struct {
		outcome js.Value
		want    string
	}{
		"handler error":       {call(handlers, "fail", jsArray()), "no such thing"},
		"panic":               {call(handlers, "panic", jsArray()), "internal error: boom"},
		"runtime panic":       {call(handlers, "nilmap", jsArray()), "internal error: assignment to entry in nil map"},
		"unsupported result":  {call(handlers, "badtype", jsArray()), "cannot be handed to JavaScript"},
		"unknown action":      {call(handlers, "missing", jsArray()), `unknown action "missing"`},
		"prototype name":      {call(handlers, "constructor", jsArray()), `unknown action "constructor"`},
		"action not a string": {call(handlers, 7, jsArray()), "needs an action name"},
		"args not a list":     {call(handlers, "echo", js.ValueOf("x")), "needs an action name"},
		"too few values":      {dispatch(handlers, []js.Value{js.ValueOf("echo")}), "needs an action name"},
		"missing argument":    {call(handlers, "echo", jsArray(jsBytes("x"))), "argument 2 is missing"},
		"wrong argument type": {call(handlers, "echo", jsArray("text", "name")), "argument 1 must be a Uint8Array"},
		"input over limit":    {call(handlers, "echo", jsArray(jsBytes(strings.Repeat("x", 17)), "name")), "input too large: the input is 17 bytes; the limit is 16 bytes"},
	} {
		if tc.outcome.Get("ok").Bool() || !strings.Contains(tc.outcome.Get("error").String(), tc.want) {
			t.Errorf("%s: outcome = %s, want an error mentioning %q", name, js.Global().Get("JSON").Call("stringify", tc.outcome).String(), tc.want)
		}
	}
}

func TestInvoke(t *testing.T) {
	handlers := Handlers{
		"double": func(a Args) (any, error) {
			data, err := a.Bytes(0, 8)
			if err != nil {
				return nil, err
			}
			return Object{"data": append(data, data...)}, nil
		},
	}
	result, err := Invoke(handlers, "double", []byte("ab"))
	if err != nil || string(GoBytes(result.Get("data"))) != "abab" {
		t.Errorf("Invoke = %v, %v", result, err)
	}
	if _, err := Invoke(handlers, "double", []byte("123456789")); err == nil || !strings.Contains(err.Error(), ErrTooLarge.Error()) {
		t.Errorf("an input over the limit gave %v", err)
	}
	if _, err := Invoke(handlers, "double", "text"); err == nil {
		t.Error("a string was accepted as bytes")
	}
	if _, err := Invoke(handlers, "double", make(chan int)); err == nil {
		t.Error("an argument that cannot be converted was accepted")
	}
}

func TestArgs(t *testing.T) {
	args := Args{values: []js.Value{
		jsBytes("abc"), js.ValueOf("text"), js.ValueOf(42), js.ValueOf(1.5), js.Null(), js.Undefined(),
		js.Global().Get("ArrayBuffer").New(4), jsArray(1, 2), js.ValueOf("tail"),
	}}
	if args.Len() != 9 {
		t.Fatalf("Len = %d", args.Len())
	}
	if b, err := args.Bytes(0, 3); err != nil || string(b) != "abc" {
		t.Errorf("Bytes = %q, %v", b, err)
	}
	if _, err := args.Bytes(0, 2); err == nil {
		t.Error("Bytes accepted more than the limit")
	}
	// Only a Uint8Array is bytes: not a string, a number, null, undefined,
	// a bare ArrayBuffer or a plain array.
	for _, i := range []int{1, 2, 4, 5, 6, 7, 99, -1} {
		if _, err := args.Bytes(i, 1<<20); err == nil {
			t.Errorf("Bytes(%d) accepted a value that is not a Uint8Array", i)
		}
	}
	if s, err := args.String(1); err != nil || s != "text" {
		t.Errorf("String = %q, %v", s, err)
	}
	for _, i := range []int{0, 2, 4, 5, 99} {
		if _, err := args.String(i); err == nil {
			t.Errorf("String(%d) accepted a value that is not a string", i)
		}
	}
	if n, err := args.Int(2); err != nil || n != 42 {
		t.Errorf("Int = %d, %v", n, err)
	}
	for _, i := range []int{1, 3, 4, 99} {
		if _, err := args.Int(i); err == nil {
			t.Errorf("Int(%d) accepted a value that is not a whole number", i)
		}
	}
	if tail, err := args.Strings(8); err != nil || len(tail) != 1 || tail[0] != "tail" {
		t.Errorf("Strings = %q, %v", tail, err)
	}
	if _, err := args.Strings(7); err == nil {
		t.Error("Strings accepted a list")
	}
	if none, err := args.Strings(20); err != nil || len(none) != 0 {
		t.Errorf("Strings past the end = %q, %v", none, err)
	}
}

func TestToJS(t *testing.T) {
	stringify := func(v any) string {
		value, err := ToJS(v)
		if err != nil {
			t.Fatalf("ToJS(%#v): %v", v, err)
		}
		return js.Global().Get("JSON").Call("stringify", value).String()
	}
	for want, v := range map[string]any{
		`null`:                         nil,
		`true`:                         true,
		`"text"`:                       "text",
		`7`:                            7,
		`9007199254740991`:             int64(1<<53 - 1),
		`1.5`:                          1.5,
		`["a","b"]`:                    []string{"a", "b"},
		`[]`:                           []string{},
		`[1,"two",[true]]`:             []any{1, "two", []any{true}},
		`[{"n":1},{"n":2}]`:            []Object{{"n": 1}, {"n": 2}},
		`{"list":[],"nested":{"k":1}}`: Object{"nested": Object{"k": 1}, "list": []any{}},
	} {
		// Object keys have no fixed order in Go; compare through a second
		// round of parsing for the one case with two keys.
		got := stringify(v)
		if got != want && (!strings.Contains(want, "nested") || got != `{"nested":{"k":1},"list":[]}`) {
			t.Errorf("ToJS(%#v) = %s, want %s", v, got, want)
		}
	}
	bytes, err := ToJS([]byte{1, 2, 3})
	if err != nil || !bytes.InstanceOf(js.Global().Get("Uint8Array")) || bytes.Length() != 3 || bytes.Index(2).Int() != 3 {
		t.Errorf("[]byte did not become a Uint8Array: %v", err)
	}
	for _, bad := range []any{struct{}{}, uint8(1), []int{1}, Object{"deep": []any{make(chan int)}}} {
		if _, err := ToJS(bad); err == nil {
			t.Errorf("ToJS(%T) succeeded", bad)
		}
	}
}
