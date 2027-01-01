package mockdata

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/csvjson"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

func rows(t *testing.T, fields []Field, count int, seed string) []*jsontree.Value {
	t.Helper()
	out, err := Generate(fields, Options{Count: count, Seed: seed, Format: FormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	v, err := jsontree.Parse(out, jsontree.Options{})
	if err != nil {
		t.Fatalf("the output is not JSON: %v\n%s", err, out)
	}
	if v.Kind != jsontree.Array || len(v.Items) != count {
		t.Fatalf("the output has %d rows, want %d", len(v.Items), count)
	}
	return v.Items
}

// column returns one field of every row.
func column(t *testing.T, f Field, count int) []*jsontree.Value {
	t.Helper()
	f.Name = "v"
	var out []*jsontree.Value
	for _, row := range rows(t, []Field{f}, count, "column") {
		out = append(out, row.Get("v"))
	}
	return out
}

func TestDeterministic(t *testing.T) {
	fields := Presets()[0].Fields
	a, _ := Generate(fields, Options{Count: 50, Seed: "abc", Format: FormatJSONL})
	b, _ := Generate(fields, Options{Count: 50, Seed: "abc", Format: FormatJSONL})
	c, _ := Generate(fields, Options{Count: 50, Seed: "abd", Format: FormatJSONL})
	short, _ := Generate(fields, Options{Count: 20, Seed: "abc", Format: FormatJSONL})
	if a != b {
		t.Error("the same seed gives different data")
	}
	if a == c {
		t.Error("another seed gives the same data")
	}
	if !strings.HasPrefix(a, short) {
		t.Error("a longer data set does not start with a shorter one")
	}
	if n := strings.Count(a, "\n"); n != 50 {
		t.Errorf("%d lines for 50 rows", n)
	}
}

// The data of a seed is fixed for good: changing the generator would change
// every data set people have written a seed down for.
func TestGolden(t *testing.T) {
	got, err := Generate(Presets()[0].Fields, Options{Count: 2, Seed: "42", Format: FormatJSONL})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"01941f29-7c54-7a6c-8bdc-de26a30c0b3b","name":"Bruno Eriksson","email":"rossi.elena@mail.test","username":"paloma422","age":61,"active":true,"role":"admin","created_at":"2022-11-15T10:11:52Z","city":"Chicago","country":"Finland"}
{"id":"01941f29-7e4a-769c-9bd0-ce9584899242","name":"Esther Meyer","email":"kaito.silva@example.com","username":"ichen75","age":71,"active":false,"role":"editor","created_at":"2023-10-18T15:17:20Z","city":"Sydney","country":"Thailand"}
`
	if got != want {
		t.Errorf("seed 42 gives\n%s\nwant\n%s", got, want)
	}
	csv, _ := Generate(Presets()[1].Fields[:4], Options{Count: 2, Seed: "42", Format: FormatCSV})
	if want := "order_id,customer,email,items\n01941f29-7c54-7a6c-8bdc-de26a30c0b3b,Bruno Eriksson,rossi.elena@mail.test,1\n01941f29-7d12-7113-9a0d-47e0bc007358,Ivan Adeyemi,tsmith@mail.test,5\n"; csv != want {
		t.Errorf("CSV is\n%s", csv)
	}
}

func TestIdentifiers(t *testing.T) {
	uuid := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	last := ""
	seen := map[string]bool{}
	for _, v := range column(t, Field{Type: TypeUUID}, 500) {
		if !uuid.MatchString(v.Str) {
			t.Fatalf("%q is not a UUID v7", v.Str)
		}
		// The time is in the first 48 bits, and only goes forward.
		stamp := strings.ReplaceAll(v.Str[:18], "-", "")
		if stamp <= last || seen[v.Str] {
			t.Fatalf("%q does not come after %q", v.Str, last)
		}
		last, seen[v.Str] = stamp, true
	}
	email := regexp.MustCompile(`^[a-z0-9._]+@(example\.com|example\.org|example\.net|mail\.test|demo\.test|sample\.invalid)$`)
	for _, v := range column(t, Field{Type: TypeEmail}, 300) {
		if !email.MatchString(v.Str) {
			t.Fatalf("%q is not an e-mail address on a reserved domain", v.Str)
		}
	}
	username := regexp.MustCompile(`^[a-z0-9_]+$`)
	for _, v := range column(t, Field{Type: TypeUsername}, 300) {
		if !username.MatchString(v.Str) {
			t.Fatalf("%q is not a username", v.Str)
		}
	}
	ip := regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$`)
	for _, v := range column(t, Field{Type: TypeIPv4}, 300) {
		m := ip.FindStringSubmatch(v.Str)
		if m == nil {
			t.Fatalf("%q is not an IPv4 address", v.Str)
		}
		for i, part := range m[1:] {
			n, _ := strconv.Atoi(part)
			if n > 255 || i == 0 && (n < 1 || n > 223) || i == 3 && n < 1 || i == 3 && n > 254 {
				t.Fatalf("%q has an octet out of range", v.Str)
			}
		}
	}
	url := regexp.MustCompile(`^https://[a-z]+\.example\.(com|org|net|dev)/[a-z]+/[1-9][0-9]{0,3}$`)
	for _, v := range column(t, Field{Type: TypeURL}, 200) {
		if !url.MatchString(v.Str) {
			t.Fatalf("%q is not a URL on an example domain", v.Str)
		}
	}
}

