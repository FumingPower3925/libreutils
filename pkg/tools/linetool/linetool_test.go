package linetool

import (
	"slices"
	"strings"
	"testing"
)

func TestTransformEmpty(t *testing.T) {
	res, err := Transform("", DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if res.Output != "" || len(res.Lines) != 0 || res.Stats.InputLines != 0 || res.Stats.OutputLines != 0 {
		t.Fatalf("unexpected empty result: %+v", res)
	}
}

func TestSortModes(t *testing.T) {
	input := "item10\nitem2\nItem1\nitem20\nitem3\n"
	cases := []struct {
		name       string
		mode       SortMode
		ignoreCase bool
		want       []string
	}{
		{"asc sensitive", SortAsc, false, []string{"Item1", "item10", "item2", "item20", "item3"}},
		{"asc insensitive", SortAsc, true, []string{"Item1", "item10", "item2", "item20", "item3"}},
		{"desc sensitive", SortDesc, false, []string{"item3", "item20", "item2", "item10", "Item1"}},
		{"natural asc insensitive", SortNaturalAsc, true, []string{"Item1", "item2", "item3", "item10", "item20"}},
		{"natural desc insensitive", SortNaturalDesc, true, []string{"item20", "item10", "item3", "item2", "Item1"}},
		{"length asc", SortLengthAsc, false, []string{"Item1", "item2", "item3", "item10", "item20"}},
		{"length desc", SortLengthDesc, false, []string{"item10", "item20", "Item1", "item2", "item3"}},
		{"reverse", SortReverse, false, []string{"item3", "item20", "Item1", "item2", "item10"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultOptions()
			opts.Sort = tc.mode
			opts.IgnoreCase = tc.ignoreCase
			res, err := Transform(input, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(res.Lines, tc.want) {
				t.Errorf("got %q, want %q", res.Lines, tc.want)
			}
		})
	}
}

func TestCompareNatural(t *testing.T) {
	pairs := [][2]string{
		{"v1", "v2"},
		{"v2", "v10"},
		{"v02", "v10"},
		{"v2", "v02"},
		{"file1.txt", "file2.txt"},
		{"file2.txt", "file10.txt"},
		{"a", "a1"},
		{"99999999999999999999", "100000000000000000000"},
	}
	for _, pair := range pairs {
		if got := CompareNatural(pair[0], pair[1]); got >= 0 {
			t.Errorf("CompareNatural(%q, %q) = %d, want < 0", pair[0], pair[1], got)
		}
		if got := CompareNatural(pair[1], pair[0]); got <= 0 {
			t.Errorf("CompareNatural(%q, %q) = %d, want > 0", pair[1], pair[0], got)
		}
		if got := CompareNatural(pair[0], pair[0]); got != 0 {
			t.Errorf("CompareNatural(%q, %q) = %d, want 0", pair[0], pair[0], got)
		}
	}
}

func TestDedupModes(t *testing.T) {
	input := "apple\nbanana\nApple\ncherry\nbanana\nbanana"
	cases := []struct {
		name       string
		mode       DedupMode
		ignoreCase bool
		want       []string
	}{
		{"unique-first sensitive", DedupUniqueFirst, false, []string{"apple", "banana", "Apple", "cherry"}},
		{"unique-first insensitive", DedupUniqueFirst, true, []string{"apple", "banana", "cherry"}},
		{"duplicates-only sensitive", DedupDuplicatesOnly, false, []string{"banana"}},
		{"duplicates-only insensitive", DedupDuplicatesOnly, true, []string{"apple", "banana"}},
		{"unique-only sensitive", DedupUniqueOnly, false, []string{"apple", "Apple", "cherry"}},
		{"unique-only insensitive", DedupUniqueOnly, true, []string{"cherry"}},
		{"frequency insensitive", DedupFrequency, true, []string{"3  banana", "2  apple", "1  cherry"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultOptions()
			opts.Dedup = tc.mode
			opts.IgnoreCase = tc.ignoreCase
			res, err := Transform(input, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(res.Lines, tc.want) {
				t.Errorf("got %q, want %q", res.Lines, tc.want)
			}
		})
	}
}

func TestFilterTrimAndBlank(t *testing.T) {
	input := "  ERROR: disk full  \n\n  info: started\n  error: timeout  \n   \t  \nwarn: low memory"
	opts := DefaultOptions()
	opts.Trim = TrimBoth
	opts.RemoveBlank = true
	opts.FilterMode = FilterKeep
	opts.FilterPattern = "^error:"
	opts.FilterRegex = true
	opts.FilterIgnoreCase = true

	res, err := Transform(input, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ERROR: disk full", "error: timeout"}
	if !slices.Equal(res.Lines, want) {
		t.Fatalf("got %q, want %q", res.Lines, want)
	}
	if res.Stats.InputLines != 6 || res.Stats.OutputLines != 2 || res.Stats.LineDelta != -4 {
		t.Fatalf("unexpected stats: %+v", res.Stats)
	}
}

func TestInvalidFilterRegex(t *testing.T) {
	opts := DefaultOptions()
	opts.FilterMode = FilterKeep
	opts.FilterPattern = "[unclosed"
	opts.FilterRegex = true

	if _, err := Transform("a\nb", opts); err == nil || !strings.Contains(err.Error(), "invalid filter regex") {
		t.Fatalf("expected invalid filter regex error, got %v", err)
	}
	// Also fails on empty input so the user gets immediate feedback.
	if _, err := Transform("", opts); err == nil {
		t.Fatal("expected invalid filter regex error on empty input")
	}
}

func TestWrapNumberSplitJoin(t *testing.T) {
	opts := DefaultOptions()
	opts.SplitDelimiter = ","
	opts.Trim = TrimBoth
	opts.Prefix = "["
	opts.Suffix = "]"
	opts.NumberMode = NumberPadded
	opts.NumberStart = 1
	opts.JoinLines = true
	opts.JoinDelimiter = " | "

	res, err := Transform("alpha, beta, gamma", opts)
	if err != nil {
		t.Fatal(err)
	}
	want := "01  [alpha] | 02  [beta] | 03  [gamma]"
	if res.Output != want {
		t.Fatalf("got %q, want %q", res.Output, want)
	}
	if res.Stats.InputLines != 1 || res.Stats.OutputLines != 1 {
		t.Fatalf("unexpected stats: %+v", res.Stats)
	}
}

func TestValidationErrors(t *testing.T) {
	bad := []Options{
		{Trim: "bogus"},
		{FilterMode: "bogus"},
		{Sort: "bogus"},
		{Dedup: "bogus"},
		{NumberMode: "bogus"},
	}
	for _, opts := range bad {
		if _, err := Transform("a", opts); err == nil {
			t.Errorf("expected error for %+v", opts)
		}
	}
}
