//go:build e2e

package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/tools"
)

// key sends one key press with modifiers (1 Alt, 2 Control, 4 Meta, 8 Shift).
func (p *page) key(modifiers int, key, code string, virtual int) {
	p.t.Helper()
	event := map[string]any{"type": "keyDown", "modifiers": modifiers, "key": key, "code": code, "windowsVirtualKeyCode": virtual}
	p.cmd("Input.dispatchKeyEvent", event)
	event["type"] = "keyUp"
	p.cmd("Input.dispatchKeyEvent", event)
}

// chordK presses Ctrl+K, or Command+K when meta is set.
func (p *page) chordK(meta bool) {
	p.t.Helper()
	modifiers := 2
	if meta {
		modifiers = 4
	}
	p.key(modifiers, "k", "KeyK", 75)
}

type paletteOption struct {
	Name     string `json:"name"`
	Recent   bool   `json:"recent"`
	Selected bool   `json:"selected"`
}

// paletteOptions lists what the open palette shows, once its list has been drawn.
func (p *page) paletteOptions() []paletteOption {
	p.t.Helper()
	var options []paletteOption
	p.run(&options, `() => Array.from(document.querySelectorAll('#palette-list > li'), (li) => ({
		name: li.querySelector('.palette-item-name').textContent,
		recent: Boolean(li.querySelector('.palette-item-tag')),
		selected: li.getAttribute('aria-selected') === 'true',
	}))`)
	return options
}

func (p *page) paletteOpen() bool {
	p.t.Helper()
	var open bool
	p.run(&open, `() => Boolean(document.querySelector('#palette')?.open)`)
	return open
}

// openPalette presses Ctrl+K and waits until the palette shows its list.
func (p *page) openPalette() {
	p.t.Helper()
	p.chordK(false)
	p.wait("the palette", `() => Boolean(document.querySelector('#palette[open]')) && document.querySelectorAll('#palette-list > li').length > 0`)
}

// arrived waits for the page at a path to start, after a navigation the page itself made.
func (p *page) arrived(path string) {
	p.t.Helper()
	p.wait("the page "+path, `async (path) => {
		if (location.pathname !== path || document.readyState !== 'complete' || !window.libreutils) return false;
		await window.libreutils.ready;
		return true;
	}`, path)
}

func nameOf(t *testing.T, slug string) string {
	t.Helper()
	for _, tool := range tools.All {
		if tool.Slug == slug {
			return tool.Name
		}
	}
	t.Fatalf("no tool has the slug %q", slug)
	return ""
}

