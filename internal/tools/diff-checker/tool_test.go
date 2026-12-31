package diffchecker

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/jstest"
	"github.com/FumingPower3925/libreutils/pkg/tools/diffcheck"
)

func TestToolIsValid(t *testing.T) {
	if err := Tool.Validate(); err != nil {
		t.Fatal(err)
	}
}

type parityCase struct {
	Original         string `json:"original"`
	Modified         string `json:"modified"`
	OldName          string `json:"oldName"`
	NewName          string `json:"newName"`
	IgnoreWhitespace bool   `json:"ignoreWhitespace"`
	IgnoreCase       bool   `json:"ignoreCase"`
	ContextLines     int    `json:"contextLines"`
}

type parityOutput struct {
	Ops     []diffcheck.LineOp     `json:"ops"`
	Side    []diffcheck.SideRow    `json:"side"`
	Unified []diffcheck.UnifiedRow `json:"unified"`
	Stats   diffcheck.Stats        `json:"stats"`
	Patch   string                 `json:"patch"`
}

// The browser script and the Go engine must agree byte-for-byte on ops,
// side-by-side rows, unified rows, inline highlight spans, stats, and unified
// patch output across edge cases and randomized inputs.
func TestScriptMatchesEngine(t *testing.T) {
	cases := []parityCase{
		{Original: "", Modified: "", ContextLines: 3},
		{Original: "same\nlines\n", Modified: "same\nlines\n", ContextLines: 3},
		{Original: "", Modified: "alpha\nbeta\n", ContextLines: 3},
		{Original: "alpha\nbeta\n", Modified: "", ContextLines: 3},
		{Original: "a\r\nb\r\nc\r\n", Modified: "a\nb\nc\n", ContextLines: 3},
		{Original: "Grüße, 世界! 🌍\nfoo_bar_east\n", Modified: "Grüße, 世界! 🌎\nfoo_bar_west\n", OldName: "old.txt", NewName: "new.txt", ContextLines: 3},
		{Original: "  Hello   World\t\nKEEP ME\n", Modified: "hello world\nkeep me\n", IgnoreWhitespace: true, IgnoreCase: true, ContextLines: 3},
		{Original: "  Hello   World\t\nKEEP ME\n", Modified: "hello world\nkeep me\n", IgnoreWhitespace: true, IgnoreCase: false, ContextLines: 3},
		{Original: "  Hello   World\t\nKEEP ME\n", Modified: "hello world\nkeep me\n", IgnoreWhitespace: false, IgnoreCase: true, ContextLines: 3},
		{Original: "const port = 8080;\n", Modified: "const port = 9090;\n", ContextLines: 3},
	}

	rng := rand.New(rand.NewPCG(53, 2026))
	linesPool := []string{
		"",
		"alpha",
		"beta",
		"gamma",
		"  alpha   beta  ",
		"ALPHA BETA",
		"const timeout = 15s;",
		"const timeout = 30s;",
		"endpoint: v1_prod_east",
		"endpoint: v1_prod_west",
		"Grüße, 世界! 🌍",
		"Grüße, 世界! 🌎",
		"completely_different_token_1234",
		"another_line_with_symbols(a, b, c);",
	}

	for range 250 {
		n := rng.IntN(16)
		m := rng.IntN(16)
		orig := make([]string, n)
		mod := make([]string, m)
		for i := range n {
			orig[i] = linesPool[rng.IntN(len(linesPool))]
		}
		for j := range m {
			mod[j] = linesPool[rng.IntN(len(linesPool))]
		}
		sep := "\n"
		if rng.IntN(4) == 0 {
			sep = "\r\n"
		}
		cases = append(cases, parityCase{
			Original:         strings.Join(orig, sep),
			Modified:         strings.Join(mod, "\n"),
			OldName:          "a.txt",
			NewName:          "b.txt",
			IgnoreWhitespace: rng.IntN(3) == 0,
			IgnoreCase:       rng.IntN(3) == 0,
			ContextLines:     1 + rng.IntN(4),
		})
	}

	var got struct {
		Results []parityOutput `json:"results"`
	}
	jstest.Run(t, "testdata/parity.mjs", cases, &got)

	if len(got.Results) != len(cases) {
		t.Fatalf("%d results for %d cases", len(got.Results), len(cases))
	}

	mismatches := 0
	for i, c := range cases {
		opts := diffcheck.Options{
			IgnoreWhitespace: c.IgnoreWhitespace,
			IgnoreCase:       c.IgnoreCase,
			ContextLines:     c.ContextLines,
		}
		cmp := diffcheck.Compare(c.Original, c.Modified, opts)
		patch := diffcheck.FormatUnifiedPatch(c.Original, c.Modified, c.OldName, c.NewName, opts)
		want := parityOutput{
			Ops:     cmp.Ops,
			Side:    cmp.Side,
			Unified: cmp.Unified,
			Stats:   cmp.Stats,
			Patch:   patch,
		}
		// Normalize nil vs empty slices via JSON round-trip for exact equality.
		wantJSON, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		gotJSON, err := json.Marshal(got.Results[i])
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(wantJSON, gotJSON) {
			if mismatches++; mismatches <= 10 {
				t.Errorf("case %d differs:\n  want: %s\n   got: %s", i, wantJSON, gotJSON)
			}
		}
	}
	if mismatches > 0 {
		t.Errorf("%d of %d parity cases differed between Go and JS", mismatches, len(cases))
	}
}
