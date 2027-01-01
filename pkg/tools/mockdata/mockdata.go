// Package mockdata generates realistic test data from a schema of fields:
// names, e-mail addresses, UUIDs, dates, numbers, places and sentences, as JSON,
// JSON Lines or CSV.
//
// It is the reference implementation of the JSON Mock Data Generator tool. The
// browser runs an equivalent JavaScript implementation, and a test gives both
// the same schemas and seeds and compares every byte of the output.
//
// The data is deterministic. A seed, any text, sets a small pseudo-random
// generator (SFC32, with every step on 32-bit integers), and every value is
// made from it with integer arithmetic only, so the same schema, row count and
// seed give the same bytes on every machine and in both implementations.
// A longer data set starts with the rows of a shorter one. The values are
// invented: names, places and companies come from fixed lists, and the e-mail
// addresses and URLs are on domains reserved for examples.
//
// The package is pure Go on top of the standard library.
package mockdata

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// Limits of a data set.
const (
	MaxRows      = 500
	MaxFields    = 100
	MaxPickItems = 500
	MaxDecimals  = 6
	// MaxRange is how many values an integer or a decimal field may choose
	// between.
	MaxRange = 1 << 32
	// MaxBound bounds the minimum and maximum of a numeric field.
	MaxBound = 1e12
)

// The types of field. The identifiers are shared with the web interface.
const (
	TypeUUID      = "uuid"
	TypeFullName  = "fullName"
	TypeFirstName = "firstName"
	TypeLastName  = "lastName"
	TypeEmail     = "email"
	TypeUsername  = "username"
	TypeDate      = "date"
	TypeDateTime  = "dateTime"
	TypeTimestamp = "timestamp"
	TypeInteger   = "integer"
	TypeFloat     = "float"
	TypeBoolean   = "boolean"
	TypePick      = "pick"
	TypeIPv4      = "ipv4"
	TypeURL       = "url"
	TypeCompany   = "company"
	TypeCity      = "city"
	TypeCountry   = "country"
	TypeSentence  = "sentence"
)

// TypeInfo describes a type of field.
type TypeInfo struct {
	ID    string
	Label string
}

// Types lists the types of field in the order the interface offers them.
func Types() []TypeInfo {
	return []TypeInfo{
		{TypeUUID, "UUID v7"},
		{TypeFullName, "Full name"},
		{TypeFirstName, "First name"},
		{TypeLastName, "Last name"},
		{TypeEmail, "Email"},
		{TypeUsername, "Username"},
		{TypeDate, "ISO date"},
		{TypeDateTime, "ISO date and time"},
		{TypeTimestamp, "Unix timestamp"},
		{TypeInteger, "Integer (min to max)"},
		{TypeFloat, "Decimal (min to max)"},
		{TypeBoolean, "Boolean"},
		{TypePick, "Pick from list"},
		{TypeIPv4, "IPv4 address"},
		{TypeURL, "URL"},
		{TypeCompany, "Company"},
		{TypeCity, "City"},
		{TypeCountry, "Country"},
		{TypeSentence, "Sentence"},
	}
}

// Field is one key of the records: its name, its type and what the type needs.
type Field struct {
	Name string
	Type string
	// Min and Max bound the integers and the decimals.
	Min, Max float64
	// Decimals is how many digits a decimal has after the point.
	Decimals int
	// Values are what a pick from a list chooses between.
	Values []string
}

// Output formats. The identifiers are shared with the web interface.
const (
	FormatJSON  = "json"
	FormatJSONL = "jsonl"
	FormatCSV   = "csv"
)

// Options are the settings of a data set.
type Options struct {
	// Count is the number of rows, from 1 to MaxRows.
	Count int
	// Seed is any text. The same seed gives the same data.
	Seed string
	// Format is FormatJSON, FormatJSONL or FormatCSV.
	Format string
	// Pretty indents FormatJSON with two spaces; otherwise it is compact.
	Pretty bool
}

// Error is a problem with the schema or the settings.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func problem(format string, args ...any) error {
	return &Error{fmt.Sprintf(format, args...)}
}

// q writes text in quotes for a message.
func q(s string) string { return jsontree.Quote(s) }

