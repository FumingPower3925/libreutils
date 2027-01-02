package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

func decodeConfig(t *testing.T, data []byte) image.Config {
	t.Helper()
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func sizeText(w, h int) string {
	return fmt.Sprintf("%dx%d", w, h)
}

func TestIcons(t *testing.T) {
	site := built(t)
	decode := func(name string) *image.NRGBA {
		img, err := png.Decode(bytes.NewReader(site[name]))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		nrgba, ok := img.(*image.NRGBA)
		if !ok {
			// The encoder stores an image without transparency as RGB.
			bounds := img.Bounds()
			nrgba = image.NewNRGBA(bounds)
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					nrgba.Set(x, y, img.At(x, y))
				}
			}
		}
		return nrgba
	}
	opaque := func(img *image.NRGBA) bool {
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 0xff {
				return false
			}
		}
		return true
	}

	for _, tc := range []struct {
		name        string
		w, h        int
		transparent bool // rounded corners that show what is behind
	}{
		{"icon-192.png", 192, 192, true},
		{"icon-512.png", 512, 512, true},
		{"icon-maskable-512.png", 512, 512, false},
		{"apple-touch-icon.png", 180, 180, false},
		{"og-image.png", 1200, 630, false},
	} {
		img := decode(tc.name)
		if img.Bounds().Dx() != tc.w || img.Bounds().Dy() != tc.h {
			t.Errorf("%s is %dx%d, want %dx%d", tc.name, img.Bounds().Dx(), img.Bounds().Dy(), tc.w, tc.h)
		}
		if opaque(img) == tc.transparent {
			t.Errorf("%s: fully opaque = %v, want %v", tc.name, !tc.transparent, !tc.transparent)
		}
		corner, centre := img.NRGBAAt(0, 0), img.NRGBAAt(tc.w/2, tc.h/2)
		if tc.transparent && corner.A != 0 {
			t.Errorf("%s: the corner is not transparent", tc.name)
		}
		if !tc.transparent && (corner != brandStart) {
			t.Errorf("%s: the top left corner is %v, want the start of the gradient", tc.name, corner)
		}
		if centre.A != 0xff {
			t.Errorf("%s: the centre is not opaque", tc.name)
		}
		// The mark is white, and it is there.
		white := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] == 0xff && img.Pix[i+1] == 0xff && img.Pix[i+2] == 0xff && img.Pix[i+3] == 0xff {
				white++
			}
		}
		if share := white * 100 / (tc.w * tc.h); share < 3 || share > 30 {
			t.Errorf("%s: %d%% of the picture is white", tc.name, share)
		}
	}

	// A maskable icon may be cropped to a circle of 80% of its width: the
	// mark has to stay inside it.
	maskable := decode("icon-maskable-512.png")
	for y := range 512 {
		for x := range 512 {
			dx, dy := x-256, y-256
			if c := maskable.NRGBAAt(x, y); c.R == 0xff && c.G == 0xff && c.B == 0xff && dx*dx+dy*dy > 205*205 {
				t.Fatalf("the mark of the maskable icon reaches (%d, %d), outside the safe area", x, y)
			}
		}
	}

	favicon := string(site["favicon.svg"])
	if strings.Contains(favicon, "<text") || !strings.Contains(favicon, `<path d="M38 26V72H66"`) {
		t.Error("the favicon must draw its letter as a path, so that it does not depend on installed fonts")
	}
	// The icons are drawn from the same shapes as the favicon.
	if got := fmt.Sprint(markPath); got != "[{38 26} {38 72} {66 72}]" || markStroke != 12 || !strings.Contains(favicon, `stroke-width="12"`) {
		t.Errorf("the mark of the icons (%s) is not the path of the favicon", got)
	}
	for _, letter := range wordmark {
		if _, ok := wordmarkGlyphs[letter]; !ok {
			t.Errorf("no glyph for %q", letter)
		}
	}
}

func TestThemeContrast(t *testing.T) {
	if ratio, err := contrast("#000000", "#ffffff"); err != nil || ratio < 20.9 || ratio > 21.1 {
		t.Fatalf("contrast of black on white = %v, %v", ratio, err)
	}
	if ratio, _ := contrast("#777777", "#777777"); ratio != 1 {
		t.Fatalf("contrast of a colour with itself = %v", ratio)
	}
	if _, err := contrast("#fff", "#000000"); err == nil {
		t.Fatal("a short colour was accepted")
	}

	names := map[string]bool{}
	for _, token := range colorTokens {
		if names[token.name] {
			t.Errorf("colour %q is defined twice", token.name)
		}
		names[token.name] = true
	}
	check := func(pairs [][2]string, minimum float64, what string) {
		for _, pair := range pairs {
			for _, dark := range []bool{false, true} {
				ratio, err := contrast(tokenValue(pair[0], dark), tokenValue(pair[1], dark))
				if err != nil {
					t.Fatal(err)
				}
				if ratio < minimum {
					theme := map[bool]string{false: "light", true: "dark"}[dark]
					t.Errorf("%s theme: %s on %s has a contrast of %.2f, below the %.1f needed for %s", theme, pair[0], pair[1], ratio, minimum, what)
				}
			}
		}
	}
	check(textPairs, minTextContrast, "text")
	check(outlinePairs, minOutlineContrast, "outlines")
	if len(textPairs) < 25 {
		t.Errorf("only %d text pairs are checked", len(textPairs))
	}
}

