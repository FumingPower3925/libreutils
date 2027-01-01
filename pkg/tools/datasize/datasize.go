// Package datasize converts amounts of data between the decimal units of the
// SI (KB, MB, GB, ...), the binary units of the IEC (KiB, MiB, GiB, ...) and
// bits, and works out how long a transfer takes at a given speed.
//
// All arithmetic is exact, on fractions, so that 1 GB is exactly
// 0.931322574615478515625 GiB and never a rounding of it. The package is the
// Go reference of the browser script in internal/tools/byte-converter: the
// script is a hand-written twin, and the tests hold the two to the same
// answers and the same error messages.
package datasize

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// Group says which family a unit belongs to.
const (
	GroupSI  = "si"
	GroupIEC = "iec"
	GroupBit = "bit"
)

// Unit is a unit of data.
type Unit struct {
	Name  string
	Group string
	// Level is the power of 1000 (SI, bits) or of 1024 (IEC): 0 for B and b,
	// 1 for K, 2 for M, and so on.
	Level int
	// Bits is how many bits make one of the unit.
	Bits *big.Int
}

func pow(base int64, exp int) *big.Int {
	return new(big.Int).Exp(big.NewInt(base), big.NewInt(int64(exp)), nil)
}

// Units lists every unit, in the order the converter shows them.
var Units = buildUnits()

func buildUnits() []Unit {
	var units []Unit
	for level, name := range []string{"B", "KB", "MB", "GB", "TB", "PB"} {
		units = append(units, Unit{name, GroupSI, level, new(big.Int).Mul(big.NewInt(8), pow(1000, level))})
	}
	for level, name := range []string{"KiB", "MiB", "GiB", "TiB", "PiB"} {
		units = append(units, Unit{name, GroupIEC, level + 1, new(big.Int).Mul(big.NewInt(8), pow(1024, level+1))})
	}
	for level, name := range []string{"b", "Kb", "Mb", "Gb", "Tb"} {
		units = append(units, Unit{name, GroupBit, level, pow(1000, level)})
	}
	return units
}

// MaxInputLength bounds the text Parse reads.
const MaxInputLength = 120

const unitList = "B, KB, MB, GB, TB, PB, KiB, MiB, GiB, TiB, PiB, b, Kb, Mb, Gb or Tb"

// aliases are the spellings that mean one unit although they are not its name.
var aliases = map[string]string{"kB": "KB", "kb": "Kb", "byte": "B", "bytes": "B", "bit": "b", "bits": "b"}

// ParseUnit finds a unit by name. The case of the letters matters where it
// changes the meaning: MB is a megabyte and Mb a megabit.
func ParseUnit(name string) (Unit, error) {
	if alias, ok := aliases[name]; ok {
		name = alias
	}
	for _, u := range Units {
		if u.Name == name {
			return u, nil
		}
	}
	switch name {
	case "mb", "gb", "tb", "pb":
		upper := strings.ToUpper(name)
		return Unit{}, fmt.Errorf("%q is ambiguous: write %s for bytes or %s for bits", name, upper, upper[:1]+"b")
	}
	return Unit{}, fmt.Errorf("%q is not a unit: use %s", name, unitList)
}

// Size is an amount of data.
type Size struct {
	// Bits is the whole amount, in bits.
	Bits *big.Rat
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// scanNumber splits text into a leading non-negative decimal number and the
// rest, which is trimmed of white space. noun ("size" or "speed") names what a
// minus sign was put in front of.
func scanNumber(text, noun string) (*big.Rat, string, error) {
	text = strings.Trim(text, " \t\n\r")
	if text == "" {
		return nil, "", fmt.Errorf("enter a size")
	}
	if text[0] == '-' {
		return nil, "", fmt.Errorf("a %s cannot be negative", noun)
	}
	end, dots := 0, 0
	for end < len(text) && (isDigit(text[end]) || text[end] == '.') {
		if text[end] == '.' {
			dots++
		}
		end++
	}
	number := text[:end]
	if end == 0 || dots > 1 || !strings.ContainsFunc(number, func(r rune) bool { return r >= '0' && r <= '9' }) {
		return nil, "", fmt.Errorf("%q is not a number", text)
	}
	if end < len(text) && (text[end] == ',' || text[end] == '_') {
		return nil, "", fmt.Errorf("%q is not a number: write the decimal point as a dot and leave out thousands separators", text)
	}
	if len(number) > 100 {
		return nil, "", fmt.Errorf("the number has too many digits")
	}
	r, ok := new(big.Rat).SetString(number)
	if !ok {
		return nil, "", fmt.Errorf("%q is not a number", text)
	}
	return r, strings.Trim(text[end:], " \t\n\r"), nil
}

// Parse reads a size such as "1.5 GB", "500MiB" or "100 Mb". Text without a
// unit takes the unit named by fallback; an empty fallback makes the unit
// required.
func Parse(text, fallback string) (Size, error) {
	number, rest, err := scanNumber(text, "size")
	if err != nil {
		return Size{}, err
	}
	if rest == "" {
		if fallback == "" {
			return Size{}, fmt.Errorf("add a unit, such as MB, GiB or Mb")
		}
		rest = fallback
	}
	unit, err := ParseUnit(rest)
	if err != nil {
		return Size{}, err
	}
	return Size{new(big.Rat).Mul(number, new(big.Rat).SetInt(unit.Bits))}, nil
}

// In is the size expressed in a unit, exactly.
func (s Size) In(u Unit) *big.Rat {
	return new(big.Rat).Quo(s.Bits, new(big.Rat).SetInt(u.Bits))
}

// floatString writes r with exactly prec digits after the point, rounding
// halves up (r is never negative here).
func floatString(r *big.Rat, prec int) string {
	return r.FloatString(prec)
}

// FormatRat writes a non-negative fraction in decimal with six significant
// digits after the first non-zero one, without trailing zeros.
func FormatRat(r *big.Rat) string {
	if r.Sign() == 0 {
		return "0"
	}
	prec := 6
	if new(big.Int).Quo(r.Num(), r.Denom()).Sign() == 0 {
		first := 0
		scaled := new(big.Int).Set(r.Num())
		for scaled.Cmp(r.Denom()) < 0 {
			scaled.Mul(scaled, big.NewInt(10))
			first++
		}
		prec = first + 5
	}
	s := floatString(r, prec)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimSuffix(s, ".")
	}
	return s
}

