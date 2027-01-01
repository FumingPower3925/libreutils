package numbase

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func mustParse(t *testing.T, text string, base int) *big.Int {
	t.Helper()
	n, err := Parse(text, base)
	if err != nil {
		t.Fatalf("Parse(%q, %d): %v", text, base, err)
	}
	return n
}

func TestParseAndFormat(t *testing.T) {
	for _, tc := range []struct {
		text string
		base int
		want string // decimal
	}{
		{"0", 10, "0"},
		{"255", 10, "255"},
		{"11111111", 2, "255"},
		{"0b1010", 2, "10"},
		{"0B1010", 2, "10"},
		{"0o777", 8, "511"},
		{"777", 8, "511"},
		{"0xFF", 16, "255"},
		{"0Xff", 16, "255"},
		{"ff", 16, "255"},
		{"0b1", 16, "177"}, // b is a digit in base 16
		{"-0xff", 16, "-255"},
		{"+42", 10, "42"},
		{"  1 000 000  ", 10, "1000000"},
		{"1_000", 10, "1000"},
		{"zz", 36, "1295"},
		{"Z", 36, "35"},
		{"FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF", 16, "340282366920938463463374607431768211455"},
		{"340282366920938463463374607431768211455", 10, "340282366920938463463374607431768211455"},
		{"-9223372036854775808", 10, "-9223372036854775808"},
	} {
		if got := mustParse(t, tc.text, tc.base).String(); got != tc.want {
			t.Errorf("Parse(%q, %d) = %s, want %s", tc.text, tc.base, got, tc.want)
		}
	}
	n := mustParse(t, "340282366920938463463374607431768211455", 10)
	for base, want := range map[int]string{
		2:  strings.Repeat("1", 128),
		8:  "3777777777777777777777777777777777777777777",
		16: strings.Repeat("F", 32),
		36: "F5LXX1ZZ5PNORYNQGLHZMSP33",
	} {
		if got := Format(n, base); got != want {
			t.Errorf("Format(2^128-1, %d) = %s, want %s", base, got, want)
		}
	}
	if got := Format(big.NewInt(-255), 16); got != "-FF" {
		t.Errorf("Format(-255, 16) = %s", got)
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct {
		text string
		base int
		want string
	}{
		{"", 10, "enter a number"},
		{"   ", 16, "enter a number"},
		{"102", 2, `"2" is not a valid digit in base 2 (allowed: 0 and 1), at position 3`},
		{"12G4", 16, `"G" is not a valid digit in base 16 (allowed: 0-9, A-F), at position 3`},
		{"9", 8, `"9" is not a valid digit in base 8 (allowed: 0-7), at position 1`},
		{"1.5", 10, `"." is not a valid digit in base 10 (allowed: 0-9), at position 2`},
		{"0x", 16, "there are no digits to convert"},
		{"-", 10, "there are no digits to convert"},
		{"0xFF", 10, `"x" is not a valid digit in base 10 (allowed: 0-9), at position 2`},
		{"é", 16, `"é" is not a valid digit in base 16 (allowed: 0-9, A-F), at position 1`},
		{"12", 1, "base 1 is out of range: choose a base from 2 to 36"},
		{"12", 37, "base 37 is out of range: choose a base from 2 to 36"},
		{"1", 11, ""},
		{"A", 11, ""},
		{"C", 11, `"C" is not a valid digit in base 11 (allowed: 0-9 and A), at position 1`},
		{strings.Repeat("1", MaxDigits+1), 10, "too many digits: the limit is 4096"},
	} {
		_, err := Parse(tc.text, tc.base)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("Parse(%q, %d): unexpected %v", tc.text, tc.base, err)
		case tc.want != "" && (err == nil || err.Error() != tc.want):
			t.Errorf("Parse(%q, %d) error = %v, want %q", tc.text, tc.base, err, tc.want)
		}
	}
	if _, err := Parse(strings.Repeat("1", MaxDigits), 10); err != nil {
		t.Errorf("the limit itself is refused: %v", err)
	}
}

func TestGroup(t *testing.T) {
	for _, tc := range []struct {
		in   string
		size int
		want string
	}{
		{"11111111", 4, "1111 1111"},
		{"1111111", 4, "111 1111"},
		{"-1234567", 3, "-1 234 567"},
		{"12", 4, "12"},
		{"1234", 0, "1234"},
		{"", 4, ""},
	} {
		if got := Group(tc.in, tc.size); got != tc.want {
			t.Errorf("Group(%q, %d) = %q, want %q", tc.in, tc.size, got, tc.want)
		}
	}
}

