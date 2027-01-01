// Package envcmp parses and compares .env configuration files with diagnostic
// reporting for duplicate keys and malformed lines, secret value masking, and
// missing-key template generation.
package envcmp

import (
	"slices"
	"strings"
)

// IssueKind classifies a parser diagnostic.
type IssueKind string

const (
	IssueMalformed     IssueKind = "malformed"
	IssueEmptyKey      IssueKind = "empty_key"
	IssueInvalidKey    IssueKind = "invalid_key"
	IssueUnclosedQuote IssueKind = "unclosed_quote"
	IssueTrailingText  IssueKind = "trailing_text"
	IssueDuplicateKey  IssueKind = "duplicate_key"
)

// Issue describes a syntax warning, error, or duplicate-key occurrence found
// while parsing a .env document.
type Issue struct {
	Line    int       `json:"line"`
	Kind    IssueKind `json:"kind"`
	Key     string    `json:"key,omitempty"`
	Message string    `json:"message"`
}

// Entry is a parsed key-value definition from a .env file.
type Entry struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Line     int    `json:"line"`
	Exported bool   `json:"exported"`
	Quoted   string `json:"quoted,omitempty"` // "", "'", or "\""
}

// Document is the result of parsing a single .env file.
type Document struct {
	Entries    []Entry          `json:"entries"`
	Values     map[string]Entry `json:"values"`
	Order      []string         `json:"order"`
	Issues     []Issue          `json:"issues"`
	Duplicates []string         `json:"duplicates"`
}

// Status classifies a key in a comparison between two .env documents.
type Status string

const (
	StatusMissing   Status = "missing"
	StatusExtra     Status = "extra"
	StatusChanged   Status = "changed"
	StatusUnchanged Status = "unchanged"
)

// DiffRow represents one key in the comparison result.
type DiffRow struct {
	Key        string `json:"key"`
	Status     Status `json:"status"`
	LeftValue  string `json:"leftValue"`
	RightValue string `json:"rightValue"`
	HasLeft    bool   `json:"hasLeft"`
	HasRight   bool   `json:"hasRight"`
	LeftLine   int    `json:"leftLine"`
	RightLine  int    `json:"rightLine"`
}

// Stats summarizes the comparison outcome.
type Stats struct {
	Total           int `json:"total"`
	Missing         int `json:"missing"`
	Extra           int `json:"extra"`
	Changed         int `json:"changed"`
	Unchanged       int `json:"unchanged"`
	LeftKeys        int `json:"leftKeys"`
	RightKeys       int `json:"rightKeys"`
	LeftIssues      int `json:"leftIssues"`
	RightIssues     int `json:"rightIssues"`
	LeftDuplicates  int `json:"leftDuplicates"`
	RightDuplicates int `json:"rightDuplicates"`
}

// Options configures how two .env documents are compared.
type Options struct {
	SortKeys bool `json:"sortKeys"`
}

// Comparison holds the parsed documents, per-key diff rows, and summary stats.
type Comparison struct {
	Left  Document  `json:"left"`
	Right Document  `json:"right"`
	Rows  []DiffRow `json:"rows"`
	Stats Stats     `json:"stats"`
}

