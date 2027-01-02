//go:build e2e

package e2e

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/devserver"
	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/site"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

// What every test shares. The browser and the server are started once.
var (
	theBrowser *browser
	siteDir    string // the built site
	baseURL    string // where the shared server serves it
	skipReason string
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	fail := func(format string, args ...any) int {
		fmt.Fprintf(os.Stderr, "e2e: "+format+"\n", args...)
		return 1
	}
	binary := findBrowser()
	if binary == "" {
		if os.Getenv("LU_E2E_REQUIRE_BROWSER") != "" {
			return fail("no browser found: set CHROME_BIN to a Chromium or Chrome")
		}
		skipReason = "no browser found: set CHROME_BIN to a Chromium or Chrome to run these tests"
		return m.Run()
	}

	dir := os.Getenv("LU_E2E_DIST")
	if dir == "" {
		scratch, err := os.MkdirTemp("", "libreutils-e2e-site-")
		if err != nil {
			return fail("%v", err)
		}
		defer os.RemoveAll(scratch)
		dir = filepath.Join(scratch, "dist")
		if err := build(dir, site.DefaultURL); err != nil {
			return fail("%v", err)
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return fail("%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		return fail("there is no built site in %s: %v", dir, err)
	}
	siteDir = dir

	shared, err := serve(siteDir)
	if err != nil {
		return fail("%v", err)
	}
	defer shared.stop()
	baseURL = shared.URL

	theBrowser, err = launch(binary)
	if err != nil {
		return fail("%v", err)
	}
	defer theBrowser.close()
	return m.Run()
}

// build makes a site with the build command of this repository.
func build(dir, siteURL string) error {
	cmd := exec.Command("go", "run", "./cmd/build", "-out", dir, "-site-url", siteURL)
	cmd.Dir = ".."
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("building the site: %w\n%s", err, out)
	}
	return nil
}

// needBrowser returns the shared browser, or skips the test if there is none.
func needBrowser(t *testing.T) *browser {
	t.Helper()
	if skipReason != "" {
		t.Skip(skipReason)
	}
	return theBrowser
}

// server serves a directory the way the hosting does. The directory can be
// exchanged while the server runs, which is what publishing a new version
// looks like to a browser, and the server can be stopped, which is what
// losing the network looks like.
type server struct {
	URL      string
	handler  atomic.Pointer[devserver.Handler]
	listener net.Listener
	http     *http.Server
}

func serve(dir string) (*server, error) {
	s := &server{}
	if err := s.use(dir); err != nil {
		return nil, err
	}
	listener, err := devserver.Listen("127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s.listener = listener
	s.URL = "http://" + listener.Addr().String()
	s.http = devserver.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.handler.Load().ServeHTTP(w, r)
	}))
	go s.http.Serve(listener)
	return s, nil
}

// use makes the server serve another directory from now on.
func (s *server) use(dir string) error {
	handler, err := devserver.New(dir)
	if err != nil {
		return err
	}
	if previous := s.handler.Swap(handler); previous != nil {
		previous.Close()
	}
	return nil
}

// stop closes the server and every connection to it.
func (s *server) stop() {
	s.http.Close()
}

// serveSite starts a server of its own for a test that changes what is
// served. A test that only reads uses the shared one.
func serveSite(t *testing.T, dir string) *server {
	t.Helper()
	needBrowser(t)
	s, err := serve(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.stop)
	return s
}

// pagePaths returns the address of every page of the site.
func pagePaths() []string {
	paths := []string{"/", "/about/", "/legal/", "/404"}
	for _, tool := range tools.All {
		paths = append(paths, tool.Path())
	}
	return paths
}

// get fetches an address of the shared server without following redirects.
func get(t *testing.T, path string) (int, http.Header) {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get(baseURL + path)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode, response.Header
}

