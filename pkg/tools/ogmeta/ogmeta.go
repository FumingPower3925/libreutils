// Package ogmeta parses, validates, analyzes, and generates Open Graph and
// Twitter Card HTML metadata tags with zero external dependencies.
package ogmeta

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	// TitleLimit is the recommended maximum character length for og:title.
	TitleLimit = 60
	// DescriptionLimit is the recommended maximum character length for og:description.
	DescriptionLimit = 160
)

// Meta holds the Open Graph and Twitter Card fields for a web page.
type Meta struct {
	Title              string `json:"title"`
	Description        string `json:"description"`
	URL                string `json:"url"`
	Image              string `json:"image"`
	ImageAlt           string `json:"imageAlt"`
	Type               string `json:"type"`
	SiteName           string `json:"siteName"`
	TwitterCard        string `json:"twitterCard"`
	TwitterSite        string `json:"twitterSite"`
	TwitterTitle       string `json:"twitterTitle"`
	TwitterDescription string `json:"twitterDescription"`
	TwitterImage       string `json:"twitterImage"`
}

// Budget reports a field's character count against its recommended limit.
type Budget struct {
	Field  string `json:"field"`
	Length int    `json:"length"`
	Limit  int    `json:"limit"`
	Status string `json:"status"` // "empty", "ok", "warn", "over"
}

// Warning describes a missing or problematic metadata tag.
type Warning struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "warn" or "error"
	Message  string `json:"message"`
}

// Analysis combines resolved social card values, character budgets, warnings,
// and the generated HTML <meta> block.
type Analysis struct {
	Meta              Meta      `json:"meta"`
	DisplayHost       string    `json:"displayHost"`
	EffectiveTwTitle  string    `json:"effectiveTwitterTitle"`
	EffectiveTwDesc   string    `json:"effectiveTwitterDescription"`
	EffectiveTwImage  string    `json:"effectiveTwitterImage"`
	TitleBudget       Budget    `json:"titleBudget"`
	DescriptionBudget Budget    `json:"descriptionBudget"`
	Warnings          []Warning `json:"warnings"`
	GeneratedHTML     string    `json:"generatedHTML"`
}

// ParseHTML extracts Open Graph, Twitter Card, and fallback title/description
// metadata from an HTML <head> or <meta> snippet.
func ParseHTML(snippet string) (Meta, error) {
	if strings.TrimSpace(snippet) == "" {
		return Meta{}, errors.New("HTML snippet is empty")
	}

	var m Meta
	var fallbackTitle, fallbackDesc string
	found := 0

	// Extract <title>...</title> (case-insensitive).
	lower := strings.ToLower(snippet)
	if start := strings.Index(lower, "<title"); start >= 0 {
		gt := strings.IndexByte(snippet[start:], '>')
		if gt > 0 {
			contentStart := start + gt + 1
			if end := strings.Index(lower[contentStart:], "</title>"); end >= 0 {
				fallbackTitle = strings.TrimSpace(decodeEntities(snippet[contentStart : contentStart+end]))
				if fallbackTitle != "" {
					found++
				}
			}
		}
	}

	// Scan <meta ...> tags.
	pos := 0
	for pos < len(snippet) {
		idx := strings.Index(lower[pos:], "<meta")
		if idx < 0 {
			break
		}
		tagStart := pos + idx
		after := tagStart + 5
		if after < len(snippet) && !isMetaDelim(snippet[after]) {
			pos = after
			continue
		}
		tagEnd := findTagClose(snippet, after)
		if tagEnd < 0 {
			return Meta{}, errors.New("unclosed <meta> tag in HTML snippet")
		}
		attrs := parseAttrs(snippet[after:tagEnd])
		pos = tagEnd + 1

		key := strings.ToLower(strings.TrimSpace(attrs["property"]))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(attrs["name"]))
		}
		content, hasContent := attrs["content"]
		if key == "" || !hasContent {
			continue
		}
		val := strings.TrimSpace(decodeEntities(content))
		switch key {
		case "og:title":
			m.Title = val
			found++
		case "og:description":
			m.Description = val
			found++
		case "og:url":
			m.URL = val
			found++
		case "og:image":
			m.Image = val
			found++
		case "og:image:alt":
			m.ImageAlt = val
			found++
		case "og:type":
			m.Type = val
			found++
		case "og:site_name":
			m.SiteName = val
			found++
		case "twitter:card":
			m.TwitterCard = val
			found++
		case "twitter:site":
			m.TwitterSite = val
			found++
		case "twitter:title":
			m.TwitterTitle = val
			found++
		case "twitter:description":
			m.TwitterDescription = val
			found++
		case "twitter:image":
			m.TwitterImage = val
			found++
		case "description":
			fallbackDesc = val
			found++
		}
	}

	if found == 0 {
		return Meta{}, errors.New("no Open Graph, Twitter Card, or <title> metadata tags found")
	}
	if m.Title == "" {
		m.Title = fallbackTitle
	}
	if m.Description == "" {
		m.Description = fallbackDesc
	}
	return m, nil
}

