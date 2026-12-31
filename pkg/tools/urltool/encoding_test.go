package urltool

import (
	"encoding/json"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestEncoders(t *testing.T) {
	const text = "a b&c=d/e?f#g+h~i!j*k'l(m)n;o:p@q$r,s é€😀%\"<>\\^`{|}[]"
	for _, c := range []struct {
		name string
		fn   func(string) string
		want string
	}{
		{"component", EncodeURIComponent, "a%20b%26c%3Dd%2Fe%3Ff%23g%2Bh~i!j*k'l(m)n%3Bo%3Ap%40q%24r%2Cs%20%C3%A9%E2%82%AC%F0%9F%98%80%25%22%3C%3E%5C%5E%60%7B%7C%7D%5B%5D"},
		{"uri", EncodeURI, "a%20b&c=d/e?f#g+h~i!j*k'l(m)n;o:p@q$r,s%20%C3%A9%E2%82%AC%F0%9F%98%80%25%22%3C%3E%5C%5E%60%7B%7C%7D%5B%5D"},
		{"form", EncodeForm, "a+b%26c%3Dd%2Fe%3Ff%23g%2Bh%7Ei%21j*k%27l%28m%29n%3Bo%3Ap%40q%24r%2Cs+%C3%A9%E2%82%AC%F0%9F%98%80%25%22%3C%3E%5C%5E%60%7B%7C%7D%5B%5D"},
	} {
		if got := c.fn(text); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
	if EncodeURIComponent("") != "" || EncodeForm("") != "" || EncodeURI("") != "" {
		t.Error("the empty string is not encoded as itself")
	}
}

// net/url escapes the same bytes where the sets agree.
func TestEncodersAgainstNetURL(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		var b strings.Builder
		for range r.IntN(20) {
			b.WriteRune(rune(r.IntN(0x3000)))
		}
		s := b.String()
		// PathEscape keeps the sub-delimiters and ":@" that encodeURIComponent
		// escapes, so compare only through the characters both treat alike.
		strict := strings.NewReplacer("!", "%21", "'", "%27", "(", "%28", ")", "%29", "*", "%2A").Replace(EncodeURIComponent(s))
		if got := url.QueryEscape(s); strings.ReplaceAll(strict, "%20", "+") != got {
			t.Fatalf("EncodeURIComponent(%q) = %q, QueryEscape = %q", s, strict, got)
		}
		back, ok := Decode(EncodeURIComponent(s))
		if back != s || !ok {
			t.Fatalf("Decode(EncodeURIComponent(%q)) = %q, %v", s, back, ok)
		}
		back, ok = DecodeForm(EncodeForm(s))
		if back != s || !ok {
			t.Fatalf("DecodeForm(EncodeForm(%q)) = %q, %v", s, back, ok)
		}
		if want, err := url.QueryUnescape(EncodeForm(s)); err != nil || want != s {
			t.Fatalf("net/url cannot read EncodeForm(%q): %q, %v", s, want, err)
		}
	}
}

func TestDecode(t *testing.T) {
	cases := []struct {
		in, plain, form string
		clean           bool
	}{
		{"", "", "", true},
		{"abc", "abc", "abc", true},
		{"a%20b+c", "a b+c", "a b c", true},
		{"%E2%82%AC%f0%9f%98%80", "€😀", "€😀", true},
		{"%25%2541", "%%41", "%%41", true},
		{"%", "%", "%", false},
		{"100%", "100%", "100%", false},
		{"%4", "%4", "%4", false},
		{"%zz%41", "%zzA", "%zzA", false},
		{"%FF", "%FF", "%FF", false},
		{"a%C3b", "a%C3b", "a%C3b", false},
		{"%C3%A9%C3", "é%C3", "é%C3", false},
		{"%E2%82", "%E2%82", "%E2%82", false},
		{"%ED%A0%80", "%ED%A0%80", "%ED%A0%80", false},
		{"%C0%AF", "%C0%AF", "%C0%AF", false},
		{"%F4%90%80%80", "%F4%90%80%80", "%F4%90%80%80", false},
		{"é%20ü", "é ü", "é ü", true},
		{"%EF%BF%BD", "\uFFFD", "\uFFFD", true},
		{"%41%%42", "A%B", "A%B", false},
	}
	for _, c := range cases {
		if got, clean := Decode(c.in); got != c.plain || clean != c.clean {
			t.Errorf("Decode(%q) = %q, %v; want %q, %v", c.in, got, clean, c.plain, c.clean)
		}
		if got, clean := DecodeForm(c.in); got != c.form || clean != c.clean {
			t.Errorf("DecodeForm(%q) = %q, %v; want %q, %v", c.in, got, clean, c.form, c.clean)
		}
	}
}

func TestParseQuery(t *testing.T) {
	got := ParseQuery("a=1&b&c=&=v&a=2&&d=x%20y+z&e=%zz&f=a=b")
	want := []Param{
		{Key: "a", Value: "1", RawKey: "a", RawValue: "1", HasValue: true},
		{Key: "b", RawKey: "b"},
		{Key: "c", RawKey: "c", HasValue: true},
		{Value: "v", RawValue: "v", HasValue: true},
		{Key: "a", Value: "2", RawKey: "a", RawValue: "2", HasValue: true},
		{Key: "d", Value: "x y z", RawKey: "d", RawValue: "x%20y+z", HasValue: true},
		{Key: "e", Value: "%zz", RawKey: "e", RawValue: "%zz", HasValue: true},
		{Key: "f", Value: "a=b", RawKey: "f", RawValue: "a=b", HasValue: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ParseQuery:\n got %+v\nwant %+v", got, want)
	}
	if got := ParseQuery(""); got == nil || len(got) != 0 {
		t.Errorf("ParseQuery(\"\") = %#v", got)
	}
}

func TestBuildQuery(t *testing.T) {
	query := "a=1&b&c=&a=2&d=x%20y+z&e=%zz&f=%41&g=caf%C3%A9&h=%E9"
	params := ParseQuery(query)
	if got := BuildQuery(params, QueryOptions{}); got != query {
		t.Errorf("an untouched query changed: %q", got)
	}
	if got := BuildQuery(params, QueryOptions{PlusForSpace: true}); got != query {
		t.Errorf("an untouched query changed in plus mode: %q", got)
	}
	if got, want := BuildQuery(params, QueryOptions{Reencode: true}), "a=1&b&c=&a=2&d=x%20y%20z&e=%25zz&f=A&g=caf%C3%A9&h=%25E9"; got != want {
		t.Errorf("re-encoded:\n got %q\nwant %q", got, want)
	}
	if got, want := BuildQuery(params, QueryOptions{Reencode: true, PlusForSpace: true}), "a=1&b&c=&a=2&d=x+y+z&e=%25zz&f=A&g=caf%C3%A9&h=%25E9"; got != want {
		t.Errorf("re-encoded with plus:\n got %q\nwant %q", got, want)
	}

	// An edited parameter is written afresh, the others stay as they were.
	params[0].Value = "a b&c=d+e"
	params[4].Key = "dd"
	if got, want := BuildQuery(params, QueryOptions{}), "a=a%20b%26c%3Dd%2Be&b&c=&a=2&dd=x%20y+z&e=%zz&f=%41&g=caf%C3%A9&h=%E9"; got != want {
		t.Errorf("edited:\n got %q\nwant %q", got, want)
	}
	if got, want := BuildQuery(params[:1], QueryOptions{PlusForSpace: true}), "a=a+b%26c%3Dd%2Be"; got != want {
		t.Errorf("edited with plus: got %q, want %q", got, want)
	}

	// Parameters made by hand have no raw text.
	made := []Param{{Key: "q", Value: "é !*'()~", HasValue: true}, {Key: "flag"}, {}, {Key: "", Value: "v", HasValue: true}, {HasValue: true}}
	if got, want := BuildQuery(made, QueryOptions{}), "q=%C3%A9%20!*'()~&flag&=v&="; got != want {
		t.Errorf("made by hand: got %q, want %q", got, want)
	}
	if got := BuildQuery(nil, QueryOptions{}); got != "" {
		t.Errorf("no parameters: %q", got)
	}
}

// Writing and reading a query again gives the same parameters.
func TestQueryRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	alphabet := []rune("ab =&+%?#/é€😀\t\n\"'<>~!*()[]{}\\")
	for range 1000 {
		var params []Param
		for range r.IntN(6) {
			word := func() string {
				var b strings.Builder
				for range r.IntN(8) {
					b.WriteRune(alphabet[r.IntN(len(alphabet))])
				}
				return b.String()
			}
			p := Param{Key: word(), Value: word(), HasValue: r.IntN(3) > 0}
			if !p.HasValue {
				p.Value = ""
			}
			if p.Key == "" && p.Value == "" && !p.HasValue {
				continue
			}
			params = append(params, p)
		}
		for _, plus := range []bool{false, true} {
			text := BuildQuery(params, QueryOptions{PlusForSpace: plus})
			back := ParseQuery(text)
			if len(back) != len(params) {
				t.Fatalf("%q: %d parameters came back as %d", text, len(params), len(back))
			}
			for i, p := range back {
				if p.Key != params[i].Key || p.Value != params[i].Value || p.HasValue != params[i].HasValue {
					t.Fatalf("%q: parameter %d is %+v, want %+v", text, i, p, params[i])
				}
			}
			if again := BuildQuery(back, QueryOptions{PlusForSpace: plus}); again != text {
				t.Fatalf("%q is written as %q the second time", text, again)
			}
		}
	}
}

func TestSortParams(t *testing.T) {
	params := ParseQuery("b=1&a=2&B=3&a=1&é=4&e=5&😀=6&z&%EF%BF%BD=7")
	var keys, values []string
	for _, p := range SortParams(params) {
		keys, values = append(keys, p.Key), append(values, p.Value)
	}
	if want := []string{"B", "a", "a", "b", "e", "z", "é", "\uFFFD", "😀"}; !slices.Equal(keys, want) {
		t.Errorf("sorted keys %q, want %q", keys, want)
	}
	if want := []string{"3", "2", "1", "1", "5", "", "4", "7", "6"}; !slices.Equal(values, want) {
		t.Errorf("sorted values %q, want %q (equal names keep their order)", values, want)
	}
	if params[0].Key != "b" {
		t.Error("SortParams changed its argument")
	}
}

func TestParamsJSON(t *testing.T) {
	params := ParseQuery("tag=a&page=2&tag=b&flag&q=%22hi%22+%3Cthere%3E%26&tag&empty=&k%0A=%01\u2028")
	want := `{
  "tag": [
    "a",
    "b",
    null
  ],
  "page": "2",
  "flag": null,
  "q": "\"hi\" <there>&",
  "empty": "",
  "k\n": "\u0001` + "\u2028" + `"
}`
	if got := ParamsJSON(params); got != want {
		t.Errorf("ParamsJSON:\n%s\nwant:\n%s", got, want)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(ParamsJSON(params)), &decoded); err != nil {
		t.Errorf("ParamsJSON is not JSON: %v", err)
	}
	if got := ParamsJSON(nil); got != "{}" {
		t.Errorf("ParamsJSON(nil) = %q", got)
	}
	if got := ParamsJSON([]Param{{}}); got != "{}" {
		t.Errorf("ParamsJSON of an empty parameter = %q", got)
	}
}

func TestParseParamsJSON(t *testing.T) {
	got, err := ParseParamsJSON(` {"page": 2, "tag": ["a", "b", null, 1.5e3, true], "flag": null, "q": "x\u00e9\ud83d\ude00\n\"", "o": false, "e": [], "9": -0, "big": 12345678901234567890} `)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, p := range got {
		list = append(list, p.Key+"="+p.Value+map[bool]string{true: "", false: "!"}[p.HasValue])
	}
	want := []string{"page=2", "tag=a", "tag=b", "tag=!", "tag=1.5e3", "tag=true", "flag=!", "q=xé😀\n\"", "o=false", "9=-0", "big=12345678901234567890"}
	if !slices.Equal(list, want) {
		t.Errorf("got %q, want %q", list, want)
	}
	if got, err := ParseParamsJSON("{}"); err != nil || len(got) != 0 {
		t.Errorf("{} gave %v, %v", got, err)
	}
	if got, _ := ParseParamsJSON(`{"a":"\ud800","b":"\udc00x","c":"\ud800\u0041"}`); len(got) != 3 || got[0].Value != "\uFFFD" || got[1].Value != "\uFFFDx" || got[2].Value != "\uFFFDA" {
		t.Errorf("lone surrogates: %+v", got)
	}

	for in, want := range map[string]string{
		"":                  "there is no JSON to read",
		"  ":                "there is no JSON to read",
		"[]":                `expected a JSON object such as {"page": "2"}`,
		`"a"`:               `expected a JSON object such as {"page": "2"}`,
		"{":                 "the JSON ends too early",
		`{"a"`:              "the JSON ends too early",
		`{"a":`:             "the JSON ends too early",
		`{"a":1`:            "the JSON ends too early",
		`{"a":"x`:           "the JSON ends too early",
		`{"a":1,}`:          `the JSON has an unexpected "}"`,
		`{a:1}`:             `the JSON has an unexpected "a"`,
		`{"a" 1}`:           `the JSON has an unexpected "1"`,
		`{"a":1}x`:          `the JSON has an unexpected "x"`,
		`{"a":{"b":1}}`:     "a value must be text, a number, true, false, null or a list of those",
		`{"a":[[1]]}`:       "a value must be text, a number, true, false, null or a list of those",
		`{"a":[{}]}`:        "a value must be text, a number, true, false, null or a list of those",
		`{"a":01}`:          `the JSON has an unexpected "1"`,
		`{"a":1.}`:          `the JSON has an unexpected "}"`,
		`{"a":-}`:           `the JSON has an unexpected "}"`,
		`{"a":1e}`:          `the JSON has an unexpected "}"`,
		`{"a":tru}`:         `the JSON has an unexpected "t"`,
		`{"a":"\x"}`:        `the JSON has an unexpected "x"`,
		`{"a":"\u12g4"}`:    `the JSON has an unexpected "u"`,
		"{\"a\":\"\x01\"}":  "the JSON has an unexpected character U+0001",
		`{"a":"é` + "\n\"}": "the JSON has an unexpected character U+000A",
		`{"a":😀}`:           "the JSON has an unexpected character U+1F600",
		`{"a":[1 2]}`:       `the JSON has an unexpected "2"`,
		`{"a":"\""x}`:       `the JSON has an unexpected "x"`,
		`{\"}`:              `the JSON has an unexpected "\\"`,
	} {
		if _, err := ParseParamsJSON(in); err == nil || err.Error() != want {
			t.Errorf("ParseParamsJSON(%q) error = %v, want %q", in, err, want)
		}
	}
}

// What is written as JSON can be read back.
func TestParamsJSONRoundTrip(t *testing.T) {
	params := ParseQuery("a=1&b=%22%5C%0A&a=2&c&d=%E2%82%AC")
	back, err := ParseParamsJSON(ParamsJSON(params))
	if err != nil {
		t.Fatal(err)
	}
	// Names that repeat are grouped, so compare as lists per name.
	if got, want := BuildQuery(SortParams(back), QueryOptions{Reencode: true}), BuildQuery(SortParams(params), QueryOptions{Reencode: true}); got != want {
		t.Errorf("round trip: %q, want %q", got, want)
	}
}

func TestWarnings(t *testing.T) {
	codes := func(in string) []string {
		u, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		got := []string{}
		for _, w := range u.Warnings() {
			got = append(got, w.Code)
			if w.Message == "" {
				t.Errorf("%s has no message", w.Code)
			}
		}
		return got
	}
	for in, want := range map[string][]string{
		"https://example.com/a/b?x=1#f":                     {},
		"https://example.com/a%20b?q=caf%C3%A9&r=%e2%82%ac": {WarnMixed},
		"https://u:p@example.com/":                          {WarnCredentials},
		"https://u@example.com/":                            {WarnCredentials},
		"https://example.com/100%":                          {WarnBadEscape},
		"https://example.com/?a=%zz":                        {WarnBadEscape},
		"https://example.com/%FF":                           {WarnBadUTF8},
		"https://example.com/a b":                           {WarnUnsafe},
		"https://example.com/?q=\"x\"":                      {WarnUnsafe},
		"https://example.com/<>":                            {WarnUnsafe},
		"https://example.com/é":                             {WarnUnsafe},
		"https://bücher.example/":                           {},
		"https://example.com/?a[]=1&b={x}":                  {WarnUnsafe},
		"https://example.com/%C3%A9/é":                      {WarnUnsafe, WarnMixed},
		"https://example.com/%2f%2F":                        {WarnMixed},
		"https://example.com/%2f/%3a":                       {},
		"https://example.com/%2F/%3A":                       {},
		"https://u:p@example.com/%FF%zz a":                  {WarnCredentials, WarnBadEscape, WarnBadUTF8, WarnUnsafe},
		"myapp://open/item#é%e9":                            {WarnBadUTF8, WarnUnsafe, WarnMixed},
	} {
		if got := codes(in); !slices.Equal(got, want) {
			t.Errorf("Warnings(%q) = %v, want %v", in, got, want)
		}
	}
}
