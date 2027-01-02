//go:build e2e

package e2e

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/tools"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
)

// The shell is the same on every page: the list of tools on the left, the
// page on the right, a 40 pixel bar above and a 26 pixel powerline below.
func TestSplitShell(t *testing.T) {
	p := newPage(t)
	p.viewport(1440, 900, false)
	type row struct {
		Href string `json:"href"`
		Num  string `json:"num"`
		Name string `json:"name"`
	}
	type shell struct {
		Title       string   `json:"title"`
		Rows        []row    `json:"rows"`
		Current     []string `json:"current"`
		HeaderH     float64  `json:"headerH"`
		StatusH     float64  `json:"statusH"`
		SideW       float64  `json:"sideW"`
		Segments    []string `json:"segments"`
		Tabs        int      `json:"tabs"`
		HeaderText  string   `json:"headerText"`
		Font        string   `json:"font"`
		Radius      string   `json:"radius"`
		FilterHolds string   `json:"filterHolds"`
		Categories  []string `json:"categories"`
		Brand       string   `json:"brand"`
		Drop        string   `json:"drop"`
		ThemeText   string   `json:"themeText"`
	}
	look := func() shell {
		var s shell
		p.run(&s, `() => {
			const box = (sel) => document.querySelector(sel).getBoundingClientRect();
			return {
				title: document.querySelector('#sidebar .frame-title').textContent,
				rows: Array.from(document.querySelectorAll('#side-list .side-row'), (a) => ({
					href: a.getAttribute('href'), num: a.querySelector('.side-num').textContent, name: a.querySelector('.side-name').textContent })),
				current: Array.from(document.querySelectorAll('#side-list [aria-current="page"]'), (a) => a.getAttribute('href')),
				headerH: box('.site-header').height,
				statusH: box('#statusline').height,
				sideW: box('#sidebar').width,
				segments: Array.from(document.querySelectorAll('#statusline .sg'), (n) => n.textContent),
				tabs: document.querySelectorAll('.site-header [role="tab"], .site-header .tab-btn').length,
				headerText: document.querySelector('.site-header').textContent,
				font: getComputedStyle(document.body).fontFamily,
				radius: getComputedStyle(document.querySelector('.side-filter')).borderRadius,
				filterHolds: document.getElementById('side-filter').placeholder,
				categories: Array.from(document.querySelectorAll('.side-cat'), (b) => b.textContent),
				brand: document.querySelector('.brand').getAttribute('href') + ' ' + document.querySelector('.brand').textContent.trim(),
				drop: document.getElementById('dropbar').textContent,
				themeText: document.getElementById('theme-toggle').textContent.trim(),
			};
		}`)
		return s
	}

	for _, path := range []string{"/", "/tools/audio-converter/", "/about/", "/legal/", "/404"} {
		p.open(baseURL + path)
		s := look()
		if s.Title != fmt.Sprintf("TOOLS (%d)", len(tools.All)) {
			t.Errorf("%s: the list is titled %q", path, s.Title)
		}
		if len(s.Rows) != len(tools.All) {
			t.Fatalf("%s: the list has %d rows for %d tools", path, len(s.Rows), len(tools.All))
		}
		for i, tool := range tools.All {
			if got := s.Rows[i]; got.Href != tool.Path() || got.Num != fmt.Sprintf("%02d", i+1) || got.Name != tool.Name {
				t.Errorf("%s: row %d is %+v, want %s %02d %s", path, i+1, got, tool.Path(), i+1, tool.Name)
			}
		}
		want := []string(nil)
		if strings.HasPrefix(path, "/tools/") {
			want = []string{path}
		}
		if !slices.Equal(s.Current, want) {
			t.Errorf("%s: the marked rows are %v, want %v", path, s.Current, want)
		}
		if s.HeaderH != 40 || s.StatusH != 26 || s.SideW != 276 {
			t.Errorf("%s: header %.1f, statusline %.1f and list %.1f pixels, want 40, 26 and 276", path, s.HeaderH, s.StatusH, s.SideW)
		}
		if s.Tabs != 0 || strings.Contains(s.HeaderText, "Workbench") || strings.Contains(s.HeaderText, "Catalog") {
			t.Errorf("%s: the header has mode tabs: %d tabs, %q", path, s.Tabs, s.HeaderText)
		}
		if !strings.Contains(s.HeaderText, fmt.Sprintf("%d local tools · offline · files never leave this device", len(tools.All))) {
			t.Errorf("%s: the header does not make its promise: %q", path, s.HeaderText)
		}
		if s.Brand != "/ ▎LIBREUTILS" || !strings.Contains(s.Drop, "DROP ANY FILE HERE") || !strings.Contains(s.Drop, "the right tool opens") || s.ThemeText != "" {
			t.Errorf("%s: brand %q, drop bar %q, theme button text %q", path, s.Brand, s.Drop, s.ThemeText)
		}
		if !strings.Contains(s.Font, "monospace") || s.Radius != "0px" {
			t.Errorf("%s: font %q, corner radius %q: the shell is not square and monospaced", path, s.Font, s.Radius)
		}
		if s.FilterHolds != "filter tools" || !slices.Equal(s.Categories, []string{"ALL", "FILE", "IMG", "TEXT", "CRYPT", "PRIV", "COMP"}) {
			t.Errorf("%s: filter placeholder %q, categories %v", path, s.FilterHolds, s.Categories)
		}
	}

	// The powerline names the position: a tool, or the home of the site.
	p.open(baseURL + "/tools/audio-converter/")
	if got := look().Segments; !slices.Equal(got, []string{"NORMAL", "06 audio-converter", "0 B NET", fmt.Sprintf("%d TOOLS", len(tools.All)), "SPLIT", "LOCAL"}) {
		t.Errorf("the statusline of a tool says %q", got)
	}
	p.open(baseURL + "/")
	if got := look().Segments; !slices.Equal(got, []string{"NORMAL", "~/libreutils", "0 B NET", fmt.Sprintf("%d TOOLS", len(tools.All)), "SPLIT", "LOCAL"}) {
		t.Errorf("the statusline of the home page says %q", got)
	}
	// The mode follows the focus: INSERT in a field, NORMAL outside one.
	p.click("#tool-search")
	p.wait("INSERT mode", `() => document.getElementById('sl-mode').textContent === 'INSERT'`)
	p.run(nil, `() => document.activeElement.blur()`)
	p.wait("NORMAL mode", `() => document.getElementById('sl-mode').textContent === 'NORMAL'`)

	// The pages beside the list: the path, the neighbours and the titled frame.
	p.open(baseURL + "/tools/audio-converter/")
	var tool struct {
		Path   string   `json:"path"`
		Prev   string   `json:"prev"`
		Next   string   `json:"next"`
		Pos    string   `json:"pos"`
		Frame  string   `json:"frame"`
		Panels int      `json:"panels"`
		Legend []string `json:"legend"`
	}
	p.run(&tool, `() => ({
		path: document.querySelector('.breadcrumb').textContent,
		prev: document.querySelector('.pager-prev').getAttribute('href'),
		next: document.querySelector('.pager-next').getAttribute('href'),
		pos: document.querySelector('.pager-pos').textContent,
		frame: document.querySelector('.tool-title').textContent,
		panels: document.querySelectorAll('.panel').length,
		legend: Array.from(document.querySelectorAll('.panel > .panel-label:first-child'), (n) => n.textContent),
	})`)
	if tool.Path != "~/libreutils/audio-converter" || tool.Prev != "/tools/image-converter/" || tool.Next != "/tools/video-converter/" ||
		tool.Pos != fmt.Sprintf("06/%d", len(tools.All)) || tool.Frame != "06·Audio Converter" || tool.Panels == 0 {
		t.Errorf("tool page: %+v", tool)
	}
	p.click(".pager-next")
	p.wait("the next tool", `() => location.pathname === '/tools/video-converter/' && document.readyState === 'complete'`)
}

