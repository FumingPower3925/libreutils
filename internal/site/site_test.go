package site

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	stdhtml "html"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/devserver"
	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

// testOptions describes the real catalog with stand-ins for the compiled
// modules, which this package never looks inside.
func testOptions() Options {
	wasm := map[string]WASMModule{}
	for _, module := range registry.Modules(tools.All) {
		execName := "tinygo"
		if module == "archive-manager" {
			execName = "go"
		}
		wasm[module] = WASMModule{
			Data: []byte("\x00asm stand-in for " + module),
			Exec: execName,
		}
	}
	return Options{
		Tools: tools.All,
		WASM:  wasm,
		WASMExec: map[string][]byte{
			"go":     []byte("// stand-in for Go wasm_exec.js\n"),
			"tinygo": []byte("// stand-in for TinyGo wasm_exec.js\n"),
		},
	}
}

// builtOnce is the site of testOptions. Most tests only read that site, and
// drawing its icons takes seconds under the race detector, so it is
// generated once for all of them.
var builtOnce = sync.OnceValues(func() ([]File, error) { return Generate(testOptions()) })

// built returns the site of testOptions by path.
func built(t *testing.T) map[string][]byte {
	t.Helper()
	files, err := builtOnce()
	if err != nil {
		t.Fatal(err)
	}
	return byPath(t, files)
}

// generate returns the site of opts by path.
func generate(t *testing.T, opts Options) map[string][]byte {
	t.Helper()
	files, err := Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	return byPath(t, files)
}

func byPath(t *testing.T, files []File) map[string][]byte {
	t.Helper()
	site := map[string][]byte{}
	for i, file := range files {
		if i > 0 && files[i-1].Path >= file.Path {
			t.Fatalf("files are not sorted, or %q is there twice", file.Path)
		}
		if strings.HasPrefix(file.Path, "/") || strings.Contains(file.Path, "\\") || strings.Contains(file.Path, "..") {
			t.Errorf("%q is not a clean relative path", file.Path)
		}
		site[file.Path] = file.Data
	}
	return site
}

// pages returns the HTML pages of a site by address.
func pages(site map[string][]byte) map[string]string {
	out := map[string]string{}
	for name, data := range site {
		if strings.HasSuffix(name, ".html") {
			out["/"+strings.TrimSuffix(name, "index.html")] = string(data)
		}
	}
	return out
}

