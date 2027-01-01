package cronparser

import (
	"bytes"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/crontool"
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
	for _, match := range regexp.MustCompile("\\$\\(['`]#([a-z-]+)['`]\\)").FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, f := range fields {
		for _, id := range []string{"cr-f-" + f.key, "cr-m-" + f.key} {
			if !strings.Contains(html, `id="`+id+`"`) {
				t.Errorf("the page lacks #%s", id)
			}
		}
	}
	for _, want := range []string{"cr-expr", "cr-verdict", "cr-description", "cr-zone", "cr-from", "cr-runs-body", "cr-crontab", "cr-cron-body", "cr-cron-summary", `data-copy-target="cr-expr"`, "Nothing is sent", "Expression", "Crontab file"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "parseInt(", "parseFloat("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, p := range crontool.Presets {
		if !strings.Contains(html, `data-preset="`+p.Key+`"`) {
			t.Errorf("the preset %q is not on the page", p.Key)
		}
	}
}

type jsField struct {
	Name   string `json:"name"`
	Raw    string `json:"raw"`
	Values []int  `json:"values"`
	Star   bool   `json:"star"`
	Any    bool   `json:"any"`
	Step   int    `json:"step"`
	Label  string `json:"label"`
}

type jsParsed struct {
	Input       string    `json:"input"`
	Macro       string    `json:"macro"`
	Expression  string    `json:"expression"`
	Description string    `json:"description"`
	Fields      []jsField `json:"fields"`
}

type result[T any] struct {
	Value T      `json:"value"`
	Error string `json:"error"`
	Index *int   `json:"index"`
}

type jsLine struct {
	Number      int    `json:"number"`
	Kind        string `json:"kind"`
	Expression  string `json:"expression"`
	Command     string `json:"command"`
	Description string `json:"description"`
	Error       string `json:"error"`
	Index       int    `json:"index"`
	Text        string `json:"text"`
}

type jsPreset struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Expression string `json:"expression"`
}

var parseCases = []string{
	"", "  ", "* * * * *", "*/5 * * * *", "*/1 * * * *", "0 * * * *", "30 * * * *", "0,15,30,45 * * * *", "0-5 * * * *", "0 0 * * *", "30 9 * * *", "30 9,13,17 * * *", "0 */2 * * *",
	"15 */6 * * *", "15 1,2,3,4,5,6,7 * * *", "*/15 9-17 * * *", "* 9 * * *", "0,30 9-17 * * *", "*/10 */4 * * *", "*/10 0,5,20 * * *", "0 9 * * 1-5", "0 9 * * MON-FRI", "0 0 * * 0", "0 0 * * 7",
	"0 0 * * 6,0", "0 0 * * 5-7", "0 0 * * 1,3,5", "0 0 1 * *", "0 0 1,15 * *", "0 0 */5 * *", "0 0 13 * 5", "0 0 */2 * 1", "0 0 1 1 *", "0 0 * 1-3 *", "0 0 1 */3 *", "0 12 * JUN,dec *",
	"@daily", "@midnight", "@hourly", "@weekly", "@monthly", "@yearly", "@annually", "@DAILY", "  0   9 *  * 1-5  ", "5/15 * * * *", "10-40/10 * * * *", "1-7 0 * * *", "* * * * 0-7", "0 0 * * sun", "0 0 * * Sat-Sun",
	"* * * *", "* * * * * *", "* * * * * * *", "@reboot", "@sometimes", "@daily * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * 32 * *", "* * * 13 *", "* * * 0 *", "* * * * 8", "*/0 * * * *", "* 1-5/0 * * *",
	"*/ * * * *", "*/x * * * *", "*/-1 * * * *", "*/9999999 * * * *", "* * * * FUNDAY", "* * * * MONDAY", "* * * FOO *", "abc * * * *", "* -1 * * *", "* x * * *", "1.5 * * * *", "30-10 * * * *", "* * * * 7-1",
	"5- * * * *", "-5 * * * *", "1-2-3 * * * *", "1,,2 * * * *", "1, * * * *", "0-60 * * * *", "0 0 ? * *", "0 0 L * *", "0 0 15W * *", "0 0 * * 5#2", "0 0 * * 5L", "0 0 * * 99999999", "0 0 LW * *", "0 0 * * 1,2,3,4,5,6,0",
	"*/90 * * * *", "* */25 * * *", "1-59/2 * * * *", "0 0 31 2 *", "0 0 * * 1/2", "0 23-1 * * *", "0 0 1-31 * *", "* * * 1-12 *", "0 0-23 * * *", "0 0 * * 0-6",
}