func visibleRows(p *page) []string {
	var rows []string
	p.run(&rows, `() => Array.from(document.querySelectorAll('#side-list .side-item:not([hidden]) .side-row'), (a) => a.getAttribute('href'))`)
	return rows
}

func TestSidebarFilters(t *testing.T) {
	p := newPage(t)
	p.viewport(1440, 900, false)
	p.open(baseURL + "/tools/diff-checker/")
	var all []string
	for _, tool := range tools.All {
		all = append(all, tool.Path())
	}
	if got := visibleRows(p); !slices.Equal(got, all) {
		t.Fatalf("the list shows %d rows, want every tool", len(got))
	}

	// Each category shows its tools, and the title counts them.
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
		p.click(fmt.Sprintf(`.side-cat[data-category=%q]`, string(category)))
		if got := visibleRows(p); !slices.Equal(got, want) {
			t.Errorf("category %s shows %v, want %v", category, got, want)
		}
		if got := p.text("#side-count"); got != fmt.Sprint(len(want)) {
			t.Errorf("category %s: the title counts %s tools, want %d", category, got, len(want))
		}
		if !p.visible(`.side-cat[aria-pressed="true"][data-category="` + string(category) + `"]`) {
			t.Errorf("category %s is not marked as pressed", category)
		}
	}
	p.click(`.side-cat[data-category="all"]`)
	if got := visibleRows(p); !slices.Equal(got, all) || p.text("#side-count") != fmt.Sprint(len(all)) {
		t.Errorf("all categories show %d rows", len(got))
	}

	// Typing narrows the list by name at once, and by description and
	// keyword as soon as the list of the finder has arrived.
	p.fill("#side-filter", "checksum")
	if got := visibleRows(p); !slices.Equal(got, []string{"/tools/checksum-generator/"}) {
		t.Errorf("filtering for checksum shows %v", got)
	}
	p.fill("#side-filter", "exif")
	p.wait("the keyword match", `() => Array.from(document.querySelectorAll('#side-list .side-item:not([hidden]) .side-row'), (a) => a.getAttribute('href')).includes('/tools/metadata-scrubber/')`)
	p.fill("#side-filter", "no tool is called this")
	if got := visibleRows(p); len(got) != 0 || !p.visible("#side-empty") || p.text("#side-count") != "0" {
		t.Errorf("a filter without a match shows %v; the empty note is visible: %v", got, p.visible("#side-empty"))
	}
	p.click("#side-filter")
	p.press("Escape")
	if got := visibleRows(p); !slices.Equal(got, all) || p.value("#side-filter") != "" {
		t.Errorf("Escape left %q in the filter, showing %d rows", p.value("#side-filter"), len(got))
	}

	// The keyboard: j and k move through the rows, Enter opens the one in focus.
	p.run(nil, `() => document.querySelector('#side-list .side-row').focus()`)
	focus := func() string {
		var href string
		p.run(&href, `() => document.activeElement?.getAttribute('href') ?? ''`)
		return href
	}
	p.press("j")
	p.press("j")
	if got := focus(); got != all[2] {
		t.Errorf("after j, j the focus is on %q, want %q", got, all[2])
	}
	p.press("k")
	if got := focus(); got != all[1] {
		t.Errorf("after k the focus is on %q, want %q", got, all[1])
	}
	p.press("Enter")
	p.wait("the tool in focus", `(path) => location.pathname === path && document.readyState === 'complete'`, all[1])
}

