// Package chmodtool converts Unix file modes between octal (755, 4755),
// symbolic (rwxr-xr-x, drwxr-xr-x) and their meaning in words, writes the
// chmod commands that set a mode, and warns about modes that are unsafe.
//
// It is the Go reference of the browser script in
// internal/tools/chmod-calculator: the script is a hand-written twin, and the
// tests hold the two to the same answers and the same error messages.
package chmodtool

import (
	"fmt"
	"slices"
	"strings"
)

// The bits of a mode.
const (
	Setuid uint16 = 0o4000
	Setgid uint16 = 0o2000
	Sticky uint16 = 0o1000
	// Perms are the nine read, write and execute bits.
	Perms uint16 = 0o777
	// All is every bit a mode has.
	All uint16 = 0o7777
)

// ParseOctal reads a mode written in octal: one to four digits, such as 644,
// 755 or 4755. The error names the first character that is not an octal
// digit.
func ParseOctal(text string) (uint16, error) {
	text = strings.Trim(text, " \t\n\r")
	if text == "" {
		return 0, fmt.Errorf("enter an octal mode such as 755 or 4755")
	}
	var mode uint16
	count := 0
	for i, r := range []rune(text) {
		if r < '0' || r > '7' {
			return 0, fmt.Errorf("%q at position %d is not an octal digit: use the digits 0 to 7", string(r), i+1)
		}
		mode = mode<<3 | uint16(r-'0')
		count++
	}
	if count > 4 {
		return 0, fmt.Errorf("%q has %d digits: a mode has 3 digits, or 4 when it sets special bits", text, count)
	}
	return mode, nil
}

// Octal writes a mode with three digits, or four if a special bit is set.
func Octal(mode uint16) string {
	if mode&^Perms != 0 {
		return fmt.Sprintf("%04o", mode&All)
	}
	return fmt.Sprintf("%03o", mode&All)
}

// Octal4 writes a mode with four digits.
func Octal4(mode uint16) string {
	return fmt.Sprintf("%04o", mode&All)
}

// Umask is the umask that gives a new directory this mode.
func Umask(mode uint16) string {
	return fmt.Sprintf("%03o", Perms&^(mode&Perms))
}

// Types are the file type characters a symbolic mode may start with.
const Types = "-dlcbps"

// Symbolic writes a mode in the form of ls -l: a file type character and nine
// permission characters, with s, S, t and T for the special bits. An empty
// kind means a regular file.
func Symbolic(mode uint16, kind string) string {
	if kind == "" {
		kind = "-"
	}
	out := []byte(kind[:1])
	for shift := 6; shift >= 0; shift -= 3 {
		bits := mode >> uint(shift) & 7
		x := bits&1 != 0
		special := []uint16{Setuid, Setgid, Sticky}[(6-shift)/3]
		exec := byte('-')
		switch {
		case mode&special != 0 && x:
			exec = "sst"[(6-shift)/3]
		case mode&special != 0:
			exec = "SST"[(6-shift)/3]
		case x:
			exec = 'x'
		}
		out = append(out, "-r"[bits>>2&1], "-w"[bits>>1&1], exec)
	}
	return string(out)
}

var slotNames = [9]string{"owner read", "owner write", "owner execute", "group read", "group write", "group execute", "others read", "others write", "others execute"}

// slotChars lists what each of the nine positions may hold.
var slotChars = [9]string{"r-", "w-", "xsS-", "r-", "w-", "xsS-", "r-", "w-", "xtT-"}

