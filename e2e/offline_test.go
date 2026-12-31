//go:build e2e

package e2e

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// worker describes the service worker of a built site.
type worker struct {
	Cache    string   // the name of the cache it keeps the site in
	Precache []string // the addresses it saves on installation
}

func readWorker(t *testing.T, dir string) worker {
	t.Helper()
	script := string(readFile(t, filepath.Join(dir, "sw.js")))
	version := regexp.MustCompile(`const VERSION = '([0-9a-f]{16})';`).FindStringSubmatch(script)
	list := regexp.MustCompile(`const PRECACHE = (\[.*\]);`).FindStringSubmatch(script)
	if version == nil || list == nil {
		t.Fatalf("%s/sw.js was not filled in by the build", dir)
	}
	w := worker{Cache: "lu-cache-" + version[1]}
	if err := json.Unmarshal([]byte(list[1]), &w.Precache); err != nil {
		t.Fatal(err)
	}
	slices.Sort(w.Precache)
	return w
}

// cacheState is what a page finds in the browser's caches.
type cacheState struct {
	Names      []string `json:"names"`
	Saved      []string `json:"saved"`
	Controlled bool     `json:"controlled"`
}

func (p *page) caches() cacheState {
	p.t.Helper()
	var state cacheState
	p.run(&state, `async () => {
		const names = (await caches.keys()).sort();
		const saved = [];
		for (const name of names) {
			for (const request of await (await caches.open(name)).keys()) saved.push(new URL(request.url).pathname);
		}
		return { names, saved: saved.sort(), controlled: Boolean(navigator.serviceWorker.controller) };
	}`)
	return state
}

func (p *page) waitForWorker() {
	p.t.Helper()
	p.wait("the service worker to be active", `async () => {
		const registration = await navigator.serviceWorker.getRegistration();
		return registration?.active?.state === 'activated';
	}`)
}