func TestSidebarCollapses(t *testing.T) {
	p := newPage(t)
	p.viewport(1440, 900, false)
	p.open(baseURL + "/tools/qr-code/")
	type state struct {
		Side    string  `json:"side"`
		Stored  string  `json:"stored"`
		Width   float64 `json:"width"`
		Layout  string  `json:"layout"`
		List    bool    `json:"list"`
		Expand  bool    `json:"expand"`
		Current string  `json:"current"`
	}
	look := func() state {
		var s state
		p.run(&s, `() => ({
			side: document.documentElement.dataset.side ?? '',
			stored: localStorage.getItem('libreutils-sidebar') ?? '',
			width: document.getElementById('sidebar').getBoundingClientRect().width,
			layout: document.getElementById('sl-layout').textContent,
			list: document.querySelector('.side-frame').getBoundingClientRect().width > 0,
			expand: document.getElementById('side-expand').getBoundingClientRect().width > 0,
			current: document.querySelector('#side-list [aria-current="page"]')?.getAttribute('href') ?? '',
		})`)
		return s
	}
	if s := look(); s.Side != "" || s.Width != 276 || s.Layout != "SPLIT" || !s.List || s.Expand {
		t.Errorf("the list starts as %+v", s)
	}

	// The b key collapses the list, and the choice is kept.
	p.press("b")
	p.wait("the collapsed list", `() => document.documentElement.dataset.side === 'collapsed'`)
	if s := look(); s.Stored != "collapsed" || s.Width > 64 || s.Layout != "COMPACT" || s.List || !s.Expand {
		t.Errorf("after b: %+v", s)
	}
	p.open(baseURL + "/tools/qr-code/")
	if s := look(); s.Side != "collapsed" || s.Width > 64 || s.Layout != "COMPACT" {
		t.Errorf("after a reload the list is %+v", s)
	}
	// ... on the other pages too.
	p.open(baseURL + "/")
	if s := look(); s.Side != "collapsed" || s.Width > 64 {
		t.Errorf("on the home page the list is %+v", s)
	}
	p.click("#side-expand")
	if s := look(); s.Side != "" || s.Stored != "" || s.Width != 276 || s.Layout != "SPLIT" || !s.List {
		t.Errorf("after the expand button: %+v", s)
	}
	p.click("#side-collapse")
	if s := look(); s.Side != "collapsed" || s.Stored != "collapsed" {
		t.Errorf("after the collapse button: %+v", s)
	}
	p.press("b")
	if s := look(); s.Side != "" || s.Stored != "" || s.Width != 276 {
		t.Errorf("after b again: %+v", s)
	}

	// A field being typed in keeps the b.
	p.open(baseURL + "/tools/qr-code/")
	p.click("#side-filter")
	p.press("b")
	if s := look(); s.Side != "" {
		t.Errorf("typing b in the filter collapsed the list: %+v", s)
	}
	if got := p.value("#side-filter"); got != "b" {
		t.Errorf("the filter holds %q, want b", got)
	}
	if s := look(); s.Current != "/tools/qr-code/" {
		t.Errorf("the marked row is %q", s.Current)
	}
}

