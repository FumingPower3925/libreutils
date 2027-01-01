//go:build e2e

package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// mockModelContext injects a spec-faithful document.modelContext mock before
// any page script executes, recording registered tools and honoring AbortSignal.
const mockModelContext = `(() => {
  const registered = new Map();
  window.__webmcp = {
    registered,
    names: () => Array.from(registered.keys()),
    get: (name) => registered.get(name),
    exec: async (name, args) => {
      const tool = registered.get(name);
      if (!tool) throw new Error('tool not registered: ' + name);
      return await tool.execute(args);
    },
  };
  document.modelContext = {
    registerTool(def, opts) {
      if (!def || typeof def.name !== 'string' || !def.description) return;
      if (registered.has(def.name)) return;
      registered.set(def.name, def);
      opts?.signal?.addEventListener('abort', () => {
        if (registered.get(def.name) === def) registered.delete(def.name);
      }, { once: true });
    },
    getTools() {
      return Array.from(registered.values());
    },
  };
})();`

// mockToolManager injects the W3C window.toolManager draft API shape to verify
// the dual-spec adapter's naturalLanguageProperties and effectHint mapping.
const mockToolManager = `(() => {
  const registered = new Map();
  window.__toolManager = {
    registered,
    list: () => Array.from(registered.values()).map((d) => ({
      name: d.name,
      title: d.naturalLanguageProperties?.title,
      description: d.naturalLanguageProperties?.description,
      effectHint: d.effectHint,
    })),
    exec: async (name, args) => {
      const tool = registered.get(name);
      if (!tool) throw new Error('tool not registered: ' + name);
      return await tool.execute(args);
    },
  };
  window.toolManager = {
    registerTool(def, opts) {
      registered.set(def.name, def);
      opts?.signal?.addEventListener('abort', () => {
        if (registered.get(def.name) === def) registered.delete(def.name);
      }, { once: true });
    },
  };
})();`

