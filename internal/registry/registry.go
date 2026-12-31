// Package registry defines what a LibreUtils tool is. Every tool describes
// itself with one Tool value; the site generator, the build and the tests all
// read the same list, so nothing about a tool is written down twice.
package registry

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	g "maragu.dev/gomponents"
)

// Category groups tools in the catalog.
type Category string

const (
	CategoryText        Category = "text"
	CategoryEncryption  Category = "encryption"
	CategoryFile        Category = "file"
	CategoryPrivacy     Category = "privacy"
	CategoryImage       Category = "image"
	CategoryCompression Category = "compression"
)

var categoryLabels = map[Category]string{
	CategoryText:        "Text",
	CategoryEncryption:  "Encryption",
	CategoryFile:        "File",
	CategoryPrivacy:     "Privacy",
	CategoryImage:       "Image",
	CategoryCompression: "Compression",
}

// Categories returns every category in the order the catalog shows them.
func Categories() []Category {
	return []Category{CategoryText, CategoryEncryption, CategoryFile, CategoryPrivacy, CategoryImage, CategoryCompression}
}

// Valid reports whether c is one of the defined categories.
func (c Category) Valid() bool {
	_, ok := categoryLabels[c]
	return ok
}

// Label is the name shown to people.
func (c Category) Label() string {
	return categoryLabels[c]
}

// Engine says what does the work of a tool, as shown on the About page.
// It is a claim made to the user, so Validate ties it to what the tool
// actually loads.
type Engine string

const (
	// EngineJavaScript tools run as plain JavaScript in the page.
	EngineJavaScript Engine = "javascript"
	// EngineWebCrypto tools use the browser's cryptography API and nothing else.
	EngineWebCrypto Engine = "webcrypto"
	// EngineCanvas tools use the browser's own image codecs through a canvas.
	EngineCanvas Engine = "canvas"
	// EngineCanvasWASM tools use the browser's own image codecs through a
	// canvas and also load a Go WebAssembly module for formats and encoders
	// the browser does not provide.
	EngineCanvasWASM Engine = "canvas+wasm"
	// EngineWASM tools run Go code compiled to WebAssembly, in a worker.
	EngineWASM Engine = "wasm"
	// EngineWebCryptoWASM tools use the browser's cryptography API and also
	// load a Go WebAssembly module for the parts the browser cannot do.
	EngineWebCryptoWASM Engine = "webcrypto+wasm"
)

var engineLabels = map[Engine]string{
	EngineJavaScript:    "JavaScript",
	EngineWebCrypto:     "Web Crypto",
	EngineCanvas:        "Browser Canvas",
	EngineCanvasWASM:    "Browser Canvas + Go WebAssembly",
	EngineWASM:          "Go WebAssembly",
	EngineWebCryptoWASM: "Web Crypto + Go WebAssembly",
}

// Valid reports whether e is one of the defined engines.
func (e Engine) Valid() bool {
	_, ok := engineLabels[e]
	return ok
}

// Label is the name shown to people.
func (e Engine) Label() string {
	return engineLabels[e]
}

// UsesWASM reports whether tools of this engine load a WebAssembly module.
func (e Engine) UsesWASM() bool {
	return e == EngineWASM || e == EngineWebCryptoWASM || e == EngineCanvasWASM
}

// WASMModule names a Go WebAssembly module, built from cmd/wasm/<Name>, and
// the actions of it that a tool calls.
type WASMModule struct {
	Name    string
	Actions []string
}

// DataAsset is a file a tool's script fetches at run time, such as a word
// list. It is published under a content-hashed name; the script finds the
// address through lu.data(Name).
type DataAsset struct {
	// Name is the file name, for example "wordlist.txt".
	Name string
	Data []byte
}

// Tool is one tool of the catalog.
type Tool struct {
	// Slug is the address of the tool: /tools/<Slug>/.
	Slug string
	Name string
	// Description is shown in the catalog and used as the page's meta
	// description, so it has to fit what search engines display.
	Description string
	Category    Category
	Engine      Engine
	// Keywords are extra words the catalog search matches.
	Keywords []string
	// Modules lists the WebAssembly modules the tool calls. It is empty for
	// tools that run entirely on browser APIs.
	Modules []WASMModule
	// Page renders the tool's workspace: everything below the page heading.
	Page func() g.Node
	// Script is the tool's JavaScript module. It exports init(lu).
	Script []byte
	// Data lists extra files the script fetches.
	Data []DataAsset
}

// Path returns the address of the tool's page.
func (t Tool) Path() string {
	return "/tools/" + t.Slug + "/"
}

// SearchText is what the catalog search matches against.
func (t Tool) SearchText() string {
	return strings.ToLower(strings.Join(append([]string{t.Name, t.Description, t.Category.Label(), t.Engine.Label()}, t.Keywords...), " "))
}

const (
	// MinDescription and MaxDescription bound Tool.Description, in characters.
	MinDescription = 50
	MaxDescription = 160
)