// Row is the size in one unit.
type Row struct {
	Unit  string
	Group string
	Value string
}

// Convert writes the size in every unit.
func (s Size) Convert() []Row {
	rows := make([]Row, len(Units))
	for i, u := range Units {
		rows[i] = Row{u.Name, u.Group, FormatRat(s.In(u))}
	}
	return rows
}

// Bytes is how many bytes make one of the unit, as text.
func (u Unit) Bytes() string {
	return FormatRat(new(big.Rat).SetFrac(u.Bits, big.NewInt(8)))
}

// Gap is how much larger, in percent with two decimals, a binary unit of the
// given level (1 for KiB, 2 for MiB, ...) is than the decimal unit of the
// same level: 2.40 for KiB against KB, 7.37 for GiB against GB.
func Gap(level int) string {
	r := new(big.Rat).SetFrac(pow(1024, level), pow(1000, level))
	r.Sub(r, big.NewRat(1, 1))
	r.Mul(r, big.NewRat(100, 1))
	return floatString(r, 2)
}

// ParseRate reads a speed such as "100 Mbps", "1 Gbps" or "12.5 MB/s" and
// returns it in bits per second. The unit is any unit of data followed by
// "ps" or "/s"; a unit in lower case only (mbps, kbps) means bits.
func ParseRate(text string) (*big.Rat, error) {
	number, rest, err := scanNumber(text, "speed")
	if err != nil {
		return nil, err
	}
	name, ok := strings.CutSuffix(rest, "ps")
	if !ok {
		name, ok = strings.CutSuffix(rest, "/s")
	}
	if !ok || name == "" {
		return nil, fmt.Errorf("add a speed unit, such as Mbps, Gbps or MB/s")
	}
	if name == strings.ToLower(name) && len(name) == 2 && name[1] == 'b' && strings.ContainsRune("kmgt", rune(name[0])) {
		name = strings.ToUpper(name[:1]) + "b"
	}
	unit, err := ParseUnit(name)
	if err != nil {
		return nil, err
	}
	rate := new(big.Rat).Mul(number, new(big.Rat).SetInt(unit.Bits))
	if rate.Sign() == 0 {
		return nil, fmt.Errorf("the speed must be greater than zero")
	}
	return rate, nil
}

// ParseEfficiency reads the share of the speed that carries data, in percent:
// a number above 0 and up to 100. Empty text means 100.
func ParseEfficiency(text string) (*big.Rat, error) {
	text = strings.Trim(text, " \t\n\r")
	text = strings.TrimSuffix(text, "%")
	if text == "" {
		return big.NewRat(100, 1), nil
	}
	number, rest, err := scanNumber(text, "size")
	if err != nil || rest != "" {
		return nil, fmt.Errorf("the efficiency must be a number above 0 and up to 100 percent")
	}
	if number.Sign() == 0 || number.Cmp(big.NewRat(100, 1)) > 0 {
		return nil, fmt.Errorf("the efficiency must be a number above 0 and up to 100 percent")
	}
	return number, nil
}

// TransferSeconds is how long it takes to move the size at the speed (bits
// per second) when only efficiency percent of the speed carries data.
func TransferSeconds(s Size, bitsPerSecond, efficiency *big.Rat) *big.Rat {
	effective := new(big.Rat).Mul(bitsPerSecond, efficiency)
	effective.Quo(effective, big.NewRat(100, 1))
	return new(big.Rat).Quo(s.Bits, effective)
}

// Duration writes a number of seconds in days, hours, minutes and seconds,
// to the millisecond: "1 d 2 h 3 min 4.5 s", "250 ms".
func Duration(seconds *big.Rat) string {
	if seconds.Sign() == 0 {
		return "0 s"
	}
	ms := new(big.Rat).Mul(seconds, big.NewRat(1000, 1))
	ms.Add(ms, big.NewRat(1, 2))
	total := new(big.Int).Quo(ms.Num(), ms.Denom())
	if total.Sign() == 0 {
		return "less than 1 ms"
	}
	if total.Cmp(big.NewInt(1000)) < 0 {
		return total.String() + " ms"
	}
	units := []struct {
		name string
		size int64
	}{{"d", 86400000}, {"h", 3600000}, {"min", 60000}}
	var parts []string
	for _, u := range units {
		q, r := new(big.Int).QuoRem(total, big.NewInt(u.size), new(big.Int))
		if q.Sign() > 0 {
			parts = append(parts, q.String()+" "+u.name)
		}
		total = r
	}
	if total.Sign() > 0 {
		whole, frac := new(big.Int).QuoRem(total, big.NewInt(1000), new(big.Int))
		text := whole.String()
		if frac.Sign() > 0 {
			text += "." + strings.TrimRight(fmt.Sprintf("%03d", frac.Int64()), "0")
		}
		parts = append(parts, text+" s")
	}
	return strings.Join(parts, " ")
}

// Names lists the unit names in display order.
func Names() []string {
	names := make([]string, len(Units))
	for i, u := range Units {
		names[i] = u.Name
	}
	return slices.Clone(names)
}
