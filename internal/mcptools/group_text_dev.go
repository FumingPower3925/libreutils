package mcptools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/pkg/tools/asciiart"
	"github.com/FumingPower3925/libreutils/pkg/tools/bindec"
	"github.com/FumingPower3925/libreutils/pkg/tools/caseconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/crontool"
	"github.com/FumingPower3925/libreutils/pkg/tools/encodingconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/envcmp"
	"github.com/FumingPower3925/libreutils/pkg/tools/globtool"
	"github.com/FumingPower3925/libreutils/pkg/tools/htmljsx"
	"github.com/FumingPower3925/libreutils/pkg/tools/httpheaders"
	"github.com/FumingPower3925/libreutils/pkg/tools/jsontypes"
	"github.com/FumingPower3925/libreutils/pkg/tools/linetool"
	"github.com/FumingPower3925/libreutils/pkg/tools/loremgen"
	"github.com/FumingPower3925/libreutils/pkg/tools/mdtable"
	"github.com/FumingPower3925/libreutils/pkg/tools/mockdata"
	"github.com/FumingPower3925/libreutils/pkg/tools/ogmeta"
	"github.com/FumingPower3925/libreutils/pkg/tools/unicodeinfo"
)

func textDevAdapters() []Adapter {
	return []Adapter{
		{
			Slug:    "markdown-table",
			Support: SupportFull,
			Example: map[string]any{"text": "a,b\n1,2", "from": "csv", "to": "markdown-pretty"},
			Ops: map[string]OpHandler{
				"convert": handleMarkdownTableConvert,
			},
		},
		{
			Slug:    "case-converter",
			Support: SupportFull,
			Example: map[string]any{"text": "XMLHttpRequest"},
			Ops: map[string]OpHandler{
				"convert": handleCaseConvert,
			},
		},
		{
			Slug:    "line-toolkit",
			Support: SupportFull,
			Example: map[string]any{"text": "b\na\nb", "sort": "asc", "dedup": "unique-first"},
			Ops: map[string]OpHandler{
				"transform": handleLineTransform,
			},
		},
		{
			Slug:    "json-to-types",
			Support: SupportFull,
			Example: map[string]any{"text": `{"id":1,"name":"Ada"}`, "target": "go", "root_name": "User"},
			Ops: map[string]OpHandler{
				"infer": handleJSONToTypes,
			},
		},
		{
			Slug:    "cron-parser",
			Support: SupportFull,
			Example: map[string]any{"operation": "parse", "expression": "*/15 * * * *", "count": 5},
			Ops: map[string]OpHandler{
				"parse":         handleCronParse,
				"parse_crontab": handleCronParseCrontab,
			},
		},
		{
			Slug:    "env-compare",
			Support: SupportFull,
			Example: map[string]any{"left": "A=1\nB=2\n", "right": "A=1\nC=3\n"},
			Ops: map[string]OpHandler{
				"compare": handleEnvCompare,
			},
		},
		{
			Slug:    "og-preview",
			Support: SupportFull,
			Example: map[string]any{"operation": "generate", "title": "LibreUtils", "description": "Offline tools"},
			Ops: map[string]OpHandler{
				"parse":    handleOGParse,
				"generate": handleOGGenerate,
			},
		},
		{
			Slug:    "html-jsx",
			Support: SupportFull,
			Example: map[string]any{"text": `<div class="card"><br></div>`, "direction": "html-to-jsx"},
			Ops: map[string]OpHandler{
				"convert": handleHTMLJSXConvert,
			},
		},
		{
			Slug:    "mock-data",
			Support: SupportFull,
			Example: map[string]any{"fields": []map[string]any{{"name": "id", "type": "uuid"}, {"name": "email", "type": "email"}}, "count": 3, "seed": "demo"},
			Ops: map[string]OpHandler{
				"generate": handleMockDataGenerate,
			},
		},
		{
			Slug:    "http-headers",
			Support: SupportFull,
			Example: map[string]any{"raw": "HTTP/1.1 200 OK\nContent-Type: text/html\nStrict-Transport-Security: max-age=31536000\n"},
			Ops: map[string]OpHandler{
				"inspect": handleHTTPHeadersInspect,
			},
		},
		{
			Slug:    "glob-tester",
			Support: SupportFull,
			Example: map[string]any{"patterns": "**/*.go", "paths": "main.go\ncmd/app/main.go\nREADME.md"},
			Ops: map[string]OpHandler{
				"evaluate": handleGlobEvaluate,
			},
		},
		{
			Slug:    "unicode-inspector",
			Support: SupportFull,
			Example: map[string]any{"operation": "inspect", "text": "café"},
			Ops: map[string]OpHandler{
				"inspect":         handleUnicodeInspect,
				"normalize":       handleUnicodeNormalize,
				"strip_invisible": handleUnicodeStripInvisible,
			},
		},
		{
			Slug:    "encoding-converter",
			Support: SupportFull,
			Example: map[string]any{"operation": "inspect", "text": "hello\r\nworld"},
			Ops: map[string]OpHandler{
				"inspect": handleEncodingInspect,
				"convert": handleEncodingConvert,
			},
		},
		{
			Slug:    "binary-decoder",
			Support: SupportFull,
			Example: map[string]any{"operation": "encode_msgpack", "json_text": `{"ok":true}`},
			Ops: map[string]OpHandler{
				"decode_protobuf": handleBinDecodeProtobuf,
				"decode_msgpack":  handleBinDecodeMsgPack,
				"encode_msgpack":  handleBinEncodeMsgPack,
			},
		},
		{
			Slug:    "lorem-ipsum",
			Support: SupportFull,
			Example: map[string]any{"operation": "generate_text", "unit": "sentences", "count": 2, "seed": "demo"},
			Ops: map[string]OpHandler{
				"generate_text": handleLoremText,
				"generate_svg":  handleLoremSVG,
			},
		},
		{
			Slug:    "ascii-art",
			Support: SupportFull,
			Example: map[string]any{"operation": "box", "text": "Hello", "title": "Note"},
			Ops: map[string]OpHandler{
				"banner": handleASCIIBanner,
				"box":    handleASCIIBox,
				"tree":   handleASCIITree,
			},
		},
	}
}

func handleMarkdownTableConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text       string   `json:"text"`
		From       string   `json:"from"`
		To         string   `json:"to"`
		Alignments []string `json:"alignments"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	imp, err := mdtable.Import(in.Text, stringOrDefault(in.From, "csv"))
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	tbl := imp.Table
	if len(in.Alignments) > 0 {
		tbl.Alignments = in.Alignments
	}
	to := stringOrDefault(strings.ToLower(in.To), "markdown-pretty")
	switch to {
	case "markdown":
		to = "markdown-pretty"
	case "compact":
		to = "markdown-compact"
	}
	out, err := mdtable.Export(tbl, to)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"detected": imp.Detected,
		"rows":     imp.Rows,
		"cols":     imp.Cols,
		"output":   out,
	})
}

func handleCaseConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text      string `json:"text"`
		Separator string `json:"separator"`
		MaxLength int    `json:"max_length"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireString(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	opts := caseconv.DefaultOptions()
	if in.Separator != "" {
		opts.Separator = in.Separator
	}
	opts.MaxLength = in.MaxLength
	res, err := caseconv.Convert(in.Text, opts)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleLineTransform(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text             string `json:"text"`
		SplitDelimiter   string `json:"split_delimiter"`
		Trim             string `json:"trim"`
		RemoveBlank      bool   `json:"remove_blank"`
		FilterMode       string `json:"filter_mode"`
		FilterPattern    string `json:"filter_pattern"`
		FilterRegex      bool   `json:"filter_regex"`
		FilterIgnoreCase bool   `json:"filter_ignore_case"`
		Sort             string `json:"sort"`
		Dedup            string `json:"dedup"`
		IgnoreCase       bool   `json:"ignore_case"`
		Prefix           string `json:"prefix"`
		Suffix           string `json:"suffix"`
		NumberMode       string `json:"number_mode"`
		NumberStart      *int   `json:"number_start"`
		JoinLines        bool   `json:"join_lines"`
		JoinDelimiter    string `json:"join_delimiter"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	opts := linetool.DefaultOptions()
	opts.SplitDelimiter = in.SplitDelimiter
	if in.Trim != "" {
		opts.Trim = linetool.TrimMode(in.Trim)
	}
	opts.RemoveBlank = in.RemoveBlank
	if in.FilterMode != "" {
		opts.FilterMode = linetool.FilterMode(in.FilterMode)
	}
	opts.FilterPattern = in.FilterPattern
	opts.FilterRegex = in.FilterRegex
	opts.FilterIgnoreCase = in.FilterIgnoreCase
	if in.Sort != "" {
		opts.Sort = linetool.SortMode(in.Sort)
	}
	if in.Dedup != "" {
		opts.Dedup = linetool.DedupMode(in.Dedup)
	}
	opts.IgnoreCase = in.IgnoreCase
	opts.Prefix = in.Prefix
	opts.Suffix = in.Suffix
	if in.NumberMode != "" {
		opts.NumberMode = linetool.NumberMode(in.NumberMode)
	}
	if in.NumberStart != nil {
		opts.NumberStart = *in.NumberStart
	}
	opts.JoinLines = in.JoinLines
	opts.JoinDelimiter = in.JoinDelimiter

	res, err := linetool.Transform(in.Text, opts)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleJSONToTypes(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text      string `json:"text"`
		Target    string `json:"target"`
		RootName  string `json:"root_name"`
		Inline    bool   `json:"inline"`
		OmitEmpty bool   `json:"omit_empty"`
		Alias     bool   `json:"alias"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	shape, err := jsontypes.Infer(in.Text)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("text")
	}
	opts := jsontypes.Options{
		RootName:  in.RootName,
		Inline:    in.Inline,
		OmitEmpty: in.OmitEmpty,
		Alias:     in.Alias,
	}
	switch stringOrDefault(strings.ToLower(in.Target), "all") {
	case "go":
		return mcp.SuccessResult(map[string]any{"go": shape.Go(opts)})
	case "typescript":
		return mcp.SuccessResult(map[string]any{"typescript": shape.TypeScript(opts)})
	case "json_schema":
		return mcp.SuccessResult(map[string]any{"json_schema": shape.Schema(opts)})
	case "all":
		return mcp.SuccessResult(map[string]any{
			"go":          shape.Go(opts),
			"typescript":  shape.TypeScript(opts),
			"json_schema": shape.Schema(opts),
		})
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown target %q", in.Target)).WithPath("target")
	}
}