func TestDescribe(t *testing.T) {
	l, err := Describe(big.NewInt(-1), 8)
	if err != nil {
		t.Fatal(err)
	}
	if l.Bits != "11111111" || l.Unsigned != "255" || l.Signed != "-1" || l.Overflow {
		t.Errorf("-1 in 8 bits is %+v", l)
	}
	l, _ = Describe(big.NewInt(0xDEADBEEF), 32)
	if l.Bits != "11011110101011011011111011101111" || l.Unsigned != "3735928559" || l.Signed != "-559038737" || l.Overflow {
		t.Errorf("0xDEADBEEF in 32 bits is %+v", l)
	}
	if !slices.Equal(l.BigEndian, []string{"DE", "AD", "BE", "EF"}) || !slices.Equal(l.LittleEndian, []string{"EF", "BE", "AD", "DE"}) {
		t.Errorf("byte orders are %v and %v", l.BigEndian, l.LittleEndian)
	}
	l, _ = Describe(big.NewInt(256), 8)
	if !l.Overflow || l.Bits != "00000000" || l.Unsigned != "0" {
		t.Errorf("256 in 8 bits is %+v", l)
	}
	l, _ = Describe(big.NewInt(-129), 8)
	if !l.Overflow {
		t.Errorf("-129 fits in 8 bits: %+v", l)
	}
	l, _ = Describe(big.NewInt(-128), 8)
	if l.Overflow || l.Signed != "-128" || l.Unsigned != "128" {
		t.Errorf("-128 in 8 bits is %+v", l)
	}
	l, _ = Describe(big.NewInt(255), 8)
	if l.Overflow {
		t.Errorf("255 does not fit in 8 bits: %+v", l)
	}
	if _, err := Describe(big.NewInt(1), 12); err == nil || err.Error() != "width 12 is not supported: choose 8, 16, 32 or 64" {
		t.Errorf("width 12: %v", err)
	}
	for _, width := range Widths {
		l, err := Describe(big.NewInt(1), width)
		if err != nil || len(l.Bits) != width || len(l.BigEndian) != width/8 {
			t.Errorf("width %d: %+v %v", width, l, err)
		}
	}
}

func TestApply(t *testing.T) {
	for _, tc := range []struct {
		n      int64
		width  int
		op     string
		amount int
		want   int64
	}{
		{1, 8, "shl", 3, 8},
		{0x81, 8, "shl", 1, 0x02},
		{0xFF, 8, "shl", 8, 0},
		{0x80, 8, "shr", 7, 1},
		{-128, 8, "shr", 1, 0x40},
		{-128, 8, "sar", 1, 0xC0},
		{-128, 8, "sar", 8, 0xFF},
		{64, 8, "sar", 1, 32},
		{0x81, 8, "rol", 1, 0x03},
		{0x81, 8, "ror", 1, 0xC0},
		{0x12, 8, "rol", 0, 0x12},
		{0x12, 8, "rol", 8, 0x12},
		{0x0F, 8, "not", 0, 0xF0},
		{0, 16, "not", 5, 0xFFFF},
		{-1, 16, "not", 0, 0},
	} {
		got, err := Apply(big.NewInt(tc.n), tc.width, tc.op, tc.amount)
		if err != nil || got.Int64() != tc.want {
			t.Errorf("Apply(%d, %d, %s, %d) = %v, %v; want %d", tc.n, tc.width, tc.op, tc.amount, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		width  int
		op     string
		amount int
		want   string
	}{
		{8, "shl", 9, "shift amount 9 is out of range: use 0 to 8 for a 8-bit value"},
		{8, "shl", -1, "shift amount -1 is out of range: use 0 to 8 for a 8-bit value"},
		{8, "swap", 1, `unknown operation "swap"`},
		{7, "shl", 1, "width 7 is not supported: choose 8, 16, 32 or 64"},
	} {
		if _, err := Apply(big.NewInt(1), tc.width, tc.op, tc.amount); err == nil || err.Error() != tc.want {
			t.Errorf("Apply(%d, %s, %d) error = %v, want %q", tc.width, tc.op, tc.amount, err, tc.want)
		}
	}
}

// randomNumber is a number of up to 200 bits, negative half of the time.
func randomNumber(rng *rand.Rand) *big.Int {
	raw := make([]byte, rng.IntN(25)+1)
	for i := range raw {
		raw[i] = byte(rng.UintN(256))
	}
	n := new(big.Int).SetBytes(raw)
	if rng.IntN(2) == 0 {
		n.Neg(n)
	}
	return n
}

// Rotating one way and then the other gives the number back, and a trip
// through every base keeps it.
func TestRoundTrips(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		n := randomNumber(rng)
		for base := 2; base <= 36; base++ {
			text := Format(n, base)
			if got := mustParse(t, text, base); got.Cmp(n) != 0 {
				t.Fatalf("%s in base %d read back as %s, want %s", text, base, got, n)
			}
			if got := mustParse(t, Group(text, 4), base); got.Cmp(n) != 0 {
				t.Fatalf("grouped %s in base %d read back as %s", text, base, got)
			}
		}
		for _, width := range Widths {
			amount := rng.IntN(width + 1)
			left, err := Apply(n, width, "rol", amount)
			if err != nil {
				t.Fatal(err)
			}
			back, _ := Apply(left, width, "ror", amount)
			want, _ := Apply(n, width, "shl", 0)
			if back.Cmp(want) != 0 {
				t.Fatalf("rol then ror by %d of %s in %d bits gave %s, want %s", amount, n, width, back, want)
			}
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "0xFF", "-12", "1 2_3", "zz", "\u00e9", "0b", "+"} {
		f.Add(seed, 16)
	}
	f.Fuzz(func(t *testing.T, text string, base int) {
		n, err := Parse(text, base)
		if err != nil {
			return
		}
		if got, err := Parse(Format(n, base), base); err != nil || got.Cmp(n) != 0 {
			t.Fatalf("%q in base %d read as %s, and %s came back as %v (%v)", text, base, n, Format(n, base), got, err)
		}
	})
}