// Parse parses a .env file into keys, values, and diagnostics.
// Duplicate keys are reported in Issues and Duplicates; later definitions win.
func Parse(input string) Document {
	doc := Document{
		Entries:    []Entry{},
		Values:     map[string]Entry{},
		Order:      []string{},
		Issues:     []Issue{},
		Duplicates: []string{},
	}

	// Normalize CRLF and CR line endings to LF; strip UTF-8 BOM if present.
	normalized := strings.TrimPrefix(input, "\uFEFF")
	normalized = strings.ReplaceAll(normalized, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")

	lines := strings.Split(normalized, "\n")
	seenDup := map[string]bool{}

	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// Strip optional leading "export" followed by horizontal whitespace.
		work := strings.TrimLeft(raw, " \t")
		exported := false
		if strings.HasPrefix(work, "export") && len(work) > 6 && (work[6] == ' ' || work[6] == '\t') {
			exported = true
			work = strings.TrimLeft(work[6:], " \t")
		}

		eqIdx := strings.IndexByte(work, '=')
		if eqIdx < 0 {
			doc.Issues = append(doc.Issues, Issue{
				Line:    lineNo,
				Kind:    IssueMalformed,
				Message: "Line " + itoa(lineNo) + ": missing '=' separator.",
			})
			continue
		}

		key := strings.TrimSpace(work[:eqIdx])
		if key == "" {
			doc.Issues = append(doc.Issues, Issue{
				Line:    lineNo,
				Kind:    IssueEmptyKey,
				Message: "Line " + itoa(lineNo) + ": key name is empty.",
			})
			continue
		}
		if !isValidKey(key) {
			doc.Issues = append(doc.Issues, Issue{
				Line:    lineNo,
				Kind:    IssueInvalidKey,
				Key:     key,
				Message: "Line " + itoa(lineNo) + ": key \"" + key + "\" contains invalid characters.",
			})
		}

		rest := work[eqIdx+1:]
		valStart := strings.TrimLeft(rest, " \t")
		var value string
		var quoted string

		if valStart != "" && (valStart[0] == '"' || valStart[0] == '\'') {
			quote := valStart[0]
			quoted = string(quote)
			var endLine int
			var unclosed bool
			var trailing string
			value, endLine, unclosed, trailing = parseQuotedValue(quote, valStart[1:], lines, i)
			i = endLine
			if unclosed {
				doc.Issues = append(doc.Issues, Issue{
					Line:    lineNo,
					Kind:    IssueUnclosedQuote,
					Key:     key,
					Message: "Line " + itoa(lineNo) + ": unclosed " + quoteName(quote) + " quote for key \"" + key + "\".",
				})
			} else if trailing != "" {
				doc.Issues = append(doc.Issues, Issue{
					Line:    endLine + 1,
					Kind:    IssueTrailingText,
					Key:     key,
					Message: "Line " + itoa(endLine+1) + ": unexpected characters after closing quote for key \"" + key + "\".",
				})
			}
		} else {
			value = parseUnquotedValue(valStart)
		}

		entry := Entry{
			Key:      key,
			Value:    value,
			Line:     lineNo,
			Exported: exported,
			Quoted:   quoted,
		}
		doc.Entries = append(doc.Entries, entry)

		if prev, exists := doc.Values[key]; exists {
			doc.Issues = append(doc.Issues, Issue{
				Line:    lineNo,
				Kind:    IssueDuplicateKey,
				Key:     key,
				Message: "Line " + itoa(lineNo) + ": duplicate key \"" + key + "\" (previously defined on line " + itoa(prev.Line) + ").",
			})
			if !seenDup[key] {
				seenDup[key] = true
				doc.Duplicates = append(doc.Duplicates, key)
			}
		} else {
			doc.Order = append(doc.Order, key)
		}
		doc.Values[key] = entry
	}

	return doc
}

func isValidKey(key string) bool {
	for i := range len(key) {
		c := key[i]
		isLetter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isLetter {
				return false
			}
		} else if !isLetter && !isDigit && c != '.' && c != '-' {
			return false
		}
	}
	return key != ""
}

func quoteName(q byte) string {
	if q == '"' {
		return "double"
	}
	return "single"
}

func parseUnquotedValue(s string) string {
	// An unquoted inline comment starts at '#' preceded by whitespace (or at index 0).
	for i := range len(s) {
		if s[i] == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimRight(s[:i], " \t")
		}
	}
	return strings.TrimRight(s, " \t")
}

