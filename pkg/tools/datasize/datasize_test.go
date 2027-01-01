package datasize

import (
	"math/big"
	"strings"
	"testing"
)

func bits(t *testing.T, text, fallback string) Size {
	t.Helper()
	s, err := Parse(text, fallback)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return s
}

func rows(s Size) map[string]string {
	m := map[string]string{}
	for _, r := range s.Convert() {
		m[r.Unit] = r.Value
	}
	return m
}

func TestConvert(t *testing.T) {
	got := rows(bits(t, "1 GB", ""))
	for unit, want := range map[string]string{
		"B": "1000000000", "KB": "1000000", "MB": "1000", "GB": "1", "TB": "0.001", "PB": "0.000001",
		"KiB": "976562.5", "MiB": "953.674316", "GiB": "0.931323", "TiB": "0.000909495", "PiB": "0.000000888178",
		"b": "8000000000", "Kb": "8000000", "Mb": "8000", "Gb": "8", "Tb": "0.008",
	} {
		if got[unit] != want {
			t.Errorf("1 GB in %s = %s, want %s", unit, got[unit], want)
		}
	}
	got = rows(bits(t, "1 GiB", ""))
	if got["B"] != "1073741824" || got["GB"] != "1.073742" || got["MiB"] != "1024" || got["Gb"] != "8.589935" {
		t.Errorf("1 GiB is %v", got)
	}
	got = rows(bits(t, "1 B", ""))
	if got["PB"] != "0.000000000000001" || got["b"] != "8" {
		t.Errorf("1 B is %v", got)
	}
	got = rows(bits(t, "0", "MB"))
	if got["B"] != "0" || got["PiB"] != "0" {
		t.Errorf("zero is %v", got)
	}
	got = rows(bits(t, "12 bits", ""))
	if got["B"] != "1.5" || got["Kb"] != "0.012" {
		t.Errorf("12 bits is %v", got)
	}
}

func TestParseForms(t *testing.T) {
	for _, tc := range []struct {
		text, fallback string
		wantBits       string
	}{
		{"1 B", "", "8"},
		{"1B", "", "8"},
		{"  2.5   KB  ", "", "20000"},
		{"2.5kB", "", "20000"},
		{".5 KiB", "", "4096"},
		{"5. b", "", "5"},
		{"100", "Mb", "100000000"},
		{"1 byte", "", "8"},
		{"1 bytes", "", "8"},
		{"3 bit", "", "3"},
		{"8 kb", "", "8000"},
		{"1 PiB", "", "9007199254740992"},
		{"1 MB", "", "8000000"},
		{"1 Mb", "", "1000000"},
	} {
		s := bits(t, tc.text, tc.fallback)
		if s.Bits.Cmp(new(big.Rat).SetInt(mustInt(tc.wantBits))) != 0 {
			t.Errorf("Parse(%q, %q) = %s bits, want %s", tc.text, tc.fallback, s.Bits.FloatString(3), tc.wantBits)
		}
	}
}

func mustInt(s string) *big.Int {
	n, _ := new(big.Int).SetString(s, 10)
	return n
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct{ text, fallback, want string }{
		{"", "", "enter a size"},
		{"   ", "MB", "enter a size"},
		{"-5 MB", "", "a size cannot be negative"},
		{"-0", "MB", "a size cannot be negative"},
		{"abc", "", `"abc" is not a number`},
		{"MB", "", `"MB" is not a number`},
		{".", "B", `"." is not a number`},
		{"1.2.3 MB", "", `"1.2.3 MB" is not a number`},
		{"1,5 GB", "", `"1,5 GB" is not a number: write the decimal point as a dot and leave out thousands separators`},
		{"1_000 B", "", `"1_000 B" is not a number: write the decimal point as a dot and leave out thousands separators`},
		{"5", "", "add a unit, such as MB, GiB or Mb"},
		{"5 GBB", "", `"GBB" is not a unit: use B, KB, MB, GB, TB, PB, KiB, MiB, GiB, TiB, PiB, b, Kb, Mb, Gb or Tb`},
		{"5 mb", "", `"mb" is ambiguous: write MB for bytes or Mb for bits`},
		{"5 GIB", "", `"GIB" is not a unit: use B, KB, MB, GB, TB, PB, KiB, MiB, GiB, TiB, PiB, b, Kb, Mb, Gb or Tb`},
		{strings.Repeat("9", 101) + " B", "", "the number has too many digits"},
	} {
		if _, err := Parse(tc.text, tc.fallback); err == nil || err.Error() != tc.want {
			t.Errorf("Parse(%.30q, %q) error = %v, want %q", tc.text, tc.fallback, err, tc.want)
		}
	}
}

