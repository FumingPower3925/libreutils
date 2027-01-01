package ogpreview

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/ogmeta"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScriptMatchesEngine(t *testing.T) {
	req := struct {
		Parses   []string      `json:"parses"`
		Analyses []ogmeta.Meta `json:"analyses"`
	}{
		Parses: []string{
			`<head><title>Hello</title><meta property="og:title" content="OG &amp; Title"><meta property="og:description" content="Desc &quot;quoted&quot;"><meta property="og:url" content="https://example.com/a"><meta property="og:image" content="https://example.com/i.png"><meta name="twitter:card" content="summary_large_image"></head>`,
			`<title>Fallback Only</title><meta name="description" content="Plain desc">`,
			"",
			"<div>no tags</div>",
			`<meta property="og:title" content="broken`,
		},
		Analyses: []ogmeta.Meta{
			{
				Title:       "LibreUtils — Local Tools",
				Description: "Fast privacy-first tools running entirely in your browser.",
				URL:         "https://libreutils.org/tools/og-preview/",
				Image:       "https://libreutils.org/og-image.png",
				ImageAlt:    "Cover",
				Type:        "website",
				SiteName:    "LibreUtils",
				TwitterCard: "summary_large_image",
				TwitterSite: "@libreutils",
			},
			{
				Title:       strings.Repeat("x", 72),
				Description: strings.Repeat("y", 175),
				URL:         "/bad-url",
				Image:       "ftp://bad/img.png",
				TwitterCard: "bogus",
			},
			{},
		},
	}

	var got struct {
		Parses []struct {
			Value *ogmeta.Meta `json:"value"`
			Error string       `json:"error"`
		} `json:"parses"`
		Analyses []ogmeta.Analysis `json:"analyses"`
	}
	jstest.Run(t, "testdata/parity.mjs", req, &got)

	for i, html := range req.Parses {
		want, err := ogmeta.ParseHTML(html)
		res := got.Parses[i]
		if err != nil {
			if res.Error != err.Error() {
				t.Errorf("ParseHTML(%d) err = %q, want %q", i, res.Error, err.Error())
			}
			continue
		}
		if res.Value == nil || !jsonEqual(*res.Value, want) {
			t.Errorf("ParseHTML(%d) mismatch:\n  JS: %+v (%q)\n  Go: %+v", i, res.Value, res.Error, want)
		}
	}

	for i, m := range req.Analyses {
		want := ogmeta.Analyze(m)
		if !jsonEqual(got.Analyses[i], want) {
			t.Errorf("Analyze(%d) mismatch:\n  JS: %+v\n  Go: %+v", i, got.Analyses[i], want)
		}
	}
}

func jsonEqual(a, b any) bool {
	l, _ := json.Marshal(a)
	r, _ := json.Marshal(b)
	return bytes.Equal(l, r)
}
