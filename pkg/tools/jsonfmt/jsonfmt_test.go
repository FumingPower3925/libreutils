package jsonfmt

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

type vectors struct {
	Process []struct {
		Name   string
		Input  string
		Indent string
		Sort   bool
		Output string
		Keys   int
		Depth  int
		Root   string
		Error  *struct {
			Message      string
			Line, Column int
			Offset       int
			Context      *string
			Caret        int
		}
	}
	Query []struct {
		Name    string
		Input   string
		Path    string
		Indent  string
		Sort    bool
		Output  *string
		Matches []Match
		Error   *struct {
			Message string
			Offset  int
		}
		SyntaxError *struct {
			Message              string
			Line, Column, Offset int
		}
	}
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestProcessVectors(t *testing.T) {
	for _, c := range loadVectors(t).Process {
		t.Run(c.Name, func(t *testing.T) {
			got, err := Process(c.Input, Options{Indent: c.Indent, SortKeys: c.Sort})
			if c.Error != nil {
				var syntax *SyntaxError
				if !errors.As(err, &syntax) {
					t.Fatalf("want a syntax error, got %v (output %q)", err, got.Output)
				}
				want := c.Error
				if syntax.Message != want.Message || syntax.Line != want.Line || syntax.Column != want.Column || syntax.Offset != want.Offset {
					t.Errorf("got %q at line %d, column %d, offset %d\nwant %q at line %d, column %d, offset %d",
						syntax.Message, syntax.Line, syntax.Column, syntax.Offset, want.Message, want.Line, want.Column, want.Offset)
				}
				if want.Context != nil && (syntax.Context != *want.Context || syntax.Caret != want.Caret) {
					t.Errorf("context %q caret %d, want %q caret %d", syntax.Context, syntax.Caret, *want.Context, want.Caret)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Output != c.Output {
				t.Errorf("output %q, want %q", got.Output, c.Output)
			}
			want := Stats{InputBytes: len(c.Input), OutputBytes: len(c.Output), Keys: c.Keys, Depth: c.Depth, Root: c.Root}
			if got.Stats != want {
				t.Errorf("stats %+v, want %+v", got.Stats, want)
			}
		})
	}
}

func TestQueryVectors(t *testing.T) {
	for _, c := range loadVectors(t).Query {
		t.Run(c.Name, func(t *testing.T) {
			got, err := Query(c.Input, c.Path, Options{Indent: c.Indent, SortKeys: c.Sort})
			switch {
			case c.SyntaxError != nil:
				var syntax *SyntaxError
				if !errors.As(err, &syntax) || syntax.Message != c.SyntaxError.Message || syntax.Line != c.SyntaxError.Line ||
					syntax.Column != c.SyntaxError.Column || syntax.Offset != c.SyntaxError.Offset {
					t.Errorf("got %v, want %+v", err, *c.SyntaxError)
				}
			case c.Error != nil:
				var path *PathError
				if !errors.As(err, &path) || path.Message != c.Error.Message || path.Offset != c.Error.Offset {
					t.Errorf("got %v, want %+v", err, *c.Error)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Matches) != len(c.Matches) {
					t.Fatalf("%d matches %v, want %d %v", len(got.Matches), got.Matches, len(c.Matches), c.Matches)
				}
				for i, want := range c.Matches {
					if got.Matches[i] != want {
						t.Errorf("match %d is %+v, want %+v", i, got.Matches[i], want)
					}
				}
				if c.Output != nil && got.Output != *c.Output {
					t.Errorf("output %q, want %q", got.Output, *c.Output)
				}
			}
		})
	}
}

func TestOutputIsValidJSONThatMeansTheSame(t *testing.T) {
	const doc = `{"b":[1,2.5e3,"x\u00e9",{"z":null,"y":false}],"a":{"k":"v"},"c":[]}`
	var want any
	if err := json.Unmarshal([]byte(doc), &want); err != nil {
		t.Fatal(err)
	}
	for _, opt := range []Options{{}, {Indent: "  "}, {Indent: "\t", SortKeys: true}, {Indent: "    ", SortKeys: true}} {
		got, err := Process(doc, opt)
		if err != nil {
			t.Fatal(err)
		}
		var back any
		if err := json.Unmarshal([]byte(got.Output), &back); err != nil {
			t.Fatalf("%+v: %v\n%s", opt, err, got.Output)
		}
		wantText, _ := json.Marshal(want)
		backText, _ := json.Marshal(back)
		if !bytes.Equal(wantText, backText) {
			t.Errorf("%+v changes the meaning: %s", opt, got.Output)
		}
		// Formatting what was formatted changes nothing, and neither does
		// minifying after formatting.
		again, err := Process(got.Output, opt)
		if err != nil || again.Output != got.Output {
			t.Errorf("%+v is not stable", opt)
		}
	}
}

func TestEveryByteOfTheGrammarAgreesWithTheStandardLibrary(t *testing.T) {
	// Short strings over the characters that matter: whatever the standard
	// library accepts as a JSON text, this package must accept, and the other
	// way round.
	alphabet := []string{`{`, `}`, `[`, `]`, `,`, `:`, `"`, `a`, `\`, `u`, `0`, `1`, `-`, `.`, `e`, `+`, ` `, `t`, `r`, `true`, `null`, "\n", "\x01", `00e9`}
	var build func(prefix string, depth int)
	checked := 0
	build = func(prefix string, depth int) {
		if depth == 0 {
			checked++
			_, err := Process(prefix, Options{})
			if (err == nil) != json.Valid([]byte(prefix)) {
				t.Fatalf("%q: this package says %v, the standard library says valid=%v", prefix, err, json.Valid([]byte(prefix)))
			}
			return
		}
		for _, piece := range alphabet {
			build(prefix+piece, depth-1)
		}
	}
	for depth := 1; depth <= 4; depth++ {
		build("", depth)
	}
	if checked < 300000 {
		t.Fatalf("only %d inputs checked", checked)
	}
}

func TestDepthLimit(t *testing.T) {
	deep := func(n int) string { return strings.Repeat("[", n) + strings.Repeat("]", n) }
	res, err := Process(deep(MaxDepth), Options{})
	if err != nil || res.Stats.Depth != MaxDepth {
		t.Fatalf("a document nested %d deep: depth %d, %v", MaxDepth, res.Stats.Depth, err)
	}
	_, err = Process(deep(MaxDepth+1), Options{})
	var syntax *SyntaxError
	if !errors.As(err, &syntax) || syntax.Column != MaxDepth+1 || !strings.HasPrefix(syntax.Message, "Nesting is deeper") {
		t.Fatalf("got %v", err)
	}
}

func TestLongLinesAreShortenedAroundTheError(t *testing.T) {
	line := "[" + strings.Repeat("1,", 100) + "]"
	_, err := Process(line, Options{})
	var syntax *SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatal(err)
	}
	if syntax.Column != 201 || !strings.HasPrefix(syntax.Context, "…") || strings.HasSuffix(syntax.Context, "…") {
		t.Errorf("column %d, context %q", syntax.Column, syntax.Context)
	}
	if got := []rune(syntax.Context)[syntax.Caret]; got != ',' {
		t.Errorf("the caret points at %q, not at the comma", got)
	}
	if utf8.RuneCountInString(syntax.Context) != contextWidth+1 {
		t.Errorf("the context has %d characters", utf8.RuneCountInString(syntax.Context))
	}

	middle := "[" + strings.Repeat("1,", 200) + "x" + strings.Repeat(",1", 200) + "]"
	_, err = Process(middle, Options{})
	if !errors.As(err, &syntax) || !strings.HasPrefix(syntax.Context, "…") || !strings.HasSuffix(syntax.Context, "…") ||
		[]rune(syntax.Context)[syntax.Caret] != 'x' {
		t.Errorf("a long line is cut at both ends around the error: %q caret %d", syntax.Context, syntax.Caret)
	}
}

func TestInvalidInputAndOptions(t *testing.T) {
	if _, err := Process("\"\xff\"", Options{}); !errors.Is(err, ErrInvalidText) {
		t.Errorf("invalid UTF-8: %v", err)
	}
	for _, indent := range []string{"x", " x", "         ", "\n"} {
		if _, err := Process("1", Options{Indent: indent}); !errors.Is(err, ErrInvalidIndent) {
			t.Errorf("indent %q: %v", indent, err)
		}
		if _, err := Query("1", "$", Options{Indent: indent}); !errors.Is(err, ErrInvalidIndent) {
			t.Errorf("query indent %q: %v", indent, err)
		}
	}
}

func TestLoneSurrogateEscapesBecomeReplacementCharacters(t *testing.T) {
	for doc, want := range map[string]string{
		`{"\ud800":1}`:       "\uFFFD",
		`{"\udc00":1}`:       "\uFFFD",
		`{"\ud800\u0041":1}`: "\uFFFDA",
		`{"\ud83d\ude00":1}`: "\U0001F600",
	} {
		res, err := Query(doc, "$.*", Options{})
		if err != nil || len(res.Matches) != 1 {
			t.Fatalf("%s: %v", doc, err)
		}
		if got := res.Matches[0].Path; got != "$['"+want+"']" {
			t.Errorf("%s: the key is %q, want %q", doc, got, want)
		}
	}
}

func TestIndentsAreOrderedAndValid(t *testing.T) {
	seen := map[string]bool{}
	for _, indent := range Indents() {
		if seen[indent.ID] || indent.Label == "" {
			t.Errorf("indent %+v", indent)
		}
		seen[indent.ID] = true
		if _, err := Process("[1]", Options{Indent: indent.Unit}); err != nil {
			t.Errorf("%+v: %v", indent, err)
		}
	}
	if last := Indents()[len(Indents())-1]; last.ID != "min" || last.Unit != "" {
		t.Errorf("the last layout is %+v", last)
	}
}

func TestKindNames(t *testing.T) {
	for kind, want := range map[Kind]string{KindNull: "Null", KindBool: "Boolean", KindNumber: "Number", KindString: "String", KindArray: "Array", KindObject: "Object"} {
		if kind.String() != want {
			t.Errorf("%d is %q", kind, kind.String())
		}
	}
}

func FuzzProcess(f *testing.F) {
	for _, seed := range []string{`{"a":[1,2,{"b":null}]}`, `[1,`, `"\ud800"`, "{\"a\":\n1}", `-0.5e+3`, `{"":{"":[[],{}]}}`} {
		f.Add(seed, true)
	}
	f.Fuzz(func(t *testing.T, input string, sorted bool) {
		if !utf8.ValidString(input) {
			t.Skip()
		}
		first, err := Process(input, Options{Indent: "  ", SortKeys: sorted})
		if err != nil {
			var syntax *SyntaxError
			if !errors.As(err, &syntax) || syntax.Line < 1 || syntax.Column < 1 || syntax.Offset < 0 || json.Valid([]byte(input)) {
				t.Fatalf("%q: %v", input, err)
			}
			return
		}
		if !json.Valid([]byte(first.Output)) {
			t.Fatalf("%q gives invalid output %q", input, first.Output)
		}
		second, err := Process(first.Output, Options{Indent: "  ", SortKeys: sorted})
		if err != nil || second.Output != first.Output {
			t.Fatalf("%q is not stable: %q then %q (%v)", input, first.Output, second.Output, err)
		}
	})
}
