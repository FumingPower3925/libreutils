package ogmeta

import (
	"strings"
	"testing"
)

func TestParseHTMLAndAnalyze(t *testing.T) {
	snippet := `
<head>
  <title>Fallback Title</title>
  <meta name="description" content="Fallback description">
  <meta property="og:type" content="article">
  <meta property="og:site_name" content="LibreUtils">
  <meta property="og:url" content="https://libreutils.org/tools/og-preview/">
  <meta property="og:title" content="Open Graph &amp; Twitter Card Previewer">
  <meta property="og:description" content="Preview Open Graph and Twitter Card links locally with character budgets and zero external requests.">
  <meta property="og:image" content="https://libreutils.org/og-image.png">
  <meta name="twitter:card" content="summary_large_image">
  <meta name="twitter:site" content="@libreutils">
</head>`

	m, err := ParseHTML(snippet)
	if err != nil {
		t.Fatalf("ParseHTML failed: %v", err)
	}
	if m.Title != "Open Graph & Twitter Card Previewer" {
		t.Errorf("Title = %q", m.Title)
	}
	if m.SiteName != "LibreUtils" || m.TwitterCard != "summary_large_image" {
		t.Errorf("unexpected meta: %+v", m)
	}

	a := Analyze(m)
	if a.DisplayHost != "libreutils.org" {
		t.Errorf("DisplayHost = %q, want libreutils.org", a.DisplayHost)
	}
	if len(a.Warnings) != 0 {
		t.Errorf("expected 0 warnings, got %+v", a.Warnings)
	}
	if a.TitleBudget.Status != "ok" || a.DescriptionBudget.Status != "ok" {
		t.Errorf("unexpected budgets: title=%+v desc=%+v", a.TitleBudget, a.DescriptionBudget)
	}
	if !strings.Contains(a.GeneratedHTML, `property="og:title" content="Open Graph &amp; Twitter Card Previewer"`) {
		t.Errorf("generated HTML did not escape ampersand:\n%s", a.GeneratedHTML)
	}
}

func TestParseHTMLFallbackAndErrors(t *testing.T) {
	m, err := ParseHTML(`<title>Only Title</title><meta name="description" content="Plain desc">`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Title != "Only Title" || m.Description != "Plain desc" {
		t.Errorf("fallback parse got %+v", m)
	}

	for _, bad := range []string{"", "   ", "<div>no meta here</div>", `<meta property="og:title" content="unclosed`} {
		if _, err := ParseHTML(bad); err == nil {
			t.Errorf("ParseHTML(%q) succeeded, want error", bad)
		}
	}
}

func TestAnalyzeWarningsAndBudgets(t *testing.T) {
	a := Analyze(Meta{
		Title:       strings.Repeat("A", 75),
		Description: strings.Repeat("B", 180),
		URL:         "/relative/path",
		Image:       "ftp://invalid.example/img.png",
		TwitterCard: "unknown_card",
	})
	if a.TitleBudget.Status != "over" || a.DescriptionBudget.Status != "over" {
		t.Errorf("expected over budgets: %+v %+v", a.TitleBudget, a.DescriptionBudget)
	}
	codes := map[string]bool{}
	for _, w := range a.Warnings {
		codes[w.Code] = true
	}
	for _, want := range []string{"title-too-long", "description-too-long", "invalid-url", "invalid-image-url", "invalid-twitter-card"} {
		if !codes[want] {
			t.Errorf("missing warning %q in %+v", want, a.Warnings)
		}
	}
}
