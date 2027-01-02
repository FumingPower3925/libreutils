//go:build e2e

package e2e

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	cryptorand "crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"maps"
	"math"
	"math/big"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"golang.org/x/image/tiff"

	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
	"github.com/FumingPower3925/libreutils/pkg/tools/audioconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/certtool"
	"github.com/FumingPower3925/libreutils/pkg/tools/chmodtool"
	"github.com/FumingPower3925/libreutils/pkg/tools/crontool"
	"github.com/FumingPower3925/libreutils/pkg/tools/datasize"
	"github.com/FumingPower3925/libreutils/pkg/tools/diffcheck"
	"github.com/FumingPower3925/libreutils/pkg/tools/envcmp"
	"github.com/FumingPower3925/libreutils/pkg/tools/envelope"
	envelopev2 "github.com/FumingPower3925/libreutils/pkg/tools/envelope/v2"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
	"github.com/FumingPower3925/libreutils/pkg/tools/imgconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsonfmt"
	"github.com/FumingPower3925/libreutils/pkg/tools/jwttool"
	"github.com/FumingPower3925/libreutils/pkg/tools/metadatascrubber"
	"github.com/FumingPower3925/libreutils/pkg/tools/netcalc"
	"github.com/FumingPower3925/libreutils/pkg/tools/numbase"
	"github.com/FumingPower3925/libreutils/pkg/tools/passhash"
	"github.com/FumingPower3925/libreutils/pkg/tools/password"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdfconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
	"github.com/FumingPower3925/libreutils/pkg/tools/qrcode"
	"github.com/FumingPower3925/libreutils/pkg/tools/regextool"
	"github.com/FumingPower3925/libreutils/pkg/tools/sshkey"
	"github.com/FumingPower3925/libreutils/pkg/tools/textencode"
	"github.com/FumingPower3925/libreutils/pkg/tools/timestamp"
	"github.com/FumingPower3925/libreutils/pkg/tools/totptool"
	"github.com/FumingPower3925/libreutils/pkg/tools/urltool"
	"github.com/FumingPower3925/libreutils/pkg/tools/uuidulid"
	"github.com/FumingPower3925/libreutils/pkg/tools/videoconv"

	"github.com/FumingPower3925/libreutils/pkg/tools/bindec"
	"github.com/FumingPower3925/libreutils/pkg/tools/codefmt"
	"github.com/FumingPower3925/libreutils/pkg/tools/globtool"
	"github.com/FumingPower3925/libreutils/pkg/tools/htmljsx"
	"github.com/FumingPower3925/libreutils/pkg/tools/sqlfmt"

	"encoding/binary"
	"github.com/FumingPower3925/libreutils/pkg/tools/colortool"

	"github.com/FumingPower3925/libreutils/pkg/tools/asciiart"
	"github.com/FumingPower3925/libreutils/pkg/tools/loremgen"
	"github.com/FumingPower3925/libreutils/pkg/tools/mdtable"

	"github.com/FumingPower3925/libreutils/pkg/tools/csvjson"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontypes"

	"github.com/FumingPower3925/libreutils/pkg/tools/mockdata"

	"github.com/FumingPower3925/libreutils/pkg/tools/configfmt"
)

// repoFile returns the path of a file of this repository.
func repoFile(parts ...string) string {
	return filepath.Join(append([]string{".."}, parts...)...)
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// tempFile writes a file for the browser to pick up, and returns its path.
func tempFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// noise returns n bytes that do not compress and are the same every time.
func noise(n int) []byte {
	data := make([]byte, n)
	rand.NewChaCha8([32]byte{'l', 'u'}).Read(data)
	return data
}

// value returns the exact content of a form control.
func (p *page) value(selector string) string {
	p.t.Helper()
	var value string
	p.run(&value, `(selector) => {
		const node = document.querySelector(selector);
		if (!node) throw new Error('no element matches ' + selector);
		return node.value;
	}`, selector)
	return value
}

// find marks the element a JavaScript function returns and gives back a
// selector for it, so that it can be clicked like any other.
func (p *page) find(function string, args ...any) string {
	p.t.Helper()
	p.marks++
	mark := strconv.Itoa(p.marks)
	all := append([]any{mark}, args...)
	p.run(nil, `(mark, ...args) => {
		const node = (`+function+`)(...args);
		if (!node) throw new Error('nothing found');
		node.setAttribute('data-e2e', mark);
	}`, all...)
	return `[data-e2e="` + mark + `"]`
}

// press presses and releases a key.
func (p *page) press(key string) {
	p.t.Helper()
	codes := map[string]int{"Enter": 13, " ": 32, "ArrowLeft": 37, "ArrowRight": 39, "Home": 36, "End": 35, "Escape": 27, "/": 191}
	letter := len(key) == 1 && key[0] >= 'a' && key[0] <= 'z'
	if letter {
		codes[key] = int(key[0] - 'a' + 'A')
	}
	code, ok := codes[key]
	if !ok {
		p.t.Fatalf("no key code for %q", key)
	}
	name := map[string]string{" ": "Space", "/": "Slash"}[key]
	if letter {
		name = "Key" + strings.ToUpper(key)
	}
	if name == "" {
		name = key
	}
	down := map[string]any{"type": "keyDown", "key": key, "code": name, "windowsVirtualKeyCode": code}
	switch key {
	case "Enter":
		down["text"] = "\r"
	case " ", "/":
		down["text"] = key
	default:
		if letter {
			down["text"] = key
		}
	}
	p.cmd("Input.dispatchKeyEvent", down)
	p.cmd("Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key, "code": name, "windowsVirtualKeyCode": code})
}

func TestTextEncoder(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/text-encoder/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	copied := func() []string {
		var list []string
		p.run(&list, `() => window.__copied`)
		return list
	}

	const text = `Grüße, 世界! <a href="x">1 & 2</a> 🌍 100% it's (a+b)*\n`

	for _, mode := range textencode.Modes() {
		want, err := textencode.Encode(mode, text)
		if err != nil {
			t.Fatal(err)
		}
		p.set("#te-mode", mode)
		p.fill("#te-input", text)
		p.click("#te-encode")
		if got := p.value("#te-output"); got != want {
			t.Errorf("%s: the browser encodes to %q, the Go engine to %q", mode, got, want)
		}
		if message, kind := p.status("#te-status"); message != "Encoded." || kind != "ok" {
			t.Errorf("%s: status %q (%s)", mode, message, kind)
		}
		// And back again, through the swap button.
		p.click("#te-swap")
		if got := p.value("#te-input"); got != want {
			t.Errorf("%s: after swapping, the input is %q", mode, got)
		}
		p.click("#te-decode")
		p.wait("the decoding", `() => document.querySelector('#te-status').textContent !== ''`)
		if got := p.value("#te-output"); got != text {
			t.Errorf("%s: decoding gives %q, want the original text", mode, got)
		}
	}

	// Base64URL padding toggle.
	p.set("#te-mode", textencode.ModeBase64URL)
	if !p.visible("#te-opt-b64url") {
		t.Error("Base64URL padding toggle should be visible in base64url mode")
	}
	p.fill("#te-input", "Hello, World!")
	p.click("#te-encode")
	if got := p.value("#te-output"); got != "SGVsbG8sIFdvcmxkIQ" {
		t.Errorf("base64url unpadded = %q", got)
	}
	p.click("#te-b64url-nopad")
	p.click("#te-encode")
	if got := p.value("#te-output"); got != "SGVsbG8sIFdvcmxkIQ==" {
		t.Errorf("base64url padded = %q", got)
	}
	p.click("#te-b64url-nopad")

	// HTML numeric hex and decimal styles.
	p.set("#te-mode", textencode.ModeHTML)
	if !p.visible("#te-opt-html") {
		t.Error("HTML entity style selector should be visible in html mode")
	}
	p.fill("#te-input", `<b>— €</b>`)
	p.set("#te-html-style", textencode.HTMLStyleHex)
	p.click("#te-encode")
	if got := p.value("#te-output"); got != `&#x3C;b&#x3E;&#x2014; &#x20AC;&#x3C;/b&#x3E;` {
		t.Errorf("html hex = %q", got)
	}
	p.set("#te-html-style", textencode.HTMLStyleDecimal)
	p.click("#te-encode")
	if got := p.value("#te-output"); got != `&#60;b&#62;&#8212; &#8364;&#60;/b&#62;` {
		t.Errorf("html decimal = %q", got)
	}
	p.set("#te-html-style", textencode.HTMLStyleNamed)

	// Named entities come from a data file that is fetched on first use.
	const entities = "&hearts; &amp; &copy;&nbsp;2026 &#x1F30D; &lt;b&gt; &NotANamedEntity;"
	want, wantErr := textencode.Decode(textencode.ModeHTML, entities)
	p.set("#te-mode", textencode.ModeHTML)
	p.fill("#te-input", entities)
	p.click("#te-decode")
	p.wait("the decoding", `() => document.querySelector('#te-status').textContent !== ''`)
	got := p.value("#te-output")
	_, kind := p.status("#te-status")
	if (wantErr != nil) != (kind == "error") || got != want {
		t.Errorf("entities: the browser gives %q (%s), the Go engine %q (%v)", got, kind, want, wantErr)
	}

	// Compare all encodings expandable preview.
	p.fill("#te-input", `it's <a+b>`)
	p.click("#te-compare > summary")
	p.wait("compare table", `() => document.querySelectorAll('#te-compare-body tr').length === 9`)
	p.click("#te-compare-body tr:first-child button")
	if list := copied(); len(list) == 0 || list[len(list)-1] != "aXQncyA8YStiPg==" {
		t.Errorf("compare copy wrote %q", list)
	}
	p.click("#te-compare > summary")

	// Decoding is strict: what is not an encoding is an error, not a guess,
	// and nothing is left in the output.
	for _, tc := range []struct {
		mode  string
		input string
	}{
		{textencode.ModeBase64, "this is not base64!"},
		{textencode.ModeJSON, `bad \q escape`},
		{textencode.ModeShell, `'unterminated`},
		{textencode.ModeRegex, `\d+`},
	} {
		p.set("#te-mode", tc.mode)
		p.fill("#te-input", tc.input)
		p.click("#te-decode")
		if message, kind := p.status("#te-status"); kind != "error" || message == "" || p.value("#te-output") != "" {
			t.Errorf("%s bad input: status %q (%s), output %q", tc.mode, message, kind, p.value("#te-output"))
		}
	}
	p.click("#te-clear")
	if message, _ := p.status("#te-status"); message != "" || p.value("#te-input") != "" {
		t.Errorf("after clearing: status %q, input %q", message, p.value("#te-input"))
	}

	// Tab 2: File ↔ Base64 / Data URI round-trip with a real PNG.
	p.click("#te-tab-file-tab")
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.NRGBA{R: 200, G: 67, B: 38, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	pngBytes := pngBuf.Bytes()
	wantDataURI := textencode.EncodeDataURI("image/png", pngBytes)
	wantRawB64 := base64.StdEncoding.EncodeToString(pngBytes)

	p.choose("#te-file-drop", tempFile(t, "swatch.png", pngBytes))
	p.wait("file data uri", `(want) => document.querySelector('#te-file-output').value === want`, wantDataURI)
	if !p.visible("#te-file-preview-wrap") {
		t.Error("image preview should be visible for uploaded PNG")
	}
	p.set("#te-file-format", "img")
	if got := p.value("#te-file-output"); !strings.HasPrefix(got, `<img src="data:image/png;base64,`) {
		t.Errorf("img snippet = %q", got)
	}
	p.set("#te-file-format", "css")
	if got := p.value("#te-file-output"); got != `url("`+wantDataURI+`")` {
		t.Errorf("css snippet = %q", got)
	}
	p.set("#te-file-format", "base64")
	if got := p.value("#te-file-output"); got != wantRawB64 {
		t.Errorf("raw base64 = %q", got)
	}
	txtName, txtData := p.download(func() { p.click("#te-file-download-txt") })
	if txtName != "swatch.png.base64.txt" || string(txtData) != wantRawB64 {
		t.Errorf("txt download = (%q, %d bytes)", txtName, len(txtData))
	}

	// Base64 (without header) → File: magic-byte detection finds image/png and downloads exact bytes.
	p.fill("#te-b64file-input", wantRawB64)
	p.wait("magic mime", `() => document.querySelector('#te-b64file-mime').textContent === 'image/png'`)
	if src := p.text("#te-b64file-source"); src != "Magic bytes" {
		t.Errorf("source = %q, want Magic bytes", src)
	}
	if !p.visible("#te-b64file-preview-wrap") {
		t.Error("decoded PNG preview should be visible")
	}
	dlName, dlBytes := p.download(func() { p.click("#te-b64file-download") })
	if dlName != "decoded.png" || !bytes.Equal(dlBytes, pngBytes) {
		t.Errorf("decoded download = (%q, %d bytes), want (decoded.png, %d bytes)", dlName, len(dlBytes), len(pngBytes))
	}

	// Data URI with explicit MIME header.
	p.fill("#te-b64file-input", "data:application/pdf;base64,"+base64.StdEncoding.EncodeToString([]byte("%PDF-1.7\n")))
	p.wait("pdf mime", `() => document.querySelector('#te-b64file-mime').textContent === 'application/pdf'`)
	if src := p.text("#te-b64file-source"); src != "Data URI header" {
		t.Errorf("source = %q, want Data URI header", src)
	}

	// Tab 3: HTML Entity Reference search, category filter and 1-click Copy.
	p.click("#te-tab-entities-tab")
	p.wait("entity ref loaded", `() => document.querySelectorAll('#te-entity-body tr').length > 150`)
	p.fill("#te-entity-search", "mdash")
	p.wait("mdash match", `() => document.querySelectorAll('#te-entity-body tr').length === 1`)
	p.click(`#te-entity-body tr:first-child td:nth-child(2) button`)
	if list := copied(); len(list) == 0 || list[len(list)-1] != "&mdash;" {
		t.Errorf("copy named entity wrote %q", list)
	}
	p.click(`#te-entity-body tr:first-child td:nth-child(4) button`)
	if list := copied(); len(list) == 0 || list[len(list)-1] != "&#x2014;" {
		t.Errorf("copy hex entity wrote %q", list)
	}
	p.click("#te-entity-search-clear")
	p.wait("entities restored", `() => document.querySelectorAll('#te-entity-body tr').length > 150`)
	p.click(`#te-entity-cats button[data-entity-cat="arrows"]`)
	p.wait("arrows filtered", `() => document.querySelectorAll('#te-entity-body tr').length > 10 && document.querySelectorAll('#te-entity-body tr').length < 40`)

	// Mobile layout: zero horizontal overflow across all three tabs.
	p.viewport(390, 844, true)
	for _, tab := range []string{"text", "file", "entities"} {
		p.click("#te-tab-" + tab + "-tab")
		var overflow float64
		p.run(&overflow, `() => document.documentElement.scrollWidth - window.innerWidth`)
		if overflow > 0 {
			t.Errorf("the %s tab is %.0fpx wider than a phone", tab, overflow)
		}
	}
	p.viewport(1280, 800, false)
}

// jsonNodes counts the values of a decoded document: the root, and
// everything inside it.
func jsonNodes(value any) int {
	count := 1
	switch v := value.(type) {
	case map[string]any:
		for _, member := range v {
			count += jsonNodes(member)
		}
	case []any:
		for _, item := range v {
			count += jsonNodes(item)
		}
	}
	return count
}

func TestJSONFormatter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/json-formatter/")
	// The clipboard of a headless browser is out of reach: record what is written.
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	copied := func() []string {
		var list []string
		p.run(&list, `() => window.__copied`)
		return list
	}
	const doc = `{"zeta":1,"alpha":{"nested":[3,2,{"b":true,"a":null}]},"Mid":"\u00e9é😀","odd key":[true],"shop":{"items":[{"name":"Pen","price":3.5,"inStock":true},{"name":"Book","price":12,"inStock":false},{"name":"Cap","price":7.25,"inStock":true}]}}`
	format := func(opt jsonfmt.Options) jsonfmt.Result {
		t.Helper()
		res, err := jsonfmt.Process(doc, opt)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	waitOutput := func(want string) {
		t.Helper()
		p.wait("the output", `(want) => document.querySelector('#jf-output').value === want`, want)
	}
	pill := func() (state, label string) {
		p.run(&state, `() => document.querySelector('#jf-validity').dataset.state`)
		return state, p.text("#jf-validity")
	}

	// Nothing to show yet.
	if state, label := pill(); state != "empty" || label != "Empty" {
		t.Errorf("before any input the pill says %q (%s)", label, state)
	}
	if p.value("#jf-output") != "" || p.visible("#jf-snippet") {
		t.Error("an empty page shows output or an error")
	}

	// Format with 2 spaces, 4 spaces and a tab, then minify.
	p.fill("#jf-input", doc)
	two := format(jsonfmt.Options{Indent: "  "})
	waitOutput(two.Output)
	if state, label := pill(); state != "valid" || label != "Valid" {
		t.Errorf("a valid document: the pill says %q (%s)", label, state)
	}
	stats := map[string]string{"type": two.Stats.Root, "keys": fmt.Sprint(two.Stats.Keys), "depth": fmt.Sprint(two.Stats.Depth)}
	for name, want := range stats {
		if got := p.text("#jf-stat-" + name); got != want {
			t.Errorf("statistic %s is %q, want %q", name, got, want)
		}
	}
	if got := p.text("#jf-stat-size"); !strings.Contains(got, "→") || !strings.Contains(got, "B") {
		t.Errorf("the size reads %q", got)
	}
	for _, layout := range []struct {
		id  string
		opt jsonfmt.Options
	}{
		{"4", jsonfmt.Options{Indent: "    "}},
		{"tab", jsonfmt.Options{Indent: "\t"}},
		{"min", jsonfmt.Options{}},
		{"2", jsonfmt.Options{Indent: "  "}},
	} {
		p.set("#jf-indent", layout.id)
		waitOutput(format(layout.opt).Output)
	}

	// Sorting the keys is recursive, and applies to the minified form too.
	p.click("#jf-sort")
	waitOutput(format(jsonfmt.Options{Indent: "  ", SortKeys: true}).Output)
	p.set("#jf-indent", "min")
	sorted := format(jsonfmt.Options{SortKeys: true}).Output
	waitOutput(sorted)
	if !strings.HasPrefix(sorted, `{"Mid":`) || !strings.Contains(sorted, `{"a":null,"b":true}`) {
		t.Fatalf("the sorted document is %s", sorted)
	}
	name, saved := p.download(func() { p.click("#jf-download") })
	if name != "data.min.json" || string(saved) != sorted {
		t.Errorf("the download is %q holding %q", name, saved)
	}
	p.click("#jf-sort")
	p.set("#jf-indent", "2")
	waitOutput(two.Output)
	name, saved = p.download(func() { p.click("#jf-download") })
	if name != "data.formatted.json" || string(saved) != two.Output {
		t.Errorf("the download is %q holding %q", name, saved)
	}
	p.click(`[data-copy-target="jf-output"]`)
	if got := copied(); len(got) != 1 || got[0] != two.Output {
		t.Errorf("Copy output wrote %q", got)
	}

	// Invalid JSON: the line and column, a caret under the mistake, and no
	// output.
	const broken = "{\n  \"a\": 1,\n  \"b\": [1, 2,]\n}"
	_, err := jsonfmt.Process(broken, jsonfmt.Options{})
	var syntax *jsonfmt.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatal(err)
	}
	p.fill("#jf-input", broken)
	p.wait("the verdict", `() => document.querySelector('#jf-validity').dataset.state === 'invalid'`)
	message, kind := p.status("#jf-status")
	if want := fmt.Sprintf("Line %d, column %d: %s", syntax.Line, syntax.Column, syntax.Message); message != want || kind != "error" {
		t.Errorf("the status says %q (%s), want %q", message, kind, want)
	}
	if message != "Line 3, column 13: Trailing comma is not allowed" {
		t.Errorf("the message is %q", message)
	}
	var snippet struct{ Line, Caret string }
	p.run(&snippet, `() => ({ line: document.querySelector('.jf-snippet-line').textContent, caret: document.querySelector('.jf-snippet-caret').textContent })`)
	if want := `3 |   "b": [1, 2,]`; snippet.Line != want {
		t.Errorf("the snippet shows %q, want %q", snippet.Line, want)
	}
	if want := strings.Repeat(" ", len("3 | ")+syntax.Caret) + "^"; snippet.Caret != want || strings.Index(snippet.Line, ",]") != strings.Index(snippet.Caret, "^") {
		t.Errorf("the caret is %q under %q", snippet.Caret, snippet.Line)
	}
	if p.value("#jf-output") != "" || !p.visible("#jf-snippet") {
		t.Error("an invalid document must show the snippet and no output")
	}
	var disabled bool
	p.run(&disabled, `() => document.getElementById('jf-download').disabled`)
	if !disabled {
		t.Error("there is nothing to download for an invalid document")
	}
	p.click("#jf-tab-tree-tab")
	if got := p.text("#jf-tree"); !strings.Contains(got, "Fix the error") {
		t.Errorf("the tree of an invalid document says %q", got)
	}
	p.click("#jf-tab-formatted-tab")

	// Fixing it clears the error.
	p.fill("#jf-input", doc)
	waitOutput(two.Output)
	if p.visible("#jf-snippet") {
		t.Error("the snippet stays after the document is fixed")
	}
	if message, _ := p.status("#jf-status"); message != "" {
		t.Errorf("the status still says %q", message)
	}

	// The tree: open at the top, collapsible, and each node copies its path.
	p.click("#jf-tab-tree-tab")
	rows := func() int {
		var n int
		p.run(&n, `() => Array.from(document.querySelectorAll('#jf-tree .jf-row')).filter((row) => row.getClientRects().length > 0).length`)
		return n
	}
	var decoded any
	if err := json.Unmarshal([]byte(doc), &decoded); err != nil {
		t.Fatal(err)
	}
	total := jsonNodes(decoded)
	if got := rows(); got < 6 || got >= total {
		t.Errorf("the tree starts with %d rows of %d", got, total)
	}
	p.click("#jf-collapse")
	if got := rows(); got != 6 {
		t.Errorf("after Collapse all the tree shows %d rows, want the root and its 5 members", got)
	}
	p.click("#jf-expand")
	if got := rows(); got != total {
		t.Errorf("after Expand all the tree shows %d rows, want %d", got, total)
	}
	p.click("#jf-collapse")
	toggle := p.find(`() => document.querySelector('#jf-tree button[aria-label="Expand $.shop"]')`)
	p.click(toggle)
	var expanded string
	p.run(&expanded, `() => document.querySelector('#jf-tree button[aria-label="Collapse $.shop"]')?.getAttribute('aria-expanded') ?? ''`)
	if expanded != "true" || rows() != 7 {
		t.Errorf("opening shop: aria-expanded %q, %d rows", expanded, rows())
	}
	p.click(`#jf-tree button[aria-label="Collapse $.shop"]`)
	if rows() != 6 {
		t.Errorf("closing shop leaves %d rows", rows())
	}
	p.click("#jf-expand")
	for _, path := range []string{"$.shop.items[1].price", "$['odd key'][0]", "$.alpha.nested[2].b"} {
		p.click(`#jf-tree button[data-path="` + path + `"]`)
		if got := copied(); got[len(got)-1] != path {
			t.Errorf("Copy path wrote %q, want %q", got[len(got)-1], path)
		}
	}
	var label string
	p.run(&label, `() => document.querySelector('#jf-tree button[data-path="$.alpha.nested[2].b"]').textContent`)
	if label != "Copied" {
		t.Errorf("after copying, the button says %q", label)
	}
	// Values are coloured by type through the theme's classes.
	var kinds []string
	p.run(&kinds, `() => ['jf-key', 'jf-string', 'jf-number', 'jf-boolean', 'jf-null'].filter((name) => document.querySelector('#jf-tree .' + name))`)
	if len(kinds) != 5 {
		t.Errorf("the tree has only the types %v", kinds)
	}

	// The query tab.
	p.click("#jf-tab-query-tab")
	for _, c := range []struct {
		path  string
		count string
	}{
		{"$.shop.items[?(@.price < 10)].name", "2 matches"},
		{"$..price", "3 matches"},
		{"$.shop.items[?(@.inStock == true)]", "2 matches"},
		{"$.shop.items[0:2].name", "2 matches"},
		{"$.zeta", "1 match"},
		{"$.nothing", "0 matches"},
	} {
		want, err := jsonfmt.Query(doc, c.path, jsonfmt.Options{Indent: "  "})
		if err != nil {
			t.Fatal(err)
		}
		p.fill("#jf-query", c.path)
		p.wait("the matches", `(want, count) => document.querySelector('#jf-query-output').value === want && document.querySelector('#jf-query-count').textContent === count`, want.Output, c.count)
		if message, _ := p.status("#jf-query-status"); message != "" {
			t.Errorf("%s: the status says %q", c.path, message)
		}
	}
	want, _ := jsonfmt.Query(doc, "$.shop.items[?(@.price < 10)].name", jsonfmt.Options{Indent: "  "})
	p.fill("#jf-query", "$.shop.items[?(@.price < 10)].name")
	p.wait("the matches", `(want) => document.querySelector('#jf-query-output').value === want`, want.Output)
	p.click(`[data-copy-target="jf-query-output"]`)
	if got := copied(); got[len(got)-1] != want.Output || want.Output != "[\n  \"Pen\",\n  \"Cap\"\n]" {
		t.Errorf("Copy result wrote %q for %q", got[len(got)-1], want.Output)
	}
	_, err = jsonfmt.Query(doc, "$.shop.items[", jsonfmt.Options{})
	var path *jsonfmt.PathError
	if !errors.As(err, &path) {
		t.Fatal(err)
	}
	p.fill("#jf-query", "$.shop.items[")
	p.wait("the path error", `() => document.querySelector('#jf-query-status').textContent !== ''`)
	if message, kind := p.status("#jf-query-status"); kind != "error" || message != fmt.Sprintf("Position %d: %s", path.Offset+1, path.Message) || p.value("#jf-query-output") != "" {
		t.Errorf("a bad path: %q (%s), output %q", message, kind, p.value("#jf-query-output"))
	}

	// Files in, and the sample.
	p.click("#jf-tab-formatted-tab")
	p.click("#jf-clear")
	waitOutput("")
	p.choose("#jf-upload", tempFile(t, "catalog.json", []byte(doc)))
	waitOutput(two.Output)
	name, saved = p.download(func() { p.click("#jf-download") })
	if name != "catalog.formatted.json" || string(saved) != two.Output {
		t.Errorf("after uploading, the download is %q holding %q", name, saved)
	}
	p.choose("#jf-upload", tempFile(t, "photo.json", []byte("\xff\xfe not text")))
	p.wait("the refusal", `() => document.querySelector('#jf-status .status-error').textContent !== ''`)
	if message, kind := p.status("#jf-status"); kind != "error" || !strings.Contains(message, "not UTF-8") {
		t.Errorf("uploading bytes that are not text: %q (%s)", message, kind)
	}
	p.click("#jf-sample")
	p.wait("the sample", `() => document.querySelector('#jf-validity').dataset.state === 'valid' && document.querySelector('#jf-input').value.startsWith('{"shop"')`)
	if _, err := jsonfmt.Process(p.value("#jf-input"), jsonfmt.Options{}); err != nil {
		t.Errorf("the sample is not valid: %v", err)
	}

	// On a phone nothing sticks out of the page.
	p.viewport(390, 844, true)
	for _, tab := range []string{"formatted", "tree", "query"} {
		p.click("#jf-tab-" + tab + "-tab")
		var overflow float64
		p.run(&overflow, `() => document.documentElement.scrollWidth - window.innerWidth`)
		if overflow > 0 {
			t.Errorf("the %s tab is %.0fpx wider than a phone", tab, overflow)
		}
	}
	p.viewport(1280, 800, false)

	p.click("#jf-clear")
	if state, _ := pill(); state != "empty" || p.value("#jf-input") != "" || p.value("#jf-output") != "" {
		t.Errorf("after clearing: pill %q, input %q, output %q", state, p.value("#jf-input"), p.value("#jf-output"))
	}
}

func TestPasswordGenerator(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/password-generator/")
	meter := func(bits float64) string { return fmt.Sprintf("%.1f bits (%s)", bits, password.Strength(bits)) }

	// A random password: the default length, one character of each kind at
	// least, and the entropy the Go engine computes for the same rules.
	first := p.value("#pw-output")
	options := password.PasswordOptions{Length: password.DefaultLength, Uppercase: true, Lowercase: true, Digits: true, Symbols: true}
	report, err := password.EstimatePasswordEntropy(options)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, char := range first {
		switch {
		case unicode.IsLower(char):
			kinds["lower"] = true
		case unicode.IsUpper(char):
			kinds["upper"] = true
		case unicode.IsDigit(char):
			kinds["digit"] = true
		default:
			kinds["symbol"] = true
		}
	}
	if len(first) != password.DefaultLength || len(kinds) != 4 {
		t.Errorf("the first password is %q: %d characters of %d kinds", first, len(first), len(kinds))
	}
	if got := p.text("#pw-meter"); got != meter(report.Bits) {
		t.Errorf("password meter %q, want %q", got, meter(report.Bits))
	}
	// The segments of the bar follow the strength: five for Very Strong.
	var level string
	p.run(&level, `() => document.getElementById('pw-strength').dataset.level`)
	if want := map[string]string{"Weak": "1", "Fair": "2", "Good": "3", "Strong": "4", "Very Strong": "5"}[password.Strength(report.Bits)]; level != want {
		t.Errorf("the strength bar shows level %q for %s, want %q", level, password.Strength(report.Bits), want)
	}
	p.click("#pw-regenerate")
	if again := p.value("#pw-output"); again == first || len(again) != password.DefaultLength {
		t.Errorf("regenerating gave %q after %q", again, first)
	}
	p.set("#pw-length", "32")
	p.click("#pw-symbols")
	p.click("#pw-ambiguous")
	options = password.PasswordOptions{Length: 32, Uppercase: true, Lowercase: true, Digits: true, ExcludeAmbiguous: true}
	if report, err = password.EstimatePasswordEntropy(options); err != nil {
		t.Fatal(err)
	}
	long := p.value("#pw-output")
	if len(long) != 32 || strings.ContainsAny(long, password.AmbiguousChars) || strings.ContainsFunc(long, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		t.Errorf("32 letters and digits without look-alikes: %q", long)
	}
	if got := p.text("#pw-meter"); got != meter(report.Bits) {
		t.Errorf("password meter %q, want %q", got, meter(report.Bits))
	}

	// A passphrase: words of the shared list, and the entropy of drawing
	// them: words × log2(size of the list).
	words := map[string]bool{}
	for word := range strings.FieldsSeq(password.WordlistText()) {
		words[word] = true
	}
	if len(words) != 7776 || password.WordCount() != 7776 {
		t.Fatalf("the word list has %d words", len(words))
	}
	perWord := math.Log2(7776)
	// check sets a checkbox, by clicking it if it is not as wanted.
	check := func(selector string, want bool) {
		var checked bool
		p.run(&checked, `(selector) => document.querySelector(selector).checked`, selector)
		if checked != want {
			p.click(selector)
		}
	}
	// phrase returns the words on screen, and how many carry a number.
	phrase := func() (drawn []string, numbered int) {
		p.wait("a passphrase", `() => document.getElementById('pw-output').value.includes('|')`)
		drawn = strings.Split(p.value("#pw-output"), "|")
		for i, word := range drawn {
			bare := strings.TrimRight(word, "0123456789")
			if bare != word {
				numbered++
			}
			if !words[strings.ToLower(bare)] {
				t.Errorf("%q is not a word of the list", word)
			}
			drawn[i] = bare
		}
		return drawn, numbered
	}
	capitalized := func(drawn []string) int {
		count := 0
		for _, word := range drawn {
			if unicode.IsUpper(rune(word[0])) {
				count++
			}
		}
		return count
	}

	p.click("#pw-tab-passphrase-tab")
	// EFF's list has hyphenated compounds, so a separator no word holds
	// keeps the words countable.
	p.set("#pp-separator", "|")
	p.wait("a passphrase", `() => document.getElementById('pw-output').value.includes('|')`)
	if got := p.value("#pp-words"); got != "6" || password.DefaultWords != 6 {
		t.Errorf("the page starts with %s words, want 6", got)
	}

	// Words alone: six of them, each worth log2(7776) bits.
	check("#pp-number", false)
	check("#pp-capitalize", false)
	drawn, numbered := phrase()
	if len(drawn) != 6 || numbered != 0 || capitalized(drawn) != 0 {
		t.Errorf("six plain words: %q, %d with a number", drawn, numbered)
	}
	if got, want := p.text("#pw-meter"), meter(6*perWord); got != want {
		t.Errorf("passphrase meter %q, want %q", got, want)
	}

	// A number adds the choice of the number and of the word it follows.
	// Capital letters are a fixed rule and add nothing.
	check("#pp-number", true)
	check("#pp-capitalize", true)
	drawn, numbered = phrase()
	if len(drawn) != 6 || numbered != 1 || capitalized(drawn) != 6 {
		t.Errorf("six capitalized words, one with a number: %q, %d with a number", drawn, numbered)
	}
	if got, want := p.text("#pw-meter"), meter(6*perWord+math.Log2(100*6)); got != want {
		t.Errorf("passphrase meter with a number %q, want %q", got, want)
	}

	check("#pp-number", false)
	p.set("#pp-words", "4")
	drawn, numbered = phrase()
	if len(drawn) != 4 || numbered != 0 {
		t.Errorf("four words: %q, %d with a number", drawn, numbered)
	}
	if got, want := p.text("#pw-meter"), meter(4*perWord); got != want {
		t.Errorf("passphrase meter for four words %q, want %q", got, want)
	}
	p.set("#pp-words", "12")
	if drawn, _ = phrase(); len(drawn) != 12 {
		t.Errorf("twelve words: %q", drawn)
	}
	if got, want := p.text("#pw-meter"), meter(12*perWord); got != want {
		t.Errorf("passphrase meter for twelve words %q, want %q", got, want)
	}

	// Fewer than four words would be too easy to guess: refused, and
	// nothing is shown as if it were a passphrase.
	p.set("#pp-words", "3")
	if message, kind := p.status("#pw-status"); kind != "error" || !strings.Contains(message, "between 4 and 12 words") {
		t.Errorf("three words: status %q (%s)", message, kind)
	}
	if p.value("#pw-output") != "" || p.text("#pw-meter") != "–" {
		t.Errorf("three words: output %q, meter %q", p.value("#pw-output"), p.text("#pw-meter"))
	}
}

// legacyFixture is one payload written by the first release.
type legacyFixture struct {
	File            string `json:"file"`
	Password        string `json:"password"`
	PlaintextBase64 string `json:"plaintextBase64"`
	Filename        string `json:"filename"`
}

func TestEncryption(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/encryption-decryption/")
	const secret = "Meet me at the old bridge at noon. Ünïcödé, 日本語, 🌉"
	const passphrase = "correct horse battery staple"

	var attributes struct {
		Type         string `json:"type"`
		Autocomplete string `json:"autocomplete"`
		Accept       string `json:"accept"`
	}
	p.run(&attributes, `() => ({
		type: document.getElementById('enc-password').type,
		autocomplete: document.getElementById('enc-password').autocomplete,
		accept: document.getElementById('enc-open-input').accept,
	})`)
	if attributes.Type != "password" || attributes.Autocomplete != "new-password" || attributes.Accept != ".lue,.enc,.txt" {
		t.Errorf("the form: %+v", attributes)
	}

	// Without a password nothing happens.
	p.fill("#enc-text", secret)
	p.click("#enc-text-encrypt")
	if message, kind := p.status("#enc-status"); message != "Enter a password first." || kind != "error" {
		t.Errorf("no password: %q (%s)", message, kind)
	}

	// The browser encrypts (default: LUE2, AES-256-GCM + Argon2id); the Go engine reads it.
	// While the key is being derived, nothing else can be started.
	p.fill("#enc-password", passphrase)
	p.click("#enc-text-encrypt")
	var busy bool
	p.run(&busy, `() => ['enc-text-encrypt', 'enc-text-decrypt'].every((id) => document.getElementById(id).disabled)
		&& ['enc-file-drop', 'enc-open-drop'].every((id) => document.getElementById(id).getAttribute('aria-disabled') === 'true')`)
	if !busy {
		t.Error("the controls stay enabled while the key is derived")
	}
	if message, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("encrypting: %q (%s)", message, kind)
	}
	p.run(&busy, `() => document.getElementById('enc-text-encrypt').disabled || document.getElementById('enc-file-drop').hasAttribute('aria-disabled')`)
	if busy {
		t.Error("the controls stay disabled after the work is done")
	}
	sealed := p.value("#enc-result")
	if opened, err := envelopev2.DecryptAuto([]byte(sealed), envelopev2.DecryptV2Options{Password: passphrase}); err != nil || string(opened.Plaintext) != secret || opened.Meta.Format != envelope.MagicV2 || opened.Meta.KDF != "Argon2id" {
		t.Errorf("the Go engine reads %+v, %v from what the browser wrote", opened, err)
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || !envelopev2.IsEnvelopeV2(raw) {
		t.Fatalf("the result is not a LUE2 envelope: %v", err)
	}

	// The Go engine encrypts LUE1; the browser reads it via Web Crypto fast path.
	const reply = "Written by the Go engine: grüße, 世界 🌍"
	fromGo, err := envelope.EncryptText(reply, passphrase)
	if err != nil {
		t.Fatal(err)
	}
	p.wasmCalls()
	p.fill("#enc-text", fromGo)
	p.click("#enc-text-decrypt")
	if message, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(message, "Decrypted") || !strings.Contains(message, "LUE1") {
		t.Fatalf("decrypting LUE1: %q (%s)", message, kind)
	}
	if got := p.value("#enc-result"); got != reply {
		t.Errorf("the browser reads %q from what the Go engine wrote", got)
	}
	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("LUE1 Web Crypto fast path was passed over: %v", calls)
	}

	// The wrong password is an error, and the previous result is not left
	// standing next to it.
	p.fill("#enc-password", "not the password")
	p.click("#enc-text-decrypt")
	if message, kind := p.waitStatus("#enc-status"); kind != "error" || !strings.Contains(message, "wrong password") {
		t.Errorf("wrong password: %q (%s)", message, kind)
	}
	if got := p.value("#enc-result"); got != "" {
		t.Errorf("after a failed decryption the result still shows %q", got)
	}
	p.fill("#enc-text", "this was never encrypted")
	p.click("#enc-text-decrypt")
	if message, kind := p.waitStatus("#enc-status"); kind != "error" {
		t.Errorf("text that is no envelope: %q (%s)", message, kind)
	}

	// What the first release wrote is still readable. It goes through the
	// Go module: browsers cannot do all of it (AES-192, for one).
	legacyDir := repoFile("pkg", "tools", "envelope", "testdata", "legacy_v1")
	var fixtures []legacyFixture
	if err := json.Unmarshal(readFile(t, filepath.Join(legacyDir, "fixtures.json")), &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) < 4 {
		t.Fatalf("only %d fixtures of the first release", len(fixtures))
	}
	for _, fixture := range fixtures {
		payload := strings.TrimSpace(string(readFile(t, filepath.Join(legacyDir, fixture.File))))
		want, err := base64.StdEncoding.DecodeString(fixture.PlaintextBase64)
		if err != nil {
			t.Fatal(err)
		}
		p.wasmCalls()
		p.fill("#enc-password", fixture.Password)
		p.fill("#enc-text", payload)
		if fixture.Filename == "" {
			p.click("#enc-text-decrypt")
			if message, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(message, "earlier version") {
				t.Errorf("%s: %q (%s)", fixture.File, message, kind)
			}
			if got := p.value("#enc-result"); got != string(want) {
				t.Errorf("%s: decrypted to %q, want %q", fixture.File, got, want)
			}
		} else {
			// The payload holds a file: it is saved under its own name.
			name, data := p.download(func() { p.click("#enc-text-decrypt") })
			if name != fixture.Filename || !bytes.Equal(data, want) {
				t.Errorf("%s: saved %d bytes as %q, want %d bytes as %q", fixture.File, len(data), name, len(want), fixture.Filename)
			}
			p.waitStatus("#enc-status")
		}
		if calls := p.wasmCalls(); len(calls) != 1 || calls[0].Action != "decryptLegacy" || !calls[0].Transferred {
			t.Errorf("%s: the module was called with %+v, want one decryptLegacy", fixture.File, calls)
		}
	}

	// Files. Encrypting saves name.lue (LUE2); opening that gives the name back.
	original := noise(1<<20 + 17)
	p.fill("#enc-password", passphrase)
	p.click("#enc-tab-file-tab")
	name, sealedFile := p.download(func() { p.choose("#enc-file-drop", tempFile(t, "report.pdf", original)) })
	if message, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(message, "report.pdf.lue") {
		t.Errorf("encrypting a file: %q (%s)", message, kind)
	}
	if opened, err := envelopev2.DecryptAuto(sealedFile, envelopev2.DecryptV2Options{Password: passphrase}); name != "report.pdf.lue" || err != nil || !bytes.Equal(opened.Plaintext, original) {
		t.Errorf("the browser saved %q, which the Go engine opens with %v", name, err)
	}
	p.click("#enc-tab-open-tab")
	name, opened := p.download(func() { p.choose("#enc-open-drop", tempFile(t, "report.pdf.lue", sealedFile)) })
	if name != "report.pdf" || !bytes.Equal(opened, original) {
		t.Errorf("opening report.pdf.lue saved %d bytes as %q", len(opened), name)
	}
	p.waitStatus("#enc-status")

	// A LUE1 file from the Go engine, and an envelope kept as text in a file.
	fromGoFile, err := envelope.Encrypt(original[:4096], passphrase)
	if err != nil {
		t.Fatal(err)
	}
	name, opened = p.download(func() { p.choose("#enc-open-drop", tempFile(t, "backup.bin", fromGoFile)) })
	if name != "decrypted-backup.bin" || !bytes.Equal(opened, original[:4096]) {
		t.Errorf("opening a LUE1 file of the Go engine saved %d bytes as %q", len(opened), name)
	}
	p.waitStatus("#enc-status")
	name, opened = p.download(func() { p.choose("#enc-open-drop", tempFile(t, "message.txt", []byte(sealed+"\n"))) })
	if name != "decrypted-message.txt" || string(opened) != secret {
		t.Errorf("opening a LUE2 envelope saved as text gave %q as %q", opened, name)
	}
	p.waitStatus("#enc-status")

	// A file of the first release, under the name it had then.
	for _, fixture := range fixtures {
		if fixture.Filename == "" {
			continue
		}
		want, _ := base64.StdEncoding.DecodeString(fixture.PlaintextBase64)
		p.fill("#enc-password", fixture.Password)
		name, opened = p.download(func() { p.choose("#enc-open-drop", filepath.Join(legacyDir, fixture.File)) })
		if message, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(message, "earlier version") {
			t.Errorf("%s as a file: %q (%s)", fixture.File, message, kind)
		}
		if name != fixture.Filename || !bytes.Equal(opened, want) {
			t.Errorf("%s as a file: saved %d bytes as %q", fixture.File, len(opened), name)
		}
	}

	// Anything else is refused in plain words.
	p.choose("#enc-open-drop", tempFile(t, "holiday.jpg", noise(2048)))
	if message, kind := p.waitStatus("#enc-status"); kind != "error" || !strings.Contains(message, "not encrypted with LibreUtils") {
		t.Errorf("a file that is no envelope: %q (%s)", message, kind)
	}
}

// waitScrubbed waits until the metadata scrubber has finished with what was
// dropped. One file is reported by its result card and leaves the status line
// empty; several are summed up in the status line.
func (p *page) waitScrubbed() {
	p.t.Helper()
	p.waitFor(2*time.Minute, "the scrubber to finish", `() => {
		if (document.getElementById('ms-drop').getAttribute('aria-disabled') === 'true') return false;
		const text = document.querySelector('#ms-status').textContent;
		return (text !== '' && !text.endsWith('…')) || !document.getElementById('ms-single').hidden;
	}`)
}

// queueRow is one row of the compact metadata scrubber summary table.
type queueRow struct {
	Name        string `json:"name"`
	Format      string `json:"format"`
	State       string `json:"state"`
	Stripped    string `json:"stripped"`
	HasDownload bool   `json:"hasDownload"`
}

// inspectorView is the focused metadata inspector state as shown on screen.
type inspectorView struct {
	Name     string      `json:"name"`
	Pill     string      `json:"pill"`
	Headline string      `json:"headline"`
	Button   string      `json:"button"`
	InDialog bool        `json:"inDialog"`
	Entries  [][3]string `json:"entries"`
	Warnings []string    `json:"warnings"`
	Kept     []string    `json:"kept"`
}

func makeE2EDOCX(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"_rels/.rels":         `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"docProps/core.xml":   `<?xml version="1.0"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Board Briefing</dc:title><dc:creator>Alice Executive</dc:creator></cp:coreProperties>`,
		"docProps/app.xml":    `<?xml version="1.0"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Company>Acme Secret Corp</Company></Properties>`,
		"word/document.xml":   `<w:document>Clean body text</w:document>`,
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEncryptionV2Features(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/encryption-decryption/")

	// 1. XChaCha20-Poly1305 + Argon2id + ASCII Armor.
	p.set("#enc-cipher", "xchacha20-poly1305")
	p.set("#enc-key-mode", "password")
	p.set("#enc-kdf", "argon2id")
	p.set("#enc-output-format", "armor")
	p.fill("#enc-password", "argon2-xchacha-passphrase")
	const armorPlain = "XChaCha20 + Argon2id ASCII Armor payload — こんにちは 🔐"
	p.fill("#enc-text", armorPlain)
	tArgon := time.Now()
	p.click("#enc-text-encrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("XChaCha20+Argon2id+Armor encrypt: %q (%s)", msg, kind)
	}
	t.Logf("Argon2id (t=3, 32 MiB, p=1) + XChaCha20-Poly1305 encrypt in TinyGo WASM: %v", time.Since(tArgon).Round(time.Millisecond))
	armored := p.value("#enc-result")
	if !strings.HasPrefix(armored, envelope.ArmorHeader+"\n") || !strings.HasSuffix(armored, "\n"+envelope.ArmorFooter) {
		t.Fatalf("output is not ASCII armor:\n%s", armored)
	}
	if res, err := envelopev2.DecryptAuto([]byte(armored), envelopev2.DecryptV2Options{Password: "argon2-xchacha-passphrase"}); err != nil || string(res.Plaintext) != armorPlain {
		t.Fatalf("Go engine decrypt of armored XChaCha20+Argon2id: %+v, %v", res, err)
	}
	p.fill("#enc-text", armored)
	p.click("#enc-text-decrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(msg, "XChaCha20-Poly1305") || !strings.Contains(msg, "Argon2id") {
		t.Fatalf("XChaCha20+Argon2id+Armor decrypt: %q (%s)", msg, kind)
	}
	if got := p.value("#enc-result"); got != armorPlain {
		t.Errorf("armored decrypt got %q, want %q", got, armorPlain)
	}
	if badge := p.text("#enc-detected"); !strings.Contains(badge, "XChaCha20-Poly1305") || !strings.Contains(badge, "Argon2id") {
		t.Errorf("detected badge = %q", badge)
	}

	// 2. AES-256-GCM + Raw Hex Key (Generate Random Key + Download .key) + AAD.
	p.set("#enc-cipher", "aes-256-gcm")
	p.set("#enc-key-mode", "raw")
	p.set("#enc-raw-key-format", "hex")
	p.set("#enc-output-format", "base64url")
	p.click("#enc-raw-key-generate")
	genKeyHex := p.value("#enc-raw-key")
	genKeyBytes, err := hex.DecodeString(genKeyHex)
	if err != nil || len(genKeyBytes) != 32 {
		t.Fatalf("generated raw hex key invalid: %q (%v)", genKeyHex, err)
	}
	keyFileName, keyFileBytes := p.download(func() { p.click("#enc-raw-key-download") })
	if keyFileName != "libreutils-aes-256-gcm.key" || !bytes.Equal(keyFileBytes, genKeyBytes) {
		t.Errorf("downloaded key file = %q (%d bytes), want 32 matching bytes", keyFileName, len(keyFileBytes))
	}

	// Open collapsible AAD panel and supply context AAD.
	p.click("#enc-aad-details > summary")
	p.fill("#enc-aad", "invoice-2026-Q4")
	const rawPlain = "AES-256-GCM with raw key and AAD"
	p.fill("#enc-text", rawPlain)
	p.click("#enc-text-encrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("Raw key + AAD encrypt: %q (%s)", msg, kind)
	}
	b64url := p.value("#enc-result")
	p.fill("#enc-text", b64url)
	p.click("#enc-text-decrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(msg, "Raw key") || !strings.Contains(msg, "AAD") {
		t.Fatalf("Raw key + AAD decrypt: %q (%s)", msg, kind)
	}
	if got := p.value("#enc-result"); got != rawPlain {
		t.Errorf("Raw key + AAD decrypt got %q, want %q", got, rawPlain)
	}
	// Wrong AAD must be rejected.
	p.fill("#enc-aad", "tampered-aad")
	p.click("#enc-text-decrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "error" {
		t.Errorf("wrong AAD was accepted: %q (%s)", msg, kind)
	}

	// Raw + IV detached mode with AAD.
	p.fill("#enc-aad", "detached-aad")
	p.set("#enc-output-format", "raw")
	p.set("#enc-raw-nonce-format", "hex")
	p.fill("#enc-raw-nonce", "")
	p.fill("#enc-text", "detached interop payload")
	p.click("#enc-text-encrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("Raw+IV encrypt: %q (%s)", msg, kind)
	}
	ivHex := p.value("#enc-raw-nonce")
	ctHex := p.value("#enc-result")
	ivBytes, err1 := hex.DecodeString(ivHex)
	ctBytes, err2 := hex.DecodeString(ctHex)
	if err1 != nil || err2 != nil || len(ivBytes) != 12 {
		t.Fatalf("Raw+IV outputs invalid: iv=%q ct=%q", ivHex, ctHex)
	}
	if plainGo, err := envelopev2.DecryptRaw(ctBytes, genKeyBytes, ivBytes, []byte("detached-aad"), envelopev2.CipherAES256GCM); err != nil || string(plainGo) != "detached interop payload" {
		t.Fatalf("Go DecryptRaw mismatch: %q, %v", plainGo, err)
	}
	p.fill("#enc-text", ctHex)
	p.click("#enc-text-decrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("Raw+IV decrypt: %q (%s)", msg, kind)
	}
	if got := p.value("#enc-result"); got != "detached interop payload" {
		t.Errorf("Raw+IV decrypt got %q", got)
	}

	// 3. scrypt in TinyGo WASM (verify zero OOM / clean round-trip).
	p.fill("#enc-aad", "")
	p.set("#enc-cipher", "chacha20-poly1305")
	p.set("#enc-key-mode", "password")
	p.set("#enc-kdf", "scrypt")
	p.set("#enc-output-format", "hex")
	p.fill("#enc-password", "scrypt-wasm-password")
	const scryptPlain = "ChaCha20-Poly1305 + scrypt N=32768 in TinyGo WASM"
	p.fill("#enc-text", scryptPlain)
	tScrypt := time.Now()
	p.click("#enc-text-encrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("scrypt encrypt: %q (%s)", msg, kind)
	}
	t.Logf("scrypt (N=32768, r=8, p=1) + ChaCha20-Poly1305 encrypt in TinyGo WASM: %v", time.Since(tScrypt).Round(time.Millisecond))
	hexEnv := p.value("#enc-result")
	if !strings.HasPrefix(hexEnv, "4c554532") {
		t.Fatalf("hex envelope prefix wrong: %q", hexEnv[:min(16, len(hexEnv))])
	}
	p.fill("#enc-text", hexEnv)
	p.click("#enc-text-decrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(msg, "ChaCha20-Poly1305") || !strings.Contains(msg, "scrypt") {
		t.Fatalf("scrypt decrypt: %q (%s)", msg, kind)
	}
	if got := p.value("#enc-result"); got != scryptPlain {
		t.Errorf("scrypt decrypt got %q, want %q", got, scryptPlain)
	}

	// 4. Keyfile mode (HKDF-SHA256 for arbitrary size, direct for exact 32-byte keyfile).
	p.set("#enc-cipher", "aes-256-gcm")
	p.set("#enc-key-mode", "keyfile")
	p.set("#enc-output-format", "base64")
	arbKeyfile := tempFile(t, "my-secret-keyfile.bin", bytes.Repeat([]byte("entropy-bytes"), 16))
	p.choose("#enc-keyfile-drop", arbKeyfile)
	p.wait("keyfile info", `() => document.getElementById('enc-keyfile-info').textContent.includes('my-secret-keyfile.bin') && document.getElementById('enc-keyfile-info').textContent.includes('HKDF-SHA256')`)
	p.fill("#enc-text", "keyfile hkdf message")
	p.click("#enc-text-encrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("keyfile encrypt: %q (%s)", msg, kind)
	}
	kfEnv := p.value("#enc-result")
	p.fill("#enc-text", kfEnv)
	p.click("#enc-text-decrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(msg, "HKDF-SHA256") {
		t.Fatalf("keyfile decrypt: %q (%s)", msg, kind)
	}
	if got := p.value("#enc-result"); got != "keyfile hkdf message" {
		t.Errorf("keyfile decrypt got %q", got)
	}

	// Exact 32-byte .key file downloaded earlier is used directly.
	exactKeyfile := tempFile(t, "exact.key", genKeyBytes)
	p.choose("#enc-keyfile-drop", exactKeyfile)
	p.wait("exact keyfile info", `() => document.getElementById('enc-keyfile-info').textContent.includes('exact.key') && document.getElementById('enc-keyfile-info').textContent.includes('used directly')`)
	p.fill("#enc-text", "direct keyfile message")
	p.click("#enc-text-encrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" {
		t.Fatalf("exact keyfile encrypt: %q (%s)", msg, kind)
	}
	exactEnv := p.value("#enc-result")
	p.fill("#enc-text", exactEnv)
	p.click("#enc-text-decrypt")
	if msg, kind := p.waitStatus("#enc-status"); kind != "ok" || !strings.Contains(msg, "Keyfile (direct)") {
		t.Fatalf("exact keyfile decrypt: %q (%s)", msg, kind)
	}
	if got := p.value("#enc-result"); got != "direct keyfile message" {
		t.Errorf("exact keyfile decrypt got %q", got)
	}
}

func TestMetadataScrubber(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/metadata-scrubber/")
	golden := repoFile("pkg", "tools", "metadatascrubber", "testdata", "golden")
	docxBytes := makeE2EDOCX(t)
	docxPath := tempFile(t, "briefing.docx", docxBytes)

	rows := func() map[string]queueRow {
		var list []queueRow
		p.run(&list, `() => Array.from(document.querySelectorAll('#ms-results tr.ms-row'), (tr) => ({
			name: tr.querySelector('.ms-file-name').textContent,
			format: tr.querySelector('.ms-format').textContent,
			state: tr.dataset.state,
			stripped: tr.children[3].textContent,
			hasDownload: Array.from(tr.querySelectorAll('button')).some((b) => b.textContent === 'Download'),
		}))`)
		byName := map[string]queueRow{}
		for _, r := range list {
			byName[r.Name] = r
		}
		return byName
	}

	dialogOpen := func() bool {
		var open bool
		p.run(&open, `() => document.getElementById('ms-dialog').open`)
		return open
	}
	closeDialog := func() {
		if dialogOpen() {
			p.press("Escape")
			p.wait("the dialog to close", `() => !document.getElementById('ms-dialog').open`)
		}
	}
	inspect := func(name string) inspectorView {
		closeDialog()
		btn := p.find(`(name) => Array.from(document.querySelectorAll('#ms-results tr.ms-row'))
			.find((tr) => tr.querySelector('.ms-file-name').textContent === name)?.querySelector('.ms-file-btn')`, name)
		p.click(btn)
		p.wait("the inspector dialog to open", `() => document.getElementById('ms-dialog').open`)
		var v inspectorView
		p.run(&v, `() => ({
			name: document.getElementById('ms-inspector-name').textContent,
			pill: document.getElementById('ms-inspector-pill').hidden ? '' : document.getElementById('ms-inspector-pill').textContent,
			headline: document.getElementById('ms-inspector-status').hidden ? '' : document.getElementById('ms-inspector-status').textContent,
			inDialog: document.getElementById('ms-dialog').open && document.getElementById('ms-dialog').contains(document.getElementById('ms-inspector')),
			button: document.getElementById('ms-inspector-download').hidden ? '' : document.getElementById('ms-inspector-download').textContent,
			entries: Array.from(document.querySelectorAll('#ms-inspector-tbody tr'), (tr) => [
				tr.children[0].textContent, tr.children[1].textContent, tr.children[2].textContent,
			]),
			warnings: Array.from(document.querySelectorAll('#ms-inspector-warnings li'), (li) => li.textContent),
			kept: Array.from(document.querySelectorAll('#ms-inspector-kept li'), (li) => li.textContent),
		})`)
		return v
	}

	// Eight files at once across images, video, audio, PDF and DOCX.
	batch := []string{
		filepath.Join(golden, "photo-camera.jpg"),
		filepath.Join(golden, "photo-clean.jpg"),
		filepath.Join(golden, "screenshot-text.png"),
		filepath.Join(golden, "photo-phone.webp"),
		filepath.Join(golden, "clip-phone.mp4"),
		filepath.Join(golden, "interview-tagged.mp3"),
		filepath.Join(golden, "scan-edited-twice.pdf"),
		docxPath,
	}
	p.choose("#ms-drop", batch...)
	message, kind := p.waitStatus("#ms-status")
	if message != "Done: 6 files cleaned, 1 file had nothing to remove, 1 file only partly cleaned." {
		t.Errorf("summary %q", message)
	}
	// Trouble with any file is never reported in green.
	if kind != "warn" {
		t.Errorf("the summary is shown as %q, want a warning", kind)
	}

	shown := rows()
	if len(shown) != 8 {
		t.Fatalf("%d queue rows, want 8: %v", len(shown), slices.Collect(maps.Keys(shown)))
	}
	if agg := p.text("#ms-aggregate"); !strings.Contains(agg, "8 files") || !strings.Contains(agg, "1 partial") || !strings.Contains(agg, "metadata fields removed") {
		t.Errorf("aggregate bar = %q", agg)
	}
	// Compact queue stays bounded in height (no infinite vertical wall).
	var wrapHeight float64
	p.run(&wrapHeight, `() => document.querySelector('.ms-table-wrap').getBoundingClientRect().height`)
	if wrapHeight > 420 {
		t.Errorf("queue table height = %.0f px, want compact <= 420 px", wrapHeight)
	}

	// Inspect photo-camera.jpg: exact decoded GPS, camera model, author, and kept Orientation/ICC.
	cam := inspect("photo-camera.jpg")
	if !cam.InDialog || cam.Pill != "" || cam.Headline != "" {
		t.Errorf("photo-camera.jpg inspector: %+v", cam)
	}
	hasEntry := func(entries [][3]string, substr string) bool {
		return slices.ContainsFunc(entries, func(e [3]string) bool {
			return strings.Contains(e[0]+" "+e[1]+" "+e[2], substr)
		})
	}
	for _, want := range []string{"51.500700° N, 0.124600° W", "X100 Mark II", "Jane Example"} {
		if !hasEntry(cam.Entries, want) {
			t.Errorf("photo-camera.jpg inspector lacks %q in %v", want, cam.Entries)
		}
	}
	if !slices.ContainsFunc(cam.Kept, func(s string) bool { return strings.Contains(s, "Rotate 90° CW") }) {
		t.Errorf("photo-camera.jpg kept list lacks Orientation detail: %v", cam.Kept)
	}

	// Only a long list earns the filter; this one has more than six entries.
	if len(cam.Entries) <= 6 {
		t.Fatalf("photo-camera.jpg has %d entries, want more than 6 for the filter", len(cam.Entries))
	}
	p.fill("#ms-inspector-filter", "GPS")
	var filteredCount int
	p.run(&filteredCount, `() => document.querySelectorAll('#ms-inspector-tbody tr').length`)
	if filteredCount != 1 {
		t.Errorf("filtering for GPS left %d rows, want 1", filteredCount)
	}

	// Inspect photo-clean.jpg.
	clean := inspect("photo-clean.jpg")
	if clean.Pill != "Already clean" || clean.Headline != "" || clean.Button != "Download a copy" {
		t.Errorf("photo-clean.jpg inspector: %+v", clean)
	}

	// Inspect briefing.docx: exact Office metadata values.
	docxView := inspect("briefing.docx")
	if shown["briefing.docx"].Format != "DOCX" || !hasEntry(docxView.Entries, "Alice Executive") || !hasEntry(docxView.Entries, "Acme Secret Corp") {
		t.Errorf("briefing.docx: row=%+v view=%+v", shown["briefing.docx"], docxView)
	}

	// Inspect scan-edited-twice.pdf: warning shown, never green.
	partial := inspect("scan-edited-twice.pdf")
	if partial.Pill != "Partial" || !strings.HasPrefix(partial.Headline, "Partially cleaned:") {
		t.Errorf("scan-edited-twice.pdf inspector: %+v", partial)
	}
	if !slices.ContainsFunc(partial.Warnings, func(s string) bool { return strings.Contains(s, "saved 2 times incrementally") }) {
		t.Errorf("scan-edited-twice.pdf warnings: %v", partial.Warnings)
	}

	// The dialog is centred over the page, holds the focus, and gives it back.
	var box struct {
		Left, Right, Top, Bottom, Width, Height float64
		Modal                                   bool
		Inside                                  bool
	}
	p.run(&box, `() => {
		const r = document.getElementById('ms-dialog').getBoundingClientRect();
		return {
			Left: r.left, Right: window.innerWidth - r.right, Top: r.top, Bottom: window.innerHeight - r.bottom,
			Width: r.width, Height: r.height,
			Modal: document.getElementById('ms-dialog').matches(':modal'),
			Inside: document.getElementById('ms-dialog').contains(document.activeElement),
		};
	}`)
	if !box.Modal || !box.Inside || box.Left < 0 || box.Top < 0 || box.Bottom < -1 || box.Height <= 0 ||
		box.Left-box.Right > 20 || box.Right-box.Left > 20 {
		t.Errorf("the inspector dialog is not a centred modal that holds the focus: %+v", box)
	}
	if p.visible("#ms-single") {
		t.Error("the single result card is shown next to the queue")
	}
	closeDialog()
	var focusedOn string
	p.run(&focusedOn, `() => document.activeElement.className`)
	if !strings.Contains(focusedOn, "ms-file-btn") && !strings.Contains(focusedOn, "btn") {
		t.Errorf("after Escape the focus is on %q, want the row that opened the dialog", focusedOn)
	}
	inspect("photo-clean.jpg")
	p.click("#ms-inspector-close")
	if dialogOpen() {
		t.Error("the Close button left the dialog open")
	}
	inspect("photo-clean.jpg")
	p.run(nil, `() => document.getElementById('ms-dialog').dispatchEvent(new MouseEvent('click', { bubbles: true }))`)
	if dialogOpen() {
		t.Error("clicking the backdrop left the dialog open")
	}

	// Individual download matches native Go output byte-for-byte.
	photoBtn := p.find(`() => Array.from(document.querySelectorAll('#ms-results tr.ms-row'))
		.find((tr) => tr.querySelector('.ms-file-name').textContent === 'photo-camera.jpg')
		?.querySelectorAll('button')[2]`)
	savedName, savedBytes := p.download(func() { p.click(photoBtn) })
	if want := readFile(t, filepath.Join(golden, "photo-camera.scrubbed.jpg")); savedName != "scrubbed-photo-camera.jpg" || !bytes.Equal(savedBytes, want) {
		t.Errorf("individual download %q (%d B) != golden (%d B)", savedName, len(savedBytes), len(want))
	}

	// Batch "Download all cleaned (.zip)" packs all 8 cleaned files cleanly.
	zipName, zipBytes := p.download(func() { p.click("#ms-download-all") })
	if zipName != "scrubbed-files.zip" {
		t.Errorf("batch download name = %q, want scrubbed-files.zip", zipName)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("batch ZIP is invalid: %v", err)
	}
	if len(zr.File) != 8 {
		t.Fatalf("batch ZIP has %d entries, want 8", len(zr.File))
	}
	wantDocx, _, err := metadatascrubber.Scrub(docxBytes)
	if err != nil {
		t.Fatal(err)
	}
	wantInZip := map[string][]byte{
		"scrubbed-photo-camera.jpg":      readFile(t, filepath.Join(golden, "photo-camera.scrubbed.jpg")),
		"scrubbed-photo-clean.jpg":       readFile(t, filepath.Join(golden, "photo-clean.scrubbed.jpg")),
		"scrubbed-scan-edited-twice.pdf": readFile(t, filepath.Join(golden, "scan-edited-twice.scrubbed.pdf")),
		"scrubbed-briefing.docx":         wantDocx,
	}
	for _, f := range zr.File {
		want, ok := wantInZip[f.Name]
		if !ok {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("ZIP entry %s differs (%d vs %d B)", f.Name, len(got), len(want))
		}
	}

	// File handles went directly to the worker with zero main-thread ArrayBuffer copy.
	calls := p.wasmCalls()
	if len(calls) != 8 || slices.ContainsFunc(calls, func(call wasmCall) bool {
		return call.Module != "metadata-scrubber" || call.Action != "scrub" || call.Bytes != 0
	}) {
		t.Errorf("worker calls = %+v, want 8 zero-copy File handle scrubs", calls)
	}

	// An unsupported file is an error row, in red, with no download button and no crash.
	p.choose("#ms-drop", tempFile(t, "notes.txt", []byte("plain text has no metadata to speak of")))
	if message, kind := p.waitStatus("#ms-status"); message != "Done: 1 file could not be processed." || kind != "error" {
		t.Errorf("unsupported file: %q (%s)", message, kind)
	}
	if failed := rows()["notes.txt"]; failed.State != "error" || failed.HasDownload {
		t.Errorf("unsupported file row: %+v", failed)
	}

	p.click("#ms-clear")
	if left := rows(); len(left) != 0 || p.visible("#ms-clear") || p.visible("#ms-summary-panel") || p.visible("#ms-inspector") || p.visible("#ms-single") {
		t.Errorf("after clearing, %d rows remain or panels still visible", len(left))
	}
}

// One file is one result card: no queue, no dialog, no second status.
func TestMetadataScrubberSingleFile(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/metadata-scrubber/")
	golden := repoFile("pkg", "tools", "metadatascrubber", "testdata", "golden")
	p.choose("#ms-drop", filepath.Join(golden, "photo-camera.jpg"))
	p.waitScrubbed()

	if p.visible("#ms-summary-panel") || p.visible("#ms-download-all") || p.visible("#ms-inspector-close") {
		t.Error("a single file shows the queue")
	}
	if !p.visible("#ms-single") || p.text("#ms-inspector-name") != "photo-camera.jpg" {
		t.Errorf("the result card is not shown for the file: %q", p.text("#ms-inspector-name"))
	}
	if message, _ := p.status("#ms-status"); message != "" {
		t.Errorf("the status line repeats the result: %q", message)
	}
	if p.visible("#ms-inspector-pill") || p.visible("#ms-inspector-status") {
		t.Error("a plainly cleaned file carries a pill or a banner")
	}
	if meta := p.text("#ms-inspector-meta"); !strings.HasPrefix(meta, "JPEG · ") || !strings.HasSuffix(meta, " cleared") {
		t.Errorf("the result card meta line is %q", meta)
	}
	var texts struct {
		Cleaned int  `json:"cleaned"`
		Buttons int  `json:"buttons"`
		Rows    int  `json:"rows"`
		Filter  bool `json:"filter"`
		Kept    bool `json:"kept"`
	}
	p.run(&texts, `() => {
		const visibleText = (needle) => Array.from(document.querySelectorAll('main *'))
			.filter((n) => n.children.length === 0 && n.getClientRects().length > 0 && n.textContent.includes(needle)).length;
		return {
			cleaned: visibleText('Cleaned') + visibleText('CLEANED') + visibleText('1 cleaned'),
			buttons: Array.from(document.querySelectorAll('button')).filter((b) => b.getClientRects().length > 0 && b.textContent.startsWith('Download')).length,
			rows: document.querySelectorAll('#ms-inspector-tbody tr').length,
			filter: !document.getElementById('ms-inspector-filter-wrap').hidden,
			kept: document.querySelectorAll('#ms-inspector-kept li').length > 0,
		};
	}`)
	if texts.Cleaned != 0 || texts.Buttons != 1 || texts.Rows == 0 || !texts.Kept {
		t.Errorf("single result card: %+v", texts)
	}
	if texts.Filter != (texts.Rows > 6) {
		t.Errorf("the filter is shown=%v with %d rows, want it only above 6", texts.Filter, texts.Rows)
	}

	// A second file turns the card into a queue.
	p.choose("#ms-drop", filepath.Join(golden, "photo-clean.jpg"))
	p.waitScrubbed()
	if p.visible("#ms-single") || !p.visible("#ms-summary-panel") {
		t.Error("two files do not show the queue alone")
	}
}

func TestMetadataScrubberStreaming(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/metadata-scrubber/")
	golden := repoFile("pkg", "tools", "metadatascrubber", "testdata", "golden")

	// Build minimal valid FLAC and MKV inputs with real metadata so all 4
	// streaming containers (MP4, WAV, FLAC, MKV) are verified byte-for-byte.
	var flacBuf bytes.Buffer
	flacBuf.WriteString("fLaC")
	flacBuf.Write([]byte{0x00, 0x00, 0x00, 34})
	flacBuf.Write(bytes.Repeat([]byte{0x42}, 34))
	vc := []byte{
		6, 0, 0, 0, 'l', 'i', 'b', 'F', 'L', 'C',
		1, 0, 0, 0, 12, 0, 0, 0, 'A', 'R', 'T', 'I', 'S', 'T', '=', 'A', 'l', 'i', 'c', 'e',
	}
	flacBuf.Write([]byte{0x84, 0x00, 0x00, byte(len(vc))})
	flacBuf.Write(vc)
	flacBuf.Write([]byte{0xFF, 0xF8, 0x69, 0x18, 0xDE, 0xAD, 0xBE, 0xEF})
	flacIn := flacBuf.Bytes()
	flacWant, _, err := metadatascrubber.Scrub(flacIn)
	if err != nil {
		t.Fatal(err)
	}

	ebmlEl := func(id uint32, body []byte) []byte {
		var b bytes.Buffer
		switch {
		case id <= 0xFF:
			b.WriteByte(byte(id))
		case id <= 0xFFFF:
			b.Write([]byte{byte(id >> 8), byte(id)})
		case id <= 0xFFFFFF:
			b.Write([]byte{byte(id >> 16), byte(id >> 8), byte(id)})
		default:
			b.Write([]byte{byte(id >> 24), byte(id >> 16), byte(id >> 8), byte(id)})
		}
		b.WriteByte(byte(0x80 | len(body)))
		b.Write(body)
		return b.Bytes()
	}
	mkvIn := bytes.Join([][]byte{
		ebmlEl(0x1A45DFA3, ebmlEl(0x4282, []byte("matroska"))),
		ebmlEl(0x18538067, bytes.Join([][]byte{
			ebmlEl(0x1549A966, bytes.Join([][]byte{
				ebmlEl(0x7BA9, []byte("Secret Video")),
				ebmlEl(0x5741, []byte("OBS Studio")),
			}, nil)),
			ebmlEl(0x1F43B675, []byte("CLUSTER-BYTES-INTACT")),
		}, nil)),
	}, nil)
	mkvWant, _, err := metadatascrubber.Scrub(mkvIn)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name      string
		filename  string
		inBytes   []byte
		wantBytes []byte
	}{
		{"mp4", "clip-phone.mp4", readFile(t, filepath.Join(golden, "clip-phone.mp4")), readFile(t, filepath.Join(golden, "clip-phone.scrubbed.mp4"))},
		{"wav", "interview-broadcast.wav", readFile(t, filepath.Join(golden, "interview-broadcast.wav")), readFile(t, filepath.Join(golden, "interview-broadcast.scrubbed.wav"))},
		{"flac", "tape.flac", flacIn, flacWant},
		{"mkv", "meeting.mkv", mkvIn, mkvWant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out struct {
				Streamed bool   `json:"streamed"`
				Format   string `json:"format"`
				Entries  int    `json:"entries"`
				DataB64  string `json:"dataB64"`
			}
			p.run(&out, `async (b64, name) => {
				const raw = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
				const file = new File([raw], name);
				const res = await window.libreutils.lu.callWasm('metadata-scrubber', 'scrub', [file, { streamThreshold: 1 }]);
				const buf = new Uint8Array(await res.blob.arrayBuffer());
				let bin = '';
				for (let i = 0; i < buf.length; i++) bin += String.fromCharCode(buf[i]);
				return {
					streamed: Boolean(res.report.streamed),
					format: res.report.format,
					entries: (res.report.entries || []).length,
					dataB64: btoa(bin),
				};
			}`, base64.StdEncoding.EncodeToString(tc.inBytes), tc.filename)
			if !out.Streamed || out.Format != tc.name || out.Entries == 0 {
				t.Errorf("streaming %s: streamed=%v format=%q entries=%d", tc.name, out.Streamed, out.Format, out.Entries)
			}
			gotBytes, err := base64.StdEncoding.DecodeString(out.DataB64)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotBytes, tc.wantBytes) {
				t.Errorf("streamed %s output (%d B) differs from native Go output (%d B)", tc.name, len(gotBytes), len(tc.wantBytes))
			}
		})
	}
}

// Files can also be dropped on a dropzone, or chosen from the keyboard.
func TestDropzone(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/metadata-scrubber/")
	photo := repoFile("pkg", "tools", "metadatascrubber", "testdata", "golden", "photo-camera.jpg")

	var drag struct {
		Highlight []bool `json:"highlight"`
		Allowed   bool   `json:"allowed"`
	}
	p.run(&drag, `(encoded) => {
		const zone = document.getElementById('ms-drop');
		const child = zone.firstElementChild;
		const transfer = new DataTransfer();
		transfer.items.add(new File([Uint8Array.from(atob(encoded), (char) => char.charCodeAt(0))], 'dropped.jpg', { type: 'image/jpeg' }));
		const fire = (type, target) => target.dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer: transfer }));
		const lit = () => zone.classList.contains('dragover');
		const highlight = [];
		fire('dragenter', zone); highlight.push(lit());
		// Moving on to a child of the zone leaves the zone and enters the
		// child: the highlight must not flicker off.
		fire('dragenter', child); fire('dragleave', zone); highlight.push(lit());
		const allowed = !fire('dragover', child);
		fire('dragleave', child); highlight.push(lit());
		fire('dragenter', zone); fire('drop', zone); highlight.push(lit());
		return { highlight, allowed };
	}`, base64.StdEncoding.EncodeToString(readFile(t, photo)))
	if !slices.Equal(drag.Highlight, []bool{true, true, false, false}) || !drag.Allowed {
		t.Errorf("dragging over the zone: highlighted %v (want on, on, off, off); dropping allowed: %v", drag.Highlight, drag.Allowed)
	}
	p.waitScrubbed()
	if message, _ := p.status("#ms-status"); message != "" {
		t.Errorf("after dropping one file the status line says %q, want the result card alone", message)
	}
	// The foot of the zone names what was dropped, and its size.
	if got, want := p.text("#ms-drop .dropzone-file"), "dropped.jpg"+formatSize(len(readFile(t, photo))); got != want {
		t.Errorf("the dropzone names %q, want %q", got, want)
	}

	// The zone is a button for the keyboard: Enter and Space open the file
	// chooser, once each.
	for _, key := range []string{"Enter", " "} {
		p.run(nil, `() => document.getElementById('ms-drop').focus()`)
		for len(p.choosers) > 0 {
			<-p.choosers
		}
		p.press(key)
		p.wait("the file chooser", `() => true`)
		select {
		case node := <-p.choosers:
			p.cmd("DOM.setFileInputFiles", map[string]any{"files": []string{mustAbs(t, photo)}, "backendNodeId": node})
		default:
			// The chooser is reported a moment after the key.
			p.settle()
			select {
			case node := <-p.choosers:
				p.cmd("DOM.setFileInputFiles", map[string]any{"files": []string{mustAbs(t, photo)}, "backendNodeId": node})
			default:
				t.Fatalf("pressing %q on the dropzone did not open a file chooser", key)
			}
		}
		p.waitScrubbed()
		if len(p.choosers) != 0 {
			t.Errorf("pressing %q opened more than one file chooser", key)
		}
	}
	var results int
	p.run(&results, `() => document.querySelectorAll('#ms-results tr.ms-row[data-state="cleaned"]').length`)
	if results != 3 {
		t.Errorf("%d files were cleaned, want 3: one dropped, two chosen from the keyboard", results)
	}

	// Choosing the same file twice in a row works: the input is reset.
	p.choose("#ms-drop", photo)
	p.waitScrubbed()
	p.choose("#ms-drop", photo)
	p.waitScrubbed()
	p.run(&results, `() => document.querySelectorAll('#ms-results tr.ms-row[data-state="cleaned"]').length`)
	if results != 5 {
		t.Errorf("%d files were cleaned, want 5", results)
	}
}

// formatSize is lu.formatBytes for sizes below a mebibyte.
func formatSize(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}

func mustAbs(t *testing.T, path string) string {
	t.Helper()
	full, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return full
}

// Tabs follow the pattern assistive technology expects: arrow keys move
// between them, and each panel is named by its tab.
func TestTabs(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/encryption-decryption/")
	type state struct {
		Selected []string `json:"selected"`
		Shown    []string `json:"shown"`
		Focus    string   `json:"focus"`
		Stops    []string `json:"stops"`
		Named    bool     `json:"named"`
	}
	look := func() state {
		var s state
		p.run(&s, `() => {
			const tabs = Array.from(document.querySelectorAll('[role="tab"]'));
			const panels = Array.from(document.querySelectorAll('[role="tabpanel"]'));
			return {
				selected: tabs.filter((tab) => tab.getAttribute('aria-selected') === 'true').map((tab) => tab.id),
				shown: panels.filter((panel) => !panel.hidden).map((panel) => panel.id),
				focus: document.activeElement?.id ?? '',
				stops: tabs.filter((tab) => tab.tabIndex === 0).map((tab) => tab.id),
				named: panels.every((panel) => document.getElementById(panel.getAttribute('aria-labelledby'))?.getAttribute('aria-controls') === panel.id),
			};
		}`)
		return s
	}
	expect := func(when, tab string, focused bool) {
		t.Helper()
		s := look()
		panel := strings.TrimSuffix(tab, "-tab")
		if !slices.Equal(s.Selected, []string{tab}) || !slices.Equal(s.Shown, []string{panel}) || !slices.Equal(s.Stops, []string{tab}) || !s.Named {
			t.Errorf("%s: selected %v, shown %v, in the tab order %v, panels named by their tabs: %v", when, s.Selected, s.Shown, s.Stops, s.Named)
		}
		if focused && s.Focus != tab {
			t.Errorf("%s: the focus is on %q, want %q", when, s.Focus, tab)
		}
	}

	expect("at first", "enc-tab-text-tab", false)
	p.click("#enc-tab-file-tab")
	expect("after a click", "enc-tab-file-tab", false)
	p.run(nil, `() => document.getElementById('enc-tab-file-tab').focus()`)
	p.press("ArrowRight")
	expect("after the right arrow", "enc-tab-open-tab", true)
	p.press("ArrowRight")
	expect("after the right arrow on the last tab", "enc-tab-text-tab", true)
	p.press("ArrowLeft")
	expect("after the left arrow on the first tab", "enc-tab-open-tab", true)
	p.press("Home")
	expect("after Home", "enc-tab-text-tab", true)
	p.press("End")
	expect("after End", "enc-tab-open-tab", true)
}

func TestArchiveManager(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/archive-manager/")
	files := map[string][]byte{
		"notes.txt": []byte("remember the milk\n"),
		"data.bin":  noise(64 << 10),
		"photo.jpg": readFile(t, repoFile("pkg", "tools", "metadatascrubber", "testdata", "golden", "photo-clean.jpg")),
	}
	names := slices.Sorted(maps.Keys(files))
	var paths []string
	dir := t.TempDir()
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	same := func(what string, got map[string][]byte) {
		t.Helper()
		if !slices.Equal(slices.Sorted(maps.Keys(got)), names) {
			t.Errorf("%s holds %v, want %v", what, slices.Sorted(maps.Keys(got)), names)
		}
		for name, data := range got {
			if !bytes.Equal(data, files[name]) {
				t.Errorf("%s: %s has %d bytes that differ from the original %d", what, name, len(data), len(files[name]))
			}
		}
	}
	rows := func(body string) []string {
		var cells []string
		p.run(&cells, `(body) => Array.from(document.querySelectorAll(body + ' tr'), (row) => row.cells[0].textContent)`, body)
		return cells
	}

	// Create: pack three files in ZIP, TAR.GZ, TAR.ZST, TAR.XZ and TAR.BZ2,
	// reading the results back with Go's own readers.
	p.click("#am-tab-create-tab")
	p.choose("#am-add-drop", paths...)
	if got := p.text("#am-queue-summary"); !strings.HasPrefix(got, "3 files, ") {
		t.Errorf("the queue says %q", got)
	}
	p.fill("#am-name", "backup")

	p.set("#am-format", "zip")
	name, zipped := p.download(func() { p.click("#am-create") })
	if message, kind := p.waitStatus("#am-status"); kind != "ok" || !strings.HasPrefix(message, "Created backup.zip") {
		t.Errorf("creating a ZIP: %q (%s)", message, kind)
	}
	reader, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if name != "backup.zip" || err != nil {
		t.Fatalf("the browser saved %q, which Go reads with %v", name, err)
	}
	unzipped := map[string][]byte{}
	for _, entry := range reader.File {
		content, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		if unzipped[entry.Name], err = io.ReadAll(content); err != nil {
			t.Fatal(err)
		}
	}
	same("backup.zip", unzipped)

	p.set("#am-format", "tar.gz")
	name, tarball := p.download(func() { p.click("#am-create") })
	p.waitStatus("#am-status")
	inflated, err := gzip.NewReader(bytes.NewReader(tarball))
	if name != "backup.tar.gz" || err != nil {
		t.Fatalf("the browser saved %q, which Go reads with %v", name, err)
	}
	same("backup.tar.gz", untar(t, inflated))

	for _, format := range []string{"tar.zst", "tar.xz", "tar.bz2"} {
		p.set("#am-format", format)
		name, packed := p.download(func() { p.click("#am-create") })
		p.waitStatus("#am-status")
		if name != "backup."+format {
			t.Errorf("format %s saved as %q", format, name)
		}
		res, err := archive.Extract(archive.Source{Name: name, Data: packed}, archive.Limits{})
		if err != nil {
			t.Fatalf("Go engine failed to extract %s: %v", name, err)
		}
		got := map[string][]byte{}
		for _, f := range res.Files {
			if !f.IsDir {
				got[f.Name] = f.Data
			}
		}
		same(name, got)
	}

	// Single-file formats reject multiple files cleanly.
	p.set("#am-format", "gz")
	p.click("#am-create")
	if message, kind := p.status("#am-status"); kind != "error" || !strings.Contains(message, "exactly one file") {
		t.Errorf("three files as GZ: %q (%s)", message, kind)
	}
	// Streaming create passes File handles (0 bytes copied on main thread).
	if calls := p.wasmCalls(); len(calls) != 5 || slices.ContainsFunc(calls, func(call wasmCall) bool { return call.Action != "create" || call.Bytes != 0 }) {
		t.Errorf("the module was called with %+v, want 5 streaming creates with 0 bytes copied on main thread", calls)
	}

	// Open: list what the browser packed. No awkward "Read ..." status message.
	p.click("#am-tab-open-tab")
	p.choose("#am-drop", tempFile(t, "backup.zip", zipped))
	p.wait("listing to appear", `() => !document.getElementById('am-listing').hidden`)
	if message, _ := p.status("#am-status"); message != "" {
		t.Errorf("opening an archive should not show a 'Read ...' status, got %q", message)
	}
	if got := p.text("#am-title"); got != "backup.zip" {
		t.Errorf("listing title %q", got)
	}
	if got := p.text("#am-summary"); !strings.HasPrefix(got, "ZIP archive · 3 files · ") {
		t.Errorf("listing summary %q", got)
	}
	// Default sort is Largest first: data.bin (64 KB) must be row 0.
	if got := rows("#am-entries"); len(got) != 3 || got[0] != "data.bin" {
		t.Errorf("default largest-first listing = %v, want data.bin first", got)
	}

	// Single-file preview in centered hovering <dialog> modal: text and image.
	previewTxt := p.find(`() => Array.from(document.querySelectorAll('#am-entries tr'))
		.find((row) => row.cells[0].textContent === 'notes.txt')?.querySelector('button[aria-label^="Preview"]')`)
	p.click(previewTxt)
	p.wait("text preview modal", `() => document.getElementById('am-preview').open && document.querySelector('#am-preview-body pre')?.textContent.includes('remember the milk')`)
	var modalBox struct {
		Open      bool    `json:"open"`
		CenteredX float64 `json:"centeredX"`
		CenteredY float64 `json:"centeredY"`
	}
	p.run(&modalBox, `() => {
		const d = document.getElementById('am-preview');
		const r = d.getBoundingClientRect();
		return {
			open: d.open,
			centeredX: Math.abs((r.left + r.width / 2) - window.innerWidth / 2),
			centeredY: Math.abs((r.top + r.height / 2) - window.innerHeight / 2),
		};
	}`)
	if !modalBox.Open || modalBox.CenteredX > 16 || modalBox.CenteredY > 40 {
		t.Errorf("preview modal geometry = %+v, want open and centered", modalBox)
	}
	// Escape closes the modal cleanly and restores focus to the triggering Preview button.
	p.press("Escape")
	p.wait("modal closed on Escape", `() => !document.getElementById('am-preview').open`)
	var focusedLabel string
	p.run(&focusedLabel, `() => document.activeElement?.getAttribute('aria-label') ?? ''`)
	if focusedLabel != "Preview notes.txt" {
		t.Errorf("after Escape focus = %q, want Preview notes.txt", focusedLabel)
	}

	previewImg := p.find(`() => Array.from(document.querySelectorAll('#am-entries tr'))
		.find((row) => row.cells[0].textContent === 'photo.jpg')?.querySelector('button[aria-label^="Preview"]')`)
	p.click(previewImg)
	p.wait("image preview", `() => {
		const d = document.getElementById('am-preview');
		const img = document.querySelector('#am-preview-body img');
		return Boolean(d.open && img && img.src.startsWith('blob:') && img.complete && img.naturalWidth > 0);
	}`)
	p.click("#am-preview-close")
	p.wait("modal closed on Close", `() => !document.getElementById('am-preview').open`)

	// Single-file extract directly from the row without extracting the whole archive.
	dlTxt := p.find(`() => Array.from(document.querySelectorAll('#am-entries tr'))
		.find((row) => row.cells[0].textContent === 'notes.txt')?.querySelector('button[aria-label^="Download"]')`)
	saved, singleData := p.download(func() { p.click(dlTxt) })
	if saved != "notes.txt" || !bytes.Equal(singleData, files["notes.txt"]) {
		t.Errorf("single-file download saved %q (%d bytes)", saved, len(singleData))
	}
	if message, kind := p.waitStatus("#am-status"); kind != "ok" || !strings.HasPrefix(message, "Extracted notes.txt") {
		t.Errorf("single-file download status: %q (%s)", message, kind)
	}

	// Extract all via streaming session.
	p.click("#am-extract")
	if message, kind := p.waitStatus("#am-status"); message != "Extracted 3 files." || kind != "ok" {
		t.Fatalf("extracting the ZIP: %q (%s)", message, kind)
	}
	extracted := map[string][]byte{}
	for _, name := range names {
		button := p.find(`(name) => Array.from(document.querySelectorAll('#am-files tr'))
			.find((row) => row.cells[0].textContent === name)?.querySelector('button')`, name)
		saved, data := p.download(func() { p.click(button) })
		extracted[saved] = data
	}
	same("what was extracted", extracted)

	// Open a bzip2 tarball with a symlink: previous extracted files clear, notice appears.
	fixture := repoFile("pkg", "tools", "archive", "testdata", "sample.tar.bz2")
	inside := untar(t, bzip2.NewReader(bytes.NewReader(readFile(t, fixture))))
	p.choose("#am-drop", fixture)
	p.wait("tar.bz2 listing", `() => document.getElementById('am-title').textContent === 'sample.tar.bz2'`)
	if message, _ := p.status("#am-status"); message != "" {
		t.Errorf("opening tar.bz2 left status %q", message)
	}
	if p.visible("#am-extracted") || len(rows("#am-files")) != 0 {
		t.Error("the files of the previous archive are still shown")
	}
	if got := p.text("#am-summary"); !strings.HasPrefix(got, "TAR.BZ2 archive · 2 files and 1 folder · ") {
		t.Errorf("listing summary %q", got)
	}
	if got := p.text("#am-notices"); !strings.Contains(got, "1 entry was left out") || !strings.Contains(got, "link") {
		t.Errorf("the notices say %q", got)
	}
	p.click("#am-extract")
	if message, kind := p.waitStatus("#am-status"); !strings.HasPrefix(message, "Extracted 2 files") || kind != "warn" {
		t.Fatalf("extracting the tarball: %q (%s)", message, kind)
	}
	button := p.find(`() => Array.from(document.querySelectorAll('#am-files tr'))
		.find((row) => row.cells[0].textContent === 'docs/readme.txt')?.querySelector('button')`)
	saved, data := p.download(func() { p.click(button) })
	if saved != "readme.txt" || !bytes.Equal(data, inside["docs/readme.txt"]) {
		t.Errorf("saved %q as %q, want %q as readme.txt", data, saved, inside["docs/readme.txt"])
	}

	// Open .7z and .rar fixtures.
	for _, tc := range []struct {
		file  string
		label string
	}{
		{"sample.7z", "7Z archive · 2 files"},
		{"sample.rar", "RAR archive · 2 files"},
	} {
		p.choose("#am-drop", repoFile("pkg", "tools", "archive", "testdata", tc.file))
		p.wait(tc.file+" listing", `(name) => document.getElementById('am-title').textContent === name`, tc.file)
		if got := p.text("#am-summary"); !strings.HasPrefix(got, tc.label) {
			t.Errorf("%s summary = %q, want prefix %q", tc.file, got, tc.label)
		}
		previewBtn := p.find(`() => Array.from(document.querySelectorAll('#am-entries tr'))
			.find((row) => row.cells[0].textContent === 'docs/readme.txt')?.querySelector('button[aria-label^="Preview"]')`)
		p.click(previewBtn)
		p.wait(tc.file+" preview", `() => document.getElementById('am-preview').open && document.querySelector('#am-preview-body pre')?.textContent.includes('LibreUtils sample archive fixture')`)
		p.click("#am-preview-close")
		p.wait(tc.file+" modal close", `() => !document.getElementById('am-preview').open`)
	}

	// Encrypted RAR shows the interactive password unlock prompt instead of a dead-end error.
	p.choose("#am-drop", repoFile("pkg", "tools", "archive", "testdata", "encrypted.rar"))
	p.wait("encrypted.rar unlock prompt", `() => !document.getElementById('am-unlock').hidden`)
	if got := p.text("#am-unlock-title"); !strings.Contains(got, "encrypted.rar") {
		t.Errorf("encrypted.rar unlock title = %q", got)
	}
	p.click("#am-unlock-cancel")
	if p.visible("#am-unlock") {
		t.Error("unlock prompt stayed visible after Clear")
	}

	// What is not an archive is refused, and nothing stale stays behind.
	p.choose("#am-drop", tempFile(t, "notes.txt", []byte("just text")))
	if message, kind := p.waitStatus("#am-status"); kind != "error" || message == "" {
		t.Errorf("a file that is no archive: %q (%s)", message, kind)
	}
	if p.visible("#am-listing") || p.visible("#am-extracted") {
		t.Error("the previous archive is still shown after a failed read")
	}
}

func TestArchiveManagerLargeArchiveBrowser(t *testing.T) {
	// Build a 512-entry ZIP archive covering text, truncated text (>512 KiB),
	// image, PDF, binary, and 507 regular files to test Top-5 collapse, sort,
	// search, chunked expand/collapse, and all preview kinds.
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 4), B: 180, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	hugeLog := bytes.Repeat([]byte("2026-12-31 INFO archive streaming check ok\n"), 14500) // ~623 KB > 512 KB
	pdfBytes := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	binBytes := append([]byte{0x00, 0x01, 0x02, 0x03, 0x7f, 0x80, 0xff}, bytes.Repeat([]byte("BIN\x00"), 128)...)

	inputs := make([]archive.InputFile, 0, 512)
	inputs = append(inputs,
		archive.InputFile{Name: "assets/huge-log.txt", Data: hugeLog},
		archive.InputFile{Name: "media/badge.png", Data: pngBuf.Bytes()},
		archive.InputFile{Name: "docs/manual.pdf", Data: pdfBytes},
		archive.InputFile{Name: "bin/firmware.bin", Data: binBytes},
		archive.InputFile{Name: "reports/summary.md", Data: []byte("# Release Summary\n\nAll checks passed.\n")},
	)
	for i := range 507 {
		inputs = append(inputs, archive.InputFile{
			Name: fmt.Sprintf("items/entry-%03d.txt", i+1),
			Data: bytes.Repeat([]byte("x"), 20+(i%40)),
		})
	}
	zipData, err := archive.Create(inputs, archive.FormatZIP)
	if err != nil {
		t.Fatal(err)
	}

	p := newPage(t)
	p.open(baseURL + "/tools/archive-manager/")
	p.choose("#am-drop", tempFile(t, "release-bundle.zip", zipData))
	p.wait("512-entry listing", `() => !document.getElementById('am-listing').hidden && document.querySelectorAll('#am-entries tr').length === 5`)

	// No "Read ..." message on open.
	if message, _ := p.status("#am-status"); message != "" {
		t.Errorf("unexpected status after open: %q", message)
	}

	// Default Top-5 collapsed, sorted Largest first.
	var firstRow string
	p.run(&firstRow, `() => document.querySelector('#am-entries tr td').textContent`)
	if firstRow != "assets/huge-log.txt" {
		t.Errorf("row 1 = %q, want largest entry assets/huge-log.txt", firstRow)
	}
	if got := p.text("#am-more"); got != "Showing 5 of 512 entries" {
		t.Errorf("pager note = %q", got)
	}
	if got := p.text("#am-show-more"); got != "Show 50 more" {
		t.Errorf("show more button = %q", got)
	}
	if got := p.text("#am-show-all"); got != "Show all 512" {
		t.Errorf("show all button = %q", got)
	}
	if p.visible("#am-collapse") {
		t.Error("collapse button should be hidden when already collapsed to top 5")
	}

	// Chunked expand -> 55 rows, then collapse -> 5 rows, then show all -> 512 rows.
	p.click("#am-show-more")
	var rowCount int
	p.run(&rowCount, `() => document.querySelectorAll('#am-entries tr').length`)
	if rowCount != 55 || !p.visible("#am-collapse") {
		t.Errorf("after Show 50 more: %d rows, collapse visible=%v", rowCount, p.visible("#am-collapse"))
	}
	p.click("#am-collapse")
	p.run(&rowCount, `() => document.querySelectorAll('#am-entries tr').length`)
	if rowCount != 5 {
		t.Errorf("after Collapse: %d rows, want 5", rowCount)
	}
	p.click("#am-show-all")
	p.run(&rowCount, `() => document.querySelectorAll('#am-entries tr').length`)
	if rowCount != 512 {
		t.Errorf("after Show all: %d rows, want 512", rowCount)
	}
	p.click("#am-collapse")

	// Sort toggle: Name puts badge.png before huge-log.txt.
	p.set("#am-sort", "name")
	p.run(&firstRow, `() => document.querySelector('#am-entries tr td').textContent`)
	if firstRow != "media/badge.png" {
		t.Errorf("name sort row 1 = %q, want media/badge.png", firstRow)
	}
	p.set("#am-sort", "size")

	// Instant search filter + truncated text preview (>512 KiB) + full download.
	p.fill("#am-search", "huge-log")
	if got := p.text("#am-match-count"); got != "1 / 512" {
		t.Errorf("match count = %q, want 1 / 512", got)
	}
	p.click(`#am-entries tr button[aria-label^="Preview"]`)
	p.wait("truncated text preview", `() => document.getElementById('am-preview').open && !document.getElementById('am-preview-notice').hidden`)
	if got := p.text("#am-preview-notice"); !strings.Contains(got, "512.0 KB") {
		t.Errorf("truncation notice = %q", got)
	}
	dlName, dlBytes := p.download(func() { p.click("#am-preview-download") })
	if dlName != "huge-log.txt" || !bytes.Equal(dlBytes, hugeLog) {
		t.Errorf("preview full download saved %q (%d bytes), want huge-log.txt (%d bytes)", dlName, len(dlBytes), len(hugeLog))
	}
	p.click("#am-preview-close")
	p.wait("close text modal", `() => !document.getElementById('am-preview').open`)

	// Image preview.
	p.fill("#am-search", "badge.png")
	p.click(`#am-entries tr button[aria-label^="Preview"]`)
	p.wait("png preview", `() => {
		const img = document.querySelector('#am-preview-body img');
		return Boolean(document.getElementById('am-preview').open && img && img.src.startsWith('blob:') && img.complete && img.naturalWidth === 64);
	}`)
	p.click("#am-preview-close")
	p.wait("close image modal", `() => !document.getElementById('am-preview').open`)

	// Binary hex preview.
	p.fill("#am-search", "firmware.bin")
	p.click(`#am-entries tr button[aria-label^="Preview"]`)
	p.wait("hex preview", `() => document.getElementById('am-preview').open && document.querySelector('#am-preview-body pre')?.textContent.includes('00 01 02 03')`)
	p.click("#am-preview-close")
	p.wait("close hex modal", `() => !document.getElementById('am-preview').open`)

	// PDF preview (summary + Open in new tab, zero CSP errors).
	p.fill("#am-search", "manual.pdf")
	p.click(`#am-entries tr button[aria-label^="Preview"]`)
	p.wait("pdf preview", `() => document.getElementById('am-preview').open && document.querySelector('#am-preview-body')?.textContent.includes('Open in new tab')`)
	p.press("Escape")
	p.wait("close pdf modal on Escape", `() => !document.getElementById('am-preview').open`)

	// Clear search restores Top-5 view.
	p.click("#am-search-clear")
	if got := p.text("#am-match-count"); got != "512 entries" {
		t.Errorf("after clear match count = %q, want 512 entries", got)
	}
	p.run(&rowCount, `() => document.querySelectorAll('#am-entries tr').length`)
	if rowCount != 5 {
		t.Errorf("after clear rows = %d, want 5", rowCount)
	}
}

func TestArchiveManagerPasswordsAndCompressionLevels(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/archive-manager/")

	const passphrase = "archival-vermilion-secret"
	compressible := bytes.Repeat([]byte("LibreUtils archive compression benchmark line 0123456789\n"), 400)
	secretNote := []byte("Top secret AES-256 note for modal preview verification.\n")

	dir := t.TempDir()
	logPath := filepath.Join(dir, "benchmark.log")
	notePath := filepath.Join(dir, "vault-note.txt")
	if err := os.WriteFile(logPath, compressible, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notePath, secretNote, 0o644); err != nil {
		t.Fatal(err)
	}

	p.click("#am-tab-create-tab")
	p.choose("#am-add-drop", logPath, notePath)
	p.fill("#am-name", "levels-test")

	// Format-aware controls: TAR disables compression level & password; TAR.GZ disables Store & password.
	p.set("#am-format", "tar")
	var tarState struct {
		LevelDisabled  bool `json:"levelDisabled"`
		LevelNoteShown bool `json:"levelNoteShown"`
		PassDisabled   bool `json:"passDisabled"`
		PassNoteShown  bool `json:"passNoteShown"`
	}
	p.run(&tarState, `() => ({
		levelDisabled: document.getElementById('am-level').disabled,
		levelNoteShown: !document.getElementById('am-level-note').hidden,
		passDisabled: document.getElementById('am-create-password').disabled,
		passNoteShown: !document.getElementById('am-password-note').hidden,
	})`)
	if !tarState.LevelDisabled || !tarState.LevelNoteShown || !tarState.PassDisabled || !tarState.PassNoteShown {
		t.Errorf("TAR option state = %+v, want all true", tarState)
	}

	p.set("#am-format", "tar.gz")
	var gzState struct {
		StoreDisabled bool   `json:"storeDisabled"`
		LevelValue    string `json:"levelValue"`
		PassDisabled  bool   `json:"passDisabled"`
	}
	p.run(&gzState, `() => ({
		storeDisabled: document.querySelector('#am-level option[value="store"]').disabled,
		levelValue: document.getElementById('am-level').value,
		passDisabled: document.getElementById('am-create-password').disabled,
	})`)
	if !gzState.StoreDisabled || gzState.LevelValue != "default" || !gzState.PassDisabled {
		t.Errorf("TAR.GZ option state = %+v", gzState)
	}

	// Switch back to ZIP: compare Store vs Maximum sizes.
	p.set("#am-format", "zip")
	p.set("#am-level", "store")
	_, storedZip := p.download(func() { p.click("#am-create") })
	p.waitStatus("#am-status")

	p.set("#am-level", "best")
	_, bestZip := p.download(func() { p.click("#am-create") })
	p.waitStatus("#am-status")
	if len(storedZip) <= len(bestZip)*4 {
		t.Errorf("expected Store ZIP (%d B) to be much larger than Maximum ZIP (%d B)", len(storedZip), len(bestZip))
	}

	// Create an AES-256 password-protected ZIP.
	p.fill("#am-name", "protected")
	p.set("#am-level", "default")
	p.fill("#am-create-password", passphrase)
	p.click("#am-create-password-show")
	var inputType string
	p.run(&inputType, `() => document.getElementById('am-create-password').type`)
	if inputType != "text" {
		t.Errorf("Show toggle did not reveal create password: type=%q", inputType)
	}
	p.click("#am-create-password-show")

	encName, encZip := p.download(func() { p.click("#am-create") })
	if message, kind := p.waitStatus("#am-status"); kind != "ok" || !strings.Contains(message, "AES-256 encrypted") {
		t.Errorf("creating encrypted ZIP: %q (%s)", message, kind)
	}
	if encName != "protected.zip" {
		t.Errorf("encrypted ZIP name = %q, want protected.zip", encName)
	}

	// Re-open the encrypted ZIP in Open tab -> interactive unlock prompt appears.
	p.click("#am-tab-open-tab")
	p.choose("#am-drop", tempFile(t, "protected.zip", encZip))
	p.wait("unlock prompt & listing", `() => !document.getElementById('am-unlock').hidden && !document.getElementById('am-listing').hidden`)

	// Wrong password fails cleanly with retry state without re-dropping.
	p.fill("#am-unlock-password", "wrong-passphrase")
	p.click("#am-unlock-submit")
	p.wait("wrong password message", `() => !document.getElementById('am-unlock-error').hidden && document.getElementById('am-unlock-error').textContent.includes('Wrong password')`)
	if !p.visible("#am-unlock") {
		t.Error("unlock prompt disappeared after wrong password")
	}

	// Right password unlocks the archive cleanly and enables preview + extraction.
	p.fill("#am-unlock-password", passphrase)
	p.click("#am-unlock-submit")
	p.wait("archive unlocked", `() => document.getElementById('am-unlock').hidden && !document.getElementById('am-extract').disabled`)
	if message, kind := p.status("#am-status"); kind != "ok" || !strings.Contains(message, "unlocked") {
		t.Errorf("unlock status = %q (%s)", message, kind)
	}

	// Open the hovering <dialog> preview modal on an encrypted entry.
	previewNote := p.find(`() => Array.from(document.querySelectorAll('#am-entries tr'))
		.find((row) => row.cells[0].textContent === 'vault-note.txt')?.querySelector('button[aria-label^="Preview"]')`)
	p.click(previewNote)
	p.wait("decrypted preview modal", `() => document.getElementById('am-preview').open && document.querySelector('#am-preview-body pre')?.textContent.includes('Top secret AES-256 note')`)
	p.press("Escape")
	p.wait("decrypted modal closed", `() => !document.getElementById('am-preview').open`)

	// Single-file download of decrypted entry works.
	dlNote := p.find(`() => Array.from(document.querySelectorAll('#am-entries tr'))
		.find((row) => row.cells[0].textContent === 'vault-note.txt')?.querySelector('button[aria-label^="Download"]')`)
	savedName, savedBytes := p.download(func() { p.click(dlNote) })
	if savedName != "vault-note.txt" || !bytes.Equal(savedBytes, secretNote) {
		t.Errorf("decrypted single download = %q (%dB)", savedName, len(savedBytes))
	}
	p.waitStatus("#am-status")

	// Extract all works using the in-memory session password.
	p.click("#am-extract")
	if message, kind := p.waitStatus("#am-status"); kind != "ok" || message != "Extracted 2 files." {
		t.Fatalf("extract all decrypted ZIP: %q (%s)", message, kind)
	}
}

// untar reads every regular file of a tarball.
func untar(t *testing.T, from io.Reader) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	reader := tar.NewReader(from)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Typeflag != tar.TypeReg {
			continue
		}
		if files[header.Name], err = io.ReadAll(reader); err != nil {
			t.Fatal(err)
		}
	}
}

func makeE2EAnimatedGIF(t *testing.T, w, h, frameCount int) []byte {
	t.Helper()
	pal := make(color.Palette, 256)
	for i := range 256 {
		pal[i] = color.RGBA{R: uint8((i * 7) % 256), G: uint8((i * 13) % 256), B: uint8((i * 23) % 256), A: 255}
	}
	pal[1] = color.RGBA{R: 220, G: 50, B: 30, A: 255}
	g := &gif.GIF{LoopCount: 0, Config: image.Config{Width: w, Height: h}}
	for f := range frameCount {
		fp := make(color.Palette, len(pal))
		copy(fp, pal)
		fp[255] = color.RGBA{R: uint8(f * 20), G: 180, B: 90, A: 255}
		img := image.NewPaletted(image.Rect(0, 0, w, h), fp)
		for y := range h {
			for x := range w {
				img.SetColorIndex(x, y, uint8(((x/4+y/4)%48)+2))
			}
		}
		sx := 8 + f*12
		for y := 12; y < min(40, h); y++ {
			for x := sx; x < min(sx+24, w); x++ {
				img.SetColorIndex(x, y, 1)
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 10)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageCompressor(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/image-compressor/")

	// 1. Rich photographic-detail 32-bit RGBA PNG with transparent corner and
	// semi-transparent band.
	picture := image.NewNRGBA(image.Rect(0, 0, 320, 240))
	rng := rand.New(rand.NewPCG(42, 7))
	for y := range 240 {
		for x := range 320 {
			alpha := uint8(255)
			switch {
			case x < 64 && y < 48:
				alpha = 0
			case y >= 48 && y < 96:
				alpha = 128
			}
			// Smooth color field + subtle film grain (representative of real photos).
			baseR := float64(x)*220/320 + 20*math.Sin(float64(y)/11)
			baseG := float64(y)*210/240 + 20*math.Cos(float64(x)/13)
			baseB := 130 + 60*math.Sin(float64(x+y)/25)
			jitter := float64(rng.IntN(17) - 8)
			clamp := func(v float64) uint8 {
				return uint8(max(0, min(255, int(math.Round(v)))))
			}
			picture.SetNRGBA(x, y, color.NRGBA{
				R: clamp(baseR + jitter),
				G: clamp(baseG + jitter),
				B: clamp(baseB + jitter),
				A: alpha,
			})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	pngPath := tempFile(t, "holiday snap.png", encoded.Bytes())
	p.choose("#ic-drop", pngPath)
	p.wait("single PNG result", `() => !document.getElementById('ic-result').hidden && document.getElementById('ic-result-meta').textContent.includes('320×240') && document.getElementById('ic-result-meta').textContent.includes('colors')`)
	// Clean single-file mode: no redundant green banner, no batch queue.
	if message, _ := p.status("#ic-status"); message != "" {
		t.Errorf("single-file clean compression should not show a redundant status banner, got %q", message)
	}
	if p.visible("#ic-batch") || !p.visible("#ic-before") || !p.visible("#ic-preview") {
		t.Error("single-file mode must hide batch queue and show Before / After previews")
	}
	name, data := p.download(func() { p.click("#ic-download") })
	if name != "holiday snap-compressed.png" {
		t.Fatalf("saved %q, want holiday snap-compressed.png", name)
	}
	if len(data) >= encoded.Len()/2 {
		t.Errorf("quantized PNG was %d bytes vs %d original; expected >50%% savings", len(data), encoded.Len())
	}
	decPNG, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode quantized PNG: %v", err)
	}
	if _, ok := decPNG.(*image.Paletted); !ok {
		t.Errorf("quantized PNG decoded as %T, want *image.Paletted", decPNG)
	}
	if _, _, _, a := decPNG.At(10, 10).RGBA(); a != 0 {
		t.Errorf("transparent corner alpha = %d, want 0", a>>8)
	}
	if _, _, _, a := decPNG.At(160, 72).RGBA(); a>>8 < 80 || a>>8 > 180 {
		t.Errorf("semi-transparent band alpha = %d, want ~128", a>>8)
	}

	// Switching to JPEG flattens transparency onto white and resizes cleanly.
	p.set("#ic-format", "jpeg")
	p.wait("JPEG conversion", `() => document.getElementById('ic-result-meta').textContent.includes('→ JPEG')`)
	p.set("#ic-max-width", "150")
	width, height := imagecompress.FitDimensions(320, 240, 150, 0)
	p.wait("resized JPEG", `(want) => document.getElementById('ic-result-meta').textContent.includes(want)`, fmt.Sprintf("320×240 → %d×%d", width, height))
	name, data = p.download(func() { p.click("#ic-download") })
	decJPG, err := jpeg.Decode(bytes.NewReader(data))
	if name != "holiday snap-compressed.jpg" || err != nil {
		t.Fatalf("saved %q, which decodes with %v", name, err)
	}
	if size := decJPG.Bounds().Size(); size != image.Pt(width, height) {
		t.Errorf("resized JPEG is %v, want %dx%d", size, width, height)
	}
	if r, g, b, _ := decJPG.At(8, 8).RGBA(); r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Errorf("transparent corner became rgb(%d,%d,%d), want white", r>>8, g>>8, b>>8)
	}

	// WebP output uses browser canvas.
	p.set("#ic-format", "webp")
	p.wait("WebP conversion", `() => document.getElementById('ic-result-meta').textContent.includes('→ WebP')`)
	name, data = p.download(func() { p.click("#ic-download") })
	if name != "holiday snap-compressed.webp" || len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Errorf("saved %d bytes as %q, want WebP", len(data), name)
	}

	// BMP disables quality slider and produces valid BMP bytes.
	p.set("#ic-format", "bmp")
	p.wait("BMP conversion", `() => document.getElementById('ic-result-meta').textContent.includes('→ BMP')`)
	var disabled bool
	p.run(&disabled, `() => document.getElementById('ic-quality').disabled`)
	if !disabled {
		t.Error("quality slider should be disabled for BMP")
	}
	name, data = p.download(func() { p.click("#ic-download") })
	if name != "holiday snap-compressed.bmp" || len(data) < 26 || string(data[:2]) != "BM" {
		t.Errorf("saved %d bytes as %q, want BMP", len(data), name)
	}

	// 2. Animated GIF optimization preserves animation, reduces size, and resizes all frames.
	p.click("#ic-clear")
	p.set("#ic-max-width", "")
	p.set("#ic-format", "auto")
	p.set("#ic-quality", "60")
	gifBytes := makeE2EAnimatedGIF(t, 180, 120, 6)
	gifPath := tempFile(t, "loop.gif", gifBytes)
	p.choose("#ic-drop", gifPath)
	p.wait("animated GIF result", `() => !document.getElementById('ic-result').hidden && document.getElementById('ic-result-meta').textContent.includes('6 frames')`)
	if message, _ := p.status("#ic-status"); message != "" {
		t.Errorf("animated GIF clean compression left banner %q", message)
	}
	name, data = p.download(func() { p.click("#ic-download") })
	if name != "loop-compressed.gif" || len(data) >= len(gifBytes) {
		t.Fatalf("GIF download = %q (%d vs %d original)", name, len(data), len(gifBytes))
	}
	outGIF, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(outGIF.Image) != 6 {
		t.Fatalf("decoded GIF frames=%d err=%v", len(outGIF.Image), err)
	}

	// 3. TIFF input -> WebP output (WASM decode + canvas encode + Before preview).
	var tiffBuf bytes.Buffer
	if err := tiff.Encode(&tiffBuf, picture, &tiff.Options{Compression: tiff.Deflate}); err != nil {
		t.Fatal(err)
	}
	p.click("#ic-clear")
	p.set("#ic-format", "webp")
	p.choose("#ic-drop", tempFile(t, "scan.tiff", tiffBuf.Bytes()))
	p.wait("TIFF -> WebP result", `() => !document.getElementById('ic-result').hidden && document.getElementById('ic-result-meta').textContent.includes('TIFF → WebP')`)
	p.wait("TIFF before preview", `() => {
		const img = document.getElementById('ic-before');
		return Boolean(img && img.complete && img.naturalWidth > 0);
	}`)

	// 4. SVG input -> 64x64 ICO favicon output.
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 128 128"><rect width="128" height="128" rx="24" fill="#c83e2b"/><circle cx="64" cy="64" r="36" fill="#f7f5f0"/></svg>`)
	svgPath := tempFile(t, "badge.svg", svgBytes)
	p.click("#ic-clear")
	p.set("#ic-format", "ico")
	p.set("#ic-ico-size", "64")
	p.choose("#ic-drop", svgPath)
	p.wait("SVG -> ICO result", `() => !document.getElementById('ic-result').hidden && document.getElementById('ic-result-meta').textContent.includes('64×64')`)
	name, data = p.download(func() { p.click("#ic-download") })
	if name != "badge-compressed.ico" || imagecompress.DetectFormat(data) != imagecompress.FormatICO {
		t.Fatalf("SVG -> ICO saved %q (detected %q)", name, imagecompress.DetectFormat(data))
	}

	// 5. Batch multi-image mode: compact queue, zero redundant green banner,
	// hovering <dialog> modal preview on row click, and store-mode ZIP download.
	p.click("#ic-clear")
	p.set("#ic-format", "auto")
	p.set("#ic-quality", "75")
	p.choose("#ic-drop", pngPath, gifPath, svgPath)
	p.wait("batch queue ready", `() => !document.getElementById('ic-batch').hidden && document.querySelectorAll('#ic-queue tr').length === 3 && document.getElementById('ic-batch-title').textContent === '3 of 3 images ready'`)
	if message, _ := p.status("#ic-status"); message != "" {
		t.Errorf("batch clean compression must not show a redundant status banner, got %q", message)
	}
	if p.visible("#ic-result") {
		t.Error("multi-file mode must hide the inline single-file comparison card")
	}

	// Clicking Preview on row 2 opens the centered hovering <dialog> modal.
	secondPreview := p.find(`() => document.querySelectorAll('#ic-queue tr')[1]?.querySelector('button[aria-label^="Preview"]')`)
	p.click(secondPreview)
	var modalOpen bool
	p.run(&modalOpen, `() => document.getElementById('ic-modal').open`)
	if !modalOpen {
		t.Fatal("clicking Preview in multi-file mode did not open #ic-modal via showModal()")
	}
	if got := p.text("#ic-modal-name"); got != "loop.gif" {
		t.Errorf("modal title = %q, want loop.gif", got)
	}
	p.wait("modal Before/After images", `() => {
		const a = document.getElementById('ic-modal-before');
		const b = document.getElementById('ic-modal-preview');
		return Boolean(a && b && a.complete && b.complete && a.naturalWidth > 0 && b.naturalWidth > 0);
	}`)
	// Modal Download works and Escape closes the hovering dialog cleanly.
	dlName, dlBytes := p.download(func() { p.click("#ic-modal-download") })
	if dlName != "loop-compressed.gif" || len(dlBytes) == 0 {
		t.Errorf("modal download saved %q (%d bytes)", dlName, len(dlBytes))
	}
	p.press("Escape")
	p.run(&modalOpen, `() => document.getElementById('ic-modal').open`)
	if modalOpen {
		t.Error("Escape did not close #ic-modal")
	}

	// Store-mode ZIP download contains all 3 compressed images.
	zipName, zipData := p.download(func() { p.click("#ic-download-zip") })
	if zipName != "compressed-images.zip" {
		t.Fatalf("batch zip name = %q, want compressed-images.zip", zipName)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		t.Fatalf("batch ZIP invalid: %v", err)
	}
	if len(zr.File) != 3 {
		t.Fatalf("batch ZIP has %d entries, want 3", len(zr.File))
	}
	gotEntries := map[string]int{}
	for _, entry := range zr.File {
		rc, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		gotEntries[entry.Name] = len(b)
	}
	for _, want := range []string{"holiday snap-compressed.png", "loop-compressed.gif", "badge-compressed.png"} {
		if gotEntries[want] == 0 {
			t.Errorf("batch ZIP missing or empty entry %q: %v", want, gotEntries)
		}
	}

	// Clear resets both batch and preview cleanly.
	p.click("#ic-clear")
	if p.visible("#ic-batch") || p.visible("#ic-result") {
		t.Error("Clear all left batch or preview visible")
	}

	// 6. Non-image input is refused cleanly.
	p.choose("#ic-drop", tempFile(t, "notes.txt", []byte("not a picture")))
	if message, kind := p.waitStatus("#ic-status"); kind != "error" || message == "" {
		t.Errorf("a file that is no picture: %q (%s)", message, kind)
	}
	if p.visible("#ic-result") || p.visible("#ic-batch") {
		t.Error("a stale result or batch remained visible after a failure")
	}
}

// A module that hangs, or whose work is cancelled, is thrown away with its
// worker; the next call gets a fresh one. Errors of the module itself are
// ordinary errors and leave it running.
func TestModulesRecover(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/checksum-generator/")
	var got struct {
		First     int    `json:"first"`
		Unknown   string `json:"unknown"`
		WrongType string `json:"wrongType"`
		TooLarge  string `json:"tooLarge"`
		Same      int    `json:"same"`
		Timeout   string `json:"timeout"`
		Fresh     int    `json:"fresh"`
		Aborted   string `json:"aborted"`
		Again     int    `json:"again"`
		Foreign   string `json:"foreign"`
		Digest    string `json:"digest"`
	}
	p.run(&got, `async () => {
		const { callWasm } = window.libreutils.lu;
		const failure = async (promise) => { try { await promise; return ''; } catch (err) { return err.name === 'AbortError' ? 'AbortError' : err.message; } };
		const start = async () => (await callWasm('crypto-hash', 'hashInit', ['sha256'])).handle;
		const megabyte = () => new Uint8Array(1 << 20);

		const first = await start();
		const unknown = await failure(callWasm('crypto-hash', 'noSuchAction', []));
		const wrongType = await failure(callWasm('crypto-hash', 'hashUpdate', [first, 'text, not bytes']));
		const tooLarge = await failure(callWasm('crypto-hash', 'hashUpdate', [first, new Uint8Array(17 << 20)]));
		// Handles count up within one module: the next one shows that the
		// module survived those errors.
		const same = await start();

		// Deriving a key takes far longer than a millisecond.
		const timeout = await failure(callWasm('crypto-hash', 'encrypt', [megabyte(), 'password'], { timeout: 1 }));
		const fresh = await start();

		const controller = new AbortController();
		const pending = callWasm('crypto-hash', 'encrypt', [megabyte(), 'password'], { signal: controller.signal });
		controller.abort();
		const aborted = await failure(pending);
		const again = await start();

		const foreign = await failure(callWasm('archive-manager', 'list', ['x.zip', megabyte()]));

		await callWasm('crypto-hash', 'hashUpdate', [again, new TextEncoder().encode('abc')]);
		const { digests } = await callWasm('crypto-hash', 'hashFinal', [again]);
		return { first, unknown, wrongType, tooLarge, same, timeout, fresh, aborted, again, foreign, digest: digests.sha256 };
	}`)
	if !strings.Contains(got.Unknown, "unknown action") || !strings.Contains(got.WrongType, "Uint8Array") || !strings.Contains(got.TooLarge, "too large") {
		t.Errorf("errors of the module: %q, %q, %q", got.Unknown, got.WrongType, got.TooLarge)
	}
	if got.Same != got.First+1 {
		t.Errorf("after three errors the module gave handle %d after %d: it was restarted", got.Same, got.First)
	}
	if !strings.Contains(got.Timeout, "did not finish") || got.Fresh != got.First {
		t.Errorf("a call that ran out of time: %q; the next handle is %d, want %d again from a fresh module", got.Timeout, got.Fresh, got.First)
	}
	if got.Aborted != "AbortError" || got.Again != got.First {
		t.Errorf("a cancelled call: %q; the next handle is %d, want %d again from a fresh module", got.Aborted, got.Again, got.First)
	}
	if !strings.Contains(got.Foreign, "does not load the module") {
		t.Errorf("a module of another page: %q", got.Foreign)
	}
	if got.Digest != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("the last module computes sha256(abc) = %s", got.Digest)
	}
}

func TestDiffChecker(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/diff-checker/")

	// Record clipboard writes in headless Chromium.
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', {
			value: { writeText: async (text) => { window.__copied.push(text); } },
			configurable: true,
		});
	}`)

	// Initial empty state.
	if got := p.text("#dc-summary"); got != "Waiting for input" {
		t.Errorf("initial summary = %q, want Waiting for input", got)
	}
	var exportDisabled bool
	p.run(&exportDisabled, `() => document.getElementById('dc-copy-patch').disabled && document.getElementById('dc-download-patch').disabled`)
	if !exportDisabled {
		t.Error("export buttons should be disabled when empty")
	}

	// Load sample and verify side-by-side rendering, stats, and intra-line highlights.
	p.click("#dc-sample")
	origSample := p.value("#dc-original")
	modSample := p.value("#dc-modified")
	wantSample := diffcheck.Compare(origSample, modSample, diffcheck.Options{})

	var splitState struct {
		HasSplit bool   `json:"hasSplit"`
		AddStat  string `json:"addStat"`
		DelStat  string `json:"delStat"`
		EqStat   string `json:"eqStat"`
		DelMarks int    `json:"delMarks"`
		AddMarks int    `json:"addMarks"`
	}
	p.run(&splitState, `() => ({
		hasSplit: Boolean(document.querySelector('#dc-output table.diff-split')),
		addStat: document.querySelector('#dc-summary .diff-stat-add')?.textContent ?? '',
		delStat: document.querySelector('#dc-summary .diff-stat-del')?.textContent ?? '',
		eqStat: document.querySelector('#dc-summary .diff-stat-eq')?.textContent ?? '',
		delMarks: document.querySelectorAll('#dc-output mark.diff-mark-del').length,
		addMarks: document.querySelectorAll('#dc-output mark.diff-mark-add').length,
	})`)
	if !splitState.HasSplit {
		t.Fatal("expected side-by-side table after loading sample")
	}
	if splitState.AddStat != fmt.Sprintf("+%d added", wantSample.Stats.Added) ||
		splitState.DelStat != fmt.Sprintf("-%d removed", wantSample.Stats.Removed) ||
		splitState.EqStat != fmt.Sprintf("%d unchanged", wantSample.Stats.Unchanged) {
		t.Errorf("summary mismatch: got %+v, want +%d/-%d/%d", splitState, wantSample.Stats.Added, wantSample.Stats.Removed, wantSample.Stats.Unchanged)
	}
	if splitState.DelMarks == 0 || splitState.AddMarks == 0 {
		t.Errorf("expected intra-line highlight marks, got del=%d add=%d", splitState.DelMarks, splitState.AddMarks)
	}

	// Copy unified diff and verify exact match with Go engine.
	wantSamplePatch := diffcheck.FormatUnifiedPatch(origSample, modSample, "config.old.yaml", "config.new.yaml", diffcheck.Options{})
	p.click("#dc-copy-patch")
	var copied []string
	p.run(&copied, `() => window.__copied`)
	if len(copied) != 1 || copied[0] != wantSamplePatch {
		t.Errorf("copied patch mismatch:\n got: %q\nwant: %q", copied, wantSamplePatch)
	}

	// Download .patch and verify filename and exact content.
	patchName, patchData := p.download(func() { p.click("#dc-download-patch") })
	if patchName != "changes.patch" || string(patchData) != wantSamplePatch {
		t.Errorf("downloaded patch = %q (%d bytes), want changes.patch (%d bytes)", patchName, len(patchData), len(wantSamplePatch))
	}

	// Switch to Unified view.
	p.click("#dc-view-unified")
	var unifiedState struct {
		HasUnified bool `json:"hasUnified"`
		Signs      int  `json:"signs"`
		Marks      int  `json:"marks"`
	}
	p.run(&unifiedState, `() => ({
		hasUnified: Boolean(document.querySelector('#dc-output table.diff-unified')),
		signs: document.querySelectorAll('#dc-output td.diff-sign').length,
		marks: document.querySelectorAll('#dc-output mark.diff-mark-add, #dc-output mark.diff-mark-del').length,
	})`)
	if !unifiedState.HasUnified || unifiedState.Signs == 0 || unifiedState.Marks == 0 {
		t.Errorf("unified view incomplete: %+v", unifiedState)
	}

	// Collapse unchanged context (uncheck Show unchanged lines) and expand via button.
	p.click("#dc-show-unchanged")
	var hasExpandBtn bool
	p.run(&hasExpandBtn, `() => Boolean(document.querySelector('#dc-output .diff-expand-btn'))`)
	if !hasExpandBtn {
		t.Fatal("expected collapsed unchanged hunk button when Show unchanged lines is unchecked")
	}
	p.click("#dc-output .diff-expand-btn")
	p.run(&hasExpandBtn, `() => Boolean(document.querySelector('#dc-output .diff-expand-btn'))`)
	if hasExpandBtn {
		t.Error("expected collapsed hunk to expand after clicking expand button")
	}
	p.click("#dc-show-unchanged")

	// Swap inputs and verify added/removed counts swap cleanly.
	p.click("#dc-swap")
	if p.value("#dc-original") != modSample || p.value("#dc-modified") != origSample {
		t.Error("swap did not exchange original and modified textareas")
	}
	var swappedAdd, swappedDel string
	p.run(&swappedAdd, `() => document.querySelector('#dc-summary .diff-stat-add')?.textContent ?? ''`)
	p.run(&swappedDel, `() => document.querySelector('#dc-summary .diff-stat-del')?.textContent ?? ''`)
	if swappedAdd != fmt.Sprintf("+%d added", wantSample.Stats.Removed) || swappedDel != fmt.Sprintf("-%d removed", wantSample.Stats.Added) {
		t.Errorf("after swap, counts = (%q, %q), want (+%d, -%d)", swappedAdd, swappedDel, wantSample.Stats.Removed, wantSample.Stats.Added)
	}

	// Ignore whitespace & Ignore case toggles.
	p.click("#dc-view-split")
	p.fill("#dc-original", "  Hello   World  \nAlpha Beta\n")
	p.fill("#dc-modified", "hello world\nalpha beta\n")
	if got := p.text("#dc-summary"); strings.Contains(got, "Identical") {
		t.Errorf("strict compare should not be identical: %q", got)
	}
	p.click("#dc-ignore-ws")
	p.click("#dc-ignore-case")
	if got := p.text("#dc-summary"); !strings.Contains(got, "Identical") {
		t.Errorf("with ignore whitespace + case, expected Identical summary, got %q", got)
	}
	p.run(&exportDisabled, `() => document.getElementById('dc-copy-patch').disabled && document.getElementById('dc-download-patch').disabled`)
	if !exportDisabled {
		t.Error("export buttons should be disabled when inputs are identical")
	}
	p.click("#dc-ignore-ws")
	p.click("#dc-ignore-case")

	// File picker upload on both sides updates filenames in unified patch.
	oldFile := tempFile(t, "before.txt", []byte("one\ntwo\nthree\n"))
	newFile := tempFile(t, "after.txt", []byte("one\nTWO\nthree\nfour\n"))
	p.choose("#dc-original-load", oldFile)
	p.wait("original file loaded", `() => document.getElementById('dc-original-file-tag').textContent === 'before.txt'`)
	p.choose("#dc-modified-load", newFile)
	p.wait("modified file loaded", `() => document.getElementById('dc-modified-file-tag').textContent === 'after.txt'`)
	p.click("#dc-copy-patch")
	p.run(&copied, `() => window.__copied`)
	wantFilePatch := diffcheck.FormatUnifiedPatch("one\ntwo\nthree\n", "one\nTWO\nthree\nfour\n", "before.txt", "after.txt", diffcheck.Options{})
	if len(copied) != 2 || copied[1] != wantFilePatch {
		t.Errorf("file-loaded patch mismatch:\n got: %q\nwant: %q", copied[len(copied)-1], wantFilePatch)
	}

	// Clear resets everything.
	p.click("#dc-clear")
	if p.value("#dc-original") != "" || p.value("#dc-modified") != "" || p.text("#dc-summary") != "Waiting for input" {
		t.Errorf("clear did not reset tool: orig=%q mod=%q summary=%q", p.value("#dc-original"), p.value("#dc-modified"), p.text("#dc-summary"))
	}
}

// attribute returns an attribute of the first element that matches.
func (p *page) attribute(selector, name string) string {
	p.t.Helper()
	var value string
	p.run(&value, `(selector, name) => {
		const node = document.querySelector(selector);
		if (!node) throw new Error('no element matches ' + selector);
		return node.getAttribute(name) ?? '';
	}`, selector, name)
	return value
}

func TestJWTInspector(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/jwt-inspector/")
	if p.attribute("#jwt-tab-inspect-tab", "aria-selected") != "true" || p.visible("#jwt-result") || p.visible("#jwt-segments") {
		t.Fatal("the page does not open on an empty Inspect & verify tab")
	}

	const secret = "correct horse battery staple"
	sign := func(alg, header, payload string, key any) string {
		t.Helper()
		token, err := jwttool.Sign(alg, []byte(header), []byte(payload), key)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	inspect := func(text string) {
		t.Helper()
		p.fill("#jwt-token", text)
		p.wait("the token to be read", `() => {
			const refused = document.querySelector('#jwt-status .status-error').textContent !== '';
			return document.querySelector('#jwt-result').hidden === refused;
		}`)
	}
	pill := func(id string) (text, state string) {
		return p.text(id), p.attribute(id, "data-state")
	}
	waitVerdict := func(want string) {
		t.Helper()
		p.wait("the verdict "+want, `(want) => document.querySelector('#jwt-verdict').textContent === want`, want)
	}

	// Decoding: the token as written, pasted with a Bearer prefix and over
	// two lines, is split into its three coloured parts and its claims are
	// explained. It expired in 2018.
	header := `{"alg":"HS256","typ":"JWT"}`
	payload := `{"iss":"https://issuer.example","sub":"user-42","aud":["web","api"],"iat":1516239022,"nbf":1516239022,"exp":1516242622,"jti":"abc-123","role":"admin"}`
	expired := sign("HS256", header, payload, []byte(secret))
	half := len(expired) / 2
	inspect("Bearer " + expired[:half] + "\n  " + expired[half:] + "\n")
	parsed, err := jwttool.Parse(expired)
	if err != nil {
		t.Fatal(err)
	}
	for part, want := range map[string]string{"header": parsed.Header, "payload": parsed.Payload, "signature": parsed.Signature} {
		if got := p.text("#jwt-segments > .jwt-part-" + part); got != want {
			t.Errorf("the %s segment shows %q, want %q", part, got, want)
		}
	}
	if got := p.text("#jwt-segments"); got != expired {
		t.Errorf("the segments read %q", got)
	}
	// The three parts are told apart by class, never by an inline style.
	var colours []string
	p.run(&colours, `() => ['header', 'payload', 'signature'].map((part) => getComputedStyle(document.querySelector('#jwt-segments > .jwt-part-' + part)).color)`)
	if colours[0] == colours[1] || colours[1] == colours[2] || colours[0] == colours[2] {
		t.Errorf("the parts share a colour: %v", colours)
	}
	var inline int
	p.run(&inline, `() => document.querySelectorAll('[style]').length`)
	if inline != 0 {
		t.Errorf("%d elements carry a style attribute", inline)
	}
	wantHeader, _ := jwttool.Pretty(parsed.HeaderJSON)
	wantPayload, _ := jwttool.Pretty(parsed.PayloadJSON)
	if got := p.value("#jwt-header-json"); got != wantHeader {
		t.Errorf("header %q, want %q", got, wantHeader)
	}
	if got := p.value("#jwt-payload-json"); got != wantPayload {
		t.Errorf("payload %q, want %q", got, wantPayload)
	}
	var rows []string
	p.run(&rows, `() => Array.from(document.querySelectorAll('#jwt-claims-body > tr'), (row) => row.cells[0].textContent)`)
	if want := []string{"iss", "sub", "aud", "exp", "nbf", "iat", "jti"}; !slices.Equal(rows, want) {
		t.Errorf("the registered claims are %v, want %v", rows, want)
	}
	table := p.text("#jwt-claims-body")
	for _, want := range []string{"https://issuer.example", "web, api", "UTC: 2018-01-18 02:30:22 UTC", "UTC: 2018-01-18 01:30:22 UTC", "Local: ", "Expiration time", "ago"} {
		if !strings.Contains(table, want) {
			t.Errorf("the claims table lacks %q:\n%s", want, table)
		}
	}
	if text, state := pill("#jwt-expiry"); !strings.HasPrefix(text, "Expired ") || !strings.HasSuffix(text, " ago") || state != "error" {
		t.Errorf("the status of an expired token is %q (%s)", text, state)
	}

	// Verifying with HS256: no key yet, then the right secret, then wrong ones.
	if text, state := pill("#jwt-verdict"); text != "Unverified — enter key" || state != "info" {
		t.Errorf("without a key the verdict is %q (%s)", text, state)
	}
	if p.visible("#jwt-public") || !p.visible("#jwt-secret") {
		t.Error("an HS256 token must ask for a secret, not a public key")
	}
	p.fill("#jwt-secret", secret)
	waitVerdict("Signature verified")
	if _, state := pill("#jwt-verdict"); state != "ok" {
		t.Errorf("a verified signature is shown as %q", state)
	}
	p.fill("#jwt-secret", secret+"!")
	waitVerdict("Invalid signature")
	if _, state := pill("#jwt-verdict"); state != "error" {
		t.Errorf("an invalid signature is shown as %q", state)
	}
	// The secret may be given Base64URL-encoded.
	p.fill("#jwt-secret", jwttool.Encode([]byte(secret)))
	waitVerdict("Invalid signature")
	p.click("#jwt-secret-encoded")
	waitVerdict("Signature verified")
	// A token with one character of the payload changed no longer verifies.
	forged := parsed.Header + "." + jwttool.Encode([]byte(strings.Replace(payload, "user-42", "user-43", 1))) + "." + parsed.Signature
	inspect(forged)
	waitVerdict("Invalid signature")

	// Valid and not yet valid, live: the status says how long is left.
	now := time.Now()
	valid := sign("HS256", header, fmt.Sprintf(`{"sub":"x","exp":%d}`, now.Add(2*time.Hour+14*time.Minute+30*time.Second).Unix()), []byte(secret))
	inspect(valid)
	if text, state := pill("#jwt-expiry"); text != "Valid · expires in 2h 14m" || state != "ok" {
		t.Errorf("the status of a valid token is %q (%s)", text, state)
	}
	soon := sign("HS256", header, fmt.Sprintf(`{"nbf":%d,"exp":%d}`, now.Add(3*time.Hour+30*time.Second).Unix(), now.Add(5*time.Hour).Unix()), []byte(secret))
	inspect(soon)
	if text, state := pill("#jwt-expiry"); text != "Not yet valid · starts in 3h" || state != "warn" {
		t.Errorf("the status of a token that is not valid yet is %q (%s)", text, state)
	}
	inspect(sign("HS256", header, `{"sub":"forever"}`, []byte(secret)))
	if text, _ := pill("#jwt-expiry"); !strings.HasPrefix(text, "No expiry") {
		t.Errorf("the status of a token without exp is %q", text)
	}
	// The status follows the clock while the page is open.
	inspect(sign("HS256", header, fmt.Sprintf(`{"exp":%d}`, time.Now().Add(3*time.Second).Unix()), []byte(secret)))
	p.wait("the token to expire", `() => document.querySelector('#jwt-expiry').dataset.state === 'error'`)

	// alg none is never valid, whatever follows it.
	for _, text := range []string{jwttool.Encode([]byte(`{"alg":"none"}`)) + "." + jwttool.Encode([]byte(`{"sub":"admin"}`)) + ".", jwttool.Encode([]byte(`{"alg":"NoNe"}`)) + "." + jwttool.Encode([]byte(`{"sub":"admin"}`)) + ".AAAA"} {
		inspect(text)
		if got, state := pill("#jwt-verdict"); got != "Warning: alg=none unsigned token" || state != "warn" {
			t.Errorf("an unsigned token is %q (%s)", got, state)
		}
		if p.visible("#jwt-secret") || p.visible("#jwt-public") {
			t.Error("an unsigned token must not ask for a key")
		}
	}

	// Malformed tokens say what is wrong and show nothing else.
	for text, want := range map[string]string{
		"abc.def":                             "A JWT has three parts",
		"a.b.c.d.e":                           "encrypted token (JWE)",
		"e30=.e30.eA":                         "padding",
		"bm90IGpzb24.e30.eA":                  "not valid JSON",
		"e30.WzFd.eA":                         "not a JSON object",
		jwttool.Encode([]byte("{}")) + ".+.x": "standard Base64",
	} {
		p.fill("#jwt-token", text)
		p.wait("an error", `() => document.querySelector('#jwt-status .status-error').textContent !== ''`)
		if message, kind := p.status("#jwt-status"); kind != "error" || !strings.Contains(message, want) {
			t.Errorf("%q: %q (%s), want it to say %q", text, message, kind, want)
		}
		if p.visible("#jwt-result") || p.visible("#jwt-segments") {
			t.Errorf("%q: a token that cannot be read is still shown", text)
		}
	}
	p.click("#jwt-clear")
	if message, _ := p.status("#jwt-status"); message != "" || p.value("#jwt-token") != "" {
		t.Errorf("after clearing: status %q, token %q", message, p.value("#jwt-token"))
	}

	// RS256 and ES256 tokens made by the Go engine, verified with a PEM and with a JWK.
	rsaKey, err := rsa.GenerateKey(cryptorand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), cryptorand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pemOf := func(key any) string {
		der, err := x509.MarshalPKIXPublicKey(key)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	}
	rsToken := sign("RS256", `{"alg":"RS256","kid":"one"}`, `{"sub":"rsa"}`, rsaKey)
	inspect(rsToken)
	if !p.visible("#jwt-public") || p.visible("#jwt-secret") {
		t.Error("an RS256 token must ask for a public key, not a secret")
	}
	waitVerdict("Unverified — enter key")
	p.fill("#jwt-public", pemOf(&rsaKey.PublicKey))
	waitVerdict("Signature verified")
	p.fill("#jwt-public", pemOf(&ecKey.PublicKey))
	p.wait("a message about the key", `() => document.querySelector('#jwt-key-status .status-error').textContent !== ''`)
	waitVerdict("Cannot verify")
	jwk, err := json.Marshal(map[string]any{"keys": []any{
		map[string]string{"kty": "RSA", "kid": "other", "n": jwttool.Encode(big.NewInt(3).Bytes()), "e": "AQAB"},
		map[string]string{"kty": "RSA", "kid": "one", "n": jwttool.Encode(rsaKey.N.Bytes()), "e": jwttool.Encode(big.NewInt(int64(rsaKey.E)).Bytes())},
	}})
	if err != nil {
		t.Fatal(err)
	}
	p.fill("#jwt-public", string(jwk))
	waitVerdict("Signature verified")
	if message, _ := p.status("#jwt-key-status"); message != "" {
		t.Errorf("the key status still says %q", message)
	}
	inspect(sign("ES256", `{"alg":"ES256"}`, `{"sub":"ec"}`, ecKey))
	p.fill("#jwt-public", pemOf(&ecKey.PublicKey))
	waitVerdict("Signature verified")
	p.fill("#jwt-public", pemOf(&rsaKey.PublicKey))
	waitVerdict("Cannot verify")

	// The sample verifies out of the box.
	p.click("#jwt-sample")
	waitVerdict("Signature verified")
	if text, state := pill("#jwt-expiry"); !strings.HasPrefix(text, "Valid · expires in ") || state != "ok" {
		t.Errorf("the sample is %q (%s)", text, state)
	}
	if got := p.text("#jwt-claims-body"); !strings.Contains(got, "1234567890") {
		t.Errorf("the sample claims are %q", got)
	}

	// Generate & sign, and back to Inspect.
	p.click("#jwt-tab-sign-tab")
	if !p.visible("#jwt-sign-output") || p.visible("#jwt-token") {
		t.Fatal("the Generate & sign tab did not open")
	}
	p.wait("a signed token", `() => document.querySelector('#jwt-sign-output').value !== ''`)
	output := p.value("#jwt-sign-output")
	token, err := jwttool.Parse(output)
	if err != nil || token.Algorithm != "HS256" {
		t.Fatalf("the first token is %q (%v)", output, err)
	}
	randomSecret := p.value("#jwt-sign-secret")
	if len(randomSecret) != 43 {
		t.Errorf("the random secret is %q", randomSecret)
	}
	if err := jwttool.Verify(token, []byte(randomSecret)); err != nil {
		t.Errorf("the engine does not accept the token the page signed: %v", err)
	}
	claims := func(output string) map[string]any {
		t.Helper()
		token, err := jwttool.Parse(output)
		if err != nil {
			t.Fatal(err)
		}
		var claims map[string]any
		if err := json.Unmarshal(token.PayloadJSON, &claims); err != nil {
			t.Fatal(err)
		}
		return claims
	}
	// The presets write exp, relative to now.
	for _, seconds := range []int{900, 3600, 86400, 604800} {
		p.click(`[data-exp-preset="` + strconv.Itoa(seconds) + `"]`)
		p.wait("the token to follow", `(seconds) => {
			const payload = JSON.parse(document.querySelector('#jwt-sign-payload').value);
			const output = document.querySelector('#jwt-sign-output').value;
			if (!output) return false;
			const body = JSON.parse(atob(output.split('.')[1].replaceAll('-', '+').replaceAll('_', '/')));
			return Math.abs(payload.exp - Date.now() / 1000 - seconds) < 5 && body.exp === payload.exp;
		}`, seconds)
		got, ok := claims(p.value("#jwt-sign-output"))["exp"].(float64)
		if !ok || math.Abs(got-float64(time.Now().Unix()+int64(seconds))) > 5 {
			t.Errorf("preset %d gives exp %v", seconds, got)
		}
	}
	p.set("#jwt-sign-payload", `{"sub":"x","iat":1}`)
	p.click("#jwt-sign-iat")
	p.wait("iat to change", `() => JSON.parse(document.querySelector('#jwt-sign-payload').value).iat > 1000`)
	if got, _ := claims(p.value("#jwt-sign-output"))["iat"].(float64); math.Abs(got-float64(time.Now().Unix())) > 5 {
		t.Errorf("iat is %v", got)
	}
	// A broken payload is explained and signs nothing.
	p.fill("#jwt-sign-payload", `{"sub":`)
	p.wait("an error", `() => document.querySelector('#jwt-sign-status .status-error').textContent !== ''`)
	if message, _ := p.status("#jwt-sign-status"); !strings.Contains(message, "payload is not valid JSON") || p.value("#jwt-sign-output") != "" {
		t.Errorf("a broken payload: %q, output %q", message, p.value("#jwt-sign-output"))
	}
	p.fill("#jwt-sign-payload", `{"sub":"roundtrip","exp":`+strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)+`}`)
	p.wait("a signed token", `() => document.querySelector('#jwt-sign-output').value !== ''`)

	// Round trip: HS256, then RS256 and ES256 with a key pair made in the browser.
	p.click("#jwt-sign-random")
	p.wait("a new secret", `(old) => document.querySelector('#jwt-sign-secret').value !== old`, randomSecret)
	p.click("#jwt-sign-inspect")
	waitVerdict("Signature verified")
	if p.attribute("#jwt-tab-inspect-tab", "aria-selected") != "true" || p.value("#jwt-secret") != p.value("#jwt-sign-secret") {
		t.Error("Inspect this token did not open the Inspect tab with the token and its secret")
	}
	if text, _ := pill("#jwt-expiry"); !strings.HasPrefix(text, "Valid · expires in") {
		t.Errorf("the signed token is %q", text)
	}

	for _, alg := range []string{"RS256", "ES256", "ES512", "PS384"} {
		p.click("#jwt-tab-sign-tab")
		p.set("#jwt-sign-alg", alg)
		if !p.visible("#jwt-sign-keygen") || p.visible("#jwt-sign-random") {
			t.Fatalf("%s: the key pair controls are not shown", alg)
		}
		if !strings.Contains(p.value("#jwt-sign-header"), `"`+alg+`"`) {
			t.Errorf("%s: the header is %q", alg, p.value("#jwt-sign-header"))
		}
		if message, kind := p.status("#jwt-sign-status"); kind == "error" || !strings.Contains(message, "private key") || p.value("#jwt-sign-output") != "" {
			t.Errorf("%s: before there is a key the page says %q (%s) and signs %q", alg, message, kind, p.value("#jwt-sign-output"))
		}
		p.click("#jwt-sign-keygen")
		p.wait("a key pair and a token", `() => document.querySelector('#jwt-sign-public').value !== '' && document.querySelector('#jwt-sign-output').value !== ''`)
		public, err := jwttool.ParsePublicKey([]byte(p.value("#jwt-sign-public")), "")
		if err != nil {
			t.Fatalf("%s: %v", alg, err)
		}
		if _, err := jwttool.ParsePrivateKey([]byte(p.value("#jwt-sign-private"))); err != nil {
			t.Fatalf("%s: %v", alg, err)
		}
		made := p.value("#jwt-sign-output")
		parsed, err := jwttool.Parse(made)
		if err != nil || parsed.Algorithm != alg {
			t.Fatalf("%s: token %q (%v)", alg, made, err)
		}
		if err := jwttool.Verify(parsed, public); err != nil {
			t.Errorf("%s: the engine does not accept the token the page signed: %v", alg, err)
		}
		publicText := p.value("#jwt-sign-public")
		p.click("#jwt-sign-inspect")
		waitVerdict("Signature verified")
		if got := p.value("#jwt-public"); got != publicText || !strings.HasPrefix(got, "-----BEGIN PUBLIC KEY-----") {
			t.Errorf("%s: the Inspect tab holds the key %q, want %q", alg, got, publicText)
		}
		if got := p.value("#jwt-token"); got != made {
			t.Errorf("%s: the Inspect tab holds the token %q, want %q", alg, got, made)
		}
		// The private key never travels to the Inspect tab.
		var leaked bool
		p.run(&leaked, `() => document.querySelector('#jwt-public').value.includes('PRIVATE')`)
		if leaked {
			t.Errorf("%s: a private key reached the Inspect tab", alg)
		}
	}
}

func TestURLParser(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/url-parser/")

	// Record clipboard writes in headless Chromium.
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', {
			value: { writeText: async (text) => { window.__copied.push(text); } },
			configurable: true,
		});
	}`)
	lastCopied := func() string {
		t.Helper()
		var copied []string
		p.run(&copied, `() => window.__copied`)
		if len(copied) == 0 {
			t.Fatal("nothing was copied")
		}
		return copied[len(copied)-1]
	}
	verdict := func() (text, state string) { return p.text("#up-verdict"), p.attribute("#up-verdict", "data-state") }
	disabled := func(selector string) bool {
		var off bool
		p.run(&off, `(selector) => document.querySelector(selector).disabled`, selector)
		return off
	}
	type row struct{ Key, Value, Encoded string }
	rows := func() []row {
		var list []row
		p.run(&list, `() => Array.from(document.querySelectorAll('#up-params-body > tr'), (tr) => ({
			key: tr.cells[0].querySelector('input').value,
			value: tr.cells[1].querySelector('input').value,
			encoded: tr.cells[2].textContent,
		}))`)
		return list
	}
	cell := func(n, column int) string {
		return fmt.Sprintf("#up-params-body > tr:nth-child(%d) > td:nth-child(%d) input", n, column)
	}
	warnings := func() []string {
		var codes []string
		p.run(&codes, `() => Array.from(document.querySelectorAll('#up-warnings > li'), (li) => li.dataset.code)`)
		return codes
	}

	// Nothing to read yet: the parameter controls wait for a URL.
	if text, state := verdict(); text != "Empty" || state != "empty" {
		t.Errorf("the page starts as %q (%s)", text, state)
	}
	for _, id := range []string{"#up-add", "#up-sort", "#up-copy-json", "#up-import-toggle", "#up-clear-params"} {
		if !disabled(id) {
			t.Errorf("%s is enabled without a URL", id)
		}
	}

	// A sample is read into its components and parameters.
	p.click("#up-sample-rest")
	rest := p.value("#up-url")
	want, err := urltool.Parse(rest)
	if err != nil {
		t.Fatal(err)
	}
	if text, state := verdict(); text != "Valid URL" || state != "ok" {
		t.Errorf("the REST sample reads as %q (%s)", text, state)
	}
	for id, value := range map[string]string{
		"#up-scheme": "https", "#up-username": "", "#up-password": "", "#up-host": "api.example.com", "#up-port": "", "#up-path": "/v2/users",
		"#up-hash": "results", "#up-origin": "https://api.example.com", "#up-query": want.Query,
	} {
		if got := p.value(id); got != value {
			t.Errorf("%s shows %q, want %q", id, got, value)
		}
	}
	var segments []string
	p.run(&segments, `() => Array.from(document.querySelectorAll('#up-segments > li'), (li) => li.textContent)`)
	if !slices.Equal(segments, []string{"v2", "users"}) {
		t.Errorf("the path segments are %v", segments)
	}
	params := urltool.ParseQuery(want.Query)
	list := rows()
	if len(list) != len(params) || len(list) != 7 {
		t.Fatalf("the table has %d rows for %d parameters", len(list), len(params))
	}
	for i, r := range list {
		if r.Key != params[i].Key || r.Value != params[i].Value {
			t.Errorf("row %d is %q = %q, want %q = %q", i+1, r.Key, r.Value, params[i].Key, params[i].Value)
		}
	}
	// Repeated names stay apart, and what is encoded in the URL is shown next to what it says.
	if list[4].Key != "tag" || list[5].Key != "tag" || list[4].Value != "news" || list[5].Value != "tech" {
		t.Errorf("the repeated tag parameter is %+v and %+v", list[4], list[5])
	}
	if list[3].Key != "filter[status]" || list[3].Encoded != "filter%5Bstatus%5D=active" || list[6].Value != "hello world" || list[6].Encoded != "q=hello+world" || list[0].Encoded != "–" {
		t.Errorf("the encoded column reads %q, %q and %q", list[3].Encoded, list[7].Encoded, list[0].Encoded)
	}
	if disabled("#up-add") || disabled("#up-copy-json") {
		t.Error("the parameter controls stay disabled for a valid URL")
	}

	// A component edit rewrites the URL bar and nothing else in it.
	p.fill("#up-host", "api2.example.org")
	p.fill("#up-port", "8443")
	p.fill("#up-path", "v3/people")
	// The field being typed in is left as typed; the others follow the URL.
	if got := p.value("#up-path"); got != "v3/people" {
		t.Errorf("the path field shows %q", got)
	}
	p.fill("#up-hash", "#top")
	wantURL := strings.NewReplacer("api.example.com", "api2.example.org:8443", "/v2/users", "/v3/people", "#results", "#top").Replace(rest)
	if got := p.value("#up-url"); got != wantURL {
		t.Errorf("after editing the components the URL is\n %s\nwant\n %s", got, wantURL)
	}
	if got := p.value("#up-origin"); got != "https://api2.example.org:8443" {
		t.Errorf("the origin is %q", got)
	}
	if got := p.value("#up-path"); got != "/v3/people" {
		t.Errorf("the path field shows %q", got)
	}
	p.fill("#up-port", "99999")
	text, kind := p.status("#up-status")
	if kind != "error" || !strings.HasPrefix(text, "Not applied: The port must be a number") || p.value("#up-url") != wantURL {
		t.Errorf("a port out of range gave %q (%s), and the URL is %q", text, kind, p.value("#up-url"))
	}
	p.fill("#up-port", "")
	p.fill("#up-host", "api.example.com")
	p.fill("#up-path", "/v2/users")
	p.fill("#up-hash", "results")
	if got := p.value("#up-url"); got != rest {
		t.Errorf("putting the components back gave\n %s\nwant\n %s", got, rest)
	}
	if text, _ := p.status("#up-status"); text != "" {
		t.Errorf("the status still says %q", text)
	}

	// A parameter edit is written afresh; the others keep their encoding.
	p.fill(cell(1, 2), "3 & more")
	if got, want := p.value("#up-url"), strings.Replace(rest, "page=2", "page=3%20%26%20more", 1); got != want {
		t.Errorf("after editing a value the URL is\n %s\nwant\n %s", got, want)
	}
	if got := rows()[0].Encoded; got != "page=3%20%26%20more" {
		t.Errorf("the encoded column of the edited row reads %q", got)
	}
	p.fill(cell(1, 2), "2")
	if got := p.value("#up-url"); got != rest {
		t.Errorf("an edit undone should give the URL back, got %s", got)
	}

	// Adding a parameter: it counts once it has a name.
	p.click("#up-add")
	var focused string
	p.run(&focused, `() => document.activeElement.getAttribute('aria-label')`)
	if focused != "Name of parameter 8" {
		t.Errorf("the new row has the focus on %q", focused)
	}
	if p.value("#up-url") != rest {
		t.Error("an empty parameter changed the URL")
	}
	p.fill(cell(8, 1), "x y")
	p.fill(cell(8, 2), "1&2")
	// A new parameter goes at the end of the query, before the fragment.
	withNew := func(query string) string { return strings.Replace(query, "#results", "&", 1) }
	if got := p.value("#up-url"); got != withNew(rest)+"x%20y=1%262#results" {
		t.Errorf("the URL with a new parameter is %s", got)
	}
	p.click("#up-plus")
	if got := p.value("#up-url"); got != withNew(rest)+"x+y=1%262#results" {
		t.Errorf("with + for spaces the URL is %s", got)
	}
	if got := rows()[7]; got.Encoded != "x+y=1%262" {
		t.Errorf("the encoded column in plus mode is %+v", got)
	}
	p.click("#up-plus")
	// Every parameter is written afresh, the one that had a plus sign too.
	if got, want := p.value("#up-url"), withNew(strings.Replace(rest, "q=hello+world", "q=hello%20world", 1))+"x%20y=1%262#results"; got != want {
		t.Errorf("back to %%20 the URL is %s, want %s", got, want)
	}

	// Sort, copy as JSON, delete.
	p.click("#up-sort")
	var keys []string
	for _, r := range rows() {
		keys = append(keys, r.Key)
	}
	if !slices.IsSortedFunc(keys, strings.Compare) || len(keys) != 8 {
		t.Errorf("the keys after sorting are %q", keys)
	}
	p.click("#up-copy-json")
	copiedJSON := lastCopied()
	if wantJSON := urltool.ParamsJSON(urltool.ParseQuery(p.value("#up-query"))); copiedJSON != wantJSON {
		t.Errorf("copied JSON\n%s\nwant\n%s", copiedJSON, wantJSON)
	}
	if !strings.Contains(copiedJSON, "\"tag\": [\n    \"news\",\n    \"tech\"\n  ]") || !strings.Contains(copiedJSON, "\"x y\": \"1&2\"") {
		t.Errorf("the JSON does not group repeated names:\n%s", copiedJSON)
	}
	p.click("#up-params-body > tr:nth-child(1) button")
	if got := len(rows()); got != 7 {
		t.Errorf("%d rows after deleting one", got)
	}

	// Import replaces them; a broken document is explained and changes nothing.
	before := p.value("#up-url")
	p.click("#up-import-toggle")
	if !p.visible("#up-import") {
		t.Fatal("the import box did not open")
	}
	p.fill("#up-import", `{"a": 1`)
	p.click("#up-import-apply")
	text, kind = p.status("#up-import-status")
	if kind != "error" || text != "The JSON ends too early." || p.value("#up-url") != before {
		t.Errorf("a broken document gave %q (%s)", text, kind)
	}
	p.fill("#up-import", `{"page": 2, "tag": ["a", "b c"], "flag": null, "q": "é"}`)
	p.click("#up-import-apply")
	if got := p.value("#up-url"); got != "https://api.example.com/v2/users?page=2&tag=a&tag=b%20c&flag&q=%C3%A9#results" {
		t.Errorf("after importing, the URL is %s", got)
	}
	if p.visible("#up-import") {
		t.Error("the import box stays open")
	}
	p.click("#up-clear-params")
	if got := p.value("#up-url"); got != "https://api.example.com/v2/users#results" || len(rows()) != 0 {
		t.Errorf("after clearing the parameters the URL is %s", got)
	}

	// The URL bar leads: what is typed is read, and a URL that does not hold says why.
	p.fill("#up-url", "http://admin:s3cret@[2001:db8::1]:8080/a%20b/caf%C3%A9?x=%e2%82%ac&y=é#f")
	if text, state := verdict(); state != "warn" || text != "Valid URL, 3 warnings" {
		t.Errorf("a URL with credentials and mixed escapes reads as %q (%s)", text, state)
	}
	if got := warnings(); !slices.Equal(got, []string{urltool.WarnCredentials, urltool.WarnUnsafe, urltool.WarnMixed}) {
		t.Errorf("the warnings are %v", got)
	}
	for id, value := range map[string]string{"#up-username": "admin", "#up-password": "s3cret", "#up-host": "[2001:db8::1]", "#up-port": "8080", "#up-origin": "http://[2001:db8::1]:8080"} {
		if got := p.value(id); got != value {
			t.Errorf("%s shows %q, want %q", id, got, value)
		}
	}
	p.click("#up-sample-ipv6")
	if got := warnings(); !slices.Equal(got, []string{urltool.WarnCredentials}) {
		t.Errorf("the IPv6 sample has the warnings %v", got)
	}
	if text, state := verdict(); text != "Valid URL, 1 warning" || state != "warn" {
		t.Errorf("the IPv6 sample reads as %q (%s)", text, state)
	}
	label := p.text("#up-warnings > li strong")
	if label != "Embedded credentials" {
		t.Errorf("the credentials warning is called %q", label)
	}

	p.fill("#up-url", "example.com/path")
	if text, state := verdict(); text != "Invalid URL" || state != "error" {
		t.Errorf("a URL without a scheme reads as %q (%s)", text, state)
	}
	_, wantErr := urltool.Parse("example.com/path")
	if text, kind := p.status("#up-status"); kind != "error" || text != strings.ToUpper(wantErr.Error()[:1])+wantErr.Error()[1:]+"." {
		t.Errorf("the reason is %q (%s)", text, kind)
	}
	if p.value("#up-host") != "" || !disabled("#up-add") || len(rows()) != 0 {
		t.Error("an invalid URL still shows components or enables the parameter controls")
	}

	// Building from nothing: the URL appears when the parts hold together.
	p.click("#up-clear")
	if text, state := verdict(); text != "Empty" || state != "empty" || p.value("#up-url") != "" {
		t.Errorf("clearing leaves %q (%s)", text, state)
	}
	p.fill("#up-host", "example.com")
	if text, kind := p.status("#up-status"); kind != "error" || !strings.Contains(text, "no scheme") || p.value("#up-url") != "" {
		t.Errorf("a host without a scheme gave %q (%s)", text, kind)
	}
	p.fill("#up-scheme", "https")
	p.fill("#up-path", "/docs/a b")
	p.fill("#up-username", "me")
	if got := p.value("#up-url"); got != "https://me@example.com/docs/a b" {
		t.Errorf("the URL built from components is %q", got)
	}
	if got := warnings(); !slices.Equal(got, []string{urltool.WarnCredentials, urltool.WarnUnsafe}) {
		t.Errorf("the built URL has the warnings %v", got)
	}
	p.click("#up-add")
	p.fill(cell(1, 1), "k")
	p.fill(cell(1, 2), "v")
	if got := p.value("#up-url"); got != "https://me@example.com/docs/a b?k=v" {
		t.Errorf("the URL built with a parameter is %q", got)
	}

	// Every component has its own copy button, and the URL one copies the bar.
	p.click(`[data-copy-target="up-host"]`)
	if got := lastCopied(); got != "example.com" {
		t.Errorf("the host copy gave %q", got)
	}
	p.click(`[data-copy-target="up-url"]`)
	if got := lastCopied(); got != "https://me@example.com/docs/a b?k=v" {
		t.Errorf("the URL copy gave %q", got)
	}

	// The encoder and decoder strip.
	p.click("#up-tab-codec-tab")
	if p.visible("#up-url") || !p.visible("#up-codec-input") {
		t.Fatal("the encode and decode tab did not open")
	}
	p.click("#up-codec-sample")
	sample := p.value("#up-codec-input")
	for id, want := range map[string]string{
		"#up-enc-component": urltool.EncodeURIComponent(sample), "#up-enc-uri": urltool.EncodeURI(sample), "#up-enc-form": urltool.EncodeForm(sample),
	} {
		if got := p.value(id); got != want || got == sample {
			t.Errorf("%s shows %q, want %q", id, got, want)
		}
	}
	input := "caf%C3%A9+au%20lait%2B100%25"
	p.fill("#up-codec-input", input)
	plain, _ := urltool.Decode(input)
	form, _ := urltool.DecodeForm(input)
	if got := p.value("#up-dec-component"); got != plain || got != "café+au lait+100%" {
		t.Errorf("decodeURIComponent shows %q, want %q", got, plain)
	}
	if got := p.value("#up-dec-form"); got != form || got != "café au lait+100%" {
		t.Errorf("form decoding shows %q, want %q", got, form)
	}
	if text, _ := p.status("#up-codec-status"); text != "" {
		t.Errorf("a clean text gave the note %q", text)
	}
	p.fill("#up-codec-input", "50%+%E2%82")
	if text, kind := p.status("#up-codec-status"); kind != "warn" || text == "" {
		t.Errorf("an invalid escape gave %q (%s)", text, kind)
	}
	if got := p.value("#up-dec-component"); got != "50%+%E2%82" {
		t.Errorf("the decoded text is %q", got)
	}
	p.click(`[data-copy-target="up-enc-uri"]`)
	if got := lastCopied(); got != urltool.EncodeURI("50%+%E2%82") {
		t.Errorf("the encodeURI copy gave %q", got)
	}

	var inline int
	p.run(&inline, `() => document.querySelectorAll('[style]').length`)
	if inline != 0 {
		t.Errorf("%d elements carry a style attribute", inline)
	}
}

func TestRegexTester(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/regex-tester/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	copied := func() []string {
		var list []string
		p.run(&list, `() => window.__copied`)
		return list
	}
	pill := func() (state, label string) {
		p.run(&state, `() => document.querySelector('#rx-validity').dataset.state`)
		return state, p.text("#rx-validity")
	}

	// Starts empty and clean.
	if state, label := pill(); state != "empty" || label != "Empty" {
		t.Errorf("initial pill = %q (%s), want Empty (empty)", label, state)
	}
	if p.visible("#rx-snippet") {
		t.Error("error snippet should be hidden on empty page")
	}

	// Load sample (Email address preset by default) and verify matches, groups, highlights, replace, and explain.
	p.click("#rx-sample")
	p.wait("email sample loaded", `() => document.querySelector('#rx-validity').dataset.state === 'valid' && document.querySelector('#rx-stat-matches').textContent === '4'`)

	sample := regextool.Samples()[0]
	wantMatch, err := regextool.Test(sample.Pattern, sample.Flags, sample.Input)
	if err != nil {
		t.Fatal(err)
	}
	wantRep, err := regextool.Replace(sample.Pattern, sample.Flags, sample.Input, sample.Replacement)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.text("#rx-stat-groups"); got != fmt.Sprint(wantMatch.GroupCount) {
		t.Errorf("groups stat = %q, want %d", got, wantMatch.GroupCount)
	}
	// Highlighted preview preserves test text verbatim and alternates match classes + capture groups.
	var hl struct {
		Text   string
		MarkA  int
		MarkB  int
		Groups int
	}
	p.run(&hl, `() => ({
		text: document.querySelector('#rx-highlight').textContent,
		markA: document.querySelectorAll('#rx-highlight mark.rx-hl-a').length,
		markB: document.querySelectorAll('#rx-highlight mark.rx-hl-b').length,
		groups: document.querySelectorAll('#rx-highlight .rx-grp-1, #rx-highlight .rx-grp-2').length,
	})`)
	if hl.Text != sample.Input {
		t.Errorf("highlight text differs from input")
	}
	if hl.MarkA != 2 || hl.MarkB != 2 || hl.Groups < 8 {
		t.Errorf("unexpected highlight marks: %+v", hl)
	}

	// Matches panel lists all 4 matches with named groups and 1-click Copy.
	var matchCards int
	p.run(&matchCards, `() => document.querySelectorAll('#rx-matches .rx-match-card').length`)
	if matchCards != 4 {
		t.Errorf("match cards = %d, want 4", matchCards)
	}
	p.click(`#rx-matches button[aria-label="Copy match 1"]`)
	if got := copied(); len(got) != 1 || got[0] != "support@libreutils.org" {
		t.Errorf("copy match 1 wrote %q", got)
	}
	p.click(`#rx-matches button[aria-label="Copy group 2 (domain) of match 1"]`)
	if got := copied(); got[len(got)-1] != "libreutils.org" {
		t.Errorf("copy group 2 wrote %q", got[len(got)-1])
	}

	// Copy pattern button copies /pattern/flags.
	p.click("#rx-copy-pattern")
	if got := copied(); got[len(got)-1] != "/"+sample.Pattern+"/"+sample.Flags {
		t.Errorf("copy pattern wrote %q", got[len(got)-1])
	}

	// Switch to Replace tab and verify replacement output matches Go engine.
	p.click("#rx-tab-replace-tab")
	if got := p.value("#rx-replace-output"); got != wantRep.Output {
		t.Errorf("replace output = %q, want %q", got, wantRep.Output)
	}
	if got := p.text("#rx-replace-count"); got != "4 replacements" {
		t.Errorf("replace count = %q, want 4 replacements", got)
	}
	p.click(`[data-copy-target="rx-replace-output"]`)
	if got := copied(); got[len(got)-1] != wantRep.Output {
		t.Errorf("copy replaced wrote %q", got[len(got)-1])
	}

	// Switch to Explain tab and verify structured AST tree & flag notes.
	p.click("#rx-tab-explain-tab")
	var expView struct {
		Flags int
		Nodes int
		Text  string
	}
	p.run(&expView, `() => ({
		flags: document.querySelectorAll('#rx-explain-flags .rx-flag-item').length,
		nodes: document.querySelectorAll('#rx-explain .rx-node').length,
		text: document.querySelector('#rx-explain').textContent,
	})`)
	if expView.Flags != 1 || expView.Nodes < 5 || !strings.Contains(expView.Text, `Named capturing group #1 "user"`) {
		t.Errorf("unexpected explain tree: %+v", expView)
	}

	// Toggle flags (turn off g -> only 1 match; switch preset to log-line -> gm flags).
	p.click("#rx-tab-matches-tab")
	p.click("#rx-flag-g")
	p.wait("non-global 1 match", `() => document.querySelector('#rx-stat-matches').textContent === '1'`)
	p.set("#rx-preset", "log-line")
	p.wait("log-line sample", `() => document.querySelector('#rx-stat-matches').textContent === '3' && document.querySelector('#rx-stat-flags').textContent === '/gm'`)

	// Invalid pattern shows error callout and caret snippet cleanly.
	p.fill("#rx-pattern", "(?<bad>[z-a]+")
	p.wait("invalid state", `() => document.querySelector('#rx-validity').dataset.state === 'invalid'`)
	msg, kind := p.status("#rx-status")
	if kind != "error" || !strings.Contains(msg, "range out of order") {
		t.Errorf("invalid regex status = %q (%s)", msg, kind)
	}
	if !p.visible("#rx-snippet") {
		t.Error("expected caret error snippet for invalid regex")
	}

	// Zero-width match safety: pattern matching empty strings must terminate cleanly.
	p.fill("#rx-pattern", "a*")
	p.fill("#rx-input", "bb")
	p.wait("zero-width valid", `() => document.querySelector('#rx-validity').dataset.state === 'valid' && document.querySelector('#rx-stat-matches').textContent === '3'`)

	// Mobile layout has zero horizontal overflow across all three tabs.
	p.set("#rx-preset", "iso-date")
	p.wait("iso-date loaded", `() => document.querySelector('#rx-stat-matches').textContent === '3'`)
	p.viewport(390, 844, true)
	for _, tab := range []string{"matches", "replace", "explain"} {
		p.click("#rx-tab-" + tab + "-tab")
		var overflow float64
		p.run(&overflow, `() => document.documentElement.scrollWidth - window.innerWidth`)
		if overflow > 0 {
			t.Errorf("mobile %s tab overflows by %.0fpx", tab, overflow)
		}
	}
	p.viewport(1280, 800, false)

	// Clear resets pattern, input, replace, and state.
	p.click("#rx-clear")
	if state, _ := pill(); state != "empty" || p.value("#rx-pattern") != "" || p.value("#rx-input") != "" || p.value("#rx-replace") != "" {
		t.Errorf("clear did not reset: state=%q pattern=%q input=%q", state, p.value("#rx-pattern"), p.value("#rx-input"))
	}
}

func TestUUIDULID(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/uuid-ulid/")

	// Record clipboard writes in headless Chromium.
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', {
			value: { writeText: async (text) => { window.__copied.push(text); } },
			configurable: true,
		});
	}`)

	// 1. Default view generates a valid RFC 9562 UUID v7 in single-item mode.
	first := p.value("#uu-output")
	info, err := uuidulid.Inspect(first)
	if err != nil || info.Type != "UUID v7" || info.Variant != "RFC 9562 / RFC 4122" {
		t.Fatalf("initial output = %q (info=%+v, err=%v), want valid UUID v7", first, info, err)
	}
	if !p.visible("#uu-single-wrap") || p.visible("#uu-bulk-wrap") {
		t.Error("expected single-item view on load")
	}

	// Regenerating produces a strictly monotonic UUID v7.
	p.click("#uu-regenerate")
	second := p.value("#uu-output")
	if second <= first {
		t.Errorf("regenerated UUID v7 %q is not strictly greater than %q", second, first)
	}

	// Style and casing options reformat the same UUID without regenerating.
	p.set("#uu-style", "compact")
	if got := p.value("#uu-output"); got != strings.ReplaceAll(second, "-", "") {
		t.Errorf("compact format = %q, want %q", got, strings.ReplaceAll(second, "-", ""))
	}
	p.set("#uu-style", "urn")
	p.click("#uu-upper")
	if got, want := p.value("#uu-output"), "urn:uuid:"+strings.ToUpper(second); got != want {
		t.Errorf("uppercase URN = %q, want %q", got, want)
	}
	p.set("#uu-style", "braces")
	if got, want := p.value("#uu-output"), "{"+strings.ToUpper(second)+"}"; got != want {
		t.Errorf("uppercase braces = %q, want %q", got, want)
	}
	p.click("#uu-upper")
	p.set("#uu-style", "plain")

	// 2. UUID v4 generation.
	p.set("#uu-kind", "uuidv4")
	v4Str := p.value("#uu-output")
	if v4Info, err := uuidulid.Inspect(v4Str); err != nil || v4Info.Type != "UUID v4" {
		t.Errorf("UUID v4 output = %q (%+v, %v)", v4Str, v4Info, err)
	}

	// 3. ULID generation (hides UUID formatting controls).
	p.set("#uu-kind", "ulid")
	ulidStr := p.value("#uu-output")
	if uInfo, err := uuidulid.Inspect(ulidStr); err != nil || uInfo.Type != "ULID" || len(ulidStr) != 26 {
		t.Errorf("ULID output = %q (%+v, %v)", ulidStr, uInfo, err)
	}
	if p.visible("#uu-format-fields") {
		t.Error("UUID formatting fields should be hidden for ULID")
	}

	// 4. Deterministic UUID v5 generation (RFC 9562 Appendix A.4 vector + custom namespace).
	p.set("#uu-kind", "uuidv5")
	if got, want := p.value("#uu-output"), "2ed6657d-e927-568b-95e1-2665a8aea6a2"; got != want {
		t.Errorf("UUID v5 DNS www.example.com = %q, want %q", got, want)
	}
	p.set("#uu-ns", "url")
	p.fill("#uu-name", "https://libreutils.org")
	wantURLV5 := uuidulid.GenerateV5(uuidulid.NamespaceURL, "https://libreutils.org").String()
	if got := p.value("#uu-output"); got != wantURLV5 {
		t.Errorf("UUID v5 URL = %q, want %q", got, wantURLV5)
	}
	p.set("#uu-ns", "custom")
	p.fill("#uu-ns-custom", "not-a-uuid")
	if message, kind := p.status("#uu-gen-status"); kind != "error" || message == "" {
		t.Errorf("invalid custom namespace status = (%q, %q), want error", message, kind)
	}
	p.fill("#uu-ns-custom", uuidulid.NamespaceOID.String())
	wantCustomV5 := uuidulid.GenerateV5(uuidulid.NamespaceOID, "https://libreutils.org").String()
	if got := p.value("#uu-output"); got != wantCustomV5 {
		t.Errorf("UUID v5 custom namespace = %q, want %q", got, wantCustomV5)
	}

	// 5. Bulk generation (10 monotonic UUID v7s), Copy all (JSON/CSV/newline) and Download .txt.
	p.set("#uu-kind", "uuidv7")
	p.click(`.uu-qty-preset[data-qty="10"]`)
	if !p.visible("#uu-bulk-wrap") || p.visible("#uu-single-wrap") {
		t.Fatal("expected bulk list view for quantity 10")
	}
	var bulkItems []string
	p.run(&bulkItems, `() => Array.from(document.querySelectorAll('#uu-bulk-list .uu-bulk-val'), (el) => el.textContent)`)
	if len(bulkItems) != 10 {
		t.Fatalf("bulk count = %d, want 10", len(bulkItems))
	}
	for i, item := range bulkItems {
		if info, err := uuidulid.Inspect(item); err != nil || info.Type != "UUID v7" {
			t.Fatalf("bulk item[%d] %q invalid: %+v, %v", i, item, info, err)
		}
		if i > 0 && item <= bulkItems[i-1] {
			t.Fatalf("bulk UUID v7 not monotonic at %d: %q <= %q", i, item, bulkItems[i-1])
		}
	}

	p.set("#uu-export-format", "json")
	p.click("#uu-copy-all")
	var copied []string
	p.run(&copied, `() => window.__copied`)
	wantJSON, _ := uuidulid.FormatBatch(bulkItems, uuidulid.ExportJSON)
	if len(copied) == 0 || copied[len(copied)-1] != wantJSON {
		t.Errorf("Copy all JSON mismatch:\n got: %q\nwant: %q", copied, wantJSON)
	}

	p.set("#uu-export-format", "csv")
	dlName, dlData := p.download(func() { p.click("#uu-download-bulk") })
	wantCSV, _ := uuidulid.FormatBatch(bulkItems, uuidulid.ExportCSV)
	if dlName != "uuids.txt" || string(dlData) != wantCSV+"\n" {
		t.Errorf("bulk download = (%q, %q), want (uuids.txt, %q)", dlName, string(dlData), wantCSV+"\n")
	}

	// 6. Clicking Inspect on a generated row opens Inspect & Convert tab with that ID.
	p.click(`#uu-bulk-list li:first-child button:last-child`)
	if !p.visible("#uu-tab-inspect") || p.value("#uu-inspect-input") != bulkItems[0] {
		t.Fatalf("Inspect button did not open inspector for %q (got %q)", bulkItems[0], p.value("#uu-inspect-input"))
	}
	if p.text("#uu-validity") != "Valid" || p.text("#uu-type-label") != "UUID v7" {
		t.Errorf("inspector header = (%q, %q), want (Valid, UUID v7)", p.text("#uu-validity"), p.text("#uu-type-label"))
	}
	var byteCount int
	p.run(&byteCount, `() => document.querySelectorAll('#uu-byte-grid .uu-byte').length`)
	if byteCount != 16 {
		t.Errorf("hex byte grid has %d cells, want 16", byteCount)
	}

	// 7. Inspect UUID v1 (Gregorian timestamp + clock_seq + node), ULID -> UUID conversion, and invalid input.
	p.fill("#uu-inspect-input", "C232AB00-9414-11EC-B3C8-9F6BDECED846")
	if p.text("#uu-validity") != "Valid" || p.text("#uu-type-label") != "UUID v1" {
		t.Errorf("UUID v1 inspect header = (%q, %q)", p.text("#uu-validity"), p.text("#uu-type-label"))
	}
	metaText := p.text("#uu-meta-spec")
	for _, want := range []string{"2022-02-22T19:22:22.000Z", "1645557742000", "9f:6b:de:ce:d8:46"} {
		if !strings.Contains(metaText, want) {
			t.Errorf("UUID v1 metadata lacks %q:\n%s", want, metaText)
		}
	}

	p.fill("#uu-inspect-input", "01ARZ3NDEKTSV4RRFFQ69G5FAV")
	if p.text("#uu-validity") != "Valid" || p.text("#uu-type-label") != "ULID" {
		t.Errorf("ULID inspect header = (%q, %q)", p.text("#uu-validity"), p.text("#uu-type-label"))
	}
	wantConvUUID, _ := uuidulid.ULIDToUUID("01ARZ3NDEKTSV4RRFFQ69G5FAV")
	if formsText := p.text("#uu-forms-list"); !strings.Contains(formsText, wantConvUUID) {
		t.Errorf("ULID canonical forms lacks converted UUID %q:\n%s", wantConvUUID, formsText)
	}

	// Invalid ULID (overflow) shows Invalid pill and error status.
	p.fill("#uu-inspect-input", "80000000000000000000000000")
	if p.text("#uu-validity") != "Invalid" || p.visible("#uu-inspect-result") {
		t.Errorf("invalid ULID state: pill=%q resultVisible=%v", p.text("#uu-validity"), p.visible("#uu-inspect-result"))
	}
	if message, kind := p.status("#uu-inspect-status"); kind != "error" || message == "" {
		t.Errorf("invalid ULID status = (%q, %q), want error", message, kind)
	}

	// Clear resets inspector cleanly.
	p.click("#uu-inspect-clear")
	if p.value("#uu-inspect-input") != "" || p.text("#uu-validity") != "Empty" {
		t.Errorf("clear did not reset inspector: value=%q pill=%q", p.value("#uu-inspect-input"), p.text("#uu-validity"))
	}

	// 8. Narrow 320px viewport has zero horizontal overflow on both tabs.
	p.viewport(320, 640, true)
	p.click("#uu-inspect-sample")
	if wide := overflow(p); wide != "" {
		t.Errorf("Inspect tab at 320px: %s", wide)
	}
	p.click("#uu-tab-generate-tab")
	if wide := overflow(p); wide != "" {
		t.Errorf("Generate tab (bulk) at 320px: %s", wide)
	}
}

func TestTimestampConverter(t *testing.T) {
	p := newPage(t)
	// A browser in Madrid, and a clock that starts at 2026-01-01T00:00:00Z
	// and runs at the speed of the real one.
	const base = 1767225600
	p.cmd("Emulation.setTimezoneOverride", map[string]any{"timezoneId": "Europe/Madrid"})
	p.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `(() => {
		const start = performance.now();
		Date.now = () => ` + strconv.Itoa(base*1000) + ` + Math.floor(performance.now() - start);
	})()`})
	p.open(baseURL + "/tools/timestamp-converter/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	copied := func() []string {
		var list []string
		p.run(&list, `() => window.__copied`)
		return list
	}
	madrid, err := timestamp.ParseZone("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	resultKeys := []string{"seconds", "milliseconds", "microseconds", "nanoseconds", "iso-utc", "iso-local", "rfc2822", "human-local", "human-utc", "relative", "day-of-year", "iso-week", "leap-year"}
	results := func() map[string]string {
		t.Helper()
		var got map[string]string
		p.run(&got, `(keys) => Object.fromEntries(keys.map((key) => [key, document.querySelector('#tc-out-' + key).textContent]))`, resultKeys)
		return got
	}
	// wantResults is what the engine says about an instant, in a zone.
	wantResults := func(at timestamp.Instant, zone timestamp.Zone) map[string]string {
		d := timestamp.Describe(at, zone, timestamp.Instant{Sec: base})
		leap := "No"
		if d.LeapYear {
			leap = "Yes"
		}
		return map[string]string{
			"seconds": d.Seconds, "milliseconds": d.Milliseconds, "microseconds": d.Microseconds, "nanoseconds": d.Nanoseconds,
			"iso-utc": d.ISOUTC, "iso-local": d.ISOLocal, "rfc2822": d.RFC2822, "human-local": d.HumanLocal, "human-utc": d.HumanUTC,
			"day-of-year": strconv.Itoa(d.DayOfYear), "iso-week": d.ISOWeek, "leap-year": leap,
		}
	}
	// checkResults compares every line but the relative time, which depends
	// on how long the page has been open.
	checkResults := func(what string, at timestamp.Instant, zone timestamp.Zone) {
		t.Helper()
		got := results()
		for key, want := range wantResults(at, zone) {
			if got[key] != want {
				t.Errorf("%s: %s is %q, want %q", what, key, got[key], want)
			}
		}
	}
	type world struct{ Zone, Date, Time, Offset, Against, Badge, Class string }
	worldRows := func() []world {
		t.Helper()
		var rows []world
		p.run(&rows, `() => Array.from(document.querySelectorAll('#tc-world tr')).map((tr) => {
			const cells = tr.querySelectorAll('th, td');
			const badge = tr.querySelector('.tc-badge');
			return {
				Zone: tr.querySelector('.tc-zone-name')?.textContent ?? '',
				Date: tr.querySelector('.tc-date')?.textContent ?? '',
				Time: tr.querySelector('.tc-time')?.textContent ?? '',
				Offset: cells[2]?.textContent ?? '',
				Against: cells[3]?.textContent ?? '',
				Badge: badge?.textContent ?? '',
				Class: badge?.className ?? '',
			};
		})`)
		return rows
	}
	zoneOf := func(name string) timestamp.Zone {
		t.Helper()
		if name == "Local" {
			name = "Europe/Madrid"
		}
		zone, err := timestamp.ParseZone(name)
		if err != nil {
			t.Fatal(err)
		}
		return zone
	}
	// checkWorld compares the table with the engine, row by row.
	checkWorld := func(what string, at timestamp.Instant, names ...string) {
		t.Helper()
		rows := worldRows()
		if len(rows) != len(names) {
			t.Fatalf("%s: the table has %d rows, want %d: %+v", what, len(rows), len(names), rows)
		}
		labels := map[string]string{"business": "Business hours", "off": "Off hours", "weekend": "Weekend"}
		for i, name := range names {
			want := timestamp.Row(at, zoneOf(name), madrid)
			against := want.Difference
			if name == "Local" {
				against = "you"
			}
			got := rows[i]
			if got.Zone != name || got.Date != want.Date || got.Time != want.Time || got.Offset != want.Offset || got.Against != against ||
				got.Badge != want.Weekday+" · "+labels[want.Daypart] || !strings.Contains(got.Class, "tc-"+map[string]string{"business": "business", "off": "off", "weekend": "weekend"}[want.Daypart]) {
				t.Errorf("%s: row %d is %+v, want %+v (against %s)", what, i, got, want, against)
			}
		}
	}
	defaultZones := timestamp.DefaultZones()
	setDateTime := func(value string) {
		t.Helper()
		p.run(nil, `(value) => {
			const node = document.querySelector('#tc-datetime');
			node.value = value;
			node.dispatchEvent(new Event('input', { bubbles: true }));
		}`, value)
	}
	status := func() (string, string) { return p.status("#tc-status") }

	// The clock at the top ticks, pauses and resumes, and copies what it shows.
	p.wait("the clock", `(base) => Number(document.querySelector('#tc-now-sec').textContent) >= base`, base)
	if got := p.text("#tc-now-iso"); !strings.HasPrefix(got, "2026-01-01T00:0") || !strings.HasSuffix(got, "Z") {
		t.Errorf("the clock reads %q in ISO 8601", got)
	}
	if got := p.text("#tc-now-state"); got != "Live" {
		t.Errorf("the clock is %q", got)
	}
	first := p.text("#tc-now-ms")
	p.wait("the milliseconds to move", `(first) => document.querySelector('#tc-now-ms').textContent !== first`, first)
	p.click("#tc-pause")
	if p.text("#tc-pause") != "Resume" || p.text("#tc-now-state") != "Paused" {
		t.Errorf("after Pause: %q, %q", p.text("#tc-pause"), p.text("#tc-now-state"))
	}
	frozen, frozenISO := p.text("#tc-now-ms"), p.text("#tc-now-iso")
	time.Sleep(400 * time.Millisecond)
	if p.text("#tc-now-ms") != frozen || p.text("#tc-now-iso") != frozenISO {
		t.Error("the clock moved while paused")
	}
	p.click(`[data-copy-target="tc-now-sec"]`)
	p.click(`[data-copy-target="tc-now-iso"]`)
	if got := copied(); len(got) != 2 || got[0] != p.text("#tc-now-sec") || got[1] != frozenISO {
		t.Errorf("Copy seconds and Copy ISO wrote %q", got)
	}
	p.click("#tc-pause")
	p.wait("the clock to run again", `(frozen) => document.querySelector('#tc-now-ms').textContent !== frozen`, frozen)
	if p.text("#tc-pause") != "Pause" || p.text("#tc-now-state") != "Live" {
		t.Errorf("after Resume: %q, %q", p.text("#tc-pause"), p.text("#tc-now-state"))
	}

	// The page starts on the current moment, in the browser's own zone.
	if got := p.value("#tc-zone"); got != "Local" {
		t.Errorf("the zone starts as %q", got)
	}
	startedAt, err := strconv.ParseInt(p.value("#tc-input"), 10, 64)
	if err != nil || startedAt < base || startedAt > base+120 {
		t.Fatalf("the page starts on %q", p.value("#tc-input"))
	}
	checkResults("the start", timestamp.Instant{Sec: startedAt}, madrid)
	if text, kind := status(); kind != "ok" || text != "Read as Unix seconds (detected from its length)." {
		t.Errorf("the status says %q (%s)", text, kind)
	}
	checkWorld("the start", timestamp.Instant{Sec: startedAt}, defaultZones...)
	if got := p.text("#tc-world tr:first-child .tc-zone-sub"); got != "Europe/Madrid" {
		t.Errorf("the local row names the zone %q", got)
	}
	if want := p.text("#tc-input"); want != p.text("#tc-out-seconds") {
		t.Errorf("the text is %q and the seconds %q", want, p.text("#tc-out-seconds"))
	}
	var datetime string
	p.run(&datetime, `() => document.querySelector('#tc-datetime').value`)
	if !strings.HasPrefix(datetime, "2026-01-01T01:00") {
		t.Errorf("the date field shows %q for a browser in Madrid", datetime)
	}

	// Numbers: each unit, a fraction, a negative, and a unit chosen by hand.
	for _, c := range []struct {
		text, note string
		at         timestamp.Instant
	}{
		{"1767225600", "seconds", timestamp.Instant{Sec: 1767225600}},
		{"1767225600123", "milliseconds", timestamp.Instant{Sec: 1767225600, Nsec: 123_000_000}},
		{"1767225600123456", "microseconds", timestamp.Instant{Sec: 1767225600, Nsec: 123_456_000}},
		{"1767225600123456789", "nanoseconds", timestamp.Instant{Sec: 1767225600, Nsec: 123_456_789}},
		{"1767225600.5", "seconds", timestamp.Instant{Sec: 1767225600, Nsec: 500_000_000}},
		{"-1.5", "seconds", timestamp.Instant{Sec: -2, Nsec: 500_000_000}},
		{"1782864000", "seconds", timestamp.Instant{Sec: 1782864000}},
	} {
		p.fill("#tc-input", c.text)
		p.wait("the results for "+c.text, `(want) => document.querySelector('#tc-out-seconds').textContent === want`, wantResults(c.at, madrid)["seconds"])
		checkResults(c.text, c.at, madrid)
		if text, kind := status(); kind != "ok" || !strings.HasPrefix(text, "Read as Unix "+c.note) {
			t.Errorf("%s: the status says %q (%s)", c.text, text, kind)
		}
		checkWorld(c.text, c.at, defaultZones...)
	}
	p.fill("#tc-input", "1500")
	p.set("#tc-unit", "ms")
	p.wait("a count of milliseconds", `() => document.querySelector('#tc-out-milliseconds').textContent === '1500'`)
	p.set("#tc-unit", "ns")
	p.wait("a count of nanoseconds", `() => document.querySelector('#tc-out-nanoseconds').textContent === '1500'`)
	p.set("#tc-unit", "s")
	p.fill("#tc-input", "999999999999999")
	if text, kind := p.waitStatus("#tc-status"); kind != "error" || text != timestamp.MsgRange {
		t.Errorf("seconds beyond year 9999: %q (%s)", text, kind)
	}
	p.set("#tc-unit", "auto")

	// Dates in every spelling: the same moment from each.
	moment := timestamp.Instant{Sec: 1781517600}
	for _, spelling := range []string{
		"2026-06-15T12:00:00+02:00", "2026-06-15T10:00:00Z", "2026-06-15 10:00:00 UTC", "2026-06-15T12:00:00", "20260615T100000Z",
		"Mon, 15 Jun 2026 12:00:00 +0200", "Mon, 15 Jun 2026 06:00:00 EDT", "Monday, 15 June 2026 10:00 GMT",
	} {
		p.fill("#tc-input", spelling)
		p.wait("the date "+spelling, `(want) => document.querySelector('#tc-out-seconds').textContent === want`, "1781517600")
		checkResults(spelling, moment, madrid)
		if text, kind := status(); kind != "ok" || !strings.HasPrefix(text, "Read as ") {
			t.Errorf("%s: the status says %q (%s)", spelling, text, kind)
		}
	}
	p.fill("#tc-input", "2026-06-15 12:00")
	if text, _ := status(); !strings.Contains(text, "without an offset, so in your local zone (Europe/Madrid)") {
		t.Errorf("a date without an offset: %q", text)
	}
	p.fill("#tc-input", "Thu, 01 Jan 2026 00:00:00 +0000")
	if text, _ := status(); text != "Read as an RFC 2822 date at UTC+00:00." {
		t.Errorf("an RFC 2822 date: %q", text)
	}

	// The relative time counts from the clock of the page.
	for _, c := range []struct{ text, want string }{
		{"1577836800", "6 years ago"}, {"1767225000", "just now|seconds ago|minutes ago"}, {"1767312000", "in 23 hours|in 1 day"},
		{"1830297600", "in 1 year"}, {"1771000000", "in 1 month"},
	} {
		p.fill("#tc-input", c.text)
		p.wait("the relative time of "+c.text, `(text) => document.querySelector('#tc-input').value === text && document.querySelector('#tc-out-seconds').textContent !== ''`, c.text)
		got := p.text("#tc-out-relative")
		ok := false
		for want := range strings.SplitSeq(c.want, "|") {
			ok = ok || strings.Contains(got, want)
		}
		if !ok {
			t.Errorf("%s is %q relative to now, want %s", c.text, got, c.want)
		}
	}

	// Things that cannot be read say so, and clear what was there.
	for _, c := range []struct{ text, want string }{
		{"banana", timestamp.MsgUnreadable}, {"2026-02-30", timestamp.MsgNoSuchDate}, {"253402300800", ""}, {"1.2.3", timestamp.MsgUnreadable},
	} {
		p.fill("#tc-input", "1767225600")
		p.wait("a good timestamp", `() => document.querySelector('#tc-out-seconds').textContent === '1767225600'`)
		p.fill("#tc-input", c.text)
		if c.want == "" {
			continue
		}
		if text, kind := p.waitStatus("#tc-status"); kind != "error" || text != c.want {
			t.Errorf("%q: the status says %q (%s), want %q", c.text, text, kind, c.want)
		}
		if got := p.text("#tc-out-seconds"); got != "–" {
			t.Errorf("%q: the results still show %q", c.text, got)
		}
		// The date field must not keep the moment from before next to the error.
		if got := p.value("#tc-datetime"); got != "" {
			t.Errorf("%q: the date field still shows %q", c.text, got)
		}
		var disabled int
		p.run(&disabled, `() => document.querySelectorAll('.tc-quick:disabled').length`)
		if disabled != 7 {
			t.Errorf("%q: %d quick buttons are disabled, want 7", c.text, disabled)
		}
		if rows := worldRows(); len(rows) != 1 || rows[0].Zone != "" {
			t.Errorf("%q: the world table shows %+v", c.text, rows)
		}
	}
	p.fill("#tc-input", "")
	if text, kind := status(); text != "" || kind == "error" || p.text("#tc-out-seconds") != "–" {
		t.Errorf("an empty field: %q (%s), %q", text, kind, p.text("#tc-out-seconds"))
	}
	if got := p.value("#tc-datetime"); got != "" {
		t.Errorf("an empty field leaves %q in the date field", got)
	}

	// The time zone: a preset, a name typed in, an offset, a name that does not exist.
	p.fill("#tc-input", "1767225600")
	tokyo, _ := timestamp.ParseZone("Asia/Tokyo")
	p.click(`[data-zone="Asia/Tokyo"]`)
	p.wait("Tokyo", `() => document.querySelector('#tc-out-iso-local').textContent.endsWith('+09:00')`)
	checkResults("Tokyo", timestamp.Instant{Sec: 1767225600}, tokyo)
	if got := p.value("#tc-zone"); got != "Asia/Tokyo" {
		t.Errorf("the preset left %q in the field", got)
	}
	var pressed []string
	p.run(&pressed, `() => Array.from(document.querySelectorAll('.tc-preset[aria-pressed="true"]')).map((b) => b.dataset.zone)`)
	if len(pressed) != 1 || pressed[0] != "Asia/Tokyo" {
		t.Errorf("the pressed presets are %v", pressed)
	}
	p.fill("#tc-input", "2026-01-01 09:00:00")
	p.wait("a date read in Tokyo", `() => document.querySelector('#tc-out-seconds').textContent === '1767225600'`)
	if text, _ := status(); !strings.Contains(text, "so in Asia/Tokyo") {
		t.Errorf("a date in Tokyo: %q", text)
	}
	cairo, _ := timestamp.ParseZone("Africa/Cairo")
	p.set("#tc-zone", "africa/cairo")
	p.wait("Cairo", `() => document.querySelector('#tc-out-iso-local').textContent.endsWith('+02:00')`)
	// The text "2026-01-01 09:00:00" now reads as Cairo time.
	checkResults("Cairo", timestamp.Instant{Sec: 1767250800}, cairo)
	p.set("#tc-zone", "UTC+05:30")
	p.wait("an offset", `() => document.querySelector('#tc-out-iso-local').textContent.endsWith('+05:30')`)
	p.set("#tc-zone", "Mars/Olympus")
	if text, kind := p.waitStatus("#tc-zone-status"); kind != "error" || !strings.Contains(text, `"Mars/Olympus"`) {
		t.Errorf("an unknown zone: %q (%s)", text, kind)
	}
	if !strings.HasSuffix(p.text("#tc-out-iso-local"), "+05:30") {
		t.Error("an unknown zone changed the results")
	}
	p.click(`[data-zone="Local"]`)
	p.wait("the local zone", `() => document.querySelector('#tc-out-iso-local').textContent.endsWith('+01:00')`)
	if text, _ := p.status("#tc-zone-status"); text != "" {
		t.Errorf("the zone status says %q", text)
	}

	// From a date to a timestamp, including the two hours a change of clocks
	// makes ambiguous: the one that happens twice and the one that does not happen.
	for _, c := range []struct {
		value string
		zone  string
		wall  timestamp.Wall
	}{
		{"2026-01-01T01:00:00.000", "Europe/Madrid", timestamp.Wall{Year: 2026, Month: 1, Day: 1, Hour: 1}},
		{"2026-03-29T02:30:00.000", "Europe/Madrid", timestamp.Wall{Year: 2026, Month: 3, Day: 29, Hour: 2, Minute: 30}},
		{"2026-10-25T02:30:15.250", "Europe/Madrid", timestamp.Wall{Year: 2026, Month: 10, Day: 25, Hour: 2, Minute: 30, Second: 15, Nsec: 250_000_000}},
		{"2026-11-01T01:30:00.000", "America/New_York", timestamp.Wall{Year: 2026, Month: 11, Day: 1, Hour: 1, Minute: 30}},
		{"1999-12-31T23:59:59.999", "Australia/Lord_Howe", timestamp.Wall{Year: 1999, Month: 12, Day: 31, Hour: 23, Minute: 59, Second: 59, Nsec: 999_000_000}},
	} {
		p.set("#tc-zone", c.zone)
		zone := zoneOf(c.zone)
		want, err := zone.FromLocal(c.wall)
		if err != nil {
			t.Fatal(err)
		}
		setDateTime(c.value)
		p.wait("the date "+c.value, `(want) => document.querySelector('#tc-out-nanoseconds').textContent === want`, wantResults(want, zone)["nanoseconds"])
		checkResults(c.value+" in "+c.zone, want, zone)
		if got, wantText := p.value("#tc-input"), timestamp.FormatEpoch(want, timestamp.Seconds); got != wantText {
			t.Errorf("%s in %s: the text field shows %q, want %q", c.value, c.zone, got, wantText)
		}
	}
	p.set("#tc-zone", "Europe/Madrid")
	setDateTime("2026-03-28T12:00:00.000")
	start, _ := madrid.FromLocal(timestamp.Wall{Year: 2026, Month: 3, Day: 28, Hour: 12})
	p.wait("noon in Madrid", `(want) => document.querySelector('#tc-out-seconds').textContent === want`, strconv.FormatInt(start.Sec, 10))

	// The quick buttons move the moment: by exact hours, by days on the calendar of the zone.
	plus1d, _ := madrid.AddDays(start, 1)
	steps := []struct {
		shift string
		want  timestamp.Instant
	}{
		{"+1h", timestamp.Instant{Sec: start.Sec + 3600}},
		{"-1h", start},
		{"+1d", plus1d}, // across the change of clocks: 23 hours later, noon again
	}
	for _, step := range steps {
		p.click(`[data-shift="` + step.shift + `"]`)
		p.wait("the shift "+step.shift, `(want) => document.querySelector('#tc-out-seconds').textContent === want`, strconv.FormatInt(step.want.Sec, 10))
		checkResults(step.shift, step.want, madrid)
	}
	if got := p.text("#tc-out-iso-local"); got != "2026-03-29T12:00:00+02:00" {
		t.Errorf("a day after noon on the 28th is %s", got)
	}
	var wall string
	p.run(&wall, `() => document.querySelector('#tc-datetime').value`)
	if wall != "2026-03-29T12:00" {
		t.Errorf("the date field shows %q after +1d", wall)
	}
	cursor := plus1d
	for _, step := range []struct {
		shift string
		move  func(timestamp.Instant) (timestamp.Instant, error)
	}{
		{"-1d", func(at timestamp.Instant) (timestamp.Instant, error) { return madrid.AddDays(at, -1) }},
		{"+7d", func(at timestamp.Instant) (timestamp.Instant, error) { return madrid.AddDays(at, 7) }},
		{"day", madrid.StartOfDay},
		{"month", madrid.StartOfMonth},
	} {
		next, err := step.move(cursor)
		if err != nil {
			t.Fatal(err)
		}
		p.click(`[data-shift="` + step.shift + `"]`)
		p.wait("the shift "+step.shift, `(want) => document.querySelector('#tc-out-seconds').textContent === want`, strconv.FormatInt(next.Sec, 10))
		checkResults(step.shift, next, madrid)
		cursor = next
	}
	if got := p.text("#tc-out-iso-local"); got != "2026-04-01T00:00:00+02:00" {
		t.Errorf("the start of the month is %s", got)
	}
	checkWorld("the start of April", cursor, defaultZones...)

	// Use now goes back to the clock.
	p.click("#tc-use-now")
	p.wait("the clock", `(base) => Number(document.querySelector('#tc-input').value) >= base && Number(document.querySelector('#tc-input').value) < base + 3600`, base)

	// The world table: add, refuse a repeat and a stranger, remove, reset.
	p.fill("#tc-input", "1767225600")
	p.wait("the results", `() => document.querySelector('#tc-out-seconds').textContent === '1767225600'`)
	at := timestamp.Instant{Sec: 1767225600}
	checkWorld("the table", at, defaultZones...)
	p.fill("#tc-add-zone", "Asia/Dubai")
	p.click("#tc-add")
	checkWorld("after Add", at, append(append([]string{}, defaultZones...), "Asia/Dubai")...)
	if text, kind := p.status("#tc-world-status"); kind != "ok" || text != "Added Asia/Dubai." {
		t.Errorf("after Add: %q (%s)", text, kind)
	}
	if got := p.value("#tc-add-zone"); got != "" {
		t.Errorf("the add field still holds %q", got)
	}
	p.fill("#tc-add-zone", "asia/dubai")
	p.press("Enter")
	if text, kind := p.waitStatus("#tc-world-status"); kind != "warn" || text != "Asia/Dubai is already in the list." {
		t.Errorf("after a repeat: %q (%s)", text, kind)
	}
	p.fill("#tc-add-zone", "Mars/Olympus")
	p.click("#tc-add")
	if text, kind := p.waitStatus("#tc-world-status"); kind != "error" || !strings.Contains(text, `"Mars/Olympus"`) {
		t.Errorf("after a stranger: %q (%s)", text, kind)
	}
	if len(worldRows()) != len(defaultZones)+1 {
		t.Error("a repeat or a stranger was added")
	}
	p.click(`[data-remove="UTC"]`)
	withoutUTC := slices.DeleteFunc(append(append([]string{}, defaultZones...), "Asia/Dubai"), func(s string) bool { return s == "UTC" })
	checkWorld("after Remove", at, withoutUTC...)
	p.click("#tc-reset-zones")
	checkWorld("after Reset", at, defaultZones...)
	for _, name := range []string{"Local", "UTC", "America/New_York", "America/Los_Angeles", "Europe/London", "Europe/Madrid", "Asia/Tokyo", "Australia/Sydney"} {
		p.click(`[data-remove="` + name + `"]`)
	}
	if rows := worldRows(); len(rows) != 1 || !strings.Contains(p.text("#tc-world"), "No time zones") {
		t.Errorf("an empty table shows %+v", rows)
	}
	p.click("#tc-reset-zones")
	p.click(`[data-copy-target="tc-out-iso-utc"]`)
	if got := copied(); got[len(got)-1] != "2026-01-01T00:00:00Z" {
		t.Errorf("Copy on a result line wrote %q", got[len(got)-1])
	}

	// The datalist offers the zones the browser knows, and no element carries a style.
	var offered int
	p.run(&offered, `() => document.querySelectorAll('#tc-zone-list option').length`)
	if offered < 100 {
		t.Errorf("the zone list has %d entries", offered)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestTOTPAuthenticator(t *testing.T) {
	p := newPage(t)
	// Pin Date.now() to RFC 6238 vector timestamp 1234567890s.
	const fixedSec = 1234567890
	p.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `(() => {
		Date.now = () => ` + strconv.Itoa(fixedSec*1000) + `;
	})()`})
	p.open(baseURL + "/tools/totp-authenticator/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)

	// 1. Load sample TOTP secret and verify exact RFC 6238 window against Go engine.
	p.click("#totp-sample")
	p.wait("TOTP code", `() => !document.getElementById('totp-stage').hidden && document.getElementById('totp-code').textContent.trim() !== ''`)
	sampleSec, _, err := totptool.DecodeSecret("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ")
	if err != nil {
		t.Fatal(err)
	}
	wantWin, err := totptool.TOTPWindow(sampleSec, fixedSec, 30, 6, totptool.AlgSHA1)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.text("#totp-code"); got != totptool.FormatCode(wantWin.Current) {
		t.Errorf("TOTP current code = %q, want %q", got, totptool.FormatCode(wantWin.Current))
	}
	if got := p.text("#totp-prev-code"); got != totptool.FormatCode(wantWin.Previous) {
		t.Errorf("TOTP previous code = %q, want %q", got, totptool.FormatCode(wantWin.Previous))
	}
	if got := p.text("#totp-next-code"); got != totptool.FormatCode(wantWin.Next) {
		t.Errorf("TOTP next code = %q, want %q", got, totptool.FormatCode(wantWin.Next))
	}
	// Copy button copies unspaced raw digits.
	p.click("#totp-copy")
	var copied []string
	p.run(&copied, `() => window.__copied`)
	if len(copied) == 0 || copied[len(copied)-1] != wantWin.Current {
		t.Errorf("copied TOTP = %v, want %q", copied, wantWin.Current)
	}

	// 2. Switch to 8 digits + SHA-256 and check built otpauth:// URI.
	p.set("#totp-digits", "8")
	p.set("#totp-alg", "SHA256")
	want8, _, _, err := totptool.TOTP(sampleSec, fixedSec, 30, 8, totptool.AlgSHA256)
	if err != nil {
		t.Fatal(err)
	}
	p.wait("8-digit SHA256 TOTP", `(want) => document.getElementById('totp-code').textContent === want`, totptool.FormatCode(want8))
	if uri := p.value("#totp-built-uri"); !strings.Contains(uri, "algorithm=SHA256") || !strings.Contains(uri, "digits=8") {
		t.Errorf("built URI = %q", uri)
	}

	// 3. Switch to HOTP mode and verify RFC 4226 counter=0 and +1 increment.
	p.set("#totp-mode", "hotp")
	p.set("#totp-alg", "SHA1")
	p.set("#totp-digits", "6")
	p.wait("HOTP counter 0", `() => document.getElementById('totp-code').textContent === '755 224'`)
	p.click("#totp-counter-inc")
	p.wait("HOTP counter 1", `() => document.getElementById('totp-code').textContent === '287 082'`)
	// A counter beyond what a number holds exactly is refused with a message,
	// and so is one whose successor would be.
	for _, huge := range []string{"9007199254740993", "9007199254740991", "99999999999999999999"} {
		p.fill("#totp-counter", huge)
		if msg, kind := p.waitStatus("#totp-status"); kind != "error" || msg != "Counter must be a whole number from 0 to 9007199254740990." {
			t.Errorf("HOTP counter %s status = (%q, %q)", huge, msg, kind)
		}
	}
	p.fill("#totp-counter", "1")
	p.wait("HOTP counter back to 1", `() => document.getElementById('totp-code').textContent === '287 082'`)

	// 4. Error path: invalid Base32 secret shows error status and hides stage.
	p.fill("#totp-secret", "INVALID189!")
	if msg, kind := p.waitStatus("#totp-status"); kind != "error" || !strings.Contains(msg, "Base32") {
		t.Errorf("invalid Base32 status = (%q, %q)", msg, kind)
	}
	if p.visible("#totp-stage") {
		t.Error("stage remained visible after invalid secret")
	}

	// 5. Inspect otpauth:// URI tab (valid URI, warnings URI, invalid URI, Load into generator).
	p.click("#totp-tab-inspect-tab")
	p.click("#totp-uri-sample")
	p.wait("inspected URI result", `() => !document.getElementById('totp-uri-result').hidden && document.getElementById('totp-uri-code').textContent !== ''`)
	if got := p.text("#totp-uri-code"); got != totptool.FormatCode(wantWin.Current) {
		t.Errorf("inspector TOTP code = %q, want %q", got, totptool.FormatCode(wantWin.Current))
	}

	// URI with warnings (short secret + issuer mismatch + extra param).
	p.fill("#totp-uri-input", "otpauth://hotp/Acme:bob@example.com?secret=JBSWY3DPEHPK3PXP&issuer=Other&counter=0&foo=bar")
	if msg, kind := p.waitStatus("#totp-uri-status"); kind != "warn" || !strings.Contains(msg, "warning") {
		t.Errorf("warning URI status = (%q, %q)", msg, kind)
	}
	if !p.visible("#totp-uri-warnings") {
		t.Error("expected warning list to be visible")
	}

	// Load into generator switches tab and populates fields.
	p.click("#totp-uri-load")
	if !p.visible("#totp-tab-generate") || p.value("#totp-mode") != "hotp" || p.value("#totp-secret") != "JBSWY3DPEHPK3PXP" {
		t.Errorf("load into generator state: visible=%v mode=%q secret=%q", p.visible("#totp-tab-generate"), p.value("#totp-mode"), p.value("#totp-secret"))
	}

	// Error path in URI inspector.
	p.click("#totp-tab-inspect-tab")
	p.fill("#totp-uri-input", "https://example.com/not-otpauth")
	if msg, kind := p.waitStatus("#totp-uri-status"); kind != "error" || !strings.Contains(msg, "otpauth") {
		t.Errorf("bad URI status = (%q, %q)", msg, kind)
	}

	// Zero inline styles and zero horizontal overflow at 320px.
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("TOTP page has %d inline style attributes", styled)
	}
	p.viewport(320, 640, true)
	p.click("#totp-tab-generate-tab")
	p.click("#totp-sample")
	if wide := overflow(p); wide != "" {
		t.Errorf("TOTP at 320px: %s", wide)
	}
}

func TestCertDecoder(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/cert-decoder/")

	// 1. Load sample certificate and verify details match Go certtool.Parse.
	p.click("#cert-sample")
	p.wait("sample cert decoded", `() => !document.getElementById('cert-output').hidden`)
	samplePEM := p.value("#cert-input")
	wantSample, err := certtool.Parse([]byte(samplePEM), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := p.text("#cert-fp-sha256"); got != wantSample[0].FingerprintSHA256 {
		t.Errorf("sample SHA-256 = %q, want %q", got, wantSample[0].FingerprintSHA256)
	}
	if got := p.text("#cert-fp-sha1"); got != wantSample[0].FingerprintSHA1 {
		t.Errorf("sample SHA-1 = %q, want %q", got, wantSample[0].FingerprintSHA1)
	}
	if !strings.Contains(p.text("#cert-sans"), "DNS: example.libreutils.org") {
		t.Errorf("sample SANs missing DNS entry: %q", p.text("#cert-sans"))
	}

	// 2. Upload a 2-cert PEM chain (leaf + CA) and switch between certificates.
	now := time.Now().UTC()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), cryptorand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(100),
		Subject:               pkix.Name{CommonName: "E2E Test CA"},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(cryptorand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	leafKey, err := rsa.GenerateKey(cryptorand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	leafTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(200),
		Subject:               pkix.Name{CommonName: "leaf.e2e.test"},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(90 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		DNSNames:              []string{"leaf.e2e.test"},
	}
	leafDER, err := x509.CreateCertificate(cryptorand.Reader, leafTmpl, caTmpl, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	chainPEM := append(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})...,
	)
	wantChain, err := certtool.Parse(chainPEM, now)
	if err != nil {
		t.Fatal(err)
	}
	p.choose("#cert-drop", tempFile(t, "chain.pem", chainPEM))
	p.wait("chain decoded", `() => !document.getElementById('cert-chain-nav').hidden && document.querySelectorAll('#cert-chain-nav button').length === 2`)
	if got := p.text("#cert-fp-sha256"); got != wantChain[0].FingerprintSHA256 {
		t.Errorf("leaf SHA-256 = %q, want %q", got, wantChain[0].FingerprintSHA256)
	}
	p.click("#cert-chain-nav button:nth-child(2)")
	if got := p.text("#cert-fp-sha256"); got != wantChain[1].FingerprintSHA256 {
		t.Errorf("CA SHA-256 = %q, want %q", got, wantChain[1].FingerprintSHA256)
	}
	if !strings.Contains(p.text("#cert-ca-pill"), "CA: true") {
		t.Errorf("CA pill = %q, want CA: true", p.text("#cert-ca-pill"))
	}

	// 3. Upload raw binary .der file.
	p.choose("#cert-drop", tempFile(t, "leaf.der", leafDER))
	p.wait("DER decoded", `(want) => document.getElementById('cert-fp-sha256').textContent === want && document.getElementById('cert-chain-nav').hidden`, wantChain[0].FingerprintSHA256)

	// 4. Error paths: private key accidentally pasted, CSR, and malformed PEM.
	p.fill("#cert-input", "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n")
	if msg, kind := p.waitStatus("#cert-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "private key") {
		t.Errorf("private key warning = (%q, %q)", msg, kind)
	}
	if p.visible("#cert-output") {
		t.Error("output remained visible after private key error")
	}
	p.fill("#cert-input", "-----BEGIN CERTIFICATE-----\nNOTVALID\n")
	if msg, kind := p.waitStatus("#cert-status"); kind != "error" || msg == "" {
		t.Errorf("malformed PEM status = (%q, %q)", msg, kind)
	}

	// Zero inline styles and zero horizontal overflow at 320px.
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("Cert Decoder page has %d inline style attributes", styled)
	}
	p.viewport(320, 640, true)
	p.click("#cert-sample")
	p.wait("sample cert at 320px", `() => !document.getElementById('cert-output').hidden`)
	if wide := overflow(p); wide != "" {
		t.Errorf("Cert Decoder at 320px: %s", wide)
	}
}

func TestSSHKeygen(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/ssh-keygen/")

	// 1. Generate Ed25519 keypair with comment and verify Go parses both public and private keys.
	p.set("#ssh-alg", "ed25519")
	p.fill("#ssh-comment", "alice@libreutils")
	p.click("#ssh-generate")
	if msg, kind := p.waitStatus("#ssh-gen-status"); kind != "ok" || !strings.Contains(msg, "ED25519") {
		t.Fatalf("Ed25519 generate status = (%q, %q)", msg, kind)
	}
	pubLine := p.value("#ssh-pub-out")
	privPEM := p.value("#ssh-priv-out")
	pubInfo, err := sshkey.InspectPublicKey(pubLine)
	if err != nil {
		t.Fatalf("Go InspectPublicKey failed on browser Ed25519: %v", err)
	}
	privInfo, err := sshkey.ParsePrivateKey(privPEM)
	if err != nil {
		t.Fatalf("Go ParsePrivateKey failed on browser Ed25519: %v", err)
	}
	if p.text("#ssh-gen-sha256") != pubInfo.SHA256 || p.text("#ssh-gen-md5") != pubInfo.MD5 || p.text("#ssh-gen-art") != pubInfo.Randomart {
		t.Errorf("Ed25519 fingerprint/art mismatch against Go engine")
	}
	if privInfo.SHA256 != pubInfo.SHA256 || privInfo.Comment != "alice@libreutils" {
		t.Errorf("Ed25519 private key info = %+v", privInfo)
	}

	// Downloads (.pub and private key).
	pubName, pubBytes := p.download(func() { p.click("#ssh-pub-download") })
	if pubName != "id_ed25519.pub" || strings.TrimSpace(string(pubBytes)) != pubLine {
		t.Errorf("downloaded pub = %q (%d B)", pubName, len(pubBytes))
	}
	privName, privBytes := p.download(func() { p.click("#ssh-priv-download") })
	if privName != "id_ed25519" || string(privBytes) != privPEM {
		t.Errorf("downloaded priv = %q (%d B)", privName, len(privBytes))
	}

	// 2. Generate ECDSA P-256 and RSA 2048 keypairs and verify Go parses both.
	for _, alg := range []string{"ecdsa-p256", "rsa-2048"} {
		p.set("#ssh-alg", alg)
		p.click("#ssh-generate")
		if msg, kind := p.waitStatus("#ssh-gen-status"); kind != "ok" {
			t.Fatalf("%s generate status = (%q, %q)", alg, msg, kind)
		}
		if _, err := sshkey.ParsePrivateKey(p.value("#ssh-priv-out")); err != nil {
			t.Errorf("Go ParsePrivateKey failed on browser %s: %v", alg, err)
		}
	}

	// 3. Inspect & fingerprint tab: sample key + Go-generated ECDSA P-384 + error paths.
	p.click("#ssh-tab-inspect-tab")
	p.click("#ssh-inspect-sample")
	p.wait("sample SSH key inspected", `() => !document.getElementById('ssh-inspect-result').hidden`)
	sampleInfo, err := sshkey.InspectPublicKey(p.value("#ssh-inspect-input"))
	if err != nil {
		t.Fatal(err)
	}
	if p.text("#ssh-inspect-sha256") != sampleInfo.SHA256 || p.text("#ssh-inspect-md5") != sampleInfo.MD5 || p.text("#ssh-inspect-art") != sampleInfo.Randomart {
		t.Errorf("sample SSH inspect mismatch")
	}

	goP384, err := sshkey.Generate(sshkey.AlgECDSAP384, "ops@prod")
	if err != nil {
		t.Fatal(err)
	}
	p.fill("#ssh-inspect-input", goP384.PublicKey)
	p.wait("P-384 fingerprint", `(want) => document.getElementById('ssh-inspect-sha256').textContent === want`, goP384.Info.SHA256)
	if p.text("#ssh-inspect-md5") != goP384.Info.MD5 || p.text("#ssh-inspect-art") != goP384.Info.Randomart {
		t.Errorf("P-384 MD5/randomart mismatch")
	}

	// Error paths: private key pasted into Inspect, and malformed key.
	p.fill("#ssh-inspect-input", privPEM)
	if msg, kind := p.waitStatus("#ssh-inspect-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "private key") {
		t.Errorf("private key in inspect = (%q, %q)", msg, kind)
	}
	p.fill("#ssh-inspect-input", "ssh-ed25519 !!!invalid!!!")
	if msg, kind := p.waitStatus("#ssh-inspect-status"); kind != "error" || msg == "" {
		t.Errorf("malformed SSH key status = (%q, %q)", msg, kind)
	}

	// Zero inline styles and zero horizontal overflow at 320px.
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("SSH Keygen page has %d inline style attributes", styled)
	}
	p.viewport(320, 640, true)
	p.click("#ssh-inspect-sample")
	p.wait("sample SSH at 320px", `() => !document.getElementById('ssh-inspect-result').hidden`)
	if wide := overflow(p); wide != "" {
		t.Errorf("SSH Keygen at 320px: %s", wide)
	}
}

func TestPasswordHasher(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/password-hasher/")

	// 1. Generate Argon2id hash in TinyGo WASM and verify with native Go passhash.
	p.set("#ph-alg", "argon2id")
	p.fill("#ph-password", "e2e-argon2id-secret")
	p.fill("#ph-memory", "4096")
	p.fill("#ph-time", "2")
	p.fill("#ph-threads", "1")
	p.click("#ph-generate")
	if msg, kind := p.waitStatus("#ph-gen-status"); kind != "ok" {
		t.Fatalf("Argon2id generate status = (%q, %q)", msg, kind)
	}
	argonHash := p.value("#ph-hash-out")
	if ok, _, err := passhash.Verify("e2e-argon2id-secret", argonHash); err != nil || !ok {
		t.Fatalf("Go passhash.Verify failed on WASM Argon2id hash %q: ok=%v err=%v", argonHash, ok, err)
	}

	// 2. Send to Verify tab -> confirm Match and Mismatch verdicts.
	p.click("#ph-send-verify")
	if !p.visible("#ph-tab-verify") || p.value("#ph-verify-hash") != argonHash {
		t.Fatalf("Verify this hash did not switch tab or populate hash")
	}
	p.click("#ph-verify-btn")
	if msg, kind := p.waitStatus("#ph-verify-status"); kind != "ok" {
		t.Fatalf("Argon2id verify match status = (%q, %q)", msg, kind)
	}
	if !strings.Contains(p.text("#ph-verdict"), "Password matches") {
		t.Errorf("verdict = %q", p.text("#ph-verdict"))
	}

	p.fill("#ph-verify-password", "wrong-password")
	p.click("#ph-verify-btn")
	if msg, kind := p.waitStatus("#ph-verify-status"); kind != "error" {
		t.Fatalf("Argon2id verify mismatch status = (%q, %q)", msg, kind)
	}
	if !strings.Contains(p.text("#ph-verdict"), "does not match") {
		t.Errorf("mismatch verdict = %q", p.text("#ph-verdict"))
	}

	// 3. Bcrypt ($2b$, cost 6) generation and verification.
	p.click("#ph-tab-generate-tab")
	p.set("#ph-alg", "bcrypt-2b")
	p.set("#ph-cost", "6")
	p.fill("#ph-password", "e2e-bcrypt-secret")
	p.click("#ph-generate")
	if msg, kind := p.waitStatus("#ph-gen-status"); kind != "ok" {
		t.Fatalf("Bcrypt generate status = (%q, %q)", msg, kind)
	}
	bcryptHash := p.value("#ph-hash-out")
	if !strings.HasPrefix(bcryptHash, "$2b$06$") {
		t.Errorf("unexpected bcrypt hash %q", bcryptHash)
	}
	if ok, _, err := passhash.Verify("e2e-bcrypt-secret", bcryptHash); err != nil || !ok {
		t.Fatalf("Go passhash.Verify failed on WASM bcrypt hash: ok=%v err=%v", ok, err)
	}

	// 4. Error paths: >72 byte password in Bcrypt, empty password, malformed hash in Verify.
	p.fill("#ph-password", strings.Repeat("x", 73))
	p.click("#ph-generate")
	if msg, kind := p.waitStatus("#ph-gen-status"); kind != "error" || !strings.Contains(msg, "72 bytes") {
		t.Errorf("bcrypt >72 bytes status = (%q, %q)", msg, kind)
	}
	p.click("#ph-tab-verify-tab")
	p.fill("#ph-verify-hash", "$not-a-valid-hash$")
	if msg, kind := p.waitStatus("#ph-verify-status"); kind != "error" || !strings.Contains(msg, "Unrecognized hash format") {
		t.Errorf("malformed hash status = (%q, %q)", msg, kind)
	}

	// Zero inline styles and zero horizontal overflow at 320px.
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("Password Hasher page has %d inline style attributes", styled)
	}
	p.viewport(320, 640, true)
	if wide := overflow(p); wide != "" {
		t.Errorf("Password Hasher at 320px: %s", wide)
	}
}

// recordClipboard replaces the clipboard of the page with one that only
// remembers what is written, and returns a function that gives the last text.
func recordClipboard(t *testing.T, p *page) func() string {
	t.Helper()
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', {
			value: { writeText: async (text) => { window.__copied.push(text); } },
			configurable: true,
		});
	}`)
	return func() string {
		t.Helper()
		var copied []string
		p.run(&copied, `() => window.__copied`)
		if len(copied) == 0 {
			t.Fatal("nothing was copied")
		}
		return copied[len(copied)-1]
	}
}

// count is how many elements match a selector.
func (p *page) count(selector string) int {
	p.t.Helper()
	var n int
	p.run(&n, `(selector) => document.querySelectorAll(selector).length`, selector)
	return n
}

// texts are the text contents of the elements that match a selector.
func (p *page) texts(selector string) []string {
	p.t.Helper()
	var out []string
	p.run(&out, `(selector) => Array.from(document.querySelectorAll(selector), (node) => node.textContent)`, selector)
	return out
}

// checked reports whether a checkbox is ticked.
func (p *page) checked(selector string) bool {
	p.t.Helper()
	var on bool
	p.run(&on, `(selector) => document.querySelector(selector).checked`, selector)
	return on
}

// noInlineStyles fails the test if anything on the page carries a style attribute.
func (p *page) noInlineStyles() {
	p.t.Helper()
	if n := p.count("[style]"); n != 0 {
		p.t.Errorf("%d elements carry a style attribute", n)
	}
}

func TestCronParser(t *testing.T) {
	p := newPage(t)
	// The browser reads times in New York, so that "my time zone" differs from UTC.
	p.cmd("Emulation.setTimezoneOverride", map[string]any{"timezoneId": "America/New_York"})
	p.open(baseURL + "/tools/cron-parser/")
	lastCopied := recordClipboard(t, p)
	york, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}

	verdict := func() (text, state string) { return p.text("#cr-verdict"), p.attribute("#cr-verdict", "data-state") }
	type run struct{ UTC, Local string }
	runs := func() []run {
		var list []run
		p.run(&list, `() => Array.from(document.querySelectorAll('#cr-runs-body > tr'), (tr) => ({ utc: tr.cells[1].textContent, local: tr.cells[2].textContent }))`)
		return list
	}
	fieldValues := func() []string {
		var values []string
		p.run(&values, `() => ['minute', 'hour', 'dom', 'month', 'dow'].map((key) => document.querySelector('#cr-f-' + key).value)`)
		return values
	}
	invalid := func(selector string) bool { return p.attribute(selector, "aria-invalid") == "true" }

	if text, state := verdict(); text != "Empty" || state != "empty" {
		t.Errorf("the page starts as %q (%s)", text, state)
	}
	var zoneLabel string
	p.run(&zoneLabel, `() => document.querySelector('#cr-zone').options[1].textContent`)
	if got := zoneLabel; got != "My time zone (America/New_York)" {
		t.Errorf("the local zone is offered as %q", got)
	}

	// An expression is explained, broken into fields and listed in UTC and local time.
	p.fill("#cr-from", "2027-01-01 10:00")
	p.fill("#cr-expr", "*/15 9-17 * * 1-5")
	expr := "*/15 9-17 * * 1-5"
	schedule, err := crontool.Parse(expr)
	if err != nil {
		t.Fatal(err)
	}
	if text, state := verdict(); text != "Valid schedule" || state != "ok" {
		t.Errorf("the expression reads as %q (%s)", text, state)
	}
	if got := p.text("#cr-description"); got != schedule.Describe() || got != "Every 15 minutes, between 09:00 and 17:59, on Monday through Friday" {
		t.Errorf("the description is %q", got)
	}
	if got := fieldValues(); !slices.Equal(got, []string{"*/15", "9-17", "*", "*", "1-5"}) {
		t.Errorf("the fields are %v", got)
	}
	for i, key := range []string{"minute", "hour", "dom", "month", "dow"} {
		if got := p.text("#cr-m-" + key); got != schedule.Fields[i].Label {
			t.Errorf("the meaning of %s is %q, want %q", key, got, schedule.Fields[i].Label)
		}
	}
	if got := p.text("#cr-m-minute"); got != "every 15 minutes" {
		t.Errorf("the meaning of the minute is %q", got)
	}
	from := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	want := schedule.Next(from, 10, time.UTC)
	got := runs()
	if len(got) != 10 {
		t.Fatalf("%d runs listed", len(got))
	}
	for i, at := range want {
		if wantUTC := at.Format("Mon 2006-01-02 15:04"); got[i].UTC != wantUTC {
			t.Errorf("run %d in UTC is %q, want %q", i+1, got[i].UTC, wantUTC)
		}
		if wantLocal := at.In(york).Format("Mon 2006-01-02 15:04") + " (UTC-05:00)"; got[i].Local != wantLocal {
			t.Errorf("run %d in local time is %q, want %q", i+1, got[i].Local, wantLocal)
		}
	}
	if got[0].UTC != "Fri 2027-01-01 10:15" || got[0].Local != "Fri 2027-01-01 05:15 (UTC-05:00)" {
		t.Errorf("the first run is %+v", got[0])
	}
	p.click("#cr-copy-runs")
	if lines := strings.Split(lastCopied(), "\n"); len(lines) != 10 || lines[0] != "2027-01-01T10:15:00.000Z" {
		t.Errorf("the copied runs are %v", lines)
	}

	// Read in the time zone of the browser, 09:00 is 14:00 UTC.
	p.fill("#cr-expr", "0 9 * * *")
	p.set("#cr-zone", "local")
	got = runs()
	if got[0].Local != "Fri 2027-01-01 09:00 (UTC-05:00)" || got[0].UTC != "Fri 2027-01-01 14:00" {
		t.Errorf("09:00 read in New York is %+v", got[0])
	}
	// Across the change to daylight saving time, 09:00 stays 09:00 on the clock.
	p.fill("#cr-from", "2027-03-12 00:00")
	got = runs()
	if got[2].Local != "Sun 2027-03-14 09:00 (UTC-04:00)" || got[2].UTC != "Sun 2027-03-14 13:00" || got[1].UTC != "Sat 2027-03-13 14:00" {
		t.Errorf("runs across the change are %+v", got[:3])
	}
	p.set("#cr-zone", "utc")
	if got := runs(); got[2].UTC != "Sun 2027-03-14 09:00" {
		t.Errorf("read in UTC, the third run is %q", got[2].UTC)
	}
	p.fill("#cr-from", "2027-01-01 10:00")

	// Presets and the macros.
	p.click("#cr-preset-weekdays")
	if got := p.value("#cr-expr"); got != "0 9 * * 1-5" {
		t.Errorf("the weekday preset wrote %q", got)
	}
	p.click("#cr-preset-daily")
	if got := p.value("#cr-expr"); got != "@daily" {
		t.Errorf("the daily preset wrote %q", got)
	}
	if text, state := verdict(); text != "Valid schedule (@daily)" || state != "ok" {
		t.Errorf("@daily reads as %q (%s)", text, state)
	}
	if got := fieldValues(); !slices.Equal(got, []string{"0", "0", "*", "*", "*"}) || p.text("#cr-description") != "At 00:00" {
		t.Errorf("@daily has the fields %v and reads %q", got, p.text("#cr-description"))
	}

	// The field builder writes the expression.
	p.fill("#cr-f-minute", "30")
	if got := p.value("#cr-expr"); got != "30 0 * * *" {
		t.Errorf("after the minute the expression is %q", got)
	}
	p.fill("#cr-f-dow", "MON-FRI")
	if got := p.value("#cr-expr"); got != "30 0 * * MON-FRI" || p.text("#cr-description") != "At 00:30, on Monday through Friday" {
		t.Errorf("after the weekdays the expression is %q and reads %q", got, p.text("#cr-description"))
	}
	p.fill("#cr-f-hour", "")
	if got := p.value("#cr-expr"); got != "30 * * * MON-FRI" {
		t.Errorf("an empty field is an asterisk: %q", got)
	}
	p.fill("#cr-f-minute", "99")
	if text, _ := verdict(); text != "Invalid" || !invalid("#cr-f-minute") || invalid("#cr-expr") {
		t.Errorf("a bad field is %q, minute invalid %v", text, invalid("#cr-f-minute"))
	}
	if text, kind := p.status("#cr-status"); kind != "error" || text != "Minute: 99 is out of range: use 0-59." {
		t.Errorf("the bad minute gave %q (%s)", text, kind)
	}

	// Every mistake names the field and the value.
	for _, tc := range []struct {
		expr, message, flagged string
	}{
		{"60 * * * *", "Minute: 60 is out of range: use 0-59.", "#cr-f-minute"},
		{"* 24 * * *", "Hour: 24 is out of range: use 0-23.", "#cr-f-hour"},
		{"* * 0 * *", "Day of month: 0 is out of range: use 1-31.", "#cr-f-dom"},
		{"* * * 13 *", "Month: 13 is out of range: use 1-12 or JAN-DEC.", "#cr-f-month"},
		{"*/0 * * * *", "Minute: the step /0 is not allowed: a step must be 1 or more.", "#cr-f-minute"},
		{"* * * * FUNDAY", `Day of week: "FUNDAY" is not a weekday name or number (use SUN, MON, TUE, WED, THU, FRI, SAT or 0-7).`, "#cr-f-dow"},
		{"30-10 * * * *", "Minute: the range 30-10 runs backwards: the start must not be greater than the end.", "#cr-f-minute"},
		{"0 0 ? * *", `Day of month: "?" uses Quartz syntax (?, L, W, #), which standard cron does not support.`, "#cr-f-dom"},
		{"* * * *", "A cron expression has 5 fields (minute hour day-of-month month day-of-week), found 4.", "#cr-expr"},
		{"@reboot", "@reboot runs once when the system starts, so it has no schedule of times.", "#cr-expr"},
	} {
		p.fill("#cr-expr", tc.expr)
		if text, state := verdict(); text != "Invalid" || state != "error" {
			t.Errorf("%q reads as %q (%s)", tc.expr, text, state)
		}
		if text, kind := p.status("#cr-status"); kind != "error" || text != tc.message {
			t.Errorf("%q gave %q (%s), want %q", tc.expr, text, kind, tc.message)
		}
		if !invalid(tc.flagged) {
			t.Errorf("%q did not flag %s", tc.expr, tc.flagged)
		}
		if p.count("#cr-runs-body > tr") != 0 || p.text("#cr-description") != "" {
			t.Errorf("%q still shows a description or runs", tc.expr)
		}
	}
	// A schedule that never runs, and a start that is not a time.
	p.fill("#cr-expr", "0 0 31 2 *")
	if text, state := verdict(); text != "Valid schedule" || state != "ok" {
		t.Errorf("31 February reads as %q (%s)", text, state)
	}
	if note := p.text("#cr-runs-note"); !strings.Contains(note, "does not run in the next 100 years") || p.count("#cr-runs-body > tr") != 0 {
		t.Errorf("31 February has the note %q and %d runs", note, p.count("#cr-runs-body > tr"))
	}
	p.fill("#cr-expr", "@hourly")
	p.fill("#cr-from", "yesterday")
	if note := p.text("#cr-runs-note"); !strings.Contains(note, "write the start as 2027-01-01 10:00") && !strings.Contains(note, "Write the start as 2027-01-01 10:00") {
		t.Errorf("a bad start gave %q", note)
	}
	if !invalid("#cr-from") {
		t.Error("the bad start is not flagged")
	}
	p.fill("#cr-from", "2027-02-30 10:00")
	if note := p.text("#cr-runs-note"); !strings.Contains(note, "does not exist") {
		t.Errorf("30 February gave %q", note)
	}
	p.fill("#cr-from", "")
	if n := p.count("#cr-runs-body > tr"); n != 10 || invalid("#cr-from") {
		t.Errorf("an empty start gave %d runs", n)
	}
	p.click("#cr-now")
	if got := p.value("#cr-from"); len(got) != len("2027-01-01 10:00") {
		t.Errorf("the current time is %q", got)
	}
	p.click(`[data-copy-target="cr-expr"]`)
	if got := lastCopied(); got != "@hourly" {
		t.Errorf("the expression copy gave %q", got)
	}
	p.click("#cr-clear")
	if text, state := verdict(); text != "Empty" || state != "empty" || p.value("#cr-expr") != "" {
		t.Errorf("clearing left %q (%s)", text, state)
	}

	// A whole crontab.
	p.click("#cr-tab-crontab-tab")
	if p.visible("#cr-expr") || !p.visible("#cr-crontab") {
		t.Fatal("the crontab tab did not open")
	}
	p.click("#cr-cron-sample")
	type row struct{ Line, State, Schedule, Meaning, Command string }
	var rows []row
	p.run(&rows, `() => Array.from(document.querySelectorAll('#cr-cron-body > tr'), (tr) => ({
		line: tr.cells[0].textContent, state: tr.cells[1].textContent, schedule: tr.cells[2].textContent, meaning: tr.cells[3].textContent, command: tr.cells[4].textContent,
	}))`)
	if len(rows) != 7 {
		t.Fatalf("the sample crontab has %d rows", len(rows))
	}
	wantRows := []row{
		{"1", "Ignored", "# Example crontab", "Comment", ""},
		{"2", "Ignored", "MAILTO=admin@example.com", "Environment variable", ""},
		{"3", "Valid", "*/15 * * * *", "Every 15 minutes", "/usr/local/bin/sync --quiet"},
		{"4", "Valid", "0 2 * * 1-5", "At 02:00, on Monday through Friday", "/opt/backup/run.sh > /dev/null 2>&1"},
		{"5", "Valid", "@daily", "At 00:00", "/usr/local/bin/rotate-logs"},
		{"6", "Error", "60 * * * *", "minute: 60 is out of range: use 0-59", "/bin/broken"},
		{"7", "Error", "0 0 * * FUNDAY", `day of week: "FUNDAY" is not a weekday name or number (use SUN, MON, TUE, WED, THU, FRI, SAT or 0-7)`, "/bin/typo"},
	}
	for i, w := range wantRows {
		if rows[i] != w {
			t.Errorf("crontab row %d is %+v, want %+v", i+1, rows[i], w)
		}
	}
	if got := p.text("#cr-cron-summary"); got != "3 valid jobs and 2 errors." {
		t.Errorf("the summary is %q", got)
	}
	p.fill("#cr-crontab", "* * * * *\n\n@daily x")
	if got := p.text("#cr-cron-summary"); got != "1 valid job and 1 error." || p.count("#cr-cron-body > tr") != 2 {
		t.Errorf("the second crontab has the summary %q and %d rows", got, p.count("#cr-cron-body > tr"))
	}
	if got := p.texts("#cr-cron-body > tr > td:nth-child(4)")[0]; got != "the schedule has no command after it" {
		t.Errorf("a schedule without a command says %q", got)
	}
	p.fill("#cr-crontab", "0 9 * * 1 echo hi")
	if got := p.text("#cr-cron-summary"); got != "1 job, no errors." {
		t.Errorf("a clean crontab says %q", got)
	}
	p.click("#cr-cron-clear")
	if p.visible("#cr-cron-body") || p.text("#cr-cron-summary") != "" {
		t.Error("clearing the crontab left its rows")
	}
	p.noInlineStyles()
}

func TestSubnetCalculator(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/subnet-calculator/")
	lastCopied := recordClipboard(t, p)

	verdict := func() (text, state string) { return p.text("#sn-verdict"), p.attribute("#sn-verdict", "data-state") }
	results := func() map[string]string {
		var pairs [][2]string
		p.run(&pairs, `() => Array.from(document.querySelectorAll('#sn-results > div'), (row) => [row.children[0].textContent, row.children[1].textContent])`)
		m := map[string]string{}
		for _, pair := range pairs {
			m[pair[0]] = pair[1]
		}
		return m
	}
	disabled := func(selector string) bool {
		var off bool
		p.run(&off, `(selector) => document.querySelector(selector).disabled`, selector)
		return off
	}

	if text, state := verdict(); text != "Empty" || state != "empty" || !disabled("#sn-prefix") || !disabled("#sn-copy-all") {
		t.Errorf("the page starts as %q (%s)", text, state)
	}

	// An IPv4 block, every row of the result.
	p.click("#sn-sample-home")
	if got := p.value("#sn-input"); got != "192.168.1.42/24" {
		t.Fatalf("the sample is %q", got)
	}
	if text, state := verdict(); text != "Valid IPv4 block" || state != "ok" {
		t.Errorf("the sample reads as %q (%s)", text, state)
	}
	r, err := netcalc.Calculate("192.168.1.42/24")
	if err != nil {
		t.Fatal(err)
	}
	got := results()
	for term, want := range map[string]string{
		"Address": r.Address, "Network (CIDR)": "192.168.1.0/24", "Network address": "192.168.1.0", "Broadcast address": "192.168.1.255", "Subnet mask": "255.255.255.0",
		"Wildcard mask": "0.0.0.255", "First usable host": "192.168.1.1", "Last usable host": "192.168.1.254", "Total addresses": "256", "Usable hosts": "254",
		"Address class": "Class C", "Scope": "RFC 1918 Private",
	} {
		if got[term] != want {
			t.Errorf("%s is %q, want %q", term, got[term], want)
		}
	}
	if got := p.texts("#sn-binary .sn-net"); len(got) != 3 || got[0] != "11000000.10101000.00000001" || got[1] != "11111111.11111111.11111111" {
		t.Errorf("the network bits are %q", got)
	}
	if got := p.texts("#sn-binary .sn-host"); len(got) != 3 || got[0] != ".00101010" || got[1] != ".00000000" {
		t.Errorf("the host bits are %q", got)
	}
	if p.value("#sn-prefix") != "24" || p.text("#sn-prefix-out") != "/24" || p.value("#sn-mask") != "255.255.255.0" {
		t.Errorf("the selector shows /%s and %s", p.value("#sn-prefix"), p.value("#sn-mask"))
	}

	// The prefix slider and the mask field both rewrite the block.
	p.set("#sn-prefix", "26")
	if got := p.value("#sn-input"); got != "192.168.1.42/26" {
		t.Errorf("after the slider the input is %q", got)
	}
	got = results()
	if got["Network address"] != "192.168.1.0" || got["Broadcast address"] != "192.168.1.63" || got["Usable hosts"] != "62" || p.value("#sn-mask") != "255.255.255.192" {
		t.Errorf("a /26 is %v", got)
	}
	p.fill("#sn-mask", "255.255.0.0")
	if got := p.value("#sn-input"); got != "192.168.1.42/16" || p.text("#sn-prefix-out") != "/16" || results()["Network address"] != "192.168.0.0" {
		t.Errorf("after the mask the input is %q", got)
	}
	p.fill("#sn-mask", "255.0.255.0")
	if text, kind := p.status("#sn-status"); kind != "error" || text != "The mask 255.0.255.0 is not contiguous: a subnet mask is a run of 1 bits followed by 0 bits." {
		t.Errorf("a broken mask gave %q (%s)", text, kind)
	}
	if p.attribute("#sn-mask", "aria-invalid") != "true" || p.value("#sn-input") != "192.168.1.42/16" {
		t.Error("a broken mask was applied or not flagged")
	}
	p.fill("#sn-mask", "0.0.0.255")
	if text, _ := p.status("#sn-status"); !strings.Contains(text, "wildcard mask, not a subnet mask") {
		t.Errorf("a wildcard mask gave %q", text)
	}

	// Other forms of the same input.
	p.fill("#sn-input", "10.0.0.0 255.0.0.0")
	if got := results(); got["Network (CIDR)"] != "10.0.0.0/8" || got["Usable hosts"] != "16777214" || got["Total addresses"] != "16777216" || got["Address class"] != "Class A" {
		t.Errorf("address and mask gave %v", got)
	}
	p.click("#sn-sample-p2p")
	if got := results(); got["Broadcast address"] != "none for this prefix" || got["First usable host"] != "192.168.1.4" || got["Last usable host"] != "192.168.1.5" || got["Usable hosts"] != "2" {
		t.Errorf("a /31 is %v", got)
	}
	p.fill("#sn-input", "8.8.8.8")
	if text, _ := verdict(); text != "Valid IPv4 address" {
		t.Errorf("a lone address reads as %q", text)
	}
	if got := results(); got["Scope"] != "Global Unicast (public)" || got["Usable hosts"] != "1" {
		t.Errorf("a lone address is %v", got)
	}
	for input, scope := range map[string]string{"100.64.0.1/10": "CGNAT Shared Address Space (RFC 6598)", "127.0.0.1/8": "Loopback", "169.254.1.1/16": "Link-Local", "192.0.2.5/24": "Documentation (TEST-NET-1, RFC 5737)", "172.16.5.4/12": "RFC 1918 Private"} {
		p.fill("#sn-input", input)
		if got := results()["Scope"]; got != scope {
			t.Errorf("%s is %q, want %q", input, got, scope)
		}
	}

	// IPv6.
	p.click("#sn-sample-ipv6")
	if text, _ := verdict(); text != "Valid IPv6 block" {
		t.Errorf("IPv6 reads as %q", text)
	}
	got = results()
	for term, want := range map[string]string{
		"Network (CIDR)": "2001:db8::/64", "Broadcast address": "none in IPv6", "Subnet mask": "ffff:ffff:ffff:ffff::", "Wildcard mask": "::ffff:ffff:ffff:ffff",
		"First usable host": "2001:db8::1", "Last usable host": "2001:db8::ffff:ffff:ffff:ffff", "Total addresses": "18446744073709551616", "Address class": "none in IPv6",
		"Scope": "Documentation (RFC 3849)",
	} {
		if got[term] != want {
			t.Errorf("%s is %q, want %q", term, got[term], want)
		}
	}
	var maskReadOnly bool
	p.run(&maskReadOnly, `() => document.querySelector('#sn-mask').readOnly`)
	if p.attribute("#sn-prefix", "max") != "128" || p.text("#sn-prefix-out") != "/64" || !maskReadOnly {
		t.Errorf("the IPv6 selector has max %s and a read-only mask %v", p.attribute("#sn-prefix", "max"), maskReadOnly)
	}
	p.set("#sn-prefix", "48")
	if got := p.value("#sn-input"); got != "2001:db8::1/48" || results()["Network (CIDR)"] != "2001:db8::/48" {
		t.Errorf("an IPv6 slider gave %q", got)
	}

	// Mistakes are named.
	for _, tc := range []struct{ input, message string }{
		{"300.1.1.1", "Octet 300 is out of range: use 0 to 255."},
		{"192.168.1.1/33", "The prefix /33 is out of range: IPv4 prefixes go from /0 to /32."},
		{"2001:db8::/129", "The prefix /129 is out of range: IPv6 prefixes go from /0 to /128."},
		{"192.168.01.1", `Octet "01" has a leading zero, which some tools read as octal: write 1 instead.`},
		{"1.2.3", `"1.2.3" is not an IPv4 address: it has 3 parts separated by dots, and needs 4.`},
		{"2001:db8::g", `Group "g" is not valid: use 1 to 4 hex digits.`},
		{"10.0.0.1/abc", `The prefix "abc" is not a number.`},
	} {
		p.fill("#sn-input", tc.input)
		if text, state := verdict(); text != "Invalid" || state != "error" {
			t.Errorf("%q reads as %q (%s)", tc.input, text, state)
		}
		if text, kind := p.status("#sn-status"); kind != "error" || text != tc.message {
			t.Errorf("%q gave %q (%s), want %q", tc.input, text, kind, tc.message)
		}
		if p.count("#sn-results > div") != 0 || !disabled("#sn-prefix") || !disabled("#sn-copy-all") {
			t.Errorf("%q still shows a result", tc.input)
		}
	}

	// The subnet splitter.
	p.fill("#sn-input", "192.168.1.0/24")
	if n := p.count("#sn-split-body > tr"); n != 4 {
		t.Fatalf("the default split has %d subnets", n)
	}
	var cells [][]string
	p.run(&cells, `() => Array.from(document.querySelectorAll('#sn-split-body > tr'), (tr) => Array.from(tr.cells, (cell) => cell.textContent))`)
	if !slices.Equal(cells[1], []string{"2", "192.168.1.64/26", "192.168.1.65", "192.168.1.126", "192.168.1.127", "62"}) {
		t.Errorf("the second subnet is %v", cells[1])
	}
	if got := p.text("#sn-split-note"); got != "4 subnets of /26, each with 64 addresses." {
		t.Errorf("the split note is %q", got)
	}
	p.fill("#sn-split-count", "8")
	if n := p.count("#sn-split-body > tr"); n != 8 || p.texts("#sn-split-body > tr > td:nth-child(2)")[7] != "192.168.1.224/27" {
		t.Errorf("a split in 8 has %d rows", n)
	}
	p.click("#sn-split-copy")
	if lines := strings.Split(lastCopied(), "\n"); len(lines) != 8 || lines[0] != "192.168.1.0/27" {
		t.Errorf("the copied subnets are %v", lines)
	}
	for _, tc := range []struct{ count, message string }{
		{"3", "3 is not a power of two: a block can only be split into 2, 4, 8, 16 ... equal subnets."},
		{"512", "A /24 block cannot be split into 512 subnets: that would need a /33, and the longest prefix is /32."},
		{"1", "Split into at least 2 subnets."},
		{"8192", "Too many subnets to list: the limit is 4096."},
		{"many", "Enter the number of subnets as a whole number, such as 4."},
	} {
		p.fill("#sn-split-count", tc.count)
		if text, kind := p.status("#sn-split-status"); kind != "error" || text != tc.message {
			t.Errorf("splitting in %s gave %q (%s), want %q", tc.count, text, kind, tc.message)
		}
		if p.count("#sn-split-body > tr") != 0 {
			t.Errorf("splitting in %s left rows", tc.count)
		}
	}
	p.fill("#sn-split-count", "4")

	// Containment.
	for _, tc := range []struct{ other, state string }{
		{"192.168.1.77", "inside"},
		{"192.168.2.5", "outside"},
		{"192.168.1.128/25", "inside"},
		{"192.168.0.0/16", "inside"},
		{"10.0.0.0/8", "outside"},
		{"::1", "error"},
		{"999.1.1.1", "error"},
	} {
		p.fill("#sn-contains", tc.other)
		want, err := netcalc.Compare("192.168.1.0/24", tc.other)
		text := p.text("#sn-contains-result")
		if state := p.attribute("#sn-contains-result", "data-state"); state != tc.state {
			t.Errorf("%s is %q, want %q (%q)", tc.other, state, tc.state, text)
		}
		if err == nil && text != want.Message {
			t.Errorf("%s says %q, want %q", tc.other, text, want.Message)
		}
	}
	p.fill("#sn-contains", "192.168.1.77")
	if got := p.text("#sn-contains-result"); got != "192.168.1.77 is inside 192.168.1.0/24, 77 addresses after the network address" {
		t.Errorf("the containment says %q", got)
	}
	p.fill("#sn-contains", "")
	if p.visible("#sn-contains-result") {
		t.Error("an empty check still shows a result")
	}

	p.click("#sn-copy-all")
	if got := lastCopied(); !strings.Contains(got, "Network address: 192.168.1.0") || !strings.Contains(got, "Usable hosts: 254") {
		t.Errorf("the copied results are %q", got)
	}
	p.click("#sn-clear")
	if text, state := verdict(); text != "Empty" || state != "empty" || p.value("#sn-input") != "" {
		t.Errorf("clearing left %q (%s)", text, state)
	}
	p.noInlineStyles()
}

func TestChmodCalculator(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/chmod-calculator/")
	lastCopied := recordClipboard(t, p)

	warningCodes := func() []string {
		var codes []string
		p.run(&codes, `() => Array.from(document.querySelectorAll('#cm-warnings > li'), (li) => li.dataset.code)`)
		return codes
	}
	grid := func() string {
		var cells string
		p.run(&cells, `() => ['u', 'g', 'o'].map((cls) => ['r', 'w', 'x'].map((perm) => document.querySelector('#cm-' + cls + '-' + perm).checked ? perm : '-').join('')).join('')`)
		return cells
	}

	// It starts as a regular file, 644.
	if p.value("#cm-octal") != "644" || p.value("#cm-symbolic") != "-rw-r--r--" || grid() != "rw-r--r--" {
		t.Errorf("the start is %s, %s, %s", p.value("#cm-octal"), p.value("#cm-symbolic"), grid())
	}
	if got := p.text("#cm-describe"); !strings.Contains(got, "Ownerread and write") || !strings.Contains(got, "Publicread") || !strings.Contains(got, "Special bitsnone") {
		t.Errorf("the description is %q", got)
	}

	// Ticking a box changes the octal and the symbolic mode.
	p.click("#cm-g-w")
	if p.value("#cm-octal") != "664" || p.value("#cm-symbolic") != "-rw-rw-r--" {
		t.Errorf("after group write the mode is %s, %s", p.value("#cm-octal"), p.value("#cm-symbolic"))
	}
	p.click("#cm-o-x")
	if p.value("#cm-octal") != "665" || p.value("#cm-symbolic") != "-rw-rw-r-x" || grid() != "rw-rw-r-x" {
		t.Errorf("after public execute the mode is %s, %s", p.value("#cm-octal"), p.value("#cm-symbolic"))
	}
	p.click("#cm-o-x")
	p.click("#cm-g-w")

	// Typing an octal mode ticks the boxes.
	p.fill("#cm-octal", "755")
	if p.value("#cm-symbolic") != "-rwxr-xr-x" || grid() != "rwxr-xr-x" || len(warningCodes()) != 0 {
		t.Errorf("755 is %s, %s with the warnings %v", p.value("#cm-symbolic"), grid(), warningCodes())
	}
	p.fill("#cm-octal", "4755")
	if p.value("#cm-symbolic") != "-rwsr-xr-x" || !p.checked("#cm-setuid") || p.checked("#cm-setgid") || p.checked("#cm-sticky") || !slices.Equal(warningCodes(), []string{"setuid"}) {
		t.Errorf("4755 is %s with the warnings %v", p.value("#cm-symbolic"), warningCodes())
	}
	p.fill("#cm-octal", "0755")
	if p.value("#cm-symbolic") != "-rwxr-xr-x" || p.checked("#cm-setuid") {
		t.Errorf("0755 is %s", p.value("#cm-symbolic"))
	}
	p.click("#cm-sticky")
	p.click("#cm-setgid")
	if p.value("#cm-octal") != "3755" || p.value("#cm-symbolic") != "-rwxr-sr-t" {
		t.Errorf("setgid and sticky give %s, %s", p.value("#cm-octal"), p.value("#cm-symbolic"))
	}
	p.click("#cm-o-x")
	if p.value("#cm-symbolic") != "-rwxr-sr-T" {
		t.Errorf("sticky without execute is %s", p.value("#cm-symbolic"))
	}

	// Typing a symbolic mode, with a file type.
	p.fill("#cm-symbolic", "drwxr-xr-x")
	if p.value("#cm-octal") != "755" || p.value("#cm-type") != "d" || grid() != "rwxr-xr-x" {
		t.Errorf("drwxr-xr-x is %s, type %s", p.value("#cm-octal"), p.value("#cm-type"))
	}
	p.fill("#cm-symbolic", "rw-------")
	if p.value("#cm-octal") != "600" || p.value("#cm-type") != "d" {
		t.Errorf("rw------- is %s, type %s", p.value("#cm-octal"), p.value("#cm-type"))
	}
	p.set("#cm-type", "-")
	if p.value("#cm-symbolic") != "-rw-------" {
		t.Errorf("a file of mode 600 is %s", p.value("#cm-symbolic"))
	}

	// Mistakes are named, and nothing else changes.
	p.fill("#cm-octal", "755")
	for _, tc := range []struct{ selector, input, message string }{
		{"#cm-octal", "899", `"8" at position 1 is not an octal digit: use the digits 0 to 7.`},
		{"#cm-octal", "75a", `"a" at position 3 is not an octal digit: use the digits 0 to 7.`},
		{"#cm-octal", "75555", `"75555" has 5 digits: a mode has 3 digits, or 4 when it sets special bits.`},
		{"#cm-octal", "", "Enter an octal mode such as 755 or 4755."},
		{"#cm-symbolic", "rwxr-xr-q", `"q" at position 9 is not valid for others execute: use x, t, T or -.`},
		{"#cm-symbolic", "rwx", `"rwx" has 3 characters: write 9 permission characters like rwxr-xr-x, or 10 with a file type in front like drwxr-xr-x.`},
		{"#cm-symbolic", "zrwxr-xr-x", `The file type "z" at position 1 is not valid: use - (file), d (directory), l (link), c, b, p or s.`},
		{"#cm-symbolic", "rwsr-xr-S", `"S" at position 9 is not valid for others execute: use x, t, T or -.`},
	} {
		p.fill(tc.selector, tc.input)
		if text, kind := p.status("#cm-status"); kind != "error" || text != tc.message {
			t.Errorf("%q in %s gave %q (%s), want %q", tc.input, tc.selector, text, kind, tc.message)
		}
		if p.attribute(tc.selector, "aria-invalid") != "true" {
			t.Errorf("%q in %s is not flagged", tc.input, tc.selector)
		}
		if grid() != "rwxr-xr-x" {
			t.Errorf("%q in %s changed the boxes to %s", tc.input, tc.selector, grid())
		}
		p.fill("#cm-octal", "755")
		if text, _ := p.status("#cm-status"); text != "" || p.attribute("#cm-octal", "aria-invalid") == "true" {
			t.Errorf("a valid mode left the message %q", text)
		}
	}

	// Common modes, and the warning for 777.
	p.click("#cm-preset-ssh-key")
	if p.value("#cm-octal") != "600" || p.value("#cm-symbolic") != "-rw-------" || len(warningCodes()) != 0 || !strings.Contains(p.text("#cm-preset-note"), "SSH refuses a private key") {
		t.Errorf("the SSH key preset gave %s, %s, %v", p.value("#cm-octal"), p.value("#cm-symbolic"), warningCodes())
	}
	p.click("#cm-preset-open")
	if p.value("#cm-octal") != "777" || !slices.Equal(warningCodes(), []string{"777"}) || p.attribute("#cm-warnings > li", "data-level") != "danger" {
		t.Errorf("777 gave %s and the warnings %v", p.value("#cm-octal"), warningCodes())
	}
	if text := p.text("#cm-warnings > li"); !strings.Contains(text, "Anyone on the system can read, change and run this") {
		t.Errorf("the 777 warning says %q", text)
	}
	p.click("#cm-preset-tmp")
	if p.value("#cm-octal") != "1777" || p.value("#cm-symbolic") != "drwxrwxrwt" || !slices.Equal(warningCodes(), []string{"sticky"}) {
		t.Errorf("the /tmp preset gave %s, %s, %v", p.value("#cm-octal"), p.value("#cm-symbolic"), warningCodes())
	}
	p.click("#cm-preset-file")
	p.fill("#cm-octal", "666")
	if !slices.Equal(warningCodes(), []string{"world-writable"}) {
		t.Errorf("666 gave the warnings %v", warningCodes())
	}
	// An entry that cannot be read must not leave the warnings of the mode before it.
	for _, bad := range []struct{ selector, text string }{{"#cm-octal", "89"}, {"#cm-symbolic", "rwx?"}} {
		p.fill("#cm-octal", "666")
		if !slices.Equal(warningCodes(), []string{"world-writable"}) {
			t.Fatalf("666 gave the warnings %v", warningCodes())
		}
		p.fill(bad.selector, bad.text)
		if p.attribute(bad.selector, "aria-invalid") != "true" {
			t.Errorf("%q in %s is not flagged", bad.text, bad.selector)
		}
		if got := warningCodes(); len(got) != 0 || p.visible("#cm-warnings") {
			t.Errorf("after %q in %s the warnings are %v (visible %v)", bad.text, bad.selector, got, p.visible("#cm-warnings"))
		}
		p.fill("#cm-octal", "666")
		if !slices.Equal(warningCodes(), []string{"world-writable"}) {
			t.Errorf("a valid entry after %q did not bring the warnings back: %v", bad.text, warningCodes())
		}
	}
	p.click("#cm-preset-dir")
	if p.value("#cm-octal") != "755" || p.value("#cm-symbolic") != "drwxr-xr-x" {
		t.Errorf("the directory preset gave %s, %s", p.value("#cm-octal"), p.value("#cm-symbolic"))
	}

	// The commands, for a path, with -R, and copied.
	commands := func() []string { return p.texts("#cm-commands .cm-command-text") }
	if got := commands(); !slices.Equal(got, []string{"chmod 755 file", "chmod u=rwx,g=rx,o=rx file"}) {
		t.Errorf("the commands are %v", got)
	}
	p.fill("#cm-path", "my site/index.html")
	p.click("#cm-recursive")
	want := chmodtool.Commands(0o755, "my site/index.html", true)
	if got := commands(); !slices.Equal(got, []string{want[0].Text, want[1].Text}) || got[0] != "chmod -R 755 'my site/index.html'" {
		t.Errorf("the commands are %v, want %v", got, want)
	}
	p.click("#cm-commands > li:nth-child(1) button")
	if got := lastCopied(); got != "chmod -R 755 'my site/index.html'" {
		t.Errorf("the command copy gave %q", got)
	}
	p.click("#cm-commands > li:nth-child(2) button")
	if got := lastCopied(); got != "chmod -R u=rwx,g=rx,o=rx 'my site/index.html'" {
		t.Errorf("the symbolic command copy gave %q", got)
	}
	p.fill("#cm-path", "")
	if got := commands(); got[0] != "chmod -R 755 file" {
		t.Errorf("an empty path gives %v", got)
	}
	p.click(`[data-copy-target="cm-octal"]`)
	if got := lastCopied(); got != "755" {
		t.Errorf("the octal copy gave %q", got)
	}
	p.click(`[data-copy-target="cm-symbolic"]`)
	if got := lastCopied(); got != "drwxr-xr-x" {
		t.Errorf("the symbolic copy gave %q", got)
	}
	if !strings.Contains(p.text("#cm-describe"), "Owner") || !strings.Contains(p.text("#cm-describe"), "022") {
		t.Errorf("the description is %q", p.text("#cm-describe"))
	}
	p.noInlineStyles()
}

func TestBaseConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/base-converter/")
	lastCopied := recordClipboard(t, p)

	fields := func() [5]string {
		return [5]string{p.value("#nb-bin"), p.value("#nb-oct"), p.value("#nb-dec"), p.value("#nb-hex"), p.value("#nb-custom")}
	}
	pressed := func() int { return p.count(`#nb-bits .nb-bit[aria-pressed="true"]`) }
	invalid := func(selector string) bool { return p.attribute(selector, "aria-invalid") == "true" }
	readouts := func() [4]string {
		return [4]string{p.text("#nb-unsigned"), p.text("#nb-signed"), p.text("#nb-be"), p.text("#nb-le")}
	}

	if got := fields(); got != [5]string{} || p.count("#nb-bits .nb-bit") != 0 {
		t.Errorf("the page starts with %v", got)
	}

	// Typing in one base fills the others.
	p.fill("#nb-dec", "255")
	if got := fields(); got != [5]string{"11111111", "377", "255", "FF", "73"} {
		t.Errorf("255 is %v", got)
	}
	if p.count("#nb-bits .nb-bit") != 32 || pressed() != 8 {
		t.Errorf("255 shows %d bits, %d set", p.count("#nb-bits .nb-bit"), pressed())
	}
	if got := readouts(); got != [4]string{"255", "255", "00 00 00 FF", "FF 00 00 00"} {
		t.Errorf("the register of 255 reads %v", got)
	}
	p.fill("#nb-hex", "0xDEADBEEF")
	dead, _ := numbase.Parse("DEADBEEF", 16)
	if got := fields(); got != [5]string{numbase.Format(dead, 2), numbase.Format(dead, 8), "3735928559", "0xDEADBEEF", numbase.Format(dead, 36)} {
		t.Errorf("0xDEADBEEF is %v", got)
	}
	if got := readouts(); got != [4]string{"3735928559", "-559038737", "DE AD BE EF", "EF BE AD DE"} {
		t.Errorf("the register of 0xDEADBEEF reads %v", got)
	}
	p.fill("#nb-bin", "1010 0101")
	if got := fields(); got[2] != "165" || got[3] != "A5" {
		t.Errorf("1010 0101 is %v", got)
	}
	p.fill("#nb-oct", "-17")
	if got := fields(); got[2] != "-15" || got[3] != "-F" || got[0] != "-1111" {
		t.Errorf("-17 in octal is %v", got)
	}
	if got := readouts(); got[0] != "4294967281" || got[1] != "-15" {
		t.Errorf("-15 in a 32-bit register reads %v", got)
	}

	// A custom base.
	p.fill("#nb-custom", "zz")
	if got := fields(); got[2] != "1295" || got[3] != "50F" {
		t.Errorf("zz in base 36 is %v", got)
	}
	p.set("#nb-base", "16")
	if got := p.value("#nb-custom"); got != "50F" {
		t.Errorf("the custom field in base 16 is %q", got)
	}
	p.set("#nb-base", "2")
	if got := p.value("#nb-custom"); got != "10100001111" {
		t.Errorf("the custom field in base 2 is %q", got)
	}
	p.fill("#nb-custom", "2")
	if text, kind := p.status("#nb-status"); kind != "error" || text != `"2" is not a valid digit in base 2 (allowed: 0 and 1), at position 1.` {
		t.Errorf("a 2 in base 2 gave %q (%s)", text, kind)
	}
	p.set("#nb-base", "37")
	if text, kind := p.status("#nb-status"); kind != "error" || text != "Base 37 is out of range: choose a base from 2 to 36." || !invalid("#nb-base") {
		t.Errorf("base 37 gave %q (%s)", text, kind)
	}
	// An empty or fractional base says what to enter and never prints NaN.
	for _, bad := range []string{"", "1.5"} {
		p.set("#nb-base", bad)
		text, kind := p.status("#nb-status")
		if kind != "error" || text != "Enter a whole number base from 2 to 36." || !invalid("#nb-base") {
			t.Errorf("custom base %q gave %q (%s)", bad, text, kind)
		}
		if strings.Contains(text, "NaN") {
			t.Errorf("custom base %q printed NaN: %q", bad, text)
		}
	}
	p.set("#nb-base", "36")
	if invalid("#nb-base") {
		t.Error("base 36 is still flagged")
	}
	if text, _ := p.status("#nb-status"); text != "" {
		t.Errorf("a valid base left the message %q", text)
	}

	// Numbers of any size.
	p.click("#nb-sample-u128")
	want128 := "340282366920938463463374607431768211455"
	if got := fields(); got[2] != want128 || got[3] != strings.Repeat("F", 32) || got[0] != strings.Repeat("1", 128) {
		t.Errorf("2^128-1 is %v", got)
	}
	if note := p.text("#nb-note"); !strings.Contains(note, "does not fit in 32 bits") || !p.visible("#nb-note") {
		t.Errorf("the overflow note is %q", note)
	}
	p.set("#nb-width", "64")
	if got := readouts(); got[0] != "18446744073709551615" || got[1] != "-1" || !strings.Contains(p.text("#nb-note"), "does not fit in 64 bits") {
		t.Errorf("2^128-1 in 64 bits reads %v", got)
	}
	p.click("#nb-sample-u64")
	if got := fields(); got[3] != "FFFFFFFFFFFFFFFF" || p.visible("#nb-note") || p.count("#nb-bits .nb-bit") != 64 || pressed() != 64 {
		t.Errorf("2^64-1 is %v with %d bits set", got, pressed())
	}
	p.click("#nb-sample-negative")
	p.set("#nb-width", "8")
	if got := fields(); got[2] != "-1" || got[3] != "-1" || pressed() != 8 {
		t.Errorf("-1 is %v with %d bits set", got, pressed())
	}
	if got := readouts(); got != [4]string{"255", "-1", "FF", "FF"} {
		t.Errorf("-1 in 8 bits reads %v", got)
	}
	p.click("#nb-sample-magic")
	if got := p.value("#nb-dec"); got != "3735928559" {
		t.Errorf("the magic sample is %q", got)
	}

	// Mistakes name the digit and the position, and leave the other fields.
	for _, tc := range []struct{ selector, input, message string }{
		{"#nb-bin", "1021", `"2" is not a valid digit in base 2 (allowed: 0 and 1), at position 3.`},
		{"#nb-hex", "12G4", `"G" is not a valid digit in base 16 (allowed: 0-9, A-F), at position 3.`},
		{"#nb-oct", "789", `"8" is not a valid digit in base 8 (allowed: 0-7), at position 2.`},
		{"#nb-dec", "12.5", `"." is not a valid digit in base 10 (allowed: 0-9), at position 3.`},
		{"#nb-dec", "12a", `"a" is not a valid digit in base 10 (allowed: 0-9), at position 3.`},
		{"#nb-hex", "0x", "There are no digits to convert."},
	} {
		before := fields()
		p.fill(tc.selector, tc.input)
		if text, kind := p.status("#nb-status"); kind != "error" || text != tc.message {
			t.Errorf("%q in %s gave %q (%s), want %q", tc.input, tc.selector, text, kind, tc.message)
		}
		if !invalid(tc.selector) {
			t.Errorf("%q in %s is not flagged", tc.input, tc.selector)
		}
		for _, other := range []string{"#nb-bin", "#nb-oct", "#nb-dec", "#nb-hex"} {
			if other != tc.selector && p.value(other) != before[map[string]int{"#nb-bin": 0, "#nb-oct": 1, "#nb-dec": 2, "#nb-hex": 3}[other]] {
				t.Errorf("%q in %s changed %s", tc.input, tc.selector, other)
			}
		}
	}
	p.fill("#nb-dec", "5")
	if text, _ := p.status("#nb-status"); text != "" || invalid("#nb-dec") {
		t.Errorf("a valid number left the message %q", text)
	}

	// The bit visualizer.
	if p.count("#nb-bits .nb-bit") != 8 || pressed() != 2 {
		t.Fatalf("5 in 8 bits shows %d cells, %d set", p.count("#nb-bits .nb-bit"), pressed())
	}
	p.click(`#nb-bits [data-bit="1"]`)
	if got := fields(); got[2] != "7" || got[0] != "111" {
		t.Errorf("after flipping bit 1 the number is %v", got)
	}
	p.click(`#nb-bits [data-bit="7"]`)
	if got := fields(); got[2] != "135" || got[3] != "87" {
		t.Errorf("after flipping bit 7 the number is %v", got)
	}
	if got := readouts(); got[0] != "135" || got[1] != "-121" {
		t.Errorf("135 in 8 bits reads %v", got)
	}
	// A missing or fractional shift amount says what to enter and never prints NaN.
	for _, bad := range []string{"", "1.5"} {
		p.set("#nb-amount", bad)
		p.click("#nb-op-shl")
		text, kind := p.status("#nb-status")
		if kind != "error" || text != "Enter a whole number of bits from 0 to 8." {
			t.Errorf("shift amount %q gave %q (%s)", bad, text, kind)
		}
		if strings.Contains(text, "NaN") {
			t.Errorf("shift amount %q printed NaN: %q", bad, text)
		}
		if got := p.value("#nb-dec"); got != "135" {
			t.Errorf("a refused shift changed the value to %s", got)
		}
	}
	p.set("#nb-amount", "99")
	p.click("#nb-op-shl")
	if text, kind := p.status("#nb-status"); kind != "error" || text != "Shift amount 99 is out of range: use 0 to 8 for a 8-bit value." {
		t.Errorf("shift amount 99 gave %q (%s)", text, kind)
	}
	p.set("#nb-amount", "2")
	p.click("#nb-op-shl")
	if got := p.value("#nb-dec"); got != "28" {
		t.Errorf("135 << 2 is %s", got)
	}
	if text, _ := p.status("#nb-status"); text != "Shifted left by 2: the register now holds 1C in hexadecimal." {
		t.Errorf("the shift says %q", text)
	}
	p.click("#nb-op-not")
	if got := p.value("#nb-dec"); got != "227" {
		t.Errorf("NOT 28 is %s", got)
	}
	p.click("#nb-op-shr")
	if got := p.value("#nb-dec"); got != "56" {
		t.Errorf("227 >> 2 is %s", got)
	}
	p.fill("#nb-dec", "135")
	p.set("#nb-amount", "1")
	p.click("#nb-op-sar")
	if got := p.value("#nb-dec"); got != "195" {
		t.Errorf("135 >> 1 keeping the sign is %s", got)
	}
	p.click("#nb-op-rol")
	if got := p.value("#nb-dec"); got != "135" {
		t.Errorf("rotating 195 left by 1 gives %s", got)
	}
	p.click("#nb-op-ror")
	if got := p.value("#nb-dec"); got != "195" {
		t.Errorf("rotating 135 right by 1 gives %s", got)
	}
	p.set("#nb-amount", "99")
	p.click("#nb-op-shl")
	if text, kind := p.status("#nb-status"); kind != "error" || text != "Shift amount 99 is out of range: use 0 to 8 for a 8-bit value." {
		t.Errorf("a shift by 99 gave %q (%s)", text, kind)
	}
	if got := p.value("#nb-dec"); got != "195" {
		t.Errorf("a refused shift changed the number to %s", got)
	}

	// Grouping, copying, clearing.
	p.click("#nb-group")
	if got := p.value("#nb-bin"); got != "1100 0011" || p.value("#nb-hex") != "C3" {
		t.Errorf("grouped, 195 is %q and %q", got, p.value("#nb-hex"))
	}
	p.click("#nb-group")
	p.click(`[data-copy-target="nb-hex"]`)
	if got := lastCopied(); got != "C3" {
		t.Errorf("the hexadecimal copy gave %q", got)
	}
	p.click("#nb-clear")
	if got := fields(); got != [5]string{} || p.count("#nb-bits .nb-bit") != 0 {
		t.Errorf("clearing left %v", got)
	}
	p.click("#nb-op-shl")
	if text, kind := p.status("#nb-status"); kind != "error" || text != "Enter a number first." {
		t.Errorf("an operation without a number gave %q (%s)", text, kind)
	}
	p.noInlineStyles()
}

func TestByteConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/byte-converter/")
	lastCopied := recordClipboard(t, p)

	cells := func() map[string]string {
		var list [][2]string
		p.run(&list, `() => Array.from(document.querySelectorAll('#bc-body td[data-unit]'), (td) => [td.dataset.unit, td.textContent])`)
		m := map[string]string{}
		for _, pair := range list {
			m[pair[0]] = pair[1]
		}
		return m
	}
	current := func() []string {
		var units []string
		p.run(&units, `() => Array.from(document.querySelectorAll('#bc-body td[data-current="true"]'), (td) => td.dataset.unit)`)
		return units
	}
	invalid := func(selector string) bool { return p.attribute(selector, "aria-invalid") == "true" }

	if p.visible("#bc-body") || p.text("#bc-time") != "" {
		t.Error("the page starts with a result")
	}

	// Every unit at once, as exact as the engine.
	p.fill("#bc-size", "1 GB")
	size, err := datasize.Parse("1 GB", "")
	if err != nil {
		t.Fatal(err)
	}
	got := cells()
	if len(got) != 16 {
		t.Fatalf("%d units are shown", len(got))
	}
	for _, row := range size.Convert() {
		if want := row.Value + " " + row.Unit; got[row.Unit] != want {
			t.Errorf("1 GB in %s is %q, want %q", row.Unit, got[row.Unit], want)
		}
	}
	for unit, want := range map[string]string{"GB": "1 GB", "GiB": "0.931323 GiB", "MB": "1000 MB", "KiB": "976562.5 KiB", "Gb": "8 Gb", "B": "1000000000 B", "b": "8000000000 b"} {
		if got[unit] != want {
			t.Errorf("1 GB in %s is %q, want %q", unit, got[unit], want)
		}
	}
	if units := current(); !slices.Equal(units, []string{"GB"}) {
		t.Errorf("the highlighted unit is %v", units)
	}
	if n := p.count("#bc-body > tr"); n != 6 {
		t.Errorf("the table has %d rows", n)
	}
	p.fill("#bc-size", "1 GiB")
	if got := cells(); got["GB"] != "1.073742 GB" || got["MiB"] != "1024 MiB" || got["Gb"] != "8.589935 Gb" || !slices.Equal(current(), []string{"GiB"}) {
		t.Errorf("1 GiB is %v", got)
	}
	p.fill("#bc-size", "100Mb")
	if got := cells(); got["MB"] != "12.5 MB" || got["b"] != "100000000 b" || !slices.Equal(current(), []string{"Mb"}) {
		t.Errorf("100 Mb is %v", got)
	}
	p.fill("#bc-size", "0.5 kB")
	if got := cells(); got["B"] != "500 B" || got["b"] != "4000 b" {
		t.Errorf("0.5 kB is %v", got)
	}
	p.fill("#bc-size", "12 bits")
	if got := cells(); got["B"] != "1.5 B" || got["Kb"] != "0.012 Kb" {
		t.Errorf("12 bits is %v", got)
	}

	// A size without a unit takes the unit that is chosen, and choosing replaces the typed one.
	p.fill("#bc-size", "5")
	if got := cells(); got["MB"] != "5 MB" || !slices.Equal(current(), []string{"MB"}) {
		t.Errorf("5 with no unit is %v", got)
	}
	p.set("#bc-unit", "GiB")
	if got := cells(); got["GiB"] != "5 GiB" || !slices.Equal(current(), []string{"GiB"}) || p.value("#bc-size") != "5" {
		t.Errorf("5 GiB chosen is %v, the field %q", got, p.value("#bc-size"))
	}
	p.fill("#bc-size", "7 TB")
	p.set("#bc-unit", "PB")
	if got := cells(); got["PB"] != "7 PB" || p.value("#bc-size") != "7" {
		t.Errorf("7 PB chosen is %v", got)
	}
	p.set("#bc-unit", "MB")

	// Mistakes.
	for _, tc := range []struct{ input, message string }{
		{"-5 MB", "A size cannot be negative."},
		{"abc", `"abc" is not a number.`},
		{"MB", `"MB" is not a number.`},
		{"5 GBB", `"GBB" is not a unit: use B, KB, MB, GB, TB, PB, KiB, MiB, GiB, TiB, PiB, b, Kb, Mb, Gb or Tb.`},
		{"5 mb", `"mb" is ambiguous: write MB for bytes or Mb for bits.`},
		{"1,5 GB", `"1,5 GB" is not a number: write the decimal point as a dot and leave out thousands separators.`},
		{"1.2.3", `"1.2.3" is not a number.`},
	} {
		p.fill("#bc-size", tc.input)
		if text, kind := p.status("#bc-status"); kind != "error" || text != tc.message {
			t.Errorf("%q gave %q (%s), want %q", tc.input, text, kind, tc.message)
		}
		if !invalid("#bc-size") || p.visible("#bc-body") || p.text("#bc-time") != "" {
			t.Errorf("%q is not flagged or still shows a result", tc.input)
		}
	}
	p.fill("#bc-size", "1 MB")
	if text, _ := p.status("#bc-status"); text != "" || invalid("#bc-size") {
		t.Errorf("a valid size left the message %q", text)
	}

	// The gap between 1000 and 1024 grows with every step.
	var gap [][]string
	p.run(&gap, `() => Array.from(document.querySelectorAll('#bc-gap-body > tr'), (tr) => Array.from(tr.children, (cell) => cell.textContent))`)
	if len(gap) != 5 {
		t.Fatalf("the gap table has %d rows", len(gap))
	}
	for i, want := range [][]string{
		{"Kilo", "1 KB = 1000 B", "1 KiB = 1024 B", "+2.40%"},
		{"Mega", "1 MB = 1000000 B", "1 MiB = 1048576 B", "+4.86%"},
		{"Giga", "1 GB = 1000000000 B", "1 GiB = 1073741824 B", "+7.37%"},
		{"Tera", "1 TB = 1000000000000 B", "1 TiB = 1099511627776 B", "+9.95%"},
		{"Peta", "1 PB = 1000000000000000 B", "1 PiB = 1125899906842624 B", "+12.59%"},
	} {
		if !slices.Equal(gap[i], want) {
			t.Errorf("gap row %d is %v, want %v", i+1, gap[i], want)
		}
	}

	// Transfer time.
	p.fill("#bc-size", "1 GB")
	p.fill("#bc-speed", "1 Gbps")
	if got := p.text("#bc-time"); got != "8 s" {
		t.Errorf("1 GB at 1 Gbps takes %q", got)
	}
	p.fill("#bc-speed", "100 Mbps")
	if got := p.text("#bc-time"); got != "1 min 20 s" {
		t.Errorf("1 GB at 100 Mbps takes %q", got)
	}
	p.click("#bc-speed-d")
	if got := p.value("#bc-speed"); got != "10 Gbps" || p.text("#bc-time") != "800 ms" {
		t.Errorf("the 10 Gbps chip gave %q, %q", got, p.text("#bc-time"))
	}
	p.fill("#bc-speed", "12.5 MB/s")
	if got := p.text("#bc-time"); got != "1 min 20 s" {
		t.Errorf("1 GB at 12.5 MB/s takes %q", got)
	}
	p.fill("#bc-size", "1 GiB")
	p.fill("#bc-speed", "1 Gbps")
	if got := p.text("#bc-time"); got != "8.59 s" {
		t.Errorf("1 GiB at 1 Gbps takes %q", got)
	}
	p.fill("#bc-size", "1 TB")
	p.fill("#bc-speed", "100 Mbps")
	if got := p.text("#bc-time"); got != "22 h 13 min 20 s" {
		t.Errorf("1 TB at 100 Mbps takes %q", got)
	}
	p.fill("#bc-eff", "50")
	if got := p.text("#bc-time"); got != "1 d 20 h 26 min 40 s" {
		t.Errorf("1 TB at 100 Mbps and 50%% takes %q", got)
	}
	p.fill("#bc-eff", "100")
	var times [][]string
	p.run(&times, `() => Array.from(document.querySelectorAll('#bc-times-body > tr'), (tr) => Array.from(tr.children, (cell) => cell.textContent))`)
	if len(times) != 4 || times[0][0] != "10 Mbps" || times[0][1] != "9 d 6 h 13 min 20 s" || times[3][0] != "10 Gbps" || times[3][1] != "13 min 20 s" {
		t.Errorf("the transfer table is %v", times)
	}
	for _, tc := range []struct{ selector, input, message string }{
		{"#bc-speed", "100", "Add a speed unit, such as Mbps, Gbps or MB/s."},
		{"#bc-speed", "0 Mbps", "The speed must be greater than zero."},
		{"#bc-speed", "fast", `"fast" is not a number.`},
		{"#bc-speed", "-5 Mbps", "A speed cannot be negative."},
		{"#bc-eff", "0", "The efficiency must be a number above 0 and up to 100 percent."},
		{"#bc-eff", "150", "The efficiency must be a number above 0 and up to 100 percent."},
		{"#bc-eff", "abc", "The efficiency must be a number above 0 and up to 100 percent."},
	} {
		p.fill("#bc-speed", "100 Mbps")
		p.fill("#bc-eff", "100")
		p.fill(tc.selector, tc.input)
		if text, kind := p.status("#bc-transfer-status"); kind != "error" || text != tc.message {
			t.Errorf("%q in %s gave %q (%s), want %q", tc.input, tc.selector, text, kind, tc.message)
		}
		if tc.selector == "#bc-speed" && p.text("#bc-time") != "" {
			t.Errorf("%q still shows the time %q", tc.input, p.text("#bc-time"))
		}
	}
	p.fill("#bc-speed", "")
	p.fill("#bc-eff", "100")
	if text, _ := p.status("#bc-transfer-status"); text != "" || p.text("#bc-time") != "" {
		t.Errorf("an empty speed gave %q and %q", text, p.text("#bc-time"))
	}

	// Samples, copying, clearing.
	p.click("#bc-sample-dvd")
	if got := p.value("#bc-size"); got != "4.7 GB" || cells()["GB"] != "4.7 GB" {
		t.Errorf("the DVD sample is %q", got)
	}
	p.click("#bc-copy-all")
	lines := strings.Split(lastCopied(), "\n")
	if len(lines) != 16 || lines[0] != "4700000000 B" || lines[15] != "0.0376 Tb" {
		t.Errorf("the copied units are %v", lines)
	}
	p.click("#bc-clear")
	if p.value("#bc-size") != "" || p.visible("#bc-body") {
		t.Error("clearing left the size or its table")
	}
	p.click("#bc-copy-all")
	if text, kind := p.status("#bc-status"); kind != "error" || text != "Enter a size first." {
		t.Errorf("copying nothing gave %q (%s)", text, kind)
	}
	p.noInlineStyles()
}

func TestPDFTools(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/pdf-tools/")

	pdfA := pdftool.BuildSamplePDF([]pdftool.SamplePage{
		{Text: "Alpha P1", Rotation: 0},
		{Text: "Alpha P2", Rotation: 90},
	})
	pdfB := pdftool.BuildSamplePDF([]pdftool.SamplePage{
		{Text: "Beta P1", Width: 595, Height: 842},
		{Text: "Beta P2", Width: 595, Height: 842},
		{Text: "Beta P3", Width: 595, Height: 842},
	})
	fileA := tempFile(t, "doc-a.pdf", pdfA)
	fileB := tempFile(t, "doc-b.pdf", pdfB)

	// Upload two PDFs in Merge tab.
	p.choose("#pdf-merge-drop", fileA, fileB)
	p.wait("merge list populated", `() => document.querySelectorAll('#pdf-merge-list .pdf-file-row').length === 2`)
	if summary := p.text("#pdf-merge-summary"); !strings.Contains(summary, "2 files") || !strings.Contains(summary, "5 pages") {
		t.Errorf("unexpected merge summary: %q", summary)
	}

	// Reorder: move doc-b.pdf up so it becomes first.
	moveUp := p.find(`() => document.querySelector('#pdf-merge-list .pdf-file-row:nth-child(2) button[aria-label="Move doc-b.pdf up"]')`)
	p.click(moveUp)
	p.wait("reordered list", `() => document.querySelector('#pdf-merge-list .pdf-file-row:first-child .pdf-file-name').textContent === 'doc-b.pdf'`)

	// Merge and verify downloaded PDF round-trips in pure Go.
	name, mergedBytes := p.download(func() { p.click("#pdf-merge-run") })
	if name != "merged.pdf" {
		t.Errorf("merged filename = %q, want merged.pdf", name)
	}
	mergedDoc, err := pdftool.Parse(mergedBytes)
	if err != nil {
		t.Fatalf("Parse merged PDF failed: %v", err)
	}
	if len(mergedDoc.Pages) != 5 {
		t.Fatalf("merged page count = %d, want 5", len(mergedDoc.Pages))
	}
	// Because doc-b was moved first, page 1 is Beta P1 (rot 0) and page 5 is Alpha P2 (rot 90).
	if mergedDoc.Pages[0].Width != 595 || mergedDoc.Pages[4].Rotation != 90 {
		t.Errorf("unexpected merged pages: p1=%+v p5=%+v", mergedDoc.Pages[0], mergedDoc.Pages[4])
	}

	// Failure paths: non-PDF file and encrypted PDF.
	badFile := tempFile(t, "notes.txt", []byte("plain text not a pdf"))
	p.choose("#pdf-merge-drop", badFile)
	p.wait("non-PDF error", `() => document.querySelector('#pdf-merge-status').textContent.includes('notes.txt')`)
	if msg, kind := p.status("#pdf-merge-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "not a pdf") {
		t.Errorf("non-PDF status = %q (%s), want error", msg, kind)
	}
	encBytes := bytes.Replace(pdfA, []byte("/Root 1 0 R >>"), []byte("/Root 1 0 R /Encrypt << /V 2 /R 3 >> >>"), 1)
	encFile := tempFile(t, "locked.pdf", encBytes)
	p.choose("#pdf-merge-drop", encFile)
	p.wait("encrypted PDF error", `() => document.querySelector('#pdf-merge-status').textContent.includes('locked.pdf')`)
	if msg, kind := p.status("#pdf-merge-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "encrypted") {
		t.Errorf("encrypted PDF status = %q (%s), want encrypted error", msg, kind)
	}

	// Switch to Split & Rotate tab.
	p.click("#pdf-tab-split-tab")
	mergedPath := tempFile(t, "combined.pdf", mergedBytes)
	p.choose("#pdf-split-drop", mergedPath)
	p.wait("split controls visible", `() => !document.querySelector('#pdf-split-controls').hidden`)
	if meta := p.text("#pdf-split-meta"); !strings.Contains(meta, "5 pages") {
		t.Errorf("split meta = %q, want 5 pages", meta)
	}

	// Invalid page range produces clear error.
	p.fill("#pdf-ranges", "99")
	p.click("#pdf-extract-btn")
	if msg, kind := p.waitStatus("#pdf-split-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "out of range") {
		t.Errorf("invalid range status = %q (%s), want out of range error", msg, kind)
	}

	// Extract pages "1-2, 5" with +90° rotation on all pages.
	p.fill("#pdf-ranges", "1-2, 5")
	p.click("#pdf-rot-all-90")
	extName, extBytes := p.download(func() { p.click("#pdf-extract-btn") })
	if extName != "combined-edited.pdf" {
		t.Errorf("extracted filename = %q", extName)
	}
	extDoc, err := pdftool.Parse(extBytes)
	if err != nil {
		t.Fatalf("Parse extracted PDF failed: %v", err)
	}
	if len(extDoc.Pages) != 3 {
		t.Fatalf("extracted page count = %d, want 3", len(extDoc.Pages))
	}
	// Pages 1 & 2 were 0+90=90; page 5 was 90+90=180.
	if extDoc.Pages[0].Rotation != 90 || extDoc.Pages[1].Rotation != 90 || extDoc.Pages[2].Rotation != 180 {
		t.Errorf("extracted rotations = [%d %d %d], want [90 90 180]",
			extDoc.Pages[0].Rotation, extDoc.Pages[1].Rotation, extDoc.Pages[2].Rotation)
	}

	// Split into separate PDFs (2 segments: 1-2 and 5).
	p.click("#pdf-split-each-btn")
	p.wait("split parts listed", `() => document.querySelectorAll('#pdf-split-parts-list .pdf-file-row').length === 2`)
	part2Btn := p.find(`() => document.querySelector('#pdf-split-parts-list .pdf-file-row:nth-child(2) button')`)
	_, part2Bytes := p.download(func() { p.click(part2Btn) })
	part2Doc, err := pdftool.Parse(part2Bytes)
	if err != nil || len(part2Doc.Pages) != 1 || part2Doc.Pages[0].Rotation != 180 {
		t.Fatalf("split part 2 invalid: err=%v pages=%+v", err, part2Doc)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("pdf-tools loaded WASM unexpectedly: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestQRCode(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/qr-code/")

	// Initial render should produce an SVG with viewBox.
	p.wait("initial QR SVG", `() => Boolean(document.querySelector('#qr-preview svg'))`)

	// Generate UTF-8 payload at EC H and download both SVG and PNG.
	payload := "https://example.org/qr?name=Café-42"
	p.fill("#qr-text", payload)
	p.set("#qr-ec", "H")
	p.set("#qr-margin", "4")
	p.set("#qr-size", "512")

	svgName, svgBytes := p.download(func() { p.click("#qr-download-svg") })
	if svgName != "qrcode.svg" || !strings.HasPrefix(string(svgBytes), "<svg ") {
		t.Errorf("unexpected SVG download %q (%d bytes)", svgName, len(svgBytes))
	}

	pngName, pngBytes := p.download(func() { p.click("#qr-download-png") })
	if pngName != "qrcode.png" {
		t.Errorf("PNG filename = %q, want qrcode.png", pngName)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil || cfg.Width != 512 || cfg.Height != 512 {
		t.Fatalf("downloaded PNG config = %+v, err=%v", cfg, err)
	}

	// Verify presets work cleanly (Wi-Fi, vCard, Email).
	p.click(`[data-qr-preset="wifi"]`)
	p.fill("#qr-wifi-ssid", "LibreNet")
	p.fill("#qr-wifi-pass", "s3cr3t")
	if _, kind := p.waitStatus("#qr-gen-status"); kind != "ok" {
		t.Errorf("Wi-Fi preset status kind = %q, want ok", kind)
	}
	p.click(`[data-qr-preset="vcard"]`)
	p.fill("#qr-vc-name", "Ada Lovelace")
	p.fill("#qr-vc-email", "ada@example.org")
	if _, kind := p.waitStatus("#qr-gen-status"); kind != "ok" {
		t.Errorf("vCard preset status kind = %q, want ok", kind)
	}
	p.click(`[data-qr-preset="email"]`)
	p.fill("#qr-em-to", "hello@example.org")
	p.fill("#qr-em-subject", "Greetings")
	if _, kind := p.waitStatus("#qr-gen-status"); kind != "ok" {
		t.Errorf("Email preset status kind = %q, want ok", kind)
	}

	// Failure paths: empty payload & oversized payload.
	p.click(`[data-qr-preset="text"]`)
	p.fill("#qr-text", "")
	if _, kind := p.waitStatus("#qr-gen-status"); kind != "error" {
		t.Errorf("empty payload status kind = %q, want error", kind)
	}
	p.set("#qr-text", strings.Repeat("X", 3100))
	if msg, kind := p.waitStatus("#qr-gen-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "exceeding") {
		t.Errorf("oversized payload status = %q (%s), want error", msg, kind)
	}

	// Switch to Read / Decode tab and round-trip the generated PNG offline!
	p.click("#qr-tab-read-tab")
	qrFile := tempFile(t, "generated-qr.png", pngBytes)
	p.choose("#qr-dropzone", qrFile)
	p.wait("QR decoded", `() => !document.querySelector('#qr-read-result').hidden`)
	if got := p.value("#qr-read-output"); got != payload {
		t.Errorf("decoded QR payload = %q, want %q", got, payload)
	}
	if _, kind := p.status("#qr-read-status"); kind != "ok" {
		t.Errorf("read status kind = %q, want ok", kind)
	}

	// Also verify Go engine agrees on the payload's type description.
	if kind := qrcode.DescribePayload(payload); kind != "URL" {
		t.Errorf("DescribePayload = %q, want URL", kind)
	}

	// Failure path on Read tab: non-QR blank PNG.
	blankImg := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			blankImg.SetRGBA(x, y, color.RGBA{180, 180, 180, 255})
		}
	}
	var blankBuf bytes.Buffer
	if err := png.Encode(&blankBuf, blankImg); err != nil {
		t.Fatal(err)
	}
	nonQRFile := tempFile(t, "blank.png", blankBuf.Bytes())
	p.choose("#qr-dropzone", nonQRFile)
	if msg, kind := p.waitStatus("#qr-read-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "no readable qr") {
		t.Errorf("non-QR status = %q (%s), want error", msg, kind)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("qr-code loaded WASM unexpectedly: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestEnvCompare(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/env-compare/")

	// Load built-in sample and verify secret masking is ON by default.
	p.click("#ec-sample")
	p.wait("env table rendered", `() => document.querySelectorAll('#ec-output tbody tr').length > 0`)

	maskedTable := p.text("#ec-output")
	if strings.Contains(maskedTable, "s3cr3t") || strings.Contains(maskedTable, "replace-with-strong-secret") {
		t.Errorf("secret values leaked while mask toggle is ON: %q", maskedTable)
	}
	if !strings.Contains(maskedTable, "••••••••") {
		t.Errorf("expected masked bullet placeholder in output: %q", maskedTable)
	}

	// Unmask secrets and verify real values appear.
	p.click("#ec-mask")
	p.wait("unmasked values shown", `() => document.querySelector('#ec-output').textContent.includes('s3cr3t')`)

	// Re-mask before exporting missing keys template.
	p.click("#ec-mask")
	p.wait("remasked values", `() => !document.querySelector('#ec-output').textContent.includes('s3cr3t')`)

	// Filter to Missing keys only (REDIS_URL, JWT_SECRET, SMTP_HOST).
	p.click(`[data-env-filter="missing"]`)
	var missingRows int
	p.run(&missingRows, `() => document.querySelectorAll('#ec-output tbody tr').length`)
	if missingRows != 3 {
		t.Errorf("missing filter rows = %d, want 3", missingRows)
	}

	// Download missing keys as .env template (safe empty values by default).
	dlName, dlBytes := p.download(func() { p.click("#ec-download-missing") })
	if dlName != "missing.env" {
		t.Errorf("downloaded filename = %q, want missing.env", dlName)
	}
	tmpl := string(dlBytes)
	if !strings.Contains(tmpl, "REDIS_URL=\n") || !strings.Contains(tmpl, "JWT_SECRET=\n") || strings.Contains(tmpl, "replace-with-strong-secret") {
		t.Errorf("unexpected missing.env template: %q", tmpl)
	}

	// Malformed lines, unclosed quotes, and duplicate keys trigger diagnostics.
	leftBad := "DUP=1\nMALFORMED_LINE\nDUP=2\nUNCLOSED=\"abc"
	rightOK := "DUP=2\nEXTRA_ONLY=yes\n"
	p.fill("#ec-left", leftBad)
	p.fill("#ec-right", rightOK)
	p.wait("diagnostics visible", `() => !document.querySelector('#ec-issues-panel').hidden`)

	issuesText := strings.ToLower(p.text("#ec-issues-list"))
	for _, want := range []string{"missing '='", "duplicate key", "unclosed"} {
		if !strings.Contains(issuesText, want) {
			t.Errorf("diagnostics %q missing %q", issuesText, want)
		}
	}
	if _, kind := p.status("#ec-status"); kind != "warn" {
		t.Errorf("diagnostics status kind = %q, want warn", kind)
	}
	// Cross-check with Go engine.
	cmp := envcmp.Compare(leftBad, rightOK, envcmp.Options{})
	if cmp.Stats.LeftIssues != 3 || cmp.Stats.Extra != 1 {
		t.Errorf("unexpected Go envcmp stats: %+v", cmp.Stats)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("env-compare loaded WASM unexpectedly: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestSQLFormatter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/sql-formatter/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)

	// Load default CTE sample and verify Go parity.
	p.click("#sf-load-sample")
	p.wait("formatted sql", `() => document.querySelector('#sf-output').value.includes('WITH active_orders AS')`)
	wantFmt, err := sqlfmt.Process(sqlfmt.Samples()[0].SQL, sqlfmt.Options{Dialect: "standard", Mode: "format", KeywordCase: "upper", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.value("#sf-output"); got != wantFmt.Output {
		t.Errorf("formatted SQL mismatch:\ngot:\n%s\nwant:\n%s", got, wantFmt.Output)
	}

	// Switch to Minify + lowercase keywords.
	p.set("#sf-mode", "minify")
	p.set("#sf-case", "lower")
	wantMin, err := sqlfmt.Process(sqlfmt.Samples()[0].SQL, sqlfmt.Options{Dialect: "standard", Mode: "minify", KeywordCase: "lower"})
	if err != nil {
		t.Fatal(err)
	}
	p.wait("minified sql", `(want) => document.querySelector('#sf-output').value === want`, wantMin.Output)

	// Copy output.
	p.click(`[data-copy-target="sf-output"]`)
	var copied []string
	p.run(&copied, `() => window.__copied`)
	if len(copied) == 0 || copied[len(copied)-1] != wantMin.Output {
		t.Errorf("copied = %v, want %q", copied, wantMin.Output)
	}

	// PostgreSQL dollar-quoted sample preserves dollar quotes and casts.
	p.set("#sf-mode", "format")
	p.set("#sf-case", "upper")
	p.set("#sf-sample-select", "pg-dollar")
	p.click("#sf-load-sample")
	p.wait("pg dollar quote", `() => document.querySelector('#sf-output').value.includes('$$contains')`)

	// Failure path: unclosed quote produces clear error diagnostic.
	p.fill("#sf-input", "SELECT 'unclosed string")
	text, kind := p.waitStatus("#sf-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "unclosed single-quoted") {
		t.Errorf("unclosed quote status = %q (%s)", text, kind)
	}

	// Failure path: unmatched parenthesis.
	p.fill("#sf-input", "SELECT (1 + 2")
	text, kind = p.waitStatus("#sf-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "unclosed parenthesis") {
		t.Errorf("unclosed paren status = %q (%s)", text, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
	if len(p.wasmCalls()) != 0 {
		t.Errorf("sql-formatter should not load wasm, got %v", p.wasmCalls())
	}
}

func TestCodeFormatter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/code-formatter/")

	// HTML sample beautify + minify preserves <pre>, calc(), regex and template literals.
	p.click("#cf-sample")
	p.wait("beautified html", `() => document.querySelector('#cf-output').value.includes('<pre>  line 1')`)
	p.set("#cf-mode", "minify")
	p.wait("minified html", `() => document.querySelector('#cf-output').value.includes('calc(100% - 2rem)')`)
	if got := p.value("#cf-output"); strings.Contains(got, "<!-- hero -->") {
		t.Errorf("HTML comment was not stripped: %s", got)
	}
	if !strings.Contains(p.text("#cf-saved"), "saved") {
		t.Errorf("byte savings not shown: %q", p.text("#cf-saved"))
	}

	// CSS tab: calc() operators never mangled.
	p.click("#cf-lang-css")
	p.click("#cf-sample")
	wantCSS, err := codefmt.Process(codefmt.Samples()[1].Code, codefmt.Options{Language: "css", Mode: "minify", Indent: "2"})
	if err != nil {
		t.Fatal(err)
	}
	p.wait("minified css", `(want) => document.querySelector('#cf-output').value === want`, wantCSS.Output)

	// JS tab: beautify and error on unclosed regex.
	p.click("#cf-lang-js")
	p.set("#cf-mode", "beautify")
	p.set("#cf-indent", "4")
	p.click("#cf-sample")
	p.wait("beautified js", `() => document.querySelector('#cf-output').value.includes('const pattern = /^[a-z0-9_/-]+$/i;')`)

	p.fill("#cf-input", "const r = /unclosed")
	text, kind := p.waitStatus("#cf-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "regular expression") {
		t.Errorf("unclosed regex status = %q (%s)", text, kind)
	}

	// CSS error path: unclosed block.
	p.click("#cf-lang-css")
	p.fill("#cf-input", ".box { color: red;")
	text, kind = p.waitStatus("#cf-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "unclosed '{'") {
		t.Errorf("unclosed css block status = %q (%s)", text, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestHTMLJSX(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/html-jsx/")

	// Load HTML sample and verify HTML -> JSX conversion.
	p.click("#hj-sample")
	wantJSX, err := htmljsx.Convert(htmljsx.SampleHTML(), htmljsx.Options{Direction: htmljsx.DirHTMLToJSX})
	if err != nil {
		t.Fatal(err)
	}
	p.wait("jsx output", `(want) => document.querySelector('#hj-output').value === want`, wantJSX.Output)

	// Wrap in React component.
	p.click("#hj-wrap")
	p.fill("#hj-component-name", "UserCard")
	p.wait("component wrapper", `() => document.querySelector('#hj-output').value.includes('export default function UserCard()')`)

	// Unwrap and swap back to JSX -> HTML.
	p.click("#hj-wrap")
	p.wait("unwrapped jsx", `(want) => document.querySelector('#hj-output').value === want`, wantJSX.Output)
	p.click("#hj-swap")
	p.wait("html roundtrip", `() => document.querySelector('#hj-output').value.includes('class="card"') && document.querySelector('#hj-output').value.includes('<!-- Profile card -->')`)

	// Failure path: mismatched tags.
	p.set("#hj-direction", htmljsx.DirHTMLToJSX)
	p.fill("#hj-input", "<div><span>broken</div>")
	text, kind := p.waitStatus("#hj-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "mismatched closing tag") {
		t.Errorf("mismatched tag status = %q (%s)", text, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestBinaryDecoder(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/binary-decoder/")

	// Protobuf sample decode + field map + tree view.
	p.click("#bd-proto-sample")
	p.wait("proto json", `() => document.querySelector('#bd-proto-json').value.includes('"service": "libreutils"')`)
	if tree := p.text("#bd-proto-tree"); !strings.Contains(tree, "sint64 (zigzag): -42") || !strings.Contains(tree, "double: 3.14") {
		t.Errorf("proto tree missing expected decoded fields:\n%s", tree)
	}

	// Protobuf drop/upload binary file.
	sampleBytes, err := bindec.DecodeInputBytes(bindec.SampleProtobufHex(), "hex")
	if err != nil {
		t.Fatal(err)
	}
	pbFile := tempFile(t, "sample.pb", sampleBytes)
	p.choose("#bd-proto-drop", pbFile)
	p.wait("uploaded proto", `() => document.querySelector('#bd-proto-json').value.includes('"libreutils"')`)

	// Protobuf failure path: invalid wire byte with offset.
	p.fill("#bd-proto-input", "08 80")
	text, kind := p.waitStatus("#bd-proto-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "byte offset 2") {
		t.Errorf("truncated varint status = %q (%s)", text, kind)
	}

	// Switch to MessagePack tab: decode sample.
	p.click("#bd-tab-msgpack-tab")
	p.click("#bd-mp-sample")
	p.wait("msgpack json", `() => document.querySelector('#bd-mp-json-out').value.includes('"service": "libreutils"')`)

	// MessagePack decode failure: 0xc1 never used.
	p.fill("#bd-mp-input", "91 c1")
	text, kind = p.waitStatus("#bd-mp-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "byte offset 1") {
		t.Errorf("msgpack 0xc1 status = %q (%s)", text, kind)
	}

	// MessagePack Encode (JSON -> MessagePack) + download .msgpack.
	p.set("#bd-mp-mode", "encode")
	p.click("#bd-mp-sample")
	wantEnc, err := bindec.EncodeJSONToMsgPack(bindec.SampleMsgPackJSON())
	if err != nil {
		t.Fatal(err)
	}
	p.wait("msgpack encoded hex", `(want) => document.querySelector('#bd-mp-hex-out').value === want`, wantEnc.Hex)
	if got := p.value("#bd-mp-b64-out"); got != wantEnc.Base64 {
		t.Errorf("msgpack base64 = %q, want %q", got, wantEnc.Base64)
	}
	name, downloaded := p.download(func() { p.click("#bd-mp-download") })
	if name != "payload.msgpack" || !bytes.Equal(downloaded, wantEnc.Bytes) {
		t.Errorf("downloaded %q (%d bytes), want payload.msgpack (%d bytes)", name, len(downloaded), len(wantEnc.Bytes))
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestGlobTester(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/glob-tester/")

	// Standard Glob preset: Node / Web repo.
	p.click("#gt-preset-node-web")
	p.wait("node preset results", `() => document.querySelector('#gt-stat-total').textContent === '7'`)
	if p.text("#gt-stat-matched") != "4" || p.text("#gt-stat-ignored") != "1" {
		t.Errorf("node preset stats: matched=%s ignored=%s", p.text("#gt-stat-matched"), p.text("#gt-stat-ignored"))
	}

	// .gitignore preset.
	p.click("#gt-preset-gitignore")
	p.wait("gitignore preset", `() => document.querySelector('#gt-mode').value === 'gitignore' && document.querySelector('#gt-stat-reincluded').textContent === '1'`)
	resultsText := p.text("#gt-results")
	if !strings.Contains(resultsText, "Ignored by rule #2 (dist/)") || !strings.Contains(resultsText, "Re-included by rule #4 (!important.log)") {
		t.Errorf("gitignore explanation missing:\n%s", resultsText)
	}

	// Failure path: unclosed character class.
	p.set("#gt-mode", globtool.ModeGlob)
	p.fill("#gt-patterns", "src/[abc")
	text, kind := p.waitStatus("#gt-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "unclosed character class") {
		t.Errorf("unclosed bracket status = %q (%s)", text, kind)
	}

	// Failure path: unclosed brace.
	p.fill("#gt-patterns", "src/{a,b")
	text, kind = p.waitStatus("#gt-status")
	if kind != "error" || !strings.Contains(strings.ToLower(text), "unclosed brace") {
		t.Errorf("unclosed brace status = %q (%s)", text, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func makeTriColorPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			switch {
			case x < w/3:
				img.SetRGBA(x, y, color.RGBA{220, 40, 30, 255})
			case x < 2*w/3:
				img.SetRGBA(x, y, color.RGBA{30, 120, 220, 255})
			default:
				img.SetRGBA(x, y, color.RGBA{40, 180, 90, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestColorStudio(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/color-studio/")

	// Convert tab: verify bidirectional conversion matches pure-Go colortool.
	wantColor, err := colortool.Parse("#1d5fa7")
	if err != nil {
		t.Fatal(err)
	}
	wantFmt := colortool.FormatAll(wantColor)
	p.fill("#clr-input", "#1d5fa7")
	p.wait("converted formats", `() => document.querySelector('#clr-fmt-hex').value === '#1d5fa7'`)
	if got := p.value("#clr-fmt-rgb"); got != wantFmt.RGB {
		t.Errorf("RGB = %q, want %q", got, wantFmt.RGB)
	}
	if got := p.value("#clr-fmt-oklch"); got != wantFmt.OKLCH {
		t.Errorf("OKLCH = %q, want %q", got, wantFmt.OKLCH)
	}
	if got := p.value("#clr-fmt-cmyk"); got != wantFmt.CMYK {
		t.Errorf("CMYK = %q, want %q", got, wantFmt.CMYK)
	}

	// Clicking a ramp swatch selects it.
	var rampCount int
	p.run(&rampCount, `() => document.querySelectorAll('#clr-ramp .clr-swatch-btn').length`)
	if rampCount != 9 {
		t.Errorf("expected 9 ramp swatches, got %d", rampCount)
	}
	p.click("#clr-ramp .clr-swatch-btn")

	// Malformed color reports clear error.
	p.fill("#clr-input", "#zzzzzz")
	if msg, kind := p.status("#clr-convert-status"); kind != "error" || msg == "" {
		t.Errorf("invalid color status = %q (%s), want error", msg, kind)
	}

	// WCAG Contrast tab.
	p.click("#clr-tab-contrast-tab")
	p.fill("#clr-fg", "#000000")
	p.fill("#clr-bg", "#ffffff")
	if got := p.text("#clr-ratio"); got != "21.00:1" {
		t.Errorf("black/white ratio = %q, want 21.00:1", got)
	}
	if got := p.text("#clr-aa-normal"); got != "Pass" {
		t.Errorf("AA normal = %q, want Pass", got)
	}

	// Low-contrast pair triggers accessible suggestion.
	p.fill("#clr-fg", "#aaaaaa")
	if got := p.text("#clr-aa-normal"); got != "Fail" {
		t.Errorf("low-contrast AA normal = %q, want Fail", got)
	}
	if !p.visible("#clr-apply-suggest") {
		t.Fatal("expected accessible suggestion button to be visible")
	}
	p.click("#clr-apply-suggest")
	if got := p.text("#clr-aa-normal"); got != "Pass" {
		t.Errorf("after applying suggestion, AA normal = %q, want Pass", got)
	}
	beforeFG := p.value("#clr-fg")
	beforeBG := p.value("#clr-bg")
	p.click("#clr-swap")
	if p.value("#clr-fg") != beforeBG || p.value("#clr-bg") != beforeFG {
		t.Errorf("swap failed: fg=%q bg=%q", p.value("#clr-fg"), p.value("#clr-bg"))
	}
	p.fill("#clr-fg", "not-a-color")
	if msg, kind := p.status("#clr-contrast-status"); kind != "error" || msg == "" {
		t.Errorf("invalid contrast color status = %q (%s), want error", msg, kind)
	}

	// Image Palette tab: happy path + non-image failure path.
	p.click("#clr-tab-palette-tab")
	imgPath := tempFile(t, "tri.png", makeTriColorPNG(t, 90, 60))
	p.choose("#clr-dropzone", imgPath)
	p.wait("palette extraction", `() => document.querySelectorAll('#clr-palette-grid .clr-pal-card').length >= 3`)
	if css := p.value("#clr-palette-css"); !strings.Contains(css, "--palette-1:") {
		t.Errorf("missing CSS variables: %q", css)
	}
	badPath := tempFile(t, "notes.txt", []byte("plain text, not an image"))
	p.choose("#clr-dropzone", badPath)
	if msg, kind := p.waitStatus("#clr-palette-status"); kind != "error" || msg == "" {
		t.Errorf("non-image upload status = %q (%s), want error", msg, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("color-studio has %d elements with inline style attribute", styled)
	}
}

func TestSVGOptimizer(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/svg-optimizer/")

	// Load sample SVG and verify optimization + safe blob preview.
	p.click("#svg-sample")
	p.wait("optimized output", `() => document.querySelector('#svg-output').value.startsWith('<svg')`)
	out := p.value("#svg-output")
	for _, stripped := range []string{"<?xml", "<!--", "inkscape", "<metadata", "<defs"} {
		if strings.Contains(out, stripped) {
			t.Errorf("optimized SVG still contains %q", stripped)
		}
	}
	if !p.visible("#svg-stats") || !strings.Contains(p.text("#svg-saved"), "Saved:") {
		t.Errorf("expected byte savings readout, got %q", p.text("#svg-saved"))
	}
	var previewInfo struct {
		Src       string `json:"src"`
		InlineSVG int    `json:"inlineSvg"`
		Colors    int    `json:"colors"`
	}
	p.run(&previewInfo, `() => ({
		src: document.querySelector('#svg-preview-img').getAttribute('src') || '',
		inlineSvg: document.querySelectorAll('#svg-preview-frame svg').length,
		colors: document.querySelectorAll('#svg-colors-list .svg-color-row').length,
	})`)
	if !strings.HasPrefix(previewInfo.Src, "blob:") || previewInfo.InlineSVG != 0 {
		t.Errorf("SVG preview must use blob: img with zero inline SVG: %+v", previewInfo)
	}
	if previewInfo.Colors < 2 {
		t.Errorf("expected extracted colors, got %d", previewInfo.Colors)
	}

	// Remove width/height keeping viewBox.
	p.click("#svg-opt-dims")
	outNoDims := p.value("#svg-output")
	if strings.Contains(outNoDims, `width="128"`) || !strings.Contains(outNoDims, `viewBox="0 0 128 128"`) {
		t.Errorf("remove dimensions failed: %s", outNoDims)
	}

	// Switch to currentColor.
	p.click("#svg-current-color")
	if !strings.Contains(p.value("#svg-output"), `currentColor`) {
		t.Errorf("expected currentColor in output: %s", p.value("#svg-output"))
	}
	p.click("#svg-recolor-reset")

	// Download optimized .svg.
	name, data := p.download(func() { p.click("#svg-download") })
	if !strings.HasSuffix(name, ".svg") || !bytes.HasPrefix(data, []byte("<svg")) {
		t.Errorf("downloaded %q (%d bytes), want valid .svg", name, len(data))
	}

	// Failure path: invalid XML / non-SVG.
	p.fill("#svg-input", "<div>not an svg</div>")
	if msg, kind := p.status("#svg-status"); kind != "error" || msg == "" {
		t.Errorf("non-SVG input status = %q (%s), want error", msg, kind)
	}
	if p.value("#svg-output") != "" {
		t.Error("expected empty output on invalid SVG")
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("svg-optimizer has %d elements with inline style attribute", styled)
	}
}

func TestFaviconGenerator(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/favicon-generator/")

	// Default monogram generates all 7 files.
	p.wait("generated files", `() => document.querySelectorAll('#fav-files-body tr').length === 7`)
	if tags := p.value("#fav-html-tags"); !strings.Contains(tags, `rel="apple-touch-icon"`) || !strings.Contains(tags, `favicon.ico`) {
		t.Errorf("unexpected HTML tags: %q", tags)
	}

	// Edit monogram and shape, then download ZIP bundle and inspect contents.
	p.fill("#fav-text", "AB")
	p.set("#fav-shape", "circle")
	p.fill("#fav-app-name", "Design Studio")
	p.wait("rebuilt bundle", `() => !document.querySelector('#fav-download-zip').disabled && document.querySelector('#fav-status').textContent.includes('7 favicon files')`)

	zipName, zipBytes := p.download(func() { p.click("#fav-download-zip") })
	if zipName != "favicon-bundle.zip" {
		t.Errorf("download name = %q, want favicon-bundle.zip", zipName)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("downloaded ZIP invalid: %v", err)
	}
	gotFiles := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		gotFiles[f.Name] = b
	}
	for _, wantName := range []string{
		"favicon.ico", "favicon-16x16.png", "favicon-32x32.png",
		"apple-touch-icon.png", "android-chrome-192x192.png", "android-chrome-512x512.png", "site.webmanifest",
	} {
		if len(gotFiles[wantName]) == 0 {
			t.Errorf("ZIP missing %s", wantName)
		}
	}
	// Verify multi-size ICO has 3 PNG frames (16, 32, 48).
	ico := gotFiles["favicon.ico"]
	if len(ico) < 6+3*16 || binary.LittleEndian.Uint16(ico[4:6]) != 3 {
		t.Fatalf("favicon.ico does not have 3 frames (len=%d)", len(ico))
	}
	for i, side := range []int{16, 32, 48} {
		off := 6 + i*16
		size := binary.LittleEndian.Uint32(ico[off+8 : off+12])
		imgOff := binary.LittleEndian.Uint32(ico[off+12 : off+16])
		cfg, err := png.DecodeConfig(bytes.NewReader(ico[imgOff : imgOff+size]))
		if err != nil || cfg.Width != side || cfg.Height != side {
			t.Errorf("ICO frame %d = %+v (err=%v), want %dx%d PNG", i, cfg, err, side, side)
		}
	}
	// Verify PNG sizes and manifest JSON.
	for name, side := range map[string]int{"apple-touch-icon.png": 180, "android-chrome-512x512.png": 512} {
		cfg, err := png.DecodeConfig(bytes.NewReader(gotFiles[name]))
		if err != nil || cfg.Width != side || cfg.Height != side {
			t.Errorf("%s = %+v (err=%v), want %dx%d", name, cfg, err, side, side)
		}
	}
	var manifest map[string]any
	if err := json.Unmarshal(gotFiles["site.webmanifest"], &manifest); err != nil || manifest["name"] != "Design Studio" {
		t.Errorf("unexpected site.webmanifest: %s (%v)", gotFiles["site.webmanifest"], err)
	}

	// Failure path: empty monogram shows error.
	p.fill("#fav-text", "")
	if msg, kind := p.status("#fav-status"); kind != "error" || msg == "" {
		t.Errorf("empty monogram status = %q (%s), want error", msg, kind)
	}

	// Upload tab: valid PNG + invalid file failure path.
	p.click("#fav-tab-upload-tab")
	imgPath := tempFile(t, "logo.png", makeTriColorPNG(t, 128, 128))
	p.choose("#fav-dropzone", imgPath)
	p.wait("uploaded favicon bundle", `() => document.querySelectorAll('#fav-files-body tr').length === 7`)

	badImg := tempFile(t, "broken.txt", []byte("not an image"))
	p.choose("#fav-dropzone", badImg)
	if msg, kind := p.waitStatus("#fav-status"); kind != "error" || msg == "" {
		t.Errorf("invalid upload status = %q (%s), want error", msg, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("favicon-generator has %d elements with inline style attribute", styled)
	}
}

func TestOGPreview(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/og-preview/")

	// Default sample renders cards and generated HTML with zero warnings.
	if got := p.text("#og-gen-host"); got != "LIBREUTILS.ORG" {
		t.Errorf("generic host = %q, want LIBREUTILS.ORG", got)
	}
	if !p.visible("#og-warnings-ok") {
		t.Error("expected all-checks-passed notice for default sample")
	}
	if html := p.value("#og-generated"); !strings.Contains(html, `property="og:title"`) || !strings.Contains(html, `name="twitter:card"`) {
		t.Errorf("unexpected generated HTML: %q", html)
	}

	// Exceeding title budget and entering relative URL shows warnings.
	p.fill("#og-title", strings.Repeat("Long title ", 7))
	p.fill("#og-url", "/relative-only")
	var budgetState string
	p.run(&budgetState, `() => document.querySelector('#og-title-budget').dataset.state`)
	if budgetState != "over" {
		t.Errorf("title budget state = %q, want over", budgetState)
	}
	var warnCount int
	p.run(&warnCount, `() => document.querySelectorAll('#og-warnings .og-warn-item').length`)
	if warnCount < 2 {
		t.Errorf("expected at least 2 warnings, got %d", warnCount)
	}

	// Drop local preview image (zero external fetches).
	coverPath := tempFile(t, "cover.png", makeTriColorPNG(t, 120, 63))
	p.choose("#og-img-dropzone", coverPath)
	var imgSrc string
	p.run(&imgSrc, `() => document.querySelector('#og-img-generic').getAttribute('src') || ''`)
	if !strings.HasPrefix(imgSrc, "blob:") {
		t.Errorf("expected blob: local preview image, got %q", imgSrc)
	}

	// Paste HTML <head> tab: happy path + failure path.
	p.click("#og-tab-import-tab")
	p.fill("#og-html-input", `<meta property="og:title" content="Parsed &amp; Verified"><meta property="og:description" content="Imported cleanly"><meta property="og:url" content="https://parsed.example/post"><meta property="og:image" content="https://parsed.example/og.png"><meta name="twitter:card" content="summary">`)
	p.click("#og-parse-btn")
	if got := p.text("#og-gen-title"); got != "Parsed & Verified" {
		t.Errorf("parsed title = %q, want Parsed & Verified", got)
	}
	p.fill("#og-html-input", "<div>no meta tags here</div>")
	p.click("#og-parse-btn")
	if msg, kind := p.status("#og-parse-status"); kind != "error" || msg == "" {
		t.Errorf("invalid HTML parse status = %q (%s), want error", msg, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("og-preview has %d elements with inline style attribute", styled)
	}
}

func TestCSSEffects(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/css-effects/")

	// Box Shadow tab: presets, add layer, backdrop toggle, and invalid hex error.
	if css := p.value("#fx-shadow-css"); !strings.Contains(css, "box-shadow:") {
		t.Errorf("unexpected initial shadow CSS: %q", css)
	}
	p.click("#fx-shadow-add")
	var layerCount int
	p.run(&layerCount, `() => document.querySelectorAll('#fx-shadow-layers .fx-item-card').length`)
	if layerCount != 3 {
		t.Errorf("expected 3 shadow layers after Add, got %d", layerCount)
	}
	p.click("#fx-shadow-preset-brutal")
	if css := p.value("#fx-shadow-css"); css != "box-shadow: 8px 8px 0 0 #141517;" {
		t.Errorf("brutal preset CSS = %q", css)
	}
	p.click("#fx-shadow-preset-inset")
	if css := p.value("#fx-shadow-css"); !strings.Contains(css, "inset ") {
		t.Errorf("inset preset missing inset keyword: %q", css)
	}
	p.click("#fx-shadow-surface")
	p.fill("#fx-shadow-layers .fx-hex-input", "#zzzzzz")
	if msg, kind := p.status("#fx-shadow-status"); kind != "error" || msg == "" {
		t.Errorf("invalid shadow hex status = %q (%s), want error", msg, kind)
	}

	// CSS Gradient tab: linear, radial, conic, add stop, reverse, invalid position.
	p.click("#fx-tab-gradient-tab")
	if css := p.value("#fx-grad-css"); !strings.Contains(css, "background-color:") || !strings.Contains(css, "linear-gradient(") {
		t.Errorf("unexpected initial gradient CSS: %q", css)
	}
	p.set("#fx-grad-kind", "radial")
	if css := p.value("#fx-grad-css"); !strings.Contains(css, "radial-gradient(circle,") {
		t.Errorf("radial gradient CSS = %q", css)
	}
	p.set("#fx-grad-kind", "conic")
	if css := p.value("#fx-grad-css"); !strings.Contains(css, "conic-gradient(from ") {
		t.Errorf("conic gradient CSS = %q", css)
	}
	p.click("#fx-grad-add")
	var stopCount int
	p.run(&stopCount, `() => document.querySelectorAll('#fx-grad-stops .fx-stop-row').length`)
	if stopCount != 4 {
		t.Errorf("expected 4 stops after Add, got %d", stopCount)
	}
	p.click("#fx-grad-reverse")
	p.fill("#fx-grad-stops .fx-num-input", "150")
	if msg, kind := p.status("#fx-grad-status"); kind != "error" || msg == "" {
		t.Errorf("invalid stop position status = %q (%s), want error", msg, kind)
	}

	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("css-effects has %d elements with inline style attribute", styled)
	}
}

func TestLineToolkit(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/line-toolkit/")

	// Load sample text and check before/after stats.
	p.click("#lt-sample")
	p.wait("sample loaded", `() => document.querySelector('#lt-stat-in').textContent === '11'`)
	if got := p.text("#lt-stat-out"); got != "11" {
		t.Errorf("initial output lines = %q, want 11", got)
	}

	// Quick preset: natural numeric sort + case-insensitive deduplicate + trim + remove blanks.
	p.click(`[data-preset="sort-dedup"]`)
	p.wait("sort-dedup preset", `() => document.querySelector('#lt-stat-out').textContent === '6'`)
	gotOut := p.value("#lt-output")
	wantOut := strings.Join([]string{
		"cache-3.example.com",
		"server-1.example.com",
		"server-2.example.com",
		"server-10.example.com",
		"worker-4.example.com",
		"worker-12.example.com",
	}, "\n")
	if gotOut != wantOut {
		t.Errorf("sort-dedup output:\ngot:  %q\nwant: %q", gotOut, wantOut)
	}
	if delta := p.text("#lt-stat-delta"); delta != "-5" {
		t.Errorf("delta = %q, want -5", delta)
	}

	// Frequency count preset (uniq -c style).
	p.click(`[data-preset="frequency"]`)
	p.wait("frequency preset", `() => document.querySelector('#lt-output').value.startsWith('3  server-2.example.com')`)

	// Filter with regex (happy path).
	p.click("#lt-reset")
	p.set("#lt-trim", "both")
	p.click("#lt-remove-blank")
	p.set("#lt-filter-mode", "keep")
	p.click("#lt-filter-regex")
	p.fill("#lt-filter-pattern", `^worker-\d+`)
	p.wait("regex keep filter", `() => document.querySelector('#lt-stat-out').textContent === '2'`)
	if got := p.value("#lt-output"); got != "worker-12.example.com\nworker-4.example.com" {
		t.Errorf("regex filter output = %q", got)
	}

	// Failure path: invalid filter regex reports an error status and clears output.
	p.fill("#lt-filter-pattern", "[unclosed")
	if text, kind := p.waitStatus("#lt-status"); kind != "error" || !strings.Contains(strings.ToLower(text), "regex") {
		t.Errorf("invalid regex status = %q (%s), want error mentioning regex", text, kind)
	}
	if got := p.value("#lt-output"); got != "" {
		t.Errorf("output after invalid regex = %q, want empty", got)
	}

	// Split + trim + wrap + number + join.
	p.click("#lt-clear")
	p.fill("#lt-input", "alpha, beta, gamma")
	p.fill("#lt-split", ",")
	p.set("#lt-trim", "both")
	p.fill("#lt-prefix", "[")
	p.fill("#lt-suffix", "]")
	p.set("#lt-number-mode", "dot")
	p.click("#lt-join")
	p.fill("#lt-join-delim", " | ")
	p.wait("split/wrap/number/join", `() => document.querySelector('#lt-output').value === '1. [alpha] | 2. [beta] | 3. [gamma]'`)

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("unexpected WASM calls: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestUnicodeInspector(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/unicode-inspector/")

	// Empty state.
	if got := p.text("#uc-stat-cps"); got != "0" {
		t.Errorf("initial code points = %q, want 0", got)
	}
	if p.visible("#uc-banner") {
		t.Error("warning banner visible on empty input")
	}

	// Catalan, CJK, and emoji ZWJ sample.
	p.click(`[data-sample="mixed"]`)
	p.wait("mixed sample rendered", `() => document.querySelectorAll('#uc-chars-body tr').length > 10`)
	tableText := p.text("#uc-chars-body")
	for _, want := range []string{"U+1F680", "F0 9F 9A 80", "D83D DE80", "&#x1F680;", `\U0001F680`, `\u{1F680}`, "[ZWJ]", "Transport and Map Symbols"} {
		if !strings.Contains(tableText, want) {
			t.Errorf("table missing %q", want)
		}
	}

	// Trojan Source BiDi + BOM + ZWSP sample -> warning banner + Strip invisible chars.
	p.click(`[data-sample="hidden"]`)
	p.wait("hidden warning banner", `() => !document.querySelector('#uc-banner').hidden`)
	bannerText := p.text("#uc-banner")
	for _, want := range []string{"Trojan Source", "Byte Order Mark", "Zero-width"} {
		if !strings.Contains(strings.ToLower(bannerText), strings.ToLower(want)) {
			t.Errorf("warning banner missing %q: %q", want, bannerText)
		}
	}
	hiddenTable := p.text("#uc-chars-body")
	for _, pill := range []string{"[BOM]", "[ZWSP]", "[NBSP]", "[RLO]"} {
		if !strings.Contains(hiddenTable, pill) {
			t.Errorf("table missing pill %q", pill)
		}
	}

	p.click("#uc-strip")
	p.wait("invisible stripped", `() => document.querySelector('#uc-stat-inv').textContent === '0'`)
	if p.visible("#uc-banner") {
		t.Error("warning banner still visible after stripping invisible characters")
	}
	if text, kind := p.status("#uc-status"); kind != "ok" || !strings.Contains(text, "Stripped") {
		t.Errorf("strip status = %q (%s)", text, kind)
	}

	// Homoglyph + Normalization comparison tab.
	p.click(`[data-sample="norm"]`)
	p.wait("homoglyph detected", `() => document.querySelector('#uc-stat-homo').textContent === '1'`)
	if !p.visible("#uc-banner") || !strings.Contains(p.text("#uc-banner"), "homoglyph") {
		t.Errorf("expected homoglyph warning in banner: %q", p.text("#uc-banner"))
	}

	p.click("#uc-tab-norm-tab")
	p.wait("normalization cards visible", `() => document.querySelectorAll('#uc-norm-grid .uc-norm-card').length === 4`)
	normText := p.text("#uc-norm-grid")
	for _, want := range []string{"NFC", "NFD", "NFKC", "NFKD", "fi2"} {
		if !strings.Contains(normText, want) {
			t.Errorf("normalization grid missing %q: %q", want, normText)
		}
	}

	// Clear resets cleanly.
	p.click("#uc-clear")
	p.wait("cleared", `() => document.querySelector('#uc-stat-cps').textContent === '0'`)
	if p.visible("#uc-norm-grid") {
		t.Error("normalization grid still visible after clear")
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("unexpected WASM calls: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func TestEncodingConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/encoding-converter/")

	// File dropzone happy path: Windows-1252 with smart quotes, Euro, accented e, CRLF.
	dir := t.TempDir()
	win1252Path := filepath.Join(dir, "legacy.txt")
	win1252Bytes := []byte{0x93, 'C', 'a', 'f', 0xE9, 0x94, ' ', 0x80, '5', '\r', '\n', 'O', 'K', '\r', '\n'}
	if err := os.WriteFile(win1252Path, win1252Bytes, 0o600); err != nil {
		t.Fatal(err)
	}

	p.choose("#ec-dropzone", win1252Path)
	p.wait("file inspected", `() => !document.querySelector('#ec-results').hidden && document.querySelector('#ec-stat-encoding').textContent === 'Windows-1252'`)
	if eol := p.text("#ec-stat-eol"); eol != "CRLF" {
		t.Errorf("line endings = %q, want CRLF", eol)
	}
	// HTML textarea.value normalizes CRLF to LF for display; conversion reads the raw bytes.
	if preview := p.value("#ec-preview"); preview != "\u201CCaf\u00E9\u201D \u20AC5\nOK\n" {
		t.Errorf("decoded preview = %q", preview)
	}

	// Convert Windows-1252 CRLF -> UTF-8 LF and download.
	p.set("#ec-target-enc", "utf-8")
	p.set("#ec-target-eol", "lf")
	name, downloaded := p.download(func() { p.click("#ec-download") })
	if !strings.HasSuffix(name, "-utf-8.txt") {
		t.Errorf("download name = %q, want *-utf-8.txt", name)
	}
	wantUTF8 := "\u201CCaf\u00E9\u201D \u20AC5\nOK\n"
	if string(downloaded) != wantUTF8 {
		t.Errorf("downloaded UTF-8 = %q, want %q", string(downloaded), wantUTF8)
	}

	// Lossy conversion warning: UTF-8 BOM sample (contains Euro and Rocket) -> ISO-8859-1.
	p.click(`[data-sample="utf8bom"]`)
	p.wait("utf8bom sample", `() => document.querySelector('#ec-stat-bom').textContent === 'UTF-8 BOM'`)
	p.set("#ec-target-enc", "iso-8859-1")
	p.wait("lossy banner shown", `() => !document.querySelector('#ec-lossy-banner').hidden`)
	if banner := p.text("#ec-lossy-banner"); !strings.Contains(banner, "2 character(s)") || !strings.Contains(banner, "U+20AC") || !strings.Contains(banner, "U+1F680") {
		t.Errorf("lossy banner = %q", banner)
	}
	_, lossyOut := p.download(func() { p.click("#ec-download") })
	if !bytes.Contains(lossyOut, []byte("? ?")) {
		t.Errorf("expected '?' lossy replacements in ISO-8859-1 output: %q", string(lossyOut))
	}

	// Mojibake / invalid UTF-8 byte diagnostics.
	p.click(`[data-sample="mojibake"]`)
	p.wait("mojibake sample", `() => document.querySelector('#ec-stat-utf8').textContent.startsWith('Invalid')`)
	p.set("#ec-source-enc", "utf-8")
	p.wait("utf8 diagnostics rows", `() => document.querySelectorAll('#ec-diags-body tr').length >= 2`)
	var badBytes int
	p.run(&badBytes, `() => document.querySelectorAll('#ec-hex-dump .ec-byte-bad').length`)
	if badBytes < 2 {
		t.Errorf("highlighted bad bytes = %d, want >= 2", badBytes)
	}

	// Failure path: invalid hex input.
	p.click("#ec-tab-hex-tab")
	p.fill("#ec-hex-input", "ZZ 123")
	p.click("#ec-hex-load")
	if text, kind := p.waitStatus("#ec-status"); kind != "error" || !strings.Contains(strings.ToLower(text), "hex") {
		t.Errorf("invalid hex status = %q (%s), want hex error", text, kind)
	}
	if p.visible("#ec-results") {
		t.Error("results should be hidden after invalid hex error")
	}
	if got := p.value("#ec-preview"); got != "" {
		t.Errorf("the decoded preview still holds %q after an invalid hex load", got)
	}

	// Failure path: empty 0-byte file.
	p.click("#ec-hex-clear")
	p.click("#ec-tab-file-tab")
	emptyPath := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p.choose("#ec-dropzone", emptyPath)
	if text, kind := p.waitStatus("#ec-status"); kind != "error" || !strings.Contains(strings.ToLower(text), "empty") {
		t.Errorf("empty file status = %q (%s), want empty error", text, kind)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("unexpected WASM calls: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("%d elements carry a style attribute", styled)
	}
}

func noInlineStyles(p *page) {
	p.t.Helper()
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		p.t.Errorf("%d elements carry a style attribute", styled)
	}
}

// recordCopies makes the clipboard write into window.__copied, and returns
// a function that gives the last text written.
func recordCopies(p *page) func() string {
	p.t.Helper()
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', {
			value: { writeText: async (text) => { window.__copied.push(text); } },
			configurable: true,
		});
	}`)
	return func() string {
		p.t.Helper()
		p.wait("a copy", `() => window.__copied.length > 0`)
		var copied []string
		p.run(&copied, `() => window.__copied`)
		return copied[len(copied)-1]
	}
}

func TestCSSUnits(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/css-units/")
	lastCopied := recordCopies(p)
	out := func(unit string) string { return p.text("#cu-out-" + unit) }

	// The default context: 16px is 1rem, 12pt, 1in minus a third...
	if out("rem") != "1" || out("pt") != "12" || out("pc") != "1" || out("em") != "1" || out("percent") != "100" {
		t.Errorf("16px reads rem=%q pt=%q pc=%q em=%q percent=%q", out("rem"), out("pt"), out("pc"), out("em"), out("percent"))
	}

	// 1.5rem at the default root font is 24px and 18pt.
	p.fill("#cu-value", "1.5")
	p.set("#cu-unit", "rem")
	if out("px") != "24" || out("pt") != "18" || out("vw") != "1.6667" {
		t.Errorf("1.5rem reads px=%q pt=%q vw=%q", out("px"), out("pt"), out("vw"))
	}
	if p.attribute("#cu-row-rem", "data-source") != "true" || p.attribute("#cu-row-px", "data-source") != "false" {
		t.Error("the row of the unit that was typed is not marked")
	}
	if note := p.text("#cu-note"); !strings.Contains(note, "24px") {
		t.Errorf("the note says %q", note)
	}

	// The context changes the answer in both directions.
	p.fill("#cu-root", "10")
	if out("px") != "15" {
		t.Errorf("1.5rem with a 10px root is %spx", out("px"))
	}
	p.fill("#cu-root", "16")
	p.set("#cu-unit", "vw")
	p.fill("#cu-value", "50")
	if out("px") != "720" {
		t.Errorf("50vw is %spx at a 1440px viewport", out("px"))
	}
	p.click("#cu-row-px button")
	if got := lastCopied(); got != "720" {
		t.Errorf("copied %q", got)
	}

	// A bad number or context empties the results and says why.
	p.fill("#cu-value", "abc")
	if text, kind := p.status("#cu-status"); kind != "error" || !strings.Contains(text, "not a number") {
		t.Errorf("a bad value shows %q (%s)", text, kind)
	}
	if out("px") != "–" {
		t.Errorf("a bad value leaves %q in the results", out("px"))
	}
	p.fill("#cu-value", "10")
	p.fill("#cu-dpi", "0")
	if text, kind := p.status("#cu-status"); kind != "error" || !strings.Contains(text, "DPI") {
		t.Errorf("a zero DPI shows %q (%s)", text, kind)
	}
	p.click("#cu-reset")
	if p.value("#cu-dpi") != "96" {
		t.Errorf("reset left dpi %q", p.value("#cu-dpi"))
	}
	if text, _ := p.status("#cu-status"); text != "" {
		t.Errorf("reset left the message %q", text)
	}

	// The fluid clamp() tab.
	p.click("#cu-tab-clamp-tab")
	p.fill("#cu-cmin", "16")
	p.fill("#cu-cmax", "24")
	p.fill("#cu-cvmin", "320")
	p.fill("#cu-cvmax", "1280")
	if got := p.value("#cu-clamp-value"); got != "clamp(1rem, 0.8333rem + 0.8333vw, 1.5rem)" {
		t.Errorf("the rule is %q", got)
	}
	if got := p.value("#cu-clamp-rule"); got != "font-size: clamp(1rem, 0.8333rem + 0.8333vw, 1.5rem);" {
		t.Errorf("the declaration is %q", got)
	}
	var rows []string
	p.run(&rows, `() => Array.from(document.querySelectorAll('#cu-clamp-body > tr'), (tr) => tr.cells[0].textContent + '=' + tr.cells[1].textContent)`)
	if len(rows) != 6 || rows[0] != "320px=16px" || rows[5] != "1920px=24px" {
		t.Errorf("the preview is %v", rows)
	}
	p.click("button[data-copy-target='cu-clamp-value']")
	if got := lastCopied(); got != "clamp(1rem, 0.8333rem + 0.8333vw, 1.5rem)" {
		t.Errorf("copied %q", got)
	}
	p.fill("#cu-cmin", "30")
	if text, kind := p.status("#cu-clamp-status"); kind != "error" || !strings.Contains(text, "minimum font size") {
		t.Errorf("a minimum above the maximum shows %q (%s)", text, kind)
	}
	if p.value("#cu-clamp-value") != "" {
		t.Error("a bad range leaves a rule")
	}
	p.fill("#cu-cmin", "16")
	p.fill("#cu-cvmin", "2000")
	if text, kind := p.status("#cu-clamp-status"); kind != "error" || !strings.Contains(text, "viewport") {
		t.Errorf("a reversed viewport range shows %q (%s)", text, kind)
	}
	noInlineStyles(p)
}

func TestAspectRatio(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/aspect-ratio/")
	lastCopied := recordCopies(p)

	p.fill("#ar-width", "1920")
	p.fill("#ar-height", "1080")
	if p.text("#ar-ratio") != "16:9" || p.text("#ar-decimal") != "1.778" || p.text("#ar-orientation") != "Landscape" || p.text("#ar-gcd") != "120" {
		t.Errorf("1920×1080 reads %q %q %q %q", p.text("#ar-ratio"), p.text("#ar-decimal"), p.text("#ar-orientation"), p.text("#ar-gcd"))
	}
	if got := p.text("#ar-megapixels"); got != "2.074 MP" {
		t.Errorf("megapixels read %q", got)
	}
	if got := p.value("#ar-css"); got != "aspect-ratio: 16 / 9;" {
		t.Errorf("the CSS is %q", got)
	}
	if !strings.Contains(p.text("#ar-closest"), "16:9") {
		t.Errorf("the closest ratio is %q", p.text("#ar-closest"))
	}
	p.click("button[data-copy-target='ar-css']")
	if got := lastCopied(); got != "aspect-ratio: 16 / 9;" {
		t.Errorf("copied %q", got)
	}

	// The canvas is drawn, not empty.
	var drawn bool
	p.run(&drawn, `() => {
		const c = document.querySelector('#ar-canvas');
		const data = c.getContext('2d').getImageData(0, 0, c.width, c.height).data;
		return data.some((v, i) => i % 4 === 3 && v > 0);
	}`)
	if !drawn {
		t.Error("nothing is drawn on the canvas")
	}

	// A proportional resize in both directions.
	p.fill("#ar-new-width", "1280")
	if got := p.value("#ar-new-height"); got != "720" {
		t.Errorf("1280 wide gives %q high", got)
	}
	if !strings.Contains(p.text("#ar-resize-hint"), "exactly") {
		t.Errorf("the hint says %q", p.text("#ar-resize-hint"))
	}
	p.fill("#ar-new-height", "334")
	if got := p.value("#ar-new-width"); got != "594" {
		t.Errorf("334 high gives %q wide", got)
	}
	if !strings.Contains(p.text("#ar-resize-hint"), "rounded") {
		t.Errorf("the hint says %q", p.text("#ar-resize-hint"))
	}
	p.fill("#ar-new-width", "12.5")
	if text, kind := p.status("#ar-resize-status"); kind != "error" || !strings.Contains(text, "whole number") {
		t.Errorf("a fractional size shows %q (%s)", text, kind)
	}

	// Swap and presets.
	p.click("#ar-swap")
	if p.value("#ar-width") != "1080" || p.text("#ar-ratio") != "9:16" || p.text("#ar-orientation") != "Portrait" {
		t.Errorf("swap gives %q, %q", p.value("#ar-width"), p.text("#ar-ratio"))
	}
	p.click("#ar-preset-21-9")
	if p.value("#ar-width") != "2560" || p.value("#ar-height") != "1080" || p.text("#ar-ratio") != "64:27" {
		t.Errorf("the 21:9 preset gives %qx%q, %q", p.value("#ar-width"), p.value("#ar-height"), p.text("#ar-ratio"))
	}
	if !strings.Contains(p.text("#ar-closest"), "21:9") {
		t.Errorf("the closest ratio is %q", p.text("#ar-closest"))
	}
	p.click("#ar-preset-1-1")
	if p.text("#ar-orientation") != "Square" || p.value("#ar-css") != "aspect-ratio: 1 / 1;" {
		t.Errorf("the square preset gives %q, %q", p.text("#ar-orientation"), p.value("#ar-css"))
	}

	// Bad sizes are named.
	for _, c := range []struct{ width, height, want string }{
		{"0", "1080", "greater than zero"},
		{"abc", "1080", "not a number"},
		{"1920", "", "Enter the height"},
		{"1920.5", "1080", "whole number"},
		{"2000000", "1080", "at most"},
	} {
		p.fill("#ar-width", c.width)
		p.fill("#ar-height", c.height)
		if text, kind := p.status("#ar-status"); kind != "error" || !strings.Contains(text, c.want) {
			t.Errorf("%q×%q shows %q (%s), want %q", c.width, c.height, text, kind, c.want)
		}
		if p.text("#ar-ratio") != "–" || p.value("#ar-css") != "" {
			t.Errorf("%q×%q leaves results behind", c.width, c.height)
		}
	}
	noInlineStyles(p)
}

func TestHTTPHeaders(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/http-headers/")
	verdict := func() (text, state string) { return p.text("#hh-verdict"), p.attribute("#hh-verdict", "data-state") }
	problems := func() []string {
		var lines []string
		p.run(&lines, `() => Array.from(document.querySelectorAll('#hh-problems > li'), (li) => li.dataset.line + ': ' + li.textContent)`)
		return lines
	}

	// Nothing pasted yet.
	if text, state := verdict(); text != "Empty" || state != "empty" {
		t.Errorf("the page starts as %q (%s)", text, state)
	}
	if !p.visible("#hh-audit-note") || p.visible("#hh-audit") || p.visible("#hh-headers-box") {
		t.Error("the empty page shows results")
	}
	if text, kind := p.status("#hh-status"); kind != "info" || !strings.Contains(text, "Paste HTTP headers") {
		t.Errorf("the empty page says %q (%s)", text, kind)
	}

	// The hardened sample earns the top grade.
	p.click("#hh-sample-hardened")
	if text, state := verdict(); state != "ok" || !strings.Contains(text, "Grade A+, 100 of 100") {
		t.Errorf("the hardened sample reads %q (%s)", text, state)
	}
	if !p.visible("#hh-audit") || p.visible("#hh-audit-note") || !p.visible("#hh-headers-box") {
		t.Error("the audit and the explained headers are not shown")
	}
	var present, missing int
	p.run(&present, `() => document.querySelectorAll('#hh-present > li').length`)
	p.run(&missing, `() => document.querySelectorAll('#hh-missing > li').length`)
	if present != 7 || missing != 0 {
		t.Errorf("present %d, missing %d", present, missing)
	}
	var cspParts int
	p.run(&cspParts, `() => {
		const item = Array.from(document.querySelectorAll('#hh-headers > li')).find((li) => li.querySelector('.hh-header-name').textContent.toLowerCase() === 'content-security-policy');
		return item ? item.querySelectorAll('.hh-part').length : -1;
	}`)
	if cspParts < 3 {
		t.Errorf("the CSP is explained in %d parts", cspParts)
	}

	// The insecure sample fails, with findings marked bad and headers missing.
	p.click("#hh-sample-insecure")
	if text, state := verdict(); state != "bad" || !strings.Contains(text, "Grade F, 16 of 100") {
		t.Errorf("the insecure sample reads %q (%s)", text, state)
	}
	p.run(&missing, `() => document.querySelectorAll('#hh-missing > li').length`)
	var badFindings int
	p.run(&badFindings, `() => document.querySelectorAll('#hh-findings > li[data-level="bad"]').length`)
	if missing != 7 || badFindings == 0 {
		t.Errorf("missing %d, bad findings %d", missing, badFindings)
	}

	// The CORS sample is explained header by header.
	p.click("#hh-sample-cors")
	if text, _ := verdict(); !strings.Contains(text, "Grade F, 25 of 100") {
		t.Errorf("the CORS sample reads %q", text)
	}
	if count := p.text("#hh-count"); !strings.Contains(count, "headers") {
		t.Errorf("the count reads %q", count)
	}

	// A malformed line is reported by its line number and the rest still read.
	p.fill("#hh-input", "HTTP/1.1 200 OK\nServer nginx\nContent-Type: text/html\nX-Content-Type-Options: nosniff\n")
	if list := problems(); len(list) != 1 || !strings.HasPrefix(list[0], "2: ") || !strings.Contains(list[0], "no colon") {
		t.Errorf("problems: %v", list)
	}
	if !p.visible("#hh-problems") || !strings.Contains(p.text("#hh-count"), "2 headers") {
		t.Errorf("the count reads %q", p.text("#hh-count"))
	}

	// Plain Name: Value lines are accepted, and so is a request.
	p.fill("#hh-input", "Cache-Control: max-age=60\nETag: \"abc\"")
	if !strings.HasPrefix(p.text("#hh-count"), "Headers.") {
		t.Errorf("plain lines read %q", p.text("#hh-count"))
	}
	p.fill("#hh-input", "GET /index.html HTTP/1.1\nHost: example.com\nAccept: text/html")
	if text, state := verdict(); state != "info" || !strings.Contains(text, "Request") {
		t.Errorf("a request reads %q (%s)", text, state)
	}

	// Input with no header at all, and clearing.
	p.fill("#hh-input", "just some words")
	if text, state := verdict(); state != "bad" || text != "No headers found" {
		t.Errorf("no headers reads %q (%s)", text, state)
	}
	p.click("#hh-clear")
	if p.value("#hh-input") != "" {
		t.Error("clear left the text")
	}
	if text, state := verdict(); text != "Empty" || state != "empty" {
		t.Errorf("after clear the page reads %q (%s)", text, state)
	}
	noInlineStyles(p)
}

func TestWordCounter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/word-counter/")
	lastCopied := recordCopies(p)
	tile := func(id string) string { return p.text("#wc-" + id) }
	state := func(key string) string { return p.attribute("#wc-limit-"+key+"-row", "data-state") }

	// Empty.
	if !p.visible("#wc-empty") || tile("words") != "0" || tile("chars") != "0" {
		t.Error("the page does not start empty")
	}
	if tile("flesch-label") != "Needs a sentence" {
		t.Errorf("the empty readability says %q", tile("flesch-label"))
	}
	if !p.visible("#wc-keywords-empty") || state("sms") != "ok" {
		t.Error("the empty keyword table or limit bars are wrong")
	}

	// Live metrics.
	p.fill("#wc-input", "Hello world. This is a test!\n\nSecond paragraph here.")
	for id, want := range map[string]string{
		"words": "9", "chars": "52", "chars-nospace": "43", "bytes": "52", "graphemes": "52",
		"sentences": "3", "paragraphs": "2", "lines": "3", "reading": "2 sec", "speaking": "4 sec",
		"flesch": "81.6", "flesch-label": "Easy", "grade": "2.6",
	} {
		if got := tile(id); got != want {
			t.Errorf("%s reads %q, want %q", id, got, want)
		}
	}
	if p.visible("#wc-empty") {
		t.Error("the empty state is shown with text")
	}

	// One token of 160,000 characters is counted, with no error and no stack overflow.
	p.fill("#wc-input", strings.Repeat("a", 160_000))
	if tile("words") != "1" || tile("chars") != "160000" {
		t.Errorf("a 160,000 character token reads %q words and %q characters", tile("words"), tile("chars"))
	}
	if text, kind := p.status("#wc-status"); text != "" || kind == "error" {
		t.Errorf("a long token left the message %q (%s)", text, kind)
	}

	// Bytes, graphemes and runes differ for non-ASCII text.
	p.fill("#wc-input", "café 👍🏽")
	if tile("bytes") != "14" || tile("graphemes") != "6" || tile("runes") != "7" {
		t.Errorf("bytes %q graphemes %q runes %q", tile("bytes"), tile("graphemes"), tile("runes"))
	}

	// Keywords, with and without the stop words.
	p.fill("#wc-input", "the apple and the pear and the apple tree")
	keywords := func() []string {
		var rows []string
		p.run(&rows, `() => Array.from(document.querySelectorAll('#wc-keywords-body > tr'), (tr) => tr.cells[1].textContent + ' ' + tr.cells[2].textContent)`)
		return rows
	}
	if got := keywords(); len(got) == 0 || got[0] != "apple 2" {
		t.Errorf("keywords with stop words hidden: %v", got)
	}
	p.click("#wc-stopwords")
	if got := keywords(); len(got) == 0 || got[0] != "the 3" {
		t.Errorf("keywords with stop words shown: %v", got)
	}
	p.click("#wc-stopwords")

	// The limit bars change state at 90% and over the limit.
	p.fill("#wc-input", strings.Repeat("a", 150))
	if state("sms") != "near" || state("x-post") != "ok" {
		t.Errorf("150 characters: sms %s, x-post %s", state("sms"), state("x-post"))
	}
	p.fill("#wc-input", strings.Repeat("a", 170))
	if state("sms") != "over" || state("meta-description") != "over" || state("x-post") != "ok" {
		t.Errorf("170 characters: sms %s, meta-description %s, x-post %s", state("sms"), state("meta-description"), state("x-post"))
	}
	if got := p.text("#wc-limit-sms-text"); got != "170 / 160" {
		t.Errorf("the SMS bar reads %q", got)
	}
	var bar struct{ Value, Max float64 }
	p.run(&bar, `() => { const b = document.querySelector('#wc-limit-sms'); return { value: b.value, max: b.max }; }`)
	if bar.Value != 160 || bar.Max != 160 {
		t.Errorf("the SMS bar is %v", bar)
	}

	// Sample, copy and clear.
	p.click("#wc-sample")
	if tile("words") == "0" || p.visible("#wc-empty") {
		t.Error("the sample did not load")
	}
	words := tile("words")
	p.click("#wc-copy")
	if got := lastCopied(); !strings.Contains(got, words) {
		t.Errorf("the summary %q does not give the %s words", got, words)
	}
	p.click("#wc-clear")
	if p.value("#wc-input") != "" || tile("words") != "0" || !p.visible("#wc-empty") {
		t.Error("clear did not reset the tool")
	}
	noInlineStyles(p)
}

func TestCaseConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/case-converter/")
	lastCopied := recordCopies(p)
	out := func(key string) string { return p.value("#cc-out-" + key) }
	warnings := func() []string {
		var list []string
		p.run(&list, `() => Array.from(document.querySelectorAll('#cc-warnings > li'), (li) => li.textContent)`)
		return list
	}

	// Empty.
	if !p.visible("#cc-empty") || out("slug") != "" {
		t.Error("the page does not start empty")
	}

	// A slug drops accents and punctuation.
	p.fill("#cc-input", "Café naïve!")
	if got := out("slug"); got != "cafe-naive" {
		t.Errorf("the slug is %q", got)
	}
	if p.visible("#cc-empty") {
		t.Error("the empty state is shown with text")
	}
	p.set("#cc-sep", "_")
	if got := out("slug"); got != "cafe_naive" {
		t.Errorf("the underscore slug is %q", got)
	}
	p.set("#cc-sep", "-")
	p.fill("#cc-max", "6")
	if got := out("slug"); got != "cafe-n" && got != "cafe" {
		t.Errorf("the short slug is %q", got)
	}
	p.fill("#cc-max", "")

	// Acronym boundaries, line by line.
	p.fill("#cc-input", "parseHTMLString\nuserID\ngetHTTPResponseCode")
	if got := out("snake"); got != "parse_html_string\nuser_id\nget_http_response_code" {
		t.Errorf("snake_case is %q", got)
	}
	for key, want := range map[string]string{
		"camel":     "parseHtmlString\nuserId\ngetHttpResponseCode",
		"pascal":    "ParseHtmlString\nUserId\nGetHttpResponseCode",
		"screaming": "PARSE_HTML_STRING\nUSER_ID\nGET_HTTP_RESPONSE_CODE",
		"kebab":     "parse-html-string\nuser-id\nget-http-response-code",
		"cobol":     "PARSE-HTML-STRING\nUSER-ID\nGET-HTTP-RESPONSE-CODE",
		"dot":       "parse.html.string\nuser.id\nget.http.response.code",
		"path":      "parse/html/string\nuser/id\nget/http/response/code",
		"title":     "Parse Html String\nUser Id\nGet Http Response Code",
		"sentence":  "Parse html string\nUser id\nGet http response code",
		"lower":     "parsehtmlstring\nuserid\ngethttpresponsecode",
		"upper":     "PARSEHTMLSTRING\nUSERID\nGETHTTPRESPONSECODE",
	} {
		if got := out(key); got != want {
			t.Errorf("%s is %q, want %q", key, got, want)
		}
	}

	// Copy an output.
	p.click("button[data-copy-target='cc-out-snake']")
	if got := lastCopied(); got != "parse_html_string\nuser_id\nget_http_response_code" {
		t.Errorf("copied %q", got)
	}

	// A slug that collapses to nothing warns.
	p.fill("#cc-input", "!!!")
	if list := warnings(); len(list) != 1 || !strings.Contains(list[0], "slug is empty") {
		t.Errorf("warnings: %v", list)
	}
	if !p.visible("#cc-warnings") {
		t.Error("the warning is hidden")
	}
	p.fill("#cc-input", "fine")
	if p.visible("#cc-warnings") {
		t.Error("the warning stays")
	}

	// A bad maximum length is reported.
	p.fill("#cc-max", "abc")
	if text, kind := p.status("#cc-status"); kind != "error" || !strings.Contains(text, "maximum length") {
		t.Errorf("a bad maximum shows %q (%s)", text, kind)
	}
	if out("slug") != "" {
		t.Error("a bad maximum leaves an output")
	}
	p.fill("#cc-max", "")
	if text, _ := p.status("#cc-status"); text != "" {
		t.Errorf("the message stays: %q", text)
	}

	// Sample and clear.
	p.click("#cc-sample")
	if !strings.HasPrefix(out("slug"), "cafe-naive-the-quick-brown-fox") {
		t.Errorf("the sample slug is %q", out("slug"))
	}
	p.click("#cc-clear")
	if p.value("#cc-input") != "" || out("slug") != "" || !p.visible("#cc-empty") {
		t.Error("clear did not reset the tool")
	}
	noInlineStyles(p)
}

func TestASCIIArt(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/ascii-art/")

	// Initial render matches Go engine.
	wantInit, err := asciiart.RenderBanner("LIBRE", asciiart.BannerOptions{Font: "standard", Comment: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.text("#aa-banner-output"); got != wantInit.Output {
		t.Errorf("initial banner mismatch:\ngot:\n%s\nwant:\n%s", got, wantInit.Output)
	}

	// Test all 3 fonts and comment wrappers against Go engine.
	p.fill("#aa-banner-input", "HI 2027!")
	for _, tc := range []struct{ font, comment string }{
		{"standard", "slash"},
		{"slant", "hash"},
		{"double", "block"},
	} {
		p.set("#aa-font", tc.font)
		p.set("#aa-comment", tc.comment)
		want, err := asciiart.RenderBanner("HI 2027!", asciiart.BannerOptions{Font: tc.font, Comment: tc.comment})
		if err != nil {
			t.Fatal(err)
		}
		if got := p.text("#aa-banner-output"); got != want.Output {
			t.Errorf("banner (%s/%s) mismatch:\ngot:\n%s\nwant:\n%s", tc.font, tc.comment, got, want.Output)
		}
	}

	// Unsupported non-ASCII triggers warning while still rendering cleanly.
	p.set("#aa-font", "standard")
	p.set("#aa-comment", "none")
	p.fill("#aa-banner-input", "Café 中")
	if msg, kind := p.status("#aa-banner-status"); kind != "warn" || !strings.Contains(msg, "2 unsupported non-ASCII") {
		t.Errorf("non-ASCII status = %q (%s), want warn", msg, kind)
	}

	// Download banner output.
	dlName, dlBytes := p.download(func() { p.click("#aa-banner-download") })
	if dlName != "ascii-banner.txt" || len(dlBytes) == 0 {
		t.Errorf("banner download = %q (%d B)", dlName, len(dlBytes))
	}

	// Clear triggers empty-input diagnostic error.
	p.click("#aa-banner-clear")
	if msg, kind := p.status("#aa-banner-status"); kind != "error" || !strings.Contains(msg, "Enter some text") {
		t.Errorf("empty banner status = %q (%s), want error", msg, kind)
	}
	if got := p.text("#aa-banner-output"); got != "" {
		t.Errorf("empty banner left output %q", got)
	}

	// Switch to Box Drawing & Tree tab.
	p.click("#aa-tab-box-tab")
	p.fill("#aa-box-input", "Alpha\nLibreUtils")
	p.set("#aa-box-style", "rounded")
	p.set("#aa-box-align", "center")
	p.fill("#aa-box-title", "Status")
	p.fill("#aa-box-pad", "2")
	p.fill("#aa-box-vpad", "1")
	wantBox, err := asciiart.RenderBox("Alpha\nLibreUtils", asciiart.BoxOptions{
		Style: "rounded", Align: "center", Title: "Status", Padding: 2, VPadding: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.text("#aa-box-output"); got != wantBox.Output {
		t.Errorf("box mismatch:\ngot:\n%s\nwant:\n%s", got, wantBox.Output)
	}

	// Empty box triggers error.
	p.click("#aa-box-clear")
	if msg, kind := p.status("#aa-box-status"); kind != "error" || !strings.Contains(msg, "Enter text") {
		t.Errorf("empty box status = %q (%s)", msg, kind)
	}

	// Directory Tree sub-mode.
	p.click("#aa-mode-tree")
	treeIn := "app/\n  cmd/\n    main.go\n  README.md"
	p.fill("#aa-box-input", treeIn)
	wantTree, err := asciiart.RenderTree(treeIn, asciiart.TreeOptions{Style: "unicode"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.text("#aa-box-output"); got != wantTree.Output {
		t.Errorf("tree mismatch:\ngot:\n%s\nwant:\n%s", got, wantTree.Output)
	}
	p.set("#aa-tree-style", "ascii")
	wantAsciiTree, _ := asciiart.RenderTree(treeIn, asciiart.TreeOptions{Style: "ascii"})
	if got := p.text("#aa-box-output"); got != wantAsciiTree.Output {
		t.Errorf("ascii tree mismatch:\ngot:\n%s\nwant:\n%s", got, wantAsciiTree.Output)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("ascii-art made unexpected WASM calls: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("ascii-art has %d inline style attributes", styled)
	}
}

func TestMarkdownTable(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/markdown-table/")

	// Default preset renders matching Go engine.
	presets := mdtable.Presets()
	wantInit, err := mdtable.Export(presets[0].Table, "markdown-pretty")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.text("#mt-output"); got != wantInit {
		t.Errorf("initial markdown table mismatch:\ngot:\n%s\nwant:\n%s", got, wantInit)
	}

	// Switch to Comparison Matrix preset.
	p.click(`[data-mt-preset="comparison"]`)
	wantComp, _ := mdtable.Export(presets[1].Table, "markdown-pretty")
	if got := p.text("#mt-output"); got != wantComp {
		t.Errorf("comparison preset mismatch:\ngot:\n%s\nwant:\n%s", got, wantComp)
	}

	// Edit a cell with a pipe and newline, toggle alignment, add/remove row & column.
	p.fill(`#mt-grid-body tr:first-child td:first-child textarea`, "Offline | Local\nMode")
	if got := p.text("#mt-output"); !strings.Contains(got, `Offline \| Local<br>Mode`) {
		t.Errorf("pipe and newline were not escaped in Markdown output:\n%s", got)
	}

	// Toggle column 1 alignment (left -> center -> right).
	p.click(`[data-col-align="0"]`)
	if got := p.text("#mt-output"); !strings.Contains(got, "| :----------------------: |") {
		t.Errorf("toggling col 1 alignment did not center column:\n%s", got)
	}

	// Add & remove row/column.
	p.click("#mt-add-row")
	p.click("#mt-add-col")
	if meta := p.text("#mt-output-meta"); meta != "5 columns × 5 rows" {
		t.Errorf("after add row+col meta = %q, want 5 columns × 5 rows", meta)
	}
	p.click("#mt-del-col")
	p.click("#mt-del-row")
	if meta := p.text("#mt-output-meta"); meta != "4 columns × 4 rows" {
		t.Errorf("after del row+col meta = %q, want 4 columns × 4 rows", meta)
	}

	// Export formats: compact Markdown, HTML <table>, CSV, and Download.
	p.set("#mt-export-format", "markdown-compact")
	if got := p.text("#mt-output"); !strings.Contains(got, "| :---: |") {
		t.Errorf("compact markdown missing separator:\n%s", got)
	}
	p.set("#mt-export-format", "html")
	if got := p.text("#mt-output"); !strings.Contains(got, "<table>") || !strings.Contains(got, "Offline | Local<br>Mode") {
		t.Errorf("HTML export unexpected:\n%s", got)
	}
	p.set("#mt-export-format", "csv")
	if got := p.text("#mt-output"); !strings.Contains(got, "\"Offline | Local\nMode\"") {
		t.Errorf("CSV export unexpected:\n%s", got)
	}
	dlName, dlBytes := p.download(func() { p.click("#mt-download") })
	if dlName != "table.csv" || len(dlBytes) == 0 {
		t.Errorf("table download = %q (%d B)", dlName, len(dlBytes))
	}

	// Import tab: malformed inputs produce clear errors; valid CSV/TSV/MD import cleanly.
	p.click("#mt-tab-import-tab")
	p.fill("#mt-import-input", "   ")
	p.click("#mt-import-run")
	if msg, kind := p.status("#mt-import-status"); kind != "error" || !strings.Contains(msg, "Paste a CSV") {
		t.Errorf("empty import status = %q (%s)", msg, kind)
	}

	p.set("#mt-import-format", "markdown")
	p.fill("#mt-import-input", "| A | B |\n| invalid | sep |")
	p.click("#mt-import-run")
	if msg, kind := p.status("#mt-import-status"); kind != "error" || !strings.Contains(msg, "separator") {
		t.Errorf("bad markdown import status = %q (%s)", msg, kind)
	}

	p.set("#mt-import-format", "auto")
	p.fill("#mt-import-input", "Service,Port,Protocol\nGateway,443,\"HTTPS, HTTP/3\"\nWorker,8080,gRPC")
	p.click("#mt-import-run")
	// Switches back to Editor tab automatically.
	if p.attribute("#mt-tab-editor-tab", "aria-selected") != "true" {
		t.Error("successful import did not switch back to Editor tab")
	}
	if msg, kind := p.status("#mt-status"); kind != "ok" || !strings.Contains(msg, "Imported 2 rows and 3 columns from CSV") {
		t.Errorf("import ok status = %q (%s)", msg, kind)
	}
	p.set("#mt-export-format", "markdown-compact")
	if got := p.text("#mt-output"); !strings.Contains(got, "| Gateway | 443 | HTTPS, HTTP/3 |") {
		t.Errorf("imported CSV output mismatch:\n%s", got)
	}

	// One row is "1 row", not "1 rows"; one column is "1 column".
	p.click("#mt-tab-import-tab")
	p.fill("#mt-import-input", "Service,Port\nGateway,443")
	p.click("#mt-import-run")
	if msg, kind := p.status("#mt-status"); kind != "ok" || msg != "Imported 1 row and 2 columns from CSV." {
		t.Errorf("import of one row says %q (%s)", msg, kind)
	}
	p.click("#mt-tab-import-tab")
	p.fill("#mt-import-input", "Service\nGateway\nWorker")
	p.click("#mt-import-run")
	if msg, kind := p.status("#mt-status"); kind != "ok" || msg != "Imported 2 rows and 1 column from CSV." {
		t.Errorf("import of one column says %q (%s)", msg, kind)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("markdown-table made unexpected WASM calls: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("markdown-table has %d inline style attributes", styled)
	}
}

func TestLoremIpsum(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/lorem-ipsum/")

	// Deterministic seeded generation matches Go engine identically across units & options.
	p.fill("#li-seed", "e2e-seed")
	p.fill("#li-count", "3")
	wantPara, err := loremgen.GenerateText(loremgen.TextOptions{
		Corpus: "lorem", Unit: "paragraphs", Count: 3, StartClassic: true, WrapHTML: false, Seed: "e2e-seed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.value("#li-text-output"); got != wantPara.Output {
		t.Errorf("seeded lorem paragraphs mismatch:\ngot:\n%s\nwant:\n%s", got, wantPara.Output)
	}

	// Switch to Plain English + Bullet List + HTML wrapping.
	p.set("#li-corpus", "english")
	p.set("#li-unit", "bullets")
	p.fill("#li-count", "4")
	p.click("#li-wrap-html")
	wantBullets, err := loremgen.GenerateText(loremgen.TextOptions{
		Corpus: "english", Unit: "bullets", Count: 4, StartClassic: true, WrapHTML: true, Seed: "e2e-seed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.value("#li-text-output"); got != wantBullets.Output {
		t.Errorf("seeded english HTML bullets mismatch:\ngot:\n%s\nwant:\n%s", got, wantBullets.Output)
	}

	// Validation errors on out-of-range counts (0 and > 500).
	p.fill("#li-count", "0")
	if msg, kind := p.status("#li-text-status"); kind != "error" || !strings.Contains(msg, "Count must be between") {
		t.Errorf("count=0 status = %q (%s)", msg, kind)
	}
	if got := p.value("#li-text-output"); got != "" {
		t.Errorf("count=0 left output %q", got)
	}
	p.set("#li-unit", "words")
	p.fill("#li-count", "501")
	if msg, kind := p.status("#li-text-status"); kind != "error" || !strings.Contains(msg, "500") {
		t.Errorf("count=501 status = %q (%s)", msg, kind)
	}

	// Restore valid count and test download.
	p.fill("#li-count", "12")
	dlTextName, dlTextBytes := p.download(func() { p.click("#li-text-download") })
	if dlTextName != "placeholder.html" || !strings.Contains(string(dlTextBytes), "<p>") {
		t.Errorf("text download = %q (%q)", dlTextName, string(dlTextBytes))
	}

	// Placeholder SVG Image tab.
	p.click("#li-tab-image-tab")
	p.wait("SVG preview image loads", `() => {
		const img = document.getElementById('li-img-preview');
		return Boolean(img && !img.hidden && img.src.startsWith('blob:') && img.complete && img.naturalWidth > 0);
	}`)

	// Choose 400x400 preset, Signal color preset, custom label.
	p.click(`[data-li-size="400x400"]`)
	p.click(`[data-li-palette="signal"]`)
	p.fill("#li-img-label", "Hero & Card")
	wantSVG, err := loremgen.GenerateSVG(loremgen.SVGOptions{
		Width: 400, Height: 400, Label: "Hero & Card", Background: "#c84326", Foreground: "#ffffff", Guides: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotURI := p.value("#li-img-uri"); gotURI != wantSVG.DataURI {
		t.Errorf("SVG Data URI mismatch:\ngot:  %s\nwant: %s", gotURI, wantSVG.DataURI)
	}

	// Download SVG and Download PNG (prove PNG decodes to exact 400x400!).
	svgName, svgBytes := p.download(func() { p.click("#li-img-dl-svg") })
	if svgName != "placeholder-400x400.svg" || string(svgBytes) != wantSVG.SVG {
		t.Errorf("SVG download = %q (%d B), want exact SVG (%d B)", svgName, len(svgBytes), len(wantSVG.SVG))
	}
	pngName, pngBytes := p.download(func() { p.click("#li-img-dl-png") })
	if pngName != "placeholder-400x400.png" {
		t.Errorf("PNG download name = %q, want placeholder-400x400.png", pngName)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(pngBytes))
	if err != nil || cfg.Width != 400 || cfg.Height != 400 {
		t.Errorf("downloaded PNG config = %+v, err=%v; want 400x400", cfg, err)
	}

	// Invalid image dimensions produce clear error.
	p.fill("#li-img-w", "0")
	if msg, kind := p.status("#li-img-status"); kind != "error" || !strings.Contains(msg, "Width must be between") {
		t.Errorf("width=0 status = %q (%s)", msg, kind)
	}
	p.fill("#li-img-w", "5000")
	if msg, kind := p.status("#li-img-status"); kind != "error" || !strings.Contains(msg, "Width must be between") {
		t.Errorf("width=5000 status = %q (%s)", msg, kind)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("lorem-ipsum made unexpected WASM calls: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("lorem-ipsum has %d inline style attributes", styled)
	}
}

func TestCSVJSON(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/csv-json/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	lastCopied := func() string {
		t.Helper()
		var copied []string
		p.run(&copied, `() => window.__copied`)
		if len(copied) == 0 {
			t.Fatal("nothing was copied")
		}
		return copied[len(copied)-1]
	}
	disabled := func(selector string) bool {
		var off bool
		p.run(&off, `(selector) => document.querySelector(selector).disabled`, selector)
		return off
	}
	checked := func(selector string) bool {
		var on bool
		p.run(&on, `(selector) => document.querySelector(selector).checked`, selector)
		return on
	}
	waitOutput := func(want string) {
		t.Helper()
		p.wait("the output", `(want) => document.querySelector('#cj-output').value === want`, want)
	}
	previewRows := func() [][]string {
		var rows [][]string
		p.run(&rows, `() => Array.from(document.querySelectorAll('#cj-preview-body > tr'), (tr) => Array.from(tr.cells, (td) => td.textContent))`)
		return rows
	}
	previewHead := func() []string {
		var head []string
		p.run(&head, `() => Array.from(document.querySelectorAll('#cj-preview-head th'), (th) => th.textContent)`)
		return head
	}

	// Nothing to convert yet.
	if p.value("#cj-output") != "" || !disabled("#cj-download") || !disabled("#cj-swap") || p.visible("#cj-preview") || p.visible("#cj-summary") {
		t.Error("an empty page shows a result")
	}
	if !checked("#cj-header") || !checked("#cj-infer") || !checked("#cj-pretty") {
		t.Error("the options do not start checked")
	}

	// A sample is read as typed JSON, and previewed as a table.
	p.click("#cj-sample-people")
	people := p.value("#cj-input")
	want, table, err := csvjson.ToJSON(people, csvjson.Options{Header: true, Infer: true, Pretty: true})
	if err != nil {
		t.Fatal(err)
	}
	waitOutput(want)
	if got := p.text("#cj-summary"); got != "4 rows · 6 columns · delimiter: comma" {
		t.Errorf("the summary reads %q", got)
	}
	if head := previewHead(); !slices.Equal(head, table.Headers) {
		t.Errorf("the preview header is %v, want %v", head, table.Headers)
	}
	rows := previewRows()
	if len(rows) != 4 || !slices.Equal(rows[0], table.Rows[0]) || !slices.Equal(rows[3], table.Rows[3]) {
		t.Errorf("the preview rows are %v", rows)
	}
	if !strings.Contains(want, `"age": 36`) || !strings.Contains(want, `"active": true`) || !strings.Contains(want, `"email": null`) {
		t.Errorf("the sample is not typed:\n%s", want)
	}

	// The options change the output.
	p.click("#cj-infer")
	textual, _, _ := csvjson.ToJSON(people, csvjson.Options{Header: true, Pretty: true})
	waitOutput(textual)
	p.click("#cj-pretty")
	compact, _, _ := csvjson.ToJSON(people, csvjson.Options{Header: true})
	waitOutput(compact)
	p.click("#cj-header")
	bare, _, _ := csvjson.ToJSON(people, csvjson.Options{})
	waitOutput(bare)
	if head := previewHead(); !slices.Equal(head, []string{"1", "2", "3", "4", "5", "6"}) || len(previewRows()) != 5 {
		t.Errorf("without a header the preview is %v over %d rows", head, len(previewRows()))
	}
	p.click("#cj-header")
	p.click("#cj-infer")
	p.click("#cj-pretty")
	waitOutput(want)

	// The copy button copies the output, and the download saves it.
	p.click(`[data-copy-target="cj-output"]`)
	if got := lastCopied(); got != want {
		t.Errorf("copied %q", got)
	}
	name, saved := p.download(func() { p.click("#cj-download") })
	if name != "data.json" || string(saved) != want {
		t.Errorf("the download is %q with %d bytes", name, len(saved))
	}

	// A semicolon file is detected; choosing another delimiter changes the reading.
	p.click("#cj-sample-european")
	european := p.value("#cj-input")
	wantEU, table, _ := csvjson.ToJSON(european, csvjson.Options{Header: true, Infer: true, Pretty: true})
	waitOutput(wantEU)
	if table.Delimiter != ';' || p.text("#cj-summary") != "3 rows · 4 columns · delimiter: semicolon" {
		t.Errorf("the European sample reads as %q with %q", table.Delimiter, p.text("#cj-summary"))
	}
	p.set("#cj-delimiter", "comma")
	forced, _, _ := csvjson.ToJSON(european, csvjson.Options{Delimiter: ',', Header: true, Infer: true, Pretty: true})
	waitOutput(forced)
	if !strings.Contains(p.text("#cj-summary"), "delimiter: comma") {
		t.Errorf("the summary reads %q", p.text("#cj-summary"))
	}
	p.set("#cj-delimiter", "auto")
	waitOutput(wantEU)

	// Quoted fields and line breaks inside fields survive.
	p.click("#cj-sample-quoted")
	quoted, _, _ := csvjson.ToJSON(p.value("#cj-input"), csvjson.Options{Header: true, Infer: true, Pretty: true})
	waitOutput(quoted)
	if !strings.Contains(quoted, `"quote": "She said \"hi\""`) || !strings.Contains(quoted, `"comment": "Two\nlines"`) || !strings.Contains(quoted, `"comment": "007"`) {
		t.Errorf("the quoted sample reads as\n%s", quoted)
	}

	// An unclosed quote is reported with its place, and nothing is shown.
	p.fill("#cj-input", "id,name\n1,Ada\n2,\"Bob\n")
	p.wait("the error", `() => document.querySelector('#cj-output').value === ''`)
	text, kind := p.status("#cj-status")
	if kind != "error" || text != "Line 3, column 3: Unclosed quote: this field opens with a double quote that is never closed." {
		t.Errorf("an unclosed quote is reported as %q (%s)", text, kind)
	}
	if !disabled("#cj-download") || p.visible("#cj-preview") || p.visible("#cj-summary") {
		t.Error("an error leaves a result on the page")
	}
	p.fill("#cj-input", `a,b`+"\n"+`"x"y,2`)
	p.wait("the error", `() => document.querySelector('#cj-status').textContent.includes('closing quote')`)
	if text, _ := p.status("#cj-status"); text != `Line 2, column 4: Unexpected "y" after the closing quote, expected "," or the end of the row.` {
		t.Errorf("text after a quote is reported as %q", text)
	}

	// JSON to CSV flattens nested objects with dots.
	p.click("#cj-sample-nested")
	if p.value("#cj-mode") != "json" || !disabled("#cj-infer") || !disabled("#cj-pretty") {
		t.Error("the nested sample does not switch to JSON to CSV")
	}
	nested := p.value("#cj-input")
	wantCSV, err := csvjson.FromJSON(nested, csvjson.Options{Header: true})
	if err != nil {
		t.Fatal(err)
	}
	waitOutput(wantCSV)
	if !strings.HasPrefix(wantCSV, "id,user.name,user.email,tags.0,tags.1,score,admin\n") {
		t.Errorf("the flattened header is %q", wantCSV)
	}
	if got := p.text("#cj-summary"); got != "2 rows · 7 columns" {
		t.Errorf("the summary reads %q", got)
	}
	if head := previewHead(); !slices.Equal(head, []string{"id", "user.name", "user.email", "tags.0", "tags.1", "score", "admin"}) {
		t.Errorf("the preview header is %v", head)
	}
	p.click("#cj-header")
	noHeader, _ := csvjson.FromJSON(nested, csvjson.Options{})
	waitOutput(noHeader)
	p.click("#cj-header")
	waitOutput(wantCSV)
	p.set("#cj-delimiter", "tab")
	tsv, _ := csvjson.FromJSON(nested, csvjson.Options{Delimiter: '\t', Header: true})
	waitOutput(tsv)
	name, saved = p.download(func() { p.click("#cj-download") })
	if name != "data.tsv" || string(saved) != tsv {
		t.Errorf("the download is %q with %d bytes", name, len(saved))
	}
	p.set("#cj-delimiter", "auto")
	waitOutput(wantCSV)
	name, _ = p.download(func() { p.click("#cj-download") })
	if name != "data.csv" {
		t.Errorf("the download is %q", name)
	}

	// The output can be turned around.
	p.click("#cj-swap")
	if p.value("#cj-mode") != "csv" || p.value("#cj-input") != wantCSV {
		t.Error("the swap did not move the output to the input")
	}
	back, _, _ := csvjson.ToJSON(wantCSV, csvjson.Options{Header: true, Infer: true, Pretty: true})
	waitOutput(back)

	// JSON that cannot be a table is explained.
	p.set("#cj-mode", "json")
	for input, message := range map[string]string{
		`{"a":1}`:                "JSON to CSV needs an array at the top, one item for each row, but the input is an object.",
		`[{"a":1},2]`:            "Every item must be an object, or every item an array, or every item a plain value, but item 2 is a number and item 1 is an object.",
		"[{\"a\":1},\n{\"b\":}]": `Line 2, column 6: Unexpected "}", expected a value.`,
		`[{"a":1,}]`:             "Line 1, column 8: Trailing comma is not allowed.",
		`[]`:                     "There is nothing to convert: the array is empty.",
	} {
		p.fill("#cj-input", input)
		p.wait("the error", `(message) => document.querySelector('#cj-status').textContent === message`, message)
		if p.value("#cj-output") != "" || !disabled("#cj-download") {
			t.Errorf("%q leaves a result on the page", input)
		}
	}

	// A file is read by its kind, and Clear empties the page.
	file := tempFile(t, "orders.tsv", []byte("id\tname\n1\tAda\n"))
	p.choose("#cj-upload", file)
	wantFile, _, _ := csvjson.ToJSON("id\tname\n1\tAda\n", csvjson.Options{Delimiter: '\t', Header: true, Infer: true, Pretty: true})
	waitOutput(wantFile)
	if p.value("#cj-mode") != "csv" || p.value("#cj-delimiter") != "tab" {
		t.Error("a .tsv file is not read as tab separated")
	}
	name, _ = p.download(func() { p.click("#cj-download") })
	if name != "orders.json" {
		t.Errorf("the download is %q", name)
	}
	p.click("#cj-clear")
	if p.value("#cj-input") != "" || p.value("#cj-output") != "" || p.visible("#cj-preview") {
		t.Error("Clear did not empty the page")
	}
}

func TestJSONToTypes(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/json-to-types/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	lastCopied := func() string {
		t.Helper()
		var copied []string
		p.run(&copied, `() => window.__copied`)
		if len(copied) == 0 {
			t.Fatal("nothing was copied")
		}
		return copied[len(copied)-1]
	}
	checked := func(selector string) bool {
		var on bool
		p.run(&on, `(selector) => document.querySelector(selector).checked`, selector)
		return on
	}
	// expect waits until the three outputs are what the engine writes for the input.
	expect := func(input string, o jsontypes.Options) (goSource, ts, schema string) {
		t.Helper()
		shape, err := jsontypes.Infer(input)
		if err != nil {
			t.Fatal(err)
		}
		goSource, ts, schema = shape.Go(o), shape.TypeScript(o), shape.Schema(o)
		p.wait("the types", `(go, ts, schema) => document.querySelector('#jt-out-go').value === go && document.querySelector('#jt-out-ts').value === ts
			&& document.querySelector('#jt-out-schema').value === schema`, goSource, ts, schema)
		return goSource, ts, schema
	}

	// Nothing to write yet, and nothing wrong with that.
	if p.value("#jt-out-go") != "" || p.value("#jt-out-ts") != "" || p.value("#jt-out-schema") != "" {
		t.Error("an empty page shows types")
	}
	if text, _ := p.status("#jt-status"); text != "" {
		t.Errorf("an empty page says %q", text)
	}
	if !checked("#jt-omitempty") || checked("#jt-alias") || p.value("#jt-root") != "Root" || p.value("#jt-nested") != "separate" {
		t.Error("the options do not start as they should")
	}

	// A sample is read, and the root takes the name the sample gives it.
	p.click("#jt-sample-api")
	api := p.value("#jt-input")
	if p.value("#jt-root") != "Response" {
		t.Errorf("the root is called %q", p.value("#jt-root"))
	}
	options := jsontypes.Options{RootName: "Response", OmitEmpty: true}
	goSource, _, _ := expect(api, options)
	for _, want := range []string{"type Response struct", "type User struct", "CreatedAt time.Time", "Zip  *string", "`json:\"admin,omitempty\"`", `import "time"`} {
		if !strings.Contains(goSource, want) {
			t.Errorf("the Go output lacks %q:\n%s", want, goSource)
		}
	}

	// The TypeScript and the schema are in the other tabs.
	if !p.visible("#jt-out-go") || p.visible("#jt-out-ts") {
		t.Error("the Go tab does not open first")
	}
	p.click("#jt-tab-ts-tab")
	if !p.visible("#jt-out-ts") || p.visible("#jt-out-go") {
		t.Error("the TypeScript tab does not show")
	}
	ts := p.value("#jt-out-ts")
	for _, want := range []string{"export interface Response {", "  users: User[];", "  admin?: boolean;", "  zip: string | null;"} {
		if !strings.Contains(ts, want) {
			t.Errorf("the TypeScript output lacks %q:\n%s", want, ts)
		}
	}
	p.click("#jt-tab-schema-tab")
	schema := p.value("#jt-out-schema")
	for _, want := range []string{`"$schema": "https://json-schema.org/draft/2020-12/schema"`, `"title": "Response"`, `"format": "date-time"`, `"format": "email"`, `"format": "uuid"`, `"format": "uri"`, `"required": [`} {
		if !strings.Contains(schema, want) {
			t.Errorf("the schema lacks %q:\n%s", want, schema)
		}
	}
	p.click(`[data-copy-target="jt-out-schema"]`)
	if got := lastCopied(); got != schema {
		t.Errorf("copied %q", got)
	}
	p.click("#jt-tab-ts-tab")
	p.click(`[data-copy-target="jt-out-ts"]`)
	if got := lastCopied(); got != ts {
		t.Errorf("copied %q", got)
	}

	// Each option changes what is written.
	p.set("#jt-nested", "inline")
	options.Inline = true
	expect(api, options)
	if !strings.Contains(p.value("#jt-out-go"), "Users []struct {") || strings.Contains(p.value("#jt-out-go"), "type User ") {
		t.Errorf("inline objects are not written where they are used:\n%s", p.value("#jt-out-go"))
	}
	p.click("#jt-omitempty")
	options.OmitEmpty = false
	expect(api, options)
	if strings.Contains(p.value("#jt-out-go"), "omitempty") {
		t.Error("omitempty stays after it is unchecked")
	}
	p.click("#jt-alias")
	options.Alias = true
	expect(api, options)
	if !strings.Contains(p.value("#jt-out-ts"), "export type Response = {") {
		t.Errorf("type aliases are not written:\n%s", p.value("#jt-out-ts"))
	}
	p.set("#jt-nested", "separate")
	p.click("#jt-alias")
	p.click("#jt-omitempty")
	options.Inline, options.Alias, options.OmitEmpty = false, false, true
	expect(api, options)
	p.fill("#jt-root", "my-api")
	options.RootName = "my-api"
	goSource, _, _ = expect(api, options)
	if !strings.Contains(goSource, "type MyAPI struct") {
		t.Errorf("the root name is not used:\n%s", goSource)
	}

	// The items of an array are merged: what some lack is optional.
	p.click("#jt-sample-events")
	events := p.value("#jt-input")
	_, ts, _ = expect(events, jsontypes.Options{RootName: "Events", OmitEmpty: true})
	for _, want := range []string{"export type Events = EventsItem[];", "  x?: number;", "  key?: string;", "  target?: null;", "  delta?: number;"} {
		if !strings.Contains(ts, want) {
			t.Errorf("the merged events lack %q:\n%s", want, ts)
		}
	}

	// Typing changes the result, and a syntax error says where it is.
	p.fill("#jt-input", `{"id": 7, "tags": ["a"], "owner": null}`)
	goSource, _, _ = expect(`{"id": 7, "tags": ["a"], "owner": null}`, jsontypes.Options{RootName: "Events", OmitEmpty: true})
	if !strings.Contains(goSource, "Owner any") {
		t.Errorf("a null is not any:\n%s", goSource)
	}
	for input, message := range map[string]string{
		"{\n  \"a\": 1,\n  \"b\": }": `Line 3, column 8: Unexpected "}", expected a value.`,
		`{"a": 1,}`:                  "Line 1, column 8: Trailing comma is not allowed.",
		`[1, 2`:                      `Line 1, column 6: Unexpected end of input, expected "," or "]".`,
		`{a: 1}`:                     `Line 1, column 2: Unexpected "a", expected a string key or "}" (keys must be in double quotes).`,
	} {
		p.fill("#jt-input", input)
		p.wait("the error", `(message) => document.querySelector('#jt-status').textContent === message`, message)
		if _, kind := p.status("#jt-status"); kind != "error" {
			t.Errorf("%q is not shown as an error", input)
		}
		if p.value("#jt-out-go") != "" || p.value("#jt-out-ts") != "" || p.value("#jt-out-schema") != "" {
			t.Errorf("%q leaves types on the page", input)
		}
	}

	// A plain value has a type too, and Clear empties the page.
	p.fill("#jt-input", `"2024-05-01"`)
	p.wait("the types", `() => document.querySelector('#jt-out-go').value === 'package main\n\ntype Events string\n'`)
	if text, _ := p.status("#jt-status"); text != "" {
		t.Errorf("a valid value says %q", text)
	}
	p.click("#jt-clear")
	if p.value("#jt-input") != "" || p.value("#jt-out-go") != "" {
		t.Error("Clear did not empty the page")
	}
}

func TestMockData(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/mock-data/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	users := mockdata.Presets()[0].Fields
	// expect waits until the page shows what the engine writes for the schema.
	expect := func(fields []mockdata.Field, o mockdata.Options) string {
		t.Helper()
		want, err := mockdata.Generate(fields, o)
		if err != nil {
			t.Fatal(err)
		}
		p.wait("the data", `(want) => document.querySelector('#md-output').value === want`, want)
		return want
	}
	disabled := func(selector string) bool {
		t.Helper()
		var off bool
		p.run(&off, `(selector) => document.querySelector(selector).disabled`, selector)
		return off
	}
	failure := func(what, message string) {
		t.Helper()
		p.wait(what, `(message) => document.querySelector('#md-status').textContent === message`, message)
		if _, kind := p.status("#md-status"); kind != "error" {
			t.Errorf("%s is not shown as an error", what)
		}
		if p.value("#md-output") != "" {
			t.Errorf("%s leaves data on the page", what)
		}
		if !disabled("#md-download") {
			t.Errorf("%s leaves Download on", what)
		}
	}
	options := mockdata.Options{Count: 10, Seed: "42", Format: mockdata.FormatJSON, Pretty: true}

	// The first schema is there from the start, and its data is the engine's.
	data := expect(users, options)
	if text, kind := p.status("#md-status"); kind != "info" || !strings.Contains(text, `10 rows of 10 fields from the seed "42"`) {
		t.Errorf("the status says %q (%s)", text, kind)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(data), &rows); err != nil || len(rows) != 10 {
		t.Fatalf("the data is not ten records: %v", err)
	}
	for _, key := range []string{"id", "name", "email", "age", "active", "role", "created_at"} {
		if _, ok := rows[0][key]; !ok {
			t.Errorf("a record lacks %q", key)
		}
	}
	if p.text("#md-output-size") == "" {
		t.Error("the size of the output is not shown")
	}

	// The same seed gives the same data again; another seed, other data.
	p.fill("#md-seed", "other")
	options.Seed = "other"
	if other := expect(users, options); other == data {
		t.Error("another seed gives the same data")
	}
	p.fill("#md-seed", "42")
	options.Seed = "42"
	if again := expect(users, options); again != data {
		t.Error("the same seed does not give the same data")
	}
	p.click("#md-reseed")
	p.wait("a new seed", `() => document.querySelector('#md-seed').value !== '42' && /^[0-9]+$/.test(document.querySelector('#md-seed').value)`)
	p.fill("#md-seed", "42")

	// Rows and the three formats.
	p.fill("#md-count", "3")
	options.Count = 3
	expect(users, options)
	p.set("#md-format", "jsonl")
	options.Format = mockdata.FormatJSONL
	jsonl := expect(users, options)
	if strings.Count(jsonl, "\n") != 3 || !strings.HasPrefix(jsonl, "{") {
		t.Errorf("JSON Lines are not one record a line:\n%s", jsonl)
	}
	if !disabled("#md-pretty") {
		t.Error("indenting is offered for JSON Lines")
	}
	p.set("#md-format", "csv")
	options.Format = mockdata.FormatCSV
	csv := expect(users, options)
	if !strings.HasPrefix(csv, "id,name,email,username,age,active,role,created_at,city,country\n") || strings.Count(csv, "\n") != 4 {
		t.Errorf("the CSV is not a header and three rows:\n%s", csv)
	}
	p.click(`[data-copy-target="md-output"]`)
	var copied []string
	p.run(&copied, `() => window.__copied`)
	if len(copied) != 1 || copied[0] != csv {
		t.Errorf("copied %q", copied)
	}
	name, saved := p.download(func() { p.click("#md-download") })
	if name != "mock-data.csv" || string(saved) != csv {
		t.Errorf("saved %q with %q", name, saved)
	}
	p.set("#md-format", "json")
	options.Format = mockdata.FormatJSON
	p.click("#md-pretty")
	options.Pretty = false
	compact := expect(users, options)
	if strings.Contains(strings.TrimSuffix(compact, "\n"), "\n") {
		t.Error("compact JSON has line breaks")
	}
	p.click("#md-pretty")
	options.Pretty = true

	// A preset replaces the schema.
	orders := mockdata.Presets()[1].Fields
	p.click("#md-preset-orders")
	expect(orders, options)

	// The schema is edited a field at a time.
	p.click("#md-clear")
	failure("an empty schema", "The schema has no fields: add at least one.")
	p.click("#md-add")
	fields := []mockdata.Field{{Name: "field1", Type: mockdata.TypeFullName}}
	expect(fields, options)
	p.fill(`[aria-label="Name of field 1"]`, "score")
	fields[0].Name = "score"
	p.set(`[aria-label="Type of field 1"]`, "integer")
	fields[0].Type, fields[0].Min, fields[0].Max = mockdata.TypeInteger, 1, 100
	expect(fields, options)
	p.fill(`[aria-label="Minimum of field 1"]`, "10")
	p.fill(`[aria-label="Maximum of field 1"]`, "20")
	fields[0].Min, fields[0].Max = 10, 20
	expect(fields, options)
	p.click("#md-add")
	p.set(`[aria-label="Type of field 2"]`, "pick")
	p.fill(`[aria-label="Values of field 2"]`, "red, green ,blue")
	fields = append(fields, mockdata.Field{Name: "field2", Type: mockdata.TypePick, Values: []string{"red", "green", "blue"}})
	expect(fields, options)
	p.click(`[aria-label="Move field 2 up"]`)
	fields[0], fields[1] = fields[1], fields[0]
	expect(fields, options)
	p.click(`[aria-label="Remove field 1"]`)
	fields = fields[1:]
	expect(fields, options)

	// What the engine refuses is said, with the field that is wrong.
	p.fill(`[aria-label="Name of field 1"]`, "score")
	p.click("#md-add")
	p.fill(`[aria-label="Name of field 2"]`, "score")
	failure("a repeated name", `Field 2 is called "score" like field 1: names must be different.`)
	p.fill(`[aria-label="Name of field 2"]`, "")
	failure("a missing name", "Field 2 has no name.")
	p.click(`[aria-label="Remove field 2"]`)
	p.click("#md-add")
	p.set(`[aria-label="Type of field 2"]`, "integer")
	p.fill(`[aria-label="Minimum of field 2"]`, "9")
	p.fill(`[aria-label="Maximum of field 2"]`, "2")
	failure("a reversed range", `Field "field2" has a minimum of 9, which is above its maximum of 2.`)
	p.click(`[aria-label="Remove field 2"]`)
	p.click("#md-add")
	p.set(`[aria-label="Type of field 2"]`, "pick")
	p.fill(`[aria-label="Values of field 2"]`, "")
	failure("a list with nothing in it", `Field "field2" has nothing to pick from: give at least one value.`)
	p.click(`[aria-label="Remove field 2"]`)
	for count, message := range map[string]string{
		"0":   "The number of rows must be a whole number from 1 to 500.",
		"501": "The number of rows must be a whole number from 1 to 500.",
		"2.5": "The number of rows must be a whole number from 1 to 500.",
	} {
		p.fill("#md-count", count)
		failure(count+" rows", message)
	}
	p.fill("#md-count", "500")
	options.Count = 500
	expect(fields, options)
}

func TestConfigConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/config-converter/")
	p.run(nil, `() => {
		window.__copied = [];
		Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (text) => { window.__copied.push(text); } }, configurable: true });
	}`)
	lastCopied := func() string {
		t.Helper()
		var copied []string
		p.run(&copied, `() => window.__copied`)
		if len(copied) == 0 {
			t.Fatal("nothing was copied")
		}
		return copied[len(copied)-1]
	}
	disabled := func(selector string) bool {
		t.Helper()
		var off bool
		p.run(&off, `(selector) => document.querySelector(selector).disabled`, selector)
		return off
	}
	// shown is a message as the page words it: a capital and a full stop.
	shown := func(err error) string {
		m := err.Error()
		m = strings.ToUpper(m[:1]) + m[1:]
		if !strings.HasSuffix(m, ".") && !strings.HasSuffix(m, "?") && !strings.HasSuffix(m, "!") {
			m += "."
		}
		return m
	}
	// expect waits until the output is what the engine writes for the input.
	expect := func(input, from, to string, pretty bool) string {
		t.Helper()
		res, err := configfmt.Convert(input, from, to, configfmt.Options{Pretty: pretty})
		if err != nil {
			t.Fatal(err)
		}
		p.wait("the output", `(want) => document.querySelector('#cc-output').value === want`, res.Output)
		return res.Output
	}
	// fails waits until the page shows the error the engine gives for the input.
	fails := func(input, from, to string, pretty bool) string {
		t.Helper()
		_, err := configfmt.Convert(input, from, to, configfmt.Options{Pretty: pretty})
		if err == nil {
			t.Fatalf("%q converts", input)
		}
		want := shown(err)
		p.wait("the error", `(want) => document.querySelector('#cc-status').textContent === want`, want)
		if _, kind := p.status("#cc-status"); kind != "error" {
			t.Errorf("%q is not shown as an error", input)
		}
		if p.value("#cc-output") != "" || !disabled("#cc-download") || !disabled("#cc-swap") {
			t.Errorf("%q leaves an output on the page", input)
		}
		return want
	}

	// Nothing to convert yet, and nothing wrong with that.
	if p.value("#cc-output") != "" || !disabled("#cc-download") || !disabled("#cc-swap") || p.visible("#cc-summary") {
		t.Error("an empty page shows a result")
	}
	if text, _ := p.status("#cc-status"); text != "" {
		t.Errorf("an empty page says %q", text)
	}
	if p.value("#cc-from") != "auto" || p.value("#cc-to") != "yaml" {
		t.Errorf("the formats start as %q and %q", p.value("#cc-from"), p.value("#cc-to"))
	}

	// A sample is detected, converted and summarised.
	p.click("#cc-preset-api")
	api := p.value("#cc-input")
	if p.value("#cc-to") != "yaml" {
		t.Errorf("the API sample is shown as %q", p.value("#cc-to"))
	}
	yamlOut := expect(api, "auto", "yaml", true)
	if !strings.Contains(yamlOut, "server:\n  host: \"0.0.0.0\"\n  port: 8080") || !strings.Contains(yamlOut, "owner: null") {
		t.Errorf("the YAML is not what it should be:\n%s", yamlOut)
	}
	if got := p.text("#cc-summary"); got != "Read as JSON (detected) · written as YAML" {
		t.Errorf("the summary reads %q", got)
	}
	p.click(`[data-copy-target="cc-output"]`)
	if got := lastCopied(); got != yamlOut {
		t.Errorf("copied %q", got)
	}
	name, saved := p.download(func() { p.click("#cc-download") })
	if name != "config.yaml" || string(saved) != yamlOut {
		t.Errorf("saved %q holding %q", name, saved)
	}

	// Every target format, with and without the pretty option.
	for _, to := range []string{"json", "jsonc", "jsonl", "toon"} {
		p.set("#cc-to", to)
		expect(api, "auto", to, true)
	}
	p.set("#cc-to", "json")
	if disabled("#cc-pretty") {
		t.Error("Pretty is off for JSON")
	}
	p.click("#cc-pretty")
	compact := expect(api, "auto", "json", false)
	if strings.Contains(strings.TrimSuffix(compact, "\n"), "\n") {
		t.Error("compact JSON has line breaks")
	}
	p.set("#cc-to", "toon")
	if !disabled("#cc-pretty") {
		t.Error("Pretty is on for TOON")
	}
	p.set("#cc-to", "yaml")
	flow := expect(api, "auto", "yaml", false)
	if !strings.HasPrefix(flow, "{name: orders-api,") {
		t.Errorf("compact YAML is not a flow mapping:\n%s", flow)
	}
	p.click("#cc-pretty")
	expect(api, "auto", "yaml", true)

	// The API sample holds a null, and TOML has none: the error says where
	// it comes from and what to do.
	p.set("#cc-to", "toml")
	nullError := fails(api, "auto", "toml", true)
	if !strings.Contains(nullError, `Line 1, column 1: TOML has no null, and "owner" is null`) {
		t.Errorf("the null in TOML: %q", nullError)
	}

	// Kubernetes YAML becomes JSON, and the other samples read as what they are.
	p.click("#cc-preset-kubernetes")
	kube := p.value("#cc-input")
	jsonOut := expect(kube, "auto", "json", true)
	if !strings.Contains(jsonOut, `"image": "registry.example.com/web:1.8.0"`) || !strings.Contains(jsonOut, `"notes": "Rolled out by hand.\nKeep three replicas.\n"`) {
		t.Errorf("the Kubernetes sample is not read:\n%s", jsonOut)
	}
	if got := p.text("#cc-summary"); got != "Read as YAML (detected) · written as JSON" {
		t.Errorf("the summary reads %q", got)
	}
	p.set("#cc-to", "toml")
	tomlOut := expect(kube, "auto", "toml", true)
	if !strings.Contains(tomlOut, "[[spec.template.spec.containers]]") {
		t.Errorf("the TOML has no array of tables:\n%s", tomlOut)
	}
	p.click("#cc-preset-cargo")
	cargo := p.value("#cc-input")
	expect(cargo, "auto", "yaml", true)
	if got := p.text("#cc-summary"); got != "Read as TOML (detected) · written as YAML" {
		t.Errorf("the summary reads %q", got)
	}
	p.click("#cc-preset-logs")
	logs := p.value("#cc-input")
	expect(logs, "auto", "json", true)
	if got := p.text("#cc-summary"); got != "Read as JSON Lines (detected) · written as JSON" {
		t.Errorf("the summary reads %q", got)
	}

	// The output becomes the input, and the formats trade places.
	before := p.value("#cc-output")
	p.click("#cc-swap")
	if p.value("#cc-input") != before || p.value("#cc-from") != "json" || p.value("#cc-to") != "jsonl" {
		t.Errorf("after the swap: from %q, to %q", p.value("#cc-from"), p.value("#cc-to"))
	}
	expect(before, "json", "jsonl", true)
	if got := p.text("#cc-summary"); got != "Read as JSON · written as JSON Lines" {
		t.Errorf("the summary reads %q", got)
	}

	// A format can be chosen instead of detected, and a wrong choice is an error.
	p.set("#cc-from", "yaml")
	p.set("#cc-to", "json")
	p.fill("#cc-input", "a: 1\nb: [x, y]\n")
	expect("a: 1\nb: [x, y]\n", "yaml", "json", true)
	p.set("#cc-from", "toml")
	fails("a: 1\nb: [x, y]\n", "toml", "json", true)
	p.set("#cc-from", "auto")
	expect("a: 1\nb: [x, y]\n", "auto", "json", true)

	// Mistakes are reported with the line and the column.
	for _, c := range []struct{ from, input, to, want string }{
		{"auto", "a: 1\n  b: 2", "json", "Line 2, column 3: Unexpected indentation."},
		{"auto", "a: &x 1\nb: *x", "json", "Line 1, column 4: Anchors (&) are not supported: write the value out in full."},
		{"auto", "{\"a\": 1,\n  \"b\": 2 \"c\": 3}", "yaml", `Line 2, column 10: Unexpected '"', expected "," or "}".`},
		{"auto", "[package]\nname = tom\n", "json", `Line 2, column 8: Invalid value "tom": text must be in quotes.`},
		{"toon", "items[2]{id,name}:\n  1,A\n", "json", "Line 1, column 1: Expected 2 rows, but found 1."},
		{"auto", "[1, 2, 3]", "toml", "Line 1, column 1: TOML needs an object at the top, but this document is an array."},
		{"auto", "\n\n  \"text\"", "toml", "Line 3, column 3: TOML needs an object at the top, but this document is a string."},
		{"auto", "{\"a\": 1}\n{\"a\": }", "json", "Line 2, column 7: Unexpected \"}\", expected a value."},
		{"jsonl", "{\"a\": 1}\n\n[1, 2\n", "json", `Line 3, column 6: Unexpected end of input, expected "," or "]".`},
	} {
		p.set("#cc-from", c.from)
		p.set("#cc-to", c.to)
		p.fill("#cc-input", c.input)
		got := fails(c.input, c.from, c.to, true)
		if got != c.want {
			t.Errorf("%q to %s: the page says %q, want %q", c.input, c.to, got, c.want)
		}
	}
	p.set("#cc-from", "auto")

	// JSONC: comments and trailing commas are read and dropped.
	p.set("#cc-to", "yaml")
	p.fill("#cc-input", "// settings\n{\n  \"a\": [1, 2,], /* two */\n  \"b\": true,\n}\n")
	out := expect("// settings\n{\n  \"a\": [1, 2,], /* two */\n  \"b\": true,\n}\n", "auto", "yaml", true)
	if out != "a:\n  - 1\n  - 2\nb: true\n" {
		t.Errorf("the JSONC is read as %q", out)
	}
	if got := p.text("#cc-summary"); got != "Read as JSONC (detected) · written as YAML" {
		t.Errorf("the summary reads %q", got)
	}

	// A file is read, its extension picks the format, and it is saved under its name.
	p.set("#cc-to", "json")
	tomlFile := "title = \"Example\"\n\n[owner]\nname = \"Tom\"\ndob = 1979-05-27T07:32:00-08:00\n"
	p.choose("#cc-upload", tempFile(t, "app.toml", []byte(tomlFile)))
	want := expect(tomlFile, "toml", "json", true)
	if p.value("#cc-from") != "toml" || !strings.Contains(want, `"dob": "1979-05-27T07:32:00-08:00"`) {
		t.Errorf("the file is read as %q:\n%s", p.value("#cc-from"), want)
	}
	name, saved = p.download(func() { p.click("#cc-download") })
	if name != "app.json" || string(saved) != want {
		t.Errorf("saved %q holding %q", name, saved)
	}
	p.choose("#cc-upload", tempFile(t, "photo.yaml", []byte("\xff\xfe not text")))
	p.wait("the refusal", `() => document.querySelector('#cc-status .status-error').textContent !== ''`)
	if message, kind := p.status("#cc-status"); kind != "error" || !strings.Contains(message, "not UTF-8") {
		t.Errorf("uploading bytes that are not text: %q (%s)", message, kind)
	}

	// Clear empties the page.
	p.click("#cc-clear")
	p.wait("the empty page", `() => document.querySelector('#cc-output').value === '' && document.querySelector('#cc-input').value === ''`)
	if text, _ := p.status("#cc-status"); text != "" || !disabled("#cc-download") || p.visible("#cc-summary") {
		t.Errorf("Clear leaves %q on the page", text)
	}
	p.fill("#cc-input", "   \n")
	p.wait("the size", `() => document.querySelector('#cc-input-size').textContent.startsWith('2 lines')`)
	if p.value("#cc-output") != "" {
		t.Error("white space converts to something")
	}
}

func makeAlphaPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(255)
			if x < w/2 {
				a = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 67, B: 38, A: a})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeRichJPEG(t *testing.T, w, h, quality int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / max(1, w)),
				G: uint8((y * 255) / max(1, h)),
				B: uint8(((x ^ y) * 3) & 0xFF),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/image-converter/")

	pngPath := tempFile(t, "badge.png", makeAlphaPNG(t, 128, 64))
	jpgPath := tempFile(t, "photo.jpg", makeRichJPEG(t, 160, 120, 90))

	// Batch upload two images and convert to WebP (default).
	p.choose("#iconv-drop", pngPath, jpgPath)
	p.wait("batch converted", `() => document.querySelectorAll('#iconv-table-body tr').length === 2 && !document.querySelector('#iconv-download-zip').disabled`)

	bodyText := p.text("#iconv-table-body")
	if strings.Contains(bodyText, "NaN") || strings.Contains(bodyText, "undefined") {
		t.Errorf("queue table contains NaN/undefined: %q", bodyText)
	}

	// Switch to 24-bit BMP with custom matte #112233 and verify single download via Go imgconv.DecodeBMP.
	p.set("#iconv-format", "bmp")
	p.wait("BMP auto-converted", `() => !document.querySelector('#iconv-convert-btn').disabled && document.querySelector('#iconv-table-body').textContent.includes('badge.bmp')`)
	p.fill("#iconv-matte", "#112233")
	p.click("#iconv-convert-btn")
	p.wait("BMP matte converted", `() => !document.querySelector('#iconv-convert-btn').disabled && document.querySelector('#iconv-table-body').textContent.includes('badge.bmp')`)

	dlFirst := p.find(`() => document.querySelector('#iconv-table-body tr:first-child button[aria-label^="Download "]')`)
	bmpName, bmpBytes := p.download(func() { p.click(dlFirst) })
	if bmpName != "badge.bmp" {
		t.Errorf("BMP download name = %q, want badge.bmp", bmpName)
	}
	dec, err := imgconv.DecodeBMP(bmpBytes)
	if err != nil || dec.Width != 128 || dec.Height != 64 || dec.BitsPerPixel != 24 {
		t.Fatalf("DecodeBMP failed: err=%v dec=%dx%d bpp=%d", err, dec.Width, dec.Height, dec.BitsPerPixel)
	}
	// Left half was transparent -> composited onto matte #112233 (17, 34, 51).
	if dec.RGBA[0] != 0x11 || dec.RGBA[1] != 0x22 || dec.RGBA[2] != 0x33 {
		t.Errorf("BMP matte pixel = [%02x %02x %02x], want [11 22 33]", dec.RGBA[0], dec.RGBA[1], dec.RGBA[2])
	}

	// Switch to multi-size ICO and download batch ZIP.
	p.set("#iconv-format", "ico")
	p.wait("ICO converted", `() => document.querySelector('#iconv-table-body').textContent.includes('badge.ico') && !document.querySelector('#iconv-download-zip').disabled`)
	zipName, zipBytes := p.download(func() { p.click("#iconv-download-zip") })
	if zipName != "converted-images.zip" {
		t.Errorf("ZIP name = %q, want converted-images.zip", zipName)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("ZIP invalid: err=%v files=%d", err, len(zr.File))
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if imgconv.SniffFormat(b) != imgconv.FormatICO || binary.LittleEndian.Uint16(b[4:6]) != 4 {
			t.Errorf("ZIP entry %q is not a 4-frame ICO (len=%d)", f.Name, len(b))
		}
	}

	// Resize with aspect lock (PNG, exact width 64 -> badge 128x64 becomes 64x32).
	p.set("#iconv-format", "png")
	p.wait("PNG auto-converted", `() => !document.querySelector('#iconv-convert-btn').disabled && document.querySelector('#iconv-table-body').textContent.includes('badge.png')`)
	p.set("#iconv-resize-mode", "exact")
	p.fill("#iconv-width", "64")
	p.click("#iconv-convert-btn")
	p.wait("resized PNG", `() => !document.querySelector('#iconv-convert-btn').disabled && document.querySelector('#iconv-table-body').textContent.includes('64x32')`)

	// Failure paths: oversized resize dimension and non-image file.
	p.fill("#iconv-width", "99999")
	p.click("#iconv-convert-btn")
	p.wait("oversized error", `() => document.querySelector('#iconv-status').textContent.includes('16384')`)
	if msg, kind := p.status("#iconv-status"); kind != "error" || !strings.Contains(msg, "16384") {
		t.Errorf("oversized resize status = %q (%s), want error mentioning 16384", msg, kind)
	}
	p.set("#iconv-resize-mode", "none")
	p.wait("reset resize converted", `() => !document.querySelector('#iconv-convert-btn').disabled`)

	badPath := tempFile(t, "notes.txt", []byte("plain text not an image"))
	p.choose("#iconv-drop", badPath)
	p.wait("non-image error", `() => document.querySelector('#iconv-status').textContent.includes('notes.txt')`)
	if msg, kind := p.status("#iconv-status"); kind != "error" || !strings.Contains(msg, "notes.txt") {
		t.Errorf("non-image status = %q (%s), want error mentioning notes.txt", msg, kind)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("image-converter loaded WASM unexpectedly: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("image-converter has %d elements with inline style attribute", styled)
	}
}

func TestPDFConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/pdf-converter/")

	// --- Tab 1: Images -> PDF ---
	jpgBytes := makeRichJPEG(t, 200, 140, 90)
	pngBytes := makeAlphaPNG(t, 120, 160)
	jpgPath := tempFile(t, "slide1.jpg", jpgBytes)
	pngPath := tempFile(t, "slide2.png", pngBytes)

	p.choose("#pdfc-i2p-drop", jpgPath, pngPath)
	p.wait("images listed", `() => document.querySelectorAll('#pdfc-i2p-list .pdf-file-row').length === 2`)

	// Reorder slide2.png up to first page.
	moveUp := p.find(`() => document.querySelector('#pdfc-i2p-list .pdf-file-row:nth-child(2) button[aria-label="Move slide2.png up"]')`)
	p.click(moveUp)
	p.wait("reordered images", `() => document.querySelector('#pdfc-i2p-list .pdf-file-row:first-child .pdf-file-name').textContent === 'slide2.png'`)

	p.set("#pdfc-page-size", "a4")
	p.set("#pdfc-orientation", "auto")
	p.set("#pdfc-margin", "small")

	pdfName, builtPDF := p.download(func() { p.click("#pdfc-i2p-build") })
	if pdfName != "images.pdf" {
		t.Errorf("built PDF filename = %q, want images.pdf", pdfName)
	}
	insp, err := pdfconv.InspectPDFPages(builtPDF, "all")
	if err != nil {
		t.Fatalf("InspectPDFPages on browser-built PDF failed: %v", err)
	}
	if insp.TotalPages != 2 {
		t.Fatalf("built PDF page count = %d, want 2", insp.TotalPages)
	}
	// Page 1 is slide2.png (FlateDecode + SMask, portrait A4), Page 2 is slide1.jpg (DCTDecode, landscape A4).
	if len(insp.Pages[0].Images) != 1 || insp.Pages[0].Images[0].Filter != "FlateDecode" || !insp.Pages[0].Images[0].HasSMask {
		t.Errorf("page 1 image unexpected: %+v", insp.Pages[0].Images)
	}
	if len(insp.Pages[1].Images) != 1 || insp.Pages[1].Images[0].Filter != "DCTDecode" {
		t.Errorf("page 2 image unexpected: %+v", insp.Pages[1].Images)
	}

	// Tab 1 failure path: non-image file.
	badImg := tempFile(t, "bad.txt", []byte("not an image"))
	p.choose("#pdfc-i2p-drop", badImg)
	p.wait("non-image error", `() => document.querySelector('#pdfc-i2p-status').textContent.includes('bad.txt')`)
	if msg, kind := p.status("#pdfc-i2p-status"); kind != "error" || !strings.Contains(msg, "bad.txt") {
		t.Errorf("non-image status = %q (%s), want error", msg, kind)
	}

	// --- Tab 2: PDF -> Images ---
	p.click("#pdfc-tab-pdf2img-tab")
	builtPath := tempFile(t, "deck.pdf", builtPDF)
	p.choose("#pdfc-p2i-drop", builtPath)
	p.wait("pdf loaded", `() => !document.querySelector('#pdfc-p2i-controls').hidden`)

	// Invalid page range rejected cleanly.
	p.fill("#pdfc-p2i-range", "99")
	p.click("#pdfc-p2i-render")
	p.wait("bad page range error", `() => document.querySelector('#pdfc-p2i-status .status-error').textContent.toLowerCase().includes('out of range')`)
	if msg, kind := p.status("#pdfc-p2i-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "out of range") {
		t.Errorf("bad page range status = %q (%s), want out of range error", msg, kind)
	}

	// Render both pages at 1x as PNG and download both single image and ZIP.
	p.fill("#pdfc-p2i-range", "1-2")
	p.set("#pdfc-p2i-format", "png")
	p.set("#pdfc-p2i-scale", "1")
	p.click("#pdfc-p2i-render")
	p.wait("thumbnails rendered", `() => document.querySelectorAll('#pdfc-p2i-grid .pdfc-thumb-card').length === 2 && !document.querySelector('#pdfc-p2i-zip').disabled`)

	dlPage1 := p.find(`() => document.querySelector('#pdfc-p2i-grid .pdfc-thumb-card:first-child button')`)
	p1Name, p1Bytes := p.download(func() { p.click(dlPage1) })
	if p1Name != "deck-page-1.png" {
		t.Errorf("page 1 PNG name = %q, want deck-page-1.png", p1Name)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(p1Bytes)); err != nil || cfg.Width < 100 || cfg.Height < 100 {
		t.Fatalf("rendered page 1 PNG invalid: cfg=%+v err=%v", cfg, err)
	}

	zipName, zipBytes := p.download(func() { p.click("#pdfc-p2i-zip") })
	if zipName != "deck-pages.zip" {
		t.Errorf("pages ZIP name = %q, want deck-pages.zip", zipName)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("pages ZIP invalid: err=%v files=%d", err, len(zr.File))
	}

	// Tab 2 failure path: encrypted PDF rejected.
	encBytes := bytes.Replace(
		pdftool.BuildSamplePDF([]pdftool.SamplePage{{Text: "Secret"}}),
		[]byte("/Root 1 0 R >>"),
		[]byte("/Root 1 0 R /Encrypt << /V 2 /R 3 >> >>"),
		1,
	)
	encPath := tempFile(t, "locked.pdf", encBytes)
	p.choose("#pdfc-p2i-drop", encPath)
	p.wait("encrypted PDF error", `() => document.querySelector('#pdfc-p2i-status').textContent.includes('locked.pdf')`)
	if msg, kind := p.status("#pdfc-p2i-status"); kind != "error" || !strings.Contains(strings.ToLower(msg), "encrypted") {
		t.Errorf("encrypted PDF status = %q (%s), want encrypted error", msg, kind)
	}

	// --- Tab 3: PDF Compressor ---
	p.click("#pdfc-tab-compress-tab")
	hiJPG := makeRichJPEG(t, 640, 480, 98)
	var bloat bytes.Buffer
	bloat.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	offs := make([]int, 9)
	wObj := func(num int, body string) {
		offs[num] = bloat.Len()
		fmt.Fprintf(&bloat, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	wObj(1, "<< /Type /Catalog /Pages 2 0 R /Metadata 7 0 R >>")
	wObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	wObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im1 5 0 R >> >> /Contents 4 0 R >>")
	cont := "q 500 0 0 375 56 200 cm /Im1 Do Q\n% " + strings.Repeat("padding-", 50) + "\n"
	wObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(cont), cont))
	offs[5] = bloat.Len()
	fmt.Fprintf(&bloat, "5 0 obj\n<< /Type /XObject /Subtype /Image /Width 640 /Height 480 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", len(hiJPG))
	bloat.Write(hiJPG)
	bloat.WriteString("\nendstream\nendobj\n")
	wObj(6, "<< /Author (Private Author) /Title (Draft) >>")
	xmp := "<x:xmpmeta>" + strings.Repeat("meta-", 80) + "</x:xmpmeta>"
	wObj(7, fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>\nstream\n%s\nendstream", len(xmp), xmp))
	wObj(8, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", 1000, strings.Repeat("X", 1000)))
	xrefOff := bloat.Len()
	bloat.WriteString("xref\n0 9\n0000000000 65535 f \n")
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&bloat, "%010d 00000 n \n", offs[i])
	}
	fmt.Fprintf(&bloat, "trailer\n<< /Size 9 /Root 1 0 R /Info 6 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefOff)

	bloatPath := tempFile(t, "bloated.pdf", bloat.Bytes())
	p.choose("#pdfc-cmp-drop", bloatPath)
	p.wait("compress loaded", `() => !document.querySelector('#pdfc-cmp-controls').hidden`)
	p.set("#pdfc-cmp-preset", "maximum")
	p.click("#pdfc-cmp-run")
	p.wait("compressed result", `() => !document.querySelector('#pdfc-cmp-result').hidden && !document.querySelector('#pdfc-cmp-download').disabled`)

	cmpName, cmpBytes := p.download(func() { p.click("#pdfc-cmp-download") })
	if cmpName != "bloated-compressed.pdf" {
		t.Errorf("compressed filename = %q, want bloated-compressed.pdf", cmpName)
	}
	if len(cmpBytes) >= bloat.Len() {
		t.Errorf("compressed PDF did not shrink: before=%d after=%d", bloat.Len(), len(cmpBytes))
	}
	if bytes.Contains(cmpBytes, []byte("Private Author")) || bytes.Contains(cmpBytes, []byte("xmpmeta")) {
		t.Error("compressed PDF still contains stripped metadata")
	}
	if doc, err := pdftool.Parse(cmpBytes); err != nil || len(doc.Pages) != 1 {
		t.Fatalf("compressed PDF failed pdftool.Parse: err=%v doc=%+v", err, doc)
	}

	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("pdf-converter loaded WASM unexpectedly: %+v", calls)
	}
	var styled int
	p.run(&styled, `() => document.querySelectorAll('[style]').length`)
	if styled != 0 {
		t.Errorf("pdf-converter has %d elements with inline style attribute", styled)
	}
}

// sineWAV makes a WAV file of sine waves, one frequency and amplitude per channel.
func sineWAV(t *testing.T, rate int, seconds float64, bits int, freqs, amps []float64) []byte {
	t.Helper()
	n := int(float64(rate) * seconds)
	ch := make([][]float32, len(freqs))
	for c := range ch {
		ch[c] = make([]float32, n)
		for i := range n {
			ch[c][i] = float32(amps[c] * math.Sin(2*math.Pi*freqs[c]*float64(i)/float64(rate)))
		}
	}
	data, err := audioconv.EncodeWAV(ch, rate, bits)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// heard is what a browser makes of an audio file: how long it is and how loud,
// and how much of it is a sine wave of one frequency (0 to 1).
type heard struct {
	Length   int     `json:"length"`
	Rate     int     `json:"rate"`
	Channels int     `json:"channels"`
	RMS      float64 `json:"rms"`
	Tone     float64 `json:"tone"`
	Hertz    float64 `json:"hertz"`
}

func (p *page) hear(data []byte, rate int, hz float64) heard {
	p.t.Helper()
	var got heard
	p.run(&got, `async (encoded, rate, hz) => {
		const bytes = Uint8Array.from(atob(encoded), (c) => c.charCodeAt(0));
		const buffer = await new OfflineAudioContext(1, 1, rate).decodeAudioData(bytes.buffer);
		const x = buffer.getChannelData(0);
		let energy = 0;
		let re = 0;
		let im = 0;
		let crossings = 0;
		const from = Math.floor(x.length / 4);
		const to = Math.floor((x.length * 3) / 4);
		for (let i = 0; i < x.length; i++) {
			energy += x[i] * x[i];
			const angle = (2 * Math.PI * hz * i) / buffer.sampleRate;
			re += x[i] * Math.cos(angle);
			im += x[i] * Math.sin(angle);
			if (i > from && i < to && x[i - 1] < 0 && x[i] >= 0) crossings++;
		}
		const rms = Math.sqrt(energy / x.length);
		const amplitude = (2 * Math.hypot(re, im)) / x.length;
		return {
			length: x.length, rate: buffer.sampleRate, channels: buffer.numberOfChannels, rms,
			tone: rms > 0 ? amplitude / (rms * Math.SQRT2) : 0,
			hertz: crossings / ((to - from) / buffer.sampleRate),
		};
	}`, base64.StdEncoding.EncodeToString(data), rate, hz)
	return got
}

func TestAudioConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/audio-converter/")
	if p.visible("#ac-source") || p.visible("#ac-result") || p.visible("#ac-batch") {
		t.Error("nothing should be shown before a file is chosen")
	}
	var disabled bool
	p.run(&disabled, `() => document.getElementById('ac-convert').disabled`)
	if !disabled {
		t.Error("Convert must be disabled until there is audio")
	}

	load := func(path, name string) {
		t.Helper()
		p.choose("#ac-drop", path)
		p.wait("the audio "+name, `(name) => !document.getElementById('ac-source').hidden
			&& document.getElementById('ac-source-name').textContent === name && !document.getElementById('ac-convert').disabled`, name)
	}
	convertTo := func(format string, settings map[string]string) (string, []byte) {
		t.Helper()
		p.click(`#ac-formats [data-format="` + format + `"]`)
		for selector, value := range settings {
			p.set(selector, value)
		}
		p.click("#ac-convert")
		p.wait("the "+format+" result", `() => !document.getElementById('ac-result').hidden && !document.getElementById('ac-convert').disabled`)
		if message, kind := p.status("#ac-status"); kind == "error" {
			t.Fatalf("converting to %s failed: %s", format, message)
		}
		return p.download(func() { p.click("#ac-download") })
	}
	failure := func(what string, want ...string) {
		t.Helper()
		p.waitFor(waitTimeout, what, `() => document.querySelector('#ac-status .status-error').textContent !== ''`)
		message, kind := p.status("#ac-status")
		if kind != "error" {
			t.Errorf("%s: shown as %q, want an error", what, kind)
		}
		for _, w := range want {
			if !strings.Contains(message, w) {
				t.Errorf("%s: the message %q lacks %q", what, message, w)
			}
		}
		if strings.Contains(message, "NaN") || strings.Contains(message, "undefined") || strings.Contains(message, "[object") {
			t.Errorf("%s: the message %q is not fit to read", what, message)
		}
	}

	// A real second of 440 Hz.
	tone := sineWAV(t, 44100, 1, 16, []float64{440}, []float64{0.5})
	tonePath := tempFile(t, "tone 440.wav", tone)
	load(tonePath, "tone 440.wav")
	stats := p.text("#ac-source-stats")
	for _, want := range []string{"1.00 s", "44.1 kHz", "mono"} {
		if !strings.Contains(stats, want) {
			t.Errorf("the metadata %q lacks %q", stats, want)
		}
	}
	if !p.visible("#ac-wave") || !p.visible("#ac-audio-in") {
		t.Error("the waveform and the player must be shown")
	}

	// The waveform is drawn in the colour of the text, in either theme.
	ink := func() (pixels int, red float64) {
		var got struct {
			N int     `json:"n"`
			R float64 `json:"r"`
		}
		p.run(&got, `() => {
			const canvas = document.getElementById('ac-wave');
			const data = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
			let n = 0;
			let r = 0;
			for (let i = 0; i < data.length; i += 4) if (data[i + 3] > 200) { n++; r += data[i]; }
			return { n, r: n ? r / n : 0 };
		}`)
		return got.N, got.R
	}
	pixels, before := ink()
	if pixels < 200 {
		t.Errorf("the waveform has %d inked pixels", pixels)
	}
	p.click("#theme-toggle")
	p.waitFor(waitTimeout, "the waveform in the other theme", `(was) => {
		const canvas = document.getElementById('ac-wave');
		const data = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
		let n = 0;
		let r = 0;
		for (let i = 0; i < data.length; i += 4) if (data[i + 3] > 200) { n++; r += data[i]; }
		return n > 0 && Math.abs(r / n - was) > 100;
	}`, before)
	p.click("#theme-toggle")
	p.waitFor(waitTimeout, "the waveform in the first theme again", `(was) => {
		const canvas = document.getElementById('ac-wave');
		const data = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
		let n = 0;
		let r = 0;
		for (let i = 0; i < data.length; i += 4) if (data[i + 3] > 200) { n++; r += data[i]; }
		return n > 0 && Math.abs(r / n - was) < 20;
	}`, before)

	// WAV to Ogg Opus.
	name, ogg := convertTo("ogg", map[string]string{"#ac-bitrate": "128"})
	if name != "tone 440.ogg" {
		t.Fatalf("saved %q, want tone 440.ogg", name)
	}
	info, err := audioconv.ReadOgg(ogg)
	if err != nil {
		t.Fatalf("the Ogg file is not valid: %v", err)
	}
	if info.Channels != 1 || info.InputRate != 48000 || len(info.Packets) < 50 {
		t.Errorf("the Ogg file has %d channels, input rate %d and %d packets", info.Channels, info.InputRate, len(info.Packets))
	}
	if last := info.Granules[len(info.Granules)-1]; last != uint64(info.PreSkip)+48000 {
		t.Errorf("the last granule is %d, want pre-skip %d + 48000", last, info.PreSkip)
	}
	sizes := p.text("#ac-result-stats")
	for _, want := range []string{"Original", "Result", "Change", "smaller", "resampled to 48 kHz"} {
		if !strings.Contains(sizes, want) {
			t.Errorf("the size comparison %q lacks %q", sizes, want)
		}
	}
	opus := p.hear(ogg, 48000, 440)
	// Opus is written in packets of 20 ms, and a browser plays the last one whole.
	if opus.Length < 48000 || opus.Length > 48000+960 || opus.Tone < 0.95 || math.Abs(opus.Hertz-440) > 5 {
		t.Errorf("the browser hears %+v in the Ogg file, want 1 s of 440 Hz", opus)
	}

	// The Ogg file, fed back in, to MP3.
	oggPath := tempFile(t, "tone 440.ogg", ogg)
	load(oggPath, "tone 440.ogg")
	stats = p.text("#ac-source-stats")
	// Opus is written in packets of 20 ms, so the second may be a little longer.
	for _, want := range []string{"1.0", "48 kHz", "mono"} {
		if !strings.Contains(stats, want) {
			t.Errorf("the metadata of the Ogg file %q lacks %q", stats, want)
		}
	}
	name, mp3 := convertTo("mp3", map[string]string{"#ac-bitrate": "128"})
	if name != "tone 440.mp3" {
		t.Fatalf("saved %q, want tone 440.mp3", name)
	}
	m, err := audioconv.ReadMP3(mp3)
	if err != nil {
		t.Fatalf("the MP3 file is not valid: %v", err)
	}
	if !m.HasInfo || m.Samples < 48000 || m.Samples > 48000+960 || m.Frames[0].Rate != 48000 || m.Frames[1].Kbps != 128 || m.Frames[1].Channel != 1 {
		t.Errorf("the MP3 file is %+v", m.Frames[:2])
	}
	for i, f := range m.Frames {
		if mp3[f.Offset] != 0xff || mp3[f.Offset+1]&0xe0 != 0xe0 {
			t.Fatalf("frame %d at %d does not start with the sync word", i, f.Offset)
		}
	}
	heardMP3 := p.hear(mp3, 48000, 440)
	if heardMP3.Length != m.Samples || heardMP3.Tone < 0.95 || math.Abs(heardMP3.Hertz-440) > 5 || heardMP3.RMS < 0.2 {
		t.Errorf("the browser hears %+v in the MP3 file, want 1 s of 440 Hz", heardMP3)
	}

	// WAV to FLAC is lossless.
	load(tonePath, "tone 440.wav")
	name, flac := convertTo("flac", map[string]string{"#ac-depth": "16"})
	if name != "tone 440.flac" || !bytes.HasPrefix(flac, []byte("fLaC")) {
		t.Fatalf("saved %d bytes as %q, want a FLAC file", len(flac), name)
	}
	flacInfo, decoded, err := audioconv.DecodeFLAC(flac)
	if err != nil {
		t.Fatalf("the FLAC file fails its own checks: %v", err)
	}
	original, err := audioconv.DecodeWAV(tone)
	if err != nil {
		t.Fatal(err)
	}
	// The browser's own decoder sets what "the audio that went in" is; it may differ from the file by a rounding.
	var browser []int32
	p.run(&browser, `async (encoded) => {
		const bytes = Uint8Array.from(atob(encoded), (c) => c.charCodeAt(0));
		const buffer = await new OfflineAudioContext(1, 1, 44100).decodeAudioData(bytes.buffer);
		return Array.from(buffer.getChannelData(0), (v) => Math.max(-32768, Math.min(32767, Math.floor(v * 32768 + 0.5))));
	}`, base64.StdEncoding.EncodeToString(tone))
	for i := range original.Ints[0] {
		if d := browser[i] - original.Ints[0][i]; d < -1 || d > 1 {
			t.Fatalf("the browser decoded sample %d of the WAV as %d, the file holds %d", i, browser[i], original.Ints[0][i])
		}
	}
	if flacInfo.Rate != 44100 || flacInfo.Channels != 1 || flacInfo.Total != 44100 || !slices.Equal(decoded.Ints[0], browser) {
		diff, first := int32(0), -1
		for i := range min(len(decoded.Ints[0]), len(original.Ints[0])) {
			if d := max(decoded.Ints[0][i]-original.Ints[0][i], original.Ints[0][i]-decoded.Ints[0][i]); d > diff {
				diff = d
				if first < 0 {
					first = i
				}
			}
		}
		t.Errorf("the FLAC file holds %+v, which is not the audio that went in (largest difference %d, first at %d)", flacInfo, diff, first)
	}
	if len(flac) >= len(tone) {
		t.Errorf("the FLAC file is %d bytes, not smaller than the WAV's %d", len(flac), len(tone))
	}
	if h := p.hear(flac, 44100, 440); h.Length != 44100 || h.Tone < 0.99 {
		t.Errorf("the browser hears %+v in the FLAC file", h)
	}

	// WAV to WAV: two seconds of stereo, trimmed, mixed to mono and normalised.
	stereo := sineWAV(t, 44100, 2, 16, []float64{440, 440}, []float64{0.2, 0.1})
	stereoPath := tempFile(t, "stereo.wav", stereo)
	load(stereoPath, "stereo.wav")
	if stats := p.text("#ac-source-stats"); !strings.Contains(stats, "2.00 s") || !strings.Contains(stats, "stereo") {
		t.Errorf("the metadata %q is not that of two seconds of stereo", stats)
	}
	p.click("#ac-normalize")
	name, wav := convertTo("wav", map[string]string{"#ac-depth": "16", "#ac-channels": "1", "#ac-trim-start": "0.5", "#ac-trim-end": "1.5"})
	if name != "stereo.wav" {
		t.Fatalf("saved %q, want stereo.wav", name)
	}
	made, err := audioconv.DecodeWAV(wav)
	if err != nil {
		t.Fatalf("the WAV file is not valid: %v", err)
	}
	if made.Rate != 44100 || len(made.Channels) != 1 || len(made.Ints[0]) != 44100 || made.Bits != 16 {
		t.Errorf("the WAV file has rate %d, %d channels, %d samples, %d bits; want 44100, 1, 44100, 16", made.Rate, len(made.Channels), len(made.Ints[0]), made.Bits)
	}
	peak := int32(0)
	for _, v := range made.Ints[0] {
		peak = max(peak, v, -v)
	}
	if want := int32(math.Round(math.Pow(10, -1.0/20) * 32768)); peak < want-3 || peak > want+1 {
		t.Errorf("the peak is %d, want about %d (−1 dBFS)", peak, want)
	}
	if h := p.hear(wav, 44100, 440); h.Length != 44100 || h.Channels != 1 || h.Tone < 0.99 {
		t.Errorf("the browser hears %+v in the WAV file", h)
	}
	if steps := p.text("#ac-result-stats"); !strings.Contains(steps, "trimmed to 1.00 s") || !strings.Contains(steps, "normalised") {
		t.Errorf("the steps %q do not say what was done", steps)
	}

	// Mistakes are said plainly, and nothing is converted.
	p.click("#ac-normalize")
	p.set("#ac-trim-start", "5")
	p.set("#ac-trim-end", "")
	p.click("#ac-convert")
	failure("a trim start beyond the audio", "outside the audio")
	if p.visible("#ac-result") {
		t.Error("a failed conversion must not show a result")
	}
	p.set("#ac-trim-start", "1.5")
	p.set("#ac-trim-end", "0.5")
	p.click("#ac-convert")
	failure("a trim that ends before it starts", "before the trim end")
	p.set("#ac-trim-start", "")
	p.set("#ac-trim-end", "")

	silent := tempFile(t, "silence.wav", sineWAV(t, 44100, 0.5, 16, []float64{440}, []float64{0}))
	load(silent, "silence.wav")
	p.click("#ac-normalize")
	p.click("#ac-convert")
	failure("normalising silence", "silent")
	p.click("#ac-normalize")

	p.choose("#ac-drop", tempFile(t, "notes.mp3", []byte("these are not the sound of anything at all, just words")))
	failure("a file that is not audio", "not an audio file")
	if p.visible("#ac-source") {
		t.Error("a file that is not audio must not be shown as audio")
	}
	p.run(&disabled, `() => document.getElementById('ac-convert').disabled`)
	if !disabled {
		t.Error("Convert must be disabled when nothing could be read")
	}
	p.choose("#ac-drop", tempFile(t, "broken.flac", append([]byte("fLaC\x00\x00\x00\x22"), noise(300)...)))
	failure("a damaged file", "The file broken.flac")

	// What the browser can encode decides what is offered.
	var support struct{ Opus, AAC, OpusOff, AACOff bool }
	p.run(&support, `async () => {
		const off = (format) => document.querySelector('#ac-formats [data-format="' + format + '"]').disabled;
		const ask = async (config) => typeof AudioEncoder !== 'undefined' && (await AudioEncoder.isConfigSupported(config)).supported === true;
		return {
			opus: await ask({ codec: 'opus', sampleRate: 48000, numberOfChannels: 2, bitrate: 128000 }),
			aac: await ask({ codec: 'mp4a.40.2', sampleRate: 44100, numberOfChannels: 2, bitrate: 128000, aac: { format: 'aac' } }),
			opusOff: off('ogg') && off('webm'), aacOff: off('m4a'),
		};
	}`)
	if !support.Opus || support.OpusOff {
		t.Errorf("Opus: supported %v, offered %v", support.Opus, !support.OpusOff)
	}
	if support.AAC == support.AACOff {
		t.Errorf("AAC: supported %v, disabled %v", support.AAC, support.AACOff)
	}
	if !support.AAC {
		if note := p.text("#ac-format-note"); !strings.Contains(note, "M4A (AAC) is unavailable") {
			t.Errorf("the note %q does not say why M4A is off", note)
		}
	}

	// Several files at once: a list, and a ZIP of the results.
	p.choose("#ac-drop", tonePath, stereoPath)
	p.wait("two files listed", `() => !document.getElementById('ac-batch').hidden && document.querySelectorAll('#ac-queue tr').length === 2
		&& !document.getElementById('ac-convert').disabled`)
	p.click(`#ac-formats [data-format="webm"]`)
	p.set("#ac-bitrate", "96")
	p.set("#ac-channels", "0")
	p.set("#ac-trim-start", "")
	p.set("#ac-trim-end", "")
	p.click("#ac-convert")
	p.wait("both converted", `() => document.getElementById('ac-batch-summary').textContent.includes('→') && !document.getElementById('ac-convert').disabled`)
	zipName, zipData := p.download(func() { p.click("#ac-download-zip") })
	bundle, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil || zipName != "converted-audio.zip" || len(bundle.File) != 2 {
		t.Fatalf("saved %q, which reads as %v with %v", zipName, bundle, err)
	}
	for _, f := range bundle.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		web, err := audioconv.ReadWebM(data)
		want := map[string]int{"tone 440.webm": 1, "stereo.webm": 2}[f.Name]
		if err != nil || want == 0 || web.Channels != want {
			t.Errorf("entry %q: %v, want a WebM file with %d channels", f.Name, err, want)
		}
	}

	// M4A, where the browser can write AAC.
	if support.AAC {
		load(tonePath, "tone 440.wav")
		name, m4a := convertTo("m4a", map[string]string{"#ac-bitrate": "128"})
		mp4, err := audioconv.ReadM4A(m4a)
		if name != "tone 440.m4a" || err != nil || mp4.SampleRate != 44100 || mp4.Samples != 44100 {
			t.Errorf("saved %q as %+v (%v)", name, mp4, err)
		}
	}
}

func TestVideoConverter(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/tools/video-converter/")

	// Probe WebCodecs availability in Chromium; with LU_E2E_REQUIRE_BROWSER=1 it must work.
	var hasWebCodecs bool
	p.run(&hasWebCodecs, `() => typeof VideoEncoder === 'function' && typeof VideoDecoder === 'function'`)
	if !hasWebCodecs {
		t.Fatal("Chromium E2E browser lacks WebCodecs VideoEncoder/VideoDecoder")
	}

	// 1. Generate real synthetic 2-second 960x540 MP4 sample clip in-browser.
	p.click("#vc-sample")
	p.waitFor(time.Minute, "sample clip loaded", `() => !document.querySelector('#vc-meta-card').hidden && !document.querySelector('#vc-convert').disabled`)
	if meta := p.text("#vc-meta"); !strings.Contains(meta, "MP4") || !strings.Contains(meta, "960×540") || strings.Contains(meta, "NaN") || strings.Contains(meta, "undefined") {
		t.Fatalf("unexpected sample metadata: %q", meta)
	}
	var inSrc string
	p.run(&inSrc, `() => document.querySelector('#vc-in-video').getAttribute('src') || ''`)
	if !strings.HasPrefix(inSrc, "blob:") {
		t.Errorf("expected blob: URL on input video preview, got %q", inSrc)
	}

	// Parse the generated sample MP4 size shown in the dropzone footer (avoids fetch(blob:) under connect-src 'self').
	sampleSizeText := p.text("#vc-drop .dropzone-file-size")
	var sampleApproxBytes float64
	switch {
	case strings.HasSuffix(sampleSizeText, " MB"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(sampleSizeText, " MB"), 64)
		if err != nil {
			t.Fatalf("parse sample MB size %q: %v", sampleSizeText, err)
		}
		sampleApproxBytes = v * 1024 * 1024
	case strings.HasSuffix(sampleSizeText, " KB"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(sampleSizeText, " KB"), 64)
		if err != nil {
			t.Fatalf("parse sample KB size %q: %v", sampleSizeText, err)
		}
		sampleApproxBytes = v * 1024
	default:
		t.Fatalf("unexpected sample size text: %q", sampleSizeText)
	}
	if sampleApproxBytes < 10_000 {
		t.Fatalf("generated sample MP4 unexpectedly small: %q", sampleSizeText)
	}

	// 2. Convert MP4 -> WebM: verify EBML 1A 45 DF A3 + webm DocType + VideoDecoder decodes frames!
	p.click("#vc-fmt-webm")
	p.click("#vc-convert")
	msg, kind := p.waitStatus("#vc-status")
	if kind != "ok" {
		t.Fatalf("MP4->WebM failed: %q (%s)", msg, kind)
	}
	webmName, webmBytes := p.download(func() { p.click("#vc-download") })
	if webmName != "sample-clip.webm" {
		t.Errorf("WebM filename = %q, want sample-clip.webm", webmName)
	}
	if len(webmBytes) < 32 || !bytes.Equal(webmBytes[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		t.Fatalf("WebM output missing EBML magic: len=%d", len(webmBytes))
	}
	ebml, err := videoconv.ParseEBML(webmBytes)
	if err != nil {
		t.Fatalf("ParseEBML on downloaded WebM failed: %v", err)
	}
	if ebml.DocType != "webm" || !ebml.HasCues || len(ebml.Tracks) == 0 {
		t.Fatalf("unexpected WebM structure: docType=%q cues=%v tracks=%d", ebml.DocType, ebml.HasCues, len(ebml.Tracks))
	}
	var webmVideo *videoconv.EBMLTrack
	for i := range ebml.Tracks {
		if ebml.Tracks[i].Kind == "video" {
			webmVideo = &ebml.Tracks[i]
			break
		}
	}
	if webmVideo == nil || len(webmVideo.Samples) < 10 {
		t.Fatalf("WebM missing decoded video samples: %+v", webmVideo)
	}
	// Verify browser VideoDecoder decodes the muxed WebM video frames!
	type chunkSpec struct {
		Data string `json:"data"`
		Key  bool   `json:"key"`
		Ts   int64  `json:"ts"`
		Dur  int64  `json:"dur"`
	}
	decodeCount := min(len(webmVideo.Samples), 12)
	chunks := make([]chunkSpec, decodeCount)
	for i := range decodeCount {
		s := webmVideo.Samples[i]
		chunks[i] = chunkSpec{
			Data: base64.StdEncoding.EncodeToString(webmBytes[s.Offset : s.Offset+int64(s.Size)]),
			Key:  s.IsKeyframe,
			Ts:   s.TimestampUs,
			Dur:  s.DurationUs,
		}
	}
	var decodedFrames struct {
		Count  int `json:"count"`
		Width  int `json:"width"`
		Height int `json:"height"`
	}
	p.run(&decodedFrames, `async (codec, w, h, chunks) => {
		let count = 0, outW = 0, outH = 0, err = null;
		const dec = new VideoDecoder({
			output: (frame) => {
				count++;
				outW = frame.displayWidth;
				outH = frame.displayHeight;
				frame.close();
			},
			error: (e) => { err = e; },
		});
		dec.configure({ codec, codedWidth: w, codedHeight: h });
		for (const c of chunks) {
			const bin = atob(c.data);
			const u8 = new Uint8Array(bin.length);
			for (let i = 0; i < bin.length; i++) u8[i] = bin.charCodeAt(i);
			dec.decode(new EncodedVideoChunk({ type: c.key ? 'key' : 'delta', timestamp: c.ts, duration: c.dur, data: u8 }));
		}
		await dec.flush();
		dec.close();
		if (err) throw err;
		return { count, width: outW, height: outH };
	}`, webmVideo.CodecString, webmVideo.Width, webmVideo.Height, chunks)
	if decodedFrames.Count != decodeCount || decodedFrames.Width != 960 || decodedFrames.Height != 540 {
		t.Errorf("WebM VideoDecoder check got %+v, want count=%d 960x540", decodedFrames, decodeCount)
	}

	// 3. Compress MP4 with Compact + 480p + Strip audio -> verify valid ftyp/moov/mdat MP4, 480p, no audio, smaller size!
	p.click("#vc-fmt-mp4")
	p.set("#vc-preset", "compact")
	p.set("#vc-res", "480p")
	p.click("#vc-strip-audio")
	p.click("#vc-convert")
	msg, kind = p.waitStatus("#vc-status")
	if kind != "ok" {
		t.Fatalf("MP4 compress failed: %q (%s)", msg, kind)
	}
	mp4Name, mp4Bytes := p.download(func() { p.click("#vc-download") })
	if mp4Name != "sample-clip.mp4" {
		t.Errorf("MP4 filename = %q, want sample-clip.mp4", mp4Name)
	}
	if len(mp4Bytes) < 32 || string(mp4Bytes[4:8]) != "ftyp" {
		t.Fatalf("compressed MP4 missing ftyp box")
	}
	compMP4, err := videoconv.ParseMP4(mp4Bytes)
	if err != nil {
		t.Fatalf("ParseMP4 on compressed MP4 failed: %v", err)
	}
	if len(compMP4.Tracks) != 1 || compMP4.Tracks[0].Kind != "video" {
		t.Fatalf("expected 1 video-only track after Strip audio, got %d tracks: %+v", len(compMP4.Tracks), compMP4.Tracks)
	}
	if compMP4.Tracks[0].Width != 854 || compMP4.Tracks[0].Height != 480 {
		t.Errorf("compressed MP4 dims = %dx%d, want 854x480", compMP4.Tracks[0].Width, compMP4.Tracks[0].Height)
	}
	if float64(len(mp4Bytes)) >= sampleApproxBytes {
		t.Errorf("compressed MP4 (%d B) is not smaller than sample input (%s)", len(mp4Bytes), sampleSizeText)
	}
	if statsText := p.text("#vc-result-stats"); strings.Contains(statsText, "NaN") || strings.Contains(statsText, "undefined") || !strings.Contains(statsText, "smaller") {
		t.Errorf("unexpected result stats: %q", statsText)
	}

	// 4. Convert MP4 -> Animated GIF: verify GIF89a + Netscape loop + 0x3B terminator + stdlib decode!
	p.click("#vc-fmt-gif")
	p.click("#vc-convert")
	msg, kind = p.waitStatus("#vc-status")
	if kind != "ok" {
		t.Fatalf("MP4->GIF failed: %q (%s)", msg, kind)
	}
	gifName, gifBytes := p.download(func() { p.click("#vc-download") })
	if gifName != "sample-clip.gif" {
		t.Errorf("GIF filename = %q, want sample-clip.gif", gifName)
	}
	if !bytes.HasPrefix(gifBytes, []byte("GIF89a")) || gifBytes[len(gifBytes)-1] != 0x3B {
		t.Fatalf("invalid GIF header/terminator")
	}
	gifInfo, err := videoconv.InspectGIF(gifBytes)
	if err != nil {
		t.Fatalf("InspectGIF failed: %v", err)
	}
	if !gifInfo.HasNetscape || gifInfo.Width > 480 || gifInfo.Height > 480 || gifInfo.FrameCount < 2 {
		t.Errorf("unexpected GIF metadata: %+v", gifInfo)
	}
	if decodedGIF, err := gif.DecodeAll(bytes.NewReader(gifBytes)); err != nil || len(decodedGIF.Image) != gifInfo.FrameCount {
		t.Errorf("stdlib gif.DecodeAll failed: err=%v", err)
	}

	// 5. Extract Audio -> WAV: verify valid RIFF/WAVE header!
	p.click("#vc-fmt-wav")
	p.click("#vc-convert")
	msg, kind = p.waitStatus("#vc-status")
	if kind != "ok" {
		t.Fatalf("Extract WAV failed: %q (%s)", msg, kind)
	}
	wavName, wavBytes := p.download(func() { p.click("#vc-download") })
	if wavName != "sample-clip.wav" {
		t.Errorf("WAV filename = %q, want sample-clip.wav", wavName)
	}
	if len(wavBytes) <= 44 || string(wavBytes[0:4]) != "RIFF" || string(wavBytes[8:12]) != "WAVE" {
		t.Fatalf("invalid WAV output: len=%d", len(wavBytes))
	}

	// 6. Extract Audio -> OGG/Opus: verify OggS + OpusHead + CRCs!
	p.click("#vc-fmt-ogg")
	p.click("#vc-convert")
	msg, kind = p.waitStatus("#vc-status")
	if kind != "ok" {
		t.Fatalf("Extract OGG/Opus failed: %q (%s)", msg, kind)
	}
	oggName, oggBytes := p.download(func() { p.click("#vc-download") })
	if oggName != "sample-clip.ogg" {
		t.Errorf("OGG filename = %q, want sample-clip.ogg", oggName)
	}
	oggInfo, err := videoconv.VerifyOggOpus(oggBytes)
	if err != nil || oggInfo.DurationSec < 1.5 {
		t.Fatalf("VerifyOggOpus failed: info=%+v err=%v", oggInfo, err)
	}

	// 7. Failure paths: corrupt non-video file, unsupported AVI, and >30s GIF guard!
	badFile := tempFile(t, "corrupt.bin", []byte("definitely not a video file"))
	p.choose("#vc-drop", badFile)
	p.wait("corrupt error", `() => document.querySelector('#vc-status .status-error').textContent !== ''`)
	if errMsg, errKind := p.status("#vc-status"); errKind != "error" || errMsg == "" {
		t.Errorf("corrupt file status = %q (%s), want error", errMsg, errKind)
	}

	aviFile := tempFile(t, "legacy.avi", []byte{'R', 'I', 'F', 'F', 64, 0, 0, 0, 'A', 'V', 'I', ' ', 0, 0, 0, 0})
	p.choose("#vc-drop", aviFile)
	p.wait("AVI error", `() => document.querySelector('#vc-status .status-error').textContent.includes('AVI')`)
	if errMsg, errKind := p.status("#vc-status"); errKind != "error" || !strings.Contains(errMsg, "AVI") {
		t.Errorf("AVI file status = %q (%s), want AVI error", errMsg, errKind)
	}

	// Synthesize a valid 35-second MP4 container to verify the 30-second GIF cap!
	longMP4, err := videoconv.MuxMP4(videoconv.MP4MuxConfig{
		Width:       640,
		Height:      360,
		VideoConfig: []byte{0x01, 0x42, 0x00, 0x1F, 0xFF, 0xE1, 0x00, 0x04, 0x67, 0x42, 0x00, 0x1F, 0x01, 0x00, 0x02, 0x68, 0xCE},
		VideoSamples: []videoconv.MP4Sample{
			{TimestampUs: 0, DurationUs: 35_000_000, IsKeyframe: true, Data: []byte{0, 0, 0, 4, 0x65, 1, 2, 3}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	longFile := tempFile(t, "long-clip.mp4", longMP4)
	p.choose("#vc-drop", longFile)
	p.wait("long clip loaded", `() => document.querySelector('#vc-meta').textContent.includes('35.0 s')`)
	p.click("#vc-fmt-gif")
	p.wait("GIF >30s warning visible", `() => !document.querySelector('#vc-gif-warning').hidden && document.querySelector('#vc-convert').disabled`)
	if warn := p.text("#vc-gif-warning"); !strings.Contains(warn, "30 seconds") {
		t.Errorf("GIF warning = %q, want mention of 30 seconds", warn)
	}

	// 8. Global assertions: zero WASM calls, zero inline styles, zero external requests.
	if calls := p.wasmCalls(); len(calls) != 0 {
		t.Errorf("video-converter loaded WASM unexpectedly: %+v", calls)
	}
	p.noInlineStyles()
	p.mu.Lock()
	for _, reqURL := range p.requests {
		if !strings.HasPrefix(reqURL, baseURL) && !strings.HasPrefix(reqURL, "blob:") && !strings.HasPrefix(reqURL, "data:") {
			t.Errorf("unexpected external network request: %s", reqURL)
		}
	}
	p.mu.Unlock()
}
