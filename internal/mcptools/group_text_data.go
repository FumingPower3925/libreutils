package mcptools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/pkg/tools/codefmt"
	"github.com/FumingPower3925/libreutils/pkg/tools/configfmt"
	"github.com/FumingPower3925/libreutils/pkg/tools/csvjson"
	"github.com/FumingPower3925/libreutils/pkg/tools/diffcheck"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsonfmt"
	"github.com/FumingPower3925/libreutils/pkg/tools/regextool"
	"github.com/FumingPower3925/libreutils/pkg/tools/sqlfmt"
	"github.com/FumingPower3925/libreutils/pkg/tools/textencode"
	"github.com/FumingPower3925/libreutils/pkg/tools/timestamp"
	"github.com/FumingPower3925/libreutils/pkg/tools/urltool"
	"github.com/FumingPower3925/libreutils/pkg/tools/uuidulid"
	"github.com/FumingPower3925/libreutils/pkg/tools/wordcount"
)

func textDataAdapters() []Adapter {
	return []Adapter{
		{
			Slug:    "json-formatter",
			Support: SupportFull,
			Example: map[string]any{"operation": "format", "text": `{"b":1,"a":2}`, "indent": "  ", "sort_keys": true},
			Ops: map[string]OpHandler{
				"format": handleJSONFormat,
				"query":  handleJSONQuery,
			},
		},
		{
			Slug:    "diff-checker",
			Support: SupportFull,
			Example: map[string]any{"operation": "unified_patch", "original": "a\nb\n", "modified": "a\nc\n"},
			Ops: map[string]OpHandler{
				"compare":       handleDiffCompare,
				"unified_patch": handleDiffUnifiedPatch,
			},
		},
		{
			Slug:    "text-encoder",
			Support: SupportFull,
			Example: map[string]any{"operation": "encode", "mode": "base64", "text": "hello"},
			Ops: map[string]OpHandler{
				"encode":      handleTextEncode,
				"decode":      handleTextDecode,
				"detect_mime": handleTextDetectMIME,
			},
		},
		{
			Slug:    "regex-tester",
			Support: SupportFull,
			Example: map[string]any{"operation": "test", "pattern": `\d+`, "flags": "g", "text": "a1 b22"},
			Ops: map[string]OpHandler{
				"test":    handleRegexTest,
				"replace": handleRegexReplace,
				"explain": handleRegexExplain,
			},
		},
		{
			Slug:    "url-parser",
			Support: SupportFull,
			Example: map[string]any{"operation": "parse", "url": "https://example.com/path?a=1&b=2#top"},
			Ops: map[string]OpHandler{
				"parse":         handleURLParse,
				"build_query":   handleURLBuildQuery,
				"encode_decode": handleURLEncodeDecode,
			},
		},
		{
			Slug:    "timestamp-converter",
			Support: SupportFull,
			Example: map[string]any{"operation": "convert", "input": "1700000000", "zone": "UTC"},
			Ops: map[string]OpHandler{
				"convert": handleTimestampConvert,
				"now":     handleTimestampNow,
			},
		},
		{
			Slug:    "uuid-ulid",
			Support: SupportFull,
			Example: map[string]any{"operation": "generate", "kind": "uuidv7", "count": 2},
			Ops: map[string]OpHandler{
				"generate": handleUUIDGenerate,
				"inspect":  handleUUIDInspect,
				"convert":  handleUUIDConvert,
			},
		},
		{
			Slug:    "word-counter",
			Support: SupportFull,
			Example: map[string]any{"text": "Hello world from LibreUtils."},
			Ops: map[string]OpHandler{
				"analyze": handleWordCountAnalyze,
			},
		},
		{
			Slug:    "csv-json",
			Support: SupportFull,
			Example: map[string]any{"operation": "to_json", "text": "name,age\nAda,36", "infer": true},
			Ops: map[string]OpHandler{
				"to_json":   handleCSVToJSON,
				"from_json": handleCSVFromJSON,
			},
		},
		{
			Slug:    "config-converter",
			Support: SupportFull,
			Example: map[string]any{"operation": "convert", "text": "a: 1\nb: true\n", "from": "yaml", "to": "json"},
			Ops: map[string]OpHandler{
				"convert": handleConfigConvert,
				"detect":  handleConfigDetect,
			},
		},
		{
			Slug:    "sql-formatter",
			Support: SupportFull,
			Example: map[string]any{"text": "select id,name from users where active=1", "dialect": "postgresql"},
			Ops: map[string]OpHandler{
				"format": handleSQLFormat,
			},
		},
		{
			Slug:    "code-formatter",
			Support: SupportFull,
			Example: map[string]any{"text": "function f(x){return x+1;}", "language": "js", "mode": "format"},
			Ops: map[string]OpHandler{
				"format": handleCodeFormat,
			},
		},
	}
}

