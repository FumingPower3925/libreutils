package codefmt

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHTMLPreservesPreScriptStyle(t *testing.T) {
	in := `<div><!-- strip --><pre>  keep   exact
    spaces  </pre><style>.a { width: calc(100% - 16px); }</style><script>const r = /a\/b/g; const s = ` + "`x ${1 + 2}`" + `;</script></div>`

	minRes, err := Process(in, Options{Language: "html", Mode: "minify", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(minRes.Output, "<!--") {
		t.Errorf("HTML comment was not stripped: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "<pre>  keep   exact\n    spaces  </pre>") {
		t.Errorf("<pre> content was mangled: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "calc(100% - 16px)") {
		t.Errorf("CSS calc() inside <style> was mangled: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "/a\\/b/g") || !strings.Contains(minRes.Output, "`x ${1 + 2}`") {
		t.Errorf("JS regex/template inside <script> was mangled: %s", minRes.Output)
	}
	if minRes.SavedPercent <= 0 {
		t.Errorf("expected positive saved percent, got %v", minRes.SavedPercent)
	}

	prettyRes, err := Process(in, Options{Language: "html", Mode: "beautify", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prettyRes.Output, "<pre>  keep   exact\n    spaces  </pre>") {
		t.Errorf("<pre> content was mangled in beautify:\n%s", prettyRes.Output)
	}
}

func TestCSSCalcAndURLPreservation(t *testing.T) {
	in := `/* header */
.box {
  width: calc(100% - 2rem);
  height: clamp(1rem, 2vw + 1rem, 4rem);
  background: url(https://example.invalid/a.svg);
  content: "keep /* not comment */";
}`
	minRes, err := Process(in, Options{Language: "css", Mode: "minify", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(minRes.Output, "/* header */") {
		t.Errorf("CSS comment not stripped: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "calc(100% - 2rem)") {
		t.Errorf("calc() operator spacing mangled: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "2vw + 1rem") {
		t.Errorf("clamp() operator spacing mangled: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, `content:"keep /* not comment */"`) {
		t.Errorf("CSS string mangled: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "url(https://example.invalid/a.svg)") {
		t.Errorf("CSS url() mangled: %s", minRes.Output)
	}
}

func TestJSLexerStringsTemplatesRegexAndDivision(t *testing.T) {
	in := `// comment
function test(a, b) {
  const ratio = a / b;
  const re = /https?:\/\/[a-z/]+/gi;
  const tmpl = ` + "`hello ${a + \"//not comment\"} world`" + `;
  const str = '/* also not comment */';
  return { ratio, re, tmpl, str };
}`
	minRes, err := Process(in, Options{Language: "js", Mode: "minify", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(minRes.Output, "// comment") {
		t.Errorf("line comment was not stripped: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, `/https?:\/\/[a-z/]+/gi`) {
		t.Errorf("regex literal corrupted: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "`hello ${a + \"//not comment\"} world`") {
		t.Errorf("template literal corrupted: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, `'/* also not comment */'`) {
		t.Errorf("string literal corrupted: %s", minRes.Output)
	}
	if !strings.Contains(minRes.Output, "a/b") {
		t.Errorf("division corrupted: %s", minRes.Output)
	}

	prettyRes, err := Process(minRes.Output, Options{Language: "js", Mode: "beautify", Indent: "4"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prettyRes.Output, "    const ratio = a / b;") {
		t.Errorf("JS beautify wrong:\n%s", prettyRes.Output)
	}
}

func TestErrorDiagnostics(t *testing.T) {
	cases := []struct {
		name    string
		lang    string
		code    string
		wantSub string
	}{
		{"unclosed html comment", "html", "<div><!-- oops", "unclosed HTML comment"},
		{"unclosed html tag", "html", "<div><p>hi</div>", "mismatched closing tag"},
		{"unclosed html attr", "html", `<div class="foo>`, "unclosed HTML attribute quote"},
		{"unclosed css string", "css", `.a { content: "oops; }`, "unclosed CSS string"},
		{"unclosed css comment", "css", `.a { /* oops }`, "unclosed CSS comment"},
		{"unclosed css block", "css", `.a { color: red;`, "unclosed '{'"},
		{"unclosed js string", "js", `const x = "oops;`, "unclosed JavaScript string"},
		{"unclosed js template", "js", "const x = `oops", "unclosed template literal"},
		{"unclosed js regex", "js", `const r = /abc`, "unclosed regular expression"},
		{"unclosed js block", "js", `function f() { return 1;`, "unclosed '{'"},
	}
	for _, tc := range cases {
		_, err := Process(tc.code, Options{Language: tc.lang, Mode: "beautify"})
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
			t.Errorf("%s: error %q missing %q", tc.name, syn.Detail, tc.wantSub)
		}
	}
}

func TestSamplesValid(t *testing.T) {
	for _, s := range Samples() {
		for _, mode := range []string{"beautify", "minify"} {
			res, err := Process(s.Code, Options{Language: s.Language, Mode: mode, Indent: "2"})
			if err != nil {
				t.Errorf("%s (%s): %v", s.Language, mode, err)
			}
			if res.Output == "" {
				t.Errorf("%s (%s): empty output", s.Language, mode)
			}
		}
	}
}

func FuzzProcess(f *testing.F) {
	for _, s := range Samples() {
		f.Add(s.Code)
	}
	f.Fuzz(func(t *testing.T, code string) {
		for _, lang := range []string{"html", "css", "js"} {
			for _, mode := range []string{"beautify", "minify"} {
				_, _ = Process(code, Options{Language: lang, Mode: mode})
			}
		}
	})
}

func TestDeepTemplatesFailCleanly(t *testing.T) {
	for _, repeat := range []int{100, 20_000} {
		_, err := Process(strings.Repeat("`${", repeat), Options{Language: "js", Mode: "minify", Indent: "2"})
		var syn *SyntaxError
		if !errors.As(err, &syn) || !strings.Contains(syn.Detail, "nested deeper than") {
			t.Errorf("%d nested templates: err = %v, want a nesting depth error", repeat, err)
		}
	}
	ok := strings.Repeat("`${", MaxTemplateDepth) + "1" + strings.Repeat("}`", MaxTemplateDepth)
	if _, err := Process(ok, Options{Language: "js", Mode: "minify", Indent: "2"}); err != nil {
		t.Errorf("%d nested templates are allowed: %v", MaxTemplateDepth, err)
	}
}

func TestSelectorHeavyCSSIsFast(t *testing.T) {
	css := strings.Repeat("a:hover, b:focus, c::before, d :not(.x, .y) { color: red }\n", 5_000)
	for _, mode := range []string{"beautify", "minify"} {
		start := time.Now()
		if _, err := Process(css, Options{Language: "css", Mode: mode, Indent: "2"}); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("%s of 5,000 selector rules took %v", mode, d)
		}
	}
}

func TestCSSBlockStartsMatchesALookAhead(t *testing.T) {
	// The table must agree with scanning ahead from every position.
	scan := func(tokens []cssToken, idx int) bool {
		paren := 0
		for k := idx; k < len(tokens); k++ {
			if tokens[k].kind != cssPunct {
				continue
			}
			switch tokens[k].raw {
			case "(":
				paren++
			case ")":
				if paren > 0 {
					paren--
				}
			case "{":
				if paren == 0 {
					return true
				}
			case ";", "}":
				if paren == 0 {
					return false
				}
			}
		}
		return false
	}
	for _, src := range []string{
		"a:hover{b:c}", "x:y;z{}", "a(b{c}d);e{f}", "((a{b}", "a)b{c}", "p:not(.a, .b){x:y}", "a(b;c)d;e", ")){;}",
	} {
		tokens, err := lexCSS(src)
		if err != nil {
			continue
		}
		table := newCSSBlockStarts(tokens)
		for i := 0; i <= len(tokens); i++ {
			if got, want := table.at(i), scan(tokens, i); got != want {
				t.Errorf("%q at %d = %v, want %v", src, i, got, want)
			}
		}
	}
}