func TestDates(t *testing.T) {
	date := regexp.MustCompile(`^(20(?:2[0-5]))-(\d\d)-(\d\d)$`)
	for _, v := range column(t, Field{Type: TypeDate}, 500) {
		m := date.FindStringSubmatch(v.Str)
		if m == nil {
			t.Fatalf("%q is not a date from 2020 to 2025", v.Str)
		}
		month, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		if month < 1 || month > 12 || day < 1 || day > 31 {
			t.Fatalf("%q is not a calendar date", v.Str)
		}
	}
	datetime := regexp.MustCompile(`^20(2[0-5])-(\d\d)-(\d\d)T([01]\d|2[0-3]):[0-5]\d:[0-5]\dZ$`)
	for _, v := range column(t, Field{Type: TypeDateTime}, 500) {
		if !datetime.MatchString(v.Str) {
			t.Fatalf("%q is not a timestamp from 2020 to 2025", v.Str)
		}
	}
	for _, v := range column(t, Field{Type: TypeTimestamp}, 500) {
		n, err := strconv.Atoi(v.Raw)
		if err != nil || v.Kind != jsontree.Number || n < firstSecond || n >= firstSecond+secondSpan {
			t.Fatalf("%q is not a Unix time from 2020 to 2025", v.Raw)
		}
	}
	// Known days.
	for days, want := range map[int][3]int{0: {1970, 1, 1}, 18262: {2020, 1, 1}, 18321: {2020, 2, 29}, 18322: {2020, 3, 1}, 20453: {2025, 12, 31}} {
		if y, m, d := civil(days); [3]int{y, m, d} != want {
			t.Errorf("civil(%d) = %d-%d-%d, want %v", days, y, m, d, want)
		}
	}
}