func handleJSONFormat(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text     string  `json:"text"`
		Indent   *string `json:"indent"`
		SortKeys bool    `json:"sort_keys"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	indent := "  "
	if in.Indent != nil {
		indent = *in.Indent
	}
	res, err := jsonfmt.Process(in.Text, jsonfmt.Options{Indent: indent, SortKeys: in.SortKeys})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("text")
	}
	return mcp.SuccessResult(res)
}

func handleJSONQuery(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text     string  `json:"text"`
		Path     string  `json:"path"`
		Indent   *string `json:"indent"`
		SortKeys bool    `json:"sort_keys"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Path, "path"); err != nil {
		return mcp.CallResult{}, err
	}
	indent := "  "
	if in.Indent != nil {
		indent = *in.Indent
	}
	res, err := jsonfmt.Query(in.Text, in.Path, jsonfmt.Options{Indent: indent, SortKeys: in.SortKeys})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleDiffCompare(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Original         string `json:"original"`
		Modified         string `json:"modified"`
		IgnoreWhitespace bool   `json:"ignore_whitespace"`
		IgnoreCase       bool   `json:"ignore_case"`
		ContextLines     *int   `json:"context_lines"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	ctxLines := intOrDefault(in.ContextLines, diffcheck.DefaultContextLines)
	res := diffcheck.Compare(in.Original, in.Modified, diffcheck.Options{
		IgnoreWhitespace: in.IgnoreWhitespace,
		IgnoreCase:       in.IgnoreCase,
		ContextLines:     ctxLines,
	})
	return mcp.SuccessResult(res)
}

func handleDiffUnifiedPatch(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Original         string `json:"original"`
		Modified         string `json:"modified"`
		OldName          string `json:"old_name"`
		NewName          string `json:"new_name"`
		IgnoreWhitespace bool   `json:"ignore_whitespace"`
		IgnoreCase       bool   `json:"ignore_case"`
		ContextLines     *int   `json:"context_lines"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	patch := diffcheck.FormatUnifiedPatch(
		in.Original,
		in.Modified,
		stringOrDefault(in.OldName, "a/original"),
		stringOrDefault(in.NewName, "b/modified"),
		diffcheck.Options{
			IgnoreWhitespace: in.IgnoreWhitespace,
			IgnoreCase:       in.IgnoreCase,
			ContextLines:     intOrDefault(in.ContextLines, diffcheck.DefaultContextLines),
		},
	)
	return mcp.SuccessResult(map[string]any{"patch": patch})
}

func handleTextEncode(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Mode             string `json:"mode"`
		Text             string `json:"text"`
		Base64URLPadding bool   `json:"base64url_padding"`
		HTMLStyle        string `json:"html_style"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Mode, "mode"); err != nil {
		return mcp.CallResult{}, err
	}
	out, err := textencode.EncodeWithOptions(in.Mode, in.Text, textencode.Options{
		Base64URLPadding: in.Base64URLPadding,
		HTMLStyle:        in.HTMLStyle,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"mode":   in.Mode,
		"output": out,
		"modes":  textencode.Modes(),
	})
}

func handleTextDecode(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Mode string `json:"mode"`
		Text string `json:"text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Mode, "mode"); err != nil {
		return mcp.CallResult{}, err
	}
	out, err := textencode.Decode(in.Mode, in.Text)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{"mode": in.Mode, "output": out})
}

func handleTextDetectMIME(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	mimeType, ext := textencode.DetectMIME(data)
	return mcp.SuccessResult(map[string]any{
		"mime":      mimeType,
		"extension": ext,
		"bytes":     len(data),
	})
}

