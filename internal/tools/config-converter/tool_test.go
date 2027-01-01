package configconverter

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/configfmt"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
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
		`id="cc-from"`, `id="cc-to"`, `id="cc-pretty"`, `id="cc-input"`, `id="cc-output"`, `id="cc-download"`, `id="cc-status"`, `id="cc-summary"`,
		`data-copy-target="cc-output"`, "Nothing is uploaded",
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
	for _, p := range configfmt.Presets() {
		if !strings.Contains(html, `data-preset="`+p.ID+`"`) {
			t.Errorf("the sample %q is not on the page", p.ID)
		}
	}
	for _, f := range configfmt.Formats() {
		if !strings.Contains(html, `value="`+f.ID+`"`) {
			t.Errorf("the format %q is not on the page", f.ID)
		}
	}
}

// generator makes documents and damaged documents for the parity test.
type generator struct {
	r *rand.Rand
	// noNulls leaves null out, for the formats that cannot write it.
	noNulls bool
}

func (g generator) pick(list []string) string { return list[g.r.IntN(len(list))] }

var awkward = []string{
	"", " ", "a", "a b", "a: b", "- x", "-", "null", "true", "False", "123", "0x1F", "1e3", "~", "#c", "a #b", "'q'", `"q"`,
	"multi\nline", "line\n", "\n\n", "\nlead", "tab\tin", "é", "日本語", "😀", "a\u2028b", "[a]", "{a}", "a,b", "?", ":", "key:", "yes", "Y",
	"@x", "%x", "*x", "&x", "!x", "|", ">", "=", "---", "...", "1_000", ".inf", ".NaN", "+1", "01", "1.", ".5", "-1", "12:30", "2024-01-01",
	"a\\b", "x\r\ny", "  two", "trail  ", "[", "]", "{", "}", "http://example.com/a?b=c#d", "it's", `say "hi"`, "0", "-0", "1.5", "1e+5", "e5",
	"2024-01-01T10:00:00Z", "a\x01b", "\x7f", "ключ", "Ünï", "a\u00a0b", "\u00a0lead",
}

func (g generator) str() string {
	if g.r.IntN(3) > 0 {
		return g.pick(awkward)
	}
	letters := []rune("abcXYZ019 _-.:,\"'\\é日\n\t#[]{}")
	var b strings.Builder
	for range g.r.IntN(8) {
		b.WriteRune(letters[g.r.IntN(len(letters))])
	}
	return b.String()
}

func (g generator) number() string {
	switch g.r.IntN(7) {
	case 0:
		return "0"
	case 1:
		return "-0"
	case 2:
		return fmt.Sprint(g.r.IntN(1000) - 500)
	case 3:
		return fmt.Sprintf("%d.%d", g.r.IntN(100), g.r.IntN(100))
	case 4:
		return fmt.Sprintf("%de%d", g.r.IntN(9)+1, g.r.IntN(20))
	case 5:
		return fmt.Sprintf("-%d.%dE-%d", g.r.IntN(9)+1, g.r.IntN(10), g.r.IntN(9)+1)
	}
	return "12345678901234567890"
}

func (g generator) tree(depth int) *jsontree.Value {
	kinds := 6
	if depth >= 4 {
		kinds = 4
	}
	switch g.r.IntN(kinds) {
	case 0:
		if g.noNulls {
			return jsontree.NewBool(false)
		}
		return jsontree.NewNull()
	case 1:
		return jsontree.NewBool(g.r.IntN(2) == 0)
	case 2:
		return jsontree.NewNumber(g.number())
	case 3:
		if g.r.IntN(5) == 0 {
			return jsontree.NewDateTime(g.pick([]string{"2024-05-01", "2024-05-01T10:30:00Z", "07:32:00", "1979-05-27T07:32:00-08:00"}))
		}
		return jsontree.NewString(g.str())
	case 4:
		list := jsontree.NewArray()
		if g.r.IntN(4) == 0 {
			for range g.r.IntN(4) + 1 {
				item := jsontree.NewObject()
				for _, f := range []string{"id", "name", "a b"}[:g.r.IntN(3)+1] {
					item.Set(f, g.scalar())
				}
				list.Items = append(list.Items, item)
			}
			return list
		}
		for range g.r.IntN(5) {
			list.Items = append(list.Items, g.tree(depth+1))
		}
		return list
	}
	obj := jsontree.NewObject()
	for range g.r.IntN(5) {
		obj.Set(g.str(), g.tree(depth+1))
	}
	return obj
}