func TestNumbers(t *testing.T) {
	counts := map[string]int{}
	for _, v := range column(t, Field{Type: TypeInteger, Min: -3, Max: 3}, 500) {
		n, err := strconv.Atoi(v.Raw)
		if err != nil || v.Kind != jsontree.Number || n < -3 || n > 3 {
			t.Fatalf("%q is not an integer from -3 to 3", v.Raw)
		}
		counts[v.Raw]++
	}
	if len(counts) != 7 {
		t.Errorf("the integers reach %d of 7 values: %v", len(counts), counts)
	}
	for _, v := range column(t, Field{Type: TypeInteger, Min: 7, Max: 7}, 5) {
		if v.Raw != "7" {
			t.Errorf("a range of one value gives %s", v.Raw)
		}
	}
	for _, v := range column(t, Field{Type: TypeInteger, Min: 0.5, Max: 3.9}, 100) {
		if n, _ := strconv.Atoi(v.Raw); n < 1 || n > 3 {
			t.Fatalf("a range of 0.5 to 3.9 gives %s", v.Raw)
		}
	}
	decimal := regexp.MustCompile(`^-?\d+\.\d{2}$`)
	low, high := 1e9, -1e9
	for _, v := range column(t, Field{Type: TypeFloat, Min: -5, Max: 5, Decimals: 2}, 500) {
		if !decimal.MatchString(v.Raw) {
			t.Fatalf("%q does not have two decimals", v.Raw)
		}
		x, _ := strconv.ParseFloat(v.Raw, 64)
		low, high = min(low, x), max(high, x)
		if x < -5 || x > 5 {
			t.Fatalf("%s is out of range", v.Raw)
		}
	}
	if low > -4.5 || high < 4.5 {
		t.Errorf("the decimals only reach %v to %v", low, high)
	}
	for _, v := range column(t, Field{Type: TypeFloat, Min: 0, Max: 0.05, Decimals: 3}, 100) {
		if !regexp.MustCompile(`^0\.0[0-4]\d$|^0\.050$`).MatchString(v.Raw) {
			t.Fatalf("%q is not from 0.000 to 0.050", v.Raw)
		}
	}
	for _, v := range column(t, Field{Type: TypeFloat, Min: 1, Max: 9, Decimals: 0}, 50) {
		if strings.Contains(v.Raw, ".") {
			t.Fatalf("no decimals gives %q", v.Raw)
		}
	}
	seen := map[string]bool{}
	for _, v := range column(t, Field{Type: TypeBoolean}, 100) {
		if v.Kind != jsontree.Bool {
			t.Fatalf("%v is not a boolean", v.Kind)
		}
		seen[v.Raw] = true
	}
	if len(seen) != 2 {
		t.Error("the booleans are all the same")
	}
}

func TestTextValues(t *testing.T) {
	values := []string{"red", "green", "blue"}
	seen := map[string]bool{}
	for _, v := range column(t, Field{Type: TypePick, Values: values}, 100) {
		if !slices.Contains(values, v.Str) {
			t.Fatalf("%q is not one of the values", v.Str)
		}
		seen[v.Str] = true
	}
	if len(seen) != 3 {
		t.Errorf("only %v of the values are picked", seen)
	}
	for _, f := range []struct {
		field Field
		want  *regexp.Regexp
	}{
		{Field{Type: TypeFullName}, regexp.MustCompile(`^\S+ \S+$`)},
		{Field{Type: TypeFirstName}, regexp.MustCompile(`^\S+$`)},
		{Field{Type: TypeLastName}, regexp.MustCompile(`^\S+$`)},
		{Field{Type: TypeCompany}, regexp.MustCompile(`^\S+ (Inc|LLC|Ltd|GmbH|Group|Labs|Systems|Partners)$`)},
		{Field{Type: TypeCity}, regexp.MustCompile(`^.+$`)},
		{Field{Type: TypeCountry}, regexp.MustCompile(`^.+$`)},
		{Field{Type: TypeSentence}, regexp.MustCompile(`^[A-Z][a-z]*( [a-z]+){4,11}\.$`)},
	} {
		for _, v := range column(t, f.field, 200) {
			if !f.want.MatchString(v.Str) {
				t.Fatalf("%s gives %q", f.field.Type, v.Str)
			}
		}
	}
}