func TestGenerateIsDeterministic(t *testing.T) {
	first, err := Generate(testOptions())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate(testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(second) {
		t.Fatalf("%d files, then %d", len(first), len(second))
	}
	for i := range first {
		if first[i].Path != second[i].Path || !bytes.Equal(first[i].Data, second[i].Data) {
			t.Errorf("%s differs between two runs", first[i].Path)
		}
	}
}

func TestGenerateWritesEveryFile(t *testing.T) {
	site := built(t)
	want := []string{
		"index.html", "about/index.html", "legal/index.html", "404.html",
		"_headers", "robots.txt", "sitemap.xml", "manifest.json", "sw.js",
		"favicon.svg", "icon-192.png", "icon-512.png", "icon-maskable-512.png", "apple-touch-icon.png", "og-image.png",
	}
	for _, tool := range tools.All {
		want = append(want, "tools/"+tool.Slug+"/index.html")
	}
	for _, name := range want {
		if len(site[name]) == 0 {
			t.Errorf("%s is missing or empty", name)
		}
	}
	// Everything else carries a hash in its name; nothing is left over.
	for name := range site {
		if !slices.Contains(want, name) && !strings.HasPrefix(name, "assets/") && !strings.HasPrefix(name, "wasm/") {
			t.Errorf("unexpected file %s", name)
		}
	}
}

var hashedPattern = regexp.MustCompile(`^(.+)\.([0-9a-f]{8})(\.[a-z0-9]+)$`)

func TestAssetsAreNamedAfterTheirContent(t *testing.T) {
	site := built(t)
	kinds := map[string]int{}
	for name, data := range site {
		if !strings.HasPrefix(name, "assets/") && !strings.HasPrefix(name, "wasm/") {
			continue
		}
		match := hashedPattern.FindStringSubmatch(name)
		if match == nil {
			t.Errorf("%s has no content hash in its name", name)
			continue
		}
		slash := strings.LastIndex(match[1], "/")
		if want := match[1][:slash+1] + HashedName(match[1][slash+1:]+match[3], data); want != name {
			t.Errorf("%s does not carry the hash of its content (%s)", name, want)
		}
		kinds[match[3]]++
	}
	if kinds[".js"] < 7+len(tools.All) || kinds[".css"] != 1 || kinds[".wasm"] != len(registry.Modules(tools.All)) {
		t.Errorf("hashed files by kind: %v", kinds)
	}
	if got := HashedName("styles.css", []byte("x")); got != "styles.2d711642.css" {
		t.Errorf("HashedName = %q", got)
	}
	if got := HashedName("wasm_exec.js", nil); got != "wasm_exec.e3b0c442.js" {
		t.Errorf("HashedName = %q", got)
	}

	// Changing one file renames that file and nothing else.
	changed := testOptions()
	mod := changed.WASM["crypto-hash"]
	mod.Data = []byte("\x00asm another build")
	changed.WASM["crypto-hash"] = mod
	other := generate(t, changed)
	for name := range site {
		_, same := other[name]
		isModule := strings.HasPrefix(name, "wasm/crypto-hash.")
		if same == isModule {
			t.Errorf("after changing one module, %s kept its name = %v", name, same)
		}
	}
}

var (
	linkPattern    = regexp.MustCompile(` (?:src|href)="([^"]*)"`)
	scriptPattern  = regexp.MustCompile(`<script\b[^>]*>`)
	inlinePattern  = regexp.MustCompile(`(?i)<style|\sstyle\s*=|\son[a-z]+\s*=|javascript:`)
	idPattern      = regexp.MustCompile(` id="([^"]*)"`)
	refPattern     = regexp.MustCompile(` (?:for|aria-controls|aria-labelledby|aria-describedby|data-copy-target)="([^"]*)"`)
	headingPattern = regexp.MustCompile(`<h1[ >]`)
	metaPattern    = regexp.MustCompile(`<meta name="description" content="([^"]*)">`)
	titlePattern   = regexp.MustCompile(`<title>([^<]*)</title>`)
)

// resolves reports whether a local address leads to a file of the site.
func resolves(site map[string][]byte, address string) bool {
	address, _, _ = strings.Cut(address, "#")
	address, _, _ = strings.Cut(address, "?")
	name := strings.TrimPrefix(address, "/")
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	_, ok := site[name]
	return ok
}

func TestPagesAreCompleteAndSafe(t *testing.T) {
	site := built(t)
	all := pages(site)
	if len(all) != 4+len(tools.All) {
		t.Fatalf("%d pages", len(all))
	}
	external := []string{
		SourceURL,
		"https://go.dev/",
		"https://tinygo.org/",
		"https://llvm.org/",
		"https://github.com/WebAssembly/wasi-libc",
		"https://www.gomponents.com/",
		"https://www.gnu.org/licenses/agpl-3.0.en.html",
		"https://www.eff.org/deeplinks/2016/07/new-wordlists-random-passphrases",
		"https://github.com/ulikunitz/xz",
		"https://github.com/yeka/zip",
		"https://github.com/klauspost/compress",
		"https://github.com/bodgit/sevenzip",
		"https://github.com/nwaples/rardecode",
		"https://github.com/dsnet/compress",
		"https://github.com/pierrec/lz4",
		"https://github.com/andybalholm/brotli",
		"https://github.com/stangelandcl/ppmd",
		"https://github.com/hashicorp/golang-lru",
		"https://github.com/spf13/afero",
		"https://go4.org/",
		"https://pkg.go.dev/golang.org/x/image",
		"https://pkg.go.dev/golang.org/x/text",
		"https://pkg.go.dev/golang.org/x/crypto",
		"https://github.com/lukechampine/blake3",
		"https://github.com/cespare/xxhash",
		"https://github.com/klauspost/cpuid",
	}

	for address, html := range all {
		if !strings.HasPrefix(html, `<!doctype html><html lang="en"><head><meta charset="utf-8">`) {
			t.Errorf("%s: does not start as an HTML5 document in English", address)
		}
		for _, want := range []string{
			`<meta name="viewport" content="width=device-width, initial-scale=1">`,
			`<a class="skip-link" href="#main">`, `<main id="main"`, `<noscript>`, `id="theme-toggle"`,
			`class="theme-toggle" aria-label="Switch to dark theme" title="Switch to dark theme"><svg class="theme-icon theme-icon-sun" viewBox="0 0 24 24" aria-hidden="true" focusable="false">`,
			`<svg class="theme-icon theme-icon-moon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">`,
			`</svg></button>`,
			`<div id="update-toast" class="toast" hidden>`,
			`<p id="update-status" class="sr-only" role="status"></p>`, `<link rel="manifest" href="/manifest.json">`,
			`<link rel="apple-touch-icon" href="/apple-touch-icon.png">`, `<link rel="icon" href="/favicon.svg"`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: lacks %s", address, want)
			}
		}
		if strings.Contains(html, `>Dark mode</button>`) {
			t.Errorf("%s: theme toggle still renders visible text", address)
		}
		if n := len(headingPattern.FindAllString(html, -1)); n != 1 {
			t.Errorf("%s: %d first-level headings", address, n)
		}
		if title := titlePattern.FindStringSubmatch(html); len(title) < 2 || !strings.Contains(title[1], Name) {
			t.Errorf("%s: title %q", address, title)
		}
		if description := metaPattern.FindStringSubmatch(html); len(description) < 2 ||
			len(description[1]) < registry.MinDescription || len(description[1]) > registry.MaxDescription {
			t.Errorf("%s: description %q is missing or not between %d and %d characters", address, description, registry.MinDescription, registry.MaxDescription)
		}

		// The content security policy allows no inline style and no inline
		// script. A JSON data block is neither.
		if found := inlinePattern.FindString(html); found != "" {
			t.Errorf("%s: contains %q", address, found)
		}
		for _, tag := range scriptPattern.FindAllString(html, -1) {
			if !strings.Contains(tag, ` src="/assets/`) && tag != `<script type="application/json" id="lu-assets">` {
				t.Errorf("%s: inline script %s", address, tag)
			}
		}
		if strings.Count(html, `id="lu-assets"`) != 1 {
			t.Errorf("%s: the asset list is missing or repeated", address)
		}

		// Every link leads somewhere.
		for _, match := range linkPattern.FindAllStringSubmatch(html, -1) {
			link := match[1]
			switch {
			case link == "#main":
			case strings.HasPrefix(link, "/"):
				if !resolves(site, link) {
					t.Errorf("%s: link to %s, which does not exist", address, link)
				}
			case strings.HasPrefix(link, DefaultURL+"/"):
				if !resolves(site, strings.TrimPrefix(link, DefaultURL)) {
					t.Errorf("%s: canonical link to %s, which does not exist", address, link)
				}
			case !slices.Contains(external, link):
				t.Errorf("%s: unexpected link to %s", address, link)
			}
		}
		if strings.Contains(html, `target="_blank"`) {
			t.Errorf("%s: opens a link in a new window", address)
		}

		// Ids are unique and every reference to one resolves.
		ids := map[string]bool{}
		for _, match := range idPattern.FindAllStringSubmatch(html, -1) {
			if ids[match[1]] {
				t.Errorf("%s: id %q is used twice", address, match[1])
			}
			ids[match[1]] = true
		}
		for _, match := range refPattern.FindAllStringSubmatch(html, -1) {
			for id := range strings.FieldsSeq(match[1]) {
				if !ids[id] {
					t.Errorf("%s: refers to id %q, which does not exist", address, id)
				}
			}
		}
	}

	// The scripts that must run before the first paint come first, and the
	// redirect for old links is on the home page only.
	for address, html := range all {
		theme := strings.Index(html, `<script src="/assets/theme-init.`)
		styles := strings.Index(html, `<link rel="stylesheet" href="/assets/styles.`)
		if theme < 0 || styles < 0 || theme > styles {
			t.Errorf("%s: the theme script must come before the style sheet", address)
		}
		if got := strings.Contains(html, "/assets/legacy-redirect."); got != (address == "/") {
			t.Errorf("%s: redirect script present = %v", address, got)
		}
	}
	var slugs []string
	for _, tool := range tools.All {
		slugs = append(slugs, tool.Slug)
	}
	if want := `data-tools="` + strings.Join(slugs, " ") + `"`; !strings.Contains(all["/"], want) {
		t.Errorf("the home page does not hand %s to the redirect script", want)
	}
}

