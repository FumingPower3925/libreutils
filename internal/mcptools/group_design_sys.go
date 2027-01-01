package mcptools

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/pkg/tools/aspectratio"
	"github.com/FumingPower3925/libreutils/pkg/tools/chmodtool"
	"github.com/FumingPower3925/libreutils/pkg/tools/colortool"
	"github.com/FumingPower3925/libreutils/pkg/tools/csseffects"
	"github.com/FumingPower3925/libreutils/pkg/tools/cssunit"
	"github.com/FumingPower3925/libreutils/pkg/tools/datasize"
	"github.com/FumingPower3925/libreutils/pkg/tools/netcalc"
	"github.com/FumingPower3925/libreutils/pkg/tools/numbase"
	"github.com/FumingPower3925/libreutils/pkg/tools/svgopt"
)

func designSysAdapters() []Adapter {
	return []Adapter{
		{
			Slug:    "color-studio",
			Support: SupportFull,
			Example: map[string]any{"operation": "convert", "color": "#2563eb"},
			Ops: map[string]OpHandler{
				"convert":  handleColorConvert,
				"contrast": handleColorContrast,
			},
		},
		{
			Slug:    "svg-optimizer",
			Support: SupportFull,
			Example: map[string]any{"operation": "optimize", "svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><!-- comment --><rect width="10" height="10" fill="#ff0000"/></svg>`},
			Ops: map[string]OpHandler{
				"optimize":       handleSVGOptimize,
				"extract_colors": handleSVGExtractColors,
			},
		},
		{
			Slug:    "css-effects",
			Support: SupportFull,
			Example: map[string]any{"operation": "shadow", "layers": []map[string]any{{"offsetX": 0, "offsetY": 4, "blur": 12, "spread": 0, "color": "#000000", "opacity": 0.2}}},
			Ops: map[string]OpHandler{
				"shadow":   handleCSSShadow,
				"gradient": handleCSSGradient,
			},
		},
		{
			Slug:    "css-units",
			Support: SupportFull,
			Example: map[string]any{"operation": "convert", "value": 24, "from": "px"},
			Ops: map[string]OpHandler{
				"convert": handleCSSUnitConvert,
				"clamp":   handleCSSUnitClamp,
			},
		},
		{
			Slug:    "aspect-ratio",
			Support: SupportFull,
			Example: map[string]any{"operation": "analyze", "width": 1920, "height": 1080},
			Ops: map[string]OpHandler{
				"analyze": handleAspectAnalyze,
				"scale":   handleAspectScale,
			},
		},
		{
			Slug:    "subnet-calculator",
			Support: SupportFull,
			Example: map[string]any{"operation": "calculate", "cidr": "192.168.1.0/24"},
			Ops: map[string]OpHandler{
				"calculate": handleSubnetCalculate,
				"split":     handleSubnetSplit,
				"compare":   handleSubnetCompare,
			},
		},
		{
			Slug:    "chmod-calculator",
			Support: SupportFull,
			Example: map[string]any{"mode": "755", "path": "script.sh"},
			Ops: map[string]OpHandler{
				"parse": handleChmodParse,
			},
		},
		{
			Slug:    "byte-converter",
			Support: SupportFull,
			Example: map[string]any{"value": "1 GB", "rate": "100 Mbps"},
			Ops: map[string]OpHandler{
				"convert": handleByteConvert,
			},
		},
		{
			Slug:    "base-converter",
			Support: SupportFull,
			Example: map[string]any{"operation": "convert", "value": "255", "from_base": 10, "width": 8},
			Ops: map[string]OpHandler{
				"convert": handleBaseConvert,
				"bitwise": handleBaseBitwise,
			},
		},
	}
}

func handleColorConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Color string `json:"color"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	c, err := colortool.Parse(in.Color)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("color")
	}
	return mcp.SuccessResult(map[string]any{
		"hex":       c.Hex(),
		"hex8":      c.Hex8(),
		"formats":   colortool.FormatAll(c),
		"hsl":       colortool.ToHSL(c),
		"hsv":       colortool.ToHSV(c),
		"cmyk":      colortool.ToCMYK(c),
		"oklch":     colortool.ToOKLCH(c),
		"luminance": colortool.RelativeLuminance(c),
		"ramp":      colortool.TintShadeRamp(c),
		"harmonies": colortool.Harmonies(c),
	})
}

func handleColorContrast(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Foreground  string  `json:"foreground"`
		Background  string  `json:"background"`
		TargetRatio float64 `json:"target_ratio"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	fg, err := colortool.Parse(in.Foreground)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput("invalid foreground color: " + err.Error()).WithPath("foreground")
	}
	bg, err := colortool.Parse(in.Background)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput("invalid background color: " + err.Error()).WithPath("background")
	}
	target := in.TargetRatio
	if target <= 0 {
		target = 4.5
	}
	res := colortool.Contrast(fg, bg)
	suggested := colortool.SuggestAccessible(fg, bg, target)
	return mcp.SuccessResult(map[string]any{
		"contrast":             res,
		"suggested_foreground": suggested.Hex(),
		"suggested_ratio":      colortool.ContrastRatio(suggested, bg),
	})
}

