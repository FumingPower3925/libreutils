package mcptools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/internal/mcp"
	"github.com/FumingPower3925/libreutils/pkg/tools/archive"
	"github.com/FumingPower3925/libreutils/pkg/tools/colortool"
	"github.com/FumingPower3925/libreutils/pkg/tools/docconv"
	"github.com/FumingPower3925/libreutils/pkg/tools/imagecompress"
	"github.com/FumingPower3925/libreutils/pkg/tools/metadatascrubber"
	"github.com/FumingPower3925/libreutils/pkg/tools/pdftool"
	"github.com/FumingPower3925/libreutils/pkg/tools/qrcode"
	"github.com/FumingPower3925/libreutils/pkg/tools/sheetconv"
)

func nativeFileAdapters() []Adapter {
	return []Adapter{
		{
			Slug:    "pdf-tools",
			Support: SupportFull,
			Example: map[string]any{"operation": "inspect", "input_path": "sample.pdf"},
			Ops: map[string]OpHandler{
				"inspect": handlePDFInspect,
				"merge":   handlePDFMerge,
				"extract": handlePDFExtract,
				"split":   handlePDFSplit,
			},
		},
		{
			Slug:    "document-converter",
			Support: SupportFull,
			Example: map[string]any{"text": "# Hello\n\nWorld.", "source_name": "note.md", "target_format": "html"},
			Ops: map[string]OpHandler{
				"convert": handleDocConvert,
			},
		},
		{
			Slug:    "spreadsheet-converter",
			Support: SupportFull,
			Example: map[string]any{"text": "a,b\n1,2", "source_name": "data.csv", "target_format": "md"},
			Ops: map[string]OpHandler{
				"convert": handleSheetConvert,
			},
		},
		{
			Slug:    "archive-manager",
			Support: SupportFull,
			Example: map[string]any{"operation": "list", "input_path": "bundle.zip"},
			Ops: map[string]OpHandler{
				"list":        handleArchiveList,
				"extract_one": handleArchiveExtractOne,
				"extract_all": handleArchiveExtractAll,
				"create":      handleArchiveCreate,
			},
		},
		{
			Slug:    "qr-code",
			Support: SupportFull,
			Example: map[string]any{"operation": "encode", "text": "https://libreutils.org", "format": "svg"},
			Ops: map[string]OpHandler{
				"encode": handleQREncode,
				"decode": handleQRDecode,
			},
		},
		{
			Slug:    "metadata-scrubber",
			Support: SupportFull,
			Example: map[string]any{"operation": "scrub", "input_path": "photo.jpg", "output_path": "clean.jpg"},
			Ops: map[string]OpHandler{
				"detect": handleMetadataDetect,
				"scrub":  handleMetadataScrub,
			},
		},
	}
}

func parseRotationsMap(raw map[string]int) (map[int]int, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make(map[int]int, len(raw))
	for k, deg := range raw {
		p, err := strconv.Atoi(k)
		if err != nil || p <= 0 {
			return nil, mcp.ErrInvalidInput(fmt.Sprintf("invalid page number %q in rotations", k)).WithPath("rotations")
		}
		out[p] = deg
	}
	return out, nil
}

func handlePDFInspect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, pdftool.MaxPDFBytes)
	if err != nil {
		return mcp.CallResult{}, err
	}
	doc, err := pdftool.Parse(data)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(doc.Info())
}