func assetsOf(t *testing.T, html string) pageAssets {
	t.Helper()
	_, rest, ok := strings.Cut(html, `<script type="application/json" id="lu-assets">`)
	block, _, closed := strings.Cut(rest, "</script>")
	if !ok || !closed {
		t.Fatal("no asset list")
	}
	var assets pageAssets
	decoder := json.NewDecoder(strings.NewReader(block))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&assets); err != nil {
		t.Fatal(err)
	}
	return assets
}

func TestPagesNameTheirAssets(t *testing.T) {
	opts := testOptions()
	site := generate(t, opts)
	all := pages(site)
	content := func(address string) []byte { return site[strings.TrimPrefix(address, "/")] }

	for _, tool := range tools.All {
		html := all[tool.Path()]
		assets := assetsOf(t, html)
		if !bytes.Equal(content(assets.Module), tool.Script) {
			t.Errorf("%s: the page module is not the tool's script", tool.Slug)
		}
		if !strings.Contains(html, `<link rel="modulepreload" href="`+assets.Module+`">`) {
			t.Errorf("%s: the page module is not preloaded", tool.Slug)
		}

		var modules []string
		for _, module := range tool.Modules {
			modules = append(modules, module.Name)
			wa := assets.WASM[module.Name]
			if !bytes.Equal(content(wa.URL), opts.WASM[module.Name].Data) {
				t.Errorf("%s: module %s does not resolve to its file", tool.Slug, module.Name)
			}
			if !bytes.Equal(content(wa.Exec), opts.WASMExec[opts.WASM[module.Name].Exec]) {
				t.Errorf("%s: module %s exec script %q does not match runtime %q", tool.Slug, module.Name, wa.Exec, opts.WASM[module.Name].Exec)
			}
		}
		if got := slices.Sorted(maps.Keys(assets.WASM)); !slices.Equal(got, slices.Sorted(slices.Values(modules))) {
			t.Errorf("%s: the page may load %v, the tool declares %v", tool.Slug, got, modules)
		}
		// A page loads the worker script only if its tool uses WebAssembly:
		// the engine declaration is a promise.
		if uses := len(tool.Modules) > 0; (assets.Worker != "") != uses {
			t.Errorf("%s: worker %q does not fit a tool with %d modules", tool.Slug, assets.Worker, len(tool.Modules))
		} else if uses && len(content(assets.Worker)) == 0 {
			t.Errorf("%s: the worker script does not resolve", tool.Slug)
		}

		if len(assets.Data) != len(tool.Data) {
			t.Errorf("%s: %d data files on the page, %d in the tool", tool.Slug, len(assets.Data), len(tool.Data))
		}
		for _, asset := range tool.Data {
			if !bytes.Equal(content(assets.Data[asset.Name]), asset.Data) {
				t.Errorf("%s: data file %s does not resolve to its content", tool.Slug, asset.Name)
			}
		}

		for _, want := range []string{"<h1>" + stdhtml.EscapeString(tool.Name) + "</h1>", `<span class="badge">` + tool.Category.Label() + `</span>`, `aria-label="Breadcrumb"`} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: the page lacks %q", tool.Slug, want)
			}
		}
		for _, unwanted := range []string{"badge-engine", "Runs on: ", ">" + tool.Engine.Label() + "<"} {
			if strings.Contains(html, unwanted) {
				t.Errorf("%s: the page must not contain %q", tool.Slug, unwanted)
			}
		}
	}

	home := assetsOf(t, all["/"])
	if !strings.HasPrefix(home.Module, "/assets/home.") || home.Worker != "" || len(home.WASM) != 0 {
		t.Errorf("home page assets: %+v", home)
	}
	for _, address := range []string{"/about/", "/legal/", "/404.html"} {
		if assets := assetsOf(t, all[address]); assets.Module != "" || assets.Worker != "" || len(assets.WASM) != 0 || len(assets.Data) != 0 {
			t.Errorf("%s loads %+v", address, assets)
		}
	}
}