func parseQuotedValue(quote byte, firstRest string, lines []string, startIdx int) (val string, endIdx int, unclosed bool, trailing string) {
	var b strings.Builder
	cur := firstRest
	idx := startIdx

	for {
		escaped := false
		for pos := 0; pos < len(cur); pos++ {
			c := cur[pos]
			if quote == '"' && escaped {
				switch c {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '"':
					b.WriteByte('"')
				case '\\':
					b.WriteByte('\\')
				case '$':
					b.WriteByte('$')
				default:
					b.WriteByte('\\')
					b.WriteByte(c)
				}
				escaped = false
				continue
			}
			if quote == '"' && c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				after := strings.TrimSpace(cur[pos+1:])
				if after != "" && !strings.HasPrefix(after, "#") {
					trailing = after
				}
				return b.String(), idx, false, trailing
			}
			b.WriteByte(c)
		}
		if quote == '"' && escaped {
			b.WriteByte('\\')
		}
		if idx+1 >= len(lines) {
			return b.String(), idx, true, ""
		}
		b.WriteByte('\n')
		idx++
		cur = lines[idx]
	}
}

// Compare parses and compares left and right .env documents.
func Compare(leftInput, rightInput string, opts Options) Comparison {
	left := Parse(leftInput)
	right := Parse(rightInput)

	keys := make([]string, 0, len(left.Order)+len(right.Order))
	seen := make(map[string]bool, len(left.Order)+len(right.Order))
	for _, k := range left.Order {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for _, k := range right.Order {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	if opts.SortKeys {
		slices.Sort(keys)
	}

	rows := make([]DiffRow, 0, len(keys))
	stats := Stats{
		LeftKeys:        len(left.Order),
		RightKeys:       len(right.Order),
		LeftIssues:      len(left.Issues),
		RightIssues:     len(right.Issues),
		LeftDuplicates:  len(left.Duplicates),
		RightDuplicates: len(right.Duplicates),
	}

	for _, key := range keys {
		le, hasL := left.Values[key]
		re, hasR := right.Values[key]
		row := DiffRow{
			Key:      key,
			HasLeft:  hasL,
			HasRight: hasR,
		}
		if hasL {
			row.LeftValue = le.Value
			row.LeftLine = le.Line
		}
		if hasR {
			row.RightValue = re.Value
			row.RightLine = re.Line
		}
		switch {
		case hasL && !hasR:
			row.Status = StatusMissing
			stats.Missing++
		case !hasL && hasR:
			row.Status = StatusExtra
			stats.Extra++
		case le.Value != re.Value:
			row.Status = StatusChanged
			stats.Changed++
		default:
			row.Status = StatusUnchanged
			stats.Unchanged++
		}
		rows = append(rows, row)
	}
	stats.Total = len(rows)

	return Comparison{
		Left:  left,
		Right: right,
		Rows:  rows,
		Stats: stats,
	}
}

// MaskValue redacts a non-empty .env value so secrets are never exposed on
// screen or in screenshots. Empty strings stay empty.
func MaskValue(value string) string {
	if value == "" {
		return ""
	}
	return "••••••••"
}

// FormatMissingTemplate builds a .env template containing keys present in the
// left document but missing from the right document. When includeValues is
// false (the safe default), values are left empty so secrets are never copied.
func FormatMissingTemplate(cmp Comparison, includeValues bool) string {
	var b strings.Builder
	count := 0
	for _, row := range cmp.Rows {
		if row.Status != StatusMissing {
			continue
		}
		if count == 0 {
			b.WriteString("# Missing keys from right .env file\n")
		}
		count++
		b.WriteString(row.Key)
		b.WriteByte('=')
		if includeValues && row.LeftValue != "" {
			b.WriteString(formatEnvValue(row.LeftValue))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func formatEnvValue(val string) string {
	needsQuote := strings.ContainsAny(val, " \t\n\r#\"'\\")
	if !needsQuote {
		return val
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(val) {
		switch val[i] {
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		default:
			b.WriteByte(val[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
