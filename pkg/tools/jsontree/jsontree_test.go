package jsontree

import (
	"errors"
	"strings"
	"testing"
)

func TestParseAndWrite(t *testing.T) {
	for _, tc := range []struct {
		name, in, compact string
	}{
		{"scalar", ` 42 `, `42`},
		{"number text is kept", `[1.50, 1E3, -0, 12345678901234567890]`, `[1.50,1E3,-0,12345678901234567890]`},
		{"escapes", `"a\u00e9\n\"\\\/\ud83d\ude00"`, `"aé\n\"\\/😀"`},
		{"lone surrogates", `"\ud800x\udc00"`, "\"\ufffdx\ufffd\""},
		{"keys keep their order", `{"b":1,"a":{"z":[],"y":{}},"c":null}`, `{"b":1,"a":{"z":[],"y":{}},"c":null}`},
		{"a repeated key keeps its place and its last value", `{"a":1,"b":2,"a":3}`, `{"a":3,"b":2}`},
		{"control characters are escaped", `"\u0001\u001f"`, `"\u0001\u001f"`},
	} {
		v, err := Parse(tc.in, Options{})
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := Write(v, ""); got != tc.compact {
			t.Errorf("%s: wrote %s, want %s", tc.name, got, tc.compact)
		}
	}
}

func TestWriteIndented(t *testing.T) {
	v, err := Parse(`{"a":[1,{"b":null}],"c":{},"d":[]}`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"a\": [\n    1,\n    {\n      \"b\": null\n    }\n  ],\n  \"c\": {},\n  \"d\": []\n}"
	if got := Write(v, "  "); got != want {
		t.Errorf("wrote\n%s\nwant\n%s", got, want)
	}
}

func TestExtensions(t *testing.T) {
	jsonc := Options{Comments: true, TrailingCommas: true}
	v, err := Parse("// lead\n{\n  /* block */ \"a\": [1, 2, ], // trail\n  \"b\": \"//not a comment\", }\n/* end */", jsonc)
	if err != nil {
		t.Fatal(err)
	}
	if got := Write(v, ""); got != `{"a":[1,2],"b":"//not a comment"}` {
		t.Errorf("wrote %s", got)
	}
	for _, in := range []string{"// lead\n1", "[1,]", "/* x */ 1"} {
		if _, err := Parse(in, Options{}); err == nil {
			t.Errorf("%q reads as strict JSON", in)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		opt      Options
	}{
		{``, "line 1, column 1: Unexpected end of input, expected a value", Options{}},
		{`{"a":1,}`, "line 1, column 7: Trailing comma is not allowed", Options{}},
		{"{\n  a: 1\n}", "line 2, column 3: Unexpected \"a\", expected a string key or \"}\" (keys must be in double quotes)", Options{}},
		{`[1, 2`, "line 1, column 6: Unexpected end of input, expected \",\" or \"]\"", Options{}},
		{`"abc`, "line 1, column 1: Unterminated string", Options{}},
		{`01`, "line 1, column 2: Leading zeros are not allowed in numbers", Options{}},
		{"[1]\n\n  x", "line 3, column 3: Unexpected \"x\" after the end of the value", Options{}},
		{`// c`, "line 1, column 1: Unexpected \"/\", expected a value (comments are not allowed in JSON)", Options{}},
		{`{"é😀": x}`, "line 1, column 8: Unexpected \"x\", expected a value", Options{}},
		{"/* open", "line 1, column 1: Unterminated comment", Options{Comments: true}},
		{`'a'`, "line 1, column 1: Unexpected \"'\", expected a value (use double quotes for strings and keys)", Options{}},
		{"\"a\tb\"", "line 1, column 3: Unescaped control character U+0009 in a string", Options{}},
		{`"\x"`, `line 1, column 2: Invalid escape: a backslash followed by "x"`, Options{}},
		{`"\u12g4"`, `line 1, column 6: Invalid \u escape, expected 4 hexadecimal digits`, Options{}},
		{strings.Repeat("[", MaxDepth+1), "line 1, column 1001: Nesting is deeper than 1000 levels", Options{}},
	} {
		_, err := Parse(tc.in, tc.opt)
		if err == nil {
			t.Errorf("%q is accepted", tc.in)
		} else if err.Error() != tc.want {
			t.Errorf("%q:\n got %s\nwant %s", tc.in, err, tc.want)
		}
	}
	if _, err := Parse("\xff", Options{}); !errors.Is(err, ErrInvalidText) {
		t.Errorf("invalid UTF-8 gives %v", err)
	}
}

func TestLargeObject(t *testing.T) {
	var b strings.Builder
	b.WriteByte('{')
	for i := range 2000 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`"k`)
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString(string(rune('a' + i%26)))
		b.WriteString(`":`)
		b.WriteString("1")
	}
	b.WriteByte('}')
	v, err := Parse(b.String(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Get("kaa") != nil && v.Get("nothing") != nil {
		t.Error("lookup finds what is not there")
	}
	if v.Get("ka") == nil {
		t.Error("lookup misses a key")
	}
	v.Set("ka", NewString("x"))
	if v.Get("ka").Str != "x" {
		t.Error("Set did not replace")
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{`{"a":[1,2,{"b":null}],"c":"x"}`, `[1,]`, `// x` + "\n1", `"\ud800"`, `{"a":1,"a":2}`, "/* x"} {
		f.Add(seed, true)
		f.Add(seed, false)
	}
	f.Fuzz(func(t *testing.T, text string, extensions bool) {
		v, err := Parse(text, Options{Comments: extensions, TrailingCommas: extensions})
		if err != nil {
			return
		}
		// What is written reads back as the same text.
		out := Write(v, "")
		again, err := Parse(out, Options{})
		if err != nil {
			t.Fatalf("%q was written as %q, which does not read: %v", text, out, err)
		}
		if Write(again, "") != out {
			t.Fatalf("%q does not read back the same", out)
		}
	})
}