func handleCronParse(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Expression string `json:"expression"`
		Count      int    `json:"count"`
		Zone       string `json:"zone"`
		From       string `json:"from"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Expression, "expression"); err != nil {
		return mcp.CallResult{}, err
	}
	sched, err := crontool.Parse(in.Expression)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("expression")
	}
	loc := time.UTC
	if in.Zone != "" {
		var lErr error
		loc, lErr = time.LoadLocation(in.Zone)
		if lErr != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unknown time zone %q: %v", in.Zone, lErr)).WithPath("zone")
		}
	}
	from := time.Now().In(loc)
	if in.From != "" {
		parsed, pErr := time.Parse(time.RFC3339, in.From)
		if pErr != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput("from must be RFC3339: " + pErr.Error()).WithPath("from")
		}
		from = parsed.In(loc)
	}
	count := in.Count
	if count <= 0 {
		count = 10
	}
	if count > 100 {
		count = 100
	}
	runs := sched.Next(from, count, loc)
	formatted := make([]string, len(runs))
	for i, r := range runs {
		formatted[i] = r.Format(time.RFC3339)
	}
	expanded, isMacro := crontool.Expand(strings.TrimSpace(in.Expression))
	res := map[string]any{
		"expression":  in.Expression,
		"description": sched.Describe(),
		"zone":        loc.String(),
		"next_runs":   formatted,
	}
	if isMacro {
		res["expanded"] = expanded
	}
	return mcp.SuccessResult(res)
}

func handleCronParseCrontab(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	lines := crontool.ParseCrontab(in.Text)
	return mcp.SuccessResult(map[string]any{"lines": lines})
}

func handleEnvCompare(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Left          string `json:"left"`
		Right         string `json:"right"`
		SortKeys      bool   `json:"sort_keys"`
		MaskValues    *bool  `json:"mask_values"`
		IncludeValues bool   `json:"include_values"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	cmp := envcmp.Compare(in.Left, in.Right, envcmp.Options{SortKeys: in.SortKeys})
	tmpl := envcmp.FormatMissingTemplate(cmp, in.IncludeValues)
	if boolOrDefaultTrue(in.MaskValues) {
		for i := range cmp.Rows {
			if cmp.Rows[i].LeftValue != "" {
				cmp.Rows[i].LeftValue = envcmp.MaskValue(cmp.Rows[i].LeftValue)
			}
			if cmp.Rows[i].RightValue != "" {
				cmp.Rows[i].RightValue = envcmp.MaskValue(cmp.Rows[i].RightValue)
			}
		}
	}
	return mcp.SuccessResult(map[string]any{
		"stats":            cmp.Stats,
		"rows":             cmp.Rows,
		"left_issues":      cmp.Left.Issues,
		"right_issues":     cmp.Right.Issues,
		"missing_template": tmpl,
	})
}

