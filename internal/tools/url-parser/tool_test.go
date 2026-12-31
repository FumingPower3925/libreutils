package urlparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/urltool"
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
	for _, match := range regexp.MustCompile(`\$\('#([a-z-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, want := range []string{
		`id="up-url"`, `id="up-verdict"`, `id="up-warnings"`, `id="up-scheme"`, `id="up-username"`, `id="up-password"`, `id="up-host"`, `id="up-port"`,
		`id="up-path"`, `id="up-hash"`, `id="up-origin"`, `id="up-segments"`, `id="up-params-body"`, `id="up-add"`, `id="up-sort"`, `id="up-copy-json"`,
		`id="up-import-apply"`, `id="up-clear-params"`, `id="up-plus"`, `id="up-codec-input"`, `id="up-enc-component"`, `id="up-enc-uri"`, `id="up-enc-form"`,
		`id="up-dec-component"`, `id="up-dec-form"`, `data-copy-target="up-url"`, `data-copy-target="up-host"`, `data-copy-target="up-enc-uri"`,
		"Parse and build", "Encode and decode", "Nothing is sent",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s", want)
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "new URL(", "URLSearchParams"} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	for _, s := range samples {
		if !strings.Contains(html, `data-sample="`+s.key+`"`) || !bytes.Contains(Tool.Script, []byte(s.key+":")) {
			t.Errorf("the sample %q is not on the page and in the script", s.key)
		}
	}
}

// The samples are valid URLs that show what they are for.
func TestSamplesParse(t *testing.T) {
	wantWarnings := map[string][]string{"ipv6": {urltool.WarnCredentials}}
	got := map[string]string{}
	for _, match := range regexp.MustCompile(`(?m)^  (rest|oauth|deeplink|ipv6): '([^']*)',$`).FindAllSubmatch(Tool.Script, -1) {
		got[string(match[1])] = string(match[2])
	}
	if len(got) != len(samples) {
		t.Fatalf("found %d sample URLs for %d buttons", len(got), len(samples))
	}
	for key, text := range got {
		u, err := urltool.Parse(text)
		if err != nil {
			t.Errorf("sample %s: %v", key, err)
			continue
		}
		var codes []string
		for _, w := range u.Warnings() {
			codes = append(codes, w.Code)
		}
		if !slices.Equal(codes, wantWarnings[key]) {
			t.Errorf("sample %s has warnings %v, want %v", key, codes, wantWarnings[key])
		}
		if u.String() != text {
			t.Errorf("sample %s does not read back as itself: %q", key, u.String())
		}
	}
}