// On a phone the list is a drawer that slides over the page. Nothing may
// make the page wider than the screen, drawer open or shut.
func TestSidebarDrawerOnSmallScreens(t *testing.T) {
	p := newPage(t)
	p.viewport(320, 640, true)
	p.open(baseURL + "/tools/audio-converter/")
	type drawer struct {
		Visibility string  `json:"visibility"`
		Left       float64 `json:"left"`
		Width      float64 `json:"width"`
		Expanded   string  `json:"expanded"`
		Toggle     string  `json:"toggle"`
		Scrim      bool    `json:"scrim"`
		Theme      bool    `json:"theme"`
	}
	look := func() drawer {
		var d drawer
		p.run(&d, `() => {
			const side = document.getElementById('sidebar');
			const box = side.getBoundingClientRect();
			const theme = document.getElementById('theme-toggle').getBoundingClientRect();
			return {
				visibility: getComputedStyle(side).visibility, left: box.left, width: box.width,
				expanded: document.getElementById('nav-toggle').getAttribute('aria-expanded'),
				toggle: document.getElementById('nav-toggle').textContent,
				scrim: !document.getElementById('scrim').hidden,
				theme: theme.right <= document.documentElement.clientWidth && theme.width >= 36,
			};
		}`)
		return d
	}
	if d := look(); d.Visibility != "hidden" || d.Expanded != "false" || d.Toggle != "☰ Tools" || d.Scrim || !d.Theme {
		t.Errorf("the closed drawer: %+v", d)
	}
	if wide := overflow(p); wide != "" {
		t.Errorf("closed drawer at 320 pixels: %s", wide)
	}
	// It slides in: wait until it has arrived before anything is clicked on it.
	openDrawer := func() {
		t.Helper()
		p.click("#nav-toggle")
		p.wait("the drawer to open", `() => getComputedStyle(document.getElementById('sidebar')).visibility === 'visible' && document.getElementById('sidebar').getBoundingClientRect().left === 0`)
	}
	openDrawer()
	if d := look(); d.Expanded != "true" || d.Width > 320*0.88+1 || !d.Scrim {
		t.Errorf("the open drawer: %+v", d)
	}
	// The open drawer is modal: the page and the statusline behind it are out of reach.
	inert := func() []bool {
		var got []bool
		p.run(&got, `() => [document.querySelector('.shell-main').inert, document.getElementById('statusline').inert]`)
		return got
	}
	if got := inert(); !slices.Equal(got, []bool{true, true}) {
		t.Errorf("behind the open drawer, inert is %v", got)
	}
	if wide := overflow(p); wide != "" {
		t.Errorf("open drawer at 320 pixels: %s", wide)
	}
	if got := visibleRows(p); len(got) != len(tools.All) {
		t.Errorf("the drawer lists %d tools", len(got))
	}
	p.press("Escape")
	p.wait("the drawer to close", `() => getComputedStyle(document.getElementById('sidebar')).visibility === 'hidden'`)
	openDrawer()
	// The scrim is what the drawer leaves uncovered: tap its right edge.
	for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := map[string]any{"type": kind, "x": 312, "y": 300}
		if kind != "mouseMoved" {
			params["button"], params["clickCount"] = "left", 1
		}
		p.cmd("Input.dispatchMouseEvent", params)
	}
	p.wait("the scrim to close it", `() => getComputedStyle(document.getElementById('sidebar')).visibility === 'hidden'`)
	// Closing with the scrim gives the focus back to the button that opened the drawer.
	var focused string
	p.run(&focused, `() => document.activeElement?.id ?? ''`)
	if focused != "nav-toggle" {
		t.Errorf("after the scrim closed the drawer the focus is on %q", focused)
	}
	if got := inert(); !slices.Equal(got, []bool{false, false}) {
		t.Errorf("after the drawer closed, inert is %v", got)
	}
	openDrawer()
	p.click(`.side-row[href="/tools/qr-code/"]`)
	p.wait("the tool chosen in the drawer", `() => location.pathname === '/tools/qr-code/' && document.readyState === 'complete' && Boolean(window.libreutils)`)
	if d := look(); d.Visibility != "hidden" || d.Expanded != "false" {
		t.Errorf("the drawer after choosing a tool: %+v", d)
	}
}

// dropFile drops a file made in the page on a part of it, the way a person
// drops one from the desktop.
func dropFile(p *page, selector, name string, data []byte) {
	p.t.Helper()
	dropFiles(p, selector, map[string][]byte{name: data})
}

