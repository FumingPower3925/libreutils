package crontool

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func mustParse(t *testing.T, expr string) *Schedule {
	t.Helper()
	s, err := Parse(expr)
	if err != nil {
		t.Fatalf("Parse(%q): %v", expr, err)
	}
	return s
}

func TestDescribe(t *testing.T) {
	for expr, want := range map[string]string{
		"* * * * *":              "Every minute",
		"*/5 * * * *":            "Every 5 minutes",
		"*/1 * * * *":            "Every minute",
		"0 * * * *":              "At the start of every hour",
		"30 * * * *":             "At minute 30 of every hour",
		"0,15,30,45 * * * *":     "At minutes 0, 15, 30 and 45 of every hour",
		"0-5 * * * *":            "At minutes 0 through 5 of every hour",
		"0 0 * * *":              "At 00:00",
		"30 9 * * *":             "At 09:30",
		"30 9,13,17 * * *":       "At 09:30, 13:30 and 17:30",
		"0 */2 * * *":            "At the start of every 2 hours",
		"15 */6 * * *":           "At minute 15 of every 6 hours",
		"15 1,2,3,4,5,6,7 * * *": "At minute 15, during hours 1 through 7",
		"*/15 9-17 * * *":        "Every 15 minutes, between 09:00 and 17:59",
		"* 9 * * *":              "Every minute, between 09:00 and 09:59",
		"0,30 9-17 * * *":        "At minutes 0 and 30, between 09:00 and 17:59",
		"*/10 */4 * * *":         "Every 10 minutes, of every 4 hours",
		"*/10 0,5,20 * * *":      "Every 10 minutes, during hours 0, 5 and 20",
		"0 9 * * 1-5":            "At 09:00, on Monday through Friday",
		"0 9 * * MON-FRI":        "At 09:00, on Monday through Friday",
		"0 0 * * 0":              "At 00:00, on Sunday",
		"0 0 * * 7":              "At 00:00, on Sunday",
		"0 0 * * 6,0":            "At 00:00, on Saturday and Sunday",
		"0 0 * * 5-7":            "At 00:00, on Friday through Sunday",
		"0 0 * * 1,3,5":          "At 00:00, on Monday, Wednesday and Friday",
		"0 0 1 * *":              "At 00:00, on day 1 of the month",
		"0 0 1,15 * *":           "At 00:00, on days 1 and 15 of the month",
		"0 0 */5 * *":            "At 00:00, on every 5 days of the month",
		"0 0 13 * 5":             "At 00:00, on day 13 of the month or on Friday",
		"0 0 */2 * 1":            "At 00:00, on every 2 days of the month and on Monday",
		"0 0 1 1 *":              "At 00:00, on day 1 of the month, in January",
		"0 0 * 1-3 *":            "At 00:00, in January through March",
		"0 0 1 */3 *":            "At 00:00, on day 1 of the month, in January, April, July and October",
		"0 12 * JUN,dec *":       "At 12:00, in June and December",
		"@daily":                 "At 00:00",
		"@midnight":              "At 00:00",
		"@hourly":                "At the start of every hour",
		"@weekly":                "At 00:00, on Sunday",
		"@monthly":               "At 00:00, on day 1 of the month",
		"@yearly":                "At 00:00, on day 1 of the month, in January",
		"@annually":              "At 00:00, on day 1 of the month, in January",
		"@DAILY":                 "At 00:00",
		"  0   9 *  * 1-5  ":     "At 09:00, on Monday through Friday",
		"5/15 * * * *":           "At minutes 5, 20, 35 and 50 of every hour",
		"10-40/10 * * * *":       "At minutes 10, 20, 30 and 40 of every hour",
		"1-7 0 * * *":            "At minutes 1 through 7, between 00:00 and 00:59",
	} {
		s, err := Parse(expr)
		if err != nil {
			t.Errorf("Parse(%q): %v", expr, err)
			continue
		}
		if got := s.Describe(); got != want {
			t.Errorf("Describe(%q) = %q, want %q", expr, got, want)
		}
	}
}

