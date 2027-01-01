// Package mcptools wires all 57 LibreUtils catalog tools to their pure-Go
// engines under pkg/tools/* and exposes them through internal/mcp.
//
// All engine imports stay strictly in this package (and cmd/libreutils-mcp),
// keeping internal/registry and internal/tools isolated from engine modules.
package mcptools

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/internal/tools"
)

// Exposure modes supported by libreutils-mcp.
const (
	ModeFull    = "full"
	ModeCompact = "compact"
)

// SupportLevel honestly declares how much of a catalog tool runs natively in Go.
type SupportLevel string

const (
	SupportFull        SupportLevel = "full"
	SupportPartial     SupportLevel = "partial"
	SupportInspectOnly SupportLevel = "inspect-only"
)

// OpHandler executes one named operation of a tool.
type OpHandler func(ctx context.Context, sb *mcp.Sandbox, args json.RawMessage) (mcp.CallResult, error)

// Adapter binds a catalog tool slug to its native support metadata and operation handlers.
type Adapter struct {
	Slug        string
	Support     SupportLevel
	NativeNotes string
	Gaps        []string
	Example     map[string]any
	Ops         map[string]OpHandler
}

// Config selects which tools and exposure mode BuildTools produces.
type Config struct {
	Mode       string
	Categories []registry.Category
	Pin        []string
}

// Catalog returns the full map of adapters keyed by catalog slug.
func Catalog() map[string]Adapter {
	out := make(map[string]Adapter, len(tools.All))
	for _, group := range [][]Adapter{
		textDataAdapters(),
		textDevAdapters(),
		designSysAdapters(),
		cryptoPrivacyAdapters(),
		nativeFileAdapters(),
		partialMediaAdapters(),
	} {
		for _, a := range group {
			out[a.Slug] = a
		}
	}
	return out
}

// BuildInstructions returns concise MCP initialize instructions describing the
// server's capabilities and offline guarantees.
func BuildInstructions(cfg Config) string {
	mode := cfg.Mode
	if mode == "" {
		mode = ModeFull
	}
	if mode == ModeCompact {
		return "LibreUtils offline tool server (no network calls, file I/O confined to --root). Compact mode: call list_tools to search tools, describe_tool to inspect schemas and native format notes, and run_tool to execute. File-writing operations refuse to overwrite existing files unless overwrite:true is passed."
	}
	return "LibreUtils offline tool server (no network calls, file I/O confined to --root). All enabled tools are registered directly; multi-operation tools take an operation parameter. File-writing operations refuse to overwrite existing files unless overwrite:true is passed. Partial media tools honestly report unsupported_in_native for browser-only codecs."
}