// number writes a number for a message.
func number(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

// validate checks the schema and the settings.
func validate(fields []Field, o Options) error {
	if len(fields) == 0 {
		return problem("The schema has no fields: add at least one")
	}
	if len(fields) > MaxFields {
		return problem("The schema has %d fields, and %d is the most there can be", len(fields), MaxFields)
	}
	if o.Count < 1 || o.Count > MaxRows {
		return problem("The number of rows must be a whole number from 1 to %d", MaxRows)
	}
	if o.Format != FormatJSON && o.Format != FormatJSONL && o.Format != FormatCSV {
		return problem("The format must be json, jsonl or csv")
	}
	names := map[string]int{}
	for i, f := range fields {
		if f.Name == "" {
			return problem("Field %d has no name", i+1)
		}
		if first, ok := names[f.Name]; ok {
			return problem("Field %d is called %s like field %d: names must be different", i+1, q(f.Name), first)
		}
		names[f.Name] = i + 1
		switch f.Type {
		case TypeInteger, TypeFloat:
			if math.IsNaN(f.Min) || math.IsNaN(f.Max) || math.Abs(f.Min) > MaxBound || math.Abs(f.Max) > MaxBound {
				return problem("Field %s needs a minimum and a maximum between -%s and %s", q(f.Name), number(MaxBound), number(MaxBound))
			}
			if f.Min > f.Max {
				return problem("Field %s has a minimum of %s, which is above its maximum of %s", q(f.Name), number(f.Min), number(f.Max))
			}
			if f.Type == TypeFloat && (f.Decimals < 0 || f.Decimals > MaxDecimals) {
				return problem("Field %s needs from 0 to %d decimals", q(f.Name), MaxDecimals)
			}
			lo, hi := bounds(f)
			if hi < lo {
				return problem("Field %s has no whole number between its minimum and its maximum", q(f.Name))
			}
			if hi-lo+1 > MaxRange {
				return problem("Field %s has a range of more than %d values: bring its minimum and maximum closer", q(f.Name), int64(MaxRange))
			}
		case TypePick:
			if len(f.Values) == 0 {
				return problem("Field %s has nothing to pick from: give at least one value", q(f.Name))
			}
			if len(f.Values) > MaxPickItems {
				return problem("Field %s has %d values to pick from, and %d is the most there can be", q(f.Name), len(f.Values), MaxPickItems)
			}
		case TypeUUID, TypeFullName, TypeFirstName, TypeLastName, TypeEmail, TypeUsername, TypeDate, TypeDateTime, TypeTimestamp, TypeBoolean,
			TypeIPv4, TypeURL, TypeCompany, TypeCity, TypeCountry, TypeSentence:
		default:
			return problem("Field %s has a type that is not known: %s", q(f.Name), q(f.Type))
		}
	}
	return nil
}

// bounds turns the minimum and maximum of a numeric field into whole numbers:
// the values of an integer field, and the values of a decimal field in units
// of its last digit.
func bounds(f Field) (lo, hi int64) {
	if f.Type == TypeInteger {
		return int64(math.Ceil(f.Min)), int64(math.Floor(f.Max))
	}
	scale := math.Pow(10, float64(f.Decimals))
	return int64(math.Floor(f.Min*scale + 0.5)), int64(math.Floor(f.Max*scale + 0.5))
}

// --- The random number generator -------------------------------------------------

// rng is SFC32 by Chris Doty-Humphrey, seeded from text.
type rng struct{ a, b, c, d uint32 }

func splitmix(s *uint32) uint32 {
	*s += 0x9e3779b9
	z := *s
	z = (z ^ z>>16) * 0x85ebca6b
	z = (z ^ z>>13) * 0xc2b2ae35
	return z ^ z>>16
}

func newRNG(seed string) *rng {
	// FNV-1a of the UTF-8 bytes of the seed.
	h := uint32(2166136261)
	for i := 0; i < len(seed); i++ {
		h = (h ^ uint32(seed[i])) * 16777619
	}
	r := &rng{splitmix(&h), splitmix(&h), splitmix(&h), splitmix(&h)}
	for range 12 {
		r.next()
	}
	return r
}

func (r *rng) next() uint32 {
	t := r.a + r.b + r.d
	r.d++
	r.a = r.b ^ r.b>>9
	r.b = r.c + r.c<<3
	r.c = r.c<<21 | r.c>>11
	r.c += t
	return t
}

// intn returns a number from 0 to n-1.
func (r *rng) intn(n int) int { return int(uint64(r.next()) % uint64(n)) }

func (r *rng) pick(list []string) string { return list[r.intn(len(list))] }

// --- Values ---------------------------------------------------------------------

// A cell is one value: its text, and how JSON writes it.
type cell struct {
	text string
	kind jsontree.Kind
}

func str(s string) cell { return cell{s, jsontree.String} }

// Reference time: 2025-01-01T00:00:00Z, in milliseconds, is where UUIDs start.
const uuidEpoch = 1735689600000

// The dates are between 2020-01-01 and 2025-12-31.
const (
	firstSecond = 1577836800
	secondSpan  = 189388800
	firstDay    = 18262
	daySpan     = 2191
)

// civil turns a count of days since 1970-01-01 into a date.
func civil(days int) (year, month, day int) {
	z := days + 719468
	era := z / 146097
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	year = yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	day = doy - (153*mp+2)/5 + 1
	month = mp + 3
	if mp >= 10 {
		month = mp - 9
	}
	if month <= 2 {
		year++
	}
	return year, month, day
}

// slug keeps the ASCII letters and digits of a name, in lower case.
func slug(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			b.WriteByte(c + 32)
		case c >= 'a' && c <= 'z' || c >= '0' && c <= '9':
			b.WriteByte(c)
		}
	}
	return b.String()
}