func handlePDFMerge(ctx context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPaths []string `json:"input_paths"`
		OutputPath string   `json:"output_path"`
		Overwrite  bool     `json:"overwrite"`
		CreateDirs bool     `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.InputPaths) < 2 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("input_paths must contain at least 2 PDF files").WithPath("input_paths")
	}
	inputs := make([][]byte, 0, len(in.InputPaths))
	var totalBytes int64
	for _, p := range in.InputPaths {
		if ctx.Err() != nil {
			return mcp.CallResult{}, mcp.ErrInternal("cancelled")
		}
		data, err := sb.ReadFile(p, pdftool.MaxPDFBytes)
		if err != nil {
			return mcp.CallResult{}, err
		}
		totalBytes += int64(len(data))
		if totalBytes > sb.MaxInputBytes {
			return mcp.CallResult{}, mcp.ErrTooLarge("combined PDF input exceeds max input limit")
		}
		inputs = append(inputs, data)
	}
	merged, err := pdftool.Merge(inputs)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, merged, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	doc, _ := pdftool.Parse(merged)
	pageCount := 0
	if doc != nil {
		pageCount = doc.Info().PageCount
	}
	return mcp.SuccessResult(map[string]any{
		"merged_files": len(inputs),
		"page_count":   pageCount,
		"output":       outInfo,
	})
}

func handlePDFExtract(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string         `json:"input_path"`
		InputBase64 string         `json:"input_base64"`
		Ranges      string         `json:"ranges"`
		Rotations   map[string]int `json:"rotations"`
		OutputPath  string         `json:"output_path"`
		Overwrite   bool           `json:"overwrite"`
		CreateDirs  bool           `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, pdftool.MaxPDFBytes)
	if err != nil {
		return mcp.CallResult{}, err
	}
	rots, err := parseRotationsMap(in.Rotations)
	if err != nil {
		return mcp.CallResult{}, err
	}
	outPDF, err := pdftool.ExtractAndRotate(data, in.Ranges, rots)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, outPDF, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{"output": outInfo})
}

