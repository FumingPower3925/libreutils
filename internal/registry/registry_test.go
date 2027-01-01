package registry

import (
	"strings"
	"testing"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"
)

func validTool() Tool {
	return Tool{
		Slug:        "sample-tool",
		Name:        "Sample Tool",
		Description: "A sample tool that exists only to exercise the checks of the registry.",
		Category:    CategoryText,
		Engine:      EngineJavaScript,
		Keywords:    []string{"sample", "test"},
		Page:        func() g.Node { return h.Div(g.Text("workspace")) },
		Script:      []byte("export function init(lu) {}\n"),
	}
}

func TestValidToolPasses(t *testing.T) {
	if err := validTool().Validate(); err != nil {
		t.Fatalf("a valid tool was rejected: %v", err)
	}
	wasm := validTool()
	wasm.Engine = EngineWASM
	wasm.Modules = []WASMModule{{Name: "sample-module", Actions: []string{"run", "runAll"}}}
	wasm.Script = []byte("const x = 1;\nexport async function init(lu) {}\n")
	wasm.Data = []DataAsset{{Name: "word-list.txt", Data: []byte("a\n")}}
	if err := wasm.Validate(); err != nil {
		t.Fatalf("a valid WebAssembly tool was rejected: %v", err)
	}
}

func TestToolValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*Tool)
		want   string
	}{
		"slug with upper case":    {func(t *Tool) { t.Slug = "Sample" }, "slug must be"},
		"slug with double dash":   {func(t *Tool) { t.Slug = "a--b" }, "slug must be"},
		"slug with trailing dash": {func(t *Tool) { t.Slug = "a-" }, "slug must be"},
		"slug with slash":         {func(t *Tool) { t.Slug = "a/b" }, "slug must be"},
		"empty slug":              {func(t *Tool) { t.Slug = "" }, "slug must be"},
		"empty name":              {func(t *Tool) { t.Name = " " }, "name is empty"},
		"short description":       {func(t *Tool) { t.Description = "Too short." }, "description has 10 characters"},
		"long description":        {func(t *Tool) { t.Description = strings.Repeat("x", 161) }, "description has 161 characters"},
		"unknown category":        {func(t *Tool) { t.Category = "misc" }, `unknown category "misc"`},
		"unknown engine":          {func(t *Tool) { t.Engine = "magic" }, `unknown engine "magic"`},
		"no keywords":             {func(t *Tool) { t.Keywords = nil }, "no keywords"},
		"keyword not lower case":  {func(t *Tool) { t.Keywords = []string{"EXIF"} }, "keyword"},
		"module without engine":   {func(t *Tool) { t.Modules = []WASMModule{{Name: "m", Actions: []string{"run"}}} }, "does not match"},
		"engine without module":   {func(t *Tool) { t.Engine = EngineWASM }, "does not match"},
		"bad module name": {func(t *Tool) {
			t.Engine, t.Modules = EngineWASM, []WASMModule{{Name: "Bad_Name", Actions: []string{"run"}}}
		}, "invalid module name"},
		"module twice": {func(t *Tool) {
			t.Engine, t.Modules = EngineWASM, []WASMModule{{Name: "m", Actions: []string{"run"}}, {Name: "m", Actions: []string{"run"}}}
		}, "listed twice"},
		"module without actions": {func(t *Tool) {
			t.Engine, t.Modules = EngineWASM, []WASMModule{{Name: "m"}}
		}, "lists no actions"},
		"bad action name": {func(t *Tool) {
			t.Engine, t.Modules = EngineWASM, []WASMModule{{Name: "m", Actions: []string{"do-it"}}}
		}, "invalid action name"},
		"action twice": {func(t *Tool) {
			t.Engine, t.Modules = EngineWASM, []WASMModule{{Name: "m", Actions: []string{"run", "run"}}}
		}, `lists action "run" twice`},
		"no page":             {func(t *Tool) { t.Page = nil }, "no page"},
		"nil page":            {func(t *Tool) { t.Page = func() g.Node { return nil } }, "page is nil"},
		"empty page":          {func(t *Tool) { t.Page = func() g.Node { return g.Text("  ") } }, "page is empty"},
		"no script":           {func(t *Tool) { t.Script = []byte(" \n") }, "no script"},
		"script without init": {func(t *Tool) { t.Script = []byte("function init(lu) {}\n") }, "does not export init"},
		"bad data name":       {func(t *Tool) { t.Data = []DataAsset{{Name: "../x.txt", Data: []byte("x")}} }, "invalid data asset name"},
		"data twice": {func(t *Tool) {
			t.Data = []DataAsset{{Name: "a.txt", Data: []byte("x")}, {Name: "a.txt", Data: []byte("x")}}
		}, "listed twice"},
		"empty data": {func(t *Tool) { t.Data = []DataAsset{{Name: "a.txt"}} }, "is empty"},
	} {
		tool := validTool()
		tc.change(&tool)
		err := tool.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, tc.want)
		}
	}
}

func TestDescriptionLengthCountsCharacters(t *testing.T) {
	tool := validTool()
	tool.Description = strings.Repeat("é", MaxDescription)
	if err := tool.Validate(); err != nil {
		t.Errorf("%d two-byte characters were rejected: %v", MaxDescription, err)
	}
	tool.Description = strings.Repeat("é", MinDescription-1)
	if err := tool.Validate(); err == nil {
		t.Error("a description one character short was accepted")
	}
}

