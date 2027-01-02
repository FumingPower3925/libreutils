package site

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

func TestPermissionsPolicyNamesOnlyKnownFeatures(t *testing.T) {
	// browsing-topics is not a feature every browser knows, and Chrome
	// reports the unknown token in the console of every page.
	if strings.Contains(PermissionsPolicy, "browsing-topics") {
		t.Errorf("the permissions policy still names browsing-topics: %s", PermissionsPolicy)
	}
	for _, feature := range []string{"camera", "geolocation", "microphone"} {
		if !strings.Contains(PermissionsPolicy, feature+"=()") {
			t.Errorf("the permissions policy no longer switches off %s", feature)
		}
	}
}

func TestToolsIndexListsTheCatalog(t *testing.T) {
	site := built(t)
	all := pages(site)

	var address string
	for name := range site {
		if strings.HasPrefix(name, "assets/tools-index.") && strings.HasSuffix(name, ".json") {
			address = "/" + name
		}
	}
	if address == "" {
		t.Fatal("the site has no tools-index.json")
	}
	var index []indexEntry
	if err := json.Unmarshal(site[strings.TrimPrefix(address, "/")], &index); err != nil {
		t.Fatal(err)
	}
	if len(index) != len(tools.All) {
		t.Fatalf("the index lists %d tools, the catalog has %d", len(index), len(tools.All))
	}
	for i, tool := range tools.All {
		want := indexEntry{Slug: tool.Slug, Name: tool.Name, Description: tool.Description, Category: tool.Category.Label(), Keywords: tool.Keywords, Path: tool.Path()}
		if got := index[i]; got.Slug != want.Slug || got.Name != want.Name || got.Description != want.Description ||
			got.Category != want.Category || got.Path != want.Path || !slices.Equal(got.Keywords, want.Keywords) {
			t.Errorf("index entry %d is %+v, want %+v", i, got, want)
		}
	}

	// Every page can open the palette, and knows where its script and list are.
	for where, html := range all {
		assets := assetsOf(t, html)
		if assets.Index != address || !strings.HasPrefix(assets.Palette, "/assets/palette.") || len(site[strings.TrimPrefix(assets.Palette, "/")]) == 0 {
			t.Errorf("%s: palette %q and index %q", where, assets.Palette, assets.Index)
		}
		for _, want := range []string{`id="palette-open"`, `aria-keyshortcuts="/ Control+K Meta+K"`} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: the header lacks %s", where, want)
			}
		}
		if strings.Contains(html, `<link rel="modulepreload" href="`+assets.Palette+`">`) {
			t.Errorf("%s: the palette script must be fetched on first use, not preloaded", where)
		}
	}

	// A page remembers itself as a recently used tool only if it is a tool.
	for _, tool := range tools.All {
		if got := assetsOf(t, all[tool.Path()]).Tool; got != tool.Slug {
			t.Errorf("%s: the page records %q as recently used", tool.Slug, got)
		}
	}
	for _, where := range []string{"/", "/about/", "/legal/", "/404.html"} {
		if got := assetsOf(t, all[where]).Tool; got != "" {
			t.Errorf("%s records %q as a recently used tool", where, got)
		}
	}
}

func TestHomeRecentStripStartsHidden(t *testing.T) {
	home := pages(built(t))["/"]
	for _, want := range []string{`<section id="recent" class="recent" hidden`, `id="recent-list"`, `id="recent-clear"`, ">Recently used<"} {
		if !strings.Contains(home, want) {
			t.Errorf("the home page lacks %s", want)
		}
	}
	// The strip comes before the catalog, and every card names its slug.
	if strings.Index(home, `id="recent"`) > strings.Index(home, `id="tools-grid"`) {
		t.Error("the recently used strip must sit above the catalog")
	}
	for _, tool := range tools.All {
		if !strings.Contains(home, `data-slug="`+tool.Slug+`"`) {
			t.Errorf("the card of %s does not name its slug", tool.Slug)
		}
	}
}

func TestPrivacyWordingMentionsRecentTools(t *testing.T) {
	all := pages(built(t))
	home, legal := all["/"], all["/legal/"]
	if strings.Contains(home, "The only thing remembered is your choice of theme") {
		t.Error("the home page still says the theme is the only thing remembered")
	}
	if !strings.Contains(home, "choice of theme, whether the tool list is collapsed and") || !strings.Contains(home, "one click clears") {
		t.Error("the home page does not say that recent tools are remembered and can be cleared")
	}
	for _, want := range []string{"stores four things", "whether the list of tools is collapsed", "last six tools", "never leaves your device", "Clear button"} {
		if !strings.Contains(legal, want) {
			t.Errorf("the legal page lacks %q", want)
		}
	}
	if strings.Contains(legal, "stores two things") || strings.Contains(legal, "stores three things") {
		t.Error("the legal page still says fewer things are stored")
	}
}

func TestPaletteSearch(t *testing.T) {
	type tool struct {
		Slug        string   `json:"slug"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Category    string   `json:"category"`
		Keywords    []string `json:"keywords"`
		Path        string   `json:"path"`
	}
	var list []tool
	for _, entry := range tools.All {
		list = append(list, tool{entry.Slug, entry.Name, entry.Description, entry.Category.Label(), entry.Keywords, entry.Path()})
	}
	cases := []struct {
		query string
		first string // the best match, or "" for none
	}{
		{"json", "json-formatter"},
		{"JWT", "jwt-inspector"},
		{"  jwt  ", "jwt-inspector"},
		{"timestamp", "timestamp-converter"},
		{"uuid", "uuid-ulid"},
		{"regex", "regex-tester"},
		{"jsnfmt", "json-formatter"}, // letters in order
		{"zzzzqqqq", ""},
		{"json zzzzqqqq", ""}, // every word must match
	}
	queries := []string{""}
	for _, c := range cases {
		queries = append(queries, c.query)
	}
	var found [][]string
	jstest.Run(t, "testdata/palette.mjs", map[string]any{"tools": list, "queries": queries}, &found)
	if len(found) != len(queries) {
		t.Fatalf("got %d answers for %d queries", len(found), len(queries))
	}
	if len(found[0]) != 0 {
		t.Errorf("an empty query found %v; the palette lists everything itself", found[0])
	}
	for i, c := range cases {
		got := found[i+1]
		switch {
		case c.first == "" && len(got) != 0:
			t.Errorf("%q found %v, want nothing", c.query, got)
		case c.first != "" && (len(got) == 0 || got[0] != c.first):
			t.Errorf("%q found %v, want %s first", c.query, got, c.first)
		}
	}
}