var (
	slugPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	actionPattern = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)
	assetPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.[a-z0-9]+$`)
	initPattern   = regexp.MustCompile(`(?m)^export (async )?function init\(`)
)

// ValidSlug reports whether s can be used as a tool slug or module name.
func ValidSlug(s string) bool {
	return slugPattern.MatchString(s)
}

// Validate checks one tool on its own.
func (t Tool) Validate() error {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("tool %q: "+format, append([]any{t.Slug}, args...)...))
	}

	if !ValidSlug(t.Slug) {
		fail("slug must be lower-case words joined by single dashes")
	}
	if strings.TrimSpace(t.Name) == "" || t.Name != strings.TrimSpace(t.Name) {
		fail("name is empty or padded with spaces")
	}
	if n := utf8.RuneCountInString(t.Description); n < MinDescription || n > MaxDescription {
		fail("description has %d characters, want %d to %d", n, MinDescription, MaxDescription)
	}
	if !t.Category.Valid() {
		fail("unknown category %q", t.Category)
	}
	if !t.Engine.Valid() {
		fail("unknown engine %q", t.Engine)
	}
	if len(t.Keywords) == 0 {
		fail("no keywords")
	}
	for _, keyword := range t.Keywords {
		if keyword == "" || keyword != strings.ToLower(strings.TrimSpace(keyword)) {
			fail("keyword %q must be lower-case and trimmed", keyword)
		}
	}

	// The engine declaration is a promise about what gets loaded.
	if t.Engine.Valid() && t.Engine.UsesWASM() != (len(t.Modules) > 0) {
		fail("engine %q does not match its %d WebAssembly modules", t.Engine, len(t.Modules))
	}
	seenModules := map[string]bool{}
	for _, module := range t.Modules {
		if !ValidSlug(module.Name) {
			fail("invalid module name %q", module.Name)
		}
		if seenModules[module.Name] {
			fail("module %q is listed twice", module.Name)
		}
		seenModules[module.Name] = true
		if len(module.Actions) == 0 {
			fail("module %q lists no actions", module.Name)
		}
		seenActions := map[string]bool{}
		for _, action := range module.Actions {
			if !actionPattern.MatchString(action) {
				fail("module %q has an invalid action name %q", module.Name, action)
			}
			if seenActions[action] {
				fail("module %q lists action %q twice", module.Name, action)
			}
			seenActions[action] = true
		}
	}

	if t.Page == nil {
		fail("no page")
	} else {
		var buf bytes.Buffer
		if node := t.Page(); node == nil {
			fail("page is nil")
		} else if err := node.Render(&buf); err != nil {
			fail("page does not render: %v", err)
		} else if strings.TrimSpace(buf.String()) == "" {
			fail("page is empty")
		}
	}
	if len(bytes.TrimSpace(t.Script)) == 0 {
		fail("no script")
	} else if !initPattern.Match(t.Script) {
		fail("script does not export init(lu)")
	}

	seenData := map[string]bool{}
	for _, asset := range t.Data {
		if !assetPattern.MatchString(asset.Name) {
			fail("invalid data asset name %q", asset.Name)
		}
		if seenData[asset.Name] {
			fail("data asset %q is listed twice", asset.Name)
		}
		seenData[asset.Name] = true
		if len(asset.Data) == 0 {
			fail("data asset %q is empty", asset.Name)
		}
	}
	return errors.Join(errs...)
}

// Validate checks a list of tools: each on its own, then the list as a whole.
// Slugs and names must be unique, and the list must be sorted by slug so that
// its order, and with it every generated file, never depends on chance.
func Validate(tools []Tool) error {
	var errs []error
	if len(tools) == 0 {
		errs = append(errs, errors.New("no tools registered"))
	}
	slugs, names := map[string]bool{}, map[string]bool{}
	for i, tool := range tools {
		errs = append(errs, tool.Validate())
		if slugs[tool.Slug] {
			errs = append(errs, fmt.Errorf("slug %q is used twice", tool.Slug))
		}
		if names[tool.Name] {
			errs = append(errs, fmt.Errorf("name %q is used twice", tool.Name))
		}
		slugs[tool.Slug], names[tool.Name] = true, true
		if i > 0 && tools[i-1].Slug > tool.Slug {
			errs = append(errs, fmt.Errorf("tools are not sorted by slug: %q comes before %q", tools[i-1].Slug, tool.Slug))
		}
	}
	return errors.Join(errs...)
}

// Modules returns the names of every WebAssembly module the tools use,
// sorted, each once.
func Modules(tools []Tool) []string {
	seen := map[string]bool{}
	var names []string
	for _, tool := range tools {
		for _, module := range tool.Modules {
			if !seen[module.Name] {
				seen[module.Name] = true
				names = append(names, module.Name)
			}
		}
	}
	slices.Sort(names)
	return names
}

// Actions returns, for every module, the sorted set of actions the tools call.
func Actions(tools []Tool) map[string][]string {
	sets := map[string]map[string]bool{}
	for _, tool := range tools {
		for _, module := range tool.Modules {
			if sets[module.Name] == nil {
				sets[module.Name] = map[string]bool{}
			}
			for _, action := range module.Actions {
				sets[module.Name][action] = true
			}
		}
	}
	out := make(map[string][]string, len(sets))
	for name, set := range sets {
		actions := make([]string, 0, len(set))
		for action := range set {
			actions = append(actions, action)
		}
		slices.Sort(actions)
		out[name] = actions
	}
	return out
}