// Every page loads without a single complaint from the browser: no console
// error, no uncaught exception, no failed request, no violation of the
// content security policy. newPage checks that when the test ends.
func TestPagesLoadCleanly(t *testing.T) {
	p := newPage(t)
	links := map[string]bool{}
	for _, path := range pagePaths() {
		p.open(baseURL + path)

		loaded := p.lastDocument()
		if loaded.Status != http.StatusOK {
			t.Errorf("%s: status %d", path, loaded.Status)
		}
		// The checks of this test mean something only if the policy is in force.
		if got := loaded.Headers["content-security-policy"]; got != site.ContentSecurityPolicy {
			t.Errorf("%s: content security policy %q, want %q", path, got, site.ContentSecurityPolicy)
		}
		if got := loaded.Headers["cache-control"]; got != "no-cache" {
			t.Errorf("%s: Cache-Control %q; a page must be checked with the server every time", path, got)
		}

		var found struct {
			Title       string   `json:"title"`
			Lang        string   `json:"lang"`
			Headings    []string `json:"headings"`
			Description string   `json:"description"`
			Canonical   string   `json:"canonical"`
			Robots      string   `json:"robots"`
			Links       []string `json:"links"`
			Unstyled    bool     `json:"unstyled"`
			InlineCode  int      `json:"inlineCode"`
			Module      bool     `json:"module"`
		}
		p.run(&found, `() => ({
			title: document.title,
			lang: document.documentElement.lang,
			headings: Array.from(document.querySelectorAll('h1'), (h) => h.textContent.trim()),
			description: document.querySelector('meta[name="description"]')?.content ?? '',
			canonical: document.querySelector('link[rel="canonical"]')?.href ?? '',
			robots: document.querySelector('meta[name="robots"]')?.content ?? '',
			links: Array.from(document.querySelectorAll('a[href]'), (a) => a.getAttribute('href')),
			unstyled: getComputedStyle(document.body).fontFamily === getComputedStyle(document.createElement('div')).fontFamily
				&& getComputedStyle(document.querySelector('.sr-only, .skip-link') ?? document.body).position === 'static',
			inlineCode: document.querySelectorAll('[style], script:not([src]):not([type="application/json"]), style').length,
			module: Boolean(window.libreutils?.lu),
		})`)
		if found.Title == "" || !strings.Contains(found.Title, site.Name) {
			t.Errorf("%s: title %q", path, found.Title)
		}
		if found.Lang != "en" || len(found.Headings) != 1 || found.Headings[0] == "" || found.Description == "" {
			t.Errorf("%s: lang %q, headings %q, description %q", path, found.Lang, found.Headings, found.Description)
		}
		if found.Unstyled {
			t.Errorf("%s: the style sheet was not applied", path)
		}
		if found.InlineCode != 0 || !found.Module {
			t.Errorf("%s: %d inline styles or scripts; core module started: %v", path, found.InlineCode, found.Module)
		}
		if path == "/404" {
			if found.Robots != "noindex" || found.Canonical != "" {
				t.Errorf("%s: robots %q, canonical %q; the page must stay out of search engines", path, found.Robots, found.Canonical)
			}
		} else if want := site.DefaultURL + path; found.Canonical != want || found.Robots != "" {
			t.Errorf("%s: canonical %q (want %q), robots %q", path, found.Canonical, want, found.Robots)
		}
		for _, link := range found.Links {
			if strings.HasPrefix(link, "/") {
				links[link] = true
			}
		}
	}

	// Every link inside the site leads straight to a page: no redirect on
	// the way, and no dead end.
	if len(links) < len(pagePaths())-1 {
		t.Errorf("the pages link to only %d addresses of the site: %v", len(links), links)
	}
	for link := range links {
		if status, _ := get(t, link); status != http.StatusOK {
			t.Errorf("the link %s answers %d", link, status)
		}
	}

	// Scripts, styles and modules may be kept forever: their names change
	// when they do.
	var assets []string
	p.run(&assets, `() => performance.getEntriesByType('resource').map((entry) => new URL(entry.name).pathname)`)
	hashed := 0
	for _, asset := range assets {
		if strings.HasPrefix(asset, "/assets/") || strings.HasPrefix(asset, "/wasm/") {
			hashed++
			if _, header := get(t, asset); header.Get("Cache-Control") != "public, max-age=31536000, immutable" {
				t.Errorf("%s: Cache-Control %q", asset, header.Get("Cache-Control"))
			}
		}
	}
	if hashed == 0 {
		t.Errorf("the last page loaded no asset: %v", assets)
	}

	// An address that does not exist gets the same page, with status 404.
	// The browser reports that, as it should; nothing else may go wrong.
	missing := baseURL + "/tools/no-such-tool/"
	p.tolerate("404 for " + missing)
	p.tolerate("status of 404")
	p.open(missing)
	if loaded := p.lastDocument(); loaded.Status != http.StatusNotFound {
		t.Errorf("%s: status %d, want 404", missing, loaded.Status)
	}
	if heading := p.text("h1"); !strings.Contains(strings.ToLower(heading), "not found") {
		t.Errorf("%s shows %q", missing, heading)
	}
}

