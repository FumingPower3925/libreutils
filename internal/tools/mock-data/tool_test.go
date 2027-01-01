package mockdata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/mockdata"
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
		`id="md-fields"`, `id="md-add"`, `id="md-count"`, `id="md-seed"`, `id="md-reseed"`, `id="md-format"`, `id="md-pretty"`, `id="md-output"`, `id="md-download"`,
		`id="md-status"`, `data-copy-target="md-output"`, "Nothing is sent anywhere",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "Math.random", "Date.now", "new Date"} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, p := range mockdata.Presets() {
		if !strings.Contains(html, `data-preset="`+p.ID+`"`) || !strings.Contains(html, ">"+p.Label+"<") {
			t.Errorf("the preset %q is not on the page", p.ID)
		}
	}
}

type jsField struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Min      float64  `json:"min"`
	Max      float64  `json:"max"`
	Decimals int      `json:"decimals"`
	Values   []string `json:"values"`
}

func toJS(fields []mockdata.Field) []jsField {
	out := make([]jsField, len(fields))
	for i, f := range fields {
		values := f.Values
		if values == nil {
			values = []string{}
		}
		out[i] = jsField{f.Name, f.Type, f.Min, f.Max, f.Decimals, values}
	}
	return out
}

type generateCase struct {
	Fields []jsField `json:"fields"`
	Count  int       `json:"count"`
	Seed   string    `json:"seed"`
	Format string    `json:"format"`
	Pretty bool      `json:"pretty"`
}

func (c generateCase) engine() ([]mockdata.Field, mockdata.Options) {
	fields := make([]mockdata.Field, len(c.Fields))
	for i, f := range c.Fields {
		fields[i] = mockdata.Field{Name: f.Name, Type: f.Type, Min: f.Min, Max: f.Max, Decimals: f.Decimals, Values: f.Values}
	}
	return fields, mockdata.Options{Count: c.Count, Seed: c.Seed, Format: c.Format, Pretty: c.Pretty}
}

type gen struct{ r *rand.Rand }

func (g gen) pick(list []string) string { return list[g.r.IntN(len(list))] }

var (
	fieldNames = []string{"id", "name", "email", "created", "a", "b", "Ünï", "x y", `q"uote`, "comma,name", "line\nbreak", " padded ", "日本", "0", "t"}
	seeds      = []string{"", "0", "1", "42", "seed", "Seed", "é😀", "a long seed with many words and 123 digits 456789", "-1", "4294967296", "\u0000"}
)

func (g gen) field() mockdata.Field {
	types := mockdata.Types()
	f := mockdata.Field{Name: g.pick(fieldNames), Type: types[g.r.IntN(len(types))].ID}
	switch f.Type {
	case mockdata.TypeInteger:
		f.Min = float64(g.r.IntN(2001) - 1000)
		f.Max = f.Min + float64(g.r.IntN(5000))
		if g.r.IntN(8) == 0 {
			f.Min, f.Max = -1e12, 1e12
		}
		if g.r.IntN(10) == 0 {
			f.Min += 0.5
		}
	case mockdata.TypeFloat:
		f.Decimals = g.r.IntN(8) - 1
		f.Min = float64(g.r.IntN(2001)-1000) / float64(1+g.r.IntN(7))
		f.Max = f.Min + float64(g.r.IntN(5000))/float64(1+g.r.IntN(9))
		if g.r.IntN(10) == 0 {
			f.Max = f.Min - 1
		}
	case mockdata.TypePick:
		for range g.r.IntN(5) {
			f.Values = append(f.Values, g.pick([]string{"a", "b c", "", "x,y", `q"q`, "é", "1", "line\nbreak", " pad ", "true"}))
		}
	}
	return f
}

func (g gen) schema() []mockdata.Field {
	var fields []mockdata.Field
	used := map[string]bool{}
	for range g.r.IntN(9) {
		f := g.field()
		// Names are mostly different, as they have to be.
		for used[f.Name] && g.r.IntN(12) > 0 {
			f.Name += fmt.Sprint(g.r.IntN(100))
		}
		used[f.Name] = true
		fields = append(fields, f)
	}
	return fields
}

// The presets are the same in the script and in the engine, and they work.
func TestPresets(t *testing.T) {
	var got struct {
		Presets []struct {
			ID, Label string
			Fields    []jsField
		}
		Types []struct{ ID, Label string }
	}
	jstest.Run(t, "testdata/parity.mjs", struct {
		Generates []generateCase `json:"generates"`
	}{}, &got)
	presets := mockdata.Presets()
	if len(got.Presets) != len(presets) {
		t.Fatalf("the script has %d presets, the engine %d", len(got.Presets), len(presets))
	}
	for i, p := range presets {
		if got.Presets[i].ID != p.ID || got.Presets[i].Label != p.Label || !equal(got.Presets[i].Fields, toJS(p.Fields)) {
			t.Errorf("preset %s differs:\n script: %+v\n engine: %+v", p.ID, got.Presets[i], p)
		}
		out, err := mockdata.Generate(p.Fields, mockdata.Options{Count: 5, Seed: "42", Format: mockdata.FormatJSON, Pretty: true})
		if err != nil || !strings.HasPrefix(out, "[\n  {\n") {
			t.Errorf("preset %s does not generate: %v", p.ID, err)
		}
	}
	types := mockdata.Types()
	if len(got.Types) != len(types) {
		t.Fatalf("the script has %d types, the engine %d", len(got.Types), len(types))
	}
	for i, ty := range types {
		if got.Types[i].ID != ty.ID || got.Types[i].Label != ty.Label {
			t.Errorf("type %d differs: script %+v, engine %+v", i, got.Types[i], ty)
		}
	}
}