// generator makes the values of one field.
type generator struct {
	r *rng
	// uuidTime is the time of the last UUID, for each field.
	uuidTime map[int]int64
}

func hex(n uint64, width int) string {
	return fmt.Sprintf("%0*x", width, n)
}

func (g *generator) uuid(index int) string {
	r := g.r
	at, ok := g.uuidTime[index]
	if !ok {
		at = uuidEpoch
	}
	at += 1 + int64(r.intn(1000))
	g.uuidTime[index] = at
	randA := uint64(r.next() & 0xfff)
	randB := uint64(r.next()&0x3fff_ffff) | 0x8000_0000
	randC := uint64(r.next())
	return hex(uint64(at)>>16, 8) + "-" + hex(uint64(at)&0xffff, 4) + "-7" + hex(randA, 3) + "-" + hex(randB>>16, 4) + "-" + hex(randB&0xffff, 4) + hex(randC, 8)
}

func (g *generator) email() string {
	r := g.r
	first, last := slug(r.pick(firstNames)), slug(r.pick(lastNames))
	var local string
	switch r.intn(4) {
	case 0:
		local = first + "." + last
	case 1:
		local = first + "_" + last + strconv.Itoa(10+r.intn(90))
	case 2:
		local = first[:1] + last
	default:
		local = last + "." + first
	}
	return local + "@" + r.pick(emailDomains)
}

func (g *generator) username() string {
	r := g.r
	first, last := slug(r.pick(firstNames)), slug(r.pick(lastNames))
	switch r.intn(3) {
	case 0:
		return first + "_" + last
	case 1:
		return first + strconv.Itoa(1+r.intn(999))
	}
	return first[:1] + last + strconv.Itoa(10+r.intn(90))
}

func (g *generator) sentence() string {
	r := g.r
	n := 5 + r.intn(8)
	parts := make([]string, n)
	for i := range parts {
		parts[i] = r.pick(words)
	}
	parts[0] = strings.ToUpper(parts[0][:1]) + parts[0][1:]
	return strings.Join(parts, " ") + "."
}