func TestValidateList(t *testing.T) {
	a, b := validTool(), validTool()
	a.Slug, a.Name = "alpha", "Alpha"
	b.Slug, b.Name = "beta", "Beta"

	if err := Validate([]Tool{a, b}); err != nil {
		t.Fatalf("a valid list was rejected: %v", err)
	}
	if err := Validate(nil); err == nil {
		t.Error("an empty list was accepted")
	}
	// The order of the catalog is the order it is given in.
	if err := Validate([]Tool{b, a}); err != nil {
		t.Errorf("a list in its own order was rejected: %v", err)
	}
	if err := Validate([]Tool{a, a}); err == nil || !strings.Contains(err.Error(), `slug "alpha" is used twice`) {
		t.Errorf("duplicate slug: %v", err)
	}
	sameName := b
	sameName.Name = a.Name
	if err := Validate([]Tool{a, sameName}); err == nil || !strings.Contains(err.Error(), `name "Alpha" is used twice`) {
		t.Errorf("duplicate name: %v", err)
	}
	broken := b
	broken.Category = "nope"
	if err := Validate([]Tool{a, broken}); err == nil || !strings.Contains(err.Error(), `tool "beta"`) {
		t.Errorf("an invalid tool inside a list: %v", err)
	}
}

func TestCategoriesAndEngines(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Categories() {
		if !c.Valid() || c.Label() == "" || !ValidSlug(string(c)) || seen[c.Label()] {
			t.Errorf("category %q: valid=%v label=%q", c, c.Valid(), c.Label())
		}
		seen[c.Label()] = true
	}
	if len(Categories()) != len(categoryLabels) {
		t.Errorf("Categories() lists %d of %d categories", len(Categories()), len(categoryLabels))
	}
	if Category("").Valid() || Category("all").Valid() {
		t.Error("an undefined category is reported as valid")
	}
	for e, label := range engineLabels {
		if !e.Valid() || e.Label() != label || label == "" {
			t.Errorf("engine %q", e)
		}
		// The engine label may only mention WebAssembly when a module is loaded.
		if strings.Contains(label, "WebAssembly") != e.UsesWASM() {
			t.Errorf("engine %q is labelled %q but UsesWASM() = %v", e, label, e.UsesWASM())
		}
	}
	if Engine("").Valid() {
		t.Error("the empty engine is reported as valid")
	}
}

func TestModulesAndActions(t *testing.T) {
	a, b := validTool(), validTool()
	a.Modules = []WASMModule{{Name: "zeta", Actions: []string{"run"}}, {Name: "alpha", Actions: []string{"list", "extract"}}}
	b.Modules = []WASMModule{{Name: "alpha", Actions: []string{"create", "list"}}}

	if got := strings.Join(Modules([]Tool{a, b}), ","); got != "alpha,zeta" {
		t.Errorf("Modules = %q", got)
	}
	actions := Actions([]Tool{a, b})
	if got := strings.Join(actions["alpha"], ","); got != "create,extract,list" {
		t.Errorf("Actions[alpha] = %q", got)
	}
	if got := strings.Join(actions["zeta"], ","); got != "run" || len(actions) != 2 {
		t.Errorf("Actions = %v", actions)
	}
	if len(Modules(nil)) != 0 {
		t.Error("Modules(nil) is not empty")
	}
}

func TestToolHelpers(t *testing.T) {
	tool := validTool()
	if tool.Path() != "/tools/sample-tool/" {
		t.Errorf("Path = %q", tool.Path())
	}
	if tool.MCPName() != "sample_tool" {
		t.Errorf("MCPName = %q, want sample_tool", tool.MCPName())
	}
	search := tool.SearchText()
	for _, want := range []string{"sample tool", "exercise the checks", "text", "javascript", "test"} {
		if !strings.Contains(search, want) {
			t.Errorf("SearchText %q lacks %q", search, want)
		}
	}
	if search != strings.ToLower(search) {
		t.Error("SearchText is not lower-case")
	}
}

func TestOpValidation(t *testing.T) {
	validOp := Op{
		Name:        "format_text",
		Title:       "Format Text",
		Description: "Formats input text.",
		InputSchema: `{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`,
		ReadOnly:    true,
		Idempotent:  true,
	}

	tool := validTool()
	tool.Ops = []Op{validOp}
	if err := tool.Validate(); err != nil {
		t.Fatalf("valid op was rejected: %v", err)
	}

	for name, tc := range map[string]struct {
		ops  []Op
		want string
	}{
		"invalid op name": {
			ops:  []Op{{Name: "Bad-Name", Title: "T", Description: "D", InputSchema: `{"type":"object"}`}},
			want: "invalid op name",
		},
		"duplicate op": {
			ops:  []Op{validOp, validOp},
			want: `op "format_text" is listed twice`,
		},
		"empty title": {
			ops:  []Op{{Name: "run", Title: " ", Description: "D", InputSchema: `{"type":"object"}`}},
			want: "title is empty",
		},
		"empty description": {
			ops:  []Op{{Name: "run", Title: "Run", Description: "", InputSchema: `{"type":"object"}`}},
			want: "description is empty",
		},
		"long description": {
			ops:  []Op{{Name: "run", Title: "Run", Description: strings.Repeat("a", MaxOpDescription+1), InputSchema: `{"type":"object"}`}},
			want: "description has",
		},
		"read-only and writes": {
			ops:  []Op{{Name: "run", Title: "Run", Description: "D", InputSchema: `{"type":"object"}`, ReadOnly: true, Writes: true}},
			want: "cannot be both read-only and writing",
		},
		"invalid schema json": {
			ops:  []Op{{Name: "run", Title: "Run", Description: "D", InputSchema: `{bad`}},
			want: "invalid JSON input schema",
		},
		"non-object schema": {
			ops:  []Op{{Name: "run", Title: "Run", Description: "D", InputSchema: `{"type":"string"}`}},
			want: `must declare type "object"`,
		},
	} {
		tool := validTool()
		tool.Ops = tc.ops
		err := tool.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want substring %q", name, err, tc.want)
		}
	}
}