func handleSVGOptimize(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		SVG                   string            `json:"svg"`
		RemoveXMLDecl         *bool             `json:"remove_xml_decl"`
		RemoveComments        *bool             `json:"remove_comments"`
		RemoveMetadata        *bool             `json:"remove_metadata"`
		RemoveEmptyContainers *bool             `json:"remove_empty_containers"`
		CollapseWhitespace    *bool             `json:"collapse_whitespace"`
		RemoveDimensions      *bool             `json:"remove_dimensions"`
		Precision             *int              `json:"precision"`
		RecolorMap            map[string]string `json:"recolor_map"`
		UseCurrentColor       bool              `json:"use_current_color"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.SVG, "svg"); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.SVG) > svgopt.MaxInputBytes {
		return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("SVG exceeds %d byte limit", svgopt.MaxInputBytes))
	}
	opts := svgopt.DefaultOptions()
	if in.RemoveXMLDecl != nil {
		opts.RemoveXMLDecl = *in.RemoveXMLDecl
	}
	if in.RemoveComments != nil {
		opts.RemoveComments = *in.RemoveComments
	}
	if in.RemoveMetadata != nil {
		opts.RemoveMetadata = *in.RemoveMetadata
	}
	if in.RemoveEmptyContainers != nil {
		opts.RemoveEmptyContainers = *in.RemoveEmptyContainers
	}
	if in.CollapseWhitespace != nil {
		opts.CollapseWhitespace = *in.CollapseWhitespace
	}
	if in.RemoveDimensions != nil {
		opts.RemoveDimensions = *in.RemoveDimensions
	}
	if in.Precision != nil {
		opts.Precision = *in.Precision
	}
	opts.RecolorMap = in.RecolorMap
	opts.UseCurrentColor = in.UseCurrentColor

	res, err := svgopt.Optimize(in.SVG, opts)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleSVGExtractColors(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		SVG string `json:"svg"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.SVG, "svg"); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.SVG) > svgopt.MaxInputBytes {
		return mcp.CallResult{}, mcp.ErrTooLarge(fmt.Sprintf("SVG exceeds %d byte limit", svgopt.MaxInputBytes))
	}
	colors, err := svgopt.ExtractColors(in.SVG)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{"colors": colors})
}

func handleCSSShadow(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Layers []csseffects.ShadowLayer `json:"layers"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	out, err := csseffects.FormatShadow(in.Layers)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(out)
}

func handleCSSGradient(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Kind    string                    `json:"kind"`
		Angle   float64                   `json:"angle"`
		Stops   []csseffects.GradientStop `json:"stops"`
		Reverse bool                      `json:"reverse"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	g := csseffects.Gradient{Kind: in.Kind, Angle: in.Angle, Stops: in.Stops}
	if in.Reverse {
		g = csseffects.ReverseGradient(g)
	}
	out, err := csseffects.FormatGradient(g)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(out)
}

func handleCSSUnitConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Value      *float64 `json:"value"`
		From       string   `json:"from"`
		RootFont   float64  `json:"root_font"`
		ParentFont float64  `json:"parent_font"`
		ViewportW  float64  `json:"viewport_w"`
		ViewportH  float64  `json:"viewport_h"`
		DPI        float64  `json:"dpi"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if in.Value == nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput("value is required").WithPath("value")
	}
	ctx := cssunit.DefaultContext()
	if in.RootFont > 0 {
		ctx.RootFont = in.RootFont
	}
	if in.ParentFont > 0 {
		ctx.ParentFont = in.ParentFont
	}
	if in.ViewportW > 0 {
		ctx.ViewportW = in.ViewportW
	}
	if in.ViewportH > 0 {
		ctx.ViewportH = in.ViewportH
	}
	if in.DPI > 0 {
		ctx.DPI = in.DPI
	}
	res, err := cssunit.Convert(*in.Value, in.From, ctx)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleCSSUnitClamp(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		MinSize        float64  `json:"min_size"`
		MaxSize        float64  `json:"max_size"`
		MinViewport    float64  `json:"min_viewport"`
		MaxViewport    float64  `json:"max_viewport"`
		RootFont       float64  `json:"root_font"`
		SampleViewport *float64 `json:"sample_viewport"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	rootFont := in.RootFont
	if rootFont <= 0 {
		rootFont = cssunit.DefaultContext().RootFont
	}
	fluid := cssunit.Fluid{
		MinSize:     in.MinSize,
		MaxSize:     in.MaxSize,
		MinViewport: in.MinViewport,
		MaxViewport: in.MaxViewport,
		RootFont:    rootFont,
	}
	rule, err := cssunit.ClampRule(fluid)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	out := map[string]any{"clamp": rule}
	if in.SampleViewport != nil {
		px, err := cssunit.ClampAt(fluid, *in.SampleViewport)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
		out["sample_viewport_px"] = *in.SampleViewport
		out["computed_px"] = px
	}
	return mcp.SuccessResult(out)
}

