// Package jsontypes infers types from a JSON sample and writes them as Go
// structs, TypeScript declarations or a JSON Schema (draft 2020-12).
//
// It is the reference implementation of the JSON to Types tool. The browser
// runs an equivalent JavaScript implementation, and a test feeds both the
// same generated samples and compares every byte of every output.
//
// The types are inferred from all the values the sample holds, not just the
// first: the items of an array are merged into one type, a key that is missing
// from some of them is optional, a value that is null in some is nullable,
// and a place that holds different types gets a union (any in Go). Numbers
// written without a fraction or an exponent are integers. Strings that are
// all dates, times, UUIDs, e-mail addresses or URLs are recognised.
//
// The package is pure Go on top of the standard library.
package jsontypes

import (
	"errors"
	"strconv"
	"strings"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

// Options are the settings of the output.
type Options struct {
	// RootName is the name of the top-level type. It is turned into a valid
	// name; an empty one becomes "Root".
	RootName string
	// Inline writes nested objects where they are used, instead of as
	// separate named types.
	Inline bool
	// OmitEmpty adds ,omitempty to the Go tags of optional and nullable fields.
	OmitEmpty bool
	// Alias writes TypeScript objects as type aliases instead of interfaces.
	Alias bool
}

// ErrEmpty is returned for input that holds no JSON.
var ErrEmpty = errors.New("there is no JSON to read: paste a sample")

// shape is everything the sample says about one place in the document.
type shape struct {
	nulls, bools, ints, floats, strings, arrays, objects int

	// format is the format all the strings seen so far have, or "".
	format string

	// elem merges the elements of all the arrays seen; nil if there were none.
	elem *shape

	fields []*field
	index  map[string]*field
}

type field struct {
	key   string
	shape *shape
	seen  int
}

// Shape is the inferred type of a sample.
type Shape struct{ root *shape }

// isInteger reports whether a JSON number is written as an integer that fits
// 64 bits.
func isInteger(raw string) bool {
	if strings.ContainsAny(raw, ".eE") {
		return false
	}
	digits := strings.TrimPrefix(raw, "-")
	return len(digits) <= 18
}

func (s *shape) observe(v *jsontree.Value) {
	switch v.Kind {
	case jsontree.Null:
		s.nulls++
	case jsontree.Bool:
		s.bools++
	case jsontree.Number:
		if isInteger(v.Raw) {
			s.ints++
		} else {
			s.floats++
		}
	case jsontree.String, jsontree.DateTime:
		s.strings++
		f := stringFormat(v.Str)
		if s.strings == 1 {
			s.format = f
		} else if s.format != f {
			s.format = ""
		}
	case jsontree.Array:
		s.arrays++
		for _, item := range v.Items {
			if s.elem == nil {
				s.elem = &shape{}
			}
			s.elem.observe(item)
		}
	case jsontree.Object:
		s.objects++
		if s.index == nil {
			s.index = map[string]*field{}
		}
		for _, m := range v.Members {
			f := s.index[m.Key]
			if f == nil {
				f = &field{key: m.Key, shape: &shape{}}
				s.index[m.Key] = f
				s.fields = append(s.fields, f)
			}
			f.seen++
			f.shape.observe(m.Value)
		}
	}
}

// Infer reads a JSON sample and works out its types.
func Infer(text string) (*Shape, error) {
	if strings.TrimSpace(text) == "" {
		return nil, ErrEmpty
	}
	root, err := jsontree.Parse(text, jsontree.Options{})
	if err != nil {
		return nil, err
	}
	s := &shape{}
	s.observe(root)
	return &Shape{s}, nil
}

// Kind names, in the order unions list them.
const (
	kindString  = "string"
	kindInteger = "integer"
	kindNumber  = "number"
	kindBoolean = "boolean"
	kindArray   = "array"
	kindObject  = "object"
)

// kinds lists the kinds of value other than null that the place holds. Integers
// and other numbers are one kind, "number", when both are there.
func (s *shape) kinds() []string {
	var out []string
	if s.strings > 0 {
		out = append(out, kindString)
	}
	switch {
	case s.floats > 0:
		out = append(out, kindNumber)
	case s.ints > 0:
		out = append(out, kindInteger)
	}
	if s.bools > 0 {
		out = append(out, kindBoolean)
	}
	if s.arrays > 0 {
		out = append(out, kindArray)
	}
	if s.objects > 0 {
		out = append(out, kindObject)
	}
	return out
}

func (f *field) optional(parent *shape) bool { return f.seen < parent.objects }

// --- Names ----------------------------------------------------------------------

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
func isLower(c byte) bool { return c >= 'a' && c <= 'z' }
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

var initialisms = map[string]bool{
	"acl": true, "api": true, "ascii": true, "cpu": true, "css": true, "dns": true, "eof": true, "guid": true, "html": true, "http": true,
	"https": true, "id": true, "ip": true, "json": true, "lhs": true, "qps": true, "ram": true, "rhs": true, "rpc": true, "sla": true,
	"smtp": true, "sql": true, "ssh": true, "tcp": true, "tls": true, "ttl": true, "udp": true, "ui": true, "uid": true, "uri": true,
	"url": true, "utf8": true, "uuid": true, "vm": true, "xml": true, "xmpp": true, "xsrf": true, "xss": true,
}

// words splits a key into words at everything that is not a letter or a digit,
// at a lower case letter followed by an upper case one, and before the last
// capital of a run of capitals that is followed by a lower case letter.
func words(key string) []string {
	var out []string
	start := -1
	flush := func(end int) {
		if start >= 0 {
			out = append(out, key[start:end])
			start = -1
		}
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if !isUpper(c) && !isLower(c) && !isDigit(c) {
			flush(i)
			continue
		}
		if start < 0 {
			start = i
			continue
		}
		prev := key[i-1]
		if isUpper(c) && (isLower(prev) || isDigit(prev)) || isUpper(c) && isUpper(prev) && i+1 < len(key) && isLower(key[i+1]) {
			flush(i)
			start = i
		}
	}
	flush(len(key))
	return out
}

// pascal turns a key into an exported name: user_name and userName both give
// UserName. With acronyms, known initialisms are written in capitals: userId
// gives UserID.
func pascal(key string, acronyms bool) string {
	var b strings.Builder
	for _, w := range words(key) {
		lower := strings.ToLower(w)
		if acronyms && initialisms[lower] {
			b.WriteString(strings.ToUpper(w))
			continue
		}
		if isLower(w[0]) {
			b.WriteByte(w[0] - 32)
			b.WriteString(w[1:])
		} else {
			b.WriteString(w)
		}
	}
	return b.String()
}

// singular guesses the name of one element of a collection called hint, as a
// name made of letters and digits only.
func singular(hint string) string {
	name := pascal(hint, false)
	lower := strings.ToLower(name)
	switch {
	case len(name) > 3 && strings.HasSuffix(lower, "ies"):
		return name[:len(name)-3] + "y"
	case len(name) > 4 && (strings.HasSuffix(lower, "ses") || strings.HasSuffix(lower, "xes") || strings.HasSuffix(lower, "zes") ||
		strings.HasSuffix(lower, "ches") || strings.HasSuffix(lower, "shes")):
		return name[:len(name)-2]
	case len(name) > 1 && strings.HasSuffix(lower, "s") && !strings.HasSuffix(lower, "ss") && !strings.HasSuffix(lower, "us") && !strings.HasSuffix(lower, "is"):
		return name[:len(name)-1]
	}
	return name
}

// rootName makes the name of the top-level type.
func rootName(name string, acronyms bool) string {
	n := pascal(name, acronyms)
	switch {
	case n == "":
		return "Root"
	case isDigit(n[0]):
		return "T" + n
	}
	return n
}

// namer hands out type names that are not taken.
type namer struct {
	taken    map[string]bool
	acronyms bool
}

func (n *namer) name(hint string) string {
	base := pascal(hint, n.acronyms)
	switch {
	case base == "":
		base = "Item"
	case isDigit(base[0]):
		base = "T" + base
	}
	name := base
	for i := 2; n.taken[name]; i++ {
		name = base + strconv.Itoa(i)
	}
	n.taken[name] = true
	return name
}

// fieldName makes the name of a struct field: a name made of the key, and
// unique among its siblings.
func fieldName(key string, taken map[string]bool) string {
	base := pascal(key, true)
	switch {
	case base == "":
		base = "Field"
	case isDigit(base[0]):
		base = "F" + base
	}
	name := base
	for i := 2; taken[name]; i++ {
		name = base + strconv.Itoa(i)
	}
	taken[name] = true
	return name
}