// The browser script and the Go engine must agree on every schema and seed:
// the same bytes, and the same message for the same mistake.
func TestScriptMatchesEngine(t *testing.T) {
	g := gen{rand.New(rand.NewPCG(113, 2026))}
	var req struct {
		Generates []generateCase `json:"generates"`
	}
	formats := []string{mockdata.FormatJSON, mockdata.FormatJSONL, mockdata.FormatCSV}
	add := func(fields []mockdata.Field, count int, seed, format string, pretty bool) {
		req.Generates = append(req.Generates, generateCase{toJS(fields), count, seed, format, pretty})
	}
	for _, p := range mockdata.Presets() {
		for _, format := range formats {
			add(p.Fields, 25, "42", format, true)
		}
	}
	// One of every type, many rows, many seeds: every list entry is reached.
	var every []mockdata.Field
	for _, ty := range mockdata.Types() {
		f := mockdata.Field{Name: ty.ID, Type: ty.ID, Min: -50, Max: 50, Decimals: 3, Values: []string{"x", "y", "z"}}
		every = append(every, f)
	}
	for i := range 8 {
		add(every, mockdata.MaxRows, fmt.Sprint("seed", i), mockdata.FormatJSON, i%2 == 0)
	}
	add(every, 1, "", mockdata.FormatCSV, false)
	// Mistakes.
	for _, c := range []struct {
		fields []mockdata.Field
		count  int
		format string
	}{
		{nil, 5, "json"}, {[]mockdata.Field{{Name: "a", Type: "uuid"}}, 0, "json"}, {[]mockdata.Field{{Name: "a", Type: "uuid"}}, 501, "json"}, {[]mockdata.Field{{Name: "a", Type: "uuid"}}, 5, "xml"},
		{[]mockdata.Field{{Name: "", Type: "uuid"}}, 5, "json"}, {[]mockdata.Field{{Name: "a", Type: "uuid"}, {Name: "a", Type: "city"}}, 5, "json"},
		{[]mockdata.Field{{Name: "a", Type: "nope"}}, 5, "json"}, {[]mockdata.Field{{Name: "a", Type: "integer", Min: 5, Max: 1}}, 5, "json"},
		{[]mockdata.Field{{Name: "a", Type: "integer", Min: 1.2, Max: 1.8}}, 5, "json"}, {[]mockdata.Field{{Name: "a", Type: "integer", Min: 0, Max: 1e10}}, 5, "json"},
		{[]mockdata.Field{{Name: "a", Type: "float", Min: 0, Max: 1, Decimals: 7}}, 5, "json"}, {[]mockdata.Field{{Name: "a", Type: "float", Min: 0, Max: 1e9, Decimals: 6}}, 5, "json"},
		{[]mockdata.Field{{Name: "a", Type: "pick"}}, 5, "json"}, {[]mockdata.Field{{Name: "a", Type: "integer", Min: -2e12, Max: 0}}, 5, "json"},
	} {
		add(c.fields, c.count, "s", c.format, true)
	}
	var tooMany []mockdata.Field
	for i := range mockdata.MaxFields + 1 {
		tooMany = append(tooMany, mockdata.Field{Name: fmt.Sprint("f", i), Type: "boolean"})
	}
	add(tooMany, 3, "s", "json", false)
	for range 3000 {
		count := 1 + g.r.IntN(40)
		if g.r.IntN(30) == 0 {
			count = []int{0, -1, 501, 1000}[g.r.IntN(4)]
		}
		add(g.schema(), count, g.pick(seeds), g.pick(formats), g.r.IntN(2) == 0)
	}

	var got struct {
		Generates []struct {
			Value *string
			Error string
		}
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	mismatches, ok, failed := 0, 0, 0
	for i, c := range req.Generates {
		fields, options := c.engine()
		want, err := mockdata.Generate(fields, options)
		result := got.Generates[i]
		switch {
		case err != nil:
			failed++
			if result.Value != nil || result.Error != err.Error() {
				if mismatches++; mismatches <= 10 {
					t.Errorf("case %d: script %v %q, engine error %q", i, result.Value != nil, result.Error, err)
				}
			}
		case result.Value == nil || *result.Value != want:
			if mismatches++; mismatches <= 10 {
				have := ""
				if result.Value != nil {
					have = *result.Value
				}
				t.Errorf("case %d (%+v, %d rows, seed %q, %s):\n script: %.300q (error %q)\n engine: %.300q", i, c.Fields, c.Count, c.Seed, c.Format, have, result.Error, want)
			}
			ok++
		default:
			ok++
		}
	}
	if mismatches > 0 {
		t.Errorf("%d cases differ", mismatches)
	}
	if ok < 1500 || failed < 100 {
		t.Errorf("the generated cases are too one-sided: %d made data and %d failed", ok, failed)
	}
}

func equal(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right)
}
