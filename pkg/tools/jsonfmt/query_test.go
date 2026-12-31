package jsonfmt

import (
	"errors"
	"strings"
	"testing"
)

func TestKeyPathsCanBePastedBack(t *testing.T) {
	doc := `{"plain":{"with space":[{"it's":1,"back\\slash":2,"tab\there":3,"é":4,"":5}]}}`
	res, err := Query(doc, "$..*", Options{})
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, m := range res.Matches {
		// Every path leads back to exactly the value it was found for.
		again, err := Query(doc, m.Path, Options{})
		if err != nil {
			t.Fatalf("%s: %v", m.Path, err)
		}
		if len(again.Matches) != 1 || again.Matches[0] != m {
			t.Errorf("%s leads to %v, want %v", m.Path, again.Matches, m)
		}
		found++
	}
	if found != 8 {
		t.Errorf("%d values found", found)
	}
}

func TestPathHelpers(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{KeyPath("$", "user"), "$.user"},
		{KeyPath("$.a", "_x9"), "$.a._x9"},
		{KeyPath("$", "9x"), "$['9x']"},
		{KeyPath("$", ""), "$['']"},
		{KeyPath("$", "a-b"), "$['a-b']"},
		{KeyPath("$", "it's"), `$['it\'s']`},
		{KeyPath("$", `a\b`), `$['a\\b']`},
		{KeyPath("$", "a\nb\x01"), `$['a\nb\u0001']`},
		{IndexPath("$.items", 0), "$.items[0]"},
	} {
		if c.got != c.want {
			t.Errorf("got %s, want %s", c.got, c.want)
		}
	}
}

func TestPathErrorsAreReadable(t *testing.T) {
	_, err := Query("{}", "$.a[", Options{})
	var path *PathError
	if !errors.As(err, &path) || !strings.HasPrefix(err.Error(), "position 5: ") {
		t.Errorf("got %v", err)
	}
}

func TestDescentIsDocumentOrder(t *testing.T) {
	res, err := Query(`{"a":{"id":1,"b":{"id":2}},"id":0,"c":[{"id":3}]}`, "$..id", Options{})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, m := range res.Matches {
		paths = append(paths, m.Path)
	}
	// The root's own member comes first, then the members found inside the
	// members, each before its own children.
	want := "$.id $.a.id $.a.b.id $.c[0].id"
	if got := strings.Join(paths, " "); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestQueryOnHugeNumbersAndOverflow(t *testing.T) {
	res, err := Query(`[1e999,-1e999,123456789012345678901234567890]`, "$[?(@ > 1e29)]", Options{})
	if err != nil || len(res.Matches) != 2 {
		t.Fatalf("%v %v", res.Matches, err)
	}
	if res.Matches[1].Value != "123456789012345678901234567890" {
		t.Errorf("the number was changed: %s", res.Matches[1].Value)
	}
}