func TestHomeListsEveryTool(t *testing.T) {
	home := pages(built(t))["/"]
	for _, tool := range tools.All {
		if !strings.Contains(home, `<a class="tool-card" href="`+tool.Path()+`">`) {
			t.Errorf("the home page has no card for %s", tool.Slug)
		}
		if !strings.Contains(home, `<span class="badge">`+tool.Category.Label()+`</span>`) {
			t.Errorf("the home page lacks the category badge for %s", tool.Slug)
		}
		if _, ok := toolGlyphs[tool.Slug]; !ok {
			t.Errorf("%s has no catalog icon of its own", tool.Slug)
		}
		if strings.Contains(home, ">"+tool.Engine.Label()+"<") {
			t.Errorf("the home page must not display engine pill %q", tool.Engine.Label())
		}
	}
	if strings.Contains(home, "badge-engine") {
		t.Error("the home page must not contain engine badges")
	}
	if got := strings.Count(home, `<li data-category="`); got != len(tools.All) {
		t.Errorf("%d cards for %d tools", got, len(tools.All))
	}
	used := map[registry.Category]bool{}
	for _, tool := range tools.All {
		used[tool.Category] = true
	}
	for _, category := range registry.Categories() {
		button := `<button type="button" class="category-btn" data-category="` + string(category) + `" aria-pressed="false">`
		if strings.Contains(home, button) != used[category] {
			t.Errorf("filter button for %q present = %v, want %v", category, !used[category], used[category])
		}
	}
	for _, want := range []string{`data-category="all" aria-pressed="true"`, `id="tool-search"`, `<p id="tools-empty" class="empty-state" hidden>`, `id="tools-count"`} {
		if !strings.Contains(home, want) {
			t.Errorf("the home page lacks %s", want)
		}
	}
}

