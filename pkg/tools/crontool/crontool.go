// Package crontool reads standard five-field cron expressions and crontab
// files: it validates them with a precise diagnosis of the field and the
// value that is wrong, explains a schedule in plain English, and lists the
// next times it runs, in UTC or in any time zone.
//
// The syntax is that of Vixie cron: numbers, ranges (1-5), lists (1,3,5),
// steps (*/15, 1-30/5), month and weekday names, and the @daily family of
// macros. When both the day of month and the day of week are restricted, a
// day matches if either does.
//
// The package is the Go reference of the browser script in
// internal/tools/cron-parser: the script is a hand-written twin, and the
// tests hold the two to the same answers and the same error messages.
package crontool

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The five fields, in the order they are written.
const (
	Minute = iota
	Hour
	DayOfMonth
	Month
	DayOfWeek
)

type fieldSpec struct {
	name     string
	min, max int
	names    []string // names[0] is the name of min
}

var specs = [5]fieldSpec{
	{"minute", 0, 59, nil},
	{"hour", 0, 23, nil},
	{"day of month", 1, 31, nil},
	{"month", 1, 12, []string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}},
	{"day of week", 0, 7, []string{"SUN", "MON", "TUE", "WED", "THU", "FRI", "SAT"}},
}

var monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

var weekdayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

var macros = map[string]string{
	"@yearly":   "0 0 1 1 *",
	"@annually": "0 0 1 1 *",
	"@monthly":  "0 0 1 * *",
	"@weekly":   "0 0 * * 0",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@hourly":   "0 * * * *",
}

// Macros lists the macro names in the order they are documented.
var Macros = []string{"@yearly", "@annually", "@monthly", "@weekly", "@daily", "@midnight", "@hourly"}

// Expand is the five-field form of a macro.
func Expand(macro string) (string, bool) {
	s, ok := macros[strings.ToLower(macro)]
	return s, ok
}

// ParseError says which field of an expression is wrong and why.
type ParseError struct {
	// Index is the field, 0 to 4, or -1 when the whole expression is wrong.
	Index   int
	Message string
}

func (e *ParseError) Error() string { return e.Message }

func fieldError(index int, format string, args ...any) error {
	return &ParseError{index, specs[index].name + ": " + fmt.Sprintf(format, args...)}
}

// Field is one of the five fields of a schedule, parsed.
type Field struct {
	Name string
	Raw  string
	// Values are the values the field allows, ascending. Day of week 7 is
	// stored as 0.
	Values []int
	// Star is set when the field starts with an asterisk, which is how cron
	// decides whether a day field is restricted.
	Star bool
	// Any is set when every possible value is allowed.
	Any bool
	// Step is n for a field written */n, and 0 otherwise.
	Step int
	// Label says what the field means, such as "every 15 minutes" or
	// "Monday through Friday".
	Label string
}

// Schedule is a parsed cron expression.
type Schedule struct {
	// Input is the expression as it was written.
	Input string
	// Macro is the macro it was written as, or empty.
	Macro string
	// Expression is the five fields, with a macro expanded.
	Expression string
	Fields     [5]Field
}

func (s fieldSpec) size() int {
	if s.max == 7 {
		return 7
	}
	return s.max - s.min + 1
}

func isDigits(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

// isQuartz reports whether an item uses the extensions of Quartz and other
// schedulers, which standard cron does not have.
func isQuartz(item string) bool {
	if strings.ContainsAny(item, "?#") || item == "L" || item == "LW" {
		return true
	}
	return len(item) > 1 && (item[len(item)-1] == 'L' || item[len(item)-1] == 'W') && isDigits(item[:len(item)-1])
}

// asciiUpper upper-cases ASCII letters only.
func asciiUpper(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 32
		}
		return r
	}, s)
}

