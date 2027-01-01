package mdtabletool

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/mdtable"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPageAndScriptAgreeOnIDsAndCSP(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z0-9-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("script looks for #%s, which the page does not define", match[1])
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("script uses forbidden pattern %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("rendered page contains an inline style attribute")
	}
}

type jsResult[T any] struct {
	Value *T      `json:"value"`
	Error *string `json:"error"`
}

func TestScriptMatchesEngine(t *testing.T) {
	sample := mdtable.Table{
		Headers:    []string{"Name", "Expr | Op", "Score"},
		Alignments: []string{"left", "center", "right"},
		Rows: [][]string{
			{"Alpha", "a | b", "98"},
			{"<Beta>", "line1\nline2", "100, \"top\""},
		},
	}

	type exportCase struct {
		Table  mdtable.Table `json:"table"`
		Format string        `json:"format"`
	}
	exportCases := []exportCase{
		{sample, "markdown-pretty"},
		{sample, "markdown-compact"},
		{sample, "html"},
		{sample, "csv"},
		{mdtable.Table{}, "markdown-pretty"},
		{mdtable.Table{Headers: []string{"A"}, Alignments: []string{"bad"}}, "markdown-pretty"},
		{mdtable.Table{Headers: []string{"A"}}, "yaml"},
	}

	type importCase struct {
		Input  string `json:"input"`
		Format string `json:"format"`
	}
	importCases := []importCase{
		{"| Method | Path | Score |\n| :--- | :---: | ---: |\n| GET | /a\\|b | 99 |\n| POST | r1<br>r2 | 100 |", "auto"},
		{"Name,Role,Note\nAlice,Admin,\"hello, \"\"world\"\"\"\nBob,User,plain\n", "auto"},
		{"Host\tPort\tTLS\napp.local\t8080\ttrue\n", "auto"},
		{"A,B\n1,2", "csv"},
		{"   ", "auto"},
		{"just some random text", "auto"},
		{"| A | B |\n| invalid | sep |", "markdown"},
		{"A,B\n\"unclosed", "csv"},
		{"A,B\n\"q\"bad,2", "csv"},
		{"A,B", "unknown"},
	}

	var got struct {
		Limits        map[string]int       `json:"limits"`
		ExportFormats []mdtable.Option     `json:"exportFormats"`
		ImportFormats []mdtable.Option     `json:"importFormats"`
		Alignments    []mdtable.Option     `json:"alignments"`
		Presets       []mdtable.PresetInfo `json:"presets"`
		Exports       []jsResult[string]
		Imports       []jsResult[mdtable.ImportResult]
	}

	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"exportCases": exportCases,
		"importCases": importCases,
	}, &got)

	if got.Limits["maxRows"] != mdtable.MaxRows || got.Limits["maxCols"] != mdtable.MaxCols {
		t.Errorf("limits mismatch: %+v", got.Limits)
	}
	checkOptions(t, "exportFormats", got.ExportFormats, mdtable.ExportFormats())
	checkOptions(t, "importFormats", got.ImportFormats, mdtable.ImportFormats())
	checkOptions(t, "alignments", got.Alignments, mdtable.Alignments())

	wantPresets, _ := json.Marshal(mdtable.Presets())
	gotPresets, _ := json.Marshal(got.Presets)
	if !bytes.Equal(wantPresets, gotPresets) {
		t.Errorf("presets differ:\n  JS: %s\n  Go: %s", gotPresets, wantPresets)
	}

	for i, tc := range exportCases {
		want, wantErr := mdtable.Export(tc.Table, tc.Format)
		res := got.Exports[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("export[%d]: Go err=%v JS err=%v", i, wantErr, res.Error)
			continue
		}
		if wantErr == nil && *res.Value != want {
			t.Errorf("export[%d] differs:\n  JS: %q\n  Go: %q", i, *res.Value, want)
		}
	}

	for i, tc := range importCases {
		want, wantErr := mdtable.Import(tc.Input, tc.Format)
		res := got.Imports[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("import[%d] (%q): Go err=%v JS err=%v", i, tc.Input, wantErr, res.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(res.Value)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("import[%d] differs:\n  JS: %s\n  Go: %s", i, gotJSON, wantJSON)
		}
	}
}

func checkOptions(t *testing.T, name string, got, want []mdtable.Option) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: JS has %d options, Go has %d", name, len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d]: JS=%+v Go=%+v", name, i, got[i], want[i])
		}
	}
}