func TestLegalAndAboutPages(t *testing.T) {
	all := pages(built(t))
	if want := `<a href="https://www.gnu.org/licenses/agpl-3.0.en.html" rel="noopener noreferrer">AGPL-3.0</a>`; !strings.Contains(all["/"], want) {
		t.Errorf("the footer does not link AGPL-3.0 to the GNU license page: want %s", want)
	}
	legal := all["/legal/"]
	for _, want := range []string{
		"GNU Affero General Public License", `href="` + SourceURL + `"`, "without warranty",
		"Copyright 2009 The Go Authors.", "BSD-3-Clause", "Redistributions in binary form must reproduce the above",
		"golang.org/x/crypto", "https://pkg.go.dev/golang.org/x/crypto", "golang.org/x/sys",
		"Copyright (c) 2018-2026 The TinyGo Authors.", "https://tinygo.org/",
		"Apache-2.0 WITH LLVM-exception", "LLVM Exceptions to the Apache 2.0 License", "https://llvm.org/",
		"wasi-libc", "Copyright (c) 2015-2017 Nuxi", "Copyright © 2005-2020 Rich Felker",
		"Copyright (c) Maragu ApS", "MIT",
		"EFF Large Wordlist", "CC-BY-3.0, Electronic Frontier Foundation", "Creative Commons Attribution 3.0",
		"Ulrich Kunitz", "Alex Mullins", "Klaus Post", "Matt Dainty", "Nicholas Waples", "Joe Tsai",
		"Pierre Curto", "Brotli Authors", "Clayton Stangeland", "HashiCorp, Inc.", "MPL-2.0", "golang.org/x/crypto",
		"no cookies", "They are not sent to this site or to anyone else", "Cloudflare Pages", "light or dark theme",
	} {
		if !strings.Contains(legal, want) {
			t.Errorf("the legal page lacks %q", want)
		}
	}
	about := all["/about/"]
	for _, want := range []string{"TinyGo v0.45.0", "crypto-hash, image-compressor and metadata-scrubber", "standard Go 1.27.5", "archive-manager"} {
		if !strings.Contains(about, want) {
			t.Errorf("the about page lacks %q", want)
		}
	}
	for _, tool := range tools.All {
		row := `<a href="` + tool.Path() + `">` + stdhtml.EscapeString(tool.Name) + `</a></th><td>` + tool.Engine.Label() + `</td>`
		if !strings.Contains(about, row) {
			t.Errorf("the about page does not say that %s runs on %s", tool.Name, tool.Engine.Label())
		}
	}
}

