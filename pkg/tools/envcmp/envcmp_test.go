package envcmp

import (
	"strings"
	"testing"
)

func TestParseBasicAndSyntax(t *testing.T) {
	input := strings.Join([]string{
		"# Header comment",
		"",
		"APP_NAME=LibreUtils",
		"export PORT=8080 # inline comment",
		"EMPTY=",
		"SINGLE='hello # not a comment'",
		`DOUBLE="line1\nline2\t\"quoted\"\\end\$"`,
		`HASH_IN_VAL=abc#def`,
		"MULTILINE=\"first",
		"second\"",
	}, "\n")

	doc := Parse(input)
	if len(doc.Issues) != 0 {
		t.Fatalf("expected 0 issues, got %+v", doc.Issues)
	}

	want := map[string]string{
		"APP_NAME":    "LibreUtils",
		"PORT":        "8080",
		"EMPTY":       "",
		"SINGLE":      "hello # not a comment",
		"DOUBLE":      "line1\nline2\t\"quoted\"\\end$",
		"HASH_IN_VAL": "abc#def",
		"MULTILINE":   "first\nsecond",
	}
	if len(doc.Values) != len(want) {
		t.Fatalf("got %d keys, want %d", len(doc.Values), len(want))
	}
	for k, w := range want {
		got, ok := doc.Values[k]
		if !ok {
			t.Errorf("missing key %q", k)
			continue
		}
		if got.Value != w {
			t.Errorf("key %q = %q, want %q", k, got.Value, w)
		}
	}
	if !doc.Values["PORT"].Exported {
		t.Error("PORT should be marked Exported")
	}
	if doc.Values["APP_NAME"].Exported {
		t.Error("APP_NAME should not be marked Exported")
	}
}

func TestParseDiagnostics(t *testing.T) {
	input := strings.Join([]string{
		"VALID=1",
		"MISSING_EQUALS",
		"=empty_key",
		"123BAD=val",
		"VALID=2",
		`TRAILING="ok" extra`,
		`UNCLOSED="never ends`,
	}, "\n")

	doc := Parse(input)
	if doc.Values["VALID"].Value != "2" {
		t.Errorf("duplicate key should use last value, got %q", doc.Values["VALID"].Value)
	}
	if len(doc.Duplicates) != 1 || doc.Duplicates[0] != "VALID" {
		t.Errorf("Duplicates = %v, want [VALID]", doc.Duplicates)
	}

	kinds := map[IssueKind]bool{}
	for _, iss := range doc.Issues {
		kinds[iss.Kind] = true
	}
	for _, want := range []IssueKind{
		IssueMalformed,
		IssueEmptyKey,
		IssueInvalidKey,
		IssueDuplicateKey,
		IssueTrailingText,
		IssueUnclosedQuote,
	} {
		if !kinds[want] {
			t.Errorf("missing expected issue kind %q in %+v", want, doc.Issues)
		}
	}
}

func TestCompareAndTemplate(t *testing.T) {
	left := "DB_HOST=localhost\nDB_PASS=secret1\nAPI_KEY=changeme\nSHARED=same\n"
	right := "DB_HOST=prod.db\nSHARED=same\nEXTRA_FLAG=true\n"

	cmp := Compare(left, right, Options{})
	if cmp.Stats.Missing != 2 || cmp.Stats.Extra != 1 || cmp.Stats.Changed != 1 || cmp.Stats.Unchanged != 1 {
		t.Fatalf("unexpected stats: %+v", cmp.Stats)
	}

	tmplSafe := FormatMissingTemplate(cmp, false)
	if tmplSafe != "# Missing keys from right .env file\nDB_PASS=\nAPI_KEY=\n" {
		t.Errorf("safe template = %q", tmplSafe)
	}
	tmplVals := FormatMissingTemplate(cmp, true)
	if tmplVals != "# Missing keys from right .env file\nDB_PASS=secret1\nAPI_KEY=changeme\n" {
		t.Errorf("values template = %q", tmplVals)
	}

	if MaskValue("") != "" {
		t.Error("MaskValue empty should stay empty")
	}
	if MaskValue("supersecret") != "••••••••" {
		t.Errorf("MaskValue = %q", MaskValue("supersecret"))
	}

	sorted := Compare(left, right, Options{SortKeys: true})
	for i := 1; i < len(sorted.Rows); i++ {
		if sorted.Rows[i-1].Key > sorted.Rows[i].Key {
			t.Fatalf("rows not sorted: %s before %s", sorted.Rows[i-1].Key, sorted.Rows[i].Key)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add("KEY=value\nexport FOO=\"bar\\nbaz\"\n# comment\nBADLINE\n")
	f.Add("A='unclosed\nB=2")
	f.Add("\uFEFFX=1\r\nX=2\r\n")
	f.Fuzz(func(t *testing.T, input string) {
		doc := Parse(input)
		if len(doc.Order) != len(doc.Values) {
			t.Fatalf("order len %d != values len %d", len(doc.Order), len(doc.Values))
		}
	})
}