func TestScriptMatchesEngine(t *testing.T) {
	type nextCase struct {
		Expression string `json:"expression"`
		From       int64  `json:"from"`
		Count      int    `json:"count"`
		Zone       string `json:"zone"`
	}
	var request struct {
		Parses   []string   `json:"parses"`
		Nexts    []nextCase `json:"nexts"`
		Crontabs []string   `json:"crontabs"`
	}
	request.Parses = parseCases
	starts := []time.Time{
		time.Date(2027, 1, 1, 10, 7, 30, 0, time.UTC), time.Date(2027, 2, 28, 23, 59, 0, 0, time.UTC), time.Date(2027, 12, 31, 23, 59, 59, 0, time.UTC),
		time.Date(2027, 3, 13, 12, 0, 0, 0, time.UTC), time.Date(2028, 2, 28, 0, 0, 0, 0, time.UTC), time.Date(1999, 12, 31, 23, 59, 0, 0, time.UTC),
	}
	for _, expr := range append(append([]string{}, parseCases...), "0 0 29 2 *", "0 0 31 * *", "59 23 31 12 *", "0 0 13 * 5", "0 0 */13 * 5", "30 2 * * *", "30 2 14 3 *", "0 0 1 1 *", "*/7 */5 */3 */2 *") {
		for _, from := range starts {
			request.Nexts = append(request.Nexts, nextCase{expr, from.UnixMilli(), 10, "utc"})
		}
		request.Nexts = append(request.Nexts, nextCase{expr, starts[0].UnixMilli(), 0, "utc"})
	}
	request.Crontabs = []string{
		"", "\n\n", "# m h dom mon dow command\r\n\nSHELL=/bin/bash\nMAILTO = root\n*/5 * * * * /usr/bin/check --now   \n0 3 * * 1 backup.sh  > /dev/null 2>&1\n@daily   cleanup\n60 * * * * oops\n* * * * *\n@reboot start\n1 2 3\n0 0 * * FOO x\n# end",
		"  */5   *  * * *   echo a=b  ", "1A=2\n_X=1\n=2\n a b=c", "@daily", "@hourly   run it", "0 0 * * *\techo tab", "* * * * * \n", "0 0 1 1 * /bin/yearly\n@weekly /bin/weekly\n@monthly /bin/monthly",
		"\t# indented comment\n   \n  PATH=/usr/bin:/bin", "5 4 * * sun echo \"quoted $HOME\" # trailing comment",
	}

	var got struct {
		Parses   []result[jsParsed] `json:"parses"`
		Nexts    []result[[]int64]  `json:"nexts"`
		Crontabs [][]jsLine         `json:"crontabs"`
		Presets  []jsPreset         `json:"presets"`
		Macros   [][2]string        `json:"macros"`
	}
	jstest.Run(t, "testdata/parity.mjs", request, &got)
	checkParses(t, request.Parses, got.Parses)
	checkNexts(t, request.Nexts, got.Nexts, time.UTC, func(c nextCase) (string, int64, int) { return c.Expression, c.From, c.Count })
	checkCrontabs(t, request.Crontabs, got.Crontabs)

	if len(got.Presets) != len(crontool.Presets) {
		t.Fatalf("the script has %d presets, the engine %d", len(got.Presets), len(crontool.Presets))
	}
	for i, p := range crontool.Presets {
		if got.Presets[i] != (jsPreset{p.Key, p.Label, p.Expression}) {
			t.Errorf("preset %d: script says %+v, engine says %+v", i, got.Presets[i], p)
		}
	}
	for i, name := range crontool.Macros {
		expanded, _ := crontool.Expand(name)
		if got.Macros[i] != [2]string{name, expanded} {
			t.Errorf("macro %s: script says %v, engine says %q", name, got.Macros[i], expanded)
		}
	}
}