func TestSearchEngineFiles(t *testing.T) {
	opts := testOptions()
	opts.SiteURL = "https://tools.example"
	site := generate(t, opts)
	all := pages(site)

	if got, want := string(site["robots.txt"]), "User-agent: *\nAllow: /\n\nSitemap: https://tools.example/sitemap.xml\n"; got != want {
		t.Errorf("robots.txt = %q", got)
	}

	var sitemap struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []string `xml:"url>loc"`
	}
	if err := xml.Unmarshal(site["sitemap.xml"], &sitemap); err != nil {
		t.Fatal(err)
	}
	want := []string{"https://tools.example/", "https://tools.example/about/", "https://tools.example/legal/"}
	for _, tool := range tools.All {
		want = append(want, "https://tools.example"+tool.Path())
	}
	if !slices.Equal(slices.Sorted(slices.Values(sitemap.URLs)), slices.Sorted(slices.Values(want))) {
		t.Errorf("the sitemap lists %v, want %v", sitemap.URLs, want)
	}

	for address, html := range all {
		canonical := `<link rel="canonical" href="https://tools.example` + address + `">`
		ogURL := `<meta property="og:url" content="https://tools.example` + address + `">`
		if address == "/404.html" {
			if strings.Contains(html, `rel="canonical"`) || strings.Contains(html, "og:url") || !strings.Contains(html, `<meta name="robots" content="noindex">`) {
				t.Error("the 404 page must be kept out of search engines and have no canonical address")
			}
			continue
		}
		if !strings.Contains(html, canonical) || !strings.Contains(html, ogURL) || strings.Contains(html, "noindex") {
			t.Errorf("%s: canonical address or og:url is wrong", address)
		}
		for _, want := range []string{
			`<meta property="og:type" content="website">`, `<meta property="og:site_name" content="LibreUtils">`,
			`<meta property="og:title" content="`, `<meta property="og:description" content="`,
			`<meta property="og:image" content="https://tools.example/og-image.png">`,
			`<meta property="og:image:width" content="1200">`, `<meta property="og:image:height" content="630">`,
			`<meta name="twitter:card" content="summary_large_image">`, `<meta name="twitter:image" content="https://tools.example/og-image.png">`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: lacks %s", address, want)
			}
		}
		if strings.Contains(html, DefaultURL) {
			t.Errorf("%s: mentions %s although the site is published elsewhere", address, DefaultURL)
		}
	}
}