func handlePDFSplit(ctx context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath     string         `json:"input_path"`
		InputBase64   string         `json:"input_base64"`
		Ranges        string         `json:"ranges"`
		Rotations     map[string]int `json:"rotations"`
		SplitEachPage bool           `json:"split_each_page"`
		OutputDir     string         `json:"output_dir"`
		Overwrite     bool           `json:"overwrite"`
		CreateDirs    bool           `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	outDir, err := sb.CleanRelPath(in.OutputDir)
	if err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, pdftool.MaxPDFBytes)
	if err != nil {
		return mcp.CallResult{}, err
	}
	rots, err := parseRotationsMap(in.Rotations)
	if err != nil {
		return mcp.CallResult{}, err
	}
	parts, labels, err := pdftool.SplitParts(data, in.Ranges, rots, in.SplitEachPage)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	written := make([]mcp.FileWriteResult, 0, len(parts))
	for i, part := range parts {
		if ctx.Err() != nil {
			return mcp.CallResult{}, mcp.ErrInternal("cancelled")
		}
		label := fmt.Sprintf("part-%d", i+1)
		if i < len(labels) && labels[i] != "" {
			label = strings.ReplaceAll(labels[i], "/", "-")
		}
		target := path.Join(outDir, fmt.Sprintf("split-%s.pdf", label))
		wRes, err := sb.WriteFile(target, part, mcp.WriteOptions{
			Overwrite:  in.Overwrite,
			CreateDirs: in.CreateDirs,
		})
		if err != nil {
			return mcp.CallResult{}, err
		}
		written = append(written, wRes)
	}
	return mcp.SuccessResult(map[string]any{
		"count": len(written),
		"files": written,
	})
}

func handleDocConvert(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath    string `json:"input_path"`
		InputBase64  string `json:"input_base64"`
		Text         string `json:"text"`
		SourceName   string `json:"source_name"`
		TargetFormat string `json:"target_format"`
		PageSize     string `json:"page_size"`
		OutputPath   string `json:"output_path"`
		Overwrite    bool   `json:"overwrite"`
		CreateDirs   bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.TargetFormat, "target_format"); err != nil {
		return mcp.CallResult{}, err
	}

	sources := 0
	if in.Text != "" {
		sources++
	}
	if in.InputPath != "" {
		sources++
	}
	if in.InputBase64 != "" {
		sources++
	}
	if sources != 1 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("provide exactly one of text, input_path, or input_base64")
	}

	var doc *docconv.Document
	var err error
	if in.Text != "" {
		name := stringOrDefault(in.SourceName, "input.md")
		doc, err = docconv.ReadText(in.Text, strings.ToLower(name))
	} else {
		var data []byte
		var detectedName string
		data, detectedName, err = sb.ReadInputBytes(in.InputPath, in.InputBase64, docconv.MaxInput)
		if err != nil {
			return mcp.CallResult{}, err
		}
		name := firstNonEmpty(in.SourceName, detectedName)
		doc, err = docconv.Read(data, name)
	}
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	out, err := docconv.Convert(doc, strings.ToLower(in.TargetFormat), docconv.Options{
		PageSize: stringOrDefault(in.PageSize, "a4"),
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	res := map[string]any{
		"target_format": strings.ToLower(in.TargetFormat),
		"stats":         doc.Stats(),
		"notes":         out.Notes,
	}
	isTextTarget := in.TargetFormat == "md" || in.TargetFormat == "html" || in.TargetFormat == "txt"
	if in.OutputPath == "" && isTextTarget && int64(len(out.Data)) <= sb.InlineMaxBytes {
		res["untrusted"] = map[string]any{"text": string(out.Data)}
		res["bytes"] = len(out.Data)
		return mcp.SuccessResult(res)
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, out.Data, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	res["output"] = outInfo
	return mcp.SuccessResult(res)
}

func handleSheetConvert(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath    string `json:"input_path"`
		InputBase64  string `json:"input_base64"`
		Text         string `json:"text"`
		SourceName   string `json:"source_name"`
		TargetFormat string `json:"target_format"`
		Sheet        int    `json:"sheet"`
		Header       *bool  `json:"header"`
		Delimiter    string `json:"delimiter"`
		BOM          bool   `json:"bom"`
		Objects      bool   `json:"objects"`
		Pretty       *bool  `json:"pretty"`
		AllSheets    bool   `json:"all_sheets"`
		OutputPath   string `json:"output_path"`
		Overwrite    bool   `json:"overwrite"`
		CreateDirs   bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.TargetFormat, "target_format"); err != nil {
		return mcp.CallResult{}, err
	}
	delim, err := parseSingleRune(in.Delimiter)
	if err != nil {
		return mcp.CallResult{}, err
	}

	sources := 0
	if in.Text != "" {
		sources++
	}
	if in.InputPath != "" {
		sources++
	}
	if in.InputBase64 != "" {
		sources++
	}
	if sources != 1 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("provide exactly one of text, input_path, or input_base64")
	}

	var data []byte
	var name string
	if in.Text != "" {
		data = []byte(in.Text)
		name = stringOrDefault(in.SourceName, "sheet.csv")
	} else {
		var detectedName string
		data, detectedName, err = sb.ReadInputBytes(in.InputPath, in.InputBase64, sheetconv.MaxInput)
		if err != nil {
			return mcp.CallResult{}, err
		}
		name = firstNonEmpty(in.SourceName, detectedName)
	}

	wb, err := sheetconv.Read(data, name)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	target := strings.ToLower(in.TargetFormat)
	outBytes, err := sheetconv.Convert(wb, target, in.Sheet, sheetconv.Options{
		Header:    boolOrDefaultTrue(in.Header),
		Delimiter: delim,
		BOM:       in.BOM,
		Objects:   in.Objects,
		Pretty:    boolOrDefaultTrue(in.Pretty),
		AllSheets: in.AllSheets,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	res := map[string]any{
		"target_format": target,
		"sheet_count":   len(wb.Sheets),
	}
	isTextTarget := target == "csv" || target == "tsv" || target == "json" || target == "md"
	if in.OutputPath == "" && isTextTarget && int64(len(outBytes)) <= sb.InlineMaxBytes {
		res["untrusted"] = map[string]any{"text": string(outBytes)}
		res["bytes"] = len(outBytes)
		return mcp.SuccessResult(res)
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, outBytes, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	res["output"] = outInfo
	return mcp.SuccessResult(res)
}

func clampArchiveLimits(limits archive.Limits, maxBytes int64) archive.Limits {
	if maxBytes <= 0 {
		return limits
	}
	if limits.MaxFileSize <= 0 || limits.MaxFileSize > maxBytes {
		limits.MaxFileSize = maxBytes
	}
	if limits.MaxTotalSize <= 0 || limits.MaxTotalSize > maxBytes {
		limits.MaxTotalSize = maxBytes
	}
	if limits.MaxInflatedBytes <= 0 || limits.MaxInflatedBytes > maxBytes {
		limits.MaxInflatedBytes = maxBytes
	}
	return limits
}

func classifyArchiveError(err error) error {
	if errors.Is(err, archive.ErrSizeLimitExceeded) || errors.Is(err, archive.ErrFileLimitExceeded) {
		return mcp.ErrTooLarge(err.Error())
	}
	if errors.Is(err, archive.ErrZipSlip) {
		return mcp.ErrPathDenied(err.Error())
	}
	return mcp.ErrInvalidInput(err.Error())
}

func openArchiveSource(sb *mcp.Sandbox, inputPath, inputBase64, filename, format, password, passwordEnv, passwordFile string) (archive.Source, io.Closer, archive.Limits, error) {
	var pass string
	if password != "" || passwordEnv != "" || passwordFile != "" {
		var err error
		pass, err = sb.ResolveSecret(password, passwordEnv, passwordFile)
		if err != nil {
			return archive.Source{}, nil, archive.Limits{}, err
		}
	}

	if inputPath != "" && inputBase64 != "" {
		return archive.Source{}, nil, archive.Limits{}, mcp.ErrInvalidInput("provide either input_path or input_base64, not both")
	}
	if inputPath == "" && inputBase64 == "" {
		return archive.Source{}, nil, archive.Limits{}, mcp.ErrInvalidInput("either input_path or input_base64 is required")
	}

	if inputPath != "" {
		f, size, err := sb.OpenRead(inputPath)
		if err != nil {
			return archive.Source{}, nil, archive.Limits{}, err
		}
		if size > sb.MaxInputBytes {
			_ = f.Close()
			return archive.Source{}, nil, archive.Limits{}, mcp.ErrTooLarge(fmt.Sprintf("archive %q is %d bytes, exceeding the %d byte limit", inputPath, size, sb.MaxInputBytes))
		}
		src := archive.Source{
			Name:     firstNonEmpty(filename, path.Base(inputPath)),
			Reader:   f,
			Size:     size,
			Format:   archive.Format(format),
			Password: pass,
		}
		return src, f, clampArchiveLimits(archive.StreamingLimits(size), sb.MaxInputBytes), nil
	}

	data, _, err := sb.ReadInputBytes("", inputBase64, 0)
	if err != nil {
		return archive.Source{}, nil, archive.Limits{}, err
	}
	src := archive.Source{
		Name:     firstNonEmpty(filename, "archive"),
		Data:     data,
		Format:   archive.Format(format),
		Password: pass,
	}
	return src, nil, clampArchiveLimits(archive.DefaultLimits(), sb.MaxInputBytes), nil
}

func handleArchiveList(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath    string `json:"input_path"`
		InputBase64  string `json:"input_base64"`
		Filename     string `json:"filename"`
		Format       string `json:"format"`
		Password     string `json:"password"`
		PasswordEnv  string `json:"password_env"`
		PasswordFile string `json:"password_file"`
		MaxFiles     int    `json:"max_files"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	src, closer, limits, err := openArchiveSource(sb, in.InputPath, in.InputBase64, in.Filename, in.Format, in.Password, in.PasswordEnv, in.PasswordFile)
	if err != nil {
		return mcp.CallResult{}, err
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	if in.MaxFiles > 0 && in.MaxFiles < limits.MaxFiles {
		limits.MaxFiles = in.MaxFiles
	}
	res, err := archive.List(src, limits)
	if err != nil {
		return mcp.CallResult{}, classifyArchiveError(err)
	}
	return mcp.SuccessResult(map[string]any{
		"format":    res.Format,
		"encrypted": res.Encrypted,
		"unlocked":  res.Unlocked,
		"truncated": res.Truncated,
		"count":     len(res.Entries),
		"untrusted": map[string]any{
			"entries": res.Entries,
			"skipped": res.Skipped,
		},
	})
}

func handleArchiveExtractOne(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath    string `json:"input_path"`
		InputBase64  string `json:"input_base64"`
		Filename     string `json:"filename"`
		EntryName    string `json:"entry_name"`
		Password     string `json:"password"`
		PasswordEnv  string `json:"password_env"`
		PasswordFile string `json:"password_file"`
		OutputPath   string `json:"output_path"`
		Overwrite    bool   `json:"overwrite"`
		CreateDirs   bool   `json:"create_dirs"`
		MaxBytes     int64  `json:"max_bytes"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if err := requireNonEmptyTrimmed(in.EntryName, "entry_name"); err != nil {
		return mcp.CallResult{}, err
	}
	src, closer, limits, err := openArchiveSource(sb, in.InputPath, in.InputBase64, in.Filename, "", in.Password, in.PasswordEnv, in.PasswordFile)
	if err != nil {
		return mcp.CallResult{}, err
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	if in.MaxBytes > 0 {
		maxBytes := min(in.MaxBytes, sb.MaxInputBytes)
		prev, err := archive.ExtractOneBounded(src, in.EntryName, maxBytes, limits)
		if err != nil {
			return mcp.CallResult{}, classifyArchiveError(err)
		}
		outInfo, err := sb.WriteOutputBytes(in.OutputPath, prev.Data, mcp.WriteOptions{
			Overwrite:  in.Overwrite,
			CreateDirs: in.CreateDirs,
		})
		if err != nil {
			return mcp.CallResult{}, err
		}
		return mcp.SuccessResult(map[string]any{
			"entry":     prev.Name,
			"truncated": prev.Truncated,
			"output":    outInfo,
		})
	}

	ef, err := archive.ExtractOne(src, in.EntryName, limits)
	if err != nil {
		return mcp.CallResult{}, classifyArchiveError(err)
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, ef.Data, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"entry":  ef.Name,
		"output": outInfo,
	})
}

func handleArchiveExtractAll(ctx context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath     string `json:"input_path"`
		InputBase64   string `json:"input_base64"`
		Filename      string `json:"filename"`
		OutputDir     string `json:"output_dir"`
		Password      string `json:"password"`
		PasswordEnv   string `json:"password_env"`
		PasswordFile  string `json:"password_file"`
		Overwrite     bool   `json:"overwrite"`
		CreateDirs    bool   `json:"create_dirs"`
		MaxFiles      int    `json:"max_files"`
		MaxTotalBytes int64  `json:"max_total_bytes"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	outDir, err := sb.CleanRelPath(in.OutputDir)
	if err != nil {
		return mcp.CallResult{}, err
	}
	src, closer, limits, err := openArchiveSource(sb, in.InputPath, in.InputBase64, in.Filename, "", in.Password, in.PasswordEnv, in.PasswordFile)
	if err != nil {
		return mcp.CallResult{}, err
	}
	if closer != nil {
		defer func() { _ = closer.Close() }()
	}
	if in.MaxFiles > 0 && in.MaxFiles < limits.MaxFiles {
		limits.MaxFiles = in.MaxFiles
	}
	if in.MaxTotalBytes > 0 && in.MaxTotalBytes < limits.MaxTotalSize {
		limits.MaxTotalSize = in.MaxTotalBytes
	}
	if limits.MaxTotalSize > sb.MaxInputBytes {
		limits.MaxTotalSize = sb.MaxInputBytes
	}

	ext, err := archive.OpenExtractor(src, limits)
	if err != nil {
		return mcp.CallResult{}, classifyArchiveError(err)
	}
	defer ext.Close()

	var written []mcp.FileWriteResult
	var totalBytes int64
	for {
		if ctx.Err() != nil {
			return mcp.CallResult{}, mcp.ErrInternal("archive extraction cancelled")
		}
		ef, err := ext.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return mcp.CallResult{}, classifyArchiveError(err)
		}
		if ef.IsDir {
			continue
		}
		cleanEntry, sErr := archive.SanitizePath(ef.Name)
		if sErr != nil {
			return mcp.CallResult{}, mcp.ErrPathDenied(fmt.Sprintf("unsafe archive entry %q: %v", ef.Name, sErr))
		}
		totalBytes += int64(len(ef.Data))
		if totalBytes > limits.MaxTotalSize {
			return mcp.CallResult{}, mcp.ErrTooLarge("extracted archive exceeds total size limit")
		}
		if len(written)+1 > limits.MaxFiles {
			return mcp.CallResult{}, mcp.ErrTooLarge("extracted archive exceeds entry count limit")
		}
		target := path.Join(outDir, cleanEntry)
		wRes, err := sb.WriteFile(target, ef.Data, mcp.WriteOptions{
			Overwrite:  in.Overwrite,
			CreateDirs: true,
		})
		if err != nil {
			return mcp.CallResult{}, err
		}
		written = append(written, wRes)
	}
	return mcp.SuccessResult(map[string]any{
		"format":      ext.Format(),
		"count":       len(written),
		"total_bytes": totalBytes,
		"untrusted": map[string]any{
			"files":   written,
			"skipped": ext.Skipped(),
		},
	})
}