func checkParses(t *testing.T, cases []string, got []result[jsParsed]) {
	t.Helper()
	for i, text := range cases {
		s, err := crontool.Parse(text)
		want := result[jsParsed]{}
		if err != nil {
			want.Error = err.Error()
			if pe, ok := errors.AsType[*crontool.ParseError](err); ok {
				index := pe.Index
				want.Index = &index
			}
		} else {
			want.Value = jsParsed{Input: s.Input, Macro: s.Macro, Expression: s.Expression, Description: s.Describe()}
			for _, f := range s.Fields {
				want.Value.Fields = append(want.Value.Fields, jsField{f.Name, f.Raw, f.Values, f.Star, f.Any, f.Step, f.Label})
			}
		}
		if !reflect.DeepEqual(got[i], want) {
			t.Errorf("Parse(%q): script says %+v, engine says %+v", text, got[i], want)
		}
	}
}

func checkNexts[C any](t *testing.T, cases []C, got []result[[]int64], loc *time.Location, unpack func(C) (string, int64, int)) {
	t.Helper()
	for i, c := range cases {
		expr, from, count := unpack(c)
		s, err := crontool.Parse(expr)
		if err != nil {
			if got[i].Error == "" {
				t.Errorf("Next(%q): the script read an expression the engine refuses", expr)
			}
			continue
		}
		var want []int64
		for _, at := range s.Next(time.UnixMilli(from), count, loc) {
			want = append(want, at.UnixMilli())
		}
		if !reflect.DeepEqual(got[i].Value, want) && (len(got[i].Value) != 0 || len(want) != 0) {
			t.Errorf("Next(%q, %s, %s): script says %v, engine says %v", expr, time.UnixMilli(from).UTC().Format(time.RFC3339), loc, got[i].Value, want)
		}
	}
}

func checkCrontabs(t *testing.T, cases []string, got [][]jsLine) {
	t.Helper()
	for i, text := range cases {
		lines := crontool.ParseCrontab(text)
		if len(lines) != len(got[i]) {
			t.Errorf("crontab %d: script reads %d lines, engine %d", i, len(got[i]), len(lines))
			continue
		}
		for j, l := range lines {
			want := jsLine{l.Number, l.Kind, l.Expression, l.Command, l.Description, l.Error, l.Index, l.Text}
			if got[i][j] != want {
				t.Errorf("crontab %d line %d: script says %+v, engine says %+v", i, l.Number, got[i][j], want)
			}
		}
	}
}

// The same times in the time zone of the browser, which Node.js takes from TZ.
func TestScriptMatchesEngineInLocalTime(t *testing.T) {
	for _, zone := range []string{"America/New_York", "Europe/Madrid", "Asia/Kolkata", "Australia/Sydney", "UTC"} {
		t.Run(zone, func(t *testing.T) {
			t.Setenv("TZ", zone)
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatal(err)
			}
			type nextCase struct {
				Expression string `json:"expression"`
				From       int64  `json:"from"`
				Count      int    `json:"count"`
				Zone       string `json:"zone"`
			}
			request := struct {
				Parses   []string   `json:"parses"`
				Nexts    []nextCase `json:"nexts"`
				Crontabs []string   `json:"crontabs"`
			}{Parses: []string{}, Crontabs: []string{}}
			exprs := []string{"30 2 * * *", "0 9 * * *", "0 9 * * 1-5", "15 3 * * *", "0 0 1 * *", "@daily", "0 12 29 2 *", "30 0 * * 0", "45 23 * * *"}
			for _, from := range []time.Time{time.Date(2027, 3, 12, 12, 0, 0, 0, time.UTC), time.Date(2027, 3, 27, 0, 0, 0, 0, time.UTC), time.Date(2027, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 11, 5, 0, 0, 0, 0, time.UTC)} {
				for _, expr := range exprs {
					request.Nexts = append(request.Nexts, nextCase{expr, from.UnixMilli(), 10, "local"})
				}
			}
			var got struct {
				Parses   []result[jsParsed] `json:"parses"`
				Nexts    []result[[]int64]  `json:"nexts"`
				Crontabs [][]jsLine         `json:"crontabs"`
			}
			jstest.Run(t, "testdata/parity.mjs", request, &got)
			checkNexts(t, request.Nexts, got.Nexts, loc, func(c nextCase) (string, int64, int) { return c.Expression, c.From, c.Count })
		})
	}
}