func handleOGParse(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		HTML string `json:"html"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.HTML, "html"); err != nil {
		return mcp.CallResult{}, err
	}
	meta, err := ogmeta.ParseHTML(in.HTML)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"meta":     meta,
		"analysis": ogmeta.Analyze(meta),
	})
}

func handleOGGenerate(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Title              string `json:"title"`
		Description        string `json:"description"`
		URL                string `json:"url"`
		Image              string `json:"image"`
		ImageAlt           string `json:"image_alt"`
		Type               string `json:"type"`
		SiteName           string `json:"site_name"`
		TwitterCard        string `json:"twitter_card"`
		TwitterSite        string `json:"twitter_site"`
		TwitterTitle       string `json:"twitter_title"`
		TwitterDescription string `json:"twitter_description"`
		TwitterImage       string `json:"twitter_image"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	meta := ogmeta.Meta{
		Title:              in.Title,
		Description:        in.Description,
		URL:                in.URL,
		Image:              in.Image,
		ImageAlt:           in.ImageAlt,
		Type:               in.Type,
		SiteName:           in.SiteName,
		TwitterCard:        in.TwitterCard,
		TwitterSite:        in.TwitterSite,
		TwitterTitle:       in.TwitterTitle,
		TwitterDescription: in.TwitterDescription,
		TwitterImage:       in.TwitterImage,
	}
	return mcp.SuccessResult(map[string]any{
		"html":     ogmeta.GenerateHTML(meta),
		"analysis": ogmeta.Analyze(meta),
	})
}

func handleHTMLJSXConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text          string `json:"text"`
		Direction     string `json:"direction"`
		WrapComponent bool   `json:"wrap_component"`
		ComponentName string `json:"component_name"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.Text) > htmljsx.MaxInputBytes {
		return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("input exceeds %d byte limit", htmljsx.MaxInputBytes))
	}
	res, err := htmljsx.Convert(in.Text, htmljsx.Options{
		Direction:     stringOrDefault(in.Direction, htmljsx.DirHTMLToJSX),
		WrapComponent: in.WrapComponent,
		ComponentName: in.ComponentName,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleMockDataGenerate(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Fields []struct {
			Name     string   `json:"name"`
			Type     string   `json:"type"`
			Min      float64  `json:"min"`
			Max      float64  `json:"max"`
			Decimals int      `json:"decimals"`
			Values   []string `json:"values"`
		} `json:"fields"`
		Count  int    `json:"count"`
		Seed   string `json:"seed"`
		Format string `json:"format"`
		Pretty *bool  `json:"pretty"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.Fields) == 0 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("fields must contain at least one field").WithPath("fields")
	}
	fields := make([]mockdata.Field, len(in.Fields))
	for i, f := range in.Fields {
		fields[i] = mockdata.Field{
			Name:     f.Name,
			Type:     f.Type,
			Min:      f.Min,
			Max:      f.Max,
			Decimals: f.Decimals,
			Values:   f.Values,
		}
	}
	count := in.Count
	if count <= 0 {
		count = 10
	}
	seed := in.Seed
	if seed == "" {
		seed = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	out, err := mockdata.Generate(fields, mockdata.Options{
		Count:  count,
		Seed:   seed,
		Format: stringOrDefault(in.Format, mockdata.FormatJSON),
		Pretty: boolOrDefaultTrue(in.Pretty),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"seed":   seed,
		"count":  count,
		"format": stringOrDefault(in.Format, mockdata.FormatJSON),
		"output": out,
	})
}

