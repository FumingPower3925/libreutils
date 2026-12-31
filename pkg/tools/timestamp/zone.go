package timestamp

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Zone is a time zone: an IANA zone, UTC or a fixed offset. The zero value
// is UTC.
type Zone struct {
	// Name is the name the zone was asked for, in its canonical spelling.
	Name string
	loc  *time.Location
}

// UTC is Coordinated Universal Time.
var UTC = Zone{Name: "UTC", loc: time.UTC}

var fixedZoneRE = regexp.MustCompile(`^(?:UTC|GMT|utc|gmt)?([+-])([0-9]{1,2})(?::?([0-9]{2}))?$`)

// ParseZone finds a zone by IANA name ("Europe/Madrid"), by "UTC", or by a
// fixed offset ("UTC+05:30", "+0530", "-8").
func ParseZone(name string) (Zone, error) {
	name = strings.TrimSpace(name)
	switch strings.ToLower(name) {
	case "":
		return Zone{}, errors.New("timestamp: no time zone given")
	case "utc", "gmt", "z", "etc/utc":
		return UTC, nil
	}
	if m := fixedZoneRE.FindStringSubmatch(name); m != nil {
		hours, _ := strconv.Atoi(m[2])
		minutes, _ := strconv.Atoi(m[3])
		if hours > 23 || minutes > 59 {
			return Zone{}, fmt.Errorf("timestamp: %q is not a time zone offset", name)
		}
		seconds := hours*3600 + minutes*60
		if m[1] == "-" {
			seconds = -seconds
		}
		label := OffsetLabel(seconds)
		return Zone{Name: label, loc: time.FixedZone(label, seconds)}, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return Zone{}, fmt.Errorf("timestamp: unknown time zone %q", name)
	}
	return Zone{Name: name, loc: loc}, nil
}

func (z Zone) location() *time.Location {
	if z.loc == nil {
		return time.UTC
	}
	return z.loc
}

// OffsetAt is the zone's offset from UTC, in seconds, at an instant.
func (z Zone) OffsetAt(sec int64) int {
	_, offset := time.Unix(sec, 0).In(z.location()).Zone()
	return offset
}

// Wall is a date and time as a clock and a calendar show it.
type Wall struct {
	Year, Month, Day, Hour, Minute, Second, Nsec int
}