func TestWebMCPHomeAndToolPages(t *testing.T) {
	t.Run("home page catalog discovery and open_tool guard", func(t *testing.T) {
		p := newPage(t)
		p.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": mockModelContext})
		p.open(baseURL + "/")

		var names []string
		p.run(&names, `() => window.__webmcp.names()`)
		slices.Sort(names)
		if !slices.Equal(names, []string{"open_tool", "search_tools"}) {
			t.Fatalf("home page registered %v, want [open_tool search_tools]", names)
		}

		// search_tools({query: 'json'}) returns json-formatter.
		var searchRes struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		p.run(&searchRes, `async () => await window.__webmcp.exec('search_tools', { query: 'json' })`)
		if searchRes.IsError || len(searchRes.Content) == 0 || !strings.Contains(searchRes.Content[0].Text, `"json-formatter"`) {
			t.Fatalf("search_tools('json') = %+v", searchRes)
		}

		// search_tools({category: 'text'}) matches capitalized "Text" entries case-insensitively.
		var catRes struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		p.run(&catRes, `async () => await window.__webmcp.exec('search_tools', { category: 'text' })`)
		if catRes.IsError || len(catRes.Content) == 0 {
			t.Fatalf("search_tools({category:'text'}) failed: %+v", catRes)
		}
		var catPayload struct {
			Count int `json:"count"`
			Tools []struct {
				Slug     string `json:"slug"`
				Category string `json:"category"`
			} `json:"tools"`
		}
		if err := json.Unmarshal([]byte(catRes.Content[0].Text), &catPayload); err != nil {
			t.Fatalf("search_tools category JSON parse failed: %v", err)
		}
		if catPayload.Count == 0 || len(catPayload.Tools) == 0 {
			t.Fatalf("search_tools({category:'text'}) returned 0 tools: %s", catRes.Content[0].Text)
		}
		for _, item := range catPayload.Tools {
			if !strings.EqualFold(item.Category, "text") {
				t.Errorf("search_tools({category:'text'}) returned non-text tool %q with category %q", item.Slug, item.Category)
			}
		}

		// open_tool rejects unknown slugs with isError:true without navigating.
		var badOpen struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		p.run(&badOpen, `async () => await window.__webmcp.exec('open_tool', { slug: 'does-not-exist' })`)
		if !badOpen.IsError {
			t.Fatalf("open_tool('does-not-exist') expected isError:true, got %+v", badOpen)
		}
		var href string
		p.run(&href, `() => location.pathname`)
		if href != "/" {
			t.Fatalf("invalid open_tool navigated to %q", href)
		}
	})

	t.Run("Group A tool pages register ops, execute, validate errors, and honor pagehide/pageshow", func(t *testing.T) {
		p := newPage(t)
		p.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": mockModelContext})

		checks := []struct {
			slug       string
			wantOps    []string
			execOp     string
			execArgs   map[string]any
			wantSubstr string
			badOp      string
			badArgs    map[string]any
		}{
			{
				slug:       "json-formatter",
				wantOps:    []string{"format", "open_tool", "query", "search_tools"},
				execOp:     "format",
				execArgs:   map[string]any{"text": `{"b":1,"a":2}`, "sort_keys": true, "indent": ""},
				wantSubstr: `\"a\":2,\"b\":1`,
				badOp:      "query",
				badArgs:    map[string]any{"text": `{}`}, // missing required path
			},
			{
				slug:       "word-counter",
				wantOps:    []string{"analyze", "open_tool", "search_tools"},
				execOp:     "analyze",
				execArgs:   map[string]any{"text": "one two three"},
				wantSubstr: `"words":3`,
				badOp:      "analyze",
				badArgs:    map[string]any{}, // missing required text
			},
			{
				slug:       "text-encoder",
				wantOps:    []string{"decode", "detect_mime", "encode", "open_tool", "search_tools"},
				execOp:     "encode",
				execArgs:   map[string]any{"mode": "base64", "text": "hello"},
				wantSubstr: `"aGVsbG8="`,
				badOp:      "decode",
				badArgs:    map[string]any{"mode": "base64", "text": "!!!bad!!!"},
			},
			{
				slug:       "jwt-inspector",
				wantOps:    []string{"decode", "open_tool", "search_tools", "sign", "verify"},
				execOp:     "sign",
				execArgs:   map[string]any{"algorithm": "HS256", "payload": `{"sub":"42"}`, "password": "secret"},
				wantSubstr: `"algorithm":"HS256"`,
				badOp:      "decode",
				badArgs:    map[string]any{}, // missing required token
			},
			{
				slug:       "csv-json",
				wantOps:    []string{"from_json", "open_tool", "search_tools", "to_json"},
				execOp:     "to_json",
				execArgs:   map[string]any{"text": "k,v\na,1", "infer": true},
				wantSubstr: `\"k\": \"a\"`,
				badOp:      "from_json",
				badArgs:    map[string]any{"text": "{bad"},
			},
		}

		for _, tc := range checks {
			p.open(baseURL + "/tools/" + tc.slug + "/")
			var names []string
			p.run(&names, `() => window.__webmcp.names()`)
			slices.Sort(names)
			if !slices.Equal(names, tc.wantOps) {
				t.Errorf("%s registered %v, want %v", tc.slug, names, tc.wantOps)
			}

			var okRes struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			}
			p.run(&okRes, `async (op, args) => await window.__webmcp.exec(op, args)`, tc.execOp, tc.execArgs)
			if okRes.IsError || len(okRes.Content) == 0 || !strings.Contains(okRes.Content[0].Text, tc.wantSubstr) {
				t.Errorf("%s.%s(%v) = %+v, want substring %q", tc.slug, tc.execOp, tc.execArgs, okRes, tc.wantSubstr)
			}

			var errRes struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			}
			p.run(&errRes, `async (op, args) => await window.__webmcp.exec(op, args)`, tc.badOp, tc.badArgs)
			if !errRes.IsError {
				t.Errorf("%s.%s(%v) expected isError:true, got %+v", tc.slug, tc.badOp, tc.badArgs, errRes)
			}
			if len(errRes.Content) > 0 {
				var parsed map[string]any
				if err := json.Unmarshal([]byte(errRes.Content[0].Text), &parsed); err != nil {
					t.Errorf("%s error text is not JSON: %q", tc.slug, errRes.Content[0].Text)
				}
			}
		}

		// Verify pagehide aborts all registrations and persisted pageshow restores them.
		var afterHide []string
		p.run(&afterHide, `() => {
			window.dispatchEvent(new Event('pagehide'));
			return window.__webmcp.names();
		}`)
		if len(afterHide) != 0 {
			t.Errorf("after pagehide, tools still registered: %v", afterHide)
		}

		var afterShow []string
		p.run(&afterShow, `() => {
			const ev = new Event('pageshow');
			Object.defineProperty(ev, 'persisted', { value: true });
			window.dispatchEvent(ev);
			return window.__webmcp.names();
		}`)
		slices.Sort(afterShow)
		if !slices.Equal(afterShow, []string{"from_json", "open_tool", "search_tools", "to_json"}) {
			t.Errorf("after persisted pageshow, tools = %v, want csv-json ops restored", afterShow)
		}
	})

	t.Run("window.toolManager W3C draft shape works", func(t *testing.T) {
		p := newPage(t)
		p.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": mockToolManager})
		p.open(baseURL + "/tools/word-counter/")

		var listed []struct {
			Name        string `json:"name"`
			Title       string `json:"title"`
			Description string `json:"description"`
			EffectHint  string `json:"effectHint"`
		}
		p.run(&listed, `() => window.__toolManager.list()`)
		byName := map[string]string{}
		for _, item := range listed {
			if item.Title == "" || item.Description == "" {
				t.Errorf("toolManager entry %q missing naturalLanguageProperties: %+v", item.Name, item)
			}
			byName[item.Name] = item.EffectHint
		}
		if byName["analyze"] != "read-only" || byName["search_tools"] != "read-only" || byName["open_tool"] != "mutating" {
			t.Errorf("toolManager effectHints = %v", byName)
		}
	})

	t.Run("file tool page exposes only catalog discovery tools", func(t *testing.T) {
		p := newPage(t)
		p.cmd("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": mockModelContext})
		p.open(baseURL + "/tools/archive-manager/")

		var names []string
		p.run(&names, `() => window.__webmcp.names()`)
		slices.Sort(names)
		if !slices.Equal(names, []string{"open_tool", "search_tools"}) {
			t.Fatalf("file tool page registered %v, want [open_tool search_tools]", names)
		}
	})

	t.Run("page without WebMCP host loads cleanly with zero errors", func(t *testing.T) {
		p := newPage(t)
		p.open(baseURL + "/tools/json-formatter/")
		var hasHost bool
		p.run(&hasHost, `() => Boolean(document.modelContext || window.toolManager || navigator.modelContext)`)
		if hasHost {
			t.Skip("browser has native WebMCP enabled by default")
		}
	})
}
