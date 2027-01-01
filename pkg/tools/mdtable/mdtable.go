// Package mdtable parses CSV, TSV and Markdown tables and formats tabular data
// as pretty-aligned Markdown, compact Markdown, semantic HTML tables and RFC
// 4180 CSV.
//
// It uses only the Go standard library and mirrors the browser script in
// internal/tools/markdown-table/tool.js.
package mdtable

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits bound table dimensions across Go and browser engines.
const (
	MaxRows = 200
	MaxCols = 30
)

// Option describes one selectable option.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ExportFormats lists the supported table export formats.
func ExportFormats() []Option {
	return []Option{
		{ID: "markdown-pretty", Label: "Pretty Markdown"},
		{ID: "markdown-compact", Label: "Compact Markdown"},
		{ID: "html", Label: "HTML <table>"},
		{ID: "csv", Label: "CSV"},
	}
}

// ImportFormats lists the supported table import modes.
func ImportFormats() []Option {
	return []Option{
		{ID: "auto", Label: "Auto-detect"},
		{ID: "markdown", Label: "Markdown Table"},
		{ID: "csv", Label: "CSV"},
		{ID: "tsv", Label: "TSV"},
	}
}

// Alignments lists the supported column alignments.
func Alignments() []Option {
	return []Option{
		{ID: "left", Label: "Left"},
		{ID: "center", Label: "Center"},
		{ID: "right", Label: "Right"},
	}
}

// PresetInfo describes a built-in example table preset.
type PresetInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Table Table  `json:"table"`
}

// Table is a grid of headers, column alignments and body rows.
type Table struct {
	Headers    []string   `json:"headers"`
	Alignments []string   `json:"alignments"`
	Rows       [][]string `json:"rows"`
}

// ImportResult holds the parsed table and detected source format.
type ImportResult struct {
	Table    Table  `json:"table"`
	Detected string `json:"detected"`
	Rows     int    `json:"rows"`
	Cols     int    `json:"cols"`
}

// Presets returns ready-to-use example tables.
func Presets() []PresetInfo {
	return []PresetInfo{
		{
			ID:    "api",
			Label: "API Endpoints",
			Table: Table{
				Headers:    []string{"Method", "Path", "Auth", "Description"},
				Alignments: []string{"center", "left", "center", "left"},
				Rows: [][]string{
					{"GET", "/v1/projects", "Bearer", "List active projects"},
					{"POST", "/v1/projects", "Bearer", "Create a new project"},
					{"DELETE", "/v1/projects/{id}", "Admin", "Archive a project permanently"},
				},
			},
		},
		{
			ID:    "comparison",
			Label: "Comparison Matrix",
			Table: Table{
				Headers:    []string{"Feature", "Local", "Self-Hosted", "Cloud"},
				Alignments: []string{"left", "center", "center", "center"},
				Rows: [][]string{
					{"Offline Mode", "Yes", "Yes", "No"},
					{"Zero Telemetry", "Yes", "Yes", "Optional"},
					{"Custom Domain", "No", "Yes", "Yes"},
					{"Monthly Cost", "$0", "Server only", "Per seat"},
				},
			},
		},
		{
			ID:    "release",
			Label: "Release Matrix",
			Table: Table{
				Headers:    []string{"Version", "Date", "Status", "Notes"},
				Alignments: []string{"left", "center", "center", "left"},
				Rows: [][]string{
					{"v0.6.0", "2027-01-01", "Current", "Final Wave 3 text utilities"},
					{"v0.5.0", "2026-12-15", "Supported", "URL parser & JWT signer"},
					{"v0.4.0", "2026-11-20", "Archived", "Initial offline PWA launch"},
				},
			},
		},
	}
}

// Export formats a Table as Pretty Markdown, Compact Markdown, HTML, or CSV.
func Export(tbl Table, format string) (string, error) {
	if format == "" {
		format = "markdown-pretty"
	}
	cols := len(tbl.Headers)
	if cols == 0 {
		return "", errors.New("table must have at least one column")
	}
	if cols > MaxCols {
		return "", fmt.Errorf("table exceeds the %d column limit", MaxCols)
	}
	if len(tbl.Rows) > MaxRows {
		return "", fmt.Errorf("table exceeds the %d row limit", MaxRows)
	}

	aligns := make([]string, cols)
	for i := range cols {
		a := "left"
		if i < len(tbl.Alignments) && tbl.Alignments[i] != "" {
			a = tbl.Alignments[i]
		}
		switch a {
		case "left", "center", "right":
			aligns[i] = a
		default:
			return "", fmt.Errorf("unknown alignment %q at column %d", a, i+1)
		}
	}

	normRows := make([][]string, len(tbl.Rows))
	for r, row := range tbl.Rows {
		out := make([]string, cols)
		for c := range cols {
			if c < len(row) {
				out[c] = row[c]
			}
		}
		normRows[r] = out
	}

	switch format {
	case "markdown-pretty":
		return exportMarkdown(tbl.Headers, aligns, normRows, true), nil
	case "markdown-compact":
		return exportMarkdown(tbl.Headers, aligns, normRows, false), nil
	case "html":
		return exportHTML(tbl.Headers, aligns, normRows), nil
	case "csv":
		return exportCSV(tbl.Headers, normRows), nil
	default:
		return "", fmt.Errorf("unknown export format %q", format)
	}
}

func escapeMarkdownCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\n", "<br>")
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.TrimSpace(s)
}

func exportMarkdown(headers, aligns []string, rows [][]string, pretty bool) string {
	cols := len(headers)
	escHeaders := make([]string, cols)
	for c, h := range headers {
		escHeaders[c] = escapeMarkdownCell(h)
	}
	escRows := make([][]string, len(rows))
	for r, row := range rows {
		escRows[r] = make([]string, cols)
		for c, cell := range row {
			escRows[r][c] = escapeMarkdownCell(cell)
		}
	}

	if !pretty {
		lines := make([]string, 0, len(rows)+2)
		lines = append(lines, "| "+strings.Join(escHeaders, " | ")+" |")
		seps := make([]string, cols)
		for c, a := range aligns {
			switch a {
			case "center":
				seps[c] = ":---:"
			case "right":
				seps[c] = "---:"
			default:
				seps[c] = "---"
			}
		}
		lines = append(lines, "| "+strings.Join(seps, " | ")+" |")
		for _, row := range escRows {
			lines = append(lines, "| "+strings.Join(row, " | ")+" |")
		}
		return strings.Join(lines, "\n")
	}

	widths := make([]int, cols)
	for c := range cols {
		minW := 3
		switch aligns[c] {
		case "center":
			minW = 5
		case "right":
			minW = 4
		}
		w := max(utf8.RuneCountInString(escHeaders[c]), minW)
		for _, row := range escRows {
			if cw := utf8.RuneCountInString(row[c]); cw > w {
				w = cw
			}
		}
		widths[c] = w
	}

	padCell := func(cell string, width int, align string) string {
		gap := width - utf8.RuneCountInString(cell)
		if gap <= 0 {
			return cell
		}
		switch align {
		case "center":
			left := gap / 2
			right := gap - left
			return strings.Repeat(" ", left) + cell + strings.Repeat(" ", right)
		case "right":
			return strings.Repeat(" ", gap) + cell
		default:
			return cell + strings.Repeat(" ", gap)
		}
	}

	lines := make([]string, 0, len(rows)+2)
	headParts := make([]string, cols)
	sepParts := make([]string, cols)
	for c := range cols {
		headParts[c] = padCell(escHeaders[c], widths[c], aligns[c])
		switch aligns[c] {
		case "center":
			sepParts[c] = ":" + strings.Repeat("-", widths[c]-2) + ":"
		case "right":
			sepParts[c] = strings.Repeat("-", widths[c]-1) + ":"
		default:
			sepParts[c] = strings.Repeat("-", widths[c])
		}
	}
	lines = append(lines, "| "+strings.Join(headParts, " | ")+" |")
	lines = append(lines, "| "+strings.Join(sepParts, " | ")+" |")

	for _, row := range escRows {
		parts := make([]string, cols)
		for c := range cols {
			parts[c] = padCell(row[c], widths[c], aligns[c])
		}
		lines = append(lines, "| "+strings.Join(parts, " | ")+" |")
	}
	return strings.Join(lines, "\n")
}

func escapeHTMLCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "\n", "<br>")
	return s
}

func exportHTML(headers, aligns []string, rows [][]string) string {
	var b strings.Builder
	b.WriteString("<table>\n  <thead>\n    <tr>\n")
	for c, h := range headers {
		attr := ""
		if aligns[c] == "center" || aligns[c] == "right" {
			attr = ` align="` + aligns[c] + `"`
		}
		fmt.Fprintf(&b, "      <th%s>%s</th>\n", attr, escapeHTMLCell(h))
	}
	b.WriteString("    </tr>\n  </thead>\n  <tbody>\n")
	for _, row := range rows {
		b.WriteString("    <tr>\n")
		for c, cell := range row {
			attr := ""
			if aligns[c] == "center" || aligns[c] == "right" {
				attr = ` align="` + aligns[c] + `"`
			}
			fmt.Fprintf(&b, "      <td%s>%s</td>\n", attr, escapeHTMLCell(cell))
		}
		b.WriteString("    </tr>\n")
	}
	b.WriteString("  </tbody>\n</table>")
	return b.String()
}