func handleRegexTest(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Pattern string `json:"pattern"`
		Flags   string `json:"flags"`
		Text    string `json:"text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireString(in.Pattern, "pattern"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := regextool.Test(in.Pattern, in.Flags, in.Text)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleRegexReplace(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Pattern  string `json:"pattern"`
		Flags    string `json:"flags"`
		Text     string `json:"text"`
		Template string `json:"template"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireString(in.Pattern, "pattern"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := regextool.Replace(in.Pattern, in.Flags, in.Text, in.Template)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleRegexExplain(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Pattern string `json:"pattern"`
		Flags   string `json:"flags"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireString(in.Pattern, "pattern"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := regextool.Explain(in.Pattern, in.Flags)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleURLParse(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		URL string `json:"url"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.URL, "url"); err != nil {
		return mcp.CallResult{}, err
	}
	u, err := urltool.Parse(in.URL)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("url")
	}
	return mcp.SuccessResult(map[string]any{
		"url":           u,
		"normalized":    u.String(),
		"origin":        u.Origin(),
		"path_segments": u.PathSegments(),
		"warnings":      u.Warnings(),
	})
}

func handleURLBuildQuery(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Params       []urltool.Param `json:"params"`
		PlusForSpace bool            `json:"plus_for_space"`
		Reencode     bool            `json:"reencode"`
		Sort         bool            `json:"sort"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	params := in.Params
	if in.Sort {
		params = urltool.SortParams(params)
	}
	query := urltool.BuildQuery(params, urltool.QueryOptions{
		PlusForSpace: in.PlusForSpace,
		Reencode:     in.Reencode,
	})
	return mcp.SuccessResult(map[string]any{
		"query":       query,
		"params_json": urltool.ParamsJSON(params),
	})
}

func handleURLEncodeDecode(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Action string `json:"action"`
		Text   string `json:"text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	switch in.Action {
	case "encode_uri":
		return mcp.SuccessResult(map[string]any{"output": urltool.EncodeURI(in.Text)})
	case "encode_component":
		return mcp.SuccessResult(map[string]any{"output": urltool.EncodeURIComponent(in.Text)})
	case "encode_form":
		return mcp.SuccessResult(map[string]any{"output": urltool.EncodeForm(in.Text)})
	case "decode":
		v, clean := urltool.Decode(in.Text)
		return mcp.SuccessResult(map[string]any{"output": v, "clean": clean})
	case "decode_form":
		v, clean := urltool.DecodeForm(in.Text)
		return mcp.SuccessResult(map[string]any{"output": v, "clean": clean})
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown action %q", in.Action)).WithPath("action")
	}
}

func handleTimestampConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Input string   `json:"input"`
		Unit  string   `json:"unit"`
		Zone  string   `json:"zone"`
		Zones []string `json:"zones"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Input, "input"); err != nil {
		return mcp.CallResult{}, err
	}
	refZone := timestamp.UTC
	if in.Zone != "" {
		z, err := timestamp.ParseZone(in.Zone)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("zone")
		}
		refZone = z
	}
	parsed, err := timestamp.Parse(in.Input, timestamp.Options{
		Unit: timestamp.Unit(in.Unit),
		Zone: refZone,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("input")
	}
	return buildTimestampResult(parsed.Instant, refZone, in.Zones, &parsed)
}

func handleTimestampNow(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Zone  string   `json:"zone"`
		Zones []string `json:"zones"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	refZone := timestamp.UTC
	if in.Zone != "" {
		z, err := timestamp.ParseZone(in.Zone)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("zone")
		}
		refZone = z
	}
	now := timestamp.InstantOf(time.Now().UTC())
	return buildTimestampResult(now, refZone, in.Zones, nil)
}