// dropFiles drops several files at once. The files go in the order of their names.
func dropFiles(p *page, selector string, files map[string][]byte) {
	p.t.Helper()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	encoded := make([]string, len(names))
	for i, name := range names {
		encoded[i] = base64.StdEncoding.EncodeToString(files[name])
	}
	p.run(nil, `(selector, names, encoded) => {
		const transfer = new DataTransfer();
		names.forEach((name, i) => {
			const bytes = Uint8Array.from(atob(encoded[i]), (c) => c.charCodeAt(0));
			transfer.items.add(new File([bytes], name));
		});
		const target = document.querySelector(selector);
		for (const type of ['dragenter', 'dragover', 'drop']) {
			target.dispatchEvent(new DragEvent(type, { dataTransfer: transfer, bubbles: true, cancelable: true }));
		}
	}`, selector, names, encoded)
}

// What the page hands over must leave nothing behind.
func handoffGone(p *page) bool {
	var gone bool
	p.run(&gone, `async () => {
		const databases = await indexedDB.databases();
		return !databases.some((db) => db.name === 'lu-drop-handoff') && sessionStorage.getItem('lu-handoff') === null;
	}`)
	return gone
}

func TestDropBarRoutesFilesToTheRightTool(t *testing.T) {
	p := newPage(t)
	p.viewport(1440, 900, false)
	wav := sineWAV(t, 8000, 0.3, 16, []float64{440}, []float64{0.5})

	// A file of a kind the tool list knows opens its tool and arrives in it.
	p.open(baseURL + "/")
	dropFile(p, "#dropbar", "podcast.wav", wav)
	p.wait("the audio converter with the file", `() => location.pathname === '/tools/audio-converter/'
		&& !document.getElementById('ac-source')?.hidden && document.getElementById('ac-source-name')?.textContent === 'podcast.wav'
		&& !document.getElementById('ac-convert').disabled`)
	if !handoffGone(p) {
		t.Error("the handoff left its database or its flag behind")
	}
	// Coming to the page again does not bring the file back.
	p.open(baseURL + "/tools/audio-converter/")
	if p.visible("#ac-source") {
		t.Error("the file came back on a second visit")
	}

	// The same file on a tool that is already open goes straight in, from
	// anywhere on the page.
	dropFile(p, "#main", "again.wav", wav)
	p.wait("the file in the open tool", `() => document.getElementById('ac-source-name')?.textContent === 'again.wav'`)

	// A file with no name to go by is recognised by its first bytes.
	p.open(baseURL + "/")
	dropFile(p, "body", "no-extension", []byte(`{"drop": true}`))
	p.wait("the JSON formatter with the file", `() => location.pathname === '/tools/json-formatter/' && document.getElementById('jf-input')?.value === '{"drop": true}'`)
	dropFile(p, "body", "riff", wav)
	p.wait("the audio converter by magic bytes", `() => location.pathname === '/tools/audio-converter/' && document.getElementById('ac-source-name')?.textContent === 'riff'`)

	// The extensions of the tool list.
	for extension, slug := range map[string]string{
		"pdf": "pdf-tools", "docx": "document-converter", "xlsx": "spreadsheet-converter", "png": "image-compressor", "svg": "svg-optimizer",
		"zip": "archive-manager", "yaml": "config-converter", "pem": "cert-decoder", "mp4": "video-converter", "jsonl": "json-formatter",
	} {
		// Only the route is asked for: the page is opened from a blank one, and
		// the file is never read by the tool, so an empty file will do.
		p.goTo("about:blank")
		p.open(baseURL + "/about/")
		dropFile(p, "#dropbar", "some."+extension, []byte("x"))
		p.wait("the route of ."+extension, `(path) => location.pathname === path && document.readyState === 'complete'`, "/tools/"+slug+"/")
		p.settle()
		p.takeProblems()
	}

	// A file no tool knows gets an answer, and stays where it is.
	p.open(baseURL + "/")
	dropFile(p, "#dropbar", "archive.foo", []byte("nothing known"))
	p.wait("the refusal", `() => document.getElementById('dropbar-status').textContent.includes('No tool knows archive.foo')`)
	if path := pathOf(p); path != "/" {
		t.Errorf("the page moved to %s", path)
	}

	// Browse opens the file chooser of the bar.
	p.choose("#dropbar-browse", tempFile(t, "browsed.json", []byte(`{"browsed": 1}`)))
	p.wait("the JSON formatter with the browsed file", `() => location.pathname === '/tools/json-formatter/' && document.getElementById('jf-input')?.value === '{"browsed": 1}'`)
}

func pathOf(p *page) string {
	var path string
	p.run(&path, `() => location.pathname`)
	return path
}