// daysFromCivil counts the days from 1970-01-01 to a date of the proleptic
// Gregorian calendar.
func daysFromCivil(year, month, day int) int64 {
	y := int64(year)
	if month <= 2 {
		y--
	}
	era := y / 400
	if y < 0 && y%400 != 0 {
		era--
	}
	yoe := y - era*400
	mp := int64(month+9) % 12
	doy := (153*mp+2)/5 + int64(day) - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// civilFromDays is the inverse of daysFromCivil.
func civilFromDays(days int64) (year, month, day int) {
	z := days + 719468
	era := z / 146097
	if z < 0 && z%146097 != 0 {
		era--
	}
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	y := yoe + era*400
	if m > 12 {
		m -= 12
	}
	if m <= 2 {
		y++
	}
	return int(y), int(m), int(d)
}

func isLeap(year int) bool { return year%4 == 0 && (year%100 != 0 || year%400 == 0) }

func daysIn(year, month int) int {
	switch month {
	case 2:
		if isLeap(year) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

func validWall(year, month, day, hour, minute, second int) bool {
	return year >= 1 && year <= 9999 && month >= 1 && month <= 12 && day >= 1 && day <= daysIn(year, month) &&
		hour >= 0 && hour <= 23 && minute >= 0 && minute <= 59 && second >= 0 && second <= 59
}

// wallSeconds is the instant a wall time would be if the zone were UTC.
func wallSeconds(year, month, day, hour, minute, second int) int64 {
	return daysFromCivil(year, month, day)*86400 + int64(hour)*3600 + int64(minute)*60 + int64(second)
}

// FromLocal finds the instant at which a clock in the zone shows the wall
// time. Where the clocks went back and the time occurred twice, it is the
// first time; where they went forward and the time never occurred, it is
// read with the offset from before the gap, which lands after the gap.
func (z Zone) FromLocal(w Wall) (Instant, error) {
	if !validWall(w.Year, w.Month, w.Day, w.Hour, w.Minute, w.Second) || w.Nsec < 0 || w.Nsec >= 1_000_000_000 {
		return Instant{}, refuse(MsgNoSuchDate)
	}
	wall := wallSeconds(w.Year, w.Month, w.Day, w.Hour, w.Minute, w.Second)
	before, after := z.OffsetAt(wall-86400), z.OffsetAt(wall+86400)
	sec := wall - int64(before)
	// Both offsets can be right (the hour repeats): the earlier instant is
	// the one with the larger offset.
	first, second := before, after
	if after > before {
		first, second = after, before
	}
	switch {
	case z.OffsetAt(wall-int64(first)) == first:
		sec = wall - int64(first)
	case z.OffsetAt(wall-int64(second)) == second:
		sec = wall - int64(second)
	}
	at := Instant{sec, w.Nsec}
	if !at.Valid() {
		return Instant{}, refuse(MsgRange)
	}
	return at, nil
}

// LocalWall is the wall time an instant has in the zone.
func (z Zone) LocalWall(at Instant) Wall {
	t := at.Time().In(z.location())
	return Wall{t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second(), at.Nsec}
}

// AddDays moves an instant by calendar days of the zone, keeping the time of
// day on the clock; across a change of clocks that is not 24 hours.
func (z Zone) AddDays(at Instant, days int) (Instant, error) {
	w := z.LocalWall(at)
	year, month, day := civilFromDays(daysFromCivil(w.Year, w.Month, w.Day) + int64(days))
	w.Year, w.Month, w.Day = year, month, day
	return z.FromLocal(w)
}

// StartOfDay is midnight, in the zone, at the start of the day of the instant.
func (z Zone) StartOfDay(at Instant) (Instant, error) {
	w := z.LocalWall(at)
	return z.FromLocal(Wall{Year: w.Year, Month: w.Month, Day: w.Day})
}

// StartOfMonth is midnight, in the zone, on the first day of the instant's month.
func (z Zone) StartOfMonth(at Instant) (Instant, error) {
	w := z.LocalWall(at)
	return z.FromLocal(Wall{Year: w.Year, Month: w.Month, Day: 1})
}

// OffsetLabel spells an offset as "UTC+01:00"; seconds are added only when
// the offset has them.
func OffsetLabel(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	label := fmt.Sprintf("UTC%s%02d:%02d", sign, seconds/3600, seconds%3600/60)
	if seconds%60 != 0 {
		label += fmt.Sprintf(":%02d", seconds%60)
	}
	return label
}

// OffsetDifference spells how far ahead (+) or behind (-) an offset is of
// another, as "+9h" or "-5h 30m"; "same" when they are equal.
func OffsetDifference(offset, reference int) string {
	diff := offset - reference
	if diff == 0 {
		return "same"
	}
	sign := "+"
	if diff < 0 {
		sign, diff = "-", -diff
	}
	var parts []string
	if diff >= 3600 {
		parts = append(parts, fmt.Sprintf("%dh", diff/3600))
	}
	if diff%3600 >= 60 {
		parts = append(parts, fmt.Sprintf("%dm", diff%3600/60))
	}
	if diff%60 != 0 {
		parts = append(parts, fmt.Sprintf("%ds", diff%60))
	}
	return sign + strings.Join(parts, " ")
}

// DefaultZones are the zones the world table starts with. "Local" is the
// zone of the browser, which only the browser knows.
func DefaultZones() []string {
	return []string{"Local", "UTC", "America/New_York", "America/Los_Angeles", "Europe/London", "Europe/Madrid", "Asia/Tokyo", "Australia/Sydney"}
}

// PresetZones are the quick choices next to the time zone field.
func PresetZones() []string {
	return []string{"Local", "UTC", "America/New_York", "America/Los_Angeles", "Europe/London", "Europe/Berlin", "Asia/Kolkata", "Asia/Tokyo", "Australia/Sydney"}
}