func TestGapAndBytes(t *testing.T) {
	for level, want := range map[int]string{1: "2.40", 2: "4.86", 3: "7.37", 4: "9.95", 5: "12.59"} {
		if got := Gap(level); got != want {
			t.Errorf("Gap(%d) = %s, want %s", level, got, want)
		}
	}
	for name, want := range map[string]string{"B": "1", "KB": "1000", "GiB": "1073741824", "Kb": "125", "PiB": "1125899906842624", "b": "0.125"} {
		u, err := ParseUnit(name)
		if err != nil || u.Bytes() != want {
			t.Errorf("%s holds %s bytes (%v), want %s", name, u.Bytes(), err, want)
		}
	}
}

func TestRates(t *testing.T) {
	for _, tc := range []struct {
		text string
		bps  string
	}{
		{"100 Mbps", "100000000"},
		{"1 Gbps", "1000000000"},
		{"10Gbps", "10000000000"},
		{"100 mbps", "100000000"},
		{"56 kbps", "56000"},
		{"12.5 MB/s", "100000000"},
		{"1 MiB/s", "8388608"},
		{"8 bps", "8"},
		{"1 Bps", "8"},
	} {
		got, err := ParseRate(tc.text)
		if err != nil || got.Cmp(new(big.Rat).SetInt(mustInt(tc.bps))) != 0 {
			t.Errorf("ParseRate(%q) = %v, %v; want %s", tc.text, got, err, tc.bps)
		}
	}
	for _, tc := range []struct{ text, want string }{
		{"", "enter a size"},
		{"-1 Mbps", "a speed cannot be negative"},
		{"fast", `"fast" is not a number`},
		{"100", "add a speed unit, such as Mbps, Gbps or MB/s"},
		{"100 Mb", "add a speed unit, such as Mbps, Gbps or MB/s"},
		{"100 ps", "add a speed unit, such as Mbps, Gbps or MB/s"},
		{"0 Mbps", "the speed must be greater than zero"},
		{"100 Xbps", `"Xb" is not a unit: use B, KB, MB, GB, TB, PB, KiB, MiB, GiB, TiB, PiB, b, Kb, Mb, Gb or Tb`},
	} {
		if _, err := ParseRate(tc.text); err == nil || err.Error() != tc.want {
			t.Errorf("ParseRate(%q) error = %v, want %q", tc.text, err, tc.want)
		}
	}
}

func TestEfficiencyAndTime(t *testing.T) {
	for text, want := range map[string]string{"": "100", "100": "100", "95%": "95", " 87.5 ": "175/2", "1": "1"} {
		got, err := ParseEfficiency(text)
		if err != nil || got.String() != want && got.RatString() != want {
			t.Errorf("ParseEfficiency(%q) = %v, %v; want %s", text, got, err, want)
		}
	}
	for _, text := range []string{"0", "101", "abc", "-5", "5 MB", "150%"} {
		if _, err := ParseEfficiency(text); err == nil || err.Error() != "the efficiency must be a number above 0 and up to 100 percent" && err.Error() != "a size cannot be negative" {
			t.Errorf("ParseEfficiency(%q) = %v", text, err)
		}
	}
	gbps, _ := ParseRate("1 Gbps")
	mbps, _ := ParseRate("100 Mbps")
	for _, tc := range []struct {
		size string
		rate *big.Rat
		eff  string
		want string
	}{
		{"1 GB", gbps, "100", "8 s"},
		{"1 GiB", gbps, "100", "8.59 s"},
		{"1 GB", mbps, "100", "1 min 20 s"},
		{"1 TB", mbps, "100", "22 h 13 min 20 s"},
		{"1 TB", mbps, "50", "1 d 20 h 26 min 40 s"},
		{"1 MB", gbps, "100", "8 ms"},
		{"1 b", gbps, "100", "less than 1 ms"},
		{"0", gbps, "100", "0 s"},
		{"100 PB", mbps, "100", "92592 d 14 h 13 min 20 s"},
	} {
		size := bits(t, tc.size, "B")
		eff, _ := ParseEfficiency(tc.eff)
		if got := Duration(TransferSeconds(size, tc.rate, eff)); got != tc.want {
			t.Errorf("%s at %v bps, %s%%: %q, want %q", tc.size, tc.rate, tc.eff, got, tc.want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "1 GB", "-1", "1,5", ".5 kb", "99999999999 PiB", "1 mb", "5. b", "0.0001 TB"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if s, err := Parse(text, ""); err == nil {
			if s.Bits.Sign() < 0 {
				t.Fatalf("%q is negative", text)
			}
			_ = s.Convert()
		}
		if rate, err := ParseRate(text); err == nil && rate.Sign() <= 0 {
			t.Fatalf("%q gave the speed %v", text, rate)
		}
	})
}
