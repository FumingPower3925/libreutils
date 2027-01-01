package tools

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

// root is the repository root, seen from this package.
const root = "../.."

const modulePath = "github.com/FumingPower3925/libreutils"

func TestRegistryIsValid(t *testing.T) {
	if err := registry.Validate(All); err != nil {
		t.Fatal(err)
	}
}

func directories(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// Every tool has a directory named after its slug holding the three files a
// tool is made of, and every directory is a registered tool.
func TestEveryToolHasItsDirectory(t *testing.T) {
	var slugs []string
	for _, tool := range All {
		slugs = append(slugs, tool.Slug)
		for _, file := range []string{"tool.go", "page.go", "tool.js"} {
			if _, err := os.Stat(filepath.Join(tool.Slug, file)); err != nil {
				t.Errorf("tool %q: %v", tool.Slug, err)
			}
		}
		script, err := os.ReadFile(filepath.Join(tool.Slug, "tool.js"))
		if err == nil && !bytes.Equal(script, tool.Script) {
			t.Errorf("tool %q does not embed its own tool.js", tool.Slug)
		}
	}
	// The order of All is the order of the catalog, not that of the directories.
	if dirs := directories(t, "."); !slices.Equal(dirs, slices.Sorted(slices.Values(slugs))) {
		t.Errorf("directories under internal/tools are %v, registered tools are %v", dirs, slugs)
	}
	if len(slugs) == 0 || len(slices.Compact(slices.Sorted(slices.Values(slugs)))) != len(slugs) {
		t.Errorf("the slugs of the registered tools are empty or repeat: %v", slugs)
	}
}

// The tool table of the README lists every tool once, in the order of the
// catalog, with the name the catalog gives it.
func TestReadmeListsTheCatalogInOrder(t *testing.T) {
	text, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile(`(?m)^\| \[\*\*(.+?)\*\*\]\(https://libreutils\.org/tools/([a-z0-9-]+)/\) \|`)
	var got, want []string
	for _, m := range row.FindAllStringSubmatch(string(text), -1) {
		got = append(got, m[2]+" "+m[1])
	}
	for _, tool := range All {
		want = append(want, tool.Slug+" "+tool.Name)
	}
	if !slices.Equal(got, want) {
		t.Errorf("the README table lists\n%s\nthe catalog is\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// moduleSource is what cmd/wasm/<name>/main.go says about itself.
type moduleSource struct {
	abiName string
	actions []string
}

func parseModule(t *testing.T, name string) moduleSource {
	t.Helper()
	path := filepath.Join(root, "cmd", "wasm", name, "main.go")
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var source moduleSource
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		selector, ok := literal.Type.(*ast.SelectorExpr)
		if !ok || selector.X.(*ast.Ident).Name != "wasmrt" {
			return true
		}
		for _, element := range literal.Elts {
			pair, ok := element.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			switch selector.Sel.Name {
			case "Handlers":
				key, ok := pair.Key.(*ast.BasicLit)
				if !ok {
					t.Errorf("%s: an action name is not a string literal", path)
					continue
				}
				action, _ := strconv.Unquote(key.Value)
				source.actions = append(source.actions, action)
			case "ABI":
				if key, ok := pair.Key.(*ast.Ident); ok && key.Name == "Module" {
					if value, ok := pair.Value.(*ast.BasicLit); ok {
						source.abiName, _ = strconv.Unquote(value.Value)
					}
				}
			}
		}
		return true
	})
	slices.Sort(source.actions)
	return source
}

var callPattern = regexp.MustCompile(`callWasm\(\s*'([^']*)'\s*,\s*(?:'([^']*)'|(\w+))`)

// The three places that name WebAssembly actions must agree: what a tool
// declares, what its script calls, and what the module registers.
func TestModulesAndActionsAgree(t *testing.T) {
	declared := registry.Actions(All)
	modules := registry.Modules(All)
	if dirs := directories(t, filepath.Join(root, "cmd", "wasm")); !slices.Equal(dirs, modules) {
		t.Errorf("cmd/wasm holds %v, the tools use %v", dirs, modules)
	}

	for _, name := range modules {
		source := parseModule(t, name)
		if source.abiName != name {
			t.Errorf("cmd/wasm/%s announces itself as %q", name, source.abiName)
		}
		if !slices.Equal(source.actions, declared[name]) {
			t.Errorf("cmd/wasm/%s registers %v, the tools declare %v", name, source.actions, declared[name])
		}
	}

	for _, tool := range All {
		// callsByModule collects what the script really calls.
		calls := map[string][]string{}
		for _, match := range callPattern.FindAllSubmatch(tool.Script, -1) {
			module, action, variable := string(match[1]), string(match[2]), string(match[3])
			if variable != "" {
				// The action is passed in a variable: every action of the
				// module that appears as a string in the script counts.
				for _, candidate := range declared[module] {
					if bytes.Contains(tool.Script, []byte("'"+candidate+"'")) {
						calls[module] = append(calls[module], candidate)
					}
				}
				continue
			}
			calls[module] = append(calls[module], action)
		}
		if strings.Count(string(tool.Script), "callWasm(") != len(callPattern.FindAllIndex(tool.Script, -1)) {
			t.Errorf("tool %q: a callWasm call does not name its module as a plain string", tool.Slug)
		}

		want := map[string][]string{}
		for _, module := range tool.Modules {
			want[module.Name] = slices.Sorted(slices.Values(module.Actions))
		}
		for module := range calls {
			slices.Sort(calls[module])
			calls[module] = slices.Compact(calls[module])
		}
		if len(calls) != len(want) {
			t.Errorf("tool %q: the script calls modules %v, the tool declares %v", tool.Slug, calls, want)
		}
		for module, actions := range want {
			if !slices.Equal(calls[module], actions) {
				t.Errorf("tool %q: the script calls %v of %s, the tool declares %v", tool.Slug, calls[module], module, actions)
			}
		}
	}
}

// thirdParty names the engines allowed to import code that is not in the
// standard library, and which packages each may import: the archive codecs for
// pkg/tools/archive, the hash algorithms the standard library lacks for
// pkg/tools/checksum, the pure-Go image codecs for pkg/tools/imagecompress, and the
// AEAD/KDF packages for pkg/tools/envelope/v2.
// cmd/build has tests that check the same from the other side: nothing else
// may import them either, and no other WebAssembly module may carry them.
var thirdParty = map[string][]string{
	"pkg/tools/archive": {
		"github.com/andybalholm/brotli",
		"github.com/bodgit/sevenzip",
		"github.com/dsnet/compress/bzip2",
		"github.com/klauspost/compress/zstd",
		"github.com/nwaples/rardecode/v2",
		"github.com/pierrec/lz4/v4",
		"github.com/ulikunitz/xz",
		"github.com/yeka/zip",
	},
	"pkg/tools/checksum": {
		"github.com/cespare/xxhash/v2",
		"golang.org/x/crypto/blake2b",
		"golang.org/x/crypto/blake2s",
		"golang.org/x/crypto/ripemd160",
		"lukechampine.com/blake3",
	},
	"pkg/tools/imagecompress": {
		"golang.org/x/image/bmp",
		"golang.org/x/image/tiff",
		"golang.org/x/image/webp",
	},
	"pkg/tools/envelope/v2": {
		"golang.org/x/crypto/argon2",
		"golang.org/x/crypto/chacha20poly1305",
		"golang.org/x/crypto/scrypt",
	},
	"pkg/tools/passhash": {
		"golang.org/x/crypto/argon2",
		"golang.org/x/crypto/bcrypt",
	},
}

// The engines must stay free of the browser (no syscall/js) and of third-party
// code, so that they can be tested natively and reused outside the site; the
// audited pure-Go codecs and hash/crypto modules above are the only exceptions,
// each scoped to its own engine.
func TestEnginesImportOnlyTheStandardLibrary(t *testing.T) {
	checked := 0
	err := filepath.WalkDir(filepath.Join(root, "pkg"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		engine := filepath.ToSlash(filepath.Dir(strings.TrimPrefix(path, root+string(filepath.Separator))))
		for _, spec := range file.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			first, _, _ := strings.Cut(imported, "/")
			switch {
			case imported == "syscall/js":
				t.Errorf("%s imports syscall/js", path)
			case strings.HasPrefix(imported, modulePath+"/pkg/"):
				// One engine may build on another.
			case slices.Contains(thirdParty[engine], imported):
				// An audited module scoped to this engine.
			case strings.Contains(first, "."):
				t.Errorf("%s imports %s, which this engine may not import", path, imported)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 20 {
		t.Errorf("only %d files under pkg were checked", checked)
	}
}

var (
	idPattern        = regexp.MustCompile(` id="([^"]*)"`)
	referencePattern = regexp.MustCompile(` (?:for|aria-controls|aria-labelledby|aria-describedby|data-copy-target)="([^"]*)"`)
	selectorPattern  = regexp.MustCompile(`\$\$?\('#([A-Za-z0-9_-]+)`)
	inlinePattern    = regexp.MustCompile(`(?i)<script|<style|\sstyle\s*=|\son[a-z]+\s*=|javascript:`)
	unsafeScript     = regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function\(|\.style\.|\.style\s*=|setAttribute\('style'|cssText|srcdoc`)
)

// The site is served under a content security policy that allows neither
// inline styles nor inline scripts, and scripts must never turn text into
// markup. Pages and scripts are held to that here, before a browser is.
func TestPagesAndScriptsAreSafe(t *testing.T) {
	for _, tool := range All {
		var buf bytes.Buffer
		if err := tool.Page().Render(&buf); err != nil {
			t.Fatal(err)
		}
		page := buf.String()
		if found := inlinePattern.FindString(page); found != "" {
			t.Errorf("tool %q: the page contains %q", tool.Slug, found)
		}
		if found := unsafeScript.Find(tool.Script); found != nil {
			t.Errorf("tool %q: the script uses %q", tool.Slug, found)
		}

		// Ids are unique, and everything that points at an id finds it.
		ids := map[string]bool{}
		for _, match := range idPattern.FindAllStringSubmatch(page, -1) {
			if ids[match[1]] {
				t.Errorf("tool %q: id %q is used twice", tool.Slug, match[1])
			}
			ids[match[1]] = true
		}
		for _, match := range referencePattern.FindAllStringSubmatch(page, -1) {
			for id := range strings.FieldsSeq(match[1]) {
				if !ids[id] {
					t.Errorf("tool %q: the page refers to id %q, which does not exist", tool.Slug, id)
				}
			}
		}
		selectors := selectorPattern.FindAllSubmatch(tool.Script, -1)
		if len(selectors) == 0 {
			t.Errorf("tool %q: the script selects nothing from its page", tool.Slug)
		}
		for _, match := range selectors {
			if !ids[string(match[1])] {
				t.Errorf("tool %q: the script selects #%s, which the page does not have", tool.Slug, match[1])
			}
		}
	}
}

// A control that the page renders and the script forgets looks fine and does
// nothing. Tabs, dropzones and buttons only work once a script has wired
// them up, so each must be: the tab group and every dropzone through the
// helper made for it, every button by being selected at all.
var dataAttributePattern = regexp.MustCompile(` data-([a-z-]+)(?:=|\s|>)`)

func TestScriptsWireUpEveryControl(t *testing.T) {
	buttonPattern := regexp.MustCompile(`<button[^>]*>`)
	for _, tool := range All {
		var buf bytes.Buffer
		if err := tool.Page().Render(&buf); err != nil {
			t.Fatal(err)
		}
		page, script := buf.String(), string(tool.Script)

		tabLists := strings.Count(page, `role="tablist"`)
		if bound := strings.Count(script, "bindTabs("); bound != tabLists {
			t.Errorf("tool %q: the page has %d tab groups and the script wires up %d", tool.Slug, tabLists, bound)
		}
		dropzones := strings.Count(page, `class="dropzone"`)
		if bound := strings.Count(script, "bindDropzone("); bound != dropzones {
			t.Errorf("tool %q: the page has %d dropzones and the script wires up %d", tool.Slug, dropzones, bound)
		}

		for _, button := range buttonPattern.FindAllString(page, -1) {
			// Tabs are wired up as a group, and copy buttons by the core
			// script, which finds them by this attribute.
			if strings.Contains(button, `role="tab"`) || strings.Contains(button, "data-copy-target=") {
				continue
			}
			// Buttons that come in numbers are wired up together, by the
			// attribute they share: [data-group-toggle].
			if attribute := dataAttributePattern.FindStringSubmatch(button); len(attribute) == 2 && strings.Contains(script, "[data-"+attribute[1]+"]") {
				continue
			}
			id := idPattern.FindStringSubmatch(button)
			if id == nil {
				t.Errorf("tool %q: the page has a button without an id, which no script can find: %s", tool.Slug, button)
				continue
			}
			if !strings.Contains(script, "'#"+id[1]+"'") && !strings.Contains(script, "'"+id[1]+"'") {
				t.Errorf("tool %q: the script never selects the button #%s", tool.Slug, id[1])
			}
		}
	}
}

// A tool's script may only fetch the data files its tool publishes.
func TestScriptsOnlyUseTheirOwnData(t *testing.T) {
	dataPattern := regexp.MustCompile(`\.data\('([^']*)'\)`)
	for _, tool := range All {
		var published []string
		for _, asset := range tool.Data {
			published = append(published, asset.Name)
		}
		var used []string
		for _, match := range dataPattern.FindAllSubmatch(tool.Script, -1) {
			used = append(used, string(match[1]))
		}
		slices.Sort(published)
		slices.Sort(used)
		if !slices.Equal(slices.Compact(used), published) {
			t.Errorf("tool %q publishes %v but its script asks for %v", tool.Slug, published, used)
		}
		if regexp.MustCompile(`\bfetch\(\s*['"]`).Match(tool.Script) || bytes.Contains(tool.Script, []byte("XMLHttpRequest")) ||
			bytes.Contains(tool.Script, []byte("sendBeacon")) || bytes.Contains(tool.Script, []byte("WebSocket")) {
			t.Errorf("tool %q: the script talks to a fixed address; tools must not send anything anywhere", tool.Slug)
		}
	}
}
