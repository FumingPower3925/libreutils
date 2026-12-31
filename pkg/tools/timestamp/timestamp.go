// Package timestamp converts between Unix timestamps and calendar dates.
//
// It is the reference implementation of the Unix Timestamp and Time Zone
// Converter tool. The browser runs an equivalent JavaScript implementation,
// which reads time zones from the browser's own Intl data instead of a bundled
// copy; a test feeds both the same generated timestamps, date strings, zones
// and wall-clock times and requires the same answers.
//
// An instant is a count of seconds since 1970-01-01T00:00:00Z plus a number of
// nanoseconds, limited to the years 1 to 9999 so that every instant has an
// RFC 3339 spelling. Numbers are read exactly, in decimal: a fraction of a
// second, millisecond or microsecond is kept to the nanosecond and the rest is
// dropped towards the past.
//
// The package is pure Go on top of the standard library: no syscall/js and no
// external modules.
package timestamp

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The instants that can be represented: 0001-01-01T00:00:00Z and
// 9999-12-31T23:59:59Z.
const (
	MinSeconds int64 = -62135596800
	MaxSeconds int64 = 253402300799
)

// Messages shown for input that cannot be read. They are shared with the
// browser script, which must give the same words for the same input.
const (
	MsgEmpty      = "Enter a Unix timestamp or a date."
	MsgUnreadable = "This is not a Unix timestamp or a date I can read. Try 1767225600, 2026-01-01T00:00:00Z or Thu, 01 Jan 2026 00:00:00 +0000."
	MsgTooLong    = "This number has too many digits."
	MsgRange      = "This moment is outside the years 1 to 9999."
	MsgNoSuchDate = "This date or time does not exist."
)

// Error is what Parse and the calendar functions return for input they
// cannot use. Its message is one of the Msg constants, written for people.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func refuse(message string) error { return &Error{message} }

// Unit is the scale of a timestamp.
type Unit string

// The units. Auto is only a request: Parse reports the unit it settled on.
const (
	Auto         Unit = "auto"
	Seconds      Unit = "s"
	Milliseconds Unit = "ms"
	Microseconds Unit = "us"
	Nanoseconds  Unit = "ns"
)

// UnitInfo describes a unit for the interface. The identifiers and labels
// are shared with the web page.
type UnitInfo struct {
	ID    Unit   `json:"id"`
	Label string `json:"label"`
	// Nanos is how many nanoseconds one count of the unit lasts; zero for Auto.
	Nanos int64 `json:"nanos"`
}

// Units lists the units in the order the interface offers them.
func Units() []UnitInfo {
	return []UnitInfo{
		{Auto, "Auto-detect", 0},
		{Seconds, "Seconds", 1_000_000_000},
		{Milliseconds, "Milliseconds", 1_000_000},
		{Microseconds, "Microseconds", 1_000},
		{Nanoseconds, "Nanoseconds", 1},
	}
}

func (u Unit) nanos() (int64, bool) {
	for _, info := range Units() {
		if info.ID == u && info.Nanos > 0 {
			return info.Nanos, true
		}
	}
	return 0, false
}

// DetectUnit guesses the unit of a timestamp from the number of digits in
// its whole part: up to 11 digits (before the year 5138) are seconds, 12 to
// 14 milliseconds, 15 to 17 microseconds and more nanoseconds. A date before
// 1973 counted in milliseconds is therefore read as seconds; the unit can be
// chosen by hand.
func DetectUnit(digits string) Unit {
	digits = strings.TrimLeft(digits, "0")
	switch n := len(digits); {
	case n <= 11:
		return Seconds
	case n <= 14:
		return Milliseconds
	case n <= 17:
		return Microseconds
	}
	return Nanoseconds
}

// Instant is a moment in time. Nsec is from 0 to 999,999,999 and counts
// forwards from Sec, also for moments before 1970.
type Instant struct {
	Sec  int64 `json:"sec"`
	Nsec int   `json:"nsec"`
}

// Valid reports whether the instant is in the years 1 to 9999.
func (i Instant) Valid() bool {
	return i.Nsec >= 0 && i.Nsec < 1_000_000_000 && i.Sec >= MinSeconds && i.Sec <= MaxSeconds
}

// Time is the instant as a time.Time.
func (i Instant) Time() time.Time { return time.Unix(i.Sec, int64(i.Nsec)).UTC() }