// The tests above prove nothing unless a violation would be noticed. This
// one commits every kind of violation the policy exists to stop, and
// expects each to be refused and reported.
func TestContentSecurityPolicyIsEnforced(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/")
	var got struct {
		InlineScript bool `json:"inlineScript"`
		Eval         bool `json:"eval"`
		InlineStyle  bool `json:"inlineStyle"`
		StyleElement bool `json:"styleElement"`
		Fetch        bool `json:"fetch"`
		Handler      bool `json:"handler"`
	}
	p.run(&got, `async () => {
		const script = document.createElement('script');
		script.textContent = 'window.__inlineScriptRan = true';
		document.head.append(script);

		let evaluated = false;
		try { evaluated = (0, eval)('true'); } catch (err) {}

		const box = document.createElement('div');
		box.setAttribute('style', 'position: fixed');
		box.setAttribute('onclick', 'window.__handlerRan = true');
		document.body.append(box);
		const inlineStyle = getComputedStyle(box).position === 'fixed';
		box.click();

		const sheet = document.createElement('style');
		sheet.textContent = 'body { outline: 3px solid red }';
		document.head.append(sheet);
		const styleElement = getComputedStyle(document.body).outlineStyle === 'solid';

		let fetched = false;
		try { await fetch('https://elsewhere.invalid/collect'); fetched = true; } catch (err) {}

		box.remove();
		sheet.remove();
		script.remove();
		return {
			inlineScript: Boolean(window.__inlineScriptRan), eval: evaluated, inlineStyle, styleElement,
			fetch: fetched, handler: Boolean(window.__handlerRan),
		};
	}`)
	if got.InlineScript || got.Eval || got.InlineStyle || got.StyleElement || got.Fetch || got.Handler {
		t.Errorf("the policy let something through: %+v", got)
	}
	p.settle()
	reported := strings.Join(p.takeProblems(), "\n")
	for _, directive := range []string{"script-src-elem", "script-src ", "style-src-attr", "style-src-elem", "script-src-attr", "connect-src"} {
		if !strings.Contains(reported, "content security policy violation: "+directive) {
			t.Errorf("no violation of %s was reported:\n%s", strings.TrimSpace(directive), reported)
		}
	}
}

// The first release was a single page that kept its place in the fragment.
// Its addresses are in bookmarks and in links on other sites.
func TestAddressesOfTheFirstReleaseStillWork(t *testing.T) {
	p := newPage(t)
	for old, want := range map[string]string{
		"/#/tools/metadata-scrubber":   "/tools/metadata-scrubber/",
		"/#/tools/password-generator/": "/tools/password-generator/",
		"/#/about":                     "/about/",
		"/#/legal":                     "/legal/",
		"/#/?category=privacy":         "/?category=privacy",
		// These mean nothing, and stay on the home page.
		"/#/":                    "/#/",
		"/#/tools/no-such-tool":  "/#/tools/no-such-tool",
		"/#/?category=<script>":  "/#/?category=%3Cscript%3E",
		"/#//elsewhere.invalid/": "/#//elsewhere.invalid/",
		"/#section":              "/#section",
	} {
		// From a blank page, so that the address is loaded and not merely
		// scrolled to.
		p.goTo("about:blank")
		p.goTo(baseURL + old)
		p.wait("the page behind "+old, `async (want) => {
			if (location.pathname + location.search + location.hash !== want) return false;
			if (document.readyState !== 'complete' || !window.libreutils) return false;
			await window.libreutils.ready;
			return true;
		}`, want)
	}

	// The category of an old link is applied, not just carried along.
	p.goTo("about:blank")
	p.goTo(baseURL + "/#/?category=privacy")
	p.wait("the filtered catalog", `() => location.search === '?category=privacy' && Boolean(window.libreutils) && document.querySelector('#category-nav [aria-pressed="true"]')?.dataset.category === 'privacy'`)
	var shown []string
	p.run(&shown, `() => Array.from(document.querySelectorAll('#tools-grid > li:not([hidden])'), (card) => card.dataset.category)`)
	if len(shown) == 0 || slices.ContainsFunc(shown, func(category string) bool { return category != "privacy" }) {
		t.Errorf("the catalog shows the categories %v, want only privacy", shown)
	}
}

