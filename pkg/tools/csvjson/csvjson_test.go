package csvjson

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     string
	}{
		{"simple", "a,b\n1,2\n", `[[a b] [1 2]]`},
		{"no final line break", "a,b\n1,2", `[[a b] [1 2]]`},
		{"CRLF and CR", "a,b\r\n1,2\r3,4", `[[a b] [1 2] [3 4]]`},
		{"quotes", `"a,b","c""d","e` + "\nf\"\n", "[[a,b c\"d e\nf]]"},
		{"empty fields", "a,,c\n,,\n", `[[a  c] [  ]]`},
		{"trailing delimiter", "a,b,\n", `[[a b ]]`},
		{"blank lines are skipped", "a\n\n\nb\n", `[[a] [b]]`},
		{"a quoted empty field is a row", "\"\"\n", `[[]]`},
		{"BOM", "\ufeffa,b\n", `[[a b]]`},
		{"bare quotes stay", `a"b,c` + "\n", `[[a"b c]]`},
		{"spaces are kept", " a , b \n", `[[ a   b ]]`},
	} {
		rows, err := Parse(tc.in, ',')
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := fmtRows(rows); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func fmtRows(rows [][]string) string {
	var parts []string
	for _, row := range rows {
		parts = append(parts, "["+strings.Join(row, " ")+"]")
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"a,b\n\"oops,1\n", "line 2, column 1: Unclosed quote: this field opens with a double quote that is never closed"},
		{"a,\"b\nc", "line 1, column 3: Unclosed quote: this field opens with a double quote that is never closed"},
		{"a,\"b\"c\n", `line 1, column 6: Unexpected "c" after the closing quote, expected "," or the end of the row`},
		{"a\t\"b\"\tx \"y\"\n", ""},
	} {
		_, err := Parse(tc.in, ',')
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%q: %v", tc.in, err)
		case tc.want != "" && (err == nil || err.Error() != tc.want):
			t.Errorf("%q:\n got %v\nwant %s", tc.in, err, tc.want)
		}
	}
	if _, err := Parse("\"a\"\t\"b\" \n", '\t'); err == nil || !strings.Contains(err.Error(), "expected a tab") {
		t.Errorf("a space after a quote in TSV: %v", err)
	}
}