// parseValue reads a number or a name.
func parseValue(index int, token string) (int, error) {
	spec := specs[index]
	if isDigits(token) {
		if len(token) > 6 {
			return 0, fieldError(index, "%s is out of range: use %s", token, rangeHelp(index))
		}
		n, _ := strconv.Atoi(token)
		if n < spec.min || n > spec.max {
			return 0, fieldError(index, "%s is out of range: use %s", token, rangeHelp(index))
		}
		return n, nil
	}
	if spec.names != nil {
		if i := slices.Index(spec.names, asciiUpper(token)); i >= 0 {
			return i + spec.min, nil
		}
		if index == Month {
			return 0, fieldError(index, "%q is not a month name or number (use JAN, FEB ... DEC or 1-12)", token)
		}
		return 0, fieldError(index, "%q is not a weekday name or number (use SUN, MON, TUE, WED, THU, FRI, SAT or 0-7)", token)
	}
	return 0, fieldError(index, "%q is not a number (use %s)", token, rangeHelp(index))
}

func rangeHelp(index int) string {
	switch index {
	case Month:
		return "1-12 or JAN-DEC"
	case DayOfWeek:
		return "0-7 (0 and 7 are both Sunday) or SUN-SAT"
	}
	return fmt.Sprintf("%d-%d", specs[index].min, specs[index].max)
}

func parseField(index int, raw string) (Field, error) {
	spec := specs[index]
	f := Field{Name: spec.name, Raw: raw, Star: strings.HasPrefix(raw, "*")}
	allowed := make([]bool, spec.max+1)
	for item := range strings.SplitSeq(raw, ",") {
		if item == "" {
			return f, fieldError(index, "the list %q has an empty item", raw)
		}
		if isQuartz(item) {
			return f, fieldError(index, "%q uses Quartz syntax (?, L, W, #), which standard cron does not support", item)
		}
		rangePart, stepPart, hasStep := strings.Cut(item, "/")
		step := 1
		if hasStep {
			if stepPart == "" {
				return f, fieldError(index, "the step is missing after the / in %q", item)
			}
			if !isDigits(stepPart) {
				return f, fieldError(index, "the step %q is not a number", stepPart)
			}
			if len(stepPart) > 6 {
				return f, fieldError(index, "the step /%s is too large", stepPart)
			}
			step, _ = strconv.Atoi(stepPart)
			if step == 0 {
				return f, fieldError(index, "the step /0 is not allowed: a step must be 1 or more")
			}
		}
		lo, hi := spec.min, spec.max
		switch {
		case rangePart == "*":
		case strings.Contains(rangePart, "-"):
			from, to, _ := strings.Cut(rangePart, "-")
			if from == "" || to == "" || strings.Contains(to, "-") {
				return f, fieldError(index, "the range %q is incomplete: write it as start-end", rangePart)
			}
			var err error
			if lo, err = parseValue(index, from); err != nil {
				return f, err
			}
			if hi, err = parseValue(index, to); err != nil {
				return f, err
			}
			if lo > hi {
				return f, fieldError(index, "the range %s runs backwards: the start must not be greater than the end", rangePart)
			}
		default:
			v, err := parseValue(index, rangePart)
			if err != nil {
				return f, err
			}
			lo, hi = v, v
			if hasStep {
				hi = spec.max // 5/15 means from 5 to the end, in steps of 15
			}
		}
		for v := lo; v <= hi; v += step {
			allowed[v] = true
		}
	}
	if index == DayOfWeek && allowed[7] {
		allowed[0], allowed[7] = true, false
	}
	for v, ok := range allowed {
		if ok {
			f.Values = append(f.Values, v)
		}
	}
	f.Any = len(f.Values) == spec.size()
	if rest, ok := strings.CutPrefix(raw, "*/"); ok && isDigits(rest) {
		f.Step, _ = strconv.Atoi(rest)
	}
	f.Label = label(index, f)
	return f, nil
}

var plurals = [5]string{"minutes", "hours", "days of the month", "months", "days of the week"}

var every = [5]string{"every minute", "every hour", "every day of the month", "every month", "every day of the week"}

// label says what a field means.
func label(index int, f Field) string {
	switch {
	case f.Any:
		return every[index]
	case f.Step > 1 && len(f.Values) > 1:
		return fmt.Sprintf("every %d %s", f.Step, plurals[index])
	}
	return valueList(index, f.Values)
}

// valueName is how a value of a field reads in a sentence.
func valueName(index, v int) string {
	switch index {
	case Month:
		return monthNames[v-1]
	case DayOfWeek:
		return weekdayNames[v]
	}
	return strconv.Itoa(v)
}