func handleHTTPHeadersInspect(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Raw string `json:"raw"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	msg, err := httpheaders.Parse(in.Raw)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("raw")
	}
	return mcp.SuccessResult(map[string]any{
		"message":   msg,
		"explained": httpheaders.ExplainAll(msg),
		"audit":     httpheaders.RunAudit(msg),
	})
}

func handleGlobEvaluate(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Patterns        string `json:"patterns"`
		Paths           string `json:"paths"`
		Mode            string `json:"mode"`
		CaseInsensitive bool   `json:"case_insensitive"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Patterns, "patterns"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := globtool.Evaluate(in.Patterns, in.Paths, globtool.Options{
		Mode:            stringOrDefault(in.Mode, globtool.ModeGlob),
		CaseInsensitive: in.CaseInsensitive,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleUnicodeInspect(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(unicodeinfo.Inspect(in.Text))
}

func handleUnicodeNormalize(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text string `json:"text"`
		Form string `json:"form"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	form := unicodeinfo.NormForm(strings.ToUpper(in.Form))
	switch form {
	case unicodeinfo.FormNFC, unicodeinfo.FormNFD, unicodeinfo.FormNFKC, unicodeinfo.FormNFKD:
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unsupported normalization form %q (use NFC, NFD, NFKC, NFKD)", in.Form)).WithPath("form")
	}
	return mcp.SuccessResult(map[string]any{
		"form":   string(form),
		"output": unicodeinfo.Normalize(in.Text, form),
	})
}

func handleUnicodeStripInvisible(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	cleaned := unicodeinfo.StripInvisible(in.Text)
	return mcp.SuccessResult(map[string]any{
		"output":        cleaned,
		"removed_bytes": len(in.Text) - len(cleaned),
	})
}

func readEncodingBytes(sb *mcp.Sandbox, text, inputHex, inputBase64, inputPath string) ([]byte, error) {
	sources := 0
	if text != "" {
		sources++
	}
	if inputHex != "" {
		sources++
	}
	if inputBase64 != "" {
		sources++
	}
	if inputPath != "" {
		sources++
	}
	if sources == 0 {
		return nil, mcp.ErrInvalidInput("provide one of text, input_hex, input_base64, or input_path")
	}
	if sources > 1 {
		return nil, mcp.ErrInvalidInput("provide only one of text, input_hex, input_base64, or input_path")
	}
	if text != "" {
		return []byte(text), nil
	}
	if inputHex != "" {
		b, err := encodingconv.ParseHex(inputHex)
		if err != nil {
			return nil, mcp.ErrInvalidInput(err.Error()).WithPath("input_hex")
		}
		return b, nil
	}
	data, _, err := sb.ReadInputBytes(inputPath, inputBase64, 0)
	return data, err
}

func handleEncodingInspect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text           string `json:"text"`
		InputHex       string `json:"input_hex"`
		InputBase64    string `json:"input_base64"`
		InputPath      string `json:"input_path"`
		SourceEncoding string `json:"source_encoding"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, err := readEncodingBytes(sb, in.Text, in.InputHex, in.InputBase64, in.InputPath)
	if err != nil {
		return mcp.CallResult{}, err
	}
	rep, err := encodingconv.Inspect(data, encodingconv.Encoding(in.SourceEncoding))
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(rep)
}

func handleEncodingConvert(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text           string `json:"text"`
		InputHex       string `json:"input_hex"`
		InputBase64    string `json:"input_base64"`
		InputPath      string `json:"input_path"`
		SourceEncoding string `json:"source_encoding"`
		TargetEncoding string `json:"target_encoding"`
		LineEnding     string `json:"line_ending"`
		OutputPath     string `json:"output_path"`
		Overwrite      bool   `json:"overwrite"`
		CreateDirs     bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.TargetEncoding, "target_encoding"); err != nil {
		return mcp.CallResult{}, err
	}
	data, err := readEncodingBytes(sb, in.Text, in.InputHex, in.InputBase64, in.InputPath)
	if err != nil {
		return mcp.CallResult{}, err
	}
	le := encodingconv.LineEndingTarget(stringOrDefault(in.LineEnding, string(encodingconv.LineEndingPreserve)))
	conv, err := encodingconv.Convert(data, encodingconv.Encoding(in.SourceEncoding), encodingconv.Encoding(in.TargetEncoding), le)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, conv.Bytes, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"source_encoding": conv.SourceEncoding,
		"target_encoding": conv.TargetEncoding,
		"line_ending":     conv.LineEnding,
		"lossy_count":     conv.LossyCount,
		"lossy_chars":     conv.LossyChars,
		"output":          outInfo,
	})
}

