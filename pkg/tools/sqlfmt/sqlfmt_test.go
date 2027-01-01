package sqlfmt

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatBasicClauses(t *testing.T) {
	in := `select u.id, u.email from users u inner join orders o on o.user_id = u.id where u.active = true and o.total between 10 and 100 and o.status = 'paid' group by u.id, u.email having count(o.id) > 1 order by u.id desc limit 10;`
	res, err := Process(in, Options{Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Statements != 1 {
		t.Errorf("statements = %d, want 1", res.Statements)
	}
	for _, want := range []string{
		"SELECT\n  u.id,\n  u.email",
		"\nFROM users u",
		"\nINNER JOIN orders o",
		"\n  ON o.user_id = u.id",
		"\nWHERE u.active = TRUE",
		"\n  AND o.total BETWEEN 10 AND 100",
		"\n  AND o.status = 'paid'",
		"\nGROUP BY u.id,\n  u.email",
		"\nHAVING count(o.id) > 1",
		"\nORDER BY u.id DESC",
		"\nLIMIT 10;",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("output missing %q:\n%s", want, res.Output)
		}
	}
}

func TestStringAndCommentPreservation(t *testing.T) {
	in := `select 'select from where -- not a comment' as s, "Select" /* keep Select lowercase */ from tbl -- trailing select`
	res, err := Process(in, Options{Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, `'select from where -- not a comment'`) {
		t.Errorf("string literal corrupted:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, `"Select"`) {
		t.Errorf("double-quoted identifier corrupted:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, `/* keep Select lowercase */`) {
		t.Errorf("block comment corrupted:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, `-- trailing select`) {
		t.Errorf("line comment corrupted:\n%s", res.Output)
	}
}

func TestPostgreSQLDollarQuotesAndCasts(t *testing.T) {
	in := `select $$hello 'world' -- still string$$::text, $tag$nested $$ ok$tag$, $1 from items;`
	res, err := Process(in, Options{Dialect: "postgresql", Mode: "format", KeywordCase: "upper", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, `$$hello 'world' -- still string$$::TEXT`) {
		t.Errorf("dollar quote + cast wrong:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, `$tag$nested $$ ok$tag$`) {
		t.Errorf("tagged dollar quote corrupted:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, `$1`) {
		t.Errorf("positional param corrupted:\n%s", res.Output)
	}
}

func TestMySQLBackticksAndEscapes(t *testing.T) {
	in := "select `select`, 'it\\'s /* fine */' from `orders` # mysql comment\nwhere `id` = 1;"
	res, err := Process(in, Options{Dialect: "mysql", Mode: "minify", KeywordCase: "upper"})
	if err != nil {
		t.Fatal(err)
	}
	want := "SELECT `select`, 'it\\'s /* fine */' FROM `orders` WHERE `id` = 1;"
	if res.Output != want {
		t.Errorf("got %q, want %q", res.Output, want)
	}
}

func TestMinifyOperatorSeparation(t *testing.T) {
	in := `select a - -b, x / * y /* drop */ from t -- drop`
	res, err := Process(in, Options{Dialect: "standard", Mode: "minify", KeywordCase: "lower"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Output, "--") || strings.Contains(res.Output, "/*") {
		t.Errorf("minify accidentally created comment sequence: %q", res.Output)
	}
	if !strings.Contains(res.Output, "a - - b") {
		t.Errorf("unexpected minify output: %q", res.Output)
	}
}

func TestKeywordCasingAndIndent(t *testing.T) {
	in := `Select id From users Where active = True;`
	for _, tc := range []struct {
		kwCase string
		indent string
		want   string
	}{
		{"upper", "4", "SELECT\n    id\nFROM users\nWHERE active = TRUE;"},
		{"lower", "tab", "select\n\tid\nfrom users\nwhere active = true;"},
		{"preserve", "2", "Select\n  id\nFrom users\nWhere active = True;"},
	} {
		res, err := Process(in, Options{Dialect: "standard", Mode: "format", KeywordCase: tc.kwCase, Indent: tc.indent})
		if err != nil {
			t.Fatal(err)
		}
		if res.Output != tc.want {
			t.Errorf("case=%s indent=%s:\ngot:\n%s\nwant:\n%s", tc.kwCase, tc.indent, res.Output, tc.want)
		}
	}
}

func TestCTECreateTableAndUnion(t *testing.T) {
	in := `create table items (id int primary key, name text not null); with a as (select id from items) select id from a union all select id from items;`
	res, err := Process(in, Options{Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Statements != 2 {
		t.Errorf("statements = %d, want 2", res.Statements)
	}
	if !strings.Contains(res.Output, "CREATE TABLE items (\n  id INT PRIMARY KEY,\n  name TEXT NOT NULL\n);") {
		t.Errorf("CREATE TABLE formatting wrong:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "UNION ALL\nSELECT") {
		t.Errorf("UNION ALL formatting wrong:\n%s", res.Output)
	}
}

func TestErrorDiagnostics(t *testing.T) {
	cases := []struct {
		name    string
		dialect string
		sql     string
		wantSub string
	}{
		{"unclosed single quote", "standard", "SELECT 'hello", "unclosed single-quoted"},
		{"unclosed double quote", "standard", `SELECT "col`, "unclosed double-quoted"},
		{"unclosed backtick", "mysql", "SELECT `col", "unclosed backtick-quoted"},
		{"unclosed dollar quote", "postgresql", "SELECT $$hello", "unclosed dollar-quoted"},
		{"unclosed block comment", "standard", "SELECT /* oops", "unclosed block comment"},
		{"unclosed paren", "standard", "SELECT (1 + 2", "unclosed parenthesis"},
		{"extra closing paren", "standard", "SELECT 1)", "unexpected closing parenthesis"},
	}
	for _, tc := range cases {
		_, err := Process(tc.sql, Options{Dialect: tc.dialect})
		if err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
			continue
		}
		var syn *SyntaxError
		if !errors.As(err, &syn) {
			t.Errorf("%s: expected *SyntaxError, got %T", tc.name, err)
			continue
		}
		if !strings.Contains(syn.Detail, tc.wantSub) {
			t.Errorf("%s: error %q does not contain %q", tc.name, syn.Detail, tc.wantSub)
		}
		if syn.Line < 1 || syn.Column < 1 {
			t.Errorf("%s: missing line/col (%d:%d)", tc.name, syn.Line, syn.Column)
		}
	}
}

func TestSamplesParseCleanly(t *testing.T) {
	for _, sample := range Samples() {
		for _, mode := range []string{"format", "minify"} {
			res, err := Process(sample.SQL, Options{Dialect: sample.Dialect, Mode: mode, KeywordCase: "upper", Indent: "2"})
			if err != nil {
				t.Errorf("sample %s (%s): %v", sample.ID, mode, err)
			}
			if res.Output == "" {
				t.Errorf("sample %s (%s): empty output", sample.ID, mode)
			}
		}
	}
}

func FuzzProcess(f *testing.F) {
	for _, s := range Samples() {
		f.Add(s.SQL)
	}
	f.Add("SELECT 'unclosed")
	f.Add("SELECT /* nested /* comment */ */ 1")
	f.Fuzz(func(t *testing.T, sql string) {
		for _, d := range []string{"standard", "postgresql", "mysql", "sqlite"} {
			for _, m := range []string{"format", "minify"} {
				_, _ = Process(sql, Options{Dialect: d, Mode: m})
			}
		}
	})
}