// Add moves the instant by a whole number of seconds.
func (i Instant) Add(seconds int64) (Instant, error) {
	next := Instant{i.Sec + seconds, i.Nsec}
	if !next.Valid() {
		return Instant{}, refuse(MsgRange)
	}
	return next, nil
}

// InstantOf is the instant of a time.Time, rounded down to the nanosecond.
func InstantOf(t time.Time) Instant { return Instant{t.Unix(), t.Nanosecond()} }

// Kind says what the input was.
type Kind string

// The kinds of input.
const (
	KindEpoch   Kind = "epoch"
	KindISO     Kind = "iso"
	KindRFC2822 Kind = "rfc2822"
)

// Parsed is what Parse made of its input.
type Parsed struct {
	Instant Instant `json:"instant"`
	Kind    Kind    `json:"kind"`
	// Unit is the unit an epoch number was read in; empty for dates.
	Unit Unit `json:"unit"`
	// HasOffset reports whether a date named its own UTC offset, in seconds.
	HasOffset     bool `json:"hasOffset"`
	OffsetSeconds int  `json:"offsetSeconds"`
}

// Options tell Parse how to read what is ambiguous.
type Options struct {
	// Unit is how to read a bare number; the zero value means Auto.
	Unit Unit
	// Zone is where a date without an offset is read; the zero value is UTC.
	Zone Zone
}

// maxDigits bounds a number so that a hostile input cannot make the exact
// arithmetic slow.
const maxDigits = 40