func isMetaDelim(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '/' || b == '>'
}

func findTagClose(s string, start int) int {
	var quote byte
	for i := start; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '>':
			return i
		}
	}
	return -1
}

func parseAttrs(body string) map[string]string {
	attrs := map[string]string{}
	i := 0
	for i < len(body) {
		for i < len(body) && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r' || body[i] == '/') {
			i++
		}
		if i >= len(body) {
			break
		}
		nameStart := i
		for i < len(body) && body[i] != '=' && body[i] != ' ' && body[i] != '\t' && body[i] != '\n' && body[i] != '\r' && body[i] != '/' {
			i++
		}
		name := strings.ToLower(body[nameStart:i])
		for i < len(body) && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r') {
			i++
		}
		if i >= len(body) || body[i] != '=' {
			continue
		}
		i++
		for i < len(body) && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r') {
			i++
		}
		if i >= len(body) {
			break
		}
		var val string
		if body[i] == '"' || body[i] == '\'' {
			q := body[i]
			i++
			valStart := i
			for i < len(body) && body[i] != q {
				i++
			}
			val = body[valStart:i]
			if i < len(body) {
				i++
			}
		} else {
			valStart := i
			for i < len(body) && body[i] != ' ' && body[i] != '\t' && body[i] != '\n' && body[i] != '\r' {
				i++
			}
			val = body[valStart:i]
		}
		if name != "" {
			attrs[name] = val
		}
	}
	return attrs
}

func decodeEntities(s string) string {
	r := strings.NewReplacer(
		"&quot;", `"`,
		"&#34;", `"`,
		"&#x22;", `"`,
		"&#X22;", `"`,
		"&#39;", `'`,
		"&#x27;", `'`,
		"&#X27;", `'`,
		"&apos;", `'`,
		"&lt;", "<",
		"&gt;", ">",
		"&amp;", "&",
	)
	return r.Replace(s)
}

func escapeHTMLAttr(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		`"`, "&quot;",
		"<", "&lt;",
		">", "&gt;",
	)
	return r.Replace(s)
}

func budgetFor(field, val string, limit int) Budget {
	n := utf8.RuneCountInString(strings.TrimSpace(val))
	status := "ok"
	switch {
	case n == 0:
		status = "empty"
	case n > limit:
		status = "over"
	case n > int(float64(limit)*0.85):
		status = "warn"
	}
	return Budget{Field: field, Length: n, Limit: limit, Status: status}
}

func isValidHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

func extractHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return strings.ToLower(u.Host)
}

