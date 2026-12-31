package jsonformatter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsonfmt"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

// The page offers every layout of the engine, in the engine's order, and
// nothing else.
func TestPageOffersEveryLayout(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	var offered []string
	for _, match := range regexp.MustCompile(`<option value="([^"]*)">([^<]*)</option>`).FindAllStringSubmatch(buf.String(), -1) {
		offered = append(offered, match[1]+"="+match[2])
	}
	var want []string
	for _, layout := range jsonfmt.Indents() {
		want = append(want, layout.ID+"="+layout.Label)
	}
	if strings.Join(offered, "|") != strings.Join(want, "|") {
		t.Errorf("the page offers %v, the engine has %v", offered, want)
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
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
}

type processCase struct {
	Input  string `json:"input"`
	Indent string `json:"indent"`
	Sort   bool   `json:"sort"`
}

type queryCase struct {
	Input  string `json:"input"`
	Path   string `json:"path"`
	Indent string `json:"indent"`
	Sort   bool   `json:"sort"`
}

type scriptError struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Offset  int    `json:"offset"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Context string `json:"context"`
	Caret   int    `json:"caret"`
}

type scriptMatch struct {
	Path  string `json:"path"`
	Value string `json:"value"`
}

type scriptResult struct {
	OK *struct {
		Output string `json:"output"`
		Stats  struct {
			InputBytes  int    `json:"inputBytes"`
			OutputBytes int    `json:"outputBytes"`
			Keys        int    `json:"keys"`
			Depth       int    `json:"depth"`
			Root        string `json:"root"`
		} `json:"stats"`
		Matches []scriptMatch `json:"matches"`
	} `json:"ok"`
	Error *scriptError `json:"error"`
}

// gen builds random documents out of the pieces that make the engines
// differ if they are going to: repeated keys, keys that need escaping,
// characters beyond the basic plane, numbers that are not floats.
type gen struct{ r *rand.Rand }

var (
	genKeys    = []string{`"a"`, `"b"`, `"c"`, `"price"`, `"name"`, `"a b"`, `"it's"`, `"é"`, `"😀"`, `"B"`, `"\u0061"`, `"1"`, `""`, `"\ud83d\ude00"`, `"\uffff"`, `"x-y"`, `"\n"`, `"z\\k"`, `"\u00e9"`, `"\ud800"`}
	genStrings = []string{`""`, `"x"`, `"hello world"`, `"\u00e9"`, `"é"`, `"😀"`, `"\ud83d\ude00"`, `"a\"b"`, `"\\/"`, `"\n\t"`, `"B"`, `"a"`, `"1"`, `"\udc00"`}
	genNumbers = []string{`0`, `1`, `-1`, `2`, `5`, `10`, `0.5`, `-0`, `1e2`, `1E-2`, `1.0`, `12345678901234567890`, `1e999`, `-1e999`, `3.14159`, `100`}
	genSpaces  = []string{"", "", "", " ", "\n", "\t", "\r\n  ", "  "}
)

func (g gen) pick(list []string) string { return list[g.r.IntN(len(list))] }

// key favours the few names the generated paths ask for.
func (g gen) key() string {
	if g.r.IntN(5) < 3 {
		return g.pick(genKeys[:6])
	}
	return g.pick(genKeys)
}

func (g gen) value(depth int) string {
	kind := g.r.IntN(9)
	if depth <= 0 && kind >= 6 {
		kind = g.r.IntN(6)
	}
	switch kind {
	case 0, 1:
		return g.pick(genNumbers)
	case 2, 3:
		return g.pick(genStrings)
	case 4:
		return g.pick([]string{"true", "false"})
	case 5:
		return "null"
	case 6, 7:
		var b strings.Builder
		b.WriteString("[" + g.pick(genSpaces))
		for i := range g.r.IntN(5) {
			if i > 0 {
				b.WriteString(g.pick(genSpaces) + "," + g.pick(genSpaces))
			}
			b.WriteString(g.value(depth - 1))
		}
		return b.String() + g.pick(genSpaces) + "]"
	}
	var b strings.Builder
	b.WriteString("{" + g.pick(genSpaces))
	for i := range g.r.IntN(5) {
		if i > 0 {
			b.WriteString(g.pick(genSpaces) + "," + g.pick(genSpaces))
		}
		b.WriteString(g.key() + g.pick(genSpaces) + ":" + g.pick(genSpaces) + g.value(depth-1))
	}
	return b.String() + g.pick(genSpaces) + "}"
}

// records is a list of similar objects, the shape paths are written for.
func (g gen) records() string {
	var items []string
	for range 1 + g.r.IntN(6) {
		var members []string
		for _, key := range genKeys[:6] {
			if g.r.IntN(3) > 0 {
				members = append(members, key+":"+g.pick([]string{g.pick(genNumbers), g.pick(genStrings), g.pick([]string{"true", "false", "null"}), g.value(1)}))
			}
		}
		items = append(items, "{"+strings.Join(members, g.pick([]string{",", ", ", ",\n"}))+"}")
	}
	list := "[" + strings.Join(items, ",") + "]"
	if g.r.IntN(2) == 0 {
		return `{"a":` + list + `,"b":{"c":` + list + `},"price":` + g.pick(genNumbers) + `}`
	}
	return list
}

// damage changes a text a little, so that most results are errors in
// different places.
func (g gen) damage(text string) string {
	runes := []rune(text)
	for range 1 + g.r.IntN(3) {
		if len(runes) == 0 {
			break
		}
		at := g.r.IntN(len(runes))
		switch g.r.IntN(4) {
		case 0:
			runes = append(runes[:at], runes[at+1:]...)
		case 1:
			runes = runes[:at]
		default:
			insert := []rune(g.pick([]string{"{", "}", "[", "]", ",", ":", `"`, `\`, "'", "/", "x", "0", "-", ".", "e", "+", " ", "\n", "\t", "\x01", "\u00a0", "é", "😀", "tru", "nul", `\u00`, `\q`, "01"}))
			runes = append(runes[:at], append(insert, runes[at:]...)...)
		}
	}
	return string(runes)
}

