package csvjsonconverter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/csvjson"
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
		`id="cj-mode"`, `id="cj-delimiter"`, `id="cj-header"`, `id="cj-infer"`, `id="cj-pretty"`, `id="cj-input"`, `id="cj-output"`,
		`id="cj-download"`, `id="cj-status"`, `id="cj-preview-body"`, `data-copy-target="cj-output"`, "Nothing is uploaded",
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

// The samples are what they say: the CSV ones read, and the JSON one
// flattens.
func TestSamplesConvert(t *testing.T) {
	texts := map[string]string{}
	for _, match := range regexp.MustCompile(`(?m)^  (people|european|quoted|nested): \{ mode: '(csv|json)', delimiter: 'auto', text: '((?:[^'\\]|\\.)*)' \},$`).FindAllStringSubmatch(string(Tool.Script), -1) {
		text := strings.NewReplacer(`\n`, "\n", `\\`, `\`).Replace(match[3])
		texts[match[1]] = text
		if match[2] == "csv" {
			out, table, err := csvjson.ToJSON(text, csvjson.Options{Header: true, Infer: true, Pretty: true})
			if err != nil {
				t.Errorf("sample %s: %v", match[1], err)
				continue
			}
			if !strings.HasPrefix(out, "[\n  {") || len(table.Rows) < 3 {
				t.Errorf("sample %s reads as %d rows: %s", match[1], len(table.Rows), out)
			}
		} else {
			out, err := csvjson.FromJSON(text, csvjson.Options{Header: true})
			if err != nil {
				t.Errorf("sample %s: %v", match[1], err)
				continue
			}
			if !strings.HasPrefix(out, "id,user.name,user.email,tags.0,tags.1,score,admin\n") {
				t.Errorf("sample %s writes %q", match[1], out)
			}
		}
	}
	if len(texts) != len(samples) {
		t.Fatalf("found %d sample texts for %d buttons", len(texts), len(samples))
	}
	if table, _, _ := csvjson.ToJSON(texts["european"], csvjson.Options{Header: true}); strings.Contains(table, "Vollkornbrot") == false {
		t.Error("the European sample does not read")
	}
	if _, table, _ := csvjson.ToJSON(texts["european"], csvjson.Options{Header: true}); table.Delimiter != ';' {
		t.Errorf("the European sample is detected as %q", table.Delimiter)
	}
}

type csvCase struct {
	Text      string `json:"text"`
	Delimiter string `json:"delimiter"`
	Header    bool   `json:"header"`
	Infer     bool   `json:"infer"`
	Pretty    bool   `json:"pretty"`
}

type jsonCase struct {
	Text      string `json:"text"`
	Delimiter string `json:"delimiter"`
	Header    bool   `json:"header"`
}

type scriptCSV struct {
	Value *struct {
		Output    string     `json:"output"`
		Delimiter string     `json:"delimiter"`
		Headers   []string   `json:"headers"`
		Rows      [][]string `json:"rows"`
	} `json:"value"`
	Error string `json:"error"`
}

type scriptJSON struct {
	Value *struct {
		Output  string   `json:"output"`
		Headers []string `json:"headers"`
	} `json:"value"`
	Error string `json:"error"`
}

type gen struct{ r *rand.Rand }

func (g gen) pick(list []string) string { return list[g.r.IntN(len(list))] }

var fields = []string{"", "", "a", "b c", "Name", "id", "1", "42", "-2.5", "007", "1e5", "1.5e+3", "-0", "0", ".5", "1.", "+1", "0x1F", "true", "FALSE", "True", "null", "NULL", "Null", "nil",
	"x,y", "p;q", "m|n", "t\tu", `say "hi"`, "line1\nline2", "two\r\nlines", "  pad ", " 42 ", "\t7", "é", "😀", "fal\u017fe", "12345678901234567890", "123456789012345", "1234567890123456",
	"0.1234567890123456", "=SUM(A1)", "-", "a b", "日本語", "\u00a0", "name", "Name", "id"}

var delimiters = []rune{',', ';', '\t', '|'}

// quoted writes a field, in quotes when it has to be and sometimes when not.
func (g gen) quoted(field string, delimiter rune) string {
	needs := strings.ContainsAny(field, "\"\r\n"+string(delimiter))
	if needs || g.r.IntN(8) == 0 {
		return `"` + strings.ReplaceAll(field, `"`, `""`) + `"`
	}
	return field
}

func (g gen) csvText() (text string, delimiter rune) {
	delimiter = delimiters[g.r.IntN(len(delimiters))]
	ending := []string{"\n", "\r\n", "\r", "\n"}[g.r.IntN(4)]
	var b strings.Builder
	if g.r.IntN(10) == 0 {
		b.WriteString("\ufeff")
	}
	columns := 1 + g.r.IntN(5)
	for range g.r.IntN(7) {
		n := columns
		switch g.r.IntN(8) {
		case 0:
			n = max(1, columns-1)
		case 1:
			n = columns + 1
		}
		for i := range n {
			if i > 0 {
				b.WriteRune(delimiter)
			}
			b.WriteString(g.quoted(g.pick(fields), delimiter))
		}
		b.WriteString(ending)
		if g.r.IntN(12) == 0 {
			b.WriteString(ending)
		}
	}
	text = b.String()
	if g.r.IntN(4) == 0 {
		text = strings.TrimRight(text, "\r\n")
	}
	if g.r.IntN(6) == 0 && text != "" {
		runes := []rune(text)
		at := g.r.IntN(len(runes) + 1)
		insert := g.pick([]string{`"`, `""`, ",", ";", "\n", "\r", "a", "\x00", "é"})
		if g.r.IntN(3) == 0 {
			text = string(runes[:at])
		} else {
			text = string(runes[:at]) + insert + string(runes[at:])
		}
	}
	return text, delimiter
}

func (g gen) scalar() string {
	return g.pick([]string{`null`, `true`, `false`, `0`, `-1`, `12`, `1.5`, `1e3`, `-0.25E-2`, `12345678901234567890`, `""`, `"a"`, `"x,y"`, `"say \"hi\""`, `"line\nbreak"`, `"é😀"`, `"\u0041"`,
		`" pad "`, `"tab\there"`, `"007"`, `"true"`, `"null"`, `"a;b"`, `"a|b"`, `"\ud83d\ude00"`, `"\ud800"`, `"x\u0000y"`, `"quo\"te"`})
}

func (g gen) value(depth int) string {
	switch n := g.r.IntN(10); {
	case n < 6 || depth > 2:
		return g.scalar()
	case n < 8:
		var parts []string
		for range g.r.IntN(4) {
			parts = append(parts, g.value(depth+1))
		}
		return "[" + strings.Join(parts, ",") + "]"
	default:
		return g.object(depth + 1)
	}
}

func (g gen) object(depth int) string {
	keys := []string{`"id"`, `"name"`, `"a"`, `"b"`, `"user"`, `"tags"`, `"x.y"`, `"é"`, `""`, `"a b"`, `"id"`, `"k,1"`, `"q\"q"`}
	var parts []string
	for range g.r.IntN(5) {
		parts = append(parts, g.pick(keys)+":"+g.value(depth))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func (g gen) jsonText() string {
	sep := func() string { return g.pick([]string{"", "", " ", "\n", "\t"}) }
	var items []string
	kind := g.r.IntN(6)
	for range 1 + g.r.IntN(5) {
		switch kind {
		case 0:
			items = append(items, g.scalar())
		case 1:
			var parts []string
			for range g.r.IntN(4) {
				parts = append(parts, g.value(1))
			}
			items = append(items, "["+strings.Join(parts, ",")+"]")
		case 5:
			items = append(items, g.value(0))
		default:
			items = append(items, g.object(0))
		}
	}
	text := sep() + "[" + sep() + strings.Join(items, ","+sep()) + sep() + "]" + sep()
	switch g.r.IntN(14) {
	case 0:
		text = g.object(0)
	case 1:
		text = g.scalar()
	case 2:
		text = "[]"
	case 3, 4:
		runes := []rune(text)
		at := g.r.IntN(len(runes) + 1)
		if g.r.IntN(2) == 0 {
			text = string(runes[:at])
		} else {
			text = string(runes[:at]) + g.pick([]string{"{", "}", "[", "]", ",", ":", `"`, `\`, "x", "0", "/", "\n", "é", ""}) + string(runes[at:])
		}
	}
	return text
}

// The browser script and the Go engine must agree on every input: the same
// rows, the same JSON, the same CSV, the same errors in the same places.
func TestScriptMatchesEngine(t *testing.T) {
	g := gen{rand.New(rand.NewPCG(73, 2026))}

	req := struct {
		Detects []string   `json:"detects"`
		CSVs    []csvCase  `json:"csvs"`
		JSONs   []jsonCase `json:"jsons"`
		Infers  []string   `json:"infers"`
	}{}
	runeOf := func(id string) string {
		for _, d := range csvjson.Delimiters() {
			if d.ID == id {
				return string(d.Char)
			}
		}
		return ""
	}
	for range 5000 {
		text, delimiter := g.csvText()
		req.Detects = append(req.Detects, text)
		given := ""
		if g.r.IntN(2) == 0 {
			given = string(delimiter)
		}
		if g.r.IntN(10) == 0 {
			given = string(delimiters[g.r.IntN(len(delimiters))])
		}
		req.CSVs = append(req.CSVs, csvCase{text, given, g.r.IntN(4) > 0, g.r.IntN(3) > 0, g.r.IntN(2) == 0})
	}
	for _, text := range []string{"", "\n", "a", "a,b\n1,2\n", "a;b\n1;2\n", "a\tb\n1\t2\n", "a|b\n1|2\n", `"a,b",c` + "\n", "a,b,c\n1,2\n", `x,"unclosed`, "a,\"b\"c\n", "\ufeffa,b\n", "a,b\r\n1,2\r\n", ",\n,\n", "\n\n\n"} {
		req.Detects = append(req.Detects, text)
		for _, header := range []bool{true, false} {
			req.CSVs = append(req.CSVs, csvCase{Text: text, Header: header, Infer: true, Pretty: true})
			req.CSVs = append(req.CSVs, csvCase{Text: text, Delimiter: runeOf("comma"), Header: header})
		}
	}
	for range 5000 {
		req.JSONs = append(req.JSONs, jsonCase{g.jsonText(), []string{"", "", ",", ";", "\t", "|"}[g.r.IntN(6)], g.r.IntN(4) > 0})
	}
	for _, text := range []string{"", "[]", "{}", "[1,2]", `[{"a":1},{"b":2}]`, `[[1,2],[3]]`, `[{"a":1},[2]]`, `[{"a":{"b":{"c":1}}}]`, `[{"a":[]},{"a":{}}]`, `[{"a":1,}]`, `[{"a":1}] x`, "[1,\n  2,\n  x]"} {
		req.JSONs = append(req.JSONs, jsonCase{Text: text, Header: true})
	}
	req.Infers = append(req.Infers, fields...)
	for range 2000 {
		req.Infers = append(req.Infers, g.pick(fields)+g.pick([]string{"", "", " ", "0", "e5", ".5", "x"}))
	}

	var got struct {
		Detects []string
		CSVs    []scriptCSV
		JSONs   []scriptJSON
		Infers  []string
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	mismatches := 0
	report := func(what, input, format string, args ...any) {
		if mismatches++; mismatches <= 15 {
			t.Errorf("%s %q:\n%s", what, input, fmt.Sprintf(format, args...))
		}
	}
	for i, text := range req.Detects {
		if want := string(csvjson.DetectDelimiter(text)); got.Detects[i] != want {
			report("detect", text, " script: %q\n engine: %q", got.Detects[i], want)
		}
	}
	converted, failed := 0, 0
	for i, c := range req.CSVs {
		var delimiter rune
		if c.Delimiter != "" {
			delimiter, _ = utf8.DecodeRuneInString(c.Delimiter)
		}
		out, table, err := csvjson.ToJSON(c.Text, csvjson.Options{Delimiter: delimiter, Header: c.Header, Infer: c.Infer, Pretty: c.Pretty})
		result := got.CSVs[i]
		if err != nil {
			failed++
			if result.Value != nil || result.Error != err.Error() {
				report("csv", c.Text, " script: %+v %q\n engine: error %q", result.Value, result.Error, err)
			}
			continue
		}
		converted++
		if result.Value == nil {
			report("csv", c.Text, " script: error %q\n engine: %s", result.Error, out)
			continue
		}
		if result.Value.Output != out || result.Value.Delimiter != string(table.Delimiter) ||
			!equal(result.Value.Headers, table.Headers) || !equal(result.Value.Rows, table.Rows) {
			report("csv", c.Text, " script: %s %q %v %v\n engine: %s %q %v %v", result.Value.Output, result.Value.Delimiter, result.Value.Headers, result.Value.Rows,
				out, string(table.Delimiter), table.Headers, table.Rows)
		}
		// What is written as JSON reads back.
		if _, err := jsontree.Parse(out, jsontree.Options{}); err != nil {
			report("csv", c.Text, " the JSON does not read back: %v\n%s", err, out)
		}
	}
	jsonOK, jsonFailed := 0, 0
	for i, c := range req.JSONs {
		var delimiter rune
		if c.Delimiter != "" {
			delimiter, _ = utf8.DecodeRuneInString(c.Delimiter)
		}
		want, err := csvjson.FromJSON(c.Text, csvjson.Options{Delimiter: delimiter, Header: c.Header})
		result := got.JSONs[i]
		if err != nil {
			jsonFailed++
			if result.Value != nil || result.Error != err.Error() {
				report("json", c.Text, " script: %+v %q\n engine: error %q", result.Value, result.Error, err)
			}
			continue
		}
		jsonOK++
		if result.Value == nil || result.Value.Output != want {
			report("json", c.Text, " script: %+v %q\n engine: %q", result.Value, result.Error, want)
		}
	}
	for i, field := range req.Infers {
		if want := jsontree.Write(csvjson.Infer(field), ""); got.Infers[i] != want {
			report("infer", field, " script: %s\n engine: %s", got.Infers[i], want)
		}
	}
	if mismatches > 0 {
		t.Errorf("%d cases differ", mismatches)
	}
	if converted < 2000 || failed < 100 || jsonOK < 1500 || jsonFailed < 300 {
		t.Errorf("the generated cases are too one-sided: %d CSV texts read and %d failed, %d JSON texts written and %d failed", converted, failed, jsonOK, jsonFailed)
	}
}

func equal(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right)
}