func escapeCSVField(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if strings.ContainsAny(s, ",\"\n\r") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func exportCSV(headers []string, rows [][]string) string {
	lines := make([]string, 0, len(rows)+1)
	headParts := make([]string, len(headers))
	for i, h := range headers {
		headParts[i] = escapeCSVField(h)
	}
	lines = append(lines, strings.Join(headParts, ","))
	for _, row := range rows {
		parts := make([]string, len(row))
		for i, cell := range row {
			parts[i] = escapeCSVField(cell)
		}
		lines = append(lines, strings.Join(parts, ","))
	}
	return strings.Join(lines, "\n")
}

// Import parses a Markdown table, CSV, or TSV string into a Table.
func Import(input, format string) (ImportResult, error) {
	if format == "" {
		format = "auto"
	}
	switch format {
	case "auto", "markdown", "csv", "tsv":
	default:
		return ImportResult{}, fmt.Errorf("unknown import format %q", format)
	}

	normalized := strings.ReplaceAll(input, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	trimmed := strings.TrimSpace(normalized)
	if trimmed == "" {
		return ImportResult{}, errors.New("paste a CSV, TSV, or Markdown table to import")
	}

	detected := format
	if format == "auto" {
		detected = detectFormat(trimmed)
	}

	var tbl Table
	var err error
	switch detected {
	case "markdown":
		tbl, err = parseMarkdown(trimmed)
	case "tsv":
		tbl, err = parseDelimited(trimmed, '\t', "TSV")
	case "csv":
		tbl, err = parseDelimited(trimmed, ',', "CSV")
	}
	if err != nil {
		return ImportResult{}, err
	}

	if len(tbl.Headers) > MaxCols {
		return ImportResult{}, fmt.Errorf("imported table has %d columns, exceeding the %d column limit", len(tbl.Headers), MaxCols)
	}
	if len(tbl.Rows) > MaxRows {
		return ImportResult{}, fmt.Errorf("imported table has %d rows, exceeding the %d row limit", len(tbl.Rows), MaxRows)
	}

	return ImportResult{
		Table:    tbl,
		Detected: detected,
		Rows:     len(tbl.Rows),
		Cols:     len(tbl.Headers),
	}, nil
}

func detectFormat(trimmed string) string {
	lines := nonEmptyLines(trimmed)
	if len(lines) >= 2 && isMarkdownSeparator(lines[1]) {
		return "markdown"
	}
	first := lines[0]
	tabs := strings.Count(first, "\t")
	commas := strings.Count(first, ",")
	if tabs > 0 && tabs >= commas {
		return "tsv"
	}
	return "csv"
}

func nonEmptyLines(s string) []string {
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

func isMarkdownSeparator(line string) bool {
	cells, ok := splitMarkdownRow(line)
	if !ok || len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		c := strings.TrimSpace(cell)
		if !isSeparatorCell(c) {
			return false
		}
	}
	return true
}

func isSeparatorCell(c string) bool {
	if c == "" {
		return false
	}
	start := 0
	end := len(c)
	if c[0] == ':' {
		start++
	}
	if end > start && c[end-1] == ':' {
		end--
	}
	dashes := c[start:end]
	if len(dashes) < 1 {
		return false
	}
	for i := range len(dashes) {
		if dashes[i] != '-' {
			return false
		}
	}
	return true
}

func parseAlignment(cell string) string {
	c := strings.TrimSpace(cell)
	left := strings.HasPrefix(c, ":")
	right := strings.HasSuffix(c, ":")
	switch {
	case left && right:
		return "center"
	case right:
		return "right"
	default:
		return "left"
	}
}

// splitMarkdownRow splits one Markdown table line on unescaped '|'.
func splitMarkdownRow(line string) ([]string, bool) {
	s := strings.TrimSpace(line)
	if !strings.Contains(s, "|") {
		return nil, false
	}
	var cells []string
	var cur strings.Builder
	escaped := false
	for i := range len(s) {
		ch := s[i]
		if escaped {
			if ch == '|' {
				cur.WriteByte('|')
			} else {
				cur.WriteByte('\\')
				cur.WriteByte(ch)
			}
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '|' {
			cells = append(cells, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if escaped {
		cur.WriteByte('\\')
	}
	cells = append(cells, cur.String())

	// Strip optional outer pipes.
	if len(cells) > 0 && strings.TrimSpace(cells[0]) == "" && strings.HasPrefix(s, "|") {
		cells = cells[1:]
	}
	if len(cells) > 0 && strings.TrimSpace(cells[len(cells)-1]) == "" && strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		cells = cells[:len(cells)-1]
	}
	return cells, len(cells) > 0
}

func unescapeMarkdownCell(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = strings.ReplaceAll(s, "<BR>", "\n")
	return s
}

func parseMarkdown(trimmed string) (Table, error) {
	lines := nonEmptyLines(trimmed)
	if len(lines) < 2 {
		return Table{}, errors.New("malformed Markdown table: need at least a header row and a separator row")
	}
	headerCells, ok := splitMarkdownRow(lines[0])
	if !ok || len(headerCells) == 0 {
		return Table{}, errors.New("malformed Markdown table: header row must use pipe separators")
	}
	sepCells, ok := splitMarkdownRow(lines[1])
	if !ok || len(sepCells) == 0 || !isMarkdownSeparator(lines[1]) {
		return Table{}, errors.New("malformed Markdown table: second line must be a valid separator row (e.g. | --- | --- |)")
	}

	cols := len(headerCells)
	headers := make([]string, cols)
	aligns := make([]string, cols)
	for c := range cols {
		headers[c] = unescapeMarkdownCell(headerCells[c])
		if c < len(sepCells) {
			aligns[c] = parseAlignment(sepCells[c])
		} else {
			aligns[c] = "left"
		}
	}

	rows := make([][]string, 0, len(lines)-2)
	for i := 2; i < len(lines); i++ {
		cells, ok := splitMarkdownRow(lines[i])
		if !ok {
			return Table{}, fmt.Errorf("malformed Markdown table at line %d: missing pipe separators", i+1)
		}
		row := make([]string, cols)
		for c := range cols {
			if c < len(cells) {
				row[c] = unescapeMarkdownCell(cells[c])
			}
		}
		rows = append(rows, row)
	}

	return Table{
		Headers:    headers,
		Alignments: aligns,
		Rows:       rows,
	}, nil
}

func parseDelimited(input string, sep byte, label string) (Table, error) {
	var records [][]string
	var row []string
	var field strings.Builder
	inQuotes := false
	fieldStart := true
	afterClose := false

	i := 0
	n := len(input)
	for i < n {
		ch := input[i]
		if inQuotes {
			if ch == '"' {
				if i+1 < n && input[i+1] == '"' {
					field.WriteByte('"')
					i += 2
					continue
				}
				inQuotes = false
				afterClose = true
				i++
				continue
			}
			field.WriteByte(ch)
			i++
			continue
		}

		if afterClose {
			if ch == sep {
				row = append(row, field.String())
				field.Reset()
				fieldStart = true
				afterClose = false
				i++
				continue
			}
			if ch == '\n' {
				row = append(row, field.String())
				field.Reset()
				records = append(records, row)
				row = nil
				fieldStart = true
				afterClose = false
				i++
				continue
			}
			if ch == ' ' || ch == '\t' {
				if ch != sep {
					i++
					continue
				}
			}
			return Table{}, fmt.Errorf("malformed %s: unexpected character %q after closing quote", label, ch)
		}

		if fieldStart && ch == '"' {
			inQuotes = true
			fieldStart = false
			i++
			continue
		}
		if ch == sep {
			row = append(row, field.String())
			field.Reset()
			fieldStart = true
			i++
			continue
		}
		if ch == '\n' {
			row = append(row, field.String())
			field.Reset()
			records = append(records, row)
			row = nil
			fieldStart = true
			i++
			continue
		}
		field.WriteByte(ch)
		fieldStart = false
		i++
	}

	if inQuotes {
		return Table{}, fmt.Errorf("malformed %s: unclosed quoted field", label)
	}
	if len(row) > 0 || field.Len() > 0 || afterClose {
		row = append(row, field.String())
		records = append(records, row)
	}

	// Filter trailing completely blank rows.
	var clean [][]string
	for _, r := range records {
		if len(r) == 1 && strings.TrimSpace(r[0]) == "" {
			continue
		}
		clean = append(clean, r)
	}
	if len(clean) == 0 {
		return Table{}, fmt.Errorf("malformed %s: no rows found", label)
	}

	maxCols := 0
	for _, r := range clean {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	if maxCols < 2 && len(clean) < 2 {
		return Table{}, fmt.Errorf("input does not look like a %s table: need at least two columns or two rows", label)
	}

	headers := make([]string, maxCols)
	aligns := make([]string, maxCols)
	for c := range maxCols {
		if c < len(clean[0]) {
			headers[c] = strings.TrimSpace(clean[0][c])
		}
		aligns[c] = "left"
	}

	rows := make([][]string, 0, len(clean)-1)
	for r := 1; r < len(clean); r++ {
		out := make([]string, maxCols)
		for c := range maxCols {
			if c < len(clean[r]) {
				out[c] = strings.TrimSpace(clean[r][c])
			}
		}
		rows = append(rows, out)
	}

	return Table{
		Headers:    headers,
		Alignments: aligns,
		Rows:       rows,
	}, nil
}