func joinAnd(items []string) string {
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// valueList writes values as a list in which runs of three or more in a row
// are collapsed: "1 through 3 and 5", "Monday through Friday".
func valueList(index int, values []int) string {
	display := slices.Clone(values)
	if index == DayOfWeek {
		// Weeks read Monday to Sunday.
		for i, v := range display {
			if v == 0 {
				display[i] = 7
			}
		}
		slices.Sort(display)
	}
	name := func(v int) string {
		if index == DayOfWeek {
			return weekdayNames[v%7]
		}
		return valueName(index, v)
	}
	var items []string
	for i := 0; i < len(display); {
		j := i
		for j+1 < len(display) && display[j+1] == display[j]+1 {
			j++
		}
		if j-i >= 2 {
			items = append(items, name(display[i])+" through "+name(display[j]))
		} else {
			for k := i; k <= j; k++ {
				items = append(items, name(display[k]))
			}
		}
		i = j + 1
	}
	return joinAnd(items)
}

// Parse reads a cron expression: five fields, or a macro such as @daily.
func Parse(input string) (*Schedule, error) {
	tokens := strings.FieldsFunc(input, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' })
	if len(tokens) == 0 {
		return nil, &ParseError{-1, "enter a cron expression such as */15 9-17 * * 1-5, or a macro like @daily"}
	}
	s := &Schedule{Input: strings.Join(tokens, " ")}
	if strings.HasPrefix(tokens[0], "@") {
		if len(tokens) > 1 {
			return nil, &ParseError{-1, fmt.Sprintf("the macro %s stands alone: it takes no other fields", tokens[0])}
		}
		if strings.EqualFold(tokens[0], "@reboot") {
			return nil, &ParseError{-1, "@reboot runs once when the system starts, so it has no schedule of times"}
		}
		expanded, ok := Expand(tokens[0])
		if !ok {
			return nil, &ParseError{-1, fmt.Sprintf("unknown macro %q: use @yearly, @annually, @monthly, @weekly, @daily, @midnight or @hourly", tokens[0])}
		}
		s.Macro = strings.ToLower(tokens[0])
		tokens = strings.Fields(expanded)
	}
	if len(tokens) != 5 {
		extra := ""
		if len(tokens) > 5 {
			extra = "; a seconds or year field belongs to Quartz and other schedulers, not to standard cron"
		}
		return nil, &ParseError{-1, fmt.Sprintf("a cron expression has 5 fields (minute hour day-of-month month day-of-week), found %d%s", len(tokens), extra)}
	}
	s.Expression = strings.Join(tokens, " ")
	for i, token := range tokens {
		f, err := parseField(i, token)
		if err != nil {
			return nil, err
		}
		s.Fields[i] = f
	}
	return s, nil
}

// --- Describing -----------------------------------------------------------------

func pad2(n int) string { return fmt.Sprintf("%02d", n) }

// contiguous reports whether values are two or more in a row.
func contiguous(values []int) bool {
	if len(values) < 2 {
		return false
	}
	for i := 1; i < len(values); i++ {
		if values[i] != values[i-1]+1 {
			return false
		}
	}
	return true
}

func (s *Schedule) timeClause() string {
	m, h := s.Fields[Minute], s.Fields[Hour]
	mStep := m.Step > 1 && len(m.Values) > 1
	hStep := h.Step > 1 && len(h.Values) > 1
	mList := func() string { return valueList(Minute, m.Values) }
	switch {
	case m.Any && h.Any:
		return "Every minute"
	case h.Any:
		switch {
		case mStep:
			return fmt.Sprintf("Every %d minutes", m.Step)
		case len(m.Values) == 1 && m.Values[0] == 0:
			return "At the start of every hour"
		case len(m.Values) == 1:
			return fmt.Sprintf("At minute %d of every hour", m.Values[0])
		}
		return "At minutes " + mList() + " of every hour"
	case len(m.Values) == 1:
		minute := m.Values[0]
		switch {
		case hStep && minute == 0:
			return fmt.Sprintf("At the start of every %d hours", h.Step)
		case hStep:
			return fmt.Sprintf("At minute %d of every %d hours", minute, h.Step)
		case len(h.Values) <= 6:
			times := make([]string, len(h.Values))
			for i, hour := range h.Values {
				times[i] = pad2(hour) + ":" + pad2(minute)
			}
			return "At " + joinAnd(times)
		}
		return fmt.Sprintf("At minute %d, during hours %s", minute, valueList(Hour, h.Values))
	}
	var first string
	switch {
	case m.Any:
		first = "Every minute"
	case mStep:
		first = fmt.Sprintf("Every %d minutes", m.Step)
	default:
		first = "At minutes " + mList()
	}
	switch {
	case len(h.Values) == 1:
		return fmt.Sprintf("%s, between %s:00 and %s:59", first, pad2(h.Values[0]), pad2(h.Values[0]))
	case contiguous(h.Values):
		return fmt.Sprintf("%s, between %s:00 and %s:59", first, pad2(h.Values[0]), pad2(h.Values[len(h.Values)-1]))
	case hStep:
		return fmt.Sprintf("%s, of every %d hours", first, h.Step)
	}
	return first + ", during hours " + valueList(Hour, h.Values)
}

func (s *Schedule) dayClause() string {
	dom, dow := s.Fields[DayOfMonth], s.Fields[DayOfWeek]
	domText := func() string {
		switch {
		case dom.Step > 1 && len(dom.Values) > 1:
			return fmt.Sprintf("every %d days of the month", dom.Step)
		case len(dom.Values) == 1:
			return fmt.Sprintf("day %d of the month", dom.Values[0])
		}
		return "days " + valueList(DayOfMonth, dom.Values) + " of the month"
	}
	switch {
	case dom.Any && dow.Any:
		return ""
	case dow.Any:
		return "on " + domText()
	case dom.Any:
		return "on " + valueList(DayOfWeek, dow.Values)
	}
	// Cron runs the job when either day field matches, unless one of them
	// starts with an asterisk, when both must.
	joiner := " or on "
	if dom.Star || dow.Star {
		joiner = " and on "
	}
	return "on " + domText() + joiner + valueList(DayOfWeek, dow.Values)
}

// Describe explains the schedule in a sentence.
func (s *Schedule) Describe() string {
	text := s.timeClause()
	if day := s.dayClause(); day != "" {
		text += ", " + day
	}
	if month := s.Fields[Month]; !month.Any {
		text += ", in " + valueList(Month, month.Values)
	}
	return text
}

// --- Next runs ------------------------------------------------------------------

// MaxDays is how far ahead Next looks for runs: a hundred years.
const MaxDays = 36600

// dayMatches applies the rule of cron: when both day fields are restricted, a
// day matches if either does.
func (s *Schedule) dayMatches(dayOfMonth int, weekday time.Weekday) bool {
	dom, dow := s.Fields[DayOfMonth], s.Fields[DayOfWeek]
	inDom := slices.Contains(dom.Values, dayOfMonth)
	inDow := slices.Contains(dow.Values, int(weekday))
	if dom.Star || dow.Star {
		return inDom && inDow
	}
	return inDom || inDow
}

// wallClock is the moment the clocks of loc show the given time. When they
// show it twice, because they go back, it is the first of the two.
func wallClock(y int, mo time.Month, d, h, m int, loc *time.Location) time.Time {
	t := time.Date(y, mo, d, h, m, 0, 0, loc)
	for _, back := range []time.Duration{2 * time.Hour, time.Hour, 30 * time.Minute} {
		earlier := t.Add(-back)
		if earlier.Hour() == h && earlier.Minute() == m && earlier.Day() == d && earlier.Month() == mo {
			return earlier
		}
	}
	return t
}

// Next lists the next count times the schedule runs after from, with the
// schedule read in the time zone loc. A time that does not exist in loc (it is
// skipped when the clocks go forward) does not run.
func (s *Schedule) Next(from time.Time, count int, loc *time.Location) []time.Time {
	sec := from.Unix()
	sec -= (sec%60 + 60) % 60
	start := time.Unix(sec+60, 0)
	first := start.In(loc)
	var out []time.Time
	year, month, day := first.Date()
	for i := 0; i <= MaxDays && len(out) < count; i++ {
		noon := time.Date(year, month, day+i, 12, 0, 0, 0, loc)
		y, mo, d := noon.Date()
		if !slices.Contains(s.Fields[Month].Values, int(mo)) || !s.dayMatches(d, noon.Weekday()) {
			continue
		}
		for _, h := range s.Fields[Hour].Values {
			for _, m := range s.Fields[Minute].Values {
				t := wallClock(y, mo, d, h, m, loc)
				if t.Hour() != h || t.Minute() != m || t.Before(start) {
					continue
				}
				if len(out) > 0 && !t.After(out[len(out)-1]) {
					continue
				}
				out = append(out, t)
				if len(out) == count {
					return out
				}
			}
		}
	}
	return out
}

// --- Crontab files --------------------------------------------------------------

// Line kinds.
const (
	KindBlank   = "blank"
	KindComment = "comment"
	KindEnv     = "env"
	KindJob     = "job"
	KindError   = "error"
)

// Line is one line of a crontab file, read.
type Line struct {
	Number int
	Kind   string
	// Expression is the schedule of a job, as written, and Command what it runs.
	Expression string
	Command    string
	// Description explains the schedule of a job.
	Description string
	// Error and Index say what is wrong with an error line; Index is the
	// field, or -1.
	Error string
	Index int
	Text  string
}

func isEnv(line string) bool {
	name, _, found := strings.Cut(line, "=")
	if !found {
		return false
	}
	name = strings.TrimRight(name, " \t")
	if name == "" || name[0] >= '0' && name[0] <= '9' {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_'
	})
}

// splitTokens takes the first n white-space separated tokens of a line and
// returns them with what follows, which is left as written.
func splitTokens(line string, n int) ([]string, string) {
	var tokens []string
	rest := line
	for len(tokens) < n {
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			break
		}
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			end = len(rest)
		}
		tokens = append(tokens, rest[:end])
		rest = rest[end:]
	}
	return tokens, strings.TrimLeft(rest, " \t")
}

