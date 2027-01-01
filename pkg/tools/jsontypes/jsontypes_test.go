package jsontypes

import (
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

func infer(t *testing.T, text string) *Shape {
	t.Helper()
	s, err := Infer(text)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestInferErrors(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "there is no JSON to read: paste a sample"},
		{" \n", "there is no JSON to read: paste a sample"},
		{`{"a": }`, `line 1, column 7: Unexpected "}", expected a value`},
		{"[1,\n2,\nx]", `line 3, column 1: Unexpected "x", expected a value`},
		{`{"a":1,}`, "line 1, column 7: Trailing comma is not allowed"},
	} {
		if _, err := Infer(tc.in); err == nil || err.Error() != tc.want {
			t.Errorf("%q: got %v, want %s", tc.in, err, tc.want)
		}
	}
}

func TestGo(t *testing.T) {
	s := infer(t, `{"id":1,"user_id":"x","items":[{"sku":"a","qty":2,"note":null,"opts":{"c":1}},{"sku":"b","qty":2.5,"note":"hi"}],"when":"2024-05-01T10:00:00Z","misc":[1,"a"],"free":{}}`)
	want := `package main

import "time"

type Root struct {
	ID     int            ` + "`json:\"id\"`" + `
	UserID string         ` + "`json:\"user_id\"`" + `
	Items  []Item         ` + "`json:\"items\"`" + `
	When   time.Time      ` + "`json:\"when\"`" + `
	Misc   []any          ` + "`json:\"misc\"`" + `
	Free   map[string]any ` + "`json:\"free\"`" + `
}

type Item struct {
	Sku  string  ` + "`json:\"sku\"`" + `
	Qty  float64 ` + "`json:\"qty\"`" + `
	Note *string ` + "`json:\"note,omitempty\"`" + `
	Opts *Opts   ` + "`json:\"opts,omitempty\"`" + `
}

type Opts struct {
	C int ` + "`json:\"c\"`" + `
}
`
	if got := s.Go(Options{OmitEmpty: true}); got != want {
		t.Errorf("Go:\n%s\nwant\n%s", got, want)
	}
	inline := s.Go(Options{Inline: true})
	for _, want := range []string{"\tItems  []struct {\n\t\tSku  string  `json:\"sku\"`\n", "\t\tOpts struct {\n\t\t\tC int `json:\"c\"`\n\t\t} `json:\"opts\"`\n", "\t} `json:\"items\"`\n"} {
		if !strings.Contains(inline, want) {
			t.Errorf("the inline Go lacks %q:\n%s", want, inline)
		}
	}
	if strings.Contains(inline, "omitempty") || strings.Contains(inline, "type Item") {
		t.Errorf("the inline Go has what it should not:\n%s", inline)
	}
}

func TestGoRoots(t *testing.T) {
	for _, tc := range []struct{ in, root, want string }{
		{`[{"id":1},{"id":2,"x":true}]`, "", "type Root []RootItem\n\ntype RootItem struct {\n\tID int  `json:\"id\"`\n\tX  bool `json:\"x\"`\n}\n"},
		{`"hi"`, "name", "type Name string\n"},
		{`[]`, "", "type Root []any\n"},
		{`null`, "", "type Root any\n"},
		{`{}`, "", "type Root map[string]any\n"},
		{`[[1.5]]`, "Matrix", "type Matrix [][]float64\n"},
		{`{"a":1}`, "2fa", "type T2fa struct {\n\tA int `json:\"a\"`\n}\n"},
		{`{"a":1,"A":2,"a_":3}`, "", "type Root struct {\n\tA  int `json:\"a\"`\n\tA2 int `json:\"A\"`\n\tA3 int `json:\"a_\"`\n}\n"},
	} {
		got := infer(t, tc.in).Go(Options{RootName: tc.root})
		if got != "package main\n\n"+tc.want {
			t.Errorf("%s as %q:\n%s\nwant\n%s", tc.in, tc.root, got, tc.want)
		}
	}
}

func TestTypeScript(t *testing.T) {
	s := infer(t, `{"id":1,"tags":["a"],"owner":{"name":"x","age":null},"rows":[{"k":1},{"k":"s","extra":true}],"mixed":[1,"a",null],"odd key":1,"n":null,"deep":{"list":[[1]]}}`)
	want := `export interface Root {
  id: number;
  tags: string[];
  owner: Owner;
  rows: Row[];
  mixed: (string | number | null)[];
  "odd key": number;
  n: null;
  deep: Deep;
}

export interface Owner {
  name: string;
  age: null;
}

export interface Row {
  k: string | number;
  extra?: boolean;
}

export interface Deep {
  list: number[][];
}
`
	if got := s.TypeScript(Options{}); got != want {
		t.Errorf("TypeScript:\n%s\nwant\n%s", got, want)
	}
	alias := s.TypeScript(Options{Alias: true, Inline: true, RootName: "Doc"})
	for _, want := range []string{"export type Doc = {\n  id: number;\n", "  owner: {\n    name: string;\n    age: null;\n  };\n", "  rows: ({\n    k: string | number;\n    extra?: boolean;\n  })[];\n"} {
		if want == "  rows: ({\n    k: string | number;\n    extra?: boolean;\n  })[];\n" {
			want = "  rows: {\n    k: string | number;\n    extra?: boolean;\n  }[];\n"
		}
		if !strings.Contains(alias, want) {
			t.Errorf("the inline alias lacks %q:\n%s", want, alias)
		}
	}
	if !strings.HasSuffix(alias, "};\n") {
		t.Errorf("an alias ends with a semicolon:\n%s", alias)
	}
	for _, tc := range []struct{ in, want string }{
		{`[{"a":1}]`, "export type Root = RootItem[];\n\nexport interface RootItem {\n  a: number;\n}\n"},
		{`[1,null]`, "export type Root = (number | null)[];\n"},
		{`[]`, "export type Root = unknown[];\n"},
		{`null`, "export type Root = null;\n"},
		{`{}`, "export type Root = Record<string, unknown>;\n"},
	} {
		if got := infer(t, tc.in).TypeScript(Options{}); got != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", tc.in, got, tc.want)
		}
	}
}