func buildTimestampResult(at timestamp.Instant, refZone timestamp.Zone, extraZones []string, parsed *timestamp.Parsed) (mcp.CallResult, error) {
	now := timestamp.InstantOf(time.Now().UTC())
	desc := timestamp.Describe(at, refZone, now)
	rows := make([]timestamp.ZoneRow, 0, len(extraZones))
	for _, zName := range extraZones {
		z, err := timestamp.ParseZone(zName)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("invalid zone %q: %v", zName, err)).WithPath("zones")
		}
		rows = append(rows, timestamp.Row(at, z, refZone))
	}
	out := map[string]any{
		"description": desc,
		"epoch_s":     timestamp.FormatEpoch(at, timestamp.Unit("s")),
		"epoch_ms":    timestamp.FormatEpoch(at, timestamp.Unit("ms")),
		"relative":    timestamp.Relative(at, now),
	}
	if parsed != nil {
		out["parsed"] = parsed
	}
	if len(rows) > 0 {
		out["zones"] = rows
	}
	return mcp.SuccessResult(out)
}

func handleUUIDGenerate(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Kind         string `json:"kind"`
		Count        int    `json:"count"`
		Namespace    string `json:"namespace"`
		Name         string `json:"name"`
		Style        string `json:"style"`
		Uppercase    bool   `json:"uppercase"`
		ExportFormat string `json:"export_format"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	kind := stringOrDefault(strings.ToLower(in.Kind), "uuidv4")
	count := in.Count
	if count <= 0 {
		count = 1
	}
	if count > 1000 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("count must be between 1 and 1000").WithPath("count")
	}
	style := stringOrDefault(in.Style, uuidulid.StylePlain)
	gen := uuidulid.NewGenerator()

	items := make([]string, 0, count)
	for range count {
		var b uuidulid.Bytes
		var err error
		switch kind {
		case "uuidv4":
			b, err = gen.V4()
		case "uuidv7":
			b, err = gen.V7()
		case "ulid":
			b, err = gen.ULID()
		case "uuidv3", "uuidv5":
			ns, nsErr := resolveUUIDNamespace(in.Namespace)
			if nsErr != nil {
				return mcp.CallResult{}, nsErr
			}
			if kind == "uuidv3" {
				b = uuidulid.GenerateV3(ns, in.Name)
			} else {
				b = uuidulid.GenerateV5(ns, in.Name)
			}
		default:
			return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unsupported kind %q", kind)).WithPath("kind")
		}
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInternal(err.Error())
		}
		if kind == "ulid" {
			items = append(items, uuidulid.FormatULID(b))
		} else {
			s, fmtErr := uuidulid.FormatUUID(b, uuidulid.FormatOptions{Style: style, Uppercase: in.Uppercase})
			if fmtErr != nil {
				return mcp.CallResult{}, mcp.ErrInvalidInput(fmtErr.Error())
			}
			items = append(items, s)
		}
	}

	res := map[string]any{
		"kind":  kind,
		"items": items,
	}
	if in.ExportFormat != "" {
		formatted, err := uuidulid.FormatBatch(items, in.ExportFormat)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("export_format")
		}
		res["formatted"] = formatted
	}
	return mcp.SuccessResult(res)
}

func resolveUUIDNamespace(raw string) (uuidulid.Bytes, error) {
	if strings.TrimSpace(raw) == "" {
		return uuidulid.Bytes{}, mcp.ErrInvalidInput("namespace is required for uuidv3/uuidv5").WithPath("namespace")
	}
	trimmed := strings.TrimSpace(raw)
	for _, ns := range uuidulid.Namespaces() {
		if strings.EqualFold(ns.ID, trimmed) || strings.EqualFold(ns.Label, trimmed) {
			return ns.Bytes, nil
		}
	}
	b, _, err := uuidulid.ParseUUID(raw)
	if err != nil {
		return uuidulid.Bytes{}, mcp.ErrInvalidInput("invalid namespace UUID: " + err.Error()).WithPath("namespace")
	}
	return b, nil
}

func handleUUIDInspect(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Input string `json:"input"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	info, err := uuidulid.Inspect(in.Input)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("input")
	}
	return mcp.SuccessResult(info)
}

func handleUUIDConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Input string `json:"input"`
		To    string `json:"to"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	switch strings.ToLower(in.To) {
	case "ulid":
		out, err := uuidulid.UUIDToULID(in.Input)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("input")
		}
		return mcp.SuccessResult(map[string]any{"output": out, "format": "ulid"})
	case "uuid":
		out, err := uuidulid.ULIDToUUID(in.Input)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("input")
		}
		return mcp.SuccessResult(map[string]any{"output": out, "format": "uuid"})
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput("to must be \"uuid\" or \"ulid\"").WithPath("to")
	}
}

func handleWordCountAnalyze(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text         string `json:"text"`
		IgnoreCommon *bool  `json:"ignore_common"`
		TopLimit     *int   `json:"top_limit"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	topLimit := intOrDefault(in.TopLimit, 10)
	if topLimit < 0 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("top_limit must be non-negative").WithPath("top_limit")
	}
	stats := wordcount.Analyze(in.Text)
	kw := wordcount.TopWords(in.Text, boolOrDefaultTrue(in.IgnoreCommon), topLimit)
	return mcp.SuccessResult(map[string]any{
		"stats":    stats,
		"summary":  wordcount.Summary(stats),
		"keywords": kw,
	})
}

func handleCSVToJSON(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text      string `json:"text"`
		Delimiter string `json:"delimiter"`
		Header    *bool  `json:"header"`
		Infer     bool   `json:"infer"`
		Pretty    *bool  `json:"pretty"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	delim, err := parseSingleRune(in.Delimiter)
	if err != nil {
		return mcp.CallResult{}, err
	}
	out, tbl, err := csvjson.ToJSON(in.Text, csvjson.Options{
		Delimiter: delim,
		Header:    boolOrDefaultTrue(in.Header),
		Infer:     in.Infer,
		Pretty:    boolOrDefaultTrue(in.Pretty),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"json":      out,
		"delimiter": string(csvjson.DetectDelimiter(in.Text)),
		"columns":   tbl.Columns(),
	})
}

func handleCSVFromJSON(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text      string `json:"text"`
		Delimiter string `json:"delimiter"`
		Header    *bool  `json:"header"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	delim, err := parseSingleRune(in.Delimiter)
	if err != nil {
		return mcp.CallResult{}, err
	}
	out, err := csvjson.FromJSON(in.Text, csvjson.Options{
		Delimiter: delim,
		Header:    boolOrDefaultTrue(in.Header),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{"csv": out})
}

func handleConfigConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text   string `json:"text"`
		From   string `json:"from"`
		To     string `json:"to"`
		Pretty *bool  `json:"pretty"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.To, "to"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := configfmt.Convert(in.Text, stringOrDefault(in.From, configfmt.FormatAuto), in.To, configfmt.Options{
		Pretty: boolOrDefaultTrue(in.Pretty),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"from":   res.From,
		"to":     in.To,
		"output": res.Output,
	})
}

func handleConfigDetect(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{"format": configfmt.Detect(in.Text)})
}

func handleSQLFormat(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text        string `json:"text"`
		Dialect     string `json:"dialect"`
		Mode        string `json:"mode"`
		KeywordCase string `json:"keyword_case"`
		Indent      string `json:"indent"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.Text) > sqlfmt.MaxInputBytes {
		return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("SQL input exceeds %d byte limit", sqlfmt.MaxInputBytes))
	}
	res, err := sqlfmt.Process(in.Text, sqlfmt.Options{
		Dialect:     stringOrDefault(in.Dialect, "standard"),
		Mode:        stringOrDefault(in.Mode, "format"),
		KeywordCase: stringOrDefault(in.KeywordCase, "upper"),
		Indent:      stringOrDefault(in.Indent, "2"),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleCodeFormat(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text     string `json:"text"`
		Language string `json:"language"`
		Mode     string `json:"mode"`
		Indent   string `json:"indent"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Language, "language"); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.Text) > codefmt.MaxInputBytes {
		return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("code input exceeds %d byte limit", codefmt.MaxInputBytes))
	}
	lang := strings.ToLower(strings.TrimSpace(in.Language))
	switch lang {
	case "js", "css", "html":
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unsupported language %q (valid: js, css, html)", in.Language)).WithPath("language")
	}
	mode := stringOrDefault(strings.ToLower(in.Mode), "beautify")
	if mode == "format" {
		mode = "beautify"
	}
	res, err := codefmt.Process(in.Text, codefmt.Options{
		Language: lang,
		Mode:     mode,
		Indent:   stringOrDefault(in.Indent, "2"),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}