// The site is saved as a whole on the first visit, and from then on every
// page and every tool works without a network.
func TestWorksOffline(t *testing.T) {
	s := serveSite(t, siteDir)
	want := readWorker(t, siteDir)
	p := newPage(t)
	p.open(s.URL + "/tools/text-encoder/")
	p.waitForWorker()

	state := p.caches()
	if !slices.Equal(state.Names, []string{want.Cache}) || !slices.Equal(state.Saved, want.Precache) {
		t.Fatalf("the caches %v hold %d files, want %s with %d files\nsaved: %v", state.Names, len(state.Saved), want.Cache, len(want.Precache), state.Saved)
	}
	// A page that was opened without the service worker is left alone: it
	// is not taken over behind its back.
	if state.Controlled {
		t.Error("the service worker took over a page that was already open")
	}

	// What is saved is the whole site: every file of the build, under the
	// address a visitor uses, except the few that only the host reads.
	var files []string
	err := filepath.WalkDir(siteDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(siteDir, path)
		if err != nil {
			return err
		}
		address := "/" + strings.TrimSuffix(filepath.ToSlash(rel), "index.html")
		switch address {
		case "/_headers", "/robots.txt", "/sitemap.xml", "/og-image.png", "/sw.js", "/.libreutils-build":
			return nil
		}
		files = append(files, address)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	if !slices.Equal(files, want.Precache) {
		t.Errorf("the service worker saves\n%v\nbut the site is made of\n%v", want.Precache, files)
	}

	// From the next page on, the service worker is in charge.
	p.open(s.URL + "/")
	if !p.caches().Controlled {
		t.Fatal("the second page is not controlled by the service worker")
	}

	s.stop() // the network is gone
	if response, err := http.Get(s.URL + "/"); err == nil {
		response.Body.Close()
		t.Fatal("the server still answers")
	}

	for _, path := range pagePaths() {
		p.open(s.URL + path)
		if loaded := p.lastDocument(); loaded.Status != http.StatusOK {
			t.Errorf("offline, %s answers %d", path, loaded.Status)
		}
		if heading := p.text("h1"); heading == "" {
			t.Errorf("offline, %s has no heading", path)
		}
	}
	// Addresses are forgiving offline as they are online.
	p.open(s.URL + "/about")
	if heading := p.text("h1"); !strings.Contains(heading, "About") {
		t.Errorf("offline, /about shows %q", heading)
	}

	// An address that does not exist still gets the page that says so.
	missing := s.URL + "/tools/no-such-tool/"
	p.tolerate("404 for " + missing)
	p.tolerate("status of 404")
	p.open(missing)
	if loaded := p.lastDocument(); loaded.Status != http.StatusNotFound {
		t.Errorf("offline, an unknown address answers %d, want 404", loaded.Status)
	}

	// The tools work, including their WebAssembly modules and data files,
	// none of which this browser has ever used.
	p.open(s.URL + "/tools/checksum-generator/")
	p.click("#cs-tab-text-tab")
	p.fill("#cs-text", "abc")
	p.waitDigests("sha256")
	if message, kind := p.waitStatus("#cs-status"); kind != "ok" {
		t.Fatalf("offline checksum: %q (%s)", message, kind)
	}
	if got := p.text("#cs-digest-sha256"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("offline, sha256 of abc is %s", got)
	}

	p.open(s.URL + "/tools/archive-manager/")
	p.click("#am-tab-create-tab")
	p.choose("#am-add-drop", tempFile(t, "offline.txt", []byte("packed without a network")))
	name, zipped := p.download(func() { p.click("#am-create") })
	reader, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if err != nil || len(reader.File) != 1 || reader.File[0].Name != "offline.txt" {
		t.Errorf("offline, the archive %q does not hold the file: %v", name, err)
	}

	p.open(s.URL + "/tools/password-generator/")
	p.click("#pw-tab-passphrase-tab")
	p.wait("a passphrase from the saved word list", `() => document.getElementById('pw-output').value.includes('-')`)

	p.open(s.URL + "/tools/text-encoder/")
	p.set("#te-mode", "html")
	p.fill("#te-input", "&hearts;")
	p.click("#te-decode")
	p.wait("the saved entity table", `() => document.getElementById('te-output').value === '♥'`)
}

// A new version never replaces the one a visitor is using. It is fetched in
// the background, announced, and put in charge when the visitor says so; then
// every open tab moves to it together.
func TestUpdateWaitsForTheUser(t *testing.T) {
	needBrowser(t)
	next := filepath.Join(t.TempDir(), "next")
	if err := build(next, "https://next.example"); err != nil {
		t.Fatal(err)
	}
	before, after := readWorker(t, siteDir), readWorker(t, next)
	if before.Cache == after.Cache {
		t.Fatal("two different builds have the same version")
	}

	s := serveSite(t, siteDir)
	p := newPage(t)
	p.open(s.URL + "/about/")
	p.waitForWorker()
	p.open(s.URL + "/about/")
	other := p.another()
	other.open(s.URL + "/legal/")
	for _, tab := range []*page{p, other} {
		if !tab.caches().Controlled {
			t.Fatal("a tab is not controlled by the service worker")
		}
		tab.run(nil, `() => { window.sameDocument = true; }`)
	}

	// The new version is published. The browser notices on its next check;
	// ask for that check now instead of waiting for it.
	if err := s.use(next); err != nil {
		t.Fatal(err)
	}
	p.run(nil, `async () => { await (await navigator.serviceWorker.getRegistration()).update(); }`)

	type offer struct {
		Same         bool   `json:"same"`
		Waiting      string `json:"waiting"`
		Active       bool   `json:"active"`
		Toast        string `json:"toast"`
		Announcement string `json:"announcement"`
	}
	for _, tab := range []*page{p, other} {
		tab.wait("the offer to update", `() => !document.getElementById('update-toast').hidden`)
		var got offer
		tab.run(&got, `async () => {
			const registration = await navigator.serviceWorker.getRegistration();
			return {
				same: window.sameDocument === true,
				waiting: registration.waiting?.state ?? '',
				active: registration.active === navigator.serviceWorker.controller || registration.active?.scriptURL === navigator.serviceWorker.controller?.scriptURL,
				toast: document.getElementById('update-toast').textContent,
				announcement: document.getElementById('update-status').textContent,
			};
		}`)
		if !got.Same || got.Waiting != "installed" || !got.Active {
			t.Errorf("while the update waits: page untouched %v, new worker %q, old worker in charge %v", got.Same, got.Waiting, got.Active)
		}
		if !strings.Contains(got.Toast, "Update ready") || !strings.Contains(got.Toast, "Reload") || got.Announcement == "" {
			t.Errorf("the offer reads %q, announced as %q", got.Toast, got.Announcement)
		}
	}
	if state := p.caches(); !slices.Equal(state.Names, slices.Sorted(slices.Values([]string{before.Cache, after.Cache}))) {
		t.Errorf("while the update waits, the caches are %v, want the old and the new one", state.Names)
	}

	// Going to another page does not sneak the new version in either: the
	// old worker stays in charge and the offer is made again.
	p.open(s.URL + "/tools/text-encoder/")
	p.wait("the offer on the next page", `() => !document.getElementById('update-toast').hidden`)
	p.run(nil, `() => { window.sameDocument = true; }`)

	// Accepting in one tab moves both.
	p.click("#update-toast button")
	for _, tab := range []*page{p, other} {
		tab.wait("the tab to reload under the new version", `async (cache) => {
			if (window.sameDocument || document.readyState !== 'complete' || !window.libreutils) return false;
			const names = await caches.keys();
			return names.length === 1 && names[0] === cache && Boolean(navigator.serviceWorker.controller)
				&& document.getElementById('update-toast').hidden;
		}`, after.Cache)
	}
	var canonical string
	other.run(&canonical, `() => document.querySelector('link[rel="canonical"]').href`)
	if canonical != "https://next.example/legal/" {
		t.Errorf("after the update the page is %q, want the one of the new build", canonical)
	}
	if state := other.caches(); !slices.Equal(state.Saved, after.Precache) {
		t.Errorf("after the update the cache holds %d files, want the %d of the new build", len(state.Saved), len(after.Precache))
	}
}

// Visitors of the first release have its service worker, which answers from
// its cache before asking the network, and its page, which cannot be told to
// update. When they come back, the new site must take over by itself: the
// old cache is deleted, and each open tab is sent to the page that its
// address meant in the first release.
func TestUpgradeFromTheFirstRelease(t *testing.T) {
	s := serveSite(t, filepath.Join("testdata", "first-release"))
	want := readWorker(t, siteDir)
	p := newPage(t)

	installed := `async () => {
		if (window.firstRelease !== true || !navigator.serviceWorker.controller) return false;
		const names = await caches.keys();
		return names.length === 1 && names[0] === 'libreutils-v0.2.0' && (await (await caches.open(names[0])).keys()).length >= 6;
	}`
	p.goTo(s.URL + "/")
	p.wait("the first release to install itself", installed)
	other := p.another()
	other.goTo(s.URL + "/")
	other.wait("the first release in a second tab", installed)

	// One tab is on a tool, with the dark theme chosen; the other is on the
	// home page.
	p.run(nil, `() => {
		localStorage.setItem('lu-theme', 'dark');
		location.hash = '#/tools/metadata-scrubber';
	}`)

	// The new site is published, and the visitor comes back to the tab.
	if err := s.use(siteDir); err != nil {
		t.Fatal(err)
	}
	p.cmd("Page.reload", nil)

	arrived := `async (path) => {
		if (location.pathname !== path || location.hash !== '' || document.readyState !== 'complete' || !window.libreutils) return false;
		await window.libreutils.ready;
		return !window.firstRelease;
	}`
	p.wait("the tab on a tool to arrive at the page of that tool", arrived, "/tools/metadata-scrubber/")
	other.wait("the tab on the home page to arrive at the new home page", arrived, "/")

	state := p.caches()
	if !slices.Equal(state.Names, []string{want.Cache}) || !slices.Equal(state.Saved, want.Precache) || !state.Controlled {
		t.Errorf("after the upgrade the caches are %v with %d files, controlled: %v; want only %s with %d files",
			state.Names, len(state.Saved), state.Controlled, want.Cache, len(want.Precache))
	}
	var theme struct {
		Attribute string `json:"attribute"`
		Stored    string `json:"stored"`
		Old       string `json:"old"`
	}
	p.run(&theme, `() => ({
		attribute: document.documentElement.dataset.theme ?? '',
		stored: localStorage.getItem('libreutils-theme') ?? '',
		old: localStorage.getItem('lu-theme') ?? '',
	})`)
	if theme.Attribute != "dark" || theme.Stored != "dark" || theme.Old != "" {
		t.Errorf("the theme chosen in the first release: %+v", theme)
	}
	if heading := p.text("h1"); !strings.Contains(heading, "Metadata") {
		t.Errorf("the tab shows %q", heading)
	}

	// And the tool it arrived at works.
	p.choose("#ms-drop", repoFile("pkg", "tools", "metadatascrubber", "testdata", "golden", "photo-camera.jpg"))
	p.waitScrubbed()
	if name := p.text("#ms-inspector-name"); name != "photo-camera.jpg" || !p.visible("#ms-single") {
		t.Errorf("after the upgrade the result card shows %q", name)
	}

	// The worker of the first release may have been saving a file while it
	// was replaced, which brings its cache back. The next page view clears
	// it away, and nothing else changes.
	p.run(nil, `async () => {
		const cache = await caches.open('libreutils-v0.2.0');
		await cache.put('/', new Response('written late'));
		window.sameDocument = true;
	}`)
	other.run(nil, `() => { window.sameDocument = true; }`)
	p.open(s.URL + "/about/")
	p.wait("the cache of the first release to be cleared away", `async (cache) => {
		const names = await caches.keys();
		return names.length === 1 && names[0] === cache;
	}`, want.Cache)
	var untouched bool
	other.run(&untouched, `() => window.sameDocument === true && document.getElementById('update-toast').hidden`)
	if !untouched {
		t.Error("clearing away the cache of the first release disturbed the other tab")
	}
}
