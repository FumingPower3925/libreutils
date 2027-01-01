// Package site generates the LibreUtils web site: every page, script, style
// sheet, icon and hosting file. It works in memory and returns the files, so
// that the build decides where and how they are written, and so that tests
// can inspect a complete site without touching the disk.
//
// The output depends only on the input: generating twice gives the same
// bytes.
package site

import (
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

const (
	// Name is the name of the site.
	Name = "LibreUtils"
	// DefaultURL is where the site is published.
	DefaultURL = "https://libreutils.org"
	// SourceURL is where the source code of the site is published. The
	// license obliges the site to say so to everyone who uses it.
	SourceURL = "https://github.com/FumingPower3925/libreutils"
)

// WASMModule holds one compiled WebAssembly binary and names the runtime
// whose wasm_exec.js starts it (for example "go" or "tinygo").
type WASMModule struct {
	Data []byte
	Exec string
}

// Options is everything Generate needs.
type Options struct {
	// SiteURL is the public address of the site, without a path. It appears
	// in canonical links, in the sitemap and in the previews shown when a
	// page is shared. Empty selects DefaultURL.
	SiteURL string
	// Tools is the catalog.
	Tools []registry.Tool
	// WASM holds the compiled WebAssembly modules the tools use, by name.
	WASM map[string]WASMModule
	// WASMExec holds each runtime's wasm_exec.js script, keyed by runtime
	// name (for example "go" and "tinygo"). Each script must come from the
	// same compiler version that compiled its modules.
	WASMExec map[string][]byte
}

// File is one file of the site.
type File struct {
	// Path is relative to the root of the site and uses forward slashes.
	Path string
	Data []byte
}

//go:embed assets licenses
var embedded embed.FS

func mustRead(name string) []byte {
	data, err := embedded.ReadFile(name)
	if err != nil {
		panic("site: " + err.Error())
	}
	return data
}

// generator builds one site.
type generator struct {
	origin string
	tools  []registry.Tool
	files  map[string][]byte
	// shared holds the addresses of the assets every page uses.
	shared struct {
		core, themeInit, legacyRedirect, home, palette, index, styles, worker string
	}
	// wasmExec maps runtime names ("go", "tinygo") to their hashed exec scripts.
	wasmExec map[string]string
	// wasm, scripts and data hold the addresses of the tools' assets.
	wasm    map[string]wasmAsset
	scripts map[string]string
	data    map[string]map[string]string
	pages   []page
}

// Generate builds the site.
func Generate(opts Options) ([]File, error) {
	origin, err := siteOrigin(opts.SiteURL)
	if err != nil {
		return nil, err
	}
	if err := registry.Validate(opts.Tools); err != nil {
		return nil, fmt.Errorf("the tool catalog is not valid: %w", err)
	}
	modules := registry.Modules(opts.Tools)
	usedExec := map[string]bool{}
	var problems []error
	for _, module := range modules {
		mod := opts.WASM[module]
		if len(mod.Data) == 0 {
			problems = append(problems, fmt.Errorf("WebAssembly module %q is used by a tool but was not provided", module))
		}
		if !registry.ValidSlug(mod.Exec) {
			problems = append(problems, fmt.Errorf("WebAssembly module %q has invalid runtime name %q", module, mod.Exec))
		} else {
			usedExec[mod.Exec] = true
			if len(opts.WASMExec[mod.Exec]) == 0 {
				problems = append(problems, fmt.Errorf("wasm_exec.js for runtime %q (used by %q) was not provided", mod.Exec, module))
			}
		}
	}
	for module := range opts.WASM {
		if !slices.Contains(modules, module) {
			problems = append(problems, fmt.Errorf("WebAssembly module %q was provided but no tool uses it", module))
		}
	}
	for runtime := range opts.WASMExec {
		if !registry.ValidSlug(runtime) {
			problems = append(problems, fmt.Errorf("wasm_exec.js runtime name %q is not valid", runtime))
		} else if !usedExec[runtime] {
			problems = append(problems, fmt.Errorf("wasm_exec.js for runtime %q was provided but no module uses it", runtime))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}

	g := &generator{
		origin: origin, tools: opts.Tools, files: map[string][]byte{},
		wasmExec: map[string]string{}, wasm: map[string]wasmAsset{}, scripts: map[string]string{}, data: map[string]map[string]string{},
	}
	g.addAssets(opts)
	g.addIcons()
	if err := g.addPages(); err != nil {
		return nil, err
	}
	g.addHostingFiles()
	// The service worker lists every other file, so it comes last.
	if err := g.addServiceWorker(); err != nil {
		return nil, err
	}

	files := make([]File, 0, len(g.files))
	for name, data := range g.files {
		files = append(files, File{Path: name, Data: data})
	}
	slices.SortFunc(files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	return files, nil
}

// siteOrigin checks the public address and returns it without a trailing slash.
func siteOrigin(raw string) (string, error) {
	if raw == "" {
		raw = DefaultURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("site URL %q: %w", raw, err)
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("site URL %q must be an http or https address without a path, such as %s", raw, DefaultURL)
	}
	return u.Scheme + "://" + u.Host, nil
}

// add stores a file under a fixed name.
func (g *generator) add(name string, data []byte) {
	if _, exists := g.files[name]; exists {
		panic("site: " + name + " is generated twice")
	}
	g.files[name] = data
}

// addHashed stores a file under a name that includes a hash of its content,
// <name>.<hash>.<ext>, and returns its address. Such a file can be cached
// forever: when its content changes, so does its name.
func (g *generator) addHashed(dir, name string, data []byte) string {
	hashed := path.Join(dir, HashedName(name, data))
	g.add(hashed, data)
	return "/" + hashed
}

// HashedName returns name with the first eight hexadecimal digits of the
// SHA-256 of data inserted before its extension.
func HashedName(name string, data []byte) string {
	sum := sha256.Sum256(data)
	ext := path.Ext(name)
	return strings.TrimSuffix(name, ext) + "." + hex.EncodeToString(sum[:4]) + ext
}

func (g *generator) addAssets(opts Options) {
	g.shared.styles = g.addHashed("assets", "styles.css", append([]byte(themeCSS()), mustRead("assets/styles.css")...))
	g.shared.core = g.addHashed("assets", "core.js", mustRead("assets/core.js"))
	g.shared.themeInit = g.addHashed("assets", "theme-init.js", mustRead("assets/theme-init.js"))
	g.shared.legacyRedirect = g.addHashed("assets", "legacy-redirect.js", mustRead("assets/legacy-redirect.js"))
	g.shared.home = g.addHashed("assets", "home.js", mustRead("assets/home.js"))
	g.shared.palette = g.addHashed("assets", "palette.js", mustRead("assets/palette.js"))
	g.shared.index = g.addHashed("assets", "tools-index.json", g.toolsIndex())

	if len(opts.WASM) > 0 {
		g.shared.worker = g.addHashed("assets", "wasm-worker.js", mustRead("assets/wasm-worker.js"))
		for _, runtime := range slices.Sorted(maps.Keys(opts.WASMExec)) {
			g.wasmExec[runtime] = g.addHashed("assets", "wasm_exec-"+runtime+".js", opts.WASMExec[runtime])
		}
	}
	for _, module := range registry.Modules(g.tools) {
		mod := opts.WASM[module]
		g.wasm[module] = wasmAsset{
			URL:  g.addHashed("wasm", module+".wasm", mod.Data),
			Exec: g.wasmExec[mod.Exec],
		}
	}
	for _, tool := range g.tools {
		g.scripts[tool.Slug] = g.addHashed("assets/tools", tool.Slug+".js", tool.Script)
		for _, asset := range tool.Data {
			if g.data[tool.Slug] == nil {
				g.data[tool.Slug] = map[string]string{}
			}
			g.data[tool.Slug][asset.Name] = g.addHashed(path.Join("assets/tools", tool.Slug), asset.Name, asset.Data)
		}
	}
}

func (g *generator) addIcons() {
	g.add("favicon.svg", mustRead("assets/favicon.svg"))
	// Shown as they are: a rounded square with transparent corners.
	g.add("icon-192.png", iconPNG(192, 100, 14))
	g.add("icon-512.png", iconPNG(512, 100, 14))
	// Cropped by the system to its own shape: the background fills the whole
	// square and the mark stays inside the middle that is always visible.
	g.add("icon-maskable-512.png", iconPNG(512, 72, 0))
	// iOS rounds the corners itself and turns transparency black.
	g.add("apple-touch-icon.png", iconPNG(180, 88, 0))
	g.add("og-image.png", ogImagePNG())
}