// ParseCrontab reads a crontab file line by line. Lines are separated by
// line feeds; a carriage return before one is ignored.
func ParseCrontab(text string) []Line {
	var lines []Line
	for i, raw := range strings.Split(text, "\n") {
		raw = strings.TrimSuffix(raw, "\r")
		line := Line{Number: i + 1, Text: raw, Index: -1}
		trimmed := strings.Trim(raw, " \t")
		switch {
		case trimmed == "":
			line.Kind = KindBlank
		case trimmed[0] == '#':
			line.Kind = KindComment
		case isEnv(trimmed):
			line.Kind = KindEnv
		default:
			line.Kind = KindJob
			count := 5
			if trimmed[0] == '@' {
				count = 1
			}
			tokens, command := splitTokens(trimmed, count)
			line.Expression = strings.Join(tokens, " ")
			line.Command = command
			schedule, err := Parse(line.Expression)
			switch {
			case err != nil:
				line.Kind, line.Error, line.Index = KindError, err.Error(), -1
				if pe, ok := errors.AsType[*ParseError](err); ok {
					line.Index = pe.Index
				}
			case command == "":
				line.Kind, line.Error = KindError, "the schedule has no command after it"
			default:
				line.Description = schedule.Describe()
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// Preset is an expression that is commonly used.
type Preset struct {
	Key        string
	Label      string
	Expression string
}

// Presets are the expressions the page offers as a start.
var Presets = []Preset{
	{"minute", "Every minute", "* * * * *"},
	{"five", "Every 5 minutes", "*/5 * * * *"},
	{"quarter", "Every 15 minutes", "*/15 * * * *"},
	{"hourly", "Hourly", "@hourly"},
	{"daily", "Daily at midnight", "@daily"},
	{"weekdays", "Weekdays at 9:00", "0 9 * * 1-5"},
	{"office", "Every 30 minutes in office hours", "*/30 9-17 * * MON-FRI"},
	{"weekly", "Weekly on Sunday", "@weekly"},
	{"monthly", "Monthly on the 1st", "@monthly"},
	{"yearly", "Yearly on 1 January", "@yearly"},
}
