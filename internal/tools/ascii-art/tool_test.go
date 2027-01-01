package asciiarttool

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/asciiart"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPageAndScriptAgreeOnIDsAndCSP(t *testing.T) {
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, match := range regexp.MustCompile(`\$\('#([a-z0-9-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("script looks for #%s, which the page does not define", match[1])
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("script uses forbidden pattern %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("rendered page contains an inline style attribute")
	}
}

type jsResult[T any] struct {
	Value *T      `json:"value"`
	Error *string `json:"error"`
}

func TestScriptMatchesEngine(t *testing.T) {
	type bannerCase struct {
		Text string                 `json:"text"`
		Opts asciiart.BannerOptions `json:"opts"`
	}
	bannerCases := []bannerCase{
		{"LIBRE 2027!", asciiart.BannerOptions{Font: "standard", Comment: "none"}},
		{"Hello\nWorld", asciiart.BannerOptions{Font: "slant", Comment: "slash"}},
		{"Box Art!", asciiart.BannerOptions{Font: "double", Comment: "hash"}},
		{"A*/B", asciiart.BannerOptions{Font: "slant", Comment: "block"}},
		{"ABCDEFGHIJKLMNOPQRSTUVWXYZ", asciiart.BannerOptions{Font: "standard", Comment: "none"}},
		{"0123456789 !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", asciiart.BannerOptions{Font: "double", Comment: "none"}},
		{"0123456789 !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", asciiart.BannerOptions{Font: "slant", Comment: "none"}},
		{"Café 中!", asciiart.BannerOptions{Font: "standard", Comment: "none"}},
		{"   \n  ", asciiart.BannerOptions{Font: "standard", Comment: "none"}},
		{"hi", asciiart.BannerOptions{Font: "missing", Comment: "none"}},
		{"hi", asciiart.BannerOptions{Font: "standard", Comment: "missing"}},
	}

	type boxCase struct {
		Text string              `json:"text"`
		Opts asciiart.BoxOptions `json:"opts"`
	}
	boxCases := []boxCase{
		{"Hello\nLibreUtils", asciiart.BoxOptions{Style: "single", Padding: 1, VPadding: 0, Align: "left", Title: ""}},
		{"Hello\nLibreUtils", asciiart.BoxOptions{Style: "double", Padding: 2, VPadding: 1, Align: "center", Title: "Banner"}},
		{"Hi", asciiart.BoxOptions{Style: "rounded", Padding: 1, VPadding: 0, Align: "right", Title: "Very Long Box Title"}},
		{"Heavy\nLines", asciiart.BoxOptions{Style: "heavy", Padding: 0, VPadding: 0, Align: "left"}},
		{"ASCII\nBox", asciiart.BoxOptions{Style: "ascii", Padding: 3, VPadding: 1, Align: "center", Title: "Info"}},
		{"  ", asciiart.BoxOptions{Style: "single", Padding: 1}},
		{"ok", asciiart.BoxOptions{Style: "bad", Padding: 1}},
		{"ok", asciiart.BoxOptions{Style: "single", Padding: 9}},
	}

	type treeCase struct {
		Text string               `json:"text"`
		Opts asciiart.TreeOptions `json:"opts"`
	}
	treeCases := []treeCase{
		{"root/\n  a/\n    x.go\n  b.txt", asciiart.TreeOptions{Style: "unicode"}},
		{"root/\n\ta/\n\t\tx.go\n\tb.txt", asciiart.TreeOptions{Style: "ascii"}},
		{"src/\n  app.js\ndocs/\n  guide.md", asciiart.TreeOptions{Style: "unicode"}},
		{"  indented-root/\n    child.txt", asciiart.TreeOptions{Style: "unicode"}},
		{"  \n ", asciiart.TreeOptions{Style: "unicode"}},
		{"root/", asciiart.TreeOptions{Style: "bad"}},
	}

	var got struct {
		Limits        map[string]int    `json:"limits"`
		Fonts         []asciiart.Option `json:"fonts"`
		CommentStyles []asciiart.Option `json:"commentStyles"`
		BoxStyles     []asciiart.Option `json:"boxStyles"`
		Alignments    []asciiart.Option `json:"alignments"`
		TreeStyles    []asciiart.Option `json:"treeStyles"`
		Banners       []jsResult[asciiart.BannerResult]
		Boxes         []jsResult[asciiart.BoxResult]
		Trees         []jsResult[asciiart.TreeResult]
	}

	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"bannerCases": bannerCases,
		"boxCases":    boxCases,
		"treeCases":   treeCases,
	}, &got)

	if got.Limits["maxBannerLen"] != asciiart.MaxBannerLen ||
		got.Limits["maxPadding"] != asciiart.MaxPadding ||
		got.Limits["maxVPadding"] != asciiart.MaxVPadding {
		t.Errorf("limits mismatch: %+v", got.Limits)
	}
	checkOptions(t, "fonts", got.Fonts, asciiart.Fonts())
	checkOptions(t, "commentStyles", got.CommentStyles, asciiart.CommentStyles())
	checkOptions(t, "boxStyles", got.BoxStyles, asciiart.BoxStyles())
	checkOptions(t, "alignments", got.Alignments, asciiart.Alignments())
	checkOptions(t, "treeStyles", got.TreeStyles, asciiart.TreeStyles())

	for i, tc := range bannerCases {
		want, wantErr := asciiart.RenderBanner(tc.Text, tc.Opts)
		res := got.Banners[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("banner[%d] (%q): Go err=%v JS err=%v", i, tc.Text, wantErr, res.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(res.Value)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("banner[%d] differs:\n  JS: %s\n  Go: %s", i, gotJSON, wantJSON)
		}
	}

	for i, tc := range boxCases {
		want, wantErr := asciiart.RenderBox(tc.Text, tc.Opts)
		res := got.Boxes[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("box[%d]: Go err=%v JS err=%v", i, wantErr, res.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(res.Value)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("box[%d] differs:\n  JS: %s\n  Go: %s", i, gotJSON, wantJSON)
		}
	}

	for i, tc := range treeCases {
		want, wantErr := asciiart.RenderTree(tc.Text, tc.Opts)
		res := got.Trees[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("tree[%d]: Go err=%v JS err=%v", i, wantErr, res.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		wantJSON, _ := json.Marshal(want)
		gotJSON, _ := json.Marshal(res.Value)
		if !bytes.Equal(wantJSON, gotJSON) {
			t.Errorf("tree[%d] differs:\n  JS: %s\n  Go: %s", i, gotJSON, wantJSON)
		}
	}
}

func checkOptions(t *testing.T, name string, got, want []asciiart.Option) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: JS has %d options, Go has %d", name, len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d]: JS=%+v Go=%+v", name, i, got[i], want[i])
		}
	}
}