func handleArchiveCreate(ctx context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPaths   []string `json:"input_paths"`
		Format       string   `json:"format"`
		Level        string   `json:"level"`
		Password     string   `json:"password"`
		PasswordEnv  string   `json:"password_env"`
		PasswordFile string   `json:"password_file"`
		OutputPath   string   `json:"output_path"`
		Overwrite    bool     `json:"overwrite"`
		CreateDirs   bool     `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	if len(in.InputPaths) == 0 {
		return mcp.CallResult{}, mcp.ErrInvalidInput("input_paths must contain at least one file").WithPath("input_paths")
	}
	var pass string
	if in.Password != "" || in.PasswordEnv != "" || in.PasswordFile != "" {
		var err error
		pass, err = sb.ResolveSecret(in.Password, in.PasswordEnv, in.PasswordFile)
		if err != nil {
			return mcp.CallResult{}, err
		}
	}

	files := make([]archive.InputFile, 0, len(in.InputPaths))
	var totalBytes int64
	for _, p := range in.InputPaths {
		if ctx.Err() != nil {
			return mcp.CallResult{}, mcp.ErrInternal("cancelled")
		}
		clean, err := sb.CleanRelPath(p)
		if err != nil {
			return mcp.CallResult{}, err
		}
		data, err := sb.ReadFile(clean, 0)
		if err != nil {
			return mcp.CallResult{}, err
		}
		totalBytes += int64(len(data))
		if totalBytes > sb.MaxInputBytes {
			return mcp.CallResult{}, mcp.ErrTooLarge("combined archive inputs exceed max input limit")
		}
		files = append(files, archive.InputFile{Name: clean, Data: data})
	}

	data, err := archive.CreateWithOptions(files, archive.Format(strings.ToLower(in.Format)), archive.CreateOptions{
		Level:    archive.CompressionLevel(strings.ToLower(in.Level)),
		Password: pass,
	})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, data, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"format": strings.ToLower(in.Format),
		"files":  len(files),
		"output": outInfo,
	})
}

func handleQREncode(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		Text        string `json:"text"`
		PayloadType string `json:"payload_type"`
		WiFi        *struct {
			SSID     string `json:"ssid"`
			Password string `json:"password"`
			Security string `json:"security"`
			Hidden   bool   `json:"hidden"`
		} `json:"wifi"`
		VCard *qrcode.Contact `json:"vcard"`
		Email *struct {
			To      string `json:"to"`
			Subject string `json:"subject"`
			Body    string `json:"body"`
		} `json:"email"`
		Level      string `json:"level"`
		Format     string `json:"format"`
		Scale      int    `json:"scale"`
		Margin     *int   `json:"margin"`
		FG         string `json:"fg"`
		BG         string `json:"bg"`
		OutputPath string `json:"output_path"`
		Overwrite  bool   `json:"overwrite"`
		CreateDirs bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}

	payload := in.Text
	var err error
	switch stringOrDefault(strings.ToLower(in.PayloadType), "text") {
	case "text":
		if payload == "" {
			return mcp.CallResult{}, mcp.ErrInvalidInput("text is required when payload_type is text").WithPath("text")
		}
	case "wifi":
		if in.WiFi == nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput("wifi object is required").WithPath("wifi")
		}
		payload, err = qrcode.FormatWiFi(in.WiFi.SSID, in.WiFi.Password, in.WiFi.Security, in.WiFi.Hidden)
	case "vcard":
		if in.VCard == nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput("vcard object is required").WithPath("vcard")
		}
		payload, err = qrcode.FormatVCard(*in.VCard)
	case "email":
		if in.Email == nil {
			return mcp.CallResult{}, mcp.ErrInvalidInput("email object is required").WithPath("email")
		}
		payload, err = qrcode.FormatEmail(in.Email.To, in.Email.Subject, in.Email.Body)
	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unsupported payload_type %q", in.PayloadType)).WithPath("payload_type")
	}
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	level := qrcode.Level(stringOrDefault(strings.ToUpper(in.Level), string(qrcode.LevelM)))
	code, err := qrcode.Encode(payload, level)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}

	margin := intOrDefault(in.Margin, 4)
	fg := stringOrDefault(in.FG, "#000000")
	bg := stringOrDefault(in.BG, "#ffffff")
	format := stringOrDefault(strings.ToLower(in.Format), "svg")

	switch format {
	case "svg":
		svg := code.ToSVG(margin, fg, bg)
		res := map[string]any{
			"format":  "svg",
			"version": code.Version,
			"size":    code.Size,
			"level":   string(code.Level),
		}
		if in.OutputPath != "" {
			outInfo, err := sb.WriteOutputBytes(in.OutputPath, []byte(svg), mcp.WriteOptions{
				Overwrite:  in.Overwrite,
				CreateDirs: in.CreateDirs,
			})
			if err != nil {
				return mcp.CallResult{}, err
			}
			res["output"] = outInfo
		} else {
			res["svg"] = svg
		}
		return mcp.SuccessResult(res)

	case "png":
		scale := in.Scale
		if scale <= 0 {
			scale = 8
		}
		darkRGBA, err := parseColorBytes(fg, [4]byte{0, 0, 0, 255})
		if err != nil {
			return mcp.CallResult{}, err
		}
		lightRGBA, err := parseColorBytes(bg, [4]byte{255, 255, 255, 255})
		if err != nil {
			return mcp.CallResult{}, err
		}
		pix, w, h := code.RenderRGBA(scale, margin, darkRGBA, lightRGBA)
		img := &image.NRGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return mcp.CallResult{}, mcp.ErrInternal("encoding QR PNG: " + err.Error())
		}
		outInfo, err := sb.WriteOutputBytes(in.OutputPath, buf.Bytes(), mcp.WriteOptions{
			Overwrite:  in.Overwrite,
			CreateDirs: in.CreateDirs,
		})
		if err != nil {
			return mcp.CallResult{}, err
		}
		return mcp.SuccessResult(map[string]any{
			"format":  "png",
			"version": code.Version,
			"size":    code.Size,
			"width":   w,
			"height":  h,
			"output":  outInfo,
		})

	default:
		return mcp.CallResult{}, mcp.ErrInvalidInput(fmt.Sprintf("unsupported QR format %q (use svg or png)", format)).WithPath("format")
	}
}

func parseColorBytes(hexStr string, def [4]byte) ([4]byte, error) {
	if hexStr == "" {
		return def, nil
	}
	c, err := colortool.Parse(hexStr)
	if err != nil {
		return def, mcp.ErrInvalidInput(fmt.Sprintf("invalid color %q: %v", hexStr, err))
	}
	return [4]byte{c.R, c.G, c.B, c.A}, nil
}

func handleQRDecode(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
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
	dec, err := imagecompress.Decode(data, imagecompress.Options{})
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput("decoding QR image: " + err.Error())
	}
	res, err := qrcode.DecodeRGBA(dec.RGBA, dec.Width, dec.Height)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	return mcp.SuccessResult(map[string]any{
		"version": res.Version,
		"level":   res.Level,
		"kind":    qrcode.DescribePayload(res.Text),
		"untrusted": map[string]any{
			"text": res.Text,
		},
	})
}

func handleMetadataDetect(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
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
	format := metadatascrubber.DetectFormat(data)
	return mcp.SuccessResult(map[string]any{
		"format": string(format),
		"bytes":  len(data),
	})
}

func handleMetadataScrub(_ context.Context, sb *mcp.Sandbox, raw json.RawMessage) (mcp.CallResult, error) {
	var in struct {
		InputPath   string `json:"input_path"`
		InputBase64 string `json:"input_base64"`
		OutputPath  string `json:"output_path"`
		Overwrite   bool   `json:"overwrite"`
		CreateDirs  bool   `json:"create_dirs"`
	}
	if err := decodeArgs(raw, &in); err != nil {
		return mcp.CallResult{}, err
	}
	data, _, err := sb.ReadInputBytes(in.InputPath, in.InputBase64, 0)
	if err != nil {
		return mcp.CallResult{}, err
	}
	scrubbed, report, err := metadatascrubber.Scrub(data)
	if err != nil {
		return mcp.CallResult{}, mcp.ErrInvalidInput(err.Error())
	}
	outInfo, err := sb.WriteOutputBytes(in.OutputPath, scrubbed, mcp.WriteOptions{
		Overwrite:  in.Overwrite,
		CreateDirs: in.CreateDirs,
	})
	if err != nil {
		return mcp.CallResult{}, err
	}
	return mcp.SuccessResult(map[string]any{
		"format":                 report.Format,
		"original_size":          report.OriginalSize,
		"scrubbed_size":          report.ScrubbedSize,
		"bytes_removed":          report.BytesRemoved,
		"metadata_bytes_cleared": report.MetadataBytesCleared,
		"fields_removed":         report.FieldsRemoved,
		"kept":                   report.Kept,
		"warnings":               report.Warnings,
		"complete":               report.Complete,
		"untrusted": map[string]any{
			"entries":      report.Entries,
			"kept_entries": report.KeptEntries,
		},
		"output": outInfo,
	})
}