func TestSchema(t *testing.T) {
	s := infer(t, `[{"id":1,"email":"a@b.co","when":"2024-01-02T03:04:05Z","day":"2024-01-02","uuid":"018f3f1e-7b1c-7c3a-9d52-2f6b5c1e4a90","url":"https://x.y/z","name":"n","tags":["a"]},
		{"id":2.5,"email":"c@d.org","when":"2024-01-03T03:04:05Z","day":"2024-01-03","uuid":"018f3f1e-7b1c-7c3a-9d52-2f6b5c1e4a91","url":"https://x.y/w","name":null,"tags":[],"opt":1,"u":1},{"u":"s"}]`)
	got := s.Schema(Options{RootName: "people"})
	v, err := jsontree.Parse(got, jsontree.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Get("$schema").Str != SchemaURI || v.Get("title").Str != "People" || v.Get("type").Str != "array" {
		t.Errorf("the header is wrong:\n%s", got)
	}
	item := v.Get("items")
	if req := item.Get("required"); req != nil {
		t.Errorf("no key is in every item, but required is %s", jsontree.Write(req, ""))
	}
	props := item.Get("properties")
	for key, want := range map[string]string{
		"id": `{"type":"number"}`, "email": `{"type":"string","format":"email"}`, "when": `{"type":"string","format":"date-time"}`, "day": `{"type":"string","format":"date"}`,
		"uuid": `{"type":"string","format":"uuid"}`, "url": `{"type":"string","format":"uri"}`, "name": `{"type":["string","null"]}`,
		"tags": `{"type":"array","items":{"type":"string"}}`, "opt": `{"type":"integer"}`, "u": `{"anyOf":[{"type":"string"},{"type":"integer"}]}`,
	} {
		if got := jsontree.Write(props.Get(key), ""); got != want {
			t.Errorf("%s is %s, want %s", key, got, want)
		}
	}
	required := infer(t, `[{"a":1,"b":2},{"a":3}]`).Schema(Options{})
	if !strings.Contains(required, `"required": ["a"]`) {
		t.Errorf("required is wrong:\n%s", required)
	}
	for in, want := range map[string]string{
		`null`: "\"type\": \"null\"", `[]`: "\"items\": {}", `{}`: `"type": "object"`, `[1,"a",null]`: `"anyOf": [`,
	} {
		if got := infer(t, in).Schema(Options{}); !strings.Contains(got, want) {
			t.Errorf("%s gives\n%s", in, got)
		}
	}
}

func TestFormats(t *testing.T) {
	for in, want := range map[string]string{
		"2024-02-29": "date", "2023-02-29": "", "2024-00-10": "", "2024-05-01T10:00:00Z": "date-time", "2024-05-01T10:00:00.5-07:00": "date-time", "2024-05-01T24:00:00Z": "",
		"2024-05-01T10:00:00": "", "2024-05-01 10:00:00Z": "", "018f3f1e-7b1c-7c3a-9d52-2f6b5c1e4a90": "uuid", "018f3f1e-7b1c-7c3a-9d52-2f6b5c1e4a9": "",
		"a@b.co": "email", "a@b": "", "a@@b.co": "", ".a@b.co": "", "a b@c.de": "", "a@-b.co": "", "a@b.c": "", "first.last+tag@sub.example.com": "email",
		"https://example.com": "uri", "ftp://h/p?q#f": "uri", "http://": "", "https://a b": "", "example.com": "", "mailto:a@b.co": "",
	} {
		if got := stringFormat(in); got != want {
			t.Errorf("stringFormat(%q) = %q, want %q", in, got, want)
		}
	}
	// One string without the format takes the format away from the others.
	got := infer(t, `["a@b.co","x"]`).Schema(Options{})
	if strings.Contains(got, "format") {
		t.Errorf("the format stays:\n%s", got)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{
		"user_name": "UserName", "userName": "UserName", "userId": "UserID", "HTTPServer": "HTTPServer", "http_server": "HTTPServer", "OAuth": "OAuth", "api": "API",
		"a-b c.d": "ABCD", "2fa": "2fa", "": "", "é": "", "utf8": "UTF8", "iOS": "IOS", "ID": "ID", "Id": "ID", "id2": "Id2",
	} {
		if got := pascal(in, true); got != want {
			t.Errorf("pascal(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"items": "Item", "categories": "Category", "boxes": "Box", "buses": "Bus", "address": "Address", "class": "Class", "status": "Status", "data": "Data", "s": "S", "user_ids": "UserId"} {
		if got := singular(in); got != want {
			t.Errorf("singular(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzInfer(f *testing.F) {
	for _, seed := range []string{`{"a":[{"b":1},{"b":null,"c":"x"}]}`, `[1,"a",[],{}]`, `{"é":{"é":{}}}`, `"2024-01-01"`} {
		f.Add(seed, "Root", false)
		f.Add(seed, "", true)
	}
	f.Fuzz(func(t *testing.T, text, root string, inline bool) {
		s, err := Infer(text)
		if err != nil {
			return
		}
		o := Options{RootName: root, Inline: inline, OmitEmpty: true}
		s.Go(o)
		s.TypeScript(o)
		if _, err := jsontree.Parse(s.Schema(o), jsontree.Options{}); err != nil {
			t.Fatalf("the schema of %q does not read: %v", text, err)
		}
	})
}