func (g generator) scalar() *jsontree.Value {
	switch g.r.IntN(4) {
	case 0:
		if g.noNulls {
			return jsontree.NewBool(false)
		}
		return jsontree.NewNull()
	case 1:
		return jsontree.NewBool(true)
	case 2:
		return jsontree.NewNumber(g.number())
	}
	return jsontree.NewString(g.str())
}

// damage inserts, deletes or cuts off a little of the text.
func (g generator) damage(text string) string {
	alphabet := []string{" ", "\n", "\t", ":", ",", "-", "\"", "'", "[", "]", "{", "}", "#", "|", ">", "=", ".", "&", "*", "!", "\\", "é", "😀", "0", "1", "e", "2024-01-01", "  "}
	for range g.r.IntN(3) + 1 {
		at := 0
		if text != "" {
			at = g.r.IntN(len(text) + 1)
		}
		for at > 0 && at < len(text) && text[at]&0xc0 == 0x80 {
			at--
		}
		switch g.r.IntN(3) {
		case 0:
			text = text[:at] + g.pick(alphabet) + text[at:]
		case 1:
			end := min(at+g.r.IntN(4), len(text))
			for end < len(text) && text[end]&0xc0 == 0x80 {
				end++
			}
			text = text[:at] + text[end:]
		default:
			text = text[:at]
		}
	}
	return text
}

type convertCase struct {
	Text   string `json:"text"`
	From   string `json:"from"`
	To     string `json:"to"`
	Pretty bool   `json:"pretty"`
}