// Analyze inspects metadata fields, computes character budgets and warnings,
// resolves Twitter fallbacks, and produces clean HTML <meta> tags.
func Analyze(m Meta) Analysis {
	clean := Meta{
		Title:              strings.TrimSpace(m.Title),
		Description:        strings.TrimSpace(m.Description),
		URL:                strings.TrimSpace(m.URL),
		Image:              strings.TrimSpace(m.Image),
		ImageAlt:           strings.TrimSpace(m.ImageAlt),
		Type:               strings.TrimSpace(m.Type),
		SiteName:           strings.TrimSpace(m.SiteName),
		TwitterCard:        strings.TrimSpace(m.TwitterCard),
		TwitterSite:        strings.TrimSpace(m.TwitterSite),
		TwitterTitle:       strings.TrimSpace(m.TwitterTitle),
		TwitterDescription: strings.TrimSpace(m.TwitterDescription),
		TwitterImage:       strings.TrimSpace(m.TwitterImage),
	}

	titleBudget := budgetFor("title", clean.Title, TitleLimit)
	descBudget := budgetFor("description", clean.Description, DescriptionLimit)

	var warnings []Warning
	addWarn := func(code, severity, msg string) {
		warnings = append(warnings, Warning{Code: code, Severity: severity, Message: msg})
	}

	if clean.Title == "" {
		addWarn("missing-title", "error", "Missing og:title; social cards need a title.")
	} else if titleBudget.Length > TitleLimit {
		addWarn("title-too-long", "warn", fmt.Sprintf("Title is %d characters; keep it at or under %d to avoid truncation.", titleBudget.Length, TitleLimit))
	}

	if clean.Description == "" {
		addWarn("missing-description", "warn", "Missing og:description; platforms may scrape arbitrary page text.")
	} else if descBudget.Length > DescriptionLimit {
		addWarn("description-too-long", "warn", fmt.Sprintf("Description is %d characters; keep it at or under %d to avoid truncation.", descBudget.Length, DescriptionLimit))
	}

	if clean.URL == "" {
		addWarn("missing-url", "warn", "Missing og:url; add a canonical https:// URL.")
	} else if !isValidHTTPURL(clean.URL) {
		addWarn("invalid-url", "error", "og:url should be an absolute http:// or https:// URL.")
	}

	if clean.Image == "" {
		addWarn("missing-image", "warn", "Missing og:image; posts without an image get lower visual prominence.")
	} else if !isValidHTTPURL(clean.Image) {
		addWarn("invalid-image-url", "error", "og:image should be an absolute http:// or https:// URL.")
	}

	if clean.TwitterCard == "" {
		addWarn("missing-twitter-card", "warn", "Missing twitter:card; recommend summary_large_image or summary.")
	} else {
		switch clean.TwitterCard {
		case "summary", "summary_large_image", "app", "player":
		default:
			addWarn("invalid-twitter-card", "warn", fmt.Sprintf("Unrecognized twitter:card %q; expected summary or summary_large_image.", clean.TwitterCard))
		}
	}

	if warnings == nil {
		warnings = []Warning{}
	}

	effTitle := clean.TwitterTitle
	if effTitle == "" {
		effTitle = clean.Title
	}
	effDesc := clean.TwitterDescription
	if effDesc == "" {
		effDesc = clean.Description
	}
	effImage := clean.TwitterImage
	if effImage == "" {
		effImage = clean.Image
	}

	return Analysis{
		Meta:              clean,
		DisplayHost:       extractHost(clean.URL),
		EffectiveTwTitle:  effTitle,
		EffectiveTwDesc:   effDesc,
		EffectiveTwImage:  effImage,
		TitleBudget:       titleBudget,
		DescriptionBudget: descBudget,
		Warnings:          warnings,
		GeneratedHTML:     GenerateHTML(clean),
	}
}

// GenerateHTML formats clean, escaped Open Graph and Twitter Card <meta> tags.
func GenerateHTML(m Meta) string {
	var lines []string
	prop := func(name, value string) {
		v := strings.TrimSpace(value)
		if v == "" {
			return
		}
		lines = append(lines, `<meta property="`+name+`" content="`+escapeHTMLAttr(v)+`">`)
	}
	named := func(name, value string) {
		v := strings.TrimSpace(value)
		if v == "" {
			return
		}
		lines = append(lines, `<meta name="`+name+`" content="`+escapeHTMLAttr(v)+`">`)
	}

	ogType := strings.TrimSpace(m.Type)
	if ogType == "" && (strings.TrimSpace(m.Title) != "" || strings.TrimSpace(m.URL) != "") {
		ogType = "website"
	}
	prop("og:type", ogType)
	prop("og:site_name", m.SiteName)
	prop("og:url", m.URL)
	prop("og:title", m.Title)
	prop("og:description", m.Description)
	prop("og:image", m.Image)
	prop("og:image:alt", m.ImageAlt)

	named("twitter:card", m.TwitterCard)
	named("twitter:site", m.TwitterSite)
	twTitle := strings.TrimSpace(m.TwitterTitle)
	if twTitle == "" {
		twTitle = strings.TrimSpace(m.Title)
	}
	twDesc := strings.TrimSpace(m.TwitterDescription)
	if twDesc == "" {
		twDesc = strings.TrimSpace(m.Description)
	}
	twImage := strings.TrimSpace(m.TwitterImage)
	if twImage == "" {
		twImage = strings.TrimSpace(m.Image)
	}
	named("twitter:title", twTitle)
	named("twitter:description", twDesc)
	named("twitter:image", twImage)

	return strings.Join(lines, "\n")
}