// The two themes are Tokyo Night and Tokyo Night Day.
func TestTokyoNightPalettes(t *testing.T) {
	p := newPage(t)
	p.viewport(1440, 900, false)
	want := map[string]map[string]string{
		"dark": {
			"--lu-canvas": "#1a1b26", "--lu-bg-card": "#16161e", "--lu-bg-hover": "#24283b", "--lu-border": "#3b4261", "--lu-primary": "#7aa2f7",
			"--lu-ok-text": "#9ece6a", "--lu-warn-text": "#e0af68", "--lu-error-text": "#f7768e", "--lu-text": "#c0caf5", "--lu-dim": "#565f89",
		},
		"light": {
			"--lu-canvas": "#e1e2e7", "--lu-bg-card": "#d5d6db", "--lu-bg-hover": "#c4c8da", "--lu-border": "#a8aecb", "--lu-text": "#2b3048",
			"--lu-dim": "#6172b0",
		},
	}
	p.open(baseURL + "/")
	for _, theme := range []string{"dark", "light"} {
		p.run(nil, `(theme) => { localStorage.setItem('libreutils-theme', theme); document.documentElement.dataset.theme = theme; }`, theme)
		var got map[string]string
		p.run(&got, `(names) => Object.fromEntries(names.map((name) => [name, getComputedStyle(document.documentElement).getPropertyValue(name).trim()]))`, slices.Collect(func(yield func(string) bool) {
			for name := range want[theme] {
				if !yield(name) {
					return
				}
			}
		}))
		for name, value := range want[theme] {
			if got[name] != value {
				t.Errorf("%s theme: %s is %q, want %q", theme, name, got[name], value)
			}
		}
		// The colours reach the page: the canvas, the list and the marked row.
		var paint struct {
			Canvas string `json:"canvas"`
			Header string `json:"header"`
		}
		p.run(&paint, `() => ({ canvas: getComputedStyle(document.documentElement).backgroundColor, header: getComputedStyle(document.querySelector('.site-header')).backgroundColor })`)
		wantCanvas, wantHeader := "rgb(26, 27, 38)", "rgb(22, 22, 30)"
		if theme == "light" {
			wantCanvas, wantHeader = "rgb(225, 226, 231)", "rgb(213, 214, 219)"
		}
		if paint.Canvas != wantCanvas || paint.Header != wantHeader {
			t.Errorf("%s theme paints %+v, want %s and %s", theme, paint, wantCanvas, wantHeader)
		}
	}
}

// The last segment of the statusline says only what is true: LOCAL until a
// WebMCP host has taken the tools of the page, MCP:OK once it has.
func TestStatuslineRuntimeBadge(t *testing.T) {
	badge := func(p *page) (text string, on bool) {
		p.t.Helper()
		var got struct {
			Text string `json:"text"`
			On   bool   `json:"on"`
		}
		p.run(&got, `() => {
			const node = document.getElementById('sl-runtime');
			return { text: node.textContent, on: node.dataset.mcp === 'on' };
		}`)
		return got.Text, got.On
	}
	pages := []string{"/", "/tools/audio-converter/", "/tools/json-formatter/", "/about/"}

	// No host: the claim is never made, on any page, and the 404 page either.
	p := newPage(t)
	p.viewport(1440, 900, false)
	p.tolerate("404 for " + baseURL + "/tools/no-such-tool/")
	p.tolerate("status of 404")
	for _, path := range append(slices.Clone(pages), "/tools/no-such-tool/") {
		p.open(baseURL + path)
		if text, on := badge(p); text != "LOCAL" || on {
			t.Errorf("%s without a WebMCP host: badge %q, on %v", path, text, on)
		}
	}

	// A host that takes the tools turns it on, in both dialects of the API.
	for name, mock := range map[string]string{"modelContext": mockModelContext, "toolManager": mockToolManager} {
		q := newPage(t)
		q.viewport(1440, 900, false)
		q.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": mock})
		for _, path := range pages {
			q.open(baseURL + path)
			q.wait(name+" badge on "+path, `() => document.getElementById('sl-runtime').textContent === 'MCP:OK'`)
			if text, on := badge(q); text != "MCP:OK" || !on {
				t.Errorf("%s with %s: badge %q, on %v", path, name, text, on)
			}
		}
	}

	// A host that refuses every tool has not taken any: still LOCAL.
	q := newPage(t)
	q.viewport(1440, 900, false)
	q.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `document.modelContext = { registerTool() { throw new Error('refused'); } };`})
	q.open(baseURL + "/tools/audio-converter/")
	q.settle()
	if text, on := badge(q); text != "LOCAL" || on {
		t.Errorf("with a host that refuses the tools: badge %q, on %v", text, on)
	}
}

