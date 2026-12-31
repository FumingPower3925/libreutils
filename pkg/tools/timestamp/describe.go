package timestamp

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

var (
	weekdayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	monthNames   = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
)

// Description is everything the converter shows about an instant, in a zone.
type Description struct {
	Seconds      string `json:"seconds"`
	Milliseconds string `json:"milliseconds"`
	Microseconds string `json:"microseconds"`
	Nanoseconds  string `json:"nanoseconds"`
	ISOUTC       string `json:"isoUTC"`
	ISOLocal     string `json:"isoLocal"`
	RFC2822      string `json:"rfc2822"`
	HumanLocal   string `json:"humanLocal"`
	HumanUTC     string `json:"humanUTC"`
	Relative     string `json:"relative"`
	Weekday      string `json:"weekday"`
	DayOfYear    int    `json:"dayOfYear"`
	ISOWeek      string `json:"isoWeek"`
	LeapYear     bool   `json:"leapYear"`
	Offset       string `json:"offset"`
}

// ZoneRow is one line of the world table: an instant in one zone.
type ZoneRow struct {
	Zone          string `json:"zone"`
	Date          string `json:"date"`
	Time          string `json:"time"`
	Weekday       string `json:"weekday"`
	Offset        string `json:"offset"`
	OffsetSeconds int    `json:"offsetSeconds"`
	// Difference is the offset against a reference zone, such as "+9h".
	Difference string `json:"difference"`
	// Daypart is "business" (Monday to Friday, 09:00 to 17:00), "weekend"
	// or "off".
	Daypart string `json:"daypart"`
}

// Daypart classifies a moment of the week by the clock of a place.
func Daypart(weekday, hour int) string {
	switch {
	case weekday == 0 || weekday == 6:
		return "weekend"
	case hour >= 9 && hour < 17:
		return "business"
	}
	return "off"
}

// units counts an instant in a unit, rounding down.
func units(at Instant, perSecond int64) string {
	count := new(big.Int).Mul(big.NewInt(at.Sec), big.NewInt(perSecond))
	return count.Add(count, big.NewInt(int64(at.Nsec)*perSecond/1_000_000_000)).String()
}

func fraction(nsec int) string {
	switch {
	case nsec == 0:
		return ""
	case nsec%1_000_000 == 0:
		return fmt.Sprintf(".%03d", nsec/1_000_000)
	case nsec%1_000 == 0:
		return fmt.Sprintf(".%06d", nsec/1_000)
	}
	return fmt.Sprintf(".%09d", nsec)
}

// iso spells a wall time and an offset as ISO 8601; utc picks "Z".
func iso(w Wall, offset int, utc bool) string {
	text := fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02d%s", w.Year, w.Month, w.Day, w.Hour, w.Minute, w.Second, fraction(w.Nsec))
	if utc {
		return text + "Z"
	}
	return text + strings.TrimPrefix(OffsetLabel(offset), "UTC")
}

func human(w Wall, weekday int, suffix string) string {
	return fmt.Sprintf("%s, %d %s %d, %02d:%02d:%02d %s", weekdayNames[weekday], w.Day, monthNames[w.Month-1], w.Year, w.Hour, w.Minute, w.Second, suffix)
}

// Relative says how far an instant is from a reference, as "3 hours ago" or
// "in 2 days". It counts whole units and rounds towards zero; less than a
// second away is "just now".
func Relative(at, now Instant) string {
	delta, nanos := at.Sec-now.Sec, at.Nsec-now.Nsec
	if delta > 0 && nanos < 0 {
		delta--
	} else if delta < 0 && nanos > 0 {
		delta++
	}
	future := delta > 0
	if delta < 0 {
		delta = -delta
	}
	if delta < 1 {
		return "just now"
	}
	var count int64
	var unit string
	switch {
	case delta < 60:
		count, unit = delta, "second"
	case delta < 3600:
		count, unit = delta/60, "minute"
	case delta < 86400:
		count, unit = delta/3600, "hour"
	case delta < 2629800:
		count, unit = delta/86400, "day"
	case delta < 31557600:
		count, unit = delta/2629800, "month"
	default:
		count, unit = delta/31557600, "year"
	}
	if count != 1 {
		unit += "s"
	}
	if future {
		return fmt.Sprintf("in %d %s", count, unit)
	}
	return fmt.Sprintf("%d %s ago", count, unit)
}