func TestDetectDelimiter(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want rune
	}{
		{"a,b,c\n1,2,3\n", ','},
		{"a;b;c\n1,5;2,5;3\n", ';'},
		{"a\tb\tc\n1\t2\t3\n", '\t'},
		{"a|b|c\n1|2|3\n", '|'},
		{"name\nAda\n", ','},
		{`"a,b";c` + "\n" + `"d,e";f` + "\n", ';'},
		{"", ','},
	} {
		if got := DetectDelimiter(tc.in); got != tc.want {
			t.Errorf("%q: detected %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestToJSON(t *testing.T) {
	csv := "id,name,score,ok,note\n1,Ada,9.5,true,\n2,\"Bob, Jr.\",007,FALSE,null\n3,Cy\n"
	for _, tc := range []struct {
		name string
		o    Options
		want string
	}{
		{"typed", Options{Header: true, Infer: true}, `[{"id":1,"name":"Ada","score":9.5,"ok":true,"note":null},{"id":2,"name":"Bob, Jr.","score":"007","ok":false,"note":null},{"id":3,"name":"Cy","score":null,"ok":null,"note":null}]`},
		{"text", Options{Header: true}, `[{"id":"1","name":"Ada","score":"9.5","ok":"true","note":""},{"id":"2","name":"Bob, Jr.","score":"007","ok":"FALSE","note":"null"},{"id":"3","name":"Cy","score":"","ok":"","note":""}]`},
		{"no header", Options{Infer: true}, `[["id","name","score","ok","note"],[1,"Ada",9.5,true,null],[2,"Bob, Jr.","007",false,null],[3,"Cy"]]`},
	} {
		got, _, err := ToJSON(csv, tc.o)
		if err != nil || got != tc.want {
			t.Errorf("%s:\n got %s (%v)\nwant %s", tc.name, got, err, tc.want)
		}
	}
	pretty, _, _ := ToJSON("a,b\n1,x\n", Options{Header: true, Infer: true, Pretty: true})
	if want := "[\n  {\n    \"a\": 1,\n    \"b\": \"x\"\n  }\n]"; pretty != want {
		t.Errorf("pretty: %s", pretty)
	}
	// Names are made up where they are missing or taken.
	got, _, _ := ToJSON("a,,a,a\n1,2,3,4,5\n", Options{Header: true})
	if want := `[{"a":"1","column 2":"2","a_2":"3","a_3":"4","column 5":"5"}]`; got != want {
		t.Errorf("names: %s", got)
	}
	if _, _, err := ToJSON("\n\n", Options{Header: true}); err == nil || err.Error() != "There is no data: the CSV has no rows" {
		t.Errorf("an empty file: %v", err)
	}
	if got, _, _ := ToJSON("a,b\n", Options{Header: true}); got != "[]" {
		t.Errorf("a header alone: %s", got)
	}
}

func TestInfer(t *testing.T) {
	for in, want := range map[string]string{
		"": "null", " ": "null", "NULL": "null", "true": "true", "True": "true", " FALSE ": "false", "12": "12", "-0.5": "-0.5", "1e3": "1e3", "1E+3": "1E+3",
		"007": `"007"`, "+1": `"+1"`, ".5": `".5"`, "1.": `"1."`, "0x10": `"0x10"`, "1,5": `"1,5"`, "123456789012345": "123456789012345", "1234567890123456": `"1234567890123456"`,
		"abc": `"abc"`, "nan": `"nan"`, "fal\u017fe": "\"fal\u017fe\"",
	} {
		if got := writeOne(in); got != want {
			t.Errorf("Infer(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestFromJSON(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		o        Options
		want     string
	}{
		{"flat", `[{"a":1,"b":"x"},{"b":"y","c":true}]`, Options{Header: true}, "a,b,c\n1,x,\n,y,true\n"},
		{"nested", `[{"id":1,"user":{"name":"Ada","tags":["m","c"]},"n":null,"e":[],"o":{}}]`, Options{Header: true}, "id,user.name,user.tags.0,user.tags.1,n,e,o\n1,Ada,m,c,,[],{}\n"},
		{"quoting", `[{"a":"x,y","b":"say \"hi\"","c":"two\nlines","d":" pad"}]`, Options{Header: true}, "a,b,c,d\n\"x,y\",\"say \"\"hi\"\"\",\"two\nlines\",\" pad\"\n"},
		{"no header row", `[{"a":1}]`, Options{}, "1\n"},
		{"semicolon", `[{"a":"x;y","b":2}]`, Options{Delimiter: ';', Header: true}, "a;b\n\"x;y\";2\n"},
		{"tab", `[{"a":"x\ty"}]`, Options{Delimiter: '\t', Header: true}, "a\n\"x\ty\"\n"},
		{"arrays", `[[1,"a"],[2]]`, Options{Header: true}, "1,a\n2,\n"},
		{"plain values", `[1,"a",null]`, Options{Header: true}, "value\n1\na\n\n"},
	} {
		got, err := FromJSON(tc.in, tc.o)
		if err != nil || got != tc.want {
			t.Errorf("%s:\n got %q (%v)\nwant %q", tc.name, got, err, tc.want)
		}
	}
	for _, tc := range []struct{ in, want string }{
		{`{"a":1}`, "JSON to CSV needs an array at the top, one item for each row, but the input is an object"},
		{`"x"`, "JSON to CSV needs an array at the top, one item for each row, but the input is a string"},
		{`[]`, "There is nothing to convert: the array is empty"},
		{`[{"a":1}, 2]`, "Every item must be an object, or every item an array, or every item a plain value, but item 2 is a number and item 1 is an object"},
		{"[{\"a\":1},\n{\"b\": }]", `line 2, column 7: Unexpected "}", expected a value`},
		{`[{"a":"1}]`, "line 1, column 7: Unterminated string"},
	} {
		if _, err := FromJSON(tc.in, Options{Header: true}); err == nil || err.Error() != tc.want {
			t.Errorf("%q:\n got %v\nwant %s", tc.in, err, tc.want)
		}
	}
}

// Whatever is written as CSV reads back as the same rows.
func TestRoundTrip(t *testing.T) {
	in := `[{"a":"x,y","b":"say \"hi\"","c":"two\r\nlines","d":" pad ","e":""},{"a":"é😀","b":"","c":"a;b","d":"|","e":"\t"}]`
	for _, d := range Delimiters() {
		csv, err := FromJSON(in, Options{Delimiter: d.Char, Header: true})
		if err != nil {
			t.Fatal(err)
		}
		back, _, err := ToJSON(csv, Options{Delimiter: d.Char, Header: true})
		if err != nil {
			t.Fatalf("%s: %v\n%s", d.ID, err, csv)
		}
		if want := `[{"a":"x,y","b":"say \"hi\"","c":"two\r\nlines","d":" pad ","e":""},{"a":"é😀","b":"","c":"a;b","d":"|","e":"\t"}]`; back != jsonEscape(want) {
			t.Errorf("%s: read back %s", d.ID, back)
		}
	}
}

func jsonEscape(s string) string {
	return strings.NewReplacer("\r\n", `\r\n`, "\t", `\t`).Replace(s)
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"a,b\n1,2\n", `"x""y",z` + "\r\n", `"open`, "a;b\n", "\ufeffa\n", `a"b,"c"d`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		for _, d := range Delimiters() {
			rows, err := Parse(text, d.Char)
			if err != nil {
				continue
			}
			// Writing the rows back as CSV and reading that again gives the
			// same rows.
			var b strings.Builder
			for _, row := range rows {
				for i, field := range row {
					if i > 0 {
						b.WriteRune(d.Char)
					}
					b.WriteString(`"` + strings.ReplaceAll(field, `"`, `""`) + `"`)
				}
				b.WriteString("\n")
			}
			again, err := Parse(b.String(), d.Char)
			if err != nil || fmtRows(again) != fmtRows(rows) {
				t.Fatalf("%q does not read back: %v", text, err)
			}
		}
	})
}

func writeOne(field string) string {
	t := &Table{Rows: [][]string{{field}}}
	out := t.JSON(Options{Infer: true})
	return strings.TrimSuffix(strings.TrimPrefix(out, "[["), "]]")
}