// At the width of a phone the powerline keeps what matters and nothing is
// squeezed or cut: the middle label is gone, the right end stays at the right.
func TestStatuslineOnSmallScreens(t *testing.T) {
	p := newPage(t)
	type line struct {
		Mid       string   `json:"mid"`
		MidPad    float64  `json:"midPad"`
		Clipped   []string `json:"clipped"`
		Scroll    int      `json:"scroll"`
		Client    int      `json:"client"`
		LastRight float64  `json:"lastRight"`
		Width     float64  `json:"width"`
		LastText  string   `json:"lastText"`
		Gap       float64  `json:"gap"`
	}
	look := func() line {
		var l line
		p.run(&l, `() => {
			const bar = document.getElementById('statusline');
			const mid = bar.querySelector('.sl-mid');
			const shown = Array.from(bar.querySelectorAll('.sg')).filter((node) => getComputedStyle(node).display !== 'none');
			const last = shown[shown.length - 1];
			const before = shown[shown.length - 2];
			return {
				mid: getComputedStyle(mid).display,
				midPad: parseFloat(getComputedStyle(mid).paddingLeft),
				clipped: shown.filter((node) => {
					// The chevrons overflow on purpose; the text must fit inside its own segment.
					const range = document.createRange();
					range.selectNodeContents(node);
					return range.getBoundingClientRect().right > node.getBoundingClientRect().right + 0.5;
				}).map((node) => node.textContent),
				scroll: bar.scrollWidth, client: bar.clientWidth,
				lastRight: last.getBoundingClientRect().right, width: bar.getBoundingClientRect().width,
				lastText: last.textContent,
				gap: last.getBoundingClientRect().left - before.getBoundingClientRect().right,
			};
		}`)
		return l
	}
	for _, width := range []int{320, 375} {
		p.viewport(width, 667, true)
		for _, path := range []string{"/tools/audio-converter/", "/tools/spreadsheet-converter/"} {
			p.open(baseURL + path)
			l := look()
			if l.Mid != "none" {
				t.Errorf("%d px %s: the middle label is %q, not hidden", width, path, l.Mid)
			}
			if len(l.Clipped) != 0 || l.Scroll > l.Client {
				t.Errorf("%d px %s: the statusline clips %v (scroll %d, client %d)", width, path, l.Clipped, l.Scroll, l.Client)
			}
			if l.LastText != "LOCAL" || l.LastRight != l.Width || l.Gap < 0 {
				t.Errorf("%d px %s: the last segment %q ends at %.1f of %.1f, %.1f after the one before", width, path, l.LastText, l.LastRight, l.Width, l.Gap)
			}
		}
	}
	// On a wide screen the label has room and keeps away from the chevrons.
	p.viewport(1440, 900, false)
	p.open(baseURL + "/tools/audio-converter/")
	if l := look(); l.Mid == "none" || l.MidPad < 12 {
		t.Errorf("1440 px: the middle label is %q with padding %.1f", l.Mid, l.MidPad)
	}
}

// Files dropped together stay together: all of them arrive in the tool that
// fits them, and files that fit different tools are not sorted out in silence.
func TestDropBarKeepsEveryFile(t *testing.T) {
	p := newPage(t)
	p.viewport(1440, 900, false)
	pdfA := pdftool.BuildSamplePDF([]pdftool.SamplePage{{Text: "First"}})
	pdfB := pdftool.BuildSamplePDF([]pdftool.SamplePage{{Text: "Second"}, {Text: "Third"}})

	var multiple bool
	p.open(baseURL + "/")
	p.run(&multiple, `() => document.getElementById('dropbar-input').multiple`)
	if !multiple {
		t.Error("the file chooser of the drop bar takes one file")
	}

	// Two PDFs dropped on the bar both reach the merge list.
	dropFiles(p, "#dropbar", map[string][]byte{"first.pdf": pdfA, "second.pdf": pdfB})
	p.wait("both PDFs in the merge list", `() => location.pathname === '/tools/pdf-tools/'
		&& document.querySelectorAll('#pdf-merge-list .pdf-file-row').length === 2`)
	var names []string
	p.run(&names, `() => Array.from(document.querySelectorAll('#pdf-merge-list .pdf-file-name')).map((n) => n.textContent)`)
	if !slices.Equal(names, []string{"first.pdf", "second.pdf"}) {
		t.Errorf("the merge list holds %q", names)
	}
	if !handoffGone(p) {
		t.Error("the handoff left its database or its flag behind")
	}

	// The same through the chooser of the bar.
	p.open(baseURL + "/")
	p.choose("#dropbar-browse", tempFile(t, "one.pdf", pdfA), tempFile(t, "two.pdf", pdfB))
	p.wait("both chosen PDFs in the merge list", `() => location.pathname === '/tools/pdf-tools/'
		&& document.querySelectorAll('#pdf-merge-list .pdf-file-row').length === 2`)

	// Files for different tools stay where they are, and the bar says why.
	wav := sineWAV(t, 8000, 0.2, 16, []float64{440}, []float64{0.5})
	p.open(baseURL + "/")
	dropFiles(p, "#dropbar", map[string][]byte{"doc.pdf": pdfA, "song.wav": wav})
	p.wait("the explanation", `() => document.getElementById('dropbar-status').textContent.includes('different tools')`)
	var said string
	p.run(&said, `() => document.getElementById('dropbar-status').textContent`)
	if !strings.Contains(said, "pdf-tools") || !strings.Contains(said, "audio-converter") || !strings.Contains(said, "one kind of file at a time") {
		t.Errorf("mixed files were answered with %q", said)
	}
	p.settle()
	if path := pathOf(p); path != "/" {
		t.Errorf("mixed files moved the page to %s", path)
	}
	if !handoffGone(p) {
		t.Error("mixed files left a handoff behind")
	}

	// A file nobody knows among files somebody does is not dropped quietly either.
	dropFiles(p, "#dropbar", map[string][]byte{"doc.pdf": pdfA, "thing.xyz": []byte("?")})
	p.wait("the explanation for the stranger", `() => document.getElementById('dropbar-status').textContent.includes('No tool knows thing.xyz')`)
	if path := pathOf(p); path != "/" {
		t.Errorf("a stranger among the files moved the page to %s", path)
	}
}

