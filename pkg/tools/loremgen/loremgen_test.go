package loremgen

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenerateTextDeterministicAndUnits(t *testing.T) {
	a, err := GenerateText(TextOptions{Corpus: "lorem", Unit: "paragraphs", Count: 3, StartClassic: true, Seed: "demo-seed"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateText(TextOptions{Corpus: "lorem", Unit: "paragraphs", Count: 3, StartClassic: true, Seed: "demo-seed"})
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Errorf("same seed produced different output:\n%v\nvs\n%v", a, b)
	}
	if !strings.HasPrefix(a.Output, "Lorem ipsum dolor sit amet, consectetur adipiscing elit.") {
		t.Errorf("classic opening missing: %q", a.Output)
	}
	if len(strings.Split(a.Output, "\n\n")) != 3 {
		t.Errorf("expected 3 paragraphs, got %d", len(strings.Split(a.Output, "\n\n")))
	}

	// HTML wrapping for paragraphs and bullets.
	htmlPara, err := GenerateText(TextOptions{Corpus: "english", Unit: "paragraphs", Count: 2, WrapHTML: true, Seed: "eng"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(htmlPara.Output, "<p>") != 2 || strings.Count(htmlPara.Output, "</p>") != 2 {
		t.Errorf("unexpected HTML paragraphs:\n%s", htmlPara.Output)
	}

	bullets, err := GenerateText(TextOptions{Corpus: "english", Unit: "bullets", Count: 4, WrapHTML: true, Seed: "eng"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(bullets.Output, "<ul>\n") || strings.Count(bullets.Output, "<li>") != 4 {
		t.Errorf("unexpected HTML bullet list:\n%s", bullets.Output)
	}

	words, err := GenerateText(TextOptions{Corpus: "lorem", Unit: "words", Count: 5, StartClassic: true, Seed: "w"})
	if err != nil {
		t.Fatal(err)
	}
	if words.Output != "Lorem ipsum dolor sit amet" || words.Words != 5 {
		t.Errorf("words = %+v", words)
	}

	sents, err := GenerateText(TextOptions{Corpus: "lorem", Unit: "sentences", Count: 12, StartClassic: false, Seed: "s"})
	if err != nil {
		t.Fatal(err)
	}
	if sents.Items != 12 || sents.Words < 50 {
		t.Errorf("sentences = %+v", sents)
	}
}

func TestGenerateTextValidationErrors(t *testing.T) {
	bad := []TextOptions{
		{Corpus: "lorem", Unit: "paragraphs", Count: 0},
		{Corpus: "lorem", Unit: "paragraphs", Count: 51},
		{Corpus: "lorem", Unit: "bullets", Count: 0},
		{Corpus: "lorem", Unit: "bullets", Count: 51},
		{Corpus: "lorem", Unit: "words", Count: 0},
		{Corpus: "lorem", Unit: "words", Count: 501},
		{Corpus: "lorem", Unit: "sentences", Count: 501},
		{Corpus: "unknown", Unit: "paragraphs", Count: 1},
		{Corpus: "lorem", Unit: "unknown", Count: 1},
	}
	for _, tc := range bad {
		if _, err := GenerateText(tc); err == nil {
			t.Errorf("GenerateText(%+v) succeeded, want error", tc)
		}
	}
}

func TestGenerateSVGAndDataURI(t *testing.T) {
	res, err := GenerateSVG(SVGOptions{
		Width:      1200,
		Height:     630,
		Label:      "Hero <Banner> & Copy",
		Background: "#334155",
		Foreground: "#f8fafc",
		Guides:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.SVG, "style=") {
		t.Error("generated SVG must not contain style=")
	}
	if !strings.Contains(res.SVG, `width="1200" height="630"`) ||
		!strings.Contains(res.SVG, "Hero &lt;Banner&gt; &amp; Copy") ||
		!strings.Contains(res.SVG, "<line ") {
		t.Errorf("unexpected SVG: %s", res.SVG)
	}
	if !strings.HasPrefix(res.DataURI, "data:image/svg+xml;base64,") {
		t.Fatalf("unexpected DataURI: %q", res.DataURI)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(res.DataURI, "data:image/svg+xml;base64,"))
	if err != nil || string(decoded) != res.SVG {
		t.Errorf("DataURI roundtrip failed: err=%v", err)
	}

	// Default label & colors.
	def, err := GenerateSVG(SVGOptions{Width: 400, Height: 400})
	if err != nil {
		t.Fatal(err)
	}
	if def.Label != "400 × 400" {
		t.Errorf("default label = %q, want 400 × 400", def.Label)
	}

	// Validation errors.
	badSVGs := []SVGOptions{
		{Width: 0, Height: 400},
		{Width: 15, Height: 400},
		{Width: 5000, Height: 400},
		{Width: 400, Height: 0},
		{Width: 400, Height: 5000},
		{Width: 400, Height: 400, Background: "red"},
		{Width: 400, Height: 400, Foreground: "#fff"},
	}
	for _, tc := range badSVGs {
		if _, err := GenerateSVG(tc); err == nil {
			t.Errorf("GenerateSVG(%+v) succeeded, want error", tc)
		}
	}
}