func handleAspectAnalyze(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Width  int64 `json:"width"`
		Height int64 `json:"height"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	info, err := aspectratio.Analyze(in.Width, in.Height)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(info)
}

func handleAspectScale(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Width     int64 `json:"width"`
		Height    int64 `json:"height"`
		NewWidth  int64 `json:"new_width"`
		NewHeight int64 `json:"new_height"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if (in.NewWidth > 0) == (in.NewHeight > 0) {
		return mcp.CallResult{}, mcp.ErrInvalidInput("provide exactly one of new_width or new_height")
	}
	if in.NewWidth > 0 {
		sc, err := aspectratio.HeightFor(in.Width, in.Height, in.NewWidth)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
		}
		return mcp.SuccessResult(sc)
	}
	sc, err := aspectratio.WidthFor(in.Width, in.Height, in.NewHeight)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(sc)
}

func handleSubnetCalculate(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		CIDR string `json:"cidr"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := netcalc.Calculate(in.CIDR)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("cidr")
	}
	return mcp.SuccessResult(res)
}

func handleSubnetSplit(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		CIDR  string `json:"cidr"`
		Count int    `json:"count"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := netcalc.SplitBlock(in.CIDR, in.Count)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleSubnetCompare(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Block string `json:"block"`
		Other string `json:"other"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	res, err := netcalc.Compare(in.Block, in.Other)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(res)
}

func handleChmodParse(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Mode      string `json:"mode"`
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.Mode, "mode"); err != nil {
		return mcp.CallResult{}, err
	}
	var mode uint16
	kind := "-"
	trimmed := strings.TrimSpace(in.Mode)
	if m, err := chmodtool.ParseOctal(trimmed); err == nil {
		mode = m
	} else if m2, k, err2 := chmodtool.ParseSymbolic(trimmed); err2 == nil {
		mode = m2
		if k != "" {
			kind = k
		}
	} else {
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("invalid mode %q: not valid octal (%v) or symbolic (%v)", in.Mode, err, err2)).WithPath("mode")
	}
	target := stringOrDefault(in.Path, "file")
	return mcp.SuccessResult(map[string]any{
		"octal":       chmodtool.Octal(mode),
		"octal4":      chmodtool.Octal4(mode),
		"symbolic":    chmodtool.Symbolic(mode, kind),
		"clauses":     chmodtool.SymbolicClauses(mode),
		"umask":       chmodtool.Umask(mode),
		"specials":    chmodtool.Specials(mode),
		"description": chmodtool.Describe(mode),
		"commands":    chmodtool.Commands(mode, target, in.Recursive),
		"warnings":    chmodtool.Warnings(mode),
	})
}

func handleByteConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Value        string `json:"value"`
		FallbackUnit string `json:"fallback_unit"`
		Rate         string `json:"rate"`
		Efficiency   string `json:"efficiency"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	sz, err := datasize.Parse(in.Value, stringOrDefault(in.FallbackUnit, "B"))
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("value")
	}
	out := map[string]any{
		"conversions": sz.Convert(),
	}
	if strings.TrimSpace(in.Rate) != "" {
		bps, err := datasize.ParseRate(in.Rate)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("rate")
		}
		eff := big.NewRat(1, 1)
		if strings.TrimSpace(in.Efficiency) != "" {
			eff, err = datasize.ParseEfficiency(in.Efficiency)
			if err != nil {
				return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("efficiency")
			}
		}
		secs := datasize.TransferSeconds(sz, bps, eff)
		out["transfer_seconds"] = datasize.FormatRat(secs)
		out["transfer_duration"] = datasize.Duration(secs)
	}
	return mcp.SuccessResult(out)
}

func handleBaseConvert(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Value    string `json:"value"`
		FromBase int    `json:"from_base"`
		ToBases  []int  `json:"to_bases"`
		Width    int    `json:"width"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	n, err := numbase.Parse(in.Value, in.FromBase)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	targets := in.ToBases
	if len(targets) == 0 {
		targets = []int{2, 8, 10, 16}
	}
	formatted := make(map[string]string, len(targets))
	for _, b := range targets {
		if err := numbase.CheckBase(b); err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("to_bases")
		}
		formatted[fmt.Sprintf("base_%d", b)] = numbase.Format(n, b)
	}
	out := map[string]any{
		"from_base":   in.FromBase,
		"conversions": formatted,
	}
	if in.Width != 0 {
		layout, err := numbase.Describe(n, in.Width)
		if err != nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error()).WithPath("width")
		}
		out["layout"] = layout
	}
	return mcp.SuccessResult(out)
}

func handleBaseBitwise(_ context.Context, _ *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Value     string `json:"value"`
		FromBase  int    `json:"from_base"`
		Width     int    `json:"width"`
		BitwiseOp string `json:"bitwise_op"`
		Amount    int    `json:"amount"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	n, err := numbase.Parse(in.Value, in.FromBase)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	res, err := numbase.Apply(n, in.Width, in.BitwiseOp, in.Amount)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	layout, err := numbase.Describe(res, in.Width)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"decimal": numbase.Format(res, 10),
		"hex":     numbase.Format(res, 16),
		"binary":  numbase.Format(res, 2),
		"layout":  layout,
	})
}