var pathPieces = []string{
	"", ".a", ".b", ".price", ".name", "..a", "..price", "..name", "..*", ".*", "[0]", "[1]", "[-1]", "[-2]", "[1:3]", "[::2]", "[::-1]", "[:2]", "[2:]",
	"[3:0:-1]", "[0:0]", "[::0]", "['a']", "['a b']", `["it's"]`, `['\u00e9']`, "['😀']", "[*]", "[0,1]", "['a','b']", "[ 1 ]",
	"[?(@.price < 10)]", "[?(@.a == 'x')]", "[?(@.b)]", "[?(!@.c)]", "[?(@.a > 1 && @.b < 5 || @.c == true)]", "[?@.a]", "[?(@ == null)]",
	"[?(@[0] > 1)]", "[?(@.a.b == 2)]", "[?(@.name < 'M')]", "[?(@.a != 1)]", "[?(@.price >= 5)]", "[?((@.a || @.b) && !@.c)]", "[?(@['a b'] == 1)]",
	"[?(@ > 1e29)]", "[?(1 == @.a)]", "[?(@.a == @.b)]", "[?(@ == \"é\")]",
}

// brokenPathPieces are not valid, in different ways.
var brokenPathPieces = []string{
	"[", ".", "..", "'", "?(", "]", "[?(@.a ~ 1)]", "[?(@..a)]", "[?(1)]", "[1:2:3:4]", "[99999999999999999]", "['a", "['\\q']", "['\\u12']", "$", " ", ".a b", "[?(@.a ==",
	".😀", "[?(@.a == 'x)]", "[?(true)]", "[?(@.a & 1)]", "[?()]",
}