func TestHomeSearchAndCategories(t *testing.T) {
	p := newPage(t)
	p.open(baseURL + "/")
	visible := func() []string {
		var slugs []string
		p.run(&slugs, `() => Array.from(document.querySelectorAll('#tools-grid > li:not([hidden]) a'), (a) => a.getAttribute('href'))`)
		return slugs
	}
	var all []string
	for _, tool := range tools.All {
		all = append(all, tool.Path())
	}
	if got := visible(); !slices.Equal(got, all) {
		t.Fatalf("the catalog lists %v, want %v", got, all)
	}

	// Searching narrows the list as one types, by name and by keyword.
	p.fill("#tool-search", "checksum")
	if got := visible(); !slices.Equal(got, []string{"/tools/checksum-generator/"}) {
		t.Errorf("searching for checksum shows %v", got)
	}
	if got := p.text("#tools-count"); got != fmt.Sprintf("1 of %d tools shown", len(all)) {
		t.Errorf("the count says %q", got)
	}
	p.fill("#tool-search", "no tool is called this")
	if got := visible(); len(got) != 0 || !p.visible("#tools-empty") {
		t.Errorf("a search without results shows %v; the empty note is visible: %v", got, p.visible("#tools-empty"))
	}
	p.fill("#tool-search", "")
	if got := visible(); !slices.Equal(got, all) || p.visible("#tools-empty") {
		t.Errorf("clearing the search shows %v", got)
	}

	// The tally beside the filters counts what is shown, in two digits.
	total := fmt.Sprintf("%02d", len(all))
	if got := p.text("#tools-tally"); got != total+" / "+total {
		t.Errorf("the tally says %q with every tool shown", got)
	}

	// The / key opens the Telescope finder from anywhere on the page without
	// typing itself into it; Escape closes it again and the catalog search
	// keeps what it had.
	p.run(nil, `() => document.activeElement?.blur()`)
	p.press("/")
	p.wait("the finder to open", `() => document.getElementById('palette')?.open === true && document.activeElement?.id !== 'tool-search'`)
	var finder struct {
		Focus string `json:"focus"`
		Query string `json:"query"`
		Mode  string `json:"mode"`
	}
	p.run(&finder, `() => ({ focus: document.activeElement?.className ?? '', query: document.querySelector('.palette-input').value, mode: document.getElementById('sl-mode').textContent })`)
	if finder.Focus != "palette-input" || finder.Query != "" || finder.Mode != "FIND" {
		t.Errorf("after pressing /, the focus is on %q, the finder holds %q and the mode is %q", finder.Focus, finder.Query, finder.Mode)
	}
	p.press("Escape")
	p.wait("the finder to close", `() => document.getElementById('palette').open === false && document.getElementById('sl-mode').textContent === 'NORMAL'`)
	p.fill("#tool-search", "iptc")
	if got := p.text("#tools-tally"); got != "01 / "+total {
		t.Errorf("the tally says %q for one match", got)
	}
	p.click("#tool-search")
	p.press("Escape")
	if got := visible(); !slices.Equal(got, all) || p.value("#tool-search") != "" {
		t.Errorf("Escape left %q in the search, showing %v", p.value("#tool-search"), got)
	}

	// Each category shows its tools, and puts itself in the address, so that
	// the view can be linked to and survives a reload.
	for _, category := range registry.Categories() {
		var want []string
		for _, tool := range tools.All {
			if tool.Category == category {
				want = append(want, tool.Path())
			}
		}
		if len(want) == 0 {
			continue
		}
		selector := fmt.Sprintf(`#category-nav button[data-category=%q]`, string(category))
		p.click(selector)
		if got := visible(); !slices.Equal(got, want) {
			t.Errorf("category %s shows %v, want %v", category, got, want)
		}
		var search string
		p.run(&search, `() => location.search`)
		if search != "?category="+string(category) {
			t.Errorf("category %s: the address has %q", category, search)
		}
		p.open(baseURL + "/" + search)
		if got := visible(); !slices.Equal(got, want) {
			t.Errorf("category %s after a reload shows %v, want %v", category, got, want)
		}
	}
	p.click(`#category-nav button[data-category="all"]`)
	var search string
	p.run(&search, `() => location.search`)
	if got := visible(); !slices.Equal(got, all) || search != "" {
		t.Errorf("all categories: %v, address %q", got, search)
	}

	// A card leads to its tool.
	p.click(`#tools-grid a[href="/tools/text-encoder/"]`)
	p.wait("the tool page", `() => location.pathname === '/tools/text-encoder/' && document.readyState === 'complete'`)
}