func TestFormats(t *testing.T) {
	fields := []Field{
		{Name: "id", Type: TypeInteger, Min: 1, Max: 9},
		{Name: "note, with \"quotes\"", Type: TypePick, Values: []string{"a,b", "say \"hi\"", "two\nlines", " padded", "plain"}},
		{Name: "ok", Type: TypeBoolean},
	}
	jsonl, _ := Generate(fields, Options{Count: 30, Seed: "f", Format: FormatJSONL})
	pretty, _ := Generate(fields, Options{Count: 3, Seed: "f", Format: FormatJSON, Pretty: true})
	compact, _ := Generate(fields, Options{Count: 3, Seed: "f", Format: FormatJSON})
	csv, _ := Generate(fields, Options{Count: 30, Seed: "f", Format: FormatCSV})
	if !strings.HasPrefix(pretty, "[\n  {\n    \"id\": ") || strings.Contains(compact, "\n  ") || !strings.HasSuffix(compact, "]\n") {
		t.Errorf("JSON layouts are wrong:\n%s\n%s", pretty, compact)
	}

	// JSON Lines reads line by line, and CSV reads as the same rows.
	lines := strings.Split(strings.TrimSuffix(jsonl, "\n"), "\n")
	table, err := csvjson.Parse(csv, ',')
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 30 || len(table) != 31 || !slices.Equal(table[0], []string{"id", `note, with "quotes"`, "ok"}) {
		t.Fatalf("%d lines and %d CSV rows, header %q", len(lines), len(table), table[0])
	}
	for i, line := range lines {
		v, err := jsontree.Parse(line, jsontree.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if v.Get("id").Raw != table[i+1][0] || v.Get(`note, with "quotes"`).Str != table[i+1][1] || v.Get("ok").Raw != table[i+1][2] {
			t.Fatalf("row %d differs: %s and %q", i+1, line, table[i+1])
		}
	}
}

func TestValidation(t *testing.T) {
	one := []Field{{Name: "a", Type: TypeBoolean}}
	for _, tc := range []struct {
		name   string
		fields []Field
		o      Options
		want   string
	}{
		{"no fields", nil, Options{Count: 1, Format: FormatJSON}, "The schema has no fields: add at least one"},
		{"no rows", one, Options{Count: 0, Format: FormatJSON}, "The number of rows must be a whole number from 1 to 500"},
		{"too many rows", one, Options{Count: 501, Format: FormatJSON}, "The number of rows must be a whole number from 1 to 500"},
		{"format", one, Options{Count: 1, Format: "yaml"}, "The format must be json, jsonl or csv"},
		{"no name", []Field{{Type: TypeBoolean}}, Options{Count: 1, Format: FormatCSV}, "Field 1 has no name"},
		{"duplicate names", []Field{{Name: "a", Type: TypeBoolean}, {Name: "b", Type: TypeCity}, {Name: "a", Type: TypeCity}}, Options{Count: 1, Format: FormatJSON},
			`Field 3 is called "a" like field 1: names must be different`},
		{"type", []Field{{Name: "a", Type: "phone"}}, Options{Count: 1, Format: FormatJSON}, `Field "a" has a type that is not known: "phone"`},
		{"range", []Field{{Name: "a", Type: TypeInteger, Min: 9, Max: 2}}, Options{Count: 1, Format: FormatJSON}, `Field "a" has a minimum of 9, which is above its maximum of 2`},
		{"no whole number", []Field{{Name: "a", Type: TypeInteger, Min: 1.25, Max: 1.75}}, Options{Count: 1, Format: FormatJSON}, `Field "a" has no whole number between its minimum and its maximum`},
		{"bound", []Field{{Name: "a", Type: TypeInteger, Min: 0, Max: 2e12}}, Options{Count: 1, Format: FormatJSON}, `Field "a" needs a minimum and a maximum between -1000000000000 and 1000000000000`},
		{"wide", []Field{{Name: "a", Type: TypeInteger, Min: 0, Max: 5e9}}, Options{Count: 1, Format: FormatJSON}, `Field "a" has a range of more than 4294967296 values: bring its minimum and maximum closer`},
		{"decimals", []Field{{Name: "a", Type: TypeFloat, Min: 0, Max: 1, Decimals: 9}}, Options{Count: 1, Format: FormatJSON}, `Field "a" needs from 0 to 6 decimals`},
		{"pick", []Field{{Name: "a", Type: TypePick}}, Options{Count: 1, Format: FormatJSON}, `Field "a" has nothing to pick from: give at least one value`},
	} {
		if _, err := Generate(tc.fields, tc.o); err == nil || err.Error() != tc.want {
			t.Errorf("%s: got %v, want %s", tc.name, err, tc.want)
		}
	}
}

func FuzzGenerate(f *testing.F) {
	f.Add("seed", 10, "json", 1.5, 9.5, 2)
	f.Add("", 500, "csv", -1e12, 1e12, 6)
	f.Fuzz(func(t *testing.T, seed string, count int, format string, low, high float64, decimals int) {
		fields := []Field{
			{Name: "n", Type: TypeInteger, Min: low, Max: high},
			{Name: "d", Type: TypeFloat, Min: low, Max: high, Decimals: decimals},
			{Name: "p", Type: TypePick, Values: []string{seed, "x"}},
			{Name: "u", Type: TypeUUID},
			{Name: "s", Type: TypeSentence},
		}
		out, err := Generate(fields, Options{Count: count, Seed: seed, Format: format})
		if err == nil && out == "" {
			t.Fatal("no data and no error")
		}
	})
}
