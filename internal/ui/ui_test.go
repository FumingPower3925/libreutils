package ui

import (
	"bytes"
	"strings"
	"testing"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"
)

func render(t *testing.T, node g.Node) string {
	t.Helper()
	var buf bytes.Buffer
	if err := node.Render(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestStatusKeepsBothLiveRegionsRendered(t *testing.T) {
	got := render(t, Status("x-status"))
	want := `<div id="x-status" class="status-area"><p class="status" role="status"></p><p class="status status-error" role="alert"></p></div>`
	if got != want {
		t.Errorf("Status =\n%s\nwant\n%s", got, want)
	}
	if strings.Contains(got, "hidden") {
		t.Error("a live region that starts hidden is not announced reliably")
	}
}

func TestTabsAreWiredBothWays(t *testing.T) {
	got := render(t, Tabs("Mode", Tab{ID: "one", Label: "One", Panel: g.Text("first")}, Tab{ID: "two", Label: "Two", Panel: g.Text("second")}))
	for _, want := range []string{
		`role="tablist" aria-label="Mode"`,
		`<button type="button" id="one-tab" class="tab-btn" role="tab" aria-selected="true" aria-controls="one" tabindex="0">One</button>`,
		`<button type="button" id="two-tab" class="tab-btn" role="tab" aria-selected="false" aria-controls="two" tabindex="-1">Two</button>`,
		`<div id="one" class="tab-panel" role="tabpanel" aria-labelledby="one-tab">first</div>`,
		`<div id="two" class="tab-panel" role="tabpanel" aria-labelledby="two-tab" hidden>second</div>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tabs lacks %s in\n%s", want, got)
		}
	}
}

func TestDropzone(t *testing.T) {
	got := render(t, Dropzone("zone", "zone-input", "Drop a file", "Up to 1 GB", h.Accept(".zip"), h.Multiple()))
	for _, want := range []string{
		`<div id="zone" class="dropzone" role="button" tabindex="0" aria-describedby="zone-hint">`,
		`<p id="zone-hint" class="hint">Up to 1 GB</p>`,
		`<input type="file" id="zone-input" hidden tabindex="-1" accept=".zip" multiple>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Dropzone lacks %s in\n%s", want, got)
		}
	}
	if plain := render(t, Dropzone("zone", "zone-input", "Drop a file", "")); strings.Contains(plain, "describedby") || strings.Contains(plain, "hint") {
		t.Errorf("a dropzone without a hint refers to one: %s", plain)
	}
}

func TestControls(t *testing.T) {
	for want, node := range map[string]g.Node{
		`<section class="panel">x</section>`:                                                        Panel(g.Text("x")),
		`<div class="field"><label for="a">Name</label><input id="a"></div>`:                        Field("a", "Name", h.Input(h.ID("a"))),
		`<button type="button" id="go" class="btn btn-primary" disabled>Go</button>`:                Button("go", "Go", "primary", h.Disabled()),
		`<button type="button" class="btn btn-secondary">Go</button>`:                               Button("", "Go", "secondary"),
		`<button type="button" class="btn btn-secondary" data-copy-target="out">Copy</button>`:      CopyButton("out", "Copy"),
		`<label class="checkbox-row"><input type="checkbox" id="c" checked><span>On</span></label>`: Checkbox("c", "On", true),
		`<label class="checkbox-row"><input type="checkbox" id="c"><span>Off</span></label>`:        Checkbox("c", "Off", false),
		`<p class="hint">note</p>`:  Hint(g.Text("note")),
		`<div class="row">ab</div>`: Row(g.Text("a"), g.Text("b")),
		`<div class="table-wrap"><table class="data-table"><caption class="sr-only">Files</caption><thead><tr><th scope="col">Name</th><th scope="col">Size</th></tr></thead><tbody id="rows"></tbody></table></div>`: Table("Files", "rows", "Name", "Size"),
	} {
		if got := render(t, node); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}

// The content security policy forbids inline styles and scripts, so no
// helper may produce one.
func TestNoInlineStylesOrScripts(t *testing.T) {
	all := render(t, g.Group{
		Panel(), Field("a", "b"), Hint(), Row(), Status("s"), Button("b", "l", "primary"), CopyButton("t", "l"), Checkbox("c", "l", true),
		Dropzone("d", "i", "t", "h"), Tabs("l", Tab{ID: "p", Label: "l"}), Table("c", "b", "h"),
	})
	for _, banned := range []string{"style=", "<style", "<script", "onclick", "javascript:"} {
		if strings.Contains(all, banned) {
			t.Errorf("helper output contains %q", banned)
		}
	}
}