func TestTheme(t *testing.T) {
	p := newPage(t)
	scheme := func(value string) {
		p.cmd("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": value}}})
	}
	type state struct {
		Attribute   string  `json:"attribute"`
		AriaLabel   string  `json:"ariaLabel"`
		Title       string  `json:"title"`
		Stored      string  `json:"stored"`
		Old         string  `json:"old"`
		Dark        bool    `json:"dark"`
		VisibleText string  `json:"visibleText"`
		TextContent string  `json:"textContent"`
		SunVisible  bool    `json:"sunVisible"`
		MoonVisible bool    `json:"moonVisible"`
		Width       float64 `json:"width"`
		Height      float64 `json:"height"`
		Background  string  `json:"background"`
	}
	look := func() state {
		var s state
		p.run(&s, `() => {
			const background = getComputedStyle(document.documentElement).backgroundColor;
			const [red, green, blue] = background.match(/\d+/g).map(Number);
			const btn = document.getElementById('theme-toggle');
			const sun = btn.querySelector('.theme-icon-sun');
			const moon = btn.querySelector('.theme-icon-moon');
			const rect = btn.getBoundingClientRect();
			const shown = (el) => {
				if (!el) return false;
				const r = el.getBoundingClientRect();
				return getComputedStyle(el).display !== 'none' && r.width > 0 && r.height > 0;
			};
			return {
				attribute: document.documentElement.dataset.theme ?? '',
				ariaLabel: btn.getAttribute('aria-label') ?? '',
				title: btn.getAttribute('title') ?? '',
				stored: localStorage.getItem('libreutils-theme') ?? '',
				old: localStorage.getItem('lu-theme') ?? '',
				dark: red + green + blue < 3 * 128,
				visibleText: btn.innerText.trim(),
				textContent: btn.textContent.trim(),
				sunVisible: shown(sun),
				moonVisible: shown(moon),
				width: rect.width,
				height: rect.height,
				background,
			};
		}`)
		return s
	}
	assertVisual := func(ctx string, s state, wantDark bool) {
		t.Helper()
		wantLabel := "Switch to dark theme"
		if wantDark {
			wantLabel = "Switch to light theme"
		}
		if s.Dark != wantDark || s.AriaLabel != wantLabel || s.Title != wantLabel ||
			s.VisibleText != "" || s.TextContent != "" ||
			s.SunVisible != wantDark || s.MoonVisible != !wantDark ||
			s.Width < 36 || s.Height < 36 {
			t.Errorf("%s: want dark=%v, got %+v", ctx, wantDark, s)
		}
	}

	// Without a choice, the page follows the system and shows the matching SVG.
	scheme("light")
	p.open(baseURL + "/")
	if s := look(); s.Attribute != "" || s.Stored != "" {
		t.Errorf("light system, no choice: %+v", s)
	} else {
		assertVisual("home light system, no choice", s, false)
	}
	scheme("dark")
	p.wait("the page to follow the system", `() => document.getElementById('theme-toggle').getAttribute('aria-label') === 'Switch to light theme'`)
	if s := look(); s.Attribute != "" || s.Stored != "" {
		t.Errorf("dark system, no choice: %+v", s)
	} else {
		assertVisual("home dark system, no choice", s, true)
	}

	// Legacy 'auto' and 'system' values still follow OS preference cleanly.
	for _, legacy := range []string{"auto", "system"} {
		p.run(nil, `(v) => localStorage.setItem('libreutils-theme', v)`, legacy)
		scheme("light")
		p.open(baseURL + "/about/")
		if s := look(); s.Attribute != "" || s.Stored != legacy {
			t.Errorf("legacy %q on light system: %+v", legacy, s)
		} else {
			assertVisual("legacy "+legacy+" on light system", s, false)
		}
		scheme("dark")
		p.wait("legacy "+legacy+" to follow dark system", `() => document.getElementById('theme-toggle').getAttribute('aria-label') === 'Switch to light theme'`)
		assertVisual("legacy "+legacy+" on dark system", look(), true)
	}

	// A choice wins over the system, flips Sun <-> Moon, persists across reloads,
	// and works on both the home page and a tool page.
	p.run(nil, `() => localStorage.removeItem('libreutils-theme')`)
	scheme("dark")
	p.open(baseURL + "/")
	assertVisual("home before click", look(), true)
	p.click("#theme-toggle")
	if s := look(); s.Attribute != "light" || s.Stored != "light" {
		t.Errorf("after choosing light on a dark system: %+v", s)
	} else {
		assertVisual("home after choosing light", s, false)
	}
	p.open(baseURL + "/")
	if s := look(); s.Attribute != "light" || s.Stored != "light" {
		t.Errorf("home after reload in light: %+v", s)
	} else {
		assertVisual("home after reload in light", s, false)
	}
	p.click("#theme-toggle")
	if s := look(); s.Attribute != "dark" || s.Stored != "dark" {
		t.Errorf("after choosing dark: %+v", s)
	} else {
		assertVisual("home after choosing dark", s, true)
	}
	scheme("light")
	p.open(baseURL + "/tools/text-encoder/")
	if s := look(); s.Attribute != "dark" || s.Stored != "dark" {
		t.Errorf("on a tool page, with a light system: %+v", s)
	} else {
		assertVisual("tool page persisted dark", s, true)
	}
	p.click("#theme-toggle")
	if s := look(); s.Attribute != "light" || s.Stored != "light" {
		t.Errorf("tool page after toggling to light: %+v", s)
	} else {
		assertVisual("tool page toggled to light", s, false)
	}

	// The choice made in the first release is taken over, once.
	p.run(nil, `() => { localStorage.removeItem('libreutils-theme'); localStorage.setItem('lu-theme', 'dark'); }`)
	p.open(baseURL + "/")
	if s := look(); s.Attribute != "dark" || s.Stored != "dark" || s.Old != "" {
		t.Errorf("with the choice of the first release: %+v", s)
	} else {
		assertVisual("migrated dark from first release", s, true)
	}
	p.run(nil, `() => { localStorage.setItem('libreutils-theme', 'light'); localStorage.setItem('lu-theme', 'dark'); }`)
	p.open(baseURL + "/")
	if s := look(); s.Attribute != "light" || s.Stored != "light" || s.Old != "" {
		t.Errorf("a newer choice must win over the one of the first release: %+v", s)
	} else {
		assertVisual("newer light wins over first release", s, false)
	}
}