func TestCommandPalette(t *testing.T) {
	p := newPage(t)

	// From the home page: the palette is not built until it is needed.
	p.open(baseURL + "/")
	var built bool
	p.run(&built, `() => document.querySelector('#palette') !== null`)
	if built {
		t.Error("the palette exists before anyone asked for it")
	}
	if got := p.text("#palette-open"); !strings.Contains(got, "Search") || !strings.Contains(got, "K") {
		t.Errorf("the header button says %q", got)
	}
	p.openPalette()
	options := p.paletteOptions()
	if len(options) != len(tools.All) {
		t.Fatalf("an empty palette lists %d tools, the catalog has %d", len(options), len(tools.All))
	}
	for i, tool := range tools.All {
		if options[i].Name != tool.Name || options[i].Recent {
			t.Errorf("option %d is %+v, want %s and no recent mark", i, options[i], tool.Name)
		}
	}
	var focused string
	p.run(&focused, `() => document.activeElement?.className ?? ''`)
	if focused != "palette-input" {
		t.Errorf("the focus is on %q, want the search field", focused)
	}

	// Typing narrows the list, best match first; the first match is selected.
	p.fill(".palette-input", "jwt")
	p.wait("the list to narrow", `() => document.querySelectorAll('#palette-list > li').length < 5`)
	options = p.paletteOptions()
	if len(options) == 0 || options[0].Name != nameOf(t, "jwt-inspector") || !options[0].Selected {
		t.Fatalf("searching for jwt shows %+v", options)
	}
	// Other keywords and the category also find tools.
	p.fill(".palette-input", "sha256")
	p.wait("a match for sha256", `() => document.querySelector('#palette-list > li .palette-item-name')?.textContent === 'Checksum Generator'`)
	p.fill(".palette-input", "encryption")
	p.wait("a match for the category", `() => Array.from(document.querySelectorAll('#palette-list .palette-item-name')).some((n) => n.textContent.startsWith('Encryption'))`)

	// The arrow keys move the selection and wrap around; Enter opens it.
	p.fill(".palette-input", "")
	p.wait("the whole list", fmt.Sprintf(`() => document.querySelectorAll('#palette-list > li').length === %d`, len(tools.All)))
	selected := func() int {
		t.Helper()
		for i, option := range p.paletteOptions() {
			if option.Selected {
				return i
			}
		}
		return -1
	}
	if got := selected(); got != 0 {
		t.Errorf("the selection starts at %d", got)
	}
	p.key(0, "ArrowDown", "ArrowDown", 40)
	p.key(0, "ArrowDown", "ArrowDown", 40)
	if got := selected(); got != 2 {
		t.Errorf("after two ArrowDown the selection is at %d", got)
	}
	p.key(0, "ArrowUp", "ArrowUp", 38)
	if got := selected(); got != 1 {
		t.Errorf("after ArrowUp the selection is at %d", got)
	}
	p.key(0, "ArrowUp", "ArrowUp", 38)
	p.key(0, "ArrowUp", "ArrowUp", 38)
	if got := selected(); got != len(tools.All)-1 {
		t.Errorf("ArrowUp from the top lands on %d, want the last tool", got)
	}
	p.key(0, "ArrowDown", "ArrowDown", 40)
	if got := selected(); got != 0 {
		t.Errorf("ArrowDown from the bottom lands on %d, want the first tool", got)
	}
	var active string
	p.run(&active, `() => document.getElementById('palette-option-0').getAttribute('aria-selected') + ' ' + (document.querySelector('.palette-input').getAttribute('aria-activedescendant') ?? '')`)
	if active != "true palette-option-0" {
		t.Errorf("the screen reader is told %q", active)
	}
	p.fill(".palette-input", "text enc")
	p.wait("Text Encoder", `() => document.querySelector('#palette-list > li .palette-item-name')?.textContent.startsWith('Text')`)
	p.press("Enter")
	p.arrived("/tools/text-encoder/")

	// The chord works while typing in a field, and plain keys are left alone.
	p.click("textarea")
	p.run(nil, `() => document.querySelector('textarea').focus()`)
	p.cmd("Input.insertText", map[string]any{"text": "kK and k"})
	if p.paletteOpen() {
		t.Fatal("typing the letter k opened the palette")
	}
	var typed string
	p.run(&typed, `() => document.querySelector('textarea').value`)
	if typed != "kK and k" {
		t.Errorf("the field holds %q", typed)
	}
	p.openPalette()
	if !p.paletteOpen() {
		t.Fatal("Ctrl+K does not open the palette from a text area")
	}
	p.run(&typed, `() => document.querySelector('textarea').value`)
	if typed != "kK and k" {
		t.Errorf("the chord changed the field to %q", typed)
	}

	// Escape closes, and gives the focus back to where it was.
	p.press("Escape")
	if p.paletteOpen() {
		t.Error("Escape left the palette open")
	}
	var back string
	p.run(&back, `() => document.activeElement?.tagName ?? ''`)
	if back != "TEXTAREA" {
		t.Errorf("after closing, the focus is on %q", back)
	}

	// The Command key does the same, and the button in the header too.
	p.chordK(true)
	p.wait("the palette with the Command key", `() => Boolean(document.querySelector('#palette[open]'))`)
	p.press("Escape")
	p.click("#palette-open")
	p.wait("the palette from the button", `() => Boolean(document.querySelector('#palette[open]'))`)

	// A search without results says so, and Enter does nothing.
	p.fill(".palette-input", "zzzzqqqq")
	p.wait("the empty state", `() => !document.querySelector('.palette-empty').hidden`)
	if got := p.text(".palette-empty"); got != "No matching tools" {
		t.Errorf("the empty state says %q", got)
	}
	if p.visible("#palette-list") || len(p.paletteOptions()) != 0 {
		t.Error("the list is still shown without a match")
	}
	p.press("Enter")
	var where string
	p.run(&where, `() => location.pathname`)
	if where != "/tools/text-encoder/" || !p.paletteOpen() {
		t.Errorf("Enter without a match left the page at %q, palette open: %v", where, p.paletteOpen())
	}
	// Typing again brings the list back.
	p.fill(".palette-input", "regex")
	p.wait("the list again", `() => document.querySelectorAll('#palette-list > li').length > 0 && document.querySelector('.palette-empty').hidden`)

	// A click outside the palette, on the backdrop, closes it.
	p.cmd("Input.dispatchMouseEvent", map[string]any{"type": "mousePressed", "x": 4, "y": 400, "button": "left", "clickCount": 1})
	p.cmd("Input.dispatchMouseEvent", map[string]any{"type": "mouseReleased", "x": 4, "y": 400, "button": "left", "clickCount": 1})
	p.wait("the backdrop click to close", `() => !document.querySelector('#palette').open`)

	// Clicking a result opens the tool.
	p.openPalette()
	p.fill(".palette-input", "uuid")
	p.wait("uuid", `() => document.querySelector('#palette-list > li .palette-item-name')?.textContent.startsWith('UUID')`)
	p.click("#palette-list > li")
	p.arrived("/tools/uuid-ulid/")

	// Every other kind of page opens it too.
	for _, path := range []string{"/about/", "/legal/", "/missing-page/"} {
		if path == "/missing-page/" {
			p.tolerate("404 for " + baseURL + path)
			p.tolerate("status of 404")
		}
		p.open(baseURL + path)
		p.openPalette()
		p.press("Escape")
		if p.paletteOpen() {
			t.Errorf("%s: Escape left the palette open", path)
		}
	}
}