func TestSiteURL(t *testing.T) {
	for raw, want := range map[string]string{
		"":                        DefaultURL,
		"https://libreutils.org":  "https://libreutils.org",
		"https://libreutils.org/": "https://libreutils.org",
		"http://127.0.0.1:8080":   "http://127.0.0.1:8080",
	} {
		if got, err := siteOrigin(raw); err != nil || got != want {
			t.Errorf("siteOrigin(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"libreutils.org", "ftp://libreutils.org", "https://", "https://libreutils.org/app", "https://libreutils.org?x=1",
		"https://libreutils.org#top", "https://user@libreutils.org", "javascript:alert(1)", "//libreutils.org", "https://a b",
	} {
		if got, err := siteOrigin(raw); err == nil {
			t.Errorf("siteOrigin(%q) = %q, want an error", raw, got)
		}
	}
}

func TestGenerateRejectsIncompleteInput(t *testing.T) {
	change := func(mutate func(*Options)) Options {
		opts := testOptions()
		mutate(&opts)
		return opts
	}
	for name, opts := range map[string]Options{
		"a module is missing":     change(func(o *Options) { delete(o.WASM, "crypto-hash") }),
		"a module is empty":       change(func(o *Options) { o.WASM["crypto-hash"] = WASMModule{Exec: "tinygo"} }),
		"a module has no runtime": change(func(o *Options) { o.WASM["crypto-hash"] = WASMModule{Data: []byte("x")} }),
		"a module is unused":      change(func(o *Options) { o.WASM["extra"] = WASMModule{Data: []byte("x"), Exec: "go"} }),
		"wasm_exec is missing":    change(func(o *Options) { delete(o.WASMExec, "tinygo") }),
		"wasm_exec is empty":      change(func(o *Options) { o.WASMExec["go"] = nil }),
		"wasm_exec is unused":     change(func(o *Options) { o.WASMExec["extra"] = []byte("x") }),
		"no tools":                change(func(o *Options) { o.Tools = nil }),
		"a tool is listed twice":  change(func(o *Options) { o.Tools = append(slices.Clone(o.Tools), o.Tools[0]) }),
		"the address has a path":  change(func(o *Options) { o.SiteURL = "https://example.org/tools" }),
	} {
		if files, err := Generate(opts); err == nil {
			t.Errorf("%s: Generate returned %d files", name, len(files))
		}
	}
}

func TestHeaders(t *testing.T) {
	site := built(t)
	text := string(site["_headers"])
	if strings.Count(text, ContentSecurityPolicy) != 1 {
		t.Error("the content security policy must appear exactly once")
	}
	const wantCSP = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' blob: data:; media-src blob:; " +
		"connect-src 'self'; worker-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'"
	if ContentSecurityPolicy != wantCSP {
		t.Errorf("the content security policy changed:\n got %s\nwant %s", ContentSecurityPolicy, wantCSP)
	}
	for _, unsafe := range []string{"unsafe-inline", "'unsafe-eval'", "https:", "http:", "*"} {
		if strings.Contains(ContentSecurityPolicy, unsafe) {
			t.Errorf("the content security policy contains %s", unsafe)
		}
	}

	if !strings.Contains(text, "https://:project.pages.dev/*\n  X-Robots-Tag: noindex\n") {
		t.Error("missing noindex rule for Cloudflare Pages preview deployments")
	}

	// The local server reads the file the way the production host does.
	headers, err := devserver.ParseHeaders(site["_headers"])
	if err != nil {
		t.Fatal(err)
	}
	everywhere := map[string]string{
		"Content-Security-Policy":      ContentSecurityPolicy,
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Permissions-Policy":           PermissionsPolicy,
		"Referrer-Policy":              "no-referrer",
		"Strict-Transport-Security":    "max-age=31536000",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
	}
	addresses := []string{"/unknown-address", "/sw.js", "/tools/", "/about", "/404"}
	for name := range site {
		addresses = append(addresses, "/"+strings.TrimSuffix(name, "index.html"))
	}
	for _, address := range addresses {
		got := http.Header{}
		// What Cloudflare Pages sets on its own, and the site takes back.
		got.Set("Access-Control-Allow-Origin", "*")
		headers.Apply(address, got)

		for name, want := range everywhere {
			if got.Get(name) != want {
				t.Errorf("%s: %s = %q, want %q", address, name, got.Get(name), want)
			}
		}
		if got.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: other sites are allowed to read it", address)
		}
		wantCache := ""
		switch {
		case strings.HasPrefix(address, "/assets/"), strings.HasPrefix(address, "/wasm/"):
			wantCache = "public, max-age=31536000, immutable"
		case address == "/sw.js", address == "/", address == "/about/", address == "/legal/", address == "/404.html", address == "/404", strings.HasPrefix(address, "/tools/"):
			wantCache = "no-cache"
		}
		// A header set by two rules would arrive as "a, b".
		if got.Get("Cache-Control") != wantCache {
			t.Errorf("%s: Cache-Control = %q, want %q", address, got.Get("Cache-Control"), wantCache)
		}
		for name, values := range got {
			if len(values) != 1 || (name != "Permissions-Policy" && name != "Cache-Control" && strings.Contains(values[0], ", ")) {
				t.Errorf("%s: %s is set more than once: %q", address, name, values)
			}
		}
	}
}

func TestManifest(t *testing.T) {
	site := built(t)
	var manifest map[string]any
	if err := json.Unmarshal(site["manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"id": "/", "start_url": "/", "scope": "/", "display": "standalone", "name": Name, "short_name": Name, "theme_color": themeColor, "background_color": "#ffffff"} {
		if manifest[key] != want {
			t.Errorf("manifest %s = %v, want %s", key, manifest[key], want)
		}
	}
	if _, has := manifest["version"]; has {
		t.Error("the manifest has a version, which is not a manifest member and would go stale")
	}
	purposes := map[string]int{}
	for _, entry := range manifest["icons"].([]any) {
		icon := entry.(map[string]any)
		purposes[icon["purpose"].(string)]++
		data := site[strings.TrimPrefix(icon["src"].(string), "/")]
		config := decodeConfig(t, data)
		if size := icon["sizes"].(string); size != sizeText(config.Width, config.Height) || icon["type"] != "image/png" {
			t.Errorf("icon %v is %dx%d", icon, config.Width, config.Height)
		}
	}
	if purposes["any"] != 2 || purposes["maskable"] != 1 || len(purposes) != 2 {
		t.Errorf("icon purposes: %v; an icon must be either shown as it is or cropped, not both", purposes)
	}
}

func TestWebMCPAssets(t *testing.T) {
	site := built(t)
	all := pages(site)

	extractAssets := func(t *testing.T, addr string) pageAssets {
		t.Helper()
		html := all[addr]
		const startTag = `<script type="application/json" id="lu-assets">`
		_, after, ok := strings.Cut(html, startTag)
		if !ok {
			t.Fatalf("%s: missing lu-assets JSON block", addr)
		}
		body, _, ok := strings.Cut(after, `</script>`)
		if !ok {
			t.Fatalf("%s: unclosed lu-assets JSON block", addr)
		}
		var a pageAssets
		if err := json.Unmarshal([]byte(body), &a); err != nil {
			t.Fatalf("%s: invalid lu-assets JSON: %v", addr, err)
		}
		return a
	}

	// Non-tool pages must not carry page-level tool ops.
	for _, addr := range []string{"/", "/about/", "/legal/", "/404.html"} {
		if a := extractAssets(t, addr); len(a.MCP) != 0 {
			t.Errorf("%s: non-tool page emitted %d mcp ops, want 0", addr, len(a.MCP))
		}
	}

	groupACount := 0
	fileOnlyCount := 0
	for _, tool := range tools.All {
		a := extractAssets(t, tool.Path())
		if fileDropzoneTools[tool.Slug] {
			fileOnlyCount++
			if len(a.MCP) != 0 {
				t.Errorf("%s: file/media tool page emitted %d mcp ops, want 0", tool.Slug, len(a.MCP))
			}
			continue
		}
		groupACount++
		if len(a.MCP) != len(tool.Ops) {
			t.Errorf("%s: emitted %d mcp ops, want %d", tool.Slug, len(a.MCP), len(tool.Ops))
			continue
		}
		for i, op := range tool.Ops {
			got := a.MCP[i]
			if got.Name != op.Name || got.Title != op.Title || got.Description != op.Description || got.ReadOnly != op.ReadOnly {
				t.Errorf("%s op[%d]: got %+v, want name=%q title=%q readOnly=%v", tool.Slug, i, got, op.Name, op.Title, op.ReadOnly)
			}
			if !json.Valid(got.InputSchema) {
				t.Errorf("%s op %q: invalid inputSchema JSON", tool.Slug, op.Name)
			}
		}
	}
	if groupACount != 45 || fileOnlyCount != 12 {
		t.Errorf("WebMCP split = %d Group A + %d file-only, want 45 + 12", groupACount, fileOnlyCount)
	}
}
