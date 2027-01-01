// Package numbase converts whole numbers between bases 2 to 36 without a
// limit on their size, and lays a number out as the bits of a fixed-width
// register: two's complement, bytes in both byte orders, shifts and rotates.
//
// It is the Go reference of the browser script in internal/tools/base-converter:
// the script is a hand-written twin, and the tests hold the two to the same
// answers and the same error messages.
package numbase

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// MaxDigits is the most digits Parse reads. It keeps the work of a pasted
// text bounded; 4096 digits hold a number of more than 13,000 bits in binary
// and far more in hexadecimal.
const MaxDigits = 4096

// Widths lists the register sizes of the bit visualizer, in bits.
var Widths = []int{8, 16, 32, 64}

// CheckBase reports whether base is one this package can convert.
func CheckBase(base int) error {
	if base < 2 || base > 36 {
		return fmt.Errorf("base %d is out of range: choose a base from 2 to 36", base)
	}
	return nil
}

// Allowed describes the digits of a base, as in "0-9, A-F".
func Allowed(base int) string {
	switch {
	case base <= 2:
		return "0 and 1"
	case base <= 10:
		return fmt.Sprintf("0-%d", base-1)
	case base == 11:
		return "0-9 and A"
	default:
		return fmt.Sprintf("0-9, A-%c", 'A'+base-11)
	}
}

// digitValue is the value of a digit character, or -1 if it is not one.
func digitValue(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 'a' && r <= 'z':
		return int(r-'a') + 10
	case r >= 'A' && r <= 'Z':
		return int(r-'A') + 10
	}
	return -1
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

// Parse reads a whole number written in base. It accepts a leading sign, the
// prefix that belongs to the base (0x for 16, 0o for 8, 0b for 2), and spaces
// or underscores between digits. Letters may be in either case. The error
// names the first character that is not a digit of the base and its position.
func Parse(text string, base int) (*big.Int, error) {
	if err := CheckBase(base); err != nil {
		return nil, err
	}
	runes := []rune(strings.TrimFunc(text, isSpace))
	if len(runes) == 0 {
		return nil, fmt.Errorf("enter a number")
	}
	at := 0
	negative := false
	if runes[0] == '-' || runes[0] == '+' {
		negative = runes[0] == '-'
		at = 1
	}
	if len(runes)-at >= 2 && runes[at] == '0' {
		prefix := map[int]rune{16: 'x', 8: 'o', 2: 'b'}[base]
		if prefix != 0 && (runes[at+1] == prefix || runes[at+1] == prefix-32) {
			at += 2
		}
	}
	digits := make([]byte, 0, len(runes))
	for i := at; i < len(runes); i++ {
		r := runes[i]
		if r == '_' || isSpace(r) {
			continue
		}
		if v := digitValue(r); v < 0 || v >= base {
			return nil, fmt.Errorf("%q is not a valid digit in base %d (allowed: %s), at position %d", string(r), base, Allowed(base), i+1)
		}
		digits = append(digits, byte(r))
		if len(digits) > MaxDigits {
			return nil, fmt.Errorf("too many digits: the limit is %d", MaxDigits)
		}
	}
	if len(digits) == 0 {
		return nil, fmt.Errorf("there are no digits to convert")
	}
	n, ok := new(big.Int).SetString(string(digits), base)
	if !ok {
		return nil, fmt.Errorf("the digits cannot be read in base %d", base)
	}
	if negative {
		n.Neg(n)
	}
	return n, nil
}

// Format writes n in base with upper-case letters and a minus sign for
// negative numbers.
func Format(n *big.Int, base int) string {
	return strings.ToUpper(n.Text(base))
}

// Group splits the digits of s into groups of size, counted from the right,
// and keeps a leading minus sign in front.
func Group(s string, size int) string {
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	if size < 1 || len(s) <= size {
		return sign + s
	}
	var parts []string
	for len(s) > size {
		parts = append(parts, s[len(s)-size:])
		s = s[:len(s)-size]
	}
	parts = append(parts, s)
	slices.Reverse(parts)
	return sign + strings.Join(parts, " ")
}