func slotHelp(chars string) string {
	parts := make([]string, len(chars))
	for i := range chars {
		parts[i] = chars[i : i+1]
	}
	if len(parts) == 2 {
		return parts[0] + " or " + parts[1]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
}

// ParseSymbolic reads a mode written as nine permission characters
// (rwxr-xr-x), or as ten with a file type in front (drwxr-xr-x). It returns
// the mode and the file type character, which is empty if none was given.
func ParseSymbolic(text string) (uint16, string, error) {
	text = strings.Trim(text, " \t\n\r")
	runes := []rune(text)
	kind := ""
	offset := 0
	switch len(runes) {
	case 9:
	case 10:
		if !strings.ContainsRune(Types, runes[0]) {
			return 0, "", fmt.Errorf("the file type %q at position 1 is not valid: use - (file), d (directory), l (link), c, b, p or s", string(runes[0]))
		}
		kind = string(runes[0])
		offset = 1
	default:
		return 0, "", fmt.Errorf("%q has %d characters: write 9 permission characters like rwxr-xr-x, or 10 with a file type in front like drwxr-xr-x", text, len(runes))
	}
	var mode uint16
	for slot := range 9 {
		r := runes[offset+slot]
		if !strings.ContainsRune(slotChars[slot], r) {
			return 0, "", fmt.Errorf("%q at position %d is not valid for %s: use %s", string(r), offset+slot+1, slotNames[slot], slotHelp(slotChars[slot]))
		}
		bit := uint16(1) << uint(8-slot)
		switch r {
		case 'r', 'w', 'x':
			mode |= bit
		case 's', 'S', 't', 'T':
			special := []uint16{Setuid, Setgid, Sticky}[slot/3]
			mode |= special
			if r == 's' || r == 't' {
				mode |= bit
			}
		}
	}
	return mode, kind, nil
}

// ClassPerms says what one class of users may do.
type ClassPerms struct {
	Class string
	Text  string
}

func list(items []string, empty string) string {
	switch len(items) {
	case 0:
		return empty
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// Describe says in words what the owner, the group and everyone else may do.
func Describe(mode uint16) []ClassPerms {
	out := make([]ClassPerms, 3)
	for i, class := range []string{"Owner", "Group", "Public"} {
		bits := mode >> uint(6-3*i) & 7
		var items []string
		for j, name := range []string{"read", "write", "execute"} {
			if bits>>uint(2-j)&1 != 0 {
				items = append(items, name)
			}
		}
		out[i] = ClassPerms{class, list(items, "no permissions")}
	}
	return out
}

// Specials names the special bits a mode sets.
func Specials(mode uint16) []string {
	var out []string
	if mode&Setuid != 0 {
		out = append(out, "Setuid")
	}
	if mode&Setgid != 0 {
		out = append(out, "Setgid")
	}
	if mode&Sticky != 0 {
		out = append(out, "Sticky")
	}
	return out
}

// Warning is something to know about a mode before using it.
type Warning struct {
	Code string
	// Level is "danger", "warn" or "info".
	Level   string
	Message string
}

// Warnings lists what is risky about a mode.
func Warnings(mode uint16) []Warning {
	var out []Warning
	add := func(code, level, message string) { out = append(out, Warning{code, level, message}) }
	switch {
	case mode&Perms == Perms && mode&Sticky == 0:
		add("777", "danger", "Anyone on the system can read, change and run this. It is almost never needed: give only the access that is required.")
	case mode&0o002 != 0 && mode&Sticky == 0:
		add("world-writable", "danger", "Every user on the system can modify this. Remove write access for others (chmod o-w) unless that is the point.")
	}
	if mode&Setuid != 0 {
		add("setuid", "warn", "Setuid: the program runs with its owner's privileges whoever starts it, so a flaw in it can hand over that account, often root.")
	}
	if mode&Setgid != 0 {
		add("setgid", "info", "Setgid: a program runs with its group's privileges; in a directory, new files take the directory's group.")
	}
	if mode&Sticky != 0 && mode&0o002 != 0 {
		add("sticky", "info", "Sticky: in a shared directory, only a file's owner (or root) can delete or rename it, as in /tmp.")
	}
	owner, group, others := mode>>6&7, mode>>3&7, mode&7
	if (group&^owner)|(others&^owner) != 0 {
		add("owner-less", "warn", "Group or others have a permission the owner lacks. The owner can change the mode, so this is usually a mistake.")
	}
	if mode&Perms == 0 {
		add("no-access", "info", "Nobody but root can read, change or run this.")
	}
	return out
}

// Command is a chmod command line that sets a mode.
type Command struct {
	Label string
	Text  string
}

func plainPath(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_./+=,:@%-", r)
}

// ShellQuote writes a path so that a shell reads it as one word.
func ShellQuote(path string) string {
	if path == "" {
		return "file"
	}
	if strings.IndexFunc(path, func(r rune) bool { return !plainPath(r) }) >= 0 {
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
	return path
}

// SymbolicClauses writes a mode as the argument of chmod in symbolic form:
// u=rwx,g=rx,o=rx, with s and t for the special bits.
func SymbolicClauses(mode uint16) string {
	parts := make([]string, 3)
	for i, class := range "ugo" {
		bits := mode >> uint(6-3*i) & 7
		var letters strings.Builder
		for j, c := range "rwx" {
			if bits>>uint(2-j)&1 != 0 {
				letters.WriteRune(c)
			}
		}
		if mode&[]uint16{Setuid, Setgid, Sticky}[i] != 0 {
			letters.WriteByte("sst"[i])
		}
		parts[i] = string(class) + "=" + letters.String()
	}
	return strings.Join(parts, ",")
}

// Commands writes the chmod commands that set the mode on path, with -R when
// recursive.
func Commands(mode uint16, path string, recursive bool) []Command {
	flag := ""
	if recursive {
		flag = "-R "
	}
	target := ShellQuote(path)
	if strings.HasPrefix(target, "-") {
		target = "-- " + target
	}
	return []Command{
		{"Octal", "chmod " + flag + Octal(mode) + " " + target},
		{"Symbolic", "chmod " + flag + SymbolicClauses(mode) + " " + target},
	}
}

// Preset is a mode that is commonly used, with what it is for.
type Preset struct {
	Key         string
	Name        string
	Octal       string
	Kind        string
	Description string
}

// Presets are the modes the calculator offers as a start.
var Presets = []Preset{
	{"ssh-key", "SSH private key", "600", "-", "Only the owner can read and write. SSH refuses a private key that others can read."},
	{"file", "Regular file", "644", "-", "The owner reads and writes; everyone else reads. Documents, web pages and most config files."},
	{"private-dir", "Private directory", "700", "d", "Only the owner can list, enter or change it."},
	{"dir", "Directory or program", "755", "d", "The owner has full access; everyone else can list, enter and run. The usual mode for directories, scripts and binaries."},
	{"shared-dir", "Shared group directory", "2775", "d", "The group can work in it, and new files take its group."},
	{"tmp", "Sticky directory (/tmp)", "1777", "d", "Everyone can create files, but only a file's owner can delete it."},
	{"setuid", "Setuid program", "4755", "-", "Runs with its owner's privileges, as sudo and passwd do."},
	{"open", "Open to everyone (avoid)", "777", "-", "Anyone can read, change and run it. Almost never the right answer."},
}

// PresetKeys lists the preset keys in order.
func PresetKeys() []string {
	keys := make([]string, len(Presets))
	for i, p := range Presets {
		keys[i] = p.Key
	}
	return slices.Clone(keys)
}
