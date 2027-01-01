package configfmt

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/pkg/tools/jsontree"
)

var nastyStrings = []string{
	"", " ", "a", "a b", "a: b", "- x", "-", "null", "true", "False", "123", "0x1F", "1e3", "~", "#c", "a #b", "'q'", `"q"`,
	"multi\nline", "line\n", "\n\n", "\nlead", "tab\tin", "\ttab", "é", "日本語", "😀", "a\u2028b", "[a]", "{a}", "a,b", "?", "? x",
	":", "key:", "yes", "Y", "off", "@x", "`x`", "%x", "*x", "&x", "!x", "|", ">", "=", "---", "...", "1_000", ".inf", "-.Inf", ".NaN",
	"+1", "01", "1.", ".5", "-1", "1-2", "12:30", "2024-01-01", "a\\b", "back\\", "x\r\ny", "  two", "trail  ", "a=b", "[", "]", "{", "}",
	"http://example.com/a?b=c#d", "C:\\dir", "it's", "say \"hi\"", "a\x01b", "\x7f", "0", "-0", "1.5", "1e+5", "E", "e5", "0b11", "2024-01-01T10:00:00Z",
}

func randomString(r *rand.Rand) string {
	if r.Intn(3) > 0 {
		return nastyStrings[r.Intn(len(nastyStrings))]
	}
	letters := []rune("abcXYZ019 _-.:,\"'\\é日\n\t#[]{}")
	var b strings.Builder
	for range r.Intn(8) {
		b.WriteRune(letters[r.Intn(len(letters))])
	}
	return b.String()
}

func randomNumber(r *rand.Rand) string {
	switch r.Intn(7) {
	case 0:
		return "0"
	case 1:
		return "-0"
	case 2:
		return fmt.Sprint(r.Intn(1000) - 500)
	case 3:
		return fmt.Sprintf("%d.%d", r.Intn(100), r.Intn(100))
	case 4:
		return fmt.Sprintf("%de%d", r.Intn(9)+1, r.Intn(20))
	case 5:
		return fmt.Sprintf("-%d.%de-%d", r.Intn(9)+1, r.Intn(10), r.Intn(9)+1)
	}
	return "12345678901234567890"
}

// options limit what a random tree holds to what the format can carry.
type treeOptions struct {
	nulls, dates bool
	control      bool
	maxDepth     int
}

func randomTree(r *rand.Rand, o treeOptions, depth int) *jsontree.Value {
	kinds := 6
	if depth >= o.maxDepth {
		kinds = 4
	}
	switch r.Intn(kinds) {
	case 0:
		if o.nulls {
			return jsontree.NewNull()
		}
		return jsontree.NewBool(r.Intn(2) == 0)
	case 1:
		return jsontree.NewBool(r.Intn(2) == 0)
	case 2:
		return jsontree.NewNumber(randomNumber(r))
	case 3:
		if o.dates && r.Intn(4) == 0 {
			return jsontree.NewDateTime([]string{"2024-05-01", "2024-05-01T10:30:00Z", "07:32:00", "1979-05-27T07:32:00-08:00", "2024-02-29 01:02:03"}[r.Intn(5)])
		}
		s := randomString(r)
		if !o.control {
			s = strings.Map(func(c rune) rune {
				if c < 0x20 && c != '\n' && c != '\t' && c != '\r' || c == 0x7f {
					return 'x'
				}
				return c
			}, s)
		}
		return jsontree.NewString(s)
	case 4:
		list := jsontree.NewArray()
		for range r.Intn(5) {
			list.Items = append(list.Items, randomTree(r, o, depth+1))
		}
		// Arrays of objects with the same fields are what tables are for.
		if r.Intn(4) == 0 {
			fields := []string{"id", "name", "a b"}
			list = jsontree.NewArray()
			for range r.Intn(4) + 1 {
				item := jsontree.NewObject()
				for _, f := range fields[:r.Intn(3)+1] {
					item.Set(f, randomTree(r, treeOptions{nulls: o.nulls, control: o.control, maxDepth: 0, dates: o.dates}, 1))
				}
				list.Items = append(list.Items, item)
			}
		}
		return list
	}
	obj := jsontree.NewObject()
	for range r.Intn(5) {
		key := randomString(r)
		if !o.control {
			key = strings.Map(func(c rune) rune {
				if c < 0x20 && c != '\n' && c != '\t' || c == 0x7f {
					return 'x'
				}
				return c
			}, key)
		}
		obj.Set(key, randomTree(r, o, depth+1))
	}
	return obj
}

// canonical writes the tree with the keys of every object in order, to
// compare trees whose keys were moved.
func canonical(v *jsontree.Value) string {
	switch v.Kind {
	case jsontree.Array:
		parts := make([]string, len(v.Items))
		for i, item := range v.Items {
			parts[i] = canonical(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case jsontree.Object:
		members := append([]jsontree.Member(nil), v.Members...)
		sort.Slice(members, func(i, j int) bool { return members[i].Key < members[j].Key })
		parts := make([]string, len(members))
		for i, m := range members {
			parts[i] = jsontree.Quote(m.Key) + ":" + canonical(m.Value)
		}
		return "{" + strings.Join(parts, ",") + "}"
	case jsontree.DateTime:
		return "@" + v.Raw
	}
	return jsontree.Write(v, "")
}

func TestRoundTrips(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	type format struct {
		id      string
		options treeOptions
		// root limits what the top of the document may be.
		root func(*jsontree.Value) bool
		// sorted says that the keys may come back in another order.
		sorted bool
	}
	formats := []format{
		{FormatJSON, treeOptions{nulls: true, control: true, maxDepth: 4}, nil, false},
		{FormatJSONC, treeOptions{nulls: true, control: true, maxDepth: 4}, nil, false},
		{FormatJSONL, treeOptions{nulls: true, control: true, maxDepth: 4}, func(v *jsontree.Value) bool { return v.Kind == jsontree.Array && len(v.Items) > 0 }, false},
		{FormatYAML, treeOptions{nulls: true, control: true, maxDepth: 4}, nil, false},
		{FormatTOML, treeOptions{dates: true, control: true, maxDepth: 4}, func(v *jsontree.Value) bool { return v.Kind == jsontree.Object && len(v.Members) > 0 }, true},
		{FormatTOON, treeOptions{nulls: true, maxDepth: 4}, func(v *jsontree.Value) bool {
			return v.Kind != jsontree.Object || len(v.Members) != 0
		}, false},
	}
	for _, f := range formats {
		checked := 0
		for checked < 1500 {
			tree := randomTree(r, f.options, 0)
			if f.root != nil && !f.root(tree) {
				continue
			}
			checked++
			for _, pretty := range []bool{true, false} {
				text, err := Write(tree, f.id, pretty)
				if err != nil {
					t.Fatalf("%s: writing %s: %v", f.id, jsontree.Write(tree, ""), err)
				}
				back, err := Parse(text, f.id)
				if err != nil {
					t.Fatalf("%s pretty=%v: the text written from %s does not read back: %v\n%s", f.id, pretty, jsontree.Write(tree, ""), err, text)
				}
				want, got := jsontree.Write(tree, ""), jsontree.Write(back, "")
				if f.sorted {
					want, got = canonical(tree), canonical(back)
				}
				if want != got {
					t.Fatalf("%s pretty=%v: the text\n%s\nreads back as %s\nwant %s", f.id, pretty, text, got, want)
				}
			}
		}
	}
}