func TestRecentlyUsed(t *testing.T) {
	p := newPage(t)
	stored := func() []string {
		t.Helper()
		var raw string
		p.run(&raw, `() => localStorage.getItem('libreutils-recent') ?? ''`)
		if raw == "" {
			return nil
		}
		var slugs []string
		p.run(&slugs, `() => JSON.parse(localStorage.getItem('libreutils-recent'))`)
		return slugs
	}
	chips := func() []string {
		t.Helper()
		var hrefs []string
		p.run(&hrefs, `() => Array.from(document.querySelectorAll('#recent-list a'), (a) => a.getAttribute('href'))`)
		return hrefs
	}
	path := func(slug string) string { return "/tools/" + slug + "/" }

	// A first visit shows the plain home page.
	p.open(baseURL + "/")
	if p.visible("#recent") || len(chips()) != 0 || stored() != nil {
		t.Errorf("a fresh visit shows the recent strip: visible %v, chips %v, stored %v", p.visible("#recent"), chips(), stored())
	}
	// The home page and the other pages are not tools.
	p.open(baseURL + "/about/")
	if got := stored(); got != nil {
		t.Errorf("the about page was remembered: %v", got)
	}

	// Tools are remembered newest first, each once.
	visit := []string{"text-encoder", "uuid-ulid", "regex-tester", "text-encoder"}
	for _, slug := range visit {
		p.open(baseURL + path(slug))
	}
	if got, want := stored(), []string{"text-encoder", "regex-tester", "uuid-ulid"}; !slices.Equal(got, want) {
		t.Errorf("after the visits, %v is stored, want %v", got, want)
	}
	p.open(baseURL + "/")
	if got, want := chips(), []string{path("text-encoder"), path("regex-tester"), path("uuid-ulid")}; !slices.Equal(got, want) {
		t.Errorf("the strip links to %v, want %v", got, want)
	}
	if !p.visible("#recent") {
		t.Fatal("the strip is hidden although tools were used")
	}
	if got := p.text("#recent-title"); got != "Recently used" {
		t.Errorf("the strip is headed %q", got)
	}
	var position string
	p.run(&position, `() => {
		const strip = document.getElementById('recent').getBoundingClientRect();
		const catalog = document.getElementById('tool-search').getBoundingClientRect();
		return strip.bottom <= catalog.top ? 'above' : 'below';
	}`)
	if position != "above" {
		t.Errorf("the strip is %s the catalog", position)
	}
	// The chip leads to the tool and carries its name.
	if got := p.text(`#recent-list a[href="/tools/text-encoder/"]`); got != nameOf(t, "text-encoder") {
		t.Errorf("the chip says %q", got)
	}

	// With nothing typed, the palette puts them first, marked as recent.
	p.openPalette()
	options := p.paletteOptions()
	if len(options) != len(tools.All) {
		t.Fatalf("the palette lists %d tools", len(options))
	}
	for i, slug := range []string{"text-encoder", "regex-tester", "uuid-ulid"} {
		if name := nameOf(t, slug); options[i].Name != name || !options[i].Recent {
			t.Errorf("palette option %d is %+v, want %s marked recent", i, options[i], name)
		}
	}
	for _, option := range options[3:] {
		if option.Recent {
			t.Errorf("%s is marked recent", option.Name)
		}
	}
	// A typed query ranks by match, not by use.
	p.fill(".palette-input", "regex")
	p.wait("the query", `() => document.querySelector('#palette-list > li .palette-item-name')?.textContent.startsWith('Regex')`)
	for _, option := range p.paletteOptions() {
		if option.Recent {
			t.Errorf("a search result %s carries the recent mark", option.Name)
		}
	}
	p.press("Escape")

	// Only the last six are kept.
	for _, tool := range tools.All {
		p.open(baseURL + tool.Path())
	}
	var want []string
	for i := len(tools.All) - 1; i >= len(tools.All)-6; i-- {
		want = append(want, tools.All[i].Slug)
	}
	if got := stored(); !slices.Equal(got, want) {
		t.Errorf("after visiting every tool, %v is stored, want the last six %v", got, want)
	}
	p.open(baseURL + "/")
	if got := len(chips()); got != 6 {
		t.Errorf("the strip shows %d tools, want 6", got)
	}

	// Unknown, duplicated and malformed entries are ignored, and pruned.
	p.run(nil, `() => localStorage.setItem('libreutils-recent', JSON.stringify(['no-such-tool', 'uuid-ulid', 7, '<b>x</b>', ['text-encoder'], 'uuid-ulid', null]))`)
	p.open(baseURL + "/")
	if got := chips(); !slices.Equal(got, []string{path("uuid-ulid")}) {
		t.Errorf("a damaged list shows %v", got)
	}
	if got := stored(); !slices.Equal(got, []string{"uuid-ulid"}) {
		t.Errorf("the damaged list was left as %v", got)
	}
	p.run(nil, `() => localStorage.setItem('libreutils-recent', '{not json')`)
	p.open(baseURL + "/")
	if p.visible("#recent") {
		t.Error("a list that is not JSON shows the strip")
	}

	// Clear wipes the list and hides the strip at once.
	p.open(baseURL + path("json-formatter"))
	p.open(baseURL + path("url-parser"))
	p.open(baseURL + "/")
	if !p.visible("#recent") || len(chips()) != 2 {
		t.Fatalf("expected two recent tools, got %v", chips())
	}
	p.click("#recent-clear")
	if p.visible("#recent") || len(chips()) != 0 {
		t.Errorf("after Clear the strip is visible: %v, chips %v", p.visible("#recent"), chips())
	}
	if got := stored(); got != nil {
		t.Errorf("after Clear %v is still stored", got)
	}
	p.open(baseURL + "/")
	if p.visible("#recent") {
		t.Error("the strip came back after a reload")
	}
	p.openPalette()
	for _, option := range p.paletteOptions() {
		if option.Recent {
			t.Errorf("%s is marked recent after Clear", option.Name)
		}
	}

	// A page restored from the back/forward cache is shown again without
	// running its scripts, so it must refresh the strip on its own pageshow,
	// not only after Clear has been clicked.
	p.open(baseURL + path("json-formatter"))
	p.open(baseURL + "/")
	if !p.visible("#recent") || len(chips()) != 1 {
		t.Fatalf("expected one recent tool before the cache restore, got %v", chips())
	}
	p.run(nil, `() => localStorage.setItem('libreutils-recent', JSON.stringify(['uuid-ulid', 'url-parser']))`)
	p.run(nil, `() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: false }))`)
	if len(chips()) != 1 {
		t.Errorf("a pageshow that is not from the cache changed the strip to %v", chips())
	}
	p.run(nil, `() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true }))`)
	if got, want := chips(), []string{path("uuid-ulid"), path("url-parser")}; !slices.Equal(got, want) {
		t.Errorf("after a restore from the cache the strip links to %v, want %v", got, want)
	}
	// Clear still empties the list and hands the focus to the search box.
	p.click("#recent-clear")
	if p.visible("#recent") || len(chips()) != 0 {
		t.Errorf("after Clear the strip is visible: %v, chips %v", p.visible("#recent"), chips())
	}
	var focused string
	p.run(&focused, `() => document.activeElement && document.activeElement.id`)
	if focused != "tool-search" {
		t.Errorf("after Clear the focus is on %q, want the search box", focused)
	}
}
