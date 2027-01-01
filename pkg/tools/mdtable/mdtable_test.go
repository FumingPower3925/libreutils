package mdtable

import (
	"strings"
	"testing"
)

func TestExportMarkdownPrettyAndCompact(t *testing.T) {
	tbl := Table{
		Headers:    []string{"Name", "Expression", "Score"},
		Alignments: []string{"left", "center", "right"},
		Rows: [][]string{
			{"Alpha", "a | b", "98"},
			{"Beta", "line1\nline2", "100"},
		},
	}

	pretty, err := Export(tbl, "markdown-pretty")
	if err != nil {
		t.Fatal(err)
	}
	wantPretty := strings.Join([]string{
		"| Name  |   Expression   | Score |",
		"| ----- | :------------: | ----: |",
		`| Alpha |     a \| b     |    98 |`,
		"| Beta  | line1<br>line2 |   100 |",
	}, "\n")
	if pretty != wantPretty {
		t.Errorf("pretty markdown mismatch:\ngot:\n%s\nwant:\n%s", pretty, wantPretty)
	}

	compact, err := Export(tbl, "markdown-compact")
	if err != nil {
		t.Fatal(err)
	}
	wantCompact := strings.Join([]string{
		"| Name | Expression | Score |",
		"| --- | :---: | ---: |",
		`| Alpha | a \| b | 98 |`,
		"| Beta | line1<br>line2 | 100 |",
	}, "\n")
	if compact != wantCompact {
		t.Errorf("compact markdown mismatch:\ngot:\n%s\nwant:\n%s", compact, wantCompact)
	}
}

func TestExportHTMLAndCSV(t *testing.T) {
	tbl := Table{
		Headers:    []string{"Key", "Value"},
		Alignments: []string{"left", "right"},
		Rows: [][]string{
			{"<tag>", "a, \"b\"\nc"},
		},
	}

	htmlOut, err := Export(tbl, "html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(htmlOut, `<th>Key</th>`) ||
		!strings.Contains(htmlOut, `<th align="right">Value</th>`) ||
		!strings.Contains(htmlOut, `<td>&lt;tag&gt;</td>`) ||
		!strings.Contains(htmlOut, `<td align="right">a, &quot;b&quot;<br>c</td>`) {
		t.Errorf("unexpected HTML output:\n%s", htmlOut)
	}
	if strings.Contains(htmlOut, "style=") {
		t.Error("HTML output must not contain inline style=")
	}

	csvOut, err := Export(tbl, "csv")
	if err != nil {
		t.Fatal(err)
	}
	wantCSV := "Key,Value\n<tag>,\"a, \"\"b\"\"\nc\""
	if csvOut != wantCSV {
		t.Errorf("CSV mismatch:\ngot:  %q\nwant: %q", csvOut, wantCSV)
	}
}

func TestImportMarkdownCSVTSV(t *testing.T) {
	md := strings.Join([]string{
		"| Method | Path | Status |",
		"| :--- | :---: | ---: |",
		`| GET | /a\|b | 200 |`,
		"| POST | line1<br>line2 | 201 |",
	}, "\n")

	res, err := Import(md, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if res.Detected != "markdown" || res.Cols != 3 || res.Rows != 2 {
		t.Fatalf("md import metadata = %+v", res)
	}
	if res.Table.Alignments[0] != "left" || res.Table.Alignments[1] != "center" || res.Table.Alignments[2] != "right" {
		t.Errorf("alignments = %v", res.Table.Alignments)
	}
	if res.Table.Rows[0][1] != "/a|b" || res.Table.Rows[1][1] != "line1\nline2" {
		t.Errorf("unescaped cells = %+v", res.Table.Rows)
	}

	csvIn := "Name,Role,Note\nAlice,Admin,\"hello, \"\"world\"\"\"\nBob,User,plain\n"
	csvRes, err := Import(csvIn, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if csvRes.Detected != "csv" || csvRes.Cols != 3 || csvRes.Rows != 2 {
		t.Fatalf("csv import metadata = %+v", csvRes)
	}
	if csvRes.Table.Rows[0][2] != `hello, "world"` {
		t.Errorf("csv unquoted = %q", csvRes.Table.Rows[0][2])
	}

	tsvIn := "Host\tPort\tTLS\napp.local\t8080\ttrue\n"
	tsvRes, err := Import(tsvIn, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if tsvRes.Detected != "tsv" || tsvRes.Cols != 3 || tsvRes.Rows != 1 {
		t.Fatalf("tsv import metadata = %+v", tsvRes)
	}
}

func TestExportAndImportErrors(t *testing.T) {
	if _, err := Export(Table{}, "markdown-pretty"); err == nil {
		t.Error("expected error on empty table")
	}
	if _, err := Export(Table{Headers: []string{"A"}, Alignments: []string{"justify"}}, "markdown-pretty"); err == nil {
		t.Error("expected error on invalid alignment")
	}
	if _, err := Export(Table{Headers: []string{"A"}}, "yaml"); err == nil {
		t.Error("expected error on unknown export format")
	}

	badImports := []struct {
		input, format string
	}{
		{"   ", "auto"},
		{"hello world", "auto"},
		{"| A | B |\n| not-a-sep | x |", "markdown"},
		{"A,B\n\"unclosed", "csv"},
		{"A,B\n\"quoted\"extra,2", "csv"},
		{"A,B", "unknown"},
	}
	for _, tc := range badImports {
		if _, err := Import(tc.input, tc.format); err == nil {
			t.Errorf("Import(%q, %q) succeeded, want error", tc.input, tc.format)
		}
	}
}

func TestPresetsExportCleanly(t *testing.T) {
	for _, p := range Presets() {
		for _, f := range ExportFormats() {
			out, err := Export(p.Table, f.ID)
			if err != nil || strings.TrimSpace(out) == "" {
				t.Errorf("preset %s format %s failed: err=%v out=%q", p.ID, f.ID, err, out)
			}
		}
	}
}