var (
	numberRE  = regexp.MustCompile(`^([+-]?)([0-9]+)(?:\.([0-9]+))?$`)
	isoRE     = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:[Tt ]([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:[.,]([0-9]{1,9}))?)?[ ]?(Z|z|UTC|utc|GMT|gmt|[+-][0-9]{2}(?::?[0-9]{2})?)?)?$`)
	compactRE = regexp.MustCompile(`^([0-9]{4})([0-9]{2})([0-9]{2})[Tt]([0-9]{2})([0-9]{2})(?:([0-9]{2})(?:[.,]([0-9]{1,9}))?)?(Z|z|[+-][0-9]{2}(?::?[0-9]{2})?)?$`)
	rfcRE     = regexp.MustCompile(`^(?:([A-Za-z]{3,9}),[ \t]*)?([0-9]{1,2})[ \t]+([A-Za-z]{3,9})[ \t]+([0-9]{2,4})[ \t]+([0-9]{1,2}):([0-9]{2})(?::([0-9]{2}))?[ \t]+(Z|z|[A-Za-z]{2,4}|[+-][0-9]{4})(?:[ \t]*\([^()]*\))?$`)
)

var (
	months   = []string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"}
	weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}
)

// rfcZones are the obsolete zone names RFC 2822 still lets a date use, with
// their offsets in seconds.
var rfcZones = map[string]int{
	"ut": 0, "utc": 0, "gmt": 0, "z": 0,
	"est": -5 * 3600, "edt": -4 * 3600, "cst": -6 * 3600, "cdt": -5 * 3600,
	"mst": -7 * 3600, "mdt": -6 * 3600, "pst": -8 * 3600, "pdt": -7 * 3600,
}

// nameIndex finds a month or a day of the week by its full name or by its
// first three letters, in any case; -1 if there is none.
func nameIndex(names []string, word string) int {
	word = strings.ToLower(word)
	for i, name := range names {
		if word == name || (len(word) == 3 && word == name[:3]) {
			return i
		}
	}
	return -1
}

// Parse reads a Unix timestamp, an ISO 8601 or RFC 3339 date, an SQL date
// or an RFC 2822 date.
func Parse(input string, opt Options) (Parsed, error) {
	text := strings.Trim(input, " \t\r\n")
	if text == "" {
		return Parsed{}, refuse(MsgEmpty)
	}
	if m := numberRE.FindStringSubmatch(text); m != nil {
		return parseNumber(m[1] == "-", m[2], m[3], opt.Unit)
	}
	if m := isoRE.FindStringSubmatch(text); m != nil {
		return parseISO(m, opt.Zone)
	}
	if m := compactRE.FindStringSubmatch(text); m != nil {
		return parseISO(m, opt.Zone)
	}
	if m := rfcRE.FindStringSubmatch(text); m != nil {
		return parseRFC2822(m)
	}
	return Parsed{}, refuse(MsgUnreadable)
}

func parseNumber(negative bool, whole, fraction string, unit Unit) (Parsed, error) {
	if len(whole)+len(fraction) > maxDigits {
		return Parsed{}, refuse(MsgTooLong)
	}
	if unit == "" || unit == Auto {
		unit = DetectUnit(whole)
	}
	perUnit, ok := unit.nanos()
	if !ok {
		return Parsed{}, refuse(MsgUnreadable)
	}
	digits, _ := new(big.Int).SetString(whole+fraction, 10)
	digits.Mul(digits, big.NewInt(perUnit))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(fraction))), nil)
	nanos, rest := new(big.Int).QuoRem(digits, scale, new(big.Int))
	if negative {
		nanos.Neg(nanos)
		if rest.Sign() != 0 {
			nanos.Sub(nanos, big.NewInt(1))
		}
	}
	sec, nsec := new(big.Int).DivMod(nanos, big.NewInt(1_000_000_000), new(big.Int))
	if !sec.IsInt64() || sec.Int64() < MinSeconds || sec.Int64() > MaxSeconds {
		return Parsed{}, refuse(MsgRange)
	}
	return Parsed{Instant: Instant{sec.Int64(), int(nsec.Int64())}, Kind: KindEpoch, Unit: unit}, nil
}

// offsetOf reads the offset of an ISO date, in seconds.
func offsetOf(text string) (seconds int, ok bool, err error) {
	switch strings.ToLower(text) {
	case "":
		return 0, false, nil
	case "z", "utc", "gmt":
		return 0, true, nil
	}
	digits := strings.ReplaceAll(text[1:], ":", "")
	hours, _ := strconv.Atoi(digits[:2])
	minutes := 0
	if len(digits) > 2 {
		minutes, _ = strconv.Atoi(digits[2:])
	}
	if hours > 23 || minutes > 59 {
		return 0, false, refuse(MsgNoSuchDate)
	}
	seconds = hours*3600 + minutes*60
	if text[0] == '-' {
		seconds = -seconds
	}
	return seconds, true, nil
}

// fractionNanos turns the digits after a decimal point into nanoseconds.
func fractionNanos(digits string) int {
	n, _ := strconv.Atoi((digits + "000000000")[:9])
	return n
}

func parseISO(m []string, zone Zone) (Parsed, error) {
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	year, month, day := atoi(m[1]), atoi(m[2]), atoi(m[3])
	hour, minute, second, nsec := atoi(m[4]), atoi(m[5]), atoi(m[6]), fractionNanos(m[7])
	if year < 1 || !validWall(year, month, day, hour, minute, second) {
		return Parsed{}, refuse(MsgNoSuchDate)
	}
	offset, has, err := offsetOf(m[8])
	if err != nil {
		return Parsed{}, err
	}
	var at Instant
	if has {
		at = Instant{wallSeconds(year, month, day, hour, minute, second) - int64(offset), nsec}
		if !at.Valid() {
			return Parsed{}, refuse(MsgRange)
		}
	} else if at, err = zone.FromLocal(Wall{year, month, day, hour, minute, second, nsec}); err != nil {
		return Parsed{}, err
	}
	return Parsed{Instant: at, Kind: KindISO, HasOffset: has, OffsetSeconds: offset}, nil
}

func parseRFC2822(m []string) (Parsed, error) {
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	if m[1] != "" && nameIndex(weekdays, m[1]) < 0 {
		return Parsed{}, refuse(MsgUnreadable)
	}
	month := nameIndex(months, m[3]) + 1
	if month == 0 {
		return Parsed{}, refuse(MsgUnreadable)
	}
	year := atoi(m[4])
	switch len(m[4]) {
	case 2:
		year += 1900
		if year < 1950 {
			year += 100
		}
	case 3:
		year += 1900
	}
	hour, minute, second := atoi(m[5]), atoi(m[6]), atoi(m[7])
	if year < 1 || !validWall(year, month, atoi(m[2]), hour, minute, second) {
		return Parsed{}, refuse(MsgNoSuchDate)
	}
	var offset int
	if zone := m[8]; zone[0] == '+' || zone[0] == '-' {
		var err error
		if offset, _, err = offsetOf(zone); err != nil {
			return Parsed{}, err
		}
	} else if known, ok := rfcZones[strings.ToLower(zone)]; ok {
		offset = known
	} else {
		return Parsed{}, refuse(MsgUnreadable)
	}
	at := Instant{wallSeconds(year, month, atoi(m[2]), hour, minute, second) - int64(offset), 0}
	if !at.Valid() {
		return Parsed{}, refuse(MsgRange)
	}
	return Parsed{Instant: at, Kind: KindRFC2822, HasOffset: true, OffsetSeconds: offset}, nil
}