// Layout is a number laid out as the bits of a register.
type Layout struct {
	Width int
	// Bits are the Width bits of the register, most significant first.
	Bits string
	// Unsigned and Signed read the same bits as a decimal number.
	Unsigned string
	Signed   string
	// Overflow is set when the number does not fit: it is then cut to its
	// low Width bits.
	Overflow bool
	// BigEndian and LittleEndian list the bytes as they would sit in memory.
	BigEndian    []string
	LittleEndian []string
}

// CheckWidth reports whether width is one of Widths.
func CheckWidth(width int) error {
	if !slices.Contains(Widths, width) {
		return fmt.Errorf("width %d is not supported: choose 8, 16, 32 or 64", width)
	}
	return nil
}

func modulus(width int) *big.Int { return new(big.Int).Lsh(big.NewInt(1), uint(width)) }

// pattern is n as an unsigned number of width bits, in two's complement.
func pattern(n *big.Int, width int) *big.Int {
	return new(big.Int).Mod(n, modulus(width))
}

// Describe lays n out in a register of width bits.
func Describe(n *big.Int, width int) (Layout, error) {
	if err := CheckWidth(width); err != nil {
		return Layout{}, err
	}
	p := pattern(n, width)
	half := new(big.Int).Rsh(modulus(width), 1)
	signed := new(big.Int).Set(p)
	if p.Cmp(half) >= 0 {
		signed.Sub(p, modulus(width))
	}
	low := new(big.Int).Neg(half)
	high := new(big.Int).Sub(modulus(width), big.NewInt(1))
	l := Layout{
		Width:    width,
		Bits:     fmt.Sprintf("%0*s", width, p.Text(2)),
		Unsigned: p.String(),
		Signed:   signed.String(),
		Overflow: n.Cmp(low) < 0 || n.Cmp(high) > 0,
	}
	hex := fmt.Sprintf("%0*s", width/4, strings.ToUpper(p.Text(16)))
	for i := 0; i < len(hex); i += 2 {
		l.BigEndian = append(l.BigEndian, hex[i:i+2])
	}
	l.LittleEndian = slices.Clone(l.BigEndian)
	slices.Reverse(l.LittleEndian)
	return l, nil
}

// Operations lists the names Apply understands.
var Operations = []string{"shl", "shr", "sar", "rol", "ror", "not"}

// Apply shifts, rotates or inverts the register holding n. shl and shr shift
// left and right filling with zeros, sar shifts right keeping the sign bit,
// rol and ror rotate, and not inverts every bit (amount is ignored). The
// result is the new content of the register as an unsigned number.
func Apply(n *big.Int, width int, op string, amount int) (*big.Int, error) {
	if err := CheckWidth(width); err != nil {
		return nil, err
	}
	if !slices.Contains(Operations, op) {
		return nil, fmt.Errorf("unknown operation %q", op)
	}
	if amount < 0 || amount > width {
		return nil, fmt.Errorf("shift amount %d is out of range: use 0 to %d for a %d-bit value", amount, width, width)
	}
	p := pattern(n, width)
	mask := new(big.Int).Sub(modulus(width), big.NewInt(1))
	s := uint(amount)
	switch op {
	case "shl":
		return p.Lsh(p, s).And(p, mask), nil
	case "shr":
		return p.Rsh(p, s), nil
	case "sar":
		l, err := Describe(n, width)
		if err != nil {
			return nil, err
		}
		signed, _ := new(big.Int).SetString(l.Signed, 10)
		return pattern(signed.Rsh(signed, s), width), nil
	case "rol", "ror":
		k := uint(amount % width)
		if op == "ror" {
			k = (uint(width) - k) % uint(width)
		}
		left := new(big.Int).Lsh(p, k)
		right := new(big.Int).Rsh(p, uint(width)-k)
		return left.Or(left, right).And(left, mask), nil
	default: // not
		return p.Xor(p, mask), nil
	}
}