// BuildTools constructs the MCP tool list according to cfg.
//   - ModeFull (default): exposes one direct MCP tool per catalog entry (57 by default, or filtered by Categories).
//   - ModeCompact: exposes list_tools, describe_tool, and run_tool, plus any pinned tools directly.
func BuildTools(sb *mcp.Sandbox, cfg Config) ([]mcp.RegisteredTool, error) {
	mode := cfg.Mode
	if mode == "" {
		mode = ModeFull
	}
	if mode != ModeFull && mode != ModeCompact {
		return nil, fmt.Errorf("invalid --mode %q: want %q or %q", mode, ModeFull, ModeCompact)
	}

	adapters := Catalog()
	catFilter := make(map[registry.Category]bool, len(cfg.Categories))
	for _, c := range cfg.Categories {
		if !c.Valid() {
			return nil, fmt.Errorf("unknown category %q", c)
		}
		catFilter[c] = true
	}

	// Build active catalog slice in canonical catalog order.
	activeTools := make([]registry.Tool, 0, len(tools.All))
	bySlug := make(map[string]registry.Tool, len(tools.All))
	byMCPName := make(map[string]registry.Tool, len(tools.All))
	for _, t := range tools.All {
		if len(catFilter) > 0 && !catFilter[t.Category] {
			continue
		}
		if _, ok := adapters[t.Slug]; !ok {
			return nil, fmt.Errorf("missing MCP adapter for catalog tool %q", t.Slug)
		}
		activeTools = append(activeTools, t)
		bySlug[t.Slug] = t
		byMCPName[t.MCPName()] = t
	}

	// Validate --pin entries against the full catalog (or active subset).
	pinnedSlugs := make([]string, 0, len(cfg.Pin))
	seenPin := make(map[string]bool, len(cfg.Pin))
	for _, raw := range cfg.Pin {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		t, ok := lookupTool(name, bySlug, byMCPName)
		if !ok {
			return nil, fmt.Errorf("unknown pinned tool %q", raw)
		}
		if !seenPin[t.Slug] {
			seenPin[t.Slug] = true
			pinnedSlugs = append(pinnedSlugs, t.Slug)
		}
	}

	if mode == ModeFull {
		out := make([]mcp.RegisteredTool, 0, len(activeTools))
		for _, t := range activeTools {
			rt, err := buildDirectTool(sb, t, adapters[t.Slug])
			if err != nil {
				return nil, err
			}
			out = append(out, rt)
		}
		return out, nil
	}

	// Compact mode: 3 meta-tools + any pinned direct tools.
	out := []mcp.RegisteredTool{
		buildListToolsMeta(activeTools, adapters),
		buildDescribeToolMeta(bySlug, byMCPName, adapters),
		buildRunToolMeta(sb, bySlug, byMCPName, adapters),
	}
	for _, slug := range pinnedSlugs {
		rt, err := buildDirectTool(sb, bySlug[slug], adapters[slug])
		if err != nil {
			return nil, err
		}
		out = append(out, rt)
	}
	return out, nil
}

func lookupTool(name string, bySlug, byMCPName map[string]registry.Tool) (registry.Tool, bool) {
	q := strings.ToLower(strings.TrimSpace(name))
	if t, ok := bySlug[q]; ok {
		return t, true
	}
	if t, ok := byMCPName[q]; ok {
		return t, true
	}
	alt := strings.ReplaceAll(q, "_", "-")
	if t, ok := bySlug[alt]; ok {
		return t, true
	}
	return registry.Tool{}, false
}

func buildDirectTool(sb *mcp.Sandbox, t registry.Tool, a Adapter) (mcp.RegisteredTool, error) {
	if len(t.Ops) == 0 {
		return mcp.RegisteredTool{}, fmt.Errorf("tool %q defines no registry Ops", t.Slug)
	}
	schema, err := synthesizeToolSchema(t.Ops)
	if err != nil {
		return mcp.RegisteredTool{}, fmt.Errorf("tool %q schema synthesis: %w", t.Slug, err)
	}

	readOnly := true
	idempotent := true
	for _, op := range t.Ops {
		if !op.ReadOnly {
			readOnly = false
		}
		if !op.Idempotent {
			idempotent = false
		}
	}

	desc := t.Description
	if a.NativeNotes != "" {
		desc = desc + " " + a.NativeNotes
	}

	def := mcp.ToolDef{
		Name:        t.MCPName(),
		Description: desc,
		InputSchema: schema,
		Annotations: &mcp.ToolAnnotations{
			Title:           t.Name,
			ReadOnlyHint:    readOnly,
			DestructiveHint: false,
			IdempotentHint:  idempotent,
			OpenWorldHint:   false,
		},
	}

	handler := func(ctx context.Context, raw json.RawMessage) (mcp.CallResult, error) {
		return dispatchToolOp(ctx, sb, t, a, "", raw)
	}
	return mcp.RegisteredTool{Def: def, Handler: handler}, nil
}

