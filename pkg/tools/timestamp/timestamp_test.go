package timestamp

import (
	"strings"
	"testing"
	"time"

	_ "time/tzdata" // zone rules that do not depend on the machine running the tests
)

func mustZone(t testing.TB, name string) Zone {
	t.Helper()
	zone, err := ParseZone(name)
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

func TestDetectUnit(t *testing.T) {
	for _, c := range []struct {
		digits string
		want   Unit
	}{
		{"0", Seconds}, {"1767225600", Seconds}, {"99999999999", Seconds}, {"00000000000001", Seconds},
		{"100000000000", Milliseconds}, {"1767225600000", Milliseconds}, {"99999999999999", Milliseconds},
		{"100000000000000", Microseconds}, {"1767225600000000", Microseconds}, {"99999999999999999", Microseconds},
		{"100000000000000000", Nanoseconds}, {"1767225600000000000", Nanoseconds},
	} {
		if got := DetectUnit(c.digits); got != c.want {
			t.Errorf("DetectUnit(%s) = %s, want %s", c.digits, got, c.want)
		}
	}
}

func TestParseNumbers(t *testing.T) {
	for _, c := range []struct {
		input string
		unit  Unit
		want  Instant
		used  Unit
	}{
		{"0", Auto, Instant{0, 0}, Seconds},
		{"1767225600", Auto, Instant{1767225600, 0}, Seconds},
		{"  +1767225600\n", Auto, Instant{1767225600, 0}, Seconds},
		{"1767225600123", Auto, Instant{1767225600, 123_000_000}, Milliseconds},
		{"1767225600123456", Auto, Instant{1767225600, 123_456_000}, Microseconds},
		{"1767225600123456789", Auto, Instant{1767225600, 123_456_789}, Nanoseconds},
		{"1767225600.5", Auto, Instant{1767225600, 500_000_000}, Seconds},
		{"1767225600123.456", Auto, Instant{1767225600, 123_456_000}, Milliseconds},
		{"1767225600.1234567891", Auto, Instant{1767225600, 123_456_789}, Seconds},
		{"-1", Auto, Instant{-1, 0}, Seconds},
		{"-1.5", Auto, Instant{-2, 500_000_000}, Seconds},
		{"-0.0000000001", Auto, Instant{-1, 999_999_999}, Seconds},
		{"-1500", Milliseconds, Instant{-2, 500_000_000}, Milliseconds},
		{"1500", Milliseconds, Instant{1, 500_000_000}, Milliseconds},
		{"1500", Microseconds, Instant{0, 1_500_000}, Microseconds},
		{"1500", Nanoseconds, Instant{0, 1500}, Nanoseconds},
		{"1767225600", Milliseconds, Instant{1767225, 600_000_000}, Milliseconds},
		{"253402300799", Seconds, Instant{MaxSeconds, 0}, Seconds},
		{"-62135596800", Seconds, Instant{MinSeconds, 0}, Seconds},
	} {
		got, err := Parse(c.input, Options{Unit: c.unit})
		if err != nil {
			t.Errorf("Parse(%q, %s): %v", c.input, c.unit, err)
			continue
		}
		if got.Instant != c.want || got.Kind != KindEpoch || got.Unit != c.used || got.HasOffset {
			t.Errorf("Parse(%q, %s) = %+v, want %+v read in %s", c.input, c.unit, got, c.want, c.used)
		}
	}
}

func TestParseDates(t *testing.T) {
	madrid := mustZone(t, "Europe/Madrid")
	for _, c := range []struct {
		input  string
		want   Instant
		kind   Kind
		offset int
		has    bool
	}{
		{"2026-01-01T00:00:00Z", Instant{1767225600, 0}, KindISO, 0, true},
		{"2026-01-01t00:00:00z", Instant{1767225600, 0}, KindISO, 0, true},
		{"2026-01-01T01:00:00+01:00", Instant{1767225600, 0}, KindISO, 3600, true},
		{"2026-01-01T01:00:00+0100", Instant{1767225600, 0}, KindISO, 3600, true},
		{"2026-01-01T01:00+01", Instant{1767225600, 0}, KindISO, 3600, true},
		{"2025-12-31T19:00:00-05:00", Instant{1767225600, 0}, KindISO, -18000, true},
		{"2026-01-01 00:00:00 UTC", Instant{1767225600, 0}, KindISO, 0, true},
		{"2026-01-01T00:00:00.123456Z", Instant{1767225600, 123_456_000}, KindISO, 0, true},
		{"2026-01-01T00:00:00,5Z", Instant{1767225600, 500_000_000}, KindISO, 0, true},
		{"20260101T000000Z", Instant{1767225600, 0}, KindISO, 0, true},
		{"2026-01-01", Instant{1767222000, 0}, KindISO, 0, false}, // zoneless dates are read in Madrid
		{"2026-07-01 12:00:00", Instant{1782900000, 0}, KindISO, 0, false},
		{"Thu, 01 Jan 2026 00:00:00 +0000", Instant{1767225600, 0}, KindRFC2822, 0, true},
		{"Thu, 01 Jan 2026 00:00:00 GMT", Instant{1767225600, 0}, KindRFC2822, 0, true},
		{"1 jan 2026 01:00 +0100", Instant{1767225600, 0}, KindRFC2822, 3600, true},
		{"Wed, 31 Dec 2025 16:00:00 PST", Instant{1767225600, 0}, KindRFC2822, -28800, true},
		{"Thursday, 1 January 2026 00:00:00 UTC (Coordinated Universal Time)", Instant{1767225600, 0}, KindRFC2822, 0, true},
		{"Sun, 06 Nov 94 08:49:37 GMT", Instant{784111777, 0}, KindRFC2822, 0, true},
	} {
		got, err := Parse(c.input, Options{Zone: madrid})
		if err != nil {
			t.Errorf("Parse(%q): %v", c.input, err)
			continue
		}
		if got.Instant != c.want || got.Kind != c.kind || got.HasOffset != c.has || got.OffsetSeconds != c.offset {
			t.Errorf("Parse(%q) = %+v, want %+v (%s, offset %d)", c.input, got, c.want, c.kind, c.offset)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, c := range []struct {
		input string
		unit  Unit
		want  string
	}{
		{"", "", MsgEmpty},
		{"   \n", "", MsgEmpty},
		{"hello", "", MsgUnreadable},
		{"1.2.3", "", MsgUnreadable},
		{"1e9", "", MsgUnreadable},
		{"0x10", "", MsgUnreadable},
		{"2026-1-1", "", MsgUnreadable},
		{"2026-01-01T", "", MsgUnreadable},
		{"Fri, 01 Jan 2026 00:00:00 XYZ", "", MsgUnreadable},
		{"Thu, 01 Foo 2026 00:00:00 GMT", "", MsgUnreadable},
		{"Foo, 01 Jan 2026 00:00:00 GMT", "", MsgUnreadable},
		{"2026-02-30", "", MsgNoSuchDate},
		{"2026-13-01", "", MsgNoSuchDate},
		{"2026-01-01T24:00:00Z", "", MsgNoSuchDate},
		{"2026-01-01T00:60:00Z", "", MsgNoSuchDate},
		{"2026-01-01T00:00:60Z", "", MsgNoSuchDate},
		{"2026-01-01T00:00:00+24:00", "", MsgNoSuchDate},
		{"0000-01-01T00:00:00Z", "", MsgNoSuchDate},
		{"2025-02-29T00:00:00Z", "", MsgNoSuchDate},
		{"31 Feb 2026 00:00 GMT", "", MsgNoSuchDate},
		{"0001-01-01T00:00:00+01:00", "", MsgRange},
		{"9999-12-31T23:59:59-01:00", "", MsgRange},
		{"253402300800", Seconds, MsgRange},
		{"-62135596801", Seconds, MsgRange},
		{strings.Repeat("1", 41), "", MsgTooLong},
		{"1" + strings.Repeat("0", 18), Seconds, MsgRange},
		{"253402300800000", Milliseconds, MsgRange},
	} {
		if _, err := Parse(c.input, Options{Unit: c.unit}); err == nil || err.Error() != c.want {
			t.Errorf("Parse(%q, %q) = %v, want %q", c.input, c.unit, err, c.want)
		}
	}
	// A leap day is fine in a leap year.
	if _, err := Parse("2024-02-29", Options{}); err != nil {
		t.Error(err)
	}
}

func TestFormatEpochRoundTrips(t *testing.T) {
	for _, c := range []struct {
		at   Instant
		unit Unit
		want string
	}{
		{Instant{1767225600, 0}, Seconds, "1767225600"},
		{Instant{1767225600, 250_000_000}, Seconds, "1767225600.25"},
		{Instant{1767225600, 250_000_000}, Milliseconds, "1767225600250"},
		{Instant{1767225600, 250_000_001}, Milliseconds, "1767225600250.000001"},
		{Instant{1767225600, 1}, Nanoseconds, "1767225600000000001"},
		{Instant{-2, 500_000_000}, Seconds, "-1.5"},
		{Instant{-1, 999_999_999}, Seconds, "-0.000000001"},
		{Instant{0, 0}, Auto, "0"},
		{Instant{MaxSeconds, 999_999_999}, Nanoseconds, "253402300799999999999"},
	} {
		got := FormatEpoch(c.at, c.unit)
		if got != c.want {
			t.Errorf("FormatEpoch(%+v, %s) = %q, want %q", c.at, c.unit, got, c.want)
			continue
		}
		unit := c.unit
		if unit == Auto {
			unit = Seconds
		}
		back, err := Parse(got, Options{Unit: unit})
		if err != nil || back.Instant != c.at {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", got, back.Instant, err, c.at)
		}
	}
}

func TestZones(t *testing.T) {
	for _, c := range []struct {
		name   string
		want   string
		offset int // in January 2026
	}{
		{"UTC", "UTC", 0}, {"utc", "UTC", 0}, {" Z ", "UTC", 0}, {"GMT", "UTC", 0},
		{"Europe/Madrid", "Europe/Madrid", 3600},
		{"Asia/Kolkata", "Asia/Kolkata", 19800},
		{"Asia/Kathmandu", "Asia/Kathmandu", 20700},
		{"America/St_Johns", "America/St_Johns", -12600},
		{"UTC+05:30", "UTC+05:30", 19800},
		{"+0530", "UTC+05:30", 19800},
		{"-8", "UTC-08:00", -28800},
		{"GMT-3:30", "UTC-03:30", -12600},
	} {
		zone, err := ParseZone(c.name)
		if err != nil {
			t.Errorf("ParseZone(%q): %v", c.name, err)
			continue
		}
		if zone.Name != c.want || zone.OffsetAt(1767225600) != c.offset {
			t.Errorf("ParseZone(%q) = %s at %d, want %s at %d", c.name, zone.Name, zone.OffsetAt(1767225600), c.want, c.offset)
		}
	}
	for _, name := range []string{"", "Mars/Olympus", "+25:00", "UTC+05:60"} {
		if _, err := ParseZone(name); err == nil {
			t.Errorf("ParseZone(%q) worked", name)
		}
	}
	if (Zone{}).OffsetAt(1767225600) != 0 {
		t.Error("the zero zone is not UTC")
	}
}

func TestFromLocalAroundChangesOfClocks(t *testing.T) {
	madrid := mustZone(t, "Europe/Madrid")
	newYork := mustZone(t, "America/New_York")
	lordHowe := mustZone(t, "Australia/Lord_Howe")
	for _, c := range []struct {
		zone Zone
		wall Wall
		want string
	}{
		// Madrid: clocks went 02:00 -> 03:00 on 2026-03-29, and 03:00 -> 02:00 on 2026-10-25.
		{madrid, Wall{Year: 2026, Month: 3, Day: 29, Hour: 1, Minute: 59, Second: 59}, "2026-03-29T01:59:59+01:00"},
		{madrid, Wall{Year: 2026, Month: 3, Day: 29, Hour: 2, Minute: 30}, "2026-03-29T03:30:00+02:00"}, // in the gap: after it
		{madrid, Wall{Year: 2026, Month: 3, Day: 29, Hour: 3}, "2026-03-29T03:00:00+02:00"},
		{madrid, Wall{Year: 2026, Month: 10, Day: 25, Hour: 1, Minute: 59, Second: 59}, "2026-10-25T01:59:59+02:00"},
		{madrid, Wall{Year: 2026, Month: 10, Day: 25, Hour: 2, Minute: 30}, "2026-10-25T02:30:00+02:00"}, // twice: the first
		{madrid, Wall{Year: 2026, Month: 10, Day: 25, Hour: 3}, "2026-10-25T03:00:00+01:00"},
		// New York: 02:00 -> 03:00 on 2026-03-08, 02:00 -> 01:00 on 2026-11-01.
		{newYork, Wall{Year: 2026, Month: 3, Day: 8, Hour: 2, Minute: 15}, "2026-03-08T03:15:00-04:00"},
		{newYork, Wall{Year: 2026, Month: 11, Day: 1, Hour: 1, Minute: 15}, "2026-11-01T01:15:00-04:00"},
		// Lord Howe moves by half an hour.
		{lordHowe, Wall{Year: 2026, Month: 10, Day: 4, Hour: 2, Minute: 15}, "2026-10-04T02:45:00+11:00"},
		{lordHowe, Wall{Year: 2026, Month: 4, Day: 5, Hour: 1, Minute: 45}, "2026-04-05T01:45:00+11:00"},
	} {
		at, err := c.zone.FromLocal(c.wall)
		if err != nil {
			t.Errorf("%s %+v: %v", c.zone.Name, c.wall, err)
			continue
		}
		if got := Describe(at, c.zone, at).ISOLocal; got != c.want {
			t.Errorf("%s %+v = %s, want %s", c.zone.Name, c.wall, got, c.want)
		}
	}
	for _, wall := range []Wall{{Year: 2026, Month: 2, Day: 29}, {Year: 2026, Month: 1, Day: 1, Hour: 24}, {Year: 0, Month: 1, Day: 1}, {Year: 2026, Month: 1, Day: 1, Nsec: -1}} {
		if _, err := madrid.FromLocal(wall); err == nil {
			t.Errorf("%+v is accepted", wall)
		}
	}
	if _, err := mustZone(t, "UTC+14").FromLocal(Wall{Year: 1, Month: 1, Day: 1}); err == nil {
		t.Error("a moment before year 1 UTC is accepted")
	}
}

func TestShifts(t *testing.T) {
	madrid := mustZone(t, "Europe/Madrid")
	at := Instant{1774695600, 0} // 2026-03-28T12:00:00+01:00
	if got := Describe(at, madrid, at).ISOLocal; got != "2026-03-28T12:00:00+01:00" {
		t.Fatalf("the start is %s", got)
	}
	next, err := madrid.AddDays(at, 1) // across the change of clocks: 23 hours, same wall time
	if err != nil {
		t.Fatal(err)
	}
	if got := Describe(next, madrid, at).ISOLocal; got != "2026-03-29T12:00:00+02:00" || next.Sec-at.Sec != 23*3600 {
		t.Errorf("+1d is %s, %d seconds later", got, next.Sec-at.Sec)
	}
	for _, c := range []struct {
		days int
		want string
	}{{-28, "2026-02-28T12:00:00+01:00"}, {7, "2026-04-04T12:00:00+02:00"}, {-365, "2025-03-28T12:00:00+01:00"}, {0, "2026-03-28T12:00:00+01:00"}} {
		moved, err := madrid.AddDays(at, c.days)
		if err != nil {
			t.Fatal(err)
		}
		if got := Describe(moved, madrid, at).ISOLocal; got != c.want {
			t.Errorf("AddDays(%d) = %s, want %s", c.days, got, c.want)
		}
	}
	day, _ := madrid.StartOfDay(Instant{1774695600, 123})
	month, _ := madrid.StartOfMonth(Instant{1774695600, 123})
	if got := Describe(day, madrid, at).ISOLocal; got != "2026-03-28T00:00:00+01:00" {
		t.Errorf("start of day is %s", got)
	}
	if got := Describe(month, madrid, at).ISOLocal; got != "2026-03-01T00:00:00+01:00" {
		t.Errorf("start of month is %s", got)
	}
	if _, err := UTC.AddDays(Instant{MaxSeconds, 0}, 1); err == nil {
		t.Error("a day past the end of year 9999 is accepted")
	}
	if _, err := (Instant{MaxSeconds, 0}).Add(1); err == nil {
		t.Error("a second past the end of year 9999 is accepted")
	}
}

func TestDescribe(t *testing.T) {
	madrid := mustZone(t, "Europe/Madrid")
	at := Instant{1767225600, 123_456_000}
	now := Instant{1767225600 + 2*3600 + 5, 0}
	got := Describe(at, madrid, now)
	want := Description{
		Seconds: "1767225600", Milliseconds: "1767225600123", Microseconds: "1767225600123456", Nanoseconds: "1767225600123456000",
		ISOUTC: "2026-01-01T00:00:00.123456Z", ISOLocal: "2026-01-01T01:00:00.123456+01:00", RFC2822: "Thu, 01 Jan 2026 01:00:00 +0100",
		HumanLocal: "Thursday, 1 January 2026, 01:00:00 UTC+01:00", HumanUTC: "Thursday, 1 January 2026, 00:00:00 UTC",
		Relative: "2 hours ago", Weekday: "Thursday", DayOfYear: 1, ISOWeek: "2026-W01", LeapYear: false, Offset: "UTC+01:00",
	}
	if got != want {
		t.Errorf("Describe =\n%+v\nwant\n%+v", got, want)
	}

	// The calendar of a few awkward days.
	for _, c := range []struct {
		date, week string
		day        int
		leap       bool
	}{
		{"2024-12-30", "2025-W01", 365, true}, // Monday of the first week of 2025
		{"2021-01-03", "2020-W53", 3, false},  // Sunday still in the last week of 2020
		{"2026-12-31", "2026-W53", 365, false},
		{"2024-02-29", "2024-W09", 60, true},
		{"2100-03-01", "2100-W09", 60, false}, // 2100 is not a leap year
		{"2000-12-31", "2000-W52", 366, true},
	} {
		parsed, err := Parse(c.date, Options{})
		if err != nil {
			t.Fatal(err)
		}
		d := Describe(parsed.Instant, UTC, parsed.Instant)
		if d.ISOWeek != c.week || d.DayOfYear != c.day || d.LeapYear != c.leap {
			t.Errorf("%s: week %s day %d leap %v, want %s %d %v", c.date, d.ISOWeek, d.DayOfYear, d.LeapYear, c.week, c.day, c.leap)
		}
	}
}

func TestRelative(t *testing.T) {
	now := Instant{1767225600, 500_000_000}
	for _, c := range []struct {
		at   Instant
		want string
	}{
		{now, "just now"},
		{Instant{1767225600, 900_000_000}, "just now"},
		{Instant{1767225601, 0}, "just now"}, // 0.5 s ahead
		{Instant{1767225601, 500_000_000}, "in 1 second"},
		{Instant{1767225599, 600_000_000}, "just now"},
		{Instant{1767225599, 0}, "1 second ago"},
		{Instant{1767225598, 500_000_000}, "2 seconds ago"},
		{Instant{1767225600 + 59, 500_000_000}, "in 59 seconds"},
		{Instant{1767225600 + 60, 500_000_000}, "in 1 minute"},
		{Instant{1767225600 - 3599, 500_000_000}, "59 minutes ago"},
		{Instant{1767225600 + 3600, 500_000_000}, "in 1 hour"},
		{Instant{1767225600 - 2*3600 - 59, 500_000_000}, "2 hours ago"},
		{Instant{1767225600 + 86400, 500_000_000}, "in 1 day"},
		{Instant{1767225600 + 5*86400, 500_000_000}, "in 5 days"},
		{Instant{1767225600 - 30*86400, 500_000_000}, "30 days ago"},
		{Instant{1767225600 + 31*86400, 500_000_000}, "in 1 month"},
		{Instant{1767225600 - 200*86400, 500_000_000}, "6 months ago"},
		{Instant{1767225600 + 364*86400, 500_000_000}, "in 11 months"},
		{Instant{1767225600 + 366*86400, 500_000_000}, "in 1 year"},
		{Instant{1767225600 - 5*366*86400, 500_000_000}, "5 years ago"},
	} {
		if got := Relative(c.at, now); got != c.want {
			t.Errorf("Relative(%+v) = %q, want %q", c.at, got, c.want)
		}
	}
}

func TestOffsets(t *testing.T) {
	for _, c := range []struct {
		seconds int
		label   string
	}{{0, "UTC+00:00"}, {3600, "UTC+01:00"}, {-12600, "UTC-03:30"}, {20700, "UTC+05:45"}, {-3199, "UTC-00:53:19"}} {
		if got := OffsetLabel(c.seconds); got != c.label {
			t.Errorf("OffsetLabel(%d) = %s, want %s", c.seconds, got, c.label)
		}
	}
	for _, c := range []struct {
		offset, reference int
		want              string
	}{
		{32400, 3600, "+8h"}, {3600, 32400, "-8h"}, {3600, 3600, "same"}, {19800, 0, "+5h 30m"},
		{0, 12600, "-3h 30m"}, {2700, 0, "+45m"}, {3601, 0, "+1h 1s"},
	} {
		if got := OffsetDifference(c.offset, c.reference); got != c.want {
			t.Errorf("OffsetDifference(%d, %d) = %s, want %s", c.offset, c.reference, got, c.want)
		}
	}
	for _, c := range []struct {
		weekday, hour int
		want          string
	}{
		{0, 12, "weekend"}, {6, 3, "weekend"}, {1, 8, "off"}, {1, 9, "business"}, {5, 16, "business"}, {5, 17, "off"}, {3, 23, "off"},
	} {
		if got := Daypart(c.weekday, c.hour); got != c.want {
			t.Errorf("Daypart(%d, %d) = %s, want %s", c.weekday, c.hour, got, c.want)
		}
	}
}

func TestRow(t *testing.T) {
	tokyo := mustZone(t, "Asia/Tokyo")
	madrid := mustZone(t, "Europe/Madrid")
	got := Row(Instant{1767225600, 0}, tokyo, madrid)
	want := ZoneRow{Zone: "Asia/Tokyo", Date: "2026-01-01", Time: "09:00:00", Weekday: "Thu", Offset: "UTC+09:00", OffsetSeconds: 32400, Difference: "+8h", Daypart: "business"}
	if got != want {
		t.Errorf("Row = %+v, want %+v", got, want)
	}
}

func TestCivilCalendarMatchesTime(t *testing.T) {
	for days := int64(-2_000_000); days <= 3_000_000; days += 37 {
		year, month, day := civilFromDays(days)
		date := time.Unix(days*86400, 0).UTC()
		if year != date.Year() || month != int(date.Month()) || day != date.Day() {
			t.Fatalf("day %d: %d-%d-%d, want %s", days, year, month, day, date.Format(time.DateOnly))
		}
		if back := daysFromCivil(year, month, day); back != days {
			t.Fatalf("day %d: back to %d", days, back)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"0", "-1.5", "1767225600123", "2026-01-01T00:00:00Z", "2026-01-01 12:30", "20260101T000000+0100",
		"Thu, 01 Jan 2026 00:00:00 +0000", "1 Jan 26 00:00 EST", "", "9", "1e9", "2026-02-30"} {
		f.Add(seed, "auto")
	}
	zone := mustZone(f, "America/St_Johns")
	f.Fuzz(func(t *testing.T, input, unit string) {
		parsed, err := Parse(input, Options{Unit: Unit(unit), Zone: zone})
		if err != nil {
			return
		}
		if !parsed.Instant.Valid() {
			t.Fatalf("Parse(%q) made the invalid instant %+v", input, parsed.Instant)
		}
		// What was read can be written down in two ways, and both read back the same.
		d := Describe(parsed.Instant, zone, parsed.Instant)
		for _, text := range []string{d.ISOUTC, d.ISOLocal} {
			back, err := Parse(text, Options{})
			if err != nil || back.Instant != parsed.Instant {
				t.Fatalf("%q is read as %+v, %v; want %+v", text, back.Instant, err, parsed.Instant)
			}
		}
		if back, err := Parse(FormatEpoch(parsed.Instant, Nanoseconds), Options{Unit: Nanoseconds}); err != nil || back.Instant != parsed.Instant {
			t.Fatalf("%+v does not survive nanoseconds: %+v, %v", parsed.Instant, back.Instant, err)
		}
	})
}