// When the browser will not keep the files for the next page, nothing is
// lost in silence: the page stays, says so, and links to the tool.
func TestDropBarSaysWhenTheHandoffFails(t *testing.T) {
	wav := sineWAV(t, 8000, 0.2, 16, []float64{440}, []float64{0.5})
	for name, stub := range map[string]string{
		"indexedDB refuses":      `() => { indexedDB.open = () => { throw new DOMException('blocked in private mode', 'SecurityError'); }; }`,
		"sessionStorage refuses": `() => { Storage.prototype.setItem = function () { throw new DOMException('full', 'QuotaExceededError'); }; }`,
	} {
		t.Run(name, func(t *testing.T) {
			p := newPage(t)
			p.viewport(1440, 900, false)
			p.open(baseURL + "/")
			p.run(nil, stub)
			dropFile(p, "#dropbar", "blocked.wav", wav)
			p.wait("the explanation", `() => document.querySelector('#dropbar-status a') !== null`)
			p.settle()
			var got struct {
				Path string `json:"path"`
				Text string `json:"text"`
				Href string `json:"href"`
				Link string `json:"link"`
			}
			p.run(&got, `() => {
				const status = document.getElementById('dropbar-status');
				const link = status.querySelector('a');
				return { path: location.pathname, text: status.textContent, href: link.getAttribute('href'), link: link.textContent };
			}`)
			if got.Path != "/" {
				t.Errorf("the page moved to %s although the file was not handed over", got.Path)
			}
			if got.Href != "/tools/audio-converter/" || got.Link != "audio-converter" || !strings.Contains(got.Text, "drop it there") {
				t.Errorf("the explanation is %+v", got)
			}
			// Nothing of the attempt is left behind.
			var flag *string
			p.run(&flag, `() => sessionStorage.getItem('lu-handoff')`)
			if flag != nil {
				t.Errorf("the flag %q was left in the session", *flag)
			}
			p.wait("the half written handoff to be removed", `async () => !(await indexedDB.databases()).some((db) => db.name === 'lu-drop-handoff')`)
			// The link works: the tool opens, and it is empty, as it says.
			p.click("#dropbar-status a")
			p.wait("the tool from the link", `() => location.pathname === '/tools/audio-converter/' && document.readyState === 'complete'`)
			if p.visible("#ac-source") {
				t.Error("the tool opened with a file nobody handed over")
			}
		})
	}
}

// A name that cannot be broken must not widen the page.
func TestDropBarLongFileNames(t *testing.T) {
	p := newPage(t)
	name := "日本語_🚀_" + strings.Repeat("a", 200) + ".xyz"
	for _, width := range []int{320, 1440} {
		p.viewport(width, 900, width < 500)
		p.open(baseURL + "/")
		dropFile(p, "#dropbar", name, []byte("?"))
		p.wait("the refusal", `(name) => document.getElementById('dropbar-status').textContent.includes(name)`, name)
		var got struct {
			Scroll int `json:"scroll"`
			Client int `json:"client"`
		}
		p.run(&got, `() => ({ scroll: document.documentElement.scrollWidth, client: document.documentElement.clientWidth })`)
		if got.Scroll > got.Client {
			t.Errorf("%d px: the page is %d wide in a window of %d", width, got.Scroll, got.Client)
		}
		if wide := overflow(p); wide != "" {
			t.Errorf("%d px: %s", width, wide)
		}
	}
}