func dispatchToolOp(ctx context.Context, sb *mcp.Sandbox, t registry.Tool, a Adapter, explicitOp string, raw json.RawMessage) (mcp.CallResult, error) {
	opName := strings.TrimSpace(explicitOp)
	if opName == "" {
		if len(t.Ops) == 1 {
			// Single-op tool: allow omitting operation, or verify if supplied.
			var probe struct {
				Operation string `json:"operation"`
			}
			_ = json.Unmarshal(raw, &probe)
			if probe.Operation != "" && probe.Operation != t.Ops[0].Name {
				return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown operation %q for %s; only %q is supported", probe.Operation, t.Slug, t.Ops[0].Name)).WithPath("operation")
			}
			opName = t.Ops[0].Name
		} else {
			var probe struct {
				Operation string `json:"operation"`
			}
			if err := json.Unmarshal(raw, &probe); err != nil {
				return mcp.CallResult{}, mcp.ErrInvalidInput("invalid JSON arguments: " + err.Error())
			}
			opName = strings.TrimSpace(probe.Operation)
			if opName == "" {
				names := opNames(t.Ops)
				return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("missing required parameter \"operation\" (one of: %s)", strings.Join(names, ", "))).WithPath("operation")
			}
		}
	}

	fn, ok := a.Ops[opName]
	if !ok {
		names := opNames(t.Ops)
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown operation %q for %s (valid: %s)", opName, t.Slug, strings.Join(names, ", "))).WithPath("operation")
	}
	return fn(ctx, sb, raw)
}

func opNames(ops []registry.Op) []string {
	out := make([]string, len(ops))
	for i, op := range ops {
		out[i] = op.Name
	}
	return out
}

