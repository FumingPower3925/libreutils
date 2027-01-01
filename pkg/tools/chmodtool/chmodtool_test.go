package chmodtool

import (
	"slices"
	"strings"
	"testing"
)

func TestOctalAndSymbolic(t *testing.T) {
	for _, tc := range []struct {
		octal    string
		mode     uint16
		plain    string // as Octal writes it
		symbolic string
	}{
		{"0", 0, "000", "---------"},
		{"644", 0o644, "644", "rw-r--r--"},
		{"0755", 0o755, "755", "rwxr-xr-x"},
		{"755", 0o755, "755", "rwxr-xr-x"},
		{"600", 0o600, "600", "rw-------"},
		{"777", 0o777, "777", "rwxrwxrwx"},
		{"4755", 0o4755, "4755", "rwsr-xr-x"},
		{"4644", 0o4644, "4644", "rwSr--r--"},
		{"2755", 0o2755, "2755", "rwxr-sr-x"},
		{"2745", 0o2745, "2745", "rwxr-Sr-x"},
		{"1777", 0o1777, "1777", "rwxrwxrwt"},
		{"1776", 0o1776, "1776", "rwxrwxrwT"},
		{"7777", 0o7777, "7777", "rwsrwsrwt"},
		{"7", 0o7, "007", "------rwx"},
		{"0000", 0, "000", "---------"},
	} {
		mode, err := ParseOctal(tc.octal)
		if err != nil || mode != tc.mode {
			t.Errorf("ParseOctal(%q) = %o, %v; want %o", tc.octal, mode, err, tc.mode)
			continue
		}
		if got := Octal(mode); got != tc.plain {
			t.Errorf("Octal(%o) = %s, want %s", mode, got, tc.plain)
		}
		if got := Symbolic(mode, ""); got != "-"+tc.symbolic {
			t.Errorf("Symbolic(%o) = %s, want -%s", mode, got, tc.symbolic)
		}
		back, kind, err := ParseSymbolic(tc.symbolic)
		if err != nil || back != mode || kind != "" {
			t.Errorf("ParseSymbolic(%q) = %o, %q, %v; want %o", tc.symbolic, back, kind, err, mode)
		}
	}
	if got := Symbolic(0o755, "d"); got != "drwxr-xr-x" {
		t.Errorf("a directory is %s", got)
	}
	if got := Symbolic(0o777, "lx"); got != "lrwxrwxrwx" {
		t.Errorf("a link is %s", got)
	}
	if got := Octal4(0o644); got != "0644" {
		t.Errorf("Octal4 = %s", got)
	}
	for mode, want := range map[uint16]string{0o755: "022", 0o700: "077", 0o777: "000", 0o0: "777", 0o1777: "000"} {
		if got := Umask(mode); got != want {
			t.Errorf("Umask(%o) = %s, want %s", mode, got, want)
		}
	}
}

// Every mode survives a trip through both notations.
func TestRoundTripAllModes(t *testing.T) {
	for mode := uint16(0); mode <= All; mode++ {
		for _, kind := range []string{"-", "d"} {
			s := Symbolic(mode, kind)
			back, gotKind, err := ParseSymbolic(s)
			if err != nil || back != mode || gotKind != kind {
				t.Fatalf("%o is %s, which reads back as %o %q (%v)", mode, s, back, gotKind, err)
			}
		}
		if back, err := ParseOctal(Octal(mode)); err != nil || back != mode {
			t.Fatalf("%o is %s, which reads back as %o (%v)", mode, Octal(mode), back, err)
		}
		if back, err := ParseOctal(Octal4(mode)); err != nil || back != mode {
			t.Fatalf("%o is %s, which reads back as %o (%v)", mode, Octal4(mode), back, err)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"", "enter an octal mode such as 755 or 4755"},
		{"  ", "enter an octal mode such as 755 or 4755"},
		{"899", `"8" at position 1 is not an octal digit: use the digits 0 to 7`},
		{"759", `"9" at position 3 is not an octal digit: use the digits 0 to 7`},
		{"7a5", `"a" at position 2 is not an octal digit: use the digits 0 to 7`},
		{"rwx", `"r" at position 1 is not an octal digit: use the digits 0 to 7`},
		{"-1", `"-" at position 1 is not an octal digit: use the digits 0 to 7`},
		{"0o755", `"o" at position 2 is not an octal digit: use the digits 0 to 7`},
		{"75555", `"75555" has 5 digits: a mode has 3 digits, or 4 when it sets special bits`},
	} {
		if _, err := ParseOctal(tc.text); err == nil || err.Error() != tc.want {
			t.Errorf("ParseOctal(%q) error = %v, want %q", tc.text, err, tc.want)
		}
	}
	for _, tc := range []struct{ text, want string }{
		{"", `"" has 0 characters: write 9 permission characters like rwxr-xr-x, or 10 with a file type in front like drwxr-xr-x`},
		{"rwx", `"rwx" has 3 characters: write 9 permission characters like rwxr-xr-x, or 10 with a file type in front like drwxr-xr-x`},
		{"rwxr-xr-xx", `the file type "r" at position 1 is not valid: use - (file), d (directory), l (link), c, b, p or s`},
		{"rwxr-xr-xrwx", `"rwxr-xr-xrwx" has 12 characters: write 9 permission characters like rwxr-xr-x, or 10 with a file type in front like drwxr-xr-x`},
		{"zwxr-xr-x", `"z" at position 1 is not valid for owner read: use r or -`},
		{"rzxr-xr-x", `"z" at position 2 is not valid for owner write: use w or -`},
		{"rw9r-xr-x", `"9" at position 3 is not valid for owner execute: use x, s, S or -`},
		{"rwxrwxrwS", `"S" at position 9 is not valid for others execute: use x, t, T or -`},
		{"rwxr-xr-s", `"s" at position 9 is not valid for others execute: use x, t, T or -`},
		{"-rwxr-xr-q", `"q" at position 10 is not valid for others execute: use x, t, T or -`},
		{"wrxr-xr-x", `"w" at position 1 is not valid for owner read: use r or -`},
		{"drwxr-xr-X", `"X" at position 10 is not valid for others execute: use x, t, T or -`},
	} {
		if _, _, err := ParseSymbolic(tc.text); err == nil || err.Error() != tc.want {
			t.Errorf("ParseSymbolic(%q) error = %v, want %q", tc.text, err, tc.want)
		}
	}
}

