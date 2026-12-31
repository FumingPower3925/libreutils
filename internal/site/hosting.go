package site

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strings"
)

// ContentSecurityPolicy is sent with every response. Nothing is allowed by
// default; scripts, styles, images, media and connections are limited to the
// site itself. 'wasm-unsafe-eval' permits compiling WebAssembly and nothing
// else, and blob: images and media are what the tools show as previews.
const ContentSecurityPolicy = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; " +
	"img-src 'self' blob: data:; media-src blob:; connect-src 'self'; worker-src 'self'; manifest-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'"

// PermissionsPolicy switches off the device features the site never uses.
const PermissionsPolicy = "accelerometer=(), browsing-topics=(), camera=(), display-capture=(), geolocation=(), " +
	"gyroscope=(), magnetometer=(), microphone=(), midi=(), payment=(), usb=()"

const (
	cacheForever = "public, max-age=31536000, immutable"
	cacheRecheck = "no-cache"
)

func (gen *generator) addHostingFiles() {
	gen.add("_headers", gen.headersFile())
	gen.add("robots.txt", []byte("User-agent: *\nAllow: /\n\nSitemap: "+gen.origin+"/sitemap.xml\n"))
	gen.add("sitemap.xml", gen.sitemap())
	gen.add("manifest.json", manifest())
}

// headersFile writes the _headers file that Cloudflare Pages applies, and
// that the local server of cmd/build applies in the same way. A header is
// set in one rule only for any given address: where several rules match,
// Cloudflare joins their values instead of replacing them.
func (gen *generator) headersFile() []byte {
	var b strings.Builder
	rule := func(pattern string, headers ...string) {
		b.WriteString(pattern + "\n")
		for _, header := range headers {
			b.WriteString("  " + header + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("# Written by the build. Do not edit: change internal/site/hosting.go instead.\n\n")
	rule("/*",
		"Content-Security-Policy: "+ContentSecurityPolicy,
		"Cross-Origin-Opener-Policy: same-origin",
		"Cross-Origin-Resource-Policy: same-origin",
		"Permissions-Policy: "+PermissionsPolicy,
		"Referrer-Policy: no-referrer",
		"Strict-Transport-Security: max-age=31536000",
		"X-Content-Type-Options: nosniff",
		"X-Frame-Options: DENY",
		// Cloudflare Pages allows any site to read its files by default.
		"! Access-Control-Allow-Origin",
	)
	// Files with a hash in their name never change.
	rule("/assets/*", "Cache-Control: "+cacheForever)
	rule("/wasm/*", "Cache-Control: "+cacheForever)
	// Pages and the service worker are checked with the server every time,
	// so that a new version is noticed at once.
	rule("/sw.js", "Cache-Control: "+cacheRecheck)
	// The page for addresses that do not exist is a file like any other, and
	// the hosting also serves it under its name without the extension.
	for _, pattern := range []string{pathHome, pathAbout, pathLegal, "/tools/*", pathNotFound, strings.TrimSuffix(pathNotFound, ".html")} {
		rule(pattern, "Cache-Control: "+cacheRecheck)
	}
	// Keep search engines from indexing the <project>.pages.dev deployment
	// alias; the production site is served at libreutils.org.
	rule("https://:project.pages.dev/*", "X-Robots-Tag: noindex")
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

func (gen *generator) sitemap() []byte {
	type entry struct {
		Loc string `xml:"loc"`
	}
	set := struct {
		XMLName xml.Name `xml:"urlset"`
		XMLNS   string   `xml:"xmlns,attr"`
		URLs    []entry  `xml:"url"`
	}{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, p := range gen.pages {
		if !p.NoIndex {
			set.URLs = append(set.URLs, entry{Loc: gen.origin + p.Path})
		}
	}
	body, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		panic(fmt.Sprintf("site: sitemap: %v", err))
	}
	return append([]byte(xml.Header), append(body, '\n')...)
}

// manifest describes the site as an installable app.
func manifest() []byte {
	type icon struct {
		Src     string `json:"src"`
		Sizes   string `json:"sizes"`
		Type    string `json:"type"`
		Purpose string `json:"purpose"`
	}
	value := struct {
		ID              string   `json:"id"`
		Name            string   `json:"name"`
		ShortName       string   `json:"short_name"`
		Description     string   `json:"description"`
		Lang            string   `json:"lang"`
		StartURL        string   `json:"start_url"`
		Scope           string   `json:"scope"`
		Display         string   `json:"display"`
		BackgroundColor string   `json:"background_color"`
		ThemeColor      string   `json:"theme_color"`
		Categories      []string `json:"categories"`
		Icons           []icon   `json:"icons"`
	}{
		ID: "/", Name: Name, ShortName: Name,
		Description: "Privacy-first tools that run entirely in your browser.",
		Lang:        "en", StartURL: "/", Scope: "/", Display: "standalone",
		BackgroundColor: tokenValue("bg", false), ThemeColor: themeColor,
		Categories: []string{"utilities", "productivity"},
		// An icon is either shown as it is or cropped to the system's shape,
		// never both: the two need different margins.
		Icons: []icon{
			{Src: "/icon-192.png", Sizes: "192x192", Type: "image/png", Purpose: "any"},
			{Src: "/icon-512.png", Sizes: "512x512", Type: "image/png", Purpose: "any"},
			{Src: "/icon-maskable-512.png", Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
		},
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		panic(fmt.Sprintf("site: manifest: %v", err))
	}
	return buf.Bytes()
}