// The script and the Go package read and write every document the same way,
// and refuse every damaged one with the same message.
func TestScriptAgreesWithEngine(t *testing.T) {
	g := generator{r: rand.New(rand.NewPCG(5, 9))}
	formats := []string{"json", "jsonc", "jsonl", "yaml", "toml", "toon"}
	var req struct {
		Detects  []string      `json:"detects"`
		Converts []convertCase `json:"converts"`
	}
	add := func(text string) {
		req.Detects = append(req.Detects, text)
		from := "auto"
		if g.r.IntN(3) > 0 {
			from = g.pick(formats)
		}
		req.Converts = append(req.Converts, convertCase{text, from, g.pick(formats), g.r.IntN(2) == 0})
	}
	for i := range 1400 {
		// Half of the documents have no null, so that TOML can write them.
		g.noNulls = i%2 == 1
		tree := g.tree(0)
		for _, format := range formats {
			if format == "toml" && tree.Kind != jsontree.Object {
				continue
			}
			text, err := configfmt.Write(tree, format, g.r.IntN(2) == 0)
			if err != nil {
				continue
			}
			add(text)
			add(text)
			add(g.damage(text))
			add(g.damage(text))
		}
	}
	for _, p := range configfmt.Presets() {
		for _, f := range formats {
			for _, pretty := range []bool{true, false} {
				req.Converts = append(req.Converts, convertCase{p.Text, "auto", f, pretty})
			}
		}
		req.Detects = append(req.Detects, p.Text)
	}
	for _, text := range handwritten {
		for _, from := range append([]string{"auto"}, formats...) {
			req.Converts = append(req.Converts, convertCase{text, from, "json", true})
		}
		req.Converts = append(req.Converts, convertCase{text, "auto", "toml", false}, convertCase{text, "auto", "yaml", true}, convertCase{text, "auto", "toon", true})
		req.Detects = append(req.Detects, text)
	}
	req.Converts = append(req.Converts, convertCase{"{}", "ini", "json", true}, convertCase{"{}", "json", "ini", true}, convertCase{"{}", "json", "auto", true}, convertCase{"{}", "auto", "auto", true})

	var got struct {
		Formats []struct {
			ID, Label, Extension, MIME string
		}
		Presets []struct {
			ID, Label, Format, To, Text string
		}
		Detects  []string
		Converts []struct {
			Value *struct{ Output, From string }
			Error string
		}
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	if len(got.Formats) != len(configfmt.Formats()) {
		t.Fatalf("the script has %d formats, the engine %d", len(got.Formats), len(configfmt.Formats()))
	}
	for i, f := range configfmt.Formats() {
		if s := got.Formats[i]; s.ID != f.ID || s.Label != f.Label || s.Extension != f.Extension || s.MIME != f.MIME {
			t.Errorf("format %d: script %+v, engine %+v", i, s, f)
		}
	}
	if len(got.Presets) != len(configfmt.Presets()) {
		t.Fatalf("the script has %d samples, the engine %d", len(got.Presets), len(configfmt.Presets()))
	}
	for i, p := range configfmt.Presets() {
		if s := got.Presets[i]; s.ID != p.ID || s.Label != p.Label || s.Format != p.Format || s.To != p.To || s.Text != p.Text {
			t.Errorf("sample %d: the script and the engine differ", i)
		}
	}

	mismatches := 0
	report := func(what, input, format string, args ...any) {
		if mismatches++; mismatches <= 15 {
			t.Errorf("%s %q:\n%s", what, input, fmt.Sprintf(format, args...))
		}
	}
	for i, text := range req.Detects {
		if want := configfmt.Detect(text); got.Detects[i] != want {
			report("detect", text, " script: %s\n engine: %s", got.Detects[i], want)
		}
	}
	converted, failed := 0, 0
	byFormat := map[string]int{}
	for i, c := range req.Converts {
		want, err := configfmt.Convert(c.Text, c.From, c.To, configfmt.Options{Pretty: c.Pretty})
		result := got.Converts[i]
		what := fmt.Sprintf("convert %s to %s pretty=%v", c.From, c.To, c.Pretty)
		if err != nil {
			failed++
			if result.Value != nil || result.Error != err.Error() {
				report(what, c.Text, " script: %+v %q\n engine: error %q", result.Value, result.Error, err)
			}
			continue
		}
		converted++
		byFormat[want.From]++
		if result.Value == nil || result.Value.Output != want.Output || result.Value.From != want.From {
			report(what, c.Text, " script: %+v %q\n engine: %q as %s", result.Value, result.Error, want.Output, want.From)
		}
	}
	if mismatches > 0 {
		t.Errorf("%d cases differ", mismatches)
	}
	if converted < 3000 || failed < 1500 {
		t.Errorf("the generated cases are too one-sided: %d converted and %d failed", converted, failed)
	}
	for _, f := range formats {
		if byFormat[f] < 150 {
			t.Errorf("only %d documents were read as %s", byFormat[f], f)
		}
	}
}

// handwritten are documents that the generator is unlikely to make.
var handwritten = []string{
	"a: 1\nb: [1, 2, {c: d}]\nc:\n- x\n- y\nd: |\n  l1\n  l2\n\ne: >-\n  folded\n  text\n\n  para\nf: 'it''s'\ng: \"a\\tb\\u00e9\"\nh: ~\ni: 1.50\nj: 0x1f\nk: 007\nl: yes # comment\n",
	"- a\n- - b\n  - c\n- d: 1\n  e: 2\n-\n  f: 3\n- |\n  block\n- [1,\n  2]\n",
	"---\nx: 1\n...\n", "--- a\n---\nb", "just a string", "\"quoted\"", "a:\n  b:\n    c: 1\n  d: 2\ne: 3", "{a: 1, b: [x, y], c: {d: e}, f}",
	"key: value: x", "a: &x 1\nb: *x", "a: !!str 1", "a: 1\na: 2", "a: 1\n  b: 2", "\ta: 1", "a: \"unterminated", "a: [1, 2", "a: {b: 1,, c: 2}",
	"a: 1\n- b", "? complex\n: x", "a: \"x\" y", "a: |2\n  x", "%YAML 1.2\n---\na: 1", "a: @x", "a:\n  - b\n  -\n  - c", "k: |+\n  a\n\n\nnext: 1",
	"k: >\n  a\n  b\n\n  c\n   d\n  e\n", "é: ü\n\"ключ\": значение", "# only comment\n", "a: \"😀\" @", "日本: x y: z",
	"a = 1\nb = \"x\"\n[t]\nc = [1, 2,\n 3] # c\n[t.u]\nd = { e = 1, f.g = 2 }\n[[arr]]\nn = 1\n[[arr]]\nn = 2\n[[arr.sub]]\nz = 0x1F\n",
	"d1 = 1979-05-27T07:32:00Z\nd2 = 1979-05-27 07:32:00\nd3 = 1979-05-27\nd4 = 07:32:00.999\nf = 1_000.5e+2\nh = 0o17\nb = 0b101\ns = '''\nraw\\n\n'''\nm = \"\"\"\nhello \\\n   world\"\"\"\n",
	"a = 1\na = 2", "[a]\n[a]", "a = \n", "a = tom", "a.b = 1\n[a]\nc = 2", "[a.b]\nx = 1\n[a]\ny = 2\n", "a = inf", "a = 2024-13-01", "a = { b = 1,\n c = 2 }",
	"a = [1, 2\n", "a = 01", "x = 1 y = 2", "a = \"\\q\"", "a = \"line\nbreak\"", "\"ключ\" = 1\n\"другой\" = !", "ключ = 1", "a = 0xFFFFFFFFFFFFFFFFFFFF", "a = 1__0", "a = +0b1",
	"name: x\ntags[3]: a,b,c\nitems[2]{id,name}:\n  1,Ann\n  2,\"B,b\"\nnested:\n  k: v\nempty:\nlist[2]:\n  - 1\n  - a: 1\n    b: 2\n",
	"[2]{id,name}:\n  1,A\n  2,B\n", "[3]: 1,2,3", "hello", "\"a: b\"", "a: 1\n b: 2", "a[2]: 1", "a[2]{x,y}:\n  1,2\n", "a[1]{x,y}:\n  1\n", "a[x]: 1", "a: \"\\q\"",
	"items[2|]: a|b", "m[2]:\n  - [2]: 1,2\n  - [1]:\n    - x: 1\n", "ключ: 1\n  x", "a[0]:\n", "a[1]{a,a}:\n  1,2\n",
	"{\"a\": }", "[1, 2, 3]", "// c\n{\"a\": [1,2,], /* x */ \"b\": 2,}", "{\"a\":1}\n\n[1,2]\n{\"b\": }", "{\"a\": 1,}", "[1]\n[2]\n", "\ufeff{\"a\":1}",
	"a: 1\r\nb: 2\r\n", "  \n", "", "[1, 2]", "  \n# c\n\"x\"", "{\"a\":[null]}", "{\"a\": {\"b\": null}}", "\"text\"", "42", "null",
	"{\"é\": \"😀\", x}", "a: é\nb: [1, 😀", "{\"a\":\"\\u0001\"}",
}

func TestSamplesConvertToEveryFormat(t *testing.T) {
	for _, p := range configfmt.Presets() {
		if !bytes.Contains(Tool.Script, []byte(fmt.Sprintf("id: %q, label: %q, format: %q, to: %q", p.ID, p.Label, p.Format, p.To))) {
			t.Errorf("the script lacks the sample %q", p.ID)
		}
		res, err := configfmt.Convert(p.Text, "auto", p.To, configfmt.Options{Pretty: true})
		if err != nil || res.From != p.Format || res.Output == "" {
			t.Errorf("sample %s: read as %q, %v", p.ID, res.From, err)
		}
	}
}
