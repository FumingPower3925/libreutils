package chmodcalculator

import (
	"bytes"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/chmodtool"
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
	for _, match := range regexp.MustCompile("\\$\\(['`#]+([a-z${}-]+)['`)]").FindAllSubmatch(Tool.Script, -1) {
		id := string(match[1])
		if strings.Contains(id, "$") {
			continue // the grid, checked below
		}
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", id)
		}
	}
	for _, c := range classes {
		for _, p := range permissions {
			if id := "cm-" + c.key + "-" + p.key; !strings.Contains(html, `id="`+id+`"`) {
				t.Errorf("the page lacks the checkbox #%s", id)
			}
		}
	}
	for _, want := range []string{"cm-setuid", "cm-setgid", "cm-sticky", "cm-octal", "cm-symbolic", "cm-type", "cm-path", "cm-recursive", "cm-commands", "cm-describe", "cm-warnings", `data-copy-target="cm-octal"`, "Nothing is sent"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "parseInt("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, p := range chmodtool.Presets {
		if !strings.Contains(html, `data-preset="`+p.Key+`"`) {
			t.Errorf("the preset %q is not on the page", p.Key)
		}
	}
}

type result[T any] struct {
	Value T      `json:"value"`
	Error string `json:"error"`
}

type jsSymbolic struct {
	Mode int    `json:"mode"`
	Kind string `json:"kind"`
}

type jsClass struct {
	Class string `json:"class"`
	Text  string `json:"text"`
}