// overflow returns what makes the page wider than the screen.
func overflow(p *page) string {
	p.t.Helper()
	var wide string
	p.run(&wide, `() => {
		const width = document.documentElement.clientWidth;
		if (document.documentElement.scrollWidth <= width) return '';
		// Name the culprits: elements that reach past the right edge and are
		// not inside a box that scrolls on its own.
		const scrolls = (node) => {
			for (let box = node.parentElement; box; box = box.parentElement) {
				if (['auto', 'scroll', 'hidden'].includes(getComputedStyle(box).overflowX)) return true;
			}
			return false;
		};
		const culprits = Array.from(document.body.querySelectorAll('*'))
			.filter((node) => node.getBoundingClientRect().right > width + 0.5 && !scrolls(node))
			.slice(0, 5)
			.map((node) => node.tagName.toLowerCase() + (node.id ? '#' + node.id : '') + (node.className ? '.' + String(node.className).replace(/\s+/g, '.') : ''));
		return 'the page is ' + document.documentElement.scrollWidth + ' wide on a screen of ' + width + ': ' + culprits.join(', ');
	}`)
	return wide
}

func TestSmallScreens(t *testing.T) {
	p := newPage(t)
	for _, width := range []int{320, 360} {
		p.viewport(width, 640, true)
		for _, path := range pagePaths() {
			p.open(baseURL + path)
			if wide := overflow(p); wide != "" {
				t.Errorf("%s at %d pixels: %s", path, width, wide)
			}
		}
	}

	// Results are where long, unbreakable text appears: digests of 128
	// characters, passwords of 256, file names without a space.
	p.viewport(320, 640, true)
	p.open(baseURL + "/tools/checksum-generator/")
	p.click("#cs-tab-text-tab")
	p.fill("#cs-text", "abc")
	p.waitDigests("sha512")
	if !p.visible("#cs-digest-sha512") {
		t.Error("the SHA-512 digest is not shown")
	}
	if wide := overflow(p); wide != "" {
		t.Errorf("checksum results at 320 pixels: %s", wide)
	}

	p.open(baseURL + "/tools/password-generator/")
	p.set("#pw-length", "64")
	if wide := overflow(p); wide != "" {
		t.Errorf("a long password at 320 pixels: %s", wide)
	}
	p.click("#pw-tab-passphrase-tab")
	p.wait("a passphrase", `() => document.getElementById('pw-output').value.includes('-')`)
	p.set("#pp-words", "12")
	if wide := overflow(p); wide != "" {
		t.Errorf("a long passphrase at 320 pixels: %s", wide)
	}

	p.open(baseURL + "/tools/text-encoder/")
	p.fill("#te-input", strings.Repeat("unbreakable", 40))
	p.click("#te-encode")
	if wide := overflow(p); wide != "" {
		t.Errorf("a long encoding at 320 pixels: %s", wide)
	}

	// Loading a sample or importing fills the panes and their toolbars, which
	// must wrap instead of pushing the page wider than the screen.
	for _, tc := range []struct {
		name, tool string
		steps      []string
		ready      string
	}{
		{"Load sample", "config-converter", []string{"#cc-preset-api"}, `() => document.getElementById('cc-output').value.trim() !== ''`},
		{"Load sample", "csv-json", []string{"#cj-sample-people"}, `() => document.querySelectorAll('.cj-table tbody tr').length > 0`},
		{"Load sample", "env-compare", []string{"#ec-sample"}, `() => document.querySelectorAll('.ec-filter-btn')[0].textContent !== 'All (0)'`},
		{"Import tab", "markdown-table", []string{"#mt-tab-import-tab", "#mt-import-sample-csv", "#mt-import-run"}, `() => document.getElementById('mt-output').textContent.trim() !== ''`},
		{"Load sample", "audio-converter", []string{"#ac-sample"}, `() => !document.getElementById('ac-source').hidden && !document.getElementById('ac-convert').disabled`},
		{"Load sample", "diff-checker", []string{"#dc-sample"}, `() => document.getElementById('dc-summary').textContent.trim() !== ''`},
		{"Generate sample", "video-converter", []string{"#vc-sample"}, `() => !document.getElementById('vc-meta-card').hidden`},
	} {
		p.viewport(320, 640, true)
		p.open(baseURL + "/tools/" + tc.tool + "/")
		for _, step := range tc.steps {
			p.click(step)
		}
		p.wait(tc.tool+" after "+tc.name, tc.ready)
		if wide := overflow(p); wide != "" {
			t.Errorf("%s after %s at 320 pixels: %s", tc.tool, tc.name, wide)
		}
		var scroll int
		p.run(&scroll, `() => document.documentElement.scrollWidth`)
		if scroll > 320 {
			t.Errorf("%s after %s at 320 pixels scrolls sideways: scrollWidth %d", tc.tool, tc.name, scroll)
		}
	}
}