var (
	rawColor  = regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|\b(?:rgb|rgba|hsl|hsla|hwb|lab|lch|oklab|oklch|color)\(`)
	namedOnly = regexp.MustCompile(`(?i):\s*(?:white|black|red|green|blue|gray|grey|silver|yellow|orange|purple)\s*[;}]`)
	varUse    = regexp.MustCompile(`var\(--lu-([a-z0-9-]+)\)`)
	classDef  = regexp.MustCompile(`\.([a-z][a-z0-9-]*)`)
	classAttr = regexp.MustCompile(` class="([^"]*)"`)
	classInJS = regexp.MustCompile(`class(?:Name)?:\s*'([^'$]*)'|classList\.(?:add|remove|toggle)\('([^']*)'`)
)

func TestStyleSheet(t *testing.T) {
	static := string(mustRead("assets/styles.css"))
	comments := regexp.MustCompile(`(?s)/\*.*?\*/`)
	rules := comments.ReplaceAllString(static, "")

	// Colours are named in theme.go and nowhere else.
	if found := rawColor.FindString(rules); found != "" {
		t.Errorf("styles.css names a colour directly: %q", found)
	}
	if found := namedOnly.FindString(rules); found != "" {
		t.Errorf("styles.css names a colour directly: %q", found)
	}
	defined := map[string]bool{}
	for _, token := range colorTokens {
		defined[token.name] = false
	}
	for _, match := range varUse.FindAllStringSubmatch(rules, -1) {
		if _, ok := defined[match[1]]; !ok {
			t.Errorf("styles.css uses --lu-%s, which is not defined", match[1])
		}
		defined[match[1]] = true
	}
	for name, used := range defined {
		if !used {
			t.Errorf("colour %q is defined but never used", name)
		}
	}
	if strings.Contains(rules, "var(--") && regexp.MustCompile(`var\(--(?:[^l]|l[^u])`).MatchString(rules) {
		t.Error("styles.css uses a custom property that is not a --lu- colour")
	}

	// The published sheet starts with the three sets of definitions.
	site := built(t)
	var sheet string
	for name, data := range site {
		if strings.HasPrefix(name, "assets/styles.") {
			sheet = string(data)
		}
	}
	if !strings.HasPrefix(sheet, ":root{color-scheme:light;--lu-bg:#e1e2e7;") ||
		!strings.Contains(sheet, `:root[data-theme="dark"]{color-scheme:dark;--lu-bg:#1a1b26;`) ||
		!strings.Contains(sheet, `@media (prefers-color-scheme:dark){:root:not([data-theme="light"]){color-scheme:dark;--lu-bg:#1a1b26;`) ||
		!strings.HasSuffix(sheet, static) {
		t.Error("the published style sheet does not start with the light, dark and automatic colour definitions")
	}
	if !strings.Contains(rules, "[hidden] {\n  display: none !important;") {
		t.Error("the hidden attribute must always win, because scripts rely on it")
	}

	// Every class a page or a script uses has a rule, and every rule is used.
	styled := map[string]bool{}
	for _, match := range classDef.FindAllStringSubmatch(rules, -1) {
		styled[match[1]] = false
	}
	use := func(where, class string) {
		if _, ok := styled[class]; !ok {
			t.Errorf("%s uses class %q, which has no rule in styles.css", where, class)
			return
		}
		styled[class] = true
	}
	for address, html := range pages(site) {
		for _, match := range classAttr.FindAllStringSubmatch(html, -1) {
			for class := range strings.FieldsSeq(match[1]) {
				use(address, class)
			}
		}
	}
	scripts := map[string][]byte{"core.js": mustRead("assets/core.js"), "home.js": mustRead("assets/home.js"), "palette.js": mustRead("assets/palette.js")}
	for _, tool := range tools.All {
		scripts[tool.Slug+"/tool.js"] = tool.Script
	}
	for name, script := range scripts {
		for _, match := range classInJS.FindAllSubmatch(script, -1) {
			for class := range strings.FieldsSeq(string(match[1]) + " " + string(match[2])) {
				use(name, class)
			}
		}
	}
	// Scripts build the status classes from a variable.
	for _, kind := range []string{"info", "ok", "warn", "error"} {
		use("lu.setStatus", "status-"+kind)
	}
	for class, used := range styled {
		if !used && !isNumericFragment(class) {
			t.Errorf("styles.css has a rule for .%s, which nothing uses", class)
		}
	}
}

// isNumericFragment reports matches of the class pattern that are really the
// fraction of a number, such as the "5rem" of "1.5rem".
func isNumericFragment(class string) bool {
	return regexp.MustCompile(`^(?:\d*(?:rem|em|px|s|ms|vw|vh|dvh|fr)?|\d+)$`).MatchString(class) ||
		regexp.MustCompile(`^[0-9]`).MatchString(class)
}

