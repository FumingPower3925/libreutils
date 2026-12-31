package timestampconverter

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"
	"testing"

	_ "time/tzdata" // the same zone rules whatever the machine running the tests

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/timestamp"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

func render(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := page().Render(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// The page offers every unit of the engine, in the engine's order, and a
// quick choice for every preset zone.
func TestPageOffersEveryUnitAndPreset(t *testing.T) {
	html := render(t)
	var offered []string
	for _, match := range regexp.MustCompile(`<option value="([^"]*)">([^<]*)</option>`).FindAllStringSubmatch(html, -1) {
		offered = append(offered, match[1]+"="+match[2])
	}
	var want []string
	for _, unit := range timestamp.Units() {
		want = append(want, string(unit.ID)+"="+unit.Label)
	}
	if strings.Join(offered, "|") != strings.Join(want, "|") {
		t.Errorf("the page offers %v, the engine has %v", offered, want)
	}
	var presets []string
	for _, match := range regexp.MustCompile(`data-zone="([^"]*)"`).FindAllStringSubmatch(html, -1) {
		presets = append(presets, match[1])
	}
	if strings.Join(presets, "|") != strings.Join(timestamp.PresetZones(), "|") {
		t.Errorf("the page has the presets %v, the engine %v", presets, timestamp.PresetZones())
	}
}

// Everything the script needs from the page is there, and the page asks the
// script for nothing that is not.
func TestPageAndScriptAgreeOnIDs(t *testing.T) {
	html := render(t)
	for _, match := range regexp.MustCompile(`\$\('#([a-z0-9-]+)'\)`).FindAllSubmatch(Tool.Script, -1) {
		if !strings.Contains(html, `id="`+string(match[1])+`"`) {
			t.Errorf("the script looks for #%s, which the page does not have", match[1])
		}
	}
	for _, forbidden := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", ".style.", "setAttribute('style'", "document.write", "eval(", "localStorage", "sessionStorage", "fetch("} {
		if bytes.Contains(Tool.Script, []byte(forbidden)) {
			t.Errorf("the script uses %s", forbidden)
		}
	}
	if strings.Contains(html, "style=") {
		t.Error("the page has an inline style")
	}
	// Every result line the engine can fill has a place on the page, and
	// every place is filled.
	for _, key := range []string{"seconds", "milliseconds", "microseconds", "nanoseconds", "iso-utc", "iso-local", "rfc2822", "human-local", "human-utc", "relative", "day-of-year", "iso-week", "leap-year"} {
		if !strings.Contains(html, `id="tc-out-`+key+`"`) {
			t.Errorf("the page has no result line %s", key)
		}
		if !bytes.Contains(Tool.Script, []byte("'"+key+"'")) {
			t.Errorf("the script does not fill the result line %s", key)
		}
	}
}

type instant = timestamp.Instant

func at(sec int64, nsec int) instant { return instant{Sec: sec, Nsec: nsec} }

type scriptResult[T any] struct {
	OK    *T      `json:"ok"`
	Error *string `json:"error"`
}

type parseCase struct {
	Input string `json:"input"`
	Unit  string `json:"unit"`
	Zone  string `json:"zone"`
}

type describeCase struct {
	At   instant `json:"at"`
	Zone string  `json:"zone"`
	Now  instant `json:"now"`
}

type rowCase struct {
	At        instant `json:"at"`
	Zone      string  `json:"zone"`
	Reference string  `json:"reference"`
}

type localCase struct {
	Zone string `json:"zone"`
	Wall struct {
		Year   int `json:"year"`
		Month  int `json:"month"`
		Day    int `json:"day"`
		Hour   int `json:"hour"`
		Minute int `json:"minute"`
		Second int `json:"second"`
		Nsec   int `json:"nsec"`
	} `json:"wall"`
}

type shiftCase struct {
	At   instant `json:"at"`
	Zone string  `json:"zone"`
	Op   string  `json:"op"`
	Days int     `json:"days"`
}

type epochCase struct {
	At   instant `json:"at"`
	Unit string  `json:"unit"`
}

type relativeCase struct {
	At  instant `json:"at"`
	Now instant `json:"now"`
}

type offsetCase struct {
	Offset    int `json:"offset"`
	Reference int `json:"reference"`
}

type daypartCase struct {
	Weekday int `json:"weekday"`
	Hour    int `json:"hour"`
}

type parsedResult struct {
	Instant       instant `json:"instant"`
	Kind          string  `json:"kind"`
	Unit          string  `json:"unit"`
	HasOffset     bool    `json:"hasOffset"`
	OffsetSeconds int     `json:"offsetSeconds"`
}

// zonesUnderTest covers whole and half hour offsets, a quarter hour, both
// hemispheres, a zone whose daylight time is the winter one and a change of
// half an hour. Zones whose rules were changed lately, and may be again, are
// left out: the engine and the browser may be built from different editions
// of the IANA database.
var zonesUnderTest = []string{
	"UTC", "Europe/Madrid", "Europe/London", "Europe/Dublin", "America/New_York", "America/Los_Angeles", "America/St_Johns",
	"Asia/Tokyo", "Asia/Kolkata", "Asia/Kathmandu", "Australia/Sydney", "Australia/Lord_Howe", "Pacific/Auckland", "Pacific/Kiritimati",
	"UTC+05:30", "-08:00", "GMT+14", "UTC-12",
}

func zoneOf(t *testing.T, name string) timestamp.Zone {
	t.Helper()
	zone, err := timestamp.ParseZone(name)
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

type gen struct{ r *rand.Rand }

func (g gen) pick(list []string) string { return list[g.r.IntN(len(list))] }

// instant is a random moment between 1970 and 2100, or anywhere in years 1
// to 9999 when wide is set.
func (g gen) instant(wide bool) instant {
	nsec := 0
	switch g.r.IntN(4) {
	case 1:
		nsec = g.r.IntN(1000) * 1_000_000
	case 2:
		nsec = g.r.IntN(1_000_000_000)
	}
	if wide {
		return at(timestamp.MinSeconds+g.r.Int64N(timestamp.MaxSeconds-timestamp.MinSeconds+1), nsec)
	}
	return at(g.r.Int64N(4_102_444_800), nsec)
}

// Dates and clock changes of the years 2020 to 2030 are where zones differ.
func (g gen) recent() instant {
	return at(1_577_836_800+g.r.Int64N(11*365*86400), g.r.IntN(2)*g.r.IntN(1_000_000_000))
}

func TestScriptMatchesEngine(t *testing.T) {
	g := gen{rand.New(rand.NewPCG(48, 83))}
	var in struct {
		Parse    []parseCase    `json:"parse"`
		Digits   []string       `json:"digits"`
		Describe []describeCase `json:"describe"`
		Rows     []rowCase      `json:"rows"`
		Local    []localCase    `json:"local"`
		Shift    []shiftCase    `json:"shift"`
		Epoch    []epochCase    `json:"epoch"`
		Relative []relativeCase `json:"relative"`
		Offsets  []offsetCase   `json:"offsets"`
		Dayparts []daypartCase  `json:"dayparts"`
		Names    []string       `json:"names"`
	}

	// --- Text: numbers, dates and things that are neither.
	units := []string{"auto", "auto", "auto", "s", "ms", "us", "ns"}
	numbers := []string{"0", "1", "-1", "1767225600", "1767225600123", "1767225600123456", "1767225600123456789", "253402300799", "253402300800", "-62135596800", "-62135596801",
		"99999999999", "100000000000", "99999999999999", "100000000000000", "99999999999999999", "100000000000000000", "0.5", "-0.5", "1.", ".5", "1.2.3", "+5", "--5", "1e9", "0x1f",
		"0000000000000000000000001", "-0", "-0.000000001", "1767225600.123456789123", strings.Repeat("9", 40), strings.Repeat("9", 41), strings.Repeat("1", 20) + "." + strings.Repeat("2", 21)}
	dates := []string{
		"2026-01-01", "2026-01-01T00:00:00Z", "2026-01-01T00:00:00z", "2026-01-01t00:00:00Z", "2026-01-01 00:00:00", "2026-01-01 00:00", "2026-01-01T00:00", "2026-01-01T12:34:56.789", "2026-01-01T12:34:56,5",
		"2026-01-01T12:34:56.123456789012Z", "2026-01-01T12:34:56.1234567890", "2026-06-15T12:34:56+02:00", "2026-06-15T12:34:56+0200", "2026-06-15T12:34:56+02", "2026-06-15 12:34:56 UTC", "2026-06-15 12:34:56UTC",
		"2026-06-15 12:34:56 GMT", "2026-06-15T12:34:56-09:30", "2026-06-15T12:34:56+24:00", "2026-06-15T12:34:56+05:60", "0001-01-01T00:00:00Z", "0001-01-01T00:00:00+00:01", "0001-01-01T00:00:00-23:59", "9999-12-31T23:59:59Z",
		"9999-12-31T23:59:59-00:01", "9999-12-31T23:59:59.999999999Z", "0000-12-31T23:59:59Z", "2024-02-29", "2025-02-29", "2100-02-29", "2000-02-29", "2026-04-31", "2026-13-01", "2026-00-10", "2026-01-00", "2026-01-01T24:00:00Z",
		"2026-01-01T23:59:60Z", "2026-1-1", "20260101T123456Z", "20260101T1234Z", "20260101t123456.5+0100", "20260101T123456", "20260101", "2026-03-29T02:30:00", "2026-03-29T03:30:00", "2026-10-25T02:30:00", "2026-03-08T02:30:00", "2026-11-01T01:30:00",
		"2026-10-04T02:15:00", "2026-04-05T01:45:00", "1970-01-01T00:00:00Z", "1969-12-31T23:59:59.5Z", "1900-01-01T00:00:00", "1800-06-15T12:00:00", "3000-01-01T00:00:00", "9999-12-31T23:59:59", "0001-01-01T00:00:00",
		"Thu, 01 Jan 2026 00:00:00 +0000", "Thu, 01 Jan 2026 00:00:00 GMT", "Thu, 1 Jan 2026 00:00 UT", "1 Jan 2026 00:00:00 Z", "Wed, 31 Dec 2025 16:00:00 PST", "Wed, 31 Dec 2025 19:00:00 EST", "Wed, 31 Dec 2025 19:00:00 edt",
		"Sun, 06 Nov 94 08:49:37 GMT", "Sun, 06 Nov 49 08:49:37 GMT", "Sun, 06 Nov 50 08:49:37 GMT", "6 nov 100 08:49:37 GMT", "Tuesday, 06 November 2012 08:49:37 +0530", "Mon, 06 Nov 2012 08:49:37 -0000", "Mon, 06 Nov 2012 08:49:37 +2400",
		"Mon, 06 Nov 2012 08:49:37 +0560", "Mon, 06 Nov 2012 08:49 +0100", "Mon, 06 Nov 2012 08:49:37 +0100 (CET)", "06 Nov 2012 08:49:37 FOO", "06 Foo 2012 08:49:37 GMT", "Xyz, 06 Nov 2012 08:49:37 GMT", "31 Feb 2026 00:00 GMT", "29 Feb 2024 00:00 GMT",
		"0001 Jan 01 00:00 GMT", "1 Jan 0001 00:00 GMT", "1 Jan 0001 00:00 +0100", "31 Dec 9999 23:59:59 -0100", "31 Dec 9999 23:59:59 GMT",
		"", "   ", "\n", "hello", "Thursday", "2026-01-01T", "2026-01-01 12", "T12:00", "12:00", "2026/01/01", "01/02/2026", "1 January 2026", "now", "NaN", "Infinity", "٢٠٢٦-٠١-٠١", "2026-01-01T00:00:00Z extra",
	}
	for _, text := range append(append([]string{}, numbers...), dates...) {
		for range 2 {
			in.Parse = append(in.Parse, parseCase{text, g.pick(units), g.pick(zonesUnderTest)})
		}
		in.Parse = append(in.Parse, parseCase{" \t" + text + "\r\n ", "auto", "Europe/Madrid"})
	}
	for range 3000 {
		// Random numbers of every size, with and without fractions and signs.
		digits := strings.Repeat("7", 1+g.r.IntN(25))
		b := []byte(digits)
		for i := range b {
			b[i] = byte('0' + g.r.IntN(10))
		}
		text := string(b)
		if g.r.IntN(3) == 0 {
			text += "." + text[:1+g.r.IntN(min(len(text), 12))]
		}
		if g.r.IntN(4) == 0 {
			text = "-" + text
		}
		in.Parse = append(in.Parse, parseCase{text, g.pick(units), "UTC"})
		in.Digits = append(in.Digits, string(b))
	}
	for range 3000 {
		// Random dates in every spelling the engine knows.
		a := g.instant(g.r.IntN(5) == 0)
		d := timestamp.Describe(a, zoneOf(t, g.pick(zonesUnderTest)), a)
		text := g.pick([]string{d.ISOUTC, d.ISOLocal, d.RFC2822, strings.Replace(d.ISOLocal, "T", " ", 1), d.ISOUTC[:10], d.ISOLocal[:19], strings.ReplaceAll(strings.ReplaceAll(d.ISOUTC, "-", ""), ":", "")})
		in.Parse = append(in.Parse, parseCase{text, "auto", g.pick(zonesUnderTest)})
	}

	// --- Describing an instant.
	edges := []instant{at(0, 0), at(-1, 999_999_999), at(1, 1), at(timestamp.MinSeconds, 0), at(timestamp.MaxSeconds, 999_999_999), at(1767225600, 0), at(1767225600, 123_000_000), at(1767225600, 123_456_000), at(1767225600, 123_456_789),
		at(1735689599, 0), at(1735689600, 0), at(1230768000, 0), at(1609459199, 0), at(1893456000, 0), at(1893455999, 0), at(951782400+59*86400, 0)}
	for _, a := range edges {
		for _, name := range zonesUnderTest[:4] {
			in.Describe = append(in.Describe, describeCase{a, name, at(1767225600, 5)})
			in.Rows = append(in.Rows, rowCase{a, name, "Asia/Tokyo"})
		}
	}
	for range 2500 {
		a := g.instant(false)
		if g.r.IntN(3) == 0 {
			a = g.recent()
		}
		now := a
		switch g.r.IntN(4) {
		case 0:
			now = at(a.Sec+g.r.Int64N(2*31557600*40)-31557600*40, g.r.IntN(1_000_000_000))
		case 1:
			now = at(a.Sec+g.r.Int64N(7200)-3600, g.r.IntN(2)*g.r.IntN(1_000_000_000))
		case 2:
			now = g.instant(false)
		}
		if !now.Valid() {
			now = a
		}
		zone, other := g.pick(zonesUnderTest), g.pick(zonesUnderTest)
		in.Describe = append(in.Describe, describeCase{a, zone, now})
		in.Rows = append(in.Rows, rowCase{a, zone, other})
		in.Relative = append(in.Relative, relativeCase{a, now})
	}
	for range 400 {
		// Anywhere in the years 1 to 9999: only zones with no history are compared.
		in.Describe = append(in.Describe, describeCase{g.instant(true), g.pick([]string{"UTC", "UTC+05:30", "-08:00"}), g.instant(true)})
		a := g.instant(true)
		in.Rows = append(in.Rows, rowCase{a, g.pick([]string{"UTC", "UTC+05:30", "-08:00", "GMT+14"}), "UTC-12"})
	}

	// --- Wall clocks: random ones, and every one around every change of clocks.
	for range 1500 {
		var c localCase
		c.Zone = g.pick(zonesUnderTest)
		year := 1970 + g.r.IntN(130)
		c.Wall.Year, c.Wall.Month, c.Wall.Day = year, 1+g.r.IntN(12), 1+g.r.IntN(31)
		c.Wall.Hour, c.Wall.Minute, c.Wall.Second = g.r.IntN(25), g.r.IntN(61), g.r.IntN(61)
		if g.r.IntN(4) == 0 {
			c.Wall.Nsec = g.r.IntN(1_000_000_000)
		}
		in.Local = append(in.Local, c)
	}
	transitions := 0
	for _, name := range zonesUnderTest {
		zone := zoneOf(t, name)
		previous := zone.OffsetAt(1_577_836_800)
		for sec := int64(1_577_836_800); sec < 1_924_991_999; sec += 1800 {
			offset := zone.OffsetAt(sec)
			if offset == previous {
				continue
			}
			previous = offset
			transitions++
			// Wall times from three hours before to three hours after, every ten minutes.
			for step := -18; step <= 18; step++ {
				w := zone.LocalWall(at(sec+int64(step)*600, 0))
				var c localCase
				c.Zone = name
				c.Wall.Year, c.Wall.Month, c.Wall.Day, c.Wall.Hour, c.Wall.Minute, c.Wall.Second = w.Year, w.Month, w.Day, w.Hour, w.Minute, w.Second
				in.Local = append(in.Local, c)
			}
		}
	}
	if transitions < 150 {
		t.Fatalf("only %d changes of clocks were found", transitions)
	}
	for _, y := range []int{1, 2, 4, 100, 1582, 1900, 2000, 2024, 2100, 9999} {
		for _, name := range []string{"UTC", "UTC+05:30", "-08:00", "GMT+14"} {
			var c localCase
			c.Zone, c.Wall.Year, c.Wall.Month, c.Wall.Day = name, y, 3, 1
			in.Local = append(in.Local, c)
			c.Wall.Month, c.Wall.Day, c.Wall.Hour, c.Wall.Minute, c.Wall.Second = 12, 31, 23, 59, 59
			in.Local = append(in.Local, c)
			c.Wall.Month, c.Wall.Day, c.Wall.Hour, c.Wall.Minute, c.Wall.Second = 1, 1, 0, 0, 0
			in.Local = append(in.Local, c)
		}
	}

	// --- Shifts.
	for range 1500 {
		a := g.recent()
		zone := g.pick(zonesUnderTest)
		in.Shift = append(in.Shift, shiftCase{a, zone, g.pick([]string{"days", "days", "day", "month"}), []int{-1, 1, 7, -7, 30, -30, 365, 0, 200, -400}[g.r.IntN(10)]})
	}
	in.Shift = append(in.Shift, shiftCase{at(timestamp.MaxSeconds, 0), "UTC", "days", 1}, shiftCase{at(timestamp.MinSeconds, 0), "UTC", "days", -1},
		shiftCase{at(timestamp.MinSeconds+3600, 0), "UTC", "day", 0}, shiftCase{at(timestamp.MaxSeconds, 0), "UTC", "month", 0})

	// --- Counts, differences and the rest.
	for range 500 {
		unit := []string{"auto", "s", "ms", "us", "ns"}[g.r.IntN(5)]
		in.Epoch = append(in.Epoch, epochCase{g.instant(g.r.IntN(2) == 0), unit})
	}
	in.Epoch = append(in.Epoch, epochCase{at(-1, 999_999_999), "s"}, epochCase{at(-1, 999_999_999), "ns"}, epochCase{at(-2, 500_000_000), "ms"}, epochCase{at(0, 0), "us"})
	for _, offset := range []int{0, 3600, -3600, 19800, -12600, 20700, 45900, 50400, -43200, 3, -3199, 12 * 3600, 3601} {
		for _, reference := range []int{0, 3600, -18000, 19800, 12600} {
			in.Offsets = append(in.Offsets, offsetCase{offset, reference})
		}
	}
	for weekday := range 7 {
		for hour := range 24 {
			in.Dayparts = append(in.Dayparts, daypartCase{weekday, hour})
		}
	}
	in.Names = append(append([]string{}, zonesUnderTest...), "utc", "Utc", " UTC ", "Z", "gmt", "etc/utc", "+0530", "UTC+5", "GMT-3:30", "+24:00", "UTC+05:60", "", "Mars/Olympus", "Europe/Madrid ")

	var got struct {
		Units        []timestamp.UnitInfo
		DefaultZones []string
		PresetZones  []string
		Bounds       [2]int64
		Messages     map[string]string
		Parsed       []scriptResult[parsedResult]
		Detected     []string
		Described    []scriptResult[timestamp.Description]
		Rows         []scriptResult[timestamp.ZoneRow]
		Locals       []scriptResult[instant]
		Shifts       []scriptResult[instant]
		Epochs       []string
		Relatives    []string
		Offsets      []struct{ Label, Difference string }
		Dayparts     []string
		Names        []scriptResult[string]
	}
	jstest.Run(t, "testdata/parity.mjs", in, &got)

	// The facts shared by name.
	if !reflect.DeepEqual(got.Units, timestamp.Units()) {
		t.Errorf("the script has the units %+v, the engine %+v", got.Units, timestamp.Units())
	}
	if !reflect.DeepEqual(got.DefaultZones, timestamp.DefaultZones()) || !reflect.DeepEqual(got.PresetZones, timestamp.PresetZones()) {
		t.Errorf("the script has the zones %v and %v, the engine %v and %v", got.DefaultZones, got.PresetZones, timestamp.DefaultZones(), timestamp.PresetZones())
	}
	if got.Bounds != [2]int64{timestamp.MinSeconds, timestamp.MaxSeconds} {
		t.Errorf("the script allows %v", got.Bounds)
	}
	wantMessages := map[string]string{"empty": timestamp.MsgEmpty, "unreadable": timestamp.MsgUnreadable, "tooLong": timestamp.MsgTooLong, "range": timestamp.MsgRange, "noSuchDate": timestamp.MsgNoSuchDate}
	if !reflect.DeepEqual(got.Messages, wantMessages) {
		t.Errorf("the script says %v, the engine %v", got.Messages, wantMessages)
	}
	if len(got.Parsed) != len(in.Parse) || len(got.Described) != len(in.Describe) || len(got.Rows) != len(in.Rows) || len(got.Locals) != len(in.Local) ||
		len(got.Shifts) != len(in.Shift) || len(got.Epochs) != len(in.Epoch) || len(got.Relatives) != len(in.Relative) || len(got.Offsets) != len(in.Offsets) ||
		len(got.Dayparts) != len(in.Dayparts) || len(got.Detected) != len(in.Digits) || len(got.Names) != len(in.Names) {
		t.Fatal("the script answered a different number of cases than it was given")
	}

	mismatches := 0
	report := func(what string, input any, format string, args ...any) {
		if mismatches++; mismatches <= 20 {
			t.Errorf("%s %+v:\n%s", what, input, fmt.Sprintf(format, args...))
		}
	}
	parsedOK, parsedErr, kinds := 0, 0, map[string]int{}
	for i, c := range in.Parse {
		want, err := timestamp.Parse(c.Input, timestamp.Options{Unit: timestamp.Unit(c.Unit), Zone: zoneOf(t, c.Zone)})
		result := got.Parsed[i]
		if err != nil {
			parsedErr++
			if result.Error == nil || *result.Error != err.Error() {
				report("parse", c, " script: %v %v\n engine: error %v", result.OK, ptr(result.Error), err)
			}
			continue
		}
		parsedOK++
		kinds[string(want.Kind)]++
		expected := parsedResult{want.Instant, string(want.Kind), string(want.Unit), want.HasOffset, want.OffsetSeconds}
		if result.OK == nil || *result.OK != expected {
			report("parse", c, " script: %+v %v\n engine: %+v", result.OK, ptr(result.Error), expected)
		}
	}
	for i, digits := range in.Digits {
		if want := string(timestamp.DetectUnit(digits)); got.Detected[i] != want {
			report("unit of", digits, " script: %s\n engine: %s", got.Detected[i], want)
		}
	}
	for i, c := range in.Describe {
		want := timestamp.Describe(c.At, zoneOf(t, c.Zone), c.Now)
		if result := got.Described[i]; result.OK == nil || *result.OK != want {
			report("describe", c, " script: %+v %v\n engine: %+v", result.OK, ptr(result.Error), want)
		}
	}
	for i, c := range in.Rows {
		want := timestamp.Row(c.At, zoneOf(t, c.Zone), zoneOf(t, c.Reference))
		if result := got.Rows[i]; result.OK == nil || *result.OK != want {
			report("row", c, " script: %+v %v\n engine: %+v", result.OK, ptr(result.Error), want)
		}
	}
	localOK, localErr := 0, 0
	for i, c := range in.Local {
		want, err := zoneOf(t, c.Zone).FromLocal(timestamp.Wall{Year: c.Wall.Year, Month: c.Wall.Month, Day: c.Wall.Day, Hour: c.Wall.Hour, Minute: c.Wall.Minute, Second: c.Wall.Second, Nsec: c.Wall.Nsec})
		result := got.Locals[i]
		if err != nil {
			localErr++
			if result.Error == nil || *result.Error != err.Error() {
				report("wall time", c, " script: %+v %v\n engine: error %v", result.OK, ptr(result.Error), err)
			}
			continue
		}
		localOK++
		if result.OK == nil || *result.OK != want {
			report("wall time", c, " script: %+v %v\n engine: %+v", result.OK, ptr(result.Error), want)
		}
	}
	for i, c := range in.Shift {
		zone := zoneOf(t, c.Zone)
		var want instant
		var err error
		switch c.Op {
		case "days":
			want, err = zone.AddDays(c.At, c.Days)
		case "day":
			want, err = zone.StartOfDay(c.At)
		default:
			want, err = zone.StartOfMonth(c.At)
		}
		result := got.Shifts[i]
		if err != nil {
			if result.Error == nil || *result.Error != err.Error() {
				report("shift", c, " script: %+v %v\n engine: error %v", result.OK, ptr(result.Error), err)
			}
			continue
		}
		if result.OK == nil || *result.OK != want {
			report("shift", c, " script: %+v %v\n engine: %+v", result.OK, ptr(result.Error), want)
		}
	}
	for i, c := range in.Epoch {
		if want := timestamp.FormatEpoch(c.At, timestamp.Unit(c.Unit)); got.Epochs[i] != want {
			report("epoch", c, " script: %s\n engine: %s", got.Epochs[i], want)
		}
	}
	for i, c := range in.Relative {
		if want := timestamp.Relative(c.At, c.Now); got.Relatives[i] != want {
			report("relative", c, " script: %s\n engine: %s", got.Relatives[i], want)
		}
	}
	for i, c := range in.Offsets {
		if got.Offsets[i].Label != timestamp.OffsetLabel(c.Offset) || got.Offsets[i].Difference != timestamp.OffsetDifference(c.Offset, c.Reference) {
			report("offset", c, " script: %+v\n engine: %s %s", got.Offsets[i], timestamp.OffsetLabel(c.Offset), timestamp.OffsetDifference(c.Offset, c.Reference))
		}
	}
	for i, c := range in.Dayparts {
		if want := timestamp.Daypart(c.Weekday, c.Hour); got.Dayparts[i] != want {
			report("daypart", c, " script: %s\n engine: %s", got.Dayparts[i], want)
		}
	}
	for i, name := range in.Names {
		zone, err := timestamp.ParseZone(name)
		result := got.Names[i]
		if err != nil {
			if result.Error == nil {
				report("zone name", name, " script: %v\n engine: error %v", ptr(result.OK), err)
			}
			continue
		}
		if result.OK == nil || *result.OK != zone.Name {
			report("zone name", name, " script: %v %v\n engine: %s", ptr(result.OK), ptr(result.Error), zone.Name)
		}
	}
	if mismatches > 0 {
		t.Errorf("%d cases differ", mismatches)
	}
	// The generators must exercise both sides of everything.
	if parsedOK < 2500 || parsedErr < 150 || kinds["epoch"] < 1500 || kinds["iso"] < 800 || kinds["rfc2822"] < 300 || localOK < 1000 || localErr < 100 {
		t.Errorf("the generated cases are too one-sided: %d read (%v) and %d refused, %d wall times and %d refused", parsedOK, kinds, parsedErr, localOK, localErr)
	}
}

func ptr[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