// synthesizeToolSchema builds a single JSON Schema object for an MCP tool from
// its registry.Op list. Single-op tools emit that op's schema directly;
// multi-op tools add an "operation" enum and merge properties deterministically.
func synthesizeToolSchema(ops []registry.Op) (json.RawMessage, error) {
	if len(ops) == 1 {
		return json.RawMessage(ops[0].InputSchema), nil
	}

	mergedProps := make(map[string]any)
	enumNames := make([]string, 0, len(ops))
	summaryParts := make([]string, 0, len(ops))
	var commonRequired []string

	for i, op := range ops {
		enumNames = append(enumNames, op.Name)
		summaryParts = append(summaryParts, op.Name)

		var obj map[string]any
		if err := json.Unmarshal([]byte(op.InputSchema), &obj); err != nil {
			return nil, fmt.Errorf("op %q invalid schema: %w", op.Name, err)
		}
		if props, ok := obj["properties"].(map[string]any); ok {
			for k, v := range props {
				if _, exists := mergedProps[k]; !exists {
					mergedProps[k] = v
				}
			}
		}
		reqSet := make(map[string]bool)
		if reqRaw, ok := obj["required"].([]any); ok {
			for _, item := range reqRaw {
				if s, ok := item.(string); ok {
					reqSet[s] = true
				}
			}
		}
		if i == 0 {
			for k := range reqSet {
				commonRequired = append(commonRequired, k)
			}
			slices.Sort(commonRequired)
		} else {
			filtered := commonRequired[:0]
			for _, k := range commonRequired {
				if reqSet[k] {
					filtered = append(filtered, k)
				}
			}
			commonRequired = filtered
		}
	}

	mergedProps["operation"] = map[string]any{
		"type":        "string",
		"enum":        enumNames,
		"description": "Operation to execute: " + strings.Join(summaryParts, ", ") + ".",
	}

	required := append([]string{"operation"}, commonRequired...)
	combined := map[string]any{
		"type":       "object",
		"properties": mergedProps,
		"required":   required,
	}
	b, err := json.Marshal(combined)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

// --- Compact mode meta-tools ---

func buildListToolsMeta(active []registry.Tool, adapters map[string]Adapter) mcp.RegisteredTool {
	def := mcp.ToolDef{
		Name:        "list_tools",
		Description: "Search or browse available LibreUtils tools by category or keyword. Returns slugs, descriptions, operations, and native support status.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"category":{"type":"string","enum":["text","encryption","file","privacy","image","compression"],"description":"Optional category filter."},"query":{"type":"string","description":"Optional search query."},"limit":{"type":"integer","description":"Maximum results to return (default 57)."}}}`),
		Annotations: &mcp.ToolAnnotations{
			Title:          "List Tools",
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}
	handler := func(_ context.Context, raw json.RawMessage) (mcp.CallResult, error) {
		var in struct {
			Category string `json:"category"`
			Query    string `json:"query"`
			Limit    int    `json:"limit"`
		}
		if err := decodeArgs(raw, &in); err != nil {
			return mcp.CallResult{}, err
		}
		if in.Category != "" && !registry.Category(in.Category).Valid() {
			return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown category %q", in.Category)).WithPath("category")
		}
		limit := in.Limit
		if limit <= 0 || limit > len(active) {
			limit = len(active)
		}

		type scored struct {
			tool  registry.Tool
			score int
		}
		q := strings.ToLower(strings.TrimSpace(in.Query))
		terms := strings.Fields(q)
		var matches []scored
		for _, t := range active {
			if in.Category != "" && string(t.Category) != in.Category {
				continue
			}
			sc := scoreTool(t, q, terms)
			if len(terms) > 0 && sc <= 0 {
				continue
			}
			matches = append(matches, scored{tool: t, score: sc})
		}
		if len(terms) > 0 {
			slices.SortStableFunc(matches, func(a, b scored) int {
				return b.score - a.score
			})
		}
		if len(matches) > limit {
			matches = matches[:limit]
		}

		items := make([]map[string]any, 0, len(matches))
		var lines []string
		for _, m := range matches {
			a := adapters[m.tool.Slug]
			ops := opNames(m.tool.Ops)
			items = append(items, map[string]any{
				"slug":        m.tool.Slug,
				"mcp_name":    m.tool.MCPName(),
				"name":        m.tool.Name,
				"category":    string(m.tool.Category),
				"description": m.tool.Description,
				"support":     string(a.Support),
				"operations":  ops,
			})
			lines = append(lines, fmt.Sprintf("%s (%s, %s): %s [ops: %s]", m.tool.Slug, m.tool.Category, a.Support, m.tool.Description, strings.Join(ops, ", ")))
		}
		return mcp.SuccessTextResult(strings.Join(lines, "\n"), map[string]any{
			"count": len(items),
			"tools": items,
		}), nil
	}
	return mcp.RegisteredTool{Def: def, Handler: handler}
}

func scoreTool(t registry.Tool, query string, terms []string) int {
	if len(terms) == 0 {
		return 1
	}
	slug := strings.ToLower(t.Slug)
	name := strings.ToLower(t.Name)
	search := t.SearchText()

	total := 0
	if slug == query || t.MCPName() == query || name == query {
		total += 100
	} else if strings.HasPrefix(slug, query) || strings.HasPrefix(name, query) {
		total += 50
	}
	for _, term := range terms {
		matched := false
		if strings.Contains(slug, term) {
			total += 20
			matched = true
		}
		if strings.Contains(name, term) {
			total += 15
			matched = true
		}
		for _, kw := range t.Keywords {
			if kw == term {
				total += 12
				matched = true
				break
			}
			if strings.Contains(kw, term) {
				total += 6
				matched = true
				break
			}
		}
		if strings.Contains(search, term) {
			total += 4
			matched = true
		}
		if !matched {
			return 0
		}
	}
	return total
}

func buildDescribeToolMeta(bySlug, byMCPName map[string]registry.Tool, adapters map[string]Adapter) mcp.RegisteredTool {
	def := mcp.ToolDef{
		Name:        "describe_tool",
		Description: "Return the full JSON schemas, native support notes, gaps, and an example call for one LibreUtils tool.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"tool":{"type":"string","description":"Tool slug (e.g. json-formatter) or MCP name (e.g. json_formatter)."}},"required":["tool"]}`),
		Annotations: &mcp.ToolAnnotations{
			Title:          "Describe Tool",
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}
	handler := func(_ context.Context, raw json.RawMessage) (mcp.CallResult, error) {
		var in struct {
			Tool string `json:"tool"`
		}
		if err := decodeArgs(raw, &in); err != nil {
			return mcp.CallResult{}, err
		}
		if strings.TrimSpace(in.Tool) == "" {
			return mcp.CallResult{}, mcp.ErrInvalidInput("tool is required").WithPath("tool")
		}
		t, ok := lookupTool(in.Tool, bySlug, byMCPName)
		if !ok {
			return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown tool %q", in.Tool)).WithPath("tool")
		}
		a := adapters[t.Slug]
		ops := make([]map[string]any, 0, len(t.Ops))
		for _, op := range t.Ops {
			var parsedSchema any
			_ = json.Unmarshal([]byte(op.InputSchema), &parsedSchema)
			ops = append(ops, map[string]any{
				"name":         op.Name,
				"title":        op.Title,
				"description":  op.Description,
				"input_schema": parsedSchema,
				"read_only":    op.ReadOnly,
				"idempotent":   op.Idempotent,
				"writes":       op.Writes,
			})
		}
		res := map[string]any{
			"slug":        t.Slug,
			"mcp_name":    t.MCPName(),
			"name":        t.Name,
			"category":    string(t.Category),
			"description": t.Description,
			"support":     string(a.Support),
			"operations":  ops,
		}
		if a.NativeNotes != "" {
			res["native_notes"] = a.NativeNotes
		}
		if len(a.Gaps) > 0 {
			res["gaps"] = a.Gaps
		}
		if len(a.Example) > 0 {
			ex := make(map[string]any, len(a.Example))
			maps.Copy(ex, a.Example)
			res["example"] = ex
		}
		return mcp.SuccessResult(res)
	}
	return mcp.RegisteredTool{Def: def, Handler: handler}
}

func buildRunToolMeta(sb *mcp.Sandbox, bySlug, byMCPName map[string]registry.Tool, adapters map[string]Adapter) mcp.RegisteredTool {
	def := mcp.ToolDef{
		Name:        "run_tool",
		Description: "Execute any LibreUtils tool by slug or MCP name. Call describe_tool first to inspect required input fields.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"tool":{"type":"string","description":"Tool slug (e.g. json-formatter) or MCP name."},"operation":{"type":"string","description":"Operation name (optional when the tool has only one operation)."},"input":{"type":"object","description":"Operation input object."}},"required":["tool"]}`),
		Annotations: &mcp.ToolAnnotations{
			Title:           "Run Tool",
			ReadOnlyHint:    false,
			DestructiveHint: false,
			IdempotentHint:  false,
			OpenWorldHint:   false,
		},
	}
	handler := func(ctx context.Context, raw json.RawMessage) (mcp.CallResult, error) {
		var in struct {
			Tool      string          `json:"tool"`
			Operation string          `json:"operation"`
			Input     json.RawMessage `json:"input"`
		}
		if err := decodeArgs(raw, &in); err != nil {
			return mcp.CallResult{}, err
		}
		if strings.TrimSpace(in.Tool) == "" {
			return mcp.CallResult{}, mcp.ErrInvalidInput("tool is required").WithPath("tool")
		}
		t, ok := lookupTool(in.Tool, bySlug, byMCPName)
		if !ok {
			return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown tool %q", in.Tool)).WithPath("tool")
		}
		input := in.Input
		if len(input) == 0 || string(input) == "null" {
			input = json.RawMessage(`{}`)
		}
		return dispatchToolOp(ctx, sb, t, adapters[t.Slug], in.Operation, input)
	}
	return mcp.RegisteredTool{Def: def, Handler: handler}
}