func TestScriptsParse(t *testing.T) {
	site := built(t)
	for _, script := range []struct {
		name   string
		module bool
	}{
		{"assets/core.js", true}, {"assets/home.js", true}, {"assets/palette.js", true},
		{"assets/theme-init.js", false}, {"assets/legacy-redirect.js", false}, {"assets/wasm-worker.js", false},
	} {
		jstest.Check(t, script.name, mustRead(script.name), script.module)
	}
	jstest.Check(t, "sw.js", site["sw.js"], false)
	for _, tool := range tools.All {
		jstest.Check(t, tool.Slug+"/tool.js", tool.Script, true)
	}

	// The scripts every page shares must stay small: they are what a visitor
	// downloads before any tool starts. core.js also holds the shell: the
	// list of tools, the drop router and the statusline.
	if size := len(mustRead("assets/core.js")); size > 32<<10 {
		t.Errorf("core.js has grown to %d bytes", size)
	}
	forbidden := regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function\(|\.style\.|cssText`)
	for _, name := range []string{"assets/core.js", "assets/home.js", "assets/palette.js", "assets/theme-init.js", "assets/legacy-redirect.js", "assets/wasm-worker.js", "assets/sw.tmpl.js"} {
		if found := forbidden.Find(mustRead(name)); found != nil {
			t.Errorf("%s uses %q", name, found)
		}
	}
}

func TestHeadScripts(t *testing.T) {
	const toolList = "archive-manager metadata-scrubber text-encoder"
	type redirect struct {
		Hash  string `json:"hash"`
		Tools string `json:"tools"`
	}
	to := func(target string) *string { return &target }
	redirects := map[string]*string{
		"#/tools/metadata-scrubber":     to("/tools/metadata-scrubber/"),
		"#/tools/metadata-scrubber/":    to("/tools/metadata-scrubber/"),
		"#/tools/text-encoder?mode=hex": to("/tools/text-encoder/"),
		"#/about":                       to("/about/"),
		"#/about/":                      to("/about/"),
		"#/legal":                       to("/legal/"),
		"#/?category=privacy":           to("/?category=privacy"),
		"#/?x=1&category=text":          to("/?category=text"),
		"#/":                            nil,
		"":                              nil,
		"#":                             nil,
		"#main":                         nil,
		"#/tools/unknown-tool":          nil,
		"#/tools/":                      nil,
		"#/tools/text-encoder/extra":    nil,
		"#/tools/../about":              nil,
		"#/?category=":                  nil,
		"#/?category=Text":              nil,
		"#/?category=a/b":               nil,
		"#/?category=//evil.example":    nil,
		"#//evil.example":               nil,
		"#/https://evil.example":        nil,
		"#/tools/text-encoder#/about":   nil,
		"#/aboutus":                     nil,
		"#/tools/archive-manager%2F..":  nil,
		"#/tools/constructor":           nil,
		"#/tools/toString":              nil,
		"#/tools/metadata-scrubber\n":   nil,
	}
	var hashes []string
	var requests []redirect
	for hash := range redirects {
		hashes = append(hashes, hash)
	}
	slices.Sort(hashes)
	for _, hash := range hashes {
		requests = append(requests, redirect{Hash: hash, Tools: toolList})
	}

	type theme struct {
		Storage map[string]string `json:"storage"`
		Broken  bool              `json:"broken"`
	}
	themes := []theme{
		{Storage: map[string]string{}},
		{Storage: map[string]string{"libreutils-theme": "dark"}},
		{Storage: map[string]string{"libreutils-theme": "light"}},
		{Storage: map[string]string{"libreutils-theme": "auto"}},
		{Storage: map[string]string{"libreutils-theme": "system"}},
		{Storage: map[string]string{"lu-theme": "dark"}},                              // the first release's key
		{Storage: map[string]string{"lu-theme": "light", "libreutils-theme": "dark"}}, // the new key wins
		{Storage: map[string]string{"lu-theme": "sepia"}},
		{Storage: map[string]string{"libreutils-theme": "<script>"}},
		{Storage: map[string]string{"unrelated": "kept"}},
		{Storage: map[string]string{}, Broken: true},
	}
	wantThemes := []struct {
		theme   string
		storage map[string]string
	}{
		{"", map[string]string{}},
		{"dark", map[string]string{"libreutils-theme": "dark"}},
		{"light", map[string]string{"libreutils-theme": "light"}},
		{"", map[string]string{"libreutils-theme": "auto"}},
		{"", map[string]string{"libreutils-theme": "system"}},
		{"dark", map[string]string{"libreutils-theme": "dark"}},
		{"dark", map[string]string{"libreutils-theme": "dark"}},
		{"", map[string]string{}},
		{"", map[string]string{"libreutils-theme": "<script>"}},
		{"", map[string]string{"unrelated": "kept"}},
		{"", map[string]string{}},
	}

	var response struct {
		Redirects []*string `json:"redirects"`
		Themes    []struct {
			Theme   *string           `json:"theme"`
			Storage map[string]string `json:"storage"`
			Error   *string           `json:"error"`
		} `json:"themes"`
	}
	jstest.Run(t, "testdata/scripts.mjs", map[string]any{"redirects": requests, "themes": themes}, &response)

	for i, hash := range hashes {
		got, want := response.Redirects[i], redirects[hash]
		switch {
		case want == nil && got != nil:
			t.Errorf("%q redirects to %q, want no redirect", hash, *got)
		case want != nil && (got == nil || *got != *want):
			t.Errorf("%q does not redirect to %q (got %v)", hash, *want, got)
		}
		// Whatever arrives in the fragment, the target stays on this site.
		if got != nil && (!strings.HasPrefix(*got, "/") || strings.HasPrefix(*got, "//")) {
			t.Errorf("%q redirects off the site, to %q", hash, *got)
		}
	}
	for i, want := range wantThemes {
		got := response.Themes[i]
		theme := ""
		if got.Theme != nil {
			theme = *got.Theme
		}
		if got.Error != nil {
			t.Errorf("theme case %d: the script threw %s", i, *got.Error)
		}
		if theme != want.theme || fmt.Sprint(got.Storage) != fmt.Sprint(want.storage) {
			t.Errorf("theme case %d: theme %q with storage %v, want %q with %v", i, theme, got.Storage, want.theme, want.storage)
		}
	}
}

func TestServiceWorkerIsStampedOnce(t *testing.T) {
	site := built(t)
	script := string(site["sw.js"])
	if strings.Contains(script, "__LU_") {
		t.Fatal("a placeholder is left in sw.js")
	}
	version := regexp.MustCompile(`const VERSION = '([0-9a-f]{16})';`).FindStringSubmatch(script)
	list := regexp.MustCompile(`const PRECACHE = (\[.*\]);`).FindStringSubmatch(script)
	if version == nil || list == nil {
		t.Fatal("sw.js carries no version or no list of files")
	}
	var precache []string
	if err := json.Unmarshal([]byte(list[1]), &precache); err != nil {
		t.Fatal(err)
	}

	// The list is exactly the site, minus what a browser never needs offline.
	var want []string
	for name := range site {
		if name == "sw.js" || slices.Contains(notPrecached, name) {
			continue
		}
		want = append(want, "/"+strings.TrimSuffix(name, "index.html"))
	}
	slices.Sort(want)
	if !slices.Equal(precache, want) {
		t.Errorf("sw.js saves\n%v\nwant\n%v", precache, want)
	}
	for _, address := range precache {
		if !resolves(site, address) {
			t.Errorf("sw.js saves %s, which does not exist", address)
		}
		if strings.HasSuffix(address, "index.html") {
			t.Errorf("sw.js saves %s; a page is saved under the address people visit", address)
		}
	}
	for _, must := range []string{"/", "/about/", "/legal/", "/404.html", "/manifest.json", "/favicon.svg", "/tools/text-encoder/"} {
		if !slices.Contains(precache, must) {
			t.Errorf("sw.js does not save %s", must)
		}
	}

	// The version follows the content of every saved file, pages included.
	changed := testOptions()
	changed.SiteURL = "https://other.example" // only the pages change
	other := string(generate(t, changed)["sw.js"])
	if otherVersion := regexp.MustCompile(`const VERSION = '([0-9a-f]{16})';`).FindStringSubmatch(other); len(otherVersion) < 2 || otherVersion[1] == version[1] {
		t.Error("the version did not change although the pages did")
	}

	// A template that lost a placeholder must stop the build.
	gen := &generator{files: map[string][]byte{"index.html": []byte("x")}}
	if err := gen.stampServiceWorker("const VERSION = '__LU_VERSION__';"); err == nil {
		t.Error("a template without the list placeholder was accepted")
	}
	if err := gen.stampServiceWorker("'__LU_VERSION__' '__LU_VERSION__' __LU_PRECACHE__"); err == nil {
		t.Error("a template with a repeated placeholder was accepted")
	}
	if _, written := gen.files["sw.js"]; written {
		t.Error("sw.js was written from a broken template")
	}

	// Structure the worker must keep: it never takes over silently, and it
	// never extends an event from inside a callback.
	source := string(mustRead("assets/sw.tmpl.js"))
	if n := strings.Count(source, "skipWaiting()"); n != 2 {
		t.Errorf("skipWaiting is called in %d places; only an explicit request and the takeover from the first release may do so", n)
	}
	if n := strings.Count(source, "clients.claim()"); n != 1 {
		t.Errorf("clients.claim is called in %d places", n)
	}
	if regexp.MustCompile(`\.then\([^)]*waitUntil`).MatchString(source) || regexp.MustCompile(`await[^;]*;\s*event\.waitUntil`).MatchString(source) {
		t.Error("event.waitUntil must be called while the event is dispatched, not later")
	}
}

// swStep is one event sent to the worker.
type swStep struct {
	Event  string         `json:"event"`
	URL    string         `json:"url,omitempty"`
	Mode   string         `json:"mode,omitempty"`
	Method string         `json:"method,omitempty"`
	Data   map[string]any `json:"data,omitempty"`
}

type swAnswer struct {
	Status     int    `json:"status,omitempty"`
	Type       string `json:"type,omitempty"`
	Redirected bool   `json:"redirected,omitempty"`
	Body       string `json:"body,omitempty"`
}

type swScenario struct {
	name    string
	Caches  map[string]map[string]string `json:"caches,omitempty"`
	Network map[string]swAnswer          `json:"network,omitempty"`
	Offline bool                         `json:"offline,omitempty"`
	Windows []string                     `json:"windows,omitempty"`
	// Unreachable names the windows that cannot be navigated, and how that
	// shows: "throws" or "rejects".
	Unreachable map[string]string `json:"unreachable,omitempty"`
	Steps       []swStep          `json:"steps"`
}

type swOutcome struct {
	Results []struct {
		Handled              bool   `json:"handled"`
		WaitedDuringDispatch int    `json:"waitedDuringDispatch"`
		Status               int    `json:"status"`
		Body                 string `json:"body"`
		Redirected           bool   `json:"redirected"`
		Error                string `json:"error"`
	} `json:"results"`
	Log     []string `json:"log"`
	Fetched []string `json:"fetched"`
	Caches  map[string]map[string]struct {
		Body       string `json:"body"`
		Redirected bool   `json:"redirected"`
		Status     int    `json:"status"`
	} `json:"caches"`
}

// The generated worker is run against stand-ins for the browser, so that the
// paths a real browser rarely takes are tested too: a failed installation,
// the takeover from the first release, and being offline.
func TestServiceWorkerBehaviour(t *testing.T) {
	site := built(t)
	script := string(site["sw.js"])
	version := regexp.MustCompile(`const VERSION = '([0-9a-f]{16})';`).FindStringSubmatch(script)[1]
	current := "lu-cache-" + version
	var precache []string
	if err := json.Unmarshal([]byte(regexp.MustCompile(`const PRECACHE = (\[.*\]);`).FindStringSubmatch(script)[1]), &precache); err != nil {
		t.Fatal(err)
	}
	var asset string
	for _, address := range precache {
		if strings.HasPrefix(address, "/assets/core.") {
			asset = address
		}
	}
	saved := map[string]map[string]string{current: {
		"/": "saved home", "/about/": "saved about", "/tools/text-encoder/": "saved encoder", "/404.html": "saved 404",
		asset: "saved core", "/manifest.json": "saved manifest",
	}}
	navigate := func(url string) swStep { return swStep{Event: "fetch", URL: url, Mode: "navigate"} }
	get := func(url string) swStep { return swStep{Event: "fetch", URL: url} }

	scenarios := []swScenario{
		{name: "install", Steps: []swStep{{Event: "install"}, {Event: "activate"}}},
		{name: "install fails on a missing file", Network: map[string]swAnswer{asset: {Status: 404}}, Steps: []swStep{{Event: "install"}}},
		{name: "install fails on a redirected page", Network: map[string]swAnswer{"/about/": {Redirected: true}}, Steps: []swStep{{Event: "install"}}},
		{name: "install fails on an opaque answer", Network: map[string]swAnswer{asset: {Type: "opaque"}}, Steps: []swStep{{Event: "install"}}},
		{name: "install accepts a redirected 404 page", Network: map[string]swAnswer{"/404.html": {Redirected: true, Body: "the 404 page"}}, Steps: []swStep{{Event: "install"}}},
		{name: "install fails offline", Offline: true, Steps: []swStep{{Event: "install"}}},
		{
			name:   "takeover from the first release",
			Caches: map[string]map[string]string{"libreutils-v0.2.0": {"/index.html": "old"}, "lu-cache-0000000000000000": {"/": "stale"}, "someone-else": {"/x": "y"}},
			Windows: []string{
				"https://site.test/#/tools/metadata-scrubber", "https://site.test/", "https://site.test/#/about",
				"https://site.test/index.html?utm=x#/legal/", "https://site.test/#/?category=privacy", "https://site.test/?x=1#/",
				"https://site.test/#/tools/no-such-tool", "https://site.test/#/?category=<script>", "https://site.test/#top",
				"https://site.test/?tab=old-browser#/about", "https://site.test/?tab=closing#/legal",
				"https://site.test/#/assets/core.js", "https://site.test/#//elsewhere.example/", "https://site.test/#/404",
			},
			Unreachable: map[string]string{"https://site.test/?tab=old-browser#/about": "throws", "https://site.test/?tab=closing#/legal": "rejects"},
			Steps:       []swStep{{Event: "install"}, {Event: "activate"}},
		},
		{
			name:    "update without the first release",
			Caches:  map[string]map[string]string{"lu-cache-0000000000000000": {"/": "stale"}, "someone-else": {"/x": "y"}},
			Windows: []string{"https://site.test/"},
			Steps:   []swStep{{Event: "install"}, {Event: "activate"}},
		},
		{name: "messages", Steps: []swStep{
			{Event: "message", Data: map[string]any{"type": "SOMETHING_ELSE"}},
			{Event: "message"},
			{Event: "message", Data: map[string]any{"type": "SKIP_WAITING"}},
		}},
		{name: "pages online", Caches: saved, Steps: []swStep{navigate("/about/"), navigate("/nowhere")}},
		{name: "pages offline", Caches: saved, Offline: true, Steps: []swStep{
			navigate("/"), navigate("/about/"), navigate("/about"), navigate("/about/index.html"), navigate("/about/?x=1#y"),
			navigate("/tools/text-encoder"), navigate("/nowhere"), navigate("/404.html"), navigate("/404"),
		}},
		{name: "pages offline with nothing saved", Offline: true, Steps: []swStep{navigate("/about/")}},
		{
			name:    "a cache of the first release that came back",
			Caches:  map[string]map[string]string{current: saved[current], "libreutils-v0.2.0": {"/": "written late"}, "someone-else": {"/x": "y"}},
			Windows: []string{"https://site.test/"},
			Steps:   []swStep{navigate("/about/")},
		},
		{name: "assets", Caches: saved, Network: map[string]swAnswer{
			"/assets/missing.00000000.js": {Status: 404}, "/wasm/opaque.00000000.wasm": {Type: "opaque"}, "/assets/moved.00000000.js": {Redirected: true},
		}, Steps: []swStep{
			get(asset), get("/assets/new.11111111.js"), get("/assets/new.11111111.js"), get("/wasm/new.22222222.wasm"),
			get("/assets/missing.00000000.js"), get("/wasm/opaque.00000000.wasm"), get("/assets/moved.00000000.js"),
		}},
		{name: "other requests", Caches: saved, Steps: []swStep{
			get("/manifest.json"), get("/robots.txt"), get("/api/data"),
			{Event: "fetch", URL: "/about/", Mode: "navigate", Method: "POST"},
			get("https://elsewhere.example/assets/x.js"),
		}},
		{name: "other requests offline", Caches: saved, Offline: true, Steps: []swStep{get("/manifest.json"), get(asset), get("/assets/unsaved.33333333.js")}},
	}

	var outcomes []swOutcome
	jstest.Run(t, "testdata/sw.mjs", map[string]any{"script": script, "scenarios": scenarios}, &outcomes)
	if len(outcomes) != len(scenarios) {
		t.Fatalf("%d outcomes for %d scenarios", len(outcomes), len(scenarios))
	}
	byName := map[string]swOutcome{}
	for i, scenario := range scenarios {
		byName[scenario.name] = outcomes[i]
	}
	has := slices.Contains[[]string, string]

	// Installation saves every file, asking the server each time, and does
	// not take over on its own.
	install := byName["install"]
	if install.Results[0].Error != "" || len(install.Caches[current]) != len(precache) {
		t.Errorf("install: error %q, %d of %d files saved", install.Results[0].Error, len(install.Caches[current]), len(precache))
	}
	if len(install.Fetched) != len(precache) || !has(install.Fetched, "/about/ (no-cache)") {
		t.Errorf("install fetched %d files; each must be re-checked with the server: %v", len(install.Fetched), install.Fetched[:min(3, len(install.Fetched))])
	}
	if len(install.Log) != 0 {
		t.Errorf("a first installation did %v; it must not take over open pages", install.Log)
	}
	if install.Results[0].WaitedDuringDispatch != 1 || install.Results[1].WaitedDuringDispatch != 1 {
		t.Error("install and activate must extend their events while they are dispatched")
	}

	for _, name := range []string{"install fails on a missing file", "install fails on a redirected page", "install fails on an opaque answer", "install fails offline"} {
		if outcome := byName[name]; outcome.Results[0].Error == "" {
			t.Errorf("%s: the installation succeeded", name)
		} else if has(outcome.Log, "skipWaiting") {
			t.Errorf("%s: a failed installation took over", name)
		}
	}
	redirected := byName["install accepts a redirected 404 page"]
	if entry := redirected.Caches[current]["/404.html"]; redirected.Results[0].Error != "" || entry.Body != "the 404 page" || entry.Redirected {
		t.Errorf("a redirected 404 page must be saved as a plain answer: %+v, error %q", entry, redirected.Results[0].Error)
	}

	// Every open tab of the first release is sent to the page its fragment
	// stood for. An address with a fragment is never used as it is: the
	// browser would stay on the old page.
	takeover := byName["takeover from the first release"]
	wantLog := []string{
		"skipWaiting", "claim",
		"navigate https://site.test/tools/metadata-scrubber/",
		"navigate https://site.test/",
		"navigate https://site.test/about/",
		"navigate https://site.test/legal/",
		"navigate https://site.test/?category=privacy",
		"navigate https://site.test/",
		"navigate https://site.test/",
		"navigate https://site.test/",
		"navigate https://site.test/",
		"navigate https://site.test/about/", // a tab that cannot be sent on does not stop the others
		"navigate https://site.test/legal/",
		"navigate https://site.test/",
		"navigate https://site.test/",
		"navigate https://site.test/",
	}
	if !slices.Equal(takeover.Log, wantLog) {
		t.Errorf("takeover did\n%s\nwant\n%s", strings.Join(takeover.Log, "\n"), strings.Join(wantLog, "\n"))
	}
	// A tab that is sent on is answered by this very worker, and only once
	// it is active: activation that waits for the tabs waits for itself. Nor
	// may a tab that cannot be sent on keep the worker from becoming active.
	if result := takeover.Results[1]; result.Error != "" {
		t.Errorf("the takeover did not finish: %s", result.Error)
	}
	if _, left := takeover.Caches["libreutils-v0.2.0"]; left {
		t.Error("the cache of the first release was kept")
	}
	if _, left := takeover.Caches["lu-cache-0000000000000000"]; left {
		t.Error("the cache of an earlier version was kept")
	}
	if _, kept := takeover.Caches["someone-else"]; !kept || len(takeover.Caches[current]) != len(precache) {
		t.Error("the takeover touched a cache that is not its own, or lost its own")
	}

	update := byName["update without the first release"]
	if len(update.Log) != 0 {
		t.Errorf("an ordinary update did %v; it must wait for the user", update.Log)
	}
	if _, left := update.Caches["lu-cache-0000000000000000"]; left {
		t.Error("the cache of an earlier version was kept after activation")
	}
	if _, kept := update.Caches["someone-else"]; !kept {
		t.Error("an update deleted a cache that is not its own")
	}

	if log := byName["messages"].Log; fmt.Sprint(log) != "[skipWaiting]" {
		t.Errorf("messages led to %v; only SKIP_WAITING may activate the worker", log)
	}

	// Pages come from the network when there is one, and nothing is saved.
	online := byName["pages online"]
	if online.Results[0].Body != "network /about/" || online.Results[1].Body != "network /nowhere" {
		t.Errorf("online pages: %+v", online.Results)
	}
	if online.Caches[current]["/about/"].Body != "saved about" || len(online.Caches[current]) != len(saved[current]) {
		t.Error("a page fetched from the network was written to the cache")
	}

	offline := byName["pages offline"]
	wantBodies := []string{"saved home", "saved about", "saved about", "saved about", "saved about", "saved encoder", "saved 404", "saved 404", "saved 404"}
	wantStatus := []int{200, 200, 200, 200, 200, 200, 404, 200, 200}
	if len(offline.Results) != len(wantBodies) {
		t.Fatalf("pages offline: %d results, want %d", len(offline.Results), len(wantBodies))
	}
	for i, result := range offline.Results {
		if !result.Handled || result.Body != wantBodies[i] || result.Status != wantStatus[i] || result.Redirected {
			t.Errorf("offline page %d: %+v, want %q with status %d", i, result, wantBodies[i], wantStatus[i])
		}
	}
	if result := byName["pages offline with nothing saved"].Results[0]; result.Status != 0 {
		t.Errorf("offline with nothing saved: %+v, want a network error", result)
	}

	// The worker of the first release can write to its cache once more
	// while it is being replaced. That cache is cleared away on the next
	// page view, quietly: it must not make a later version take over.
	late := byName["a cache of the first release that came back"]
	if _, left := late.Caches["libreutils-v0.2.0"]; left {
		t.Error("a cache of the first release was still there after a page view")
	}
	if _, kept := late.Caches["someone-else"]; !kept || len(late.Caches[current]) != len(saved[current]) {
		t.Error("clearing away the first release touched other caches")
	}
	if result := late.Results[0]; result.Body != "network /about/" || result.WaitedDuringDispatch != 1 || result.Error != "" || len(late.Log) != 0 {
		t.Errorf("the page view: %+v, and the worker did %v", result, late.Log)
	}

	// Hashed files come from the cache; new ones are saved if they are sound.
	assets := byName["assets"]
	if assets.Results[0].Body != "saved core" || has(assets.Fetched, asset) {
		t.Error("a saved asset was fetched again")
	}
	if got := fmt.Sprint(assets.Fetched); got != "[/assets/new.11111111.js /wasm/new.22222222.wasm /assets/missing.00000000.js /wasm/opaque.00000000.wasm /assets/moved.00000000.js]" {
		t.Errorf("assets fetched: %s", got)
	}
	for address, wantSaved := range map[string]bool{
		"/assets/new.11111111.js": true, "/wasm/new.22222222.wasm": true,
		"/assets/missing.00000000.js": false, "/wasm/opaque.00000000.wasm": false, "/assets/moved.00000000.js": false,
	} {
		if _, got := assets.Caches[current][address]; got != wantSaved {
			t.Errorf("asset %s saved = %v, want %v", address, got, wantSaved)
		}
	}
	for i, result := range assets.Results {
		if !result.Handled || result.WaitedDuringDispatch != 1 {
			t.Errorf("asset request %d: handled %v, extended during dispatch %d times", i, result.Handled, result.WaitedDuringDispatch)
		}
	}
	if assets.Results[4].Status != 404 {
		t.Errorf("a missing asset must be answered with the server's answer, got %+v", assets.Results[4])
	}

	other := byName["other requests"]
	wantHandled := []bool{true, false, false, false, false}
	for i, result := range other.Results {
		if result.Handled != wantHandled[i] {
			t.Errorf("other request %d: handled = %v, want %v", i, result.Handled, wantHandled[i])
		}
	}
	otherOffline := byName["other requests offline"]
	if otherOffline.Results[0].Body != "saved manifest" || otherOffline.Results[1].Body != "saved core" || otherOffline.Results[2].Error == "" {
		t.Errorf("offline: %+v", otherOffline.Results)
	}
}

func TestWasmWorkerCrashReporting(t *testing.T) {
	scenarios := []struct {
		Kind    string `json:"kind"`
		Runtime string `json:"runtime"`
		Module  string `json:"module"`
		Exec    string `json:"exec"`
		want    string
	}{
		{
			Kind: "go-oom-tail-truncation", Runtime: "go", Module: "archive-manager",
			Exec: "/assets/wasm_exec-go.11111111.js",
			want: "more memory than this browser allows",
		},
		{
			Kind: "tinygo-exit-code", Runtime: "tinygo", Module: "crypto-hash",
			Exec: "/assets/wasm_exec-tinygo.22222222.js",
			want: "panic: runtime error: index out of range",
		},
		{
			Kind: "tinygo-silent-exit", Runtime: "tinygo", Module: "metadata-scrubber",
			Exec: "/assets/wasm_exec-tinygo.22222222.js",
			want: "exit code 7",
		},
		{
			Kind: "tinygo-console-error", Runtime: "tinygo", Module: "crypto-hash",
			Exec: "/assets/wasm_exec-tinygo.22222222.js",
			want: "fatal error: stack overflow",
		},
		{
			Kind: "tinygo-oom", Runtime: "tinygo", Module: "metadata-scrubber",
			Exec: "/assets/wasm_exec-tinygo.22222222.js",
			want: "more memory than this browser allows",
		},
	}

	var results []struct {
		Posted []struct {
			ID    *int   `json:"id"`
			OK    bool   `json:"ok"`
			Fatal bool   `json:"fatal"`
			Error string `json:"error"`
		} `json:"posted"`
		Closed       bool   `json:"closed"`
		ImportedExec string `json:"importedExec"`
	}
	jstest.Run(t, "testdata/wasm-worker.mjs", scenarios, &results)
	if len(results) != len(scenarios) {
		t.Fatalf("got %d results, want %d", len(results), len(scenarios))
	}
	for i, sc := range scenarios {
		got := results[i]
		if got.ImportedExec != sc.Exec {
			t.Errorf("%s: imported %q, want %q", sc.Kind, got.ImportedExec, sc.Exec)
		}
		if len(got.Posted) == 0 {
			t.Errorf("%s: no message posted", sc.Kind)
			continue
		}
		msg := got.Posted[0]
		if msg.OK || !strings.Contains(msg.Error, sc.want) {
			t.Errorf("%s: message = %+v, want error containing %q", sc.Kind, msg, sc.want)
		}
	}
}

// The notices on the legal page must be the ones that ship with the software
// they are about.
func TestLicenseTextsAreCurrent(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is not available")
	}
	output := func(args ...string) string {
		out, err := exec.Command(goTool, args...).Output()
		if err != nil {
			t.Skipf("go %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	for file, source := range map[string]string{
		"licenses/go.txt":         filepath.Join(output("env", "GOROOT"), "LICENSE"),
		"licenses/gomponents.txt": filepath.Join(output("list", "-m", "-f", "{{.Dir}}", "maragu.dev/gomponents"), "LICENSE"),
		"licenses/golang-x.txt":   filepath.Join(output("list", "-m", "-f", "{{.Dir}}", "golang.org/x/crypto"), "LICENSE"),
		"licenses/blake3.txt":     filepath.Join(output("list", "-m", "-f", "{{.Dir}}", "lukechampine.com/blake3"), "LICENSE"),
		"licenses/xxhash.txt":     filepath.Join(output("list", "-m", "-f", "{{.Dir}}", "github.com/cespare/xxhash/v2"), "LICENSE.txt"),
		"licenses/cpuid.txt":      filepath.Join(output("list", "-m", "-f", "{{.Dir}}", "github.com/klauspost/cpuid/v2"), "LICENSE"),
	} {
		want, err := os.ReadFile(source)
		if err != nil {
			t.Skipf("%s: %v", source, err)
		}
		if !bytes.Equal(mustRead(file), want) {
			t.Errorf("%s differs from %s; copy the current text", file, source)
		}
	}

	// golang.org/x/sys has the same text as golang.org/x/crypto, and one file serves both.
	if want, err := os.ReadFile(filepath.Join(output("list", "-m", "-f", "{{.Dir}}", "golang.org/x/sys"), "LICENSE")); err == nil {
		if !bytes.Equal(mustRead("licenses/golang-x.txt"), want) {
			t.Error("licenses/golang-x.txt differs from the license of golang.org/x/sys")
		}
	}

	// golang.org/x/image has the same text as golang.org/x/crypto, and one file serves it too.
	if want, err := os.ReadFile(filepath.Join(output("list", "-m", "-f", "{{.Dir}}", "golang.org/x/image"), "LICENSE")); err == nil {
		if !bytes.Equal(mustRead("licenses/golang-x.txt"), want) {
			t.Error("licenses/golang-x.txt differs from the license of golang.org/x/image")
		}
	}

	// If TinyGo 0.45.0 is cached locally, check LLVM compiler-rt license matches.
	if cacheDir, err := os.UserCacheDir(); err == nil {
		rtLicense := filepath.Join(cacheDir, "libreutils", "tinygo-0.45.0", "lib", "compiler-rt-builtins", "LICENSE.TXT")
		if want, err := os.ReadFile(rtLicense); err == nil {
			if !bytes.Equal(mustRead("licenses/llvm-compiler-rt.txt"), want) {
				t.Errorf("licenses/llvm-compiler-rt.txt differs from %s", rtLicense)
			}
		}
	}
}

// A File handed to the worker is read there, piece by piece, and fed to the
// module in order; whatever goes wrong, the module is left holding nothing.
func TestWorkerStreamsAFileInPieces(t *testing.T) {
	type scenario struct {
		Size         int  `json:"size"`
		PieceSize    int  `json:"pieceSize"`
		FailAtUpdate int  `json:"failAtUpdate,omitempty"`
		TrapAtUpdate int  `json:"trapAtUpdate,omitempty"`
		Unreadable   bool `json:"unreadable,omitempty"`
	}
	scenarios := []scenario{
		{Size: 0, PieceSize: 1000},
		{Size: 999, PieceSize: 1000},
		{Size: 1000, PieceSize: 1000},
		{Size: 1001, PieceSize: 1000},
		{Size: 10_500, PieceSize: 1000},
		{Size: 5000, PieceSize: 1000, FailAtUpdate: 3},
		{Size: 5000, PieceSize: 1000, TrapAtUpdate: 2},
		{Size: 5000, PieceSize: 1000, Unreadable: true},
	}
	var results []struct {
		Posted []struct {
			ID       int    `json:"id"`
			OK       bool   `json:"ok"`
			Error    string `json:"error"`
			Fatal    bool   `json:"fatal"`
			Progress []int  `json:"progress"`
			Result   *struct {
				Size int `json:"size"`
			} `json:"result"`
		} `json:"posted"`
		Calls []struct {
			Action string `json:"action"`
			Bytes  int    `json:"bytes"`
			Wrong  bool   `json:"wrong"`
		} `json:"calls"`
		Reads  [][2]int `json:"reads"`
		Closed bool     `json:"closed"`
	}
	jstest.Run(t, "testdata/wasm-stream.mjs", scenarios, &results)
	if len(results) != len(scenarios) {
		t.Fatalf("%d results for %d scenarios", len(results), len(scenarios))
	}
	for i, sc := range scenarios {
		got := results[i]
		var actions []string
		for _, call := range got.Calls {
			actions = append(actions, call.Action)
			if call.Wrong {
				t.Errorf("scenario %d: a piece is not the file's bytes", i)
			}
		}
		pieces := (sc.Size + sc.PieceSize - 1) / sc.PieceSize
		last := got.Posted[len(got.Posted)-1]
		switch {
		case sc.FailAtUpdate > 0, sc.Unreadable:
			updates := sc.FailAtUpdate
			if sc.Unreadable {
				updates = 0
			}
			want := "hashInit" + strings.Repeat(" hashUpdate", updates) + " hashAbort"
			if strings.Join(actions, " ") != want || last.OK || last.Error == "" || got.Closed {
				t.Errorf("scenario %d: calls %q, last message %+v, closed %v; want %q and an error", i, strings.Join(actions, " "), last, got.Closed, want)
			}
			if sc.Unreadable && !strings.Contains(last.Error, "could not be read") {
				t.Errorf("scenario %d: unreadable file reported as %q", i, last.Error)
			}
		case sc.TrapAtUpdate > 0:
			if !got.Closed || !last.Fatal || slices.Contains(actions, "hashAbort") {
				t.Errorf("scenario %d: a trap must close the worker without calling the dead module: calls %q, closed %v", i, strings.Join(actions, " "), got.Closed)
			}
		default:
			want := "hashInit" + strings.Repeat(" hashUpdate", pieces) + " hashFinal"
			if strings.Join(actions, " ") != want {
				t.Errorf("scenario %d: calls %q, want %q", i, strings.Join(actions, " "), want)
			}
			if !last.OK || last.Result == nil || last.Result.Size != sc.Size || last.ID != 3 {
				t.Errorf("scenario %d: last message %+v", i, last)
			}
			// One progress message per piece, then the result.
			if len(got.Posted) != pieces+1 {
				t.Errorf("scenario %d: %d messages, want %d", i, len(got.Posted), pieces+1)
			}
			for n, msg := range got.Posted[:len(got.Posted)-1] {
				if want := []int{min((n+1)*sc.PieceSize, sc.Size), sc.Size}; !slices.Equal(msg.Progress, want) {
					t.Errorf("scenario %d: progress %v, want %v", i, msg.Progress, want)
				}
			}
			for n, read := range got.Reads {
				if want := [2]int{n * sc.PieceSize, min((n+1)*sc.PieceSize, sc.Size)}; read != want {
					t.Errorf("scenario %d: read %v, want %v", i, read, want)
				}
			}
		}
	}
}
