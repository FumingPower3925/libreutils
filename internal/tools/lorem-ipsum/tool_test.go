package loremtool

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/loremgen"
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
	textCases := []loremgen.TextOptions{
		{Corpus: "lorem", Unit: "paragraphs", Count: 3, StartClassic: true, WrapHTML: false, Seed: "alpha-1"},
		{Corpus: "lorem", Unit: "paragraphs", Count: 2, StartClassic: false, WrapHTML: true, Seed: "alpha-2"},
		{Corpus: "english", Unit: "paragraphs", Count: 4, StartClassic: false, WrapHTML: false, Seed: "tech-42"},
		{Corpus: "english", Unit: "bullets", Count: 5, StartClassic: false, WrapHTML: true, Seed: "list-seed"},
		{Corpus: "lorem", Unit: "bullets", Count: 3, StartClassic: true, WrapHTML: false, Seed: "bullets-classic"},
		{Corpus: "lorem", Unit: "sentences", Count: 6, StartClassic: true, WrapHTML: true, Seed: "sents"},
		{Corpus: "lorem", Unit: "words", Count: 5, StartClassic: true, WrapHTML: false, Seed: "words-short"},
		{Corpus: "english", Unit: "words", Count: 18, StartClassic: false, WrapHTML: true, Seed: "words-eng"},
		{Corpus: "lorem", Unit: "paragraphs", Count: 1, StartClassic: false, WrapHTML: false, Seed: ""},
		{Corpus: "lorem", Unit: "paragraphs", Count: 0, Seed: "x"},
		{Corpus: "lorem", Unit: "paragraphs", Count: 51, Seed: "x"},
		{Corpus: "lorem", Unit: "words", Count: 501, Seed: "x"},
		{Corpus: "bad", Unit: "paragraphs", Count: 1, Seed: "x"},
		{Corpus: "lorem", Unit: "bad", Count: 1, Seed: "x"},
	}

	svgCases := []loremgen.SVGOptions{
		{Width: 1200, Height: 630, Label: "", Background: "#334155", Foreground: "#f8fafc", Guides: true},
		{Width: 800, Height: 600, Label: "Hero <Card> & 'Title'", Background: "#c84326", Foreground: "#ffffff", Guides: false},
		{Width: 400, Height: 400, Label: "Square Avatar", Background: "#0f172a", Foreground: "#e2e8f0", Guides: true},
		{Width: 64, Height: 64, Label: "Long label that scales down cleanly", Background: "#efeee8", Foreground: "#141517", Guides: true},
		{Width: 0, Height: 400, Background: "#334155", Foreground: "#f8fafc"},
		{Width: 5000, Height: 400, Background: "#334155", Foreground: "#f8fafc"},
		{Width: 400, Height: 10, Background: "#334155", Foreground: "#f8fafc"},
		{Width: 400, Height: 400, Background: "invalid", Foreground: "#f8fafc"},
		{Width: 400, Height: 400, Background: "#334155", Foreground: "#fff"},
	}

	var got struct {
		Limits struct {
			MinCount      int    `json:"minCount"`
			MaxParagraphs int    `json:"maxParagraphs"`
			MaxBullets    int    `json:"maxBullets"`
			MaxSentences  int    `json:"maxSentences"`
			MaxWords      int    `json:"maxWords"`
			MinDim        int    `json:"minDim"`
			MaxDim        int    `json:"maxDim"`
			DefaultSeed   string `json:"defaultSeed"`
		} `json:"limits"`
		Corpora      []loremgen.Option      `json:"corpora"`
		Units        []loremgen.Option      `json:"units"`
		SizePresets  []loremgen.SizePreset  `json:"sizePresets"`
		ColorPresets []loremgen.ColorPreset `json:"colorPresets"`
		Texts        []jsResult[loremgen.TextResult]
		SVGs         []jsResult[loremgen.SVGResult]
	}

	jstest.Run(t, "testdata/parity.mjs", map[string]any{
		"textCases": textCases,
		"svgCases":  svgCases,
	}, &got)

	if got.Limits.MinCount != loremgen.MinCount ||
		got.Limits.MaxParagraphs != loremgen.MaxParagraphs ||
		got.Limits.MaxWords != loremgen.MaxWords ||
		got.Limits.MinDim != loremgen.MinDim ||
		got.Limits.MaxDim != loremgen.MaxDim ||
		got.Limits.DefaultSeed != loremgen.DefaultSeed {
		t.Errorf("limits mismatch: %+v", got.Limits)
	}

	checkJSON(t, "corpora", got.Corpora, loremgen.Corpora())
	checkJSON(t, "units", got.Units, loremgen.Units())
	checkJSON(t, "sizePresets", got.SizePresets, loremgen.SizePresets())
	checkJSON(t, "colorPresets", got.ColorPresets, loremgen.ColorPresets())

	for i, tc := range textCases {
		want, wantErr := loremgen.GenerateText(tc)
		res := got.Texts[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("text[%d] (%+v): Go err=%v JS err=%v", i, tc, wantErr, res.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		checkJSON(t, "text", res.Value, want)
	}

	for i, tc := range svgCases {
		want, wantErr := loremgen.GenerateSVG(tc)
		res := got.SVGs[i]
		if (wantErr != nil) != (res.Error != nil) {
			t.Errorf("svg[%d] (%+v): Go err=%v JS err=%v", i, tc, wantErr, res.Error)
			continue
		}
		if wantErr != nil {
			continue
		}
		checkJSON(t, "svg", res.Value, want)
	}
}

func checkJSON(t *testing.T, label string, got, want any) {
	t.Helper()
	gotB, _ := json.Marshal(got)
	wantB, _ := json.Marshal(want)
	if !bytes.Equal(gotB, wantB) {
		t.Errorf("%s differs:\n  JS: %s\n  Go: %s", label, gotB, wantB)
	}
}
