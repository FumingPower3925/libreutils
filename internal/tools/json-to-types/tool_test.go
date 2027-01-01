package jsontotypes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsontypes"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// Everything the script needs from the page is there, and the page asks the
// script for nothing that is not.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, want := range []string{
		`id="jt-input"`, `id="jt-root"`, `id="jt-nested"`, `id="jt-omitempty"`, `id="jt-alias"`, `id="jt-out-go"`, `id="jt-out-ts"`, `id="jt-out-schema"`,
		`id="jt-status"`, `data-copy-target="jt-out-go"`, `data-copy-target="jt-out-ts"`, `data-copy-target="jt-out-schema"`, "Nothing is uploaded",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "JSON.parse", "JSON.stringify"} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, s := range samples {
		if !strings.Contains(html, `data-sample="`+s.key+`"`) || !bytes.Contains(Tool.Script, []byte("  "+s.key+": {")) {
			t.Errorf("the sample %q is not on the page and in the script", s.key)
		}
	}
}

// sampleTexts reads the samples out of the script.
func sampleTexts(t *testing.T) map[string][2]string {
	t.Helper()
	got := map[string][2]string{}
	for _, match := range regexp.MustCompile(`(?m)^  (\w+): \{\n    root: '(\w+)',\n    text: '((?:[^'\\]|\\.)*)',\n  \},$`).FindAllStringSubmatch(string(Tool.Script), -1) {
		got[match[1]] = [2]string{match[2], strings.NewReplacer(`\n`, "\n", `\\`, `\`).Replace(match[3])}
	}
	if len(got) != len(samples) {
		t.Fatalf("found %d sample texts for %d buttons", len(got), len(samples))
	}
	return got
}

// The samples are valid JSON and show what they are for.
func TestSamples(t *testing.T) {
	for key, sample := range sampleTexts(t) {
		shape, err := jsontypes.Infer(sample[1])
		if err != nil {
			t.Errorf("sample %s: %v", key, err)
			continue
		}
		o := jsontypes.Options{RootName: sample[0], OmitEmpty: true}
		goSource, ts, schema := shape.Go(o), shape.TypeScript(o), shape.Schema(o)
		for _, source := range []string{goSource, ts, schema} {
			if !strings.Contains(source, sample[0]) {
				t.Errorf("sample %s does not use its root name %s", key, sample[0])
			}
		}
		if _, err := jsontree.Parse(schema, jsontree.Options{}); err != nil {
			t.Errorf("sample %s: the schema does not read: %v", key, err)
		}
	}
	api := sampleTexts(t)["api"]
	shape, _ := jsontypes.Infer(api[1])
	source := shape.Go(jsontypes.Options{RootName: api[0], OmitEmpty: true})
	for _, want := range []string{"type Response struct", "type User struct", "CreatedAt time.Time", "UUID ", "Zip  *string", "Admin     bool", "omitempty"} {
		if !strings.Contains(source, want) {
			t.Errorf("the API sample does not give %q:\n%s", want, source)
		}
	}
	events := sampleTexts(t)["events"]
	shape, _ = jsontypes.Infer(events[1])
	if ts := shape.TypeScript(jsontypes.Options{RootName: events[0]}); !strings.Contains(ts, "export type Events = EventsItem[];") || !strings.Contains(ts, "key?: string;") || !strings.Contains(ts, "target?: null;") {
		t.Errorf("the events sample gives\n%s", ts)
	}
}

type generateCase struct {
	Text      string `json:"text"`
	RootName  string `json:"rootName"`
	Inline    bool   `json:"inline"`
	OmitEmpty bool   `json:"omitEmpty"`
	Alias     bool   `json:"alias"`
}

type generated struct {
	Value *struct {
		Go     string `json:"go"`
		TS     string `json:"ts"`
		Schema string `json:"schema"`
	} `json:"value"`
	Error string `json:"error"`
}

type gen struct{ r *rand.Rand }

func (g gen) pick(list []string) string { return list[g.r.IntN(len(list))] }

var keys = []string{"id", "name", "userId", "user_id", "created_at", "createdAt", "URL", "apiURL", "html_url", "items", "tags", "address", "data", "children", "entries", "boxes", "categories", "status",
	"e-mail", "a b", "2fa", "x.y", "é", "日本", "", "_", "$ref", "@type", "a`b", `q"q`, `back\slash`, "a,b", "HTTPServer", "OAuth", "iOS", "utf8", "ID", "Id", "id2", "Name", "class", "type", "SKU_1"}

var strings_ = []string{`""`, `"hello"`, `"Ada Lovelace"`, `"ada@example.com"`, `"a.b+c@sub.example.org"`, `"bad@"`, `"@bad.com"`, `"a@b"`, `"a@b.c"`, `"a..b@x.com"`, `"https://example.com/a?b=c"`, `"ftp://x.y"`,
	`"mailto:a@b.com"`, `"http://"`, `"2024-02-29"`, `"2023-02-29"`, `"2024-13-01"`, `"2024-05-01T10:00:00Z"`, `"2024-05-01T10:00:00.123+02:00"`, `"2024-05-01t10:00:00z"`, `"2024-05-01 10:00:00Z"`,
	`"2024-05-01T25:00:00Z"`, `"2024-05-01T10:00:00"`, `"018f3f1e-7b1c-7c3a-9d52-2f6b5c1e4a90"`, `"018F3F1E-7B1C-7C3A-9D52-2F6B5C1E4A9G"`, `"é😀"`, `"line\nbreak"`, `"10:00:00Z"`}

func (g gen) scalar() string {
	switch g.r.IntN(7) {
	case 0:
		return g.pick([]string{"0", "-1", "7", "42", "123456789012345678", "1234567890123456789", "-123456789012345678"})
	case 1:
		return g.pick([]string{"1.5", "-0.25", "1e3", "2E-2", "10.0", "0.0"})
	case 2:
		return g.pick([]string{"true", "false"})
	case 3:
		return "null"
	default:
		return g.pick(strings_)
	}
}

func (g gen) value(depth int) string {
	switch n := g.r.IntN(12); {
	case n < 6 || depth > 3:
		return g.scalar()
	case n < 9:
		return g.array(depth + 1)
	default:
		return g.object(depth + 1)
	}
}

func (g gen) array(depth int) string {
	var parts []string
	switch g.r.IntN(4) {
	case 0: // Like items.
		for range g.r.IntN(4) {
			parts = append(parts, g.scalar())
		}
	case 1: // Anything.
		for range g.r.IntN(4) {
			parts = append(parts, g.value(depth))
		}
	default: // Objects with overlapping keys.
		pool := make([]string, 1+g.r.IntN(5))
		for i := range pool {
			pool[i] = g.pick(keys)
		}
		for range 1 + g.r.IntN(4) {
			var members []string
			seen := map[string]bool{}
			for _, k := range pool {
				if g.r.IntN(4) > 0 && !seen[k] {
					seen[k] = true
					members = append(members, quote(k)+":"+g.value(depth+1))
				}
			}
			parts = append(parts, "{"+strings.Join(members, ",")+"}")
		}
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (g gen) object(depth int) string {
	var members []string
	for range g.r.IntN(6) {
		members = append(members, quote(g.pick(keys))+":"+g.value(depth))
	}
	return "{" + strings.Join(members, ",") + "}"
}

func (g gen) text() string {
	var text string
	switch g.r.IntN(8) {
	case 0:
		text = g.scalar()
	case 1:
		text = g.array(0)
	default:
		text = g.object(0)
	}
	if g.r.IntN(7) == 0 {
		runes := []rune(text)
		at := g.r.IntN(len(runes) + 1)
		if g.r.IntN(2) == 0 {
			text = string(runes[:at])
		} else {
			text = string(runes[:at]) + g.pick([]string{"{", "}", "[", "]", ",", ":", `"`, "x", "0", "/", "\n", ""}) + string(runes[at:])
		}
	}
	return text
}

// The browser script and the Go engine must agree on every sample: the same
// names, the same types, the same three outputs.
func TestScriptMatchesEngine(t *testing.T) {
	g := gen{rand.New(rand.NewPCG(118, 2026))}
	roots := []string{"", "Root", "Response", "response", "my-api", "2fa", "URLParser", "user_id", "é", "Items", "Item", "data", "a b"}

	var req struct {
		Generates []generateCase `json:"generates"`
	}
	for _, s := range sampleTexts(t) {
		req.Generates = append(req.Generates, generateCase{Text: s[1], RootName: s[0], OmitEmpty: true})
	}
	for _, text := range []string{"", "  ", "null", "true", "1", "1.5", `"x"`, `""`, "[]", "{}", "[[]]", "[{}]", "[null]", "[[1],[2.5]]", "[1,\"a\",null]", `{"a":{}}`, `{"a":[{}],"b":[[{"x":1}]]}`,
		`[{"a":1},{"a":"x"}]`, `[{"a":1},{"a":null}]`, `[{"a":{"b":1}},{"a":{"c":2}}]`, `[{"a":1},2]`, `{"a":1,}`, `{"a":`, "{\n  \"a\": x\n}", `{"items":[{"id":1}],"item":{"n":1},"Item":{"n":2}}`,
		`{"root":{"x":1},"Root":{"y":2}}`, `{"a":{"a":{"a":{"x":1}}}}`} {
		req.Generates = append(req.Generates, generateCase{Text: text, RootName: "Root", OmitEmpty: true})
	}
	for range 4000 {
		req.Generates = append(req.Generates, generateCase{g.text(), g.pick(roots), g.r.IntN(3) == 0, g.r.IntN(3) > 0, g.r.IntN(3) == 0})
	}

	var got struct{ Generates []generated }
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	mismatches := 0
	report := func(text, format string, args ...any) {
		if mismatches++; mismatches <= 10 {
			t.Errorf("%q:\n%s", text, fmt.Sprintf(format, args...))
		}
	}
	ok, failed, objects, optional, nullable, formats, unions := 0, 0, 0, 0, 0, 0, 0
	for i, c := range req.Generates {
		result := got.Generates[i]
		shape, err := jsontypes.Infer(c.Text)
		if err != nil {
			failed++
			if result.Value != nil || result.Error != err.Error() {
				report(c.Text, " script: %+v %q\n engine: error %q", result.Value, result.Error, err)
			}
			continue
		}
		ok++
		o := jsontypes.Options{RootName: c.RootName, Inline: c.Inline, OmitEmpty: c.OmitEmpty, Alias: c.Alias}
		want := [3]string{shape.Go(o), shape.TypeScript(o), shape.Schema(o)}
		if result.Value == nil {
			report(c.Text, " script: error %q", result.Error)
			continue
		}
		if have := [3]string{result.Value.Go, result.Value.TS, result.Value.Schema}; have != want {
			for j, name := range []string{"Go", "TypeScript", "JSON Schema"} {
				if have[j] != want[j] {
					report(c.Text, " %s differs (inline %v, omitempty %v, alias %v, root %q)\n script:\n%s\n engine:\n%s", name, c.Inline, c.OmitEmpty, c.Alias, c.RootName, have[j], want[j])
				}
			}
		}
		// The schema is valid JSON, and the output has the features that the
		// generator should reach.
		if _, err := jsontree.Parse(want[2], jsontree.Options{}); err != nil {
			report(c.Text, " the schema does not read: %v\n%s", err, want[2])
		}
		objects += strings.Count(want[0], "struct")
		optional += strings.Count(want[1], "?:")
		nullable += strings.Count(want[1], "| null")
		formats += strings.Count(want[2], `"format"`)
		unions += strings.Count(want[2], `"anyOf"`)
	}
	if mismatches > 0 {
		t.Errorf("%d cases differ", mismatches)
	}
	if ok < 2500 || failed < 200 || objects < 5000 || optional < 1500 || nullable < 1000 || formats < 1000 || unions < 300 {
		t.Errorf("the generated cases are too one-sided: %d read and %d failed, with %d structs, %d optional, %d nullable, %d formats and %d unions", ok, failed, objects, optional, nullable, formats, unions)
	}
}