func (g *generator) value(index int, f Field) cell {
	r := g.r
	switch f.Type {
	case TypeUUID:
		return str(g.uuid(index))
	case TypeFullName:
		return str(r.pick(firstNames) + " " + r.pick(lastNames))
	case TypeFirstName:
		return str(r.pick(firstNames))
	case TypeLastName:
		return str(r.pick(lastNames))
	case TypeEmail:
		return str(g.email())
	case TypeUsername:
		return str(g.username())
	case TypeDate:
		y, m, d := civil(firstDay + r.intn(daySpan))
		return str(fmt.Sprintf("%04d-%02d-%02d", y, m, d))
	case TypeDateTime:
		secs := firstSecond + r.intn(secondSpan)
		y, m, d := civil(secs / 86400)
		rest := secs % 86400
		return str(fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02dZ", y, m, d, rest/3600, rest%3600/60, rest%60))
	case TypeTimestamp:
		return cell{strconv.Itoa(firstSecond + r.intn(secondSpan)), jsontree.Number}
	case TypeInteger:
		lo, hi := bounds(f)
		return cell{strconv.FormatInt(lo+int64(r.intn(int(hi-lo+1))), 10), jsontree.Number}
	case TypeFloat:
		lo, hi := bounds(f)
		v := lo + int64(r.intn(int(hi-lo+1)))
		sign := ""
		if v < 0 {
			sign, v = "-", -v
		}
		text := strconv.FormatInt(v, 10)
		if f.Decimals > 0 {
			text = strings.Repeat("0", max(0, f.Decimals+1-len(text))) + text
			text = text[:len(text)-f.Decimals] + "." + text[len(text)-f.Decimals:]
		}
		return cell{sign + text, jsontree.Number}
	case TypeBoolean:
		return cell{strconv.FormatBool(r.next()>>31 == 1), jsontree.Bool}
	case TypePick:
		return str(r.pick(f.Values))
	case TypeIPv4:
		return str(fmt.Sprintf("%d.%d.%d.%d", 1+r.intn(223), r.intn(256), r.intn(256), 1+r.intn(254)))
	case TypeURL:
		return str("https://" + r.pick(urlWords) + ".example." + r.pick(tlds) + "/" + r.pick(urlWords) + "/" + strconv.Itoa(1+r.intn(9999)))
	case TypeCompany:
		return str(r.pick(companyWords) + " " + r.pick(companySuffixes))
	case TypeCity:
		return str(r.pick(cities))
	case TypeCountry:
		return str(r.pick(countries))
	}
	return str(g.sentence())
}

// quoteCSV writes a field, in double quotes when it needs them.
func quoteCSV(s string) string {
	if strings.ContainsAny(s, "\",\r\n") || s != "" && (s[0] == ' ' || s[len(s)-1] == ' ') {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// Generate makes the data set.
func Generate(fields []Field, o Options) (string, error) {
	if err := validate(fields, o); err != nil {
		return "", err
	}
	g := &generator{r: newRNG(o.Seed), uuidTime: map[int]int64{}}
	rows := make([][]cell, o.Count)
	for i := range rows {
		rows[i] = make([]cell, len(fields))
		for j, f := range fields {
			rows[i][j] = g.value(j, f)
		}
	}

	var b strings.Builder
	switch o.Format {
	case FormatCSV:
		names := make([]string, len(fields))
		for i, f := range fields {
			names[i] = quoteCSV(f.Name)
		}
		b.WriteString(strings.Join(names, ",") + "\n")
		for _, row := range rows {
			texts := make([]string, len(row))
			for i, c := range row {
				texts[i] = quoteCSV(c.text)
			}
			b.WriteString(strings.Join(texts, ",") + "\n")
		}
	default:
		object := func(row []cell) *jsontree.Value {
			v := jsontree.NewObject()
			for i, f := range fields {
				c := row[i]
				switch c.kind {
				case jsontree.String:
					v.Set(f.Name, jsontree.NewString(c.text))
				case jsontree.Bool:
					v.Set(f.Name, jsontree.NewBool(c.text == "true"))
				default:
					v.Set(f.Name, jsontree.NewNumber(c.text))
				}
			}
			return v
		}
		if o.Format == FormatJSONL {
			for _, row := range rows {
				b.WriteString(jsontree.Write(object(row), "") + "\n")
			}
			break
		}
		list := jsontree.NewArray()
		for _, row := range rows {
			list.Items = append(list.Items, object(row))
		}
		indent := ""
		if o.Pretty {
			indent = "  "
		}
		b.WriteString(jsontree.Write(list, indent) + "\n")
	}
	return b.String(), nil
}