// What the script says about a URL, in the shape the engine uses.
type jsURL struct {
	Scheme       string `json:"scheme"`
	HasAuthority bool   `json:"hasAuthority"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	Host         string `json:"host"`
	Port         string `json:"port"`
	Path         string `json:"path"`
	HasQuery     bool   `json:"hasQuery"`
	Query        string `json:"query"`
	HasFragment  bool   `json:"hasFragment"`
	Fragment     string `json:"fragment"`
}

func toJS(u urltool.URL) jsURL {
	return jsURL{u.Scheme, u.HasAuthority, u.Username, u.Password, u.Host, u.Port, u.Path, u.HasQuery, u.Query, u.HasFragment, u.Fragment}
}

func (u jsURL) engine() urltool.URL {
	return urltool.URL{Scheme: u.Scheme, HasAuthority: u.HasAuthority, Username: u.Username, Password: u.Password, Host: u.Host, Port: u.Port, Path: u.Path,
		HasQuery: u.HasQuery, Query: u.Query, HasFragment: u.HasFragment, Fragment: u.Fragment}
}

type jsParam struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	RawKey   string `json:"rawKey"`
	RawValue string `json:"rawValue"`
	HasValue bool   `json:"hasValue"`
}

func paramsToJS(params []urltool.Param) []jsParam {
	out := make([]jsParam, len(params))
	for i, p := range params {
		out[i] = jsParam{p.Key, p.Value, p.RawKey, p.RawValue, p.HasValue}
	}
	return out
}

func paramsFromJS(params []jsParam) []urltool.Param {
	out := make([]urltool.Param, len(params))
	for i, p := range params {
		out[i] = urltool.Param{Key: p.Key, Value: p.Value, RawKey: p.RawKey, RawValue: p.RawValue, HasValue: p.HasValue}
	}
	return out
}

type buildCase struct {
	Params   []jsParam `json:"params"`
	Plus     bool      `json:"plus"`
	Reencode bool      `json:"reencode"`
}

type jsWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type jsParsed struct {
	Value *struct {
		URL      jsURL       `json:"url"`
		String   string      `json:"string"`
		Origin   string      `json:"origin"`
		Segments []string    `json:"segments"`
		Warnings []jsWarning `json:"warnings"`
	} `json:"value"`
	Error string `json:"error"`
}

type jsDecoded struct {
	Value string `json:"value"`
	Clean bool   `json:"clean"`
}

type jsImported struct {
	Value []jsParam `json:"value"`
	Error string    `json:"error"`
}

// gen builds the inputs that make the two engines differ if they are going to.
type gen struct{ r *rand.Rand }

func (g gen) pick(list []string) string { return list[g.r.IntN(len(list))] }

var (
	schemes = []string{"http", "https", "HTTP", "ftp", "ws", "wss", "file", "mailto", "myapp", "git+ssh", "a.b-c", "tel", "urn", "data", "javascript", "1x", "", "h tp", "x_y", "é"}
	hosts   = []string{"example.com", "EXAMPLE.com", "localhost", "a", "[::1]", "[2001:db8::1]", "[2001:DB8::7]", "[1.2.3.4]", "[::g]", "[::1", "[]", "bücher.example", "h-1.test", "%41.test", "1.2.3.4",
		"", "ex ample.com", "a<b", "a:b", "a|b", "[::1]x", "xn--bcher-kva.example", "a_b.test", "😀.test"}
	ports = []string{"", "", "", "80", "443", "0443", "8080", "65535", "65536", "0", "00080", "99999", "123456", "8a", "-1", " 1"}
	users = []string{"", "", "", "u", "user", "us%20er", "u:p", "u:p:q", "a@b", ":p", ":", "é", "u:"}
	paths = []string{"", "", "/", "/a", "/a/b/", "/a%20b", "/€", "//x", "/a b", "/%zz", "/%FF", "/%E2%82%AC", "/%e2%82%ac/%2F", "/a?b", "/a%2", "x", "/..;/x", "/a/%2e%2e/b", "/<a>", "/é/%C3%A9",
		"/\u00a0", "/a\\b", "/{x}", "/%ED%A0%80", "/%F4%90%80%80", "/%C0%AF", "/%EF%BB%BF"}
	queries = []string{"", "a=1", "a=1&a=2&b", "q=%C3%A9+x", "a=b?c", "x=/", "a=1&&b=2&", "&", "=", "=v", "k=", "a=%zz", "a[]=1&a[]=2", "a=%E2%82", "q=hello+world&r=a%20b", "é=ü", "a=\"b\"",
		"a=%2f&b=%2F", "%41=%42", "a=1;b=2", "a=b=c", "a=%25", "a=%", "a%=1", "a=\u00a0b", "a=%F0%9F%98%80", "a=😀&b=%F0%9F%98%80"}
	frags = []string{"", "top", "a?b", "a#b", "%zz", "é", "a b", "%41", "/path?x", "{}"}
)

func (g gen) urlText() string {
	var b strings.Builder
	b.WriteString(g.pick(schemes) + ":")
	if g.r.IntN(5) > 0 {
		b.WriteString("//")
		if user := g.pick(users); user != "" {
			b.WriteString(user + "@")
		}
		b.WriteString(g.pick(hosts))
		if port := g.pick(ports); port != "" {
			b.WriteString(":" + port)
		}
	}
	b.WriteString(g.pick(paths))
	if g.r.IntN(2) == 0 {
		b.WriteString("?" + g.pick(queries))
	}
	if g.r.IntN(2) == 0 {
		b.WriteString("#" + g.pick(frags))
	}
	text := b.String()
	switch g.r.IntN(12) {
	case 0:
		text = " \t" + text + " \n"
	case 1:
		runes := []rune(text)
		at := g.r.IntN(len(runes))
		insert := g.pick([]string{"\n", "\t", "\x00", "\x7f", " ", "%", "@", ":", "/", "?", "#", "[", "]", "\u00a0", "é", "😀"})
		text = string(runes[:at]) + insert + string(runes[at:])
	case 2:
		runes := []rune(text)
		text = string(runes[:g.r.IntN(len(runes)+1)])
	}
	return text
}

var textPieces = []string{"a", "Z", "0", " ", "+", "%", "%20", "%2B", "%41", "%e9", "%C3%A9", "%C3", "%A9", "%FF", "%E2%82%AC", "%E2%82", "%F0%9F%98%80", "%F0%9F", "%ED%A0%80", "%C0%AF", "%EF%BB%BF", "%zz",
	"%4", "&", "=", "?", "#", "/", ":", "@", "~", "!", "*", "'", "(", ")", ";", ",", "$", "-", "_", ".", "é", "€", "😀", "\u00a0", "\n", "\t", "\"", "<", ">", "\\", "^", "`", "{", "|", "}", "[", "]", "\u2028", "\ufeff", "\u0000"}

func (g gen) text() string {
	var b strings.Builder
	for range g.r.IntN(10) {
		b.WriteString(g.pick(textPieces))
	}
	return b.String()
}

func (g gen) paramList(raw bool) []urltool.Param {
	var list []urltool.Param
	for range g.r.IntN(6) {
		p := urltool.Param{Key: g.pick([]string{"a", "b", "a", "B", "é", "😀", "\uffff", "", "page", "a b", "x%y", "tag", "z", "\"q\"", "k\n"}), HasValue: g.r.IntN(4) > 0}
		if p.HasValue {
			p.Value = g.text()
		}
		if raw {
			// The raw text is sometimes what the parameter decodes from, and sometimes not.
			switch g.r.IntN(3) {
			case 0:
				p.RawKey, p.RawValue = urltool.EncodeURIComponent(p.Key), urltool.EncodeForm(p.Value)
			case 1:
				p.RawKey, p.RawValue = p.Key, g.pick(textPieces)
			}
		}
		list = append(list, p)
	}
	return list
}

func (g gen) importText() string {
	values := []string{`"x"`, `""`, `1`, `-0`, `1.5e3`, `0`, `12345678901234567890`, `true`, `false`, `null`, `"é😀"`, `"\ud83d\ude00"`, `"\ud800"`, `"\udc00x"`, `"\n\t\"\\\/\b\f\r"`, `"\u0041\u00e9"`,
		`[]`, `["a","b"]`, `[1,null,true,"x"]`, `[[1]]`, `{}`, `{"a":1}`, `01`, `1.`, `-`, `.5`, `tru`, `"\q"`, `"\u12"`, "\"a\nb\"", `'x'`}
	keys := []string{`"a"`, `"b"`, `"a"`, `"é"`, `"😀"`, `""`, `"k\n"`, `"\u0041"`, `a`, `1`, `"x y"`, `"%41"`, `"9"`, `"__proto__"`}
	var b strings.Builder
	space := func() string { return g.pick([]string{"", "", " ", "\n", "\t", "\r\n  "}) }
	b.WriteString(space() + "{" + space())
	for i := range g.r.IntN(5) {
		if i > 0 {
			b.WriteString(space() + "," + space())
		}
		b.WriteString(g.pick(keys) + space() + ":" + space() + g.pick(values))
	}
	b.WriteString(space() + "}" + space())
	text := b.String()
	if g.r.IntN(5) == 0 {
		runes := []rune(text)
		at := g.r.IntN(len(runes) + 1)
		insert := g.pick([]string{"{", "}", "[", "]", ",", ":", `"`, `\`, "x", "0", " ", "\n", "\x01", "é", "😀", ""})
		if g.r.IntN(2) == 0 {
			text = string(runes[:at])
		} else {
			text = string(runes[:at]) + insert + string(runes[at:])
		}
	}
	return text
}

// The browser script and the Go engine must agree on every input: the same
// parts, the same errors, the same encodings and the same warnings. This runs
// the script under Node.js on fixed cases and on thousands of generated ones.
func TestScriptMatchesEngine(t *testing.T) {
	g := gen{rand.New(rand.NewPCG(59, 2026))}

	req := struct {
		Parses   []string    `json:"parses"`
		Composes []jsURL     `json:"composes"`
		Encodes  []string    `json:"encodes"`
		Decodes  []string    `json:"decodes"`
		Queries  []string    `json:"queries"`
		Builds   []buildCase `json:"builds"`
		Sorts    [][]jsParam `json:"sorts"`
		JSONs    [][]jsParam `json:"jsons"`
		Imports  []string    `json:"imports"`
	}{}

	req.Parses = []string{
		"", " ", "https://example.com", "https://api.example.com/v2/users?page=2&per_page=50#results", "myapp://open/item/42?ref=email#s",
		"http://admin:s3cret@[2001:db8::1]:8080/status?verbose=1#top", "file:///etc/hosts", "mailto:a@b.c?subject=hi%20there", "https://user:p%40ss@host:80",
		"https://example.com/%E2%82%AC/caf%C3%A9?q=%e2%82%ac", "https://exämple.com/ü?ö=ä", "urn:isbn:0451450523", "HTTP://EXAMPLE.COM:80/A",
	}
	for range 6000 {
		req.Parses = append(req.Parses, g.urlText())
	}
	for range 400 {
		u := urltool.URL{Scheme: g.pick(schemes), HasAuthority: g.r.IntN(2) == 0, Username: g.pick(users), Password: g.pick(users), Host: g.pick(hosts), Port: g.pick(ports),
			Path: g.pick(paths), HasQuery: g.r.IntN(2) == 0, Query: g.pick(queries), HasFragment: g.r.IntN(2) == 0, Fragment: g.pick(frags)}
		req.Composes = append(req.Composes, toJS(u))
	}
	req.Encodes = []string{"", "a b&c=d/e?f#g+h~i!j*k'l(m)n;o:p@q$r,s é€😀%\"<>\\^`{|}[]", "\u0000\u007f\u0080\u07ff\u0800\uffff\ufeff\u2028"}
	req.Decodes = []string{"", "%", "%%41", "a+b%20c", "%C3%A9%e2%82%ac", "%FF%FE", "%EF%BB%BF", "%ED%A0%80", "%F4%8F%BF%BF", "%F4%90%80%80", "%C1%81", "%E0%80%80", "%E0%A0%80"}
	for range 3000 {
		req.Encodes = append(req.Encodes, g.text())
		req.Decodes = append(req.Decodes, g.text())
		req.Queries = append(req.Queries, g.pick(queries)+"&"+g.pick(queries)+g.text())
	}
	req.Queries = append(req.Queries, "", "&", "a", "=", "a=b&c=d")
	for range 1500 {
		req.Builds = append(req.Builds, buildCase{paramsToJS(g.paramList(true)), g.r.IntN(2) == 0, g.r.IntN(2) == 0})
		req.Sorts = append(req.Sorts, paramsToJS(g.paramList(false)))
		req.JSONs = append(req.JSONs, paramsToJS(g.paramList(false)))
	}
	req.Builds = append(req.Builds, buildCase{Params: []jsParam{}})
	req.Imports = []string{"", "  ", "{}", "[]", `{"page": 2, "tag": ["a", "b"], "flag": null}`, `{"a":{"b":1}}`, `{"a":"\u00e9\ud83d\ude00"}`, "{", `{"a"`}
	for range 3000 {
		req.Imports = append(req.Imports, g.importText())
	}

	var got struct {
		Parses   []jsParsed
		Composes []string
		Encodes  []struct{ Component, URI, Form string }
		Decodes  []struct{ Plain, Form jsDecoded }
		Queries  [][]jsParam
		Builds   []string
		Sorts    [][]jsParam
		JSONs    []string
		Imports  []jsImported

		WarningMessages map[string]string
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	mismatches := 0
	report := func(what, input, format string, args ...any) {
		if mismatches++; mismatches <= 15 {
			t.Errorf("%s %q:\n%s", what, input, fmt.Sprintf(format, args...))
		}
	}
	check := func(what, input string, got, want any) {
		if !equal(got, want) {
			report(what, input, " script: %+v\n engine: %+v", got, want)
		}
	}

	valid, invalid := 0, 0
	warned := map[string]int{}
	for i, text := range req.Parses {
		result := got.Parses[i]
		want, err := urltool.Parse(text)
		if err != nil {
			invalid++
			check("parse", text, result.Error, err.Error())
			continue
		}
		valid++
		if result.Value == nil {
			report("parse", text, " script: %q\n engine: %+v", result.Error, want)
			continue
		}
		check("parse", text, result.Value.URL.engine(), want)
		check("string", text, result.Value.String, want.String())
		check("origin", text, result.Value.Origin, want.Origin())
		check("segments", text, result.Value.Segments, want.PathSegments())
		warnings := []jsWarning{}
		for _, w := range want.Warnings() {
			warnings = append(warnings, jsWarning{w.Code, w.Message})
			warned[w.Code]++
		}
		check("warnings", text, result.Value.Warnings, warnings)
	}
	if len(got.WarningMessages) != 5 {
		t.Errorf("the script has %d warnings, the engine 5", len(got.WarningMessages))
	}

	for i, u := range req.Composes {
		check("compose", fmt.Sprintf("%+v", u), got.Composes[i], u.engine().String())
	}
	for i, text := range req.Encodes {
		check("encode", text, got.Encodes[i].Component, urltool.EncodeURIComponent(text))
		check("encodeURI", text, got.Encodes[i].URI, urltool.EncodeURI(text))
		check("encodeForm", text, got.Encodes[i].Form, urltool.EncodeForm(text))
	}
	for i, text := range req.Decodes {
		value, clean := urltool.Decode(text)
		check("decode", text, got.Decodes[i].Plain, jsDecoded{value, clean})
		value, clean = urltool.DecodeForm(text)
		check("decodeForm", text, got.Decodes[i].Form, jsDecoded{value, clean})
	}
	for i, text := range req.Queries {
		check("query", text, got.Queries[i], paramsToJS(urltool.ParseQuery(text)))
	}
	for i, c := range req.Builds {
		check("build", fmt.Sprintf("%+v", c), got.Builds[i], urltool.BuildQuery(paramsFromJS(c.Params), urltool.QueryOptions{PlusForSpace: c.Plus, Reencode: c.Reencode}))
	}
	for i, list := range req.Sorts {
		check("sort", fmt.Sprintf("%+v", list), got.Sorts[i], paramsToJS(urltool.SortParams(paramsFromJS(list))))
	}
	for i, list := range req.JSONs {
		check("json", fmt.Sprintf("%+v", list), got.JSONs[i], urltool.ParamsJSON(paramsFromJS(list)))
	}
	imported, importErrors := 0, 0
	for i, text := range req.Imports {
		want, err := urltool.ParseParamsJSON(text)
		result := got.Imports[i]
		if err != nil {
			importErrors++
			check("import", text, result.Error, err.Error())
			continue
		}
		imported++
		for j := range result.Value {
			// The script writes no raw text for what it imports.
			if result.Value[j].RawKey != "" || result.Value[j].RawValue != "" {
				report("import", text, " the script gave raw text to %+v", result.Value[j])
			}
		}
		check("import", text, result.Value, paramsToJS(want))
	}

	if mismatches > 0 {
		t.Errorf("%d cases differ", mismatches)
	}
	// The generators must exercise both sides of everything.
	if valid < 1500 || invalid < 1500 || imported < 300 || importErrors < 1000 {
		t.Errorf("the generated cases are too one-sided: %d valid and %d invalid URLs, %d and %d JSON documents", valid, invalid, imported, importErrors)
	}
	for _, code := range []string{urltool.WarnCredentials, urltool.WarnBadEscape, urltool.WarnBadUTF8, urltool.WarnUnsafe, urltool.WarnMixed} {
		if warned[code] < 50 {
			t.Errorf("only %d generated URLs earned the warning %s", warned[code], code)
		}
	}
}

func equal(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right)
}