func (g gen) path() string {
	var b strings.Builder
	if g.r.IntN(40) != 0 {
		b.WriteString("$")
	}
	broken := g.r.IntN(7) == 0
	for range 1 + g.r.IntN(3) {
		b.WriteString(g.pick(pathPieces))
	}
	if broken {
		b.WriteString(g.pick(brokenPathPieces))
		b.WriteString(g.pick(pathPieces))
	}
	return b.String()
}

type vectorFile struct {
	Process []struct {
		Input, Indent string
		Sort          bool
	}
	Query []struct {
		Input, Path, Indent string
		Sort                bool
	}
}

func layoutOf(r *rand.Rand) (string, bool) {
	indents := jsonfmt.Indents()
	return indents[r.IntN(len(indents))].Unit, r.IntN(2) == 0
}

// The browser script and the Go engine must agree on every input: the same
// output and statistics, or the same error in the same place. This runs the
// script under Node.js on the shared vectors and on thousands of generated
// documents, damaged documents and paths.
func TestScriptMatchesEngine(t *testing.T) {
	var processCases []processCase
	var queryCases []queryCase

	raw, err := os.ReadFile(filepath.FromSlash("../../../pkg/tools/jsonfmt/testdata/vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var vectors vectorFile
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	for _, v := range vectors.Process {
		processCases = append(processCases, processCase{v.Input, v.Indent, v.Sort})
	}
	for _, v := range vectors.Query {
		queryCases = append(queryCases, queryCase{v.Input, v.Path, v.Indent, v.Sort})
	}

	r := rand.New(rand.NewPCG(46, 104))
	g := gen{r}
	docs := make([]string, 0, 600)
	for range 300 {
		docs = append(docs, g.value(4), g.records())
	}
	for _, doc := range docs {
		indent, sorted := layoutOf(r)
		processCases = append(processCases, processCase{doc, indent, sorted})
		for range 2 {
			indent, sorted := layoutOf(r)
			processCases = append(processCases, processCase{g.damage(doc), indent, sorted})
		}
	}
	for range 6000 {
		indent, sorted := layoutOf(r)
		queryCases = append(queryCases, queryCase{docs[r.IntN(len(docs))], g.path(), indent, sorted})
	}
	// Documents that are nested to, and past, the limit; lines that are long.
	deep := func(n int) string { return strings.Repeat(`{"a":[`, n/2) + "1" + strings.Repeat(`]}`, n/2) }
	for _, n := range []int{2, jsonfmt.MaxDepth - 2, jsonfmt.MaxDepth, jsonfmt.MaxDepth + 2} {
		processCases = append(processCases, processCase{deep(n), "  ", true})
	}
	queryCases = append(queryCases, queryCase{deep(200), "$..a[0]", "", false})
	for _, n := range []int{50, 99, 100, 101, 150, 400} {
		long := "[" + strings.Repeat("1,", n) + "x]"
		processCases = append(processCases, processCase{long, "", false}, processCase{"[\n" + long, "", false}, processCase{strings.Replace(long, "x", "😀", 1), "", false})
	}

	var got struct {
		Indents   []struct{ ID, Label, Unit string }
		MaxDepth  int
		Processed []scriptResult
		Queried   []scriptResult
	}
	jstest.Run(t, "testdata/parity.mjs", map[string]any{"process": processCases, "query": queryCases}, &got)

	layouts := jsonfmt.Indents()
	if len(got.Indents) != len(layouts) {
		t.Fatalf("the script has %d layouts, the engine %d", len(got.Indents), len(layouts))
	}
	for i, layout := range layouts {
		if got.Indents[i].ID != layout.ID || got.Indents[i].Label != layout.Label || got.Indents[i].Unit != layout.Unit {
			t.Errorf("layout %d: the script has %+v, the engine %+v", i, got.Indents[i], layout)
		}
	}
	if got.MaxDepth != jsonfmt.MaxDepth {
		t.Errorf("the script allows a depth of %d, the engine %d", got.MaxDepth, jsonfmt.MaxDepth)
	}
	if len(got.Processed) != len(processCases) || len(got.Queried) != len(queryCases) {
		t.Fatalf("%d and %d results for %d and %d cases", len(got.Processed), len(got.Queried), len(processCases), len(queryCases))
	}

	mismatches, errorsSeen, validSeen := 0, 0, 0
	report := func(what string, input string, format string, args ...any) {
		if mismatches++; mismatches <= 15 {
			t.Errorf("%s %q:\n%s", what, trim(input), fmt.Sprintf(format, args...))
		}
	}

	for i, c := range processCases {
		want, err := jsonfmt.Process(c.Input, jsonfmt.Options{Indent: c.Indent, SortKeys: c.Sort})
		result := got.Processed[i]
		if err != nil {
			errorsSeen++
			var syntax *jsonfmt.SyntaxError
			if !errors.As(err, &syntax) {
				t.Fatal(err)
			}
			if !sameSyntax(syntax, result.Error) {
				report("process", c.Input, " script: %+v\n engine: %+v", result.Error, syntax)
			}
			continue
		}
		validSeen++
		ok := result.OK
		if ok == nil || ok.Output != want.Output || ok.Stats.InputBytes != want.Stats.InputBytes || ok.Stats.OutputBytes != want.Stats.OutputBytes ||
			ok.Stats.Keys != want.Stats.Keys || ok.Stats.Depth != want.Stats.Depth || ok.Stats.Root != want.Stats.Root {
			report("process", c.Input, " script: %+v (%+v)\n engine: %+v", ok, result.Error, want)
		}
	}

	pathErrors, found := 0, 0
	for i, c := range queryCases {
		want, err := jsonfmt.Query(c.Input, c.Path, jsonfmt.Options{Indent: c.Indent, SortKeys: c.Sort})
		result := got.Queried[i]
		if err != nil {
			var syntax *jsonfmt.SyntaxError
			var path *jsonfmt.PathError
			switch {
			case errors.As(err, &syntax):
				if !sameSyntax(syntax, result.Error) {
					report("query", c.Input, " script: %+v\n engine: %+v", result.Error, syntax)
				}
			case errors.As(err, &path):
				pathErrors++
				if result.Error == nil || result.Error.Kind != "path" || result.Error.Message != path.Message || result.Error.Offset != path.Offset {
					report("query path "+c.Path+" in", c.Input, " script: %+v\n engine: %+v", result.Error, path)
				}
			default:
				t.Fatal(err)
			}
			continue
		}
		found += len(want.Matches)
		ok := result.OK
		same := ok != nil && ok.Output == want.Output && len(ok.Matches) == len(want.Matches)
		for j := 0; same && j < len(want.Matches); j++ {
			same = ok.Matches[j].Path == want.Matches[j].Path && ok.Matches[j].Value == want.Matches[j].Value
		}
		if !same {
			report("query path "+c.Path+" in", c.Input, " script: %+v (%+v)\n engine: %+v", ok, result.Error, want)
		}
	}
	if mismatches > 0 {
		t.Errorf("%d cases differ", mismatches)
	}
	// The generators must exercise both sides of everything.
	if errorsSeen < 300 || validSeen < 600 || pathErrors < 200 || found < 2000 {
		t.Errorf("the generated cases are too one-sided: %d errors, %d valid, %d path errors, %d matches", errorsSeen, validSeen, pathErrors, found)
	}
}

func sameSyntax(want *jsonfmt.SyntaxError, got *scriptError) bool {
	return got != nil && got.Kind == "syntax" && got.Message == want.Message && got.Offset == want.Offset && got.Line == want.Line &&
		got.Column == want.Column && got.Context == want.Context && got.Caret == want.Caret
}

func trim(s string) string {
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}