type jsWarning struct {
	Code    string `json:"code"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type jsMode struct {
	Octal     string      `json:"octal"`
	Octal4    string      `json:"octal4"`
	Umask     string      `json:"umask"`
	Symbolic  string      `json:"symbolic"`
	Directory string      `json:"directory"`
	Describe  []jsClass   `json:"describe"`
	Specials  []string    `json:"specials"`
	Warnings  []jsWarning `json:"warnings"`
	Clauses   string      `json:"clauses"`
}

type jsCommand struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestScriptMatchesEngine(t *testing.T) {
	type commandCase struct {
		Mode      uint16 `json:"mode"`
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	var request struct {
		Octals    []string      `json:"octals"`
		Symbolics []string      `json:"symbolics"`
		Modes     []uint16      `json:"modes"`
		Commands  []commandCase `json:"commands"`
		Quotes    []string      `json:"quotes"`
	}
	request.Octals = []string{"", " ", "0", "7", "644", "0755", "4755", "7777", "77777", "899", "759", "7a5", "rwx", "-1", "0o755", " 755 ", "12345", "8", "é", "\t644\n"}
	request.Symbolics = []string{"", "rwx", "rwxr-xr-x", "drwxr-xr-x", "-rw-r--r--", "lrwxrwxrwx", "rwsr-xr-x", "rwSr--r--", "rwxr-sr-x", "rwxr-Sr-x", "rwxrwxrwt", "rwxrwxrwT",
		"rwsrwsrwt", "zwxr-xr-x", "rzxr-xr-x", "rw9r-xr-x", "rwxrwxrwS", "rwxr-xr-s", "-rwxr-xr-q", "rwxr-xr-xx", "rwxr-xr-xrwx", "wrxr-xr-x", "drwxr-xr-X", "---------", "  rwxr-xr-x  ",
		"crw-rw-rw-", "brw-rw----", "prw-------", "srwxrwxrwx", "xrwxr-xr-x", "éwxr-xr-x"}
	for mode := uint16(0); mode <= chmodtool.All; mode += 7 {
		request.Modes = append(request.Modes, mode)
	}
	request.Modes = append(request.Modes, 0o777, 0o1777, 0o4755, 0o2775, 0o7777, 0o644, 0o755, 0o600, 0o700, 0o666, 0o4777, 0o1776)
	for _, mode := range []uint16{0o755, 0o644, 0o4755, 0o1777, 0o0, 0o2000, 0o750} {
		for _, path := range []string{"", "file", "deploy.sh", "/var/www/html", "my file", "it's", "-rf", "$(x)", "a;b", "é.txt", "a b'c\"d", "~/x", "./a-b_c+d=e,f:g@h%i"} {
			for _, recursive := range []bool{false, true} {
				request.Commands = append(request.Commands, commandCase{mode, path, recursive})
			}
		}
	}
	request.Quotes = []string{"", "a", "a b", "-", "--", "x\ny", "x\ty"}

	var got struct {
		Octals    []result[int]        `json:"octals"`
		Symbolics []result[jsSymbolic] `json:"symbolics"`
		Modes     []jsMode             `json:"modes"`
		Commands  [][]jsCommand        `json:"commands"`
		Quotes    []string             `json:"quotes"`
		Presets   []struct {
			Key         string `json:"key"`
			Octal       string `json:"octal"`
			Kind        string `json:"kind"`
			Description string `json:"description"`
		} `json:"presets"`
	}
	jstest.Run(t, "testdata/parity.mjs", request, &got)

	for i, text := range request.Octals {
		mode, err := chmodtool.ParseOctal(text)
		if want := (result[int]{int(mode), errText(err)}); got.Octals[i] != want {
			t.Errorf("ParseOctal(%q): script says %+v, engine says %+v", text, got.Octals[i], want)
		}
	}
	for i, text := range request.Symbolics {
		mode, kind, err := chmodtool.ParseSymbolic(text)
		want := result[jsSymbolic]{Error: errText(err)}
		if err == nil {
			want.Value = jsSymbolic{int(mode), kind}
		}
		if got.Symbolics[i] != want {
			t.Errorf("ParseSymbolic(%q): script says %+v, engine says %+v", text, got.Symbolics[i], want)
		}
	}
	for i, mode := range request.Modes {
		want := jsMode{
			Octal: chmodtool.Octal(mode), Octal4: chmodtool.Octal4(mode), Umask: chmodtool.Umask(mode),
			Symbolic: chmodtool.Symbolic(mode, ""), Directory: chmodtool.Symbolic(mode, "d"), Clauses: chmodtool.SymbolicClauses(mode),
			Specials: append([]string{}, chmodtool.Specials(mode)...), Warnings: []jsWarning{},
		}
		for _, c := range chmodtool.Describe(mode) {
			want.Describe = append(want.Describe, jsClass{c.Class, c.Text})
		}
		for _, w := range chmodtool.Warnings(mode) {
			want.Warnings = append(want.Warnings, jsWarning{w.Code, w.Level, w.Message})
		}
		if !reflect.DeepEqual(got.Modes[i], want) {
			t.Errorf("mode %o: script says %+v, engine says %+v", mode, got.Modes[i], want)
		}
	}
	for i, c := range request.Commands {
		var want []jsCommand
		for _, command := range chmodtool.Commands(c.Mode, c.Path, c.Recursive) {
			want = append(want, jsCommand{command.Label, command.Text})
		}
		if !reflect.DeepEqual(got.Commands[i], want) {
			t.Errorf("Commands(%o, %q, %v): script says %+v, engine says %+v", c.Mode, c.Path, c.Recursive, got.Commands[i], want)
		}
	}
	for i, path := range request.Quotes {
		if want := chmodtool.ShellQuote(path); got.Quotes[i] != want {
			t.Errorf("ShellQuote(%q): script says %q, engine says %q", path, got.Quotes[i], want)
		}
	}
	if len(got.Presets) != len(chmodtool.Presets) {
		t.Fatalf("the script has %d presets, the engine %d", len(got.Presets), len(chmodtool.Presets))
	}
	for i, p := range chmodtool.Presets {
		j := got.Presets[i]
		if j.Key != p.Key || j.Octal != p.Octal || j.Kind != p.Kind || j.Description != p.Description {
			t.Errorf("preset %d: script says %+v, engine says %+v", i, j, p)
		}
	}
}