func TestFields(t *testing.T) {
	s := mustParse(t, "*/15 9-17 1,15 JAN-MAR MON-FRI")
	for i, want := range []struct {
		name  string
		vals  []int
		label string
		star  bool
		any   bool
		step  int
	}{
		{"minute", []int{0, 15, 30, 45}, "every 15 minutes", true, false, 15},
		{"hour", []int{9, 10, 11, 12, 13, 14, 15, 16, 17}, "9 through 17", false, false, 0},
		{"day of month", []int{1, 15}, "1 and 15", false, false, 0},
		{"month", []int{1, 2, 3}, "January through March", false, false, 0},
		{"day of week", []int{1, 2, 3, 4, 5}, "Monday through Friday", false, false, 0},
	} {
		f := s.Fields[i]
		if f.Name != want.name || !slices.Equal(f.Values, want.vals) || f.Label != want.label || f.Star != want.star || f.Any != want.any || f.Step != want.step {
			t.Errorf("field %d = %+v, want %+v", i, f, want)
		}
	}
	if s.Expression != "*/15 9-17 1,15 JAN-MAR MON-FRI" || s.Macro != "" {
		t.Errorf("expression = %q, macro %q", s.Expression, s.Macro)
	}
	m := mustParse(t, "@Weekly")
	if m.Macro != "@weekly" || m.Expression != "0 0 * * 0" || m.Fields[Minute].Label != "0" || m.Fields[Hour].Label != "0" || m.Fields[Month].Label != "every month" {
		t.Errorf("@weekly is %+v", m)
	}
	if got := mustParse(t, "0 0 * * 7").Fields[DayOfWeek].Values; !slices.Equal(got, []int{0}) {
		t.Errorf("weekday 7 is %v", got)
	}
	if got := mustParse(t, "* * * * 0-7").Fields[DayOfWeek]; !got.Any || len(got.Values) != 7 {
		t.Errorf("0-7 is %+v", got)
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct {
		expr  string
		index int
		want  string
	}{
		{"", -1, "enter a cron expression such as */15 9-17 * * 1-5, or a macro like @daily"},
		{"   ", -1, "enter a cron expression such as */15 9-17 * * 1-5, or a macro like @daily"},
		{"* * * *", -1, "a cron expression has 5 fields (minute hour day-of-month month day-of-week), found 4"},
		{"* * * * * *", -1, "a cron expression has 5 fields (minute hour day-of-month month day-of-week), found 6; a seconds or year field belongs to Quartz and other schedulers, not to standard cron"},
		{"@reboot", -1, "@reboot runs once when the system starts, so it has no schedule of times"},
		{"@sometimes", -1, `unknown macro "@sometimes": use @yearly, @annually, @monthly, @weekly, @daily, @midnight or @hourly`},
		{"@daily * *", -1, "the macro @daily stands alone: it takes no other fields"},
		{"60 * * * *", 0, "minute: 60 is out of range: use 0-59"},
		{"* 24 * * *", 1, "hour: 24 is out of range: use 0-23"},
		{"* * 0 * *", 2, "day of month: 0 is out of range: use 1-31"},
		{"* * 32 * *", 2, "day of month: 32 is out of range: use 1-31"},
		{"* * * 13 *", 3, "month: 13 is out of range: use 1-12 or JAN-DEC"},
		{"* * * 0 *", 3, "month: 0 is out of range: use 1-12 or JAN-DEC"},
		{"* * * * 8", 4, "day of week: 8 is out of range: use 0-7 (0 and 7 are both Sunday) or SUN-SAT"},
		{"*/0 * * * *", 0, "minute: the step /0 is not allowed: a step must be 1 or more"},
		{"* 1-5/0 * * *", 1, "hour: the step /0 is not allowed: a step must be 1 or more"},
		{"*/ * * * *", 0, "minute: the step is missing after the / in \"*/\""},
		{"*/x * * * *", 0, `minute: the step "x" is not a number`},
		{"*/-1 * * * *", 0, `minute: the step "-1" is not a number`},
		{"*/9999999 * * * *", 0, "minute: the step /9999999 is too large"},
		{"* * * * FUNDAY", 4, `day of week: "FUNDAY" is not a weekday name or number (use SUN, MON, TUE, WED, THU, FRI, SAT or 0-7)`},
		{"* * * * MONDAY", 4, `day of week: "MONDAY" is not a weekday name or number (use SUN, MON, TUE, WED, THU, FRI, SAT or 0-7)`},
		{"* * * FOO *", 3, `month: "FOO" is not a month name or number (use JAN, FEB ... DEC or 1-12)`},
		{"abc * * * *", 0, `minute: "abc" is not a number (use 0-59)`},
		{"* -1 * * *", 1, `hour: the range "-1" is incomplete: write it as start-end`},
		{"* x * * *", 1, `hour: "x" is not a number (use 0-23)`},
		{"1.5 * * * *", 0, `minute: "1.5" is not a number (use 0-59)`},
		{"30-10 * * * *", 0, "minute: the range 30-10 runs backwards: the start must not be greater than the end"},
		{"* * * * 7-1", 4, "day of week: the range 7-1 runs backwards: the start must not be greater than the end"},
		{"5- * * * *", 0, `minute: the range "5-" is incomplete: write it as start-end`},
		{"-5 * * * *", 0, `minute: the range "-5" is incomplete: write it as start-end`},
		{"1-2-3 * * * *", 0, `minute: the range "1-2-3" is incomplete: write it as start-end`},
		{"1,,2 * * * *", 0, `minute: the list "1,,2" has an empty item`},
		{"1, * * * *", 0, `minute: the list "1," has an empty item`},
		{"0-60 * * * *", 0, "minute: 60 is out of range: use 0-59"},
		{"0 0 ? * *", 2, `day of month: "?" uses Quartz syntax (?, L, W, #), which standard cron does not support`},
		{"0 0 L * *", 2, `day of month: "L" uses Quartz syntax (?, L, W, #), which standard cron does not support`},
		{"0 0 15W * *", 2, `day of month: "15W" uses Quartz syntax (?, L, W, #), which standard cron does not support`},
		{"0 0 * * 5#2", 4, `day of week: "5#2" uses Quartz syntax (?, L, W, #), which standard cron does not support`},
		{"0 0 * * 5L", 4, `day of week: "5L" uses Quartz syntax (?, L, W, #), which standard cron does not support`},
		{"0 0 * * 99999999", 4, "day of week: 99999999 is out of range: use 0-7 (0 and 7 are both Sunday) or SUN-SAT"},
	} {
		_, err := Parse(tc.expr)
		var pe *ParseError
		if !errors.As(err, &pe) || pe.Message != tc.want || pe.Index != tc.index {
			t.Errorf("Parse(%q) = %v, want %d %q", tc.expr, err, tc.index, tc.want)
		}
	}
}

func utc(t *testing.T, value string) time.Time {
	t.Helper()
	at, err := time.Parse("2006-01-02 15:04", value)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func formatAll(times []time.Time) []string {
	out := make([]string, len(times))
	for i, at := range times {
		out[i] = at.Format("2006-01-02 15:04 MST")
	}
	return out
}

func TestNext(t *testing.T) {
	for _, tc := range []struct {
		expr, from string
		count      int
		want       []string
	}{
		{"*/15 * * * *", "2027-01-01 10:07", 3, []string{"2027-01-01 10:15 UTC", "2027-01-01 10:30 UTC", "2027-01-01 10:45 UTC"}},
		{"*/15 * * * *", "2027-01-01 10:15", 2, []string{"2027-01-01 10:30 UTC", "2027-01-01 10:45 UTC"}},
		{"0 9 * * 1-5", "2027-01-01 10:00", 3, []string{"2027-01-04 09:00 UTC", "2027-01-05 09:00 UTC", "2027-01-06 09:00 UTC"}},
		{"@daily", "2027-12-31 23:59", 2, []string{"2028-01-01 00:00 UTC", "2028-01-02 00:00 UTC"}},
		{"0 0 29 2 *", "2027-01-01 00:00", 2, []string{"2028-02-29 00:00 UTC", "2032-02-29 00:00 UTC"}},
		{"0 0 31 * *", "2027-01-01 00:00", 4, []string{"2027-01-31 00:00 UTC", "2027-03-31 00:00 UTC", "2027-05-31 00:00 UTC", "2027-07-31 00:00 UTC"}},
		{"0 0 31 2 *", "2027-01-01 00:00", 3, nil},
		// Either day field: the 13th, or any Friday.
		{"0 0 13 * 5", "2027-01-01 00:00", 4, []string{"2027-01-08 00:00 UTC", "2027-01-13 00:00 UTC", "2027-01-15 00:00 UTC", "2027-01-22 00:00 UTC"}},
		// A star in one of them: both must match, so Friday the 13th.
		{"0 0 13 * *", "2027-01-01 00:00", 2, []string{"2027-01-13 00:00 UTC", "2027-02-13 00:00 UTC"}},
		{"0 0 */13 * 5", "2027-01-01 00:00", 2, []string{"2027-05-14 00:00 UTC", "2027-08-27 00:00 UTC"}},
		{"59 23 31 12 *", "2027-12-31 23:59", 1, []string{"2028-12-31 23:59 UTC"}},
		{"0 0 1 1 *", "2027-01-01 00:00", 1, []string{"2028-01-01 00:00 UTC"}},
		{"* * * * *", "2027-03-01 00:00", 0, nil},
		{"30 2 * * *", "2027-03-14 00:00", 2, []string{"2027-03-14 02:30 UTC", "2027-03-15 02:30 UTC"}},
	} {
		got := formatAll(mustParse(t, tc.expr).Next(utc(t, tc.from), tc.count, time.UTC))
		if !slices.Equal(got, tc.want) && (len(got) != 0 || len(tc.want) != 0) {
			t.Errorf("Next(%q, %s) = %v, want %v", tc.expr, tc.from, got, tc.want)
		}
	}
	// Seconds are dropped: the next run is after the current minute.
	from := time.Date(2027, 1, 1, 10, 0, 30, 0, time.UTC)
	if got := formatAll(mustParse(t, "* * * * *").Next(from, 1, time.UTC)); got[0] != "2027-01-01 10:01 UTC" {
		t.Errorf("after 10:00:30 the next minute is %v", got)
	}
	// Ten runs of a schedule with many minutes a day are found at once.
	if got := mustParse(t, "* * * * *").Next(from, 10, time.UTC); len(got) != 10 {
		t.Errorf("%d runs", len(got))
	}
}

func TestNextInAZone(t *testing.T) {
	york, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	from := utc(t, "2027-03-13 12:00")
	// The clocks go forward on 14 March 2027: 02:30 does not exist that day.
	got := formatAll(mustParse(t, "30 2 * * *").Next(from, 3, york))
	want := []string{"2027-03-15 02:30 EDT", "2027-03-16 02:30 EDT", "2027-03-17 02:30 EDT"}
	if !slices.Equal(got, want) {
		t.Errorf("runs across the spring change: %v, want %v", got, want)
	}
	got = formatAll(mustParse(t, "0 9 * * *").Next(utc(t, "2027-11-06 20:00"), 3, york))
	if want := []string{"2027-11-07 09:00 EST", "2027-11-08 09:00 EST", "2027-11-09 09:00 EST"}; !slices.Equal(got, want) {
		t.Errorf("runs across the autumn change: %v, want %v", got, want)
	}
	// Tokyo has no daylight saving: 09:00 there is 00:00 UTC.
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	got = formatAll(mustParse(t, "0 9 * * *").Next(utc(t, "2026-12-31 23:00"), 1, tokyo))
	if want := []string{"2027-01-01 09:00 JST"}; !slices.Equal(got, want) {
		t.Errorf("Tokyo: %v, want %v", got, want)
	}
}

func TestCrontab(t *testing.T) {
	text := "# m h dom mon dow command\r\n\nSHELL=/bin/bash\nMAILTO = root\n*/5 * * * * /usr/bin/check --now   \n0 3 * * 1 backup.sh  > /dev/null 2>&1\n@daily   cleanup\n60 * * * * oops\n* * * * *\n@reboot start\n1 2 3\n0 0 * * FOO x\n# end"
	lines := ParseCrontab(text)
	want := []struct {
		kind, expr, command, errText string
		index                        int
	}{
		{KindComment, "", "", "", -1},
		{KindBlank, "", "", "", -1},
		{KindEnv, "", "", "", -1},
		{KindEnv, "", "", "", -1},
		{KindJob, "*/5 * * * *", "/usr/bin/check --now", "", -1},
		{KindJob, "0 3 * * 1", "backup.sh  > /dev/null 2>&1", "", -1},
		{KindJob, "@daily", "cleanup", "", -1},
		{KindError, "60 * * * *", "oops", "minute: 60 is out of range: use 0-59", 0},
		{KindError, "* * * * *", "", "the schedule has no command after it", -1},
		{KindError, "@reboot", "start", "@reboot runs once when the system starts, so it has no schedule of times", -1},
		{KindError, "1 2 3", "", "a cron expression has 5 fields (minute hour day-of-month month day-of-week), found 3", -1},
		{KindError, "0 0 * * FOO", "x", `day of week: "FOO" is not a weekday name or number (use SUN, MON, TUE, WED, THU, FRI, SAT or 0-7)`, 4},
		{KindComment, "", "", "", -1},
	}
	if len(lines) != len(want) {
		t.Fatalf("%d lines, want %d", len(lines), len(want))
	}
	for i, w := range want {
		l := lines[i]
		if l.Number != i+1 || l.Kind != w.kind || l.Expression != w.expr || l.Command != w.command || l.Error != w.errText || l.Index != w.index {
			t.Errorf("line %d = %+v, want %+v", i+1, l, w)
		}
	}
	if lines[4].Description != "Every 5 minutes" || lines[5].Description != "At 03:00, on Monday" || lines[6].Description != "At 00:00" {
		t.Errorf("descriptions are %q, %q, %q", lines[4].Description, lines[5].Description, lines[6].Description)
	}
	if lines[0].Text != "# m h dom mon dow command" {
		t.Errorf("the carriage return stayed: %q", lines[0].Text)
	}
	if n := len(ParseCrontab("")); n != 1 || ParseCrontab("")[0].Kind != KindBlank {
		t.Errorf("an empty crontab has %d lines", n)
	}
}

func TestPresetsParse(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Presets {
		if seen[p.Key] || p.Label == "" {
			t.Errorf("preset %+v is repeated or unnamed", p)
		}
		seen[p.Key] = true
		s := mustParse(t, p.Expression)
		if len(s.Next(utc(t, "2027-01-01 00:00"), 10, time.UTC)) != 10 && p.Key != "yearly" {
			t.Errorf("preset %s has fewer than 10 runs", p.Key)
		}
	}
	for _, m := range Macros {
		if _, ok := Expand(m); !ok {
			t.Errorf("macro %s does not expand", m)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "* * * * *", "*/15 9-17 * * MON-FRI", "@daily", "0 0 29 2 *", "5/15 1-10/3 L * 5#2", "60 * * * *", "1,,2 * * * *"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, expr string) {
		s, err := Parse(expr)
		if err != nil {
			var pe *ParseError
			if !errors.As(err, &pe) || pe.Index < -1 || pe.Index > 4 || strings.TrimSpace(pe.Message) == "" {
				t.Fatalf("Parse(%q) failed with %v", expr, err)
			}
			return
		}
		again, err := Parse(s.Expression)
		if err != nil || again.Describe() != s.Describe() {
			t.Fatalf("%q is written as %q, which reads as %v (%v)", expr, s.Expression, again, err)
		}
		from := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		runs := s.Next(from, 5, time.UTC)
		for i, run := range runs {
			if !run.After(from) || i > 0 && !run.After(runs[i-1]) {
				t.Fatalf("%q runs at %v, not after %v and the previous run", expr, run, from)
			}
		}
	})
}

// When the clocks go back, a time that shows twice runs once, the first time.
func TestNextWhenClocksGoBack(t *testing.T) {
	york, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	got := formatAll(mustParse(t, "30 1 * * *").Next(utc(t, "2027-11-06 12:00"), 3, york))
	want := []string{"2027-11-07 01:30 EDT", "2027-11-08 01:30 EST", "2027-11-09 01:30 EST"}
	if !slices.Equal(got, want) {
		t.Errorf("runs across the autumn change: %v, want %v", got, want)
	}
}
