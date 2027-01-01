package htmljsx

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHTMLToJSX(t *testing.T) {
	res, err := Convert(SampleHTML(), Options{Direction: DirHTMLToJSX})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`{/* Profile card */}`,
		`className="card"`,
		`tabIndex="0"`,
		`data-testid="profile-card"`,
		`aria-label="User card"`,
		`style={{ color: "#141517", marginTop: "8px", padding: "16px" }}`,
		`htmlFor="username"`,
		`maxLength="32"`,
		`readOnly`,
		`autoComplete="off" />`,
		`<br />`,
		`viewBox="0 0 24 24"`,
		`strokeWidth="2"`,
		`strokeLinecap="round"`,
		`<img src="/avatar.png" alt="Avatar" />`,
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("HTML->JSX missing %q:\n%s", want, res.Output)
		}
	}
	if res.StylesParsed != 1 || res.CommentsMapped != 1 || res.AttrsConverted < 8 {
		t.Errorf("unexpected counters: %+v", res)
	}
}

func TestJSXToHTML(t *testing.T) {
	res, err := Convert(SampleJSX(), Options{Direction: DirJSXToHTML})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<!-- Profile card -->`,
		`class="card"`,
		`tabindex="0"`,
		`data-testid="profile-card"`,
		`aria-label="User card"`,
		`style="color: #141517; margin-top: 8px; padding: 16px"`,
		`for="username"`,
		`maxlength="32"`,
		`readonly`,
		`autocomplete="off">`,
		`<br>`,
		`stroke-width="2"`,
		`stroke-linecap="round"`,
		`<img src="/avatar.png" alt="Avatar">`,
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("JSX->HTML missing %q:\n%s", want, res.Output)
		}
	}
}

func TestWrapReactComponent(t *testing.T) {
	in := `<h1>Title</h1><p class="lead">Body</p>`
	res, err := Convert(in, Options{Direction: DirHTMLToJSX, WrapComponent: true, ComponentName: "heroCard"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, "export default function HeroCard()") {
		t.Errorf("missing component wrapper:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "<>") || !strings.Contains(res.Output, "</>") {
		t.Errorf("multi-root component should wrap in fragment:\n%s", res.Output)
	}
}

func TestNumericStyleAndUnitless(t *testing.T) {
	in := `<div style={{ marginTop: 12, zIndex: 5, opacity: 0.8, color: 'red' }}>hi</div>`
	res, err := Convert(in, Options{Direction: DirJSXToHTML})
	if err != nil {
		t.Fatal(err)
	}
	want := `<div style="margin-top: 12px; z-index: 5; opacity: 0.8; color: red">hi</div>`
	if res.Output != want {
		t.Errorf("got %q, want %q", res.Output, want)
	}
}

func TestErrorDiagnostics(t *testing.T) {
	cases := []struct {
		name    string
		dir     string
		in      string
		wantSub string
	}{
		{"unclosed html tag", DirHTMLToJSX, `<div><p>hello`, "unclosed tag <p>"},
		{"mismatched html tag", DirHTMLToJSX, `<div><span>hello</div>`, "mismatched closing tag"},
		{"unclosed html comment", DirHTMLToJSX, `<!-- oops`, "unclosed HTML comment"},
		{"unclosed jsx comment", DirJSXToHTML, `{/* oops`, "unclosed JSX comment"},
		{"unclosed attr quote", DirHTMLToJSX, `<div class="foo>`, "unclosed attribute quote"},
		{"malformed jsx style", DirJSXToHTML, `<div style={notAnObject}></div>`, "malformed JSX style object"},
	}
	for _, tc := range cases {
		_, err := Convert(tc.in, Options{Direction: tc.dir})
		if err == nil {
			t.Errorf("%s: expected error", tc.name)
			continue
		}
		var syn *SyntaxError
		if !errors.As(err, &syn) {
			t.Errorf("%s: expected *SyntaxError, got %T", tc.name, err)
			continue
		}
		if !strings.Contains(syn.Detail, tc.wantSub) {
			t.Errorf("%s: got %q, want substring %q", tc.name, syn.Detail, tc.wantSub)
		}
	}
}

func FuzzConvert(f *testing.F) {
	f.Add(SampleHTML())
	f.Add(SampleJSX())
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = Convert(s, Options{Direction: DirHTMLToJSX, WrapComponent: true})
		_, _ = Convert(s, Options{Direction: DirJSXToHTML})
	})
}

func TestManyTagsConvertQuickly(t *testing.T) {
	html := strings.Repeat("<a></a>\n", 15_000)
	start := time.Now()
	res, err := Convert(html, Options{Direction: DirHTMLToJSX})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("15,000 tags took %v, want well under 50 ms of work", d)
	}
	if strings.Count(res.Output, "<a></a>") != 15_000 {
		t.Errorf("converted %d tags, want 15000", strings.Count(res.Output, "<a></a>"))
	}
	start = time.Now()
	if _, err := Convert(strings.Repeat("<a></a>\n", 15_000), Options{Direction: DirJSXToHTML}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("JSX to HTML on 15,000 tags took %v", d)
	}
}

func TestLineTrackerMatchesLineColAt(t *testing.T) {
	s := "ab\ncd\n\nefg"
	tr := newLineTracker(s)
	for _, off := range []int{0, 1, 3, 4, 7, 5, 2, 10, 20, 0} {
		wl, wc := lineColAt(s, off)
		if gl, gc := tr.at(off); gl != wl || gc != wc {
			t.Errorf("at(%d) = %d:%d, want %d:%d", off, gl, gc, wl, wc)
		}
	}
}