func TestDescribeAndSpecials(t *testing.T) {
	got := Describe(0o754)
	want := []ClassPerms{{"Owner", "read, write and execute"}, {"Group", "read and execute"}, {"Public", "read"}}
	if !slices.Equal(got, want) {
		t.Errorf("Describe(754) = %v", got)
	}
	if got := Describe(0o200); got[0].Text != "write" || got[1].Text != "no permissions" {
		t.Errorf("Describe(200) = %v", got)
	}
	if got := Specials(0o7000); !slices.Equal(got, []string{"Setuid", "Setgid", "Sticky"}) {
		t.Errorf("Specials = %v", got)
	}
	if got := Specials(0o755); got != nil {
		t.Errorf("Specials(755) = %v", got)
	}
}

func codes(mode uint16) []string {
	var out []string
	for _, w := range Warnings(mode) {
		out = append(out, w.Code)
	}
	return out
}

func TestWarnings(t *testing.T) {
	for _, tc := range []struct {
		mode uint16
		want []string
	}{
		{0o644, nil},
		{0o755, nil},
		{0o600, nil},
		{0o777, []string{"777"}},
		{0o4777, []string{"777", "setuid"}},
		{0o666, []string{"world-writable"}},
		{0o1777, []string{"sticky"}},
		{0o2775, []string{"setgid"}},
		{0o4755, []string{"setuid"}},
		{0o077, []string{"world-writable", "owner-less"}},
		{0o044, []string{"owner-less"}},
		{0o4, []string{"owner-less"}},
		{0o0, []string{"no-access"}},
		{0o1770, nil},
	} {
		if got := codes(tc.mode); !slices.Equal(got, tc.want) {
			t.Errorf("Warnings(%o) = %v, want %v", tc.mode, got, tc.want)
		}
	}
	for _, w := range Warnings(0o777) {
		if w.Level != "danger" || !strings.Contains(w.Message, "Anyone on the system") {
			t.Errorf("the 777 warning is %+v", w)
		}
	}
}

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		mode      uint16
		path      string
		recursive bool
		want      []string
	}{
		{0o755, "deploy.sh", false, []string{"chmod 755 deploy.sh", "chmod u=rwx,g=rx,o=rx deploy.sh"}},
		{0o644, "", false, []string{"chmod 644 file", "chmod u=rw,g=r,o=r file"}},
		{0o750, "/var/www", true, []string{"chmod -R 750 /var/www", "chmod -R u=rwx,g=rx,o= /var/www"}},
		{0o4755, "my prog", false, []string{"chmod 4755 'my prog'", "chmod u=rwxs,g=rx,o=rx 'my prog'"}},
		{0o1777, "/tmp/x", false, []string{"chmod 1777 /tmp/x", "chmod u=rwx,g=rwx,o=rwxt /tmp/x"}},
		{0o2000, "d", false, []string{"chmod 2000 d", "chmod u=,g=s,o= d"}},
		{0o600, "it's", false, []string{`chmod 600 'it'\''s'`, `chmod u=rw,g=,o= 'it'\''s'`}},
		{0o600, "-rf", false, []string{"chmod 600 -- -rf", "chmod u=rw,g=,o= -- -rf"}},
		{0o0, "$(x)", false, []string{"chmod 000 '$(x)'", "chmod u=,g=,o= '$(x)'"}},
	} {
		var got []string
		for _, c := range Commands(tc.mode, tc.path, tc.recursive) {
			got = append(got, c.Text)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("Commands(%o, %q, %v) = %q, want %q", tc.mode, tc.path, tc.recursive, got, tc.want)
		}
	}
}

func TestPresets(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Presets {
		mode, err := ParseOctal(p.Octal)
		if err != nil {
			t.Errorf("preset %s: %v", p.Key, err)
		}
		if seen[p.Key] || !strings.Contains(Types, p.Kind) || p.Name == "" || p.Description == "" {
			t.Errorf("preset %+v is incomplete or repeated", p)
		}
		seen[p.Key] = true
		if Octal(mode) != p.Octal {
			t.Errorf("preset %s is written %s but reads as %s", p.Key, p.Octal, Octal(mode))
		}
	}
	for _, want := range []string{"600", "644", "755", "1777"} {
		found := false
		for _, p := range Presets {
			found = found || p.Octal == want
		}
		if !found {
			t.Errorf("no preset for %s", want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "755", "4755", "rwxr-xr-x", "drwsr-sr-t", "899", "rwxrwxrwS", "\u00e9"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if mode, err := ParseOctal(text); err == nil && mode > All {
			t.Fatalf("%q gave %o", text, mode)
		}
		if mode, kind, err := ParseSymbolic(text); err == nil {
			if got := Symbolic(mode, kind); !strings.HasSuffix(strings.TrimSpace(text), got[1:]) {
				t.Fatalf("%q is written back as %q", text, got)
			}
		}
	})
}