func readBinaryDecoderBytes(sb *mcp.Sandbox, inputHex, inputBase64, inputPath string) ([]byte, error) {
	sources := 0
	if inputHex != "" {
		sources++
	}
	if inputBase64 != "" {
		sources++
	}
	if inputPath != "" {
		sources++
	}
	if sources != 1 {
		return nil, mcp.ErrInvalidInput("provide exactly one of input_hex, input_base64, or input_path")
	}
	if inputHex != "" {
		b, err := bindec.DecodeInputBytes(inputHex, "hex")
		if err != nil {
			return nil, mcp.ErrInvalidInput(err.Error()).WithPath("input_hex")
		}
		return b, nil
	}
	data, _, err := sb.ReadInputBytes(inputPath, inputBase64, bindec.MaxBinaryBytes)
	return data, err
}

func handleBinDecodeProtobuf(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputHex    string `json:"input_hex"`
		InputBase64 string `json:"input_base64"`
		InputPath   string `json:"input_path"`
		FieldMap    string `json:"field_map"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, err := readBinaryDecoderBytes(sb, in.InputHex, in.InputBase64, in.InputPath)
	if err != nil {
		return mcp.CallResult{}, err
	}
	var fm map[string]string
	if strings.TrimSpace(in.FieldMap) != "" {
		fm, err = bindec.ParseFieldMap(in.FieldMap)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("field_map")
		}
	}
	res, err := bindec.DecodeProtobuf(data, fm)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleBinDecodeMsgPack(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputHex    string `json:"input_hex"`
		InputBase64 string `json:"input_base64"`
		InputPath   string `json:"input_path"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, err := readBinaryDecoderBytes(sb, in.InputHex, in.InputBase64, in.InputPath)
	if err != nil {
		return mcp.CallResult{}, err
	}
	res, err := bindec.DecodeMsgPack(data)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleBinEncodeMsgPack(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		JSONText string `json:"json_text"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.JSONText, "json_text"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := bindec.EncodeJSONToMsgPack(in.JSONText)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("json_text")
	}
	return mcp.SuccessResult(res)
}

func handleLoremText(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Corpus       string `json:"corpus"`
		Unit         string `json:"unit"`
		Count        int    `json:"count"`
		StartClassic bool   `json:"start_classic"`
		WrapHTML     bool   `json:"wrap_html"`
		Seed         string `json:"seed"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	count := in.Count
	if count <= 0 {
		count = 3
	}
	res, err := loremgen.GenerateText(loremgen.TextOptions{
		Corpus:       stringOrDefault(in.Corpus, "lorem"),
		Unit:         stringOrDefault(in.Unit, "paragraphs"),
		Count:        count,
		StartClassic: in.StartClassic,
		WrapHTML:     in.WrapHTML,
		Seed:         in.Seed,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleLoremSVG(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		Label      string `json:"label"`
		Background string `json:"background"`
		Foreground string `json:"foreground"`
		Guides     bool   `json:"guides"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	w, h := in.Width, in.Height
	if w <= 0 {
		w = 640
	}
	if h <= 0 {
		h = 360
	}
	res, err := loremgen.GenerateSVG(loremgen.SVGOptions{
		Width:      w,
		Height:     h,
		Label:      in.Label,
		Background: in.Background,
		Foreground: in.Foreground,
		Guides:     in.Guides,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleASCIIBanner(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text    string `json:"text"`
		Font    string `json:"font"`
		Comment string `json:"comment"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := asciiart.RenderBanner(in.Text, asciiart.BannerOptions{
		Font:    in.Font,
		Comment: in.Comment,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleASCIIBox(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text     string `json:"text"`
		Style    string `json:"style"`
		Padding  int    `json:"padding"`
		VPadding int    `json:"v_padding"`
		Align    string `json:"align"`
		Title    string `json:"title"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := asciiart.RenderBox(in.Text, asciiart.BoxOptions{
		Style:    in.Style,
		Padding:  in.Padding,
		VPadding: in.VPadding,
		Align:    in.Align,
		Title:    in.Title,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleASCIITree(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text  string `json:"text"`
		Style string `json:"style"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Text, "text"); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := asciiart.RenderTree(in.Text, asciiart.TreeOptions{Style: in.Style})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}