// Describe spells an instant out in a zone. now is the moment the relative
// time is measured from.
func Describe(at Instant, zone Zone, now Instant) Description {
	offset := zone.OffsetAt(at.Sec)
	local := zone.LocalWall(at)
	utc := UTC.LocalWall(at)
	t := at.Time().In(zone.location())
	year, week := t.ISOWeek()
	weekday := int(t.Weekday())
	utcWeekday := int(at.Time().Weekday())
	return Description{
		Seconds:      units(at, 1),
		Milliseconds: units(at, 1_000),
		Microseconds: units(at, 1_000_000),
		Nanoseconds:  units(at, 1_000_000_000),
		ISOUTC:       iso(utc, 0, true),
		ISOLocal:     iso(local, offset, false),
		RFC2822:      fmt.Sprintf("%s, %02d %s %04d %02d:%02d:%02d %s", weekdayNames[weekday][:3], local.Day, monthNames[local.Month-1][:3], local.Year, local.Hour, local.Minute, local.Second, rfcOffset(offset)),
		HumanLocal:   human(local, weekday, OffsetLabel(offset)),
		HumanUTC:     human(utc, utcWeekday, "UTC"),
		Relative:     Relative(at, now),
		Weekday:      weekdayNames[weekday],
		DayOfYear:    t.YearDay(),
		ISOWeek:      fmt.Sprintf("%04d-W%02d", year, week),
		LeapYear:     isLeap(local.Year),
		Offset:       OffsetLabel(offset),
	}
}

func rfcOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	return fmt.Sprintf("%s%02d%02d", sign, seconds/3600, seconds%3600/60)
}

// Row is the instant as one line of the world table, measured against the
// offset of a reference zone.
func Row(at Instant, zone, reference Zone) ZoneRow {
	offset := zone.OffsetAt(at.Sec)
	w := zone.LocalWall(at)
	weekday := int(at.Time().In(zone.location()).Weekday())
	return ZoneRow{
		Zone:          zone.Name,
		Date:          fmt.Sprintf("%04d-%02d-%02d", w.Year, w.Month, w.Day),
		Time:          fmt.Sprintf("%02d:%02d:%02d", w.Hour, w.Minute, w.Second),
		Weekday:       weekdayNames[weekday][:3],
		Offset:        OffsetLabel(offset),
		OffsetSeconds: offset,
		Difference:    OffsetDifference(offset, reference.OffsetAt(at.Sec)),
		Daypart:       Daypart(weekday, w.Hour),
	}
}

// FormatEpoch writes an instant as a decimal count of a unit, with a
// fraction only where the instant has one: "1767225600", "1767225600.25".
// Parse reads the result back to the same instant when the unit is the one
// given; Auto means seconds.
func FormatEpoch(at Instant, unit Unit) string {
	per, ok := unit.nanos()
	if !ok {
		unit, per = Seconds, 1_000_000_000
	}
	total := new(big.Int).Mul(big.NewInt(at.Sec), big.NewInt(1_000_000_000))
	total.Add(total, big.NewInt(int64(at.Nsec)))
	sign := ""
	if total.Sign() < 0 {
		sign = "-"
		total.Neg(total)
	}
	whole, rest := new(big.Int).QuoRem(total, big.NewInt(per), new(big.Int))
	text := sign + whole.String()
	if rest.Sign() == 0 {
		return text
	}
	width := len(strconv.FormatInt(per, 10)) - 1
	return text + "." + strings.TrimRight(fmt.Sprintf("%0*d", width, rest), "0")
}
